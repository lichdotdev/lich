package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
)

func TestPopupPlace(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	window := image.Rect(0, 0, 200, 100)
	size := image.Pt(40, 20)
	cases := []struct {
		name     string
		place    popupPlace
		anchor   image.Rectangle
		want     image.Rectangle
		wantSide Side
	}{
		{"top, centered, sideOffset", popupPlace{side: SideTop, sideOffset: 4}, image.Rect(80, 50, 120, 60), image.Rect(80, 26, 120, 46), SideTop},
		{"bottom, start, alignOffset", popupPlace{side: SideBottom, align: alignStart, sideOffset: 4, alignOffset: -3}, image.Rect(80, 20, 120, 30), image.Rect(77, 34, 117, 54), SideBottom},
		{"top flips below", popupPlace{side: SideTop, sideOffset: 4}, image.Rect(80, 10, 120, 20), image.Rect(80, 24, 120, 44), SideBottom},
		{"right flips left", popupPlace{side: SideRight, align: alignStart}, image.Rect(180, 40, 180, 40), image.Rect(140, 40, 180, 60), SideLeft},
		// Neither side has room for the whole popup: it takes the side with the
		// more room, cut to it, and never covers the anchor.
		{"no room either way, a tie keeps the preferred side", popupPlace{side: SideBottom, align: alignStart}, image.Rect(10, 10, 20, 90), image.Rect(10, 90, 50, 95), SideBottom},
		{"not enough below, whole above", popupPlace{side: SideBottom, align: alignStart, sideOffset: 2}, image.Rect(10, 40, 20, 90), image.Rect(10, 18, 50, 38), SideTop},
		{"the preferred side is cut when the opposite has less", popupPlace{side: SideBottom, align: alignStart}, image.Rect(10, 5, 20, 20), image.Rect(10, 20, 50, 40), SideBottom},
		{"clamped on the cross axis", popupPlace{side: SideTop}, image.Rect(0, 50, 10, 60), image.Rect(5, 30, 45, 50), SideTop},
		{"clamped against the far edge", popupPlace{side: SideRight, align: alignStart, alignOffset: 4}, image.Rect(10, 95, 10, 95), image.Rect(10, 75, 50, 95), SideRight},
	}
	for _, tc := range cases {
		box, side := tc.place.box(gtx, tc.anchor, size, window)
		if box != tc.want || side != tc.wantSide {
			t.Errorf("%s: got %v on side %d, want %v on side %d", tc.name, box, side, tc.want, tc.wantSide)
		}
	}
}

// A backdrop laid out over a clickable takes a press outside the popup drawn
// above it, which the clickable never sees; a press on the popup reaches
// neither.
func TestPopupBackdropBlocksAndReportsOutsidePress(t *testing.T) {
	var (
		router   input.Router
		ops      op.Ops
		under    Clickable
		backdrop popupBackdrop
		popup    struct{ _ byte }
	)
	window := image.Pt(100, 100)
	frame := func() (outside, underClicked bool) {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(window)}
		outside, underClicked = backdrop.pressed(gtx), under.Clicked(gtx)
		under.Layout(gtx, func(gtx C) D { return D{Size: window} })
		backdrop.layout(gtx, window)
		area := clip.Rect{Min: image.Pt(40, 40), Max: image.Pt(60, 60)}.Push(gtx.Ops)
		event.Op(gtx.Ops, &popup)
		area.Pop()
		router.Frame(&ops)
		return outside, underClicked
	}
	click := func(at image.Point) {
		pos := f32.Pt(float32(at.X), float32(at.Y))
		router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos},
		)
	}
	frame()
	click(image.Pt(10, 10))
	if outside, clicked := frame(); !outside || clicked {
		t.Errorf("press outside: reported %v, content clicked %v; want reported, not clicked", outside, clicked)
	}
	click(image.Pt(50, 50))
	if outside, clicked := frame(); outside || clicked {
		t.Errorf("press on the popup: reported %v, content clicked %v; want neither", outside, clicked)
	}
}

