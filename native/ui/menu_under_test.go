package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A menu opened under a box never covers it: it stands below, or above where
// there is no room.
func TestAMenuOpenedUnderABoxStandsBelowItOrAbove(t *testing.T) {
	size := image.Pt(400, 300)
	for name, c := range map[string]struct {
		at    image.Rectangle
		below bool
	}{
		"below":         {image.Rect(60, 40, 160, 60), true},
		"at the bottom": {image.Rect(60, 270, 160, 290), false},
	} {
		var root Root
		var s MenuState
		var chose chosen
		th, ops := testTheme(), new(op.Ops)
		s.OpenUnder(c.at)
		// long past the entrance, so the panel stands at its full size
		for i := range 3 {
			ops.Reset()
			gtx := layout.Context{Ops: ops, Now: time.Unix(int64(1+i), 0), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)}
			root.Layout(gtx, func(gtx C) D {
				return th.ContextMenu(&root, &s, []MenuEntry{chose.item("Copy")}).Layout(gtx, func(C) D { return D{} })
			})
		}
		if len(root.Popups()) != 1 {
			t.Fatalf("%s: %d popups", name, len(root.Popups()))
		}
		box := root.Popups()[0].Box
		if box.Min.X != c.at.Min.X {
			t.Errorf("%s: the panel starts at x %d, want %d", name, box.Min.X, c.at.Min.X)
		}
		if c.below && box.Min.Y < c.at.Max.Y || !c.below && box.Max.Y > c.at.Min.Y {
			t.Errorf("%s: panel %v over or past %v", name, box, c.at)
		}
	}
}
