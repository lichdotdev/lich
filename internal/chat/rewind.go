package chat

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/lichdotdev/lich/api"
)

var (
	errNoRewind         = errors.New("this agent cannot take its chat back to an earlier message")
	errBackgroundRewind = errors.New("the agent has work running in the background; wait for it to end or stop it first")
)

// rewindDriver is a driver whose provider takes its conversation back to an
// earlier message.
type rewindDriver interface {
	// rewind takes the conversation back to before the person's message
	// turn, first putting back the files the agent edited since when files
	// is set. It reports how many of the messages from turn on it took out:
	// fewer than all, with an error, left the conversation cut part way.
	rewind(ctx context.Context, turn int, files bool) (int, error)
	// rewindFiles is what rewind with files would put back.
	rewindFiles(ctx context.Context, turn int) (api.ChatRewindPreview, error)
}

// Rewind answers api.ChatRewind. Once the provider went back, the chat is
// started again on the conversation, which the window then reads anew: what
// it shows is what the provider resumes, a cut part way included.
func (s *Service) Rewind(ctx context.Context, opts api.ChatRewindOptions) (api.ChatRewound, error) {
	c, d, err := s.rewinder(ctx, opts)
	if err != nil {
		return api.ChatRewound{}, err
	}
	release, err := s.claim(c.id)
	if err != nil {
		return api.ChatRewound{}, err
	}
	defer release()
	if s.running(c.id) != c {
		return api.ChatRewound{}, errors.New("the chat restarted meanwhile; ask again")
	}
	if err := s.rewindable(c); err != nil {
		return api.ChatRewound{}, err
	}
	msg, _ := c.conv.get(userItem(opts.Turn))
	cut, err := d.rewind(ctx, opts.Turn, opts.Files)
	if cut == 0 {
		return api.ChatRewound{}, err
	}
	conversation, serr := s.store.ProviderSession(c.id)
	if serr == nil {
		_, serr = s.restart(ctx, c, conversation)
	}
	if err := errors.Join(err, serr); err != nil {
		return api.ChatRewound{}, err
	}
	return api.ChatRewound{Text: msg.Text, Files: msg.Files}, nil
}

// RewindFiles answers api.ChatRewindFiles.
func (s *Service) RewindFiles(ctx context.Context, opts api.ChatRewindOptions) (api.ChatRewindPreview, error) {
	c, d, err := s.rewinder(ctx, opts)
	if err != nil {
		return api.ChatRewindPreview{}, err
	}
	if err := s.rewindable(c); err != nil {
		return api.ChatRewindPreview{}, err
	}
	return d.rewindFiles(ctx, opts.Turn)
}

// rewinder is session opts.ID's running chat and its driver, refused where
// the provider cannot go back or the chat has no message opts.Turn.
func (s *Service) rewinder(ctx context.Context, opts api.ChatRewindOptions) (*chatSession, rewindDriver, error) {
	c, err := s.ensure(ctx, opts.ID)
	if err != nil {
		return nil, nil, err
	}
	d, ok := c.drv.(rewindDriver)
	if !ok {
		return nil, nil, errNoRewind
	}
	if _, ok := c.conv.get(userItem(opts.Turn)); !ok {
		return nil, nil, fmt.Errorf("this chat has no message %d", opts.Turn)
	}
	return c, d, nil
}

// rewindable refuses a rewind while c's agent works: Claude Code refuses one
// itself during a turn, and only ACP's draft promises to stop the background
// work of the messages it takes out.
func (s *Service) rewindable(c *chatSession) error {
	if c.turnRunning() || s.term.TurnOpen(c.id) {
		return errBusy
	}
	if c.backgroundWork() {
		return errBackgroundRewind
	}
	return nil
}

func userItem(turn int) string { return "user-" + strconv.Itoa(turn) }

// turns is how many messages the person has sent.
func (c *conversation) turns() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.turn
}

// setKey records key as the provider's id of the message turn opened with.
func (c *conversation) setKey(turn int, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keys == nil {
		c.keys = map[int]string{}
	}
	c.keys[turn] = key
}

// keysFrom is the provider's ids of the messages from turn on, oldest first;
// false when one of them is not known.
func (c *conversation) keysFrom(turn int) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var keys []string
	for t := turn; t <= c.turn; t++ {
		k := c.keys[t]
		if k == "" {
			return nil, false
		}
		keys = append(keys, k)
	}
	return keys, len(keys) > 0
}
