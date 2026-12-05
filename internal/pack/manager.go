package pack

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Manager handles local pack storage, remote catalog fetching, and ZIP pack installation.
type Manager struct {
	RootDir    string
	HTTPClient *http.Client
}

// NewManager creates a Manager rooted at the OS application data directory (or custom dir).
func NewManager(rootDir string) (*Manager, error) {
	if rootDir == "" {
		cfg, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		rootDir = filepath.Join(cfg, "prep9", "packs")
	}
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, err
	}
	return &Manager{
		RootDir: rootDir,
		HTTPClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
	}, nil
}

// ListInstalled scans RootDir and returns all valid installed packs sorted by Book + TestNumber.
func (m *Manager) ListInstalled() ([]InstalledPack, error) {
	entries, err := os.ReadDir(m.RootDir)
	if err != nil {
		return nil, err
	}
	var out []InstalledPack
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(m.RootDir, e.Name())
		manPath := filepath.Join(dir, "manifest.json")
		raw, err := os.ReadFile(manPath)
		if err != nil {
			continue
		}
		var man Manifest
		if err := json.Unmarshal(raw, &man); err != nil || man.ID == "" {
			continue
		}
		var installedAt time.Time
		if info, statErr := os.Stat(manPath); statErr == nil {
			installedAt = info.ModTime().Local()
		}
		var lNums, rNums map[int]bool
		if tRaw, tErr := os.ReadFile(filepath.Join(dir, "test.json")); tErr == nil {
			var test IeltsTest
			if json.Unmarshal(tRaw, &test) == nil {
				for _, pt := range test.Listening.Parts {
					for _, g := range pt.Groups {
						for _, q := range g.Questions {
							if lNums == nil {
								lNums = map[int]bool{}
							}
							lNums[q.Number] = true
						}
					}
				}
				for _, ps := range test.Reading.Passages {
					for _, g := range ps.Groups {
						for _, q := range g.Questions {
							if rNums == nil {
								rNums = map[int]bool{}
							}
							rNums[q.Number] = true
						}
					}
				}
			}
		}
		out = append(out, InstalledPack{
			Manifest:       man,
			Dir:            dir,
			SizeOnDisk:     dirSize(dir),
			InstalledAt:    installedAt,
			ListeningQNums: lNums,
			ReadingQNums:   rNums,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Manifest.Book != out[j].Manifest.Book {
			return out[i].Manifest.Book < out[j].Manifest.Book
		}
		if out[i].Manifest.TestNumber != out[j].Manifest.TestNumber {
			return out[i].Manifest.TestNumber < out[j].Manifest.TestNumber
		}
		return out[i].Manifest.ID < out[j].Manifest.ID
	})
	return out, nil
}

// LoadTest reads test.json for an installed pack ID.
func (m *Manager) LoadTest(packID string) (*IeltsTest, error) {
	path := filepath.Join(m.RootDir, sanitizeID(packID), "test.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t IeltsTest
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// LoadTimings reads optional timings.json for an installed pack ID.
func (m *Manager) LoadTimings(packID string) (TestTimings, error) {
	path := filepath.Join(m.RootDir, sanitizeID(packID), "timings.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var tm TestTimings
	if err := json.Unmarshal(raw, &tm); err != nil {
		return nil, err
	}
	return tm, nil
}

// ResolveAsset returns the safe absolute path of a pack-relative asset (e.g. "audio/p1.mp3").
func (m *Manager) ResolveAsset(packID, relPath string) string {
	clean := filepath.Clean("/" + strings.TrimPrefix(relPath, "/"))
	return filepath.Join(m.RootDir, sanitizeID(packID), strings.TrimPrefix(clean, string(filepath.Separator)))
}

// RemovePack deletes an installed pack directory.
func (m *Manager) RemovePack(packID string) error {
	id := sanitizeID(packID)
	if id == "" {
		return errors.New("invalid pack id")
	}
	return os.RemoveAll(filepath.Join(m.RootDir, id))
}

// FetchCatalog downloads and parses a catalog.json from a remote HTTP(S) URL or local file path.
func (m *Manager) FetchCatalog(ctx context.Context, sourceURL string) (*Catalog, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		return nil, errors.New("empty catalog URL")
	}
	var raw []byte
	var err error
	if strings.HasPrefix(sourceURL, "http://") || strings.HasPrefix(sourceURL, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Pragma", "no-cache")
		resp, err := m.HTTPClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("catalog HTTP %d", resp.StatusCode)
		}
		raw, err = io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		if err != nil {
			return nil, err
		}
	} else {
		localPath := strings.TrimPrefix(sourceURL, "file://")
		raw, err = os.ReadFile(localPath)
		if err != nil {
			return nil, err
		}
	}
	var cat Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("invalid catalog.json: %w", err)
	}
	resolveCatalogDownloadURLs(&cat, sourceURL)
	return &cat, nil
}

