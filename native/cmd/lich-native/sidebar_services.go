package main

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icServices       = icons.Lucide("server")
	icServiceStart   = icons.Lucide("play")
	icServiceStop    = icons.Lucide("square")
	icServiceRestart = icons.Lucide("rotate-cw")
	icServiceOutput  = icons.Lucide("square-terminal")
	icServiceDelete  = icons.Lucide("trash-2")
)

// serviceRowsShown is how many service rows the panel shows before it
// scrolls.
const serviceRowsShown = 8

// serviceOp is what a click asked of a service.
type serviceOp uint8

const (
	serviceNone serviceOp = iota
	serviceStart
	serviceStop
	serviceRestart
	serviceForceStop
	serviceShow
	serviceEdit
	serviceDelete
	serviceStartAll
	serviceStopAll
	serviceAdd
)

// serviceRequest is a service op: id names the service, project the project
// for the ops that act on all of them or add one.
type serviceRequest struct {
	op      serviceOp
	id      string
	project string
}

// servicesFooter is the project's services: one glyph in the sidebar's foot,
// or the rail's, inked as they stand, and the panel of them it opens.
type servicesFooter struct {
	panel     ui.DropdownPanelState
	click     ui.Clickable
	all       map[serviceOp]*ui.IconActionState // Start all, Stop all
	add       ui.Clickable
	list      widget.List
	rows      map[string]*ui.Clickable
	mores     map[string]*ui.Clickable
	menus     map[string]*ui.MenuState // a row's right click
	moreMenus map[string]*ui.MenuState // a row's …
}

func newServicesFooter() servicesFooter {
	f := servicesFooter{
		rows: map[string]*ui.Clickable{}, mores: map[string]*ui.Clickable{},
		all:   map[serviceOp]*ui.IconActionState{serviceStartAll: {}, serviceStopAll: {}},
		menus: map[string]*ui.MenuState{}, moreMenus: map[string]*ui.MenuState{},
	}
	f.list.Axis = layout.Vertical
	return f
}

// holdsKeys is whether the panel or one of its menus is open, which takes the
// keys.
func (f *servicesFooter) holdsKeys() bool {
	if f.panel.Opened() {
		return true
	}
	for _, states := range []map[string]*ui.MenuState{f.menus, f.moreMenus} {
		for _, m := range states {
			if m.Opened() {
				return true
			}
		}
	}
	return false
}

func menuOf(states map[string]*ui.MenuState, id string) *ui.MenuState {
	m, ok := states[id]
	if !ok {
		m = new(ui.MenuState)
		states[id] = m
	}
	return m
}

// button is the services' glyph, its ink their state, and a click opens them in
// a panel width wide that place puts off it.
func (f *servicesFooter) button(gtx C, th *ui.Theme, s *sidebar, m *model, projectID string, side ui.Side, width unit.Dp, place func(ui.DropdownPanelStyle) ui.DropdownPanelStyle, act *sidebarAction) D {
	list, console := m.services.of(projectID), m.consoleShown()
	t := tallyServices(list)
	tip := th.Tooltip(s.root, s.hint("services"), servicesHint(t))
	tip.Side = side
	panel := place(th.DropdownPanel(s.root, &f.panel, width, func(gtx C, th *ui.Theme) D {
		d := f.panelContent(gtx, th, s.root, projectID, list, console, act)
		if act.service.op != serviceNone {
			f.panel.Close()
		}
		return d
	}))
	return tip.Layout(gtx, func(gtx C) D {
		return panel.Layout(gtx, func(gtx C) D {
			return f.click.Layout(gtx, func(gtx C) D {
				bg := railFill(th, f.panel.Opened(), f.click.Hovered())
				return sideFace(gtx, gtx.Dp(railRow), bg, func(gtx C) D { return icServices.Layout(gtx, sideGlyph, servicesInk(th.On(bg), t)) })
			})
		})
	})
}

// servicesInk is the glyph's ink: Destructive once one failed, TonePass while
// any runs, muted with none up.
func servicesInk(th *ui.Theme, t servicesTally) color.NRGBA {
	switch {
	case t.failed > 0:
		return th.Destructive
	case t.up > 0:
		return th.TonePass
	}
	return th.MutedForeground
}

// servicesHint is the glyph's tooltip: how many run of how many.
func servicesHint(t servicesTally) string {
	if t.total == 0 {
		return i18n.T("sidebar.services.title")
	}
	return i18n.T("sidebar.services.railHint", i18n.Args{"up": strconv.Itoa(t.up), "total": strconv.Itoa(t.total)})
}

