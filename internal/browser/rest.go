package browser

import (
	"context"
	"log/slog"
	"time"
)

// restAfter is how long a page no pane shows sits unused before it rests.
// Shorter than idleAfter: resting asks nobody and the next use ends it.
const restAfter = time.Minute

// restUnseen has the pages no pane or window shows, and nobody used for
// restAfter, run as pages out of sight (Page.Rest). It says so again each time
// it looks: a new size, which is no use of the page, wakes it too.
func (s *Service) restUnseen() {
	s.mu.Lock()
	var idle []*session
	for _, sess := range s.byID {
		if s.restsLocked(sess) {
			idle = append(idle, sess)
		}
	}
	s.mu.Unlock()
	for _, sess := range idle {
		s.rest(sess)
	}
}

func (s *Service) restsLocked(sess *session) bool {
	return s.byID[sess.id] == sess && sess.alive() && !sess.headed && !sess.watching && sess.lastUsed.Before(s.now().Add(-restAfter))
}

// rest holds the owner's lock, so no pane attaches between the look and the
// call and shows a page at rest; a lock already held is a page in use.
func (s *Service) rest(sess *session) {
	lock := s.ownerLock(sess.owner)
	if !lock.TryLock() {
		return
	}
	defer lock.Unlock()
	s.mu.Lock()
	still := s.restsLocked(sess)
	s.mu.Unlock()
	if !still {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), inputWait)
	defer cancel()
	if err := sess.page.Rest(ctx); err != nil && sess.alive() {
		slog.Warn("browser: rest a page nobody sees", "owner", sess.owner, "err", err)
	}
}
