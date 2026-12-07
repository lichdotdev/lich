package main

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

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

func menuOf(states map[string]*ui.MenuState, id string) *ui.MenuState {
	m, ok := states[id]
	if !ok {
		m = new(ui.MenuState)
		states[id] = m
	}
	return m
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

// allServicesOps is what the Services screen offers on all of them at once: start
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
