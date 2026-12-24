package main

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"strconv"

	"gioui.org/layout"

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
	icServiceOpen    = icons.Lucide("external-link")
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

// serviceGlyphInk is a row's glyph in its state's tone: TonePass while it
// runs, ToneWait while it stops, Destructive once it failed, dim while it is
// down.
func serviceGlyphInk(th *ui.Theme, v backend.Service) color.NRGBA {
	switch v.State {
	case api.ServiceRunning:
		return th.TonePass
	case api.ServiceStopping:
		return th.ToneWait
	case api.ServiceFailed:
		return th.Destructive
	}
	return th.Dim()
}

// serviceCorner is what stands for a row's readout: the … under the pointer or
// while its menu is open, the spinner while the service stops.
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

// serviceReadout is a row's end, in mono: the port, or in Destructive how the
// service failed.
func serviceReadout(gtx C, th *ui.Theme, v backend.Service) D {
	text := serviceEndText(v)
	if text == "" {
		return D{}
	}
	l := th.Text(ui.TextXS, text).Mono().Muted()
	if v.State == api.ServiceFailed {
		l = l.In(th.Destructive)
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
	return ui.StatusDot(gtx, th.MutedForeground)
}

// serviceEndText is what a row ends on: the port of the address a service
// that is up printed, its host where there is none, or how it failed. A
// service that is down shows no address, which would read as one that is up.
func serviceEndText(v backend.Service) string {
	switch {
	case v.State == api.ServiceFailed && v.ExitCode != nil:
		return i18n.T("sidebar.services.exitCode", i18n.Args{"code": fmt.Sprint(*v.ExitCode)})
	case v.State == api.ServiceFailed:
		return i18n.T("sidebar.services.failed")
	case !serviceUp(v) || v.URL == "":
		return ""
	}
	u, err := url.Parse(v.URL)
	if err != nil {
		return ""
	}
	if port := u.Port(); port != "" {
		return ":" + port
	}
	return u.Hostname()
}

// serviceAddress is the host and port of the address a service listens on.
func serviceAddress(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return address
	}
	return u.Host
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
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("sidebar.services.edit"), Icon: icMenuRename, OnClick: do(serviceEdit)},
		ui.MenuEntry{Label: i18n.T("sidebar.services.delete"), Icon: icServiceDelete, Variant: ui.VariantDestructive, Disabled: serviceUp(v), OnClick: do(serviceDelete)},
	)
	return entries
}
