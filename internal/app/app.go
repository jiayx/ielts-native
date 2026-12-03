package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/player"
	"github.com/jiayx/prep9/internal/scoring"
	"github.com/jiayx/prep9/internal/state"
)

type Screen string

const (
	ScreenHome    Screen = "home"
	ScreenExam    Screen = "exam"
	ScreenResults Screen = "results"
)

type HomeTab string

const (
	HomeTabOverview HomeTab = "overview"
	HomeTabLibrary  HomeTab = "library"
	HomeTabStore    HomeTab = "store"
	HomeTabVocab    HomeTab = "vocab"
	HomeTabSettings HomeTab = "settings"
)

type DownloadProgress struct {
	Active     bool
	Downloaded int64
	Total      int64
	Err        string
}

type App struct {
	Window *mygo.Window
	Packs  *pack.Manager
	State  *state.AppState
	Audio  *player.AudioPlayer

	// Navigation
	Screen  Screen
	HomeTab string // "library" | "store"

	// Library & Store state
	Installed             []pack.InstalledPack
	CatalogURLInput       string
	Catalogs              map[string]*pack.Catalog
	CatalogErrors         map[string]string
	CatalogLoading        bool
	SearchQuery           string
	LibraryStatus         string // "all" | "practiced" | "unstarted"
	LibraryPart           string // "All Parts" | "P1" | "P2" | "P3" | "Full"
	LibraryCompact        bool
	OverviewFilter        string // "all" | "reading" | "listening"
	OverviewTypeFilter    string // "all" | "reading" | "listening"
	VocabSearch           string
	VocabFilter           string // "all" | "learning" | "mastered"
	StoreSearch           string
	StoreSourceURL        string            // "" = All sources
	StoreCategory         string            // "All Categories" or specific Book
	StoreFacets           map[string]string // Generic facetKey -> selected value (empty = All)
	StoreStatus           string            // "all" | "not-installed" | "installed"
	StoreSort             string            // "Default" | "Title A–Z" | "Title Z–A" | "Size ↑" | "Size ↓" | "Book / Part"
	StoreSourcesOpen      bool
	ExpandedSourceErrURL  string
	ExpandedDownloadErrID string
	StoreListState        ui.ListState
	ToastMsg              string
	ToastIsErr            bool
	ToastUntil            time.Time
	ConfirmResetPackID    string

	dlMu      sync.Mutex
	Downloads map[string]*DownloadProgress

	// Active Exam / Results state
	ActiveTest              *pack.IeltsTest
	ActiveTimings           pack.TestTimings
	ActiveSection           string // "listening" | "reading" | "writing"
	ExamMode                string // "full" | "single"
	ActivePart              int
	PlayingPart             int // audio track currently loaded/playing in Listening exam (decoupled from ActivePart)
	ActiveQuestion          int
	ShowExactSec            bool
	ExamPaused              bool
	SplitPct                float32
	Scrubbing               bool
	ScrubPos                float64
	ScrubWasPlaying         bool
	NotesOpen               bool
	FocusedNoteID           string
	OptionsOpen             bool
	OptionsSub              string // "root" | "contrast" | "size"
	HideScreen              bool
	ConfirmSubmit           bool
	ResultsTab              string // "listening" | "reading" | "writing"
	ReviewPart              int
	ReviewReadingPart       int
	HighlightKeywords       bool
	ReviewWrongOnly         bool
	ReviewFocusQ            int
	ReviewScrollPassageQ    int
	ReviewScrollTranscriptQ int
	ReviewScrollCardQ       int
	AnnUI                   AnnotationUI
	HeadingDrag             *HeadingDrag
	headingDropRects        map[int]ui.Rect
	ReadingLeftScroll       ui.ScrollState
	ReadingRightScroll      ui.ScrollState
	ListeningScroll         ui.ScrollState

	// Timer tick tracking
	lastTick time.Time

	// Decoded image cache (path -> ImageSource)
	imgCache map[string]ui.ImageSource
}

