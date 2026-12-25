package main

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Rows of the Add member popover and the New channel dialog, from the mockup.
var (
	memberRowHeight = ui.Space(8)
	addMemberWidth  = ui.Space(70)
	addMemberHeight = ui.Space(90)
	memberFaceSize  = ui.Space(6)
	// mentionFaceSize keeps a look inside a row of the @ list.
	mentionFaceSize = ui.Space(5)
)

func memberIDs(members []api.ChannelMember) []string {
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.SessionID
	}
	return ids
}

// shownOrder is c's members in the order last dropped on the rail while the
// backend has not sent it back yet, else as c holds them. A drop the members
// changed under since is dropped.
func (s *channelsScreen) shownOrder(c api.Channel) []api.ChannelMember {
	s.reorderMu.Lock()
	defer s.reorderMu.Unlock()
	want, ok := s.reordered[c.ID]
	if !ok {
		return c.Members
	}
	held := memberIDs(c.Members)
	if slices.Equal(held, want) || len(held) != len(want) {
		delete(s.reordered, c.ID)
		return c.Members
	}
	out := make([]api.ChannelMember, 0, len(want))
	for _, id := range want {
		i := slices.Index(held, id)
		if i < 0 {
			delete(s.reordered, c.ID)
			return c.Members
		}
		out = append(out, c.Members[i])
	}
	return out
}

// reorderMembers sends c's new order, shown on the rail at once.
func (u *window) reorderMembers(c api.Channel, ids []string) {
	s := &u.channels
	s.reorderMu.Lock()
	s.reordered[c.ID] = ids
	s.reorderMu.Unlock()
	opts := api.ReorderChannelOptions{ID: c.ID, Members: ids}
	go func() {
		if _, err := u.client.For(c.ID).ReorderChannel(u.ctx, opts); err != nil {
			// A later drop keeps its own order.
			s.reorderMu.Lock()
			if slices.Equal(s.reordered[c.ID], ids) {
				delete(s.reordered, c.ID)
			}
			s.reorderMu.Unlock()
			u.showToast(ui.Toast{ID: "bots.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
		}
	}()
}

// memberAvatar is a member's look playing the pose of sv, the session it
// answers from, or its provider's mark for one that wrote here as a bot and is
// none now.
func memberAvatar(gtx C, th *ui.Theme, look string, sv sessionView, now time.Time, size unit.Dp) D {
	if look == "" {
		return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
	}
	return drawLook(gtx, look, sv.pose(now), size)
}

// chatFace is a member's look at a thread's size, or its provider's mark,
// centred in the box.
func chatFace(gtx C, th *ui.Theme, look string, sv sessionView, now time.Time) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(channelFace), gtx.Dp(channelFace)))
	return layout.Center.Layout(gtx, func(gtx C) D {
		if look == "" {
			return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
		}
		return drawFullLook(gtx, look, sv.pose(now), channelFace)
	})
}

// memberFace is memberAvatar on a channel's rail, a provider's mark centred
// in the box a look takes.
func memberFace(gtx C, th *ui.Theme, look string, sv sessionView, now time.Time, size unit.Dp) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(size), gtx.Dp(size)))
	return layout.Center.Layout(gtx, func(gtx C) D { return memberAvatar(gtx, th, look, sv, now, size) })
}

// mentionMembers is c's members as the @ list offers them, each with its
// look standing still, as the thread draws it, or a provider's mark.
func (u *window) mentionMembers(c api.Channel) []mentionMember {
	out := make([]mentionMember, 0, len(c.Members))
	for _, m := range c.Members {
		member := u.model.authorView(m.SessionID)
		member.status, member.paused, member.quietAt, member.idled = "", false, time.Time{}, false
		face := func(gtx C, th *ui.Theme) D {
			if member.look == "" {
				return providerGlyph(gtx, th, sessionKind(&member), ui.Space(3.5), markPixel)
			}
			// The look overhangs the glyph column, centred on it, so labels line
			// up with the paths' under it.
			glyph, face := gtx.Dp(ui.Space(3.5)), gtx.Dp(mentionFaceSize)
			defer op.Offset(image.Pt((glyph-face)/2, 0)).Push(gtx.Ops).Pop()
			d := drawLook(gtx, member.look, member.pose(gtx.Now), mentionFaceSize)
			d.Size.X = glyph
			return d
		}
		out = append(out, mentionMember{label: m.Label, role: member.role, face: face})
	}
	return out
}

