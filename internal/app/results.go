package app

import (
	"fmt"
	"regexp"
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

var quoteEllipsisRe = regexp.MustCompile(`(?:\.{3,}|…+)`)

func collectEvidenceQuotes(details []scoring.QuestionResult, startQ, endQ int) []string {
	var quotes []string
	for _, d := range details {
		if d.Number < startQ || d.Number > endQ || strings.TrimSpace(d.Explanation) == "" {
			continue
		}
		for _, sec := range parseExplanationSections(d.Explanation) {
			if sec.Kind != "quote" {
				continue
			}
			for _, seg := range quoteEllipsisRe.Split(sec.Content, -1) {
				seg = strings.TrimSpace(seg)
				if len(seg) >= 14 {
					quotes = append(quotes, seg)
				}
			}
		}
	}
	return quotes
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

func buildReviewHighlightedSpans(text string, fs float32, fg ui.Color, kw map[string]bool, quotes []string) []ui.Span {
	if len(kw) == 0 && len(quotes) == 0 {
		return []ui.Span{{Text: text, Size: fs, Color: fg}}
	}
	runes := []rune(text)
	if len(runes) == 0 {
		return []ui.Span{{Text: text, Size: fs, Color: fg}}
	}
	// 0 = normal, 1 = evidence sentence from explanation, 2 = exact answer keyword
	mask := make([]uint8, len(runes))

	if len(quotes) > 0 {
		normText, idxMap := normalizeForMatch(runes)
		if len(normText) > 0 {
			for _, q := range quotes {
				normQ, _ := normalizeForMatch([]rune(q))
				if len(normQ) < 12 {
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
					// Convert byte offsets in normText to rune offsets in idxMap
					rStartIdx := len([]rune(normText[:byteStart]))
					rEndIdx := len([]rune(normText[:byteEnd]))
					if rStartIdx < len(idxMap) && rEndIdx > rStartIdx && rEndIdx-1 < len(idxMap) {
						origS := idxMap[rStartIdx]
						origE := idxMap[rEndIdx-1] + 1
						for k := origS; k < origE && k < len(mask); k++ {
							if mask[k] < 1 {
								mask[k] = 1
							}
						}
					}
					searchFrom = byteEnd
				}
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
					mask[k] = 2
				}
			}
		}
	}

	spans := make([]ui.Span, 0, 16)
	segStart := 0
	for i := 1; i <= len(runes); i++ {
		if i == len(runes) || mask[i] != mask[segStart] {
			sp := ui.Span{Text: string(runes[segStart:i]), Size: fs, Color: fg}
			switch mask[segStart] {
			case 1:
				sp.Background = ui.Hex("#fef08a")
				sp.Color = ui.Hex("#713f12")
			case 2:
				sp.Background = ui.Hex("#fde047")
				sp.Color = ui.Hex("#713f12")
			}
			spans = append(spans, sp)
			segStart = i
		}
	}
	return spans
}

func buildKeywordHighlightedSpans(text string, fs float32, fg ui.Color, kw map[string]bool) []ui.Span {
	return buildReviewHighlightedSpans(text, fs, fg, kw, nil)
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

func speakerColorMap(lines []pack.TranscriptLine) map[string]speakerStyle {
	m := make(map[string]speakerStyle)
	idx := 0
	for _, l := range lines {
		key := strings.TrimSpace(l.Speaker)
		if key == "" {
			continue
		}
		if _, exists := m[key]; !exists {
			m[key] = speakerPalette[idx%len(speakerPalette)]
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
					ui.Box(c).Padding(4, 11).Radius(999).Background(ui.Hex("#eff6ff")).Border(1, ui.Hex("#bfdbfe")).Children(func() {
						ui.Textf(c, "Listening %.1f (%d/%d)", lScore.Band, lScore.RawScore, lScore.Total).FontSize(12).Bold().TextColor(ui.Hex("#1d4ed8"))
					})
				}
				ui.Box(c).Padding(4, 11).Radius(999).Background(ui.Hex("#ecfdf5")).Border(1, ui.Hex("#a7f3d0")).Children(func() {
					ui.Textf(c, "Reading %d/%d", rScore.RawScore, rScore.Total).FontSize(12).Bold().TextColor(ui.Hex("#047857"))
				})
				if a.ConfirmResetPackID == a.ActiveTest.ID {
					if ui.Button(c.Key("res-rst-cancel"), "Cancel").Clicked() {
						a.ConfirmResetPackID = ""
					}
					if ui.Button(c.Key("res-rst-ok"), "Confirm Restart").TextColor(ui.Hex("#dc2626")).Clicked() {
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
						ui.Text(c, "LISTENING").FontSize(11).Bold().TextColor(ui.Hex("#64748b"))
						ui.Textf(c, "Band %.1f", lScore.Band).FontSize(20).Bold().TextColor(ui.Hex("#1d4ed8"))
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
					ui.Text(c, "READING").FontSize(11).Bold().TextColor(ui.Hex("#64748b"))
					if rScore.Total >= 35 {
						ui.Textf(c, "Band %.1f", rScore.Band).FontSize(20).Bold().TextColor(ui.Hex("#047857"))
					} else {
						ui.Textf(c, "%.0f%% Accuracy", rPct*100).FontSize(18).Bold().TextColor(ui.Hex("#047857"))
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
				ui.Column(c).Grow(1).MinWidth(0).Padding(12, 16).Radius(10).Background(t.Surface).Border(1, t.Border).Gap(6).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "WRITING").FontSize(11).Bold().TextColor(ui.Hex("#64748b"))
						if w1Words+w2Words == 0 {
							ui.Text(c, "Not Attempted").FontSize(15).Bold().TextColor(t.TextMuted)
						} else {
							ui.Text(c, "Self-Review").FontSize(15).Bold().TextColor(ui.Hex("#7e22ce"))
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

func (a *App) viewResultsListening(c *ui.Context, lScore scoring.SectionScore) {
	t := c.Theme()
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
	spkColors := speakerColorMap(part.Transcript)
	startQ := (part.PartNumber-1)*10 + 1
	endQ := part.PartNumber * 10
	partKeywords := collectAnswerKeywords(lScore.Details, startQ, endQ)
	pos := a.Audio.Position()
	dur := a.Audio.Duration()
	posSec := pos.Seconds()
	durSec := dur.Seconds()
	if durSec < 1 {
		durSec = 1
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
						ui.Box(c).Padding(4, 10).Radius(999).Background(ui.Hex("#ecfdf5")).Border(1, ui.Hex("#a7f3d0")).Children(func() {
							ui.Text(c, "Word-Synced · Click any word").FontSize(11).Bold().TextColor(ui.Hex("#047857"))
						})
					}
				})
			})

			// Sleek Audio Studio Transport Bar
			ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).AlignItems(ui.Center).Gap(8).Children(func() {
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
				ui.Column(c).FillWidth().Gap(8).Padding(2, 4, 16, 4).Children(func() {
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

						rowBg := ui.Hex("#ffffff")
						rowBdr := ui.Hex("#edf0f5")
						if isPlayingLine {
							rowBg = ui.Hex("#eff6ff")
							rowBdr = ui.Hex("#93c5fd")
						}

						spk := strings.TrimSpace(line.Speaker)
						st, ok := spkColors[spk]
						if !ok {
							st = speakerPalette[0]
						}

						ui.Row(c.Key(fmt.Sprintf("trl-%d-%d", part.PartNumber, li))).FillWidth().
							Padding(10, 12).Radius(10).Background(rowBg).Border(1, rowBdr).Gap(10).AlignItems(ui.Start).Children(func() {
							// Left column: Colored speaker pill + clickable timestamp
							ui.Column(c).Width(84).Shrink(0).Gap(4).Children(func() {
								ui.Box(c).Padding(2, 8).Radius(999).Background(st.bg).Children(func() {
									ui.Text(c, spk).FontSize(11).Bold().TextColor(st.fg)
								})
								if hasTS {
									tsEl := ui.Box(c.Key(fmt.Sprintf("trts-%d-%d", part.PartNumber, li))).Padding(1, 4).Radius(4).Cursor(ui.CursorPointer)
									if tsEl.Hovered() {
										tsEl.Background(ui.Hex("#e2e8f0"))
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
									wKey := fmt.Sprintf("w-%d-%d-%d", part.PartNumber, li, wi)
									isCur := wi == activeIdx
									isKW := a.HighlightKeywords && partKeywords[normalizeKeywordToken(w)]
									wBg := ui.RGBA(0, 0, 0, 0)
									wFg := t.Text
									if isCur {
										wBg = ui.Hex("#2563eb")
										wFg = ui.Hex("#ffffff")
									} else if isKW {
										wBg = ui.Hex("#fef08a")
										wFg = ui.Hex("#854d0e")
									} else if isPlayingLine && activeIdx >= 0 && wi > activeIdx {
										wFg = t.TextMuted
									}

									wBox := ui.Box(c.Key(wKey)).Padding(1, 3).Radius(4).Background(wBg).Cursor(ui.CursorPointer)
									if !isCur && wBox.Hovered() {
										wBox.Background(ui.Hex("#dbeafe"))
									}
									wBox.Children(func() {
										// Keep constant font weight (no Bold toggle) so active word never shifts width or wraps lines
										ui.Text(c, w).FontSize(13.5).TextColor(wFg)
									})
									if wBox.Clicked() {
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
					}
				})
			})
		})

		// Right: Answer Breakdown for this Part
		ui.Scroll(c.Key("rev-ans-" + strconv.Itoa(part.PartNumber))).Width(410).Shrink(0).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(10).Padding(0, 2, 16, 2).Children(func() {
				startQ := (part.PartNumber-1)*10 + 1
				endQ := part.PartNumber * 10
				for _, d := range lScore.Details {
					if d.Number < startQ || d.Number > endQ {
						continue
					}
					a.viewAnswerCard(c, d)
				}
			})
		})
	})
}

func (a *App) viewResultsReading(c *ui.Context, rScore scoring.SectionScore) {
	t := c.Theme()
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
	var quotes []string
	if a.HighlightKeywords {
		kw = collectAnswerKeywords(rScore.Details, minQ, maxQ)
		quotes = collectEvidenceQuotes(rScore.Details, minQ, maxQ)
	}

	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Padding(16, 24).Gap(18).AlignItems(ui.Stretch).Children(func() {
		// Left: Reading Passage with Answer Keyword Highlighting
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
					}
				}
				a.viewKeywordsToggle(c, "rev-r-kw")
			})

			ui.Scroll(c.Key("rev-r-pass-" + strconv.Itoa(passage.PartNumber))).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(16).Padding(2, 4, 16, 4).Children(func() {
					ui.Text(c, passage.Title).FontSize(20).Bold().LineHeight(1.35).TextColor(t.Text).FillWidth()
					if passage.Subtitle != "" {
						ui.Text(c, passage.Subtitle).FontSize(14.5).LineHeight(1.6).TextColor(t.TextMuted).FillWidth()
					}
					for idx, para := range passage.Paragraphs {
						ui.Row(c.Key(fmt.Sprintf("rev-rpara-%d-%d", passage.PartNumber, idx))).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
							if para.Label != "" {
								ui.Text(c, para.Label).FontSize(15.5).Bold().LineHeight(1.85).TextColor(t.Text).Width(22).Shrink(0)
							}
							spans := buildReviewHighlightedSpans(para.Text, 15.5, t.Text, kw, quotes)
							ui.RichText(c.Key(fmt.Sprintf("rev-rrt-%d-%d", passage.PartNumber, idx)), spans...).FontSize(15.5).Grow(1).MinWidth(0).LineHeight(1.85)
						})
					}
				})
			})
		})

		// Right: Answer Breakdown for this Passage
		ui.Scroll(c.Key("rev-reading-" + strconv.Itoa(passage.PartNumber))).Width(430).Shrink(0).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(10).Padding(0, 2, 16, 2).Children(func() {
				for _, d := range rScore.Details {
					if d.Number < minQ || d.Number > maxQ {
						continue
					}
					a.viewAnswerCard(c, d)
				}
			})
		})
	})
}

