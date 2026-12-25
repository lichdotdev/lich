package main

import (
	"image"
	"io"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var (
	icChatCopy = icMenuCopy
	// chatCopySlot is the height of the line a message's time stands on, which
	// the copy button fits in without pushing; the button itself is a little
	// larger than the line and reaches past it.
	chatCopySlot = ui.Space(4)
	chatCopyHit  = ui.Space(5)
)

// chatCopiedFor is how long the copy button shows its check.
const chatCopiedFor = 1500 * time.Millisecond

// chatCopy is one message's copy button and the pointer over it, kept across
// frames, and its right-click menu with the selection the menu's Comment takes.
type chatCopy struct {
	click    ui.Clickable
	hovered  bool
	copiedAt time.Time
	menu     ui.MenuState
	quoted   markdown.Passage
	// rightAt is where a right press over the message landed this frame,
	// rightPressed whether one did.
	rightAt      f32.Point
	rightPressed bool
}

func (v *chatView) copyOf(id string) *chatCopy {
	c, ok := v.copies[id]
	if !ok {
		if v.copies == nil {
			v.copies = map[string]*chatCopy{}
		}
		c = new(chatCopy)
		v.copies[id] = c
	}
	return c
}

// hover reads the pointer over the area w is drawn in and lays w out knowing
// whether it is there, noting a right press for the message's menu. The area
// passes every press on to what is under it.
func (c *chatCopy) hover(gtx C, w func(gtx C, over bool) D) D {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.hovered, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			c.hovered = e.Kind == pointer.Enter
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.rightAt, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
			c.rightAt, c.rightPressed = e.Position, true
		}
	}
	macro := op.Record(gtx.Ops)
	d := w(gtx, c.hovered)
	call := macro.Stop()
	call.Add(gtx.Ops)
	// Over the message, not under it: a press on the button under the pointer
	// would otherwise end the hover, and the button with it.
	area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.hovered)
	event.Op(gtx.Ops, &c.rightAt)
	pass.Pop()
	area.Pop()
	return d
}

// done is whether the check is still showing at now.
func (c *chatCopy) done(now time.Time) bool {
	return !c.copiedAt.IsZero() && now.Sub(c.copiedAt) < chatCopiedFor
}

// button is the icon-only copy button, with no tooltip: the copy glyph until
// pressed, then a check for chatCopiedFor, putting text on the clipboard as the
// window does everywhere. It takes the room of the line it stands on.
func (c *chatCopy) button(gtx C, th *ui.Theme, text string) D {
	if c.click.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
		c.copiedAt = gtx.Now
	}
	glyph := icChatCopy
	if c.done(gtx.Now) {
		gtx.Execute(op.InvalidateCmd{At: c.copiedAt.Add(chatCopiedFor)})
		glyph = icCheck
	}
	slot, hit := gtx.Dp(chatCopySlot), gtx.Dp(chatCopyHit)
	off := op.Offset(image.Pt(0, (slot-hit)/2)).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(image.Pt(hit, hit))
	d := c.click.Layout(gtx, func(gtx C) D {
		fg := th.MutedForeground
		if c.click.Hovered() {
			ui.Fill(gtx, th.Accent, ui.RadiusSM)
			fg = th.AccentForeground
		}
		return layout.Center.Layout(gtx, func(gtx C) D { return glyph.Layout(gtx, ui.Space(3), fg) })
	})
	return D{Size: image.Pt(d.Size.X, slot)}
}
