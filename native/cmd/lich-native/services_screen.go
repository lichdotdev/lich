package main

import (
	"image"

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
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The Services screen's list column, and the most of a narrow body it takes,
// so the console's head keeps room for its buttons.
const (
	servicesListWidth unit.Dp = 240
	servicesListShare         = 0.4
)

// servicesScreen is the Services screen's own state: its header's buttons and
// its list's rows, each with its menus.
type servicesScreen struct {
	startAll, stopAll, add ui.Clickable
	list                   widget.List
	rows, mores            map[string]*ui.Clickable
	menus, moreMenus       map[string]*ui.MenuState
}

func newServicesScreen() servicesScreen {
	s := servicesScreen{
		rows: map[string]*ui.Clickable{}, mores: map[string]*ui.Clickable{},
		menus: map[string]*ui.MenuState{}, moreMenus: map[string]*ui.MenuState{},
	}
	s.list.Axis = layout.Vertical
	return s
}

// servicesIsland is the Services screen on the stage: the project's services
// and the console of the one picked as two islands, or on one island where
// both do not fit and while the project has none.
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
	if u.servicesSplit(gtx) {
		err := u.servicesIslands(gtx, p.ID, list, v.console, &act)
		u.applyService(act.service)
		return err
	}
	var err error
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.services.header(gtx, th, p.ID, tallyServices(list), &act) }),
		layout.Flexed(1, func(gtx C) D {
			if len(list) == 0 {
				// The empty screen centres in the island, so it leaves under it
				// what the header takes over it.
				inset := layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.ScreenHeaderHeight + 2*ui.Space(2)}
				return inset.Layout(gtx, func(gtx C) D { return u.services.empty(gtx, th, p.ID, &act) })
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					width := min(gtx.Dp(servicesListWidth), int(float32(gtx.Constraints.Max.X)*servicesListShare))
					gtx.Constraints = layout.Exact(image.Pt(width, gtx.Constraints.Max.Y))
					inset := layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}
					return inset.Layout(gtx, func(gtx C) D {
						return u.services.rowList(gtx, th, &u.root, list, v.console.ID, &act)
					})
				}),
				layout.Rigid(func(gtx C) D {
					line := image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y)
					paint.FillShape(gtx.Ops, th.Over(th.Border), clip.Rect{Max: line}.Op())
					return D{Size: line}
				}),
				layout.Flexed(1, func(gtx C) D {
					err = u.consolePanel(gtx, v.console)
					return D{Size: gtx.Constraints.Max}
				}),
			)
		}),
	)
	u.applyService(act.service)
	return err
}

// header is the first line of the screen on one island: its title, then what
// can be done to all the services and New service.
func (s *servicesScreen) header(gtx C, th *ui.Theme, projectID string, t servicesTally, act *sidebarAction) D {
	s.headerClicks(gtx, projectID, act)
	children := []layout.FlexChild{
		ui.FlexSpace(),
	}
	for _, b := range s.allButtons(th, t) {
		children = append(children, b, ui.Gap(2))
	}
	// With no service, New service is the empty screen's.
	if t.total > 0 {
		children = append(children, s.newButton(th))
	}
	return th.ScreenHeader(gtx, i18n.T("sidebar.services.title"), children...)
}

func (s *servicesScreen) headerClicks(gtx C, projectID string, act *sidebarAction) {
	switch {
	case s.startAll.Clicked(gtx):
		act.service = serviceRequest{op: serviceStartAll, project: projectID}
	case s.stopAll.Clicked(gtx):
		act.service = serviceRequest{op: serviceStopAll, project: projectID}
	case s.add.Clicked(gtx):
		act.service = serviceRequest{op: serviceAdd, project: projectID}
	}
}

// allButtons are Start all and Stop all, each while it has something to do.
func (s *servicesScreen) allButtons(th *ui.Theme, t servicesTally) []layout.FlexChild {
	var buttons []layout.FlexChild
	for _, op := range allServicesOps(t) {
		click, text := &s.startAll, i18n.T("sidebar.services.startAll")
		if op == serviceStopAll {
			click, text = &s.stopAll, i18n.T("sidebar.services.stopAll")
		}
		buttons = append(buttons, serviceHeaderButton(th, click, text, nil, ui.VariantGhost))
	}
	return buttons
}

