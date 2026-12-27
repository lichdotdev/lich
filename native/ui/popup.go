package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// Root is laid out once, around the whole window, and every popup is placed
// against it. Gio does not expose a widget's position in the window; but the
// root's pointer area is the ancestor of every other, so it sees each press
// in window coordinates while a widget sees the same press in its own, and
// the difference is that widget's origin. It takes no motion: every event a
// handler takes is a frame, and one over the whole window drew a frame per
// pointer move.
type Root struct {
	window  image.Point
	pointer f32.Point
	// overlay is the area a deferred overlay (a dialog) lays over the window
	// to report the pointer from where the Root's own area cannot see it.
	overlay struct{ _ byte }
	// popups are where this frame's menus, dropdown panels and tooltips
	// landed, in window coordinates.
	popups []Cover
	// menus is how many menus and dropdown panels this frame has laid out open,
	// lastMenus how many the frame before did.
	menus, lastMenus int
	// Theme draws the keyboard's focus ring; with none, nothing is ringed.
	Theme *Theme
	focus focusState
}

// Popups are where this frame's menus, dropdown panels and tooltips landed,
// in window coordinates: what a native window over the window's content has
// to leave uncovered for them to show.
func (r *Root) Popups() []Cover { return r.popups }

// MenuOpen is whether a menu or a dropdown panel is open, laid out in this
// frame so far or in the last: it holds the keyboard, and what was laid out
// under it, before or after it in the frame, must not take it back.
func (r *Root) MenuOpen() bool { return r.menus+r.lastMenus > 0 }

func (r *Root) Layout(gtx C, w layout.Widget) D {
	r.window = gtx.Constraints.Max
	r.popups = r.popups[:0]
	r.menus, r.lastMenus = 0, r.menus
	const kinds = pointer.Drag | pointer.Press | pointer.Release | pointer.Enter | pointer.Leave
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: r, Kinds: kinds}, pointer.Filter{Target: &r.overlay, Kinds: kinds})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			r.pointer = e.Position
			if e.Kind == pointer.Press {
				r.focus.keyboard = false
			}
		}
	}
	gtx = r.focus.provide(gtx, r.Theme)
	defer clip.Rect{Max: r.window}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, r)
	dims := w(gtx)
	if r.menus < r.lastMenus {
		// What was laid out before the menu closed drew itself as under it.
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

// watchOverlay lays the overlay area over the window, letting every event
// through to what is under it. Call it in window coordinates, from inside the
// deferred overlay, after drawing it.
func (r *Root) watchOverlay(gtx C) {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.window}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &r.overlay)
}

// origin is the window position of the top-left of a widget that saw this
// frame's pointer event at local.
func (r *Root) origin(local f32.Point) image.Point { return r.pointer.Sub(local).Round() }

// windowOrigin is the window position of the top-left of the widget that
// received e.
func windowOrigin(e pointer.Event) image.Point { return e.WindowPosition.Sub(e.Position).Round() }

// Side is base-ui's side: where a popup sits around its anchor. Only
// the tooltip takes it as a prop; the menus fix theirs.
type Side uint8

const (
	SideTop Side = iota
	SideBottom
	SideLeft
	SideRight
)

func (s Side) vertical() bool { return s == SideTop || s == SideBottom }

func (s Side) opposite() Side {
	return [...]Side{SideBottom, SideTop, SideRight, SideLeft}[s]
}

// align is base-ui's align along the side.
type align uint8

const (
	alignCenter align = iota
	alignStart
)

// collisionPadding is base-ui Positioner's default.
const collisionPadding unit.Dp = 5

// popupPlace is base-ui's Positioner: side, align, sideOffset, alignOffset.
type popupPlace struct {
	side                    Side
	align                   align
	sideOffset, alignOffset unit.Dp
	// stay keeps the popup on side and cuts it to the room there.
	stay bool
}

