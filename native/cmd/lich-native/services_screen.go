package main

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// servicesListWidth is the Services screen's list column; the console takes
// the rest.
const servicesListWidth unit.Dp = 320

// serviceLineHeight holds a service's two lines: its name over its command.
var serviceLineHeight = ui.Space(12)

// servicesScreen is the Services screen's own state: its header's buttons and
// its list's rows, each with its menus and its address.
type servicesScreen struct {
	startAll, stopAll, add ui.Clickable
	list                   widget.List
	rows, mores, urls      map[string]*ui.Clickable
	menus, moreMenus       map[string]*ui.MenuState
}

func newServicesScreen() servicesScreen {
	s := servicesScreen{
		rows: map[string]*ui.Clickable{}, mores: map[string]*ui.Clickable{}, urls: map[string]*ui.Clickable{},
		menus: map[string]*ui.MenuState{}, moreMenus: map[string]*ui.MenuState{},
	}
	s.list.Axis = layout.Vertical
	return s
}

// servicesIsland is the Services screen on the stage: its header, then the
// project's services beside the console of the one picked, or the empty
// notice while the project has none.
func (u *window) servicesIsland(gtx C, v stageView) error {
	p, ok := u.model.project()
	if !ok {
		return nil
	}
	th := u.theme.On(u.theme.Sidebar)
	if !th.Overlays.Open() && u.terminalTakesKeys(gtx) && escapePressed(gtx) {
		u.model.closeServices()
		u.model.invalidate()
	}
	list := u.model.services.of(p.ID)
	if !v.hasService && len(list) > 0 {
		u.model.openConsole(list[0].ID)
		v.console, v.hasService = list[0], true
	}
	var act sidebarAction
	var err error
	layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return u.services.header(gtx, th, p.ID, tallyServices(list), &act) }),
			ui.VGap(2),
			layout.Flexed(1, func(gtx C) D {
				if len(list) == 0 {
					return u.services.empty(gtx, th, p.ID, &act)
				}
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(servicesListWidth), gtx.Constraints.Max.Y))
						return u.services.rowList(gtx, th, &u.root, list, v.console.ID, u.settings.openExternal, &act)
					}),
					ui.Gap(2),
					layout.Flexed(1, func(gtx C) D {
						err = u.consolePanel(gtx, v.console)
						return D{Size: gtx.Constraints.Max}
					}),
				)
			}),
		)
	})
	u.applyService(act.service)
	return err
}

// consolePanel is the picked service's console on a rounded panel of the
// terminal's own background.
func (u *window) consolePanel(gtx C, v backend.Service) error {
	size := gtx.Constraints.Max
	r := gtx.Dp(ui.RadiusLG)
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	fill := u.terms.backgroundOf(v.Terminal)
	if fill.A == 0 {
		fill = u.theme.Sidebar
	}
	paint.Fill(gtx.Ops, fill)
	on := u.theme.On(fill)
	defer ui.IslandBorder(gtx, size, r, on.Over(on.Border))
	gtx.Constraints.Min = size
	return u.consoleIsland(gtx, v, size.X)
}

// header is the screen's first line: its title and how its services stand,
// then what can be done to all of them and New service.
func (s *servicesScreen) header(gtx C, th *ui.Theme, projectID string, t servicesTally, act *sidebarAction) D {
	switch {
	case s.startAll.Clicked(gtx):
		act.service = serviceRequest{op: serviceStartAll, project: projectID}
	case s.stopAll.Clicked(gtx):
		act.service = serviceRequest{op: serviceStopAll, project: projectID}
	case s.add.Clicked(gtx):
		act.service = serviceRequest{op: serviceAdd, project: projectID}
	}
	button := func(click *ui.Clickable, text string, variant ui.Variant) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			b := th.Button(click, text)
			b.Variant, b.Size = variant, ui.SizeSM
			return b.Layout(gtx)
		})
	}
	children := []layout.FlexChild{
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextSM, i18n.T("sidebar.services.title")).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return servicesCounts(gtx, th, t) }),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, gtx.Dp(ui.Space(8)))} }),
	}
	for _, op := range allServicesOps(t) {
		click, text := &s.startAll, i18n.T("sidebar.services.startAll")
		if op == serviceStopAll {
			click, text = &s.stopAll, i18n.T("sidebar.services.stopAll")
		}
		children = append(children, button(click, text, ui.VariantGhost), ui.Gap(1))
	}
	children = append(children, ui.Gap(1), button(&s.add, i18n.T("sidebar.services.newService"), ui.VariantSecondary))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// servicesCounts is how many services run and how many failed, each in its
