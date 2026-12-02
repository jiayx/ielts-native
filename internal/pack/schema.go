package pack

import "time"

// SchemaVersion is the current supported pack & catalog schema version.
const SchemaVersion = 1

// Catalog represents a remote store index (catalog.json) listing downloadable packs.
type Catalog struct {
	SchemaVersion int            `json:"schemaVersion"`
	SourceName    string         `json:"sourceName"`
	UpdatedAt     string         `json:"updatedAt,omitempty"`
	Packs         []CatalogEntry `json:"packs"`
}

// CatalogEntry describes a single downloadable .zip pack in a catalog.
type CatalogEntry struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"` // "full-test" | "reading-pack" | "listening-pack"
	Book        string            `json:"book"`
	TestNumber  int               `json:"testNumber,omitempty"`
	Title       string            `json:"title"`
	Year        int               `json:"year,omitempty"`
	Version     string            `json:"version"`
	SizeBytes   int64             `json:"sizeBytes,omitempty"`
	SHA256      string            `json:"sha256,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Facets      map[string]string `json:"facets,omitempty"` // Generic filterable key-value attributes (e.g. Part, Frequency, Month)
	DownloadURL string            `json:"downloadUrl"`
}

// Manifest is stored at the root of every .zip pack as manifest.json.
type Manifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	ID            string            `json:"id"`
	Kind          string            `json:"kind"`
	Book          string            `json:"book"`
	TestNumber    int               `json:"testNumber,omitempty"`
	Title         string            `json:"title"`
	Year          int               `json:"year,omitempty"`
	Version       string            `json:"version"`
	Tags          []string          `json:"tags,omitempty"`
	Facets        map[string]string `json:"facets,omitempty"`
}

// InstalledPack represents a pack extracted into local app storage.
type InstalledPack struct {
	Manifest       Manifest
	Dir            string
	SizeOnDisk     int64
	InstalledAt    time.Time
	ListeningQNums map[int]bool
	ReadingQNums   map[int]bool
}

// IeltsTest mirrors the structured IELTS test JSON (test.json inside a pack).
type IeltsTest struct {
	ID         string           `json:"id"`
	Book       string           `json:"book"`
	TestNumber int              `json:"testNumber"`
	Title      string           `json:"title"`
	Year       int              `json:"year"`
	Tags       []string         `json:"tags,omitempty"`
	Listening  ListeningSection `json:"listening"`
	Reading    ReadingSection   `json:"reading"`
	Writing    WritingSection   `json:"writing"`
}

type ListeningSection struct {
	DurationMinutes int             `json:"durationMinutes"`
	Parts           []ListeningPart `json:"parts"`
}

type ListeningPart struct {
	PartNumber int              `json:"partNumber"`
	Title      string           `json:"title"`
	Context    string           `json:"context"`
	AudioURL   string           `json:"audioUrl,omitempty"` // pack-relative e.g. "audio/p1.mp3"
	Transcript []TranscriptLine `json:"transcript"`
	Groups     []QuestionGroup  `json:"groups"`
}

type TranscriptLine struct {
	Speaker string `json:"speaker"`
	Voice   string `json:"voice"` // "male" | "female"
	Text    string `json:"text"`
}

type ReadingSection struct {
	DurationMinutes int              `json:"durationMinutes"`
	Passages        []ReadingPassage `json:"passages"`
}

type ReadingPassage struct {
	PartNumber int             `json:"partNumber"`
	Title      string          `json:"title"`
	Subtitle   string          `json:"subtitle,omitempty"`
	TimeAdvice string          `json:"timeAdvice"`
	Paragraphs []Paragraph     `json:"paragraphs"`
	Groups     []QuestionGroup `json:"groups"`
}

type Paragraph struct {
	Label string `json:"label,omitempty"`
	Text  string `json:"text"`
}

type QuestionGroup struct {
	ID           string         `json:"id"`
	Title        string         `json:"title,omitempty"`
	Instruction  string         `json:"instruction"`
	WordLimit    string         `json:"wordLimit,omitempty"`
	Layout       string         `json:"layout,omitempty"` // "notes" | "table" | "matrix" | "drag-match" | ""
	AllowReuse   bool           `json:"allowReuse,omitempty"`
	ImageURL     string         `json:"imageUrl,omitempty"`
	ImageCaption string         `json:"imageCaption,omitempty"`
	ReferenceBox *ReferenceBox  `json:"referenceBox,omitempty"`
	NotesBlocks  []NotesBlock   `json:"notesBlocks,omitempty"`
	TableData    *TableData     `json:"tableData,omitempty"`
	Questions    []ExamQuestion `json:"questions"`
}

type ReferenceBox struct {
	Title string          `json:"title"`
	Items []ReferenceItem `json:"items"`
}

type ReferenceItem struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type NotesBlock struct {
	Heading string   `json:"heading,omitempty"`
	Bullets []string `json:"bullets"`
}

type TableData struct {
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

type ExamQuestion struct {
	Number      int              `json:"number"`
	Type        string           `json:"type"` // "fill" | "tfng" | "ynng" | "mcq" | "multi" | "match"
	Prefix      string           `json:"prefix,omitempty"`
	Prompt      string           `json:"prompt"`
	Options     []QuestionOption `json:"options,omitempty"`
	Answers     []string         `json:"answers"`
	Explanation string           `json:"explanation,omitempty"`
}

type QuestionOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type WritingSection struct {
	DurationMinutes int          `json:"durationMinutes"`
	Task1           WritingTask1 `json:"task1"`
	Task2           WritingTask2 `json:"task2"`
}

type WritingTask1 struct {
	Title              string        `json:"title"`
	Instruction        string        `json:"instruction"`
	RecommendedMinutes int           `json:"recommendedMinutes"`
	MinWords           int           `json:"minWords"`
	Visual             WritingVisual `json:"visual"`
	SampleAnswer       string        `json:"sampleAnswer,omitempty"`
	SampleNotes        []string      `json:"sampleNotes,omitempty"`
}

type WritingVisual struct {
	Kind     string `json:"kind"` // "image" | "bar" | "line" | "pie" | "table" | "process"
	Title    string `json:"title,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
	Caption  string `json:"caption,omitempty"`
}

type WritingTask2 struct {
	Title              string   `json:"title"`
	Prompt             string   `json:"prompt"`
	Instruction        string   `json:"instruction"`
	RecommendedMinutes int      `json:"recommendedMinutes"`
	MinWords           int      `json:"minWords"`
	SampleAnswer       string   `json:"sampleAnswer,omitempty"`
	SampleNotes        []string `json:"sampleNotes,omitempty"`
}

// WordTiming is [startSec, endSec] in seconds.
type WordTiming [2]float64

// AlignedLineTiming holds Whisper word-level timestamps for one transcript line.
type AlignedLineTiming struct {
	Start float64      `json:"s"`
	End   float64      `json:"e"`
	Words []WordTiming `json:"w"`
}

// TestTimings maps partNumber ("1".."4") -> line timings matching transcript[] 1:1.
type TestTimings map[string][]AlignedLineTiming
