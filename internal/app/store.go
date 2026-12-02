package app

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
)

var (
	yearMonthRe = regexp.MustCompile(`^\d{4}-\d{2}$`)
	partTagRe   = regexp.MustCompile(`(?i)^P[1-4]$`)
)

// entryFacets returns the generic filterable key-value facets of a catalog entry.
// It reads entry.Facets directly and falls back to deriving Part / Month / Frequency from Tags
// so existing catalogs without an explicit facets map still work seamlessly.
func entryFacets(e pack.CatalogEntry) map[string]string {
	out := make(map[string]string, len(e.Facets)+3)
	for k, v := range e.Facets {
		if ks, vs := strings.TrimSpace(k), strings.TrimSpace(v); ks != "" && vs != "" {
			out[ks] = vs
		}
	}
	for _, raw := range e.Tags {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if _, ok := out["Part"]; !ok && partTagRe.MatchString(t) {
			out["Part"] = strings.ToUpper(t)
			continue
		}
		if _, ok := out["Month"]; !ok && yearMonthRe.MatchString(t) {
			out["Month"] = t
			continue
		}
		if _, ok := out["Frequency"]; !ok {
			switch strings.ToLower(t) {
			case "高频", "high":
				out["Frequency"] = "高频"
			case "中频", "medium":
				out["Frequency"] = "中频"
			case "低频", "low":
				out["Frequency"] = "低频"
			}
		}
	}
	return out
}

type storeListItem struct {
	SourceURL  string
	SourceName string
	Entry      pack.CatalogEntry
}

