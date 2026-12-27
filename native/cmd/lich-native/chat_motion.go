package main

import (
	"slices"
	"time"

	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// The chat's own motions, past its rows coming and going (native/DESIGN.md ›
// The chat view).
const (
	// chatToEndRun is the list's run back to its end when a message is sent
	// from above it.
	chatToEndRun = 220 * time.Millisecond
	// chatViewFade is how long a session's chat or terminal takes to come in
	// from the background after its view changed.
	chatViewFade = 150 * time.Millisecond
)

// chatPhase is how far a motion played from `from` to `to` after start has
// come at gtx.Now, on curve: 0 before it, 1 after it, asking for the next
// frame until then.
func chatPhase(gtx C, start time.Time, from, to time.Duration, curve func(float32) float32) float32 {
	e := gtx.Now.Sub(start)
	if e >= ui.MotionSpan(to) {
		return 1
	}
	gtx.Execute(op.InvalidateCmd{})
	if e <= from {
		return 0
	}
	return curve(float32(e-from) / float32(to-from))
}

// chatMoved is how many rows may come or go at once and play it: past it they
// land as they are, or a long turn folding would lay out every row it holds in
// its last frames.
const chatMoved = 40

// turnFold opens or shuts f, a fold whose rows are the list's own.
func (v *chatView) turnFold(gtx C, f *chatFold) {
	f.open, f.turned, v.refold = !f.open, gtx.Now, true
	v.held = f.open
	gtx.Execute(op.InvalidateCmd{})
}

// keepPlace holds the list where it stands while the rows under it change from
// was to shown: on the row at its top, or on the next one still there, when it
// is scrolled up; and on the line just clicked, whose rows open under it
// instead of pushing it up, when it is at its end.
func (v *chatView) keepPlace(was, shown []string) {
	pos := &v.list.Position
	if v.held {
		pos.BeforeEnd = true
	}
	if !v.list.ScrollToEnd || !pos.BeforeEnd {
		return
	}
	for i := pos.First; i < len(was); i++ {
		if j := slices.Index(shown, was[i]); j >= 0 {
			if i != pos.First {
				pos.Offset = 0
			}
			pos.First = j
			return
		}
	}
}

// dry puts the rows of shown that come in, more than chatMoved of them, at
// rest, and takes out those that leave, when they are.
func (v *chatView) dry(was, shown []string) []string {
	old := make(map[string]bool, len(was))
	for _, k := range was {
		old[k] = true
	}
	var in []string
	out := 0
	for _, k := range shown {
		if v.rows.Leaving(k) {
			out++
		} else if !old[k] {
			in = append(in, k)
		}
	}
	if len(in) > chatMoved {
		for _, k := range in {
			v.rows.Settle(k)
		}
	}
	if out > chatMoved {
		shown = slices.DeleteFunc(shown, v.rows.Leaving)
	}
	return shown
}

// chatToEnd is the list's run back to its end after a message was sent from
// above it, from at; done is how much of the run the list has made.
type chatToEnd struct {
	at   time.Time
	done float32
}

// toEnd starts the list's run back to its end at now, when it is scrolled
// up from an end it would otherwise follow.
func (v *chatView) toEnd(now time.Time) {
	if v.list.ScrollToEnd && v.list.Position.BeforeEnd {
		v.run = chatToEnd{at: now}
	}
}

// runToEnd moves the list of n rows its frame's share of the run to its end,
// and pins it there once the run is over. What is left is measured each frame
// and not once, since the list only estimates the rows it has not laid out.
func (v *chatView) runToEnd(gtx C, n int) {
	r := &v.run
	if r.at.IsZero() || n == 0 {
		return
	}
	pos := &v.list.Position
	e := chatPhase(gtx, r.at, 0, chatToEndRun, paneEaseOut)
	if e == 1 {
		pos.BeforeEnd, *r = false, chatToEnd{}
		return
	}
	left := float32(max(n-pos.First-pos.Count, 0))*float32(pos.Length)/float32(n) + float32(max(-pos.OffsetLast, 0))
	pos.Offset += int(left*(e-r.done)/(1-r.done) + 0.5)
	r.done = e
}

// chatShown is the view a session was last seen in: changed when it is not
// the one it was first seen in, and then from when it was first drawn.
type chatShown struct {
	view    string
	changed bool
	at      time.Time
}

// look takes the view session s is in, each frame that shows it. A chat
// seen again starts its rows afresh, so what came while it was a terminal
// plays no entries.
func (c *chatScreens) look(s sessionView) {
	view := chatViewOf(s)
	seen, ok := c.views[s.ID]
	if ok && seen.view == view {
		return
	}
	if c.views == nil {
		c.views = map[string]chatShown{}
	}
	c.views[s.ID] = chatShown{view: view, changed: ok}
	if ok && view == api.ViewChat {
		c.pane(s.ID).reopen()
	}
}

// viewFade is the opacity session id's chat or terminal is drawn at: rising
// from nothing over chatViewFade from the first frame that draws it after its
// view changed, whole otherwise. A terminal still starting draws nothing, so
// its fade waits for it.
func (c *chatScreens) viewFade(gtx C, id string) float32 {
	seen := c.views[id]
	if !seen.changed {
		return 1
	}
	if seen.at.IsZero() {
		seen.at = gtx.Now
		c.views[id] = seen
	}
	return chatPhase(gtx, seen.at, 0, chatViewFade, paneEaseOut)
}

// reopen forgets the rows the view brought in, and the calls of each fold, so
// the conversation drawn again lands as it is.
func (v *chatView) reopen() {
	v.rows, v.shown = ui.Presence{}, nil
	for _, f := range v.folds {
		f.enter = ui.Presence{}
	}
}
