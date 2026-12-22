package ui

import (
	"image/color"
	"testing"
)

func hex(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

// onDialog is a theme of foreground and muted text on a dialog of popover.
func onDialog(foreground, popover, muted uint32) *Theme {
	th := &Theme{Palette: Dark, Surface: hex(popover)}
	th.Foreground, th.MutedForeground = hex(foreground), hex(muted)
	return th
}

// Published themes' own colors.
func TestTheDefaultFillLeavesItsLabelReadable(t *testing.T) {
	mocha := onDialog(0xcdd6f4, 0x45475a, 0x7f849c)
	if got := Contrast(mocha.Foreground, mocha.Strong()); got < wantTextContrast {
		t.Errorf("catppuccin-mocha: the label reads at %.2f:1", got)
	}
	latte := onDialog(0x4c4f69, 0xbcc0cc, 0x8c8fa1)
	if got, floor := latte.Strong(), latte.Over(Alpha(latte.Foreground, 0.12)); got != floor {
		t.Errorf("catppuccin-latte: fill %v, want the 12%% floor %v", got, floor)
	}
	for name, want := range map[string]struct {
		palette Palette
		fill    uint32
	}{"dark": {Dark, 0x484848}, "light": {Light, 0xcbcbcd}} {
		th := &Theme{Palette: want.palette, Surface: want.palette.Popover}
		if got := th.Strong(); got != hex(want.fill) {
			t.Errorf("%s: fill %v, want %v", name, got, hex(want.fill))
		}
	}
}

func TestASecondaryLabelReadsOnItsOwnFill(t *testing.T) {
	th := onDialog(0xd3c6aa, 0x374247, 0x859289) // everforest-dark
	b := th.Button(new(Clickable), "Cancel")
	for _, variant := range []Variant{VariantSecondary, VariantGhost} {
		for _, hovered := range []bool{false, true} {
			b.Variant = variant
			col := b.colors(hovered)
			bg := col.bg
			if bg.A == 0 {
				bg = th.Surface
			}
			if got := Contrast(col.fg, bg); got < wantTextContrast {
				t.Errorf("variant %d, hovered %v: %.2f:1", variant, hovered, got)
			}
		}
	}
}
