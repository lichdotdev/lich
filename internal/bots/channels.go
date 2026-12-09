package bots

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
	// maxHandoffs is how many tasks one request from the person can be handed
	// on before the channel stops waking and leaves it to the person: a review
	// loop between two agents ends here instead of in the plan's quota
	// (OpenBot's channel_assign cap, 8 per root request).
	maxHandoffs = 8
	// readLimit is the most a read hands back at once.
	readLimit = 50
	// wakeBudget is how much of a member's unread thread, newest first, a wake
	// carries; channel_read reads the rest. OpenBot gives a turn's transcript
	// a quarter of its budget; this is a fixed share of the relay's prompt cap.
	wakeBudget = 6000
	// messageLimit bounds one channel message, the relay's own prompt cap.
	messageLimit     = promptLimit
	channelNameLimit = 40
)

// wake is a member woken by a channel message, its turn in its seat not over
// yet. root is the person's message the request started from.
type wake struct {
	channelID string
	member    string
	seat      string
	msg       api.ChannelMessage
	root      int64
	busy      bool
	posted    bool
	started   time.Time
}

func wakeKey(channelID, member string) string { return channelID + "/" + member }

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
// without its #, among the channels it speaks in.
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

// ownChannels are the channels from speaks in: its member's, or only its own
// channel for a seat.
func (s *Service) ownChannels(from string) ([]api.Channel, error) {
	member, only, err := s.speaker(from)
	if err != nil {
		return nil, err
	}
	chans, err := s.store.Channels()
	if err != nil {
		return nil, err
	}
	var own []api.Channel
	for _, c := range chans {
		in := slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == member })
		if in && (only == "" || c.ID == only) {
			own = append(own, c)
		}
	}
	return own, nil
}

// post appends a message and wakes whom it names: the members the person's
// message mentions, or First when it names nobody, and the member a task went
// to. An agent's post wakes nobody. root is the person's request it answers,
// 0 for none. It answers with the message's id.
func (s *Service) post(c api.Channel, m api.ChannelMessage, root int64) (int64, error) {
	if m.Kind != api.MessageWorked && (strings.TrimSpace(m.Text) == "" && len(m.Files) == 0 || len(m.Text) > messageLimit) {
		return 0, fmt.Errorf("a channel message is 1 to %d bytes", messageLimit)
	}
	m.ChannelID, m.At = c.ID, s.now().Unix()
	id, err := s.store.AddMessage(m)
	if err != nil {
		return 0, err
	}
	m.ID = id
	events.Send(s.window.Emit, api.ChannelMessageEvent, m)
	if root == 0 {
		root = id
	}
	targets := wakeTargets(c, m)
	if len(targets) > 0 && m.Kind == api.MessageHandoff && !s.countHandoff(root) {
		s.stopChain(c)
		targets = nil
	}
	for _, target := range targets {
		s.wakeMember(c, target, m, root)
	}
	s.emitChannels()
	return id, nil
}

// speak posts m for its member from session from, and answers with what the
// member had not read before it: a bot sees the messages it raced with. They
// are marked read up to m when they are all it had unread.
func (s *Service) speak(c api.Channel, m api.ChannelMessage, from string) ([]api.ChannelMessage, error) {
	id, err := s.post(c, m, s.rootOf(from, c.ID, true))
	if err != nil {
		return nil, err
	}
	unread, err := s.store.Unread(c.ID, m.Author, readLimit)
	if err != nil {
		return nil, err
	}
	if len(unread) < readLimit {
		if err := s.store.MarkRead(c.ID, m.Author, id); err != nil {
			return nil, err
		}
		s.emitChannels()
	}
	before := slices.DeleteFunc(unread, func(u api.ChannelMessage) bool { return u.ID >= id })
	return s.withSeatFiles(from, before), nil
}

// countHandoff counts a task handed on for root, false past maxHandoffs.
func (s *Service) countHandoff(root int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handoffs[root]++
	return s.handoffs[root] <= maxHandoffs
}

