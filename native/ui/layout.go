package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

// Fill paints the minimum constraint as a rounded rectangle, the bg-* and
// rounded-* of a Tailwind box; it is the background half of a
// layout.Background. A translucent token goes through th.Over first: Gio
// would blend it in linear light.
func Fill(gtx C, c color.NRGBA, radius unit.Dp) D {
	size := gtx.Constraints.Min
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius)).Op(gtx.Ops))
	return D{Size: size}
}

// Gap is the flex gap-* between two children of a row; VGap of a column.
// A Gap holds no text: it reports its baseline at its top, or a row aligned
// on baselines that hands it a cross minimum would sink every label to the
// spacer's bottom edge.
func Gap(n float32) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		d := layout.Spacer{Width: Space(n)}.Layout(gtx)
		d.Baseline = d.Size.Y
		return d
	})
}

func VGap(n float32) layout.FlexChild { return layout.Rigid(layout.Spacer{Height: Space(n)}.Layout) }

// Separator is shadcn's horizontal Separator: a 1px border-colored line the
// width of the row.
func (th *Theme) Separator(gtx C) D {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
	paint.FillShape(gtx.Ops, th.Over(th.Border), clip.Rect{Max: size}.Op())
	return D{Size: size}
}

// Scrollbar thumb opacities: currentColor at 25%, 40% hovered. Mixing with
// transparent keeps the hue, so oklch and plain alpha agree.
const (
	scrollThumbOpacity      = 0.25
	scrollThumbHoverOpacity = 0.4
)

// ScrollArea is shadcn's ScrollArea over a widget.List: the list with a thin
// scrollbar that shows while its content overflows.
func (th *Theme) ScrollArea(state *widget.List) ListStyle {
	return ListStyle{ScrollbarStyle: th.scrollbar(&state.Scrollbar), state: state}
}

// ThinScrollArea is ScrollArea with the window's list bar: an 8px thumb on a
// transparent track laid over the rows, so the bar never pushes their right
// edge in.
func (th *Theme) ThinScrollArea(state *widget.List) ListStyle {
	list := th.ScrollArea(state)
	list.ScrollbarStyle = th.ThinScrollbar(&state.Scrollbar)
	list.AnchorStrategy = material.Overlay
	return list
}

// ThinScrollbarWidth is how wide ThinScrollbar's bar draws.
const ThinScrollbarWidth unit.Dp = 8

// ThinScrollbar is ThinScrollArea's bar alone, over state, for a widget that
// scrolls itself.
func (th *Theme) ThinScrollbar(state *widget.Scrollbar) ScrollbarStyle {
	bar := th.scrollbar(state)
	bar.Indicator.MinorWidth = ThinScrollbarWidth
	bar.Indicator.CornerRadius = Space(1)
	bar.Track.MinorPadding = 0
	return bar
}

// scrollbar is ScrollArea's bar alone, over state, for a widget that scrolls
// itself.
func (th *Theme) scrollbar(state *widget.Scrollbar) ScrollbarStyle {
	bar := material.Scrollbar(&material.Theme{Shaper: th.Shaper}, state)
	bar.Indicator.Color = th.Over(Alpha(th.Foreground, scrollThumbOpacity))
	bar.Indicator.HoverColor = th.Over(Alpha(th.Foreground, scrollThumbHoverOpacity))
	return ScrollbarStyle{ScrollbarStyle: bar}
}

// FlexSpace takes what a horizontal line leaves, so what follows stands at its
// end.
func FlexSpace() layout.FlexChild {
	return layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} })
}
