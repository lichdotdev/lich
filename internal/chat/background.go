package chat

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// BackgroundWork is whether session id's agent has work running in the
// background (terminal.ChatSink): only Claude Code's chat reports it
// (docs/ceilings.md).
func (s *Service) BackgroundWork(id string) bool {
	c := s.running(id)
	return c != nil && c.backgroundWork()
}

// WorkingInBackground answers api.ChatBackgroundWork.
func (s *Service) WorkingInBackground(context.Context, api.None) ([]api.SessionBackground, error) {
	s.mu.Lock()
	chats := slices.Collect(maps.Values(s.sessions))
	s.mu.Unlock()
	list := []api.SessionBackground{}
	for _, c := range chats {
		if c.backgroundWork() {
			list = append(list, api.SessionBackground{ID: c.id, Running: true})
		}
	}
	slices.SortFunc(list, func(a, b api.SessionBackground) int { return cmp.Compare(a.ID, b.ID) })
	return list, nil
}

func (c *chatSession) backgroundWork() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.background
}

// setBackground records whether the agent has work running in the background,
// and tells the window when that changed.
func (c *chatSession) setBackground(running bool) {
	c.mu.Lock()
	same := c.background == running
	c.background = running
	c.mu.Unlock()
	if !same {
		events.Send(c.svc.hub.Emit, api.SessionBackgroundEvent, api.SessionBackground{ID: c.id, Running: running})
	}
}
