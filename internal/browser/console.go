package browser

import (
	"strings"
)

// consoleErrorMax and consoleTextMax keep a page answer lean: a page that
// throws in a loop names its first errors and how many more, not every one.
const (
	consoleErrorMax = 5
	consoleTextMax  = 200
)

// consoleSink keeps each error the page's console shows until the agent's
// next page answer.
func (s *Service) consoleSink(sess *session) func(text string) {
	return func(text string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(sess.consoleErrors) < consoleErrorMax {
			sess.consoleErrors = append(sess.consoleErrors, consoleLine(text))
		} else {
			sess.consoleMore++
		}
	}
}

// consoleUntold is the errors the agent has not heard, which it now has.
func (s *Service) consoleUntold(sess *session) ([]string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, more := sess.consoleErrors, sess.consoleMore
	sess.consoleErrors, sess.consoleMore = nil, 0
	return out, more
}

// consoleLine is text on one line, cut to consoleTextMax runes.
func consoleLine(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > consoleTextMax {
		return string(r[:consoleTextMax]) + "…"
	}
	return text
}
