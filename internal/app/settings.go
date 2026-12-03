package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/state"
)

func (a *App) viewSettings(c *ui.Context) {
	t := c.Theme()

	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, "Settings").FontSize(24).Bold().TextColor(t.Text)
			ui.Text(c, "Appearance, local data management, and backup / restore.").FontSize(13).TextColor(t.TextMuted).FillWidth()
		})
	})

	var totalBytes int64
	for _, p := range a.Installed {
		totalBytes += p.SizeOnDisk
	}

	ui.Scroll(c.Key("set-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).Gap(16).Padding(2, 14, 24, 4).Children(func() {
			// 1. Appearance
			ui.Column(c).FillWidth().Padding(18, 20).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(12).Children(func() {
				ui.Text(c, "Appearance").FontSize(15).Bold().TextColor(t.Text)
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "Workspace Theme").FontSize(13.5).Bold().TextColor(t.Text)
						ui.Text(c, "Applies to Overview, Library, Pack Store, Vocabulary, and Review.").FontSize(12).TextColor(t.TextMuted)
					})
					curTheme := string(a.State.Settings.Theme)
					if curTheme == "" {
						curTheme = string(state.ThemeLight)
					}
					if picked := viewSegmentedTabs(c, "set-theme", curTheme, []segmentedTab{
						{ID: string(state.ThemeLight), Label: "Light"},
						{ID: string(state.ThemeDark), Label: "Dark"},
					}, 12.5); picked != "" {
						a.State.Settings.Theme = state.ThemeMode(picked)
						_ = a.State.Save()
					}
				})
			})

			// 2. Data & Backup
			ui.Column(c).FillWidth().Padding(18, 20).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(12).Children(func() {
				ui.Text(c, "Data & Backup").FontSize(15).Bold().TextColor(t.Text)
				ui.Textf(c, "Database: %s (SQLite)", a.State.FilePath()).FontSize(12).TextColor(t.TextMuted).FillWidth()
				ui.Textf(c, "%d packs installed (%s)  ·  %d practice records  ·  %d vocabulary items",
					len(a.Installed), formatBytes(totalBytes), len(a.State.History), len(a.State.Vocab)).
					FontSize(12.5).TextColor(t.Text).FillWidth()

				ui.Row(c).Gap(10).Padding(4, 0, 0, 0).Children(func() {
					if ui.PrimaryButton(c.Key("set-exp"), "Export Backup (.json)").Clicked() {
						a.ExportBackupDialog()
					}
					if ui.Button(c.Key("set-imp"), "Import Backup (.json)").Clicked() {
						a.ImportBackupDialog()
					}
					if ui.Button(c.Key("set-open-dir"), "Open Data Folder").Clicked() {
						a.OpenDataDir()
					}
				})
			})

			// 3. Profile
			ui.Column(c).FillWidth().Padding(18, 20).Radius(12).Background(t.Surface).Border(1, t.Border).Gap(10).Children(func() {
				ui.Text(c, "Candidate Profile").FontSize(15).Bold().TextColor(t.Text)
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, "Candidate ID").FontSize(13).TextColor(t.TextMuted).Width(110)
					if ui.TextInput(c.Key("set-cand-id"), &a.State.CandidateID).Placeholder("IELTS-001024").Width(240).Changed() {
						_ = a.State.Save()
					}
				})
				ui.Text(c, fmt.Sprintf("Subscribed catalog sources: %d (manage in Pack Store → Sources)", len(a.State.CatalogURLs))).
					FontSize(12).TextColor(t.TextMuted)
			})
		})
	})
}
