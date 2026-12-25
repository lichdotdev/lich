package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// sessionBandHeight is what a lone agent session's terminal gives up at its
// top: a header's line with the island's edge over and under it, the mirror of
// balloonBand, in whole rows once the grid rounds it down.
var sessionBandHeight = balloonInset + ui.ScreenHeaderHeight + balloonInset

// sessionBand is the height the stage's lone session leaves the strip at its
// top, 0 where there is none. It follows the session's kind, as ptyBand does,
// so the grid is resized once however the agent in its PTY comes and goes. A
// layout's panes have their own header, a plain terminal, a service's console
// and Home carry no strip, and an open Git panel does not take it back: it
// rises from the foot.
func (u *window) sessionBand(gtx C, v stageView) int {
	if v.home || v.hasConsole || v.hasLayout || !v.hasActive || v.active.Kind == "shell" {
		return 0
	}
	if v.active.View == api.ViewChat {
		if v.active.look != "" {
			return gtx.Dp(botHeadHeight)
		}
	}
	return gtx.Dp(sessionBandHeight)
}

// bandedSession lays out session sv over gtx's area under the strip it names
// itself in, band tall: the terminal or the chat takes what the strip leaves.
func (u *window) bandedSession(gtx C, sv sessionView, band, foot int, bg color.NRGBA, keys bool) error {
	if band == 0 {
		return u.content(gtx, sv, terminalInset(band, foot), keys)
	}
	size := gtx.Constraints.Max
	strip := gtx
	strip.Constraints = layout.Exact(image.Pt(size.X, band))
	th := u.theme.Grounded(bg)
	if sv.look != "" && sv.View == api.ViewChat {
		u.botStrip(strip, th, sv)
	} else {
		u.sessionHeader(strip, th, sv, "", "", th.Foreground, nil, func(gtx C) D { return u.dockOffer(gtx, th, ui.Space(2)) })
	}
	defer op.Offset(image.Pt(0, band)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-band, 0)))
	err := u.content(gtx, sv, terminalInset(band, foot), keys)
	if bot, ok := u.model.bots.leftBy(sv.ID); ok {
		u.former.layout(gtx, u.theme, u, sv, bot)
	}
	return err
}

// sessionHeader is a session's header, alone on the stage and as a layout's
// pane alike: the session's name floating at the left, with
// no ground, cut with "…" when the room is short, then the selector and
// controls, a pane's own, which take their room first. yielding, nil for none,
// stands between them only while the name is whole beside it. project, when
// set, leads the name and role follows it; ink is the name's color.
func (u *window) sessionHeader(gtx C, th *ui.Theme, sv sessionView, project, role string, ink color.NRGBA, yielding, controls layout.Widget) {
	gtx.Constraints.Min = gtx.Constraints.Max
	// the name on the text's column, the controls' boxes on the boxes' one
	layout.Inset{Left: ui.Space(4), Right: balloonInset}.Layout(gtx, func(gtx C) D {
		free := gtx
		free.Constraints.Min.X = 0
		selector, drawSelector := recordedWidget(free, func(gtx C) D { return u.chatSwitch(gtx, th, sv) })
		end, drawEnd := recordedWidget(free, controls)
		room := gtx.Constraints.Max.X - selector.Size.X - end.Size.X
		if selector.Size.X+end.Size.X > 0 {
			room -= gtx.Dp(ui.Space(2))
		}
		between, drawBetween := recordedWidget(free, yielding)
		if u.headerNameWidth(gtx, th, sv, project, role)+between.Size.X > room {
			between, drawBetween = recordedWidget(free, nil)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				share := gtx.Constraints.Max.X
				gtx.Constraints.Max.X = max(room-between.Size.X, 0)
				d := u.sessionName(gtx, th, sv, project, role, ink)
				return D{Size: image.Pt(share, d.Size.Y), Baseline: d.Baseline}
			}),
			layout.Rigid(drawSelector), layout.Rigid(drawBetween), layout.Rigid(drawEnd),
		)
	})
}

