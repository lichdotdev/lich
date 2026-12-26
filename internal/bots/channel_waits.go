package bots

import (
	"cmp"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/store"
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
// the wakes it got for it. root is the request that post answered, whose cap
// on agents' posts (maxAgentPosts) its chase counts against.
type channelWait struct {
	channelID string
	member    string
	on        string
	since     time.Time
	chased    int
	root      int64
	// left is the name on had when it left the channel, "" while it is there.
	left string
	// post is the message that declared the wait, 0 until it lands, and text
	// what it says: what the window says the member asks.
	post int64
	text string
}

// loadWaits reads the waits the store keeps over the ones in memory.
func (s *Service) loadWaits() {
	kept, err := s.store.ChannelWaits()
	if err != nil {
		slog.Warn("bots: read channel waits", "err", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.waits)
	for _, k := range kept {
		s.waits[wakeKey(k.ChannelID, k.Member)] = &channelWait{channelID: k.ChannelID, member: k.Member, on: k.On,
			left: k.Left, since: time.Unix(k.Since, 0), root: k.Root, chased: k.Chased, post: k.Post, text: waitText(k.Text)}
	}
}

// resumeWaits gives a wait that came due while lich was closed followUpAfter
// again: opening lich must not wake bots at once.
func (s *Service) resumeWaits() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, w := range s.waits {
		if now.Sub(w.since) >= followUpAfter {
			w.since = now
			s.keepWait(w.channelID, w.member)
		}
	}
}

// keepWait writes member's wait in channelID as it now stands, gone included.
// mu is held, so two writes of one wait land in the order they happened.
func (s *Service) keepWait(channelID, member string) {
	var err error
	if w := s.waits[wakeKey(channelID, member)]; w == nil {
		err = s.store.DropChannelWait(channelID, member)
	} else {
		err = s.store.SetChannelWait(store.ChannelWait{ChannelID: channelID, Member: member, On: w.on,
			Left: w.left, Post: w.post, Since: w.since.Unix(), Root: w.root, Chased: w.chased})
	}
	if err != nil {
		slog.Warn("bots: keep a channel wait", "channel", channelID, "member", member, "err", err)
	}
}

// waitText is a post as the window says what its member asks: whole, on its
// own lines, past a quote it opens with.
func waitText(text string) string {
	return clipTo(strings.TrimSpace(store.QuoteAnswered(text)), tellLimit)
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

// setWait records what member's post in channelID for request root leaves
// it waiting on, or that it waits on nothing, and answers how to put back
// the wait it replaced. A wait declared again on the same one keeps its
// count, so a member chasing it cannot reset its own limit.
func (s *Service) setWait(channelID, member, on string, declared bool, root int64) (undo func()) {
	key := wakeKey(channelID, member)
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.waits[key]
	undo = func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.waits, key)
		s.keepWait(channelID, member)
	}
	if w != nil {
		saved := *w
		undo = func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.waits[key] = &saved
			s.keepWait(channelID, member)
		}
	}
	if !declared {
		delete(s.waits, key)
		s.keepWait(channelID, member)
		return undo
	}
	if w == nil || w.on != on {
		w = &channelWait{channelID: channelID, member: member, on: on}
		s.waits[key] = w
	}
	w.since, w.root = s.now(), root
	s.keepWait(channelID, member)
	return undo
}

// postWait names the post that declared member's wait in channelID, and gives
// the wait the request it answers, that post when it answered none.
func (s *Service) postWait(channelID, member string, id int64, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.waits[wakeKey(channelID, member)]
	if w == nil {
		return
	}
	w.post, w.text = id, waitText(text)
	if w.root == 0 {
		w.root = id
	}
	s.keepWait(channelID, member)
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
			s.keepWait(channelID, w.member)
			waiters = append(waiters, w.member)
		}
	}
	return waiters
}

// leftWaits ends the wait member, out of channelID, had declared there, and
// leaves the ones on it a single chase: nobody else would wake the waiter, whose
// task needs another way. label is the name member had, which may be gone by then.
func (s *Service) leftWaits(channelID, member, label string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.waits, wakeKey(channelID, member))
	s.keepWait(channelID, member)
	for _, w := range s.waits {
		if w.channelID == channelID && w.on == member {
			w.left, w.chased = label, max(w.chased, followUpLimit-1)
			s.keepWait(channelID, w.member)
		}
	}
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

// dropChannelWaits forgets the waits of a deleted channel, whose rows the
// store drops with it.
func (s *Service) dropChannelWaits(channelID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, w := range s.waits {
		if w.channelID == channelID {
			delete(s.waits, key)
		}
	}
}

// chaseWaits wakes each member whose wait went unanswered for followUpAfter
// to chase it, followUpLimit times at most, on the request the wait answered;
// one in its turn is left to it. A wait whose request agents already posted
// past maxAgentPosts for is not chased either: its chase could wake nobody,
// and two bots waiting on each other would start over on a new request. A wait
// on a member is then dropped; one on the person stays until answered, since
// the window shows it.
func (s *Service) chaseWaits(now time.Time) {
	s.mu.Lock()
	var due []*wake
	for key, w := range s.waits {
		if now.Sub(w.since) < followUpAfter || s.inTurnLocked(w.channelID, w.member) {
			continue
		}
		if w.chased >= followUpLimit || s.agentPosts[w.root] > maxAgentPosts {
			if w.on != "" {
				delete(s.waits, key)
				s.keepWait(w.channelID, w.member)
			}
			continue
		}
		w.chased++
		w.since = now
		s.keepWait(w.channelID, w.member)
		due = append(due, &wake{channelID: w.channelID, member: w.member, root: w.root, addressed: true, chase: true, waitingOn: w.on, waitedLeft: w.left})
	}
	s.mu.Unlock()
	for _, w := range due {
		s.wakeMember(w)
	}
}

// chaseText is what wakes w's member to chase its wait in c, and that whom it
// waits on is no longer there.
func (s *Service) chaseText(c api.Channel, w *wake) string {
	words := prompt.For(s.relay.Lang())
	on := memberName(cmp.Or(w.waitedLeft, s.waitedLabel(w.waitingOn)))
	text := fmt.Sprintf(words.ChannelChase, c.Name, on, int(followUpAfter.Minutes()), ToolChannelPost)
	here := slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == w.waitingOn })
	if w.waitingOn != "" && !here {
		text += " " + fmt.Sprintf(words.ChannelLeft, on)
	}
	return text
}

// waitedLabel names whom a wait is on, as the member reads it.
func (s *Service) waitedLabel(on string) string {
	if on == "" {
		return prompt.For(s.relay.Lang()).ChannelPerson
	}
	return s.store.SessionLabel(on)
}
