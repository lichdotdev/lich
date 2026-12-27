package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/op/paint"
)

// What stands on an island is clipped to its corners, and on a theme that
// cannot tell the island from the canvas the edge is over it.
func TestIslandClipsWhatStandsOnItAndDrawsItsEdgeOverIt(t *testing.T) {
	const side = 40
	ink := color.NRGBA{R: 0xff, A: 0xff}
	for name, blends := range map[string]bool{"clear of the canvas": false, "the canvas's color": true} {
		th := testTheme()
		if blends {
			th.Canvas = th.Sidebar
		}
		img := toggleRender(t, image.Pt(side, side), time.Time{}, func(gtx C) D {
			return th.Island(gtx, func(gtx C, on *Theme) D {
				if on.Surface != th.Sidebar {
					t.Errorf("%s: what stands on the island stands on %v", name, on.Surface)
				}
				paint.Fill(gtx.Ops, ink)
				return D{Size: gtx.Constraints.Max}
			})
		})
		if got := img.RGBAAt(0, 0); got.A != 0 {
			t.Errorf("%s: the corner is painted %v", name, got)
		}
		if got := img.RGBAAt(side/2, side/2); got.R != 0xff || got.G != 0 {
			t.Errorf("%s: the middle is %v, want what stands on it", name, got)
		}
		if got := img.RGBAAt(side/2, 0); (got.G != 0 || got.B != 0) != blends {
			t.Errorf("%s: the top side is %v, edged %t", name, got, blends)
		}
	}
}
