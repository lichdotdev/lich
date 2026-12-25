package main

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A bot's own chat is an agent's with the bot leading it: its face at the
// head and at each answer, and in the middle of an empty one.
var (
	botHeadFace   = ui.Space(9)
	botEmptyFace  = ui.Space(32)
	botHeadHeight = botHeadFace + 2*ui.Space(2)
	// botEmptyName is the empty chat's name, off the text scale by the drawing.
	botEmptyName = unit.Sp(22)
)

// botHead is the head of a bot's chat and of a channel: a picture, a name and
// what follows them, on a line as tall as the picture.
func botHead(gtx C, row ...layout.FlexChild) D {
	return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2), Left: ui.Space(3), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(botHeadFace)
		// A child handed the line's height would draw at its top; the strut
		// holds the line instead, as in th.ScreenHeader.
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		gtx.Constraints.Max.Y = h
		strut := layout.Rigid(func(C) D { return D{Size: image.Pt(0, h)} })
		layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(row, strut)...)
		return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
	})
}

// botStrip is the lone bot chat's head: its face, name and role, and the GUI |
// TUI selector. An empty chat has the selector alone, the bot standing in the
// middle of it.
func (u *window) botStrip(gtx C, th *ui.Theme, sv sessionView) D {
	gtx.Constraints.Min = image.Point{}
	var row []layout.FlexChild
	if !u.chats.pane(sv.ID).start.empty {
		// the face, name and role give way, so the selector stays whole
		row = append(row, layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(lookWidget(sv.look, sv.pose(gtx.Now), botHeadFace)),
				ui.Gap(2),
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextBase, sv.Label).Weight(font.SemiBold).Truncated().Layout),
						ui.Gap(2),
						layout.Flexed(1, th.Text(ui.TextXS, sv.role).In(th.Dim()).Truncated().Layout),
					)
				}),
			)
		}))
	} else {
		row = append(row, ui.FlexSpace())
	}
	row = append(row, layout.Rigid(func(gtx C) D { return u.chatSwitch(gtx, th, sv) }),
		layout.Rigid(func(gtx C) D { return u.dockOffer(gtx, th, ui.Space(2)) }))
	return botHead(gtx, row...)
}

// botStartScreen is a bot's chat with nothing in it: its face, name and role
// over the composer at the foot.
func (u *window) botStartScreen(gtx C, th *ui.Theme, p *chatPane, sv sessionView, composer layout.Widget) {
	p.start.markFade, p.start.mark = 0, image.Point{}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			// the backdrop calms around the bot, as around the start screen's block
			p.start.centre = gtx.Constraints.Max.Div(2)
			return layout.Center.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(lookWidget(sv.look, sv.pose(gtx.Now), botEmptyFace)),
					ui.VGap(2),
					layout.Rigid(th.Text(botEmptyName, sv.Label).Weight(font.SemiBold).Layout),
					ui.VGap(1),
					layout.Rigid(th.Text(ui.TextSM, sv.role).Muted().Layout),
				)
			})
		}),
		layout.Rigid(composer),
	)
}

// ownRow is whether r is not the agent's: what the person said or did, and the
// lines that split the conversation.
func ownRow(r chatRow) bool {
	return r.kind == chatRowDay || isItemOf(r, api.ItemUser) || isItemOf(r, api.ItemCompaction)
}

// underFoldHead is whether row i stands right under an answer's head that is a
// finished turn's fold, a row of its own.
func underFoldHead(p *chatPane, shown []string, i int) bool {
	return i > 0 && p.seen[shown[i-1]].kind == chatRowDone && (i == 1 || ownRow(p.seen[shown[i-2]])) && !ownRow(p.seen[shown[i]])
}

