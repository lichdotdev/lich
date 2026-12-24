package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A theme's translucent muted text still leaves a disabled label readable.
func TestDisabledLabelCountsItsAlpha(t *testing.T) {
	th := &Theme{Palette: Dark, Surface: Dark.Popover}
	th.MutedForeground.A = 0x80
	bg := th.Over(Alpha(th.Foreground, strongFill/2))
	if got := Contrast(Over(bg, th.disabledLabel(bg)), bg); got < disabledContrast {
		t.Errorf("the label reads at %.2f:1, want %.2f", got, disabledContrast)
	}
}

// A light theme whose border is its popover keeps a floating surface's edge.
func TestLightFloatEdgeShowsWhenTheBorderIsThePopover(t *testing.T) {
	th := &Theme{Palette: Light}
	th.Border = th.Popover
	th = th.On(color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	if got := th.FloatEdge(); got == th.Popover {
		t.Errorf("the edge is the popover itself, %v", got)
	}
}

// A menu or panel opened by a theme grounded under its popover wears the ring a
// toast does: composed over that ground it is the popover's own color.
func TestAFloatingSurfaceRingIsComposedOverItsPopover(t *testing.T) {
	th := &Theme{Palette: Dark, Surface: Dark.Canvas}
	const side = 80
	win, err := headless.NewWindow(side, side)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	off := op.Offset(image.Pt(20, 20)).Push(ops)
	th.floatSurface(gtx, image.Pt(40, 40), RadiusXL)
	off.Pop()
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	got, want := img.RGBAAt(19, 40), th.On(th.Popover).FloatEdge()
	if got != (color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}) {
		t.Errorf("the ring is %v, want %v", got, want)
	}
}
