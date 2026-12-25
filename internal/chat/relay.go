package chat

import (
	"context"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/terminal"
)

// claimPoll is how often a start waits on a switch or another start of the
// same session to let go of it.
const claimPoll = 50 * time.Millisecond

// claimWhenFree is claim, waiting out a switch or start already holding id
// rather than failing: the window opening a session's chat and the spawn that
// just created it both start it at once.
func (s *Service) claimWhenFree(ctx context.Context, id string) (func(), error) {
	for {
		release, err := s.claim(id)
		if err == nil {
			return release, nil
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(claimPoll):
		}
	}
}

// Drawn is whether session id is drawn as a chat (spawn.Chat).
func (s *Service) Drawn(id string) bool { return s.store.SessionView(id) == api.ViewChat }

// Open starts session id's chat on its conversation, unless it runs already,
// and returns once the conversation is open.
func (s *Service) Open(ctx context.Context, id string) error {
	_, err := s.ensure(ctx, id)
	return err
}

// Opened is whether session id's chat runs and has opened its conversation
// (terminal.ChatSink).
func (s *Service) Opened(id string) bool {
	c := s.running(id)
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.opened
}

// Take sends text as session id's next message: now when no turn runs, after
// the turns before it otherwise (terminal.ChatSink). A chat not running is
// started first: a merge notice or a window handoff has no poll that would
// wake it. A switch (claim) is waited out and held meanwhile: the message
// would land in a conversation cut part way, or a process on its way out. Its
// receipt is acked when the turn carrying it starts.
func (s *Service) Take(id, text string, files []api.DropAttachment) (relay.HandedPrompt, error) {
	m, err := compose(text, files)
	if err != nil {
		return relay.HandedPrompt{}, err
	}
	c, release, err := s.takeHold(id)
	if err != nil {
		return relay.HandedPrompt{}, err
	}
	defer release()
	c.conv.userMessage(text, filePaths(files))
	began, err := c.take(m)
	if err != nil {
		return relay.HandedPrompt{}, err
	}
	return relay.HandedPrompt{
		Began: began,
		Await: func(ctx context.Context) relay.PromptReceipt {
			select {
			case <-began:
				return relay.PromptReceipt{State: relay.PromptAcked}
			case <-c.exited:
				return relay.PromptReceipt{State: relay.PromptEnded}
			case <-ctx.Done():
				return relay.PromptReceipt{State: relay.PromptDelivered}
			}
		},
	}, nil
}

// SteerRunning sends text into the turn session id's chat is running, as Steer
// does, and reports whether one was (terminal.ChatSink).
func (s *Service) SteerRunning(id, text string) (bool, error) {
	c := s.running(id)
	if c == nil || !c.turnRunning() {
		return false, nil
	}
	_, err := s.Steer(context.Background(), api.ChatPromptOptions{ID: id, Text: text})
	return true, err
}

// takeHold is session id's running chat, started when it does not run, with
// no switch under way until release: a switch started meanwhile may have
// replaced it, or stopped it.
func (s *Service) takeHold(id string) (*chatSession, func(), error) {
	for {
		c, err := s.ensure(context.Background(), id)
		if err != nil {
			return nil, nil, err
		}
		release, err := s.claimWhenFree(context.Background(), id)
		if err != nil {
			return nil, nil, err
		}
		if s.running(id) == c {
			return c, release, nil
		}
		release()
	}
}

// LastAnswer is the final message of session id's last turn to end, "" when
// that turn wrote none or no chat runs there (terminal.ChatSink).
func (s *Service) LastAnswer(id string) string {
	c := s.running(id)
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.said
}

// TurnEdits are the calls of session id's last turn to end that changed a
// file, and the checkout they ran in (terminal.ChatSink).
func (s *Service) TurnEdits(id string) (string, []api.ChatToolCall) {
	c := s.running(id)
	if c == nil {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cwd, c.edits
}

// TurnWasStopped is whether the person stopped session id's last turn
// (terminal.ChatSink).
func (s *Service) TurnWasStopped(id string) bool {
	c := s.running(id)
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stopping
}

// TurnFault is how session id's last turn failed (terminal.ChatSink).
func (s *Service) TurnFault(id string) terminal.TurnFault {
	c := s.running(id)
	if c == nil {
		return terminal.TurnFault{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fault
}

// take sends m in a turn of its own, after the turn running if one is, and
// answers a channel that closes once the turn carrying it has started. A
// question the agent waits on is left for the person: the relay's message is
// never written into the running turn (docs/hooks/notification.md, Delivery).
func (c *chatSession) take(m message) (<-chan struct{}, error) {
	started := make(chan struct{})
	close(started)
	for {
		if err := c.beginTurn(); err == nil {
			return started, c.send(m)
		}
		began := make(chan struct{})
		if c.hold(pending{msg: m, began: began}) {
			return began, nil
		}
	}
}
