package app

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/scoring"
	"github.com/jiayx/prep9/internal/state"
)

var (
	optPrefixRe        = regexp.MustCompile(`^[A-Za-z0-9]+\s*[.):-]\s+`)
	blankPlaceholderRe = regexp.MustCompile(`_{3,}`)
)

// stripOptionPrefix removes leading option keys such as "A. ", "A) ", or "A " when value == "A".
func stripOptionPrefix(value, label string) string {
	s := strings.TrimSpace(optPrefixRe.ReplaceAllString(strings.TrimSpace(label), ""))
	val := strings.TrimSpace(value)
	if val != "" && len(s) > len(val) && strings.EqualFold(s[:len(val)], val) {
		rest := s[len(val):]
		if len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
			return strings.TrimSpace(rest)
		}
	}
	return s
}

var blankTokenRe = regexp.MustCompile(`(\{\{\d+\}\})`)

func (a *App) viewExam(c *ui.Context) {
	if a.ActiveTest == nil {
		a.Screen = ScreenHome
		return
	}

	// Official Inspera: block Cmd+F / Ctrl+F in-page find during active exam
	_ = c.Shortcut(ui.Cmd, ui.KeyF)
	_ = c.Shortcut(ui.Ctrl, ui.KeyF)

	pal := paletteFor(a.State.Settings.Contrast)
	fs := baseFontSize(a.State.Settings.TextSize)
	att := a.activeAttempt()

	if a.HideScreen {
		ui.Column(c).Fill().Center().Gap(16).Background(ui.Hex("#0f172a")).Children(func() {
			ui.Text(c, "IELTS").FontSize(36).Bold().TextColor(ui.Hex("#e31837"))
			ui.Text(c, "Screen Hidden").FontSize(22).Bold().TextColor(ui.Hex("#ffffff"))
			ui.Text(c, "Your test screen is hidden for privacy. The timer continues running.").FontSize(14).TextColor(ui.Hex("#cbd5e1"))
			if ui.PrimaryButton(c.Key("resume-hide"), "Resume Test").Clicked() {
				a.HideScreen = false
			}
		})
		return
	}

	if a.OptionsOpen {
		a.viewOptionsOverlay(c, pal)
		return
	}

	if a.ConfirmSubmit {
		a.viewConfirmSubmit(c, pal, att)
		return
	}

	// Outer Inspera frame: shifts exam shell leftwards when 300px right-side Notes drawer opens
	examRoot := ui.Row(c.Key("exam-root")).Fill().AlignItems(ui.Stretch).Background(pal.Surface)
	examRoot.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(pal.Surface).Children(func() {
			a.viewExamHeader(c, pal, att)

			// Main Section Body
			ui.Column(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
				switch a.ActiveSection {
				case "listening":
					a.viewListeningBody(c, pal, fs, att)
				case "reading":
					a.viewReadingBody(c, pal, fs, att)
				case "writing":
					a.viewWritingBody(c, pal, fs, att)
				}
			})

			a.viewExamFooter(c, pal, att)
		})

		// Right-side 300px docked Notes drawer (Reading & Listening only; hidden in Writing)
		if a.NotesOpen && a.ActiveSection != "writing" {
			a.viewNotesDrawer(c, pal, att)
		}
	})
	// Clicking anywhere outside an active highlight popover dismisses it without blocking scroll
	if examRoot.Clicked() && a.AnnUI.HighlightMenu != nil {
		a.AnnUI.HighlightMenu = nil
	}

	a.viewAnnotationPopovers(c, pal, att)
	a.viewHeadingDragGhost(c, pal)
}

func (a *App) viewExamHeader(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	rem := 0
	if att != nil {
		rem = att.RemainingSec[a.ActiveSection]
	}
	isCritical := (a.ActiveSection == "listening" && rem <= 60) || (a.ActiveSection != "listening" && rem <= 300)
	isAlert := (a.ActiveSection == "listening" && rem <= 120) || (a.ActiveSection != "listening" && rem <= 600)

	var timerLabel string
	if isCritical || a.ShowExactSec {
		timerLabel = fmt.Sprintf("%02d:%02d remaining", rem/60, rem%60)
	} else {
		timerLabel = fmt.Sprintf("%d minutes left", (rem+59)/60)
	}
	timerColor := pal.TextSecondary
	if isAlert || isCritical {
		timerColor = pal.AlertRed
	}

	notesCount := 0
	if att != nil {
		for _, ann := range att.Annotations {
			if ann.Note != nil {
				notesCount++
			}
		}
	}

	bar := c.TitleBar()
	leftPad := max(bar.Left+12, 20)
	hdrH := max(bar.Height+12, 56)

	ui.Row(c).FillWidth().Height(hdrH).Shrink(0).Padding(0, 20, 0, leftPad).Background(pal.Surface).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).AlignItems(ui.Center).Justify(ui.SpaceBetween).DragWindow().Children(func() {
		// Left: Red IELTS mark + 2-line Candidate ID & Timer
		ui.Row(c).AlignItems(ui.Center).Gap(18).Children(func() {
			if ui.Text(c.Key("brand-back"), "IELTS").FontSize(24).Bold().TextColor(pal.BrandRed).Cursor(ui.CursorPointer).Clicked() {
				a.Audio.Close()
				a.Screen = ScreenHome
			}
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, a.State.CandidateID).FontSize(13).Bold().TextColor(pal.Text)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					lbl := timerLabel
					if a.ExamMode == "single" && a.ExamPaused {
						lbl += " (Paused)"
					}
					if ui.Text(c.Key("timer-toggle"), lbl).FontSize(12).TextColor(timerColor).Cursor(ui.CursorPointer).Clicked() {
						a.ShowExactSec = !a.ShowExactSec
					}
					if a.ExamMode == "single" {
						pLbl := "Pause"
						if a.ExamPaused {
							pLbl = "Resume"
						}
						pb := ui.ButtonBase(c.Key("timer-pause")).Padding(1, 7).Radius(4).Background(pal.SurfaceAlt).Border(1, pal.Border).Cursor(ui.CursorPointer)
						pb.Children(func() {
							ui.Text(c, pLbl).FontSize(10.5).Bold().TextColor(pal.TextSecondary)
						})
						if pb.Clicked() {
							a.ExamPaused = !a.ExamPaused
						}
					}
				})
			})
		})

		// Right: Official Inspera clean icon/action cluster
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if a.ActiveSection == "listening" {
				vol := a.Audio.Volume()
				ui.Text(c, "Vol").FontSize(11).TextColor(pal.TextMuted)
				if ui.Slider(c.Key("hdr-vol"), &vol, 0, 1).Width(72).Changed() {
					a.Audio.SetVolume(vol)
				}
			}
			if a.Window != nil {
				fsLabel := "Full"
				if a.Window.IsFullScreen() {
					fsLabel = "Exit"
				}
				if ui.Button(c.Key("hdr-fs"), fsLabel).Clicked() {
					a.Window.ToggleFullScreen()
				}
			}
			if ui.Button(c.Key("hdr-opts"), "≡ Options").Clicked() {
				a.OptionsSub = "root"
				a.OptionsOpen = true
			}
			if a.ActiveSection != "writing" {
				nLabel := "Notes"
				if notesCount > 0 {
					nLabel = fmt.Sprintf("Notes (%d)", notesCount)
				}
				if ui.Button(c.Key("hdr-notes"), nLabel).Clicked() {
					a.NotesOpen = !a.NotesOpen
				}
			}
		})
	})
}

