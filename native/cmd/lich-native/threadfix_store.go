package main

import (
	"context"
	"sync"

	"github.com/lichdotdev/lich/native/backend"
)

// threadFixStore is the review threads handed to a session, as the backend
// last announced them (api.ThreadFixesEvent): the Pulls screen reads it, and
// only the event writes it.
type threadFixStore struct {
	mu sync.Mutex
	// list is every backend's last list, and fixed whether a sent thread's
	// agent marked the commit that fixes it.
	list  []backend.ThreadFix
	fixed map[string]bool
}

// set takes server's whole list ("" for the window's own backend), in place
// of the one it sent before.
func (s *threadFixStore) set(server string, list []backend.ThreadFix) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = fromServer(s.list, server, list, func(f backend.ThreadFix) string { return f.Path })
	s.fixed = make(map[string]bool, len(s.list))
	for _, f := range s.list {
		s.fixed[f.ThreadID] = f.Commit != ""
	}
}

func (s *threadFixStore) load(ctx context.Context, client *backend.Client) error {
	list, err := client.ThreadFixes(ctx)
	if err == nil {
		list, err = keyed(client.Server(), list, keyNames{"path"})
	}
	if err != nil {
		return err
	}
	s.set(client.Server(), list)
	return nil
}

// state is whether thread id was handed to a session, and whether its agent
// marked it fixed, so it waits for the push of that fix.
func (s *threadFixStore) state(id string) (sent, fixed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fixed, sent = s.fixed[id]
	return sent, fixed
}
