package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
)

func reduceMotion(t *testing.T) {
	t.Helper()
	ReduceMotion = true
	t.Cleanup(func() { ReduceMotion = false })
}

// asks reports whether w asks for any later frame.
func asks(w layout.Widget) bool {
	r := &motionRig{now: time.Unix(100, 0)}
	r.frame(w)
	_, wake := r.router.WakeupTime()
	return wake
}

func TestReducedMotionLandsInTheFrameItChanges(t *testing.T) {
	reduceMotion(t)
	r := &motionRig{now: time.Unix(100, 0)}
	row := func(gtx C) D { return D{Size: image.Pt(100, 40)} }

	var fold Collapse
	r.frame(func(gtx C) D { return fold.Layout(gtx, false, row) })
	if d := r.frame(func(gtx C) D { return fold.Layout(gtx, true, row) }); d.Size.Y != 40 {
		t.Errorf("unfolded %v high, want 40", d.Size.Y)
	}

	var list Presence
	list.Update(r.now, []string{"a"})
	list.Update(r.now, []string{"a", "b"})
	if d := r.frame(func(gtx C) D { return list.Layout(gtx, "b", row) }); d.Size.Y != 40 {
		t.Errorf("an arriving row is %v high, want 40", d.Size.Y)
	}
	if got := list.Update(r.now, []string{"a"}); len(got) != 1 || list.Moving() {
		t.Errorf("after b left: %v moving %v, want a alone", got, list.Moving())
	}

	var sw toggleSlide
	sw.seeded = true
	if pos, moving := sw.at(r.now, 1); pos != 1 || moving {
		t.Errorf("switch at %v moving %v, want at the end", pos, moving)
	}

	var popup transition
	r.frame(func(gtx C) D {
		popup.set(gtx, true)
		if p, drawn := popup.progress(gtx, surfaceEnter); p != 1 || !drawn {
			t.Errorf("opening %v drawn %v, want open", p, drawn)
		}
		popup.set(gtx, false)
		if _, drawn := popup.progress(gtx, dialogExit); drawn {
			t.Error("a closed popup still drawn")
		}
		return D{}
	})

	var toasts toastStack
	toasts.dismiss(toasts.show(Toast{Title: "x"}, r.now), r.now)
	toasts.advance(r.now)
	if len(toasts.entries) != 0 {
		t.Error("a dismissed toast is still in the stack")
	}
}

// What only says it runs by moving asks for no frame; a spinner keeps turning.
func TestReducedMotionStillsWhatOnlyMoves(t *testing.T) {
	th := newDialogRig().th
	still := map[string]func() layout.Widget{
		"skeleton": func() layout.Widget { return th.Skeleton(40, 8).Layout },
		"beat": func() layout.Widget {
			return func(gtx C) D { return th.BeatingDot(gtx, th.TonePass) }
		},
		"ring": func() layout.Widget {
			return func(gtx C) D {
				MarchingRing(gtx, image.Rect(0, 0, 40, 40), 4, 1, th.Foreground, th.Background)
				return D{}
			}
		},
		"sweep":   func() layout.Widget { return func(gtx C) D { return th.SweepBar(gtx, th.Foreground) } },
		"shimmer": func() layout.Widget { return th.Text(TextSM, "Thinking").Shimmer().Layout },
	}
	spinner := func(gtx C) D { return th.Spinner(gtx, 16, th.Foreground) }
	for name, w := range still {
		if !asks(w()) {
			t.Errorf("%s with motion on asks for no frame", name)
		}
	}
	reduceMotion(t)
	for name, w := range still {
		if asks(w()) {
			t.Errorf("%s under reduced motion asks for a frame", name)
		}
	}
	if !asks(spinner) {
		t.Error("a spinner stopped turning")
	}
}
