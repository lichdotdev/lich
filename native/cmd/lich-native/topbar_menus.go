package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// recentLimit is OpenProjectMenu's MENU_LIMIT: what fits above the picker
// entry without turning the menu into a second project list.
const recentLimit = 5

// menuWidth is the project menu's w-72, bellWidth the notifications' w-80.
var menuWidth, bellWidth = ui.Space(72), ui.Space(80)

var (
	icFolderPlain = icons.Lucide("folder")
	icFolderGone  = icons.Lucide("folder-x")
	icFolderOpen  = icons.Lucide("folder-open")
)

// openMenu is OpenProjectMenu: the projects closed earlier, newest first,
// above the directory picker, then the saved servers and Add server.
type openMenu struct {
	popover ui.DropdownPanelState
	plus    ui.Clickable
	folder  ui.Clickable
	rows    []ui.Clickable
	servers []ui.Clickable
	add     ui.Clickable
	addTip  ui.Tooltip

	// closed is the window's store of closed projects, shared with the
	// command palette; remotes its store of servers.
	closed  *closedProjects
	remotes *serverStore
	// shotOpen opens the menu on the next frame, for -servers-shot.
	shotOpen bool
}

// snapshot is the menu's page of the closed projects and which of their
// directories are gone.
func (o *openMenu) snapshot() ([]backend.RecentProject, map[string]bool) {
	if o.closed == nil {
		return nil, nil
	}
	answer := o.closed.read("")
	return answer.rows[:min(len(answer.rows), recentLimit)], answer.missing
}

func (o *openMenu) savedServers() []backend.Server {
	if o.remotes == nil {
		return nil
	}
	return o.remotes.all()
}

// openButton is the "+" right after the last tab, where the tour opens a
// project.
func (t *topbar) openButton(gtx C, th *ui.Theme, act *topbarAction) D {
	return t.tour.Anchor(gtx, tourOpen, func(gtx C) D { return t.openButtonFace(gtx, th, act) })
}

func (t *topbar) openButtonFace(gtx C, th *ui.Theme, act *topbarAction) D {
	t.openForShot(gtx)
	o := &t.open
	recents, missing := o.snapshot()
	servers := o.savedServers()
	tip := th.Tooltip(t.root, t.hint("open"), i18n.T("tabs.openProjectMenu.open"))
	tip.Side = ui.SideBottom
	o.rows = grown(o.rows, len(recents))
	o.servers = grown(o.servers, len(servers))
	for i := range recents {
		if o.rows[i].Clicked(gtx) {
			act.reopen = &recents[i]
			o.popover.Close()
		}
	}
	for i := range servers {
		if o.servers[i].Clicked(gtx) {
			act.server = servers[i].ID
			o.popover.Close()
		}
	}
	if o.folder.Clicked(gtx) {
		act.pick = true
		o.popover.Close()
	}
	if o.add.Clicked(gtx) {
		act.addServer = true
		o.popover.Close()
	}
	content := func(gtx C, th *ui.Theme) D { return o.content(gtx, th, t.root, recents, missing, servers) }
	pop := th.DropdownPanel(t.root, &o.popover, menuWidth, content)
	return tip.Layout(gtx, func(gtx C) D {
		return pop.Layout(gtx, func(gtx C) D { return th.BarIconButton(&o.plus, icPlus, o.popover.Opened()).Layout(gtx) })
	})
}

// grown is c with room for n clickables.
func grown(c []ui.Clickable, n int) []ui.Clickable {
	if len(c) < n {
		return make([]ui.Clickable, n)
	}
	return c
}

