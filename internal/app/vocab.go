package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/state"
)

// buildVocabContextSpans highlights all case-insensitive occurrences of word inside ctx.
func buildVocabContextSpans(ctx, word string, fs float32, fg, hlBg, hlFg ui.Color) []ui.Span {
	w := strings.TrimSpace(word)
	if w == "" || ctx == "" {
		return []ui.Span{{Text: ctx, Size: fs, Color: fg}}
	}
	lowerCtx := strings.ToLower(ctx)
	lowerW := strings.ToLower(w)
	var spans []ui.Span
	pos := 0
	for {
		idx := strings.Index(lowerCtx[pos:], lowerW)
		if idx < 0 {
			if pos < len(ctx) {
				spans = append(spans, ui.Span{Text: ctx[pos:], Size: fs, Color: fg})
			}
			break
		}
		matchStart := pos + idx
		matchEnd := matchStart + len(w)
		if matchStart > pos {
			spans = append(spans, ui.Span{Text: ctx[pos:matchStart], Size: fs, Color: fg})
		}
		if matchEnd <= len(ctx) {
			spans = append(spans, ui.Span{
				Text:       ctx[matchStart:matchEnd],
				Size:       fs,
				Weight:     700,
				Background: hlBg,
				Color:      hlFg,
				Radius:     3,
				PaddingY:   0.5,
			})
		}
		pos = matchEnd
	}
	if len(spans) == 0 {
		return []ui.Span{{Text: ctx, Size: fs, Color: fg}}
	}
	return spans
}