func New(packs *pack.Manager, st *state.AppState) *App {
	a := &App{
		Packs:              packs,
		State:              st,
		Audio:              player.New(),
		Screen:             ScreenHome,
		HomeTab:            string(HomeTabLibrary),
		Catalogs:           map[string]*pack.Catalog{},
		CatalogErrors:      map[string]string{},
		Downloads:          map[string]*DownloadProgress{},
		LibraryStatus:      "all",
		LibraryPart:        "All Parts",
		OverviewFilter:     "all",
		OverviewTypeFilter: "all",
		VocabFilter:        "all",
		StoreCategory:      "All Categories",
		StoreFacets:        map[string]string{},
		StoreStatus:        "all",
		StoreSort:          "Default",
		SplitPct:           50,
		ActivePart:         1,
		PlayingPart:        1,
		ActiveQuestion:     1,
		OptionsSub:         "root",
		ResultsTab:         "listening",
		ReviewPart:         1,
		ReviewReadingPart:  1,
		HighlightKeywords:  true,
		imgCache:           map[string]ui.ImageSource{},
	}
	a.RefreshInstalled()
	return a
}

func (a *App) RefreshInstalled() {
	list, err := a.Packs.ListInstalled()
	if err == nil {
		a.Installed = list
	}
}

func (a *App) InstalledByID(packID string) *pack.InstalledPack {
	for i := range a.Installed {
		if a.Installed[i].Manifest.ID == packID {
			return &a.Installed[i]
		}
	}
	return nil
}

func (a *App) IsInstalled(packID string) bool {
	return a.InstalledByID(packID) != nil
}

func (a *App) invalidate() {
	if a.Window != nil {
		a.Window.Update(func() {})
	}
}

func (a *App) ShowToast(msg string, isErr bool) {
	a.ToastMsg = msg
	a.ToastIsErr = isErr
	a.ToastUntil = time.Now().Add(3500 * time.Millisecond)
	a.invalidate()
}

func (a *App) ImportLocalZip(zipPath string) {
	p, err := a.Packs.InstallZip(zipPath)
	if err != nil {
		a.ShowToast(fmt.Sprintf("Import failed: %v", err), true)
		return
	}
	a.RefreshInstalled()
	a.ShowToast(fmt.Sprintf("Installed %s", p.Manifest.Title), false)
}

func (a *App) OpenImportDialog() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "Import IELTS Pack (.zip / .ielts)",
			Filters: []mygo.FileFilter{
				{Name: "IELTS Pack", Extensions: []string{"zip", "ielts"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		if a.Window != nil {
			a.Window.Update(func() {
				a.ImportLocalZip(paths[0])
			})
		}
	}()
}

func (a *App) AddCatalogURL(rawURL string) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return
	}
	for _, existing := range a.State.CatalogURLs {
		if existing == u {
			a.RefreshCatalogs()
			return
		}
	}
	a.State.CatalogURLs = append(a.State.CatalogURLs, u)
	_ = a.State.Save()
	a.CatalogURLInput = ""
	a.RefreshCatalogs()
}

func (a *App) RemoveCatalogURL(u string) {
	next := make([]string, 0, len(a.State.CatalogURLs))
	for _, x := range a.State.CatalogURLs {
		if x != u {
			next = append(next, x)
		}
	}
	a.State.CatalogURLs = next
	delete(a.Catalogs, u)
	delete(a.CatalogErrors, u)
	_ = a.State.Save()
}

func (a *App) RefreshCatalogs() {
	urls := append([]string(nil), a.State.CatalogURLs...)
	if len(urls) == 0 {
		return
	}
	a.CatalogLoading = true
	go func() {
		cats := map[string]*pack.Catalog{}
		errs := map[string]string{}
		for _, u := range urls {
			cat, err := a.Packs.FetchCatalog(context.Background(), u)
			if err != nil {
				errs[u] = err.Error()
			} else {
				cats[u] = cat
			}
		}
		if a.Window != nil {
			a.Window.Update(func() {
				a.Catalogs = cats
				a.CatalogErrors = errs
				a.CatalogLoading = false
			})
		}
	}()
}

