package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"gioui.org/f32"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// notePick is the color of the pick, its outlines and its pins: one hue of its
// own, so a note is never taken for the agent's cursor, which wears the
// card's color or the theme's primary.
var notePick = cardColors["blue"]

// The tag and the halos sit on the website, not on lich, so they keep one
// look on every page whatever lich's theme: a dark tag, and white under each
// outline so it reads on a dark page too.
var (
	noteTagBg   = ui.OKLCH(0.21, 0.006, 285.885, 1)
	noteTagText = color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff}
	noteHalo    = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xb0}
)

var (
	notePopoverWidth = ui.Space(80)
	// notePopoverMargin is the least the popover keeps from the page's sides.
	notePopoverMargin = ui.Space(2)
	// noteFieldMin is the mockup's min-height: 80px, so the field reads as one.
	noteFieldMin = ui.Space(20)
	// noteFieldPad is a note field's side padding.
	noteFieldPad  = ui.Space(2)
	noteRowHeight = ui.RowHeight
	noteTrayHead  = ui.RowHeight
	// noteTrayPad is from the tray's edge to every box in it, and noteTrayInset
	// from the page's edges to the tray.
	noteTrayPad   = ui.Space(1)
	noteTrayInset = ui.Space(2)
	// noteMarkSide is a note's number tag, and the sketch's pencil column.
	noteMarkSide = ui.Space(4)
	noteMarkWide = ui.Space(5.5)
	// noteRowsShown is how many notes the tray shows before it scrolls.
	noteRowsShown = 3
	// noteClosingMax is the closing note's ceiling; a longer one scrolls.
	noteClosingMax = unit.Dp(96)
	// noteClosingRest is its height at rest, and noteClosingMin one line of it.
	noteClosingRest = ui.Space(16)
	noteClosingMin  = ui.Space(9)
	// noteFailureMin is one line of a failed send's words.
	noteFailureMin = unit.Dp(16)
)

// noteScrollRange takes every wheel turn over the popover and the tray, so it
// does not scroll the page under them.
var noteScrollRange = pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}

// trayShare is what the page's height leaves each part of the tray under its
// tools, 0 for a part left out: the rows and the failure in px, the closing
// note's ceiling.
type trayShare struct{ rows, closing, failure int }

// shareTray divides room between rows and failure as tall as they stand whole
// and the closing note. Short of it, the rows shrink first, then the closing
// note, then the failure, each down to a line; short of those lines, the rows
// go, then the closing note.
func shareTray(gtx C, room, rows, failure int) trayShare {
	pad, line := gtx.Dp(noteTrayPad), gtx.Dp(noteClosingMin)
	s := trayShare{rows: min(rows, gtx.Dp(noteRowHeight)), closing: line, failure: min(failure, gtx.Dp(noteFailureMin))}
	if s.failure+pad+s.rows+pad+s.closing > room {
		rows, s.rows = 0, 0
	}
	spare := room - s.failure - pad - s.closing
	if s.rows > 0 {
		spare -= pad + s.rows
	}
	if spare < 0 {
		s.closing = 0
		spare += pad + line
	}
	grow := func(part *int, whole int) {
		more := max(min(whole-*part, spare), 0)
		*part, spare = *part+more, spare-more
	}
	grow(&s.failure, failure)
	if s.failure < failure {
		// Whole lines: half of one reads as a cut.
		part := s.failure % gtx.Dp(noteFailureMin)
		s.failure, spare = s.failure-part, spare+part
	}
	if s.closing > 0 {
		grow(&s.closing, gtx.Dp(noteClosingMax))
	}
	return s
}

