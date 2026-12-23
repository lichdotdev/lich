package chat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
)

var (
	errNoRewind         = errors.New("this agent cannot take its chat back to an earlier message")
	errBackgroundRewind = errors.New("the agent has work running in the background; wait for it to end or stop it first")
)

// rewindDriver is a driver whose provider takes its conversation back to an
// earlier message.
type rewindDriver interface {
	// rewind takes the conversation back to before the person's message
	// turn, then puts back the files the agent edited since when files is
	// set. It reports how many lines it took out, and whether the
	// conversation reached turn: false, with an error, left it cut part way.
	rewind(ctx context.Context, turn int, files bool) (cut int, whole bool, err error)
	// rewindFiles is what rewind with files would put back.
	rewindFiles(ctx context.Context, turn int) (api.ChatRewindPreview, error)
}

// rewindKinds is the providers whose driver is a rewindDriver.
var rewindKinds = []string{providers.Claude}

// RewindKinds answers api.ChatRewindKinds.
func (s *Service) RewindKinds(context.Context, api.None) ([]string, error) {
	return slices.Clone(rewindKinds), nil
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
	msg := c.conv.lineFrom(opts.Turn)
	cut, whole, err := d.rewind(ctx, opts.Turn, opts.Files)
	if cut == 0 {
		return api.ChatRewound{}, err
	}
	conversation, serr := s.store.ProviderSession(c.id)
	if serr == nil {
		_, serr = s.restart(ctx, c, conversation)
	}
	if serr != nil {
		// Only a restart that worked says so itself, and the messages are out
		// either way.
		events.Send(s.hub.Emit, api.SessionViewEvent, api.SessionView{ID: c.id, View: api.ViewChat})
	}
	if !whole {
		return api.ChatRewound{}, errors.Join(err, serr)
	}
	// The conversation went back: the message goes back to the box whatever
	// failed after, which an error would not carry.
	got := msg
	if err != nil {
		got.Failed = err.Error()
	}
	if serr != nil {
		got.NotStarted = serr.Error()
	}
	return got, nil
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

// key is the provider's id of the message turn opened with, "" where lich did
// not read it.
func (c *conversation) key(turn int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keys[turn]
}

// lineFrom is the person's message turn as the provider took it back: a
// message of several text blocks opens a turn for each, all named by its key,
// and goes back whole, so a later one of them carries the ones before.
func (c *conversation) lineFrom(turn int) api.ChatRewound {
	c.mu.Lock()
	key, first := c.keys[turn], turn
	for key != "" && first > 1 && c.keys[first-1] == key {
		first--
	}
	c.mu.Unlock()
	var got api.ChatRewound
	var texts []string
	for t := first; t <= turn; t++ {
		msg, _ := c.get(userItem(t))
		texts = append(texts, msg.Text)
		got.Files = append(got.Files, msg.Files...)
	}
	got.Text = strings.Join(texts, "\n")
	return got
}
