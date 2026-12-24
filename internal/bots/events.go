package bots

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	if _, on := s.stillOn(r.ID); !on {
		return
	}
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
	if _, on := s.stillOn(r.ID); !on {
		return
	}
	told, held := fitting(fresh)
	body := []relay.Element{{Tag: "prompt", Text: r.Prompt}, {Tag: "news", Text: newsLines(told)}}
	if s.deliverRun(r, summary, now, body) {
		s.saveSeen(r, withoutHeld(keys, told, held))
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

// newsLimit is how many characters of news one notice carries.
const newsLimit = 4000

// newsFieldLimit is how much of one field reaches the bot, so no item takes
// the notice from the others. The longest lich writes is a failed run's
// detail, failedJobsShown job names of about 45 characters.
const newsFieldLimit = 600

// fitting splits news into what one notice carries and what waits for the
// next look. The first item always goes, or one past the limit alone would
// hold the rest back forever.
func fitting(news []api.ForgeNews) (told, held []api.ForgeNews) {
	size := 0
	for i, n := range news {
		size += utf8.RuneCountInString(newsLine(n)) + len("\n")
		if i > 0 && size > newsLimit {
			return news[:i], news[i:]
		}
	}
	return news, nil
}

// withoutHeld is keys less the ones of news held back, so the next look finds
// it unseen. Items can share a key, and one told is told for all of them.
func withoutHeld(keys []string, told, held []api.ForgeNews) []string {
	has := func(news []api.ForgeNews, key string) bool {
		return slices.ContainsFunc(news, func(n api.ForgeNews) bool { return n.Key == key })
	}
	return slices.DeleteFunc(keys, func(k string) bool { return has(held, k) && !has(told, k) })
}

// newsLines is the news as the bot reads it, one line each: forge data, in
// no language of its own.
func newsLines(news []api.ForgeNews) string {
	lines := make([]string, 0, len(news))
	for _, n := range news {
		lines = append(lines, newsLine(n))
	}
	return strings.Join(lines, "\n")
}

func newsLine(n api.ForgeNews) string {
	line := fmt.Sprintf("#%d %s", n.Number, newsField(n.Title))
	if n.Author != "" {
		line += " (" + newsField(n.Author) + ")"
	}
	line += " " + newsField(n.URL)
	if n.HeadBranch != "" {
		line += " " + newsField(n.HeadBranch) + "@" + newsField(n.HeadSHA)
	}
	if n.Detail != "" {
		line += " | " + newsField(n.Detail)
	}
	return line
}

// newsField is text other people wrote, kept to its place in the notice: on
// one line, cut, and with no "<" to close <news> or open a tag of its own
// (docs/hooks/notification.md, Text).
func newsField(text string) string { return plainField(text, newsFieldLimit) }

func plainField(text string, limit int) string {
	words := strings.FieldsFunc(text, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp) })
	return strings.ReplaceAll(clipTo(strings.Join(words, " "), limit), "<", "&lt;")
}