func (a *App) viewResultsWriting(c *ui.Context) {
	t := c.Theme()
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
							ui.Column(c).Grow(1).MinWidth(0).Padding(12, 14).Radius(8).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).Gap(6).Children(func() {
								ui.Text(c, "Your Response").FontSize(12).Bold().TextColor(t.TextMuted)
								txt := item.user
								if strings.TrimSpace(txt) == "" {
									txt = "(No response written)"
								}
								ui.Text(c, txt).FontSize(13.5).LineHeight(1.6).TextColor(t.Text).FillWidth()
							})
							ui.Column(c).Grow(1).MinWidth(0).Padding(12, 14).Radius(8).Background(ui.Hex("#f0fdf4")).Border(1, ui.Hex("#bbf7d0")).Gap(6).Children(func() {
								ui.Text(c, "Band 8.5 Model Sample").FontSize(12).Bold().TextColor(ui.Hex("#15803d"))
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

func (a *App) viewAnswerCard(c *ui.Context, d scoring.QuestionResult) {
	t := c.Theme()
	pillBg := ui.Hex("#fef2f2")
	pillFg := ui.Hex("#dc2626")
	badge := "Wrong"
	if d.IsCorrect {
		pillBg = ui.Hex("#ecfdf5")
		pillFg = ui.Hex("#047857")
		badge = "Correct"
	} else if strings.TrimSpace(d.UserAnswer) == "" {
		pillBg = ui.Hex("#f1f5f9")
		pillFg = ui.Hex("#64748b")
		badge = "Blank"
	}

	ui.Column(c.Key(fmt.Sprintf("ac-%d", d.Number))).FillWidth().Padding(12, 14).Radius(10).
		Background(t.Surface).Border(1, t.Border).Gap(6).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "Question %d", d.Number).FontSize(13.5).Bold().TextColor(t.Text)
			ui.Box(c).Padding(2, 8).Radius(999).Background(pillBg).Children(func() {
				ui.Text(c, badge).FontSize(11).Bold().TextColor(pillFg)
			})
		})
		if d.Prompt != "" {
			ui.Text(c, d.Prompt).FontSize(12.5).TextColor(ui.Hex("#334155")).LineHeight(1.45).FillWidth()
		}
		ua := formatOptionLabel(d.UserAnswer, d.Options)
		if strings.TrimSpace(ua) == "" {
			ua = "—"
		}
		keyParts := make([]string, 0, len(d.CorrectAnswers))
		for _, ans := range d.CorrectAnswers {
			keyParts = append(keyParts, formatOptionLabel(ans, d.Options))
		}
		ui.Textf(c, "Your answer: %s   ·   Key: %s", ua, strings.Join(keyParts, " / ")).FontSize(12.5).Bold().TextColor(t.Text).FillWidth()
		if d.Explanation != "" {
			viewFormattedExplanation(c, d.Number, d.Explanation)
		}
	})
}