// trayRows is the tray's rows: a note each, and the sketch last.
func (n *browserNotes) trayRows() int {
	if len(n.strokes) > 0 {
		return len(n.list) + 1
	}
	return len(n.list)
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// notesOverlay draws, over the page, the sketch, the outline of the element
// under the pointer with its name, every noted element's outline and pin, and
// the open note.
func (u *window) notesOverlay(gtx C, p *browserPaneUI, session, pageURL string) {
	n := &p.notes
	u.takeFound(gtx, p, session)
	n.keepSketchOn(pageURLOf(pageURL))
	// The eraser's trail fades out after it took the last stroke: a page the
	// window draws itself shows it until paintEraser empties it.
	if !n.picking && !n.pending() && len(n.rubTrail) == 0 {
		n.trailOnPage = n.trailOnPage[:0]
		return
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	scale := u.pageScale(gtx)
	paintSketch(gtx, n.strokes, scale)
	n.paintEraser(gtx, scale)
	lit := -1
	for i, note := range n.list {
		if note.row.Hovered() || (n.open && n.editing == i) {
			lit = i
		}
	}
	for i, note := range n.list {
		if !noteVisible(note, pageURL) {
			continue
		}
		ring := noteRing(gtx, cssRect(note.box, scale))
		if i == lit {
			n.ringOnPage(gtx, ring, scale, 0x1a, !n.open)
		} else {
			n.ringOnPage(gtx, ring, scale, 0x0d, false)
		}
		if i == lit {
			ui.FillRRect(gtx, ring, noteRingRadius, withAlpha(notePick, 0x1a))
			if n.open {
				ui.DashedRing(gtx, ring, noteRingRadius, noteRingWidth, notePick, noteHalo)
			} else {
				ui.MarchingRing(gtx, ring, noteRingRadius, noteRingWidth, notePick, noteHalo)
			}
		} else {
			ui.FillRRect(gtx, ring, noteRingRadius, withAlpha(notePick, 0x0d))
			ui.DashedRing(gtx, ring, noteRingRadius, noteRingWidth, notePick, noteHalo)
		}
	}
	if n.open && n.editing < 0 {
		ring := noteRing(gtx, cssRect(n.draftBox(), scale))
		n.ringOnPage(gtx, ring, scale, 0x1a, false)
		ui.FillRRect(gtx, ring, noteRingRadius, withAlpha(notePick, 0x1a))
		// Still while the note is written: the pick is made, and redrawing the
		// window each frame for it cost a third of a core (measured 2026-10-27).
		ui.DashedRing(gtx, ring, noteRingRadius, noteRingWidth, notePick, noteHalo)
	}
	if n.picking && !n.open && n.hover.Label != "" {
		ring := noteRing(gtx, cssRect(n.hoverBox(gtx.Now), scale))
		n.ringOnPage(gtx, ring, scale, 0x1a, true)
		if n.gliding(gtx.Now) {
			// Every frame for the glide's moment: the march's 20 a second
			// would step it.
			gtx.Execute(op.InvalidateCmd{})
		}
		ui.FillRRect(gtx, ring, noteRingRadius, withAlpha(notePick, 0x1a))
		ui.MarchingRing(gtx, ring, noteRingRadius, noteRingWidth, notePick, noteHalo)
		u.hoverTag(gtx, n, ring, n.hover)
	}
	for i, note := range n.list {
		if r := cssRect(note.box, scale); noteVisible(note, pageURL) && r.Overlaps(image.Rectangle{Max: gtx.Constraints.Max}) {
			u.notePin(gtx, n, i, noteRing(gtx, r))
		}
	}
	if n.open {
		u.notePopover(gtx, p, scale)
	}
}

// hoverTag names the element under the pointer above it, or below when it
// sits at the page's top: its label, component and size, in the inverted
// colors of a tooltip.
func (u *window) hoverTag(gtx C, n *browserNotes, r image.Rectangle, el api.BrowserElement) {
	th := u.theme
	macro := op.Record(gtx.Ops)
	tag := gtx
	tag.Constraints.Min = image.Point{}
	d := layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1), Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(tag, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, el.Label).Mono().In(noteTagText).Layout),
			ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextXS, el.Component).In(withAlpha(noteTagText, 0xb3)).Layout),
			ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextXS, fmt.Sprintf("%d×%d", el.Box.W, el.Box.H)).In(withAlpha(noteTagText, 0xb3)).Layout),
		)
	})
	call := macro.Stop()
	gap := gtx.Dp(ui.Space(1))
	at := image.Pt(r.Min.X, r.Min.Y-d.Size.Y-gap)
	if at.Y < 0 {
		at.Y = r.Max.Y + gap
	}
	at.X = min(max(at.X, 0), gtx.Constraints.Max.X-d.Size.X)
	at.Y = min(max(at.Y, 0), gtx.Constraints.Max.Y-d.Size.Y)
	n.cut(image.Rectangle{Min: at, Max: at.Add(d.Size)}, gtx.Dp(ui.RadiusMD), gtx.Dp(ui.RadiusMD))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, noteTagBg, clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(ui.RadiusMD)).Op(gtx.Ops))
	call.Add(gtx.Ops)
}

