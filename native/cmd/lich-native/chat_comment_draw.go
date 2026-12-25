package main

import (
	"image"
	"math"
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
	// chatCommentsMax is how tall the composer's comments stand before they
	// scroll, chatCommentGap the room between two and around the line under
	// them, and chatCommentRight what a comment's text leaves at its right,
	// under the ×.
	chatCommentsMax  = ui.Space(60)
	chatCommentGap   = ui.Space(3)
	chatCommentRight = ui.Space(8)
	chatCommentBarH  = ui.Space(5)
)

// chatCommentBarTone is how much of the quote's own ink its bar takes: Border is
// nearly the composer's fill.
const chatCommentBarTone = 0.3

// commentPlaceFrames is how many frames the box waits for its passage to say
// where it is: one draws its tags and the next reads them.
const commentPlaceFrames = 2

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
// the pane runs on to bottom under it and their scrollbar, bar wide, stands at
// its right. It is laid out after the messages.
func (u *window) layoutCommentBox(gtx C, th *ui.Theme, p *chatPane, bottom, bar int) {
	func() {
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.view)
	}()
	b := p.commentBox
	if b == nil || th.Overlays.Open() {
		// laid out before the messages, a dialog would be under the box
		return
	}
	seen := commentSeen{position: p.list.Position, lead: p.lead, room: gtx.Constraints.Max}
	if seen != b.seen {
		// the tags answer for the last frame: one more reads this one
		gtx.Execute(op.InvalidateCmd{})
	}
	view, drawn := gtx.Source.Origin(&p.view)
	anchor, onScreen := b.passage(gtx, view, seen)
	b.seen = seen
	switch {
	case !drawn && b.placed:
		// just back from under a dialog nothing answers yet, and the box stays
		// where it is
	case !onScreen && !b.placed && b.waited < commentPlaceFrames:
		b.waited++
		gtx.Execute(op.InvalidateCmd{})
		return
	case !onScreen:
		// out of sight or gone, its passage leaves the box over the composer
		if !b.placed {
			anchor.Min.X = (gtx.Constraints.Max.X - chatColumnWidth(gtx, gtx.Constraints.Max.X, u.chatWidth)) / 2
		}
		b.anchor = image.Rect(anchor.Min.X, gtx.Constraints.Max.Y+gtx.Dp(commentBoxLift), anchor.Min.X, math.MaxInt32/2)
	default:
		b.anchor = anchor
	}
	gtx.Constraints.Max.X -= bar
	b.layout(gtx, th, &u.root, b.anchor, bottom)
}

// passage is where the box's passage stands in the messages' room,
// moved by what the list scrolled in this frame, and whether any of it shows.
func (b *chatCommentBox) passage(gtx C, view f32.Point, now commentSeen) (at image.Rectangle, shows bool) {
	first, started := gtx.Source.Origin(&b.from)
	last, ended := gtx.Source.Origin(&b.to)
	if !started && !ended {
		return b.anchor, false
	}
	from, to := first.Sub(view).Round(), last.Sub(view).Round()
	if was := b.seen; was.position.First == now.position.First {
		moved := was.position.Offset - now.position.Offset + now.lead - was.lead
		from.Y, to.Y = from.Y+moved, to.Y+moved
	}
	// a part the list left undrawn is past the edge it scrolled over
	if !started {
		from = image.Pt(b.anchor.Min.X, -1)
	}
	if !ended {
		to = image.Pt(from.X, now.room.Y+1)
	}
	return image.Rectangle{Min: from, Max: to}, from.Y < now.room.Y && to.Y > 0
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
				size := image.Pt(gtx.Dp(markdown.MessageQuoteBar), gtx.Dp(chatCommentBarH))
				paint.FillShape(gtx.Ops, th.Over(ui.Alpha(th.MutedForeground, chatCommentBarTone)), clip.Rect{Max: size}.Op())
				return D{Size: size}
			}),
			layout.Rigid(layout.Spacer{Width: markdown.MessageQuoteInset}.Layout),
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
