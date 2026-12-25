package main

import (
	"image"
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// commentBoxWidth is the box's, less in a narrower pane; commentBoxLift the
	// room between it and its passage, commentBoxEdge from the pane's edges.
	commentBoxWidth = ui.Space(120)
	commentBoxLift  = unit.Dp(3)
	commentBoxEdge  = ui.Space(2)
	// commentPopoverPad is what ui.PopoverPanel keeps from its edge, part of
	// the box's own room around its text and its buttons.
	commentPopoverPad = ui.Space(1)
	commentPadX       = ui.Space(3) - commentPopoverPad
	commentPadY       = ui.Space(2)
	commentFootPad    = chatFootPad - commentPopoverPad
	// commentTextMin and commentTextMax are 3 and 10 lines of the box's text.
	commentTextMin = ui.Space(15) + 2*commentPadY
	commentTextMax = ui.Space(50) + 2*commentPadY
	commentSendGap = ui.Space(1)
	commentTipGap  = ui.Space(2)
)

// commentElsewhere is farther than a window reaches from the box.
const commentElsewhere = 1 << 20

// commentBox is the box a comment is written in. Whoever opens it says where
// what it is about stands, and does what the person chose.
type commentBox struct {
	editor widget.Editor
	// prompt is what the empty box asks, adds what its + does, and wordsOnly
	// whether + waits for words as the arrow does.
	prompt, adds      string
	wordsOnly         bool
	undo              ui.EditHistory
	bar               widget.Scrollbar
	add, send         ui.Clickable
	addTip, sendTip   ui.Tooltip
	ground, elsewhere struct{ _ byte }
	// under is whether the box stands under its anchor: it changes sides only
	// where it does not fit the one it is on.
	placed, under bool
}

// commentAct is what the person did in the box: commentLeft is a press outside
// it, commentSend comes only with words, and so does commentAdd where the box
// is wordsOnly.
type commentAct int

const (
	commentNone commentAct = iota
	commentAdd
	commentSend
	commentShut
	commentLeft
)

// start puts text in the box, the caret at its end, with what it asks and what
// its + does.
func (b *commentBox) start(text, prompt, adds string) {
	b.prompt, b.adds = prompt, adds
	b.editor.Submit = true
	b.editor.SetText(text)
	b.editor.SetCaret(b.editor.Len(), b.editor.Len())
}

// words is what the box holds to say, without the blank ends.
func (b *commentBox) words() string { return strings.TrimSpace(b.editor.Text()) }

// acts reads the box's buttons and keys before it is drawn: Enter adds,
// Ctrl+Enter (Cmd+Enter on macOS) sends, Escape shuts it. Ctrl+Enter is taken
// with no words too, or the field would break the line.
func (b *commentBox) acts(gtx C, overlays *ui.OverlayCount) commentAct {
	if b.pressedOutside(gtx) {
		return commentLeft
	}
	var add, send, shut bool
	filters := []event.Filter{
		key.Filter{Focus: &b.editor, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &b.editor, Name: key.NameEnter, Required: key.ModShortcut},
		key.Filter{Focus: &b.editor, Name: key.NameEscape},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		overlays.Took(gtx, ev)
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			shut = shut || e.Name == key.NameEscape
			send = send || e.Name != key.NameEscape
		}
	}
	b.undo.Handle(gtx, &b.editor)
	for {
		ev, ok := b.editor.Update(gtx)
		if !ok {
			break
		}
		_, enter := ev.(widget.SubmitEvent)
		add = add || enter
	}
	add, send = b.add.Clicked(gtx) || add, b.send.Clicked(gtx) || send
	switch {
	case send && b.words() != "":
		return commentSend
	case add && (b.words() != "" || !b.wordsOnly):
		return commentAdd
	case shut:
		return commentShut
	}
	return commentNone
}

// pressedOutside is whether a press landed anywhere but on the box.
func (b *commentBox) pressedOutside(gtx C) bool {
	outside := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.elsewhere, Kinds: pointer.Press | pointer.Release})
		if !ok {
			return outside
		}
		e, ok := ev.(pointer.Event)
		outside = outside || ok && e.Kind == pointer.Press
	}
}

