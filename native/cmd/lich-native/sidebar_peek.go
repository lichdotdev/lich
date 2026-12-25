package main

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// sidebarPeek is the collapsed sidebar brought out: the pointer resting on
// the rail's Sessions or Bots slides that list out over the stage, which keeps
// its width, so the terminal is not resized and nothing the agent printed
// rewraps.
type sidebarPeek struct {
	panelPeek
	slide                     dockSlide
	onSessions, onBots, panel hoverArea
	// bots is the list out, which the other button swaps at once. It is not
	// what the rail lights: that stays the screen's.
	bots bool
	// box is where the panel floats this frame, in window pixels, empty
	// while it does not.
	box image.Rectangle
}

var icExpand = icons.Lucide("panel-left-open")

// wide is whether the sidebar shows its list: open, or out from the rail.
func (s *sidebar) wide() bool { return s.open || s.peek.shown }

// shownBots is which list the panel draws: the one out from the rail, else
// the screen's.
func (s *sidebar) shownBots(m *model) bool {
	if !s.open && s.peek.slide.shown > 0 {
		return s.peek.bots
	}
	return m.botsListShown()
}

// peekDecide decides from the pointer whether the collapsed sidebar is out,
// and which list, before anything of the sidebar is laid out. bots is the
// screen's list.
func (s *sidebar) peekDecide(gtx C, bots bool) {
	p := &s.peek
	p.onSessions.read(gtx)
	p.onBots.read(gtx)
	p.panel.read(gtx)
	if s.open {
		*p = sidebarPeek{bots: bots}
		return
	}
	switch {
	case p.onSessions.over:
		p.bots = false
	case p.onBots.over:
		p.bots = true
	case !p.shown && p.slide.shown == 0:
		p.bots = bots
	}
	p.point(gtx.Now, p.onSessions.over || p.onBots.over || p.panel.over)
	// A guide pointing into the list brings it out: collapsed, its step would
	// have nothing to point at.
	tour := s.tourPoints()
	if tour {
		p.shown, p.muted = true, false
	}
	if wake := p.update(gtx.Now, tour || s.peekInUse()); !wake.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: wake})
	}
	if p.slide.at(gtx, p.shown) == 0 {
		// Not drawn, its area sends no Leave.
		p.panel = hoverArea{}
		if s.away.shown == 1 {
			s.rest()
		}
	}
}

// tourPoints is whether the running guide's step is on something the list
// holds.
func (s *sidebar) tourPoints() bool {
	if s.tour == nil || !s.tour.Active() {
		return false
	}
	anchor := s.tour.Steps[s.tour.Index()].Anchor
	return anchor == tourSession || anchor == tourNew
}

// watchLists lays the rail's hover areas over its Sessions and Bots buttons,
// at their boxes in window pixels, empty for one the rail does not show.
func (s *sidebar) watchLists(gtx C, sessions, bots image.Rectangle) {
	p := &s.peek
	for _, area := range []struct {
		h *hoverArea
		r image.Rectangle
	}{{&p.onSessions, sessions}, {&p.onBots, bots}} {
		if area.r.Empty() {
			*area.h = hoverArea{}
			continue
		}
		area.h.watch(gtx, area.r)
	}
}

// peekLayout draws the collapsed sidebar over the stage, sliding out from
// under the rail to where it stands when open, at, and as tall as the rail.
func (s *sidebar) peekLayout(gtx C, th *ui.Theme, m *model, active string, at image.Point) sidebarAction {
	p := &s.peek
	p.box = image.Rectangle{}
	share := p.slide.shown
	if s.open || share == 0 {
		return sidebarAction{}
	}
	size := image.Pt(s.boxWidth(gtx), max(gtx.Constraints.Max.Y-at.Y-gtx.Dp(gutter), 0))
	rail := gtx.Dp(appRailWidth)
	x := at.X - int((1-share)*float32(size.X+gtx.Dp(gutter)))
	p.box = image.Rect(max(x, rail), at.Y, max(x+size.X, rail), at.Y+size.Y)
	defer clip.Rect{Min: image.Pt(rail, 0), Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(x, at.Y)).Push(gtx.Ops).Pop()
	// floating over the stage, the island stands at the menus' elevation
	ui.ElevationMid.Paint(gtx, th, size, gtx.Dp(ui.RadiusIsland))
	// The panel's own area takes the pointer from the stage under it, and
	// reads it over every row it draws.
	area := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusIsland)).Push(gtx.Ops)
	event.Op(gtx.Ops, &p.panel)
	gtx.Constraints = layout.Exact(size)
	gtx.Constraints.Min.X = 0
	if share < 1 {
		// A moving panel takes no input; the slide asked for its frames.
		gtx = gtx.Disabled()
	}
	_, act := s.layout(gtx, th, m, active)
	peekEdge(gtx, th, size)
	area.Pop()
	if act.activate != "" || act.channel != "" || act.launch.kind != "" || act.worktree {
		p.dismiss()
		gtx.Execute(op.InvalidateCmd{})
	}
	return act
}

// peekInUse is whether something in the sidebar is in use, which keeps it out
// after the pointer has left: a menu, a field, a dialog, a drag.
func (s *sidebar) peekInUse() bool {
	if s.holdsKeys() || s.resize.Dragging() || s.carry.Carrying() != "" || s.sort.Dragging() != "" {
		return true
	}
	for _, m := range s.moreMenus {
		if m.Opened() {
			return true
		}
	}
	return false
}

// collapseToggle runs the header's collapse button and says how to draw it.
// Out over the stage the sidebar is collapsed already, and the same button
// keeps it open instead.
func (s *sidebar) collapseToggle(gtx C, act *sidebarAction) (*icons.Icon, string) {
	if s.header.collapse.Clicked(gtx) {
		s.setOpen(gtx, !s.open, act)
	}
	if !s.open {
		return icExpand, i18n.T("sidebar.sessionSidebar.expand")
	}
	return icCollapse, i18n.T("sidebar.sessionSidebar.collapse")
}