func (a *App) viewListeningBody(c *ui.Context, pal ExamPalette, fs float32, att *state.Attempt) {
	var part *pack.ListeningPart
	for i := range a.ActiveTest.Listening.Parts {
		if a.ActiveTest.Listening.Parts[i].PartNumber == a.ActivePart {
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

	// Merged Official Part Banner + Compact Inline Audio Player
	ui.Box(c).FillWidth().Padding(10, 16, 0, 16).Shrink(0).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 16).Background(pal.PartBannerBg).Border(1, pal.PartBannerBdr).Radius(4).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Textf(c, "Part %d", part.PartNumber).FontSize(14).Bold().TextColor(pal.Text)
				ui.Textf(c, "Listen and answer questions %d–%d.", (part.PartNumber-1)*10+1, part.PartNumber*10).FontSize(13).TextColor(pal.Text)
			})

			pos := a.Audio.Position()
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				// Show which Part's audio is currently active (decoupled from viewed Part)
				ui.Box(c).Padding(2, 8).Radius(999).Background(pal.Surface).Border(1, pal.Border).Children(func() {
					ui.Textf(c, "Audio: Part %d", a.PlayingPart).FontSize(11).Bold().TextColor(pal.TextSecondary)
				})
				if a.PlayingPart != part.PartNumber {
					if ui.Button(c.Key("l-sync-audio"), fmt.Sprintf("Play Part %d", part.PartNumber)).Clicked() {
						a.Scrubbing = false
						a.loadPartAudio(part.PartNumber)
						a.Audio.Play()
					}
				}

				a.viewAudioScrubSlider(c, "l-seek", 150, pal.TextSecondary, pal.TextSecondary, false)
				a.viewSpeedButton(c, "l-spd")
				if ui.Button(c.Key("l-back5"), "-5s").Clicked() {
					a.Audio.Seek(pos - 5*time.Second)
				}
				a.viewPlayPauseButton(c, "l-play", pal.ActiveBlue, ui.Hex("#1d4ed8"))
				if ui.Button(c.Key("l-fwd5"), "+5s").Clicked() {
					a.Audio.Seek(pos + 5*time.Second)
				}
			})
		})
	})

	lScroll := ui.Scroll(c.Key("l-scroll-"+strconv.Itoa(part.PartNumber))).
		TrackScroll(&a.ListeningScroll).FillWidth().Grow(1).Padding(18, 28, 72, 28)
	lScroll.Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1160).Gap(18).Children(func() {
				if part.Context != "" {
					ui.Box(c).FillWidth().Padding(10, 14).Background(pal.SurfaceAlt).BorderWidth(0, 0, 0, 4).BorderColor(pal.ActiveBlue).Children(func() {
						a.viewAnnotatableBlock(c, pal, fs-1, pal.TextSecondary, false, fmt.Sprintf("listening-p%d-ctx", part.PartNumber), part.Context, att)
					})
				}
				for gi := range part.Groups {
					a.viewQuestionGroup(c, pal, fs, fmt.Sprintf("listening-p%d", part.PartNumber), &part.Groups[gi], att.ListeningAnswers, att)
				}
			})
		})
	})
	a.autoScrollOnDrag(c, lScroll.Bounds(), &a.ListeningScroll)
}

func (a *App) viewReadingBody(c *ui.Context, pal ExamPalette, fs float32, att *state.Attempt) {
	var passage *pack.ReadingPassage
	for i := range a.ActiveTest.Reading.Passages {
		if a.ActiveTest.Reading.Passages[i].PartNumber == a.ActivePart {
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

	// Inset Official Inspera Part Banner
	ui.Box(c).FillWidth().Padding(10, 16, 0, 16).Shrink(0).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 16).Background(pal.PartBannerBg).Border(1, pal.PartBannerBdr).Radius(4).Gap(2).Children(func() {
			ui.Textf(c, "Part %d", passage.PartNumber).FontSize(14).Bold().TextColor(pal.Text).FillWidth()
			ui.Text(c, passage.TimeAdvice).FontSize(13).TextColor(pal.Text).FillWidth()
		})
	})

	headingSlots := findHeadingDropSlots(passage)

	// Official 50/50 Resizable Split Pane
	ui.SplitPercent(c.Key("r-split"), &a.SplitPct,
		func() {
			leftScroll := ui.Scroll(c.Key("r-left-"+strconv.Itoa(passage.PartNumber))).
				TrackScroll(&a.ReadingLeftScroll).Fill().Padding(20, 24, 72, 24)
			leftScroll.Children(func() {
				ui.Column(c).FillWidth().Gap(18).Children(func() {
					ui.Text(c, passage.Title).FontSize(fs + 5).Bold().LineHeight(1.35).TextColor(pal.Text).FillWidth()
					if passage.Subtitle != "" {
						ui.Text(c, passage.Subtitle).FontSize(fs).LineHeight(1.6).TextColor(pal.TextSecondary).FillWidth()
					}
					for idx, para := range passage.Paragraphs {
						cid := fmt.Sprintf("reading-p%d-para-%d", passage.PartNumber, idx)
						ui.Column(c.Key(cid + "-wrap")).FillWidth().Gap(8).Children(func() {
							if slot, ok := headingSlots[strings.ToUpper(strings.TrimSpace(para.Label))]; ok {
								a.viewParagraphHeadingDropzone(c, pal, fs, slot, att)
							}
							ui.Row(c.Key(cid)).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
								if para.Label != "" {
									ui.Text(c, para.Label).FontSize(fs).Bold().LineHeight(1.8).TextColor(pal.Text).Width(22).Shrink(0)
								}
								a.viewAnnotatableText(c, pal, fs, cid, para.Text, att)
							})
						})
					}
				})
			})
			a.autoScrollOnDrag(c, leftScroll.Bounds(), &a.ReadingLeftScroll)
		},
		func() {
			rightScroll := ui.Scroll(c.Key("r-right-"+strconv.Itoa(passage.PartNumber))).
				TrackScroll(&a.ReadingRightScroll).Fill().Padding(20, 24, 72, 24)
			rightScroll.Children(func() {
				ui.Column(c).FillWidth().Gap(18).Children(func() {
					for gi := range passage.Groups {
						grp := &passage.Groups[gi]
						if isHeadingDragGroup(grp, passage) {
							ui.Column(c.Key("grp-" + grp.ID)).FillWidth().Gap(10).Children(func() {
								if grp.Title != "" {
									a.viewAnnotatableBlock(c, pal, fs+1, pal.Text, true, fmt.Sprintf("reading-p%d-gt-%s", passage.PartNumber, grp.ID), grp.Title, att)
								}
								if grp.Instruction != "" {
									a.viewAnnotatableBlock(c, pal, fs-0.5, pal.Text, false, fmt.Sprintf("reading-p%d-gi-%s", passage.PartNumber, grp.ID), grp.Instruction, att)
								}
								a.viewHeadingDragPool(c, pal, fs, grp, att.ReadingAnswers, att)
							})
						} else {
							a.viewQuestionGroup(c, pal, fs, fmt.Sprintf("reading-p%d", passage.PartNumber), grp, att.ReadingAnswers, att)
						}
					}
				})
			})
			a.autoScrollOnDrag(c, rightScroll.Bounds(), &a.ReadingRightScroll)
		},
	).FillWidth().Grow(1).MinHeight(0)
}

