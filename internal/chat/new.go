package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// New answers api.ChatNew: the chat's process is started again with nothing
// to resume, which every provider opens as an empty conversation, on the
// model, effort and mode it ran. The conversation it leaves stays the
// provider's, for the palette's History to reopen; the session forgets it
// before the new process starts, so a restart before the first message cannot
// bring it back.
func (s *Service) New(ctx context.Context, opts api.SessionIDOptions) (api.None, error) {
	return s.reopen(ctx, opts.ID, "")
}

// Resume answers api.ChatResume: New, with the process started again on the
// conversation named instead of on none. The id is typed by the person and
// lands in a path and an argv, so it is refused before either sees it.
func (s *Service) Resume(ctx context.Context, opts api.ChatResumeOptions) (api.None, error) {
	if opts.Conversation == "" || opts.Conversation == ".." || strings.HasPrefix(opts.Conversation, "-") || strings.ContainsAny(opts.Conversation, `/\`) {
		return api.None{}, fmt.Errorf("%q is not a conversation id", opts.Conversation)
	}
	return s.reopen(ctx, opts.ID, opts.Conversation)
}

// reopen starts session id's chat again on conversation, "" for an empty one.
func (s *Service) reopen(ctx context.Context, id, conversation string) (api.None, error) {
	c, err := s.ensure(ctx, id)
	if err != nil {
		return api.None{}, err
	}
	if conversation != "" && !s.term.Resumable(c.kind, conversation, c.cwd) {
		return api.None{}, fmt.Errorf("%s has no conversation %q to resume", c.kind, conversation)
	}
	release, err := s.claim(c.id)
	if err != nil {
		return api.None{}, err
	}
	defer release()
	if s.running(c.id) != c {
		return api.None{}, errors.New("the chat restarted meanwhile; ask again")
	}
	if c.turnRunning() || s.term.TurnOpen(c.id) {
		return api.None{}, errBusy
	}
	_, err = s.restart(ctx, c, conversation)
	return api.None{}, err
}

// restart stops chat c and starts it again on conversation, on the settings
// it ran, and returns the chat that replaced it. The caller holds the claim.
func (s *Service) restart(ctx context.Context, c *chatSession, conversation string) (*chatSession, error) {
	carry := c.currents()
	c.stop()
	if err := s.term.BindConversation(c.id, conversation); err != nil {
		return nil, err
	}
	next, err := s.start(ctx, c.id, c.projectID, c.kind, c.cwd, carry)
	if err != nil {
		return nil, err
	}
	// The window reads the conversation again.
	events.Send(s.hub.Emit, api.SessionViewEvent, api.SessionView{ID: c.id, View: api.ViewChat})
	return next, nil
}
