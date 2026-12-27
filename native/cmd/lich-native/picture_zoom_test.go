package main

import (
	"image"
	"math"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func nearly(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func TestNextScale(t *testing.T) {
	for _, c := range []struct {
		name                  string
		s, fit, notches, want float32
	}{
		{"a notch in", 2, 0.5, 1, 2.5},
		{"a notch out", 2.5, 0.5, -1, 2},
		{"a small delta zooms a little", 2, 0.5, 0.1, 2.0451},
		{"stops at 100% going in", 0.9, 0.5, 1, 1},
		{"a notch that all but reaches 100% lands on it", 0.7986, 0.7986, 1, 1},
		{"a notch that all but reaches fitted lands on it", 1, 0.7986, -1, 0.7986},
		{"a small delta leaves a stop", 1, 0.5, 0.02, 1.0045},
		{"leaves 100% with the next notch", 1, 0.5, 1, 1.25},
		{"stops at 100% going out", 1.1, 0.5, -1, 1},
		{"stops at fitted", 0.6, 0.5, -1, 0.5},
		{"the nearest stop first, going out", 1.2, 0.9, -5, 1},
		{"the nearest stop first, going in", 0.9, 0.9, 5, 1},
		{"out stops at fitted", 0.5, 0.5, -1, 0.5},
		{"in stops at 800%", 7, 0.5, 1, 8},
		{"a tiny picture at 100% does not jump out to fitted", 1, 5, -1, 1},
		{"a tiny picture at 100% goes in to fitted first", 4.5, 5, 1, 5},
		{"a picture fitted above 800% stays", 10, 10, 1, 10},
		{"a huge picture goes in from far below", 0.05, 0.05, 1, 0.0625},
	} {
		if got := nextScale(c.s, c.fit, c.notches); !nearly(got, c.want) {
			t.Errorf("%s: nextScale(%v, %v, %v) = %v, want %v", c.name, c.s, c.fit, c.notches, got, c.want)
		}
	}
}

// The same notches back land on the same scale, one by one or in small deltas.
func TestZoomIsTheSameBothWays(t *testing.T) {
	const fit = 0.5
	s := float32(fit)
	for range 6 {
		s = nextScale(s, fit, 1)
	}
	for range 6 {
		s = nextScale(s, fit, -1)
	}
	if s != fit {
		t.Errorf("six in and six out: %v, want %v", s, fit)
	}
	whole, small := nextScale(2, fit, 1), float32(2)
	for range 100 {
		small = nextScale(small, fit, 0.01)
	}
	if !nearly(whole, small) {
		t.Errorf("a hundred small deltas: %v, a notch: %v", small, whole)
	}
}

// pictureAt is the picture's point, in its own pixels, at p of the well.
func pictureAt(v *pictureView, dp, well image.Point, p f32.Point) f32.Point {
	o := v.origin(dp, well)
	return p.Sub(o).Div(v.scale)
}

// The point under the pointer stays put wherever the pan allows, at any scale
// and at every corner; pointer off the picture, the nearest point of it does.
func TestZoomHoldsThePointUnderThePointer(t *testing.T) {
	dp, well := image.Pt(3000, 2400), image.Pt(1200, 800)
	const fit = 0.3
	for _, at := range []f32.Point{f32.Pt(1, 1), f32.Pt(1199, 1), f32.Pt(1, 799), f32.Pt(1199, 799), f32.Pt(300, 500), f32.Pt(600, 400)} {
		for _, start := range []float32{fit, 0.5, 1, 3} {
			v := &pictureView{fit: fit, scale: start, pan: f32.Pt(100, 100)}
			v.clamp(dp, well)
			o, size := v.origin(dp, well), f32.Pt(float32(dp.X)*start, float32(dp.Y)*start)
			on := f32.Pt(min(max(at.X, o.X), o.X+size.X), min(max(at.Y, o.Y), o.Y+size.Y))
			before := pictureAt(v, dp, well, on)
			v.zoomAt(dp, well, at, 1)
			after := pictureAt(v, dp, well, on)
			most := v.most(dp, well)
			// An axis pinned to an edge, or centred, is the clamp's.
			if v.pan.X > 0 && v.pan.X < most.X && math.Abs(float64(after.X-before.X)) > 1 {
				t.Errorf("at %v from %v: x %v moved to %v", at, start, before.X, after.X)
			}
			if v.pan.Y > 0 && v.pan.Y < most.Y && math.Abs(float64(after.Y-before.Y)) > 1 {
				t.Errorf("at %v from %v: y %v moved to %v", at, start, before.Y, after.Y)
			}
		}
	}
	// A corner of a picture that covers the well holds on both axes.
	v := &pictureView{fit: fit, scale: 1, pan: f32.Pt(900, 700)}
	v.zoomAt(dp, well, f32.Pt(1199, 799), 2)
	if got := pictureAt(v, dp, well, f32.Pt(1199, 799)); math.Abs(float64(got.X-2099)) > 1 || math.Abs(float64(got.Y-1499)) > 1 {
		t.Errorf("the corner holds %v, want (2099,1499)", got)
	}
}

// A resize keeps fitted when it was fitted, else the scale and the centre.
func TestResizeKeepsTheCentre(t *testing.T) {
	dp, was := image.Pt(3000, 2400), image.Pt(1200, 800)
	v := &pictureView{fit: 0.3, scale: 2, chosen: 2, well: was, pan: f32.Pt(1000, 900)}
	before := pictureAt(v, dp, was, f32.Pt(600, 400))
	now := image.Pt(900, 700)
	v.settle(dp, now, 0.25)
	if got := pictureAt(v, dp, now, f32.Pt(450, 350)); v.scale != 2 || !nearly(got.X, before.X) || !nearly(got.Y, before.Y) {
		t.Errorf("at %v the centre is %v, want %v at 2", v.scale, got, before)
	}
	fitted := &pictureView{fit: 0.3, scale: 0.3, well: was}
	fitted.settle(dp, now, 0.25)
	if fitted.scale != 0.25 {
		t.Errorf("a fitted picture stayed at %v, want 0.25", fitted.scale)
	}
}

// zoomWheel turns the wheel over at, with mods held, by notches: negative scrolls down.
func zoomWheel(t *testing.T, r *frameRig, at f32.Point, mods key.Modifiers, notches float32) {
	t.Helper()
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, -notches*pictureNotch), Modifiers: mods})
	r.settle(t)
}

