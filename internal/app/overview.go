package app

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/state"
)

func questionTypeDisplayName(qt string) string {
	switch qt {
	case "mcq":
		return "Multiple Choice"
	case "multi":
		return "Multi-Select"
	case "tfng":
		return "True / False / NG"
	case "ynng":
		return "Yes / No / NG"
	case "fill":
		return "Fill / Completion"
	case "match":
		return "Matching / Headings"
	default:
		return "Other"
	}
}

func (a *App) viewOverview(c *ui.Context) {
	t := c.Theme()
	wp := workspacePalette(c)
	hist := a.State.History

	// Compute aggregate stats (split Listening vs Reading accuracy)
	totalSessions := len(hist)
	totalQ, totalSec := 0, 0
	listenCorrect, listenTotal := 0, 0
	readCorrect, readTotal := 0, 0
	dayCounts := map[string]int{}
	allByType := map[string]state.TypeStat{}
	listenByType := map[string]state.TypeStat{}
	readByType := map[string]state.TypeStat{}

	for _, rec := range hist {
		totalQ += rec.Total
		totalSec += rec.DurationSec
		switch rec.Section {
		case "listening":
			listenCorrect += rec.RawScore
			listenTotal += rec.Total
		case "reading":
			readCorrect += rec.RawScore
			readTotal += rec.Total
		}
		dayKey := rec.CompletedAt.Local().Format("2006-01-02")
		dayCounts[dayKey]++
		for qt, st := range rec.ByType {
			cur := allByType[qt]
			cur.Correct += st.Correct
			cur.Total += st.Total
			allByType[qt] = cur

			if rec.Section == "listening" {
				lc := listenByType[qt]
				lc.Correct += st.Correct
				lc.Total += st.Total
				listenByType[qt] = lc
			} else if rec.Section == "reading" {
				rc := readByType[qt]
				rc.Correct += st.Correct
				rc.Total += st.Total
				readByType[qt] = rc
			}
		}
	}

	// Compute current streak (days)
	streak := 0
	day := time.Now()
	if dayCounts[day.Format("2006-01-02")] == 0 {
		day = day.AddDate(0, 0, -1)
	}
	for dayCounts[day.Format("2006-01-02")] > 0 {
		streak++
		day = day.AddDate(0, 0, -1)
	}

	// Page Header
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, "Learning Overview").FontSize(24).Bold().TextColor(t.Text)
			ui.Text(c, "Practice statistics, weak question-type radar, and recent test history.").FontSize(13).TextColor(t.TextMuted).FillWidth()
		})
	})

	ui.Scroll(c.Key("ov-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Padding(2, 14, 24, 4).Children(func() {
			// 1. 4 Stat Cards (Listening & Reading accuracy split)
			purpleFg := ui.Hex("#7c3aed")
			if wp.IsDark {
				purpleFg = ui.Hex("#c084fc")
			}
			listenAccStr := "—"
			if listenTotal > 0 {
				listenAccStr = fmt.Sprintf("%d%%", int(math.Round(float64(listenCorrect)*100/float64(listenTotal))))
			}
			readAccStr := "—"
			if readTotal > 0 {
				readAccStr = fmt.Sprintf("%d%%", int(math.Round(float64(readCorrect)*100/float64(readTotal))))
			}
			studyMin := totalSec / 60
			studyLbl := fmt.Sprintf("%d min", studyMin)
			if studyMin >= 60 {
				studyLbl = fmt.Sprintf("%.1f hr", float64(studyMin)/60.0)
			}

			ui.Row(c).FillWidth().Gap(12).Children(func() {
				viewStatCard(c, "Listening Accuracy", listenAccStr, fmt.Sprintf("%d / %d correct", listenCorrect, listenTotal), wp.BlueFg)
				viewStatCard(c, "Reading Accuracy", readAccStr, fmt.Sprintf("%d / %d correct", readCorrect, readTotal), wp.GreenFg)
				viewStatCard(c, "Sessions", fmt.Sprintf("%d", totalSessions), fmt.Sprintf("%d d streak · %d Qs", streak, totalQ), wp.AmberFg)
				viewStatCard(c, "Study Time", studyLbl, fmt.Sprintf("%d vocab saved", len(a.State.Vocab)), purpleFg)
			})

			// 2. Heatmap + Weak Question-Type Breakdown side-by-side
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
				// 12-week Heatmap
				ui.Column(c).Grow(1).MinWidth(0).Padding(16, 18).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Practice Activity (Last 12 Weeks)").FontSize(14).Bold().TextColor(t.Text)
						ui.Textf(c, "%d active days", len(dayCounts)).FontSize(11.5).TextColor(t.TextMuted)
					})
					now := time.Now()
					start := now.AddDate(0, 0, -83)
					ui.Row(c).Gap(4).Children(func() {
						for w := 0; w < 12; w++ {
							ui.Column(c).Gap(4).Children(func() {
								for d := 0; d < 7; d++ {
									dt := start.AddDate(0, 0, w*7+d)
									cnt := dayCounts[dt.Format("2006-01-02")]
									cellBg := t.SurfaceHover
									if wp.IsDark {
										if cnt >= 3 {
											cellBg = ui.Hex("#4ade80")
										} else if cnt == 2 {
											cellBg = ui.Hex("#16a34a")
										} else if cnt == 1 {
											cellBg = ui.Hex("#14532d")
										}
									} else {
										if cnt >= 3 {
											cellBg = ui.Hex("#15803d")
										} else if cnt == 2 {
											cellBg = ui.Hex("#22c55e")
										} else if cnt == 1 {
											cellBg = ui.Hex("#86efac")
										}
									}
									ui.Box(c).Width(14).Height(14).Radius(3).Background(cellBg)
								}
							})
						}
					})
				})

				// Weak Question-Type Accuracy Bars (split by All / Listening / Reading)
				ui.Column(c).Grow(1).MinWidth(0).Padding(16, 18).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, "Accuracy by Question Type").FontSize(14).Bold().TextColor(t.Text)
						if a.OverviewTypeFilter == "" {
							a.OverviewTypeFilter = "all"
						}
						if picked := viewSegmentedTabs(c, "ov-tflt", a.OverviewTypeFilter, []segmentedTab{
							{ID: "all", Label: "All"},
							{ID: "listening", Label: "Listening"},
							{ID: "reading", Label: "Reading"},
						}, 11); picked != "" {
							a.OverviewTypeFilter = picked
						}
					})
					typeTotals := allByType
					if a.OverviewTypeFilter == "listening" {
						typeTotals = listenByType
					} else if a.OverviewTypeFilter == "reading" {
						typeTotals = readByType
					}
					if len(typeTotals) == 0 {
						ui.Text(c, "No graded questions for this section yet.").FontSize(12.5).TextColor(t.TextMuted).FillWidth()
					} else {
						type rowStat struct {
							qt   string
							stat state.TypeStat
							pct  float64
						}
						rows := make([]rowStat, 0, len(typeTotals))
						for qt, st := range typeTotals {
							p := 0.0
							if st.Total > 0 {
								p = float64(st.Correct) / float64(st.Total)
							}
							rows = append(rows, rowStat{qt: qt, stat: st, pct: p})
						}
						// Weakest first so you immediately spot what to drill
						sort.Slice(rows, func(i, j int) bool {
							if rows[i].pct != rows[j].pct {
								return rows[i].pct < rows[j].pct
							}
							return rows[i].stat.Total > rows[j].stat.Total
						})
						for _, r := range rows {
							pctInt := int(math.Round(r.pct * 100))
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
									ui.Text(c, questionTypeDisplayName(r.qt)).FontSize(12).Bold().TextColor(t.Text)
									ui.Textf(c, "%d%%  (%d/%d)", pctInt, r.stat.Correct, r.stat.Total).FontSize(11.5).TextColor(t.TextMuted)
								})
								ui.Progress(c, r.pct).FillWidth()
							})
						}
					}
				})
			})

			// 3. Recent Practice History
			ui.Column(c).FillWidth().Padding(16, 18).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(12).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "Practice History").FontSize(15).Bold().TextColor(t.Text)
					if picked := viewSegmentedTabs(c, "ov-flt", a.OverviewFilter, []segmentedTab{
						{ID: "all", Label: "All"},
						{ID: "reading", Label: "Reading"},
						{ID: "listening", Label: "Listening"},
					}, 12); picked != "" {
						a.OverviewFilter = picked
					}
				})

				var deleteID string
				shown := 0
				for _, rec := range hist {
					if a.OverviewFilter != "all" && rec.Section != a.OverviewFilter {
						continue
					}
					shown++
					r := rec
					pct := 0
					if r.Total > 0 {
						pct = int(math.Round(float64(r.RawScore) * 100 / float64(r.Total)))
					}
					ui.Row(c.Key("hrec-"+r.ID)).FillWidth().Padding(10, 12).Radius(8).Background(t.Background).Border(1, t.Border).
						AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, r.Title).FontSize(13.5).Bold().TextColor(t.Text)
								ui.Box(c).Padding(1, 7).Radius(999).Background(wp.BlueBg).Shrink(0).Children(func() {
									ui.Text(c, r.Section).FontSize(10.5).Bold().TextColor(wp.BlueFg)
								})
							})
							ui.Textf(c, "%s  ·  Duration %dm %02ds", r.CompletedAt.Local().Format("2006-01-02 15:04"), r.DurationSec/60, r.DurationSec%60).
								FontSize(11.5).TextColor(t.TextMuted)
						})

						ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(0).Children(func() {
							if r.Total > 0 {
								scoreBg := wp.GreenBg
								scoreFg := wp.GreenFg
								if pct < 60 {
									scoreBg = wp.RedBg
									scoreFg = wp.RedFg
								} else if pct < 80 {
									scoreBg = wp.AmberBg
									scoreFg = wp.AmberFg
								}
								ui.Box(c).Padding(3, 9).Radius(999).Background(scoreBg).Children(func() {
									ui.Textf(c, "%d/%d · %d%%", r.RawScore, r.Total, pct).FontSize(11.5).Bold().TextColor(scoreFg)
								})
							}
							if a.IsInstalled(r.TestID) {
								if ui.Button(c.Key("hrev-"+r.ID), "Review").Clicked() {
									a.OpenResults(r.TestID, r.Section)
								}
							}
							if ui.Button(c.Key("hdel-"+r.ID), "×").Clicked() {
								deleteID = r.ID
							}
						})
					})
				}
				if deleteID != "" {
					next := make([]state.PracticeRecord, 0, len(a.State.History))
					for _, rec := range a.State.History {
						if rec.ID != deleteID {
							next = append(next, rec)
						}
					}
					a.State.History = next
					_ = a.State.Save()
				}
				if shown == 0 {
					ui.Text(c, "No practice records yet. Complete and submit any test to track your progress here.").FontSize(12.5).TextColor(t.TextMuted)
				}
			})
		})
	})
}

func viewStatCard(c *ui.Context, title, value, sub string, accent ui.Color) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(0).Padding(14, 16).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(4).Children(func() {
		ui.Text(c, title).FontSize(12).Bold().TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(24).Bold().TextColor(accent)
		ui.Text(c, sub).FontSize(11.5).TextColor(t.TextMuted)
	})
}
