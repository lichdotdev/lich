package ui

import (
	"image/color"
	"math"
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
	}{"dark": {Dark, 0x484848}, "light": {Light, 0xcecece}} {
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

// A disabled Default button's label never reads worse on its fill than it does
// in our own themes, and stays weaker than the enabled one. Ours are Faint,
// lifted to that floor: a disabled control is what Faint is left for
// (native/DESIGN.md › Buttons), no longer th.Dim().
func TestADisabledDefaultLabelDoesNotVanish(t *testing.T) {
	disabled := func(th *Theme) buttonColors {
		b := th.Button(new(Clickable), "Create")
		b.Disabled = true
		return b.colors(false)
	}
	for name, p := range map[string]Palette{"dark": Dark, "light": Light} {
		th := &Theme{Palette: p, Surface: p.Popover}
		col := disabled(th)
		if got := Contrast(col.fg, col.bg); got < disabledContrast || col.fg == th.Dim() {
			t.Errorf("%s: label %v at %.2f:1, want Faint lifted to %.2f", name, col.fg, got, disabledContrast)
		}
	}
	latte := onDialog(0x4c4f69, 0xbcc0cc, 0x8c8fa1)
	latte.Sidebar = hex(0xccd0da)
	frappe := onDialog(0xc6d0f5, 0x51576d, 0x838ba7)
	frappe.Sidebar = hex(0x414559)
	for name, th := range map[string]*Theme{"catppuccin-latte": latte, "catppuccin-frappe": frappe} {
		col := disabled(th)
		got := Contrast(col.fg, col.bg)
		if got < disabledContrast {
			t.Errorf("%s: the label reads at %.2f:1, want %.2f", name, got, disabledContrast)
		}
		if enabled := Contrast(th.Foreground, th.Strong()); got >= enabled {
			t.Errorf("%s: disabled %.2f:1 is not under enabled %.2f:1", name, got, enabled)
		}
	}
}

func TestThePrimaryButtonsKeysReadLikeItsLabel(t *testing.T) {
	for name, palette := range map[string]Palette{"dark": Dark, "light": Light} {
		th := &Theme{Palette: palette, Surface: palette.Background}
		b := th.Button(new(Clickable), "Allow")
		b.Variant = VariantPrimary
		col := b.colors(false)
		if k := b.keyCap("1", col.fg); k.Ink != col.fg {
			t.Errorf("%s: the key is %v, want the label's %v", name, k.Ink, col.fg)
		}
	}
}

func TestTheDefaultButtonsKeysReadLikeItsLabel(t *testing.T) {
	for name, palette := range map[string]Palette{"dark": Dark, "light": Light} {
		th := &Theme{Palette: palette, Surface: palette.Background}
		b := th.Button(new(Clickable), "Save")
		b.Variant = VariantDefault
		col := b.colors(false)
		k := b.keyCap("Ctrl+Enter", col.fg)
		letters, face := k.Ink, Over(col.bg, Alpha(k.Wash, keyCapInkFill))
		if letters != col.fg {
			t.Errorf("%s: the keys are %v, want the label's %v", name, letters, col.fg)
		}
		if got := Contrast(letters, face); got < wantTextContrast {
			t.Errorf("%s: the keys read at %.2f:1", name, got)
		}
	}
}

// onScreen is c over backdrop as Gio composites it, in linear light: Over
// blends the sRGB values and reads a translucent cap better than it is drawn.
func onScreen(backdrop, c color.NRGBA) color.NRGBA {
	a := float64(c.A) / 255
	blend := func(b, f uint8) uint8 {
		v := linear(b) + (linear(f)-linear(b))*a
		if v <= 0.0031308 {
			return uint8(v*12.92*255 + 0.5)
		}
		return uint8((1.055*math.Pow(v, 1/2.4)-0.055)*255 + 0.5)
	}
	return color.NRGBA{R: blend(backdrop.R, c.R), G: blend(backdrop.G, c.G), B: blend(backdrop.B, c.B), A: 255}
}

func TestTheSecondaryButtonsKeysReadOnTheirCap(t *testing.T) {
	for name, palette := range map[string]Palette{"dark": Dark, "light": Light} {
		island := &Theme{Palette: palette, Surface: palette.Sidebar}
		// the waiting box they stand in is a Raised card
		th := island.On(island.Raised())
		b := th.Button(new(Clickable), "Deny")
		b.Variant = VariantSecondary
		read := func() float64 {
			col := b.colors(false)
			k := b.keyCap("Esc", col.fg)
			face := onScreen(col.bg, Alpha(k.Wash, keyCapInkFill))
			return Contrast(onScreen(face, k.Ink), face)
		}
		enabled := read()
		t.Logf("%s: %.2f:1", name, enabled)
		if enabled < wantTextContrast {
			t.Errorf("%s: the keys read at %.2f:1", name, enabled)
		}
		b.Disabled = true
		if got := read(); got >= enabled {
			t.Errorf("%s: a disabled button's keys read at %.2f:1, not under %.2f:1", name, got, enabled)
		}
	}
}
