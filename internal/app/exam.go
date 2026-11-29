package app

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/ielts-native/internal/pack"
	"github.com/jiayx/ielts-native/internal/scoring"
	"github.com/jiayx/ielts-native/internal/state"
)

var optPrefixRe = regexp.MustCompile(`^[A-Za-z0-9]+\s*[.):-]\s+`)
var blankTokenRe = regexp.MustCompile(`(\{\{\d+\}\})`)

var (
	svgNoteIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M3 2.5h10v8.5l-2.5 2.5H3V2.5zm2.5 3.5h5m-5 2.8h3.5" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	svgHighlightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M10.8 2.2l3 3-6.6 6.6-3.4.8.8-3.4 6.2-7zM2 13.8h12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	svgTrashIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M3 4.5h10M6 4.5V3h4v1.5m-5.5 0l.7 8.5h5.6l.7-8.5" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	svgPlayIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 16 16"><path d="M4.5 2.8l9 5.2-9 5.2V2.8z" fill="currentColor"/></svg>`))
	svgPauseIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 16 16"><rect x="3.5" y="2.8" width="3.2" height="10.4" rx="0.8" fill="currentColor"/><rect x="9.3" y="2.8" width="3.2" height="10.4" rx="0.8" fill="currentColor"/></svg>`))
)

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
	if examRoot.Clicked() && a.HighlightMenu != nil {
		a.HighlightMenu = nil
	}

	// Floating Highlight / Note popup anchored right above the selected text (Listening & Reading)
	if a.ActiveSection != "writing" {
		if a.PendingSel != nil {
			a.viewSelectionPopover(c, pal, att)
		} else if a.HighlightMenu != nil {
			a.viewHighlightDeletePopover(c, pal, att)
		}
	}
}

func (a *App) viewHighlightDeletePopover(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	hm := a.HighlightMenu
	if hm == nil {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.HighlightMenu = nil
		return
	}

	winW, winH := c.Size()
	const popW float32 = 128
	const popH float32 = 54

	x := hm.AnchorX - popW/2
	if x < 12 {
		x = 12
	}
	if winW > popW+24 && x > winW-popW-12 {
		x = winW - popW - 12
	}
	y := hm.AnchorTopY - popH - 10
	if y < 64 {
		y = hm.AnchorBottomY + 10
	}
	if winH > popH+70 && y > winH-popH-64 {
		y = winH - popH - 64
	}

	// Official Inspera existing-highlight bubble: no full-screen backdrop so scrolling stays 100% responsive
	bdrColor := ui.Hex("#cbd5e1")
	if a.State.Settings.Contrast != state.ContrastStandard {
		bdrColor = pal.BorderStrong
	}
	ui.Overlay(c, func() {
		ui.Row(c.Key("hl-del-popover")).Absolute().Left(x).Top(y).
			Radius(6).Background(pal.Surface).
			Border(1, bdrColor).Shadow(0, 4, 16, 0, ui.RGBA(15, 23, 42, 0.14)).
			AlignItems(ui.Stretch).Children(func() {
			delBtn := ui.ButtonBase(c.Key("pop-del-hl")).MinWidth(104).Padding(8, 14).Radius(5).Cursor(ui.CursorPointer)
			fg := pal.Text
			if delBtn.Hovered() {
				if a.State.Settings.Contrast == state.ContrastStandard {
					delBtn.Background(ui.Hex("#fef2f2"))
				} else {
					delBtn.Background(pal.SurfaceAlt)
				}
				fg = pal.AlertRed
			}
			delBtn.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Icon(c, svgTrashIcon).Size(17, 17).TextColor(fg)
					ui.Text(c, "Delete Highlight").FontSize(12).TextColor(fg)
				})
			})
			if delBtn.Clicked() {
				a.removeAnnotation(att, hm.AnnotationID)
				a.HighlightMenu = nil
			}
		})
	})
}

