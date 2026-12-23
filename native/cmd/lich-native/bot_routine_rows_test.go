package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func rowGtx(w, h int) C {
	return C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(w, h)}}
}

// Every row of the schedule hands its field the same room, whatever its label
// says: the labels share one column, as wide as the longest and no wider than
// whenLabelMax.
func TestScheduleRowsShareOneLabelColumn(t *testing.T) {
	th := newFrameRig(image.Pt(1, 1), nil).theme
	room := func(labels ...string) (got []int) {
		var rows []whenRow
		for _, label := range labels {
			rows = append(rows, whenRow{label: label, field: func(gtx C) D { got = append(got, gtx.Constraints.Max.X); return D{} }})
		}
		for _, row := range laidRows(rowGtx(400, 100), th, false, rows) {
			row(rowGtx(400, 100))
		}
		return got
	}
	if got := room("Days", "Hours"); got[0] != got[1] || got[0] != 400-int(whenLabelW) {
		t.Errorf("short labels leave %v of 400", got)
	}
	if got := room("Days", "A label much longer than the others"); got[0] != got[1] || got[0] != 400-int(whenLabelMax) {
		t.Errorf("a long label leaves %v of 400", got)
	}
}

// The wake check starts one line tall and grows a line at a time as it is
// typed, to four, then scrolls.
func TestWakeCheckGrowsFromOneLineToFour(t *testing.T) {
	th := newFrameRig(image.Pt(1, 1), nil).theme
	var f routineForm
	height := func(lines int) int {
		f.check.SetText(strings.Repeat("x\n", lines-1) + "x")
		return f.checkField(th)(rowGtx(300, 1<<20)).Size.Y
	}
	one, two, four, nine := height(1), height(2), height(4), height(9)
	line := two - one
	if line <= 0 || four != one+3*line || nine != four {
		t.Fatalf("heights for 1, 2, 4, 9 lines: %d %d %d %d; want a line each up to 4, then no taller", one, two, four, nine)
	}
}
