package ui

import (
	"image"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	toggleCheckboxSize = Space(4)   // size-4
	toggleCheckSize    = Space(3.5) // [&>svg]:size-3.5
	toggleCheckIcon    = icons.Lucide("check")
	toggleDashWidth    = Space(2)
	toggleDashHeight   = Space(0.5)
)

// CheckboxStyle draws a shadcn Checkbox around a caller-owned Bool.
// shadow-xs is not drawn: a 5% black shadow is below what the dark canvas
// can show.
type CheckboxStyle struct {
	Checked  *Bool
	Disabled bool
	// Mixed draws the dash of a box over things only some of which are checked.
	Mixed bool
	theme *Theme
}

// Checkbox is an unchecked, enabled checkbox.
func (th *Theme) Checkbox(checked *Bool) CheckboxStyle {
	return CheckboxStyle{Checked: checked, theme: th}
}

func (c CheckboxStyle) Layout(gtx C) D {
	click := c.Checked.Layout
	if c.Disabled {
		click = toggleInert
	}
	return toggleHit(gtx, click, c.draw)
}

func (c CheckboxStyle) draw(gtx C) D {
	th := c.theme
	p := th.Palette
	px := gtx.Dp(toggleCheckboxSize)
	size := image.Pt(px, px)
	checked := c.Checked.Value || c.Mixed
	focused := !c.Disabled && c.Checked.Focused(gtx)

	// The fill runs under the border, which lands on it.
	bg := inputFill(th)
	border, fg := th.On(bg).Over(p.Input), p.PrimaryForeground
	switch {
	case checked:
		bg = p.Primary
	case focused:
		border = p.Ring
	}
	if c.Disabled {
		bg, border, fg = th.fade(bg), th.fade(border), th.fade(fg)
	}

	radius := gtx.Dp(RadiusSM)
	if focused {
		toggleStroke(gtx, size, gtx.Dp(toggleRingWidth), radius, th.Over(Alpha(p.Ring, toggleRingOpacity)))
	}
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: size}, radius).Op(gtx.Ops))
	if !checked {
		// Checked, the border is the fill's own color.
		toggleStroke(gtx, size, -gtx.Dp(toggleBorderWidth), radius, border)
	}
	switch {
	case c.Mixed:
		dash := image.Pt(gtx.Dp(toggleDashWidth), gtx.Dp(toggleDashHeight))
		at := size.Sub(dash).Div(2)
		paint.FillShape(gtx.Ops, fg, clip.UniformRRect(image.Rectangle{Min: at, Max: at.Add(dash)}, gtx.Dp(1)).Op(gtx.Ops))
	case checked:
		inset := (px - gtx.Dp(toggleCheckSize)) / 2
		defer op.Offset(image.Pt(inset, inset)).Push(gtx.Ops).Pop()
		toggleCheckIcon.Layout(gtx, toggleCheckSize, fg)
	}
	return D{Size: size}
}
