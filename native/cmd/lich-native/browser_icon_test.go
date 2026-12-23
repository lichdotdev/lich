package main

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/lichdotdev/lich/native/ui"
)

func TestIconToneIsTheIconsColorNotItsGrays(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{R: 0x7c, G: 0x3a, B: 0xed, A: 0xff}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 4, 1), image.NewUniform(color.White), image.Point{}, draw.Src)
	if got, want := iconTone(img), (color.NRGBA{R: 0x7c, G: 0x3a, B: 0xed, A: 0xff}); got != want {
		t.Errorf("a purple icon with a white mark tints %v, want %v", got, want)
	}
	if got := iconTone(image.NewNRGBA(image.Rect(0, 0, 4, 4))); got.A != 0 {
		t.Errorf("an empty icon tints %v, want nothing", got)
	}
}

// A black or white icon still tints the capsule, without glaring, and the
// theme's text still reads on it, in dark and light.
func TestSiteToneStandsOnTheIslandAndTextReadsOnIt(t *testing.T) {
	for name, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
		th := (&ui.Theme{Palette: palette}).On(palette.Sidebar)
		for _, c := range []color.NRGBA{
			{A: 0xff}, {R: 0xff, G: 0xff, B: 0xff, A: 0xff}, {R: 0xff, G: 0xee, A: 0xff}, {R: 0x7c, G: 0x3a, B: 0xed, A: 0xff},
		} {
			tone := siteTone(th, &tabIcon{tone: c})
			if got := ui.Contrast(tone, th.Sidebar); got < toneFloor-0.1 || got > toneCeiling+0.5 {
				t.Errorf("%s: icon %v gives a tone %.1f:1 against the island", name, c, got)
			}
			fill := ui.Over(th.Raised(), ui.Alpha(tone, siteFill))
			if got := ui.Contrast(th.Foreground, fill); got < 4.5 {
				t.Errorf("%s: icon %v: the title reads %.1f:1 on the capsule", name, c, got)
			}
		}
	}
}
