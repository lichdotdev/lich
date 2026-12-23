package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
)

// WCAG 2.1's AA ratio for body text (success criterion 1.4.3).
const wantTextContrast = 4.5

func TestSoftStaysReadableOnALowContrastTheme(t *testing.T) {
	th := &Theme{Palette: Light}
	th.Foreground = color.NRGBA{R: 0x4c, G: 0x4f, B: 0x69, A: 255}
	th.MutedForeground = color.NRGBA{R: 0x9c, G: 0xa0, B: 0xb0, A: 255}
	th.Surface = color.NRGBA{R: 0xef, G: 0xf1, B: 0xf5, A: 255}
	if soft := th.Soft(); soft != th.Foreground && Contrast(soft, th.Surface) < wantTextContrast {
		t.Errorf("soft %v reads at %.2f:1 on %v", soft, Contrast(soft, th.Surface), th.Surface)
	}
}

func TestSoftIsBetweenTheTextTonesWhereItReads(t *testing.T) {
	th := &Theme{Palette: Dark, Surface: Dark.Sidebar}
	if soft := th.Soft(); soft == th.Foreground || soft == th.MutedForeground {
		t.Errorf("soft = %v, want a tone of its own", soft)
	}
}

func TestToggleGroupKeepsTheSizeItWasAskedFor(t *testing.T) {
	th := testTheme()
	for size, item := range map[ToggleSize]int{ToggleSizeSM: 32, ToggleSizeLG: 40} {
		group := th.ToggleGroup(new(Enum), toggleGroupItems...)
		group.Size = size
		got := layoutAt(func(gtx layout.Context) D { return group.Layout(gtx) }, 0, 500).Size
		if got.Y != item+4 {
			t.Errorf("size %d: group %v, want items %d tall in a 2dp track", size, image.Pt(got.X, got.Y), item)
		}
	}
}
