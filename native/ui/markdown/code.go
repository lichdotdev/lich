package markdown

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// The share of Foreground over Background that is code's ground. A light
// theme's is the smaller: at a dark one's, the comments and numbers of a light
// syntax palette fall under 4.5:1.
const (
	markdownCodeBackgroundMix      = 0.1
	markdownCodeBackgroundMixLight = 0.05
)

// codeFill is the ground of code, inline or in a block.
func codeFill(th *ui.Theme) color.NRGBA {
	mix := markdownCodeBackgroundMix
	if th.IsLight() {
		mix = markdownCodeBackgroundMixLight
	}
	return ui.MixOKLab(th.Background, th.Foreground, mix)
}

// codePanelPad is DESIGN.md's padding of a code block; codeBarGap and
// codeBarBelow the room over and under the bar of one that scrolls sideways.
var (
	codePanelPad = ui.Space(3)
	codeBarGap   = ui.Space(1)
	codeBarBelow = ui.Space(1.5)
)

// codeShown is the lines a code block shows before its "Show N more lines",
// as an edit's diff in the chat does.
const codeShown = 20

// layoutPanel draws the block's cell as a code block: across the body, on a
// fill of its own, with room at its right for the copy button, which stands
// on the first line. A block past codeShown lines shows those until its fold
// is opened, the rest a scroll away, the copy button still copying all of it.
func (b markdownBlock) layoutPanel(gtx C, th *ui.Theme, l Links) D {
	c, state := b.prose, b.copy
	if state.more.Clicked(gtx) {
		state.open = !state.open
	}
	pad, width, side := gtx.Dp(codePanelPad), gtx.Constraints.Max.X, gtx.Dp(codeCopySide)
	fill := codeFill(th)
	macro := op.Record(gtx.Ops)
	inner := gtx
	room := max(width-3*pad-side, 0)
	inner.Constraints.Max.X = room
	if b.nowrap {
		inner.Constraints.Max.X = markdownUnbounded
	}
	stack := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	d := c.layout(inner, th.On(fill), l)
	stack.Pop()
	text := macro.Stop()
	height, hidden := d.Size.Y, strings.Count(b.code, "\n")+1-codeShown
	var tops []int
	if b.diff != nil || hidden > 0 {
		tops = c.lineTops(inner, th.Shaper, d.Size.Y)
	}
	folded := hidden > 0 && !state.open && codeShown < len(tops)
	view := image.Rect(0, 0, width, pad+d.Size.Y+pad)
	if folded {
		height = tops[codeShown]
		view.Max.Y = pad + c.glyphsEnd(inner, th.Shaper, codeShown)
	}
	size := image.Pt(width, height+2*pad)
	// across is how far the lines can scroll sideways
	across := 0
	if b.nowrap {
		across = max(d.Size.X-room, 0)
	}
	bar := th.ThinScrollbar(&state.xbar)
	if across > 0 {
		size.Y += gtx.Dp(codeBarGap) + gtx.Dp(bar.Width()) + gtx.Dp(codeBarBelow) - pad
	}
	x := state.scrollAcross(gtx, across)
	c.view.min, c.view.max = 0, 0
	if across > 0 {
		c.view.min, c.view.max = x, x+width-pad
	}
	offset := 0
	if folded {
		offset = state.scrollFolded(gtx, d.Size.Y, height)
	}
	if offset > 0 {
		view = image.Rect(0, pad, width, pad+height)
	}
	if folded && c.sel != nil {
		// the lines behind the fold lie under what comes after the block
		c.sel.bounds.Min.Y = max(c.sel.bounds.Min.Y, view.Min.Y-pad+offset)
		c.sel.bounds.Max.Y = min(c.sel.bounds.Max.Y, view.Max.Y-pad+offset)
	}
	panel := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusLG)).Push(gtx.Ops)
	if across > 0 {
		// under the text, so a press on it still selects
		state.across.Add(gtx.Ops)
	}
	paint.ColorOp{Color: fill}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	// a folded block's padding shows none of the line under its last, nor,
	// scrolled, of the one over its first
	shown := clip.Rect(view).Push(gtx.Ops)
	shift := op.Offset(image.Pt(0, -offset)).Push(gtx.Ops)
	b.paintDiffRows(gtx, th, fill, tops, pad, width)
	side2 := op.Offset(image.Pt(-x, 0)).Push(gtx.Ops)
	text.Add(gtx.Ops)
	side2.Pop()
	shift.Pop()
	shown.Pop()
	if folded {
		state.layoutBar(gtx, th, image.Pt(width, height+2*pad), pad, d.Size.Y, height)
	}
	if across > 0 {
		state.layoutAcross(gtx, &bar, image.Pt(pad, pad+view.Dy()-2*pad+gtx.Dp(codeBarGap)), width-2*pad, x, across)
	}
	panel.Pop()
	line := int(float32(gtx.Sp(c.lineSize())) * markdownCodeLineHeightScale)
	under := color.NRGBA{}
	if across > 0 {
		under = fill
	}
	state.layout(gtx, th, b.code, size, image.Pt(width-pad-side, pad+(line-side)/2), under)
	if hidden <= 0 {
		return D{Size: size}
	}
	off := op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops)
	more := layoutCodeMore(gtx, th, state, hidden)
	off.Pop()
	return D{Size: image.Pt(width, size.Y+more.Size.Y)}
}

