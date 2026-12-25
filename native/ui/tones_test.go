package ui

import (
	"image/color"
	"testing"
)

func within4(got, want color.NRGBA) bool {
	diff := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return got.A == 255 && diff(got.R, want.R) <= 4 && diff(got.G, want.G) <= 4 && diff(got.B, want.B) <= 4
}

func gray(v uint8) color.NRGBA { return color.NRGBA{R: v, G: v, B: v, A: 255} }

// A dialog is drawn on Popover, where a button and a field have to be told
// from it and from each other.
func TestButtonsAndFieldsStandOutOfADialog(t *testing.T) {
	for name, tc := range map[string]struct {
		palette                           Palette
		answer, secondary, disabled, edge color.NRGBA
		overDialog, overSecondary         float64
	}{
		"dark": {Dark, gray(0x48), gray(0x2d), gray(0x31), gray(0x48), 1.8, 1.4},
		// contract changed: the light dialog is white.
		"light": {Light, gray(0xce), gray(0xeb), gray(0xe6), gray(0xce), 1.5, 1.25},
	} {
		th := &Theme{Palette: tc.palette, Surface: tc.palette.Popover}
		bg := func(v Variant, disabled bool) color.NRGBA {
			b := th.Button(new(Clickable), "Create")
			b.Variant, b.Disabled = v, disabled
			return b.colors(false).bg
		}
		answer, secondary := bg(VariantDefault, false), bg(VariantSecondary, false)
		for what, pair := range map[string][2]color.NRGBA{
			"default":          {answer, tc.answer},
			"secondary":        {secondary, tc.secondary},
			"outline":          {bg(VariantOutline, false), tc.secondary},
			"disabled default": {bg(VariantDefault, true), tc.disabled},
			"input's edge":     {th.Over(th.Palette.Input), tc.edge},
		} {
			if !within4(pair[0], pair[1]) {
				t.Errorf("%s: %s is %v, want %v", name, what, pair[0], pair[1])
			}
		}
		if got := Contrast(answer, th.Surface); got < tc.overDialog {
			t.Errorf("%s: default reads %.2f:1 on the dialog", name, got)
		}
		if got := Contrast(answer, secondary); got < tc.overSecondary {
			t.Errorf("%s: default reads %.2f:1 on secondary", name, got)
		}
	}
}

// Contract change: a disabled label stood on th.Dim(), which text now reads in;
// it is th.Faint lifted to disabledContrast (native/DESIGN.md › Buttons).
func TestADisabledDefaultButtonDimsItsText(t *testing.T) {
	for _, p := range []Palette{Dark, Light} {
		th := &Theme{Palette: p, Surface: p.Popover}
		b := th.Button(new(Clickable), "Create")
		b.Disabled = true
		col := b.colors(false)
		if got, dim := Contrast(col.fg, col.bg), Contrast(th.Dim(), col.bg); got < disabledContrast || got >= dim {
			t.Errorf("text reads %.2f:1, want at least %.2f and under Dim's %.2f", got, disabledContrast, dim)
		}
	}
}

// A field's fill follows the island, not the weight of its edge.
func TestAFieldIsRaisedInTheBundledThemes(t *testing.T) {
	for _, p := range []Palette{Dark, Light} {
		th := &Theme{Palette: p, Surface: p.Sidebar}
		if got := th.InputFill(); !within4(got, th.Raised()) {
			t.Errorf("fill %v, want %v", got, th.Raised())
		}
	}
}
