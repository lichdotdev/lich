package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
)

// litRuns is where a SweepBar 90 wide is lit at now: the first and last lit
// pixel of each unbroken stretch.
func litRuns(t *testing.T, now time.Time) [][2]int {
	t.Helper()
	th := testTheme()
	img := tabsRender(t, tabsFrame(new(input.Router), now, func(gtx C) D {
		gtx.Constraints.Max.X = 90
		return th.SweepBar(gtx, th.Foreground)
	}))
	var runs [][2]int
	for x := range 90 {
		c := img.RGBAAt(x, 3)
		if int(c.R)+int(c.G)+int(c.B) != int(th.Foreground.R)+int(th.Foreground.G)+int(th.Foreground.B) {
			continue
		}
		if n := len(runs); n > 0 && runs[n-1][1] == x-1 {
			runs[n-1][1] = x
			continue
		}
		runs = append(runs, [2]int{x, x})
	}
	return runs
}

func TestSweepBarRunsOneStretchAlongTheTrack(t *testing.T) {
	start := time.Unix(0, 0).Add(100 * progressSlide)
	early, middle := litRuns(t, start.Add(progressSlide*2/5)), litRuns(t, start.Add(progressSlide/2))
	if len(middle) != 1 || middle[0][1]-middle[0][0] >= 45 {
		t.Fatalf("mid-lap the bar lights %v, want one short stretch", middle)
	}
	if len(early) != 1 || early[0][0] >= middle[0][0] {
		t.Errorf("the stretch at %v then %v does not run along the bar", early, middle)
	}
}

func TestSweepBarKeepsTheWindowRedrawing(t *testing.T) {
	th := testTheme()
	var r input.Router
	var size image.Point
	tabsFrame(&r, time.Unix(100, 0), func(gtx C) D {
		gtx.Constraints.Max.X = 90
		d := th.SweepBar(gtx, th.Foreground)
		size = d.Size
		return d
	})
	if _, ok := r.WakeupTime(); !ok {
		t.Error("a sweeping bar asks for no next frame")
	}
	if size != image.Pt(90, 6) {
		t.Errorf("size %v, want the row by the gauge's 6", size)
	}
}
