package app

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/scoring"
)

var keywordStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "of": true, "to": true,
	"in": true, "on": true, "at": true, "for": true, "by": true, "with": true, "from": true,
	"is": true, "are": true, "was": true, "were": true, "be": true, "it": true, "as": true,
	"true": true, "false": true, "yes": true, "no": true, "not": true, "given": true,
}

func normalizeKeywordToken(s string) string {
	s = strings.ToLower(strings.Trim(s, ".,;:!?\"'()[]{}—–-"))
	return s
}

func collectAnswerKeywords(details []scoring.QuestionResult, startQ, endQ int) map[string]bool {
	kw := map[string]bool{}
	for _, d := range details {
		if d.Number < startQ || d.Number > endQ {
			continue
		}
		for _, ans := range d.CorrectAnswers {
			// Skip bare option letters like "A", "B", "C", "i", "ii"
			trimmed := strings.TrimSpace(ans)
			if len(trimmed) <= 2 && !isDigits(trimmed) {
				continue
			}
			for _, tok := range strings.Fields(trimmed) {
				n := normalizeKeywordToken(tok)
				if len(n) >= 2 && !keywordStopWords[n] {
					kw[n] = true
				}
			}
		}
	}
	return kw
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

var (
	quoteEllipsisRe     = regexp.MustCompile(`(?:\.{3,}|…+)`)
	inlineQuoteRe       = regexp.MustCompile(`[“"]([^”"\n]{6,420})[”"]|‘([^’\n]{6,420})’`)
	parenEnglishQuoteRe = regexp.MustCompile(`[（(]([A-Za-z][A-Za-z0-9 ,.;:'’\-–—$%]{10,160})[）)]`)
	paraLetterRefRe     = regexp.MustCompile(`(?i)(?:Paragraph\s+([A-Z])\b|\b([A-Z])\s*段)`)
	paraNumRefRe        = regexp.MustCompile(`第\s*([0-9一二三四五六七八九十]+)\s*段`)
)

type evidenceQuote struct {
	QNum       int
	Text       string
	ParaHint   int // 0-based preferred paragraph index, or -1 if unspecified
	IsShortRef bool
}

type evidenceMatch struct {
	QNum  int
	Start int // rune offset in paragraph text
	End   int // rune offset in paragraph text
}

type reviewHitRange struct {
	QNum       int
	UTF16Start int
	UTF16End   int
}

func chineseNumToInt(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	digits := map[rune]int{'一': 1, '二': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	runes := []rune(s)
	if len(runes) == 1 {
		if runes[0] == '十' {
			return 10
		}
		return digits[runes[0]]
	}
	if len(runes) == 2 && runes[0] == '十' {
		return 10 + digits[runes[1]]
	}
	if len(runes) == 2 && runes[1] == '十' {
		return digits[runes[0]] * 10
	}
	if len(runes) == 3 && runes[1] == '十' {
		return digits[runes[0]]*10 + digits[runes[2]]
	}
	return 0
}

// resolveParagraphHint infers a 0-based paragraph index from text like "Paragraph B", "E 段", or "第6段"/"第三段".
func resolveParagraphHint(text string, paragraphs []pack.Paragraph) int {
	if len(paragraphs) == 0 || text == "" {
		return -1
	}
	if m := paraLetterRefRe.FindStringSubmatch(text); m != nil {
		lbl := m[1]
		if lbl == "" {
			lbl = m[2]
		}
		lbl = strings.ToUpper(strings.TrimSpace(lbl))
		for i, p := range paragraphs {
			if strings.EqualFold(strings.TrimSpace(p.Label), lbl) {
				return i
			}
		}
		// Fallback: A -> 0, B -> 1, ... if paragraph labels aren't explicitly set
		if len(lbl) == 1 && lbl[0] >= 'A' && lbl[0] <= 'Z' {
			idx := int(lbl[0] - 'A')
			if idx < len(paragraphs) {
				return idx
			}
		}
	}
	if m := paraNumRefRe.FindStringSubmatch(text); m != nil {
		n := chineseNumToInt(m[1])
		if n >= 1 && n <= len(paragraphs) {
			return n - 1
		}
	}
	return -1
}

func isEnglishSegment(s string) bool {
	letters := 0
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			letters++
		}
	}
	return letters >= 6
}

func collectEvidenceQuotes(details []scoring.QuestionResult, startQ, endQ int, paragraphs []pack.Paragraph) ([]evidenceQuote, map[int]int) {
	var quotes []evidenceQuote
	qParaHint := map[int]int{}

	for _, d := range details {
		if d.Number < startQ || d.Number > endQ {
			continue
		}
		hint := resolveParagraphHint(d.Prompt, paragraphs)
		if hint < 0 && strings.TrimSpace(d.Explanation) != "" {
			hint = resolveParagraphHint(d.Explanation, paragraphs)
		}
		if hint >= 0 {
			qParaHint[d.Number] = hint
		}
		if strings.TrimSpace(d.Explanation) == "" {
			continue
		}

		sections := parseExplanationSections(d.Explanation)
		foundExplicit := false

		// Tier 1: Explicit 原文 / Evidence sections
		for _, sec := range sections {
			if sec.Kind != "quote" {
				continue
			}
			for _, seg := range quoteEllipsisRe.Split(sec.Content, -1) {
				seg = strings.TrimSpace(seg)
				if isEnglishSegment(seg) && len(seg) >= 12 {
					quotes = append(quotes, evidenceQuote{QNum: d.Number, Text: seg, ParaHint: hint})
					foundExplicit = true
				}
			}
		}

		// Tier 2: Inline quoted English phrases/sentences inside 解析 / Explanation / plain text
		if !foundExplicit {
			seen := map[string]bool{}
			addInline := func(rawSeg string, isShort bool) {
				for _, seg := range quoteEllipsisRe.Split(rawSeg, -1) {
					seg = strings.TrimSpace(seg)
					if !isEnglishSegment(seg) || len(seg) < 6 {
						continue
					}
					// Skip bare option labels or short 1-word non-specific tokens unless scoped to a paragraph
					words := strings.Fields(seg)
					if len(words) < 2 && hint < 0 {
						continue
					}
					key := strings.ToLower(seg)
					if seen[key] {
						continue
					}
					seen[key] = true
					quotes = append(quotes, evidenceQuote{
						QNum:       d.Number,
						Text:       seg,
						ParaHint:   hint,
						IsShortRef: isShort || len(words) <= 2,
					})
				}
			}
			for _, sec := range sections {
				if sec.Kind != "analysis" && sec.Kind != "plain" {
					continue
				}
				for _, m := range inlineQuoteRe.FindAllStringSubmatch(sec.Content, -1) {
					seg := m[1]
					if seg == "" {
						seg = m[2]
					}
					addInline(seg, false)
				}
				for _, m := range parenEnglishQuoteRe.FindAllStringSubmatch(sec.Content, -1) {
					if len(strings.Fields(m[1])) >= 2 {
						addInline(m[1], true)
					}
				}
			}
		}
	}
	return quotes, qParaHint
}

// normalizeForMatch lowercases text, collapses punctuation/whitespace to single spaces,
// and returns the normalized string alongside a rune-index map back to the original runes.
func normalizeForMatch(runes []rune) (string, []int) {
	var b strings.Builder
	idxMap := make([]int, 0, len(runes))
	lastSpace := true
	for i, r := range runes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
			idxMap = append(idxMap, i)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			idxMap = append(idxMap, i)
			lastSpace = true
		}
	}
	s := b.String()
	if strings.HasSuffix(s, " ") {
		s = s[:len(s)-1]
		idxMap = idxMap[:len(idxMap)-1]
	}
	return s, idxMap
}