// notePin is note i's number as a tab on top of its element's ring, at its
// left, the way DevTools labels an element; a click opens its
// note. The tab stays whole inside the page.
func (u *window) notePin(gtx C, n *browserNotes, i int, r image.Rectangle) {
	note := n.list[i]
	if note.pin.Clicked(gtx) {
		n.openListed(gtx, i)
	}
	macro := op.Record(gtx.Ops)
	tab := gtx
	tab.Constraints.Min = image.Point{}
	d := note.pin.Layout(tab, func(gtx C) D { return u.noteTab(gtx, i+1, true) })
	call := macro.Stop()
	page := gtx.Constraints.Max
	// On the ring's straight top edge, past its rounded corner.
	at := image.Pt(r.Min.X+gtx.Dp(noteRingRadius), r.Min.Y-d.Size.Y)
	at.X = min(max(at.X, 0), page.X-d.Size.X)
	at.Y = min(max(at.Y, 0), page.Y-d.Size.Y)
	n.cut(image.Rectangle{Min: at, Max: at.Add(d.Size)}, gtx.Dp(ui.Space(1)), 0)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// noteTab is a note's number on the pick's color, a noteMarkSide square that
// widens only past what the digits need or what its column asks for as the
// minimum width: square at the bottom when it sits on an outline (onOutline),
// rounded all round in the popover and the tray.
func (u *window) noteTab(gtx C, num int, onOutline bool) D {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	side := gtx.Dp(noteMarkSide)
	column := gtx.Constraints.Min.X
	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	digits := u.theme.Text(ui.Text2XS, strconv.Itoa(num)).Mono().In(white).Weight(font.SemiBold).Layout(gtx)
	call := macro.Stop()
	size := image.Pt(max(side, column, digits.Size.X+gtx.Dp(ui.Space(2))), side)
	radius := gtx.Dp(ui.RadiusSM)
	shape := clip.RRect{Rect: image.Rectangle{Max: size}, NW: radius, NE: radius, SE: radius, SW: radius}
	if onOutline {
		shape.SE, shape.SW = 0, 0
	}
	paint.FillShape(gtx.Ops, notePick, shape.Op(gtx.Ops))
	defer op.Offset(size.Sub(digits.Size).Div(2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return D{Size: size}
}

// notePopover is the open note beside its element: what it is, a line to
// check the pick by, the note, and its buttons.
func (u *window) notePopover(gtx C, p *browserPaneUI, scale float32) {
	n := &p.notes
	th := u.theme
	n.editor.Submit = true
	for {
		ev, ok := n.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			n.commit()
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &n.editor, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			n.open = false
		}
	}
	if n.add.Clicked(gtx) {
		n.commit()
	}
	if n.cancel.Clicked(gtx) {
		n.open = false
	}
	if n.del.Clicked(gtx) && n.editing >= 0 {
		n.drop(n.editing)
	}
	if !n.open {
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
		return
	}
	if n.focusEditor {
		n.focusEditor = false
		gtx.Execute(key.FocusCmd{Tag: &n.editor})
	}
	// A dock at its narrowest has a page under the popover's width.
	width := min(gtx.Dp(notePopoverWidth), gtx.Constraints.Max.X-2*gtx.Dp(notePopoverMargin))
	macro := op.Record(gtx.Ops)
	body := gtx
	body.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	d := u.notePopoverBody(body, n)
	call := macro.Stop()
	room := gtx.Constraints.Max
	room.Y -= n.docked
	el := cssRect(n.draftBox(), scale)
	at := notePopoverAt(el, d.Size, room, gtx.Dp(ui.Space(3)))
	n.cut(image.Rectangle{Min: at, Max: at.Add(d.Size)}, gtx.Dp(paneRadius), gtx.Dp(paneRadius))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer noteEnter(gtx, n.openedAt, el.Sub(at), d.Size)()
	radius := gtx.Dp(paneRadius)
	ui.ElevationMid.Paint(gtx, th, d.Size, radius)
	shape := clip.UniformRRect(image.Rectangle{Max: d.Size}, radius)
	paint.FillShape(gtx.Ops, th.Popover, shape.Op(gtx.Ops))
	area := shape.Push(gtx.Ops)
	// The popover takes the pointer from the page under it.
	event.Op(gtx.Ops, &n.draft)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &n.draft, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll, ScrollY: noteScrollRange}); !ok {
			break
		}
	}
	call.Add(gtx.Ops)
	area.Pop()
	ui.InsetBorder(gtx, d.Size, radius, th.On(th.Popover).FloatEdge())
}

