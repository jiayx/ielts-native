package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	svgPlayIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 16 16"><path d="M4.5 2.8l9 5.2-9 5.2V2.8z" fill="currentColor"/></svg>`))
	svgPauseIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 16 16"><rect x="3.5" y="2.8" width="3.2" height="10.4" rx="0.8" fill="currentColor"/><rect x="9.3" y="2.8" width="3.2" height="10.4" rx="0.8" fill="currentColor"/></svg>`))
	svgArrowLeft  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M10.5 3.2L5.7 8l4.8 4.8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	svgArrowRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M5.5 3.2L10.3 8l-4.8 4.8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
)

type segmentedTab struct {
	ID    string
	Label string
}

// viewSegmentedTabs renders a modern pill-in-track tab switcher. Returns the newly clicked tab ID (or "").
func viewSegmentedTabs(c *ui.Context, keyPrefix, activeID string, tabs []segmentedTab, fontSize float32) string {
	t := c.Theme()
	wp := workspacePalette(c)
	var picked string
	ui.Row(c).Padding(3).Radius(9).Background(wp.ChipBg).Gap(2).Children(func() {
		for _, tab := range tabs {
			active := tab.ID == activeID
			bg := ui.RGBA(0, 0, 0, 0)
			fg := wp.ChipFg
			if active {
				bg = t.Surface
				fg = t.Text
			}
			el := ui.Box(c.Key(keyPrefix+"-"+tab.ID)).Padding(5, 13).Radius(6).Background(bg).Cursor(ui.CursorPointer)
			if active {
				el.Border(1, t.Border)
			} else if el.Hovered() {
				el.Background(t.SurfaceHover)
			}
			el.Children(func() {
				txt := ui.Text(c, tab.Label).FontSize(fontSize).TextColor(fg)
				if active {
					txt.Bold()
				}
			})
			if el.Clicked() {
				picked = tab.ID
			}
		}
	})
	return picked
}

// viewPlayPauseButton renders a fixed-width icon play/pause button so toggling never shifts neighbor layout.
func (a *App) viewPlayPauseButton(c *ui.Context, key string, bg, hoverBg ui.Color) {
	showPause := a.Audio.Playing() || (a.Scrubbing && a.ScrubWasPlaying)
	btn := ui.ButtonBase(c.Key(key)).Width(36).Height(30).Radius(6).Background(bg).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(hoverBg)
	}
	btn.Children(func() {
		if showPause {
			ui.Icon(c, svgPauseIcon).Size(14, 14).TextColor(ui.Hex("#ffffff"))
		} else {
			ui.Icon(c, svgPlayIcon).Size(14, 14).TextColor(ui.Hex("#ffffff"))
		}
	})
	if btn.Clicked() {
		a.Audio.Toggle()
	}
}

// viewAudioScrubSlider renders a glitch-free audio timeline slider (pauses while dragging, seeks once on release).
// If width > 0 it uses a fixed width; otherwise it grows to fill remaining row space.
func (a *App) viewAudioScrubSlider(c *ui.Context, key string, width float32, timeFg, durFg ui.Color, boldTime bool) {
	pos := a.Audio.Position()
	dur := a.Audio.Duration()
	durSec := dur.Seconds()
	if durSec < 1 {
		durSec = 1
	}
	displaySec := pos.Seconds()
	if a.Scrubbing {
		displaySec = a.ScrubPos
	}

	tEl := ui.Text(c, formatDuration(time.Duration(displaySec*float64(time.Second)))).FontSize(12).TextColor(timeFg)
	if boldTime {
		tEl.Bold()
	}

	slVal := displaySec
	sl := ui.Slider(c.Key(key), &slVal, 0, durSec)
	if width > 0 {
		sl.Width(width)
	} else {
		sl.Grow(1)
	}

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

	ui.Text(c, formatDuration(dur)).FontSize(12).TextColor(durFg)
}

// viewSpeedButton cycles playback speed cleanly across 0.85x -> 1x -> 1.15x -> 1.25x with fixed width.
func (a *App) viewSpeedButton(c *ui.Context, key string) {
	spd := fmt.Sprintf("%.2gx", a.Audio.Speed())
	if ui.Button(c.Key(key), spd).Width(48).Clicked() {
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
}

// viewKeywordsToggle renders the shared Review answer-keyword highlight pill toggle.
func (a *App) viewKeywordsToggle(c *ui.Context, key string) {
	wp := workspacePalette(c)
	kwBg := wp.ChipBg
	kwFg := wp.ChipFg
	kwBdr := wp.SubtleBdr
	lbl := "Keywords: Off"
	if a.HighlightKeywords {
		kwBg = wp.AmberBg
		kwFg = wp.AmberFg
		kwBdr = wp.AmberBdr
		lbl = "Keywords: On"
	}
	btn := ui.Box(c.Key(key)).Padding(4, 10).Radius(999).Background(kwBg).Border(1, kwBdr).Cursor(ui.CursorPointer)
	btn.Children(func() {
		ui.Text(c, lbl).FontSize(11).Bold().TextColor(kwFg)
	})
	if btn.Clicked() {
		a.HighlightKeywords = !a.HighlightKeywords
	}
}

// viewToastOverlay renders a native floating bottom-right toast notification that auto-dismisses
// without shifting any page layout.
func (a *App) viewToastOverlay(c *ui.Context) {
	if a.ToastMsg == "" {
		return
	}
	now := c.Now()
	if !a.ToastUntil.IsZero() {
		rem := a.ToastUntil.Sub(now)
		if rem <= 0 {
			a.ToastMsg = ""
			return
		}
		c.After(rem)
	}

	winW, winH := c.Size()
	const toastW float32 = 340
	const toastH float32 = 44
	x := winW - toastW - 22
	if x < 16 {
		x = 16
	}
	y := winH - toastH - 22
	if y < 64 {
		y = 64
	}

	dotColor := ui.Hex("#16a34a")
	if a.ToastIsErr {
		dotColor = ui.Hex("#dc2626")
	}

	wp := workspacePalette(c)
	toastBg := ui.Hex("#0f172a")
	toastBdr := ui.Hex("#1e293b")
	toastHover := ui.Hex("#1e293b")
	if wp.IsDark {
		toastBg = ui.Hex("#1e293b")
		toastBdr = ui.Hex("#475569")
		toastHover = ui.Hex("#334155")
	}

	ui.Overlay(c, func() {
		ui.Row(c.Key("app-toast")).Absolute().Left(x).Top(y).Width(toastW).
			Padding(10, 14).Radius(10).Background(toastBg).
			Border(1, toastBdr).Shadow(0, 8, 24, 0, ui.RGBA(15, 23, 42, 0.28)).
			AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Width(8).Height(8).Radius(999).Background(dotColor).Shrink(0)
			ui.Text(c, a.ToastMsg).FontSize(12.5).TextColor(ui.Hex("#f8fafc")).Grow(1).MinWidth(0)
			closeBtn := ui.ButtonBase(c.Key("toast-close")).Padding(2, 6).Radius(4).Cursor(ui.CursorPointer).Shrink(0)
			if closeBtn.Hovered() {
				closeBtn.Background(toastHover)
			}
			closeBtn.Children(func() {
				ui.Text(c, "×").FontSize(13).TextColor(ui.Hex("#94a3b8"))
			})
			if closeBtn.Clicked() {
				a.ToastMsg = ""
			}
		})
	})
}