// recordedWidget lays w out to learn its size, and answers the widget that
// draws what it laid; a nil w is nothing.
func recordedWidget(gtx C, w layout.Widget) (D, layout.Widget) {
	var d D
	m := op.Record(gtx.Ops)
	if w != nil {
		d = w(gtx)
	}
	call := m.Stop()
	return d, func(gtx C) D {
		call.Add(gtx.Ops)
		return d
	}
}

// headerName is what a session's header calls it and the look beside that: a
// channel seat's are its member's.
func (u *window) headerName(sv sessionView) (label, look string) {
	if c, m, ok := u.model.channels.seatOf(sv.ID); ok {
		member, _ := u.model.sessionViewOf(m.SessionID)
		return i18n.T("bots.channels.seatTitle", i18n.Args{"name": m.Label, "channel": c.Name}), member.look
	}
	return sv.Label, sv.look
}

// headerNameWidth is the width sessionName takes with nothing cut.
func (u *window) headerNameWidth(gtx C, th *ui.Theme, sv sessionView, project, role string) int {
	label, look := u.headerName(sv)
	w := textWidth(gtx, th.Text(ui.TextSM, label).Weight(font.SemiBold))
	if look != "" {
		w += gtx.Dp(lookSize) + gtx.Dp(ui.Space(2))
	}
	if project != "" {
		w += textWidth(gtx, th.Text(ui.TextSM, project+" · "))
	}
	if role != "" {
		w += gtx.Dp(ui.Space(2)) + textWidth(gtx, th.Text(ui.TextXS, role))
	}
	return w
}

// sessionName is a bot's look, and then "Cart totals a cent off": the
// project leads the name when set, and the card's label is in semibold, all
// in ink: the backdrop's dots run behind them, and a muted name would sink
// into it. The name always stays, so in a short room the look goes and the
// project is cut first. role, a bot's in a layout's pane, follows muted.
func (u *window) sessionName(gtx C, th *ui.Theme, sv sessionView, project, role string, ink color.NRGBA) D {
	gtx.Constraints.Min.X = 0
	label, look := u.headerName(sv)
	var row []layout.FlexChild
	if look != "" && gtx.Constraints.Max.X >= gtx.Dp(lookSize)+gtx.Dp(ui.Space(2))+gtx.Dp(minNameRoom) {
		row = append(row, layout.Rigid(func(gtx C) D { return memberAvatar(gtx, th, look, sv, gtx.Now, lookSize) }), ui.Gap(2))
	}
	if project != "" {
		row = append(row, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(minNameRoom), 0)
			return th.Text(ui.TextSM, project+" · ").In(ink).Truncated().Layout(gtx)
		}))
	}
	name := th.Text(ui.TextSM, label).In(ink).Weight(font.SemiBold).Truncated()
	row = append(row, layout.Flexed(1, func(gtx C) D { return nameThenRole(gtx, th, name, role) }))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// nameThenRole is the name and, muted after it, a bot's role, which shows
// only while the name is whole with room left to read it.
func nameThenRole(gtx C, th *ui.Theme, name ui.LabelStyle, role string) D {
	// held taller by the row around them, the words would stand at its top
	gtx.Constraints.Min.Y = 0
	if role == "" || textWidth(gtx, name)+gtx.Dp(ui.Space(2))+gtx.Dp(minRoleRoom) > gtx.Constraints.Max.X {
		return name.Layout(gtx)
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(name.Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, role).Muted().Truncated().Layout))
}

// terminalInset is what a session's terminal keeps in its island beyond
// terminalPadding: its text 16 from both sides, on the header's column, and
// the island's edge from the top and the foot where no band keeps it.
func terminalInset(head, foot int) layout.Inset {
	in := layout.Inset{Left: ui.Space(4) - terminalPadding.Left, Right: ui.Space(4) - terminalPadding.Right}
	if head == 0 {
		in.Top = balloonInset
	}
	if foot == 0 {
		in.Bottom = balloonInset
	}
	return in
}

// minNameRoom is the least of a session's name a header keeps.
var minNameRoom = ui.Space(16)

// minRoleRoom is the least of a role worth drawing after the name.
var minRoleRoom = ui.Space(12)
