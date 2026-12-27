package main

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icChatNotice = icons.Lucide("info")

// noticeTitles are the catalog keys of what each kind of notice says happened.
// A failed turn's row is titled by how long it ran instead.
var noticeTitles = map[string]string{
	api.NoticeNotStarted:         "chat.notice.notStarted",
	api.NoticeNotResumed:         "chat.notice.notResumed",
	api.NoticeResumedEmpty:       "chat.notice.resumedEmpty",
	api.NoticeNotReadBack:        "chat.notice.notReadBack",
	api.NoticeSettingNotSet:      "chat.notice.settingNotSet",
	api.NoticeNoModel:            "chat.notice.noModel",
	api.NoticeNoModels:           "chat.notice.noModels",
	api.NoticeCommandFailed:      "chat.notice.commandFailed",
	api.NoticeQuestionUnread:     "chat.notice.questionUnread",
	api.NoticePluginsNotReloaded: "chat.notice.pluginsNotReloaded",
}

// isFailureNotice is whether it is the notice that says why a turn failed.
func isFailureNotice(it backend.ChatItem) bool {
	switch it.Notice {
	case api.NoticeTurnFailed, api.NoticeAgentExited, api.NoticeNotLoggedIn:
		return true
	}
	return false
}

// failedRows puts the time of turn's failure on its notice and reports
// whether it has one: the row that says it then stands for the line a failed
// turn ends on.
func failedRows(rows []chatRow) bool {
	sent, found := int64(0), false
	for i, r := range rows {
		switch {
		case isItemOf(r, api.ItemUser):
			sent = r.item.At
		case isItemOf(r, api.ItemNotice) && isFailureNotice(r.item):
			found = true
			if sent > 0 {
				rows[i].took = time.Duration(max(r.item.At-sent, 0)) * time.Millisecond
			}
		}
	}
	return found
}

// chatNotice is a line lich or the provider says about the session: what
// happened, why, and what it leads to. One of no kind this window knows is
// read whole.
func (u *window) chatNotice(gtx C, th *ui.Theme, p *chatPane, sv sessionView, r chatRow) D {
	it := r.item
	line := noticeLine{icon: icChatNotice, ink: th.MutedForeground, titleInk: th.Foreground, detail: expandTabs(it.Detail)}
	switch key := noticeTitles[it.Notice]; {
	case isFailureNotice(it):
		line.icon, line.ink, line.titleInk = icChatFail, th.Destructive, th.Destructive
		line.title = chatDoneLabel(stopError, r.took)
		// the tray's button logs in, so the provider's own way of asking for it is left out
		if it.Login && u.loginBook(sv) != nil {
			line.detail = i18n.T("chat.notice.loginDetail")
		}
		if it.Notice == api.NoticeAgentExited {
			line.detail = i18n.T("chat.notice.agentExited")
			if it.Detail != "" {
				line.detail += "\n" + expandTabs(it.Detail)
			}
		}
		line.end = u.sendAgain(gtx, th, p, sv, it)
	case key != "":
		line.title = i18n.T(key, i18n.Args{"provider": u.providerName(sv)})
	default:
		line.detail = expandTabs(it.Text)
	}
	return line.layout(gtx, th)
}

// sendAgain is the failed row's button, nil where the message cannot go
// again: the backend did not offer it, a turn runs, or the login it needs is
// still to be done.
func (u *window) sendAgain(gtx C, th *ui.Theme, p *chatPane, sv sessionView, it backend.ChatItem) layout.Widget {
	if !it.Again || u.model.chat.isRunning(sv.ID) || it.Login && u.loginWaits(sv, it) {
		return nil
	}
	click := p.note("again:" + it.ID)
	if click.Clicked(gtx) {
		id := sv.ID
		go func() { u.chatFailed(u.client.For(id).ChatSendAgain(u.ctx, id)) }()
	}
	b := th.Button(click, i18n.T("chat.notice.sendAgain"))
	b.Variant, b.Size = ui.VariantGhost, ui.SizeXS
	return b.Layout
}

// noticeLine is one row of the conversation that is not anyone's words: an
// icon, what happened, the detail muted and, at the right edge, what it leads
// to.
type noticeLine struct {
	icon          *icons.Icon
	ink, titleInk color.NRGBA
	title, detail string
	end           layout.Widget
}

// layout draws the detail beside the title where it fits on one line, and
// under it, over the title's column, where it does not.
func (n noticeLine) layout(gtx C, th *ui.Theme) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return noticeSlot(gtx, func(gtx C) D { return n.icon.Layout(gtx, shellGlyph, n.ink) }) }),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			// the words take the row's width: what it leads to stands at the edge
			d := n.words(gtx, th)
			d.Size.X = gtx.Constraints.Max.X
			return d
		}),
	}
	if n.end != nil {
		children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D { return noticeSlot(gtx, n.end) }))
	}
	return layout.Flex{}.Layout(gtx, children...)
}

// noticeSlot centres w in the height of the row's first line.
func noticeSlot(gtx C, w layout.Widget) D {
	gtx.Constraints.Min = image.Pt(0, gtx.Dp(chatToolRow))
	return layout.W.Layout(gtx, w)
}

func (n noticeLine) words(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min = image.Point{}
	title := th.Text(ui.TextSM, n.title).Weight(font.Medium).In(n.titleInk).Wrapped()
	detail := th.Text(ui.TextSM, n.detail).Muted().Wrapped()
	switch {
	case n.title == "":
		return noticeFirstLine(detail.Layout)(gtx)
	case n.detail == "":
		return noticeFirstLine(title.Layout)(gtx)
	}
	width := textWidth(gtx, th.Text(ui.TextSM, n.title).Weight(font.Medium)) + gtx.Dp(ui.Space(2)) + textWidth(gtx, th.Text(ui.TextSM, n.detail))
	if !strings.Contains(n.detail, "\n") && width <= gtx.Constraints.Max.X {
		return noticeFirstLine(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(title.Layout), ui.Gap(2), layout.Rigid(detail.Layout))
		})(gtx)
	}
	return noticeFirstLine(func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title.Layout), ui.VGap(0.5), layout.Rigid(detail.Layout))
	})(gtx)
}

// noticeFirstLine stands w's first line of text in the middle of the icon's row.
func noticeFirstLine(w layout.Widget) layout.Widget {
	return func(gtx C) D {
		m := op.Record(gtx.Ops)
		d := w(gtx)
		call := m.Stop()
		line := gtx.Sp(ui.TextSM) * 3 / 2
		drop := max(gtx.Dp(chatToolRow)-line, 0) / 2
		off := op.Offset(image.Pt(0, drop)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		d.Size.Y = max(d.Size.Y+drop, gtx.Dp(chatToolRow))
		return d
	}
}