// noteEnterDuration and noteZoomFrom are a lich menu's animate-in, slowed a
// little: the popover appears away from the pointer, beside the element.
const (
	noteEnterDuration = 160 * time.Millisecond
	noteZoomFrom      = panelZoomFrom
)

var noteEase = panelEaseOut

// noteEnter fades and zooms a popover or the tray in from its edge nearest
// el (local to it), sliding from that side, for noteEnterDuration after
// opened. The returned func pops what it pushed.
func noteEnter(gtx C, opened time.Time, el image.Rectangle, size image.Point) func() {
	elapsed := gtx.Now.Sub(opened)
	if elapsed >= ui.MotionSpan(noteEnterDuration) || elapsed < 0 {
		return func() {}
	}
	gtx.Execute(op.InvalidateCmd{})
	p := noteEase(float32(elapsed) / float32(noteEnterDuration))
	mid := el.Min.Add(el.Max).Div(2)
	origin := f32.Pt(float32(min(max(mid.X, 0), size.X)), float32(min(max(mid.Y, 0), size.Y)))
	toward := f32.Pt(float32(mid.X)-origin.X, float32(mid.Y)-origin.Y)
	if l := float32(math.Hypot(float64(toward.X), float64(toward.Y))); l > 0 {
		toward = toward.Mul(1 / l)
	}
	slide := toward.Mul(float32(gtx.Dp(ui.Space(2))) * (1 - p))
	zoom := noteZoomFrom + (1-noteZoomFrom)*p
	transform := op.Affine(f32.Affine2D{}.Scale(origin, f32.Pt(zoom, zoom)).Offset(slide)).Push(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, p)
	return func() {
		opacity.Pop()
		transform.Pop()
	}
}

// notePopoverAt places a popover of size beside the element at r: to its
// right, else under it, else above it, kept inside the page.
func notePopoverAt(r image.Rectangle, size, page image.Point, gap int) image.Point {
	at := image.Pt(r.Max.X+gap, r.Min.Y)
	if at.X+size.X > page.X-gap {
		at = image.Pt(r.Min.X, r.Max.Y+gap)
		if at.Y+size.Y > page.Y-gap {
			at.Y = r.Min.Y - gap - size.Y
		}
	}
	side := min(gap, (page.X-size.X)/2)
	at.X = min(max(at.X, side), page.X-size.X-side)
	at.Y = min(max(at.Y, gap), page.Y-size.Y-gap)
	return at
}