// box places a popup of size around anchor, both in window's coordinates,
// and returns the side it landed on, with the box clamped to the room that
// side has. The popup never covers its anchor: it takes the preferred side
// when it fits whole, else the opposite when it does, else whichever has the
// more room (base-ui's flip with its best-fit fallback), and a popup larger
// than that room is cut to it along the side's axis, where base-ui sets
// --available-height and --available-width for the content to scroll in
// (limit says how large that is). What is left is a shift along the other
// axis to stay collisionPadding inside the window, the start winning when it
// cannot fit.
func (p popupPlace) box(gtx C, anchor image.Rectangle, size image.Point, window image.Rectangle) (image.Rectangle, Side) {
	inside := p.inside(gtx, window)
	side := p.choose(gtx, anchor, size, inside)
	size = p.clamp(gtx, side, anchor, size, inside)
	box := p.at(gtx, side, anchor, size)
	return box.Add(image.Pt(shift(box.Min.X, size.X, inside.Min.X, inside.Max.X), shift(box.Min.Y, size.Y, inside.Min.Y, inside.Max.Y))), side
}

// limit is the largest a popup of size may be where box puts it: along the
// side's axis the room that side has, and along the other the window's inside.
// A popup that asks for more has to hold less, scrolling the rest.
func (p popupPlace) limit(gtx C, anchor image.Rectangle, size image.Point, window image.Rectangle) image.Point {
	inside := p.inside(gtx, window)
	return p.clamp(gtx, p.choose(gtx, anchor, size, inside), anchor, image.Pt(1<<24, 1<<24), inside)
}

func (p popupPlace) inside(gtx C, window image.Rectangle) image.Rectangle {
	pad := image.Pt(gtx.Dp(collisionPadding), gtx.Dp(collisionPadding))
	return image.Rectangle{Min: window.Min.Add(pad), Max: window.Max.Sub(pad)}
}

// room is the span on side between the anchor, less the side offset, and the
// edge of inside.
func (p popupPlace) room(gtx C, side Side, anchor, inside image.Rectangle) int {
	offset := gtx.Dp(p.sideOffset)
	switch side {
	case SideTop:
		return anchor.Min.Y - offset - inside.Min.Y
	case SideBottom:
		return inside.Max.Y - (anchor.Max.Y + offset)
	case SideLeft:
		return anchor.Min.X - offset - inside.Min.X
	}
	return inside.Max.X - (anchor.Max.X + offset)
}

func mainSize(side Side, size image.Point) int {
	if side.vertical() {
		return size.Y
	}
	return size.X
}

// choose is the side a popup of size lands on: the preferred one when it
// fits, else the opposite when that fits, else the one with more room.
func (p popupPlace) choose(gtx C, anchor image.Rectangle, size image.Point, inside image.Rectangle) Side {
	want := mainSize(p.side, size)
	switch {
	case p.stay:
		return p.side
	case p.room(gtx, p.side, anchor, inside) >= want:
		return p.side
	case p.room(gtx, p.side.opposite(), anchor, inside) >= want:
		return p.side.opposite()
	case p.room(gtx, p.side.opposite(), anchor, inside) > p.room(gtx, p.side, anchor, inside):
		return p.side.opposite()
	}
	return p.side
}

// clamp cuts size to side's room along its axis, and to inside along the other.
func (p popupPlace) clamp(gtx C, side Side, anchor image.Rectangle, size image.Point, inside image.Rectangle) image.Point {
	room := max(p.room(gtx, side, anchor, inside), 0)
	if side.vertical() {
		return image.Pt(min(size.X, inside.Dx()), min(size.Y, room))
	}
	return image.Pt(min(size.X, room), min(size.Y, inside.Dy()))
}

