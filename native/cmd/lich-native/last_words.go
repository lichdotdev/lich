package main

import (
	"context"
	"log"
	"sync"

	"github.com/lichdotdev/lich/native/ui/markdown"
)

// turnWords is what the agent said at the end of one finished turn, read at
// most once. It lives in the turn's statusEntry: a new turn lets go of it, so a
// read that lands late writes where no screen looks.
type turnWords struct {
	// asked and line are the model's mutex's; said and err are once's.
	asked bool
	line  string
	once  sync.Once
	said  string
	err   error
}

// wordsOf is the finished turn's words of session id, nil while it has none to
// say: a turn not done, or one a program reported, which the agent's
// conversation does not describe.
func (s *statusStore) wordsOf(id string) *turnWords {
	e, ok := s.entries[id]
	if !ok || e.status != statusDone || e.program {
		return nil
	}
	if e.words == nil {
		e.words = &turnWords{}
	}
	return e.words
}

// lastWords is the closing words of session id's finished turn as one line of
// plain text, "" for none. Screens ask while drawing: the first ask starts the
// read and the frame goes on without it.
func (m *model) lastWords(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.status.wordsOf(id)
	if w == nil {
		return ""
	}
	if !w.asked {
		w.asked = true
		go m.readWords(context.Background(), id, w)
	}
	return w.line
}

// finishedSaid is what the desktop notification of session id recaps: the same
// read the screens show, raw.
func (m *model) finishedSaid(ctx context.Context, id string) (string, error) {
	m.mu.Lock()
	w := m.status.wordsOf(id)
	if w != nil {
		w.asked = true
	}
	m.mu.Unlock()
	if w == nil {
		return m.client.For(id).LastTurnSaid(ctx, id)
	}
	return m.readWords(ctx, id, w)
}

// readWords reads w once, blocking whoever else asks until it has landed.
func (m *model) readWords(ctx context.Context, id string, w *turnWords) (string, error) {
	w.once.Do(func() {
		w.said, w.err = m.client.For(id).LastTurnSaid(ctx, id)
		if w.err != nil {
			log.Printf("last turn of %s: %v", id, w.err)
			return
		}
		line := markdown.PlainLine(w.said)
		m.mu.Lock()
		w.line = line
		m.mu.Unlock()
		m.invalidate()
	})
	return w.said, w.err
}