func findParagraphEvidenceMatches(paraIdx int, text string, quotes []evidenceQuote) ([]evidenceMatch, []int) {
	if len(quotes) == 0 || text == "" {
		return nil, nil
	}
	runes := []rune(text)
	normText, idxMap := normalizeForMatch(runes)
	if len(normText) == 0 {
		return nil, nil
	}
	var matches []evidenceMatch
	qSet := map[int]bool{}
	for _, q := range quotes {
		// Respect paragraph hint for short inline quotes so e.g. "appeared in" only highlights in the referenced paragraph
		if q.ParaHint >= 0 && q.IsShortRef && q.ParaHint != paraIdx {
			continue
		}
		normQ, _ := normalizeForMatch([]rune(q.Text))
		minLen := 10
		if q.ParaHint == paraIdx {
			minLen = 6
		}
		if len(normQ) < minLen {
			continue
		}
		searchFrom := 0
		for searchFrom < len(normText) {
			pos := strings.Index(normText[searchFrom:], normQ)
			if pos < 0 {
				break
			}
			byteStart := searchFrom + pos
			byteEnd := byteStart + len(normQ)
			rStartIdx := len([]rune(normText[:byteStart]))
			rEndIdx := len([]rune(normText[:byteEnd]))
			if rStartIdx < len(idxMap) && rEndIdx > rStartIdx && rEndIdx-1 < len(idxMap) {
				origS := idxMap[rStartIdx]
				origE := idxMap[rEndIdx-1] + 1
				matches = append(matches, evidenceMatch{QNum: q.QNum, Start: origS, End: origE})
				qSet[q.QNum] = true
			}
			searchFrom = byteEnd
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Start != matches[j].Start {
			return matches[i].Start < matches[j].Start
		}
		return matches[i].QNum < matches[j].QNum
	})
	qNums := make([]int, 0, len(qSet))
	for qn := range qSet {
		qNums = append(qNums, qn)
	}
	sort.Ints(qNums)
	return matches, qNums
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func buildReviewHighlightedSpans(text string, fs float32, fg ui.Color, kw map[string]bool, matches []evidenceMatch, focusQ int) ([]ui.Span, []reviewHitRange) {
	return buildReviewHighlightedSpansWithPalette(text, fs, fg, kw, matches, focusQ, WorkspacePalette{
		EvBg:      ui.Hex("#fef08a"),
		EvFg:      ui.Hex("#713f12"),
		EvFocusBg: ui.Hex("#dbeafe"),
		EvFocusFg: ui.Hex("#1e3a8a"),
		EvBadgeBg: ui.Hex("#fde68a"),
		EvBadgeFg: ui.Hex("#92400e"),
	})
}

func buildReviewHighlightedSpansWithPalette(text string, fs float32, fg ui.Color, kw map[string]bool, matches []evidenceMatch, focusQ int, wp WorkspacePalette) ([]ui.Span, []reviewHitRange) {
	if len(kw) == 0 && len(matches) == 0 {
		return []ui.Span{{Text: text, Size: fs, Color: fg}}, nil
	}
	runes := []rune(text)
	if len(runes) == 0 {
		return []ui.Span{{Text: text, Size: fs, Color: fg}}, nil
	}

	// Track per-rune question ownership (focused question wins overlaps) and keyword mask.
	qOwner := make([]int, len(runes))
	kwMask := make([]bool, len(runes))
	// Record inline [Q#] badge insertion points at the first match of each question in this paragraph.
	badgeAt := map[int][]int{}
	seenBadgeQ := map[int]bool{}
	for _, m := range matches {
		if !seenBadgeQ[m.QNum] && m.Start >= 0 && m.Start < len(runes) {
			seenBadgeQ[m.QNum] = true
			badgeAt[m.Start] = append(badgeAt[m.Start], m.QNum)
		}
		for k := m.Start; k < m.End && k < len(runes); k++ {
			if qOwner[k] == 0 || m.QNum == focusQ {
				qOwner[k] = m.QNum
			}
		}
	}

	if len(kw) > 0 {
		i := 0
		for i < len(runes) {
			for i < len(runes) && unicode.IsSpace(runes[i]) {
				i++
			}
			ws := i
			for i < len(runes) && !unicode.IsSpace(runes[i]) {
				i++
			}
			we := i
			if we > ws && kw[normalizeKeywordToken(string(runes[ws:we]))] {
				for k := ws; k < we; k++ {
					kwMask[k] = true
				}
			}
		}
	}

	spans := make([]ui.Span, 0, 24)
	var hits []reviewHitRange
	uPos := 0

	emitBadges := func(idx int) {
		qs := badgeAt[idx]
		if len(qs) == 0 {
			return
		}
		for _, qn := range qs {
			tag := fmt.Sprintf(" Q%d ", qn)
			sp := ui.Span{
				Text:       tag,
				Size:       fs - 2.5,
				Weight:     700,
				Background: wp.EvBadgeBg,
				Color:      wp.EvBadgeFg,
				Radius:     3,
				PaddingY:   0.5,
			}
			if qn == focusQ {
				sp.Background = ui.Hex("#2563eb")
				sp.Color = ui.Hex("#ffffff")
			}
			uLen := utf16Len(tag)
			hits = append(hits, reviewHitRange{QNum: qn, UTF16Start: uPos, UTF16End: uPos + uLen})
			spans = append(spans, sp)
			uPos += uLen

			// Tiny separator space after badge
			sep := " "
			spans = append(spans, ui.Span{Text: sep, Size: fs, Color: fg})
			uPos += 1
		}
	}

	segStart := 0
	emitBadges(0)
	for i := 1; i <= len(runes); i++ {
		splitHere := i == len(runes) ||
			qOwner[i] != qOwner[segStart] ||
			kwMask[i] != kwMask[segStart] ||
			len(badgeAt[i]) > 0
		if splitHere {
			if i > segStart {
				segText := string(runes[segStart:i])
				sp := ui.Span{Text: segText, Size: fs, Color: fg}
				qn := qOwner[segStart]
				if qn > 0 {
					if qn == focusQ {
						sp.Background = wp.EvFocusBg
						sp.Color = wp.EvFocusFg
					} else {
						sp.Background = wp.EvBg
						sp.Color = wp.EvFg
					}
					sp.Radius = 2
					sp.PaddingY = 0.5
				} else if kwMask[segStart] {
					sp.Background = wp.EvBg
					sp.Color = wp.EvFg
					sp.Radius = 2
					sp.PaddingY = 0.5
				}
				uLen := utf16Len(segText)
				if qn > 0 {
					hits = append(hits, reviewHitRange{QNum: qn, UTF16Start: uPos, UTF16End: uPos + uLen})
				}
				spans = append(spans, sp)
				uPos += uLen
			}
			if i < len(runes) {
				emitBadges(i)
			}
			segStart = i
		}
	}
	return spans, hits
}

func buildKeywordHighlightedSpans(text string, fs float32, fg ui.Color, kw map[string]bool) []ui.Span {
	spans, _ := buildReviewHighlightedSpans(text, fs, fg, kw, nil, 0)
	return spans
}

type speakerStyle struct {
	bg ui.Color
	fg ui.Color
}

var speakerPalette = []speakerStyle{
	{bg: ui.Hex("#eef2ff"), fg: ui.Hex("#3730a3")}, // Indigo
	{bg: ui.Hex("#ecfdf5"), fg: ui.Hex("#047857")}, // Emerald
	{bg: ui.Hex("#fffbeb"), fg: ui.Hex("#b45309")}, // Amber
	{bg: ui.Hex("#faf5ff"), fg: ui.Hex("#7e22ce")}, // Purple
	{bg: ui.Hex("#fff1f2"), fg: ui.Hex("#be123c")}, // Rose
	{bg: ui.Hex("#ecfeff"), fg: ui.Hex("#0e7490")}, // Cyan
}

var speakerPaletteDark = []speakerStyle{
	{bg: ui.Hex("#1e2a4a"), fg: ui.Hex("#a5b4fc")}, // Indigo
	{bg: ui.Hex("#0f2e24"), fg: ui.Hex("#6ee7b7")}, // Emerald
	{bg: ui.Hex("#33250b"), fg: ui.Hex("#fcd34d")}, // Amber
	{bg: ui.Hex("#2e1a47"), fg: ui.Hex("#d8b4fe")}, // Purple
	{bg: ui.Hex("#3b1520"), fg: ui.Hex("#fda4af")}, // Rose
	{bg: ui.Hex("#0f2d38"), fg: ui.Hex("#67e8f9")}, // Cyan
}

func speakerColorMap(lines []pack.TranscriptLine, isDark bool) map[string]speakerStyle {
	pal := speakerPalette
	if isDark {
		pal = speakerPaletteDark
	}
	m := make(map[string]speakerStyle)
	idx := 0
	for _, l := range lines {
		key := strings.TrimSpace(l.Speaker)
		if key == "" {
			continue
		}
		if _, exists := m[key]; !exists {
			m[key] = pal[idx%len(pal)]
			idx++
		}
	}
	return m
}

func (a *App) viewResults(c *ui.Context) {
	if a.ActiveTest == nil {
		a.Screen = ScreenHome
		return
	}
	t := c.Theme()
	wp := workspacePalette(c)
	bar := c.TitleBar()
	att := a.activeAttempt()
	lScore := scoring.ScoreListening(a.ActiveTest, att.ListeningAnswers)
	rScore := scoring.ScoreReading(a.ActiveTest, att.ReadingAnswers)

	hasListening := len(a.ActiveTest.Listening.Parts) > 0
	hasWriting := a.ActiveTest.Writing.Task1.Instruction != "" || a.ActiveTest.Writing.Task2.Prompt != ""
	if !hasListening && a.ResultsTab == "listening" {
		a.ResultsTab = "reading"
	}

	leftPad := max(bar.Left+12, 20)
	hdrH := max(bar.Height+12, 56)

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		// Modern Native Review Header
		ui.Row(c).FillWidth().Height(hdrH).Shrink(0).Padding(0, 20, 0, leftPad).Background(t.Surface).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).AlignItems(ui.Center).Justify(ui.SpaceBetween).DragWindow().Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				if ui.Button(c.Key("res-back"), "← Library").Clicked() {
					a.Audio.Close()
					a.Screen = ScreenHome
				}
				ui.Text(c, a.ActiveTest.Title+" — Review").FontSize(15.5).Bold().TextColor(t.Text)
			})

			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				if hasListening {
					ui.Box(c).Padding(4, 11).Radius(999).Background(wp.BlueBg).Border(1, wp.BlueBdr).Children(func() {
						ui.Textf(c, "Listening %.1f (%d/%d)", lScore.Band, lScore.RawScore, lScore.Total).FontSize(12).Bold().TextColor(wp.BlueFg)
					})
				}
				ui.Box(c).Padding(4, 11).Radius(999).Background(wp.GreenBg).Border(1, wp.GreenBdr).Children(func() {
					ui.Textf(c, "Reading %d/%d", rScore.RawScore, rScore.Total).FontSize(12).Bold().TextColor(wp.GreenFg)
				})
				if a.ResultsTab == "reading" || a.ResultsTab == "listening" {
					if ui.Button(c.Key("res-exp-md"), "Export MD").Clicked() {
						if a.ResultsTab == "reading" {
							a.ExportReviewMarkdown(a.ActiveTest.Title, "reading", rScore)
						} else {
							a.ExportReviewMarkdown(a.ActiveTest.Title, "listening", lScore)
						}
					}
				}
				if a.ConfirmResetPackID == a.ActiveTest.ID {
					if ui.Button(c.Key("res-rst-cancel"), "Cancel").Clicked() {
						a.ConfirmResetPackID = ""
					}
					if ui.Button(c.Key("res-rst-ok"), "Confirm Restart").TextColor(t.Danger).Clicked() {
						if !hasListening {
							_ = a.State.ResetAttempt(a.ActiveTest.ID)
							a.ConfirmResetPackID = ""
							a.OpenTest(a.ActiveTest.ID, "reading", "single")
						} else {
							a.RestartTest(a.ActiveTest.ID)
						}
					}
				} else {
					if ui.Button(c.Key("res-rst"), "Restart Test").Clicked() {
						a.ConfirmResetPackID = a.ActiveTest.ID
					}
				}
			})
		})

		// Prominent Score & Band Conversion Banner
		ui.Row(c).FillWidth().Padding(14, 24).Background(t.Background).Gap(14).Children(func() {
			lPct := 0.0
			if lScore.Total > 0 {
				lPct = float64(lScore.RawScore) / float64(lScore.Total)
			}
			rPct := 0.0
			if rScore.Total > 0 {
				rPct = float64(rScore.RawScore) / float64(rScore.Total)
			}
			w1Words := scoring.CountWords(att.WritingTask1)
			w2Words := scoring.CountWords(att.WritingTask2)

			if hasListening {
				// Listening Score Card
				ui.Column(c).Grow(1).MinWidth(0).Padding(12, 16).Radius(10).Background(t.Surface).Border(1, t.Border).Gap(6).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "LISTENING").FontSize(11).Bold().TextColor(t.TextMuted)
						ui.Textf(c, "Band %.1f", lScore.Band).FontSize(20).Bold().TextColor(wp.BlueFg)
					})
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Textf(c, "%d / %d Correct", lScore.RawScore, lScore.Total).FontSize(13).Bold().TextColor(t.Text)
						ui.Textf(c, "%.0f%%", lPct*100).FontSize(12).TextColor(t.TextMuted)
					})
					ui.Progress(c, lPct).FillWidth()
				})
			}

			// Reading Score Card
			ui.Column(c).Grow(1).MinWidth(0).Padding(12, 16).Radius(10).Background(t.Surface).Border(1, t.Border).Gap(6).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "READING").FontSize(11).Bold().TextColor(t.TextMuted)
					if rScore.Total >= 35 {
						ui.Textf(c, "Band %.1f", rScore.Band).FontSize(20).Bold().TextColor(wp.GreenFg)
					} else {
						ui.Textf(c, "%.0f%% Accuracy", rPct*100).FontSize(18).Bold().TextColor(wp.GreenFg)
					}
				})
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "%d / %d Correct", rScore.RawScore, rScore.Total).FontSize(13).Bold().TextColor(t.Text)
					ui.Textf(c, "%.0f%%", rPct*100).FontSize(12).TextColor(t.TextMuted)
				})
				ui.Progress(c, rPct).FillWidth()
			})

			if hasWriting {
				// Writing Summary Card
				writingAccent := ui.Hex("#7e22ce")
				if wp.IsDark {
					writingAccent = ui.Hex("#c084fc")
				}
				ui.Column(c).Grow(1).MinWidth(0).Padding(12, 16).Radius(10).Background(t.Surface).Border(1, t.Border).Gap(6).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "WRITING").FontSize(11).Bold().TextColor(t.TextMuted)
						if w1Words+w2Words == 0 {
							ui.Text(c, "Not Attempted").FontSize(15).Bold().TextColor(t.TextMuted)
						} else {
							ui.Text(c, "Self-Review").FontSize(15).Bold().TextColor(writingAccent)
						}
					})
					ui.Textf(c, "Task 1: %d words  ·  Task 2: %d words", w1Words, w2Words).FontSize(12.5).TextColor(t.Text).FillWidth()
					ui.Text(c, "Compare your essays with Band 8.5 samples").FontSize(12).TextColor(t.TextMuted).FillWidth()
				})
			}
		})

		// Modern Segmented Section Tabs (only show sections present in this pack)
		var sectionTabs []segmentedTab
		if hasListening {
			sectionTabs = append(sectionTabs, segmentedTab{ID: "listening", Label: "Listening Intensive"})
		}
		sectionTabs = append(sectionTabs, segmentedTab{ID: "reading", Label: "Reading Breakdown"})
		if hasWriting {
			sectionTabs = append(sectionTabs, segmentedTab{ID: "writing", Label: "Writing & Samples"})
		}
		if len(sectionTabs) > 1 {
			ui.Row(c).FillWidth().Padding(10, 24).Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).AlignItems(ui.Center).Children(func() {
				if picked := viewSegmentedTabs(c, "rtab", a.ResultsTab, sectionTabs, 13); picked != "" {
					a.ResultsTab = picked
					if picked == "listening" {
						a.loadPartAudio(a.ReviewPart)
					} else {
						a.Audio.Pause()
					}
				}
			})
		}

		// Content
		switch a.ResultsTab {
		case "listening":
			a.viewResultsListening(c, lScore)
		case "reading":
			a.viewResultsReading(c, rScore)
		default:
			a.viewResultsWriting(c)
		}
	})
}