func (a *App) viewStore(c *ui.Context) {
	t := c.Theme()

	// Collect all packs & per-source counts
	type sourceMeta struct {
		url   string
		name  string
		count int
	}
	var sources []sourceMeta
	var allItems []storeListItem
	for _, u := range a.State.CatalogURLs {
		cat := a.Catalogs[u]
		if cat == nil {
			continue
		}
		name := strings.TrimSpace(cat.SourceName)
		if name == "" {
			name = u
		}
		sources = append(sources, sourceMeta{url: u, name: name, count: len(cat.Packs)})
		for _, entry := range cat.Packs {
			allItems = append(allItems, storeListItem{SourceURL: u, SourceName: name, Entry: entry})
		}
	}

	// Validate active source selection
	if a.StoreSourceURL != "" {
		found := false
		for _, s := range sources {
			if s.url == a.StoreSourceURL {
				found = true
				break
			}
		}
		if !found {
			a.StoreSourceURL = ""
		}
	}

	// Filter by active source first so category & generic facet dropdowns reflect the selected source
	sourceFiltered := make([]storeListItem, 0, len(allItems))
	catSet := map[string]bool{}
	facetVals := map[string]map[string]bool{}
	for _, it := range allItems {
		if a.StoreSourceURL != "" && it.SourceURL != a.StoreSourceURL {
			continue
		}
		sourceFiltered = append(sourceFiltered, it)
		if bk := strings.TrimSpace(it.Entry.Book); bk != "" {
			catSet[bk] = true
		}
		for fk, fv := range entryFacets(it.Entry) {
			if facetVals[fk] == nil {
				facetVals[fk] = map[string]bool{}
			}
			facetVals[fk][fv] = true
		}
	}
	categories := make([]string, 0, len(catSet)+1)
	categories = append(categories, "All Categories")
	var sortedCats []string
	for k := range catSet {
		sortedCats = append(sortedCats, k)
	}
	sort.Strings(sortedCats)
	categories = append(categories, sortedCats...)
	if a.StoreCategory == "" || (a.StoreCategory != "All Categories" && !catSet[a.StoreCategory]) {
		a.StoreCategory = "All Categories"
	}

	// Build sorted generic facet keys & option lists (only expose facets with >= 2 distinct values)
	var facetKeys []string
	facetOpts := map[string][]string{}
	for fk, vset := range facetVals {
		if len(vset) < 2 {
			continue
		}
		facetKeys = append(facetKeys, fk)
		vals := make([]string, 0, len(vset))
		for v := range vset {
			vals = append(vals, v)
		}
		if strings.EqualFold(fk, "Month") {
			// Newest month first
			sort.Sort(sort.Reverse(sort.StringSlice(vals)))
		} else {
			sort.Strings(vals)
		}
		facetOpts[fk] = append([]string{"All " + fk}, vals...)
	}
	sort.Strings(facetKeys)
	if a.StoreFacets == nil {
		a.StoreFacets = map[string]string{}
	}
	for fk, sel := range a.StoreFacets {
		if sel != "" && !facetVals[fk][sel] {
			delete(a.StoreFacets, fk)
		}
	}

	// Apply search, category, generic facets, and install-status filters
	q := strings.ToLower(strings.TrimSpace(a.StoreSearch))
	filtered := make([]storeListItem, 0, len(sourceFiltered))
	for _, it := range sourceFiltered {
		if a.StoreCategory != "All Categories" && strings.TrimSpace(it.Entry.Book) != a.StoreCategory {
			continue
		}
		if len(a.StoreFacets) > 0 {
			ef := entryFacets(it.Entry)
			matched := true
			for fk, want := range a.StoreFacets {
				if want != "" && ef[fk] != want {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}
		installed := a.IsInstalled(it.Entry.ID)
		if a.StoreStatus == "installed" && !installed {
			continue
		}
		if a.StoreStatus == "not-installed" && installed {
			continue
		}
		if q != "" {
			hay := strings.ToLower(it.Entry.Title + " " + it.Entry.Book + " " + it.Entry.ID + " " + strings.Join(it.Entry.Tags, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		filtered = append(filtered, it)
	}

	// Apply sorting
	switch a.StoreSort {
	case "Title A–Z":
		sort.SliceStable(filtered, func(i, j int) bool {
			return strings.ToLower(filtered[i].Entry.Title) < strings.ToLower(filtered[j].Entry.Title)
		})
	case "Title Z–A":
		sort.SliceStable(filtered, func(i, j int) bool {
			return strings.ToLower(filtered[i].Entry.Title) > strings.ToLower(filtered[j].Entry.Title)
		})
	case "Size ↑":
		sort.SliceStable(filtered, func(i, j int) bool {
			return filtered[i].Entry.SizeBytes < filtered[j].Entry.SizeBytes
		})
	case "Size ↓":
		sort.SliceStable(filtered, func(i, j int) bool {
			return filtered[i].Entry.SizeBytes > filtered[j].Entry.SizeBytes
		})
	case "Book / Part":
		sort.SliceStable(filtered, func(i, j int) bool {
			bi, bj := strings.ToLower(filtered[i].Entry.Book), strings.ToLower(filtered[j].Entry.Book)
			if bi != bj {
				return bi < bj
			}
			if filtered[i].Entry.TestNumber != filtered[j].Entry.TestNumber {
				return filtered[i].Entry.TestNumber < filtered[j].Entry.TestNumber
			}
			return strings.ToLower(filtered[i].Entry.Title) < strings.ToLower(filtered[j].Entry.Title)
		})
	}

	// 1. Compact Top Toolbar
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "Pack Store").FontSize(22).Bold().TextColor(t.Text)
			if len(allItems) > 0 {
				ui.Box(c).Padding(2, 9).Radius(999).Background(ui.Hex("#eef2f6")).Children(func() {
					ui.Textf(c, "%d / %d", len(filtered), len(allItems)).FontSize(11.5).Bold().TextColor(ui.Hex("#475569"))
				})
			}
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.TextInput(c.Key("store-search"), &a.StoreSearch).Placeholder("Search title, book, tags...").Width(220)
			srcLbl := fmt.Sprintf("Sources (%d)", len(a.State.CatalogURLs))
			if ui.Button(c.Key("toggle-sources"), srcLbl).Clicked() {
				a.StoreSourcesOpen = !a.StoreSourcesOpen
			}
			refreshLbl := "Refresh"
			if a.CatalogLoading {
				refreshLbl = "Refreshing..."
			}
			if ui.Button(c.Key("cat-refresh"), refreshLbl).Disabled(a.CatalogLoading || len(a.State.CatalogURLs) == 0).Clicked() {
				a.RefreshCatalogs()
			}
		})
	})

	// 2. Filter & Sort Bar (when packs are loaded)
	if len(sources) > 0 {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
				// Source selector when multiple sources exist
				if len(sources) > 1 {
					srcOpts := make([]string, 0, len(sources)+1)
					srcOpts = append(srcOpts, fmt.Sprintf("All Sources (%d)", len(allItems)))
					curSrcLabel := srcOpts[0]
					labelToURL := map[string]string{srcOpts[0]: ""}
					for _, s := range sources {
						lbl := fmt.Sprintf("%s (%d)", s.name, s.count)
						srcOpts = append(srcOpts, lbl)
						labelToURL[lbl] = s.url
						if s.url == a.StoreSourceURL {
							curSrcLabel = lbl
						}
					}
					if ui.Select(c.Key("store-src-sel"), &curSrcLabel, srcOpts).Width(190).Changed() {
						a.StoreSourceURL = labelToURL[curSrcLabel]
						a.StoreCategory = "All Categories"
						a.StoreFacets = map[string]string{}
					}
				}

				// Category / Book dropdown
				if len(categories) > 2 {
					ui.Select(c.Key("store-cat-sel"), &a.StoreCategory, categories).Width(160)
				}

				// Generic data-driven facet dropdowns (e.g. Frequency, Month, or any custom catalog facet)
				for _, fk := range facetKeys {
					opts := facetOpts[fk]
					allLbl := opts[0]
					cur := a.StoreFacets[fk]
					if cur == "" {
						cur = allLbl
					}
					if ui.Select(c.Key("store-facet-"+fk), &cur, opts).Width(130).Changed() {
						if cur == allLbl {
							delete(a.StoreFacets, fk)
						} else {
							a.StoreFacets[fk] = cur
						}
					}
				}

				// Install status segmented filter
				if picked := viewSegmentedTabs(c, "sstat", a.StoreStatus, []segmentedTab{
					{ID: "all", Label: "All"},
					{ID: "not-installed", Label: "Available"},
					{ID: "installed", Label: "Installed"},
				}, 12); picked != "" {
					a.StoreStatus = picked
				}
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				hasFilters := a.StoreSearch != "" || a.StoreCategory != "All Categories" || a.StoreStatus != "all" || a.StoreSourceURL != "" || len(a.StoreFacets) > 0
				if hasFilters {
					if ui.Button(c.Key("store-clear-filters"), "Clear").Clicked() {
						a.StoreSearch = ""
						a.StoreCategory = "All Categories"
						a.StoreStatus = "all"
						a.StoreSourceURL = ""
						a.StoreFacets = map[string]string{}
					}
				}
				ui.Text(c, "Sort:").FontSize(12).TextColor(t.TextMuted)
				ui.Select(c.Key("store-sort-sel"), &a.StoreSort, []string{
					"Default",
					"Title A–Z",
					"Title Z–A",
					"Size ↑",
					"Size ↓",
					"Book / Part",
				}).Width(128)
			})
		})
	}

	// 3. Virtualized Compact Pack List (120fps even with 1,000+ packs!)
	if len(filtered) == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Background(t.Surface).Radius(12).Border(1, t.Border).Padding(40).Gap(10).Children(func() {
			if len(allItems) == 0 {
				ui.Text(c, "No Catalog Packs Loaded").FontSize(16).Bold().TextColor(t.Text)
				ui.Text(c, "Subscribe to a catalog.json URL or local path to browse and download test packs.").FontSize(13).TextColor(t.TextMuted)
				if ui.PrimaryButton(c.Key("empty-add-src"), "+ Add Catalog Source").Clicked() {
					a.StoreSourcesOpen = true
				}
			} else {
				ui.Text(c, "No Matching Packs").FontSize(16).Bold().TextColor(t.Text)
				ui.Text(c, "Try clearing your search query or changing the category/status filter.").FontSize(13).TextColor(t.TextMuted)
			}
		})
	} else {
		a.StoreListState.Key = func(row int) any {
			if row >= 0 && row < len(filtered) {
				return filtered[row].SourceURL + "|" + filtered[row].Entry.ID
			}
			return row
		}

		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Background(t.Surface).Radius(12).Border(1, t.Border).Children(func() {
			ui.List(c.Key("store-vlist"), &a.StoreListState, len(filtered), func(i int) {
				a.viewStoreCompactRow(c, filtered[i], i < len(filtered)-1)
			}).Fill()
		})
	}

	if a.StoreSourcesOpen {
		a.viewSourcesModal(c)
	}
}

