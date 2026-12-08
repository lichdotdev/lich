package bots

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
)

// MCP tools a channel's wake names.
const (
	ToolChannelPost = "channel_post"
	ToolChannelRead = "channel_read"
)

const (
	// channelParallel is how many members of one channel work at once; the
	// next one named waits for one of them to finish. Two keeps a thread a
	// conversation rather than a pile of answers (OpenBot caps it the same).
	channelParallel = 2
	// maxChainDepth is how many wakes in a row one message from the person can
	// set off before the channel stops waking and leaves it to the person: a
	// review loop between two agents ends here instead of in the plan's quota.
	maxChainDepth = 8
	// readLimit is the most a read hands back at once.
	readLimit = 50
	// messageLimit bounds one channel message, the relay's own prompt cap.
	messageLimit     = promptLimit
	channelNameLimit = 40
)

// wake is a member woken by a channel message, its turn not over yet.
type wake struct {
	channelID string
	sessionID string
	text      string
	depth     int
	busy      bool
	posted    bool
}

func newID() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func (s *Service) channel(id string) (api.Channel, error) {
	chans, err := s.store.Channels()
	if err != nil {
		return api.Channel{}, err
	}
	for _, c := range chans {
		if c.ID == id {
			return c, nil
		}
	}
	return api.Channel{}, fmt.Errorf("no channel %q in an open project", id)
}

// memberChannel resolves the channel an agent names, by id or by name with or
// without its #, among the channels it is a member of.
func (s *Service) memberChannel(from, name string) (api.Channel, error) {
	chans, err := s.ownChannels(from)
	if err != nil {
		return api.Channel{}, err
	}
	name = strings.TrimPrefix(strings.TrimSpace(name), "#")
	for _, c := range chans {
		if c.ID == name || strings.EqualFold(c.Name, name) {
			return c, nil
		}
	}
	return api.Channel{}, fmt.Errorf("you are not a member of a channel %q: list_channels names yours", name)
}

func (s *Service) ownChannels(from string) ([]api.Channel, error) {
	if from == "" {
		return nil, errors.New("channels are used from inside a lich session (LICH_SESSION_ID names none)")
	}
	chans, err := s.store.Channels()
	if err != nil {
		return nil, err
	}
	var own []api.Channel
	for _, c := range chans {
		if slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == from }) {
			own = append(own, c)
		}
	}
	return own, nil
}

// post appends a message and wakes whom it names: the members it mentions, the
// member a task went to, or, for the person's message that names nobody, the
// channel's First. depth is how many wakes led to it.
func (s *Service) post(c api.Channel, m api.ChannelMessage, depth int) error {
	if strings.TrimSpace(m.Text) == "" || len(m.Text) > messageLimit {
		return fmt.Errorf("a channel message is 1 to %d bytes", messageLimit)
	}
	m.ChannelID, m.At = c.ID, s.now().Unix()
	id, err := s.store.AddMessage(m)
	if err != nil {
		return err
	}
	m.ID = id
	events.Send(s.window.Emit, api.ChannelMessageEvent, m)
	targets := wakeTargets(c, m)
	if len(targets) > 0 && depth >= maxChainDepth {
		s.stopChain(c)
		targets = nil
	}
	for _, target := range targets {
		s.wakeMember(c, target, s.wakeText(c, m, target), depth+1)
	}
	s.emitChannels()
	return nil
}

// wakeTargets is who a message wakes, never its own author.
func wakeTargets(c api.Channel, m api.ChannelMessage) []string {
	var out []string
	for _, member := range c.Members {
		named := member.Label != "" && strings.Contains(strings.ToLower(m.Text), "@"+strings.ToLower(member.Label))
		if m.Kind == api.MessageHandoff {
			named = member.SessionID == m.To
		}
		if named && member.SessionID != m.Author {
			out = append(out, member.SessionID)
		}
	}
	if len(out) == 0 && m.Author == "" && m.Kind == api.MessagePost && c.First != "" {
		out = append(out, c.First)
	}
	return out
}

func (s *Service) stopChain(c api.Channel) {
	m := api.ChannelMessage{ChannelID: c.ID, At: s.now().Unix(), Kind: api.MessagePaused}
	id, err := s.store.AddMessage(m)
	if err != nil {
		slog.Warn("bots: note a stopped chain", "err", err)
		return
	}
	m.ID = id
	events.Send(s.window.Emit, api.ChannelMessageEvent, m)
}

