package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A tool panel's rows end in their facts at the right edge: the bar of one
// that overflows stands past them, in the panel's margin, so it never covers
// them and they keep the width of a list that fits (contract changed: the rows
// were narrowed to make the bar room).
func TestToolPanelBarNeverMovesTheRows(t *testing.T) {
	for name, rows := range map[string]int{"fits": 3, "overflows": 40} {
		t.Run(name, func(t *testing.T) {
			var tools chatTools
			th := testTheme()
			th = th.On(th.Popover)
			const width, height = 400, 200
			widest, panel := 0, 0
			lines := make([]layout.Widget, rows)
			for i := range lines {
				lines[i] = func(gtx C) D {
					widest = max(widest, gtx.Constraints.Max.X)
					return D{Size: image.Pt(gtx.Constraints.Max.X, 20)}
				}
			}
			for range 2 {
				widest = 0
				gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, height))}
				panel = tools.scrolled(gtx, th, nil, lines, nil).Size.X
			}
			if widest != width || panel != width {
				t.Errorf("rows %dpx wide in a %dpx panel of %dpx", widest, panel, width)
			}
		})
	}
}