// resolveCatalogDownloadURLs resolves relative entry.DownloadURL paths against the catalog's own
// HTTP(S) URL or local directory so catalogs stay portable without hardcoding absolute prefixes.
func resolveCatalogDownloadURLs(cat *Catalog, sourceURL string) {
	isHTTP := strings.HasPrefix(sourceURL, "http://") || strings.HasPrefix(sourceURL, "https://")
	var baseURL *url.URL
	var localDir string
	if isHTTP {
		baseURL, _ = url.Parse(sourceURL)
	} else {
		localDir = filepath.Dir(strings.TrimPrefix(sourceURL, "file://"))
	}

	for i := range cat.Packs {
		dl := strings.TrimSpace(cat.Packs[i].DownloadURL)
		if dl == "" ||
			strings.HasPrefix(dl, "http://") ||
			strings.HasPrefix(dl, "https://") ||
			strings.HasPrefix(dl, "file://") ||
			filepath.IsAbs(dl) {
			continue
		}
		if isHTTP && baseURL != nil {
			if ref, err := url.Parse(dl); err == nil {
				cat.Packs[i].DownloadURL = baseURL.ResolveReference(ref).String()
			}
		} else if localDir != "" {
			cat.Packs[i].DownloadURL = filepath.Join(localDir, dl)
		}
	}
}

// DownloadAndInstall downloads a pack .zip from entry.DownloadURL, verifies optional SHA256,
// and installs it into RootDir. onProgress receives (downloadedBytes, totalBytes).
func (m *Manager) DownloadAndInstall(
	ctx context.Context,
	entry CatalogEntry,
	onProgress func(downloaded, total int64),
) (*InstalledPack, error) {
	tmpFile, err := os.CreateTemp("", "ielts-pack-*.zip")
	if err != nil {
		return nil, err
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	hasher := sha256.New()
	var total int64 = entry.SizeBytes

	if strings.HasPrefix(entry.DownloadURL, "http://") || strings.HasPrefix(entry.DownloadURL, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.DownloadURL, nil)
		if err != nil {
			tmpFile.Close()
			return nil, err
		}
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Pragma", "no-cache")
		resp, err := m.HTTPClient.Do(req)
		if err != nil {
			tmpFile.Close()
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			tmpFile.Close()
			return nil, fmt.Errorf("download HTTP %d", resp.StatusCode)
		}
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
		if err := copyWithProgress(ctx, io.MultiWriter(tmpFile, hasher), resp.Body, total, onProgress); err != nil {
			tmpFile.Close()
			return nil, err
		}
	} else {
		srcPath := strings.TrimPrefix(entry.DownloadURL, "file://")
		f, err := os.Open(srcPath)
		if err != nil {
			tmpFile.Close()
			return nil, err
		}
		defer f.Close()
		if st, err := f.Stat(); err == nil {
			total = st.Size()
		}
		if err := copyWithProgress(ctx, io.MultiWriter(tmpFile, hasher), f, total, onProgress); err != nil {
			tmpFile.Close()
			return nil, err
		}
	}
	if err := tmpFile.Close(); err != nil {
		return nil, err
	}

	if expected := strings.ToLower(strings.TrimSpace(entry.SHA256)); expected != "" {
		got := hex.EncodeToString(hasher.Sum(nil))
		if got != expected {
			return nil, fmt.Errorf("sha256 mismatch: expected %s, got %s", expected, got)
		}
	}

	return m.InstallZip(tmpPath)
}

// InstallZip validates and extracts a local .zip/.ielts pack archive into RootDir.
func (m *Manager) InstallZip(zipPath string) (*InstalledPack, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	// 1. Locate and validate manifest.json (and ensure test.json exists)
	var manifest *Manifest
	hasTest := false
	for _, f := range zr.File {
		name := filepath.ToSlash(strings.TrimPrefix(f.Name, "./"))
		if name == "manifest.json" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			raw, err := io.ReadAll(io.LimitReader(rc, 2<<20))
			rc.Close()
			if err != nil {
				return nil, err
			}
			var man Manifest
			if err := json.Unmarshal(raw, &man); err != nil {
				return nil, fmt.Errorf("parse manifest.json: %w", err)
			}
			manifest = &man
		} else if name == "test.json" {
			hasTest = true
		}
	}
	if manifest == nil || sanitizeID(manifest.ID) == "" {
		return nil, errors.New("invalid pack: missing manifest.json or id")
	}
	if !hasTest {
		return nil, errors.New("invalid pack: missing test.json")
	}

	id := sanitizeID(manifest.ID)
	stageDir := filepath.Join(m.RootDir, ".tmp-"+id)
	finalDir := filepath.Join(m.RootDir, id)
	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return nil, err
	}

	for _, f := range zr.File {
		rel := filepath.Clean(f.Name)
		if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			_ = os.RemoveAll(stageDir)
			return nil, fmt.Errorf("unsafe zip entry: %s", f.Name)
		}
		dest := filepath.Join(stageDir, rel)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				_ = os.RemoveAll(stageDir)
				return nil, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			_ = os.RemoveAll(stageDir)
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			_ = os.RemoveAll(stageDir)
			return nil, err
		}
		out, err := os.Create(dest)
		if err != nil {
			rc.Close()
			_ = os.RemoveAll(stageDir)
			return nil, err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.RemoveAll(stageDir)
			if copyErr != nil {
				return nil, copyErr
			}
			return nil, closeErr
		}
	}

	_ = os.RemoveAll(finalDir)
	if err := os.Rename(stageDir, finalDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return nil, err
	}
	return &InstalledPack{
		Manifest:   *manifest,
		Dir:        finalDir,
		SizeOnDisk: dirSize(finalDir),
	}, nil
}

func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total int64, onProgress func(int64, int64)) error {
	buf := make([]byte, 32*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
			written += int64(n)
			if onProgress != nil {
				onProgress(written, total)
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func sanitizeID(id string) string {
	id = strings.TrimSpace(id)
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
