package main

import (
	"image"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
)

// channelReadAhead is how many rows short of the oldest one read the page
// before it is asked for, so scrolling up meets it already there.
const channelReadAhead = 20

// channelPaging is where the reading back of a thread stands: a page on its
// way, one that failed, or nothing older left.
type channelPaging struct{ reading, failed, first bool }

// beginThread keeps what arrives in channel id while its first read runs.
func (s *channelsStore) beginThread(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.heard == nil {
		s.heard = map[string][]api.ChannelMessage{}
	}
	s.heard[id] = nil
}

// failThread gives up channel id's first read until retry.
func (s *channelsStore) failThread(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.heard, id)
	if s.failed == nil {
		s.failed = map[string]bool{}
	}
	s.failed[id] = false
}

// retry lets channel id's failed reads be asked again.
func (s *channelsStore) retry(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.retryLocked(id)
}

func (s *channelsStore) retryLocked(id string) {
	if _, ok := s.failed[id]; ok {
		s.failed[id] = true
	}
	if p := s.paging[id]; p != nil {
		p.failed = false
	}
}

// takeRetry is whether channel id's failed first read was asked again.
func (s *channelsStore) takeRetry(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	again := s.failed[id]
	if again {
		delete(s.failed, id)
	}
	return again
}

// beginOlder claims the read of the page before oldest, false when one runs,
// the last one failed, nothing older is left or the thread no longer starts
// there.
func (s *channelsStore) beginOlder(id string, oldest int64) (*channelPaging, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.threads[id]; len(t) == 0 || t[0].ID != oldest {
		return nil, false
	}
	if s.paging == nil {
		s.paging = map[string]*channelPaging{}
	}
	p := s.paging[id]
	if p == nil {
		p = &channelPaging{}
		s.paging[id] = p
	}
	if p.reading || p.failed || p.first {
		return nil, false
	}
	p.reading = true
	return p, true
}

// endOlder takes the answer to p's read, unless the channel was left since.
func (s *channelsStore) endOlder(id string, p *channelPaging, page []api.ChannelMessage, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paging[id] != p {
		return
	}
	p.reading, p.failed = false, err != nil
	if err != nil {
		return
	}
	t := s.threads[id]
	p.first = len(page) < api.ChannelPage
	if len(page) > 0 && len(t) > 0 && page[len(page)-1].ID < t[0].ID {
		s.threads[id] = append(slices.Clip(page), t...)
	}
}

// leave drops channel id's read in flight.
func (s *channelsStore) leave(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.paging[id]; p != nil && !p.first {
		delete(s.paging, id)
	}
}

func (s *channelsStore) olderState(id string) channelPaging {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.paging[id]; p != nil {
		return *p
	}
	return channelPaging{}
}

// readOlder reads the page of channel id's thread before oldest.
func (u *window) readOlder(id string, oldest int64) {
	p, ok := u.model.channels.beginOlder(id, oldest)
	if !ok {
		return
	}
	client := u.client.For(id)
	go func() {
		page, err := client.ChannelMessages(u.ctx, id, oldest)
		if err != nil {
			u.logErr("read a channel's older messages", err)
		}
		u.model.channels.endOlder(id, p, page, err)
		u.model.invalidate()
	}()
}

// readBack reads the page before msgs as the list comes near their first row,
// and again after a failure once the person has scrolled away and back.
func (u *window) readBack(id string, pos layout.Position, msgs []api.ChannelMessage) {
	switch {
	case pos.Count == 0:
	case pos.First >= channelReadAhead:
		u.model.channels.retry(id)
	// A thread shorter than a page was read whole.
	case len(msgs) >= api.ChannelPage:
		u.readOlder(id, msgs[0].ID)
	}
}

// threadRows is a thread's rows as last laid out, by which its list keeps its
// place when a page lands over them.
type threadRows struct {
	// oldest is the first message the rows held, ids each item's message, 0
	// for none, and heights those of the items laid out, width wide.
	oldest  int64
	ids     []int64
	heights map[int]int
	width   int
	now     time.Time
}

// hold keeps the message under the eye where it is when items start on an
// older message than the last frame's. It holds the bottom of the first row
// still shown: a page changes what is over a row's words, its time line and
// its author's name, and folds a worked line into the message it ends.
func (v *threadRows) hold(gtx C, list *widget.List, items []layout.Widget, ids []int64, oldest int64, column func(C, layout.Widget) D) {
	landed := v.oldest != 0 && oldest < v.oldest
	pos := &list.Position
	// A list at its end stays there on its own.
	if landed && pos.BeforeEnd {
		y := -pos.Offset
		for i := pos.First; ; i++ {
			h, ok := v.heights[i]
			if !ok {
				break
			}
			y += h
			if i >= len(v.ids) || v.ids[i] == 0 {
				continue
			}
			if n := slices.Index(ids, v.ids[i]); n >= 0 {
				probe := op.Record(gtx.Ops)
				g := gtx.Disabled()
				// a fold still opening is measured as the last frame drew it, so
				// its growth goes under its line, not over it
				g.Now = v.now
				// as the list lays a row out: its width, any height
				g.Constraints = layout.Constraints{Min: image.Pt(v.width, 0), Max: image.Pt(v.width, unboundedHeight)}
				height := column(g, items[n]).Size.Y
				probe.Stop()
				pos.First, pos.Offset = n, height-y
				break
			}
		}
	}
	v.oldest, v.ids, v.now = oldest, ids, gtx.Now
}
