package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// sortRig is FooterLayoutEditor's shape: zone "left" at the top holding 30x20
// items 40px apart from (10, 10), and zone "right" 100px below it, empty.
type sortRig struct {
	router input.Router
	s      Sortable
	left   []string
	drops  []SortDrop
	lifted image.Point
}

var itemSize = image.Pt(30, 20)

func (r *sortRig) frame() {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: r.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 200))}
	if d, ok := r.s.Update(gtx); ok {
		r.drops = append(r.drops, d)
	}
	r.zone(gtx, "left", image.Pt(0, 0), r.left)
	r.zone(gtx, "right", image.Pt(0, 100), nil)
	r.router.Frame(&ops)
}

func (r *sortRig) zone(gtx C, id string, at image.Point, items []string) {
	defer op.Offset(at).Push(gtx.Ops).Pop()
	r.s.Zone(gtx, id, func(gtx C) D {
		for i, it := range items {
			off := op.Offset(image.Pt(10+40*i, 10)).Push(gtx.Ops)
			r.s.Item(gtx, it, func(gtx C) D { return D{Size: itemSize} }, func(gtx C) D {
				r.lifted = gtx.Constraints.Min
				return D{Size: gtx.Constraints.Min}
			})
			off.Pop()
		}
		return D{Size: image.Pt(200, 50)}
	})
}

func newSortRig() *sortRig {
	r := &sortRig{left: []string{"a", "b"}}
	r.frame()
	return r
}

func pt(p image.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }

// press holds the primary button down at p.
func (r *sortRig) press(p image.Point) {
	r.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt(p)},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(p)},
	)
	r.frame()
}

func (r *sortRig) move(ps ...image.Point) {
	for _, p := range ps {
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(p)})
		r.frame()
	}
}

func (r *sortRig) release(p image.Point) {
	r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pt(p)})
	r.frame()
}

// drag presses at the first point, moves through the others and releases at
// the last; the pointer moves twice at the end, as a hand does, so the target
// it lands on has heard it enter.
func (r *sortRig) drag(ps ...image.Point) {
	r.press(ps[0])
	last := ps[len(ps)-1]
	r.move(ps[1:]...)
	r.move(last.Add(image.Pt(1, 0)))
	r.release(last.Add(image.Pt(1, 0)))
}

func (r *sortRig) keys(names ...key.Name) {
	for _, n := range names {
		r.router.Queue(key.Event{Name: n, State: key.Press})
		r.frame()
	}
}

func (r *sortRig) want(t *testing.T, want ...SortDrop) {
	t.Helper()
	if len(r.drops) != len(want) || (len(want) == 1 && r.drops[0] != want[0]) {
		t.Errorf("drops %v, want %v", r.drops, want)
	}
}

var (
	onA       = image.Pt(15, 15)
	onB       = image.Pt(55, 15)
	leftSpace = image.Pt(150, 40)
	onRight   = image.Pt(100, 120)
	nowhere   = image.Pt(250, 180)
)

func TestSortableDropOverAnItemReportsTheItem(t *testing.T) {
	r := newSortRig()
	r.drag(onA, onA.Add(image.Pt(10, 0)), onB)
	r.want(t, SortDrop{ID: "a", Over: "b"})
}

func TestSortableDropOverAZoneReportsTheZone(t *testing.T) {
	r := newSortRig()
	r.drag(onA, onA.Add(image.Pt(10, 0)), onRight)
	r.want(t, SortDrop{ID: "a", Over: "right"})
	r = newSortRig()
	r.drag(onA, onA.Add(image.Pt(10, 0)), leftSpace)
	r.want(t, SortDrop{ID: "a", Over: "left"})
}

// The lifted item is not a target: back over its own placeholder, the zone
// under it is, so the drop appends, as dnd-kit drops the active id from hits.
func TestSortableDropOverItsOwnPlaceholderIsTheZone(t *testing.T) {
	r := newSortRig()
	r.drag(onA, onB, onA)
	r.want(t, SortDrop{ID: "a", Over: "left"})
}

func TestSortableDropOutsideEveryTargetDropsNothing(t *testing.T) {
	r := newSortRig()
	r.drag(onA, onA.Add(image.Pt(10, 0)), nowhere)
	r.want(t)
	if r.s.Dragging() != "" {
		t.Errorf("still dragging %q after the release", r.s.Dragging())
	}
}

