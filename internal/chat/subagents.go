package chat

import (
	"context"
	"reflect"
	"slices"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// Subagents answers api.ChatSubagents: none for a provider that reports no
// native subagents (docs/ceilings.md).
func (s *Service) Subagents(ctx context.Context, opts api.SessionIDOptions) ([]api.ChatSubagent, error) {
	c, err := s.ensure(ctx, opts.ID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.subagents), nil
}

// setSubagents records the chat's native subagents and tells the window when
// they changed.
func (c *chatSession) setSubagents(subagents []api.ChatSubagent) {
	c.mu.Lock()
	same := reflect.DeepEqual(c.subagents, subagents)
	c.subagents = subagents
	c.mu.Unlock()
	if !same {
		events.Send(c.svc.hub.Emit, api.ChatSubagentsEvent, api.ChatSubagentsUpdate{SessionID: c.id, Subagents: subagents})
	}
}
