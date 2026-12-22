package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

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
	return gtx.Dp(sessionBandHeight)
}

// bandedSession lays out session sv over gtx's area under the strip it names
// itself in, band tall: the terminal or the chat takes what the strip leaves.
func (u *window) bandedSession(gtx C, sv sessionView, band, foot int, bg color.NRGBA, keys bool) error {
	if band == 0 {
		return u.content(gtx, sv, wellInset(band, foot), keys)
	}
	size := gtx.Constraints.Max
	strip := gtx
	strip.Constraints = layout.Exact(image.Pt(size.X, band))
	th := u.theme.On(bg)
	u.sessionHeader(strip, th, sv, "", th.Foreground, nil)
	defer op.Offset(image.Pt(0, band)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-band, 0)))
	err := u.content(gtx, sv, wellInset(band, foot), keys)
	if bot, ok := u.model.bots.leftBy(sv.ID); ok {
		u.former.layout(gtx, u.theme, u, sv, bot)
	}
	return err
}

// sessionHeader is a session's header, alone on the stage and as a layout's
// pane alike: the provider's mark and the session's name floating at the left, with
// no ground, cut with "…" when the room is short, then the selector and
// controls, a pane's own, which take their room first. project, when set,
// leads the name; ink is the name's color.
func (u *window) sessionHeader(gtx C, th *ui.Theme, sv sessionView, project string, ink color.NRGBA, controls layout.Widget) {
	gtx.Constraints.Min = gtx.Constraints.Max
	// the name on the text's column, the controls' boxes on the boxes' one
	layout.Inset{Left: ui.Space(4), Right: balloonInset}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return u.sessionName(gtx, th, sv, project, ink) }),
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
// behind them, and a muted name would sink into it.
func (u *window) sessionName(gtx C, th *ui.Theme, sv sessionView, project string, ink color.NRGBA) D {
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
	row = append(row, layout.Flexed(1, th.Text(ui.TextSM, label).In(ink).Weight(font.SemiBold).Truncated().Layout))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// wellInset is where a terminal's well stands in the area under its session's
// header, head tall, and over its footer's band, foot tall: the island's edge
// from the sides, and from the top and the foot where no band keeps it.
func wellInset(head, foot int) layout.Inset {
	in := layout.Inset{Left: balloonInset, Right: balloonInset}
	if head == 0 {
		in.Top = balloonInset
	}
	if foot == 0 {
		in.Bottom = balloonInset
	}
	return in
}

// fillWell paints session id's terminal background in the well inset keeps
// in area, nothing while it has no terminal yet.
func (u *window) fillWell(gtx C, id string, area image.Rectangle, inset layout.Inset) color.NRGBA {
	bg := u.terms.backgroundOf(id)
	if bg.A == 0 {
		return bg
	}
	well := image.Rectangle{
		Min: area.Min.Add(image.Pt(gtx.Dp(inset.Left), gtx.Dp(inset.Top))),
		Max: area.Max.Sub(image.Pt(gtx.Dp(inset.Right), gtx.Dp(inset.Bottom))),
	}
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(well, gtx.Dp(ui.InnerRadius(ui.RadiusIsland, balloonInset))).Op(gtx.Ops))
	return bg
}
