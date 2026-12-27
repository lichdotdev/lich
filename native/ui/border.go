package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// InsetBorder strokes a 1px line just inside size, a box-shadow inset 0 0 0
// 1px.
func InsetBorder(gtx C, size image.Point, r int, c color.NRGBA) {
	InsetRing(gtx, size, r, gtx.Dp(1), c)
}

// InsetRing strokes a line width pixels wide just inside size, ring-inset:
// a stroke twice as wide on the edge, clipped to the inside half.
func InsetRing(gtx C, size image.Point, r, width int, c color.NRGBA) {
	rr := clip.UniformRRect(image.Rectangle{Max: size}, r)
	defer rr.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(2 * width)}.Op())
}

// blendContrast is the ratio under which a fill and the canvas read as one:
// the bundled themes' islands stand at 1.08 and over, published themes' tabs
// that vanish at 1.03 and under.
const blendContrast = 1.05

// Blends reports whether fill needs a line to be told apart from the canvas.
func (th *Theme) Blends(fill color.NRGBA) bool { return Contrast(fill, th.Canvas) < blendContrast }

// IslandEdge strokes an island's 1px line only when the theme leaves its
// ground too close to the canvas to be seen: the islands wear none, and a
// published theme may paint both alike.
func (th *Theme) IslandEdge(gtx C, size image.Point, ground color.NRGBA) {
	if !th.Blends(ground) {
		return
	}
	IslandBorder(gtx, size, gtx.Dp(RadiusIsland), Over(ground, th.Border))
}

// Island fills gtx with an island in the sidebar's tone and lays w out on it,
// the edge over what w drew. Nothing w draws reaches the gutter; what it
// defers, a menu or a tooltip, is not cut.
func (th *Theme) Island(gtx C, w func(C, *Theme) D) D {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(RadiusIsland)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, th.Sidebar)
	on := th.On(th.Sidebar)
	defer on.IslandEdge(gtx, size, th.Sidebar)
	return w(gtx, on)
}

// IslandBorder strokes a 1px line just inside size, its corners of radius r.
func IslandBorder(gtx C, size image.Point, r int, c color.NRGBA) {
	w := float32(gtx.Dp(1))
	h := w / 2
	strokeRound(gtx, h, h, float32(size.X)-h, float32(size.Y)-h, float32(r), w, c)
}

// strokeRound strokes a line w wide along the rectangle from x0,y0 to x1,y1,
// its corners of radius fr, off the pixel grid where it has to be.
func strokeRound(gtx C, x0, y0, x1, y1, fr, w float32, c color.NRGBA) {
	q := float32(bezierQuarter)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(x0+fr, y0))
	p.LineTo(f32.Pt(x1-fr, y0))
	p.CubeTo(f32.Pt(x1-fr+q*fr, y0), f32.Pt(x1, y0+fr-q*fr), f32.Pt(x1, y0+fr))
	p.LineTo(f32.Pt(x1, y1-fr))
	p.CubeTo(f32.Pt(x1, y1-fr+q*fr), f32.Pt(x1-fr+q*fr, y1), f32.Pt(x1-fr, y1))
	p.LineTo(f32.Pt(x0+fr, y1))
	p.CubeTo(f32.Pt(x0+fr-q*fr, y1), f32.Pt(x0, y1-fr+q*fr), f32.Pt(x0, y1-fr))
	p.LineTo(f32.Pt(x0, y0+fr))
	p.CubeTo(f32.Pt(x0, y0+fr-q*fr), f32.Pt(x0+fr-q*fr, y0), f32.Pt(x0+fr, y0))
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: w}.Op())
}
