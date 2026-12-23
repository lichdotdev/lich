package ui

import (
	"image/color"
	"testing"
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
