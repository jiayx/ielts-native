package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteRoundTripAndLegacyMigration(t *testing.T) {
	dir := t.TempDir()

	// 1. Seed a legacy state.json
	legacy := AppState{
		CandidateID: "IELTS-888888",
		CatalogURLs: []string{"https://example.com/catalog.json"},
		Settings: DisplaySettings{
			Contrast: ContrastWhiteOnBlack,
			TextSize: TextSizeLarge,
			Theme:    ThemeDark,
		},
		Attempts: map[string]Attempt{
			"cam15-t1": {
				TestID:           "cam15-t1",
				ListeningAnswers: map[int]string{1: "Jamieson"},
				ReadingAnswers:   map[int]string{1: "TRUE"},
				WritingTask1:     "Sample essay",
				RemainingSec:     map[string]int{"reading": 3200},
				UpdatedAt:        time.Now().Truncate(time.Millisecond),
			},
		},
		History: []PracticeRecord{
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
		},
		Vocab: []VocabItem{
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
		},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Load prep9.db — should automatically migrate legacy state.json
	dbPath := filepath.Join(dir, "prep9.db")
	st, err := Load(dbPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if st.CandidateID != "IELTS-888888" || st.Settings.Theme != ThemeDark {
		t.Fatalf("migration missed settings: %+v", st)
	}
	if len(st.History) != 1 || st.History[0].ByType["tfng"].Correct != 8 {
		t.Fatalf("migration missed history: %+v", st.History)
	}
	if len(st.Vocab) != 1 || !st.Vocab[0].Mastered || st.Vocab[0].Word != "disinfectant" {
		t.Fatalf("migration missed vocab: %+v", st.Vocab)
	}
	_ = st.Close()

	// 3. Delete legacy state.json and re-open prep9.db to verify SQLite persistence
	_ = os.Remove(filepath.Join(dir, "state.json"))
	st2, err := Load(dbPath)
	if err != nil {
		t.Fatalf("re-Load failed: %v", err)
	}
	defer st2.Close()

	if st2.CandidateID != "IELTS-888888" || st2.Attempts["cam15-t1"].ReadingAnswers[1] != "TRUE" {
		t.Fatalf("SQLite reload mismatch: %+v", st2)
	}
	if len(st2.Vocab) != 1 || st2.Vocab[0].Note != "消毒剂" {
		t.Fatalf("SQLite vocab reload mismatch: %+v", st2.Vocab)
	}
}
