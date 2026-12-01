package servers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
)

// questionIDBytes is the length of a question id before hex encoding.
const questionIDBytes = 8

// question is one question ssh asks, waiting for its answer.
type question struct {
	q      api.ServerQuestion
	answer chan reply
}

type reply struct {
	text   string
	cancel bool
}

var errRefused = errors.New("the question was refused")

// ask puts ssh's question to the window and waits for its answer, up to
// api.ServerQuestionTimeout. The answer is handed to ssh and kept nowhere.
func (s *Service) ask(ctx context.Context, opts api.ServerAskOptions) (api.ServerAnswer, error) {
	qu := &question{
		q:      api.ServerQuestion{ID: randomHex(questionIDBytes), Prompt: opts.Prompt, Confirm: strings.Contains(opts.Prompt, "(yes/no")},
		answer: make(chan reply, 1),
	}
	c, err := s.pose(opts.Key, qu)
	if err != nil {
		return api.ServerAnswer{}, err
	}
	s.changed()
	defer func() {
		s.mu.Lock()
		if c.question == qu {
			c.question = nil
		}
		s.mu.Unlock()
		s.changed()
	}()
	timer := time.NewTimer(api.ServerQuestionTimeout)
	defer timer.Stop()
	select {
	case r := <-qu.answer:
		if r.cancel {
			return api.ServerAnswer{}, errRefused
		}
		return api.ServerAnswer{Answer: r.text}, nil
	case <-timer.C:
		return api.ServerAnswer{}, fmt.Errorf("nobody answered ssh within %s", api.ServerQuestionTimeout)
	case <-ctx.Done():
		return api.ServerAnswer{}, ctx.Err()
	}
}

// pose hangs qu on the connection whose ssh holds key.
func (s *Service) pose(key string, qu *question) (*conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		if key == "" || c.key != key {
			continue
		}
		if c.stopped() {
			return nil, errStopped
		}
		if c.question != nil {
			return nil, fmt.Errorf("ssh to %s is already asking a question", c.cfg.Name)
		}
		c.question = qu
		return c, nil
	}
	return nil, errors.New("no connection lich started is asking")
}

// answerQuestion hands the answer to the question opts.ID names.
func (s *Service) answerQuestion(opts api.AnswerServerOptions) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		if c.question != nil && c.question.q.ID == opts.ID {
			deliver(c.question, reply{text: opts.Answer, cancel: opts.Cancel})
			return nil
		}
	}
	return fmt.Errorf("no question %q is waiting", opts.ID)
}

// refuse cancels the question c's ssh is waiting on, if any.
func (s *Service) refuse(c *conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.question != nil {
		deliver(c.question, reply{cancel: true})
	}
}

// deliver hands r over unless an answer already was.
func deliver(qu *question, r reply) {
	select {
	case qu.answer <- r:
	default:
	}
}