type listeningQAnchor struct {
	LineIdx   int
	WordStart int // inclusive word index in strings.Fields(line.Text); -1 if whole line
	WordEnd   int // exclusive word index
}

var inlineQuotedSpanRe = regexp.MustCompile(`["“]([^"”]{6,})["”]`)

func extractListeningQuoteSegments(exp string) []string {
	var segs []string
	for _, m := range inlineQuotedSpanRe.FindAllStringSubmatch(exp, -1) {
		if len(m) >= 2 {
			s := strings.TrimSpace(m[1])
			if s != "" {
				segs = append(segs, s)
			}
		}
	}
	return segs
}

func tokenizeNormalized(s string) []string {
	raw := strings.Fields(s)
	out := make([]string, 0, len(raw))
	for _, w := range raw {
		n := normalizeKeywordToken(w)
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

// locateListeningQuestions locates each listening question in startQ..endQ to its best-matching
// transcript line and word span, using quote matching, answer phrase matching, and keyword fallback.
func locateListeningQuestions(lines []pack.TranscriptLine, details []scoring.QuestionResult, startQ, endQ, focusQ int) (map[int]listeningQAnchor, [][]int, [][]int, map[int]map[int][]int) {
	nLines := len(lines)
	qToAnchor := make(map[int]listeningQAnchor)
	lineQNums := make([][]int, nLines)
	lineWordQ := make([][]int, nLines)
	// lineWordBadges[li][wi] = sorted Q# badges to display right before word wi
	lineWordBadges := make(map[int]map[int][]int)

	lineNorm := make([][]string, nLines)
	for li, l := range lines {
		ws := strings.Fields(l.Text)
		lineWordQ[li] = make([]int, len(ws))
		norms := make([]string, len(ws))
		for wi, w := range ws {
			norms[wi] = normalizeKeywordToken(w)
		}
		lineNorm[li] = norms
	}

	// Sort relevant details by question number to preserve IELTS listening chronological order
	var partDetails []scoring.QuestionResult
	for _, d := range details {
		if d.Number >= startQ && d.Number <= endQ {
			partDetails = append(partDetails, d)
		}
	}
	sort.Slice(partDetails, func(i, j int) bool { return partDetails[i].Number < partDetails[j].Number })

	prevLine, prevWord := 0, 0

	findTokenSpan := func(qToks []string, minFrac float64) (int, int, int, float64) {
		if len(qToks) == 0 {
			return -1, -1, -1, 0
		}
		bestLine, bestStart, bestEnd := -1, -1, -1
		bestScore := 0.0

		qSet := make(map[string]bool, len(qToks))
		for _, tok := range qToks {
			qSet[tok] = true
		}
		winLen := len(qToks)

		for li, norms := range lineNorm {
			if len(norms) == 0 {
				continue
			}
			// 1. Exact contiguous match (highest priority)
			if len(norms) >= winLen {
				for wi := 0; wi <= len(norms)-winLen; wi++ {
					matched := 0
					for k := 0; k < winLen; k++ {
						if norms[wi+k] == qToks[k] {
							matched++
						}
					}
					if matched == winLen {
						score := float64(winLen)*3.0 + 10.0
						if li > prevLine || (li == prevLine && wi >= prevWord) {
							score += 1.5
						}
						if score > bestScore {
							bestScore = score
							bestLine = li
							bestStart = wi
							bestEnd = wi + winLen
						}
					}
				}
			}
			// 2. Fuzzy window overlap (handles minor punctuation/contraction/dash differences)
			if winLen >= 3 {
				wSize := winLen + 2
				if wSize > len(norms) {
					wSize = len(norms)
				}
				for wi := 0; wi <= len(norms)-wSize; wi++ {
					hit := 0
					seen := make(map[string]bool, len(qSet))
					firstHit, lastHit := -1, -1
					for k := 0; k < wSize; k++ {
						tok := norms[wi+k]
						if qSet[tok] && !seen[tok] {
							seen[tok] = true
							hit++
							if firstHit < 0 {
								firstHit = wi + k
							}
							lastHit = wi + k + 1
						}
					}
					frac := float64(hit) / float64(len(qSet))
					if hit >= 2 && frac >= minFrac {
						score := float64(hit)*2.0 + frac*5.0
						if li > prevLine || (li == prevLine && firstHit >= prevWord) {
							score += 1.5
						}
						if score > bestScore {
							bestScore = score
							bestLine = li
							bestStart = firstHit
							bestEnd = lastHit
						}
					}
				}
			}
		}
		return bestLine, bestStart, bestEnd, bestScore
	}

	listeningMetaStopWords := map[string]bool{
		"both": true, "either": true, "order": true, "accepted": true, "choose": true,
		"first": true, "second": true, "third": true, "correct": true, "letter": true,
		"letters": true, "question": true, "questions": true, "answer": true, "answers": true,
		"says": true, "states": true, "mentions": true, "explains": true, "adds": true,
		"which": true, "what": true, "where": true, "when": true, "that": true, "this": true,
		"with": true, "from": true, "have": true, "about": true, "their": true, "they": true,
	}

	// Track extra quoted anchors from the previous question when a shared multi-select pair
	// (e.g. Q21/22 or Q23/24) puts both evidence quotes in Q21/Q23's explanation and a boilerplate
	// "Both B and C are accepted in either order" note in Q22/Q24.
	var prevExtraAnchors []listeningQAnchor
	var prevAnchor *listeningQAnchor
	var prevAnswersKey string

	answersKey := func(ans []string) string {
		norm := make([]string, 0, len(ans))
		for _, a := range ans {
			if s := normalizeKeywordToken(a); s != "" {
				norm = append(norm, s)
			}
		}
		sort.Strings(norm)
		return strings.Join(norm, ",")
	}

	for _, d := range partDetails {
		anchor := listeningQAnchor{LineIdx: -1, WordStart: -1, WordEnd: -1}
		curAnsKey := answersKey(d.CorrectAnswers)
		sameGroupAsPrev := prevAnchor != nil && len(d.CorrectAnswers) >= 2 && curAnsKey != "" && curAnsKey == prevAnswersKey

		// Tier 1: Quoted evidence in explanation
		segs := extractListeningQuoteSegments(d.Explanation)
		var matchedSegAnchors []listeningQAnchor
		bestScore := 0.0
		for _, seg := range segs {
			qToks := tokenizeNormalized(seg)
			if len(qToks) == 0 {
				continue
			}
			li, ws, we, sc := findTokenSpan(qToks, 0.55)
			if li >= 0 {
				anc := listeningQAnchor{LineIdx: li, WordStart: ws, WordEnd: we}
				matchedSegAnchors = append(matchedSegAnchors, anc)
				if sc > bestScore {
					bestScore = sc
					anchor = anc
				}
			}
		}
		// If this question has multiple quotes (e.g. Q23 has quote1 for Line 10 + quote2 for Line 11),
		// anchor this question to the earliest quote and save the remaining quotes for the paired question (Q24).
		var nextExtraAnchors []listeningQAnchor
		if len(matchedSegAnchors) >= 2 {
			sort.Slice(matchedSegAnchors, func(i, j int) bool {
				if matchedSegAnchors[i].LineIdx != matchedSegAnchors[j].LineIdx {
					return matchedSegAnchors[i].LineIdx < matchedSegAnchors[j].LineIdx
				}
				return matchedSegAnchors[i].WordStart < matchedSegAnchors[j].WordStart
			})
			anchor = matchedSegAnchors[0]
			nextExtraAnchors = matchedSegAnchors[1:]
		}

		// Tier 1b: Shared multi-select sibling inheritance (e.g. Q24 inherits Q23's second evidence quote)
		if anchor.LineIdx < 0 && sameGroupAsPrev {
			if len(prevExtraAnchors) > 0 {
				anchor = prevExtraAnchors[0]
				nextExtraAnchors = prevExtraAnchors[1:]
			} else if prevAnchor != nil {
				anchor = *prevAnchor
			}
		}

		// Tier 2: Correct answer phrase match (skip single-letter MCQ keys & TRUE/FALSE/YES/NO)
		if anchor.LineIdx < 0 {
			for _, ans := range d.CorrectAnswers {
				aToks := tokenizeNormalized(ans)
				if len(aToks) == 0 {
					continue
				}
				if len(aToks) == 1 && (len(aToks[0]) <= 2 || aToks[0] == "true" || aToks[0] == "false" || aToks[0] == "yes" || aToks[0] == "no") {
					continue
				}
				li, ws, we, sc := findTokenSpan(aToks, 0.8)
				if li >= 0 && sc > bestScore {
					bestScore = sc
					anchor = listeningQAnchor{LineIdx: li, WordStart: ws, WordEnd: we}
				}
			}
		}

		// Tier 3: Keyword overlap from explanation / prompt (strictly respects chronological order >= prevLine)
		if anchor.LineIdx < 0 {
			kw := collectAnswerKeywords([]scoring.QuestionResult{d}, d.Number, d.Number)
			if len(kw) == 0 {
				for _, tok := range tokenizeNormalized(d.Explanation + " " + d.Prompt) {
					if len(tok) >= 4 && !keywordStopWords[tok] && !listeningMetaStopWords[tok] {
						kw[tok] = true
					}
				}
			}
			if len(kw) > 0 {
				bestLine, bestW := -1, -1
				bestHits := 0.0
				for li, norms := range lineNorm {
					// Never jump backward before prevLine on a loose Tier-3 keyword fallback
					if li < prevLine {
						continue
					}
					hits := 0
					firstW := -1
					seen := map[string]bool{}
					for wi, tok := range norms {
						if kw[tok] && !seen[tok] {
							seen[tok] = true
							hits++
							if firstW < 0 {
								firstW = wi
							}
						}
					}
					if hits > 0 {
						sc := float64(hits)
						if sc > bestHits {
							bestHits = sc
							bestLine = li
							bestW = firstW
						}
					}
				}
				if bestLine >= 0 {
					we := bestW + 1
					if bestW < 0 {
						we = -1
					}
					anchor = listeningQAnchor{LineIdx: bestLine, WordStart: bestW, WordEnd: we}
				}
			}
		}

		if anchor.LineIdx >= 0 {
			qToAnchor[d.Number] = anchor
			lineQNums[anchor.LineIdx] = append(lineQNums[anchor.LineIdx], d.Number)
			prevLine = anchor.LineIdx
			if anchor.WordStart >= 0 {
				prevWord = anchor.WordStart
				for wi := anchor.WordStart; wi < anchor.WordEnd && wi < len(lineWordQ[anchor.LineIdx]); wi++ {
					if lineWordQ[anchor.LineIdx][wi] == 0 || d.Number == focusQ {
						lineWordQ[anchor.LineIdx][wi] = d.Number
					}
				}
				if lineWordBadges[anchor.LineIdx] == nil {
					lineWordBadges[anchor.LineIdx] = map[int][]int{}
				}
				lineWordBadges[anchor.LineIdx][anchor.WordStart] = append(lineWordBadges[anchor.LineIdx][anchor.WordStart], d.Number)
			}
			ancCopy := anchor
			prevAnchor = &ancCopy
			prevExtraAnchors = nextExtraAnchors
			prevAnswersKey = curAnsKey
		}
	}

	return qToAnchor, lineQNums, lineWordQ, lineWordBadges
}

func (a *App) viewResultsListening(c *ui.Context, lScore scoring.SectionScore) {
	t := c.Theme()
	wp := workspacePalette(c)
	var part *pack.ListeningPart
	for i := range a.ActiveTest.Listening.Parts {
		if a.ActiveTest.Listening.Parts[i].PartNumber == a.ReviewPart {
			part = &a.ActiveTest.Listening.Parts[i]
			break
		}
	}
	if part == nil && len(a.ActiveTest.Listening.Parts) > 0 {
		part = &a.ActiveTest.Listening.Parts[0]
	}
	if part == nil {
		return
	}

	timings := a.ActiveTimings[strconv.Itoa(part.PartNumber)]
	spkColors := speakerColorMap(part.Transcript, wp.IsDark)
	startQ := (part.PartNumber-1)*10 + 1
	endQ := part.PartNumber * 10
	partKeywords := collectAnswerKeywords(lScore.Details, startQ, endQ)
	qToAnchor, lineQNums, lineWordQ, lineWordBadges := locateListeningQuestions(part.Transcript, lScore.Details, startQ, endQ, a.ReviewFocusQ)
	pos := a.Audio.Position()
	dur := a.Audio.Duration()
	posSec := pos.Seconds()
	durSec := dur.Seconds()
	if durSec < 1 {
		durSec = 1
	}

	seekToAnchor := func(anchor listeningQAnchor) {
		if anchor.LineIdx < 0 || anchor.LineIdx >= len(timings) {
			return
		}
		seekSec := timings[anchor.LineIdx].Start
		if anchor.WordStart >= 0 && anchor.WordStart < len(timings[anchor.LineIdx].Words) {
			seekSec = timings[anchor.LineIdx].Words[anchor.WordStart][0]
		}
		if seekSec > 0.25 {
			seekSec -= 0.25
		} else {
			seekSec = 0
		}
		a.Audio.SeekAndPlay(time.Duration(seekSec * float64(time.Second)))
	}

	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Padding(18, 24).Gap(18).AlignItems(ui.Stretch).Children(func() {
		// Left: Native Audio Studio + Click-Any-Word Karaoke Transcript
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Surface).Border(1, t.Border).Radius(12).
			Padding(16).Gap(12).Children(func() {
			// Part Selector Pill Bar
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				partTabs := make([]segmentedTab, 0, len(a.ActiveTest.Listening.Parts))
				for _, p := range a.ActiveTest.Listening.Parts {
					partTabs = append(partTabs, segmentedTab{
						ID:    strconv.Itoa(p.PartNumber),
						Label: fmt.Sprintf("Part %d", p.PartNumber),
					})
				}
				if picked := viewSegmentedTabs(c, "rev-p", strconv.Itoa(a.ReviewPart), partTabs, 12.5); picked != "" {
					if num, err := strconv.Atoi(picked); err == nil {
						a.ReviewPart = num
						a.loadPartAudio(num)
					}
				}

				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					a.viewKeywordsToggle(c, "rev-l-kw")
					if len(timings) == len(part.Transcript) && len(timings) > 0 {
						ui.Box(c).Padding(4, 10).Radius(999).Background(wp.GreenBg).Border(1, wp.GreenBdr).Children(func() {
							ui.Text(c, "Word-Synced · Click any word").FontSize(11).Bold().TextColor(wp.GreenFg)
						})
					}
				})
			})

			// Sleek Audio Studio Transport Bar
			ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(wp.SubtleBg).Border(1, wp.SubtleBdr).AlignItems(ui.Center).Gap(8).Children(func() {
				a.viewPlayPauseButton(c, "rev-play", t.Accent, t.AccentHover)
				if ui.Button(c.Key("rev-b5"), "-5s").Clicked() {
					a.Audio.Seek(pos - 5*time.Second)
				}
				a.viewAudioScrubSlider(c, "rev-seek", 0, t.Text, t.TextMuted, true)
				if ui.Button(c.Key("rev-f5"), "+5s").Clicked() {
					a.Audio.Seek(pos + 5*time.Second)
				}
				a.viewSpeedButton(c, "rev-spd")
			})

			// Transcript List: Colored Speaker Pills + Click-Any-Word Audio Seeking + 60fps Karaoke
			ui.Scroll(c.Key("rev-tr-" + strconv.Itoa(part.PartNumber))).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Padding(2, 14, 16, 4).Children(func() {
					playhead := posSec + 0.04
					// Guarantee at most ONE active line at any playhead (prevents overlap between adjacent lines like "Sorry?" and "The")
					activeLineIdx := -1
					if a.Audio.Playing() {
						for li := len(part.Transcript) - 1; li >= 0; li-- {
							if li < len(timings) && playhead >= timings[li].Start {
								if playhead <= timings[li].End+0.35 {
									activeLineIdx = li
								}
								break
							}
						}
					}

					for li, line := range part.Transcript {
						hasTS := li < len(timings)
						var lineStart float64
						if hasTS {
							lineStart = timings[li].Start
						}
						isPlayingLine := li == activeLineIdx
						isFocusedLine := false
						if a.ReviewFocusQ > 0 {
							if anc, ok := qToAnchor[a.ReviewFocusQ]; ok && anc.LineIdx == li {
								isFocusedLine = true
							}
						}

						rowBg := t.Surface
						rowBdr := wp.Divider
						rowBdrW := float32(1)
						if isPlayingLine || isFocusedLine {
							rowBg = wp.FocusCardBg
							rowBdr = wp.FocusCardBdr
							rowBdrW = 1.5
						}

						spk := strings.TrimSpace(line.Speaker)
						st, ok := spkColors[spk]
						if !ok {
							if wp.IsDark {
								st = speakerPaletteDark[0]
							} else {
								st = speakerPalette[0]
							}
						}

						lineCard := ui.Column(c.Key(fmt.Sprintf("trl-%d-%d", part.PartNumber, li))).FillWidth().
							Padding(10, 12).Radius(10).Background(rowBg).Border(rowBdrW, rowBdr).Gap(6)
						if a.ReviewScrollTranscriptQ > 0 {
							if anc, ok := qToAnchor[a.ReviewScrollTranscriptQ]; ok && anc.LineIdx == li {
								lineCard.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Animation: &ui.Smooth})
								a.ReviewScrollTranscriptQ = 0
							}
						}
						lineCard.Children(func() {
							// Quick-jump Q# chips for questions located in this transcript line
							if len(lineQNums[li]) > 0 {
								ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
									for _, qn := range lineQNums[li] {
										qNum := qn
										isFocus := a.ReviewFocusQ == qNum
										bg := wp.EvBadgeBg
										fg := wp.EvBadgeFg
										bdr := wp.AmberBdr
										if isFocus {
											bg = t.Accent
											fg = t.AccentText
											bdr = t.Accent
										}
										chip := ui.ButtonBase(c.Key(fmt.Sprintf("trl-qchip-%d-%d-%d", part.PartNumber, li, qNum))).
											Padding(2, 8).Radius(999).Background(bg).Border(1, bdr).Cursor(ui.CursorPointer)
										chip.Children(func() {
											ui.Textf(c, "Q%d", qNum).FontSize(11).Bold().TextColor(fg)
										})
										if chip.Clicked() {
											a.ReviewFocusQ = qNum
											a.ReviewScrollCardQ = qNum
											if anc, ok := qToAnchor[qNum]; ok {
												seekToAnchor(anc)
											}
											c.AnimationFrame()
										}
									}
								})
							}

							ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
								// Left column: Colored speaker pill + clickable timestamp
								ui.Column(c).Width(84).Shrink(0).Gap(4).Children(func() {
									ui.Box(c).Padding(2, 8).Radius(999).Background(st.bg).Children(func() {
										ui.Text(c, spk).FontSize(11).Bold().TextColor(st.fg)
									})
									if hasTS {
										tsEl := ui.Box(c.Key(fmt.Sprintf("trts-%d-%d", part.PartNumber, li))).Padding(1, 4).Radius(4).Cursor(ui.CursorPointer)
										if tsEl.Hovered() {
											tsEl.Background(wp.ChipBg)
										}
										tsEl.Children(func() {
											ui.Text(c, formatDuration(time.Duration(lineStart*float64(time.Second)))).FontSize(11).TextColor(t.TextMuted)
										})
										if tsEl.Clicked() {
											a.Audio.SeekAndPlay(time.Duration(lineStart * float64(time.Second)))
										}
									}
								})

								// Right column: Wrapping row of individually clickable words (timings already normalized at load time)
								words := strings.Fields(line.Text)
								hasWordTS := hasTS && len(timings[li].Words) == len(words)
								activeIdx := -1
								if isPlayingLine && hasWordTS {
									for wi := len(words) - 1; wi >= 0; wi-- {
										wt := timings[li].Words[wi]
										if playhead >= wt[0] {
											if playhead <= wt[1]+0.5 {
												activeIdx = wi
											}
											break
										}
									}
								}

								ui.Row(c.Key(fmt.Sprintf("trw-%d-%d", part.PartNumber, li))).Grow(1).MinWidth(0).Wrap().Gap(2).AlignItems(ui.Center).Children(func() {
									for wi, w := range words {
										// Inline Q# badge right before the matched evidence span
										if qBadges := lineWordBadges[li][wi]; len(qBadges) > 0 {
											for _, qn := range qBadges {
												qNum := qn
												bBg := wp.EvBadgeBg
												bFg := wp.EvBadgeFg
												if a.ReviewFocusQ == qNum {
													bBg = t.Accent
													bFg = t.AccentText
												}
												bEl := ui.ButtonBase(c.Key(fmt.Sprintf("trqb-%d-%d-%d-%d", part.PartNumber, li, wi, qNum))).
													Padding(1, 5).Radius(4).Background(bBg).Cursor(ui.CursorPointer)
												bEl.Children(func() {
													ui.Textf(c, "Q%d", qNum).FontSize(10.5).Bold().TextColor(bFg)
												})
												if bEl.Clicked() {
													a.ReviewFocusQ = qNum
													a.ReviewScrollCardQ = qNum
													if anc, ok := qToAnchor[qNum]; ok {
														seekToAnchor(anc)
													}
													c.AnimationFrame()
												}
											}
										}

										wKey := fmt.Sprintf("w-%d-%d-%d", part.PartNumber, li, wi)
										isCur := wi == activeIdx
										wordQ := 0
										if li < len(lineWordQ) && wi < len(lineWordQ[li]) {
											wordQ = lineWordQ[li][wi]
										}
										isKW := a.HighlightKeywords && partKeywords[normalizeKeywordToken(w)]
										wBg := ui.RGBA(0, 0, 0, 0)
										wFg := t.Text
										if isCur {
											wBg = t.Accent
											wFg = t.AccentText
										} else if wordQ > 0 && wordQ == a.ReviewFocusQ {
											wBg = wp.EvFocusBg
											wFg = wp.EvFocusFg
										} else if a.HighlightKeywords && (wordQ > 0 || isKW) {
											wBg = wp.EvBg
											wFg = wp.EvFg
										} else if isPlayingLine && activeIdx >= 0 && wi > activeIdx {
											wFg = t.TextMuted
										}

										wBox := ui.Box(c.Key(wKey)).Padding(1, 3).Radius(4).Background(wBg).Cursor(ui.CursorPointer)
										if !isCur && wBox.Hovered() {
											wBox.Background(wp.BlueBg)
										}
										wBox.Children(func() {
											// Keep constant font weight (no Bold toggle) so active word never shifts width or wraps lines
											ui.Text(c, w).FontSize(13.5).TextColor(wFg)
										})
										if wBox.Clicked() {
											if wordQ > 0 {
												a.ReviewFocusQ = wordQ
												a.ReviewScrollCardQ = wordQ
											}
											if hasWordTS {
												seekSec := timings[li].Words[wi][0]
												a.Audio.SeekAndPlay(time.Duration(seekSec * float64(time.Second)))
											} else if hasTS {
												a.Audio.SeekAndPlay(time.Duration(lineStart * float64(time.Second)))
											}
										}
									}
								})
							})
						})
					}
				})
			})
		})

		// Right: Answer Breakdown for this Part
		ui.Column(c).Width(422).Shrink(0).FillHeight().Gap(8).Children(func() {
			a.viewWrongOnlyBar(c, "rev-l-wo")
			ui.Scroll(c.Key("rev-ans-" + strconv.Itoa(part.PartNumber))).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Padding(0, 14, 16, 2).Children(func() {
					startQ := (part.PartNumber-1)*10 + 1
					endQ := part.PartNumber * 10
					shown := 0
					for _, d := range lScore.Details {
						if d.Number < startQ || d.Number > endQ {
							continue
						}
						if a.ReviewWrongOnly && d.IsCorrect {
							continue
						}
						shown++
						qNum := d.Number
						var onLocate func()
						if anc, ok := qToAnchor[qNum]; ok {
							anchor := anc
							onLocate = func() {
								a.ReviewFocusQ = qNum
								a.HighlightKeywords = true
								a.ReviewScrollTranscriptQ = qNum
								seekToAnchor(anchor)
								c.AnimationFrame()
							}
						}
						a.viewAnswerCard(c, d, "定位音频 ↗", onLocate)
					}
					if shown == 0 && a.ReviewWrongOnly {
						ui.Text(c, "No wrong answers in this part — great job!").FontSize(12.5).TextColor(t.TextMuted).Padding(12, 4)
					}
				})
			})
		})
	})
}

