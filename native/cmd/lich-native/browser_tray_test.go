package main

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/op"

	"github.com/lichdotdev/lich/native/ui"
)

func TestTenNotesWidenEveryTrayNumber(t *testing.T) {
	column := func(count int) (first, last int) {
		u := &window{browserZoom: defaultZoom}
		n := newBrowserNotes()
		for i := range count {
			n.list = append(n.list, &browserNote{text: "x"})
			n.list[i].el.Label = fmt.Sprintf("el%d", i+1)
		}
		rig := newFrameRig(image.Pt(360, 700), func(gtx C, th *ui.Theme) {
			u.theme = th
			for i := range n.list {
				row := gtx
				row.Constraints.Max.Y = 28 * (i + 1)
				off := op.Offset(image.Pt(0, 30*i)).Push(gtx.Ops)
				u.noteRow(row, &n, i)
				off.Pop()
			}
		})
		rig.settle(t)
		return labelBox(t, rig, "el1").Min.X, labelBox(t, rig, fmt.Sprintf("el%d", count)).Min.X
	}
	nine, _ := column(9)
	first, tenth := column(10)
	if first != tenth {
		t.Errorf("the tenth row's text starts at %d, the first at %d", tenth, first)
	}
	if first != nine+6 {
		t.Errorf("with ten notes the text starts at %d, with nine at %d: want the number's column 22, not 16", first, nine)
	}
}