// Below the 5px activation distance a press stays a click: nothing lifts.
func TestSortableShortDragIsAClick(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.move(onA.Add(image.Pt(3, 0)))
	if r.s.Dragging() != "" {
		t.Errorf("dragging %q after 3px, want nothing below 5px", r.s.Dragging())
	}
	r.release(onA.Add(image.Pt(3, 0)))
	r.want(t)
}

func TestSortableLiftedFollowsAtTheItemsSize(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.move(onB)
	if r.s.Dragging() != "a" || r.lifted != itemSize {
		t.Errorf("dragging %q, lifted at %v; want a at %v", r.s.Dragging(), r.lifted, itemSize)
	}
	r.move(onB.Add(image.Pt(1, 0)))
	if r.s.Over() != "b" {
		t.Errorf("over %q, want b", r.s.Over())
	}
}

func TestSortableEscapeCancelsAPointerDrag(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.move(onA.Add(image.Pt(10, 0)), onB, onB.Add(image.Pt(1, 0)))
	r.keys(key.NameEscape)
	r.release(onB)
	r.want(t)
}

// The keyboard steps through the items and the empty zones in layout order;
// the populated left zone is reached through its items.
func TestSortableKeyboardMovesThroughTargets(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.release(onA)
	if !r.s.Focused("a") {
		t.Fatal("a press did not focus the item")
	}
	r.keys(key.NameSpace)
	if r.s.Dragging() != "a" || r.s.Over() != "a" {
		t.Fatalf("after Space: dragging %q over %q, want a over a", r.s.Dragging(), r.s.Over())
	}
	r.keys(key.NameRightArrow)
	if r.s.Over() != "b" {
		t.Errorf("after Right: over %q, want b", r.s.Over())
	}
	r.keys(key.NameRightArrow, key.NameRightArrow, key.NameSpace)
	r.want(t, SortDrop{ID: "a", Over: "right"})
}

func TestSortableKeyboardEscapeDropsNothing(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.release(onA)
	r.keys(key.NameSpace, key.NameRightArrow, key.NameEscape, key.NameSpace)
	if r.s.Dragging() != "a" {
		t.Errorf("Space after Escape should pick a up again; dragging %q", r.s.Dragging())
	}
	r.want(t)
}

// The keyboard drops only into a focused item, so focus moving elsewhere (a
// click on the terminal) cancels the drag, or nothing could ever end it.
func TestSortableKeyboardDragEndsWhenFocusLeaves(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.release(onA)
	r.keys(key.NameSpace)
	r.router.Source().Execute(key.FocusCmd{})
	r.frame()
	if r.s.Dragging() != "" {
		t.Errorf("dragging %q after the item lost focus, want none", r.s.Dragging())
	}
	r.want(t)
}

// A tab that starts a rename mid-drag disables its Sortable, whose items then
// never hear the release: the drag ends there, and the next one lifts.
func TestSortableDisabledMidDragEndsIt(t *testing.T) {
	r := newSortRig()
	r.press(onA)
	r.move(onA.Add(image.Pt(10, 0)))
	r.s.Disabled = true
	r.release(onB)
	r.s.Disabled = false
	r.frame()
	if r.s.Dragging() != "" {
		t.Fatalf("dragging %q after a drag was disabled, want none", r.s.Dragging())
	}
	r.drag(onA, onA.Add(image.Pt(10, 0)), onB)
	r.want(t, SortDrop{ID: "a", Over: "b"})
}

func TestSortableDisabledLiftsNothing(t *testing.T) {
	r := newSortRig()
	r.s.Disabled = true
	r.drag(onA, onA.Add(image.Pt(10, 0)), onB)
	r.want(t)
}

