package main

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// chatLeavingOpacity is how the rows a rewind would take out are drawn while
// its strip asks.
const chatLeavingOpacity = 0.45

// chatRewindUnder is message it with its Edit from here under it: the strip
// that asks, or the line saying the agent refused.
func (u *window) chatRewindUnder(gtx C, th *ui.Theme, p *chatPane, sv sessionView, it backend.ChatItem, message layout.Widget) D {
	r := p.rewind
	if r == nil || r.item.ID != it.ID {
		return message(gtx)
	}
	body := gtx.Metric.PxToDp(gtx.Sp(markdown.BodySize))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(message),
		layout.Rigid(layout.Spacer{Height: max(chatAnswerGapMin, chatAnswerGapLines*body)}.Layout),
		layout.Rigid(func(gtx C) D {
			if r.refused != "" {
				return th.Text(ui.TextSM, r.refused).Muted().Wrapped().Layout(gtx)
			}
			return u.chatRewindStrip(gtx, th, r, sv)
		}),
	)
}

// chatRewindStrip says what leaves the conversation, offers the files changed
// since, and asks.
func (u *window) chatRewindStrip(gtx C, th *ui.Theme, r *chatRewind, sv sessionView) D {
	r.drawn = true
	box := th.On(th.Raised())
	items := u.model.chat.of(sv.ID)
	rows := []layout.FlexChild{layout.Rigid(box.Text(ui.TextSM, rewindLeaves(items, r.item)).Wrapped().Layout)}
	if files := rewindFiles(box, r, items); files != nil {
		rows = append(rows, ui.VGap(2), layout.Rigid(files))
	}
	rows = append(rows, ui.VGap(3), layout.Rigid(func(gtx C) D { return u.chatRewindAnswers(gtx, box, r, sv) }))
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, box.Surface, ui.RadiusXL) },
		func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return layout.UniformInset(chatPermitPad).Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
}

// rewindLeaves counts the person's own messages from it on: what lich or the
// harness handed the agent leaves with them.
func rewindLeaves(items []backend.ChatItem, it backend.ChatItem) string {
	n := 0
	for _, o := range items {
		if o.Kind == api.ItemUser && o.Turn >= it.Turn && !isEnvelope(chatRow{kind: chatRowItem, item: o}) {
			n++
		}
	}
	if n <= 1 {
		return i18n.T("chat.rewind.last")
	}
	return i18n.T("chat.rewind.leaves", i18n.Args{"count": n})
}

// rewindFiles is the strip's line about the files changed since: counting
// them, the box that puts them back, or that they stay; nil when none changed.
func rewindFiles(th *ui.Theme, r *chatRewind, items []backend.ChatItem) layout.Widget {
	switch {
	case r.preview == nil && r.busy():
		if !r.filesStay {
			return nil
		}
		return th.Text(ui.TextSM, i18n.T("chat.rewind.filesStay")).Muted().Wrapped().Layout
	case r.preview == nil:
		return func(gtx C) D { return rewindCounting(gtx, th, r) }
	case r.preview.Restorable:
		return func(gtx C) D {
			if r.busy() {
				gtx = gtx.Disabled()
			}
			// The preview counts the lines putting the files back would write
			// and take out: what changed since is the other way round.
			return th.CheckRow(gtx, &r.files, i18n.T("chat.rewind.files", i18n.Args{
				"count": len(r.preview.Files), "added": r.preview.Deletions, "deleted": r.preview.Insertions,
			}), "")
		}
	case filesChangedFrom(items, r.item.Turn):
		return th.Text(ui.TextSM, i18n.T("chat.rewind.filesStay")).Muted().Wrapped().Layout
	}
	return nil
}

func rewindCounting(gtx C, th *ui.Theme, r *chatRewind) D {
	off := th.Checkbox(&r.files)
	off.Disabled = true
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(off.Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, i18n.T("chat.rewind.counting")).Muted().Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground) }),
	)
}

// filesChangedFrom is whether a call of items changed a file from turn on, as
// far as the conversation tells.
func filesChangedFrom(items []backend.ChatItem, turn int) bool {
	return slices.ContainsFunc(items, func(it backend.ChatItem) bool {
		return it.Turn >= turn && it.Tool != nil && it.Tool.State != api.ToolFailed && (it.Tool.Diff != "" || len(it.Tool.Files) > 0)
	})
}

// chatRewindAnswers are Cancel and the rewind itself, which takes no click
// while the agent works.
func (u *window) chatRewindAnswers(gtx C, th *ui.Theme, r *chatRewind, sv sessionView) D {
	cancel := th.Button(&r.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size, cancel.AlsoKeys, cancel.Disabled = ui.VariantGhost, ui.SizeSM, "Esc", r.busy()
	confirm := th.Button(&r.confirm, i18n.T("chat.rewind.edit"))
	confirm.Variant, confirm.Size, confirm.Busy = ui.VariantDestructive, ui.SizeSM, r.busy()
	draw := confirm.Layout
	if why := u.rewindBlocked(sv); why != "" && !r.busy() {
		confirm.Disabled = true
		draw = func(gtx C) D { return th.Tooltip(&u.root, &r.confirmTip, why).Layout(gtx, confirm.Layout) }
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
		layout.Rigid(cancel.Layout),
		ui.Gap(2),
		layout.Rigid(draw),
	)
}

// leavingFrom is the first row of shown a rewind would take out besides the
// message its strip stands under, len(shown) while none asks.
func (v *chatView) leavingFrom(shown []string) int {
	if v.rewind.asks() {
		if i := slices.Index(shown, v.rewind.item.ID); i >= 0 {
			return i + 1
		}
	}
	return len(shown)
}

// chatStripClear is the room the strip keeps over the list's foot, where the
// pill back to the end stands.
var chatStripClear = ui.Space(12)

// revealRewind scrolls a list of height high to the end of the strip that just
// opened.
func (v *chatView) revealRewind(gtx C, shown []string, high int) {
	if v.rewind == nil || !v.rewind.reveal || !v.rewind.drawn {
		return
	}
	i := slices.Index(shown, v.rewind.item.ID)
	if i < 0 {
		return
	}
	v.rewind.reveal = false
	if over := v.rowTop(shown, i) + v.heights[shown[i]] + gtx.Dp(chatStripClear) - high; over > 0 {
		v.list.Position.Offset += over
		gtx.Execute(op.InvalidateCmd{})
	}
}