func (a *App) viewWritingBody(c *ui.Context, pal ExamPalette, fs float32, att *state.Attempt) {
	isTask1 := a.ActivePart != 2
	minWords := a.ActiveTest.Writing.Task1.MinWords
	recMin := a.ActiveTest.Writing.Task1.RecommendedMinutes
	textPtr := &att.WritingTask1
	if !isTask1 {
		minWords = a.ActiveTest.Writing.Task2.MinWords
		recMin = a.ActiveTest.Writing.Task2.RecommendedMinutes
		textPtr = &att.WritingTask2
	}

	ui.Box(c).FillWidth().Padding(10, 16, 0, 16).Shrink(0).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 16).Background(pal.PartBannerBg).Border(1, pal.PartBannerBdr).Radius(4).Gap(2).Children(func() {
			ui.Textf(c, "Part %d", a.ActivePart).FontSize(14).Bold().TextColor(pal.Text).FillWidth()
			ui.Textf(c, "You should spend about %d minutes on this task. Write at least %d words.", recMin, minWords).FontSize(13).TextColor(pal.Text).FillWidth()
		})
	})

	ui.SplitPercent(c.Key("w-split"), &a.SplitPct,
		func() {
			ui.Scroll(c.Key("w-left-"+strconv.Itoa(a.ActivePart))).Fill().Padding(20, 24, 72, 24).Children(func() {
				ui.Column(c).FillWidth().Gap(12).Children(func() {
					if isTask1 {
						t1 := a.ActiveTest.Writing.Task1
						ui.Text(c, t1.Title).FontSize(fs + 3).Bold().TextColor(pal.Text).FillWidth()
						ui.Text(c, t1.Instruction).FontSize(fs).LineHeight(1.55).TextColor(pal.Text).FillWidth()
						if t1.Visual.ImageURL != "" {
							if img := a.loadPackImage(a.ActiveTest.ID, t1.Visual.ImageURL); img != nil {
								ui.Image(c, img).FillWidth().MaxHeight(460).Fit(ui.Contain)
							}
						}
					} else {
						t2 := a.ActiveTest.Writing.Task2
						ui.Text(c, t2.Title).FontSize(fs + 3).Bold().TextColor(pal.Text).FillWidth()
						ui.Box(c).FillWidth().Padding(14, 16).Background(pal.SurfaceAlt).Border(1, pal.BorderStrong).Radius(4).Children(func() {
							ui.Text(c, t2.Prompt).FontSize(fs).Bold().LineHeight(1.55).TextColor(pal.Text).FillWidth()
						})
						ui.Text(c, t2.Instruction).FontSize(fs).LineHeight(1.55).TextColor(pal.Text).FillWidth()
					}
				})
			})
		},
		func() {
			ui.Column(c).Fill().Padding(20, 24, 72, 24).Gap(10).Children(func() {
				if ui.TextArea(c.Key("w-editor-"+strconv.Itoa(a.ActivePart)), textPtr).
					Placeholder(fmt.Sprintf("Type your IELTS Academic Writing Task %d response here...", a.ActivePart)).
					FillWidth().Grow(1).FontSize(fs).Changed() {
					a.saveAttempt(att)
				}
				wc := scoring.CountWords(*textPtr)
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					ui.Textf(c, "Words: %d", wc).FontSize(13).Bold().TextColor(pal.Text)
				})
			})
		},
	).FillWidth().Grow(1).MinHeight(0)
}