// botRow is row i of a bot's chat: the agent's rows stand in the face's column,
// the first of an answer under the face, the name, its time and how long the
// turn worked. Only the answer under way plays a state.
func (u *window) botRow(gtx C, th *ui.Theme, p *chatPane, sv sessionView, shown []string, i int, working bool) D {
	r := p.seen[shown[i]]
	if ownRow(r) {
		return u.chatRow(gtx, th, p, sv, r)
	}
	body := func(gtx C) D {
		switch {
		case r.kind == chatRowLive && !r.compacting:
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, chatLiveParts(th, u.chatVerbs, sv.ID, r)...)
		default:
			return u.chatRow(gtx, th, p, sv, r)
		}
	}
	if i > 0 && !ownRow(p.seen[shown[i-1]]) {
		return layout.Inset{Left: channelMarkColumn}.Layout(gtx, body)
	}
	at, open := answerFrom(p, shown[i:])
	face := sv
	switch {
	case open && sv.status == statusWaiting:
	case open && working:
		face.status = statusBusy
	default:
		face.status, face.paused, face.quietAt, face.idled = "", false, time.Time{}, false
	}
	stamp := ""
	if at > 0 {
		stamp = time.UnixMilli(at).In(gtx.Now.Location()).Format(chatClock)
	}
	followed := i+1 < len(shown) && underFoldHead(p, shown, i+1)
	return u.botAnswer(gtx, th, p, face, r, stamp, body, followed)
}

// answerFrom is when the answer rows open began, unix ms, 0 for unknown, and
// whether nothing of the person's follows it: it is the one under way.
func answerFrom(p *chatPane, rows []string) (at int64, open bool) {
	for _, key := range rows {
		r := p.seen[key]
		if ownRow(r) {
			return at, false
		}
		if isItemOf(r, api.ItemAgent) {
			at = r.item.At
		}
	}
	return at, true
}

// botAnswer is an answer's first row under its head, beside the bot's face. A
// finished turn's fold is that row, and stands in the head itself; with rows
// under it, those stand beside the face, so it takes no height.
func (u *window) botAnswer(gtx C, th *ui.Theme, p *chatPane, face sessionView, r chatRow, stamp string, body layout.Widget, followed bool) D {
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := chatFace(gtx, th, face.look, face, gtx.Now)
			d.Size.X = gtx.Dp(channelMarkColumn)
			if followed {
				d.Size.Y = 0
			}
			return d
		}),
		layout.Flexed(1, func(gtx C) D {
			head := func(gtx C) D { return u.memberLineHead(gtx, th, face.Label, "", stamp) }
			if r.kind != chatRowDone {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(head), ui.VGap(1), layout.Rigid(body))
			}
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(head), ui.Gap(2),
				layout.Rigid(func(gtx C) D { return u.botWorked(gtx, th, p, r) }))
		}),
	)
}

// botWorked is a finished turn's fold in the head of its answer: how long it
// worked, or how it ended, opening what led to the answer.
func (u *window) botWorked(gtx C, th *ui.Theme, p *chatPane, r chatRow) D {
	text := chatDoneLabel(r.reason, r.took)
	if r.reason != stopCancelled && r.reason != stopError && r.took >= time.Second {
		text = i18n.T("bots.channels.workedShort", i18n.Args{"duration": chatElapsed(r.took)})
	}
	f := p.fold(r.run)
	if r.folds && f.click.Clicked(gtx) {
		p.turnFold(gtx, f)
	}
	ic := icChatClosed
	if f.open {
		ic = icChatOpen
	}
	return headLink(gtx, th, &f.click, text, r.folds, ic)
}

// memberLineHead is the line over an answer: name, role and time.
func (u *window) memberLineHead(gtx C, th *ui.Theme, label, role, stamp string) D {
	row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextBase, label).Weight(font.SemiBold).Layout)}
	if role != "" {
		row = append(row, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, role).In(th.Dim()).Layout))
	}
	if stamp != "" {
		row = append(row, ui.Gap(2), layout.Rigid(channelStamp(th, stamp)))
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, row...)
}

// headLink is what follows a message's time and opens something: muted words
// and their chevron, lit on hover.
func headLink(gtx C, th *ui.Theme, click *ui.Clickable, text string, opens bool, ic *icons.Icon) D {
	line := func(gtx C) D {
		fg := th.Dim()
		if opens && click.Hovered() {
			fg = th.Foreground
		}
		row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, text).In(fg).Layout)}
		if opens {
			row = append(row, ui.Gap(0.5), layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(3), fg) }))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	}
	if !opens {
		return line(gtx)
	}
	return click.Layout(gtx, line)
}
