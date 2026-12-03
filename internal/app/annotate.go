package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/state"
)

var (
	svgNoteIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M3 2.5h10v8.5l-2.5 2.5H3V2.5zm2.5 3.5h5m-5 2.8h3.5" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	svgHighlightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M10.8 2.2l3 3-6.6 6.6-3.4.8.8-3.4 6.2-7zM2 13.8h12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	svgTrashIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M3 4.5h10M6 4.5V3h4v1.5m-5.5 0l.7 8.5h5.6l.7-8.5" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
)

type PendingSelection struct {
	ContainerID   string
	Start         int
	End           int
	Text          string
	Context       string
	AnchorX       float32
	AnchorTopY    float32
	AnchorBottomY float32
	LastBoundsY   float32
}

func extractSentenceContext(runes []rune, s, e int) string {
	n := len(runes)
	if n == 0 || s < 0 || e > n || s >= e {
		return ""
	}
	left := s
	for left > 0 && runes[left-1] != '.' && runes[left-1] != '!' && runes[left-1] != '?' && runes[left-1] != '\n' {
		left--
	}
	right := e
	for right < n && runes[right] != '.' && runes[right] != '!' && runes[right] != '?' && runes[right] != '\n' {
		right++
	}
	if right < n && (runes[right] == '.' || runes[right] == '!' || runes[right] == '?') {
		right++
	}
	return strings.TrimSpace(string(runes[left:right]))
}

type SelectionTracker struct {
	ContainerID   string
	Start         int
	End           int
	ChangedAt     time.Time
	AnchorX       float32
	AnchorTopY    float32
	AnchorBottomY float32
	LastBoundsY   float32
}

type HighlightMenu struct {
	ContainerID   string
	AnnotationID  string
	AnchorX       float32
	AnchorTopY    float32
	AnchorBottomY float32
	LastBoundsY   float32
}

// AnnotationUI encapsulates all transient text-selection & highlight-popover state in one place.
type AnnotationUI struct {
	Pending          *PendingSelection
	Dismissed        *PendingSelection
	Track            *SelectionTracker
	ClearContainer   string
	HighlightMenu    *HighlightMenu
	LiveSelContainer string
	LiveSelStart     int
	LiveSelEnd       int
}

func (u *AnnotationUI) Reset() {
	u.Pending = nil
	u.Dismissed = nil
	u.Track = nil
	u.ClearContainer = ""
	u.HighlightMenu = nil
	u.LiveSelContainer = ""
	u.LiveSelStart = 0
	u.LiveSelEnd = 0
}

func (u *AnnotationUI) DismissSelection() {
	if u.Pending != nil {
		cp := *u.Pending
		u.Dismissed = &cp
		u.ClearContainer = u.Pending.ContainerID
	}
	u.Pending = nil
	u.Track = nil
	u.LiveSelContainer = ""
	u.LiveSelStart = 0
	u.LiveSelEnd = 0
}

// clampPopover positions a floating bubble cleanly above [topY, bottomY] (or below if near the top bar).
func clampPopover(c *ui.Context, anchorX, topY, bottomY, popW, popH float32) (x, y float32) {
	winW, winH := c.Size()
	x = anchorX - popW/2
	if x < 12 {
		x = 12
	}
	if winW > popW+24 && x > winW-popW-12 {
		x = winW - popW - 12
	}
	y = topY - popH - 10
	if y < 64 {
		y = bottomY + 10
	}
	if winH > popH+70 && y > winH-popH-64 {
		y = winH - popH - 64
	}
	return x, y
}

func (a *App) viewAnnotationPopovers(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	if a.ActiveSection == "writing" {
		return
	}
	if a.AnnUI.Pending != nil {
		a.viewSelectionPopover(c, pal, att)
	} else if a.AnnUI.HighlightMenu != nil {
		a.viewHighlightDeletePopover(c, pal, att)
	}
}

func (a *App) viewHighlightDeletePopover(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	hm := a.AnnUI.HighlightMenu
	if hm == nil {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.AnnUI.HighlightMenu = nil
		return
	}

	x, y := clampPopover(c, hm.AnchorX, hm.AnchorTopY, hm.AnchorBottomY, 128, 54)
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
				a.AnnUI.HighlightMenu = nil
			}
		})
	})
}