// wakeTargets is who a message wakes, never its own author.
func wakeTargets(c api.Channel, m api.ChannelMessage) []string {
	var out []string
	switch {
	case m.Kind == api.MessageHandoff:
		if m.To != m.Author {
			out = append(out, m.To)
		}
	case m.Kind == api.MessagePost && m.Author == "":
		for _, member := range c.Members {
			if member.Label != "" && strings.Contains(strings.ToLower(m.Text), "@"+strings.ToLower(member.Label)) {
				out = append(out, member.SessionID)
			}
		}
		if len(out) == 0 && c.First != "" {
			out = append(out, c.First)
		}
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

// channelFiles are the paths of a message's attachments, each a copy the
// channel keeps: the person's window stores them there (api.ChannelPostOptions).
func (s *Service) channelFiles(channelID string, files []api.DropAttachment) ([]string, error) {
	if len(files) > 0 && s.drops == nil {
		return nil, errors.New("this lich keeps no channel attachments")
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if !s.drops.ChannelFile(channelID, f.Path) {
			return nil, fmt.Errorf("%s is not a file attached to this channel", f.Path)
		}
		paths = append(paths, f.Path)
	}
	return paths, nil
}

// seatFiles are the attachments of msgs, each copied where seat reads it: a
// confined seat sees no other session's copies. A file that cannot be copied
// is left out, so the words still reach the seat.
func (s *Service) seatFiles(seat string, msgs []api.ChannelMessage) []api.DropAttachment {
	if s.drops == nil {
		return nil
	}
	var out []api.DropAttachment
	for _, m := range msgs {
		for _, path := range m.Files {
			a, err := s.drops.CopyTo(seat, path)
			if err != nil {
				slog.Warn("bots: copy a channel file for a seat", "seat", seat, "err", err)
				continue
			}
			out = append(out, a)
		}
	}
	return out
}

// wakeText is what wakes a member in its seat: the notice, the newest of its
// unread thread under wakeBudget, and where its files are; kept is the
// messages it carries, and whole whether they are all it had unread. Nothing
// is marked read here: the wake may not go.
func (s *Service) wakeText(c api.Channel, w *wake) (text string, kept []api.ChannelMessage, whole bool) {
	words := prompt.For(s.relay.Lang())
	unread, err := s.store.Unread(c.ID, w.member, readLimit)
	if err != nil {
		slog.Warn("bots: read a member's unread", "err", err)
	}
	if !slices.ContainsFunc(unread, func(m api.ChannelMessage) bool { return m.ID == w.msg.ID }) {
		unread = append(unread, w.msg)
	}
	author := w.msg.AuthorLabel
	if w.msg.Author == "" {
		author = words.ChannelPerson
	}
	summary := fmt.Sprintf(words.ChannelNotice, author, c.Name, ToolChannelPost)
	topic := relay.TopicChannel
	if w.msg.Kind == api.MessageHandoff {
		summary, topic = fmt.Sprintf(words.ChannelHandoff, author, c.Name, ToolChannelPost), relay.TopicChannelTask
	}
	dir := s.notesDir(w.member)
	summary += " " + fmt.Sprintf(words.ChannelSeat, c.Name, filepath.Join(dir, instructionsFile),
		filepath.Join(dir, memoryFile), s.channelFile(w.member, c.Name)) + " " + skillsNote(s.homeOf(w.member), s.relay.Lang())
	body, older, kept, whole := s.unreadBody(w.member, unread)
	return relay.Notice(topic, summary+older, body...), kept, whole
}

// unreadBody is the newest of member's unread under wakeBudget as it reads
// them, kept; what it says of the older ones it left out ("" for none); and
// whether it holds all member had unread.
func (s *Service) unreadBody(member string, unread []api.ChannelMessage) (body []relay.Element, older string, kept []api.ChannelMessage, whole bool) {
	kept = newestUnder(unread, wakeBudget)
	if n := len(unread) - len(kept); n > 0 {
		older = " " + fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelOlder, n, ToolChannelRead)
	}
	body = make([]relay.Element, 0, len(kept))
	for _, m := range kept {
		body = append(body, s.messageElement(m, member))
	}
	return body, older, kept, older == "" && len(unread) < readLimit
}

// SeatThread is what sessionID, a member's seat, has not read of its channel,
// for the relay to add to anything else it hands the seat (a merge, a
// worker's result, a task): a bot woken by one then knows what the channel
// already said. commit marks it read once delivered. "" for a session that is
// no seat or has read it all.
func (s *Service) SeatThread(sessionID string) (text string, commit func()) {
	commit = func() {}
	channelID, member, ok, err := s.store.SeatOf(sessionID)
	if err != nil || !ok {
		return "", commit
	}
	c, err := s.channel(channelID)
	if err != nil {
		return "", commit
	}
	unread, err := s.store.Unread(channelID, member, readLimit)
	if err != nil || len(unread) == 0 {
		return "", commit
	}
	body, older, kept, whole := s.unreadBody(member, unread)
	summary := fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelMissed, c.Name, ToolChannelPost) + older
	if whole {
		commit = func() {
			if err := s.store.MarkRead(channelID, member, kept[len(kept)-1].ID); err != nil {
				slog.Warn("bots: mark a seat thread read", "err", err)
			}
			s.emitChannels()
		}
	}
	return relay.Notice(relay.TopicChannel, summary, body...), commit
}

// newestUnder is the newest of msgs whose text fits in budget, oldest first;
// the newest one always goes.
func newestUnder(msgs []api.ChannelMessage, budget int) []api.ChannelMessage {
	start, used := len(msgs), 0
	for start > 0 {
		used += len(msgs[start-1].Text)
		if used > budget && start < len(msgs) {
			break
		}
		start--
	}
	return msgs[start:]
}

// messageElement is m as member reads it: a task handed to someone, or by
// member itself, is a message to whom it went, never a task for member.
func (s *Service) messageElement(m api.ChannelMessage, member string) relay.Element {
	author := m.AuthorLabel
	if m.Author == "" {
		author = prompt.For(s.relay.Lang()).ChannelPerson
	}
	switch {
	case m.Kind != api.MessageHandoff:
		return relay.Element{Tag: "message", Text: author + ": " + m.Text}
	case m.To != member:
		return relay.Element{Tag: "message", Text: author + " → " + s.store.SessionLabel(m.To) + ": " + m.Text}
	}
	return relay.Element{Tag: "task", Text: author + ": " + m.Text}
}

