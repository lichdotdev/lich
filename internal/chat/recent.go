package chat

import (
	"context"
	"slices"

	"github.com/lichdotdev/lich/api"
)

// recentShown is how many conversations a new chat offers.
const recentShown = 3

// Recent answers api.ChatRecent: what ChatResume would open in this session,
// so only a conversation that still resumes in its checkout.
func (s *Service) Recent(_ context.Context, opts api.ChatRecentOptions) ([]api.ChatRecentConversation, error) {
	kind, cwd, parked, err := s.parkedFor(opts)
	if err != nil {
		return nil, err
	}
	parked = slices.DeleteFunc(parked, func(c api.ChatRecentConversation) bool {
		return !s.term.Resumable(kind, c.Conversation, cwd)
	})
	return parked[:min(len(parked), recentShown)], nil
}

// parkedFor is the closed conversations opts asks about, with the agent and
// the checkout they must still resume in.
func (s *Service) parkedFor(opts api.ChatRecentOptions) (kind, cwd string, parked []api.ChatRecentConversation, err error) {
	if opts.ID == "" {
		parked, cwd, err = s.store.ParkedFor(opts.ProjectID, opts.Kind)
		return opts.Kind, cwd, parked, err
	}
	if _, kind, cwd, err = s.store.SessionSpawn(opts.ID); err != nil {
		return "", "", nil, err
	}
	parked, err = s.store.ParkedBeside(opts.ID)
	return kind, cwd, parked, err
}
