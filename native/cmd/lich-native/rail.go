package main

import (
	"cmp"
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The app rail's geometry, from the gockup's "DS" frame: a column on the
// canvas left of the sidebar, its buttons a gutter in from the window's edge
// and ending where the gutter before the sidebar begins.
var (
	appRailWidth   = gutter + appRailButtonW
	appRailButtonW = ui.Space(8)
	appRailGap     = ui.Space(1.5)
	appRailPad     = ui.Space(2)
	appRailIcon    = ui.Space(4)
	appRailDot     = ui.Space(1.5)
	// The dot's distance from its button's right and top, its centre 8 right of
	// and 8 above the glyph's: the button is wider than it is tall.
	appRailDotRight = unit.Dp(5)
	appRailDotTop   = unit.Dp(3)
	// The news dot and its distance from the same corner.
	appRailNewsDot   = unit.Dp(5)
	appRailNewsInset = unit.Dp(3)
)

var (
	icRailSessions = icons.Lucide("messages-square")
	icRailPulls    = icons.Lucide("git-pull-request")
	icRailServer   = icons.Lucide("server")
	icRailUsage    = icons.Lucide("activity")
	icRailMarket   = icons.Lucide("store")
)

// railEntry is one rail button: what it shows, whether its screen is open,
// an ink that reports a state, and a dot, both zero for none. key tells apart
// the entries whose hint is not lich's own.
type railEntry struct {
	click    *ui.Clickable
	icon     icons.Glyph
	key      string
	hint     string
	on       bool
	ink, dot color.NRGBA
	// news is something not seen behind the button, a smaller dot in the text's
	// color where no dot says more.
	news bool
	// bare is a button with no hint of its own: what the pointer brings out
	// says more.
	bare bool
}

// rail draws the app rail under the strip, into the strip's action: two groups
// of the person's arranging, and the ⋯ menu for what the height cannot hold.
func (t *topbar) rail(gtx C, th *ui.Theme, f topbarFrame, act *topbarAction) {
	defer op.Offset(image.Pt(0, gtx.Dp(topbarHeight))).Push(gtx.Ops).Pop()
	height := gtx.Constraints.Max.Y - gtx.Dp(topbarHeight) - gtx.Dp(gutter)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(appRailWidth), max(height, 0)))
	on := th.On(th.Canvas)
	a := &t.arrange
	items, ext := t.railScreens(on, f)
	// In memory alone: a window writes the order only when the person arranges
	// it, never over what another window has stored since.
	a.layout, _ = a.layout.adopt(ext)
	t.railInput(gtx, items, ext, act)

	size := gtx.Constraints.Max
	top, foot, menu := t.railSplit(gtx, items, ext)
	pad, row, step := gtx.Dp(appRailPad), gtx.Dp(ui.RowHeight), gtx.Dp(ui.RowHeight)+gtx.Dp(appRailGap)
	left, width := gtx.Dp(gutter), gtx.Dp(appRailButtonW)

	// Read ahead of the ⋯ menu, which would take the Escape meant for the
	// right-click menu over it, and drawn after, over it.
	m := op.Record(gtx.Ops)
	t.railContextMenu(gtx, th, items, ext, act)
	context := m.Stop()

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.tag)
	at := func(y int, w layout.Widget) {
		defer op.Offset(image.Pt(left, y)).Push(gtx.Ops).Pop()
		w(gtx)
	}
	place := func(id string, y int) {
		a.spots = append(a.spots, railSpot{id: id, box: image.Rect(left, y, left+width, y+row)})
		at(y, func(gtx C) D { return t.railSlot(gtx, th, f, items[id], act) })
	}
	for i, id := range top {
		place(id, pad+i*step)
	}
	if len(menu) > 0 {
		y := a.topEnd
		a.more = image.Rect(left, y, left+width, y+row)
		a.topEnd += step
		at(y, func(gtx C) D { return t.moreButton(gtx, th, f, items, menu, act) })
	}
	for j, id := range foot {
		place(id, a.footStart+j*step)
	}
	area.Pop()

	context.Add(gtx.Ops)
	t.railGhost(gtx, on, items)
}

// railSplit is what a rail this tall shows of each group and what its menu
// lists, kept for the reading of the next frame's input.
func (t *topbar) railSplit(gtx C, items map[string]railScreen, ext []string) (top, foot, menu []string) {
	a := &t.arrange
	size := gtx.Constraints.Max
	pad, step := gtx.Dp(appRailPad), gtx.Dp(ui.RowHeight)+gtx.Dp(appRailGap)
	pin, slots := t.tourPin(), (size.Y-2*pad+gtx.Dp(appRailGap))/step
	top, foot = a.current().shown(ext, t.railKeeps(items, pin))
	top, foot, menu = railFit(top, foot, slots, pin)
	a.rows, a.ext, a.spots, a.more, a.size, a.slots = menu, ext, a.spots[:0], image.Rectangle{}, size, slots
	a.topEnd, a.footStart = pad+len(top)*step, size.Y-pad-len(foot)*step+gtx.Dp(appRailGap)
	if len(menu) == 0 {
		a.panel.Close()
	}
	// A closed menu opens with no row lit, however it is opened.
	if !a.panel.Opened() {
		a.highlight, a.hovered = -1, ""
	}
	return top, foot, menu
}