func (a *App) viewSelectionPopover(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	sel := a.PendingSel
	if sel == nil {
		return
	}

	dismiss := func() {
		cp := *sel
		a.DismissedSel = &cp
		a.ClearSelContainer = sel.ContainerID
		a.PendingSel = nil
		a.SelTrack = nil
	}

	if c.Shortcut(0, ui.KeyEscape) {
		dismiss()
		return
	}

	winW, winH := c.Size()
	const popW float32 = 152
	const popH float32 = 56

	x := sel.AnchorX - popW/2
	if x < 12 {
		x = 12
	}
	if winW > popW+24 && x > winW-popW-12 {
		x = winW - popW - 12
	}
	y := sel.AnchorTopY - popH - 10
	if y < 64 {
		y = sel.AnchorBottomY + 10
	}
	if winH > popH+70 && y > winH-popH-64 {
		y = winH - popH - 64
	}

	bdrColor := ui.Hex("#cbd5e1")
	divColor := ui.Hex("#e2e8f0")
	hoverBg := ui.Hex("#eff6ff")
	hoverFg := ui.Hex("#0066b3")
	if a.State.Settings.Contrast != state.ContrastStandard {
		bdrColor = pal.BorderStrong
		divColor = pal.Border
		hoverBg = pal.SurfaceAlt
		hoverFg = pal.ActiveBlue
	}

	// Official Inspera IELTS floating bubble: no full-screen backdrop so page scrolling stays 100% responsive
	ui.Overlay(c, func() {
		ui.Row(c.Key("sel-popover")).Absolute().Left(x).Top(y).
			Radius(6).Background(pal.Surface).
			Border(1, bdrColor).Shadow(0, 4, 16, 0, ui.RGBA(15, 23, 42, 0.14)).
			AlignItems(ui.Stretch).Children(func() {
			// Note button
			noteBtn := ui.ButtonBase(c.Key("pop-note")).MinWidth(70).Padding(8, 14).Radius(5, 0, 0, 5).Cursor(ui.CursorPointer)
			noteFg := pal.Text
			if noteBtn.Hovered() {
				noteBtn.Background(hoverBg)
				noteFg = hoverFg
			}
			noteBtn.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Icon(c, svgNoteIcon).Size(17, 17).TextColor(noteFg)
					ui.Text(c, "Note").FontSize(12).TextColor(noteFg)
				})
			})
			if noteBtn.Clicked() {
				empty := ""
				id := fmt.Sprintf("ann-%d", time.Now().UnixNano())
				att.Annotations = append(att.Annotations, state.Annotation{
					ID:          id,
					ContainerID: sel.ContainerID,
					StartOffset: sel.Start,
					EndOffset:   sel.End,
					Text:        sel.Text,
					Note:        &empty,
				})
				a.saveAttempt(att)
				dismiss()
				a.NotesOpen = true
				a.FocusedNoteID = id
			}

			ui.Box(c).Width(1).Background(divColor)

			// Highlight button
			hlBtn := ui.ButtonBase(c.Key("pop-hl")).MinWidth(78).Padding(8, 14).Radius(0, 5, 5, 0).Cursor(ui.CursorPointer)
			hlFg := pal.Text
			if hlBtn.Hovered() {
				hlBtn.Background(hoverBg)
				hlFg = hoverFg
			}
			hlBtn.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Icon(c, svgHighlightIcon).Size(17, 17).TextColor(hlFg)
					ui.Text(c, "Highlight").FontSize(12).TextColor(hlFg)
				})
			})
			if hlBtn.Clicked() {
				att.Annotations = append(att.Annotations, state.Annotation{
					ID:          fmt.Sprintf("ann-%d", time.Now().UnixNano()),
					ContainerID: sel.ContainerID,
					StartOffset: sel.Start,
					EndOffset:   sel.End,
					Text:        sel.Text,
				})
				a.saveAttempt(att)
				dismiss()
			}
		})
	})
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
				if ui.Text(c.Key("timer-toggle"), timerLabel).FontSize(12).TextColor(timerColor).Cursor(ui.CursorPointer).Clicked() {
					a.ShowExactSec = !a.ShowExactSec
				}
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
			dur := a.Audio.Duration()
			posSec := pos.Seconds()
			durSec := dur.Seconds()
			if durSec < 1 {
				durSec = 1
			}
			displaySec := posSec
			if a.Scrubbing {
				displaySec = a.ScrubPos
			}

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

				ui.Text(c, formatDuration(time.Duration(displaySec*float64(time.Second)))).FontSize(12).TextColor(pal.TextSecondary)
				slVal := displaySec
				sl := ui.Slider(c.Key("l-seek"), &slVal, 0, durSec).Width(150)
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
				ui.Text(c, formatDuration(dur)).FontSize(12).TextColor(pal.TextSecondary)

				spd := fmt.Sprintf("%.2gx", a.Audio.Speed())
				if ui.Button(c.Key("l-spd"), spd).Width(48).Clicked() {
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
				if ui.Button(c.Key("l-back5"), "-5s").Clicked() {
					a.Audio.Seek(pos - 5*time.Second)
				}
				showPause := a.Audio.Playing() || (a.Scrubbing && a.ScrubWasPlaying)
				playBtn := ui.ButtonBase(c.Key("l-play")).Width(36).Height(30).Radius(6).Background(pal.ActiveBlue).Cursor(ui.CursorPointer)
				if playBtn.Hovered() {
					playBtn.Background(ui.Hex("#1d4ed8"))
				}
				playBtn.Children(func() {
					if showPause {
						ui.Icon(c, svgPauseIcon).Size(14, 14).TextColor(ui.Hex("#ffffff"))
					} else {
						ui.Icon(c, svgPlayIcon).Size(14, 14).TextColor(ui.Hex("#ffffff"))
					}
				})
				if playBtn.Clicked() {
					a.Audio.Toggle()
				}
				if ui.Button(c.Key("l-fwd5"), "+5s").Clicked() {
					a.Audio.Seek(pos + 5*time.Second)
				}
			})
		})
	})

	ui.Scroll(c.Key("l-scroll-"+strconv.Itoa(part.PartNumber))).FillWidth().Grow(1).Padding(18, 28, 72, 28).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1160).Gap(18).Children(func() {
				if part.Context != "" {
					ui.Box(c).FillWidth().Padding(10, 14).Background(pal.SurfaceAlt).BorderWidth(0, 0, 0, 4).BorderColor(pal.ActiveBlue).Children(func() {
						a.viewAnnotatableTextStyled(c, pal, fs-1, pal.TextSecondary, false, fmt.Sprintf("listening-p%d-ctx", part.PartNumber), part.Context, att)
					})
				}
				for gi := range part.Groups {
					a.viewQuestionGroup(c, pal, fs, fmt.Sprintf("listening-p%d", part.PartNumber), &part.Groups[gi], att.ListeningAnswers, att)
				}
			})
		})
	})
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

	// Official 50/50 Resizable Split Pane
	ui.SplitPercent(c.Key("r-split"), &a.SplitPct,
		func() {
			ui.Scroll(c.Key("r-left-"+strconv.Itoa(passage.PartNumber))).Fill().Padding(20, 24, 72, 24).Children(func() {
				ui.Column(c).FillWidth().Gap(18).Children(func() {
					ui.Text(c, passage.Title).FontSize(fs + 5).Bold().LineHeight(1.35).TextColor(pal.Text).FillWidth()
					if passage.Subtitle != "" {
						ui.Text(c, passage.Subtitle).FontSize(fs).LineHeight(1.6).TextColor(pal.TextSecondary).FillWidth()
					}
					for idx, para := range passage.Paragraphs {
						cid := fmt.Sprintf("reading-p%d-para-%d", passage.PartNumber, idx)
						ui.Row(c.Key(cid)).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
							if para.Label != "" {
								ui.Text(c, para.Label).FontSize(fs).Bold().LineHeight(1.8).TextColor(pal.Text).Width(22).Shrink(0)
							}
							a.viewAnnotatableText(c, pal, fs, cid, para.Text, att)
						})
					}
				})
			})
		},
		func() {
			ui.Scroll(c.Key("r-right-"+strconv.Itoa(passage.PartNumber))).Fill().Padding(20, 24, 72, 24).Children(func() {
				ui.Column(c).FillWidth().Gap(18).Children(func() {
					for gi := range passage.Groups {
						a.viewQuestionGroup(c, pal, fs, fmt.Sprintf("reading-p%d", passage.PartNumber), &passage.Groups[gi], att.ReadingAnswers, att)
					}
				})
			})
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

func (a *App) viewAnnotatableText(c *ui.Context, pal ExamPalette, fs float32, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, pal.Text, false, true, containerID, text, att, nil)
}