// A popup taller than the room of either side is cut to the larger one, never
// moved over the anchor, and the limit says how tall it may be.
func TestPopupNeverCoversItsAnchorAndLimitsItsHeight(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	window := image.Rect(0, 0, 200, 400)
	anchor := image.Rect(80, 300, 120, 330)
	place := popupPlace{side: SideTop, sideOffset: 4}
	for _, h := range []int{50, 250, 290, 400, 1000} {
		size := image.Pt(60, h)
		box, side := place.box(gtx, anchor, size, window)
		if !box.Intersect(anchor).Empty() {
			t.Errorf("a popup %dpx tall covers its anchor: %v over %v", h, box, anchor)
		}
		if box.Min.Y < 5 || box.Max.Y > 395 {
			t.Errorf("a popup %dpx tall leaves the window: %v", h, box)
		}
		if lim := place.limit(gtx, anchor, size, window); h > lim.Y && box.Dy() != lim.Y {
			t.Errorf("a popup %dpx tall is %dpx in its box, limit says %d", h, box.Dy(), lim.Y)
		}
		if side == SideTop && box.Max.Y != anchor.Min.Y-4 {
			t.Errorf("a popup %dpx tall on top ends at y=%d, want a gap of 4 over the anchor (y=%d)", h, box.Max.Y, anchor.Min.Y-4)
		}
	}
	if lim := place.limit(gtx, anchor, image.Pt(60, 1000), window); lim.Y != 300-4-5 {
		t.Errorf("limit %d, want the 291px above the anchor", lim.Y)
	}
	// An anchor low in the window: the popup that fits above stays above, and
	// one that fits only below goes below.
	if _, side := place.box(gtx, image.Rect(80, 20, 120, 40), image.Pt(60, 100), window); side != SideBottom {
		t.Errorf("a popup with room only below landed on side %d", side)
	}
	// Beside an anchor the width is what is cut.
	beside := popupPlace{side: SideRight}
	if lim := beside.limit(gtx, image.Rect(150, 100, 190, 130), image.Pt(120, 40), window); lim.X != 145 || lim.Y != 390 {
		t.Errorf("limit %v for a popup beside an anchor near the right edge: the left has the room: 145 wide, and the window inside tall", lim)
	}
}

// A click whose press and release arrive in one frame, in a window whose
// animations ask for frames: Gio replays the frame's events when a widget runs
// a command, and drops those nobody asked for. A dropped release leaves the
// pointer held on what is gone, and the next click goes there.
func TestTheClickAfterAnOutsidePressIsNotLost(t *testing.T) {
	cases := map[string]func(th *Theme, root *Root) (layout func(gtx C), toggle func(open bool), opened func() bool){
		"panel": func(th *Theme, root *Root) (func(gtx C), func(bool), func() bool) {
			var s DropdownPanelState
			content := func(gtx C, _ *Theme) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 40)} }
			return func(gtx C) {
					th.DropdownPanel(root, &s, dropdownWidth, content).Layout(gtx, func(C) D { return D{Size: triggerSize} })
				},
				func(bool) { s.OpenAt(triggerAt) }, s.Opened
		},
		"menu": func(th *Theme, root *Root) (func(gtx C), func(bool), func() bool) {
			var s MenuState
			return func(gtx C) {
					th.DropdownMenu(root, &s, []MenuEntry{{Label: "A"}}).Layout(gtx, func(C) D { return D{Size: triggerSize} })
				},
				func(bool) { s.OpenAt(image.Point{}) }, s.Opened
		},
		"dialog": func(th *Theme, _ *Root) (func(gtx C), func(bool), func() bool) {
			var s DialogState
			open := false
			return func(gtx C) {
					if th.Dialog(&s, open, "Title", "").Layout(gtx) {
						open = false
					}
				},
				func(o bool) { open = o }, func() bool { return open }
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			g, th := &menuRig{size: image.Pt(800, 600)}, testTheme()
			popup, open, opened := build(th, &g.root)
			var under Clickable
			now, clicks := time.Unix(0, 0), 0
			frame := func() {
				g.ops.Reset()
				gtx := layout.Context{Ops: &g.ops, Source: g.router.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(g.size)}
				g.root.Layout(gtx, func(gtx C) D {
					gtx.Execute(op.InvalidateCmd{})
					if under.Clicked(gtx) {
						clicks++
					}
					popup(gtx)
					return under.Layout(gtx, func(gtx C) D { return D{Size: g.size} })
				})
				g.router.Frame(&g.ops)
				now = now.Add(time.Second)
			}
			frame()
			open(true)
			frame()
			frame()
			corner := image.Pt(790, 590)
			g.click(pointer.ButtonPrimary, corner)
			frame()
			if opened() || clicks > 0 {
				t.Fatalf("after a click outside: open %v, %d clicks under it; want closed, none", opened(), clicks)
			}
			frame()
			frame()
			g.click(pointer.ButtonPrimary, corner)
			frame()
			if clicks != 1 {
				t.Errorf("the click after it reached what it was on %d times, want 1", clicks)
			}
		})
	}
}