func (a *App) viewSourcesModal(c *ui.Context) {
	t := c.Theme()
	if c.Shortcut(0, ui.KeyEscape) {
		a.StoreSourcesOpen = false
		return
	}

	ui.Overlay(c, func() {
		// Soft dimmed backdrop; clicking outside closes modal cleanly
		backdrop := ui.Box(c.Key("src-modal-bg")).Fill().Background(ui.RGBA(15, 23, 42, 0.28)).Center()
		backdrop.Children(func() {
			// Stop click propagation by rendering sheet inside backdrop
			sheet := ui.Column(c.Key("src-modal-sheet")).Width(540).MaxWidthPercent(90).
				Background(ui.Hex("#ffffff")).Radius(14).Border(1, ui.Hex("#e2e8f0")).
				Shadow(0, 16, 40, 0, ui.RGBA(15, 23, 42, 0.16))

			sheet.Children(func() {
				// Header
				ui.Row(c).FillWidth().Padding(16, 20).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#eef1f6")).
					AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "Catalog Sources").FontSize(16).Bold().TextColor(t.Text)
						ui.Text(c, "Subscribe to remote or local catalog.json feeds.").FontSize(12).TextColor(t.TextMuted)
					})
					closeBtn := ui.ButtonBase(c.Key("src-modal-close")).Width(28).Height(28).Radius(6).Cursor(ui.CursorPointer)
					if closeBtn.Hovered() {
						closeBtn.Background(ui.Hex("#f1f5f9"))
					}
					closeBtn.Children(func() {
						ui.Text(c, "×").FontSize(16).TextColor(t.TextMuted)
					})
					if closeBtn.Clicked() {
						a.StoreSourcesOpen = false
					}
				})

				// Source List Body
				if len(a.State.CatalogURLs) == 0 {
					ui.Column(c).FillWidth().Padding(28, 20).Center().Gap(4).Children(func() {
						ui.Text(c, "No sources subscribed yet").FontSize(13.5).Bold().TextColor(t.Text)
						ui.Text(c, "Add a catalog.json URL or local file path below to get started.").FontSize(12).TextColor(t.TextMuted)
					})
				} else {
					ui.Scroll(c.Key("src-modal-list")).FillWidth().MaxHeight(300).Children(func() {
						ui.Column(c).FillWidth().Children(func() {
							for i, u := range a.State.CatalogURLs {
								errMsg := a.CatalogErrors[u]
								dotColor := ui.Hex("#16a34a")
								if errMsg != "" {
									dotColor = ui.Hex("#dc2626")
								}
								title := u
								packCount := 0
								if cat := a.Catalogs[u]; cat != nil {
									if strings.TrimSpace(cat.SourceName) != "" {
										title = cat.SourceName
									}
									packCount = len(cat.Packs)
								}
								itemCol := ui.Column(c.Key("msrc-"+u)).FillWidth().Padding(12, 22, 12, 20).Gap(8)
								if i < len(a.State.CatalogURLs)-1 {
									itemCol.BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#f1f5f9"))
								}
								errExpanded := errMsg != "" && a.ExpandedSourceErrURL == u
								itemCol.Children(func() {
									ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
										ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(10).Children(func() {
											ui.Box(c).Width(7).Height(7).Radius(999).Background(dotColor).Shrink(0)
											ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
												ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
													ui.Text(c, title).FontSize(13.5).Bold().TextColor(t.Text)
													if errMsg == "" {
														ui.Box(c).Padding(1, 7).Radius(999).Background(ui.Hex("#f1f5f9")).Shrink(0).Children(func() {
															ui.Textf(c, "%d packs", packCount).FontSize(10.5).TextColor(ui.Hex("#475569"))
														})
													} else {
														badgeLbl := "! Error ▾"
														if errExpanded {
															badgeLbl = "! Error ▴"
														}
														errBadge := ui.ButtonBase(c.Key("src-err-btn-"+u)).Padding(2, 8).Radius(999).
															Background(ui.Hex("#fef2f2")).Border(1, ui.Hex("#fecaca")).Cursor(ui.CursorPointer).Shrink(0)
														if errBadge.Hovered() {
															errBadge.Background(ui.Hex("#fee2e2"))
														}
														errBadge.Children(func() {
															ui.Text(c, badgeLbl).FontSize(10.5).Bold().TextColor(ui.Hex("#dc2626"))
														})
														if errBadge.Clicked() {
															if errExpanded {
																a.ExpandedSourceErrURL = ""
															} else {
																a.ExpandedSourceErrURL = u
															}
														}
													}
												})
												if title != u {
													ui.Text(c, u).FontSize(11).TextColor(t.TextMuted).FillWidth()
												}
											})
										})

										rmBtn := ui.ButtonBase(c.Key("rm-src-"+u)).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer).Shrink(0)
										rmFg := ui.Hex("#64748b")
										if rmBtn.Hovered() {
											rmBtn.Background(ui.Hex("#fef2f2"))
											rmFg = ui.Hex("#dc2626")
										}
										rmBtn.Children(func() {
											ui.Text(c, "Remove").FontSize(12).TextColor(rmFg)
										})
										if rmBtn.Clicked() {
											if a.ExpandedSourceErrURL == u {
												a.ExpandedSourceErrURL = ""
											}
											a.RemoveCatalogURL(u)
										}
									})

									if errExpanded {
										ui.Box(c.Key("src-err-box-"+u)).FillWidth().Padding(8, 10).Radius(6).
											Background(ui.Hex("#fef2f2")).Border(1, ui.Hex("#fecaca")).Children(func() {
											ui.Text(c, errMsg).FontSize(11.5).TextColor(ui.Hex("#991b1b")).LineHeight(1.45).FillWidth()
										})
									}
								})
							}
						})
					})
				}

				// Footer: Add Source Input
				ui.Row(c).FillWidth().Padding(14, 20).Background(ui.Hex("#f8fafc")).
					BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#eef1f6")).Radius(0, 0, 14, 14).
					AlignItems(ui.Center).Gap(8).Children(func() {
					ui.TextInput(c.Key("cat-url-input"), &a.CatalogURLInput).
						Placeholder("https://.../catalog.json or /path/to/catalog.json").Grow(1)
					if ui.PrimaryButton(c.Key("cat-add"), "Add Source").Clicked() {
						a.AddCatalogURL(a.CatalogURLInput)
					}
				})
			})

			if backdrop.Clicked() && !sheet.Hovered() {
				a.StoreSourcesOpen = false
			}
		})
	})
}