func (a *App) StartDownload(entry pack.CatalogEntry) {
	a.dlMu.Lock()
	if cur, ok := a.Downloads[entry.ID]; ok && cur.Active {
		a.dlMu.Unlock()
		return
	}
	dp := &DownloadProgress{Active: true, Total: entry.SizeBytes}
	a.Downloads[entry.ID] = dp
	a.dlMu.Unlock()

	go func() {
		lastPush := time.Now()
		_, err := a.Packs.DownloadAndInstall(context.Background(), entry, func(done, total int64) {
			a.dlMu.Lock()
			dp.Downloaded = done
			if total > 0 {
				dp.Total = total
			}
			a.dlMu.Unlock()
			if time.Since(lastPush) >= 80*time.Millisecond {
				lastPush = time.Now()
				a.invalidate()
			}
		})
		a.dlMu.Lock()
		dp.Active = false
		if err != nil {
			dp.Err = err.Error()
		} else {
			dp.Err = ""
		}
		a.dlMu.Unlock()

		if a.Window != nil {
			a.Window.Update(func() {
				a.RefreshInstalled()
				if err == nil {
					a.ShowToast(fmt.Sprintf("Installed %s", entry.Title), false)
				} else {
					a.ShowToast(fmt.Sprintf("Download failed: %v", err), true)
				}
			})
		}
	}()
}

func (a *App) OpenTest(packID, section, mode string) {
	t, err := a.Packs.LoadTest(packID)
	if err != nil {
		a.ShowToast(fmt.Sprintf("Failed to load %s: %v", packID, err), true)
		return
	}
	tm, _ := a.Packs.LoadTimings(packID)
	a.ActiveTest = t
	a.ActiveTimings = tm
	a.ActiveSection = section
	a.ExamMode = mode
	a.ActivePart = 1
	a.PlayingPart = 1
	a.ActiveQuestion = 1
	a.Scrubbing = false
	a.NotesOpen = false
	a.OptionsOpen = false
	a.HideScreen = false
	a.ConfirmSubmit = false
	a.ConfirmResetPackID = ""
	a.AnnUI.Reset()
	a.HeadingDrag = nil
	a.lastTick = time.Now()
	lSec, rSec, wSec := a.computeSectionDurations(t)
	a.State.GetOrCreateAttemptWithDurations(t.ID, lSec, rSec, wSec)
	a.Audio.Close()
	if section == "listening" {
		a.loadPartAudio(1)
	}
	a.Screen = ScreenExam
}

// computeSectionDurations returns initial section timers in seconds.
// For Listening, it follows official IELTS on Computer (Inspera): actual Part 1-4 audio total + 2 minutes review time.
func (a *App) computeSectionDurations(t *pack.IeltsTest) (listeningSec, readingSec, writingSec int) {
	var totalAudio time.Duration
	for _, p := range t.Listening.Parts {
		rel := p.AudioURL
		if rel == "" {
			rel = fmt.Sprintf("audio/p%d.mp3", p.PartNumber)
		}
		abs := a.Packs.ResolveAsset(t.ID, rel)
		totalAudio += player.ProbeDuration(abs)
	}
	if totalAudio > 0 {
		listeningSec = int(math.Round(totalAudio.Seconds())) + 2*60
	} else if t.Listening.DurationMinutes > 0 {
		listeningSec = t.Listening.DurationMinutes * 60
	} else {
		listeningSec = 30 * 60
	}

	if t.Reading.DurationMinutes > 0 {
		readingSec = t.Reading.DurationMinutes * 60
	} else {
		readingSec = 60 * 60
	}

	if t.Writing.DurationMinutes > 0 {
		writingSec = t.Writing.DurationMinutes * 60
	} else {
		writingSec = 60 * 60
	}
	return listeningSec, readingSec, writingSec
}