func (s *Service) wakeText(c api.Channel, m api.ChannelMessage, target string) string {
	text := prompt.For(s.relay.Lang())
	author := m.AuthorLabel
	if m.Kind == api.MessageHandoff {
		return relay.Notice(relay.TopicChannelTask, fmt.Sprintf(text.ChannelHandoff, author, c.Name, ToolChannelPost),
			relay.Element{Tag: "task", Text: m.Text})
	}
	unread := 1
	for _, member := range c.Members {
		if member.SessionID == target {
			unread = member.Unread + 1
		}
	}
	return relay.Notice(relay.TopicChannel, fmt.Sprintf(text.ChannelNotice, author, c.Name, unread, ToolChannelPost, ToolChannelRead),
		relay.Element{Tag: "message", Text: m.Text})
}

// wakeMember delivers a wake, or holds it while the channel has
// channelParallel members working or the member is already woken.
func (s *Service) wakeMember(c api.Channel, sessionID, text string, depth int) {
	w := wake{channelID: c.ID, sessionID: sessionID, text: text, depth: depth}
	s.mu.Lock()
	working := 0
	for _, other := range s.wakes {
		if other.channelID == c.ID {
			working++
		}
	}
	_, busy := s.wakes[sessionID]
	if busy || working >= channelParallel {
		s.queued[c.ID] = append(s.queued[c.ID], w)
		s.mu.Unlock()
		return
	}
	s.wakes[sessionID] = &w
	s.mu.Unlock()
	go s.deliverWake(w)
}

func (s *Service) deliverWake(w wake) {
	if err := s.relay.Deliver(w.sessionID, w.text); err != nil {
		slog.Warn("bots: channel wake not delivered", "session", w.sessionID, "err", err)
		s.mu.Lock()
		delete(s.wakes, w.sessionID)
		s.mu.Unlock()
		s.dequeue(w.channelID)
	}
}

// observeWake ends a woken member's turn: what it said goes to the channel
// when it posted nothing there, and the next held wake goes out.
func (s *Service) observeWake(sessionID, state string) {
	s.mu.Lock()
	w, ok := s.wakes[sessionID]
	if !ok {
		s.mu.Unlock()
		return
	}
	if state == stateBusy {
		w.busy = true
		s.mu.Unlock()
		return
	}
	if (state != stateDone || !w.busy) && state != stateInterrupted {
		s.mu.Unlock()
		return
	}
	delete(s.wakes, sessionID)
	s.mu.Unlock()
	if state == stateDone && !w.posted {
		s.postFinal(*w)
	}
	s.dequeue(w.channelID)
}

// postFinal posts a woken member's final message for it: the channel works
// for an agent that cannot reach lich's tools, as a relayed task does.
func (s *Service) postFinal(w wake) {
	final, ok := s.term.FinalMessage(w.sessionID)
	if !ok || strings.TrimSpace(final) == "" {
		return
	}
	c, err := s.channel(w.channelID)
	if err != nil {
		return
	}
	if len(final) > messageLimit {
		final = final[:messageLimit]
	}
	m := api.ChannelMessage{Author: w.sessionID, AuthorLabel: s.store.SessionLabel(w.sessionID), Kind: api.MessagePost, Text: final}
	if err := s.post(c, m, w.depth); err != nil {
		slog.Warn("bots: post a final message", "err", err)
	}
}

func (s *Service) dequeue(channelID string) {
	s.mu.Lock()
	held := s.queued[channelID]
	if len(held) == 0 {
		s.mu.Unlock()
		return
	}
	next := held[0]
	s.queued[channelID] = held[1:]
	s.mu.Unlock()
	c, err := s.channel(channelID)
	if err != nil {
		return
	}
	s.wakeMember(c, next.sessionID, next.text, next.depth)
}

// depthOf is the chain depth an agent posting now continues, 0 for one no
// channel woke.
func (s *Service) depthOf(from, channelID string, posted bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.wakes[from]
	if !ok || w.channelID != channelID {
		return 0
	}
	if posted {
		w.posted = true
	}
	return w.depth
}

func (s *Service) emitChannels() {
	chans, err := s.store.Channels()
	if err != nil {
		slog.Warn("bots: read channels", "err", err)
		return
	}
	events.Send(s.window.Emit, api.ChannelsEvent, chans)
}

func (s *Service) validChannel(o api.SaveChannelOptions) error {
	name := strings.TrimPrefix(strings.TrimSpace(o.Name), "#")
	if name == "" || len([]rune(name)) > channelNameLimit || strings.ContainsAny(name, " \t\r\n") {
		return fmt.Errorf("a channel name is one word of at most %d characters", channelNameLimit)
	}
	if o.First != "" && !slices.Contains(o.Members, o.First) {
		return errors.New("the first to answer has to be a member of the channel")
	}
	for _, id := range o.Members {
		project, ok := s.store.SessionProject(id)
		if !ok || project != o.ProjectID {
			return fmt.Errorf("session %q is not in this project", id)
		}
	}
	return nil
}