func (p popupPlace) at(gtx C, side Side, anchor image.Rectangle, size image.Point) image.Rectangle {
	offset, alignBy := gtx.Dp(p.sideOffset), gtx.Dp(p.alignOffset)
	start := anchor.Min
	if p.align == alignCenter {
		start = start.Add(anchor.Size().Sub(size).Div(2))
	}
	var at image.Point
	switch side {
	case SideTop:
		at = image.Pt(start.X+alignBy, anchor.Min.Y-offset-size.Y)
	case SideBottom:
		at = image.Pt(start.X+alignBy, anchor.Max.Y+offset)
	case SideLeft:
		at = image.Pt(anchor.Min.X-offset-size.X, start.Y+alignBy)
	case SideRight:
		at = image.Pt(anchor.Max.X+offset, start.Y+alignBy)
	}
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

func fits(side Side, box, inside image.Rectangle) bool {
	switch side {
	case SideTop:
		return box.Min.Y >= inside.Min.Y
	case SideBottom:
		return box.Max.Y <= inside.Max.Y
	case SideLeft:
		return box.Min.X >= inside.Min.X
	}
	return box.Max.X <= inside.Max.X
}

// shift is how far a span at start, length long, moves to sit inside
// [lo, hi]; lo wins when it cannot fit.
func shift(start, length, lo, hi int) int {
	return max(min(start, hi-length), lo) - start
}

// overBox is the gap a popup opened over a box keeps from it.
var overBox = Space(2)

// over is place and anchor for a popup standing over the box whose top left
// corner holds box, never flipped under it, and where that corner is.
func (p popupPlace) over(gtx C, box event.Tag, anchor image.Rectangle) (popupPlace, image.Rectangle, image.Point) {
	corner, ok := gtx.Source.Origin(box)
	if !ok {
		return p, anchor, anchor.Min
	}
	at := corner.Round()
	anchor.Min.Y = at.Y
	p.side, p.sideOffset, p.stay = SideTop, overBox, true
	return p, anchor, at
}

// popupBackdrop is a modal layer over the whole window. Laid out above the
// content and below the popup, it takes every press the popup does not, so
// nothing under it sees one. Its address is its event tag.
type popupBackdrop struct{ _ byte }

// pressed reports whether a press landed on the backdrop, outside the popup,
// since the last frame.
//
// It asks for the release too: when a widget runs a command, Gio replays the
// frame's events but not those nobody asked for (Router.changeState), and a
// release lost there leaves the pointer held on the backdrop, which then gets
// the next click.
func (b *popupBackdrop) pressed(gtx C) bool {
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: b, Kinds: pointer.Press | pointer.Release})
		if !ok {
			return pressed
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			pressed = true
		}
	}
}

// layout covers window, in the current transform, with the backdrop.
func (b *popupBackdrop) layout(gtx C, window image.Point) {
	defer clip.Rect{Max: window}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, b)
}

// zoomFrom is zoom-in-95 / zoom-out-95.
const zoomFrom = 0.95

// surfaceZoomFrom and surfaceEnter are how a menu or a dialog opens, the
// composer's panels' motion: from 0.92, over 160ms ease-out.
const (
	surfaceZoomFrom = 0.92
	surfaceEnter    = 160 * time.Millisecond
)

// transition is tw-animate-css's animate-in and animate-out, in their default
// "ease": how far a popup is in, running backwards once closed.
type transition struct {
	open bool
	at   time.Time
}

// set follows open and reports whether it just changed.
func (t *transition) set(gtx C, open bool) bool {
	if t.open == open {
		return false
	}
	t.open, t.at = open, gtx.Now
	return true
}

// progress is how far in the popup is, 0..1, after running for duration, and
// whether to draw it at all.
func (t *transition) progress(gtx C, duration time.Duration) (float32, bool) {
	if !t.drawing(gtx, duration) {
		return 0, false
	}
	elapsed := gtx.Now.Sub(t.at)
	p := float32(1)
	if elapsed < MotionSpan(duration) {
		gtx.Execute(op.InvalidateCmd{})
		p = ease(float32(elapsed) / float32(duration))
	}
	if !t.open {
		p = 1 - p
	}
	return p, true
}

// drawing is progress' "whether to draw it at all", without the invalidation
// it schedules.
func (t *transition) drawing(gtx C, duration time.Duration) bool {
	return !t.at.IsZero() && (t.open || gtx.Now.Sub(t.at) < MotionSpan(duration))
}

// ease is CSS's "ease", cubic-bezier(0.25, 0.1, 0.25, 1), solved for x by
// bisection.
func ease(x float32) float32 {
	bezier := func(p1, p2, s float32) float32 {
		return 3*(1-s)*(1-s)*s*p1 + 3*(1-s)*s*s*p2 + s*s*s
	}
	lo, hi := float32(0), float32(1)
	for range 24 {
		mid := (lo + hi) / 2
		if bezier(0.25, 0.25, mid) < x {
			lo = mid
		} else {
			hi = mid
		}
	}
	return bezier(0.1, 1, (lo+hi)/2)
}
