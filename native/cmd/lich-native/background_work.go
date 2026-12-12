package main

import (
	"context"
	"maps"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// icBackground is the mark, in a card's corner slot, of a session at rest
// whose agent left work running: a server, a long command, a subagent.
var icBackground = icons.Lucide("activity")

// loadBackgroundWork reads the sessions of client's backend with background
// work, in place of the ones known there.
func (m *model) loadBackgroundWork(ctx context.Context, client *backend.Client) error {
	list, err := client.ChatBackgroundWork(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.DeleteFunc(m.background, func(id string, _ bool) bool { return backend.ServerOf(id) == client.Server() })
	for _, b := range list {
		m.background[b.ID] = b.Running
	}
	return nil
}

func (m *model) backgroundEvent(b api.SessionBackground) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b.Running {
		m.background[b.ID] = true
	} else {
		delete(m.background, b.ID)
	}
}