// notePopoverBody is the review's comment box (commentComposer) for a note:
// its number, the title and the element it is on, the field, then Cancel and
// Add; a note being edited adds Delete at the left.
func (u *window) notePopoverBody(gtx C, n *browserNotes) D {
	on := u.theme.On(u.theme.Popover)
	return layout.UniformInset(ui.Space(3)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return u.notePopoverHead(gtx, on, n) }),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(ui.Space(64)))
				ta := on.Textarea(&n.editor, i18n.T("layouts.browser.notePlaceholder"))
				ta.MinHeight, ta.PadX = noteFieldMin, noteFieldPad
				return ta.Layout(gtx)
			}),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D { return u.notePopoverButtons(gtx, on, n) }),
		)
	})
}

func (u *window) notePopoverHead(gtx C, th *ui.Theme, n *browserNotes) D {
	num := len(n.list) + 1
	title := i18n.T("layouts.browser.noteTitle")
	if n.editing >= 0 {
		num = n.editing + 1
		title = i18n.T("layouts.browser.noteTitleNumbered", i18n.Args{"number": num})
	}
	element := n.draft.Label
	if n.draft.Component != "" {
		element += " · " + n.draft.Component
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.noteTab(gtx, num, false) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, title).Weight(font.Medium).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.Text2XS, element).Mono().Muted().Layout),
	)
}

func (u *window) notePopoverButtons(gtx C, th *ui.Theme, n *browserNotes) D {
	add := th.Button(&n.add, i18n.T("layouts.browser.addNote"))
	add.Icon = icPlus
	if n.editing >= 0 {
		add = th.Button(&n.add, i18n.T("layouts.browser.saveNote"))
	}
	add.Size, add.Disabled, add.Keys = ui.SizeSM, !n.written(), "↵"
	cancel := th.Button(&n.cancel, i18n.T("common.action.cancel"))
	cancel.Size, cancel.Variant = ui.SizeSM, ui.VariantGhost
	var buttons []layout.FlexChild
	if n.editing >= 0 {
		del := th.Button(&n.del, i18n.T("layouts.browser.deleteNote"))
		del.Size, del.Variant = ui.SizeSM, ui.VariantDestructiveGhost
		buttons = append(buttons, layout.Rigid(del.Layout))
	}
	buttons = append(buttons,
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
		layout.Rigid(cancel.Layout), ui.Gap(2), layout.Rigid(add.Layout))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, buttons...)
}

// notesTray is what waits, floating over the page's bottom, noteTrayInset
// from the page's edges: the tools, a
// row a note and one for the sketch, a closing note about all of them, Clear
// and Send. Enter in the
// closing note sends, Shift+Enter is a new line.
func (u *window) notesTray(gtx C, p *browserPaneUI, session string) {
	n := &p.notes
	th := u.theme
	u.trayClicks(gtx, p, session)
	if !n.pending() {
		n.trayShown, n.docked = time.Time{}, 0
		return
	}
	if n.trayShown.IsZero() {
		n.trayShown = gtx.Now
	}
	edge, pad := gtx.Dp(noteTrayInset), gtx.Dp(noteTrayPad)
	page := gtx.Constraints.Max
	parts, height := u.trayParts(gtx, n, image.Pt(max(page.X-2*edge-2*pad, 0), page.Y-2*edge-2*pad))
	size := image.Pt(max(page.X-2*edge, 0), height+2*pad)
	n.docked = size.Y + edge
	at := image.Pt(edge, page.Y-size.Y-edge)
	n.cut(image.Rectangle{Min: at, Max: at.Add(size)}, gtx.Dp(paneRadius), gtx.Dp(paneRadius))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	u.spot(gtx, tourBrowserNotes, func(C) D { return D{Size: size} })
	defer noteEnter(gtx, n.trayShown, image.Rect(size.X/2, size.Y, size.X/2, size.Y+1), size)()
	gtx.Constraints = layout.Exact(size)
	shape := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(paneRadius))
	ui.ElevationMid.Paint(gtx, th, size, gtx.Dp(paneRadius))
	paint.FillShape(gtx.Ops, th.Popover, shape.Op(gtx.Ops))
	area := shape.Push(gtx.Ops)
	// The tray takes the pointer from the page under it.
	event.Op(gtx.Ops, &n.rows)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &n.rows, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll, ScrollY: noteScrollRange}); !ok {
			break
		}
	}
	layout.UniformInset(noteTrayPad).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})
	area.Pop()
	ui.InsetBorder(gtx, size, gtx.Dp(paneRadius), th.On(th.Popover).FloatEdge())
}