func pressZoom(t *testing.T, r *frameRig, name key.Name) {
	t.Helper()
	r.router.Queue(key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Press})
	r.settle(t)
}

func bigScreen(t *testing.T) (*window, *frameRig, *chatBackend, f32.Point) {
	t.Helper()
	u, r, f := pictureRig(t, map[string][]byte{"big.png": gradientPNG(t, 3000, 2400), "wide.png": gradientPNG(t, 320, 180)}, answered("`big.png` and `wide.png`")...)
	open(t, u, r, "big.png")
	b := boundsOf(t, r, "big.png")
	c := b.Min.Add(b.Max).Div(2)
	return u, r, f, f32.Pt(float32(c.X), float32(c.Y))
}

func TestCtrlScrollZoomsAndTheWheelAlonePans(t *testing.T) {
	u, r, _, at := bigScreen(t)
	v := &u.viewer.view
	fitted := v.scale
	zoomWheel(t, r, at, 0, 1)
	if v.scale != fitted {
		t.Fatalf("the wheel alone zoomed to %v", v.scale)
	}
	r.click(t, at)
	r.settle(t)
	if v.scale != fitted || u.viewer.full != nil {
		t.Fatalf("a click: %v, whole file %v", v.scale, u.viewer.full)
	}
	zoomWheel(t, r, at, key.ModShortcut, 1)
	if !nearly(v.scale, fitted*pictureZoomStep) || u.viewer.full != nil {
		t.Fatalf("one notch: %v from %v, whole file %v", v.scale, fitted, u.viewer.full)
	}
	writeShot(t, r, "zoom-one-notch.png")
	zoomWheel(t, r, at, key.ModShortcut, -5)
	if v.scale != fitted || v.pan != (f32.Point{}) {
		t.Fatalf("out past fitted: %v, pan %v", v.scale, v.pan)
	}
	// Past the preview's pixels the file is read, once for every step after.
	for v.scale < 1 {
		zoomWheel(t, r, at, key.ModShortcut, 1)
	}
	full := u.viewer.full
	if v.scale != 1 || !r.shows("100%") || full == nil {
		t.Fatalf("stopped at %v, whole file %v", v.scale, full)
	}
	for range 12 {
		zoomWheel(t, r, at, key.ModShortcut, 1)
	}
	if v.scale != pictureMaxScale || !r.shows("800%") || u.viewer.full != full {
		t.Fatalf("at the top %v, read again %v", v.scale, u.viewer.full != full)
	}
	writeShot(t, r, "zoom-800.png")
	pan := v.pan
	zoomWheel(t, r, at, 0, -1)
	if v.pan != pan.Add(f32.Pt(0, pictureNotch)) || v.scale != pictureMaxScale {
		t.Errorf("the wheel: pan %v from %v", v.pan, pan)
	}
	pan = v.pan
	r.dragAcross(at, at.Sub(f32.Pt(50, 30)))
	if v.pan != pan.Add(f32.Pt(50, 30)) {
		t.Errorf("a drag: pan %v from %v", v.pan, pan)
	}
}