func (a *App) viewSelectionPopover(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	sel := a.AnnUI.Pending
	if sel == nil {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.AnnUI.DismissSelection()
		return
	}

	x, y := clampPopover(c, sel.AnchorX, sel.AnchorTopY, sel.AnchorBottomY, 224, 56)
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

	ui.Overlay(c, func() {
		ui.Row(c.Key("sel-popover")).Absolute().Left(x).Top(y).
			Radius(6).Background(pal.Surface).
			Border(1, bdrColor).Shadow(0, 4, 16, 0, ui.RGBA(15, 23, 42, 0.14)).
			AlignItems(ui.Stretch).Children(func() {
			// + Vocab button (leftmost)
			vocBtn := ui.ButtonBase(c.Key("pop-voc")).MinWidth(68).Padding(8, 12).Radius(5, 0, 0, 5).Cursor(ui.CursorPointer)
			vocFg := pal.Text
			if vocBtn.Hovered() {
				vocBtn.Background(hoverBg)
				vocFg = hoverFg
			}
			vocBtn.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Text(c, "+").FontSize(17).Bold().TextColor(vocFg)
					ui.Text(c, "Vocab").FontSize(12).TextColor(vocFg)
				})
			})
			if vocBtn.Clicked() {
				a.AddVocabWord(sel.Text, sel.Context)
				a.AnnUI.DismissSelection()
			}

			ui.Box(c).Width(1).Background(divColor)

			// Note button
			noteBtn := ui.ButtonBase(c.Key("pop-note")).MinWidth(70).Padding(8, 14).Cursor(ui.CursorPointer)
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
				a.AnnUI.DismissSelection()
				a.NotesOpen = true
				a.FocusedNoteID = id
			}

			ui.Box(c).Width(1).Background(divColor)

			// Highlight button
			hlBtn := ui.ButtonBase(c.Key("pop-hl")).MinWidth(74).Padding(8, 12).Radius(0, 5, 5, 0).Cursor(ui.CursorPointer)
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
				a.AnnUI.DismissSelection()
			}
		})
	})
}

func (a *App) viewAnnotatableText(c *ui.Context, pal ExamPalette, fs float32, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, pal.Text, false, "grow", containerID, text, att, nil)
}

func (a *App) viewAnnotatableBlock(c *ui.Context, pal ExamPalette, fs float32, fg ui.Color, bold bool, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, fg, bold, "block", containerID, text, att, nil)
}

func (a *App) viewAnnotatableInline(c *ui.Context, pal ExamPalette, fs float32, bold bool, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, pal.Text, bold, "inline", containerID, text, att, nil)
}

func (a *App) viewAnnotatableTextStyled(c *ui.Context, pal ExamPalette, fs float32, fg ui.Color, bold bool, containerID, text string, att *state.Attempt) {
	a.viewAnnotatableCore(c, pal, fs, fg, bold, "grow", containerID, text, att, nil)
}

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