func (a *App) viewResultsReading(c *ui.Context, rScore scoring.SectionScore) {
	t := c.Theme()
	wp := workspacePalette(c)
	var passage *pack.ReadingPassage
	for i := range a.ActiveTest.Reading.Passages {
		if a.ActiveTest.Reading.Passages[i].PartNumber == a.ReviewReadingPart {
			passage = &a.ActiveTest.Reading.Passages[i]
			break
		}
	}
	if passage == nil && len(a.ActiveTest.Reading.Passages) > 0 {
		passage = &a.ActiveTest.Reading.Passages[0]
	}
	if passage == nil {
		return
	}

	// Find question number range for this passage
	minQ, maxQ := 999, 0
	for _, g := range passage.Groups {
		for _, q := range g.Questions {
			if q.Number < minQ {
				minQ = q.Number
			}
			if q.Number > maxQ {
				maxQ = q.Number
			}
		}
	}
	var kw map[string]bool
	if a.HighlightKeywords {
		kw = collectAnswerKeywords(rScore.Details, minQ, maxQ)
	}
	// Precompute per-paragraph evidence matches & which questions can be located in the passage.
	allQuotes, qParaHint := collectEvidenceQuotes(rScore.Details, minQ, maxQ, passage.Paragraphs)
	paraMatches := make([][]evidenceMatch, len(passage.Paragraphs))
	paraQNums := make([][]int, len(passage.Paragraphs))
	qToParaIdx := map[int]int{}
	for idx, para := range passage.Paragraphs {
		ms, qns := findParagraphEvidenceMatches(idx, para.Text, allQuotes)
		if a.HighlightKeywords {
			paraMatches[idx] = ms
			paraQNums[idx] = qns
		}
		for _, qn := range qns {
			if _, exists := qToParaIdx[qn]; !exists {
				qToParaIdx[qn] = idx
			}
		}
	}
	// Tier 3a: For questions that have an explicit paragraph hint (e.g. "Paragraph B", "第三段")
	// even without a verbatim quote match, attach their Q# badge and locate target to that paragraph.
	for qn, pIdx := range qParaHint {
		if _, exists := qToParaIdx[qn]; !exists && pIdx >= 0 && pIdx < len(passage.Paragraphs) {
			qToParaIdx[qn] = pIdx
			if a.HighlightKeywords {
				found := false
				for _, existing := range paraQNums[pIdx] {
					if existing == qn {
						found = true
						break
					}
				}
				if !found {
					paraQNums[pIdx] = append(paraQNums[pIdx], qn)
					sort.Ints(paraQNums[pIdx])
				}
			}
		}
	}
	// Tier 3b: Fallback for fill-in-the-blank questions without quotes or paragraph hints: locate by answer keyword
	for _, d := range rScore.Details {
		if d.Number < minQ || d.Number > maxQ {
			continue
		}
		if _, exists := qToParaIdx[d.Number]; exists {
			continue
		}
		qkw := collectAnswerKeywords([]scoring.QuestionResult{d}, d.Number, d.Number)
		if len(qkw) == 0 {
			continue
		}
		for idx, para := range passage.Paragraphs {
			found := false
			for _, w := range strings.Fields(para.Text) {
				if qkw[normalizeKeywordToken(w)] {
					found = true
					break
				}
			}
			if found {
				qToParaIdx[d.Number] = idx
				if a.HighlightKeywords {
					paraQNums[idx] = append(paraQNums[idx], d.Number)
					sort.Ints(paraQNums[idx])
				}
				break
			}
		}
	}

	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Padding(16, 24).Gap(18).AlignItems(ui.Stretch).Children(func() {
		// Left: Reading Passage with Evidence Quote Badges & Bidirectional Locate
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Surface).Border(1, t.Border).Radius(12).Padding(16).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				passTabs := make([]segmentedTab, 0, len(a.ActiveTest.Reading.Passages))
				for _, p := range a.ActiveTest.Reading.Passages {
					passTabs = append(passTabs, segmentedTab{
						ID:    strconv.Itoa(p.PartNumber),
						Label: fmt.Sprintf("Passage %d", p.PartNumber),
					})
				}
				if picked := viewSegmentedTabs(c, "rev-rp", strconv.Itoa(passage.PartNumber), passTabs, 12.5); picked != "" {
					if num, err := strconv.Atoi(picked); err == nil {
						a.ReviewReadingPart = num
						a.ReviewFocusQ = 0
					}
				}
				a.viewKeywordsToggle(c, "rev-r-kw")
			})

			ui.Scroll(c.Key("rev-r-pass-" + strconv.Itoa(passage.PartNumber))).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(16).Padding(2, 14, 16, 4).Children(func() {
					ui.Text(c, passage.Title).FontSize(20).Bold().LineHeight(1.35).TextColor(t.Text).FillWidth()
					if passage.Subtitle != "" {
						ui.Text(c, passage.Subtitle).FontSize(14.5).LineHeight(1.6).TextColor(t.TextMuted).FillWidth()
					}
					for idx, para := range passage.Paragraphs {
						pBox := ui.Column(c.Key(fmt.Sprintf("rev-rpara-%d-%d", passage.PartNumber, idx))).FillWidth().Gap(5)
						if a.ReviewScrollPassageQ > 0 {
							if targetIdx, ok := qToParaIdx[a.ReviewScrollPassageQ]; ok && targetIdx == idx {
								pBox.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Animation: &ui.Smooth})
								a.ReviewScrollPassageQ = 0
							}
						}
						pBox.Children(func() {
							// Quick-jump Q# badges for this paragraph
							if len(paraQNums[idx]) > 0 {
								ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
									if para.Label != "" {
										ui.Box(c).Width(22).Shrink(0)
									}
									for _, qn := range paraQNums[idx] {
										qNum := qn
										isFocus := a.ReviewFocusQ == qNum
										bg := wp.EvBadgeBg
										fg := wp.EvBadgeFg
										bdr := wp.AmberBdr
										if isFocus {
											bg = t.Accent
											fg = t.AccentText
											bdr = t.Accent
										}
										chip := ui.ButtonBase(c.Key(fmt.Sprintf("rev-qchip-%d-%d-%d", passage.PartNumber, idx, qNum))).
											Padding(2, 8).Radius(999).Background(bg).Border(1, bdr).Cursor(ui.CursorPointer)
										chip.Children(func() {
											ui.Textf(c, "Q%d", qNum).FontSize(11).Bold().TextColor(fg)
										})
										if chip.Clicked() {
											a.ReviewFocusQ = qNum
											a.ReviewScrollCardQ = qNum
											c.AnimationFrame()
										}
									}
								})
							}

							ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
								if para.Label != "" {
									ui.Text(c, para.Label).FontSize(15.5).Bold().LineHeight(1.85).TextColor(t.Text).Width(22).Shrink(0)
								}
								spans, hits := buildReviewHighlightedSpansWithPalette(para.Text, 15.5, t.Text, kw, paraMatches[idx], a.ReviewFocusQ, wp)
								rt := ui.RichText(c.Key(fmt.Sprintf("rev-rrt-%d-%d", passage.PartNumber, idx)), spans...).FontSize(15.5).Grow(1).MinWidth(0).LineHeight(1.85)
								if len(hits) > 0 {
									rt.Cursor(ui.CursorPointer)
									if rt.Clicked() {
										b := rt.Bounds()
										if px, py, ok := rt.PointerPosition(); ok && b.W > 0 {
											layout := ui.ShapeRichText(spans, ui.Font{Family: c.Theme().Font, Size: 15.5, LineHeight: 1.85}, b.W)
											scaleY := float32(1)
											if _, lh := layout.Size(); lh > 0 && b.H > 0 {
												scaleY = b.H / lh
											}
											hitQ := 0
											for _, h := range hits {
												for _, r := range layout.SelectionRects(ui.TextInputRange{Start: h.UTF16Start, End: h.UTF16End}) {
													scaled := ui.Rect{X: r.X, Y: r.Y * scaleY, W: r.W, H: r.H * scaleY}
													if scaled.Contains(px, py) {
														hitQ = h.QNum
														break
													}
												}
												if hitQ > 0 {
													break
												}
											}
											if hitQ > 0 {
												a.ReviewFocusQ = hitQ
												a.ReviewScrollCardQ = hitQ
												c.AnimationFrame()
											}
										}
									}
								}
							})
						})
					}
				})
			})
		})

		// Right: Answer Breakdown for this Passage
		ui.Column(c).Width(442).Shrink(0).FillHeight().Gap(8).Children(func() {
			a.viewWrongOnlyBar(c, "rev-r-wo")
			ui.Scroll(c.Key("rev-reading-" + strconv.Itoa(passage.PartNumber))).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Padding(0, 14, 16, 2).Children(func() {
					shown := 0
					for _, d := range rScore.Details {
						if d.Number < minQ || d.Number > maxQ {
							continue
						}
						if a.ReviewWrongOnly && d.IsCorrect {
							continue
						}
						shown++
						qNum := d.Number
						var onLocate func()
						if _, canLocate := qToParaIdx[qNum]; canLocate {
							onLocate = func() {
								a.ReviewFocusQ = qNum
								a.HighlightKeywords = true
								a.ReviewScrollPassageQ = qNum
								c.AnimationFrame()
							}
						}
						a.viewAnswerCard(c, d, "定位原文 ↗", onLocate)
					}
					if shown == 0 && a.ReviewWrongOnly {
						ui.Text(c, "No wrong answers in this passage — great job!").FontSize(12.5).TextColor(t.TextMuted).Padding(12, 4)
					}
				})
			})
		})
	})
}

