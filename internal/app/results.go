package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/ielts-native/internal/pack"
	"github.com/jiayx/ielts-native/internal/scoring"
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

func buildKeywordHighlightedSpans(text string, fs float32, fg ui.Color, kw map[string]bool) []ui.Span {
	if len(kw) == 0 {
		return []ui.Span{{Text: text, Size: fs, Color: fg}}
	}
	words := strings.Fields(text)
	spans := make([]ui.Span, 0, len(words)*2)
	for i, w := range words {
		sp := ui.Span{Text: w, Size: fs, Color: fg}
		if kw[normalizeKeywordToken(w)] {
			sp.Background = ui.Hex("#fef08a")
			sp.Color = ui.Hex("#854d0e")
		}
		spans = append(spans, sp)
		if i < len(words)-1 {
			spans = append(spans, ui.Span{Text: " ", Size: fs, Color: fg})
		}
	}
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
				ui.Box(c).Padding(4, 11).Radius(999).Background(ui.Hex("#eff6ff")).Border(1, ui.Hex("#bfdbfe")).Children(func() {
					ui.Textf(c, "Listening %.1f (%d/%d)", lScore.Band, lScore.RawScore, lScore.Total).FontSize(12).Bold().TextColor(ui.Hex("#1d4ed8"))
				})
				ui.Box(c).Padding(4, 11).Radius(999).Background(ui.Hex("#ecfdf5")).Border(1, ui.Hex("#a7f3d0")).Children(func() {
					ui.Textf(c, "Reading %.1f (%d/%d)", rScore.Band, rScore.RawScore, rScore.Total).FontSize(12).Bold().TextColor(ui.Hex("#047857"))
				})
				if a.ConfirmResetPackID == a.ActiveTest.ID {
					if ui.Button(c.Key("res-rst-cancel"), "Cancel").Clicked() {
						a.ConfirmResetPackID = ""
					}
					if ui.Button(c.Key("res-rst-ok"), "Confirm Restart").TextColor(ui.Hex("#dc2626")).Clicked() {
						a.RestartTest(a.ActiveTest.ID)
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

			// Reading Score Card
			ui.Column(c).Grow(1).MinWidth(0).Padding(12, 16).Radius(10).Background(t.Surface).Border(1, t.Border).Gap(6).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "READING").FontSize(11).Bold().TextColor(ui.Hex("#64748b"))
					ui.Textf(c, "Band %.1f", rScore.Band).FontSize(20).Bold().TextColor(ui.Hex("#047857"))
				})
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "%d / %d Correct", rScore.RawScore, rScore.Total).FontSize(13).Bold().TextColor(t.Text)
					ui.Textf(c, "%.0f%%", rPct*100).FontSize(12).TextColor(t.TextMuted)
				})
				ui.Progress(c, rPct).FillWidth()
			})

			// Writing Summary Card (separate from objective L+R band scoring)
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
		})

		// Modern Segmented Section Tabs (strictly 1 item per tab — no duplicate buttons)
		ui.Row(c).FillWidth().Padding(10, 24).Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).AlignItems(ui.Center).Children(func() {
			tabs := []struct{ id, label string }{
				{"listening", "Listening Intensive"},
				{"reading", "Reading Breakdown"},
				{"writing", "Writing & Samples"},
			}
			ui.Row(c).Padding(3).Radius(10).Background(ui.Hex("#f1f5f9")).Gap(2).Children(func() {
				for _, tab := range tabs {
					active := a.ResultsTab == tab.id
					bg := ui.RGBA(0, 0, 0, 0)
					fg := ui.Hex("#475569")
					if active {
						bg = ui.Hex("#ffffff")
						fg = ui.Hex("#0f172a")
					}
					el := ui.Box(c.Key("rtab-"+tab.id)).Padding(6, 14).Radius(7).Background(bg).Cursor(ui.CursorPointer)
					if active {
						el.Border(1, ui.Hex("#e2e6ee"))
					} else if el.Hovered() {
						el.Background(ui.Hex("#e5eaf2"))
					}
					el.Children(func() {
						txt := ui.Text(c, tab.label).FontSize(13).TextColor(fg)
						if active {
							txt.Bold()
						}
					})
					if el.Clicked() {
						a.ResultsTab = tab.id
						if tab.id == "listening" {
							a.loadPartAudio(a.ReviewPart)
						} else {
							a.Audio.Pause()
						}
					}
				}
			})
		})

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
			// Part Selector Pill Bar (strictly 1 item per part — no duplicates!)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				ui.Row(c).Padding(3).Radius(9).Background(ui.Hex("#f1f5f9")).Gap(2).Children(func() {
					for _, p := range a.ActiveTest.Listening.Parts {
						active := p.PartNumber == a.ReviewPart
						bg := ui.RGBA(0, 0, 0, 0)
						fg := ui.Hex("#475569")
						if active {
							bg = ui.Hex("#ffffff")
							fg = ui.Hex("#0f172a")
						}
						el := ui.Box(c.Key(fmt.Sprintf("rev-p-%d", p.PartNumber))).Padding(5, 13).Radius(6).Background(bg).Cursor(ui.CursorPointer)
						if active {
							el.Border(1, ui.Hex("#e2e6ee"))
						} else if el.Hovered() {
							el.Background(ui.Hex("#e5eaf2"))
						}
						el.Children(func() {
							txt := ui.Textf(c, "Part %d", p.PartNumber).FontSize(12.5).TextColor(fg)
							if active {
								txt.Bold()
							}
						})
						if el.Clicked() {
							a.ReviewPart = p.PartNumber
							a.loadPartAudio(p.PartNumber)
						}
					}
				})

				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					kwBg := ui.Hex("#f1f5f9")
					kwFg := ui.Hex("#475569")
					kwBdr := ui.Hex("#e2e8f0")
					if a.HighlightKeywords {
						kwBg = ui.Hex("#fef9c3")
						kwFg = ui.Hex("#854d0e")
						kwBdr = ui.Hex("#fde047")
					}
					kwBtn := ui.Box(c.Key("rev-l-kw")).Padding(4, 10).Radius(999).Background(kwBg).Border(1, kwBdr).Cursor(ui.CursorPointer)
					kwBtn.Children(func() {
						lbl := "Keywords: Off"
						if a.HighlightKeywords {
							lbl = "Keywords: On"
						}
						ui.Text(c, lbl).FontSize(11).Bold().TextColor(kwFg)
					})
					if kwBtn.Clicked() {
						a.HighlightKeywords = !a.HighlightKeywords
					}

					if len(timings) == len(part.Transcript) && len(timings) > 0 {
						ui.Box(c).Padding(4, 10).Radius(999).Background(ui.Hex("#ecfdf5")).Border(1, ui.Hex("#a7f3d0")).Children(func() {
							ui.Text(c, "Word-Synced · Click any word").FontSize(11).Bold().TextColor(ui.Hex("#047857"))
						})
					}
				})
			})

			// Sleek Audio Studio Transport Bar
			ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).AlignItems(ui.Center).Gap(8).Children(func() {
				showPause := a.Audio.Playing() || (a.Scrubbing && a.ScrubWasPlaying)
				revPlayBtn := ui.ButtonBase(c.Key("rev-play")).Width(36).Height(30).Radius(6).Background(t.Accent).Cursor(ui.CursorPointer)
				if revPlayBtn.Hovered() {
					revPlayBtn.Background(t.AccentHover)
				}
				revPlayBtn.Children(func() {
					if showPause {
						ui.Icon(c, svgPauseIcon).Size(14, 14).TextColor(ui.Hex("#ffffff"))
					} else {
						ui.Icon(c, svgPlayIcon).Size(14, 14).TextColor(ui.Hex("#ffffff"))
					}
				})
				if revPlayBtn.Clicked() {
					a.Audio.Toggle()
				}
				if ui.Button(c.Key("rev-b5"), "-5s").Clicked() {
					a.Audio.Seek(pos - 5*time.Second)
				}
				displaySec := posSec
				if a.Scrubbing {
					displaySec = a.ScrubPos
				}
				ui.Text(c, formatDuration(time.Duration(displaySec*float64(time.Second)))).FontSize(12).Bold().TextColor(t.Text)
				slVal := displaySec
				sl := ui.Slider(c.Key("rev-seek"), &slVal, 0, durSec).Grow(1)
				_, pressing := sl.PressedButton()
				if pressing || sl.Pressed() {
					if !a.Scrubbing {
						a.Scrubbing = true
						a.ScrubWasPlaying = a.Audio.Playing()
						a.Audio.Pause()
					}
					a.ScrubPos = slVal
				} else if a.Scrubbing {
					a.Scrubbing = false
					target := time.Duration(a.ScrubPos * float64(time.Second))
					if a.ScrubWasPlaying {
						a.Audio.SeekAndPlay(target)
					} else {
						a.Audio.Seek(target)
					}
				} else if sl.Changed() {
					a.Audio.Seek(time.Duration(slVal * float64(time.Second)))
				}
				ui.Text(c, formatDuration(dur)).FontSize(12).TextColor(t.TextMuted)
				if ui.Button(c.Key("rev-f5"), "+5s").Clicked() {
					a.Audio.Seek(pos + 5*time.Second)
				}
				spd := fmt.Sprintf("%.2gx", a.Audio.Speed())
				if ui.Button(c.Key("rev-spd"), spd).Width(48).Clicked() {
					next := 1.0
					switch {
					case a.Audio.Speed() < 0.95:
						next = 1.0
					case a.Audio.Speed() < 1.1:
						next = 1.15
					case a.Audio.Speed() < 1.2:
						next = 1.25
					default:
						next = 0.85
					}
					a.Audio.SetSpeed(next)
				}
			})

			// Transcript List: Colored Speaker Pills + Click-Any-Word Audio Seeking + 60fps Karaoke
			ui.Scroll(c.Key("rev-tr-"+strconv.Itoa(part.PartNumber))).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Padding(2, 4, 16, 4).Children(func() {
					playhead := posSec + 0.04
					for li, line := range part.Transcript {
						hasTS := li < len(timings)
						var lineStart, lineEnd float64
						if hasTS {
							lineStart = timings[li].Start
							lineEnd = timings[li].End
						}
						isPlayingLine := a.Audio.Playing() && hasTS && playhead >= lineStart && playhead <= lineEnd+0.5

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

							// Right column: Wrapping row of individually clickable words
							words := strings.Fields(line.Text)
							hasWordTS := hasTS && len(timings[li].Words) == len(words)
							// Normalize zero-duration Whisper words (e.g. "Oh," [185.9, 185.9] before "hello." [185.9, 186.32])
							// by splitting the shared start-time interval evenly so every word gets highlighted cleanly.
							var effWords []pack.WordTiming
							if hasWordTS {
								effWords = make([]pack.WordTiming, len(words))
								copy(effWords, timings[li].Words)
								for i := 0; i < len(effWords); {
									if effWords[i][1] <= effWords[i][0] {
										j := i + 1
										for j < len(effWords) && effWords[j][0] == effWords[i][0] && effWords[j][1] <= effWords[j][0] {
											j++
										}
										if j < len(effWords) && effWords[j][0] == effWords[i][0] && effWords[j][1] > effWords[j][0] {
											start := effWords[i][0]
											end := effWords[j][1]
											step := (end - start) / float64(j-i+1)
											for k := i; k <= j; k++ {
												effWords[k][0] = start + float64(k-i)*step
												effWords[k][1] = start + float64(k-i+1)*step
											}
											i = j + 1
											continue
										}
									}
									i++
								}
							}

							activeIdx := -1
							if isPlayingLine && hasWordTS {
								for wi := len(words) - 1; wi >= 0; wi-- {
									wt := effWords[wi]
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
		ui.Scroll(c.Key("rev-ans-"+strconv.Itoa(part.PartNumber))).Width(410).Shrink(0).FillHeight().Children(func() {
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
	if a.HighlightKeywords {
		kw = collectAnswerKeywords(rScore.Details, minQ, maxQ)
	}

	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Padding(16, 24).Gap(18).AlignItems(ui.Stretch).Children(func() {
		// Left: Reading Passage with Answer Keyword Highlighting
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Surface).Border(1, t.Border).Radius(12).Padding(16).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				ui.Row(c).Padding(3).Radius(9).Background(ui.Hex("#f1f5f9")).Gap(2).Children(func() {
					for _, p := range a.ActiveTest.Reading.Passages {
						active := p.PartNumber == passage.PartNumber
						bg := ui.RGBA(0, 0, 0, 0)
						fg := ui.Hex("#475569")
						if active {
							bg = ui.Hex("#ffffff")
							fg = ui.Hex("#0f172a")
						}
						el := ui.Box(c.Key(fmt.Sprintf("rev-rp-%d", p.PartNumber))).Padding(5, 13).Radius(6).Background(bg).Cursor(ui.CursorPointer)
						if active {
							el.Border(1, ui.Hex("#e2e6ee"))
						} else if el.Hovered() {
							el.Background(ui.Hex("#e5eaf2"))
						}
						el.Children(func() {
							txt := ui.Textf(c, "Passage %d", p.PartNumber).FontSize(12.5).TextColor(fg)
							if active {
								txt.Bold()
							}
						})
						if el.Clicked() {
							a.ReviewReadingPart = p.PartNumber
						}
					}
				})

				kwBg := ui.Hex("#f1f5f9")
				kwFg := ui.Hex("#475569")
				kwBdr := ui.Hex("#e2e8f0")
				if a.HighlightKeywords {
					kwBg = ui.Hex("#fef9c3")
					kwFg = ui.Hex("#854d0e")
					kwBdr = ui.Hex("#fde047")
				}
				kwBtn := ui.Box(c.Key("rev-r-kw")).Padding(4, 10).Radius(999).Background(kwBg).Border(1, kwBdr).Cursor(ui.CursorPointer)
				kwBtn.Children(func() {
					lbl := "Keywords: Off"
					if a.HighlightKeywords {
						lbl = "Keywords: On"
					}
					ui.Text(c, lbl).FontSize(11).Bold().TextColor(kwFg)
				})
				if kwBtn.Clicked() {
					a.HighlightKeywords = !a.HighlightKeywords
				}
			})

			ui.Scroll(c.Key("rev-r-pass-"+strconv.Itoa(passage.PartNumber))).FillWidth().Grow(1).Children(func() {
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
							spans := buildKeywordHighlightedSpans(para.Text, 15.5, t.Text, kw)
							ui.RichText(c.Key(fmt.Sprintf("rev-rrt-%d-%d", passage.PartNumber, idx)), spans...).FontSize(15.5).Grow(1).MinWidth(0).LineHeight(1.85)
						})
					}
				})
			})
		})

		// Right: Answer Breakdown for this Passage
		ui.Scroll(c.Key("rev-reading-"+strconv.Itoa(passage.PartNumber))).Width(430).Shrink(0).FillHeight().Children(func() {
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
			clean := optPrefixRe.ReplaceAllString(o.Label, "")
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
			ui.Text(c, d.Explanation).FontSize(12).TextColor(t.TextMuted).LineHeight(1.45).FillWidth()
		}
	})
}
