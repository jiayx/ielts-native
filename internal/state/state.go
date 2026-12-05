package state

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type ContrastMode string

const (
	ContrastStandard      ContrastMode = "standard"
	ContrastWhiteOnBlack  ContrastMode = "white-on-black"
	ContrastYellowOnBlack ContrastMode = "yellow-on-black"
)

type TextSizeMode string

const (
	TextSizeRegular    TextSizeMode = "regular"
	TextSizeLarge      TextSizeMode = "large"
	TextSizeExtraLarge TextSizeMode = "extra-large"
)

type ThemeMode string

const (
	ThemeLight ThemeMode = "light"
	ThemeDark  ThemeMode = "dark"
)

type DisplaySettings struct {
	Contrast ContrastMode `json:"contrast"`
	TextSize TextSizeMode `json:"textSize"`
	Theme    ThemeMode    `json:"theme,omitempty"`
}

type TypeStat struct {
	Correct int `json:"correct"`
	Total   int `json:"total"`
}

type PracticeRecord struct {
	ID          string              `json:"id"`
	TestID      string              `json:"testId"`
	Title       string              `json:"title"`
	Section     string              `json:"section"` // "reading" | "listening" | "writing" | "full"
	RawScore    int                 `json:"rawScore"`
	Total       int                 `json:"total"`
	Band        float64             `json:"band"`
	DurationSec int                 `json:"durationSec"`
	CompletedAt time.Time           `json:"completedAt"`
	ByType      map[string]TypeStat `json:"byType,omitempty"`
}

