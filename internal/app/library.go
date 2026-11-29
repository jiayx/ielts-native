package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/ielts-native/internal/pack"
	"github.com/jiayx/ielts-native/internal/scoring"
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
						ui.Text(c, "IELTS").FontSize(22).Bold().TextColor(ui.Hex("#e31837"))
					})

					// Navigation section
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, "WORKSPACE").FontSize(10.5).Bold().TextColor(ui.Hex("#94a3b8")).Padding(0, 8, 4, 8)
						a.viewSidebarNavItem(c, "nav-library", string(HomeTabLibrary), "Library", fmt.Sprintf("%d", len(a.Installed)))
						a.viewSidebarNavItem(c, "nav-store", string(HomeTabStore), "Pack Store", "")
					})

					ui.Spacer(c)

					// Bottom profile & quick import card
					ui.Column(c).FillWidth().Padding(12).Radius(10).Background(ui.Hex("#ffffff")).
						Border(1, ui.Hex("#e2e6ee")).Gap(8).Children(func() {
						ui.Text(c, "Candidate ID").FontSize(11).Bold().TextColor(t.TextMuted)
						if ui.TextInput(c.Key("cand-id"), &a.State.CandidateID).Placeholder("IELTS-001024").FillWidth().Changed() {
							_ = a.State.Save()
						}
						if ui.Button(c.Key("import-zip"), "Import .zip Pack...").FillWidth().Clicked() {
							a.OpenImportDialog()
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
		ui.Column(c).FillWidth().Gap(14).Padding(2, 4, 24, 4).Children(func() {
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
			ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Textf(c, "Last saved %s", att.UpdatedAt.Format("01-02 15:04")).FontSize(12).TextColor(t.TextMuted)
				if isReadingOnly {
					ui.Textf(c, "Reading %d answered", len(att.ReadingAnswers)).FontSize(12).Bold().TextColor(ui.Hex("#047857"))
				} else {
					ui.Textf(c, "Listening %d/40", len(att.ListeningAnswers)).FontSize(12).Bold().TextColor(ui.Hex("#1d4ed8"))
					ui.Textf(c, "Reading %d/40", len(att.ReadingAnswers)).FontSize(12).Bold().TextColor(ui.Hex("#047857"))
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

func (a *App) viewStore(c *ui.Context) {
	t := c.Theme()

	ui.Column(c).FillWidth().Gap(3).Children(func() {
		ui.Text(c, "Pack Store").FontSize(24).Bold().TextColor(t.Text)
		ui.Text(c, "Subscribe to any catalog.json URL or local file path to browse and download self-contained .zip test packs.").FontSize(13).TextColor(t.TextMuted).FillWidth()
	})

	// Subscription Card
	ui.Column(c).FillWidth().Padding(14, 16).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("cat-url-input"), &a.CatalogURLInput).Placeholder("https://example.com/packs/catalog.json or /path/to/catalog.json").Grow(1)
			if ui.PrimaryButton(c.Key("cat-add"), "Add Source").Clicked() {
				a.AddCatalogURL(a.CatalogURLInput)
			}
			if ui.Button(c.Key("cat-refresh"), "Refresh").Disabled(a.CatalogLoading || len(a.State.CatalogURLs) == 0).Clicked() {
				a.RefreshCatalogs()
			}
		})

		if len(a.State.CatalogURLs) > 0 {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, u := range a.State.CatalogURLs {
					errMsg := a.CatalogErrors[u]
					dotColor := ui.Hex("#16a34a")
					if errMsg != "" {
						dotColor = ui.Hex("#dc2626")
					}
					ui.Row(c.Key("src-"+u)).FillWidth().Padding(7, 12).Radius(8).Background(ui.Hex("#f8fafc")).Border(1, ui.Hex("#e2e8f0")).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Box(c).Width(8).Height(8).Radius(999).Background(dotColor).Shrink(0)
							ui.Column(c).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, u).FontSize(12.5).Bold().TextColor(t.Text).FillWidth()
								if errMsg != "" {
									ui.Text(c, "Error: "+errMsg).FontSize(11).TextColor(ui.Hex("#dc2626")).FillWidth()
								}
							})
						})
						if ui.Button(c.Key("rm-src-"+u), "Remove").Clicked() {
							a.RemoveCatalogURL(u)
						}
					})
				}
			})
		}
	})

	ui.Scroll(c.Key("store-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Padding(2, 4, 24, 4).Children(func() {
			totalShown := 0
			for _, u := range a.State.CatalogURLs {
				cat := a.Catalogs[u]
				if cat == nil {
					continue
				}
				srcName := cat.SourceName
				if srcName == "" {
					srcName = u
				}
				ui.Textf(c, "%s · %d pack(s)", srcName, len(cat.Packs)).FontSize(13).Bold().TextColor(t.TextMuted).Padding(6, 0, 2, 0)
				for _, entry := range cat.Packs {
					totalShown++
					a.viewStoreEntry(c, entry)
				}
			}
			if totalShown == 0 {
				ui.Column(c).FillWidth().Padding(40).Center().Background(t.Surface).Radius(12).Border(1, t.Border).Gap(6).Children(func() {
					ui.Text(c, "No Catalog Packs Loaded").FontSize(16).Bold().TextColor(t.Text)
					ui.Text(c, "Paste a catalog.json URL or local path above and click Add Source.").FontSize(13).TextColor(t.TextMuted)
				})
			}
		})
	})
}

