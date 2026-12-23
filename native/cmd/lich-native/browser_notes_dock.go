package main

import (
	"context"
	"image"
	"image/color"
	"log"
	"math"
	"runtime"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The notes bar: Select and Draw, floating over the page's bottom where the
// person looks, each with its name. Alone it is a pill at the center; with a
// note or a sketch waiting it is the head of the tray (browser_notes_view.go).
// Its arrow folds it into a tab on the page's edge, for a page it covers.

var (
	icNotesFold   = icons.Lucide("chevron-down")
	icNotesUnfold = icons.Lucide("chevron-up")
)

var (
	notesPillPad  = ui.Space(1)
	notesPillLift = ui.Space(3)
	// notesTab is the folded bar: wide enough to hit, low enough to cover
	// nothing of the page.
	notesTabWidth  = unit.Dp(44)
	notesTabHeight = unit.Dp(16)
	// inkDot is a pencil color in the bar, inkCell the room it is clicked in,
	// and inkOutline the ring of the chosen one and its distance from the dot.
	inkDot     = ui.Space(3)
	inkCell    = ui.Space(5)
	inkOutline = unit.Dp(2)
)

// notesFoldedKey is whether the bar is folded, a global setting.
const notesFoldedKey = "lich.browser.notesFolded"

// notesBarPrefs is what the bar keeps across pages: folded, stored, and the
// pencil's color, for as long as the window lives.
type notesBarPrefs struct {
	folded bool
	ink    string
}

func (b notesBarPrefs) inkName() string {
	if b.ink == "" {
		return defaultInk
	}
	return b.ink
}

func loadNotesFolded(ctx context.Context, c *backend.Client) (bool, error) {
	raw, err := c.GetSetting(ctx, notesFoldedKey, "")
	return raw == "true", err
}

func (u *window) setNotesFolded(folded bool) {
	u.notesBar.folded = folded
	go func() {
		if err := u.client.SetSetting(u.ctx, notesFoldedKey, "", strconv.FormatBool(folded)); err != nil {
			log.Printf("browser: save the notes bar: %v", err)
		}
	}()
}

// notesDock draws the bar in the shape the moment asks for: the tray while
// something waits, the pill while a tool is on or the bar is unfolded, and
// the tab otherwise.
func (u *window) notesDock(gtx C, p *browserPaneUI, session string) {
	n := &p.notes
	u.notesBarClicks(gtx, p)
	switch {
	case n.pending():
		u.notesTray(gtx, p, session)
	case n.picking || n.drawing || !u.notesBar.folded:
		n.trayShown = time.Time{}
		n.docked = u.notesChip(gtx, n, gtx.Dp(notesPillLift), paneRadius, func(gtx C) D { return u.notesPill(gtx, n) })
	default:
		n.trayShown, n.docked = time.Time{}, 0
		u.notesChip(gtx, n, 0, ui.RadiusLG, func(gtx C) D {
			return u.spot(gtx, tourBrowserPick, func(gtx C) D { return u.notesTab(gtx, n) })
		})
	}
}

// notesBarClicks takes the bar's clicks before it is drawn: a tool turns on,
// or off when it is the one on, and the arrow folds the bar.
func (u *window) notesBarClicks(gtx C, p *browserPaneUI) {
	n := &p.notes
	toggled := false
	if n.selectTool.Clicked(gtx) {
		n.setPicking(!n.picking)
		toggled = true
	}
	if n.drawTool.Clicked(gtx) {
		n.setDrawing(!n.drawing)
		toggled = true
	}
	for i := range n.inks {
		if n.inks[i].Clicked(gtx) {
			u.notesBar.ink, n.erasing = cardColorNames[i], false
		}
	}
	if n.eraser.Click.Clicked(gtx) {
		n.erasing = !n.erasing
	}
	if n.fold.Click.Clicked(gtx) {
		n.setPicking(false)
		n.setDrawing(false)
		u.setNotesFolded(true)
	}
	if n.unfold.Clicked(gtx) {
		u.setNotesFolded(false)
	}
	if toggled {
		// The tool's keys (Esc, Ctrl+Z) are the page's.
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
}

// notesChip draws body on the bar's surface, centered at the page's bottom
// and lift above it, and takes the pointer from the page under it; with no
// lift it stands on the page's edge, square at the bottom. It reports how much
// of the page's bottom it covers.
func (u *window) notesChip(gtx C, n *browserNotes, lift int, radius unit.Dp, body layout.Widget) int {
	th := u.theme
	page := gtx.Constraints.Max
	macro := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints.Min = image.Point{}
	d := body(inner)
	call := macro.Stop()
	at := image.Pt((page.X-d.Size.X)/2, page.Y-d.Size.Y-lift)
	r := gtx.Dp(radius)
	if lift == 0 {
		n.cut(image.Rectangle{Min: at, Max: at.Add(d.Size)}, r, 0)
	} else {
		n.cut(image.Rectangle{Min: at, Max: at.Add(d.Size)}, r, r)
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	// the bar and the folded tab grow in when one takes the other's place
	if key := strconv.Itoa(lift); key != n.chipKey {
		n.chipKey = key
		n.chipMotion.track(gtx.Now, false, "")
	}
	n.chipMotion.track(gtx.Now, true, "")
	defer n.chipMotion.push(gtx, d.Size, d.Size.X/2)()
	shape := clip.RRect{Rect: image.Rectangle{Max: d.Size}, NW: r, NE: r, SE: r, SW: r}
	if lift == 0 {
		shape.SE, shape.SW = 0, 0
	}
	ui.ElevationLow.Paint(gtx, th, d.Size, r)
	paint.FillShape(gtx.Ops, th.Popover, shape.Op(gtx.Ops))
	area := shape.Push(gtx.Ops)
	event.Op(gtx.Ops, &n.dock)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &n.dock, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll, ScrollY: noteScrollRange}); !ok {
			break
		}
	}
	call.Add(gtx.Ops)
	area.Pop()
	// A stroke twice as wide clipped to the shape: the inside half, the only
	// one a native page leaves showing, on a tab's square foot too.
	inside := shape.Push(gtx.Ops)
	paint.FillShape(gtx.Ops, th.On(th.Popover).FloatEdge(), clip.Stroke{Path: shape.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
	inside.Pop()
	return d.Size.Y + lift
}

// notesPill is the bar with nothing waiting: the tools and the arrow that
// folds it, the pencil's controls under them on a page too narrow for one line.
func (u *window) notesPill(gtx C, n *browserNotes) D {
	room := gtx.Constraints.Max.X - 2*gtx.Dp(notesPillPad) - 2*gtx.Dp(notesPillLift)
	gap := ui.Space(1)
	tools, sketch := u.noteTools(gtx, n)
	fold := record(gtx, u.theme.IconAction(&u.root, &n.fold, icNotesFold, i18n.T("layouts.browser.foldNotes"), false).Layout)
	line := tools.size.X + gtx.Dp(gap) + fold.size.X
	return layout.UniformInset(notesPillPad).Layout(gtx, func(gtx C) D {
		switch {
		case !n.drawing:
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(tools.layout), ui.Gap(1), layout.Rigid(fold.layout))
		case line+gtx.Dp(gap)+sketch.size.X <= room:
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(tools.layout), ui.Gap(1), layout.Rigid(sketch.layout), ui.Gap(1), layout.Rigid(fold.layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(max(line, sketch.size.X), tools.size.Y))
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(tools.layout), ui.FlexSpace(), layout.Rigid(fold.layout))
			}),
			layout.Rigid(layout.Spacer{Height: gap}.Layout),
			layout.Rigid(sketch.layout),
		)
	})
}

