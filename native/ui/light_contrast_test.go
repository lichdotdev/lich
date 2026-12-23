package ui

import (
	"image/color"
	"testing"
)

// The light theme's text reads at 4.5:1 on every surface it is drawn on.
func TestLightTextReadsOnEverySurface(t *testing.T) {
	th := &Theme{Palette: Light, Surface: Light.Sidebar}
	surfaces := map[string]color.NRGBA{
		"canvas": Light.Canvas, "island": Light.Sidebar, "panel": Light.Popover,
		"raised": Light.Card, "well": Light.Background, "active row": Light.Accent,
	}
	for name, surface := range surfaces {
		on := th.On(surface)
		for tone, c := range map[string]color.NRGBA{
			"foreground": on.Foreground, "soft": on.Soft(), "muted": on.MutedForeground,
			"pass": on.Ink(on.TonePass), "wait": on.Ink(on.ToneWait), "destructive": on.Ink(on.Destructive),
		} {
			if got := Contrast(c, surface); got < wantTextContrast {
				t.Errorf("%s on %s: %.2f:1", tone, name, got)
			}
		}
	}
	dark := &Theme{Palette: Dark}
	for _, c := range []color.NRGBA{Dark.TonePass, Dark.ToneWait, Dark.Destructive} {
		if got := dark.Ink(c); got != c {
			t.Errorf("dark ink of %v is %v", c, got)
		}
	}
}
