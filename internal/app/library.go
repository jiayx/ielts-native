package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/scoring"
)

func (a *App) viewHome(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	sidebarTop := max(bar.Bottom+12, 18)

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		// Modern macOS-style tinted sidebar
		ui.Column(c).Width(238).Shrink(0).FillHeight().
			Background(ui.Hex("#eef0f5")).
			BorderWidth(0, 1, 0, 0).BorderColor(ui.Hex("#dfe3ec")).
			Children(func() {
				// Draggable top area clearing macOS traffic lights
				ui.Box(c).FillWidth().Height(sidebarTop).DragWindow()

				ui.Column(c).FillWidth().Grow(1).Padding(4, 14, 16, 14).Gap(18).Children(func() {
					// Brand mark
					ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(2, 6).DragWindow().Children(func() {
						ui.Text(c, "Prep").FontSize(22).Bold().TextColor(ui.Hex("#0f172a"))
						ui.Text(c, "9").FontSize(22).Bold().TextColor(ui.Hex("#d92338"))
					})

					// Navigation section
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, "WORKSPACE").FontSize(10.5).Bold().TextColor(ui.Hex("#94a3b8")).Padding(0, 8, 4, 8)
						a.viewSidebarNavItem(c, "nav-library", string(HomeTabLibrary), "Library", fmt.Sprintf("%d", len(a.Installed)))
						a.viewSidebarNavItem(c, "nav-store", string(HomeTabStore), "Pack Store", "")
					})

					ui.Spacer(c)

					// Bottom profile card
					ui.Column(c).FillWidth().Padding(12).Radius(10).Background(ui.Hex("#ffffff")).
						Border(1, ui.Hex("#e2e6ee")).Gap(8).Children(func() {
						ui.Text(c, "Candidate ID").FontSize(11).Bold().TextColor(t.TextMuted)
						if ui.TextInput(c.Key("cand-id"), &a.State.CandidateID).Placeholder("IELTS-001024").FillWidth().Changed() {
							_ = a.State.Save()
						}
					})
				})
			})

		// Main Content Canvas
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
			// Subtle draggable top bar matching window chrome
			ui.Box(c).FillWidth().Height(max(bar.Height, 16)).DragWindow()

			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(8, 32, 24, 32).Gap(16).Children(func() {
				if a.HomeTab == string(HomeTabStore) {
					a.viewStore(c)
				} else {
					a.viewLibrary(c)
				}
			})
		})
	})
}

func (a *App) viewSidebarNavItem(c *ui.Context, key, tabID, label, count string) {
	active := a.HomeTab == tabID
	bg := ui.RGBA(0, 0, 0, 0)
	fg := ui.Hex("#475569")
	if active {
		bg = ui.Hex("#ffffff")
		fg = ui.Hex("#0f172a")
	}

	row := ui.Row(c.Key(key)).FillWidth().Padding(9, 12).Radius(8).Background(bg).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer)
	if active {
		row.Border(1, ui.Hex("#dde2ec"))
	} else if row.Hovered() {
		row.Background(ui.Hex("#e3e6ee"))
	}
	row.Children(func() {
		el := ui.Text(c, label).FontSize(13.5).TextColor(fg)
		if active {
			el.Bold()
		}
		if count != "" {
			pillBg := ui.Hex("#e2e8f0")
			pillFg := ui.Hex("#475569")
			if active {
				pillBg = ui.Hex("#eff6ff")
				pillFg = ui.Hex("#2563eb")
			}
			ui.Box(c).Padding(1, 7).Radius(999).Background(pillBg).Children(func() {
				ui.Text(c, count).FontSize(11).Bold().TextColor(pillFg)
			})
		}
	})
	if row.Clicked() {
		a.HomeTab = tabID
	}
}