// noteTools are Select and Draw, the one that is on filled, and, while it
// draws, the pencil's shape, colors and eraser. Each is as wide as it stands
// whole, for the bar to place beside or under the other.
func (u *window) noteTools(gtx C, n *browserNotes) (tools, sketch recorded) {
	// The bar is the popover's surface: a fill is a step over it.
	bar := u.theme.On(u.theme.Popover)
	tool := func(click *ui.Clickable, ic *icons.Icon, label string, on bool) layout.Widget {
		b := bar.Button(click, label)
		b.Icon, b.Size, b.Variant = ic, ui.SizeSM, ui.VariantGhost
		if on {
			b.Variant = ui.VariantSecondary
		}
		return b.Layout
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(math.MaxInt32, gtx.Constraints.Max.Y)}
	tools = record(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				hint := u.theme.Tooltip(&u.root, &n.selectHint, toolHint(i18n.T("layouts.browser.pickHint"), "X"))
				return u.spot(gtx, tourBrowserPick, func(gtx C) D {
					return hint.Layout(gtx, tool(&n.selectTool, icBrowserPick, i18n.T("layouts.browser.toolSelect"), n.picking))
				})
			}),
			ui.Gap(0.5),
			layout.Rigid(func(gtx C) D {
				label := i18n.T("layouts.browser.toolDraw")
				hint := u.theme.Tooltip(&u.root, &n.drawHint, toolHint(label, "D"))
				return hint.Layout(gtx, tool(&n.drawTool, icBrowserDraw, label, n.drawing))
			}),
		)
	})
	if n.drawing {
		sketch = record(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return u.sketchModePicker(gtx, n) }),
				ui.Gap(1),
				layout.Rigid(func(gtx C) D { return u.inkSwatches(gtx, n) }),
			)
		})
	}
	return tools, sketch
}