// The cursor stays the default over an item at rest and under a press that
// has not travelled far enough to lift it; it is grabbing for the whole drag
// wherever the pointer goes (over the item, another one, a zone's gap, no
// target at all), and back to the default once the item is dropped.
func TestSortableCursorIsGrabbingForTheWholeDrag(t *testing.T) {
	r := newSortRig()
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt(onA)})
	r.frame()
	if c := r.router.Cursor(); c != pointer.CursorDefault {
		t.Errorf("hovering a: cursor %v, want default", c)
	}
	r.press(onA)
	r.move(onA.Add(image.Pt(1, 0)))
	if c := r.router.Cursor(); c != pointer.CursorDefault {
		t.Errorf("pressed, not yet lifted: cursor %v, want default", c)
	}
	for _, p := range []image.Point{onA.Add(image.Pt(10, 0)), onB, leftSpace, onRight, nowhere} {
		r.move(p, p.Add(image.Pt(1, 0)))
		if c := r.router.Cursor(); c != pointer.CursorGrabbing {
			t.Errorf("dragging at %v: cursor %v, want grabbing", p, c)
		}
	}
	r.release(nowhere)
	r.move(nowhere.Add(image.Pt(2, 0)))
	if c := r.router.Cursor(); c != pointer.CursorDefault {
		t.Errorf("after the drop: cursor %v, want default", c)
	}
}

// goneRig drives a list one of whose items is taken out from under the
// pointer: from is on that item and to is on another once it is back.
type goneRig struct {
	router   *input.Router
	frame    func()
	set      func(there bool)
	sortable *Sortable
	drops    *[]SortDrop
	from, to image.Point
	drop     SortDrop
}

func (g goneRig) step(evs ...pointer.Event) {
	for _, e := range evs {
		e.Source = pointer.Mouse
		if e.Kind != pointer.Release {
			e.Buttons = pointer.ButtonPrimary
		}
		g.router.Queue(e)
	}
	g.frame()
}

var goneRigs = map[string]func() goneRig{
	"zones": func() goneRig {
		r := newSortRig()
		set := func(there bool) { r.left = without([]string{"a", "b"}, "a", there) }
		return goneRig{&r.router, r.frame, set, &r.s, &r.drops, onA, onB, SortDrop{ID: "a", Over: "b"}}
	},
	"row": func() goneRig {
		r := &rowRig{ids: []string{"t1", "t2"}}
		r.frame()
		set := func(there bool) { r.ids = without([]string{"t1", "t2"}, "t1", there) }
		return goneRig{&r.router, r.frame, set, &r.s, &r.drops, image.Pt(20, 10), image.Pt(60, 10), SortDrop{ID: "t1", Over: "t2"}}
	},
	"only item": func() goneRig {
		r := &rowRig{ids: []string{"t1"}}
		r.frame()
		set := func(there bool) { r.ids = without([]string{"t1"}, "t1", there) }
		return goneRig{&r.router, r.frame, set, &r.s, &r.drops, image.Pt(20, 10), image.Pt(30, 10), SortDrop{ID: "t1", Over: "t1"}}
	},
	"block": func() goneRig {
		r := newListRig()
		set := func(there bool) { r.blocks = without([]string{"A", "B"}, "A", there) }
		return goneRig{&r.router, r.frame, set, &r.outer, &r.drops, onHeadA, image.Pt(50, 90), SortDrop{ID: "A", Over: "B"}}
	},
	// As the window does, the carry is released once the pointer is let go.
	"carried card": func() goneRig {
		r := newListRig()
		set := func(there bool) {
			r.cards["A"] = without([]string{"a1", "a2", "a3"}, "a1", there)
			if there {
				r.carry.Release()
			}
		}
		return goneRig{&r.router, r.frame, set, r.inner["A"], &r.drops, onA1, image.Pt(20, 52), SortDrop{ID: "a1", Over: "a2"}}
	},
}

func without(ids []string, id string, there bool) []string {
	return slices.DeleteFunc(ids, func(s string) bool { return s == id && !there })
}

