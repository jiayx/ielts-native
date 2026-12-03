package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/state"
)

// HeadingDrag holds active drag-and-drop state for Official Inspera List-of-Headings & Drag-Match questions.
type HeadingDrag struct {
	GroupID  string
	Key      string // e.g. "viii"
	Label    string // e.g. "viii. A chance discovery"
	FromQNum int    // 0 if dragged from the right pool, >0 if dragged from a dropzone
	StartX   float32
	StartY   float32
	MouseX   float32
	MouseY   float32
	GhostW   float32
	GhostH   float32
	Dragging bool // true only once pointer moves >= 4 DIPs from Start (keeps clicks 100% crisp!)
}

func (d *HeadingDrag) updateDelta(dx, dy float32) {
	d.MouseX += dx
	d.MouseY += dy
	if !d.Dragging {
		ddx := d.MouseX - d.StartX
		ddy := d.MouseY - d.StartY
		if ddx < 0 {
			ddx = -ddx
		}
		if ddy < 0 {
			ddy = -ddy
		}
		if ddx >= 4 || ddy >= 4 {
			d.Dragging = true
		}
	}
}

// isHeadingDragGroup reports whether a Reading question group is a Paragraph-Heading drag-and-drop group.
func isHeadingDragGroup(g *pack.QuestionGroup, passage *pack.ReadingPassage) bool {
	if g == nil || passage == nil || g.ReferenceBox == nil || len(g.ReferenceBox.Items) == 0 || len(g.Questions) == 0 {
		return false
	}
	paraLabels := map[string]bool{}
	for _, p := range passage.Paragraphs {
		if l := strings.TrimSpace(p.Label); l != "" {
			paraLabels[strings.ToUpper(l)] = true
		}
	}
	if len(paraLabels) == 0 {
		return false
	}
	matched := 0
	for _, q := range g.Questions {
		if q.Type != "match" {
			return false
		}
		if lbl := extractParagraphLabel(q.Prompt); lbl != "" && paraLabels[lbl] {
			matched++
		}
	}
	return matched >= 2 && matched == len(g.Questions)
}

func extractParagraphLabel(prompt string) string {
	p := strings.TrimSpace(prompt)
	if !strings.HasPrefix(strings.ToLower(p), "paragraph ") {
		return ""
	}
	rest := strings.TrimSpace(p[len("paragraph "):])
	if len(rest) == 1 && rest[0] >= 'A' && rest[0] <= 'Z' {
		return rest
	}
	if len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z' {
		return strings.ToUpper(rest)
	}
	return ""
}

// headingDropSlot pairs a passage paragraph label with its heading question & group.
type headingDropSlot struct {
	Group    *pack.QuestionGroup
	Question *pack.ExamQuestion
}

func findHeadingDropSlots(passage *pack.ReadingPassage) map[string]headingDropSlot {
	slots := map[string]headingDropSlot{}
	for gi := range passage.Groups {
		g := &passage.Groups[gi]
		if !isHeadingDragGroup(g, passage) {
			continue
		}
		for qi := range g.Questions {
			q := &g.Questions[qi]
			if lbl := extractParagraphLabel(q.Prompt); lbl != "" {
				slots[lbl] = headingDropSlot{Group: g, Question: q}
			}
		}
	}
	return slots
}

func headingLabelForKey(g *pack.QuestionGroup, key string) string {
	if g == nil || g.ReferenceBox == nil {
		return key
	}
	for _, it := range g.ReferenceBox.Items {
		if it.Key == key {
			return fmt.Sprintf("%s. %s", it.Key, it.Text)
		}
	}
	return key
}

// assignHeadingAnswer assigns key to qNum, clearing any prior question using the same key when !g.AllowReuse.
func (a *App) assignHeadingAnswer(g *pack.QuestionGroup, qNum int, key string, fromQNum int, answers map[int]string, att *state.Attempt) {
	if att == nil || g == nil || answers == nil {
		return
	}
	if fromQNum > 0 && fromQNum != qNum {
		delete(answers, fromQNum)
	}
	if key != "" && !g.AllowReuse {
		for _, q := range g.Questions {
			if q.Number != qNum && answers[q.Number] == key {
				delete(answers, q.Number)
			}
		}
	}
	if key == "" {
		delete(answers, qNum)
	} else {
		answers[qNum] = key
	}
	a.ActiveQuestion = qNum
	a.saveAttempt(att)
}

