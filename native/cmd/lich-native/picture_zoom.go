package main

// How the picture on screen is shown: its scale, from fitted up to
// pictureMaxScale, how far into it pan is, and the pointer that changes both.

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/native/ui"
)

const (
	pictureMaxScale = 8
	// pictureZoomStep is what one notch of the wheel, or one key, zooms by.
	pictureZoomStep = 1.25
	// pictureNotch is how far one notch scrolls: Gio's scrollScale on X11,
	// which Wayland comes to as well. Windows sends 120.
	pictureNotch = 150
	// pictureScrollMost claims all of the wheel: whether it pans or zooms is
	// only known from the event.
	pictureScrollMost = 1 << 20
	// pictureStopReach is how close to a stop an arriving step lands on it:
	// short of it by less, the next one would be spent on nothing to see.
	pictureStopReach = 0.02
)

type pictureView struct {
	zoomable bool
	// scale is the drawn size over the file's, what the percentage says, fit the
	// one that fits, and chosen the one zoomed to, 0 while fitted.
	scale, fit, chosen float32
	pan                f32.Point
	// well is the room pan was last measured in.
	well     image.Point
	recentre bool
	// steps and toFit are the keys of this frame.
	steps int
	toFit bool

	down, dragged bool
	from, panFrom f32.Point

	zoom    ui.Clickable
	zoomTip ui.Tooltip
}

func (v *pictureView) reset() {
	v.chosen, v.pan, v.well, v.recentre = 0, f32.Point{}, image.Point{}, false
	v.steps, v.toFit, v.down, v.dragged = 0, false, false, false
}

// nextScale is s after notches, in ones positive. It stops at fitted and at
// 100% where it would cross or all but reach them, and never goes out past
// fitted.
func nextScale(s, fit, notches float32) float32 {
	next := s * float32(math.Pow(pictureZoomStep, float64(notches)))
	for _, stop := range [...]float32{fit, 1} {
		reach := stop * pictureStopReach
		crossed := s < stop && next > stop || s > stop && next < stop
		// Only on arrival: a touchpad's small steps must get away from a stop.
		arrived := max(s-stop, stop-s) > reach && max(next-stop, stop-next) < reach
		if crossed || arrived {
			next = stop
		}
	}
	// A picture at 100% under fitted (a tiny one) stays there on the way out.
	return min(max(next, min(fit, s)), max(pictureMaxScale, fit, s))
}

// size is a picture of dp as drawn.
func (v *pictureView) size(dp image.Point) image.Point {
	return image.Pt(max(1, int(float32(dp.X)*v.scale)), max(1, int(float32(dp.Y)*v.scale)))
}

// most is how far a picture of dp can be panned in well.
func (v *pictureView) most(dp, well image.Point) f32.Point {
	size := v.size(dp)
	return f32.Pt(float32(max(0, size.X-well.X)), float32(max(0, size.Y-well.Y)))
}

func (v *pictureView) clamp(dp, well image.Point) {
	most := v.most(dp, well)
	v.pan = f32.Pt(min(max(v.pan.X, 0), most.X), min(max(v.pan.Y, 0), most.Y))
}

// origin is where the picture's corner stands in well: centred on an axis it
// fits, panned on one it does not.
func (v *pictureView) origin(dp, well image.Point) f32.Point {
	size := v.size(dp)
	axis := func(size, well int, pan float32) float32 {
		if size <= well {
			return float32((well - size) / 2)
		}
		return -pan
	}
	return f32.Pt(axis(size.X, well.X, v.pan.X), axis(size.Y, well.Y, v.pan.Y))
}

// keep goes to scale next so that the picture's point at from in old stands at
// to in well; from off the picture, its nearest point does.
func (v *pictureView) keep(dp, old, well image.Point, from, to f32.Point, next float32) {
	o, size := v.origin(dp, old), v.size(dp)
	on := f32.Pt(min(max(from.X, o.X), o.X+float32(size.X)), min(max(from.Y, o.Y), o.Y+float32(size.Y)))
	v.pan = on.Sub(o).Mul(next / v.scale).Sub(to.Add(on.Sub(from)))
	v.scale = next
	v.clamp(dp, well)
}

// zoomAt zooms by notches holding what is under at.
func (v *pictureView) zoomAt(dp, well image.Point, at f32.Point, notches float32) {
	v.keep(dp, well, well, at, at, nextScale(v.scale, v.fit, notches))
	v.chosen = v.scale
	if v.scale == v.fit {
		v.chosen = 0
	}
}

func half(p image.Point) f32.Point { return f32.Pt(float32(p.X)/2, float32(p.Y)/2) }

// settle brings the view to this frame's well and fit: a fitted picture stays
// fitted, another keeps its scale and what is at the centre.
func (v *pictureView) settle(dp, well image.Point, fit float32) {
	v.fit = fit
	switch {
	case v.chosen == 0:
		v.scale = fit
	case v.well != well && v.well != (image.Point{}):
		v.keep(dp, v.well, well, half(v.well), half(well), v.chosen)
	default:
		v.scale = v.chosen
	}
	v.well = well
}

// keys applies the frame's keys, which zoom around the centre.
func (v *pictureView) keys(dp image.Point) {
	if v.toFit {
		v.chosen, v.scale = 0, v.fit
	}
	if v.steps != 0 && v.zoomable {
		v.zoomAt(dp, v.well, half(v.well), float32(v.steps))
	}
	v.steps, v.toFit = 0, false
}

// events runs the pointer on the picture: a drag and the wheel pan it, the
// wheel with Ctrl (Command on macOS) zooms it under the pointer.
func (v *pictureView) events(gtx C, dp image.Point) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  v,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -pictureScrollMost, Max: pictureScrollMost},
			ScrollY: pointer.ScrollRange{Min: -pictureScrollMost, Max: pictureScrollMost},
		})
		if !ok {
			return
		}
		e, isPointer := ev.(pointer.Event)
		if !isPointer {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary {
				v.down, v.dragged, v.from, v.panFrom = true, false, e.Position, v.pan
			}
		case pointer.Drag:
			d := e.Position.Sub(v.from)
			slop := float64(gtx.Dp(pictureSlop))
			v.dragged = v.dragged || v.down && math.Hypot(float64(d.X), float64(d.Y)) > slop
			if v.dragged {
				v.pan = v.panFrom.Sub(d)
				v.clamp(dp, v.well)
			}
		case pointer.Release, pointer.Cancel:
			v.down = false
		case pointer.Scroll:
			if !e.Modifiers.Contain(key.ModShortcut) {
				v.pan = v.pan.Add(e.Scroll)
				v.clamp(dp, v.well)
			} else if v.zoomable {
				v.zoomAt(dp, v.well, e.Position, -e.Scroll.Y/pictureNotch)
				// A drag under way goes on from here.
				v.from, v.panFrom = e.Position, v.pan
			}
		}
	}
}
