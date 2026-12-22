package main

import (
	"image"
	"path"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/native/ui"
)

// What is said about a file's lines is a card on the Pulls screen, the same in
// the conversation and between a diff's lines.
var (
	cardPad        = ui.Space(2)
	cardInset      = layout.UniformInset(cardPad)
	cardHeadHeight = ui.RowHeight
	// replyGap is the room between a thread's comments.
	replyGap = ui.Space(3)
)

// talkCard is w on a raised card, as wide as it is given and as tall as w.
func talkCard(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	on := th.On(th.Card)
	record := op.Record(gtx.Ops)
	dims := w(gtx, on)
	draw := record.Stop()
	defer clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(ui.RadiusXL)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, on.Surface)
	draw.Add(gtx.Ops)
	return dims
}

// talkCardRow is a card of the conversation, where the entries' text starts.
func talkCardRow(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(overviewProseWidth+2*pullsPadX))
	return layout.Inset{Left: pullsPadX + authorAvatarSize + authorAvatarGap, Right: pullsPadX}.Layout(gtx, func(gtx C) D { return talkCard(gtx, th, w) })
}

// cardFile names the file a card is about.
func cardFile(th *ui.Theme, file string) []layout.FlexChild {
	return []layout.FlexChild{
		layout.Rigid(th.FileIcon(file, ui.Space(3.5)).Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, path.Base(file)).Weight(font.Medium).Layout),
		ui.Gap(2),
	}
}

// replyTree is a thread's comments: the one that opens it, and the others in
// by an avatar.
func replyTree(gtx C, entries []layout.Widget) D {
	children := make([]layout.FlexChild, 0, 2*len(entries))
	for i, entry := range entries {
		var indent layout.Inset
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: replyGap}.Layout))
			indent.Left = authorAvatarSize + authorAvatarGap
		}
		children = append(children, layout.Rigid(func(gtx C) D { return indent.Layout(gtx, entry) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// entryHead is the line beside an avatar: who, and end at its end, neither
// making it taller than the avatar.
func entryHead(gtx C, who, end layout.Widget) D {
	line := gtx.Dp(authorAvatarSize)
	centred := func(w layout.Widget) layout.Widget {
		return func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			record := op.Record(gtx.Ops)
			dims := w(gtx)
			draw := record.Stop()
			defer op.Offset(image.Pt(0, (line-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
			draw.Add(gtx.Ops)
			return D{Size: image.Pt(dims.Size.X, line)}
		}
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, ui.Spanning(centred(who))),
		layout.Rigid(centred(end)),
	)
}