func (o *openMenu) content(gtx C, th *ui.Theme, root *ui.Root, recents []backend.RecentProject, missing map[string]bool, servers []backend.Server) D {
	var children []layout.FlexChild
	if len(recents) > 0 {
		children = append(children,
			layout.Rigid(func(gtx C) D { return th.MenuHeader(gtx, i18n.T("tabs.openProjectMenu.recent"), "") }),
		)
	}
	for i, r := range recents {
		host := ""
		if server := backend.ServerOf(r.ID); server != "" && o.remotes != nil {
			host = serverNameIn(o.remotes, server)
		}
		children = append(children, layout.Rigid(func(gtx C) D { return recentRow(gtx, th, &o.rows[i], r, host, missing[r.Path]) }))
	}
	if len(recents) > 0 {
		children = append(children, layout.Rigid(th.MenuSeparator))
	}
	children = append(children,
		layout.Rigid(func(gtx C) D {
			return menuAction(gtx, th, &o.folder, icFolderOpen, i18n.T("tabs.openProjectMenu.openFolder"))
		}),
		layout.Rigid(th.MenuSeparator),
		layout.Rigid(func(gtx C) D { return th.MenuHeader(gtx, i18n.T("tabs.openProjectMenu.servers"), "") }),
	)
	for i, s := range servers {
		children = append(children, layout.Rigid(func(gtx C) D { return serverRow(gtx, th, &o.servers[i], s) }))
	}
	children = append(children,
		layout.Rigid(func(gtx C) D {
			if serversOff != "" {
				return th.Tooltip(root, &o.addTip, i18n.T(serversOff)).Layout(gtx, func(gtx C) D {
					defer paint.PushOpacity(gtx.Ops, rowOffOpacity).Pop()
					return menuAction(gtx, th, &ui.Clickable{}, icServerAdd, i18n.T("tabs.openProjectMenu.addServer"))
				})
			}
			return menuAction(gtx, th, &o.add, icServerAdd, i18n.T("tabs.openProjectMenu.addServer"))
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// menuAction is a menu row that does something rather than open a project:
// its glyph and its label.
func menuAction(gtx C, th *ui.Theme, click *ui.Clickable, ic *icons.Icon, label string) D {
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(4), th.MutedForeground) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, label).Layout),
		)
	}).Layout(gtx)
}

// serverRow is a saved server: its name and, at the end, a TonePass dot once
// it is connected or a spinner while it connects.
func serverRow(gtx C, th *ui.Theme, click *ui.Clickable, s backend.Server) D {
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icServer.Layout(gtx, ui.Space(4), th.MutedForeground) }),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, s.Name).Layout),
			layout.Rigid(func(gtx C) D {
				switch {
				case s.State == api.ServerReady:
					return ui.StatusDot(gtx, th.TonePass)
				case serverConnecting(s.State):
					return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground)
				}
				return D{}
			}),
		)
	}).Layout(gtx)
}

// serverConnecting is whether a connection in state is on its way up.
func serverConnecting(state string) bool {
	switch state {
	case api.ServerConnecting, api.ServerSignedIn, api.ServerInstalling, api.ServerStarting, api.ServerReconnecting:
		return true
	}
	return false
}

// recentRow is a closed project: its name over its path, and the server it
// lives on in mono at the end when it is not this machine's.
func recentRow(gtx C, th *ui.Theme, click *ui.Clickable, r backend.RecentProject, host string, gone bool) D {
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		ic := icFolderPlain
		if gone {
			ic = icFolderGone
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(4), th.MutedForeground) }),
			ui.Gap(2),
			layout.Flexed(1, th.TwoLines(r.Name, displayPath(backend.IDOf(r.Path))).Layout),
		}
		if host != "" {
			children = append(children, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, host).Muted().Mono().Layout))
		}
		if gone {
			children = append(children, ui.Gap(2), layout.Rigid(th.Text(10, i18n.T("tabs.openProjectMenu.relocate")).Muted().Mono().Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}).Layout(gtx)
}

// bellMenu is NotificationsButton: the cross-project queue of sessions
// waiting on the user or holding an unread finished turn.
type bellMenu struct {
	popover ui.DropdownPanelState
	trigger ui.Clickable
	rows    map[string]*ui.Clickable
	dismiss map[string]*ui.Clickable
}

func (t *topbar) bellButton(gtx C, th *ui.Theme, items []notification, act *topbarAction) D {
	b := &t.bell
	tip := th.Tooltip(t.root, t.hint("bell"), i18n.T("tabs.notificationsButton.title"))
	tip.Side = ui.SideRight
	on := th.On(th.Canvas)
	return tip.Layout(gtx, func(gtx C) D {
		return t.bellPopup(gtx, th, items, act, func(gtx C) D {
			return b.trigger.Layout(gtx, func(gtx C) D {
				e := railEntry{click: &b.trigger, icon: icBell, on: b.popover.Opened()}
				if len(items) > 0 {
					e.dot = on.ToneWait
				}
				return railFace(gtx, on, e)
			})
		})
	})
}

