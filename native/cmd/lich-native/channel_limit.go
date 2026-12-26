package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A channel shows what its members' seats spend: each one's context on its
// card, and the plan limit of the accounts behind them, on the card and as the
// chat's notice over the composer, one line an account.

// limitAccount is the login a seat spends: seats that match share one reading
// and one line. It is the profile rather than the reading's Account, a display
// name that may be empty, and the reading is by profile rather than by session,
// which only a running process answers for, and a seat has none until woken or
// after it stops.
type limitAccount struct{ server, kind, profile string }

// accountOf is the account sv spends, false for one lich reads no plan of: a
// seat there has no limit rather than the machine login's.
func accountOf(sv sessionView) (limitAccount, bool) {
	a := limitAccount{server: backend.ServerOf(sv.ID), kind: sv.Kind}
	prov, _ := profileProviderOf(sv.Kind)
	if profileQuotaKey(prov, sv.Profile) != "" {
		a.profile = sv.Profile
	}
	return a, profileReadable(prov, sv.Profile)
}

// key is the planQuota key of the account's reading.
func (a limitAccount) key() string {
	prov, _ := profileProviderOf(a.kind)
	return backend.Key(a.server, profileQuotaKey(prov, a.profile))
}

// sidebarAccount is a as the usage dialog draws it: its reading and resets,
// with no logins to switch between.
func (a limitAccount) sidebarAccount() sidebarAccount {
	s := sidebarAccount{kind: a.kind, key: a.key(), readable: true}
	s.profile.kind, s.profile.choice.shown = a.kind, effectiveProfile(a.profile)
	return s
}

// channelLimit names a usage line: the dismissal of one is kept by it.
type channelLimit struct {
	channel string
	account limitAccount
}

// accountLimit is a line: an account near its limit and the members on it.
type accountLimit struct {
	account limitAccount
	notice  limitNotice
	plan    backend.QuotaPlan
	members []api.ChannelMember
}

// seatSession is the session m talks in the channel from, false before its
// first wake there.
func (u *window) seatSession(m api.ChannelMember) (sessionView, bool) {
	if m.Seat == "" {
		return sessionView{}, false
	}
	return u.model.sessionViewOf(m.Seat)
}

// accountLimits are the lines of c, the fullest first. It keeps the reading of
// every seat's account watched while the channel is drawn, as a chat's
// composer keeps its session's.
func (u *window) accountLimits(c api.Channel) []accountLimit {
	var accounts []limitAccount
	members := map[limitAccount][]api.ChannelMember{}
	for _, m := range c.Members {
		sv, ok := u.seatSession(m)
		if !ok {
			continue
		}
		a, readable := accountOf(sv)
		if !readable {
			continue
		}
		if members[a] == nil {
			accounts = append(accounts, a)
			u.chats.followQuota(u.model.quota, a.key())
		}
		members[a] = append(members[a], m)
	}
	var lines []accountLimit
	for _, a := range accounts {
		plan, read := planFor(u.model.quota.plans(a.key()), a.kind)
		if n, ok := limitNoticeOf(plan, read); ok {
			lines = append(lines, accountLimit{account: a, notice: n, plan: plan, members: members[a]})
		}
	}
	slices.SortStableFunc(lines, func(a, b accountLimit) int {
		return cmp.Or(cmp.Compare(b.notice.step, a.notice.step), cmp.Compare(b.notice.window.Percent, a.notice.window.Percent))
	})
	return lines
}

// channelLimits draws c's usage lines on the tray over its composer, nothing
// while no account is near its limit or the person closed them.
func (u *window) channelLimits(gtx C, th *ui.Theme, c api.Channel) D {
	var shown []accountLimit
	for _, line := range u.accountLimits(c) {
		l := u.channels.limit(channelLimit{c.ID, line.account})
		if l.link.Clicked(gtx) || l.reset.Clicked(gtx) {
			u.usage.open, u.usage.of = true, &line.account
		}
		l.dismissAct(gtx, line.notice)
		if !l.dismissed.hides(line.notice) {
			shown = append(shown, line)
		}
	}
	if len(shown) == 0 {
		return D{}
	}
	return trayBox(gtx, th, func(gtx C, on *ui.Theme) D {
		rows := make([]layout.FlexChild, len(shown))
		for i, line := range shown {
			l := u.channels.limit(channelLimit{c.ID, line.account})
			acts := limitActions{
				resets: line.account.kind == claudeKind && len(line.plan.Resets) > 0,
				faces:  u.limitFaces(th, l, line.members),
			}
			rows[i] = layout.Rigid(func(gtx C) D { return u.limitRow(gtx, on, l, line.notice, acts) })
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (s *channelsScreen) limit(k channelLimit) *chatLimit {
	l, ok := s.limits[k]
	if !ok {
		if s.limits == nil {
			s.limits = map[channelLimit]*chatLimit{}
		}
		l = &chatLimit{}
		s.limits[k] = l
	}
	return l
}

// limitFaces are the members on a line's account, their names in the tooltip.
func (u *window) limitFaces(th *ui.Theme, l *chatLimit, members []api.ChannelMember) layout.Widget {
	names := make([]string, len(members))
	faces := make([]layout.FlexChild, 0, 2*len(members))
	for i, m := range members {
		names[i] = m.Label
		if i > 0 {
			faces = append(faces, ui.Gap(0.5))
		}
		faces = append(faces, layout.Rigid(func(gtx C) D { return stillFace(gtx, th, u.model.authorView(m.SessionID), ui.Space(4.5)) }))
	}
	// the room on both sides is the faces' own, which leaves with them
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(1), Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return th.Tooltip(&u.root, &l.facesTip, strings.Join(names, ", ")).Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, faces...)
			})
		})
	}
}

// memberUsage is a card's context of m's seat and, from limitWarnAt on, the
// limit of the account it spends: nothing for a member never woken here or a
// provider that reports neither.
func (u *window) memberUsage(gtx C, th *ui.Theme, m api.ChannelMember) D {
	sv, ok := u.seatSession(m)
	if !ok {
		return D{}
	}
	var blocks []layout.Widget
	block := func(title string, percent int, fill layout.Widget, under ...layout.Widget) {
		rows := append([]layout.Widget{tipHead(th, title, fmt.Sprintf("%d%%", percent)), fill}, under...)
		blocks = append(blocks, ui.Stack(1.5, rows...))
	}
	gauge := func(percent int, tone func() usageTone) layout.Widget {
		return func(gtx C) D {
			color := th.Foreground
			if t := tone(); t != toneMuted {
				color = toneColor(th, t)
			}
			return th.GaugeBar(gtx, percent, color)
		}
	}
	if usage, ok := u.model.usage.get(sv.ID); ok {
		block(i18n.T("shell.footerSession.context"), usage.Percent,
			gauge(usage.Percent, func() usageTone { return contextBarTone(usage.Percent) }))
	}
	a, readable := accountOf(sv)
	if n, ok := limitNoticeOf(planFor(u.model.quota.plans(a.key()), a.kind)); readable && ok {
		title, _, _, args := limitWords(n.window)
		var under []layout.Widget
		if reset := limitResetSentence(n, gtx.Now); reset != "" {
			under = append(under, th.Text(ui.TextXS, reset).Muted().Layout)
		}
		block(i18n.T(title, args), n.window.Percent,
			func(gtx C) D { return th.GaugeBar(gtx, n.window.Percent, limitTone(th, n.step)) }, under...)
	}
	if len(blocks) == 0 {
		return D{}
	}
	return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D {
		return rowInsetOf(gtx, ui.Stack(3, blocks...))
	})
}