// wakeMember delivers a wake, or holds it while the channel has
// channelParallel members working or the member is already woken there.
func (s *Service) wakeMember(c api.Channel, member string, m api.ChannelMessage, root int64) {
	w := &wake{channelID: c.ID, member: member, msg: m, root: root}
	s.mu.Lock()
	working := 0
	for _, other := range s.wakes {
		if other.channelID == c.ID {
			working++
		}
	}
	_, busy := s.wakes[wakeKey(c.ID, member)]
	if busy || working >= channelParallel {
		s.queued[c.ID] = append(s.queued[c.ID], *w)
		s.mu.Unlock()
		return
	}
	s.wakes[wakeKey(c.ID, member)] = w
	s.mu.Unlock()
	go s.deliverWake(c, w)
}

// sendWake hands seat its wake with the files it carries, or the words alone
// when the files are refused (a file gone between the copy and the send), and
// marks read what it carried. A wake that dropped older messages marks
// nothing: channel_read takes them from the oldest, as the wake says.
func (s *Service) sendWake(c api.Channel, w *wake, seat string) error {
	text, kept, whole := s.wakeText(c, w)
	files := s.seatFiles(seat, kept)
	err := s.relay.Deliver(seat, text, files)
	if err != nil && len(files) > 0 {
		slog.Warn("bots: channel wake refused its files, sending the words", "channel", c.Name, "err", err)
		err = s.relay.Deliver(seat, text, nil)
	}
	if err != nil || !whole {
		return err
	}
	if err := s.store.MarkRead(c.ID, w.member, kept[len(kept)-1].ID); err != nil {
		slog.Warn("bots: mark a wake read", "err", err)
	}
	return nil
}

func (s *Service) deliverWake(c api.Channel, w *wake) {
	seat, err := s.seatFor(c, w.member)
	if err == nil {
		s.mu.Lock()
		w.seat = seat
		delete(s.idle, seat)
		s.mu.Unlock()
		err = s.sendWake(c, w, seat)
	}
	if err != nil {
		slog.Warn("bots: channel wake not delivered", "channel", c.Name, "member", w.member, "err", err)
		s.mu.Lock()
		delete(s.wakes, wakeKey(w.channelID, w.member))
		s.mu.Unlock()
		s.dequeue(w.channelID)
	}
}

// woken is the wake running in seat, nil for none. Callers hold s.mu.
func (s *Service) woken(seat string) *wake {
	for _, w := range s.wakes {
		if w.seat == seat {
			return w
		}
	}
	return nil
}

// observeWake ends a woken member's turn in its seat: how long it worked goes
// to the channel, and what it said when it posted nothing there, then the
// next held wake goes out.
func (s *Service) observeWake(seat, state string) {
	s.mu.Lock()
	w := s.woken(seat)
	if w == nil {
		s.mu.Unlock()
		return
	}
	if state == stateBusy {
		if !w.busy {
			w.busy, w.started = true, s.now()
		}
		s.mu.Unlock()
		return
	}
	if (state != stateDone || !w.busy) && state != stateInterrupted {
		s.mu.Unlock()
		return
	}
	delete(s.wakes, wakeKey(w.channelID, w.member))
	s.idle[seat] = s.now()
	s.mu.Unlock()
	if w.busy {
		s.postWorked(*w)
	}
	if state == stateDone && !w.posted {
		s.postFinal(*w)
	}
	s.dequeue(w.channelID)
}

func (s *Service) postWorked(w wake) {
	c, err := s.channel(w.channelID)
	if err != nil {
		return
	}
	m := api.ChannelMessage{Author: w.member, AuthorLabel: s.store.SessionLabel(w.member), Kind: api.MessageWorked,
		Seconds: int64(s.now().Sub(w.started).Seconds())}
	if _, err := s.post(c, m, w.root); err != nil {
		slog.Warn("bots: note a member's work", "err", err)
	}
}

// postFinal posts a woken member's final message for it: the channel works
// for an agent that cannot reach lich's tools, as a relayed task does.
func (s *Service) postFinal(w wake) {
	final, ok := s.term.FinalMessage(w.seat)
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
	m := api.ChannelMessage{Author: w.member, AuthorLabel: s.store.SessionLabel(w.member), Kind: api.MessagePost, Text: final}
	if _, err := s.post(c, m, w.root); err != nil {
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
	s.wakeMember(c, next.member, next.msg, next.root)
}

// rootOf is the request an agent posting now from seat continues, 0 for one
// no channel woke; posted marks that the woken member answered.
func (s *Service) rootOf(seat, channelID string, posted bool) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.woken(seat)
	if w == nil || w.channelID != channelID {
		return 0
	}
	if posted {
		w.posted = true
	}
	return w.root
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
