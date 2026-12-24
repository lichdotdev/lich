package bots

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/store"
)

// membersChanged shows the windows who joined and left, and settles what
// the leavers left pending. The lines wake nobody.
func (s *Service) membersChanged(change store.MemberChange) {
	for _, m := range change.Lines {
		if m.Kind == api.MessageLeft {
			s.leftWaits(m.ChannelID, m.Author, m.AuthorLabel)
		}
		events.Send(s.window.Emit, api.ChannelMessageEvent, m)
	}
	s.closeLeft(change.Seats)
}

// membershipText is m in the words an agent reads, false for a line that is
// neither a member joining nor one leaving.
func (s *Service) membershipText(m api.ChannelMessage) (string, bool) {
	words := prompt.For(s.relay.Lang())
	switch m.Kind {
	case api.MessageJoined:
		return fmt.Sprintf(words.ChannelJoined, m.AuthorLabel), true
	case api.MessageLeft:
		return fmt.Sprintf(words.ChannelLeft, m.AuthorLabel), true
	}
	return "", false
}

// nothingSaid is whether msgs holds no more than members joining and leaving,
// which is not worth a turn.
func nothingSaid(msgs []api.ChannelMessage) bool {
	return !slices.ContainsFunc(msgs, func(m api.ChannelMessage) bool {
		return m.Kind != api.MessageJoined && m.Kind != api.MessageLeft
	})
}

// membersNow tells a seat's conversation who is in c, each by name and role.
func (s *Service) membersNow(c api.Channel) string {
	var names []string
	for _, m := range c.Members {
		if m.Label == "" { // its session was deleted
			continue
		}
		name := m.Label
		if bot, ok, err := s.store.Bot(m.SessionID); err == nil && ok && bot.Role != "" {
			name += " (" + bot.Role + ")"
		}
		names = append(names, name)
	}
	return fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelMembers, strings.Join(names, ", "))
}