// scrollFolded moves a folded block's lines by the wheel, total
// px of them behind a window of shown px, and reports how far down they are.
// The wheel only takes what the block can still scroll, so the rest of a
// turn of it scrolls the conversation.
func (c *codePanel) scrollFolded(gtx C, total, shown int) int {
	c.offset += c.scroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
		pointer.ScrollRange{}, pointer.ScrollRange{Min: -c.offset, Max: total - shown - c.offset})
	c.offset = min(max(c.offset, 0), total-shown)
	return c.offset
}

// layoutBar takes the wheel over a folded block of size and draws its bar in
// the block's right padding.
func (c *codePanel) layoutBar(gtx C, th *ui.Theme, size image.Point, pad, total, shown int) {
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	c.scroll.Add(gtx.Ops)
	area.Pop()
	bar := th.ThinScrollbar(&c.bar)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(pad, size.Y-2*pad))
	defer op.Offset(image.Pt(size.X-pad, pad)).Push(gtx.Ops).Pop()
	start := float32(c.offset) / float32(total)
	bar.Layout(g, layout.Vertical, start, start+float32(shown)/float32(total))
	c.offset += int(bar.ScrollDistance() * float32(total))
}

// scrollAcross moves a block's lines sideways by the wheel, at most across,
// and reports how far along they are. It takes no vertical wheel, which goes
// on scrolling the conversation.
func (c *codePanel) scrollAcross(gtx C, across int) int {
	c.x += c.across.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Horizontal,
		pointer.ScrollRange{Min: -c.x, Max: across - c.x}, pointer.ScrollRange{})
	c.x = min(max(c.x, 0), across)
	return c.x
}

// layoutAcross draws the sideways bar, width long, at at.
func (c *codePanel) layoutAcross(gtx C, bar *ui.ScrollbarStyle, at image.Point, width, x, across int) {
	g := gtx
	g.Constraints = layout.Exact(image.Pt(width, gtx.Dp(bar.Width())))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	total := float32(across + width)
	bar.Layout(g, layout.Horizontal, float32(x)/total, float32(x+width)/total)
	c.x += int(bar.ScrollDistance() * total)
}

// paintDiffRows tints the added and removed lines of a diff block across the
// panel, each as tall as it wraps to.
func (b markdownBlock) paintDiffRows(gtx C, th *ui.Theme, fill color.NRGBA, tops []int, pad, width int) {
	for i, tone := range b.diff {
		if i+1 >= len(tops) || (tone != diffAdded && tone != diffDeleted) {
			continue
		}
		row := image.Rect(0, pad+tops[i], width, pad+tops[i+1])
		paint.FillShape(gtx.Ops, ui.MixOKLab(fill, tone.color(th, fill), diffRowMix), clip.Rect(row).Op())
	}
}

// layoutCodeMore opens a long code block's lines past codeShown, or shuts
// them again.
func layoutCodeMore(gtx C, th *ui.Theme, state *codePanel, hidden int) D {
	label := Words.More(hidden)
	if state.open {
		label = Words.Less()
	}
	return layout.Inset{Top: ui.Space(1), Left: codePanelPad}.Layout(gtx, func(gtx C) D {
		return state.more.Layout(gtx, func(gtx C) D {
			fg := th.MutedForeground
			if state.more.Hovered() {
				fg = th.Foreground
			}
			return th.Text(ui.TextXS, label).In(fg).Layout(gtx)
		})
	})
}

// glyphsEnd is how far down the glyphs of the cell's first lines reach:
// past the top of the next line, which a glyph's descent can.
func (c *markdownCell) glyphsEnd(gtx C, shaper *text.Shaper, lines int) int {
	boxes := c.geometry(gtx, shaper).boxes
	end, i, line := 0, 0, 0
	for _, s := range c.spans {
		for _, r := range s.Content {
			if line == lines || i >= len(boxes) {
				return end
			}
			end = max(end, boxes[i].top+boxes[i].height)
			if r == '\n' {
				line++
			}
			i++
		}
	}
	return end
}

// lineTops is the top of each line of the cell's text, a line wrapped on
// screen counting once, then height, where the last one ends.
func (c *markdownCell) lineTops(gtx C, shaper *text.Shaper, height int) []int {
	boxes := c.geometry(gtx, shaper).boxes
	tops, i := []int{0}, 0
	for _, s := range c.spans {
		for _, r := range s.Content {
			if r == '\n' && i+1 < len(boxes) {
				tops = append(tops, boxes[i+1].top)
			}
			i++
		}
	}
	return append(tops, height)
}

// A blockquote as GitHub draws one: a .25em bar, then 1em before the text.
var (
	quoteBar   = ui.Space(1)
	quoteInset = ui.Space(4)
)

// In a message a quote is drawn as the composer's comments are.
var (
	MessageQuoteBar   = ui.Space(0.5)
	MessageQuoteInset = ui.Space(2)
)

// layoutQuote draws body as a blockquote, inset from a bar of width down its
// left.
func layoutQuote(gtx C, bar color.NRGBA, barWidth, inset unit.Dp, body layout.Widget) D {
	width, lead := gtx.Dp(barWidth), gtx.Dp(barWidth+inset)
	inner := gtx
	inner.Constraints.Max.X = max(gtx.Constraints.Max.X-lead, 0)
	stack := op.Offset(image.Pt(lead, 0)).Push(gtx.Ops)
	d := body(inner)
	stack.Pop()
	paint.FillShape(gtx.Ops, bar, clip.Rect{Max: image.Pt(width, d.Size.Y)}.Op())
	return D{Size: image.Pt(lead+d.Size.X, d.Size.Y)}
}