func (a *App) viewResultsWriting(c *ui.Context) {
	t := c.Theme()
	wp := workspacePalette(c)
	att := a.activeAttempt()
	ui.Scroll(c.Key("rev-writing")).FillWidth().Grow(1).Padding(18, 28).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1080).Gap(20).Children(func() {
				for _, item := range []struct {
					title  string
					user   string
					sample string
				}{
					{"Task 1 — " + a.ActiveTest.Writing.Task1.Title, att.WritingTask1, a.ActiveTest.Writing.Task1.SampleAnswer},
					{"Task 2 — " + a.ActiveTest.Writing.Task2.Title, att.WritingTask2, a.ActiveTest.Writing.Task2.SampleAnswer},
				} {
					ui.Column(c).FillWidth().Background(t.Surface).Border(1, t.Border).Radius(12).
						Padding(18, 20).Gap(12).Children(func() {
						ui.Textf(c, "%s  ·  Your words: %d", item.title, scoring.CountWords(item.user)).FontSize(15.5).Bold().TextColor(t.Text).FillWidth()
						ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Start).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Padding(12, 14).Radius(8).Background(wp.SubtleBg).Border(1, wp.SubtleBdr).Gap(6).Children(func() {
								ui.Text(c, "Your Response").FontSize(12).Bold().TextColor(t.TextMuted)
								txt := item.user
								if strings.TrimSpace(txt) == "" {
									txt = "(No response written)"
								}
								ui.Text(c, txt).FontSize(13.5).LineHeight(1.6).TextColor(t.Text).FillWidth()
							})
							ui.Column(c).Grow(1).MinWidth(0).Padding(12, 14).Radius(8).Background(wp.GreenBg).Border(1, wp.GreenBdr).Gap(6).Children(func() {
								ui.Text(c, "Band 8.5 Model Sample").FontSize(12).Bold().TextColor(wp.GreenFg)
								ui.Text(c, item.sample).FontSize(13.5).LineHeight(1.6).TextColor(t.Text).FillWidth()
							})
						})
					})
				}
			})
		})
	})
}