func (a *App) viewQuestionGroup(
	c *ui.Context,
	pal ExamPalette,
	fs float32,
	prefix string,
	g *pack.QuestionGroup,
	answers map[int]string,
	att *state.Attempt,
) {
	ui.Column(c.Key("grp-" + g.ID)).FillWidth().Gap(10).Children(func() {
		if g.Title != "" {
			a.viewAnnotatableBlock(c, pal, fs+1, pal.Text, true, prefix+"-gt-"+g.ID, g.Title, att)
		}
		if g.Instruction != "" {
			a.viewAnnotatableBlock(c, pal, fs-0.5, pal.Text, false, prefix+"-gi-"+g.ID, g.Instruction, att)
		}
		if g.WordLimit != "" {
			ui.Textf(c, "Write %s for each answer.", g.WordLimit).FontSize(fs - 1).Bold().TextColor(pal.BrandRed).FillWidth()
		}

		renderQuestions := func() {
			if len(g.NotesBlocks) > 0 {
				ui.Column(c).Padding(14, 16).Background(pal.SurfaceAlt).Border(1, pal.Border).Radius(4).Gap(10).Children(func() {
					for bi, blk := range g.NotesBlocks {
						if blk.Heading != "" {
							a.viewRichBlankLine(c, pal, fs, fmt.Sprintf("%s-nh-%d", g.ID, bi), blk.Heading, true, answers, att)
						}
						for li, b := range blk.Bullets {
							a.viewRichBlankLine(c, pal, fs, fmt.Sprintf("%s-nb-%d-%d", g.ID, bi, li), "• "+b, false, answers, att)
						}
					}
				})
				return
			}

			if g.TableData != nil {
				ui.Column(c).Border(1, pal.Border).Radius(4).Children(func() {
					ui.Row(c).Background(pal.SurfaceAlt).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Padding(8, 10).Gap(12).Children(func() {
						for _, h := range g.TableData.Headers {
							ui.Text(c, h).FontSize(fs - 1).Bold().TextColor(pal.Text).Grow(1)
						}
					})
					for ri, row := range g.TableData.Rows {
						ui.Row(c.Key(fmt.Sprintf("%s-tr-%d", g.ID, ri))).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Padding(8, 10).Gap(12).Children(func() {
							for ci, cell := range row {
								ui.Column(c).Grow(1).MinWidth(0).Children(func() {
									a.viewRichBlankLine(c, pal, fs-0.5, fmt.Sprintf("%s-td-%d-%d", g.ID, ri, ci), cell, false, answers, att)
								})
							}
						})
					}
				})
				return
			}

			if g.Layout == "matrix" {
				a.viewMatrixQuestionGroup(c, pal, fs, prefix, g, answers, att)
				return
			}

			if g.Layout == "drag-match" && g.ReferenceBox != nil && len(g.ReferenceBox.Items) > 0 {
				a.viewDragMatchGroup(c, pal, fs, prefix, g, answers, att)
				return
			}

			if scoring.IsSharedMultiGroup(*g) {
				a.viewSharedMultiGroup(c, pal, fs, prefix, g, answers, att)
				return
			}

			if g.ReferenceBox != nil && len(g.ReferenceBox.Items) > 0 {
				renderRefBox := func(compactGrid bool) {
					ui.Column(c).FillWidth().Padding(12, 14).Background(pal.SurfaceAlt).Border(1, pal.Border).Radius(4).Gap(6).Children(func() {
						ui.Text(c, g.ReferenceBox.Title).FontSize(fs - 0.5).Bold().TextColor(pal.Text).FillWidth()
						if compactGrid && len(g.ReferenceBox.Items) >= 5 {
							// 2-column grid for narrow Reading pane so options box stays compact
							items := g.ReferenceBox.Items
							for ri := 0; ri < len(items); ri += 2 {
								ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
									it1 := items[ri]
									ui.Column(c).Grow(1).MinWidth(0).Children(func() {
										a.viewAnnotatableBlock(c, pal, fs-1, pal.Text, false, fmt.Sprintf("%s-ref-%s-%d", prefix, g.ID, ri), fmt.Sprintf("%s  %s", it1.Key, it1.Text), att)
									})
									ui.Column(c).Grow(1).MinWidth(0).Children(func() {
										if ri+1 < len(items) {
											it2 := items[ri+1]
											a.viewAnnotatableBlock(c, pal, fs-1, pal.Text, false, fmt.Sprintf("%s-ref-%s-%d", prefix, g.ID, ri+1), fmt.Sprintf("%s  %s", it2.Key, it2.Text), att)
										}
									})
								})
							}
						} else {
							for ri, it := range g.ReferenceBox.Items {
								a.viewAnnotatableBlock(c, pal, fs-0.5, pal.Text, false, fmt.Sprintf("%s-ref-%s-%d", prefix, g.ID, ri), fmt.Sprintf("%s   %s", it.Key, it.Text), att)
							}
						}
					})
				}

				if a.ActiveSection == "listening" && g.ImageURL == "" {
					// Side-by-side: Topics/Options box on left (matching Listening map layout), Questions on right
					ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Start).Children(func() {
						ui.Column(c).Width(340).Shrink(0).Children(func() {
							renderRefBox(false)
						})
						ui.Column(c).Grow(1).MinWidth(300).Gap(6).Children(func() {
							for qi := range g.Questions {
								a.viewSingleQuestion(c, pal, fs, prefix, &g.Questions[qi], answers, att)
							}
						})
					})
					return
				}

				renderRefBox(true)
			}

			for qi := range g.Questions {
				a.viewSingleQuestion(c, pal, fs, prefix, &g.Questions[qi], answers, att)
			}
		}

		// Side-by-side Map / Diagram + Questions for Listening maps
		if g.ImageURL != "" && a.ActiveSection == "listening" {
			img := a.loadPackImage(a.ActiveTest.ID, g.ImageURL)
			ui.Row(c).Gap(20).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).MinWidth(280).Padding(8).Background(ui.Hex("#ffffff")).Border(1, pal.Border).Radius(4).Children(func() {
					if img != nil {
						ui.Image(c, img).FillWidth().MaxHeight(460).Fit(ui.Contain)
					} else {
						ui.Text(c, "Diagram: "+g.ImageURL).FontSize(12).TextColor(pal.TextMuted)
					}
				})
				ui.Column(c).Grow(1).MinWidth(280).Gap(10).Children(renderQuestions)
			})
		} else {
			if g.ImageURL != "" {
				if img := a.loadPackImage(a.ActiveTest.ID, g.ImageURL); img != nil {
					ui.Image(c, img).FillWidth().MaxHeight(360).Fit(ui.Contain)
				}
			}
			renderQuestions()
		}
	})
}

func (a *App) viewRichBlankLine(
	c *ui.Context,
	pal ExamPalette,
	fs float32,
	keyPrefix, tmpl string,
	bold bool,
	answers map[int]string,
	att *state.Attempt,
) {
	parts := blankTokenRe.Split(tmpl, -1)
	matches := blankTokenRe.FindAllString(tmpl, -1)

	ui.Row(c.Key(keyPrefix)).FillWidth().Wrap().AlignItems(ui.Center).Gap(4).Children(func() {
		for i, seg := range parts {
			if seg != "" {
				a.viewAnnotatableInline(c, pal, fs, bold, fmt.Sprintf("%s-s%d", keyPrefix, i), seg, att)
			}
			if i < len(matches) {
				tok := matches[i]
				qNum, _ := strconv.Atoi(tok[2 : len(tok)-2])
				val := answers[qNum]
				inp := ui.TextInput(c.Key(fmt.Sprintf("%s-q%d", keyPrefix, qNum)), &val).
					Placeholder(strconv.Itoa(qNum)).Width(130)
				if inp.Changed() {
					answers[qNum] = val
					a.ActiveQuestion = qNum
					a.saveAttempt(att)
				}
				if inp.Clicked() {
					a.ActiveQuestion = qNum
				}
			}
		}
	})
}