// tone; nothing while none does either.
func servicesCounts(gtx C, th *ui.Theme, t servicesTally) D {
	var children []layout.FlexChild
	if t.up > 0 {
		text := i18n.T("sidebar.services.screen.running", i18n.Args{"count": t.up})
		children = append(children, layout.Rigid(th.Text(ui.TextXS, text).In(th.TonePass).Layout))
	}
	if t.failed > 0 {
		if len(children) > 0 {
			children = append(children, layout.Rigid(th.Text(ui.TextXS, " · ").Muted().Layout))
		}
		text := i18n.T("sidebar.services.screen.failed", i18n.Args{"count": t.failed})
		children = append(children, layout.Rigid(th.Text(ui.TextXS, text).In(th.Destructive).Layout))
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
}

// empty is the screen of a project with no service: what one is, and New
// service.
func (s *servicesScreen) empty(gtx C, th *ui.Theme, projectID string, act *sidebarAction) D {
	if s.add.Clicked(gtx) {
		act.service = serviceRequest{op: serviceAdd, project: projectID}
	}
	b := th.Button(&s.add, i18n.T("sidebar.services.newService"))
	b.Icon, b.Variant, b.Size = icPlus, ui.VariantSecondary, ui.SizeSM
	return th.EmptyState(icServices, i18n.T("sidebar.services.screen.emptyTitle"), i18n.T("sidebar.services.screen.emptyBody"), b.Layout).Layout(gtx)
}

func (s *servicesScreen) rowList(gtx C, th *ui.Theme, root *ui.Root, list []backend.Service, shown string, open func(string), act *sidebarAction) D {
	rows := th.ScrollArea(&s.list)
	rows.AnchorStrategy = material.Overlay
	return rows.Layout(gtx, len(list), func(gtx C, i int) D {
		return s.row(gtx, th, root, list[i], list[i].ID == shown, open, act)
	})
}

// row is one service on two lines: its glyph in its state's tone, the name,
// how long it has run or how it failed, and the corner's …; under them the
// command and, once it printed one, the address it listens on, which opens in
// the browser. A click shows its console; its actions are its menu.
func (s *servicesScreen) row(gtx C, th *ui.Theme, root *ui.Root, v backend.Service, shown bool, open func(string), act *sidebarAction) D {
	click, more, link := clickable(s.rows, v.ID), clickable(s.mores, v.ID), clickable(s.urls, v.ID)
	if link.Clicked(gtx) {
		open(v.URL)
	} else if click.Clicked(gtx) && !more.Hovered() {
		act.service = serviceRequest{op: serviceShow, id: v.ID}
	}
	moreMenu := menuOf(s.moreMenus, v.ID)
	entries := func() []ui.MenuEntry { return serviceMenu(v, act) }
	lit := click.Hovered() || moreMenu.Opened()
	fill := cardLayer(th, "", shown, lit)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return th.ContextMenuLazy(root, menuOf(s.menus, v.ID), entries).Layout(gtx, func(gtx C) D {
		return click.Layout(gtx, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusLG) },
				func(gtx C) D {
					on := th.On(th.Over(fill))
					h := gtx.Dp(serviceLineHeight)
					gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
					return treeRowInset.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								side := gtx.Dp(2 * sessionTreeRingR)
								gtx.Constraints = layout.Exact(image.Pt(side, side))
								return ui.CenteredIcon(gtx, icServiceOutput, 13, serviceGlyphInk(on, v))
							}),
							ui.Gap(1.5),
							layout.Flexed(1, func(gtx C) D {
								// Held at the row's height the two lines would start at its top.
								gtx.Constraints.Min.Y = 0
								return serviceLines(gtx, on, v, link)
							}),
							ui.Gap(1),
							layout.Rigid(func(gtx C) D { return serviceCorner(gtx, on, root, v, more, moreMenu, lit, entries) }),
						)
					})
				},
			)
		})
	})
}

// serviceLines is a row's two lines: the name and its readout, then the
// command and the address.
func serviceLines(gtx C, th *ui.Theme, v backend.Service, link *ui.Clickable) D {
	name := th.Text(ui.TextSM, v.Name).Weight(font.Medium).Truncated()
	if !serviceUp(v) && v.State != api.ServiceFailed {
		name = name.Muted()
	}
	command := th.Text(ui.TextXS, v.Command).Mono().Muted().Truncated()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, name.Layout),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D { return serviceReadout(gtx, th, v) }),
			)
		}),
		ui.VGap(0.5),
		layout.Rigid(func(gtx C) D {
			children := []layout.FlexChild{layout.Flexed(1, command.Layout)}
			if v.URL != "" {
				children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D { return serviceAddress(gtx, th, v.URL, link) }))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		}),
	)
}

// serviceAddress is the address a service listens on, without its scheme or
// a bare trailing slash, in Foreground under the pointer.
func serviceAddress(gtx C, th *ui.Theme, url string, link *ui.Clickable) D {
	text := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"), "/")
	return link.Layout(gtx, func(gtx C) D {
		l := th.Text(ui.TextXS, text).Muted()
		if link.Hovered() {
			l = l.In(th.Foreground)
		}
		return l.Layout(gtx)
	})
}

// servicesOnScreen is whether the Services screen is what the stage shows,
// no other screen covering it.
func (u *window) servicesOnScreen(v stageView) bool {
	return v.hasConsole && !u.pulls.open && !u.settings.open && !u.extension.open && !u.usageView.open
}

// toggleServices is the rail's Services button: it closes the screen while
// it is on screen, and otherwise puts it there over whatever covered it.
func (u *window) toggleServices() {
	p, ok := u.model.project()
	if !ok {
		return
	}
	if u.model.servicesShown() && !u.pulls.open && !u.settings.open && !u.extension.open && !u.usageView.open {
		u.model.closeServices()
	} else {
		u.settings.hide()
		u.pulls.hide()
		u.extension.hide()
		u.usageView.hide()
		u.model.openServices(p.ID)
	}
	u.model.invalidate()
}