// panelContent is the panel: a row for each service, then New service and
// the actions on all of them.
func (f *servicesFooter) panelContent(gtx C, th *ui.Theme, root *ui.Root, projectID string, list []backend.Service, console string, act *sidebarAction) D {
	if f.add.Clicked(gtx) {
		act.service = serviceRequest{op: serviceAdd, project: projectID}
	}
	t := tallyServices(list)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return f.rowList(gtx, th, root, list, console, act) }),
		layout.Rigid(func(gtx C) D { return f.addRow(gtx, th, root, projectID, t, act) }),
	)
}

// addRow is the panel's last row: New service, then Start all and Stop all as
// allServicesOps has them.
func (f *servicesFooter) addRow(gtx C, th *ui.Theme, root *ui.Root, projectID string, t servicesTally, act *sidebarAction) D {
	row := []layout.FlexChild{layout.Flexed(1, func(gtx C) D {
		return f.add.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return ui.Fill(gtx, cardLayer(th, "", false, f.add.Hovered()), ui.RadiusMD) },
				func(gtx C) D {
					return treeRowInset.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							// The node's box, which holds the row to a service's height.
							layout.Rigid(layout.Spacer{Height: 2 * sessionTreeRingR}.Layout),
							layout.Rigid(inNodeColumn(func(gtx C) D { return icPlus.Layout(gtx, 13, th.MutedForeground) })),
							ui.Gap(1.5),
							layout.Flexed(1, th.Text(ui.TextSM, i18n.T("sidebar.services.newService")).Muted().Layout),
						)
					})
				},
			)
		})
	})}
	for _, op := range allServicesOps(t) {
		ic, hint := icServiceStart, i18n.T("sidebar.services.startAll")
		if op == serviceStopAll {
			ic, hint = icServiceStop, i18n.T("sidebar.services.stopAll")
		}
		state := f.all[op]
		if state.Click.Clicked(gtx) {
			act.service = serviceRequest{op: op, project: projectID}
		}
		row = append(row, ui.Gap(0.5), layout.Rigid(func(gtx C) D {
			return th.IconAction(root, state, ic, hint, false).Layout(gtx)
		}))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

func (f *servicesFooter) rowList(gtx C, th *ui.Theme, root *ui.Root, list []backend.Service, console string, act *sidebarAction) D {
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(railRow)*serviceRowsShown)
	// The thumb floats over the rows, as the rail's does: a reserved gutter
	// would end every row short of the cards above it.
	rows := th.ScrollArea(&f.list)
	rows.AnchorStrategy = material.Overlay
	return rows.Layout(gtx, len(list), func(gtx C, i int) D {
		return f.row(gtx, th, root, list[i], list[i].ID == console, act)
	})
}

// row is one service as a session's row is drawn: its glyph in its state's
// tone where a session's mark sits, the name, muted while it is down, how long it has run
// or how it failed, and the corner: the … under the pointer, the spinner while
// it stops. Its actions are its menu, from the … or the right click; a click
// shows its console.
func (f *servicesFooter) row(gtx C, th *ui.Theme, root *ui.Root, v backend.Service, shown bool, act *sidebarAction) D {
	click, more := clickable(f.rows, v.ID), clickable(f.mores, v.ID)
	if click.Clicked(gtx) && !more.Hovered() {
		act.service = serviceRequest{op: serviceShow, id: v.ID}
	}
	moreMenu := menuOf(f.moreMenus, v.ID)
	entries := func() []ui.MenuEntry { return serviceMenu(v, act) }
	lit := click.Hovered() || moreMenu.Opened()
	fill := cardLayer(th, "", shown, lit)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return th.ContextMenuLazy(root, menuOf(f.menus, v.ID), entries).Layout(gtx, func(gtx C) D {
		return click.Layout(gtx, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusMD) },
				func(gtx C) D {
					on := th.On(th.Over(fill))
					name, glyph := on.Text(ui.TextSM, v.Name), serviceGlyphInk(on, v)
					if !serviceUp(v) && v.State != api.ServiceFailed {
						name = name.Muted()
					}
					return treeRowInset.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								side := gtx.Dp(2 * sessionTreeRingR)
								gtx.Constraints = layout.Exact(image.Pt(side, side))
								return ui.CenteredIcon(gtx, icServiceOutput, 13, glyph)
							}),
							ui.Gap(1.5),
							layout.Flexed(1, name.Layout),
							layout.Rigid(func(gtx C) D { return serviceReadout(gtx, on, v) }),
							ui.Gap(1),
							layout.Rigid(func(gtx C) D { return serviceCorner(gtx, on, root, v, more, moreMenu, lit, entries) }),
						)
					})
				},
			)
		})
	})
}

// serviceGlyphInk is a row's glyph in its state's tone: TonePass while it is
// up, Destructive once it failed, muted while it is down.
func serviceGlyphInk(th *ui.Theme, v backend.Service) color.NRGBA {
	switch {
	case serviceUp(v):
		return th.TonePass
	case v.State == api.ServiceFailed:
		return th.Destructive
	}
	return th.MutedForeground
}

