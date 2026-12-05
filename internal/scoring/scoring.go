package scoring

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/jiayx/prep9/internal/pack"
)

type QuestionResult struct {
	Number         int
	Type           string
	Prompt         string
	Options        []pack.QuestionOption
	UserAnswer     string
	CorrectAnswers []string
	IsCorrect      bool
	Explanation    string
}

func resolveQuestionPrompt(g pack.QuestionGroup, q pack.ExamQuestion) string {
	if p := strings.TrimSpace(q.Prompt); p != "" {
		return p
	}
	tok := fmt.Sprintf("{{%d}}", q.Number)
	for _, blk := range g.NotesBlocks {
		if strings.Contains(blk.Heading, tok) {
			return strings.ReplaceAll(blk.Heading, tok, "_____")
		}
		for _, b := range blk.Bullets {
			if strings.Contains(b, tok) {
				return strings.ReplaceAll(b, tok, "_____")
			}
		}
	}
	if g.TableData != nil {
		for _, row := range g.TableData.Rows {
			for _, cell := range row {
				if strings.Contains(cell, tok) {
					return strings.ReplaceAll(cell, tok, "_____")
				}
			}
		}
	}
	return g.Title
}

type SectionScore struct {
	RawScore int
	Total    int
	Band     float64
	Details  []QuestionResult
}

var spaceRe = regexp.MustCompile(`\s+`)

func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, ".,;:!?\"'()[]")
	s = spaceRe.ReplaceAllString(s, " ")
	return s
}

func normalizeMulti(s string) string {
	parts := strings.Split(s, ",")
	var clean []string
	for _, p := range parts {
		if t := normalize(p); t != "" {
			clean = append(clean, t)
		}
	}
	sort.Strings(clean)
	return strings.Join(clean, ",")
}

func isCorrect(q pack.ExamQuestion, userAns string) bool {
	u := strings.TrimSpace(userAns)
	if u == "" {
		return false
	}
	if q.Type == "multi" {
		want := make([]string, 0, len(q.Answers))
		for _, a := range q.Answers {
			want = append(want, normalize(a))
		}
		sort.Strings(want)
		return normalizeMulti(u) == strings.Join(want, ",")
	}
	nu := normalize(u)
	for _, ans := range q.Answers {
		if nu == normalize(ans) {
			return true
		}
	}
	return false
}

func sortedNormAnswers(ans []string) []string {
	out := make([]string, 0, len(ans))
	for _, a := range ans {
		if na := normalize(a); na != "" {
			out = append(out, na)
		}
	}
	sort.Strings(out)
	return out
}

func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// IsSharedMultiGroup reports whether g is an Official IELTS "Choose TWO/THREE letters"
// multi-select group where N>=2 questions share a single option list and are graded as
// an order-independent set (e.g. Questions 21 and 22, or Questions 11-13).
// Supports both encodings:
//   - Pattern A: q.Type == "multi" with 1 answer per question (e.g. Q21=["B"], Q22=["D"])
//   - Pattern B: q.Type in ("mcq","multi") where every question carries the same N-answer set (e.g. Q21=["B","D"], Q22=["B","D"])
func IsSharedMultiGroup(g pack.QuestionGroup) bool {
	n := len(g.Questions)
	if n < 2 {
		return false
	}
	baseOpts := g.Questions[0].Options
	if len(baseOpts) < 2 {
		return false
	}
	for _, q := range g.Questions {
		if (q.Type != "multi" && q.Type != "mcq") || len(q.Options) != len(baseOpts) {
			return false
		}
		for i := range baseOpts {
			if q.Options[i].Value != baseOpts[i].Value {
				return false
			}
		}
	}

	// Pattern A: all "multi" with <=1 answer each
	allSingleMulti := true
	for _, q := range g.Questions {
		if q.Type != "multi" || len(q.Answers) > 1 {
			allSingleMulti = false
			break
		}
	}
	if allSingleMulti {
		return true
	}

	// Pattern B: all questions carry the identical N-answer set (e.g. Listening Q21-22 with ["B","D"] on both)
	baseAns := sortedNormAnswers(g.Questions[0].Answers)
	if len(baseAns) == n {
		for _, q := range g.Questions[1:] {
			if !sameStringSlice(sortedNormAnswers(q.Answers), baseAns) {
				return false
			}
		}
		return true
	}
	return false
}

func resolveQuestionOptions(g pack.QuestionGroup, q pack.ExamQuestion) []pack.QuestionOption {
	if g.ReferenceBox == nil || len(g.ReferenceBox.Items) == 0 {
		return q.Options
	}
	refLabels := make(map[string]string, len(g.ReferenceBox.Items))
	for _, it := range g.ReferenceBox.Items {
		if k := strings.TrimSpace(it.Key); k != "" && strings.TrimSpace(it.Text) != "" {
			refLabels[strings.ToLower(k)] = strings.TrimSpace(it.Text)
		}
	}
	if len(refLabels) == 0 {
		return q.Options
	}

	if len(q.Options) == 0 {
		out := make([]pack.QuestionOption, 0, len(g.ReferenceBox.Items))
		for _, it := range g.ReferenceBox.Items {
			out = append(out, pack.QuestionOption{Value: it.Key, Label: it.Text})
		}
		return out
	}

	out := make([]pack.QuestionOption, len(q.Options))
	for i, o := range q.Options {
		out[i] = o
		lbl := strings.TrimSpace(o.Label)
		val := strings.TrimSpace(o.Value)
		if lbl == "" || strings.EqualFold(lbl, val) {
			if desc, ok := refLabels[strings.ToLower(val)]; ok {
				out[i].Label = desc
			}
		}
	}
	return out
}