func (a *App) viewSingleQuestion(
	c *ui.Context,
	pal ExamPalette,
	fs float32,
	prefix string,
	q *pack.ExamQuestion,
	answers map[int]string,
	att *state.Attempt,
) {
	isActive := a.ActiveQuestion == q.Number
	userVal := answers[q.Number]

	ui.Column(c.Key(fmt.Sprintf("%s-q-%d", prefix, q.Number))).Gap(6).Padding(4, 0, 8, 0).Children(func() {
		// Question number box (Inspera blue rectangular outline when active) + prompt
		lineH := fs * 1.8
		ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
			bdr := ui.RGBA(0, 0, 0, 0)
			if isActive {
				bdr = pal.ActiveBlue
			}
			if ui.Box(c.Key(fmt.Sprintf("qnum-%d", q.Number))).MinWidth(28).Height(lineH).Padding(0, 5).Border(1.5, bdr).Radius(2).Center().Shrink(0).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, strconv.Itoa(q.Number)).FontSize(fs).Bold().TextColor(pal.Text)
			}).Clicked() {
				a.ActiveQuestion = q.Number
			}

			if q.Type == "fill" && blankPlaceholderRe.MatchString(q.Prompt) {
				a.viewRichBlankLine(c, pal, fs, fmt.Sprintf("%s-fill-%d", prefix, q.Number), blankPlaceholderRe.ReplaceAllString(q.Prompt, fmt.Sprintf("{{%d}}", q.Number)), false, answers, att)
			} else {
				a.viewAnnotatableTextStyled(c, pal, fs, pal.Text, false, fmt.Sprintf("%s-qp-%d", prefix, q.Number), q.Prompt, att)
			}
		})

		switch q.Type {
		case "tfng", "ynng":
			choices := []string{"TRUE", "FALSE", "NOT GIVEN"}
			if q.Type == "ynng" {
				choices = []string{"YES", "NO", "NOT GIVEN"}
			}
			ui.Column(c).Padding(0, 0, 0, 34).Gap(2).Children(func() {
				for _, ch := range choices {
					selected := userVal == ch
					bg := ui.RGBA(0, 0, 0, 0)
					fg := pal.Text
					if selected {
						bg = pal.SelectedRowBg
						fg = pal.SelectedRowFg
					}
					selVal := userVal
					if ui.Row(c.Key(fmt.Sprintf("tf-%d-%s", q.Number, ch))).Padding(6, 10).Radius(2).Background(bg).AlignItems(ui.Center).Children(func() {
						if ui.Radio(c.Key(fmt.Sprintf("rad-%d-%s", q.Number, ch)), &selVal, ch, ch).TextColor(fg).Changed() {
							answers[q.Number] = selVal
							a.ActiveQuestion = q.Number
							a.saveAttempt(att)
						}
					}).Clicked() {
						answers[q.Number] = ch
						a.ActiveQuestion = q.Number
						a.saveAttempt(att)
					}
				}
			})

		case "mcq":
			ui.Column(c).FillWidth().Padding(0, 0, 0, 34).Gap(3).Children(func() {
				for _, opt := range q.Options {
					optVal := opt.Value
					selected := userVal == optVal
					bg := ui.RGBA(0, 0, 0, 0)
					fg := pal.Text
					if selected {
						bg = pal.SelectedRowBg
						fg = pal.SelectedRowFg
					}
					cleanLabel := stripOptionPrefix(optVal, opt.Label)
					selVal := userVal
					selectThis := func() {
						answers[q.Number] = optVal
						a.ActiveQuestion = q.Number
						a.saveAttempt(att)
					}
					ui.Row(c.Key(fmt.Sprintf("mcq-%d-%s", q.Number, optVal))).FillWidth().Padding(6, 10).Radius(3).Background(bg).AlignItems(ui.Center).Gap(8).Children(func() {
						if ui.Radio(c.Key(fmt.Sprintf("mrad-%d-%s", q.Number, optVal)), &selVal, optVal, optVal).FontSize(fs).TextColor(fg).Shrink(0).Changed() {
							selectThis()
						}
						a.viewAnnotatableCore(c, pal, fs, fg, false, "grow", fmt.Sprintf("%s-q%d-opt-%s", prefix, q.Number, optVal), cleanLabel, att, selectThis)
					})
				}
			})

		case "multi":
			maxSel := max(1, len(q.Answers))
			curSet := map[string]bool{}
			for _, tok := range strings.Split(userVal, ",") {
				if s := strings.TrimSpace(tok); s != "" {
					curSet[s] = true
				}
			}
			ui.Column(c).FillWidth().Padding(0, 0, 0, 34).Gap(3).Children(func() {
				for _, opt := range q.Options {
					optVal := opt.Value
					checked := curSet[optVal]
					bg := ui.RGBA(0, 0, 0, 0)
					fg := pal.Text
					if checked {
						bg = pal.SelectedRowBg
						fg = pal.SelectedRowFg
					}
					cleanLabel := stripOptionPrefix(optVal, opt.Label)
					toggleThis := func(nextChecked bool) {
						if nextChecked && len(curSet) < maxSel {
							curSet[optVal] = true
						} else if !nextChecked {
							delete(curSet, optVal)
						}
						keys := make([]string, 0, len(curSet))
						for k := range curSet {
							keys = append(keys, k)
						}
						sort.Strings(keys)
						answers[q.Number] = strings.Join(keys, ",")
						a.ActiveQuestion = q.Number
						a.saveAttempt(att)
					}
					ui.Row(c.Key(fmt.Sprintf("mul-%d-%s", q.Number, optVal))).FillWidth().Padding(6, 10).Radius(3).Background(bg).AlignItems(ui.Center).Gap(8).Children(func() {
						if ui.Checkbox(c.Key(fmt.Sprintf("chk-%d-%s", q.Number, optVal)), &checked, optVal).FontSize(fs).TextColor(fg).Shrink(0).Changed() {
							toggleThis(checked)
						}
						a.viewAnnotatableCore(c, pal, fs, fg, false, "grow", fmt.Sprintf("%s-q%d-mopt-%s", prefix, q.Number, optVal), cleanLabel, att, func() {
							toggleThis(!curSet[optVal])
						})
					})
				}
			})

		case "match":
			ui.Row(c).Padding(0, 0, 0, 34).Wrap().Gap(4).Children(func() {
				for _, opt := range q.Options {
					selected := userVal == opt.Value
					var btn ui.Element
					if selected {
						btn = ui.PrimaryButton(c.Key(fmt.Sprintf("mat-%d-%s", q.Number, opt.Value)), opt.Value).MinWidth(32)
					} else {
						btn = ui.Button(c.Key(fmt.Sprintf("mat-%d-%s", q.Number, opt.Value)), opt.Value).MinWidth(32)
					}
					if btn.Clicked() {
						answers[q.Number] = opt.Value
						a.ActiveQuestion = q.Number
						a.saveAttempt(att)
					}
				}
			})

		default: // standalone fill
			if !blankPlaceholderRe.MatchString(q.Prompt) {
				val := userVal
				ui.Row(c).Padding(0, 0, 0, 34).Children(func() {
					if ui.TextInput(c.Key(fmt.Sprintf("in-%d", q.Number)), &val).Placeholder(fmt.Sprintf("Answer %d", q.Number)).Width(220).Changed() {
						answers[q.Number] = val
						a.ActiveQuestion = q.Number
						a.saveAttempt(att)
					}
				})
			}
		}
	})
}