func formatOptionLabel(val string, opts []pack.QuestionOption) string {
	v := strings.TrimSpace(val)
	if v == "" || len(opts) == 0 {
		return v
	}
	for _, o := range opts {
		if strings.EqualFold(strings.TrimSpace(o.Value), v) {
			clean := stripOptionPrefix(o.Value, o.Label)
			if clean != "" && !strings.EqualFold(clean, v) {
				return fmt.Sprintf("%s (%s)", o.Value, clean)
			}
			return o.Value
		}
	}
	return v
}

func (a *App) viewWrongOnlyBar(c *ui.Context, key string) {
	mode := "all"
	if a.ReviewWrongOnly {
		mode = "wrong"
	}
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Padding(0, 14, 0, 2).Children(func() {
		ui.Text(c, "Answers & Explanations").FontSize(12.5).Bold().TextColor(c.Theme().TextMuted)
		if picked := viewSegmentedTabs(c, key, mode, []segmentedTab{
			{ID: "all", Label: "All"},
			{ID: "wrong", Label: "Wrong Only"},
		}, 11.5); picked != "" {
			a.ReviewWrongOnly = picked == "wrong"
		}
	})
}

func (a *App) viewAnswerCard(c *ui.Context, d scoring.QuestionResult, locateLabel string, onLocate func()) {
	t := c.Theme()
	wp := workspacePalette(c)
	canLocate := onLocate != nil
	pillBg := wp.RedBg
	pillFg := wp.RedFg
	badge := "Wrong"
	if d.IsCorrect {
		pillBg = wp.GreenBg
		pillFg = wp.GreenFg
		badge = "Correct"
	} else if strings.TrimSpace(d.UserAnswer) == "" {
		pillBg = wp.ChipBg
		pillFg = wp.ChipFg
		badge = "Blank"
	}

	isFocused := canLocate && a.ReviewFocusQ == d.Number
	cardBg := t.Surface
	cardBdr := t.Border
	cardBdrW := float32(1)
	if isFocused {
		cardBg = wp.FocusCardBg
		cardBdr = wp.FocusCardBdr
		cardBdrW = 1.5
	}

	card := ui.Column(c.Key(fmt.Sprintf("ac-%d", d.Number))).FillWidth().Padding(12, 14).Radius(10).
		Background(cardBg).Border(cardBdrW, cardBdr).Gap(8)
	if a.ReviewScrollCardQ == d.Number {
		card.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Animation: &ui.Smooth})
		a.ReviewScrollCardQ = 0
	}
	if canLocate {
		card.Cursor(ui.CursorPointer)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Textf(c, "Question %d", d.Number).FontSize(13.5).Bold().TextColor(t.Text)
				if canLocate {
					locBg := wp.BlueBg
					locFg := wp.BlueFg
					if isFocused {
						locBg = t.Accent
						locFg = t.AccentText
					}
					locBtn := ui.ButtonBase(c.Key(fmt.Sprintf("ac-loc-%d", d.Number))).Padding(2, 8).Radius(999).
						Background(locBg).Cursor(ui.CursorPointer)
					locBtn.Children(func() {
						ui.Text(c, locateLabel).FontSize(10.5).Bold().TextColor(locFg)
					})
					if locBtn.Clicked() {
						onLocate()
					}
				}
			})
			ui.Box(c).Padding(2, 8).Radius(999).Background(pillBg).Children(func() {
				ui.Text(c, badge).FontSize(11).Bold().TextColor(pillFg)
			})
		})
		if d.Prompt != "" {
			ui.Text(c, d.Prompt).FontSize(12.5).TextColor(wp.SecondaryText).LineHeight(1.45).FillWidth()
		}

		// Structured Answer Comparison Box
		ua := formatOptionLabel(d.UserAnswer, d.Options)
		uaFg := wp.RedFg
		if d.IsCorrect {
			uaFg = wp.GreenFg
		} else if strings.TrimSpace(ua) == "" {
			ua = "—"
			uaFg = t.TextMuted
		}
		keyParts := make([]string, 0, len(d.CorrectAnswers))
		for _, ans := range d.CorrectAnswers {
			keyParts = append(keyParts, formatOptionLabel(ans, d.Options))
		}
		keyStr := strings.Join(keyParts, " / ")
		if strings.TrimSpace(keyStr) == "" {
			keyStr = "—"
		}

		ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(wp.SubtleBg).Border(1, wp.SubtleBdr).Gap(10).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "YOUR ANSWER").FontSize(10).Bold().TextColor(t.TextMuted)
				ui.Text(c, ua).FontSize(12.5).Bold().TextColor(uaFg).LineHeight(1.35).FillWidth()
			})
			ui.Box(c).Width(1).Background(wp.Divider)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "CORRECT ANSWER").FontSize(10).Bold().TextColor(t.TextMuted)
				ui.Text(c, keyStr).FontSize(12.5).Bold().TextColor(wp.GreenFg).LineHeight(1.35).FillWidth()
			})
		})

		if d.Explanation != "" {
			viewFormattedExplanation(c, d.Number, d.Explanation)
		}
	})
	if canLocate && card.Clicked() {
		onLocate()
	}
}