func (a *App) viewStoreCompactRow(c *ui.Context, item storeListItem, withDivider bool) {
	t := c.Theme()
	entry := item.Entry
	inst := a.InstalledByID(entry.ID)
	installed := inst != nil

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

	row := ui.Row(c.Key("srow-"+entry.ID)).FillWidth().Padding(11, 22, 11, 16).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(14)
	if withDivider {
		row.BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#eef1f6"))
	}
	if row.Hovered() {
		row.Background(ui.Hex("#f8fafc"))
	}

	row.Children(func() {
		// Left: Title + single compact metadata line
		dlErrExpanded := dlErr != "" && !active && a.ExpandedDownloadErrID == entry.ID
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, entry.Title).FontSize(14).Bold().TextColor(t.Text)
				if installed {
					ui.Box(c).Padding(1, 7).Radius(999).Background(ui.Hex("#ecfdf5")).Shrink(0).Children(func() {
						ui.Text(c, "Installed").FontSize(10.5).Bold().TextColor(ui.Hex("#047857"))
					})
				}
				if dlErr != "" && !active {
					lbl := "! Failed ▾"
					if dlErrExpanded {
						lbl = "! Failed ▴"
					}
					eb := ui.ButtonBase(c.Key("dl-err-btn-"+entry.ID)).Padding(1, 7).Radius(999).
						Background(ui.Hex("#fef2f2")).Border(1, ui.Hex("#fecaca")).Cursor(ui.CursorPointer).Shrink(0)
					if eb.Hovered() {
						eb.Background(ui.Hex("#fee2e2"))
					}
					eb.Children(func() {
						ui.Text(c, lbl).FontSize(10.5).Bold().TextColor(ui.Hex("#dc2626"))
					})
					if eb.Clicked() {
						if dlErrExpanded {
							a.ExpandedDownloadErrID = ""
						} else {
							a.ExpandedDownloadErrID = entry.ID
						}
					}
				}
			})

			metaParts := make([]string, 0, 7)
			if entry.Book != "" {
				metaParts = append(metaParts, entry.Book)
			}
			if entry.SizeBytes > 0 {
				metaParts = append(metaParts, formatBytes(entry.SizeBytes))
			}
			if installed && !inst.InstalledAt.IsZero() {
				metaParts = append(metaParts, "Downloaded "+inst.InstalledAt.Format("01-02 15:04"))
			}
			for ti, tag := range entry.Tags {
				if ti >= 3 {
					break
				}
				metaParts = append(metaParts, tag)
			}
			ui.Text(c, strings.Join(metaParts, " · ")).FontSize(11.5).TextColor(t.TextMuted).FillWidth()

			if dlErrExpanded {
				ui.Box(c.Key("dl-err-box-"+entry.ID)).FillWidth().Padding(6, 9).Radius(6).
					Background(ui.Hex("#fef2f2")).Border(1, ui.Hex("#fecaca")).Children(func() {
					ui.Text(c, dlErr).FontSize(11).TextColor(ui.Hex("#991b1b")).LineHeight(1.4).FillWidth()
				})
			}
		})

		// Right: Compact progress or action buttons
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			if active {
				pct := 0.0
				if total > 0 {
					pct = float64(done) / float64(total)
				}
				ui.Progress(c, pct).Width(110)
				ui.Textf(c, "%.0f%%", pct*100).FontSize(11).TextColor(t.TextMuted).Width(32)
			} else if installed {
				if ui.PrimaryButton(c.Key("open-"+entry.ID), "Open").Clicked() {
					if entry.Kind == "reading-passage" || entry.Kind == "reading-only" {
						a.OpenTest(entry.ID, "reading", "single")
					} else {
						a.OpenTest(entry.ID, "listening", "full")
					}
				}
				if ui.Button(c.Key("redl-"+entry.ID), "Re-download").Clicked() {
					a.StartDownload(entry)
				}
			} else {
				if ui.Button(c.Key("dl-"+entry.ID), "Download").Clicked() {
					a.StartDownload(entry)
				}
			}
		})
	})
}
