package main

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Rows of the members panel and the Add member popover, from the mockup.
var (
	memberRowHeight    = ui.Space(8)
	addMemberWidth     = channelMembersWidth - 2*ui.Space(2)
	addMemberMaxHeight = ui.Space(90)
	memberFaceSize     = ui.Space(6)
	// mentionFaceSize keeps a look inside a row of the @ list.
	mentionFaceSize = ui.Space(5)
)

// botRoleGap is where a bot's role ends before its status column, in
// ui.Space units: the members panel's rows and the sidebar's bot cards.
const botRoleGap = 3

// channelMembers is the panel at the channel's right: who is in it, in the
// order they answer the person, with their role, First on the top row, and
// their session's state; how a message reaches them; and Add member. A row
// drags to another place in the order.
func (u *window) channelMembers(gtx C, th *ui.Theme, c api.Channel) D {
	s := &u.channels
	before := s.order.Dragging()
	if d, ok := s.order.Update(gtx); ok && d.ID != d.Over {
		u.reorderMembers(c, arrayMove(memberIDs(s.shownOrder(c)), d.ID, d.Over))
	}
	dragEnded := before != "" && s.order.Dragging() == ""
	members := s.shownOrder(c)
	ids := memberIDs(members)
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return s.order.List(gtx, ui.SortList{Within: true}, ids, func(gtx C, i int) D {
				return s.order.Item(gtx, ids[i], func(gtx C) D { return u.memberRow(gtx, th, members[i], i == 0 && s.order.Dragging() == "", dragEnded) }, nil)
			})
		}),
		ui.VGap(4),
		layout.Rigid(func(gtx C) D {
			// not th.Footnote, whose own sides would set it in past the title
			note := th.Text(ui.TextXS, i18n.T("bots.channels.howItWakes")).Muted()
			note.MaxLines = 0
			return layout.Inset{Left: rowInset, Right: rowInset}.Layout(gtx, note.Layout)
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, func(gtx C) D { return u.addMember(gtx, th, c) }) }),
	}
	gtx.Constraints.Min = gtx.Constraints.Max
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return th.ScreenHeader(gtx, i18n.T("bots.channels.members"), layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(len(c.Members))).Muted().Layout))
		}),
		layout.Flexed(1, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min = gtx.Constraints.Max
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
	)
}

func memberIDs(members []api.ChannelMember) []string {
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.SessionID
	}
	return ids
}

// shownOrder is c's members in the order last dropped on the panel while the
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

// reorderMembers sends c's new order, shown on the panel at once.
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
			u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
		}
	}()
}

// memberRow is a member as its sidebar row reads: its look or mark, name and
// role, First after the top row's role while no row is in the air, and the
// corner of the session it answers here from, its seat once it has one. A click opens that session;
// while it is dragged it lifts off the panel.
func (u *window) memberRow(gtx C, th *ui.Theme, m api.ChannelMember, first, dragEnded bool) D {
	member, _ := u.model.sessionViewOf(m.SessionID)
	sv, alive := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
	if !alive {
		sv, alive = member, member.ID != ""
	}
	click := clickable(u.channels.members, m.SessionID)
	if click.Clicked(gtx) && alive && !dragEnded {
		u.openSession(sv.projectID, sv.ID)
	}
	note := ""
	switch {
	case first && member.role == "":
		note = i18n.T("bots.channels.first")
	case first:
		note = " · " + i18n.T("bots.channels.first")
	}
	lifted := u.channels.order.Dragging() == m.SessionID
	r := gtx.Dp(ui.RadiusLG)
	if lifted {
		ui.ElevationMid.Paint(gtx, th, image.Pt(gtx.Constraints.Max.X, gtx.Dp(memberRowHeight)), r)
		th = th.On(th.Popover)
	}
	d := th.NavRow(gtx, click, false, memberRowHeight, rowInset, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return memberFace(gtx, th, member.look, sv, gtx.Now) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, m.Label).In(th.Soft()).Truncated().Layout),
			ui.Gap(1.5),
			layout.Flexed(1, func(gtx C) D {
				return roleWithNote(gtx, th.Text(ui.TextXS, member.role).In(th.Dim()).Truncated().Layout, th.Text(ui.TextXS, note).In(th.Dim()).Layout)
			}),
			ui.Gap(botRoleGap),
			layout.Rigid(func(gtx C) D {
				if !alive {
					return D{}
				}
				d, _ := u.sidebar.statusCorner(gtx, th, &sv)
				return d
			}),
		)
	})
	if lifted {
		ui.InsetBorder(gtx, d.Size, r, th.Border)
	}
	return d
}