func (a *App) ResetTest(packID, title string) {
	_ = a.State.ResetAttempt(packID)
	a.ConfirmResetPackID = ""
	if a.ActiveTest != nil && a.ActiveTest.ID == packID {
		a.AnnUI.Reset()
		a.FocusedNoteID = ""
		a.NotesOpen = false
	}
	if title != "" {
		a.ShowToast(fmt.Sprintf("Reset progress for %s", title), false)
	}
}

func (a *App) RestartTest(packID string) {
	_ = a.State.ResetAttempt(packID)
	a.ConfirmResetPackID = ""
	a.OpenTest(packID, "listening", "full")
}

func (a *App) OpenResults(packID, tab string) {
	t, err := a.Packs.LoadTest(packID)
	if err != nil {
		a.ShowToast(fmt.Sprintf("Failed to load %s: %v", packID, err), true)
		return
	}
	tm, _ := a.Packs.LoadTimings(packID)
	a.ActiveTest = t
	a.ActiveTimings = tm
	if tab == "listening" && len(t.Listening.Parts) == 0 && len(t.Reading.Passages) > 0 {
		tab = "reading"
	}
	a.ResultsTab = tab
	a.ReviewPart = 1
	a.ReviewReadingPart = 1
	a.ReviewFocusQ = 0
	a.ReviewScrollPassageQ = 0
	a.ReviewScrollTranscriptQ = 0
	a.ReviewScrollCardQ = 0
	a.ReviewWrongOnly = false
	a.State.GetOrCreateAttempt(t.ID)
	a.Audio.Close()
	if tab == "listening" && len(t.Listening.Parts) > 0 {
		a.loadPartAudio(1)
	}
	a.Screen = ScreenResults
}

func (a *App) loadPartAudio(partNum int) {
	if a.ActiveTest == nil {
		return
	}
	rel := fmt.Sprintf("audio/p%d.mp3", partNum)
	for _, p := range a.ActiveTest.Listening.Parts {
		if p.PartNumber == partNum && p.AudioURL != "" {
			rel = p.AudioURL
			break
		}
	}
	abs := a.Packs.ResolveAsset(a.ActiveTest.ID, rel)
	if err := a.Audio.Load(abs); err == nil {
		a.PlayingPart = partNum
	}
}

