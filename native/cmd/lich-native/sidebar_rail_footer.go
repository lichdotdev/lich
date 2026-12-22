package main

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// railPanelWidth is the width of a panel off the rail: the open footer's, so
// a row reads the same in both.
const railPanelWidth unit.Dp = 256

// railFooter is the rail's New, which heads it, and its last buttons: the
// filter, which the open sidebar's header holds, then its foot's account,
// with the same panel.
type railFooter struct {
	newMenu ui.MenuState
	add     ui.Clickable // New's hover; the menu takes the press
	search  ui.Clickable
	profile ui.Clickable
}

func (r *sidebarRail) holdsKeys() bool {
	return r.foot.newMenu.Opened()
}

// header lays New out, white, with a project on screen.
func (r *sidebarRail) header(gtx C, th *ui.Theme, s *sidebar, m *model, act *sidebarAction) D {
	if _, ok := m.project(); !ok {
		return D{}
	}
	s.launchProviders, s.defaultKind = m.launchProviders(), m.newSessionKind()
	return th.DropdownMenu(s.root, &r.foot.newMenu, s.newEntries(act)).Layout(gtx, func(gtx C) D {
		tip := th.Tooltip(s.root, s.hint("rail:new"), i18n.T("sidebar.sessionSidebar.newSession"))
		tip.Side = ui.SideRight
		return tip.Layout(gtx, sideButton{click: &r.foot.add, icon: icPlus, fill: th.Primary, ink: th.PrimaryForeground, morph: &s.morph, glyph: glyphNew}.layout(th))
	})
}

// footer lays the rail's footer out with a project on screen, the account
// when the open foot shows its row.
func (r *sidebarRail) footer(gtx C, th *ui.Theme, s *sidebar, m *model, act *sidebarAction) D {
	if _, ok := m.project(); !ok {
		return D{}
	}
	if r.foot.search.Clicked(gtx) {
		s.setOpen(gtx, true, act)
		s.header.seek()
	}
	children := []layout.FlexChild{
		ui.VGap(2),
		layout.Rigid(r.button(th, s, &r.foot.search, icSearch, i18n.T("sidebar.sessionSidebar.filter"), "")),
	}
	if a, ok := s.profile.account(m); ok {
		children = append(children, layout.Rigid(func(gtx C) D { return r.profileButton(gtx, th, s, m, a, act) }))
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

// railFill is a rail button's fill: accent while its popup is open, the
// rail's hover while hovered.
func railFill(th *ui.Theme, open, hovered bool) color.NRGBA {
	switch {
	case open:
		return th.Accent
	case hovered:
		return th.Over(ui.Alpha(th.Accent, railHoverFill))
	}
	return th.Surface
}

// profileButton is the account row's avatar, or its provider's glyph with no
// profiles, opening the panel the row opens.
func (r *sidebarRail) profileButton(gtx C, th *ui.Theme, s *sidebar, m *model, a sidebarAccount, act *sidebarAction) D {
	f := a.profile
	name := a.plan.Name
	if f.book != nil {
		name = f.book.nameOf(f.choice.shown)
	}
	tip := th.Tooltip(s.root, s.hint("rail:profile"), name)
	tip.Side = ui.SideRight
	panel := s.profile.dropdown(th, s.root, m, a, act, railPanelWidth)
	return tip.Layout(gtx, func(gtx C) D {
		return panel.Layout(gtx, func(gtx C) D {
			return r.foot.profile.Layout(gtx, func(gtx C) D {
				bg := railFill(th, s.profile.panel.Opened(), r.foot.profile.Hovered())
				on := th.On(bg)
				return sideFace(gtx, gtx.Dp(railRow), bg, func(gtx C) D {
					if f.book == nil {
						return providerIcon(a.kind).Layout(gtx, ui.Space(4), on.MutedForeground)
					}
					return profileAvatar(gtx, on, f.book.look(f.choice.shown), ui.Space(4))
				})
			})
		})
	})
}
