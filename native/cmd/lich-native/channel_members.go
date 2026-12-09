package main

import (
	"cmp"
	"image"
	"slices"
	"strconv"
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

// Rows of the members panel and the Add member popover, from the mockup.
var (
	memberRowHeight    = ui.Space(9)
	memberPickHeight   = ui.Space(8)
	addMemberWidth     = ui.Space(74)
	addMemberMaxHeight = ui.Space(90)
	// mentionFaceSize keeps a look inside a row of the @ list.
	mentionFaceSize = ui.Space(5)
)

// channelMembers is the panel at the channel's right: who is in it, with
// their role, First marked, and their session's state; how a message reaches
// them; and Add member.
func (u *window) channelMembers(gtx C, th *ui.Theme, c api.Channel) D {
	s := &u.channels
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return th.MenuHeader(gtx, i18n.T("bots.channels.members"), strconv.Itoa(len(c.Members)))
		}),
		ui.VGap(1),
	}
	for _, m := range c.Members {
		rows = append(rows, layout.Rigid(func(gtx C) D { return u.memberRow(gtx, th, c, m) }))
	}
	rows = append(rows,
		ui.VGap(2),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, th.Footnote(i18n.T("bots.channels.howItWakes")).Layout)
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, func(gtx C) D { return u.addMember(gtx, th, c) }) }),
	)
	return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = gtx.Constraints.Max
		_ = s
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// memberRow is a member as its sidebar row reads: its look or mark, name and
// role, First after the role, and the corner of the session it answers here
// from, its seat once it has one. A click opens that session.
func (u *window) memberRow(gtx C, th *ui.Theme, c api.Channel, m api.ChannelMember) D {
	member, _ := u.model.sessionViewOf(m.SessionID)
	sv, alive := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
	if !alive {
		sv, alive = member, member.ID != ""
	}
	click := clickable(u.channels.members, m.SessionID)
	if click.Clicked(gtx) && alive {
		u.openSession(sv.projectID, sv.ID)
	}
	role := member.role
	if m.SessionID == c.First {
		role = strings.TrimPrefix(role+" · "+i18n.T("bots.channels.first"), " · ")
	}
	return th.NavRow(gtx, click, false, memberRowHeight, ui.Space(2), func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return memberAvatar(gtx, th, member.look, sv, gtx.Now) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, m.Label).Weight(font.Medium).Truncated().Layout),
			ui.Gap(1.5),
			layout.Flexed(1, th.Text(ui.TextXS, role).Muted().Truncated().Layout),
			layout.Rigid(func(gtx C) D {
				if member.look == "" {
					return D{}
				}
				return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				if !alive {
					return D{}
				}
				d, _ := u.sidebar.statusCorner(gtx, th, &sv)
				return d
			}),
		)
	})
}

// memberAvatar is a member's look playing the pose of sv, the session it
// answers from, or its provider's mark when it is no bot.
func memberAvatar(gtx C, th *ui.Theme, look string, sv sessionView, now time.Time) D {
	if look == "" {
		return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
	}
	return drawLook(gtx, look, sv.pose(now), lookSize)
}

// mentionMembers is c's members as the @ list offers them, each with its
// look standing still, as the thread draws it, or its provider's mark when it is no bot.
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

// channelCandidates are the sessions of projectID a channel may hold: every
// agent, no shell and no member's seat.
func channelCandidates(sessions []backend.Session, seats map[string]bool) []backend.Session {
	return slices.DeleteFunc(slices.Clone(sessions), func(s backend.Session) bool { return s.Kind == "shell" || seats[s.ID] })
}

// addMember is Add member and its popover: the project's sessions to search,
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
	candidates := channelCandidates(p.Sessions, u.model.channels.seats())
	panel := th.DropdownPanel(&u.root, &s.addMember, addMemberWidth, func(gtx C, th *ui.Theme) D {
		return u.memberPicks(gtx, th, c, candidates)
	}).Above()
	panel.MaxHeight = addMemberMaxHeight
	b := th.Button(&s.addButton, i18n.T("bots.channels.addMember"))
	b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeSM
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
	search := th.Input(&s.search, i18n.T("bots.channels.searchSessions"))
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

// memberPick is a session to check: its box, mark, name and role, and note at
// the right (First, in the New channel dialog).
func (u *window) memberPick(gtx C, th *ui.Theme, b *ui.Bool, sess backend.Session, note string) D {
	role := ""
	if bot, ok := u.model.bots.of(sess.ID); ok {
		role = bot.Role
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return b.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(memberPickHeight)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Checkbox(b).Layout),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, sess.Kind, ui.Space(3.5), markPixel) }),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextSM, sess.Label).Weight(font.Medium).Truncated().Layout),
				ui.Gap(1.5),
				layout.Flexed(1, th.Text(ui.TextXS, role).Muted().Truncated().Layout),
				layout.Rigid(th.Text(ui.TextXS, note).Muted().Layout),
			)
		})
	})
}