// roleWithNote lays role out truncated to the room note leaves, and note
// right after it, so a long role never hides First.
func roleWithNote(gtx C, role, note layout.Widget) D {
	gtx.Constraints.Min.X = 0
	m := op.Record(gtx.Ops)
	nd := note(gtx)
	call := m.Stop()
	rgtx := gtx
	rgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-nd.Size.X, 0)
	rd := role(rgtx)
	defer op.Offset(image.Pt(rd.Size.X, 0)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return D{Size: image.Pt(rd.Size.X+nd.Size.X, max(rd.Size.Y, nd.Size.Y)), Baseline: rd.Baseline}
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

// memberFace is memberAvatar in a channel's lists and thread, a provider's
// mark centred in the box a look takes, so the text after either starts on one
// column.
func memberFace(gtx C, th *ui.Theme, look string, sv sessionView, now time.Time) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(memberFaceSize), gtx.Dp(memberFaceSize)))
	return layout.Center.Layout(gtx, func(gtx C) D { return memberAvatar(gtx, th, look, sv, now, memberFaceSize) })
}

// mentionMembers is c's members as the @ list offers them, each with its
// look standing still, as the thread draws it, or a provider's mark while its
// chat is closed and tells none.
func (u *window) mentionMembers(c api.Channel) []mentionMember {
	out := make([]mentionMember, 0, len(c.Members))
	for _, m := range c.Members {
		member, _ := u.model.sessionViewOf(m.SessionID)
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

// addMember is Add member and its popover: the project's bots to search,
// each checked while it is a member. A check saves the channel at once.
func (u *window) addMember(gtx C, th *ui.Theme, c api.Channel) D {
	s := &u.channels
	if !s.addMember.Opened() {
		for _, m := range c.Members {
			pick(s.picks, m.SessionID).Value = true
		}
		for id, b := range s.picks {
			b.Value = slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == id })
		}
	}
	p, ok := u.model.project()
	if !ok {
		return D{}
	}
	candidates := u.model.bots.among(p.ID)
	panel := th.DropdownPanel(&u.root, &s.addMember, addMemberWidth, func(gtx C, th *ui.Theme) D {
		return u.memberPicks(gtx, th, c, candidates)
	}).Above().Centered()
	panel.MaxHeight = addMemberMaxHeight
	b := th.Button(&s.addButton, i18n.T("bots.channels.addMember"))
	b.Icon, b.Variant, b.Size = icPlus, ui.VariantSecondary, ui.SizeSM
	return panel.Layout(gtx, b.Layout)
}

func pick(m map[string]*ui.Bool, id string) *ui.Bool {
	b, ok := m[id]
	if !ok {
		b = new(ui.Bool)
		m[id] = b
	}
	return b
}

// memberPicks is the popover's search and its rows.
func (u *window) memberPicks(gtx C, th *ui.Theme, c api.Channel, candidates []backend.Session) D {
	s := &u.channels
	query := strings.ToLower(strings.TrimSpace(s.search.Text()))
	search := th.Input(&s.search, i18n.T("bots.channels.searchBots"))
	search.Leading, search.Height, search.TextSize = icSearch, ui.Space(8), ui.TextXS
	rows := []layout.FlexChild{layout.Rigid(search.Layout), ui.VGap(1)}
	changed := false
	for _, sess := range candidates {
		if query != "" && !strings.Contains(strings.ToLower(sess.Label), query) {
			continue
		}
		b := pick(s.picks, sess.ID)
		rows = append(rows, layout.Rigid(func(gtx C) D {
			was := b.Value
			d := u.memberPick(gtx, th, b, sess, "")
			changed = changed || b.Value != was
			return d
		}))
	}
	d := layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	if changed {
		u.saveMembers(c, candidates)
	}
	return d
}

// saveMembers writes c with the members the popover checks. First stays while
// it is one of them.
func (u *window) saveMembers(c api.Channel, candidates []backend.Session) {
	var ids []string
	for _, sess := range candidates {
		if pick(u.channels.picks, sess.ID).Value {
			ids = append(ids, sess.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	first := c.First
	if !slices.Contains(ids, first) {
		first = ""
	}
	opts := api.SaveChannelOptions{ID: c.ID, ProjectID: c.ProjectID, Name: c.Name, Topic: c.Topic, First: first, Members: ids}
	go func() {
		if _, err := u.client.For(c.ID).SaveChannel(u.ctx, opts); err != nil {
			u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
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