// trayClicks takes the tray's clicks and Enter before it is drawn.
func (u *window) trayClicks(gtx C, p *browserPaneUI, session string) {
	n := &p.notes
	if n.clear.Clicked(gtx) {
		n.list, n.open, n.failure = nil, false, ""
		n.dropSketch()
		n.closing.SetText("")
	}
	if n.sketchGone.Clicked(gtx) {
		n.dropSketch()
	}
	n.closing.Submit = true
	send := n.send.Clicked(gtx)
	for {
		ev, ok := n.closing.Update(gtx)
		if !ok {
			break
		}
		if _, is := ev.(widget.SubmitEvent); is {
			send = true
		}
	}
	if send && n.pending() {
		u.sendNotes(p, session)
	}
	for i, note := range slices.Backward(n.list) {

		if note.remove.Clicked(gtx) {
			n.drop(i)
			continue
		}
		if note.row.Clicked(gtx) {
			n.openListed(gtx, i)
		}
	}
}

// trayParts are the tray's parts from its head down, in room, and how tall
// they stand together. The head stands whole whatever the room; the others
// share what it leaves (shareTray).
func (u *window) trayParts(gtx C, n *browserNotes, room image.Point) ([]layout.FlexChild, int) {
	th := u.theme.On(u.theme.Popover)
	gtx.Constraints = layout.Constraints{Max: room}
	head := record(gtx, func(gtx C) D { return u.notesTrayHead(gtx, n) })
	why := 0
	if n.failure != "" {
		free := gtx
		free.Constraints.Max.Y = math.MaxInt32
		why = record(free, func(gtx C) D { return noteRowInset.Layout(gtx, failureLabel(th, n).Layout) }).size.Y
	}
	whole := min(n.trayRows(), noteRowsShown) * gtx.Dp(noteRowHeight)
	below := room.Y - head.size.Y
	if why > 0 {
		below -= gtx.Dp(noteTrayPad)
	}
	share := shareTray(gtx, below, whole, why)
	parts, height := []layout.FlexChild{layout.Rigid(head.layout)}, head.size.Y
	add := func(gap unit.Dp, size int, w layout.Widget) {
		parts = append(parts, layout.Rigid(layout.Spacer{Height: gap}.Layout), layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(room.X, size))
			return w(gtx)
		}))
		height += gtx.Dp(gap) + size
	}
	if share.failure > 0 {
		add(noteTrayPad, share.failure, func(gtx C) D { return trayFailure(gtx, th, n, share.failure < why) })
	}
	var closing recorded
	left := room.Y - height
	if share.closing > 0 {
		closing = record(gtx, func(gtx C) D { return closingField(gtx, th, n, share.closing) })
		left -= closing.size.Y + gtx.Dp(noteTrayPad)
	}
	if share.rows > 0 {
		add(noteTrayPad, min(whole, left-gtx.Dp(noteTrayPad)), func(gtx C) D { return u.trayList(gtx, n) })
	}
	if share.closing > 0 {
		add(noteTrayPad, closing.size.Y, closing.layout)
	}
	return parts, height
}

