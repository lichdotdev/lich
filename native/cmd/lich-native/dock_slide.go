package main

import (
	"time"

	"gioui.org/op"

	"github.com/lichdotdev/lich/native/ui"
)

// slideDuration times a panel's slide, the dock's and the sidebar's.
const slideDuration = 180 * time.Millisecond

var slideCurve = ui.CubicBezier(0.2, 0, 0, 1)

// dockSlide eases a panel in from the window's edge and back out. The panel
// keeps its width while it moves, so only the island beside it changes size.
type dockSlide struct {
	open  bool
	from  float32 // the share shown when the current slide began
	start time.Time
	shown float32
	// began and landed are whether this frame started or ended a slide.
	began, landed bool
}

// at returns the share of the dock on screen this frame, 0 to 1, starting a
// slide toward open when the target changed; a slide reversed halfway turns
// back from where it is.
func (s *dockSlide) at(gtx C, open bool) float32 {
	s.began = open != s.open
	if s.began {
		s.open, s.from, s.start = open, s.shown, gtx.Now
	}
	target := float32(0)
	if open {
		target = 1
	}
	elapsed := gtx.Now.Sub(s.start)
	if elapsed >= ui.MotionSpan(slideDuration) {
		s.landed = s.shown != target
		s.shown = target
		return s.shown
	}
	s.landed = false
	s.shown = s.from + (target-s.from)*slideCurve(max(float32(elapsed)/float32(slideDuration), 0))
	gtx.Execute(op.InvalidateCmd{})
	return s.shown
}

// sliding is whether the last frame caught the slide between its ends.
func (s *dockSlide) sliding() bool { return s.shown > 0 && s.shown < 1 }

// moving is whether the last frame was short of where the slide is headed,
// the frame it began in included.
func (s *dockSlide) moving() bool {
	if s.open {
		return s.shown < 1
	}
	return s.shown > 0
}

// snap ends any slide at open, for the full-screen dock, which covers the
// terminal rather than sliding beside it.
func (s *dockSlide) snap(open bool) {
	s.open, s.shown = open, 0
	if open {
		s.shown = 1
	}
}