// viewSharedMultiGroup renders an Official IELTS "Choose TWO/THREE letters" group
// as a single unified checkbox list with combined question number badges and live counter.
func (a *App) viewSharedMultiGroup(
	c *ui.Context,
	pal ExamPalette,
	fs float32,
	prefix string,
	g *pack.QuestionGroup,
	answers map[int]string,
	att *state.Attempt,
) {
	maxSel := len(g.Questions)
	opts := g.Questions[0].Options

	// Aggregate currently selected option values across all questions in this shared group
	curSet := map[string]bool{}
	for _, q := range g.Questions {
		for _, tok := range strings.Split(answers[q.Number], ",") {
			if v := strings.TrimSpace(tok); v != "" {
				curSet[v] = true
			}
		}
	}

	// Pick a clean shared question stem (ignore legacy polluted option-concatenation prompts or instruction duplicates)
	stem := ""
	normInstr := strings.ToLower(strings.TrimSpace(g.Instruction))
	for _, q := range g.Questions {
		p := strings.TrimSpace(q.Prompt)
		// Strip boilerplate "Choose the FIRST/SECOND correct letter (Q21 of 21–22): " prefix if present
		if idx := strings.Index(p, "):"); idx > 0 && strings.HasPrefix(strings.ToLower(p), "choose the ") {
			p = strings.TrimSpace(p[idx+2:])
		}
		if p == "" || strings.HasPrefix(p, "Question ") {
			continue
		}
		if len(opts) >= 2 && strings.Contains(p, opts[0].Label) && strings.Contains(p, opts[1].Label) {
			continue
		}
		if normInstr != "" && strings.Contains(normInstr, strings.ToLower(p)) {
			continue
		}
		stem = p
		break
	}

	applySet := func(next map[string]bool) {
		keys := make([]string, 0, len(next))
		for k := range next {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, q := range g.Questions {
			if i < len(keys) {
				answers[q.Number] = keys[i]
			} else {
				answers[q.Number] = ""
			}
		}
		if len(keys) > 0 && len(keys) <= len(g.Questions) {
			a.ActiveQuestion = g.Questions[len(keys)-1].Number
		} else {
			a.ActiveQuestion = g.Questions[0].Number
		}
		a.saveAttempt(att)
	}

	ui.Column(c.Key(fmt.Sprintf("%s-smul-%s", prefix, g.ID))).FillWidth().Gap(8).Padding(4, 0, 8, 0).Children(func() {
		// Combined Q# badges + stem + selection counter
		lineH := fs * 1.8
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Start).Gap(8).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
					for _, q := range g.Questions {
						qn := q.Number
						bdr := pal.Border
						if a.ActiveQuestion == qn {
							bdr = pal.ActiveBlue
						}
						if ui.Box(c.Key(fmt.Sprintf("smqn-%d", qn))).MinWidth(28).Height(lineH).Padding(0, 5).Border(1.5, bdr).Radius(2).Center().Shrink(0).Cursor(ui.CursorPointer).Children(func() {
							ui.Text(c, strconv.Itoa(qn)).FontSize(fs).Bold().TextColor(pal.Text)
						}).Clicked() {
							a.ActiveQuestion = qn
						}
					}
				})
				if stem != "" {
					a.viewAnnotatableTextStyled(c, pal, fs, pal.Text, false, fmt.Sprintf("%s-smstem-%s", prefix, g.ID), stem, att)
				}
			})

			cntBg := pal.SurfaceAlt
			cntFg := pal.TextSecondary
			if len(curSet) == maxSel {
				cntBg = ui.Hex("#ecfdf5")
				cntFg = ui.Hex("#047857")
			}
			ui.Box(c).Padding(3, 9).Radius(999).Background(cntBg).Shrink(0).Children(func() {
				ui.Textf(c, "%d / %d selected", len(curSet), maxSel).FontSize(11.5).Bold().TextColor(cntFg)
			})
		})

		// Single unified checkbox option list
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			for _, opt := range opts {
				optVal := opt.Value
				checked := curSet[optVal]
				bg := ui.RGBA(0, 0, 0, 0)
				fg := pal.Text
				if checked {
					bg = pal.SelectedRowBg
					fg = pal.SelectedRowFg
				}
				cleanLabel := stripOptionPrefix(optVal, opt.Label)
				toggleThis := func(nextChecked bool) {
					next := make(map[string]bool, len(curSet)+1)
					for k, v := range curSet {
						next[k] = v
					}
					if nextChecked && len(next) < maxSel {
						next[optVal] = true
					} else if !nextChecked {
						delete(next, optVal)
					}
					applySet(next)
				}
				ui.Row(c.Key(fmt.Sprintf("smul-%s-%s", g.ID, optVal))).FillWidth().Padding(7, 10).Radius(4).Background(bg).AlignItems(ui.Center).Gap(8).Children(func() {
					if ui.Checkbox(c.Key(fmt.Sprintf("smchk-%s-%s", g.ID, optVal)), &checked, optVal).FontSize(fs).TextColor(fg).Shrink(0).Changed() {
						toggleThis(checked)
					}
					a.viewAnnotatableCore(c, pal, fs, fg, false, "grow", fmt.Sprintf("%s-smopt-%s-%s", prefix, g.ID, optVal), cleanLabel, att, func() {
						toggleThis(!curSet[optVal])
					})
				})
			}
		})
	})
}