// An item taken out of its list while the pointer holds it (a member leaving
// a channel, a session an agent closed, a project closed from elsewhere)
// drops nothing where the pointer lets go, and the next drag works.
func TestSortableItemGoneMidDragDropsNothing(t *testing.T) {
	at := func(k pointer.Kind, p image.Point) pointer.Event { return pointer.Event{Kind: k, Position: pt(p)} }
	for name, build := range goneRigs {
		for travel, by := range map[string]image.Point{"pressed": image.Pt(1, 0), "in the air": image.Pt(6, 6)} {
			for _, atOnce := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/gone at once %v", name, travel, atOnce), func(t *testing.T) {
					g := build()
					moved := g.from.Add(by)
					if atOnce {
						g.set(false)
						g.step(at(pointer.Press, g.from), at(pointer.Move, moved))
					} else {
						g.step(at(pointer.Press, g.from))
						g.step(at(pointer.Move, moved))
						g.set(false)
						g.step()
					}
					g.step(at(pointer.Move, g.to))
					g.step(at(pointer.Release, g.to))
					g.set(true)
					g.step()
					if d := g.sortable.Dragging(); d != "" || len(*g.drops) != 0 {
						t.Fatalf("dragging %q, drops %v after the item left, want neither", d, *g.drops)
					}
					g.step(at(pointer.Press, g.from))
					g.step(at(pointer.Move, g.from.Add(image.Pt(6, 6))))
					g.step(at(pointer.Move, g.to))
					g.step(at(pointer.Move, g.to.Add(image.Pt(1, 0))))
					g.step(at(pointer.Release, g.to.Add(image.Pt(1, 0))))
					if !slices.Equal(*g.drops, []SortDrop{g.drop}) {
						t.Errorf("the next drag dropped %v, want %v", *g.drops, g.drop)
					}
				})
			}
		}
	}
}

// A card held in the air by the keyboard leaves with its focus, so nothing
// is left to end the drag but the list noticing.
func TestSortableItemGoneMidKeyboardDragEndsIt(t *testing.T) {
	r := newListRig()
	r.press(onA1)
	r.release(onA1)
	r.keys(key.NameSpace)
	if got := r.inner["A"].Dragging(); got != "a1" {
		t.Fatalf("dragging %q, want a1", got)
	}
	r.cards["A"] = []string{"a2", "a3"}
	r.frame()
	r.frame()
	if got := r.inner["A"].Dragging(); got != "" {
		t.Errorf("still dragging %q after it left the list", got)
	}
}

// A carried card whose list shows other cards, as the sidebar does once the
// drag switches the tab, is still in hand for the new tab's targets.
func TestSortableCarriedItemOutlivesItsList(t *testing.T) {
	r := newListRig()
	r.press(onA1)
	r.move(a1Lifted)
	r.cards["A"] = []string{"a2", "a3"}
	r.move(image.Pt(60, 70), image.Pt(60, 71))
	if got := r.carry.Carrying(); got != "a1" {
		t.Errorf("carrying %q, want a1", got)
	}
}

// The whole list goes off screen under the pointer, as when a shortcut opens
// a screen over it, and comes back with the pointer let go in between or
// still down: the drag is over either way, and the next one works.
func TestSortableListGoneMidDragDropsNothing(t *testing.T) {
	at := func(k pointer.Kind, p image.Point) pointer.Event { return pointer.Event{Kind: k, Position: pt(p)} }
	for name, build := range goneRigs {
		for travel, by := range map[string]image.Point{"pressed": image.Pt(1, 0), "in the air": image.Pt(6, 6)} {
			for _, releasedAway := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/released away %v", name, travel, releasedAway), func(t *testing.T) {
					g := build()
					away := g
					away.frame = func() { g.router.Frame(new(op.Ops)) }
					g.step(at(pointer.Press, g.from))
					g.step(at(pointer.Move, g.from.Add(by)))
					for range 3 {
						away.step()
					}
					away.step(at(pointer.Move, g.to))
					back := g
					if releasedAway {
						back = away
					} else {
						g.step()
					}
					back.step(at(pointer.Move, g.to.Add(image.Pt(1, 0))))
					back.step(at(pointer.Release, g.to.Add(image.Pt(1, 0))))
					g.set(true)
					g.step()
					if d := g.sortable.Dragging(); d != "" || len(*g.drops) != 0 {
						t.Fatalf("dragging %q, drops %v after the list left, want neither", d, *g.drops)
					}
					g.step(at(pointer.Press, g.from))
					g.step(at(pointer.Move, g.from.Add(image.Pt(6, 6))))
					g.step(at(pointer.Move, g.to))
					g.step(at(pointer.Move, g.to.Add(image.Pt(1, 0))))
					g.step(at(pointer.Release, g.to.Add(image.Pt(1, 0))))
					if !slices.Equal(*g.drops, []SortDrop{g.drop}) {
						t.Errorf("the next drag dropped %v, want %v", *g.drops, g.drop)
					}
				})
			}
		}
	}
}
