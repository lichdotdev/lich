package main

import (
	"image"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/ui"
)

func TestDraggingAFoldedEditsBarReachesItsLastLine(t *testing.T) {
	const total, shown, width = 40000, 200, 300
	var d chatEditDiff
	r := newFrameRig(image.Pt(width, shown), func(gtx C, th *ui.Theme) {
		d.layoutFolded(gtx, th, layout.Spacer{Height: total}.Layout, total, shown)
	})
	r.frame()
	for _, y := range []float32{10, 30, shown} {
		kind := pointer.Move
		if y == 10 {
			kind = pointer.Press
		}
		r.router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: layout.FPt(image.Pt(width-4, int(y)))})
		r.frame()
	}
	r.frame()
	if d.offset < total-shown-1 {
		t.Errorf("dragged to the foot it is %d down, want %d", d.offset, total-shown)
	}
}