type explanationSection struct {
	Kind    string // "locate", "quote", "trans", "prompt_trans", "analysis", "plain"
	Label   string
	Content string
}

var explanationLabelRe = regexp.MustCompile(`(?:^|[\n\r]|\s+)((?:（\d+）|\(\d+\))?\s*题目(?:\s*\d+)?|题目翻译|题干翻译|正确答案|答案解析|考点解析|答案|原文定位|定位句|定位|原文依据|原文翻译|原文|参考译文|译文|同义替换|干扰项|解析|Evidence|Explanation)\s*[：:]\s*`)

func classifyExplanationLabel(rawLabel string) (kind string, display string, skip bool) {
	lbl := strings.TrimSpace(rawLabel)
	switch {
	case strings.Contains(lbl, "题目") && !strings.Contains(lbl, "翻译"):
		return "", "", true
	case lbl == "答案" || lbl == "正确答案":
		return "", "", true
	case lbl == "定位" || lbl == "原文定位" || lbl == "定位句":
		return "locate", "定位", false
	case lbl == "原文" || lbl == "原文依据" || strings.EqualFold(lbl, "Evidence"):
		return "quote", "原文", false
	case lbl == "译文" || lbl == "参考译文" || lbl == "原文翻译":
		return "trans", "译文", false
	case lbl == "题目翻译" || lbl == "题干翻译":
		return "prompt_trans", "题干译文", false
	case lbl == "解析" || lbl == "答案解析" || lbl == "考点解析" || strings.EqualFold(lbl, "Explanation"):
		return "analysis", "解析", false
	case lbl == "同义替换" || lbl == "干扰项":
		return "analysis", lbl, false
	default:
		return "plain", lbl, false
	}
}