func (a *App) viewStoreEntry(c *ui.Context, entry pack.CatalogEntry) {
	t := c.Theme()
	installed := a.IsInstalled(entry.ID)

	a.dlMu.Lock()
	dp := a.Downloads[entry.ID]
	var active bool
	var done, total int64
	var dlErr string
	if dp != nil {
		active = dp.Active
		done = dp.Downloaded
		total = dp.Total
		dlErr = dp.Err
	}
	a.dlMu.Unlock()

	ui.Row(c.Key("store-"+entry.ID)).FillWidth().Padding(16, 20).Radius(12).Background(t.Surface).
		Border(1, t.Border).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, entry.Title).FontSize(15).Bold().TextColor(t.Text)
				kind := entry.Kind
				if kind == "" {
					kind = "Academic"
				}
				ui.Box(c).Padding(2, 8).Radius(999).Background(ui.Hex("#eff6ff")).Children(func() {
					ui.Text(c, kind).FontSize(11).Bold().TextColor(ui.Hex("#2563eb"))
				})
				ui.Box(c).Padding(2, 8).Radius(999).Background(ui.Hex("#f1f5f9")).Children(func() {
					ui.Text(c, formatBytes(entry.SizeBytes)).FontSize(11).TextColor(ui.Hex("#475569"))
				})
				if installed {
					ui.Box(c).Padding(2, 8).Radius(999).Background(ui.Hex("#ecfdf5")).Children(func() {
						ui.Text(c, "Installed").FontSize(11).Bold().TextColor(ui.Hex("#047857"))
					})
				}
			})
			if len(entry.Tags) > 0 {
				ui.Text(c, strings.Join(entry.Tags, " · ")).FontSize(12).TextColor(t.TextMuted).FillWidth()
			}
			if active {
				pct := 0.0
				if total > 0 {
					pct = float64(done) / float64(total)
				}
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Progress(c, pct).Width(200)
					ui.Textf(c, "%s / %s", formatBytes(done), formatBytes(total)).FontSize(11.5).TextColor(t.TextMuted)
				})
			} else if dlErr != "" {
				ui.Text(c, "Download failed: "+dlErr).FontSize(11.5).TextColor(ui.Hex("#dc2626")).FillWidth()
			}
		})

		ui.Row(c).Gap(8).Shrink(0).Children(func() {
			if installed {
				if ui.PrimaryButton(c.Key("open-"+entry.ID), "Open").Clicked() {
					if entry.Kind == "reading-passage" || entry.Kind == "reading-only" {
						a.OpenTest(entry.ID, "reading", "single")
					} else {
						a.OpenTest(entry.ID, "listening", "full")
					}
				}
				if ui.Button(c.Key("redl-"+entry.ID), "Re-download").Disabled(active).Clicked() {
					a.StartDownload(entry)
				}
			} else {
				if ui.PrimaryButton(c.Key("dl-"+entry.ID), "Download").Disabled(active).Clicked() {
					a.StartDownload(entry)
				}
			}
		})
	})
}