type VocabItem struct {
	ID        string    `json:"id"`
	Word      string    `json:"word"`
	Context   string    `json:"context,omitempty"`
	Note      string    `json:"note,omitempty"`
	TestID    string    `json:"testId,omitempty"`
	TestTitle string    `json:"testTitle,omitempty"`
	Mastered  bool      `json:"mastered,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type Annotation struct {
	ID          string  `json:"id"`
	ContainerID string  `json:"containerId"`
	StartOffset int     `json:"startOffset"`
	EndOffset   int     `json:"endOffset"`
	Text        string  `json:"text"`
	Note        *string `json:"note,omitempty"` // nil = simple Highlight, non-nil = Note
}

type Attempt struct {
	TestID           string         `json:"testId"`
	ListeningAnswers map[int]string `json:"listeningAnswers"`
	ReadingAnswers   map[int]string `json:"readingAnswers"`
	WritingTask1     string         `json:"writingTask1"`
	WritingTask2     string         `json:"writingTask2"`
	Annotations      []Annotation   `json:"annotations"`
	RemainingSec     map[string]int `json:"remainingSec"`
	UpdatedAt        time.Time      `json:"updatedAt"`
}

type AppState struct {
	CandidateID string             `json:"candidateId"`
	CatalogURLs []string           `json:"catalogUrls"`
	Settings    DisplaySettings    `json:"settings"`
	Attempts    map[string]Attempt `json:"attempts"`
	History     []PracticeRecord   `json:"history,omitempty"`
	Vocab       []VocabItem        `json:"vocab,omitempty"`
	filePath    string
	db          *sql.DB
}

func (s *AppState) FilePath() string {
	return s.filePath
}

func (s *AppState) DataDir() string {
	if s.filePath == "" {
		return ""
	}
	return filepath.Dir(s.filePath)
}

func (s *AppState) Close() error {
	if s.db != nil {
		err := s.db.Close()
		s.db = nil
		return err
	}
	return nil
}

func (s *AppState) ExportTo(destPath string) error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(destPath, raw, 0o644)
}

func (s *AppState) normalizeLocalTimes() {
	for k, a := range s.Attempts {
		if !a.UpdatedAt.IsZero() {
			a.UpdatedAt = a.UpdatedAt.Local()
			s.Attempts[k] = a
		}
	}
	for i := range s.History {
		if !s.History[i].CompletedAt.IsZero() {
			s.History[i].CompletedAt = s.History[i].CompletedAt.Local()
		}
	}
	for i := range s.Vocab {
		if !s.Vocab[i].CreatedAt.IsZero() {
			s.Vocab[i].CreatedAt = s.Vocab[i].CreatedAt.Local()
		}
	}
}

func (s *AppState) ImportFrom(srcPath string) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	var incoming AppState
	if err := json.Unmarshal(raw, &incoming); err != nil {
		return err
	}
	if incoming.CandidateID != "" {
		s.CandidateID = incoming.CandidateID
	}
	if incoming.CatalogURLs != nil {
		s.CatalogURLs = incoming.CatalogURLs
	}
	if incoming.Settings.Contrast != "" {
		s.Settings.Contrast = incoming.Settings.Contrast
	}
	if incoming.Settings.TextSize != "" {
		s.Settings.TextSize = incoming.Settings.TextSize
	}
	if incoming.Settings.Theme != "" {
		s.Settings.Theme = incoming.Settings.Theme
	}
	if incoming.Attempts != nil {
		s.Attempts = incoming.Attempts
	}
	if incoming.History != nil {
		s.History = incoming.History
	}
	if incoming.Vocab != nil {
		s.Vocab = incoming.Vocab
	}
	s.normalizeLocalTimes()
	return s.Save()
}

func (s *AppState) LatestRecord(testID string) *PracticeRecord {
	var best *PracticeRecord
	for i := range s.History {
		rec := &s.History[i]
		if rec.TestID == testID {
			if best == nil || rec.CompletedAt.After(best.CompletedAt) {
				best = rec
			}
		}
	}
	return best
}

func DefaultPath() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cfg, "prep9")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "prep9.db"), nil
}

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS attempts (
	test_id           TEXT PRIMARY KEY,
	listening_answers TEXT NOT NULL,
	reading_answers   TEXT NOT NULL,
	writing_task1     TEXT NOT NULL,
	writing_task2     TEXT NOT NULL,
	annotations       TEXT NOT NULL,
	remaining_sec     TEXT NOT NULL,
	updated_at        INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS practice_history (
	id           TEXT PRIMARY KEY,
	test_id      TEXT NOT NULL,
	title        TEXT NOT NULL,
	section      TEXT NOT NULL,
	raw_score    INTEGER NOT NULL,
	total        INTEGER NOT NULL,
	band         REAL NOT NULL,
	duration_sec INTEGER NOT NULL,
	completed_at INTEGER NOT NULL,
	by_type      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_history_section_time ON practice_history(section, completed_at DESC);
CREATE INDEX IF NOT EXISTS idx_history_test_id ON practice_history(test_id);

CREATE TABLE IF NOT EXISTS vocab (
	id         TEXT PRIMARY KEY,
	word       TEXT NOT NULL,
	context    TEXT NOT NULL,
	note       TEXT NOT NULL,
	test_id    TEXT NOT NULL,
	test_title TEXT NOT NULL,
	mastered   INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_vocab_mastered_time ON vocab(mastered, created_at DESC);
`

func openSQLite(dbPath string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(sqliteSchema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func Load(path string) (*AppState, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	// If a legacy .json path was explicitly passed, place SQLite beside it as prep9.db
	legacyJSON := filepath.Join(filepath.Dir(path), "state.json")
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		legacyJSON = path
		path = filepath.Join(filepath.Dir(path), "prep9.db")
	}

	s := &AppState{
		CandidateID: "IELTS-001024",
		Settings: DisplaySettings{
			Contrast: ContrastStandard,
			TextSize: TextSizeRegular,
		},
		Attempts: map[string]Attempt{},
		filePath: path,
	}

	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	s.db = db

	var metaCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM meta`).Scan(&metaCount)
	if metaCount == 0 {
		// One-time seamless migration from legacy state.json if present
		if raw, rerr := os.ReadFile(legacyJSON); rerr == nil {
			var legacy AppState
			if json.Unmarshal(raw, &legacy) == nil {
				if legacy.CandidateID != "" {
					s.CandidateID = legacy.CandidateID
				}
				if legacy.CatalogURLs != nil {
					s.CatalogURLs = legacy.CatalogURLs
				}
				if legacy.Settings.Contrast != "" {
					s.Settings.Contrast = legacy.Settings.Contrast
				}
				if legacy.Settings.TextSize != "" {
					s.Settings.TextSize = legacy.Settings.TextSize
				}
				if legacy.Settings.Theme != "" {
					s.Settings.Theme = legacy.Settings.Theme
				}
				if legacy.Attempts != nil {
					s.Attempts = legacy.Attempts
				}
				if legacy.History != nil {
					s.History = legacy.History
				}
				if legacy.Vocab != nil {
					s.Vocab = legacy.Vocab
				}
				s.normalizeLocalTimes()
				_ = s.Save()
				return s, nil
			}
		}
		return s, nil
	}

	// Load meta
	if rows, qerr := db.Query(`SELECT key, value FROM meta`); qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if rows.Scan(&k, &v) == nil {
				switch k {
				case "candidate_id":
					if v != "" {
						s.CandidateID = v
					}
				case "catalog_urls":
					_ = json.Unmarshal([]byte(v), &s.CatalogURLs)
				case "settings":
					_ = json.Unmarshal([]byte(v), &s.Settings)
				}
			}
		}
	}
	if s.Settings.Contrast == "" {
		s.Settings.Contrast = ContrastStandard
	}
	if s.Settings.TextSize == "" {
		s.Settings.TextSize = TextSizeRegular
	}

	// Load attempts
	if rows, qerr := db.Query(`SELECT test_id, listening_answers, reading_answers, writing_task1, writing_task2, annotations, remaining_sec, updated_at FROM attempts`); qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				a      Attempt
				la, ra string
				ann    string
				rem    string
				upd    int64
			)
			if rows.Scan(&a.TestID, &la, &ra, &a.WritingTask1, &a.WritingTask2, &ann, &rem, &upd) == nil {
				_ = json.Unmarshal([]byte(la), &a.ListeningAnswers)
				_ = json.Unmarshal([]byte(ra), &a.ReadingAnswers)
				_ = json.Unmarshal([]byte(ann), &a.Annotations)
				_ = json.Unmarshal([]byte(rem), &a.RemainingSec)
				a.UpdatedAt = time.Unix(0, upd)
				s.Attempts[a.TestID] = a
			}
		}
	}

	// Load practice history (newest first)
	if rows, qerr := db.Query(`SELECT id, test_id, title, section, raw_score, total, band, duration_sec, completed_at, by_type FROM practice_history ORDER BY completed_at DESC`); qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				rec PracticeRecord
				ts  int64
				bt  string
			)
			if rows.Scan(&rec.ID, &rec.TestID, &rec.Title, &rec.Section, &rec.RawScore, &rec.Total, &rec.Band, &rec.DurationSec, &ts, &bt) == nil {
				rec.CompletedAt = time.Unix(0, ts)
				if bt != "" && bt != "null" && bt != "{}" {
					_ = json.Unmarshal([]byte(bt), &rec.ByType)
				}
				s.History = append(s.History, rec)
			}
		}
	}

	// Load vocab (newest first)
	if rows, qerr := db.Query(`SELECT id, word, context, note, test_id, test_title, mastered, created_at FROM vocab ORDER BY created_at DESC`); qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				v        VocabItem
				mastered int
				ts       int64
			)
			if rows.Scan(&v.ID, &v.Word, &v.Context, &v.Note, &v.TestID, &v.TestTitle, &mastered, &ts) == nil {
				v.Mastered = mastered != 0
				v.CreatedAt = time.Unix(0, ts)
				s.Vocab = append(s.Vocab, v)
			}
		}
	}

	return s, nil
}

func mustJSON(v any, fallback string) string {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func (s *AppState) Save() error {
	if s.filePath == "" {
		return nil
	}
	if s.db == nil {
		db, err := openSQLite(s.filePath)
		if err != nil {
			return err
		}
		s.db = db
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Meta
	metaPairs := [][2]string{
		{"schema_version", "1"},
		{"candidate_id", s.CandidateID},
		{"catalog_urls", mustJSON(s.CatalogURLs, "[]")},
		{"settings", mustJSON(s.Settings, "{}")},
	}
	for _, kv := range metaPairs {
		if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, kv[0], kv[1]); err != nil {
			return err
		}
	}

	// 2. Attempts
	if _, err := tx.Exec(`DELETE FROM attempts`); err != nil {
		return err
	}
	for testID, a := range s.Attempts {
		if a.TestID == "" {
			a.TestID = testID
		}
		if _, err := tx.Exec(
			`INSERT INTO attempts(test_id, listening_answers, reading_answers, writing_task1, writing_task2, annotations, remaining_sec, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
			a.TestID,
			mustJSON(a.ListeningAnswers, "{}"),
			mustJSON(a.ReadingAnswers, "{}"),
			a.WritingTask1,
			a.WritingTask2,
			mustJSON(a.Annotations, "[]"),
			mustJSON(a.RemainingSec, "{}"),
			a.UpdatedAt.UnixNano(),
		); err != nil {
			return err
		}
	}

	// 3. Practice History
	if _, err := tx.Exec(`DELETE FROM practice_history`); err != nil {
		return err
	}
	for _, rec := range s.History {
		if _, err := tx.Exec(
			`INSERT INTO practice_history(id, test_id, title, section, raw_score, total, band, duration_sec, completed_at, by_type) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.TestID, rec.Title, rec.Section, rec.RawScore, rec.Total, rec.Band, rec.DurationSec, rec.CompletedAt.UnixNano(), mustJSON(rec.ByType, "{}"),
		); err != nil {
			return err
		}
	}

	// 4. Vocab
	if _, err := tx.Exec(`DELETE FROM vocab`); err != nil {
		return err
	}
	for _, v := range s.Vocab {
		m := 0
		if v.Mastered {
			m = 1
		}
		if _, err := tx.Exec(
			`INSERT INTO vocab(id, word, context, note, test_id, test_title, mastered, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
			v.ID, v.Word, v.Context, v.Note, v.TestID, v.TestTitle, m, v.CreatedAt.UnixNano(),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *AppState) GetOrCreateAttempt(testID string) *Attempt {
	return s.GetOrCreateAttemptWithDurations(testID, 30*60, 60*60, 60*60)
}

func (s *AppState) GetOrCreateAttemptWithDurations(testID string, listeningSec, readingSec, writingSec int) *Attempt {
	if listeningSec <= 0 {
		listeningSec = 30 * 60
	}
	if readingSec <= 0 {
		readingSec = 60 * 60
	}
	if writingSec <= 0 {
		writingSec = 60 * 60
	}
	a, ok := s.Attempts[testID]
	if !ok {
		a = Attempt{
			TestID:           testID,
			ListeningAnswers: map[int]string{},
			ReadingAnswers:   map[int]string{},
			RemainingSec: map[string]int{
				"listening": listeningSec,
				"reading":   readingSec,
				"writing":   writingSec,
			},
			UpdatedAt: time.Now(),
		}
		s.Attempts[testID] = a
	}
	if a.ListeningAnswers == nil {
		a.ListeningAnswers = map[int]string{}
	}
	if a.ReadingAnswers == nil {
		a.ReadingAnswers = map[int]string{}
	}
	if a.RemainingSec == nil {
		a.RemainingSec = map[string]int{"listening": listeningSec, "reading": readingSec, "writing": writingSec}
	}
	s.Attempts[testID] = a
	ret := s.Attempts[testID]
	return &ret
}

func (s *AppState) ResetAttempt(testID string) error {
	delete(s.Attempts, testID)
	return s.Save()
}