// serviceCorner is a row's corner slot: the … under the pointer or while its
// menu is open, the spinner while the service stops, empty otherwise.
func serviceCorner(gtx C, th *ui.Theme, root *ui.Root, v backend.Service, more *ui.Clickable, menu *ui.MenuState, lit bool, entries func() []ui.MenuEntry) D {
	size := gtx.Dp(cardSlotSize)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	switch {
	case lit:
		return layout.Center.Layout(gtx, func(gtx C) D {
			return th.DropdownMenu(root, menu, entries()).Layout(gtx, func(gtx C) D {
				return th.CornerButton(more, icGroupMore, menu.Opened()).Layout(gtx)
			})
		})
	case v.State == api.ServiceStopping:
		return pixelSpinner(gtx, th)
	}
	return D{Size: gtx.Constraints.Min}
}

// serviceReadout is a row's end: how long it has run, or how it failed; a
// stopped service says nothing, its muted name already does.
func serviceReadout(gtx C, th *ui.Theme, v backend.Service) D {
	l := th.Text(ui.TextXS, serviceStateText(v, gtx.Now)).Mono().Muted()
	switch v.State {
	case api.ServiceRunning:
		elapsed := gtx.Now.Sub(time.UnixMilli(v.StartedAt))
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(nextAgeChange(elapsed))})
	case api.ServiceFailed:
		l.Color = th.Destructive
	case api.ServiceStopped:
		return D{}
	}
	return l.Layout(gtx)
}

// allServicesOps is what the panel offers on all the services at once: start
// what is down, stop what runs.
func allServicesOps(t servicesTally) []serviceOp {
	var ops []serviceOp
	if t.up < t.total {
		ops = append(ops, serviceStartAll)
	}
	if t.up > 0 {
		ops = append(ops, serviceStopAll)
	}
	return ops
}

// stateDot is a service state as a 14dp glyph.
func stateDot(gtx C, th *ui.Theme, state string) D {
	switch state {
	case api.ServiceRunning:
		return ui.StatusDot(gtx, th.TonePass)
	case api.ServiceStopping:
		return ui.StatusDot(gtx, th.ToneWait)
	case api.ServiceFailed:
		return ui.StatusDot(gtx, th.Destructive)
	}
	return ui.HollowDot(gtx, th.MutedForeground)
}

// serviceStateText is a service's state in a few words: its uptime while it
// runs, its exit code once it failed.
func serviceStateText(v backend.Service, now time.Time) string {
	switch v.State {
	case api.ServiceRunning:
		return formatAge(now.Sub(time.UnixMilli(v.StartedAt)))
	case api.ServiceStopping:
		// the spinner says it is stopping
		return ""
	case api.ServiceFailed:
		if v.ExitCode != nil {
			return i18n.T("sidebar.services.exitCode", i18n.Args{"code": fmt.Sprint(*v.ExitCode)})
		}
		return i18n.T("sidebar.services.failed")
	}
	return i18n.T("sidebar.services.stopped")
}

// serviceMenu is a service's right-click menu.
func serviceMenu(v backend.Service, act *sidebarAction) []ui.MenuEntry {
	do := func(op serviceOp) func() { return func() { act.service = serviceRequest{op: op, id: v.ID} } }
	var entries []ui.MenuEntry
	switch v.State {
	case api.ServiceRunning:
		entries = append(entries,
			ui.MenuEntry{Label: i18n.T("sidebar.services.stop"), Icon: icServiceStop, OnClick: do(serviceStop)},
			ui.MenuEntry{Label: i18n.T("sidebar.services.restart"), Icon: icServiceRestart, OnClick: do(serviceRestart)},
		)
	case api.ServiceStopping:
		entries = append(entries, ui.MenuEntry{Label: i18n.T("sidebar.services.forceStop"), Icon: icServiceStop, Variant: ui.VariantDestructive, OnClick: do(serviceForceStop)})
	default:
		entries = append(entries, ui.MenuEntry{Label: i18n.T("sidebar.services.start"), Icon: icServiceStart, OnClick: do(serviceStart)})
	}
	entries = append(entries,
		ui.MenuEntry{Label: i18n.T("sidebar.services.showOutput"), Icon: icServiceOutput, OnClick: do(serviceShow)},
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("sidebar.services.edit"), Icon: icMenuRename, OnClick: do(serviceEdit)},
		ui.MenuEntry{Label: i18n.T("sidebar.services.delete"), Icon: icServiceDelete, Variant: ui.VariantDestructive, Disabled: serviceUp(v), OnClick: do(serviceDelete)},
	)
	return entries
}