func TestZoomKeys(t *testing.T) {
	u, r, _, _ := bigScreen(t)
	v := &u.viewer.view
	fitted := v.scale
	for _, name := range []key.Name{"=", "+"} {
		before := v.scale
		pressZoom(t, r, name)
		if !nearly(v.scale, before*pictureZoomStep) {
			t.Errorf("Mod %s: %v from %v", name, v.scale, before)
		}
	}
	pressZoom(t, r, "-")
	if !nearly(v.scale, fitted*pictureZoomStep) {
		t.Errorf("Mod -: %v", v.scale)
	}
	pressZoom(t, r, "0")
	if v.scale != fitted {
		t.Errorf("Mod 0: %v, want %v", v.scale, fitted)
	}
}

func TestAnotherPictureOpensFitted(t *testing.T) {
	u, r, _, at := bigScreen(t)
	v := &u.viewer.view
	fitted := v.scale
	zoomWheel(t, r, at, key.ModShortcut, 3)
	r.press(key.NameRightArrow)
	r.settle(t)
	if v.scale != 1 {
		t.Errorf("the next one opened at %v", v.scale)
	}
	r.press(key.NameLeftArrow)
	r.settle(t)
	if v.scale != fitted {
		t.Errorf("back at %v, want fitted %v", v.scale, fitted)
	}
	zoomWheel(t, r, at, key.ModShortcut, 3)
	list := slices.Clone(u.viewer.list)
	r.press(key.NameEscape)
	slid(t, r)
	u.viewer.show(list, list[0].key)
	r.settle(t)
	if v.scale != fitted {
		t.Errorf("reopened at %v", v.scale)
	}
}

// A whole file that cannot be read leaves the preview, stretched.
func TestAWholeFileThatFailsKeepsThePreview(t *testing.T) {
	u, r, f, at := bigScreen(t)
	f.mu.Lock()
	f.blobs = map[string][]byte{"big.png": []byte("gone")}
	f.mu.Unlock()
	for range 8 {
		zoomWheel(t, r, at, key.ModShortcut, 1)
	}
	if u.viewer.full == nil {
		t.Fatal("the whole file was never asked for")
	}
	if _, _, err := u.viewer.full.get(); err == nil {
		t.Fatal("the read did not fail")
	}
	b := boundsOf(t, r, "big.png")
	p := b.Min.Add(b.Max).Div(2)
	if got := renderRig(t, r).RGBAAt(p.X, p.Y); got.B < 80 || got.B > 100 {
		t.Errorf("the preview is not drawn: %v", got)
	}
}
