package bots

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/store"
)

// Forge is where an event routine looks (internal/project).
type Forge interface {
	Events(path, event string) ([]api.ForgeNews, error)
	EventSupported(path, event string) error
	// Detailed fills in what news about to wake a bot needs past the look,
	// with a call of its own per item that needs one.
	Detailed(path, event string, news []api.ForgeNews) []api.ForgeNews
}

// SetForge wires where event routines look; without one they never wake.
func (s *Service) SetForge(f Forge) {
	s.forge = f
}

// eventShare is how long one look answers every routine asking the same of
// the same checkout: the routine clock's tick, so routines due together share
// a call.
const eventShare = tick

// look is one answer from the forge.
type look struct {
	at   time.Time
	news []api.ForgeNews
	err  error
}

func lookKey(path, event string) string { return path + "\x00" + event }

// considerEvent looks at the forge for r and wakes its bot on what it has not
// seen. The first look only learns what is already there; news a busy
// session or the daily limit holds back waits for the next look.
func (s *Service) considerEvent(r store.StoredRoutine, bot api.Bot, due, now time.Time) {
	s.handled(r, due)
	if s.forge == nil || !s.freeFor(r) {
		return
	}
	news, err := s.lookAt(r, now)
	if err != nil {
		s.fail(r, now, err.Error())
		return
	}
	keys, fresh := unseen(r, news)
	if !r.Looked || len(fresh) == 0 {
		s.saveSeen(r, keys)
		return
	}
	if s.overLimit(bot, now) {
		return
	}
	lang := s.relay.Lang()
	summary := s.routineSummary(r, due, now) + " " + prompt.For(lang).RoutineNews
	fresh = s.forge.Detailed(s.sessionDir(r.SessionID), r.Event, fresh)
	body := []relay.Element{{Tag: "prompt", Text: r.Prompt}, {Tag: "news", Text: newsLines(fresh)}}
	if s.deliverRun(r, summary, now, body) {
		s.saveSeen(r, keys)
	}
}

// lookAt asks the forge, or reuses the answer another routine got this tick.
func (s *Service) lookAt(r store.StoredRoutine, now time.Time) ([]api.ForgeNews, error) {
	path := s.sessionDir(r.SessionID)
	key := lookKey(path, r.Event)
	s.mu.Lock()
	l, ok := s.looks[key]
	s.mu.Unlock()
	if ok && now.Sub(l.at) < eventShare {
		return l.news, l.err
	}
	news, err := s.forge.Events(path, r.Event)
	s.mu.Lock()
	s.looks[key] = look{at: now, news: news, err: err}
	s.mu.Unlock()
	return news, err
}

// saveSeen records keys unless r already holds the same set: a look that
// changed nothing writes nothing.
func (s *Service) saveSeen(r store.StoredRoutine, keys []string) {
	if r.Looked && slices.Equal(slices.Sorted(slices.Values(keys)), slices.Sorted(slices.Values(r.Seen))) {
		return
	}
	if err := s.store.SetRoutineSeen(r.ID, keys); err != nil {
		slog.Warn("bots: record what a routine saw", "routine", r.Name, "err", err)
	}
}

// seenKept is how many keys a review_requested routine remembers: every key
// of a look, and the newest of the ones before it up to this many, so a
// review asked again on the same head does not wake the bot again. Other
// events remember only their last look, so an item that comes back (a pull
// request reopened) wakes it again.
const seenKept = 1000

// unseen is the keys r remembers after this look, what its filter lets
// through first, and the news among it r has not seen.
func unseen(r store.StoredRoutine, news []api.ForgeNews) (keys []string, fresh []api.ForgeNews) {
	for _, n := range news {
		if !passes(r.Event, r.Filter, n) {
			continue
		}
		keys = append(keys, n.Key)
		if !slices.Contains(r.Seen, n.Key) {
			fresh = append(fresh, n)
		}
	}
	if r.Event != api.EventReviewRequested {
		return keys, fresh
	}
	for _, k := range r.Seen {
		if len(keys) >= seenKept {
			break
		}
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys, fresh
}

func passes(event string, f api.RoutineFilter, n api.ForgeNews) bool {
	branch := n.Base
	if event == api.EventRunFinished {
		branch = n.HeadBranch
	}
	switch {
	case f.Base != "" && branch != f.Base:
		return false
	case f.Label != "" && !slices.Contains(n.Labels, f.Label):
		return false
	}
	return f.Drafts || !n.Draft
}

// newsLines is the news as the bot reads it, one line each: forge data, in
// no language of its own.
func newsLines(news []api.ForgeNews) string {
	lines := make([]string, 0, len(news))
	for _, n := range news {
		line := fmt.Sprintf("#%d %s", n.Number, n.Title)
		if n.Author != "" {
			line += " (" + n.Author + ")"
		}
		line += " " + n.URL
		if n.HeadBranch != "" {
			line += " " + n.HeadBranch + "@" + n.HeadSHA
		}
		if n.Detail != "" {
			line += " | " + n.Detail
		}
		lines = append(lines, line)
	}
	text := strings.Join(lines, "\n")
	if r := []rune(text); len(r) > checkOutputLimit {
		text = string(r[:checkOutputLimit])
	}
	return text
}
