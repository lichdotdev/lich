package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// While a chat's turn is blocked in one of lich's waits, the composer's tray
// says on whom instead: "Waiting on" and each session still owing an answer,
// or, when one of them waits on the person, that one first with what it
// waits on. Stop ends the turn, as the composer's Stop and Esc do.

// awaitedOf are the open sessions sv's turn is blocked on that still owe
// it work, one waiting on the person first. One that finished leaves the
// line though its ticket stays open until the turn collects it; with none
// left the tray goes back to its own rows.
func (m *model) awaitedOf(sv sessionView, now time.Time) []sessionView {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []sessionView
	for _, id := range sv.awaiting {
		if p, i := m.sessionAt(id); p != nil {
			out = append(out, m.viewOf(*p, p.Sessions[i], now))
		}
	}
	return stillOwing(out)
}

// stillOwing keeps those waiting on the person or working, in that order.
func stillOwing(kids []sessionView) []sessionView {
	kids = slices.DeleteFunc(kids, func(k sessionView) bool { return childRank(k) > 1 })
	slices.SortStableFunc(kids, func(a, b sessionView) int { return cmp.Compare(childRank(a), childRank(b)) })
	return kids
}

// awaitLine is the tray's row while the turn waits on kids, the first of them
// waiting on the person when one does.
func (u *window) awaitLine(gtx C, th *ui.Theme, p *chatPane, sv sessionView, kids []sessionView) D {
	u.awaitActs(gtx, p, sv.ID, kids)
	var lead layout.Widget
	row := []layout.FlexChild{}
	if kids[0].status == statusWaiting {
		lead = func(gtx C) D { return u.awaitNeedsYou(gtx, th, p, kids) }
		open := th.Button(&p.awaitOpen, i18n.T("chat.children.open"))
		open.Variant, open.Size, open.Keys = ui.VariantGhost, ui.SizeXS, "↵"
		row = append(row, ui.Gap(1), layout.Rigid(open.Layout))
	} else {
		lead = func(gtx C) D { return u.awaitingOn(gtx, th, p, kids) }
	}
	stop := th.Button(&p.awaitStop, i18n.T("chat.composer.stop"))
	stop.Variant, stop.Size, stop.Keys = ui.VariantGhost, ui.SizeXS, "Esc"
	row = append(row, ui.Gap(1), layout.Rigid(stop.Layout))
	row = append([]layout.FlexChild{layout.Flexed(1, lead)}, row...)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
	return layout.Inset{Left: trayRowPad, Right: trayRowPad}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

// awaitActs runs the line's clicks: a name opens its session, Open the one
// waiting on the person, Stop ends the turn.
func (u *window) awaitActs(gtx C, p *chatPane, id string, kids []sessionView) {
	for _, k := range kids {
		if c := p.awaitNames[k.ID]; c != nil && c.Clicked(gtx) {
			u.openSession(k.projectID, k.ID)
		}
	}
	if p.awaitOpen.Clicked(gtx) && kids[0].status == statusWaiting {
		u.openSession(kids[0].projectID, kids[0].ID)
	}
	if p.awaitStop.Clicked(gtx) {
		go func() { u.chatFailed(u.client.ChatCancel(u.ctx, id)) }()
	}
}

// awaitingOn is "Waiting on" and each session's corner and name, a click
// on one opening it.
func (u *window) awaitingOn(gtx C, th *ui.Theme, p *chatPane, kids []sessionView) D {
	before, after := aroundValue("chat.children.awaitingOn", "names")
	row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextSM, before).Muted().Layout)}
	for i := range kids {
		if i > 0 {
			row = append(row, layout.Rigid(th.Text(ui.TextSM, i18n.T("chat.children.listSeparator")).Muted().Layout))
		}
		row = append(row, layout.Rigid(func(gtx C) D { return u.awaitName(gtx, th, p, &kids[i], th.Foreground) }))
	}
	row = append(row, layout.Rigid(th.Text(ui.TextSM, after).Muted().Layout))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// awaitNeedsYou is the first of kids, which waits on the person, in
// ToneWait with what it waits on, then how many more the turn waits on.
func (u *window) awaitNeedsYou(gtx C, th *ui.Theme, p *chatPane, kids []sessionView) D {
	k := &kids[0]
	key := "chat.children.needsYou"
	args := i18n.Args{}
	if k.reason != "" {
		key, args["reason"] = "chat.children.needsYouFor", cleanLine(k.reason)
	}
	before, after := aroundValue(key, "name", args)
	tail := th.Text(ui.TextSM, after).In(th.ToneWait).Truncated().Layout
	row := []layout.FlexChild{
		layout.Rigid(th.Text(ui.TextSM, before).In(th.ToneWait).Layout),
		layout.Rigid(func(gtx C) D { return u.awaitName(gtx, th, p, k, th.ToneWait) }),
	}
	if more := len(kids) - 1; more > 0 {
		row = append(row, layout.Rigid(tail),
			layout.Flexed(1, th.Text(ui.TextSM, " · "+i18n.T("chat.children.awaitingMore", i18n.Args{"count": more})).Muted().Truncated().Layout))
	} else {
		row = append(row, layout.Flexed(1, tail))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// awaitName is k's corner and name in ink, a click opening it.
func (u *window) awaitName(gtx C, th *ui.Theme, p *chatPane, k *sessionView, ink color.NRGBA) D {
	if p.awaitNames == nil {
		p.awaitNames = map[string]*ui.Clickable{}
	}
	c := p.awaitNames[k.ID]
	if c == nil {
		c = new(ui.Clickable)
		p.awaitNames[k.ID] = c
	}
	return c.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return u.childCorner(gtx, th, k) }),
			ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextSM, k.Label).In(ink).Layout),
		)
	})
}
