package relay

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// What internal/bots reaches of the relay: the one delivery path every
// provider takes, and the envelope every note lich hands an agent is in.

// Deliver hands text to a session's chat, or types it at its prompt.
func (s *Service) Deliver(sessionID, text string) error {
	return s.deliver(sessionID, text)
}

// DeliverFiles is Deliver with files: a chat takes them as it takes a
// person's attachments, an image as an image where its agent reads one, and a
// terminal gets their paths under the text.
func (s *Service) DeliverFiles(sessionID, text string, files []api.DropAttachment) error {
	return s.deliverFiles(sessionID, text, files)
}

// Deliverable is whether a session can take a message now without it landing
// in the middle of a turn or of what the person is typing.
func (s *Service) Deliverable(sessionID string) (bool, error) {
	return s.takesDelivery(sessionID)
}

// Lang is the language lich writes to agents in.
func (s *Service) Lang() prompt.Lang {
	return s.lang()
}

// Notice is a notice envelope of topic: its summary, then each element in order.
func Notice(topic, summary string, body ...Element) string {
	env := Envelope{Kind: KindNotice, Topic: topic, Body: append([]Element{{"summary", summary}}, body...)}
	return env.String()
}

// RoutineNotice is a routine's notice, titled with the routine's name so a
// chat names the run without reading a summary written in the agents' language.
func RoutineNotice(name, summary string, body ...Element) string {
	env := Envelope{Kind: KindNotice, Topic: TopicRoutine, Title: name, Body: append([]Element{{"summary", summary}}, body...)}
	return env.String()
}

// LateNotice is how a prompt that missed its time says so, "" for one on time.
func LateNotice(lang prompt.Lang, at, now int64) string {
	return lateNotice(lang, at, now)
}

// SetRoles wires where a session's role as a bot is read, for the roster.
func (s *Service) SetRoles(role func(sessionID string) string) {
	s.role = role
}
