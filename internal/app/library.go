package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/scoring"
	"github.com/jiayx/prep9/internal/state"
)

func (a *App) viewHome(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	sidebarTop := max(bar.Bottom+12, 18)
	isDark := a.State.Settings.Theme == state.ThemeDark
	sidebarBg := ui.Hex("#eef0f5")
	sidebarBdr := ui.Hex("#dfe3ec")
	if isDark {
		sidebarBg = ui.Hex("#131c2e")
		sidebarBdr = ui.Hex("#1e293b")
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		// Modern macOS-style tinted sidebar
		ui.Column(c).Width(238).Shrink(0).FillHeight().
			Background(sidebarBg).
			BorderWidth(0, 1, 0, 0).BorderColor(sidebarBdr).
			Children(func() {
				// Draggable top area clearing macOS traffic lights
				ui.Box(c).FillWidth().Height(sidebarTop).DragWindow()

				ui.Column(c).FillWidth().Grow(1).Padding(4, 14, 16, 14).Gap(18).Children(func() {
					// Brand mark
					ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(2, 6).DragWindow().Children(func() {
						ui.Text(c, "Prep").FontSize(22).Bold().TextColor(t.Text)
						ui.Text(c, "9").FontSize(22).Bold().TextColor(ui.Hex("#d92338"))
					})

					// Navigation section
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, "WORKSPACE").FontSize(10.5).Bold().TextColor(t.TextMuted).Padding(0, 8, 4, 8)
						a.viewSidebarNavItem(c, "nav-overview", string(HomeTabOverview), "Overview", "")
						a.viewSidebarNavItem(c, "nav-library", string(HomeTabLibrary), "Library", fmt.Sprintf("%d", len(a.Installed)))
						a.viewSidebarNavItem(c, "nav-store", string(HomeTabStore), "Pack Store", "")
						vocabCnt := ""
						if len(a.State.Vocab) > 0 {
							vocabCnt = fmt.Sprintf("%d", len(a.State.Vocab))
						}
						a.viewSidebarNavItem(c, "nav-vocab", string(HomeTabVocab), "Vocabulary", vocabCnt)
						a.viewSidebarNavItem(c, "nav-settings", string(HomeTabSettings), "Settings", "")
					})

					ui.Spacer(c)

					// Bottom profile card
					ui.Column(c).FillWidth().Padding(12).Radius(10).Background(t.Surface).
						Border(1, t.Border).Gap(8).Children(func() {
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
				switch HomeTab(a.HomeTab) {
				case HomeTabOverview:
					a.viewOverview(c)
				case HomeTabStore:
					a.viewStore(c)
				case HomeTabVocab:
					a.viewVocab(c)
				case HomeTabSettings:
					a.viewSettings(c)
				default:
					a.viewLibrary(c)
				}
			})
		})
	})
}

func (a *App) viewSidebarNavItem(c *ui.Context, key, tabID, label, count string) {
	t := c.Theme()
	isDark := a.State.Settings.Theme == state.ThemeDark
	active := a.HomeTab == tabID
	bg := ui.RGBA(0, 0, 0, 0)
	fg := t.TextMuted
	if active {
		bg = t.Surface
		fg = t.Text
	}

	row := ui.Row(c.Key(key)).FillWidth().Padding(9, 12).Radius(8).Background(bg).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer)
	if active {
		row.Border(1, t.Border)
	} else if row.Hovered() {
		if isDark {
			row.Background(ui.Hex("#1e293b"))
		} else {
			row.Background(ui.Hex("#e3e6ee"))
		}
	}
	row.Children(func() {
		el := ui.Text(c, label).FontSize(13.5).TextColor(fg)
		if active {
			el.Bold()
		}
		if count != "" {
			pillBg := t.SurfaceHover
			pillFg := t.TextMuted
			if active {
				pillBg = ui.Hex("#eff6ff")
				pillFg = ui.Hex("#2563eb")
				if isDark {
					pillBg = ui.Hex("#1e3a5f")
					pillFg = ui.Hex("#93c5fd")
				}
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

	// Compact Filter & View-Mode Bar
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if picked := viewSegmentedTabs(c, "lib-stat", a.LibraryStatus, []segmentedTab{
				{ID: "all", Label: "All"},
				{ID: "practiced", Label: "Practiced"},
				{ID: "unstarted", Label: "Unstarted"},
			}, 12); picked != "" {
				a.LibraryStatus = picked
			}
			ui.Select(c.Key("lib-part"), &a.LibraryPart, []string{"All Parts", "P1", "P2", "P3", "Full"}).Width(112)
		})

		viewMode := "cards"
		if a.LibraryCompact {
			viewMode = "compact"
		}
		if picked := viewSegmentedTabs(c, "lib-view", viewMode, []segmentedTab{
			{ID: "cards", Label: "Cards"},
			{ID: "compact", Label: "Compact"},
		}, 12); picked != "" {
			a.LibraryCompact = picked == "compact"
		}
	})

	q := strings.ToLower(strings.TrimSpace(a.SearchQuery))
	var filtered []pack.InstalledPack
	for _, p := range a.Installed {
		if q != "" && !strings.Contains(strings.ToLower(p.Manifest.Title+" "+p.Manifest.Book+" "+strings.Join(p.Manifest.Tags, " ")), q) {
			continue
		}
		_, hasAttempt := a.State.Attempts[p.Manifest.ID]
		hasHist := a.State.LatestRecord(p.Manifest.ID) != nil
		practiced := hasAttempt || hasHist
		if a.LibraryStatus == "practiced" && !practiced {
			continue
		}
		if a.LibraryStatus == "unstarted" && practiced {
			continue
		}
		if a.LibraryPart != "" && a.LibraryPart != "All Parts" {
			isFull := p.Manifest.Kind != "reading-passage" && p.Manifest.Kind != "reading-only"
			if a.LibraryPart == "Full" {
				if !isFull {
					continue
				}
			} else {
				partVal := p.Manifest.Facets["Part"]
				if partVal == "" {
					for _, tg := range p.Manifest.Tags {
						if tg == "P1" || tg == "P2" || tg == "P3" {
							partVal = tg
							break
						}
					}
				}
				if partVal != a.LibraryPart {
					continue
				}
			}
		}
		filtered = append(filtered, p)
	}

	ui.Scroll(c.Key("lib-scroll")).FillWidth().Grow(1).Children(func() {
		gap := float32(14)
		if a.LibraryCompact {
			gap = 6
		}
		ui.Column(c).FillWidth().Gap(gap).Padding(2, 14, 24, 4).Children(func() {
			for _, p := range filtered {
				if a.LibraryCompact {
					a.viewInstalledCompactRow(c, p)
				} else {
					a.viewInstalledCard(c, p)
				}
			}
			if len(filtered) == 0 {
				ui.Text(c, "No packs match the current filter.").FontSize(13).TextColor(t.TextMuted).Padding(16, 4)
			}
		})
	})
}

