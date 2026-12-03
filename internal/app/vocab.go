package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/state"
)

func (a *App) viewVocab(c *ui.Context) {
	t := c.Theme()

	// Header
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, "Vocabulary").FontSize(24).Bold().TextColor(t.Text)
			ui.Text(c, "Words & phrases saved while reading. Select any text in an exam and click “+ Vocab”.").FontSize(13).TextColor(t.TextMuted).FillWidth()
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.TextInput(c.Key("voc-search"), &a.VocabSearch).Placeholder("Search words...").Width(200)
			if picked := viewSegmentedTabs(c, "voc-flt", a.VocabFilter, []segmentedTab{
				{ID: "all", Label: "All"},
				{ID: "learning", Label: "Learning"},
				{ID: "mastered", Label: "Mastered"},
			}, 12); picked != "" {
				a.VocabFilter = picked
			}
		})
	})

	if len(a.State.Vocab) == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(10).Background(t.Surface).Radius(14).Border(1, t.Border).Padding(48).Children(func() {
			ui.Text(c, "Your Vocabulary List is Empty").FontSize(18).Bold().TextColor(t.Text)
			ui.Text(c, "Highlight any unfamiliar word or phrase during a Reading test and click “+ Vocab” to save it with its original sentence.").FontSize(13).TextColor(t.TextMuted)
		})
		return
	}

	q := strings.ToLower(strings.TrimSpace(a.VocabSearch))
	var deleteID string

	ui.Scroll(c.Key("voc-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Padding(2, 14, 24, 4).Children(func() {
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

				ui.Column(c.Key("voc-"+item.ID)).FillWidth().Padding(14, 16).Radius(10).
					Background(t.Surface).Border(1, t.Border).Gap(8).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, item.Word).FontSize(16).Bold().TextColor(t.Text)
							if item.Mastered {
								wp := workspacePalette(c)
								ui.Box(c).Padding(1, 7).Radius(999).Background(wp.GreenBg).Shrink(0).Children(func() {
									ui.Text(c, "Mastered").FontSize(10.5).Bold().TextColor(wp.GreenFg)
								})
							}
							if item.TestTitle != "" {
								ui.Text(c, item.TestTitle).FontSize(11.5).TextColor(t.TextMuted)
							}
						})
						ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
							lbl := "Mark Mastered"
							if item.Mastered {
								lbl = "Unmark"
							}
							if ui.Button(c.Key("voc-m-"+item.ID), lbl).Clicked() {
								item.Mastered = !item.Mastered
								_ = a.State.Save()
							}
							if ui.Button(c.Key("voc-del-"+item.ID), "Remove").Clicked() {
								deleteID = item.ID
							}
						})
					})

					if item.Context != "" {
						ui.Box(c).FillWidth().Padding(6, 10).Radius(6).Background(t.Background).BorderWidth(0, 0, 0, 3).BorderColor(t.Accent).Children(func() {
							ui.Text(c, item.Context).FontSize(12.5).TextColor(t.TextMuted).LineHeight(1.5).FillWidth()
						})
					}

					noteVal := item.Note
					if ui.TextInput(c.Key("voc-note-"+item.ID), &noteVal).Placeholder("Add meaning, synonyms, or memory tip...").FillWidth().Changed() {
						item.Note = noteVal
						_ = a.State.Save()
					}
					ui.Text(c, fmt.Sprintf("Saved %s", item.CreatedAt.Format("2006-01-02 15:04"))).FontSize(11).TextColor(t.TextMuted)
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