func (u *window) trayList(gtx C, n *browserNotes) D {
	return n.rows.Layout(gtx, n.trayRows(), func(gtx C, i int) D {
		if i == len(n.list) {
			return u.sketchRow(gtx, n)
		}
		return u.noteRow(gtx, n, i)
	})
}

// closingField is the note about all of them, up to ceiling tall.
func closingField(gtx C, th *ui.Theme, n *browserNotes, ceiling int) D {
	ta := th.Textarea(&n.closing, i18n.T("layouts.browser.closingPlaceholder"))
	ta.Compact, ta.PadX = true, noteFieldPad
	ta.MaxHeight = gtx.Metric.PxToDp(ceiling)
	ta.MinHeight = min(noteClosingRest, ta.MaxHeight)
	return ta.Layout(gtx)
}

// notesTrayHead is the tools, how many wait, Clear and Send on one line.
// Where they do not all fit whole, Clear and Send go under, and each takes a
// line of its own where even the two do not: Send is never cut. The pencil's
// controls stand beside the tools only where that moves nothing, and over them
// elsewhere: the tray grows up, so Draw stays under the pointer that turned it
// on.
func (u *window) notesTrayHead(gtx C, n *browserNotes) D {
	th := u.theme.On(u.theme.Popover)
	width := gtx.Constraints.Max.X
	// As tall as it needs, whatever the page has.
	gtx.Constraints = layout.Constraints{Max: image.Pt(width, math.MaxInt32)}
	tools, sketch := u.noteTools(gtx, n)
	label := th.Text(ui.TextXS, waitingLabel(n)).Muted()
	count := record(gtx, label.Layout)
	clear, send := trayActions(gtx, th, n)
	line := func(children ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(width, gtx.Dp(noteTrayHead)))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	gap := gtx.Dp(ui.Space(2))
	end := []layout.FlexChild{layout.Rigid(clear.layout), ui.Gap(0.5), layout.Rigid(send.layout)}
	actions := clear.size.X + gtx.Dp(ui.Space(0.5)) + send.size.X
	used := tools.size.X + gap + count.size.X
	oneLine := used+gap+actions <= width
	if oneLine {
		used += gap + actions
	}
	first := []layout.FlexChild{layout.Rigid(tools.layout)}
	var lines []layout.FlexChild
	if n.drawing && used+gtx.Dp(ui.Space(1))+sketch.size.X <= width {
		first = append(first, ui.Gap(1), layout.Rigid(sketch.layout))
	} else if n.drawing {
		lines = append(lines, line(layout.Rigid(sketch.layout)))
	}
	first = append(first, ui.Gap(2), layout.Flexed(1, label.Layout))
	switch {
	case oneLine:
		lines = append(lines, line(append(first, end...)...))
	case actions <= width:
		lines = append(lines, line(first...), line(append([]layout.FlexChild{ui.FlexSpace()}, end...)...))
	default:
		lines = append(lines, line(first...), line(ui.FlexSpace(), end[0]), line(ui.FlexSpace(), end[2]))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func failureLabel(th *ui.Theme, n *browserNotes) ui.LabelStyle {
	return th.Text(ui.TextXS, n.failure).In(th.Destructive).Wrapped()
}

// trayFailure is why the last send failed, its text starting where the rows'
// marks do. Where it scrolls, its lines end before the bar.
func trayFailure(gtx C, th *ui.Theme, n *browserNotes, scrolls bool) D {
	n.failureList.Axis = layout.Vertical
	var bar unit.Dp
	if scrolls {
		bar = ui.Space(3)
	}
	return noteRowInset.Layout(gtx, func(gtx C) D {
		return th.ThinScrollArea(&n.failureList).Layout(gtx, 1, func(gtx C, _ int) D {
			return layout.Inset{Right: bar}.Layout(gtx, failureLabel(th, n).Layout)
		})
	})
}

// trayActions are Clear and Send as wide as they stand whole. In a tray
// narrower than Send, its key cap goes before its word is cut.
func trayActions(gtx C, th *ui.Theme, n *browserNotes) (clear, send recorded) {
	clear = record(gtx, func(gtx C) D {
		b := th.Button(&n.clear, i18n.T("layouts.browser.clearNotes"))
		b.Variant, b.Size = ui.VariantDestructiveGhost, ui.SizeSM
		return b.Layout(gtx)
	})
	width := gtx.Constraints.Max.X
	gtx.Constraints.Max.X = math.MaxInt32
	sendWith := func(keys string) recorded {
		return record(gtx, func(gtx C) D {
			b := th.Button(&n.send, i18n.T("layouts.browser.sendNotes"))
			b.Icon, b.Size, b.Keys, b.Variant = icBatchSend, ui.SizeSM, keys, ui.VariantPrimary
			return b.Layout(gtx)
		})
	}
	if send = sendWith("↵"); send.size.X > width {
		send = sendWith("")
	}
	return clear, send
}

// waitingLabel counts what the tray holds: the notes, the notes and the
// sketch, or the sketch alone.
func waitingLabel(n *browserNotes) string {
	switch {
	case len(n.strokes) == 0:
		return i18n.T("layouts.browser.notes", i18n.Args{"count": len(n.list)})
	case len(n.list) == 0:
		return i18n.T("layouts.browser.sketch")
	}
	return i18n.T("layouts.browser.notesAndSketch", i18n.Args{"count": len(n.list)})
}

// sketchRow is the sketch in the tray, after the notes: its × takes the
// strokes off the page.
func (u *window) sketchRow(gtx C, n *browserNotes) D {
	th := u.theme
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(noteRowHeight)))
	return noteRowInset.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(n.markColumn()), gtx.Dp(noteMarkSide)))
				return layout.Center.Layout(gtx, func(gtx C) D { return icBrowserDraw.Layout(gtx, ui.Space(3.5), notePick) })
			}),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("layouts.browser.sketchRow")).Layout),
			layout.Rigid(func(gtx C) D {
				return th.CornerButton(&n.sketchGone, icNoteRemove, false).Layout(gtx)
			}),
		)
	})
}