// syncPicks checks c's members in the popover while it is shut.
func (s *channelsScreen) syncPicks(c api.Channel) {
	if s.addMember.Opened() {
		return
	}
	for _, m := range c.Members {
		pick(s.picks, m.SessionID).Value = true
	}
	for id, b := range s.picks {
		b.Value = slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == id })
	}
}

func pick(m map[string]*ui.Bool, id string) *ui.Bool {
	b, ok := m[id]
	if !ok {
		b = new(ui.Bool)
		m[id] = b
	}
	return b
}

// memberPicks is the popover's search and its rows, which scroll under it.
func (u *window) memberPicks(gtx C, th *ui.Theme, c api.Channel, candidates []backend.Session) D {
	s := &u.channels
	query := strings.ToLower(strings.TrimSpace(s.search.Text()))
	search := th.Input(&s.search, i18n.T("bots.channels.searchBots"))
	search.Leading, search.Height, search.TextSize = icSearch, ui.Space(8), ui.TextXS
	shown := candidates
	if query != "" {
		shown = slices.DeleteFunc(slices.Clone(candidates), func(sess backend.Session) bool {
			return !strings.Contains(strings.ToLower(sess.Label), query)
		})
	}
	row := func(gtx C, i int) D {
		b := pick(s.picks, shown[i].ID)
		// Read before the row is drawn, so a box put back is never drawn unchecked.
		if b.Update(gtx) {
			u.toggleMember(c, shown[i].ID, b)
		}
		return u.memberPick(gtx, th, b, shown[i], "")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(search.Layout),
		ui.VGap(1),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			s.pickRows.Axis = layout.Vertical
			list := th.ScrollArea(&s.pickRows)
			// a row ends in its role, which a bar laid over it hides
			list.AnchorStrategy = material.Overlay
			if overflows(s.pickRows.Position, len(shown)) {
				list.AnchorStrategy = material.Occupy
			}
			return list.Layout(gtx, len(shown), row)
		}),
	)
}

// toggleMember sends the one change b made: the popover's other boxes may be
// behind what the channel holds by now.
func (u *window) toggleMember(c api.Channel, id string, b *ui.Bool) {
	opts := api.EditChannelMembersOptions{ID: c.ID, Add: []string{id}}
	if !b.Value {
		// A channel keeps a member, so its only one stays checked.
		if len(c.Members) == 1 && c.Members[0].SessionID == id {
			b.Value = true
			return
		}
		opts.Add, opts.Remove = nil, []string{id}
	}
	go func() {
		if _, err := u.client.For(c.ID).EditChannelMembers(u.ctx, opts); err != nil {
			u.showToast(ui.Toast{ID: "bots.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
		}
	}()
}

// memberPick is a bot to check: its box, look, name and role, and note at the
// right (First, in the New channel dialog).
func (u *window) memberPick(gtx C, th *ui.Theme, b *ui.Bool, sess backend.Session, note string) D {
	bot, _ := u.model.bots.of(sess.ID)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return b.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(memberRowHeight)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Checkbox(b).Layout),
				ui.Gap(2),
				layout.Rigid(lookWidget(bot.Look, botPose{name: poseIdle, still: true}, memberFaceSize)),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextSM, sess.Label).In(th.Soft()).Truncated().Layout),
				ui.Gap(1.5),
				layout.Flexed(1, th.Text(ui.TextXS, bot.Role).In(th.Dim()).Truncated().Layout),
				layout.Rigid(th.Text(ui.TextXS, note).In(th.Dim()).Layout),
			)
		})
	})
}
