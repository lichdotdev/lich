package main

import (
	"context"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// botCatalogStore is the bot catalog as the backend last read it: asked again
// each time the page is opened, the copy shown kept while it is.
type botCatalogStore struct {
	client     *backend.Client
	invalidate func()

	mu      sync.Mutex
	cat     *api.BotCatalog
	err     string
	reading bool
}

func newBotCatalogStore(client *backend.Client, invalidate func()) *botCatalogStore {
	return &botCatalogStore{client: client, invalidate: invalidate}
}

// read is the catalog, or why there is none: both empty while the read runs.
// The first call starts it.
func (s *botCatalogStore) read() (*api.BotCatalog, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cat == nil && s.err == "" && !s.reading {
		s.fetch()
	}
	return s.cat, s.err
}

// refresh reads the catalog again, a failure to read it forgotten.
func (s *botCatalogStore) refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.reading {
		s.err = ""
		s.fetch()
	}
}

// fetch reads the catalog. Called with mu held.
func (s *botCatalogStore) fetch() {
	s.reading = true
	go func() {
		cat, err := s.client.BotCatalog(context.Background())
		s.mu.Lock()
		s.reading = false
		switch {
		case err == nil:
			s.cat = &cat
		case s.cat == nil:
			s.err = backend.ErrorText(err)
		}
		s.mu.Unlock()
		s.invalidate()
	}()
}