// layout draws the box over or under anchor, both in gtx's room, which runs on
// to bottom under it, and over all that is drawn there.
func (b *commentBox) layout(gtx C, th *ui.Theme, root *ui.Root, anchor image.Rectangle, bottom int) {
	edge, lift := gtx.Dp(commentBoxEdge), gtx.Dp(commentBoxLift)
	width := min(gtx.Dp(commentBoxWidth), gtx.Constraints.Max.X-2*edge)
	over, under := anchor.Min.Y-lift-edge, bottom-edge-anchor.Max.Y-lift
	m := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(width, max(over, under, 0))}
	d := b.panel(inner, th, root)
	call := m.Stop()
	if b.under {
		b.under = under >= d.Size.Y || over < d.Size.Y && under > over
	} else {
		b.under = over < d.Size.Y && (under >= d.Size.Y || under > over)
	}
	y := anchor.Min.Y - lift - d.Size.Y
	if b.under {
		y = anchor.Max.Y + lift
	}
	b.placed = true
	m = op.Record(gtx.Ops)
	b.layElsewhere(gtx)
	at := op.Offset(image.Pt(max(min(anchor.Min.X, gtx.Constraints.Max.X-edge-width), edge), max(min(y, bottom-edge-d.Size.Y), edge))).Push(gtx.Ops)
	b.takePointer(gtx, d.Size)
	call.Add(gtx.Ops)
	at.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// layElsewhere hears a press anywhere in the window: the box, laid over it,
// takes its own.
func (b *commentBox) layElsewhere(gtx C) {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Min: image.Pt(-commentElsewhere, -commentElsewhere), Max: image.Pt(commentElsewhere, commentElsewhere)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &b.elsewhere)
}

// takePointer keeps the pointer over a box of size from what is under it.
func (b *commentBox) takePointer(gtx C, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &b.ground)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &b.ground, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll, ScrollY: noteScrollRange}); !ok {
			return
		}
	}
}

// panel is the box drawn: the text, and at its foot, on the right, + and the
// arrow.
func (b *commentBox) panel(gtx C, th *ui.Theme, root *ui.Root) D {
	return th.PopoverPanel(gtx, func(gtx C, th *ui.Theme) D {
		m := op.Record(gtx.Ops)
		foot := layout.Inset{Right: commentFootPad, Bottom: commentFootPad}.Layout(gtx, func(gtx C) D { return b.foot(gtx, th, root) })
		footCall := m.Stop()
		ta := th.Textarea(&b.editor, b.prompt)
		ta.Bare, ta.History, ta.Scrollbar = true, &b.undo, &b.bar
		ta.MinHeight = commentTextMin
		ta.MaxHeight = min(commentTextMax, gtx.Metric.PxToDp(max(gtx.Constraints.Max.Y-foot.Size.Y, 1)))
		ta.PadX, ta.PadY = commentPadX, commentPadY
		d := ta.Layout(gtx)
		defer op.Offset(image.Pt(0, d.Size.Y)).Push(gtx.Ops).Pop()
		footCall.Add(gtx.Ops)
		return D{Size: image.Pt(d.Size.X, d.Size.Y+foot.Size.Y)}
	})
}

// foot is + and the arrow, their names and keys in tooltips that stand
// on the row's empty side, over no text.
func (b *commentBox) foot(gtx C, th *ui.Theme, root *ui.Root) D {
	add := th.Button(&b.add, "")
	add.Icon, add.Variant, add.Size = icPlus, ui.VariantGhost, ui.SizeIconSM
	send := th.Button(&b.send, "")
	send.Icon, send.Variant, send.Size = icChatSend, ui.VariantPrimary, ui.SizeIconSM
	if b.words() == "" {
		send.Variant, send.Disabled = ui.VariantDefault, true
		add.Disabled = b.wordsOnly
	}
	add.Radius, send.Radius = composerSendRadius, composerSendRadius
	add.IconSize, send.IconSize = composerSendIcon, composerSendIcon
	enter := formatCombo(combo{Key: "Enter"}, runtime.GOOS == "darwin")
	addTip := th.TooltipCard(root, &b.addTip, commentTip(th, b.adds, enter))
	sendTip := th.TooltipCard(root, &b.sendTip, commentTip(th, i18n.T("chat.queue.sendNow"), ctrlEnterCap()))
	addTip.Side, addTip.Offset = ui.SideLeft, commentTipGap
	sendTip.Side, sendTip.Offset = ui.SideLeft, commentTipGap+ui.Space(7)+commentSendGap
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		ui.FlexSpace(),
		layout.Rigid(func(gtx C) D { return addTip.Layout(gtx, add.Layout) }),
		layout.Rigid(layout.Spacer{Width: commentSendGap}.Layout),
		layout.Rigid(func(gtx C) D { return sendTip.Layout(gtx, send.Layout) }),
	)
}

// commentTip is what a button does, then its key.
func commentTip(th *ui.Theme, does, keys string) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, does).Layout),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, keys).Muted().Layout),
		)
	}
}