// bellPopup is the queue, opened from trigger, and what its rows asked for.
func (t *topbar) bellPopup(gtx C, th *ui.Theme, items []notification, act *topbarAction, trigger layout.Widget) D {
	b := &t.bell
	if b.rows == nil {
		b.rows, b.dismiss = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}
	}
	for _, item := range items {
		dismissed := clickableOf(b.dismiss, item.ID).Clicked(gtx)
		chosen := clickableOf(b.rows, item.ID).Clicked(gtx)
		if dismissed {
			act.dismiss = item.ID
		} else if chosen {
			act.notify = &item
			b.popover.Close()
		}
	}
	pop := th.DropdownPanel(t.root, &b.popover, bellWidth, func(gtx C, th *ui.Theme) D { return b.content(gtx, th, items) }).Beside()
	return pop.Layout(gtx, trigger)
}

// bellHeader is the panel's title and how many sessions wait, in ToneWait,
// and how many finished, in TonePass.
func bellHeader(gtx C, th *ui.Theme, items []notification) D {
	waiting, done := 0, 0
	for _, it := range items {
		if it.Status == statusWaiting {
			waiting++
		} else {
			done++
		}
	}
	row := []layout.FlexChild{layout.Flexed(1, th.Text(ui.TextXS, i18n.T("tabs.notificationsButton.title")).Weight(font.SemiBold).Layout)}
	add := func(text string, ink color.NRGBA) {
		if len(row) > 1 {
			row = append(row, layout.Rigid(th.Text(ui.TextXS, " · ").Muted().Layout))
		}
		row = append(row, layout.Rigid(th.Text(ui.TextXS, text).In(ink).Layout))
	}
	if waiting > 0 {
		add(i18n.T("tabs.notificationsButton.waiting", i18n.Args{"count": waiting}), th.ToneWait)
	}
	if done > 0 {
		add(i18n.T("tabs.notificationsButton.done", i18n.Args{"count": done}), th.TonePass)
	}
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

func (b *bellMenu) content(gtx C, th *ui.Theme, items []notification) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return bellHeader(gtx, th, items) }),
	}
	if len(items) == 0 {
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: ui.Space(6), Bottom: ui.Space(6)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				empty := th.EmptyState(icInbox, i18n.T("tabs.notificationsButton.caughtUp"), "", nil)
				empty.IconSize, empty.IconGap = ui.Space(6), 2
				empty.TitleSize, empty.TitleLeading, empty.TitleWeight = ui.TextXS, 0, font.Normal
				return empty.Layout(gtx)
			})
		}))
	}
	for _, item := range items {
		children = append(children, layout.Rigid(func(gtx C) D { return b.row(gtx, th, item) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// row is a queue row: the status glyph, the session over its project, and
// the × that dismisses it, shown while the row is highlighted.
func (b *bellMenu) row(gtx C, th *ui.Theme, item notification) D {
	click, x := b.rows[item.ID], b.dismiss[item.ID]
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		ic, tone := icTabDone, th.TonePass
		if item.Status == statusWaiting {
			ic, tone = icTabWaiting, th.ToneWait
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(4), tone) }),
			ui.Gap(2),
			layout.Flexed(1, th.TwoLines(item.sessionLabel, item.projectName).Layout),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				if item.host == "" {
					return D{}
				}
				return layout.Inset{Right: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, item.host).Muted().Mono().Layout)
			}),
			layout.Rigid(func(gtx C) D {
				if !click.Hovered() && !x.Hovered() {
					return D{Size: image.Pt(gtx.Dp(16), gtx.Dp(16))}
				}
				return th.CornerButton(x, icTabClose, false).Layout(gtx)
			}),
		)
	}).Layout(gtx)
}

func clickableOf(m map[string]*ui.Clickable, id string) *ui.Clickable {
	c, ok := m[id]
	if !ok {
		c = new(ui.Clickable)
		m[id] = c
	}
	return c
}
