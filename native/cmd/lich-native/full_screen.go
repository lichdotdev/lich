package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// fullScreen is whether a screen of the app rail has the window under the
// tabs to itself, the sidebar off it. Changes keeps the sidebar, being the
// session's, and Pulls keeps it until its own layout takes the window.
func (u *window) fullScreen() bool {
	if u.git != nil && u.git.open {
		return false
	}
	return u.settings.open || u.extension.open || u.usageView.open || u.model.servicesShown() && !u.pulls.open
}

// hasSidebar is whether the session on screen is in sight, its card and all.
func (u *window) hasSidebar() bool { return !u.fullScreen() }

// leaveFullScreen brings the sessions back for an action that leads to one.
// Pulls and Changes, which keep the sidebar, stay.
func (u *window) leaveFullScreen() {
	if u.fullScreen() {
		u.showAgents()
	}
}

// sidebarColumn lays the sidebar out and answers the stage's left edge. A
// full screen slides it out under the app rail, in the collapse's own time,
// and leaving brings it back.
func (u *window) sidebarColumn(gtx C, v stageView) (int, sidebarAction) {
	s := u.sidebar
	full := u.fullScreen()
	gone := s.away.at(gtx, full)
	bare := gtx.Dp(appRailWidth + gutter)
	if full {
		s.leave()
	}
	if gone == 1 {
		return bare, sidebarAction{}
	}
	column := gtx
	column.Constraints.Min = image.Point{}
	shift := 0
	if gone > 0 {
		beside := bare + s.boxWidth(gtx, s.open) + gtx.Dp(gutter)
		shift = lerpInt(beside, bare, gone) - beside
		defer clip.Rect{Min: image.Pt(gtx.Dp(appRailWidth), 0), Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		defer op.Offset(image.Pt(shift, 0)).Push(gtx.Ops).Pop()
		column = column.Disabled()
	}
	var act sidebarAction
	d := layout.Inset{Left: appRailWidth + gutter, Right: gutter, Bottom: gutter}.Layout(column, func(gtx C) D {
		d, a := s.layout(gtx, u.theme, u.model, sidebarActive(v))
		act = a
		return d
	})
	return d.Size.X + shift, act
}

// leave puts down what the sidebar was doing as a full screen takes its
// place: a peek or a morph would draw over the screen, and a filter left
// focused would keep the keyboard off it.
func (s *sidebar) leave() {
	s.peek, s.morph.phase, s.header.searchFocused = sidebarPeek{}, morphIdle, false
}