// railSlot is one screen's place on the rail: its button, or the dashed slot
// it would land in while it is dragged.
func (t *topbar) railSlot(gtx C, th *ui.Theme, f topbarFrame, it railScreen, act *topbarAction) D {
	size := image.Pt(gtx.Dp(appRailButtonW), gtx.Dp(ui.RowHeight))
	gtx.Constraints = layout.Exact(size)
	on := th.On(th.Canvas)
	if t.arrange.dragging(it.id) {
		ui.DashedBorder(gtx, size, gtx.Dp(ui.RadiusMenu), on.Dim(), railDash, railDash)
		return D{Size: size}
	}
	switch it.id {
	case railBell:
		return t.bellButton(gtx, th, f.pending, act)
	case railGuides:
		return t.guidesButton(gtx, th, f.guides, act)
	}
	button := func(gtx C) D {
		e := it.railEntry
		e.click = t.railClick(it.id)
		return t.railButton(gtx, on, e)
	}
	if it.id == railPulls {
		return t.tour.Anchor(gtx, tourPullsButton, button)
	}
	return button(gtx)
}

func (t *topbar) railButton(gtx C, th *ui.Theme, e railEntry) D {
	face := func(gtx C) D { return e.click.Layout(gtx, func(gtx C) D { return railFace(gtx, th, e) }) }
	if e.bare {
		return face(gtx)
	}
	tip := th.Tooltip(t.root, t.hint("rail:"+cmp.Or(e.key, e.hint)), e.hint)
	tip.Side = ui.SideRight
	return tip.Layout(gtx, face)
}

// railFace is a rail button's box: filled while its screen or popup is open.
func railFace(gtx C, th *ui.Theme, e railEntry) D {
	size := image.Pt(gtx.Dp(appRailButtonW), gtx.Dp(ui.RowHeight))
	gtx.Constraints = layout.Exact(size)
	bg, fg := th.Surface, th.MutedForeground
	switch {
	case e.on:
		bg, fg = th.Over(th.Accent), th.Foreground
		ui.Fill(gtx, bg, ui.RadiusXL)
	case e.click.Hovered():
		bg, fg = th.Over(ui.Alpha(th.Accent, ui.GhostHoverFill)), th.Foreground
		ui.Fill(gtx, bg, ui.RadiusXL)
	}
	if e.ink.A != 0 {
		fg = e.ink
	}
	layout.Center.Layout(gtx, func(gtx C) D { return e.icon.Layout(gtx, appRailIcon, fg) })
	switch {
	case e.dot.A != 0:
		cornerDot(gtx, e.dot, appRailDot, appRailDotRight, appRailDotTop)
	case e.news:
		cornerDot(gtx, th.Foreground, appRailNewsDot, appRailNewsInset, appRailNewsInset)
	}
	return D{Size: size}
}

// cornerDot is a dot inset from the top right of the button gtx is exactly.
func cornerDot(gtx C, c color.NRGBA, side, right, top unit.Dp) {
	defer op.Offset(image.Pt(gtx.Constraints.Max.X-gtx.Dp(right)-gtx.Dp(side), gtx.Dp(top))).Push(gtx.Ops).Pop()
	ui.Dot(gtx, c, side)
}

// guidesButton is the rail's button for the guides' menu.
func (t *topbar) guidesButton(gtx C, th *ui.Theme, guides []guideItem, act *topbarAction) D {
	on := th.On(th.Canvas)
	return t.tour.Anchor(gtx, tourMenu, func(gtx C) D {
		return t.guidesMenu(gtx, th, guides, act, func(gtx C) D {
			return t.railButton(gtx, on, railEntry{click: &t.menuOpen, icon: icWelcome, hint: i18n.T("tabs.mainMenu.guides"), on: t.menu.Opened()})
		})
	})
}

// guidesMenu is the guides, after the Welcome, opened from trigger.
func (t *topbar) guidesMenu(gtx C, th *ui.Theme, guides []guideItem, act *topbarAction, trigger layout.Widget) D {
	entries := append([]ui.MenuEntry{
		{Label: i18n.T("tabs.mainMenu.welcome"), Icon: icWelcome, OnClick: func() { act.welcome = true }},
		{Kind: ui.MenuSeparator},
	}, guideEntries(guides, act)...)
	menu := th.DropdownMenu(t.root, &t.menu, entries)
	menu.MinWidth = mainMenuMinWidth
	return menu.Layout(gtx, trigger)
}
