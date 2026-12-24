package main

import (
	"cmp"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// liveMember is a member working on a wake in a channel, read off its seat,
// with the sessions it opened that still run.
type liveMember struct {
	member  api.ChannelMember
	seat    sessionView
	workers []sessionView
}

// liveMembers are c's members whose seat is in a turn that has acted, the
// earliest woken first. A turn that only reads shows on the member's face
// alone. A member's own session is the person's conversation with it, never a
// channel's wake, so a member without a seat is never live.
func liveMembers(c api.Channel, view func(string) (sessionView, bool), kids func(string) []sessionView, now time.Time) []liveMember {
	var out []liveMember
	for _, m := range c.Members {
		seat, ok := view(m.Seat)
		if m.Seat == "" || !ok || !spins(seat.status) || !seat.acted {
			continue
		}
		l := liveMember{member: m, seat: seat}
		for _, k := range kids(m.Seat) {
			if childRank(k) <= 1 {
				l.workers = append(l.workers, k)
			}
		}
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b liveMember) int { return cmp.Compare(b.seat.age, a.seat.age) })
	return out
}

// lichReads are lich's tools that only read: like a file read, they keep a
// channel's seat out of its thread.
var lichReads = []string{
	"channel_read", "list_channels", "list_sessions", "list_worktrees", "list_folders",
	"list_services", "list_routines", "read_service_output", "read_check_log",
}

// quietTools only plan or look up: Claude Code loads lich's tools with
// ToolSearch before a channel's first read, and TodoWrite and think (ACP's
// kind) touch nothing.
var quietTools = []string{"toolsearch", "todowrite", "think"}

// reads is whether t only reads: a file read or search, a step that only
// plans, or a read-only tool of lich's.
func reads(t sessionTool) bool {
	switch kindOf(t.Name) {
	case callRead, callSearched:
		return true
	}
	if slices.Contains(quietTools, strings.ToLower(t.Name)) {
		return true
	}
	name := t.Name
	// Antigravity calls every MCP tool through call_mcp_tool, and an ACP chat
	// names an MCP call by its kind, other: the tool is in the detail, as
	// <server>/<tool> on Antigravity's hook (docs/hooks/session-state.md) or as
	// its server titles it.
	if name == "call_mcp_tool" || name == "other" {
		name = t.Detail
		if tool, ok := strings.CutPrefix(name, "lich/"); ok {
			name = "lich_" + tool
		}
	}
	for _, prefix := range lichPrefixes {
		if tool, ok := strings.CutPrefix(name, prefix); ok {
			return slices.Contains(lichReads, tool)
		}
	}
	return false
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
func (u *window) liveItems(th *ui.Theme, c api.Channel, now time.Time) []layout.Widget {
	var items []layout.Widget
	for _, l := range liveMembers(c, u.model.sessionViewOf, func(id string) []sessionView { return u.model.childrenOf(id, now) }, now) {
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: ui.Space(3)}.Layout(gtx, func(gtx C) D { return u.liveBlock(gtx, th, l) })
		})
	}
	return items
}

// liveBlock is a member at work: its face, name, role and mark, the step its
// seat is on and for how long, and a row per session it opened.
func (u *window) liveBlock(gtx C, th *ui.Theme, l liveMember) D {
	owner, _ := u.model.sessionViewOf(l.member.SessionID)
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return u.memberLineHead(gtx, th, owner, l.member.Label, "") }),
		ui.VGap(0.5),
		layout.Rigid(func(gtx C) D { return u.liveStepRow(gtx, th, l) }),
	}
	if len(l.workers) > 0 {
		rows = append(rows, ui.VGap(1))
	}
	for _, k := range l.workers {
		rows = append(rows, layout.Rigid(func(gtx C) D { return u.workerLine(gtx, th, k) }))
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := memberFace(gtx, th, owner.look, l.seat, gtx.Now)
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
	// The row's fill reaches past the column, so its mark starts on the text's.
	out := gtx.Dp(rowInset)
	defer op.Offset(image.Pt(-out, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints.Max.X += out
	d := th.NavRow(gtx, open, false, ui.RowHeight, rowInset, func(gtx C, th *ui.Theme) D {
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
	d.Size.X -= out
	return d
}
