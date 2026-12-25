package main

import (
	"image"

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
	if v.hasLayout {
		inset = gtx.Dp(balloonInset)
	} else {
		u.footer.layoutBalloons(gtx, u.theme.Grounded(u.islandColor(v)), inset)
	}
	// a layout's chat pane may already stand them higher, over its composer
	u.toastFoot = image.Pt(u.islandAt.X+gtx.Constraints.Max.X-inset, gtx.Dp(gutter)+inset+gtx.Dp(footItemHeight))
	u.toastFloor = max(u.toastFloor, u.toastFoot.Y)
	if u.toastRight == 0 { // a chat pane's composer already set its edge
		u.toastRight = u.toastFoot.X
	}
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
	// unbounded: an item measured in the room left squeezes into it
	whole := func(int) int { return 1 << 20 }
	return fitLine(gtx, slots, room, gap, itemH, whole, draw)
}

// fitCut is fit for items that cut their own text: each is given the room
// left, so a chat's mode, what the agent may do unasked, stays in sight.
func (f *footer) fitCut(gtx C, slots []footerSlot, room, gap, itemH int, draw func(gtx C, s footerSlot) D) ([]fitted, int) {
	left := func(x int) int { return max(room-x, 0) }
	return fitLine(gtx, slots, room, gap, itemH, left, draw)
}

// fitLine is fit and fitCut with the width the item starting at x is offered.
func fitLine(gtx C, slots []footerSlot, room, gap, itemH int, offer func(x int) int, draw func(gtx C, s footerSlot) D) ([]fitted, int) {
	var items []fitted
	x := 0
	for _, s := range slots {
		m := op.Record(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Constraints{Max: image.Pt(offer(x), itemH)}
		d := draw(cg, s)
		call := m.Stop()
		if x+d.Size.X > room {
			break
		}
		items = append(items, fitted{call, image.Pt(x, (itemH-d.Size.Y)/2)})
		x += d.Size.X + gap
	}
	if len(items) == 0 {
		return nil, 0
	}
	return items, x - gap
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
	th.ContextMenu(f.root, &f.menus[side], entries).Layout(gtx, func(gtx C) D {
		call.Add(gtx.Ops)
		return D{Size: size}
	})
}