func (a *App) viewExamFooter(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	// Collect part groups
	type partNav struct {
		num   int
		label string
		qNums []int
	}
	var parts []partNav
	var answers map[int]string
	switch a.ActiveSection {
	case "listening":
		answers = att.ListeningAnswers
		for _, p := range a.ActiveTest.Listening.Parts {
			var qs []int
			for _, g := range p.Groups {
				for _, q := range g.Questions {
					qs = append(qs, q.Number)
				}
			}
			parts = append(parts, partNav{num: p.PartNumber, label: fmt.Sprintf("Part %d", p.PartNumber), qNums: qs})
		}
	case "reading":
		answers = att.ReadingAnswers
		for _, p := range a.ActiveTest.Reading.Passages {
			var qs []int
			for _, g := range p.Groups {
				for _, q := range g.Questions {
					qs = append(qs, q.Number)
				}
			}
			parts = append(parts, partNav{num: p.PartNumber, label: fmt.Sprintf("Part %d", p.PartNumber), qNums: qs})
		}
	default:
		parts = []partNav{
			{num: 1, label: "Part 1"},
			{num: 2, label: "Part 2"},
		}
	}

	ui.Row(c).FillWidth().Height(54).Shrink(0).Background(pal.Surface).BorderWidth(1, 0, 0, 0).BorderColor(pal.Border).AlignItems(ui.Stretch).Children(func() {
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Padding(0, 8).Children(func() {
			ui.Row(c).FillHeight().AlignItems(ui.Stretch).Gap(6).Children(func() {
				for _, pn := range parts {
					isActivePart := pn.num == a.ActivePart
					topColor := ui.RGBA(0, 0, 0, 0)
					if isActivePart {
						topColor = pal.ActiveBlue
					}
					switchToPart := func() {
						a.ActivePart = pn.num
						a.AnnUI.Reset()
						if len(pn.qNums) > 0 {
							a.ActiveQuestion = pn.qNums[0]
						}
						// Do NOT interrupt or reload currently playing Listening audio when previewing another Part!
					}

					// Whole Part tab is clickable when inactive OR in Writing mode
					wholeTabClickable := !isActivePart || a.ActiveSection == "writing"

					partRow := ui.Row(c.Key(fmt.Sprintf("fpart-%d", pn.num))).
						FillHeight().BorderWidth(2.5, 0, 0, 0).BorderColor(topColor).
						Padding(0, 14).AlignItems(ui.Center).Gap(10)
					if a.ActiveSection == "writing" {
						partRow.MinWidth(168)
					} else if !isActivePart {
						partRow.MinWidth(132)
					}
					if wholeTabClickable {
						partRow.Cursor(ui.CursorPointer)
						if partRow.Hovered() {
							partRow.Background(pal.SurfaceAlt)
						}
					}

					partRow.Children(func() {
						if wholeTabClickable {
							ui.Text(c, pn.label).FontSize(13.5).Bold().TextColor(pal.Text)
						} else {
							lblPill := ui.Box(c.Key(fmt.Sprintf("ftab-%d", pn.num))).Padding(6, 10).Radius(6).Cursor(ui.CursorPointer)
							if lblPill.Hovered() {
								lblPill.Background(pal.SurfaceAlt)
							}
							lblPill.Children(func() {
								ui.Text(c, pn.label).FontSize(13.5).Bold().TextColor(pal.Text)
							})
							if lblPill.Clicked() {
								switchToPart()
							}
						}

						if a.ActiveSection == "writing" {
							done := 0
							if (pn.num == 1 && scoring.CountWords(att.WritingTask1) > 0) || (pn.num == 2 && scoring.CountWords(att.WritingTask2) > 0) {
								done = 1
							}
							ui.Textf(c, "%d of 1", done).FontSize(12).TextColor(pal.TextSecondary)
						} else if isActivePart {
							ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
								for _, qn := range pn.qNums {
									answered := strings.TrimSpace(answers[qn]) != ""
									current := a.ActiveQuestion == qn
									barColor := pal.UnattemptedBar
									if answered {
										barColor = pal.AttemptedGreen
									}
									bdr := ui.RGBA(0, 0, 0, 0)
									if current {
										bdr = pal.ActiveBlue
									}
									qTile := ui.Column(c.Key(fmt.Sprintf("qpill-%d", qn))).MinWidth(26).Height(32).Center().Gap(2).Border(1.5, bdr).Radius(3).Cursor(ui.CursorPointer)
									if !current && qTile.Hovered() {
										qTile.Background(pal.SurfaceAlt)
									}
									qTile.Children(func() {
										ui.Box(c).Width(16).Height(2.5).Background(barColor).Radius(1)
										ui.Text(c, strconv.Itoa(qn)).FontSize(12).TextColor(pal.Text)
									})
									if qTile.Clicked() {
										a.ActiveQuestion = qn
									}
								}
							})
						} else {
							ansCount := 0
							for _, qn := range pn.qNums {
								if strings.TrimSpace(answers[qn]) != "" {
									ansCount++
								}
							}
							ui.Textf(c, "%d of %d", ansCount, len(pn.qNums)).FontSize(12).TextColor(pal.TextSecondary)
						}
					})

					if wholeTabClickable && partRow.Clicked() {
						switchToPart()
					}
				}
			})
		})

		// Prev / Next arrows + Official bottom-right ✓ submit tile
		type qRef struct {
			part int
			num  int
		}
		var allQs []qRef
		curIdx := -1
		for _, pn := range parts {
			for _, qn := range pn.qNums {
				if qn == a.ActiveQuestion {
					curIdx = len(allQs)
				}
				allQs = append(allQs, qRef{part: pn.num, num: qn})
			}
		}
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Padding(0, 8).Children(func() {
			canPrev := (a.ActiveSection == "writing" && a.ActivePart > 1) || (a.ActiveSection != "writing" && curIdx > 0)
			prevBg := pal.SurfaceAlt
			prevFg := pal.Text
			if !canPrev {
				prevFg = pal.TextMuted
			}
			prevBtn := ui.ButtonBase(c.Key("nav-prev")).Width(36).Height(34).Radius(6).
				Background(prevBg).Border(1, pal.Border).Center().Cursor(ui.CursorPointer)
			if canPrev && prevBtn.Hovered() {
				prevBtn.Background(pal.SelectedRowBg)
			}
			prevBtn.Children(func() {
				ui.Icon(c, svgArrowLeft).Size(15, 15).TextColor(prevFg)
			})
			if prevBtn.Clicked() {
				if a.ActiveSection == "writing" {
					if a.ActivePart > 1 {
						a.ActivePart--
					}
				} else if curIdx > 0 {
					prev := allQs[curIdx-1]
					a.ActivePart = prev.part
					a.ActiveQuestion = prev.num
				}
			}

			canNext := (a.ActiveSection == "writing" && a.ActivePart < 2) || (a.ActiveSection != "writing" && ((curIdx >= 0 && curIdx+1 < len(allQs)) || (curIdx < 0 && len(allQs) > 0)))
			nextBg := pal.ActiveBlue
			nextFg := ui.Hex("#ffffff")
			if a.State.Settings.Contrast == state.ContrastYellowOnBlack {
				nextFg = ui.Hex("#0a0a00")
			}
			if !canNext {
				nextBg = pal.SurfaceAlt
				nextFg = pal.TextMuted
			}
			nextBtn := ui.ButtonBase(c.Key("nav-next")).Width(36).Height(34).Radius(6).
				Background(nextBg).Border(1, pal.Border).Center().Cursor(ui.CursorPointer)
			nextBtn.Children(func() {
				ui.Icon(c, svgArrowRight).Size(15, 15).TextColor(nextFg)
			})
			if nextBtn.Clicked() {
				if a.ActiveSection == "writing" {
					if a.ActivePart < 2 {
						a.ActivePart++
					}
				} else if curIdx >= 0 && curIdx+1 < len(allQs) {
					next := allQs[curIdx+1]
					a.ActivePart = next.part
					a.ActiveQuestion = next.num
				} else if curIdx < 0 && len(allQs) > 0 {
					a.ActivePart = allQs[0].part
					a.ActiveQuestion = allQs[0].num
				}
			}
		})

		if ui.Box(c.Key("footer-submit")).Width(68).FillHeight().Background(pal.SubmitTileBg).BorderWidth(0, 0, 0, 1).BorderColor(pal.Border).Center().Children(func() {
			ui.Text(c, "✓").FontSize(18).Bold().TextColor(pal.Text)
		}).Clicked() {
			a.ConfirmSubmit = true
		}
	})
}

