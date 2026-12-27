package main

import (
	"hash/fnv"
	"math/rand/v2"
	"time"

	"github.com/lichdotdev/lich/native/ui"
)

// The variant rows a bot's row plays its eyes on (lookSheet.Variants).
const (
	poseLookLeft  = "look_left"
	poseLookRight = "look_right"
	poseLookUp    = "look_up"
	poseBlink     = "blink"
	poseWink      = "wink"
)

// A gaze is where a resting bot's eyes sit on its sidebar row: frame held of
// row, a glance away from the centre; back is the frame the row's glance
// starts its way back to the centre on.
type gaze struct {
	row        string
	held, back int
}

// gazes are the glances the sheets draw: look_left and look_right reach their
// far side on frame 2 and come back from 3; look_up is up on 1 and back on
// 4, up and right on 2 and back from 3.
var gazes = [...]gaze{
	{poseLookLeft, 2, 3},
	{poseLookRight, 2, 3},
	{poseLookUp, 1, 4},
	{poseLookUp, 2, 3},
}

// gazeOf is the bot's own gaze, the same on every frame and every run.
func gazeOf(id string) gaze {
	h := fnv.New32a()
	h.Write([]byte(id))
	return gazes[h.Sum32()%uint32(len(gazes))]
}

// The ways a hover brings the eyes to the centre, one drawn each time the
// pointer comes in.
const (
	settleSlide = iota
	settleBlink
	settleWink
	settleWays
)

// lookHover is the pointer over a bot's row: on while it is, at since it
// came or went (zero before it ever came), and the way it came in settles.
type lookHover struct {
	on     bool
	at     time.Time
	settle int
}

func (h *lookHover) track(hovered bool, now time.Time) {
	if hovered == h.on {
		return
	}
	h.on, h.at = hovered, now
	if hovered {
		h.settle = rand.IntN(settleWays)
	}
}

// gazePose is a resting bot's row at now: its eyes on g, centred while the
// pointer is over the row, and on their way in or out after it came or went.
func gazePose(s *lookSheet, g gaze, h lookHover, now time.Time) botPose {
	held := botPose{name: g.row, still: true, from: g.held}
	if h.at.IsZero() {
		return held
	}
	elapsed := now.Sub(h.at)
	if !h.on {
		if elapsed < ui.MotionSpan(span(s, g.row, g.held+1)) {
			return botPose{name: g.row, since: h.at}
		}
		return held
	}
	in := botPose{name: g.row, since: h.at, from: g.back}
	switch h.settle {
	case settleBlink:
		in = botPose{name: poseBlink, since: h.at}
	case settleWink:
		in = botPose{name: poseWink, since: h.at}
	}
	if p, ok := s.pose(in.name); ok && elapsed < ui.MotionSpan(span(s, in.name, p.Frames-in.from)) {
		return in
	}
	return botPose{name: poseIdle, still: true}
}

// span is how long frames frames of the row named name play.
func span(s *lookSheet, name string, frames int) time.Duration {
	p, _ := s.pose(name)
	return time.Duration(frames*p.MS) * time.Millisecond
}
