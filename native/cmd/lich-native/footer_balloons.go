package main

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// balloonItemHeight is a composer chip's h-8.
	balloonItemHeight = ui.Space(8)
	// footItemHeight is a footer item's height on a session's foot, a header's
	// line.
	footItemHeight = ui.ScreenHeaderHeight
	balloonGap     = ui.Space(1)
	// balloonInset is the island's edge, which the footer's items keep from its
	// sides and its foot.
	balloonInset = ui.Space(2)
	// balloonBand is what a session's terminal gives up at its foot: the line
	// and the island's edge over and under it, in whole rows once the grid
	// rounds it down.
	balloonBand = balloonInset + footItemHeight + balloonInset
)

// balloonsShown is whether the stage's foot carries the footer's balloons:
// a session's terminal, a layout holding an agent's terminal whichever pane
// has the focus, and a project with no session. A plain terminal, a service's
// console, the stage editor and Home carry none, nor does a stage an
// extension's panel rises over, a session alone as a chat or a
// layout of chats: a chat's footer stands in its composer.
func (u *window) balloonsShown(v stageView) bool {
	switch {
	case v.noProject, v.hasConsole, v.hasEditor, u.panelShown(v):
		return false
	case v.hasLayout:
		for _, sv := range v.panes {
			if sv.Kind != "shell" && sv.View != api.ViewChat {
				return true
			}
		}
		return false
	case v.hasActive && v.active.View == api.ViewChat:
		return false
	case v.hasActive:
		return v.active.Kind != "shell"
	}
	return true
}

// ptyBand is the height the stage's lone terminal leaves the footer at its
// foot, 0 where there is none. It follows the session's kind rather than the
// agent live in its PTY, which comes and goes, so the grid is not resized when
// an agent starts in a plain terminal. A layout's panes each keep their own
// (paneBand).
func (u *window) ptyBand(gtx C, v stageView) int {
	if v.hasLayout || !v.hasActive || !u.balloonsShown(v) {
		return 0
	}
	return gtx.Dp(balloonBand)
}

// paneBand is the height a layout's pane leaves its own footer: an agent's
// terminal has one whichever pane has the focus, so moving the focus resizes
// no pane. A chat's footer stands in its composer.
func (u *window) paneBand(gtx C, v stageView, sv sessionView) int {
	if sv.Kind == "shell" || sv.View == api.ViewChat || u.panelShown(v) {
		return 0
	}
	return gtx.Dp(balloonBand)
}

// panelShown is whether an extension's panel is up, rising from the stage's
// foot over the balloons' band.
func (u *window) panelShown(v stageView) bool {
	if u.extPanel == nil {
		return false
	}
	_, shown := u.extPanelShown(v, v.in.placed)
	return shown
}

// drawBalloons lays the footer over the foot of gtx's area, the stage at
// islandAt, when the stage carries it, and stands the toasts over its right
// side. A layout's panes draw their own.
func (u *window) drawBalloons(gtx C, v stageView, inset int) {
	if !u.balloonsShown(v) {
		return
	}
	// over the start screen's dots the items need a ground of their own
	u.footer.grounded = !v.hasActive
	if v.hasLayout {
		inset = gtx.Dp(balloonInset)
	} else {
		u.footer.layoutBalloons(gtx, u.theme.Grounded(u.islandColor(v)), inset)
	}
	u.toastFloor = gtx.Dp(gutter) + inset + gtx.Dp(footItemHeight)
	u.toastRight = u.islandAt.X + gtx.Constraints.Max.X - inset
}

// layoutBalloons draws the footer of the session it follows over the foot of
// gtx's area, on th's ground: the layout's left side at the left and its right
// side at the right, inset from the sides and the foot, from what frame kept.
func (f *footer) layoutBalloons(gtx C, th *ui.Theme, inset int) {
	f.press(f.shown)
	f.sides(gtx, th, f.shown, "", inset)
}

// sides draws in's two sides, each one line: the right side is measured first,
// the left takes the room left, and an item that does not fit is left out with
// the ones after it. pane is "" for the session the footer follows, whose right
// press opens the menu that leads to Settings › Appearance › Footer; another
// pane's items take no click.
func (f *footer) sides(gtx C, th *ui.Theme, in footerInput, pane string, inset int) {
	l, _ := f.snapshot()
	size := gtx.Constraints.Max
	y := size.Y - inset - gtx.Dp(footItemHeight)
	right, rw := f.side(gtx, th, paneSlots(footerSlots(l.Right, in), pane), in, size.X-2*inset)
	left, lw := f.side(gtx, th, paneSlots(withDelegates(footerSlots(l.Left, in), in), pane), in, size.X-2*inset-gtx.Dp(balloonInset)-rw)
	f.placeSide(gtx, th, 0, pane, left, image.Pt(inset, y), lw)
	f.placeSide(gtx, th, 1, pane, right, image.Pt(size.X-inset-rw, y), rw)
}