// viewParagraphHeadingDropzone renders the Official Inspera numbered drop box directly above a passage paragraph.
func (a *App) viewParagraphHeadingDropzone(c *ui.Context, pal ExamPalette, fs float32, slot headingDropSlot, att *state.Attempt) {
	q := slot.Question
	g := slot.Group
	curKey := strings.TrimSpace(att.ReadingAnswers[q.Number])
	isActive := a.ActiveQuestion == q.Number
	isDragging := a.HeadingDrag != nil && a.HeadingDrag.Dragging && a.HeadingDrag.GroupID == g.ID

	dzKey := fmt.Sprintf("hdz-%s-q%d", g.ID, q.Number)
	bdr := pal.BorderStrong
	bg := pal.SurfaceAlt
	if isActive {
		bdr = pal.ActiveBlue
	}
	if curKey != "" {
		bg = pal.SelectedRowBg
		bdr = pal.ActiveBlue
	}

	dz := ui.Row(c.Key(dzKey)).FillWidth().MinHeight(38).Padding(6, 10).Radius(4).
		Background(bg).Border(1.5, bdr).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8)

	b := dz.Bounds()
	if b.W > 0 && b.H > 0 {
		if a.headingDropRects == nil {
			a.headingDropRects = map[int]ui.Rect{}
		}
		a.headingDropRects[q.Number] = b
		if isDragging && b.Contains(a.HeadingDrag.MouseX, a.HeadingDrag.MouseY) {
			dz.Background(ui.Hex("#dbeafe")).Border(2, pal.ActiveBlue)
		}
	}

	dz.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
			// Official Inspera question number box
			ui.Box(c).MinWidth(24).Height(24).Padding(0, 5).Radius(3).Background(pal.Surface).Border(1, pal.Border).Center().Shrink(0).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", q.Number)).FontSize(12.5).Bold().TextColor(pal.Text)
			})
			if curKey != "" {
				ui.Text(c, headingLabelForKey(g, curKey)).FontSize(fs - 1).Bold().TextColor(pal.SelectedRowFg).Grow(1).MinWidth(0)
			} else {
				hint := "Drop heading here"
				if isActive {
					hint = "Drop heading here (or click a heading on the right)"
				}
				ui.Text(c, hint).FontSize(fs - 1.5).TextColor(pal.TextMuted).Grow(1).MinWidth(0)
			}
		})

		if curKey != "" {
			clearBtn := ui.ButtonBase(c.Key(fmt.Sprintf("hdz-clr-%d", q.Number))).Padding(2, 6).Radius(4).Cursor(ui.CursorPointer).Shrink(0)
			if clearBtn.Hovered() {
				clearBtn.Background(pal.Surface)
			}
			clearBtn.Children(func() {
				ui.Text(c, "×").FontSize(13).Bold().TextColor(pal.TextSecondary)
			})
			if clearBtn.Clicked() {
				a.assignHeadingAnswer(g, q.Number, "", 0, att.ReadingAnswers, att)
				c.AnimationFrame()
			}
		}
	})

	// Allow dragging an already-placed heading out of this dropzone (to move or remove it)
	if curKey != "" {
		dz.Cursor(ui.CursorGrab)
		_, pressing := dz.PressedButton()
		dx, dy, _ := dz.Dragged()
		isThisDrag := a.HeadingDrag != nil && a.HeadingDrag.GroupID == g.ID && a.HeadingDrag.FromQNum == q.Number
		if pressing {
			if !isThisDrag {
				px, py, ok := dz.PointerPosition()
				mx, my := b.X+b.W/2, b.Y+b.H/2
				if ok {
					mx, my = b.X+px, b.Y+py
				}
				a.HeadingDrag = &HeadingDrag{
					GroupID:  g.ID,
					Key:      curKey,
					Label:    headingLabelForKey(g, curKey),
					FromQNum: q.Number,
					StartX:   mx,
					StartY:   my,
					MouseX:   mx,
					MouseY:   my,
				}
			} else {
				a.HeadingDrag.updateDelta(dx, dy)
			}
		} else if isThisDrag {
			if a.HeadingDrag.Dragging {
				a.finishHeadingDrag(c, g, att.ReadingAnswers, att)
			} else {
				a.HeadingDrag = nil
				a.ActiveQuestion = q.Number
			}
		}
	} else {
		dz.Cursor(ui.CursorPointer)
	}

	if dz.Clicked() {
		a.ActiveQuestion = q.Number
	}
}

