package bots

import (
	"slices"

	"github.com/lichdotdev/lich/api"
)

// round is a message of the person going round the members of its channel it
// does not name, in their order, one turn at a time, so each reads what the
// ones before it said: members woken together answer the same thing at once.
// ahead is whose turns it waits on: the members the message names, woken
// before the round (wakeNamed), then the one in its turn; left the members
// after them.
type round struct {
	channel   api.Channel
	msg       api.ChannelMessage
	left      []string
	addressed map[string]bool
	ahead     []string
}

// wakeNamed wakes the members the person's message m names, together, or
// holds the ones past channelParallel. A round already going waits on them
// and has them no more.
func (s *Service) wakeNamed(channelID string, m api.ChannelMessage, named []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.rounds[channelID]; r != nil {
		r.left = without(r.left, named)
		r.ahead = append(r.ahead, named...)
	}
	for _, member := range named {
		s.startLocked(&wake{channelID: channelID, member: member, msg: m, root: m.ID, addressed: true, fresh: true})
	}
}

// startRound starts r in its channel. It takes over a round already going:
// whom that one waited on and the members it had yet to reach, addressed if
// they were. A member that has read everything by its turn is skipped
// (deliverWake), so none is woken twice for one message.
func (s *Service) startRound(r round) {
	id := r.channel.ID
	s.mu.Lock()
	if old := s.rounds[id]; old != nil {
		r.ahead = append(old.ahead, r.ahead...)
		for _, m := range old.left {
			r.addressed[m] = r.addressed[m] || old.addressed[m]
		}
		r.left = inChannelOrder(r.channel, append(old.left, r.left...))
	}
	s.rounds[id] = &r
	s.mu.Unlock()
	s.advanceRound(id)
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

func without(members, out []string) []string {
	return slices.DeleteFunc(slices.Clone(members), func(m string) bool { return slices.Contains(out, m) })
}

// advanceRound wakes the next member of the channel's round once none it
// waits on holds a wake there, in flight or held. A turn that never ends
// gives its slot back on the stale-wake deadlines (endStaleWakes), and the
// round goes on from there.
func (s *Service) advanceRound(channelID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rounds[channelID]
	if r == nil {
		return
	}
	fresh := len(r.ahead) == 0
	r.ahead = slices.DeleteFunc(r.ahead, func(m string) bool { return !s.inTurnLocked(channelID, m) })
	if len(r.ahead) > 0 {
		return
	}
	if len(r.left) == 0 {
		delete(s.rounds, channelID)
		return
	}
	next := r.left[0]
	r.ahead, r.left = []string{next}, r.left[1:]
	s.startLocked(&wake{channelID: channelID, member: next, msg: r.msg, root: r.msg.ID, addressed: r.addressed[next], fresh: fresh})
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