func (a *App) viewInstalledCompactRow(c *ui.Context, p pack.InstalledPack) {
	t := c.Theme()
	wp := workspacePalette(c)
	isReadingOnly := p.Manifest.Kind == "reading-passage" || p.Manifest.Kind == "reading-only"
	rec := a.State.LatestRecord(p.Manifest.ID)

	ui.Row(c.Key("crow-"+p.Manifest.ID)).FillWidth().Padding(10, 14).Radius(9).
		Background(t.Surface).Border(1, t.Border).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, p.Manifest.Title).FontSize(13.5).Bold().TextColor(t.Text)
			if rec != nil && rec.Total > 0 {
				pct := int(math.Round(float64(rec.RawScore) * 100 / float64(rec.Total)))
				ui.Box(c).Padding(1, 7).Radius(999).Background(wp.GreenBg).Shrink(0).Children(func() {
					ui.Textf(c, "%d/%d · %d%%", rec.RawScore, rec.Total, pct).FontSize(10.5).Bold().TextColor(wp.GreenFg)
				})
			}
			if !p.InstalledAt.IsZero() {
				ui.Text(c, p.InstalledAt.Format("01-02 15:04")).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
			if isReadingOnly {
				if ui.PrimaryButton(c.Key("cr-open-"+p.Manifest.ID), "Start").Clicked() {
					a.OpenTest(p.Manifest.ID, "reading", "single")
				}
				if ui.Button(c.Key("cr-rev-"+p.Manifest.ID), "Review").Clicked() {
					a.OpenResults(p.Manifest.ID, "reading")
				}
			} else {
				if ui.PrimaryButton(c.Key("cr-full-"+p.Manifest.ID), "Mock").Clicked() {
					a.OpenTest(p.Manifest.ID, "listening", "full")
				}
				if ui.Button(c.Key("cr-rev-"+p.Manifest.ID), "Review").Clicked() {
					a.OpenResults(p.Manifest.ID, "listening")
				}
			}
		})
	})
}

func (a *App) viewInstalledCard(c *ui.Context, p pack.InstalledPack) {
	t := c.Theme()
	wp := workspacePalette(c)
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
				ui.Box(c).Padding(2, 8).Radius(999).Background(wp.BlueBg).Children(func() {
					ui.Text(c, kind).FontSize(11).Bold().TextColor(wp.BlueFg)
				})
				ui.Box(c).Padding(2, 8).Radius(999).Background(wp.ChipBg).Children(func() {
					ui.Text(c, formatBytes(p.SizeOnDisk)).FontSize(11).TextColor(wp.ChipFg)
				})
				if rec := a.State.LatestRecord(p.Manifest.ID); rec != nil && rec.Total > 0 {
					pct := int(math.Round(float64(rec.RawScore) * 100 / float64(rec.Total)))
					ui.Box(c).Padding(2, 8).Radius(999).Background(wp.GreenBg).Shrink(0).Children(func() {
						ui.Textf(c, "Last %d/%d · %d%%", rec.RawScore, rec.Total, pct).FontSize(11).Bold().TextColor(wp.GreenFg)
					})
				}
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
					ui.Box(c.Key(fmt.Sprintf("tag-%s-%d", p.Manifest.ID, ti))).Padding(3, 9).Radius(6).Background(wp.SubtleBg).Border(1, wp.SubtleBdr).Children(func() {
						ui.Text(c, tag).FontSize(11.5).TextColor(wp.ChipFg)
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
			ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(wp.SubtleBg).Border(1, wp.SubtleBdr).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Textf(c, "Last saved %s", att.UpdatedAt.Format("01-02 15:04")).FontSize(12).TextColor(t.TextMuted)
				if isReadingOnly {
					ui.Textf(c, "Reading %d/%d answered", rAnswered, rTotal).FontSize(12).Bold().TextColor(wp.GreenFg)
				} else {
					ui.Textf(c, "Listening %d/%d", lAnswered, lTotal).FontSize(12).Bold().TextColor(wp.BlueFg)
					ui.Textf(c, "Reading %d/%d", rAnswered, rTotal).FontSize(12).Bold().TextColor(wp.GreenFg)
					ui.Textf(c, "Writing %d words", scoring.CountWords(att.WritingTask1)+scoring.CountWords(att.WritingTask2)).FontSize(12).Bold().TextColor(wp.AmberFg)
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
