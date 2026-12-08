package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A tool panel's rows end in their facts at the right edge: while they
// overflow, the bar stands beside them, never over those facts, and a list
// that fits keeps its whole width.
func TestToolPanelBarNeverCoversTheRowsFacts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rows   int
		narrow bool
	}{
		{"fits", 3, false},
		{"overflows", 40, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tools chatTools
			th := testTheme()
			th = th.On(th.Popover)
			const width, height = 400, 200
			widest := 0
			lines := make([]layout.Widget, tc.rows)
			for i := range lines {
				lines[i] = func(gtx C) D {
					widest = max(widest, gtx.Constraints.Max.X)
					return D{Size: image.Pt(gtx.Constraints.Max.X, 20)}
				}
			}
			for range 2 {
				widest = 0
				gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, height))}
				tools.scrolled(gtx, th, nil, lines, nil)
			}
			if narrow := widest < width; narrow != tc.narrow {
				t.Errorf("rows %dpx wide in a %dpx panel, want narrowed %v", widest, width, tc.narrow)
			}
		})
	}
}
