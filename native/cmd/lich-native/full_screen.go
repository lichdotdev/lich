package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/ui"
)

// fullScreen is whether a screen of the app rail has the window under the
// tabs to itself, the sidebar off it. Changes keeps the sidebar, being the
// session's.
func (u *window) fullScreen() bool {
	if u.git != nil && u.git.open {
		return false
	}
	_, project := u.model.project()
	// A dropped server's cover takes Pulls' place, with the sidebar beside it
	// as over the sessions.
	if project && u.pulls != nil && u.pulls.open {
		if _, away := detachedTab(u.model.projectTabs()); !away {
			return true
		}
	}
	// Home shows no Services, left on as the last project closed.
	services := project && u.model.servicesShown() && !u.pulls.open
	return u.viewer.open || u.settings.open || u.extension.open || u.usageView.open || services
}

// stageCovered is whether something has taken the sessions' stage: a screen of
// the app rail, Changes, or an extension's panel grown over it. Services and
// channels are not covers but what the stage holds: a caller adds its own.
func (u *window) stageCovered() bool {
	return u.viewer.open || u.settings.open || u.pulls.open || u.usageView.open || u.extension.open ||
		u.git != nil && u.git.open || u.extPanel != nil && u.extPanel.covers
}

// hasSidebar is whether the session on screen is in sight, its card and all.
func (u *window) hasSidebar() bool { return !u.fullScreen() }

// leaveFullScreen brings the sessions back for an action that leads to one.
// Changes, which keeps the sidebar, stays.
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
// place: a peek or a morph would draw over the screen, and a focused filter or
// a menu open in it would keep the keyboard off it for good, since only the
// sidebar draws them. Its dialogs are the window's, and stay.
func (s *sidebar) leave() {
	s.peek, s.morph.phase, s.header.searchFocused = sidebarPeek{}, morphIdle, false
	clear(s.menus)
	clear(s.moreMenus)
	s.header.status.Close()
	s.header.newMenu, s.rail.foot.newMenu = ui.MenuState{}, ui.MenuState{}
	s.profile.panel.Close()
	for _, b := range s.blocks {
		b.options, b.context = ui.MenuState{}, ui.MenuState{}
	}
}
