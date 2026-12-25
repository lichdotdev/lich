package main

import (
	"image"
	"math"
	"runtime"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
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

	// chatCommentsMax is how tall the composer's comments stand before they
	// scroll, chatCommentGap the room between two and around the line under
	// them, and chatCommentRight what a comment's text leaves at its right,
	// under the ×.
	chatCommentsMax  = ui.Space(60)
	chatCommentGap   = ui.Space(3)
	chatCommentRight = ui.Space(8)
	chatCommentBar   = ui.Space(0.5)
	chatCommentBarH  = ui.Space(5)
)

// commentPlaceFrames is how many frames the box waits for its passage to say
// where it is: one draws its tags and the next reads them.
const commentPlaceFrames = 2

// commentElsewhere is farther than a window reaches from the box.
const commentElsewhere = 1 << 20

// commentPlace is where the box stands: at in the messages' room, under is
// whether it is under its passage.
type commentPlace struct {
	at     image.Point
	placed bool
	under  bool
	waited int
	seen   commentSeen
}

// commentSeen is what moves the messages: how the list and its room were at the
// end of a frame, which is what the tags read in the next one answer from.
type commentSeen struct {
	position layout.Position
	lead     int
	room     image.Point
}

// commentButton is Links.Comment for p's messages: Comment on a popover, which
// opens the box on the selection. metric is the window's, which a message
// drawn at its own size has scaled.
func (u *window) commentButton(p *chatPane, th *ui.Theme, metric unit.Metric) func(gtx C, on markdown.Passage) D {
	return func(gtx C, on markdown.Passage) D {
		gtx.Metric = metric
		if p.commentSel.Clicked(gtx) {
			p.commentOn(on)
			p.md.DropSelection()
			gtx.Execute(op.InvalidateCmd{})
		}
		b := th.On(th.Popover).Button(&p.commentSel, i18n.T("chat.comment.add"))
		b.Icon, b.Variant, b.Size = icComment, ui.VariantGhost, ui.SizeXS
		m := op.Record(gtx.Ops)
		d := b.Layout(gtx)
		call := m.Stop()
		gtx.Constraints.Max.X = d.Size.X + 2*gtx.Dp(commentPopoverPad)
		return th.PopoverPanel(gtx, func(gtx C, _ *ui.Theme) D {
			call.Add(gtx.Ops)
			return d
		})
	}
}

// layoutCommentBox draws the open box over the messages, whose room gtx is;
// the pane runs on to bottom under it. It is laid out after the messages.
func (u *window) layoutCommentBox(gtx C, th *ui.Theme, p *chatPane, bottom int) {
	func() {
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.view)
	}()
	b := p.commentBox
	if b == nil {
		return
	}
	pl := &b.place
	seen := commentSeen{position: p.list.Position, lead: p.lead, room: gtx.Constraints.Max}
	if seen != pl.seen {
		// the tags answer for the last frame: one more reads this one
		gtx.Execute(op.InvalidateCmd{})
	}
	view, drawn := gtx.Source.Origin(&p.view)
	from, to, onScreen := b.passage(gtx, view, seen)
	pl.seen = seen
	switch {
	case !drawn && pl.placed:
		// under a dialog nothing answers, and the box stays where it is
	case !onScreen && !pl.placed && pl.waited < commentPlaceFrames:
		pl.waited++
		gtx.Execute(op.InvalidateCmd{})
		return
	case !onScreen:
		// out of sight or gone, its passage leaves the box over the composer
		if !pl.placed {
			from.X = (gtx.Constraints.Max.X - chatColumnWidth(gtx, gtx.Constraints.Max.X, u.chatWidth)) / 2
		}
		from = image.Pt(from.X, gtx.Constraints.Max.Y+gtx.Dp(commentBoxLift))
		to = image.Pt(from.X, math.MaxInt32/2)
	}
	edge, lift := gtx.Dp(commentBoxEdge), gtx.Dp(commentBoxLift)
	width := min(gtx.Dp(commentBoxWidth), gtx.Constraints.Max.X-2*edge)
	over, under := from.Y-lift-edge, bottom-edge-to.Y-lift
	m := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(width, max(over, under, 0))}
	if !drawn && pl.placed {
		inner.Constraints.Max.Y = bottom - 2*edge
	}
	d := u.commentPanel(inner, th, b)
	call := m.Stop()
	if drawn || !pl.placed {
		if here, there := over, under; pl.under {
			pl.under = there >= d.Size.Y || here < d.Size.Y && there > here
		} else {
			pl.under = here < d.Size.Y && (there >= d.Size.Y || there > here)
		}
		y := from.Y - lift - d.Size.Y
		if pl.under {
			y = to.Y + lift
		}
		pl.at = image.Pt(max(min(from.X, gtx.Constraints.Max.X-edge-width), edge), max(min(y, bottom-edge-d.Size.Y), edge))
		pl.placed = true
	}
	m = op.Record(gtx.Ops)
	b.layElsewhere(gtx)
	at := op.Offset(pl.at).Push(gtx.Ops)
	b.takePointer(gtx, d.Size)
	call.Add(gtx.Ops)
	at.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// layElsewhere hears a press anywhere in the window: the box, laid over it,
// takes its own.
func (b *chatCommentBox) layElsewhere(gtx C) {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Min: image.Pt(-commentElsewhere, -commentElsewhere), Max: image.Pt(commentElsewhere, commentElsewhere)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &b.elsewhere)
}