func scoreGroup(g pack.QuestionGroup, answers map[int]string) ([]QuestionResult, int) {
	details := make([]QuestionResult, 0, len(g.Questions))
	correct := 0
	if IsSharedMultiGroup(g) {
		wantPool := map[string]int{}
		baseAns := sortedNormAnswers(g.Questions[0].Answers)
		if len(baseAns) == len(g.Questions) {
			// Pattern B: shared N-answer set duplicated on each question -> 1 credit per distinct answer
			for _, a := range baseAns {
				wantPool[a]++
			}
		} else {
			// Pattern A: 1 answer per question
			for _, q := range g.Questions {
				for _, a := range q.Answers {
					if na := normalize(a); na != "" {
						wantPool[na]++
					}
				}
			}
		}
		for _, q := range g.Questions {
			ua := answers[q.Number]
			nu := normalize(ua)
			ok := false
			if nu != "" && wantPool[nu] > 0 {
				ok = true
				wantPool[nu]--
				correct++
			}
			details = append(details, QuestionResult{
				Number:         q.Number,
				Type:           q.Type,
				Prompt:         resolveQuestionPrompt(g, q),
				Options:        resolveQuestionOptions(g, q),
				UserAnswer:     ua,
				CorrectAnswers: q.Answers,
				IsCorrect:      ok,
				Explanation:    q.Explanation,
			})
		}
		return details, correct
	}

	for _, q := range g.Questions {
		ua := answers[q.Number]
		ok := isCorrect(q, ua)
		if ok {
			correct++
		}
		details = append(details, QuestionResult{
			Number:         q.Number,
			Type:           q.Type,
			Prompt:         resolveQuestionPrompt(g, q),
			Options:        resolveQuestionOptions(g, q),
			UserAnswer:     ua,
			CorrectAnswers: q.Answers,
			IsCorrect:      ok,
			Explanation:    q.Explanation,
		})
	}
	return details, correct
}

func ScoreListening(t *pack.IeltsTest, answers map[int]string) SectionScore {
	var details []QuestionResult
	correct := 0
	for _, p := range t.Listening.Parts {
		for _, g := range p.Groups {
			gd, gc := scoreGroup(g, answers)
			details = append(details, gd...)
			correct += gc
		}
	}
	return SectionScore{
		RawScore: correct,
		Total:    len(details),
		Band:     ListeningBand(correct),
		Details:  details,
	}
}

func ScoreReading(t *pack.IeltsTest, answers map[int]string) SectionScore {
	var details []QuestionResult
	correct := 0
	for _, p := range t.Reading.Passages {
		for _, g := range p.Groups {
			gd, gc := scoreGroup(g, answers)
			details = append(details, gd...)
			correct += gc
		}
	}
	return SectionScore{
		RawScore: correct,
		Total:    len(details),
		Band:     ReadingBand(correct),
		Details:  details,
	}
}

func ListeningBand(raw int) float64 {
	switch {
	case raw >= 39:
		return 9.0
	case raw >= 37:
		return 8.5
	case raw >= 35:
		return 8.0
	case raw >= 32:
		return 7.5
	case raw >= 30:
		return 7.0
	case raw >= 26:
		return 6.5
	case raw >= 23:
		return 6.0
	case raw >= 18:
		return 5.5
	case raw >= 16:
		return 5.0
	case raw >= 13:
		return 4.5
	case raw >= 10:
		return 4.0
	case raw >= 6:
		return 3.5
	case raw >= 4:
		return 3.0
	case raw >= 2:
		return 2.0
	case raw >= 1:
		return 1.0
	default:
		return 0.0
	}
}

func ReadingBand(raw int) float64 {
	switch {
	case raw >= 39:
		return 9.0
	case raw >= 37:
		return 8.5
	case raw >= 35:
		return 8.0
	case raw >= 33:
		return 7.5
	case raw >= 30:
		return 7.0
	case raw >= 27:
		return 6.5
	case raw >= 23:
		return 6.0
	case raw >= 19:
		return 5.5
	case raw >= 15:
		return 5.0
	case raw >= 13:
		return 4.5
	case raw >= 10:
		return 4.0
	case raw >= 8:
		return 3.5
	case raw >= 6:
		return 3.0
	case raw >= 4:
		return 2.5
	case raw >= 2:
		return 2.0
	case raw >= 1:
		return 1.0
	default:
		return 0.0
	}
}

func CountWords(s string) int {
	return len(strings.Fields(s))
}
