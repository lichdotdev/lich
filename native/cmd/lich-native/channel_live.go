package main

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icAsked = icons.Lucide("at-sign")

// The live block's geometry, from the approved mockup: a session row is 28dp
// with 6dp at its sides.
var (
	liveWorkerHeight = ui.Space(7)
	liveWorkerPadX   = ui.Space(1.5)
)

// liveMember is a member working on a wake in a channel, read off its seat:
// the sessions it opened that still run, and the members it handed to in
// this turn, once each, from askedAt.
type liveMember struct {
	member  api.ChannelMember
	seat    sessionView
	workers []sessionView
	asked   []string
	askedAt int64
}

// liveMembers are c's members whose seat is in a turn, the earliest woken
// first. A member's own session is the person's conversation with it, never a
// channel's wake, so a member without a seat is never live.
func liveMembers(c api.Channel, msgs []api.ChannelMessage, view func(string) (sessionView, bool), kids func(string) []sessionView, now time.Time) []liveMember {
	var out []liveMember
	for _, m := range c.Members {
		seat, ok := view(m.Seat)
		if m.Seat == "" || !ok || !spins(seat.status) {
			continue
		}
		l := liveMember{member: m, seat: seat}
		for _, k := range kids(m.Seat) {
			if childRank(k) <= 1 {
				l.workers = append(l.workers, k)
			}
		}
		since := now.Add(-seat.age).Unix()
		for _, msg := range msgs {
			if msg.Kind != api.MessageHandoff || msg.Author != m.SessionID || msg.At < since || slices.Contains(l.asked, msg.To) {
				continue
			}
			if len(l.asked) == 0 {
				l.askedAt = msg.At
			}
			l.asked = append(l.asked, msg.To)
		}
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b liveMember) int { return cmp.Compare(b.seat.age, a.seat.age) })
	return out
}

// liveStep is what seat's turn is on: the tool it runs, said as the chat
// says a running call, on the path it works in; the sessions it waits on
// while it runs none or one of lich's own.
func liveStep(seat sessionView, workers int) string {
	t := seat.tool
	if workers > 0 && (t.Name == "" || kindOf(t.Name) == callLich) {
		return i18n.T("bots.channels.waitingOn", i18n.Args{"count": workers})
	}
	if t.Name == "" {
		return i18n.T("sidebar.sessionTooltip.working")
	}
	words := callVerb(&backend.ChatToolCall{Name: t.Name}, true)
	// Slashes are compared alike: an agent on Windows may write either.
	detail := cleanLine(t.Detail)
	if rest, ok := strings.CutPrefix(filepath.ToSlash(detail), filepath.ToSlash(seat.path)+"/"); ok && seat.path != "" {
		detail = rest
	}
	if detail == "" {
		return words
	}
	return words + " " + chatShort(detail)
}

// liveItems are the thread's rows for its members at work, one block each.
func (u *window) liveItems(th *ui.Theme, c api.Channel, msgs []api.ChannelMessage, now time.Time) []layout.Widget {
	var items []layout.Widget
	for _, l := range liveMembers(c, msgs, u.model.sessionViewOf, func(id string) []sessionView { return u.model.childrenOf(id, now) }, now) {
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: ui.Space(5)}.Layout(gtx, func(gtx C) D { return u.liveBlock(gtx, th, c, l) })
		})
	}
	return items
}

// liveBlock is a member at work: its face, name, role and mark, the step its
// seat is on and for how long, a row per session it opened, and who it asked.
func (u *window) liveBlock(gtx C, th *ui.Theme, c api.Channel, l liveMember) D {
	owner, _ := u.model.sessionViewOf(l.member.SessionID)
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return u.memberLineHead(gtx, th, owner, l.member.Label, "") }),
		ui.VGap(1.5),
		layout.Rigid(func(gtx C) D { return u.liveStepRow(gtx, th, l) }),
	}
	if len(l.workers) > 0 {
		rows = append(rows, ui.VGap(1))
	}
	for _, k := range l.workers {
		rows = append(rows, layout.Rigid(func(gtx C) D { return u.workerLine(gtx, th, k) }))
	}
	if len(l.asked) > 0 {
		rows = append(rows, ui.VGap(1.5), layout.Rigid(func(gtx C) D { return u.askedLine(gtx, th, c, l) }))
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := memberAvatar(gtx, th, owner.look, l.seat, gtx.Now)
			d.Size.X = gtx.Dp(channelMarkColumn)
			return d
		}),
		layout.Flexed(1, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...) }),
	)
}

// liveStepRow is the seat's corner, its step shimmering and how long its turn
// has run.
func (u *window) liveStepRow(gtx C, th *ui.Theme, l liveMember) D {
	var since time.Time
	if l.seat.aged {
		since = gtx.Now.Add(-l.seat.age)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.childSlot(gtx, th, &l.seat) }),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			return chatLiveLabel(gtx, th, liveStep(l.seat, len(l.workers)), th.MutedForeground, since)
		}),
	)
}

// workerLine is a session the member opened: its provider's mark, its name,
// its step, and a click that opens it.
func (u *window) workerLine(gtx C, th *ui.Theme, k sessionView) D {
	open := clickable(u.channels.opens, "worker:"+k.ID)
	if open.Clicked(gtx) {
		u.openSession(k.projectID, k.ID)
	}
	return th.NavRow(gtx, open, false, liveWorkerHeight, liveWorkerPadX, func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, childKind(k), ui.Space(3.5), markPixel) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, k.Label).Weight(font.Medium).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, liveStep(k, 0)).Muted().Truncated().Layout),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D { return icOpenCard.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		)
	})
}

// askedLine is who the member handed to in this turn: their faces, their
// names and when it first asked.
func (u *window) askedLine(gtx C, th *ui.Theme, c api.Channel, l liveMember) D {
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return icAsked.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, i18n.T("bots.channels.asked")).Muted().Layout),
		ui.Gap(2),
	}
	names := make([]string, len(l.asked))
	for i, id := range l.asked {
		names[i] = memberLabel(c, id)
		sv, _ := u.model.sessionViewOf(id)
		// A face holds still, as a message's does. It is a folder's lead size,
		// not the mockup's 16dp: a look scales by whole pixels only, and 16dp
		// is less than one frame below 2x.
		still := sv
		still.status, still.paused, still.quietAt, still.idled = "", false, time.Time{}, false
		if sv.look != "" {
			row = append(row, layout.Rigid(func(gtx C) D { return drawLook(gtx, sv.look, still.pose(gtx.Now), botFolderLook) }), ui.Gap(0.5))
		}
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(row,
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextSM, joinNames(names)).Weight(font.Medium).Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, time.Unix(l.askedAt, 0).Format("15:04")).Muted().Layout),
	)...)
}

// joinNames is "Forge", "Forge and Scout", "Atlas, Forge and Scout".
func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return i18n.T("bots.channels.namesAnd", i18n.Args{"rest": strings.Join(names[:last], i18n.T("chat.view.calls.sep")), "last": names[last]})
}
