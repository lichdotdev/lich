package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func TestPictureNearest(t *testing.T) {
	for _, c := range []struct {
		name       string
		scale, fit float32
		want       bool
	}{
		{"reduced", 0.5, 0.5, false},
		{"at 100%", 1, 0.5, false},
		{"between", 1.56, 0.5, false},
		{"at 200%", 2, 0.5, false},
		{"past 200%", 2.44, 0.5, true},
		{"a tiny one as it opens", 6, 6, true},
		{"a tiny one that opens at 200%", 2, 2, true},
		{"a tiny one taken to 100%", 1, 6, false},
	} {
		if got := pictureNearest(c.scale, c.fit); got != c.want {
			t.Errorf("%s: pictureNearest(%v, %v) = %v", c.name, c.scale, c.fit, got)
		}
	}
}

// Under 100% the settled picture is the file reduced to what is drawn, and a
// zoom on the way asks for none of the sizes it passes.
func TestASettledPictureIsReducedToItsDrawnSize(t *testing.T) {
	u, r, _, at := bigScreen(t)
	s := &u.viewer
	reduced := func(what string) image.Point {
		t.Helper()
		full, _, err := s.sharp.get()
		drawn := s.view.size(image.Pt(3000, 2400))
		if err != nil || full == nil || full.size != drawn {
			t.Fatalf("%s: reduced to %+v, %v, drawn at %v", what, full, err, drawn)
		}
		return drawn
	}
	opened := reduced("opened")
	for range 3 {
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, -pictureNotch), Modifiers: key.ModShortcut})
		r.frame()
	}
	if s.sharpAsked != opened {
		t.Errorf("a zoom under way asked for %v", s.sharpAsked)
	}
	r.settle(t)
	if got := reduced("zoomed"); got == opened || s.full != nil {
		t.Errorf("settled at %v from %v, whole file %v", got, opened, s.full)
	}
	writeShot(t, r, "sharp.png")
}
