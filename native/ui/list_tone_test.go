package ui

import (
	"image/color"
	"testing"
)

// The light Accent leans blue, which a mix of its neutral Foreground does not.
const accentTint = 3

// lich's own themes keep the grays their Card and Accent drew, and a theme
// whose Card is the island's color still sets its rows apart from it.
func TestListTonesStandOffTheSurface(t *testing.T) {
	near := func(a, b color.NRGBA, by int) bool {
		d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
		return d(a.R, b.R) <= by && d(a.G, b.G) <= by && d(a.B, b.B) <= by
	}
	flat := Dark
	flat.Sidebar = color.NRGBA{R: 0x1f, G: 0x1d, B: 0x2e, A: 0xff}
	flat.Card, flat.Accent = flat.Sidebar, flat.Sidebar
	for name, p := range map[string]Palette{"dark": Dark, "light": Light, "flat": flat} {
		th := (&Theme{Palette: p}).On(p.Sidebar)
		rest, hover, bone := th.ListFill(), th.ListHover(), th.ListBone()
		if near(rest, p.Sidebar, 1) || near(hover, rest, 1) || near(bone, hover, 1) {
			t.Errorf("%s: surface %v, rest %v, hover %v, bone %v: want each apart", name, p.Sidebar, rest, hover, bone)
		}
		if name == "flat" {
			continue
		}
		if was := MixOKLab(p.Card, th.Over(p.Accent), 0.45); !near(rest, p.Card, 1) || !near(hover, was, 1) || !near(bone, p.Accent, accentTint) {
			t.Errorf("%s: rest %v hover %v bone %v, want lich's %v %v %v", name, rest, hover, bone, p.Card, was, p.Accent)
		}
	}
}