// viewHeadingDragPool renders the Official Inspera draggable options pool (used for both List of Headings and Right-Pane Drag-Match).
func (a *App) viewHeadingDragPool(c *ui.Context, pal ExamPalette, fs float32, g *pack.QuestionGroup, answers map[int]string, att *state.Attempt) {
	usedKeys := map[string]int{}
	if !g.AllowReuse {
		for _, q := range g.Questions {
			if v := strings.TrimSpace(answers[q.Number]); v != "" {
				usedKeys[v] = q.Number
			}
		}
	}

	ui.Column(c.Key("hpool-"+g.ID)).FillWidth().Padding(14, 16).Background(pal.SurfaceAlt).Border(1, pal.Border).Radius(6).Gap(8).Children(func() {
		ui.Text(c, g.ReferenceBox.Title).FontSize(fs - 0.5).Bold().TextColor(pal.Text).FillWidth()

		for _, it := range g.ReferenceBox.Items {
			itemKey := it.Key
			fullLabel := fmt.Sprintf("%s. %s", it.Key, it.Text)
			if usedQ, used := usedKeys[itemKey]; used {
				ui.Row(c.Key("hused-"+g.ID+"-"+itemKey)).FillWidth().Padding(7, 10).Radius(4).
					Border(1, pal.Border).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Text(c, fullLabel).FontSize(fs - 1).TextColor(pal.TextMuted).Grow(1).MinWidth(0)
					ui.Textf(c, "Q%d", usedQ).FontSize(11).Bold().TextColor(pal.TextMuted).Shrink(0)
				})
				continue
			}

			card := ui.Row(c.Key("hcard-"+g.ID+"-"+itemKey)).FillWidth().Padding(9, 12).Radius(5).
				Background(pal.Surface).Border(1, pal.BorderStrong).AlignItems(ui.Center).Gap(8).Cursor(ui.CursorGrab)
			if card.Hovered() {
				card.Background(ui.Hex("#eff6ff")).Border(1, pal.ActiveBlue)
			}
			card.Children(func() {
				ui.Text(c, "⋮⋮").FontSize(12).TextColor(pal.TextMuted).Shrink(0)
				ui.Text(c, fullLabel).FontSize(fs - 1).TextColor(pal.Text).Grow(1).MinWidth(0)
			})

			_, pressing := card.PressedButton()
			dx, dy, _ := card.Dragged()
			isThisDrag := a.HeadingDrag != nil && a.HeadingDrag.GroupID == g.ID && a.HeadingDrag.Key == itemKey && a.HeadingDrag.FromQNum == 0
			if pressing {
				if !isThisDrag {
					cb := card.Bounds()
					px, py, ok := card.PointerPosition()
					mx, my := cb.X+cb.W/2, cb.Y+cb.H/2
					if ok {
						mx, my = cb.X+px, cb.Y+py
					}
					a.HeadingDrag = &HeadingDrag{
						GroupID:  g.ID,
						Key:      itemKey,
						Label:    fullLabel,
						FromQNum: 0,
						StartX:   mx,
						StartY:   my,
						MouseX:   mx,
						MouseY:   my,
					}
				} else {
					a.HeadingDrag.updateDelta(dx, dy)
				}
			} else if isThisDrag {
				if a.HeadingDrag.Dragging {
					a.finishHeadingDrag(c, g, answers, att)
				} else {
					// Plain click (<4px movement): assign to focused question or first empty question in group
					a.HeadingDrag = nil
					targetQ := 0
					for _, q := range g.Questions {
						if q.Number == a.ActiveQuestion {
							targetQ = q.Number
							break
						}
					}
					if targetQ == 0 {
						for _, q := range g.Questions {
							if strings.TrimSpace(answers[q.Number]) == "" {
								targetQ = q.Number
								break
							}
						}
					}
					if targetQ > 0 {
						a.assignHeadingAnswer(g, targetQ, itemKey, 0, answers, att)
						c.AnimationFrame()
					}
				}
			}
		}
	})
}

