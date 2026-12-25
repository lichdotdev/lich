package relay

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// What internal/bots reaches of the relay: the one delivery path every
// provider takes, and the envelope every note lich hands an agent is in.

// SetSeatThread wires what a channel seat has not read of its channel
// (internal/bots): it rides after every notice and task the relay hands the
// seat, read once delivered. Deliver leaves it out: a channel wake carries
// its own.
func (s *Service) SetSeatThread(thread func(sessionID string) (text string, read func())) {
	s.seatThread = thread
}

// withThread is message with sessionID's unread channel thread after it, and
// what marks that thread read once the message is delivered.
func (s *Service) withThread(sessionID, message string) (string, func()) {
	thread, read := s.threadOf(sessionID)
	return joinThread(message, thread), read
}

func (s *Service) threadOf(sessionID string) (string, func()) {
	if s.seatThread == nil {
		return "", func() {}
	}
	return s.seatThread(sessionID)
}

func joinThread(message, thread string) string {
	if thread == "" {
		return message
	}
	return message + "\n\n" + thread
}

// ticketThread is the seat thread t carries, taken on its first delivery and
// kept for a redelivery (watchReceipt), whose own take would find it read.
func (s *Service) ticketThread(t *ticket) (string, func()) {
	s.mu.Lock()
	kept := t.thread
	s.mu.Unlock()
	if kept != "" {
		return kept, func() {}
	}
	thread, read := s.threadOf(t.targetID)
	s.mu.Lock()
	t.thread = thread
	s.mu.Unlock()
	return thread, read
}

// Deliver hands text and files to a session's chat, as a chat prompt with
// attachments, or types it at its prompt with the files' paths under it, as a
// drop pastes them. Its control characters are dropped as Send drops them.
func (s *Service) Deliver(sessionID, text string, files []api.DropAttachment) error {
	return s.deliverFiles(sessionID, sanitize(text), files)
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
	env := Envelope{Kind: KindNotice, Topic: topic, Body: append([]Element{{Tag: "summary", Text: summary}}, body...)}
	return env.String()
}

// RoutineNotice is a routine's notice, titled with the routine's name so a
// chat names the run without reading a summary written in the agents' language.
func RoutineNotice(name, summary string, body ...Element) string {
	env := Envelope{Kind: KindNotice, Topic: TopicRoutine, Title: name, Body: append([]Element{{Tag: "summary", Text: summary}}, body...)}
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