func parseExplanationSections(raw string) []explanationSection {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	locs := explanationLabelRe.FindAllStringSubmatchIndex(raw, -1)
	if len(locs) == 0 {
		// Structure inline quoted evidence (e.g. Listening explanations: `William advises: "..."`)
		if qm := inlineQuotedSpanRe.FindStringSubmatchIndex(raw); qm != nil && qm[3]-qm[2] >= 8 {
			lead := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(raw[:qm[0]]), ":：—-"))
			quote := strings.TrimSpace(raw[qm[2]:qm[3]])
			tail := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw[qm[1]:]), ".,;。，；—-"))
			var out []explanationSection
			quoteLabel := "原文依据"
			if lead != "" {
				if len([]rune(lead)) <= 45 {
					quoteLabel = "原文依据 · " + lead
				} else {
					out = append(out, explanationSection{Kind: "analysis", Label: "解析", Content: lead})
				}
			}
			out = append(out, explanationSection{Kind: "quote", Label: quoteLabel, Content: quote})
			if tail != "" && len([]rune(tail)) >= 4 {
				out = append(out, explanationSection{Kind: "analysis", Label: "解析", Content: tail})
			}
			return out
		}
		return []explanationSection{{Kind: "plain", Content: raw}}
	}

	var sections []explanationSection
	// Keep any leading text before the first marker if it's meaningful
	if locs[0][0] > 0 {
		lead := strings.TrimSpace(raw[:locs[0][0]])
		if lead != "" {
			sections = append(sections, explanationSection{Kind: "plain", Content: lead})
		}
	}

	for i, loc := range locs {
		label := raw[loc[2]:loc[3]]
		bodyStart := loc[1]
		bodyEnd := len(raw)
		if i+1 < len(locs) {
			bodyEnd = locs[i+1][0]
		}
		body := strings.TrimSpace(raw[bodyStart:bodyEnd])
		if body == "" {
			continue
		}
		kind, display, skip := classifyExplanationLabel(label)
		if skip {
			continue
		}
		sections = append(sections, explanationSection{
			Kind:    kind,
			Label:   display,
			Content: body,
		})
	}
	if len(sections) == 0 {
		return []explanationSection{{Kind: "plain", Content: raw}}
	}
	return sections
}

func viewFormattedExplanation(c *ui.Context, qNum int, raw string) {
	t := c.Theme()
	wp := workspacePalette(c)
	sections := parseExplanationSections(raw)
	if len(sections) == 1 && sections[0].Kind == "plain" {
		ui.Column(c.Key(fmt.Sprintf("exp-%d", qNum))).FillWidth().Padding(8, 10).Radius(6).
			Background(wp.AmberBg).Border(1, wp.AmberBdr).Gap(3).Children(func() {
			ui.Text(c, "解析").FontSize(10.5).Bold().TextColor(wp.AmberFg)
			ui.Text(c, sections[0].Content).FontSize(12).TextColor(wp.BodyText).LineHeight(1.5).FillWidth()
		})
		return
	}

	ui.Column(c.Key(fmt.Sprintf("exp-%d", qNum))).FillWidth().Gap(6).Padding(4, 0, 0, 0).Children(func() {
		for idx, sec := range sections {
			switch sec.Kind {
			case "locate":
				ui.Row(c.Key(fmt.Sprintf("exp-loc-%d-%d", qNum, idx))).FillWidth().Children(func() {
					ui.Row(c).Padding(3, 8).Radius(6).Background(wp.BlueBg).Border(1, wp.BlueBdr).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sec.Label).FontSize(11).Bold().TextColor(wp.BlueFg).Shrink(0)
						ui.Text(c, "·").FontSize(11).TextColor(wp.BlueFg).Shrink(0)
						ui.Text(c, sec.Content).FontSize(11.5).TextColor(wp.BlueFg)
					})
				})

			case "quote":
				ui.Column(c.Key(fmt.Sprintf("exp-q-%d-%d", qNum, idx))).FillWidth().Padding(8, 10, 8, 12).Radius(6).
					Background(wp.SubtleBg).BorderWidth(0, 0, 0, 3).BorderColor(t.Accent).Gap(3).Children(func() {
					ui.Text(c, sec.Label).FontSize(10.5).Bold().TextColor(wp.BlueFg)
					ui.Text(c, sec.Content).FontSize(12).TextColor(wp.BodyText).LineHeight(1.5).FillWidth()
				})

			case "trans", "prompt_trans":
				ui.Row(c.Key(fmt.Sprintf("exp-tr-%d-%d", qNum, idx))).FillWidth().Gap(6).AlignItems(ui.Start).Children(func() {
					ui.Box(c).Padding(1, 5).Radius(4).Background(wp.ChipBg).Shrink(0).Children(func() {
						ui.Text(c, sec.Label).FontSize(10.5).Bold().TextColor(wp.ChipFg)
					})
					ui.Text(c, sec.Content).FontSize(11.5).TextColor(t.TextMuted).LineHeight(1.45).Grow(1).MinWidth(0)
				})

			case "analysis":
				ui.Column(c.Key(fmt.Sprintf("exp-an-%d-%d", qNum, idx))).FillWidth().Padding(8, 10).Radius(6).
					Background(wp.AmberBg).Border(1, wp.AmberBdr).Gap(3).Children(func() {
					ui.Text(c, sec.Label).FontSize(10.5).Bold().TextColor(wp.AmberFg)
					ui.Text(c, sec.Content).FontSize(12).TextColor(wp.BodyText).LineHeight(1.5).FillWidth()
				})

			default:
				ui.Text(c, sec.Content).FontSize(12).TextColor(t.TextMuted).LineHeight(1.5).FillWidth()
			}
		}
	})
}
