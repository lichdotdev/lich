package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

// Slider's geometry: shadcn's h-1 track, filled up to a size-3.5 thumb, in a
// row as tall as a dense control. The pointer catches sliderGrab past the
// track's ends, so a press on the thumb at either end still takes.
var (
	sliderHeight = Space(5)
	sliderTrack  = Space(1)
	sliderThumb  = Space(3.5)
	sliderGrab   = Space(2)
)

// Slider is a caller-owned slider value: Value from 0 to 1 along the track.
type Slider struct{ widget.Float }

// SliderStyle draws a Slider Width wide.
type SliderStyle struct {
	Slider *Slider
	Width  unit.Dp
	th     *Theme
}

// Slider is shadcn's Slider over s, width wide.
func (th *Theme) Slider(s *Slider, width unit.Dp) SliderStyle {
	return SliderStyle{Slider: s, Width: width, th: th}
}

// Layout draws the track, its filled range and the thumb at the value, and
// takes the drags that move it.
func (s SliderStyle) Layout(gtx C) D {
	size := image.Pt(gtx.Dp(s.Width), gtx.Dp(sliderHeight))
	thumb, track := gtx.Dp(sliderThumb), gtx.Dp(sliderTrack)
	travel := size.X - thumb
	at := int(float32(travel)*s.Slider.Value + 0.5)
	bar := func(w int, c color.NRGBA) {
		y := (size.Y - track) / 2
		r := image.Rect(thumb/2, y, thumb/2+w, y+track)
		paint.FillShape(gtx.Ops, c, clip.UniformRRect(r, track/2).Op(gtx.Ops))
	}
	bar(travel, Alpha(s.th.Foreground, 0.12))
	bar(at, s.th.MutedForeground)
	knob := image.Rect(at, (size.Y-thumb)/2, at+thumb, (size.Y+thumb)/2)
	paint.FillShape(gtx.Ops, s.th.Foreground, clip.Ellipse(knob).Op(gtx.Ops))
	in := gtx
	in.Constraints = layout.Exact(image.Pt(travel, size.Y))
	off := op.Offset(image.Pt(thumb/2, 0)).Push(gtx.Ops)
	hand(in, func(gtx C) D { return s.Slider.Layout(gtx, layout.Horizontal, sliderGrab) })
	off.Pop()
	return D{Size: size}
}