func (a *App) viewAnnotatableCore(c *ui.Context, pal ExamPalette, fs float32, fg ui.Color, bold bool, layoutMode, containerID, text string, att *state.Attempt, onPlainClick func()) {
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

	hasLiveSel := a.AnnUI.LiveSelContainer == containerID && a.AnnUI.LiveSelEnd > a.AnnUI.LiveSelStart
	liveS := max(0, min(a.AnnUI.LiveSelStart, nRunes))
	liveE := max(liveS, min(a.AnnUI.LiveSelEnd, nRunes))
	if liveE <= liveS {
		hasLiveSel = false
	}
	selBg := ui.RGBA(59, 130, 246, 0.28)
	if a.State.Settings.Contrast != state.ContrastStandard {
		selBg = ui.RGBA(96, 165, 250, 0.42)
	}

	var spans []ui.Span
	if len(local) == 0 && !hasLiveSel {
		spans = []ui.Span{{Text: text, Size: fs, Color: fg, Weight: weight}}
	} else {
		ptSet := map[int]struct{}{0: {}, nRunes: {}}
		for _, ann := range local {
			s := max(0, min(ann.StartOffset, nRunes))
			e := max(s, min(ann.EndOffset, nRunes))
			ptSet[s] = struct{}{}
			ptSet[e] = struct{}{}
		}
		if hasLiveSel {
			ptSet[liveS] = struct{}{}
			ptSet[liveE] = struct{}{}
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
			inSel := hasLiveSel && s >= liveS && e <= liveE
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
			if inSel {
				sp.Background = selBg
				sp.Radius = 2
				sp.PaddingY = 0.5
			} else if count > 1 {
				sp.Background = pal.OverlapBg
				sp.Color = pal.OverlapFg
				sp.Radius = 2
				sp.PaddingY = 0.5
			} else if count == 1 && hasNote {
				sp.Background = pal.NoteBg
				sp.Color = pal.NoteFg
				sp.Radius = 2
				sp.PaddingY = 0.5
			} else if count == 1 {
				sp.Background = pal.HighlightBg
				sp.Color = pal.HighlightFg
				sp.Radius = 2
				sp.PaddingY = 0.5
			}
			spans = append(spans, sp)
		}
	}

	el := ui.RichText(c.Key("rt-"+containerID), spans...).FontSize(fs).LineHeight(1.8).Selectable().SelectionColor(ui.RGBA(0, 0, 0, 0))
	switch layoutMode {
	case "grow":
		el.Grow(1).MinWidth(0)
	case "block":
		el.FillWidth().Shrink(0)
	}
	if a.AnnUI.ClearContainer == containerID {
		el.SetTextSelection(0, 0)
		a.AnnUI.ClearContainer = ""
	}

	curBounds := el.Bounds()
	// Dismiss popovers immediately on scroll & clear selection so no zombie selection lingers
	if a.AnnUI.Pending != nil && a.AnnUI.Pending.ContainerID == containerID && curBounds.H > 0 {
		if dy := curBounds.Y - a.AnnUI.Pending.LastBoundsY; dy > 1 || dy < -1 {
			el.SetTextSelection(0, 0)
			a.AnnUI.DismissSelection()
		}
	}
	if a.AnnUI.HighlightMenu != nil && a.AnnUI.HighlightMenu.ContainerID == containerID && curBounds.H > 0 {
		if dy := curBounds.Y - a.AnnUI.HighlightMenu.LastBoundsY; dy > 1 || dy < -1 {
			a.AnnUI.HighlightMenu = nil
		}
	}

	s, e := el.TextSelection()
	if s > e {
		s, e = e, s
	}
	if e > s && e <= nRunes {
		if a.AnnUI.LiveSelContainer != containerID || a.AnnUI.LiveSelStart != s || a.AnnUI.LiveSelEnd != e {
			a.AnnUI.LiveSelContainer = containerID
			a.AnnUI.LiveSelStart = s
			a.AnnUI.LiveSelEnd = e
			c.AnimationFrame()
		}
	} else if a.AnnUI.LiveSelContainer == containerID {
		a.AnnUI.LiveSelContainer = ""
		a.AnnUI.LiveSelStart = 0
		a.AnnUI.LiveSelEnd = 0
		c.AnimationFrame()
	}
	_, pressing := el.PressedButton()
	_, _, dragEnded := el.DragEnded()
	dblClicked := el.DoubleClicked()

	if e > s && e <= nRunes {
		selText := strings.TrimSpace(string(runes[s:e]))
		isDismissed := a.AnnUI.Dismissed != nil &&
			a.AnnUI.Dismissed.ContainerID == containerID &&
			a.AnnUI.Dismissed.Start == s &&
			a.AnnUI.Dismissed.End == e
		alreadyShown := a.AnnUI.Pending != nil &&
			a.AnnUI.Pending.ContainerID == containerID &&
			a.AnnUI.Pending.Start == s &&
			a.AnnUI.Pending.End == e

		if selText != "" && !isDismissed && !alreadyShown {
			now := c.Now()
			if dragEnded || dblClicked {
				if a.AnnUI.Pending != nil && a.AnnUI.Pending.ContainerID != containerID {
					a.AnnUI.ClearContainer = a.AnnUI.Pending.ContainerID
				}
				ax, topY, botY := selectionBounds(c, spans, runes, s, e, fs, weight, curBounds)
				a.AnnUI.Pending = &PendingSelection{
					ContainerID:   containerID,
					Start:         s,
					End:           e,
					Text:          string(runes[s:e]),
					Context:       extractSentenceContext(runes, s, e),
					AnchorX:       ax,
					AnchorTopY:    topY,
					AnchorBottomY: botY,
					LastBoundsY:   curBounds.Y,
				}
				a.AnnUI.Track = nil
				a.AnnUI.HighlightMenu = nil
				a.AnnUI.Dismissed = nil
			} else if a.AnnUI.Pending == nil || a.AnnUI.Pending.ContainerID == containerID || pressing || el.Pressed() {
				if a.AnnUI.Track == nil || a.AnnUI.Track.ContainerID != containerID || a.AnnUI.Track.Start != s || a.AnnUI.Track.End != e {
					ax, topY, botY := selectionBounds(c, spans, runes, s, e, fs, weight, curBounds)
					a.AnnUI.Track = &SelectionTracker{
						ContainerID:   containerID,
						Start:         s,
						End:           e,
						ChangedAt:     now,
						AnchorX:       ax,
						AnchorTopY:    topY,
						AnchorBottomY: botY,
						LastBoundsY:   curBounds.Y,
					}
					if a.AnnUI.Pending != nil && a.AnnUI.Pending.ContainerID == containerID {
						a.AnnUI.Pending = nil
					}
					a.AnnUI.HighlightMenu = nil
					c.After(45 * time.Millisecond)
				} else if !pressing && !el.Pressed() && now.Sub(a.AnnUI.Track.ChangedAt) >= 40*time.Millisecond {
					if a.AnnUI.Pending != nil && a.AnnUI.Pending.ContainerID != containerID {
						a.AnnUI.ClearContainer = a.AnnUI.Pending.ContainerID
					}
					a.AnnUI.Pending = &PendingSelection{
						ContainerID:   containerID,
						Start:         s,
						End:           e,
						Text:          string(runes[s:e]),
						Context:       extractSentenceContext(runes, s, e),
						AnchorX:       a.AnnUI.Track.AnchorX,
						AnchorTopY:    a.AnnUI.Track.AnchorTopY,
						AnchorBottomY: a.AnnUI.Track.AnchorBottomY,
						LastBoundsY:   a.AnnUI.Track.LastBoundsY,
					}
					a.AnnUI.HighlightMenu = nil
					a.AnnUI.Dismissed = nil
				} else {
					c.After(25 * time.Millisecond)
				}
			}
		}
		return
	}

	// Selection cleared on this container
	if a.AnnUI.Track != nil && a.AnnUI.Track.ContainerID == containerID {
		a.AnnUI.Track = nil
	}
	if a.AnnUI.Pending != nil && a.AnnUI.Pending.ContainerID == containerID {
		a.AnnUI.Pending = nil
	}
	if a.AnnUI.Dismissed != nil && a.AnnUI.Dismissed.ContainerID == containerID {
		a.AnnUI.Dismissed = nil
	}

	// Pixel-exact hit-test on existing highlights using SelectionRects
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
				a.AnnUI.HighlightMenu = nil
			} else {
				ax, topY, botY := selectionBounds(c, spans, runes, hit.StartOffset, hit.EndOffset, fs, weight, b)
				a.AnnUI.HighlightMenu = &HighlightMenu{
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
	if (leftClick || rightClick) && !handledHighlight {
		if a.AnnUI.HighlightMenu != nil {
			a.AnnUI.HighlightMenu = nil
		}
		if a.AnnUI.Pending != nil && a.AnnUI.Pending.ContainerID != containerID {
			a.AnnUI.DismissSelection()
		}
		if leftClick && onPlainClick != nil {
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

func (a *App) viewNotesDrawer(c *ui.Context, pal ExamPalette, att *state.Attempt) {
	ui.Column(c).Width(300).Shrink(0).FillHeight().Background(pal.Surface).BorderWidth(0, 0, 0, 1).BorderColor(pal.Border).Children(func() {
		ui.Row(c).Height(56).Shrink(0).Padding(0, 16).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "Notes").FontSize(15).Bold().TextColor(pal.Text)
			if ui.Button(c.Key("close-notes"), "×").Clicked() {
				a.NotesOpen = false
			}
		})

		ui.Scroll(c).FillWidth().Grow(1).Padding(12, 16, 12, 14).Children(func() {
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
