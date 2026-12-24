package ui

import (
	"image/color"
	"testing"
)

// The design draws #303030 and #d2d2d6; no mix of the light theme's grays is
// that blue, so light lands one step short of it.
func TestTheTileIsOneGrayOnEverySurface(t *testing.T) {
	for name, c := range map[string]struct {
		palette Palette
		want    color.NRGBA
	}{
		"dark":  {Dark, color.NRGBA{R: 0x30, G: 0x30, B: 0x30, A: 0xff}},
		"light": {Light, color.NRGBA{R: 0xd2, G: 0xd2, B: 0xd5, A: 0xff}},
	} {
		th := testTheme()
		th.Palette = c.palette
		for _, surface := range []color.NRGBA{th.Sidebar, Over(th.Sidebar, th.Accent), th.Canvas} {
			if got := th.On(surface).Tile(); got != c.want {
				t.Errorf("%s on %v: tile %v, want %v", name, surface, got, c.want)
			}
		}
	}
}
