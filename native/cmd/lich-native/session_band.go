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
		u.sessionHeader(strip, th, sv, "", "", th.Foreground, nil)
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
// pane alike: the provider's mark and the session's name floating at the left, with
// no ground, cut with "…" when the room is short, then the selector and
// controls, a pane's own, which take their room first. project, when set,
// leads the name and role follows it; ink is the name's color.
func (u *window) sessionHeader(gtx C, th *ui.Theme, sv sessionView, project, role string, ink color.NRGBA, controls layout.Widget) {
	gtx.Constraints.Min = gtx.Constraints.Max
	// the name on the text's column, the controls' boxes on the boxes' one
	layout.Inset{Left: ui.Space(4), Right: balloonInset}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return u.sessionName(gtx, th, sv, project, role, ink) }),
			layout.Rigid(func(gtx C) D { return u.chatSwitch(gtx, th, sv) }),
			layout.Rigid(func(gtx C) D {
				if controls == nil {
					return D{}
				}
				return controls(gtx)
			}),
		)
	})
}

// sessionName is the bot's look, or else the provider's mark in its brand
// color as in the sidebar, and then "Cart totals a cent off": the
// project leads the name when set, and the card's label is in semibold, the
// one cut first when the room is short, all in ink: the backdrop's dots run
// behind them, and a muted name would sink into it. role, a bot's in a
// layout's pane, follows muted.
func (u *window) sessionName(gtx C, th *ui.Theme, sv sessionView, project, role string, ink color.NRGBA) D {
	gtx.Constraints.Min.X = 0
	label, look := sv.Label, sv.look
	if c, m, ok := u.model.channels.seatOf(sv.ID); ok {
		label = i18n.T("bots.channels.seatTitle", i18n.Args{"name": m.Label, "channel": c.Name})
		member, _ := u.model.sessionViewOf(m.SessionID)
		look = member.look
	}
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return memberAvatar(gtx, th, look, sv, gtx.Now, lookSize) }),
		ui.Gap(2),
	}
	if project != "" {
		row = append(row, layout.Rigid(th.Text(ui.TextSM, project+" · ").In(ink).Truncated().Layout))
	}
	name := th.Text(ui.TextSM, label).In(ink).Weight(font.SemiBold).Truncated()
	if role == "" {
		row = append(row, layout.Flexed(1, name.Layout))
	} else {
		row = append(row, layout.Flexed(1, nameAndRole(th, name, role)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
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
