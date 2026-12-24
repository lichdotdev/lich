package main

import (
	"cmp"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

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
	appRailDot     = ui.Space(2)
)

var (
	icRailAgents = icons.Lucide("messages-square")
	icRailPulls  = icons.Lucide("git-pull-request")
	icRailServer = icons.Lucide("server")
	icRailUsage  = icons.Lucide("activity")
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
}

// rail draws the app rail under the strip, into the strip's action.
func (t *topbar) rail(gtx C, th *ui.Theme, f topbarFrame, act *topbarAction) {
	defer op.Offset(image.Pt(0, gtx.Dp(topbarHeight))).Push(gtx.Ops).Pop()
	height := gtx.Constraints.Max.Y - gtx.Dp(topbarHeight) - gtx.Dp(gutter)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(appRailWidth), max(height, 0)))
	on := th.On(th.Canvas)
	t.railClicks(gtx, act)
	button := func(e railEntry) layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return t.railButton(gtx, on, e) })
	}
	gap := layout.Rigid(layout.Spacer{Height: appRailGap}.Layout)
	pulls := i18n.T(forgeKey(f.forge, "tabs.projectTabs.pullRequests", "tabs.projectTabs.mergeRequests"))
	top := []layout.FlexChild{
		button(railEntry{click: &t.agents, icon: icRailAgents, hint: i18n.T("tabs.rail.agents"), on: f.agents}),
		gap,
		layout.Rigid(func(gtx C) D {
			return t.tour.Anchor(gtx, tourPullsButton, func(gtx C) D {
				return t.railButton(gtx, on, railEntry{click: &t.pulls, icon: icRailPulls, hint: pulls, on: f.pulls})
			})
		}),
	}
	if f.project {
		services := railEntry{click: &t.services, icon: icRailServer, hint: servicesHint(f.services), on: f.servicesOpen}
		if f.services.failed > 0 || f.services.up > 0 {
			services.ink = servicesInk(on, f.services)
		}
		top = append(top, gap, button(services))
	}
	top = append(top, gap, button(railEntry{click: &t.usage, icon: icRailUsage, hint: i18n.T("usage.title"), on: f.usage}))
	extensions := railEntry{click: &t.extensions, icon: icExtension, hint: i18n.T("settings.settings.section.extensions"), on: f.extensionsOpen}
	if f.extensionUpdates {
		extensions.dot = on.Destructive
	}
	top = append(top, layout.Flexed(1, func(gtx C) D { return t.extensionList(gtx, on, f, act) }))
	foot := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return t.bellButton(gtx, th, f.pending, act) }),
		gap,
		button(extensions),
		gap,
		layout.Rigid(func(gtx C) D { return t.guidesButton(gtx, th, f.guides, act) }),
		gap,
		button(railEntry{click: &t.settings, icon: icSettings, hint: i18n.T("tabs.projectTabs.settings"), on: f.settings}),
	}
	column := layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}
	layout.Inset{Top: appRailPad, Bottom: appRailPad, Left: gutter}.Layout(gtx, func(gtx C) D {
		// The foot takes its room first and the rest is cut at it, so a low
		// window never covers it.
		return column.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				column.Layout(gtx, top...)
				return D{Size: gtx.Constraints.Max}
			}),
			gap,
			layout.Rigid(func(gtx C) D { return column.Layout(gtx, foot...) }),
		)
	})
}

// railClicks reads the screens' buttons into the strip's action.
func (t *topbar) railClicks(gtx C, act *topbarAction) {
	for _, c := range []struct {
		click *ui.Clickable
		did   *bool
	}{{&t.agents, &act.agents}, {&t.pulls, &act.pulls}, {&t.services, &act.services}, {&t.usage, &act.usage}, {&t.extensions, &act.extensions}, {&t.settings, &act.settings}} {
		if c.click.Clicked(gtx) {
			*c.did = true
		}
	}
}

func (t *topbar) railButton(gtx C, th *ui.Theme, e railEntry) D {
	tip := th.Tooltip(t.root, t.hint("rail:"+cmp.Or(e.key, e.hint)), e.hint)
	tip.Side = ui.SideRight
	return tip.Layout(gtx, func(gtx C) D { return e.click.Layout(gtx, func(gtx C) D { return railFace(gtx, th, e) }) })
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
	if e.dot.A != 0 {
		ring := gtx.Dp(ui.Space(0.5))
		side := gtx.Dp(appRailDot) + 2*ring
		at := image.Pt(size.X-gtx.Dp(ui.Space(1.5))-side, gtx.Dp(ui.Space(0.5)))
		off := op.Offset(at).Push(gtx.Ops)
		ui.Dot(gtx, th.Canvas, gtx.Metric.PxToDp(side))
		inner := op.Offset(image.Pt(ring, ring)).Push(gtx.Ops)
		ui.Dot(gtx, e.dot, appRailDot)
		inner.Pop()
		off.Pop()
	}
	return D{Size: size}
}

// guidesButton is the rail's menu of the guides, after the Welcome.
func (t *topbar) guidesButton(gtx C, th *ui.Theme, guides []guideItem, act *topbarAction) D {
	entries := append([]ui.MenuEntry{
		{Label: i18n.T("tabs.mainMenu.welcome"), Icon: icWelcome, OnClick: func() { act.welcome = true }},
		{Kind: ui.MenuSeparator},
	}, guideEntries(guides, act)...)
	on := th.On(th.Canvas)
	return t.tour.Anchor(gtx, tourMenu, func(gtx C) D {
		menu := th.DropdownMenu(t.root, &t.menu, entries)
		menu.MinWidth = mainMenuMinWidth
		return menu.Layout(gtx, func(gtx C) D {
			return t.railButton(gtx, on, railEntry{click: &t.menuOpen, icon: icWelcome, hint: i18n.T("tabs.mainMenu.guides"), on: t.menu.Opened()})
		})
	})
}
