package bots

import (
	"slices"

	"github.com/lichdotdev/lich/api"
)

// round is a message of the person going round a channel's members in their
// order, one turn at a time, so each reads what the ones before it said:
// members woken together answer the same thing at once. current is the member
// in its turn, "" before the first; left the members after it.
type round struct {
	msg       api.ChannelMessage
	left      []string
	addressed map[string]bool
	current   string
}

// startRound starts r for a channel. A round already going is replaced: the
// member in its turn ends it, then the new round wakes from the top, and a
// member that has read everything by then is skipped (deliverWake), so none
// is woken twice for one message. A member the old round had yet to reach
// stays in it, addressed, if it was addressed, so a later message frees none
// from answering, even one whose triage left that member out.
func (s *Service) startRound(c api.Channel, r round) {
	if len(r.left) == 0 {
		return
	}
	s.mu.Lock()
	if old := s.rounds[c.ID]; old != nil {
		r.current = old.current
		for _, m := range old.left {
			if old.addressed[m] {
				r.addressed[m] = true
				r.left = append(r.left, m)
			}
		}
		r.left = inChannelOrder(c, r.left)
	}
	s.rounds[c.ID] = &r
	s.mu.Unlock()
	s.advanceRound(c.ID)
}

// inChannelOrder is the members of c in members, once each, in c's order.
func inChannelOrder(c api.Channel, members []string) []string {
	var out []string
	for _, m := range c.Members {
		if slices.Contains(members, m.SessionID) {
			out = append(out, m.SessionID)
		}
	}
	return out
}

// advanceRound wakes the next member of the channel's round once the one in
// its turn holds no wake there, in flight or held. A turn that never ends
// gives its slot back on the stale-wake deadlines (endStaleWakes), and the
// round goes on from there.
func (s *Service) advanceRound(channelID string) {
	s.mu.Lock()
	r := s.rounds[channelID]
	if r == nil || r.current != "" && s.inTurnLocked(channelID, r.current) {
		s.mu.Unlock()
		return
	}
	if len(r.left) == 0 {
		delete(s.rounds, channelID)
		s.mu.Unlock()
		return
	}
	fresh := r.current == ""
	r.current, r.left = r.left[0], r.left[1:]
	w := &wake{channelID: channelID, member: r.current, msg: r.msg, root: r.msg.ID, addressed: r.addressed[r.current], fresh: fresh}
	deliver := s.wakeLocked(w)
	s.mu.Unlock()
	if deliver {
		s.delivering.Go(func() { s.deliverWake(w) })
	}
}

func (s *Service) inTurnLocked(channelID, member string) bool {
	if s.busyLocked(channelID, member) {
		return true
	}
	for _, w := range s.queued[channelID] {
		if w.member == member {
			return true
		}
	}
	return false
}
