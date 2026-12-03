package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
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

func (s *AppState) ExportTo(destPath string) error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(destPath, raw, 0o644)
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
	return filepath.Join(dir, "state.json"), nil
}

func Load(path string) (*AppState, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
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
	raw, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(raw, s)
		if s.Attempts == nil {
			s.Attempts = map[string]Attempt{}
		}
		if s.Settings.Contrast == "" {
			s.Settings.Contrast = ContrastStandard
		}
		if s.Settings.TextSize == "" {
			s.Settings.TextSize = TextSizeRegular
		}
	}
	s.filePath = path
	return s, nil
}

func (s *AppState) Save() error {
	if s.filePath == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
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
