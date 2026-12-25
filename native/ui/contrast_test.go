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

// native/DESIGN.md: text reads at 4.5:1 on the surface it stands on, and Dim
// is the quietest tone text takes.
func TestDimReadsOnEverySurfaceOfOurThemes(t *testing.T) {
	for name, p := range map[string]Palette{"dark": Dark, "light": Light} {
		th := &Theme{Palette: p}
		for surface, c := range map[string]color.NRGBA{
			"island": p.Sidebar, "canvas": p.Canvas, "card": p.Card, "dialog": p.Popover, "active row": p.Accent, "well": p.Background,
		} {
			dim := th.On(c).Dim()
			if got := Contrast(dim, c); got < wantTextContrast {
				t.Errorf("%s: Dim on the %s reads at %.2f:1", name, surface, got)
			}
		}
	}
}

// The tones the approved drawings use, on the island.
func TestDimIsTheDrawnGrayOnTheIsland(t *testing.T) {
	for _, tc := range []struct {
		p    Palette
		want uint8
	}{{Dark, 0x8a}, {Light, 0x6b}} {
		th := &Theme{Palette: tc.p, Surface: tc.p.Sidebar}
		if got := th.Dim(); got.R < tc.want-1 || got.R > tc.want+1 {
			t.Errorf("Dim = %v, want %#x", got, tc.want)
		}
	}
}

// A published theme keeps its own tokens: Dim stops at a MutedForeground that
// itself reads under 4.5:1.
func TestDimStopsAtAPublishedThemesMutedText(t *testing.T) {
	th := &Theme{Palette: Light}
	th.MutedForeground = color.NRGBA{R: 0x9c, G: 0xa0, B: 0xb0, A: 255}
	th.Surface = th.Sidebar
	if got := th.Dim(); got != th.MutedForeground {
		t.Errorf("Dim = %v, want the theme's muted %v", got, th.MutedForeground)
	}
}

func TestKeyCapsRead(t *testing.T) {
	for name, p := range map[string]Palette{"dark": Dark, "light": Light} {
		th := &Theme{Palette: p, Surface: p.Popover}
		if got := Contrast(th.MutedForeground, th.Lifted()); got < wantTextContrast {
			t.Errorf("%s: a key cap reads at %.2f:1", name, got)
		}
		for _, v := range []Variant{VariantOutline, VariantSecondary, VariantGhost, VariantPrimary, VariantRaised} {
			b := th.Button(new(Clickable), "Save")
			b.Variant = v
			col := b.colors(false)
			bg := col.bg
			if bg.A == 0 {
				bg = th.Surface
			}
			k := b.keyCap("Ctrl+S", col.fg)
			face := Over(bg, Alpha(k.Wash, keyCapInkFill))
			if k.Wash.A == 0 {
				continue
			}
			if got := Contrast(Over(face, k.Ink), face); got < wantTextContrast {
				t.Errorf("%s variant %d: the keys read at %.2f:1", name, v, got)
			}
		}
	}
}