func (a *App) viewAnnotatableInline(c *ui.Context, pal ExamPalette, fs float32, bold bool, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, pal.Text, bold, false, containerID, text, att, nil)
}

func (a *App) viewAnnotatableTextStyled(c *ui.Context, pal ExamPalette, fs float32, fg ui.Color, bold bool, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, fg, bold, true, containerID, text, att, nil)
}

// runeOffsetToUTF16 converts a rune index into a UTF-16 code-unit index (for ui.TextLayout.Caret).
func runeOffsetToUTF16(runes []rune, runeIdx int) int {
	if runeIdx > len(runes) {
		runeIdx = len(runes)
	}
	u := 0
	for i := 0; i < runeIdx; i++ {
		if runes[i] > 0xFFFF {
			u += 2
		} else {
			u++
		}
	}
	return u
}

// utf16OffsetToRune converts a UTF-16 code-unit index (returned by ui.TextLayout.IndexAt) to a rune index.
func utf16OffsetToRune(runes []rune, utf16Idx int) int {
	u := 0
	for i, r := range runes {
		if u >= utf16Idx {
			return i
		}
		if r > 0xFFFF {
			u += 2
		} else {
			u++
		}
	}
	return len(runes)
}

// selectionBounds computes the exact window-space (centerX, topY, bottomY) of the selected text range,
// scaled to the element's rendered bounds so the floating popup never overlaps the selected text.
func selectionBounds(c *ui.Context, spans []ui.Span, runes []rune, s, e int, fs float32, weight int, b ui.Rect) (centerX, topY, bottomY float32) {
	if b.W > 0 && e > s {
		layout := ui.ShapeRichText(spans, ui.Font{Family: c.Theme().Font, Size: fs, Weight: weight, LineHeight: 1.8}, b.W)
		scaleY := float32(1)
		if _, lh := layout.Size(); lh > 0 && b.H > 0 {
			scaleY = b.H / lh
		}
		uS := runeOffsetToUTF16(runes, s)
		uE := runeOffsetToUTF16(runes, e)
		if rects := layout.SelectionRects(ui.TextInputRange{Start: uS, End: uE}); len(rects) > 0 {
			first := rects[0]
			last := rects[len(rects)-1]
			return b.X + first.X + first.W/2, b.Y + first.Y*scaleY, b.Y + (last.Y+last.H)*scaleY
		}
		rStart := layout.Caret(uS)
		rEnd := layout.Caret(uE)
		return b.X + (rStart.X+rEnd.X)/2, b.Y + rStart.Y*scaleY, b.Y + (rEnd.Y+rEnd.H)*scaleY
	}
	return b.X + b.W/2, b.Y, b.Y + b.H
}