// The same for a click on a dialog's own ground, which nothing answers.
func TestTheClickAfterOneOnADialogsGroundIsNotLost(t *testing.T) {
	g, th := &menuRig{size: image.Pt(800, 600)}, testTheme()
	var s DialogState
	open, now := true, time.Unix(0, 0)
	frame := func() {
		g.ops.Reset()
		gtx := layout.Context{Ops: &g.ops, Source: g.router.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(g.size)}
		gtx.Execute(op.InvalidateCmd{})
		if th.Dialog(&s, open, "Title", "").Layout(gtx) {
			open = false
		}
		g.router.Frame(&g.ops)
		now = now.Add(time.Second)
	}
	frame()
	frame()
	g.click(pointer.ButtonPrimary, image.Pt(400, 300))
	frame()
	frame()
	if !open {
		t.Fatal("a click on the dialog closed it")
	}
	g.click(pointer.ButtonPrimary, image.Pt(790, 590))
	frame()
	if open {
		t.Error("the click on the scrim after it was lost")
	}
}

// What closes a menu or a panel draws one more frame: its trigger may have been
// laid out lit in this one, and what was under it takes the keyboard back.
func TestAClosedPanelAsksForTheNextFrame(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	var s DropdownPanelState
	g.body = func(gtx C) {
		th.DropdownPanel(&g.root, &s, dropdownWidth, func(gtx C, _ *Theme) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 40)} }).Layout(gtx, trigger)
	}
	g.frame()
	s.OpenAt(triggerAt)
	g.settle(t)
	if !g.root.MenuOpen() {
		t.Error("an open panel is not told as open")
	}
	g.press(key.NameEscape)
	g.frame()
	if s.Opened() {
		t.Fatal("Escape did not close the panel")
	}
	if _, wake := g.router.WakeupTime(); !wake {
		t.Error("the frame that closed the panel asked for no next frame")
	}
	g.frame()
	if g.root.MenuOpen() {
		t.Error("a closed panel is told as open")
	}
}

// The same for a click on a field's edge in a panel, past where its text is.
func TestTheClickAfterOneOnAFieldInAPanelIsNotLost(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	var s DropdownPanelState
	var search widget.Editor
	var row Clickable
	clicks := 0
	g.body = func(gtx C) {
		gtx.Execute(op.InvalidateCmd{})
		th.DropdownPanel(&g.root, &s, dropdownWidth, func(gtx C, th *Theme) D {
			if row.Clicked(gtx) {
				clicks++
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(th.Input(&search, "").Layout),
				layout.Rigid(func(gtx C) D {
					return row.Layout(gtx, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, dropdownRow)} })
				}))
		}).Layout(gtx, trigger)
	}
	g.frame()
	s.OpenAt(triggerAt)
	g.frame()
	g.frame()
	g.click(pointer.ButtonPrimary, s.Box().Min.Add(image.Pt(7, 7)))
	g.frame()
	g.frame()
	if !g.router.Source().Focused(&search) {
		t.Fatal("the click missed the field")
	}
	g.click(pointer.ButtonPrimary, image.Pt(s.Box().Min.X+20, s.Box().Max.Y-10))
	g.frame()
	if clicks != 1 {
		t.Errorf("the row under the field heard %d clicks, want 1", clicks)
	}
}

// The same for a click on a tooltip's trigger that answers none, in a panel.
func TestTheClickAfterOneOnATooltipInAPanelIsNotLost(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	var s DropdownPanelState
	var tip Tooltip
	g.body = func(gtx C) {
		gtx.Execute(op.InvalidateCmd{})
		th.DropdownPanel(&g.root, &s, dropdownWidth, func(gtx C, th *Theme) D {
			return th.Tooltip(&g.root, &tip, "x").Layout(gtx, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 40)} })
		}).Layout(gtx, trigger)
	}
	g.frame()
	s.OpenAt(triggerAt)
	g.frame()
	g.frame()
	g.click(pointer.ButtonPrimary, s.Box().Min.Add(image.Pt(20, 20)))
	g.frame()
	g.frame()
	g.click(pointer.ButtonPrimary, image.Pt(790, 590))
	g.frame()
	if s.Opened() {
		t.Error("the click outside after it was lost")
	}
}