func (a *App) viewVocab(c *ui.Context) {
	t := c.Theme()
	wp := workspacePalette(c)

	totalCount := len(a.State.Vocab)
	masteredCount := 0
	for _, v := range a.State.Vocab {
		if v.Mastered {
			masteredCount++
		}
	}
	learningCount := totalCount - masteredCount

	// Header
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "Vocabulary").FontSize(24).Bold().TextColor(t.Text)
				if totalCount > 0 {
					ui.Box(c).Padding(2, 9).Radius(999).Background(wp.BlueBg).Border(1, wp.BlueBdr).Children(func() {
						ui.Textf(c, "%d words", totalCount).FontSize(11.5).Bold().TextColor(wp.BlueFg)
					})
				}
			})
			ui.Text(c, "Words & phrases saved while reading. Select any text in an exam and click “+ Vocab”.").FontSize(13).TextColor(t.TextMuted).FillWidth()
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.TextInput(c.Key("voc-search"), &a.VocabSearch).Placeholder("Search words, notes...").Width(210)
			if picked := viewSegmentedTabs(c, "voc-flt", a.VocabFilter, []segmentedTab{
				{ID: "all", Label: fmt.Sprintf("All (%d)", totalCount)},
				{ID: "learning", Label: fmt.Sprintf("Learning (%d)", learningCount)},
				{ID: "mastered", Label: fmt.Sprintf("Mastered (%d)", masteredCount)},
			}, 12); picked != "" {
				a.VocabFilter = picked
			}
		})
	})

	if totalCount == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(10).Background(t.Surface).Radius(14).Border(1, t.Border).Padding(48).Children(func() {
			ui.Box(c).Padding(6, 14).Radius(999).Background(wp.BlueBg).Border(1, wp.BlueBdr).Children(func() {
				ui.Text(c, "+ Vocab").FontSize(13).Bold().TextColor(wp.BlueFg)
			})
			ui.Text(c, "Your Vocabulary Notebook is Empty").FontSize(18).Bold().TextColor(t.Text)
			ui.Text(c, "Highlight any unfamiliar word or phrase during a Reading test and click “+ Vocab” to save it with its original sentence.").FontSize(13).TextColor(t.TextMuted)
		})
		return
	}

	// Mastery Progress Banner
	masteryPct := float64(masteredCount) / float64(totalCount)
	ui.Row(c).FillWidth().Padding(10, 16).Radius(10).Background(t.Surface).Border(1, t.Border).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			ui.Box(c).Padding(3, 10).Radius(999).Background(wp.AmberBg).Border(1, wp.AmberBdr).Children(func() {
				ui.Textf(c, "Learning · %d", learningCount).FontSize(11.5).Bold().TextColor(wp.AmberFg)
			})
			ui.Box(c).Padding(3, 10).Radius(999).Background(wp.GreenBg).Border(1, wp.GreenBdr).Children(func() {
				ui.Textf(c, "Mastered · %d", masteredCount).FontSize(11.5).Bold().TextColor(wp.GreenFg)
			})
		})
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Progress(c, masteryPct).Grow(1)
			ui.Textf(c, "%.0f%% mastered", masteryPct*100).FontSize(12).Bold().TextColor(wp.GreenFg).Shrink(0)
		})
	})

	q := strings.ToLower(strings.TrimSpace(a.VocabSearch))
	var deleteID string

	ui.Scroll(c.Key("voc-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Padding(2, 14, 24, 4).Children(func() {
			shown := 0
			for i := range a.State.Vocab {
				item := &a.State.Vocab[i]
				if a.VocabFilter == "learning" && item.Mastered {
					continue
				}
				if a.VocabFilter == "mastered" && !item.Mastered {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(item.Word+" "+item.Context+" "+item.Note+" "+item.TestTitle), q) {
					continue
				}
				shown++

				wordColor := wp.BlueFg
				statusBg, statusFg, statusBdr, statusLbl := wp.AmberBg, wp.AmberFg, wp.AmberBdr, "Learning"
				if item.Mastered {
					wordColor = wp.GreenFg
					statusBg, statusFg, statusBdr, statusLbl = wp.GreenBg, wp.GreenFg, wp.GreenBdr, "✓ Mastered"
				}

				ui.Column(c.Key("voc-"+item.ID)).FillWidth().Padding(14, 16).Radius(10).
					Background(t.Surface).Border(1, t.Border).Gap(10).Children(func() {
					// Top row: Prominent Headword + Status Pill + Actions
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(9).Grow(1).MinWidth(0).Wrap().Children(func() {
							ui.Text(c, item.Word).FontSize(18).Bold().TextColor(wordColor)
							ui.Box(c).Padding(2, 8).Radius(999).Background(statusBg).Border(1, statusBdr).Shrink(0).Children(func() {
								ui.Text(c, statusLbl).FontSize(10.5).Bold().TextColor(statusFg)
							})
							if item.TestTitle != "" {
								ui.Box(c).Padding(2, 8).Radius(6).Background(wp.ChipBg).Shrink(0).Children(func() {
									ui.Text(c, item.TestTitle).FontSize(11).TextColor(wp.ChipFg)
								})
							}
						})

						ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
							mBg, mFg, mBdr, mLbl := wp.GreenBg, wp.GreenFg, wp.GreenBdr, "✓ Mark Mastered"
							if item.Mastered {
								mBg, mFg, mBdr, mLbl = wp.ChipBg, wp.ChipFg, wp.SubtleBdr, "Move to Learning"
							}
							mBtn := ui.ButtonBase(c.Key("voc-m-"+item.ID)).Padding(5, 10).Radius(6).
								Background(mBg).Border(1, mBdr).Cursor(ui.CursorPointer)
							if mBtn.Hovered() {
								mBtn.Background(wp.RowHover)
							}
							mBtn.Children(func() {
								ui.Text(c, mLbl).FontSize(11.5).Bold().TextColor(mFg)
							})
							if mBtn.Clicked() {
								item.Mastered = !item.Mastered
								_ = a.State.Save()
							}

							delBtn := ui.ButtonBase(c.Key("voc-del-"+item.ID)).Padding(5, 9).Radius(6).
								Background(wp.SubtleBg).Border(1, wp.SubtleBdr).Cursor(ui.CursorPointer)
							delFg := t.TextMuted
							if delBtn.Hovered() {
								delBtn.Background(wp.RedBg).Border(1, wp.RedBdr)
								delFg = wp.RedFg
							}
							delBtn.Children(func() {
								ui.Text(c, "Remove").FontSize(11.5).Bold().TextColor(delFg)
							})
							if delBtn.Clicked() {
								deleteID = item.ID
							}
						})
					})

					// Original sentence context with target word highlighted inline
					if item.Context != "" {
						ui.Column(c).FillWidth().Padding(8, 12).Radius(8).Background(wp.SubtleBg).Border(1, wp.SubtleBdr).Gap(3).Children(func() {
							ui.Text(c, "CONTEXT").FontSize(10).Bold().TextColor(t.TextMuted)
							spans := buildVocabContextSpans(item.Context, item.Word, 13, wp.BodyText, wp.EvBg, wp.EvFg)
							ui.RichText(c.Key("voc-ctx-"+item.ID), spans...).FontSize(13).LineHeight(1.55).FillWidth()
						})
					}

					// Editable study note + saved timestamp
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
						noteVal := item.Note
						if ui.TextInput(c.Key("voc-note-"+item.ID), &noteVal).Placeholder("Add meaning, synonyms, or memory tip...").Grow(1).MinWidth(0).Changed() {
							item.Note = noteVal
							_ = a.State.Save()
						}
						ui.Text(c, item.CreatedAt.Local().Format("2006-01-02 15:04")).FontSize(11).TextColor(t.TextMuted).Shrink(0)
					})
				})
			}

			if shown == 0 {
				ui.Column(c).FillWidth().Center().Padding(36).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(8).Children(func() {
					ui.Text(c, "No Matching Words").FontSize(15).Bold().TextColor(t.Text)
					ui.Text(c, "Try clearing your search or switching the filter tab.").FontSize(12.5).TextColor(t.TextMuted)
					if ui.Button(c.Key("voc-clr-flt"), "Show All Words").Clicked() {
						a.VocabSearch = ""
						a.VocabFilter = "all"
					}
				})
			}
		})
	})

	if deleteID != "" {
		next := make([]state.VocabItem, 0, len(a.State.Vocab))
		for _, v := range a.State.Vocab {
			if v.ID != deleteID {
				next = append(next, v)
			}
		}
		a.State.Vocab = next
		_ = a.State.Save()
	}
}
