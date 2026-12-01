package main

import (
	"context"
	"log"
	"slices"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// subagentCardsStore is Settings › Subagents as the backend last read it, one
// per window: loaded at start and again on api.SubagentCardsChangedEvent and
// api.LibraryChangedEvent, since what a card can bring is the library's
// reading of the user's setup. Read by the Subagents screens.
type subagentCardsStore struct {
	mu     sync.Mutex
	list   []api.SubagentCardProvider
	loaded bool
	// servers is each server's settings, by id.
	servers map[string][]api.SubagentCardProvider
}

// reloadSubagentCards reads client's backend's settings again after event
// name said they moved.
func (m *model) reloadSubagentCards(ctx context.Context, client *backend.Client, name string) {
	if err := m.subagentCards.load(ctx, client); err != nil {
		log.Printf("%s: %v", name, err)
	}
	m.invalidate()
}

func (s *subagentCardsStore) load(ctx context.Context, client *backend.Client) error {
	list, err := client.SubagentCards(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if server := client.Server(); server != "" {
		if s.servers == nil {
			s.servers = map[string][]api.SubagentCardProvider{}
		}
		s.servers[server] = list
		return nil
	}
	s.list, s.loaded = list, true
	return nil
}

// ofServer is server's settings, false before the first read.
func (s *subagentCardsStore) ofServer(server string) ([]api.SubagentCardProvider, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, ok := s.servers[server]
	return slices.Clone(list), ok
}

func (s *subagentCardsStore) forget(server string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.servers, server)
}

// provider is provider's settings on server's lich ("" for this computer's),
// false before the first read or for a provider that lich does not list.
func (s *subagentCardsStore) provider(server, id string) (api.SubagentCardProvider, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.listOf(server) {
		if p.Provider == id {
			p.Items = append([]api.SubagentCardItem(nil), p.Items...)
			return p, true
		}
	}
	return api.SubagentCardProvider{}, false
}

// listOf is server's list; the caller holds s.mu.
func (s *subagentCardsStore) listOf(server string) []api.SubagentCardProvider {
	if server == "" {
		return s.list
	}
	return s.servers[server]
}

// setCards files a cards switch the person just pressed, until the backend's
// answer replaces it.
func (s *subagentCardsStore) setCards(server, provider string, on bool) {
	s.edit(server, provider, func(p *api.SubagentCardProvider) { p.Cards = on })
}

// setBring files an item switch the same way.
func (s *subagentCardsStore) setBring(server, provider, item string, on bool) {
	s.edit(server, provider, func(p *api.SubagentCardProvider) {
		for i := range p.Items {
			if p.Items[i].ID == item {
				p.Items[i].On = on
			}
		}
	})
}

func (s *subagentCardsStore) edit(server, provider string, edit func(*api.SubagentCardProvider)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.listOf(server)
	for i := range list {
		if list[i].Provider == provider {
			edit(&list[i])
		}
	}
}