func (a *App) finishHeadingDrag(c *ui.Context, g *pack.QuestionGroup, answers map[int]string, att *state.Attempt) {
	drag := a.HeadingDrag
	a.HeadingDrag = nil
	c.AnimationFrame()
	if drag == nil || g == nil {
		return
	}
	for _, q := range g.Questions {
		if r, ok := a.headingDropRects[q.Number]; ok && r.Contains(drag.MouseX, drag.MouseY) {
			a.assignHeadingAnswer(g, q.Number, drag.Key, drag.FromQNum, answers, att)
			return
		}
	}
	if drag.FromQNum > 0 {
		a.assignHeadingAnswer(g, drag.FromQNum, "", 0, answers, att)
	}
}

// viewDragMatchGroup renders Official Inspera right-pane drag-and-drop matching (Features / Sentence Endings / Word Bank):
// each statement has a numbered dropzone box, followed by the draggable options pool below.
func (a *App) viewDragMatchGroup(c *ui.Context, pal ExamPalette, fs float32, prefix string, g *pack.QuestionGroup, answers map[int]string, att *state.Attempt) {
	ui.Column(c.Key("dmatch-" + g.ID)).FillWidth().Gap(12).Children(func() {
		for qi := range g.Questions {
			q := &g.Questions[qi]
			curKey := strings.TrimSpace(answers[q.Number])
			isActive := a.ActiveQuestion == q.Number
			isDragging := a.HeadingDrag != nil && a.HeadingDrag.GroupID == g.ID

			ui.Column(c.Key(fmt.Sprintf("dmq-%s-%d", g.ID, q.Number))).FillWidth().Gap(6).Children(func() {
				// Statement row
				lineH := fs * 1.8
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
					bdr := ui.RGBA(0, 0, 0, 0)
					if isActive {
						bdr = pal.ActiveBlue
					}
					if ui.Box(c.Key(fmt.Sprintf("dmqn-%d", q.Number))).MinWidth(28).Height(lineH).Padding(0, 5).Border(1.5, bdr).Radius(2).Center().Shrink(0).Cursor(ui.CursorPointer).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", q.Number)).FontSize(fs).Bold().TextColor(pal.Text)
					}).Clicked() {
						a.ActiveQuestion = q.Number
					}
					a.viewAnnotatableTextStyled(c, pal, fs, pal.Text, false, fmt.Sprintf("%s-qp-%d", prefix, q.Number), q.Prompt, att)
				})

				// Inline dropzone slot right under the statement
				dzBdr := pal.BorderStrong
				dzBg := pal.SurfaceAlt
				if isActive {
					dzBdr = pal.ActiveBlue
				}
				if curKey != "" {
					dzBg = pal.SelectedRowBg
					dzBdr = pal.ActiveBlue
				}
				dz := ui.Row(c.Key(fmt.Sprintf("dmdz-%s-%d", g.ID, q.Number))).FillWidth().MinHeight(34).Padding(5, 10).Radius(4).
					Background(dzBg).Border(1.5, dzBdr).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8)
				b := dz.Bounds()
				if b.W > 0 && b.H > 0 {
					if a.headingDropRects == nil {
						a.headingDropRects = map[int]ui.Rect{}
					}
					a.headingDropRects[q.Number] = b
					if isDragging && b.Contains(a.HeadingDrag.MouseX, a.HeadingDrag.MouseY) {
						dz.Background(ui.Hex("#dbeafe")).Border(2, pal.ActiveBlue)
					}
				}
				dz.Children(func() {
					if curKey != "" {
						ui.Text(c, headingLabelForKey(g, curKey)).FontSize(fs - 1).Bold().TextColor(pal.SelectedRowFg).Grow(1).MinWidth(0)
						clr := ui.ButtonBase(c.Key(fmt.Sprintf("dmclr-%d", q.Number))).Padding(2, 6).Radius(4).Cursor(ui.CursorPointer).Shrink(0)
						if clr.Hovered() {
							clr.Background(pal.Surface)
						}
						clr.Children(func() {
							ui.Text(c, "×").FontSize(13).Bold().TextColor(pal.TextSecondary)
						})
						if clr.Clicked() {
							a.assignHeadingAnswer(g, q.Number, "", 0, answers, att)
							c.AnimationFrame()
						}
					} else {
						ui.Text(c, "Drop option here (or click below)").FontSize(fs - 1.5).TextColor(pal.TextMuted)
					}
				})
				if curKey != "" {
					dz.Cursor(ui.CursorGrab)
					_, pressing := dz.PressedButton()
					dx, dy, _ := dz.Dragged()
					isThisDrag := a.HeadingDrag != nil && a.HeadingDrag.GroupID == g.ID && a.HeadingDrag.FromQNum == q.Number
					if pressing {
						if !isThisDrag {
							px, py, ok := dz.PointerPosition()
							mx, my := b.X+b.W/2, b.Y+b.H/2
							if ok {
								mx, my = b.X+px, b.Y+py
							}
							a.HeadingDrag = &HeadingDrag{
								GroupID:  g.ID,
								Key:      curKey,
								Label:    headingLabelForKey(g, curKey),
								FromQNum: q.Number,
								StartX:   mx,
								StartY:   my,
								MouseX:   mx,
								MouseY:   my,
							}
						} else {
							a.HeadingDrag.updateDelta(dx, dy)
						}
					} else if isThisDrag {
						if a.HeadingDrag.Dragging {
							a.finishHeadingDrag(c, g, answers, att)
						} else {
							a.HeadingDrag = nil
							a.ActiveQuestion = q.Number
						}
					}
				} else {
					dz.Cursor(ui.CursorPointer)
				}
				if dz.Clicked() {
					a.ActiveQuestion = q.Number
				}
			})
		}

		// Draggable options pool right below the questions
		if g.ReferenceBox != nil && len(g.ReferenceBox.Items) > 0 {
			a.viewHeadingDragPool(c, pal, fs, g, answers, att)
		}
	})
}

