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

// memberNameLimit is how much of a member's name goes into lich's own words:
// a session's label has no limit of its own.
const memberNameLimit = 80

// memberName is label as a line of lich's own words holds it, kept to its
// place there as newsField keeps the forge's text.
func memberName(label string) string { return plainField(label, memberNameLimit) }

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
		return fmt.Sprintf(words.ChannelJoined, memberName(m.AuthorLabel)), true
	case api.MessageLeft:
		return fmt.Sprintf(words.ChannelLeft, memberName(m.AuthorLabel)), true
	}
	return "", false
}

// inWords gives the lines of msgs that say who joined or left their text, so
// what measures a message counts them as they are read.
func (s *Service) inWords(msgs []api.ChannelMessage) []api.ChannelMessage {
	for i := range msgs {
		if text, ok := s.membershipText(msgs[i]); ok {
			msgs[i].Text = text
		}
	}
	return msgs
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
		name := memberName(m.Label)
		if bot, ok, err := s.store.Bot(m.SessionID); err == nil && ok && bot.Role != "" {
			name += " (" + plainField(bot.Role, roleLimit) + ")"
		}
		names = append(names, name)
	}
	return fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelMembers, strings.Join(names, ", "))
}