type explanationSection struct {
	Kind    string // "locate", "quote", "trans", "prompt_trans", "analysis", "plain"
	Label   string
	Content string
}

var explanationLabelRe = regexp.MustCompile(`(?:^|[\n\r]|\s+)((?:（\d+）|\(\d+\))?\s*题目\s*\d+|题目翻译|题干翻译|正确答案|答案解析|考点解析|答案|原文定位|定位句|定位|原文依据|原文翻译|原文|参考译文|译文|同义替换|干扰项|解析|Evidence|Explanation)\s*[：:]\s*`)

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
	sections := parseExplanationSections(raw)
	if len(sections) == 1 && sections[0].Kind == "plain" {
		ui.Text(c, sections[0].Content).FontSize(12).TextColor(t.TextMuted).LineHeight(1.5).FillWidth()
		return
	}

	ui.Column(c.Key(fmt.Sprintf("exp-%d", qNum))).FillWidth().Gap(6).Padding(4, 0, 0, 0).Children(func() {
		for idx, sec := range sections {
			switch sec.Kind {
			case "locate":
				ui.Row(c.Key(fmt.Sprintf("exp-loc-%d-%d", qNum, idx))).FillWidth().Children(func() {
					ui.Row(c).Padding(3, 8).Radius(6).Background(ui.Hex("#eff6ff")).Border(1, ui.Hex("#dbeafe")).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sec.Label).FontSize(11).Bold().TextColor(ui.Hex("#1d4ed8")).Shrink(0)
						ui.Text(c, "·").FontSize(11).TextColor(ui.Hex("#93c5fd")).Shrink(0)
						ui.Text(c, sec.Content).FontSize(11.5).TextColor(ui.Hex("#1e40af"))
					})
				})

			case "quote":
				ui.Column(c.Key(fmt.Sprintf("exp-q-%d-%d", qNum, idx))).FillWidth().Padding(8, 10, 8, 12).Radius(6).
					Background(ui.Hex("#f8fafc")).BorderWidth(0, 0, 0, 3).BorderColor(ui.Hex("#3b82f6")).Gap(3).Children(func() {
					ui.Text(c, sec.Label).FontSize(10.5).Bold().TextColor(ui.Hex("#3b82f6"))
					ui.Text(c, sec.Content).FontSize(12).TextColor(ui.Hex("#1e293b")).LineHeight(1.5).FillWidth()
				})

			case "trans", "prompt_trans":
				ui.Row(c.Key(fmt.Sprintf("exp-tr-%d-%d", qNum, idx))).FillWidth().Gap(6).AlignItems(ui.Start).Children(func() {
					ui.Box(c).Padding(1, 5).Radius(4).Background(ui.Hex("#f1f5f9")).Shrink(0).Children(func() {
						ui.Text(c, sec.Label).FontSize(10.5).Bold().TextColor(ui.Hex("#64748b"))
					})
					ui.Text(c, sec.Content).FontSize(11.5).TextColor(t.TextMuted).LineHeight(1.45).Grow(1).MinWidth(0)
				})

			case "analysis":
				ui.Column(c.Key(fmt.Sprintf("exp-an-%d-%d", qNum, idx))).FillWidth().Padding(8, 10).Radius(6).
					Background(ui.Hex("#fffbeb")).Border(1, ui.Hex("#fde68a")).Gap(3).Children(func() {
					ui.Text(c, sec.Label).FontSize(10.5).Bold().TextColor(ui.Hex("#b45309"))
					ui.Text(c, sec.Content).FontSize(12).TextColor(ui.Hex("#1e293b")).LineHeight(1.5).FillWidth()
				})

			default:
				ui.Text(c, sec.Content).FontSize(12).TextColor(t.TextMuted).LineHeight(1.5).FillWidth()
			}
		}
	})
}