// viewMatrixQuestionGroup renders the Official Inspera Radio Matrix Table (e.g. Which paragraph A-J contains...):
// left column shows numbered statements, right columns show A..J radio cells.
func (a *App) viewMatrixQuestionGroup(c *ui.Context, pal ExamPalette, fs float32, prefix string, g *pack.QuestionGroup, answers map[int]string, att *state.Attempt) {
	if len(g.Questions) == 0 || len(g.Questions[0].Options) == 0 {
		return
	}
	cols := g.Questions[0].Options

	ui.Column(c.Key("mat-tbl-"+g.ID)).FillWidth().Border(1, pal.Border).Radius(4).Children(func() {
		// Header Row
		ui.Row(c).FillWidth().Background(pal.SurfaceAlt).BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Padding(8, 10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Statement").FontSize(fs - 1.5).Bold().TextColor(pal.TextSecondary).Grow(1).MinWidth(0)
			for _, col := range cols {
				ui.Box(c).Width(30).Shrink(0).Center().Children(func() {
					ui.Text(c, col.Value).FontSize(fs - 1.5).Bold().TextColor(pal.Text)
				})
			}
		})

		// Question Rows
		for qi := range g.Questions {
			q := &g.Questions[qi]
			curVal := strings.TrimSpace(answers[q.Number])
			rowBg := pal.Surface
			if qi%2 == 1 {
				rowBg = pal.SurfaceAlt
			}
			ui.Row(c.Key(fmt.Sprintf("mat-row-%s-%d", g.ID, q.Number))).FillWidth().Background(rowBg).
				BorderWidth(0, 0, 1, 0).BorderColor(pal.Border).Padding(8, 10).AlignItems(ui.Center).Children(func() {
				// Question number + annotatable prompt
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Start).Padding(0, 8, 0, 0).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", q.Number)).FontSize(fs - 1).Bold().LineHeight(1.8).TextColor(pal.Text).Width(24).Shrink(0)
					a.viewAnnotatableTextStyled(c, pal, fs-1, pal.Text, false, fmt.Sprintf("%s-mqp-%d", prefix, q.Number), q.Prompt, att)
				})

				// Radio cells for each column A..J
				for _, col := range cols {
					colVal := col.Value
					selected := curVal == colVal
					cellBg := ui.RGBA(0, 0, 0, 0)
					if selected {
						cellBg = pal.SelectedRowBg
					}
					cell := ui.Box(c.Key(fmt.Sprintf("mcell-%d-%s", q.Number, colVal))).Width(30).Height(30).Radius(4).Background(cellBg).Center().Shrink(0).Cursor(ui.CursorPointer)
					if !selected && cell.Hovered() {
						cell.Background(ui.Hex("#eff6ff"))
					}
					cell.Children(func() {
						outerBdr := pal.BorderStrong
						if selected {
							outerBdr = pal.ActiveBlue
						}
						ui.Box(c).Width(16).Height(16).Radius(999).Border(1.5, outerBdr).Background(pal.Surface).Center().Children(func() {
							if selected {
								ui.Box(c).Width(8).Height(8).Radius(999).Background(pal.ActiveBlue)
							}
						})
					})
					if cell.Clicked() {
						answers[q.Number] = colVal
						a.ActiveQuestion = q.Number
						a.saveAttempt(att)
					}
				}
			})
		}
	})
}

