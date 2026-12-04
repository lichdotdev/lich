package main

import (
	"image"
	"path"

	"gioui.org/f32"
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
	cardPad        = ui.Space(3)
	cardInset      = layout.UniformInset(cardPad)
	cardHeadHeight = ui.Space(9)
	// replyGap is the room between a thread's comments.
	replyGap = ui.Space(4)
	// replyElbow is the turn of the line into a reply.
	replyElbow = ui.Space(2)
	// replyAir is what the line keeps off the avatars it joins.
	replyAir = ui.Space(1)
)

// talkCard is w in an edged box on Sidebar, as wide as it is given and as tall
// as w.
func talkCard(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	on := th.On(th.Sidebar)
	record := op.Record(gtx.Ops)
	dims := w(gtx, on)
	draw := record.Stop()
	r := gtx.Dp(ui.RadiusLG)
	box := clip.UniformRRect(image.Rectangle{Max: dims.Size}, r).Push(gtx.Ops)
	paint.Fill(gtx.Ops, on.Surface)
	draw.Add(gtx.Ops)
	box.Pop()
	ui.IslandBorder(gtx, dims.Size, r, on.Over(on.Border))
	return dims
}

// talkCardRow is a card of the conversation, closer to the entry it follows
// and to the next card than two entries are.
func talkCardRow(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(overviewProseWidth+2*pullsPadX))
	return layout.Inset{Left: pullsTextX, Right: pullsPadX, Top: ui.Space(0.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D { return talkCard(gtx, th, w) })
}

// cardFile names the file a card is about, its icon over the avatars under it.
func cardFile(th *ui.Theme, file string) []layout.FlexChild {
	return []layout.FlexChild{
		layout.Rigid(inNodeColumn(th.FileIcon(file, ui.Space(3.5)).Layout)),
		layout.Rigid(layout.Spacer{Width: authorAvatarGap}.Layout),
		layout.Rigid(th.Text(ui.TextSM, path.Base(file)).Weight(font.Medium).Layout),
		ui.Gap(2),
	}
}

// replyTree is a thread's comments: the one that opens it, and the others in
// by an avatar, each on the line down from the first one's.
func replyTree(gtx C, th *ui.Theme, entries []layout.Widget) D {
	indent, width := gtx.Dp(authorAvatarSize+authorAvatarGap), gtx.Constraints.Max.X
	var replies []int
	y := 0
	for i, entry := range entries {
		x := 0
		if i > 0 {
			x = indent
			y += gtx.Dp(replyGap)
			replies = append(replies, y)
		}
		g := gtx
		room := max(width-x, 0)
		g.Constraints = layout.Constraints{Min: image.Pt(room, 0), Max: image.Pt(room, gtx.Constraints.Max.Y)}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		y += entry(g).Size.Y
		at.Pop()
	}
	replyLinks(gtx, th, replies)
	return D{Size: image.Pt(width, y)}
}

// replyLinks draws the line from the first comment's avatar into each reply
// that starts at tops, in the sidebar tree's stroke.
func replyLinks(gtx C, th *ui.Theme, tops []int) {
	if len(tops) == 0 {
		return
	}
	size, air, elbow := gtx.Dp(authorAvatarSize), gtx.Dp(replyAir), float32(gtx.Dp(replyElbow))
	x, end := float32(size)/2, float32(gtx.Dp(authorAvatarSize+authorAvatarGap)-air)
	last := tops[len(tops)-1] + size
	links := []linkSeg{vline(x, float32(size+air), float32(last)-x-elbow)}
	for _, top := range tops {
		mid := float32(top) + x
		links = append(links, func(p *clip.Path) {
			p.MoveTo(f32.Pt(x, mid-elbow))
			p.QuadTo(f32.Pt(x, mid), f32.Pt(x+elbow, mid))
			p.LineTo(f32.Pt(end, mid))
		})
	}
	strokeLinks(gtx, links, image.Pt(int(end), last), th.Over(ui.Alpha(th.MutedForeground, treeLinkAlpha)), float32(gtx.Dp(sessionTreeStroke)))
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