func (a *App) loadPackImage(packID, relPath string) ui.ImageSource {
	if relPath == "" {
		return nil
	}
	abs := a.Packs.ResolveAsset(packID, relPath)
	if src, ok := a.imgCache[abs]; ok {
		return src
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	src, err := ui.DecodeImage(raw)
	if err != nil {
		return nil
	}
	a.imgCache[abs] = src
	return src
}

func (a *App) activeAttempt() *state.Attempt {
	if a.ActiveTest == nil {
		return nil
	}
	att := a.State.GetOrCreateAttempt(a.ActiveTest.ID)
	return att
}

func (a *App) saveAttempt(att *state.Attempt) {
	if a.ActiveTest == nil || att == nil {
		return
	}
	att.UpdatedAt = time.Now()
	a.State.Attempts[a.ActiveTest.ID] = *att
	_ = a.State.Save()
}

func (a *App) View(c *ui.Context) {
	c.SetTheme(appThemeFor(a.State.Settings.Theme))

	// Drive exam countdown timer (1s) and smooth audio progress (60fps when playing)
	if a.Screen == ScreenExam && a.ActiveTest != nil {
		now := c.Now()
		if !a.lastTick.IsZero() && now.Sub(a.lastTick) >= time.Second {
			steps := int(now.Sub(a.lastTick) / time.Second)
			a.lastTick = a.lastTick.Add(time.Duration(steps) * time.Second)
			if !(a.ExamMode == "single" && a.ExamPaused) {
				att := a.activeAttempt()
				if att != nil && att.RemainingSec[a.ActiveSection] > 0 {
					att.RemainingSec[a.ActiveSection] = max(0, att.RemainingSec[a.ActiveSection]-steps)
					a.State.Attempts[a.ActiveTest.ID] = *att
				}
			}
		}
		if a.Audio.Playing() {
			// Seamless auto-advance Part 1 -> 2 -> 3 -> 4 in Listening exam (independent of ActivePart!)
			if a.ActiveSection == "listening" && !a.Scrubbing {
				dur := a.Audio.Duration()
				pos := a.Audio.Position()
				if dur > time.Second && pos >= dur-150*time.Millisecond && a.PlayingPart < len(a.ActiveTest.Listening.Parts) {
					a.loadPartAudio(a.PlayingPart + 1)
					a.Audio.Play()
				}
			}
			c.AnimationFrame()
		} else {
			c.After(time.Second)
		}
	} else if a.Screen == ScreenResults && a.Audio.Playing() {
		c.AnimationFrame()
	}

	switch a.Screen {
	case ScreenExam:
		a.viewExam(c)
	case ScreenResults:
		a.viewResults(c)
	default:
		a.viewHome(c)
	}

	a.viewToastOverlay(c)
}

func formatBytes(b int64) string {
	if b <= 0 {
		return "—"
	}
	const mb = 1024 * 1024
	if b >= mb {
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	}
	return fmt.Sprintf("%d KB", b/1024)
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func (a *App) RecordPracticeSubmission(section string) {
	if a.ActiveTest == nil {
		return
	}
	att := a.activeAttempt()
	if att == nil {
		return
	}
	lDur, rDur, wDur := a.computeSectionDurations(a.ActiveTest)
	var score scoring.SectionScore
	var totalSec int
	switch section {
	case "listening":
		score = scoring.ScoreListening(a.ActiveTest, att.ListeningAnswers)
		totalSec = lDur
	case "reading":
		score = scoring.ScoreReading(a.ActiveTest, att.ReadingAnswers)
		totalSec = rDur
	default:
		totalSec = wDur
	}
	elapsed := max(0, totalSec-att.RemainingSec[section])
	byType := map[string]state.TypeStat{}
	for _, d := range score.Details {
		qt := d.Type
		if qt == "" {
			qt = "other"
		}
		st := byType[qt]
		st.Total++
		if d.IsCorrect {
			st.Correct++
		}
		byType[qt] = st
	}
	rec := state.PracticeRecord{
		ID:          fmt.Sprintf("rec-%d", time.Now().UnixNano()),
		TestID:      a.ActiveTest.ID,
		Title:       a.ActiveTest.Title,
		Section:     section,
		RawScore:    score.RawScore,
		Total:       score.Total,
		Band:        score.Band,
		DurationSec: elapsed,
		CompletedAt: time.Now(),
		ByType:      byType,
	}
	a.State.History = append([]state.PracticeRecord{rec}, a.State.History...)
	_ = a.State.Save()
}

func (a *App) AddVocabWord(word, contextText string) {
	word = strings.TrimSpace(word)
	if word == "" {
		return
	}
	for _, v := range a.State.Vocab {
		if strings.EqualFold(v.Word, word) {
			a.ShowToast(fmt.Sprintf("“%s” is already in Vocabulary", word), false)
			return
		}
	}
	item := state.VocabItem{
		ID:        fmt.Sprintf("voc-%d", time.Now().UnixNano()),
		Word:      word,
		Context:   strings.TrimSpace(contextText),
		CreatedAt: time.Now(),
	}
	if a.ActiveTest != nil {
		item.TestID = a.ActiveTest.ID
		item.TestTitle = a.ActiveTest.Title
	}
	a.State.Vocab = append([]state.VocabItem{item}, a.State.Vocab...)
	_ = a.State.Save()
	a.ShowToast(fmt.Sprintf("Saved “%s” to Vocabulary", word), false)
}

func (a *App) OpenDataDir() {
	dir := a.State.DataDir()
	if dir == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	_ = cmd.Start()
}

func (a *App) ExportBackupDialog() {
	go func() {
		name := fmt.Sprintf("prep9-backup-%s.json", time.Now().Format("2006-01-02"))
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "Export Prep9 Backup",
			DefaultPath: name,
			Filters:     []mygo.FileFilter{{Name: "JSON Backup", Extensions: []string{"json"}}},
		})
		if err != nil || dest == "" {
			return
		}
		err = a.State.ExportTo(dest)
		if a.Window != nil {
			a.Window.Update(func() {
				if err != nil {
					a.ShowToast(fmt.Sprintf("Export failed: %v", err), true)
				} else {
					a.ShowToast("Backup exported successfully", false)
				}
			})
		}
	}()
}

