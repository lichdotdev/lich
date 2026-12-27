package bots

import (
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/store"
)

// factFor is how long who has write access and the default branch are taken as
// read: a stranger's item stays news on every look, and each would ask again.
const factFor = 10 * time.Minute

// fact is one answer about a repository.
type fact struct {
	at    time.Time
	names []string
	err   error
}

// known is the fact under key, asked for again past factFor, or on the next
// look when it could not be read.
func (s *Service) known(key string, now time.Time, ask func() ([]string, error)) ([]string, error) {
	s.mu.Lock()
	f, ok := s.facts[key]
	s.mu.Unlock()
	holds := factFor
	if f.err != nil {
		holds = eventShare
	}
	if ok && now.Sub(f.at) < holds {
		return f.names, f.err
	}
	names, err := ask()
	s.mu.Lock()
	s.facts[key] = fact{at: now, names: names, err: err}
	s.mu.Unlock()
	return names, err
}

func (s *Service) defaultBranch(r store.StoredRoutine, now time.Time) (string, error) {
	path := s.sessionDir(r.SessionID)
	names, err := s.known(lookKey(path, "default branch"), now, func() ([]string, error) {
		name, err := s.forge.DefaultBranch(path)
		return []string{name}, err
	})
	if err != nil {
		return "", err
	}
	return names[0], nil
}

// byWriters splits news into what people with write access wrote and the rest,
// which stays unseen, as an item no filter lets through does.
func (s *Service) byWriters(r store.StoredRoutine, news []api.ForgeNews, now time.Time) (wrote, held []api.ForgeNews, err error) {
	path := s.sessionDir(r.SessionID)
	if err := s.forge.WritersSupported(path, r.Event); err != nil {
		return nil, nil, err
	}
	writers, err := s.known(lookKey(path, "writers"), now, func() ([]string, error) { return s.forge.Writers(path) })
	if err != nil {
		return nil, nil, err
	}
	for _, n := range news {
		who := n.Author
		if r.Event == api.EventRunFinished {
			who = n.Starter
		}
		if slices.ContainsFunc(writers, func(w string) bool { return who != "" && strings.EqualFold(w, who) }) {
			wrote = append(wrote, n)
		} else {
			held = append(held, n)
		}
	}
	return wrote, held, nil
}

// ownFilter is what a bot's own save leaves r's filter as: a side it did not
// name keeps what the routine has, or a new event routine's default.
func (s *Service) ownFilter(o api.SaveOwnRoutineOptions, bot string) (api.RoutineFilter, error) {
	f := o.Routine.Filter
	var old store.StoredRoutine
	if o.Routine.ID != "" {
		var err error
		if old, err = s.ownedRoutine(o.Routine.ID, bot, api.ScheduledByAgent); err != nil {
			return f, err
		}
	}
	f.Writers, f.Failed = old.Filter.Writers, old.Filter.Failed
	if old.Event == "" {
		f.Writers = api.WritersByDefault(o.Routine.Event) &&
			(s.forge == nil || s.forge.WritersSupported(s.sessionDir(bot), o.Routine.Event) == nil)
	}
	if o.Writers != nil {
		f.Writers = *o.Writers
	}
	if o.Failed != nil {
		f.Failed = *o.Failed
	}
	return f, nil
}
