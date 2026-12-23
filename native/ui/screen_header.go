package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
)

// ScreenHeaderHeight is a screen header's line.
const ScreenHeaderHeight unit.Dp = 28

// ScreenHeader is the first line of a screen: its title 16 from the island's
// edge, then what the screen puts beside it and, after a Flexed of its own, at
// the end, 8 from the edge. A screen with no title ("") starts its own field
// or control on the line, 8 from the edge.
func (th *Theme) ScreenHeader(gtx C, title string, rest ...layout.FlexChild) D {
	return layout.UniformInset(Space(2)).Layout(gtx, func(gtx C) D {
		height := gtx.Dp(ScreenHeaderHeight)
		// A child handed the line's height would draw at its top; the strut
		// below holds the line instead.
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		gtx.Constraints.Max.Y = height
		var children []layout.FlexChild
		if title != "" {
			children = []layout.FlexChild{Gap(2), layout.Rigid(th.Text(TextSM, title).Weight(font.SemiBold).Layout), Gap(2)}
		}
		strut := layout.Rigid(func(C) D { return D{Size: image.Pt(0, height)} })
		layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(append(children, rest...), strut)...)
		return D{Size: image.Pt(gtx.Constraints.Max.X, height)}
	})
}
