package bots

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

const (
	// WaitPerson is the waiting_on that names the person, who is no member.
	WaitPerson = "person"
	// followUpAfter is how long a declared wait goes unanswered before its
	// member is woken to chase it: long beside a bot's turn (of the 108 turns
	// one user's channels ran on 2026-12-18 and 19, 94 took under a minute
	// and the longest 10 minutes), short beside the 46 minutes one of those
	// channels sat silent, its bots waiting on a person who did not know it.
	followUpAfter = 15 * time.Minute
	// followUpLimit is how many times one wait wakes its member: a person
	// away for the night is reminded twice, not every followUpAfter.
	followUpLimit = 2
)

// channelWait is a member waiting in a channel on another member, or on the
// person when on is "", since its post said so (waiting_on); chased counts
// the wakes it got for it.
type channelWait struct {
	channelID string
	member    string
	on        string
	since     time.Time
	chased    int
}

// waitTarget is whom a post's waiting_on names in c: a member other than
// the poster, or the person (""). declared is false when it names nobody.
func waitTarget(c api.Channel, poster, waitingOn string) (on string, declared bool, err error) {
	name := strings.TrimPrefix(strings.TrimSpace(waitingOn), "@")
	if name == "" {
		return "", false, nil
	}
	if strings.EqualFold(name, WaitPerson) {
		return "", true, nil
	}
	i := slices.IndexFunc(c.Members, func(m api.ChannelMember) bool {
		return strings.EqualFold(name, m.Label) || m.SessionID == name
	})
	if i < 0 || c.Members[i].SessionID == poster {
		return "", false, fmt.Errorf("waiting_on %q is neither %s nor another member of #%s", waitingOn, WaitPerson, c.Name)
	}
	return c.Members[i].SessionID, true, nil
}

// setWait records what member's last post in channelID left it waiting on,
// or that it waits on nothing. A wait declared again on the same one keeps
// its count, so a member chasing it cannot reset its own limit.
func (s *Service) setWait(channelID, member, on string, declared bool) {
	key := wakeKey(channelID, member)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !declared {
		delete(s.waits, key)
		return
	}
	w := s.waits[key]
	if w == nil || w.on != on {
		w = &channelWait{channelID: channelID, member: member, on: on}
		s.waits[key] = w
	}
	w.since = s.now()
}

// answerWaits ends the waits in channelID on author ("" the person), whose
// message just landed there, and answers the members that waited on it.
func (s *Service) answerWaits(channelID, author string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var waiters []string
	for key, w := range s.waits {
		if w.channelID == channelID && w.on == author && w.member != author {
			delete(s.waits, key)
			waiters = append(waiters, w.member)
		}
	}
	return waiters
}

// wakeWaiters adds to a message's targets, addressed, the members of c that
// waited on its author: what they waited for may be in it, named or not.
func (s *Service) wakeWaiters(c api.Channel, author string, targets []string, addressed map[string]bool) []string {
	for _, member := range s.answerWaits(c.ID, author) {
		addressed[member] = true
		if !slices.Contains(targets, member) && slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == member }) {
			targets = append(targets, member)
		}
	}
	return targets
}

// chaseWaits wakes each member whose wait went unanswered for followUpAfter
// to chase it, followUpLimit times at most; one in its turn is left to it.
func (s *Service) chaseWaits(now time.Time) {
	s.mu.Lock()
	var due []*wake
	for key, w := range s.waits {
		if now.Sub(w.since) < followUpAfter || s.inTurnLocked(w.channelID, w.member) {
			continue
		}
		if w.chased >= followUpLimit {
			delete(s.waits, key)
			continue
		}
		w.chased++
		w.since = now
		due = append(due, &wake{channelID: w.channelID, member: w.member, addressed: true, chase: true, waitingOn: w.on})
	}
	s.mu.Unlock()
	for _, w := range due {
		s.wakeMember(w)
	}
}

// waitedLabel names whom a wait is on, as the member reads it.
func (s *Service) waitedLabel(on string) string {
	if on == "" {
		return prompt.For(s.relay.Lang()).ChannelPerson
	}
	return s.store.SessionLabel(on)
}
