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

type DisplaySettings struct {
	Contrast ContrastMode `json:"contrast"`
	TextSize TextSizeMode `json:"textSize"`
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
	filePath    string
}

func DefaultPath() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cfg, "ielts-native")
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