func (a *App) viewOptionsOverlay(c *ui.Context, pal ExamPalette) {
	ui.Column(c).Fill().Background(pal.Surface).AlignItems(ui.Center).Padding(28, 24).Children(func() {
		ui.Column(c).Width(640).MaxWidthPercent(95).Gap(20).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				if a.OptionsSub != "root" {
					if ui.Button(c.Key("opt-back"), "‹ Options").Clicked() {
						a.OptionsSub = "root"
					}
				} else {
					ui.Spacer(c)
				}
				title := "Options"
				if a.OptionsSub == "contrast" {
					title = "Contrast"
				} else if a.OptionsSub == "size" {
					title = "Text size"
				}
				ui.Text(c, title).FontSize(22).Bold().TextColor(pal.Text)
				if ui.Button(c.Key("opt-close"), "×").Clicked() {
					a.OptionsOpen = false
				}
			})

			switch a.OptionsSub {
			case "root":
				if ui.Box(c.Key("opt-submit")).FillWidth().Padding(13, 18).Radius(4).Background(ui.Hex("#e31837")).Children(func() {
					ui.Text(c, "Go to submission page").FontSize(14).Bold().TextColor(ui.Hex("#ffffff"))
				}).Clicked() {
					a.OptionsOpen = false
					a.ConfirmSubmit = true
				}

				ui.Column(c).Border(1, pal.Border).Radius(4).Children(func() {
					if ui.Row(c.Key("opt-contrast")).Padding(14, 16).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Children(func() {
						ui.Text(c, "Contrast").FontSize(14).TextColor(pal.Text)
						ui.Text(c, string(a.State.Settings.Contrast)+" ›").FontSize(13).TextColor(pal.TextSecondary)
					}).Clicked() {
						a.OptionsSub = "contrast"
					}
					if ui.Row(c.Key("opt-size")).Padding(14, 16).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Children(func() {
						ui.Text(c, "Text size").FontSize(14).TextColor(pal.Text)
						ui.Text(c, string(a.State.Settings.TextSize)+" ›").FontSize(13).TextColor(pal.TextSecondary)
					}).Clicked() {
						a.OptionsSub = "size"
					}
					if ui.Row(c.Key("opt-hide")).Padding(14, 16).Justify(ui.SpaceBetween).Children(func() {
						ui.Text(c, "Hide screen").FontSize(14).TextColor(pal.Text)
						ui.Text(c, "›").FontSize(13).TextColor(pal.TextSecondary)
					}).Clicked() {
						a.OptionsOpen = false
						a.HideScreen = true
					}
				})

			case "contrast":
				opts := []struct {
					v state.ContrastMode
					l string
				}{
					{state.ContrastStandard, "Black on white"},
					{state.ContrastWhiteOnBlack, "White on black"},
					{state.ContrastYellowOnBlack, "Yellow on black"},
				}
				ui.Column(c).Border(1, pal.Border).Radius(4).Children(func() {
					for _, o := range opts {
						sel := a.State.Settings.Contrast == o.v
						if ui.Row(c.Key("c-"+string(o.v))).Padding(14, 16).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Children(func() {
							ui.Text(c, o.l).FontSize(14).TextColor(pal.Text)
							if sel {
								ui.Text(c, "✓").FontSize(14).Bold().TextColor(pal.ActiveBlue)
							}
						}).Clicked() {
							a.State.Settings.Contrast = o.v
							_ = a.State.Save()
						}
					}
				})

			case "size":
				opts := []struct {
					v state.TextSizeMode
					l string
				}{
					{state.TextSizeRegular, "Regular"},
					{state.TextSizeLarge, "Large"},
					{state.TextSizeExtraLarge, "Extra large"},
				}
				ui.Column(c).Border(1, pal.Border).Radius(4).Children(func() {
					for _, o := range opts {
						sel := a.State.Settings.TextSize == o.v
						if ui.Row(c.Key("s-"+string(o.v))).Padding(14, 16).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Children(func() {
							ui.Text(c, o.l).FontSize(14).TextColor(pal.Text)
							if sel {
								ui.Text(c, "✓").FontSize(14).Bold().TextColor(pal.ActiveBlue)
							}
						}).Clicked() {
							a.State.Settings.TextSize = o.v
							_ = a.State.Save()
						}
					}
				})
			}
		})
	})
}

func (a *App) viewConfirmSubmit(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	isFinal := a.ExamMode == "single" || a.ActiveSection == "writing"
	nextLabel := "Submit & View Results"
	if !isFinal {
		if a.ActiveSection == "listening" {
			nextLabel = "Proceed to Academic Reading"
		} else {
			nextLabel = "Proceed to Academic Writing"
		}
	}

	ui.Column(c).Fill().Center().Background(pal.Surface).Children(func() {
		ui.Column(c).Width(460).Padding(24).Radius(8).Background(pal.SurfaceAlt).Border(1, pal.Border).Gap(16).Children(func() {
			ui.Text(c, "Submit Section?").FontSize(18).Bold().TextColor(pal.Text)
			ui.Text(c, "Once you continue, you can review full answers, explanations, and word-synced audio on the Results screen.").FontSize(13).TextColor(pal.TextSecondary)
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c.Key("sub-cancel"), "Return to Test").Clicked() {
					a.ConfirmSubmit = false
				}
				if ui.PrimaryButton(c.Key("sub-ok"), nextLabel).Clicked() {
					a.ConfirmSubmit = false
					a.ExamPaused = false
					a.Audio.Close()
					a.saveAttempt(att)
					a.RecordPracticeSubmission(a.ActiveSection)
					if isFinal {
						a.ResultsTab = a.ActiveSection
						a.ReviewPart = 1
						if a.ResultsTab == "listening" {
							a.loadPartAudio(1)
						}
						a.Screen = ScreenResults
					} else if a.ActiveSection == "listening" {
						a.ActiveSection = "reading"
						a.ActivePart = 1
						a.ActiveQuestion = 1
					} else {
						a.ActiveSection = "writing"
						a.ActivePart = 1
						a.NotesOpen = false
					}
				}
			})
		})
	})
}