// markColumn is the width of the tray's numbers, the same in every row: from
// ten notes on it fits two digits.
func (n *browserNotes) markColumn() unit.Dp {
	if len(n.list) >= 10 {
		return noteMarkWide
	}
	return noteMarkSide
}

// noteRowInset is a tray row's padding: its mark on the tray's text column,
// and the ×'s glyph, 2 inside its button, as far from the right.
var noteRowInset = layout.Inset{Left: ui.Space(2), Right: ui.Space(1.5)}

// noteRow is one note in the tray: its pin's number, the element and the
// note; hovering it lights the element on the page, a click opens the note.
func (u *window) noteRow(gtx C, n *browserNotes, i int) D {
	th := u.theme
	note := n.list[i]
	height := gtx.Dp(noteRowHeight)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
	return note.row.Layout(gtx, func(gtx C) D {
		if note.row.Hovered() {
			ui.Fill(gtx, th.Accent, ui.RadiusLG)
		}
		text := note.text
		muted := th.MutedForeground
		if text == "" {
			text = i18n.T("layouts.browser.noNote")
		}
		return noteRowInset.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(n.markColumn())
					return u.noteTab(gtx, i+1, false)
				}),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(ui.Space(48)))
					return th.Text(ui.TextXS, note.el.Label).Mono().Layout(gtx)
				}),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, text).In(muted).Layout),
				layout.Rigid(func(gtx C) D {
					return th.CornerButton(&note.remove, icNoteRemove, false).Layout(gtx)
				}),
			)
		})
	})
}