func (a *App) viewHeadingDragGhost(c *ui.Context, pal ExamPalette) {
	drag := a.HeadingDrag
	if drag == nil || !drag.Dragging {
		return
	}
	w := drag.GhostW
	if w <= 0 {
		w = min(320, max(90, float32(len(drag.Label))*7.2+28))
	}
	h := drag.GhostH
	if h <= 0 {
		h = 36
	}
	ui.Overlay(c, func() {
		ghost := ui.Row(c.Key("heading-drag-ghost")).Absolute().
			Left(drag.MouseX-w/2).Top(drag.MouseY-h/2).
			MaxWidth(320).Padding(8, 12).Radius(6).
			Background(ui.Hex("#eff6ff")).Border(1.5, pal.ActiveBlue).
			Shadow(0, 6, 18, 0, ui.RGBA(15, 23, 42, 0.20)).
			AlignItems(ui.Center).Gap(6)
		ghost.Children(func() {
			ui.Text(c, drag.Label).FontSize(13).Bold().TextColor(pal.ActiveBlue)
		})
		if gb := ghost.Bounds(); gb.W > 0 && gb.H > 0 {
			drag.GhostW = gb.W
			drag.GhostH = gb.H
		}
	})
}

// autoScrollOnDrag smoothly scrolls a scroll container when the user drags a heading/word-bank
// card near the top or bottom edge of that pane, allowing long-distance drag-and-drop.
func (a *App) autoScrollOnDrag(c *ui.Context, bounds ui.Rect, st *ui.ScrollState) {
	drag := a.HeadingDrag
	if drag == nil || !drag.Dragging || bounds.W <= 0 || bounds.H <= 0 || st.MaxY <= 0 {
		return
	}
	if drag.MouseX < bounds.X || drag.MouseX > bounds.X+bounds.W {
		return
	}
	const edgeZone = float32(76)
	const maxStep = float32(16)
	var delta float32
	if distTop := drag.MouseY - bounds.Y; distTop < edgeZone {
		// Closer to (or above) the top edge => faster upward scroll
		ratio := (edgeZone - max(distTop, -edgeZone)) / edgeZone
		if ratio > 1.5 {
			ratio = 1.5
		}
		delta = -maxStep * ratio
	} else if distBot := (bounds.Y + bounds.H) - drag.MouseY; distBot < edgeZone {
		ratio := (edgeZone - max(distBot, -edgeZone)) / edgeZone
		if ratio > 1.5 {
			ratio = 1.5
		}
		delta = maxStep * ratio
	}
	if delta == 0 {
		return
	}
	nextY := st.Y + delta
	if nextY < 0 {
		nextY = 0
	}
	if nextY > st.MaxY {
		nextY = st.MaxY
	}
	if nextY != st.Y {
		st.Y = nextY
		c.AnimationFrame()
	}
}