// toolHint is a note tool's tooltip: what it does and the chord that turns it
// on, Ctrl+Shift (or ⌘⇧) and key.
func toolHint(label, key string) string {
	return label + " · " + formatCombo(combo{Mod: true, Shift: true, Key: key}, runtime.GOOS == "darwin")
}

func (u *window) sketchModePicker(gtx C, n *browserNotes) D {
	labels := [...]string{
		sketchFree:      i18n.T("layouts.browser.sketchFree"),
		sketchRectangle: i18n.T("layouts.browser.sketchRectangle"),
		sketchEllipse:   i18n.T("layouts.browser.sketchEllipse"),
		sketchArrow:     i18n.T("layouts.browser.sketchArrow"),
	}
	var entries [len(labels)]ui.MenuEntry
	for i, label := range labels {
		mode := sketchMode(i)
		entries[i] = ui.MenuEntry{Label: label, Icon: sketchModeIcon(mode), OnClick: func() {
			n.drawMode, n.erasing = mode, false
		}}
	}
	trigger := u.theme.Button(&n.shapeMenuTrigger, "")
	trigger.Icon, trigger.Size, trigger.Variant = sketchModeIcon(n.drawMode), ui.SizeIconSM, ui.VariantOutline
	menu := u.theme.DropdownMenu(&u.root, &n.shapeMenuMenu, entries[:])
	hint := u.theme.Tooltip(&u.root, &n.shapeMenuHint, i18n.T("layouts.browser.sketchTool"))
	return menu.Layout(gtx, func(gtx C) D { return hint.Layout(gtx, trigger.Layout) })
}

func sketchModeIcon(mode sketchMode) *icons.Icon {
	switch mode {
	case sketchRectangle:
		return icons.Lucide("rectangle-horizontal")
	case sketchEllipse:
		return icons.Lucide("circle")
	case sketchArrow:
		return icons.Lucide("arrow-up-right")
	default:
		return icBrowserDraw
	}
}

// inkSwatches are the pencil's colors, the card palette, the chosen one
// ringed, and the eraser after them, which takes the ring's place while on.
func (u *window) inkSwatches(gtx C, n *browserNotes) D {
	cells := make([]layout.FlexChild, len(cardColorNames), len(cardColorNames)+2)
	for i, name := range cardColorNames {
		cells[i] = layout.Rigid(func(gtx C) D {
			return n.inks[i].Layout(gtx, func(gtx C) D {
				return inkSwatch(gtx, u.theme, cardColors[name], !n.erasing && name == u.notesBar.inkName())
			})
		})
	}
	cells = append(cells, ui.Gap(0.5),
		layout.Rigid(u.theme.IconAction(&u.root, &n.eraser, icBrowserErase, i18n.T("layouts.browser.eraser"), n.erasing).Layout))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
}

func inkSwatch(gtx C, th *ui.Theme, c color.NRGBA, chosen bool) D {
	side := gtx.Dp(inkCell)
	dot, center := gtx.Dp(inkDot), image.Pt(side/2, side/2)
	circle := func(radius int) clip.Ellipse {
		return clip.Ellipse{Min: center.Sub(image.Pt(radius, radius)), Max: center.Add(image.Pt(radius, radius))}
	}
	paint.FillShape(gtx.Ops, c, circle(dot/2).Op(gtx.Ops))
	if chosen {
		gap := gtx.Dp(inkOutline)
		ring := circle(dot/2 + gap + gap/2)
		paint.FillShape(gtx.Ops, th.Foreground, clip.Stroke{Path: ring.Path(gtx.Ops), Width: float32(gap)}.Op())
	}
	return D{Size: image.Pt(side, side)}
}

// notesTab is the folded bar: a click unfolds it.
func (u *window) notesTab(gtx C, n *browserNotes) D {
	return n.unfold.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Dp(notesTabWidth), gtx.Dp(notesTabHeight))
		gtx.Constraints = layout.Exact(size)
		fg := u.theme.MutedForeground
		if n.unfold.Hovered() {
			fg = u.theme.Foreground
		}
		return ui.CenteredIcon(gtx, icNotesUnfold, ui.Space(3.5), fg)
	})
}