func (a *App) viewAnnotatableCore(c *ui.Context, pal ExamPalette, fs float32, fg ui.Color, bold, fillGrow bool, containerID, text string, att *state.Attempt, onPlainClick func()) {
	// Interval-boundary sweep using RUNE offsets (matching mygo/ui TextSelection rune indices!)
	runes := []rune(text)
	nRunes := len(runes)

	var local []state.Annotation
	if att != nil {
		for _, ann := range att.Annotations {
			if ann.ContainerID == containerID {
				local = append(local, ann)
			}
		}
	}

	weight := 0
	if bold {
		weight = 700
	}

	var spans []ui.Span
	if len(local) == 0 {
		spans = []ui.Span{{Text: text, Size: fs, Color: fg, Weight: weight}}
	} else {
		ptSet := map[int]struct{}{0: {}, nRunes: {}}
		for _, ann := range local {
			s := max(0, min(ann.StartOffset, nRunes))
			e := max(s, min(ann.EndOffset, nRunes))
			ptSet[s] = struct{}{}
			ptSet[e] = struct{}{}
		}
		pts := make([]int, 0, len(ptSet))
		for p := range ptSet {
			pts = append(pts, p)
		}
		sort.Ints(pts)
		for i := 0; i < len(pts)-1; i++ {
			s, e := pts[i], pts[i+1]
			if e <= s {
				continue
			}
			hasNote := false
			count := 0
			for _, ann := range local {
				if ann.StartOffset <= s && ann.EndOffset >= e {
					count++
					if ann.Note != nil {
						hasNote = true
					}
				}
			}
			sp := ui.Span{Text: string(runes[s:e]), Size: fs, Color: fg, Weight: weight}
			if count > 1 {
				sp.Background = pal.OverlapBg
				sp.Color = pal.OverlapFg
			} else if count == 1 && hasNote {
				sp.Background = pal.NoteBg
				sp.Color = pal.NoteFg
			} else if count == 1 {
				sp.Background = pal.HighlightBg
				sp.Color = pal.HighlightFg
			}
			spans = append(spans, sp)
		}
	}

	el := ui.RichText(c.Key("rt-"+containerID), spans...).FontSize(fs).LineHeight(1.8).Selectable()
	if fillGrow {
		el.Grow(1).MinWidth(0)
	}
	if a.ClearSelContainer == containerID {
		el.SetTextSelection(0, 0)
		a.ClearSelContainer = ""
	}
	curBounds := el.Bounds()
	// Dismiss floating popovers immediately on scroll AND clear the text selection
	// so no zombie selection lingers in an off-screen paragraph to steal focus later!
	if a.PendingSel != nil && a.PendingSel.ContainerID == containerID && curBounds.H > 0 {
		if dy := curBounds.Y - a.PendingSel.LastBoundsY; dy > 1 || dy < -1 {
			el.SetTextSelection(0, 0)
			cp := *a.PendingSel
			a.DismissedSel = &cp
			a.PendingSel = nil
			a.SelTrack = nil
		}
	}
	if a.HighlightMenu != nil && a.HighlightMenu.ContainerID == containerID && curBounds.H > 0 {
		if dy := curBounds.Y - a.HighlightMenu.LastBoundsY; dy > 1 || dy < -1 {
			a.HighlightMenu = nil
		}
	}
	s, e := el.TextSelection()
	if s > e {
		s, e = e, s
	}
	_, pressing := el.PressedButton()
	_, _, dragEnded := el.DragEnded()
	dblClicked := el.DoubleClicked()
	if e > s && e <= nRunes {
		selText := strings.TrimSpace(string(runes[s:e]))
		isDismissed := a.DismissedSel != nil &&
			a.DismissedSel.ContainerID == containerID &&
			a.DismissedSel.Start == s &&
			a.DismissedSel.End == e
		alreadyShown := a.PendingSel != nil &&
			a.PendingSel.ContainerID == containerID &&
			a.PendingSel.Start == s &&
			a.PendingSel.End == e

		if selText != "" && !isDismissed && !alreadyShown {
			now := c.Now()
			if dragEnded || dblClicked {
				// Instant open anchored directly above/below the exact selected text
				if a.PendingSel != nil && a.PendingSel.ContainerID != containerID {
					a.ClearSelContainer = a.PendingSel.ContainerID
				}
				ax, topY, botY := selectionBounds(c, spans, runes, s, e, fs, weight, curBounds)
				a.PendingSel = &PendingSelection{
					ContainerID:   containerID,
					Start:         s,
					End:           e,
					Text:          string(runes[s:e]),
					AnchorX:       ax,
					AnchorTopY:    topY,
					AnchorBottomY: botY,
					LastBoundsY:   curBounds.Y,
				}
				a.SelTrack = nil
				a.HighlightMenu = nil
				a.DismissedSel = nil
			} else if a.PendingSel == nil || a.PendingSel.ContainerID == containerID || pressing || el.Pressed() {
				if a.SelTrack == nil || a.SelTrack.ContainerID != containerID || a.SelTrack.Start != s || a.SelTrack.End != e {
					// Selection is actively changing (user dragging): track & hide popover until settled
					ax, topY, botY := selectionBounds(c, spans, runes, s, e, fs, weight, curBounds)
					a.SelTrack = &SelectionTracker{
						ContainerID:   containerID,
						Start:         s,
						End:           e,
						ChangedAt:     now,
						AnchorX:       ax,
						AnchorTopY:    topY,
						AnchorBottomY: botY,
						LastBoundsY:   curBounds.Y,
					}
					if a.PendingSel != nil && a.PendingSel.ContainerID == containerID {
						a.PendingSel = nil
					}
					a.HighlightMenu = nil
					c.After(45 * time.Millisecond)
				} else if !pressing && !el.Pressed() && now.Sub(a.SelTrack.ChangedAt) >= 40*time.Millisecond {
					// Selection settled & mouse released: open popover ONCE anchored to selected text
					if a.PendingSel != nil && a.PendingSel.ContainerID != containerID {
						a.ClearSelContainer = a.PendingSel.ContainerID
					}
					a.PendingSel = &PendingSelection{
						ContainerID:   containerID,
						Start:         s,
						End:           e,
						Text:          string(runes[s:e]),
						AnchorX:       a.SelTrack.AnchorX,
						AnchorTopY:    a.SelTrack.AnchorTopY,
						AnchorBottomY: a.SelTrack.AnchorBottomY,
						LastBoundsY:   a.SelTrack.LastBoundsY,
					}
					a.HighlightMenu = nil
					a.DismissedSel = nil
				} else {
					c.After(25 * time.Millisecond)
				}
			}
		}
	} else {
		// Selection cleared on this container
		if a.SelTrack != nil && a.SelTrack.ContainerID == containerID {
			a.SelTrack = nil
		}
		if a.PendingSel != nil && a.PendingSel.ContainerID == containerID {
			a.PendingSel = nil
		}
		if a.DismissedSel != nil && a.DismissedSel.ContainerID == containerID {
			a.DismissedSel = nil
		}

		// Pixel-exact hit-test on existing highlights using SelectionRects (never fires on clicks below/outside!)
		leftClick := el.Clicked()
		rightClick := el.RightClicked()
		handledHighlight := false
		if (leftClick || rightClick) && len(local) > 0 {
			b := curBounds
			px, py, hasPos := el.PointerPosition()
			var hit *state.Annotation
			if hasPos && b.W > 0 {
				layout := ui.ShapeRichText(spans, ui.Font{Family: c.Theme().Font, Size: fs, Weight: weight, LineHeight: 1.8}, b.W)
				scaleY := float32(1)
				if _, lh := layout.Size(); lh > 0 && b.H > 0 {
					scaleY = b.H / lh
				}
				for i := len(local) - 1; i >= 0; i-- {
					ann := &local[i]
					uS := runeOffsetToUTF16(runes, max(0, min(ann.StartOffset, nRunes)))
					uE := runeOffsetToUTF16(runes, max(0, min(ann.EndOffset, nRunes)))
					if uE <= uS {
						continue
					}
					for _, r := range layout.SelectionRects(ui.TextInputRange{Start: uS, End: uE}) {
						scaled := ui.Rect{X: r.X, Y: r.Y * scaleY, W: r.W, H: r.H * scaleY}
						if scaled.Contains(px, py) {
							hit = ann
							break
						}
					}
					if hit != nil {
						break
					}
				}
			}
			if hit != nil {
				handledHighlight = true
				if leftClick && hit.Note != nil {
					a.NotesOpen = true
					a.FocusedNoteID = hit.ID
					a.HighlightMenu = nil
				} else {
					ax, topY, botY := selectionBounds(c, spans, runes, hit.StartOffset, hit.EndOffset, fs, weight, b)
					a.HighlightMenu = &HighlightMenu{
						ContainerID:   containerID,
						AnnotationID:  hit.ID,
						AnchorX:       ax,
						AnchorTopY:    topY,
						AnchorBottomY: botY,
						LastBoundsY:   b.Y,
					}
				}
			}
		}
		if leftClick && !handledHighlight && onPlainClick != nil {
			onPlainClick()
		}
	}
}