func (s *servicesScreen) newButton(th *ui.Theme) layout.FlexChild {
	return serviceHeaderButton(th, &s.add, i18n.T("sidebar.services.newService"), icPlus, ui.VariantSecondary)
}

func serviceHeaderButton(th *ui.Theme, click *ui.Clickable, text string, icon *icons.Icon, variant ui.Variant) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		b := th.Button(click, text)
		b.Icon, b.Variant, b.Size = icon, variant, ui.SizeSM
		return b.Layout(gtx)
	})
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

func (s *servicesScreen) rowList(gtx C, th *ui.Theme, root *ui.Root, list []backend.Service, shown string, act *sidebarAction) D {
	rows := th.ScrollArea(&s.list)
	rows.AnchorStrategy = material.Overlay
	return rows.Layout(gtx, len(list), func(gtx C, i int) D {
		var gap layout.Inset
		if i > 0 {
			gap.Top = ui.Space(0.5)
		}
		return gap.Layout(gtx, func(gtx C) D {
			return s.row(gtx, th, root, list[i], list[i].ID == shown, act)
		})
	})
}

// row is one service: its glyph in its state's tone, the name, and at the end
// its port or how it failed, which the … takes the place of under the
// pointer. A click shows it beside the list; its actions are its menu.
func (s *servicesScreen) row(gtx C, th *ui.Theme, root *ui.Root, v backend.Service, shown bool, act *sidebarAction) D {
	click, more := clickable(s.rows, v.ID), clickable(s.mores, v.ID)
	if click.Clicked(gtx) && !more.Hovered() {
		act.service = serviceRequest{op: serviceShow, id: v.ID}
	}
	moreMenu := menuOf(s.moreMenus, v.ID)
	entries := func() []ui.MenuEntry { return serviceMenu(v, act) }
	lit := click.Hovered() || moreMenu.Opened()
	return th.ContextMenuLazy(root, menuOf(s.menus, v.ID), entries).Layout(gtx, func(gtx C) D {
		return th.NavRow(gtx, click, shown, ui.RowHeight, rowInset, func(gtx C, on *ui.Theme) D {
			name := on.Text(ui.TextSM, v.Name).Truncated()
			// The row being read keeps the full ink, down or not.
			switch {
			case shown:
			case !serviceUp(v) && v.State != api.ServiceFailed:
				name = name.Muted()
			default:
				name = name.In(on.Soft())
			}
			children := []layout.FlexChild{
				layout.Rigid(func(gtx C) D {
					side := gtx.Dp(ui.Space(3.5))
					gtx.Constraints = layout.Exact(image.Pt(side, side))
					return ui.CenteredIcon(gtx, icServiceOutput, ui.Space(3.5), serviceGlyphInk(on, v))
				}),
				ui.Gap(2),
				layout.Flexed(1, name.Layout),
			}
			end := func(gtx C) D { return serviceReadout(gtx, on, v) }
			if lit || v.State == api.ServiceStopping {
				end = func(gtx C) D { return serviceCorner(gtx, on, root, v, more, moreMenu, lit, entries) }
			}
			children = append(children, ui.Gap(2), layout.Rigid(end))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

// servicesOnScreen is whether the Services screen is what the stage shows,
// no other screen covering it.
func (u *window) servicesOnScreen(v stageView) bool {
	return v.hasConsole && !u.stageCovered()
}

// toggleServices is the rail's Services button: it closes the screen while
// it is on screen, and otherwise puts it there over whatever covered it.
func (u *window) toggleServices() {
	p, ok := u.model.project()
	if !ok {
		return
	}
	if u.model.servicesShown() && !u.stageCovered() {
		u.model.closeServices()
	} else {
		u.uncoverStage()
		u.model.openServices(p.ID)
	}
	u.model.invalidate()
}
