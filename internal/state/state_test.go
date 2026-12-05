package state

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteRoundTrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "prep9.db")

	st, err := Load(dbPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	st.CandidateID = "IELTS-888888"
	st.CatalogURLs = []string{"https://example.com/catalog.json"}
	st.Settings = DisplaySettings{
		Contrast: ContrastWhiteOnBlack,
		TextSize: TextSizeLarge,
		Theme:    ThemeDark,
	}
	st.Attempts["cam15-t1"] = Attempt{
		TestID:           "cam15-t1",
		ListeningAnswers: map[int]string{1: "Jamieson"},
		ReadingAnswers:   map[int]string{1: "TRUE"},
		WritingTask1:     "Sample essay",
		RemainingSec:     map[string]int{"reading": 3200},
		UpdatedAt:        time.Now().Truncate(time.Millisecond),
	}
	st.History = []PracticeRecord{
		{
			ID:          "rec-1",
			TestID:      "cam15-t1",
			Title:       "Cambridge 15 Test 1",
			Section:     "reading",
			RawScore:    34,
			Total:       40,
			Band:        7.5,
			DurationSec: 2800,
			CompletedAt: time.Now().Add(-time.Hour).Truncate(time.Millisecond),
			ByType:      map[string]TypeStat{"tfng": {Correct: 8, Total: 10}},
		},
	}
	st.Vocab = []VocabItem{
		{
			ID:        "voc-1",
			Word:      "disinfectant",
			Context:   "widely used to make a disinfectant.",
			Note:      "消毒剂",
			TestID:    "cam15-t1",
			TestTitle: "Cambridge 15 Test 1",
			Mastered:  true,
			CreatedAt: time.Now().Truncate(time.Millisecond),
		},
	}
	if err := st.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	_ = st.Close()

	st2, err := Load(dbPath)
	if err != nil {
		t.Fatalf("re-Load failed: %v", err)
	}
	defer st2.Close()

	if st2.CandidateID != "IELTS-888888" || st2.Settings.Theme != ThemeDark {
		t.Fatalf("SQLite settings mismatch: %+v", st2)
	}
	if st2.Attempts["cam15-t1"].ReadingAnswers[1] != "TRUE" {
		t.Fatalf("SQLite attempts mismatch: %+v", st2.Attempts)
	}
	if len(st2.History) != 1 || st2.History[0].ByType["tfng"].Correct != 8 {
		t.Fatalf("SQLite history mismatch: %+v", st2.History)
	}
	if len(st2.Vocab) != 1 || !st2.Vocab[0].Mastered || st2.Vocab[0].Note != "消毒剂" {
		t.Fatalf("SQLite vocab mismatch: %+v", st2.Vocab)
	}
}
