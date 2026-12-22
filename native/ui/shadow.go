package ui

import (
	"image"
	"math"

	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// shadowStep is how much of a shadow's blur one ring stands in for: a wider
// step shows as bands.
const shadowStep unit.Dp = 2

// Elevation is a floating surface's shadow, its BoxShadows painted in order.
// The window has three, by how high the surface stands (DESIGN.md, Elevation):
// a tooltip low, what opens over a screen (menus, popovers, the composer's
// panels, toasts) in the middle, and a dialog high. A light theme takes
// lighter shadows, so a surface reads as high on either ground.
type Elevation struct {
	dark, light []BoxShadow
}

var (
	ElevationLow = Elevation{
		dark:  []BoxShadow{{Y: 2, Blur: 6, Alpha: 0.16}},
		light: []BoxShadow{{Y: 2, Blur: 6, Alpha: 0.08}},
	}
	ElevationMid = Elevation{
		dark:  []BoxShadow{{Y: 2, Blur: 12, Alpha: 0.22}, {Y: 1, Blur: 3, Alpha: 0.14}},
		light: []BoxShadow{{Y: 2, Blur: 12, Alpha: 0.14}, {Y: 1, Blur: 3, Alpha: 0.08}},
	}
	ElevationHigh = Elevation{
		dark:  []BoxShadow{{Y: 6, Blur: 24, Alpha: 0.3}, {Y: 2, Blur: 8, Alpha: 0.18}},
		light: []BoxShadow{{Y: 6, Blur: 24, Alpha: 0.2}, {Y: 2, Blur: 8, Alpha: 0.1}},
	}
)

// lightGroundL is the OKLab lightness of a Background past which a theme
// reads as light.
const lightGroundL = 0.6

// Paint paints the shadows th's ground takes under a box of size with
// corners of radius.
func (e Elevation) Paint(gtx C, th *Theme, size image.Point, radius int) {
	for _, s := range e.on(th) {
		s.Paint(gtx, size, radius)
	}
}

// on is the shadows th's ground takes: the light ones on a light theme.
func (e Elevation) on(th *Theme) []BoxShadow {
	if isLight(th) {
		return e.light
	}
	return e.dark
}

// isLight reports a theme whose Background reads as light.
func isLight(th *Theme) bool { return toOKLab(th.Background)[0] > lightGroundL }

// FloatRingOpacity is the 1px ring in Foreground every floating surface
// wears over its shadow, the menus' ring-foreground/10: a shadow is lost on a
// light theme, the ring is not.
const FloatRingOpacity = menuRingOpacity

// Reach is how far under its box the elevation's shadow falls: what a
// surface standing over something it must not darken keeps clear.
func (e Elevation) Reach() unit.Dp {
	var r unit.Dp
	for _, s := range e.dark {
		r = max(r, s.Y+s.Blur/2)
	}
	return r
}

// BoxShadow is CSS's box-shadow 0 Y Blur rgba(0,0,0,Alpha).
type BoxShadow struct {
	Y, Blur unit.Dp
	Alpha   float64
}

// Paint stands in for the blur with rings growing from half the blur inside
// the box of size to half outside it, so that all of them together are black
// at Alpha in linear light: compensated like dialogScrimOpacity, it read far
// darker than its CSS. The shadow lands on whatever the window holds, not a known surface, so it
// stays translucent.
func (s BoxShadow) Paint(gtx C, size image.Point, radius int) {
	blur := float32(gtx.Dp(s.Blur))
	down := gtx.Dp(s.Y)
	layers := max(1, int(s.Blur/shadowStep))
	shade := Alpha(black, float32(1-math.Pow(1-s.Alpha, 1/float64(layers))))
	// Drawn straight on the window, each ring's darkening is under one step
	// of the 8-bit framebuffer and rounds away, so the shadow vanished once a
	// motion's opacity layer, where they add up, was popped.
	defer paint.PushOpacity(gtx.Ops, 1).Pop()
	for i := range layers {
		grow := int(blur*(float32(i)+0.5)/float32(layers) - blur/2)
		box := image.Rect(-grow, down-grow, size.X+grow, size.Y+down+grow)
		paint.FillShape(gtx.Ops, shade, clip.UniformRRect(box, max(radius+grow, 0)).Op(gtx.Ops))
	}
}
