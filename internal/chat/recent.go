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
func (s *Service) Recent(_ context.Context, opts api.SessionIDOptions) ([]api.ChatRecentConversation, error) {
	_, kind, cwd, err := s.store.SessionSpawn(opts.ID)
	if err != nil {
		return nil, err
	}
	parked, err := s.store.ParkedBeside(opts.ID)
	if err != nil {
		return nil, err
	}
	parked = slices.DeleteFunc(parked, func(c api.ChatRecentConversation) bool {
		return !s.term.Resumable(kind, c.Conversation, cwd)
	})
	return parked[:min(len(parked), recentShown)], nil
}