func (a *App) ImportBackupDialog() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "Import Prep9 Backup (.json)",
			Filters: []mygo.FileFilter{{Name: "JSON Backup", Extensions: []string{"json"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		err = a.State.ImportFrom(paths[0])
		if a.Window != nil {
			a.Window.Update(func() {
				if err != nil {
					a.ShowToast(fmt.Sprintf("Import failed: %v", err), true)
				} else {
					a.RefreshCatalogs()
					a.ShowToast("Backup restored successfully", false)
				}
			})
		}
	}()
}

func (a *App) ExportReviewMarkdown(title, section string, score scoring.SectionScore) {
	var b strings.Builder
	secTitle := section
	if len(secTitle) > 0 {
		secTitle = strings.ToUpper(secTitle[:1]) + secTitle[1:]
	}
	fmt.Fprintf(&b, "# %s — %s Review\n\n", title, secTitle)
	pct := 0
	if score.Total > 0 {
		pct = int(math.Round(float64(score.RawScore) * 100 / float64(score.Total)))
	}
	fmt.Fprintf(&b, "- **Score**: %d / %d (%d%%)\n", score.RawScore, score.Total, pct)
	if score.Total >= 35 {
		fmt.Fprintf(&b, "- **Estimated Band**: %.1f\n", score.Band)
	}
	fmt.Fprintf(&b, "- **Exported**: %s\n\n---\n\n", time.Now().Format("2006-01-02 15:04"))
	for _, d := range score.Details {
		status := "❌ Wrong"
		if d.IsCorrect {
			status = "✅ Correct"
		} else if strings.TrimSpace(d.UserAnswer) == "" {
			status = "⬜ Blank"
		}
		fmt.Fprintf(&b, "### Question %d (%s)\n", d.Number, status)
		if d.Prompt != "" {
			fmt.Fprintf(&b, "> %s\n\n", d.Prompt)
		}
		ua := formatOptionLabel(d.UserAnswer, d.Options)
		if strings.TrimSpace(ua) == "" {
			ua = "—"
		}
		keyParts := make([]string, 0, len(d.CorrectAnswers))
		for _, ans := range d.CorrectAnswers {
			keyParts = append(keyParts, formatOptionLabel(ans, d.Options))
		}
		fmt.Fprintf(&b, "- **Your Answer**: %s\n- **Key**: %s\n", ua, strings.Join(keyParts, " / "))
		if strings.TrimSpace(d.Explanation) != "" {
			fmt.Fprintf(&b, "\n%s\n", d.Explanation)
		}
		b.WriteString("\n---\n\n")
	}
	md := b.String()
	go func() {
		safeName := strings.ReplaceAll(strings.ToLower(section), " ", "-")
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "Export Review Report (Markdown)",
			DefaultPath: fmt.Sprintf("prep9-%s-review-%s.md", safeName, time.Now().Format("2006-01-02")),
			Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
		})
		if err != nil || dest == "" {
			return
		}
		err = os.WriteFile(dest, []byte(md), 0o644)
		if a.Window != nil {
			a.Window.Update(func() {
				if err != nil {
					a.ShowToast(fmt.Sprintf("Export failed: %v", err), true)
				} else {
					a.ShowToast("Markdown review exported", false)
				}
			})
		}
	}()
}