// takePointer keeps the pointer over a box of size from what is under it.
func (b *chatCommentBox) takePointer(gtx C, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &b.ground)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &b.ground, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll, ScrollY: noteScrollRange}); !ok {
			return
		}
	}
}

// passage is where the box's passage starts and ends in the messages' room,
// moved by what the list scrolled in this frame, and whether any of it shows.
func (b *chatCommentBox) passage(gtx C, view f32.Point, now commentSeen) (from, to image.Point, shows bool) {
	first, started := gtx.Source.Origin(&b.from)
	last, ended := gtx.Source.Origin(&b.to)
	if !started && !ended {
		return b.place.at, b.place.at, false
	}
	from, to = first.Sub(view).Round(), last.Sub(view).Round()
	if was := b.place.seen; was.position.First == now.position.First {
		moved := was.position.Offset - now.position.Offset + now.lead - was.lead
		from.Y, to.Y = from.Y+moved, to.Y+moved
	}
	// a part the list left undrawn is past the edge it scrolled over
	if !started {
		from = image.Pt(b.place.at.X, -1)
	}
	if !ended {
		to = image.Pt(from.X, now.room.Y+1)
	}
	return from, to, from.Y < now.room.Y && to.Y > 0
}

// commentPanel is the box: the text, and at its foot, on the right, + and the
// arrow.
func (u *window) commentPanel(gtx C, th *ui.Theme, b *chatCommentBox) D {
	return th.PopoverPanel(gtx, func(gtx C, th *ui.Theme) D {
		m := op.Record(gtx.Ops)
		foot := layout.Inset{Right: commentFootPad, Bottom: commentFootPad}.Layout(gtx, func(gtx C) D { return u.commentFoot(gtx, th, b) })
		footCall := m.Stop()
		ta := th.Textarea(&b.editor, i18n.T("chat.comment.placeholder"))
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

// commentFoot is + and the arrow, their names and keys in tooltips that stand
// on the row's empty side, over no text.
func (u *window) commentFoot(gtx C, th *ui.Theme, b *chatCommentBox) D {
	add := th.Button(&b.add, "")
	add.Icon, add.Variant, add.Size = icPlus, ui.VariantGhost, ui.SizeIconSM
	send := th.Button(&b.send, "")
	send.Icon, send.Variant, send.Size = icChatSend, ui.VariantPrimary, ui.SizeIconSM
	if b.words() == "" {
		send.Variant, send.Disabled = ui.VariantDefault, true
	}
	add.Radius, send.Radius = composerSendRadius, composerSendRadius
	add.IconSize, send.IconSize = composerSendIcon, composerSendIcon
	enter := formatCombo(combo{Key: "Enter"}, runtime.GOOS == "darwin")
	addTip := th.TooltipCard(&u.root, &b.addTip, commentTip(th, i18n.T("chat.comment.attach"), enter))
	sendTip := th.TooltipCard(&u.root, &b.sendTip, commentTip(th, i18n.T("chat.queue.sendNow"), ctrlEnterCap()))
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

// composerComments stacks the composer's comments over its text, each under
// the passage it is about, and a line under them once one has words, where the
// message sent has its rule; nothing without any.
func (u *window) composerComments(gtx C, th *ui.Theme, p *chatPane) D {
	if len(p.comments) == 0 {
		return D{}
	}
	return layout.Inset{Top: chatComposerPadY}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(chatCommentsMax))
				return th.ThinScrollArea(&p.commentList).Layout(gtx, len(p.comments), func(gtx C, i int) D {
					in := layout.Inset{Left: chatComposerPadX, Right: chatFootPad}
					if i > 0 {
						in.Top = chatCommentGap
					}
					return in.Layout(gtx, func(gtx C) D { return u.composerComment(gtx, th, p.comments[i]) })
				})
			}),
			layout.Rigid(func(gtx C) D {
				if !commented(p.remarks()) {
					return D{}
				}
				return layout.Inset{Top: chatCommentGap, Left: chatComposerPadX, Right: chatComposerPadX}.Layout(gtx, th.Separator)
			}),
		)
	})
}

// composerComment is one comment: a line of its passage, muted behind a bar,
// with the × at its right, and all of its words under it. A click on it opens
// its box.
func (u *window) composerComment(gtx C, th *ui.Theme, c *chatComment) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	x := th.Button(&c.remove, "")
	x.Icon, x.Variant, x.Size = icQueueDrop, ui.VariantGhost, ui.SizeIconXS
	quote := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				size := image.Pt(gtx.Dp(chatCommentBar), gtx.Dp(chatCommentBarH))
				paint.FillShape(gtx.Ops, th.Over(th.Border), clip.Rect{Max: size}.Op())
				return D{Size: size}
			}),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, strings.ReplaceAll(c.at.Text, "\n", " ")).Muted().Truncated().Layout),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				return th.Tooltip(&u.root, &c.removeTip, i18n.T("chat.comment.remove")).Layout(gtx, x.Layout)
			}),
		)
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx C) D {
			return c.open.Layout(gtx, func(gtx C) D { return D{Size: gtx.Constraints.Min} })
		}),
		layout.Stacked(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(quote),
				layout.Rigid(func(gtx C) D {
					if c.text == "" {
						return D{}
					}
					return layout.Inset{Right: chatCommentRight}.Layout(gtx, th.Text(ui.TextSM, c.text).Wrapped().Layout)
				}),
			)
		}),
	)
}