func (a *App) viewLibrary(c *ui.Context) {
	t := c.Theme()

	// Page Header
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, "Test Library").FontSize(24).Bold().TextColor(t.Text)
			ui.Text(c, "Offline Inspera-style IELTS mock exams. Drag & drop any .zip pack onto this window.").FontSize(13).TextColor(t.TextMuted).FillWidth()
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.TextInput(c.Key("lib-search"), &a.SearchQuery).Placeholder("Search packs...").Width(220)
			if ui.PrimaryButton(c.Key("lib-import"), "+ Import .zip").Clicked() {
				a.OpenImportDialog()
			}
		})
	})

	if len(a.Installed) == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(12).Background(t.Surface).Radius(14).
			Border(1, t.Border).Padding(48).Children(func() {
			ui.Text(c, "No IELTS Packs Installed Yet").FontSize(19).Bold().TextColor(t.Text)
			ui.Text(c, "This native client ships with zero bundled questions. Subscribe to a catalog.json URL in Pack Store, or drag a local .zip pack here.").FontSize(13.5).TextColor(t.TextMuted)
			ui.Row(c).Gap(10).Padding(8, 0, 0, 0).Children(func() {
				if ui.PrimaryButton(c.Key("empty-store"), "Browse Pack Store").Clicked() {
					a.HomeTab = string(HomeTabStore)
				}
				if ui.Button(c.Key("empty-import"), "Import Local .zip...").Clicked() {
					a.OpenImportDialog()
				}
			})
		})
		return
	}

	q := strings.ToLower(strings.TrimSpace(a.SearchQuery))
	ui.Scroll(c.Key("lib-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Padding(2, 14, 24, 4).Children(func() {
			for _, p := range a.Installed {
				if q != "" && !strings.Contains(strings.ToLower(p.Manifest.Title+" "+p.Manifest.Book+" "+strings.Join(p.Manifest.Tags, " ")), q) {
					continue
				}
				a.viewInstalledCard(c, p)
			}
		})
	})
}

