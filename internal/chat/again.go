package chat

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

// again is the person's message of the turn in flight, or of the last one,
// kept for ChatSendAgain. It lives with the chat's process: a conversation
// read back from a transcript has its text alone, not what was attached.
type again struct {
	opts api.ChatPromptOptions
	turn int
	// item is the failure notice that offers it, "" until the turn has failed
	// with nothing done.
	item string
}

// keepAgain keeps opts, the message that opened the turn in flight.
func (c *chatSession) keepAgain(opts api.ChatPromptOptions) {
	turn, _ := c.conv.turnText()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.again = &again{opts: opts, turn: turn}
}

// offerAgain marks the failed turn's notice, where the message can go again.
func (c *chatSession) offerAgain() {
	c.mu.Lock()
	a := c.again
	c.mu.Unlock()
	if a == nil {
		return
	}
	item := c.conv.offerAgain(a.turn)
	c.mu.Lock()
	defer c.mu.Unlock()
	a.item = item
}

// forgetAgain drops the message kept, and takes its offer off the screen.
func (c *chatSession) forgetAgain() {
	c.mu.Lock()
	a := c.again
	c.again = nil
	c.mu.Unlock()
	c.withdrawOffer(a)
}

// takeAgain is the message offered, once: false with none, or while a turn
// runs.
func (c *chatSession) takeAgain() (api.ChatPromptOptions, bool) {
	c.mu.Lock()
	a := c.again
	if a == nil || a.item == "" || c.running {
		c.mu.Unlock()
		return api.ChatPromptOptions{}, false
	}
	c.again = nil
	c.mu.Unlock()
	c.withdrawOffer(a)
	return a.opts, true
}

func (c *chatSession) withdrawOffer(a *again) {
	if a != nil && a.item != "" {
		c.conv.update(a.item, api.ItemNotice, true, func(it *api.ChatItem) { it.Again = false })
	}
}

// SendAgain answers api.ChatSendAgain.
func (s *Service) SendAgain(ctx context.Context, opts api.SessionIDOptions) (api.None, error) {
	c := s.running(opts.ID)
	if c == nil {
		return api.None{}, nil
	}
	message, ok := c.takeAgain()
	if !ok {
		return api.None{}, nil
	}
	return s.Prompt(ctx, message)
}