// paneSlots marks slots as pane's, so their widgets are its own.
func paneSlots(slots []footerSlot, pane string) []footerSlot {
	for i := range slots {
		slots[i].Pane = pane
	}
	return slots
}

// side records slots on a line at most maxW wide, and answers its width, 0
// when not one item fits.
func (f *footer) side(gtx C, th *ui.Theme, slots []footerSlot, in footerInput, maxW int) (op.CallOp, int) {
	itemH := gtx.Dp(footItemHeight)
	items, iw := f.fit(gtx, slots, maxW, 0, itemH, func(gtx C, s footerSlot) D { return f.slot(gtx, th, s, in) })
	return footLine(gtx, items, iw)
}

// footLine records fitted items, iw wide, and answers that width.
func footLine(gtx C, items []fitted, iw int) (op.CallOp, int) {
	if len(items) == 0 {
		return op.CallOp{}, 0
	}
	m := op.Record(gtx.Ops)
	for _, it := range items {
		t := op.Offset(it.at).Push(gtx.Ops)
		it.call.Add(gtx.Ops)
		t.Pop()
	}
	return m.Stop(), iw
}

// fitted is one recorded item and where it stands, centred in a line itemH
// tall.
type fitted struct {
	call op.CallOp
	at   image.Point
}

// fit records the slots drawn with draw side by side, gap apart, on one line
// room wide: an item that does not fit is left out with the ones after it.
// It answers them and their width, 0 when not one fits.
func (f *footer) fit(gtx C, slots []footerSlot, room, gap, itemH int, draw func(gtx C, s footerSlot) D) ([]fitted, int) {
	var items []fitted
	x := 0
	for _, s := range slots {
		call, w, h := recordWhole(gtx, s, itemH, draw)
		if x+w > room {
			break
		}
		items = append(items, fitted{call, image.Pt(x, (itemH-h)/2)})
		x += w + gap
	}
	if len(items) == 0 {
		return nil, 0
	}
	return items, x - gap
}

// fitWhole is fit for the composer's chips, which are never cut: while they do
// not all fit on the line, one is left out, in the order of yield. aside is the
// width of the reading at the line's right, which goes before the last of yield
// does; it answers whether that still fits.
func (f *footer) fitWhole(gtx C, slots []footerSlot, yield []string, room, aside, gap, itemH int, draw func(gtx C, s footerSlot) D) ([]fitted, bool) {
	calls, sizes := make([]op.CallOp, len(slots)), make([]image.Point, len(slots))
	total := -gap
	for i, s := range slots {
		var w, h int
		calls[i], w, h = recordWhole(gtx, s, itemH, draw)
		sizes[i] = image.Pt(w, h)
		total += w + gap
	}
	out := make([]bool, len(slots))
	budget := room - aside
	for n, id := range yield {
		if n == len(yield)-1 && total > budget {
			budget = room
		}
		if i := slices.IndexFunc(slots, func(s footerSlot) bool { return s.ID == id }); i >= 0 && total > budget {
			out[i], total = true, total-sizes[i].X-gap
		}
	}
	var items []fitted
	x := 0
	for i := range slots {
		if !out[i] {
			items = append(items, fitted{calls[i], image.Pt(x, (itemH-sizes[i].Y)/2)})
			x += sizes[i].X + gap
		}
	}
	return items, total <= room-aside
}

// recordWhole draws s unbounded: an item measured in the room left squeezes
// into it.
func recordWhole(gtx C, s footerSlot, itemH int, draw func(gtx C, s footerSlot) D) (op.CallOp, int, int) {
	m := op.Record(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, itemH)}
	d := draw(gtx, s)
	return m.Stop(), d.Size.X, d.Size.Y
}

// placeSide draws a recorded side w wide at at, under its menu when the
// footer follows its session.
func (f *footer) placeSide(gtx C, th *ui.Theme, side int, pane string, call op.CallOp, at image.Point, w int) {
	if w == 0 {
		return
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	if pane != "" {
		call.Add(gtx.Ops)
		return
	}
	entries := []ui.MenuEntry{{
		Label:   i18n.T("footer.footerMenu.customize"),
		OnClick: func() { f.customize() },
	}}
	size := image.Pt(w, gtx.Dp(footItemHeight))
	gtx.Constraints = layout.Exact(size)
	if f.grounded {
		ui.Fill(gtx, th.Surface, ui.RadiusLG)
	}
	th.ContextMenu(f.root, &f.menus[side], entries).Layout(gtx, func(gtx C) D {
		call.Add(gtx.Ops)
		return D{Size: size}
	})
}