func (a *App) viewInstalledCard(c *ui.Context, p pack.InstalledPack) {
	t := c.Theme()
	att, hasAttempt := a.State.Attempts[p.Manifest.ID]

	ui.Column(c.Key("card-"+p.Manifest.ID)).FillWidth().Padding(18, 22).Radius(12).
		Background(t.Surface).Border(1, t.Border).Gap(12).Children(func() {
		// Top Row: Title + Metadata pills + Remove
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, p.Manifest.Title).FontSize(16).Bold().TextColor(t.Text)
				kind := p.Manifest.Kind
				if kind == "" {
					kind = "Academic"
				}
				ui.Box(c).Padding(2, 8).Radius(999).Background(ui.Hex("#eff6ff")).Children(func() {
					ui.Text(c, kind).FontSize(11).Bold().TextColor(ui.Hex("#2563eb"))
				})
				ui.Box(c).Padding(2, 8).Radius(999).Background(ui.Hex("#f1f5f9")).Children(func() {
					ui.Text(c, formatBytes(p.SizeOnDisk)).FontSize(11).TextColor(ui.Hex("#475569"))
				})
				if !p.InstalledAt.IsZero() {
					ui.Textf(c, "Downloaded %s", p.InstalledAt.Format("01-02 15:04")).FontSize(11.5).TextColor(t.TextMuted)
				}
			})
			if ui.Button(c.Key("del-"+p.Manifest.ID), "Remove").Clicked() {
				_ = a.Packs.RemovePack(p.Manifest.ID)
				a.RefreshInstalled()
				a.ShowToast(fmt.Sprintf("Removed %s", p.Manifest.Title), false)
			}
		})

		// Topic Tags Chips
		if len(p.Manifest.Tags) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for ti, tag := range p.Manifest.Tags {
					ui.Box(c.Key(fmt.Sprintf("tag-%s-%d", p.Manifest.ID, ti))).Padding(3, 9).Radius(6).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).Children(func() {
						ui.Text(c, tag).FontSize(11.5).TextColor(ui.Hex("#475569"))
					})
				}
			})
		}

		// Saved Progress Strip
		isReadingOnly := p.Manifest.Kind == "reading-passage" || p.Manifest.Kind == "reading-only"
		if hasAttempt {
			rAnswered := countValidAnswers(att.ReadingAnswers, p.ReadingQNums)
			rTotal := len(p.ReadingQNums)
			lAnswered := countValidAnswers(att.ListeningAnswers, p.ListeningQNums)
			lTotal := len(p.ListeningQNums)
			if lTotal == 0 {
				lTotal = 40
			}
			if rTotal == 0 {
				rTotal = 40
			}
			ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Textf(c, "Last saved %s", att.UpdatedAt.Format("01-02 15:04")).FontSize(12).TextColor(t.TextMuted)
				if isReadingOnly {
					ui.Textf(c, "Reading %d/%d answered", rAnswered, rTotal).FontSize(12).Bold().TextColor(ui.Hex("#047857"))
				} else {
					ui.Textf(c, "Listening %d/%d", lAnswered, lTotal).FontSize(12).Bold().TextColor(ui.Hex("#1d4ed8"))
					ui.Textf(c, "Reading %d/%d", rAnswered, rTotal).FontSize(12).Bold().TextColor(ui.Hex("#047857"))
					ui.Textf(c, "Writing %d words", scoring.CountWords(att.WritingTask1)+scoring.CountWords(att.WritingTask2)).FontSize(12).Bold().TextColor(ui.Hex("#7e22ce"))
				}
			})
		}

		// Action Footer Bar
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Padding(2, 0, 0, 0).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if isReadingOnly {
					if ui.PrimaryButton(c.Key("r-only-"+p.Manifest.ID), "Start Reading").Clicked() {
						a.OpenTest(p.Manifest.ID, "reading", "single")
					}
				} else {
					if ui.PrimaryButton(c.Key("full-"+p.Manifest.ID), "Start Full Mock").Clicked() {
						a.OpenTest(p.Manifest.ID, "listening", "full")
					}
					if ui.Button(c.Key("l-"+p.Manifest.ID), "Listening").Clicked() {
						a.OpenTest(p.Manifest.ID, "listening", "single")
					}
					if ui.Button(c.Key("r-"+p.Manifest.ID), "Reading").Clicked() {
						a.OpenTest(p.Manifest.ID, "reading", "single")
					}
					if ui.Button(c.Key("w-"+p.Manifest.ID), "Writing").Clicked() {
						a.OpenTest(p.Manifest.ID, "writing", "single")
					}
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if hasAttempt {
					if a.ConfirmResetPackID == p.Manifest.ID {
						if ui.Button(c.Key("rst-cancel-"+p.Manifest.ID), "Cancel").Clicked() {
							a.ConfirmResetPackID = ""
						}
						if ui.Button(c.Key("rst-ok-"+p.Manifest.ID), "Confirm Reset").TextColor(ui.Hex("#dc2626")).Clicked() {
							a.ResetTest(p.Manifest.ID, p.Manifest.Title)
						}
					} else {
						if ui.Button(c.Key("rst-"+p.Manifest.ID), "Restart").Clicked() {
							a.ConfirmResetPackID = p.Manifest.ID
						}
					}
				}
				revTab := "listening"
				revLabel := "Review & Transcript"
				if isReadingOnly {
					revTab = "reading"
					revLabel = "Review Answers"
				}
				if ui.Button(c.Key("rev-"+p.Manifest.ID), revLabel).Clicked() {
					a.OpenResults(p.Manifest.ID, revTab)
				}
			})
		})
	})
}

func countValidAnswers(answers map[int]string, validNums map[int]bool) int {
	n := 0
	for qNum, val := range answers {
		if strings.TrimSpace(val) == "" {
			continue
		}
		if len(validNums) > 0 && !validNums[qNum] {
			continue
		}
		n++
	}
	return n
}