func (a *App) removeAnnotation(att *state.Attempt, id string) {
	if att == nil {
		return
	}
	next := make([]state.Annotation, 0, len(att.Annotations))
	for _, ann := range att.Annotations {
		if ann.ID != id {
			next = append(next, ann)
		}
	}
	att.Annotations = next
	if a.FocusedNoteID == id {
		a.FocusedNoteID = ""
	}
	a.saveAttempt(att)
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
	ui.Column(c.Key("grp-"+g.ID)).FillWidth().Gap(10).Children(func() {
		if g.Title != "" {
			a.viewAnnotatableTextStyled(c, pal, fs+1, pal.Text, true, prefix+"-gt-"+g.ID, g.Title, att)
		}
		if g.Instruction != "" {
			a.viewAnnotatableTextStyled(c, pal, fs-0.5, pal.Text, false, prefix+"-gi-"+g.ID, g.Instruction, att)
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

			if g.ReferenceBox != nil && len(g.ReferenceBox.Items) > 0 {
				ui.Column(c).FillWidth().Padding(12, 14).Background(pal.SurfaceAlt).Border(1, pal.Border).Radius(4).Gap(6).Children(func() {
					ui.Text(c, g.ReferenceBox.Title).FontSize(fs - 0.5).Bold().TextColor(pal.Text).FillWidth()
					for ri, it := range g.ReferenceBox.Items {
						a.viewAnnotatableTextStyled(c, pal, fs-0.5, pal.Text, false, fmt.Sprintf("%s-ref-%s-%d", prefix, g.ID, ri), fmt.Sprintf("%s   %s", it.Key, it.Text), att)
					}
				})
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
		ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
			bdr := ui.RGBA(0, 0, 0, 0)
			if isActive {
				bdr = pal.ActiveBlue
			}
			if ui.Box(c.Key(fmt.Sprintf("qnum-%d", q.Number))).MinWidth(26).Height(26).Padding(0, 5).Border(1.5, bdr).Radius(2).Center().Children(func() {
				ui.Text(c, strconv.Itoa(q.Number)).FontSize(fs - 0.5).Bold().TextColor(pal.Text)
			}).Clicked() {
				a.ActiveQuestion = q.Number
			}

			if q.Type == "fill" && strings.Contains(q.Prompt, "___") {
				a.viewRichBlankLine(c, pal, fs, fmt.Sprintf("%s-fill-%d", prefix, q.Number), strings.ReplaceAll(q.Prompt, "___", fmt.Sprintf("{{%d}}", q.Number)), false, answers, att)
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
					cleanLabel := optPrefixRe.ReplaceAllString(opt.Label, "")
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
						a.viewAnnotatableCore(c, pal, fs, fg, false, true, fmt.Sprintf("%s-q%d-opt-%s", prefix, q.Number, optVal), cleanLabel, att, selectThis)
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
					cleanLabel := optPrefixRe.ReplaceAllString(opt.Label, "")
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
						a.viewAnnotatableCore(c, pal, fs, fg, false, true, fmt.Sprintf("%s-q%d-mopt-%s", prefix, q.Number, optVal), cleanLabel, att, func() {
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
			if !strings.Contains(q.Prompt, "___") {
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

func (a *App) viewNotesDrawer(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	ui.Column(c).Width(300).Shrink(0).FillHeight().Background(pal.Surface).BorderWidth(0, 0, 0, 1).BorderColor(pal.Border).Children(func() {
		ui.Row(c).Height(56).Shrink(0).Padding(0, 16).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "Notes").FontSize(15).Bold().TextColor(pal.Text)
			if ui.Button(c.Key("close-notes"), "×").Clicked() {
				a.NotesOpen = false
			}
		})

		ui.Scroll(c).FillWidth().Grow(1).Padding(12, 14).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				count := 0
				var deleteID string
				if att != nil {
					for i := range att.Annotations {
						ann := &att.Annotations[i]
						if ann.Note == nil {
							continue
						}
						count++
						focused := a.FocusedNoteID == ann.ID
						cardBg := pal.Surface
						cardFg := pal.Text
						bdr := pal.Border
						if focused {
							cardBg = pal.NoteBg
							cardFg = pal.NoteFg
							bdr = pal.NoteBg
						}
						quote := ann.Text
						if len(quote) > 42 {
							quote = quote[:42] + "…"
						}
						annID := ann.ID
						ui.Column(c.Key("ncard-"+annID)).FillWidth().Padding(10, 12).Radius(4).Background(cardBg).Border(1, bdr).Gap(6).Children(func() {
							ui.Textf(c, "Note: %s", quote).FontSize(12).Bold().TextColor(cardFg).FillWidth()
							noteVal := *ann.Note
							if ui.TextArea(c.Key("nta-"+annID), &noteVal).Placeholder("Start typing your note").FillWidth().Height(68).Changed() {
								*ann.Note = noteVal
								a.FocusedNoteID = annID
								a.saveAttempt(att)
							}
							ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
								if ui.Button(c.Key("ndel-"+annID), "Delete").Clicked() {
									deleteID = annID
								}
							})
						})
					}
					if deleteID != "" {
						a.removeAnnotation(att, deleteID)
					}
				}
				if count == 0 {
					ui.Text(c, "Select text in the passage and click Note to attach a note here.").FontSize(13).TextColor(pal.TextMuted).FillWidth()
				}
			})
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
		ui.ScrollHorizontal(c).Grow(1).Padding(0, 8).Children(func() {
			ui.Row(c).FillHeight().AlignItems(ui.Stretch).Gap(6).Children(func() {
				for _, pn := range parts {
					isActivePart := pn.num == a.ActivePart
					topColor := ui.RGBA(0, 0, 0, 0)
					if isActivePart {
						topColor = pal.ActiveBlue
					}
					switchToPart := func() {
						a.ActivePart = pn.num
						a.PendingSel = nil
						a.HighlightMenu = nil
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
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Padding(0, 8).Children(func() {
			if ui.Button(c.Key("nav-prev"), "←").Width(36).Clicked() {
				if a.ActiveSection == "writing" {
					if a.ActivePart > 1 {
						a.ActivePart--
					}
				} else if a.ActiveQuestion > 1 {
					a.ActiveQuestion--
				}
			}
			if ui.PrimaryButton(c.Key("nav-next"), "→").Width(36).Clicked() {
				if a.ActiveSection == "writing" {
					if a.ActivePart < 2 {
						a.ActivePart++
					}
				} else if a.ActiveQuestion < 40 {
					a.ActiveQuestion++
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
					a.Audio.Close()
					a.saveAttempt(att)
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
