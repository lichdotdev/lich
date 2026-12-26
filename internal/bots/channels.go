package bots

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/store"
)

// MCP tools a channel's wake names.
const (
	ToolChannelPost    = "channel_post"
	ToolChannelReply   = "channel_reply"
	ToolChannelRead    = "channel_read"
	ToolChannelHandoff = "channel_handoff"
)

const (
	// channelParallel is how many members of one channel work at once; the
	// next one named waits for one of them to finish. Two keeps a thread a
	// conversation rather than a pile of answers (OpenBot caps it the same).
	channelParallel = 2
	// maxAgentPosts is how many messages agents can post for one request of
	// the person before the channel stops waking and leaves it to the person:
	// two agents answering each other end here instead of in the plan's quota
	// (OpenBot's channel_assign cap, 8 per root request).
	maxAgentPosts = 8
	// readLimit is the most a read hands back at once.
	readLimit = 50
	// wakeBudget is how much of a member's unread thread, newest first, a wake
	// carries; channel_read reads the rest. OpenBot gives a turn's transcript
	// a quarter of its budget; this is a fixed share of the relay's prompt cap.
	wakeBudget = 6000
	// seatHistory is how many messages before its unread ones a seat's new
	// conversation is handed, already read, so a seat started over keeps the
	// thread (OpenClaw's historyLimit). Under wakeBudget too.
	seatHistory = 20
	// messageLimit bounds one channel message, the relay's own prompt cap.
	messageLimit     = promptLimit
	channelNameLimit = api.ChannelNameLimit
	// wakeStartLimit is how long a wake waits for its turn to be seen
	// starting before its slot is freed: an agent that reports no status
	// (Crush before 0.99.0) or a start the hooks lost would otherwise hold
	// the member's one wake per channel forever.
	wakeStartLimit = 10 * time.Minute
	// wakeDebounce is how long a wake a new message starts waits before it
	// reads the thread, so messages landing together (a person's follow-up, a
	// burst of agents' posts) wake each member once with all of them, as
	// OpenClaw debounces a sender's messages into one turn. Measured on
	// 2026-12-10's channels: of 380 wakes, 7.6% came within 5s of the same
	// member's previous one (4.5% within 3s), and 5s is small beside the
	// turn the person then waits on.
	wakeDebounce = 5 * time.Second
)

// wake is a member woken by a channel message, its turn in its seat not over
// yet. root is the person's message the request started from; addressed
// whether a message it carries names the member; woken when it took its slot.
type wake struct {
	channelID string
	member    string
	seat      string
	msg       api.ChannelMessage
	root      int64
	addressed bool
	// fresh is a wake a new message started, which waits wakeDebounce; a
	// held one already waited its turn.
	fresh bool
	// sent is whether its text reached the seat.
	sent bool
	// chase is a wake for a wait its member declared and nobody answered
	// (chaseWaits); waitingOn is whom it waits on, "" the person, and waitedLeft
	// the name it had when it left the channel, "" for one still there.
	chase      bool
	waitingOn  string
	waitedLeft string
	busy       bool
	posted     bool
	woken      time.Time
	started    time.Time
	held       heldTime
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
	name = api.ChannelName(name)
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

// post appends a message and wakes the members wakeTargets names: the ones
// the person names and an agent's at once, the person's others in a round, one
// at a time. Agents' messages stop
// waking anyone past maxAgentPosts for one request. root is the person's
// request it answers, 0 for none. It answers with the message's id.
func (s *Service) post(c api.Channel, m api.ChannelMessage, root int64) (int64, error) {
	if m.Kind != api.MessageWorked {
		if err := checkText(m.Text, len(m.Files)); err != nil {
			return 0, err
		}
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
	targets, addressed := wakeTargets(c, m)
	if addressed != nil {
		targets = s.wakeWaiters(c, m.Author, targets, addressed)
	}
	if len(targets) > 0 && m.Author != "" {
		if n := s.countAgentPost(root); n > maxAgentPosts {
			if n == maxAgentPosts+1 {
				s.stopChain(c)
			}
			targets = nil
		}
	}
	if m.Author == "" {
		named := inChannelOrder(c, slices.Collect(maps.Keys(mentioned(c, m.Text))))
		s.wakeNamed(c.ID, m, named)
		s.triageRound(round{channel: c, msg: m, left: without(targets, named), addressed: addressed, ahead: named})
	} else {
		for _, target := range targets {
			s.wakeMember(&wake{channelID: c.ID, member: target, msg: m, root: root, addressed: addressed[target], fresh: true})
		}
	}
	s.emitChannels()
	return id, nil
}

// speak posts m for its member from session from, and answers with the
// newest of what the member had not read before it and no earlier post of
// its returned: a bot sees the messages it raced with, once. The thread is
// marked read up to m unless a held wake addresses the member. id is m's.
func (s *Service) speak(c api.Channel, m api.ChannelMessage, from string) (posted api.ChannelPosted, id int64, err error) {
	id, err = s.post(c, m, s.rootOf(from, c.ID, true))
	if err != nil {
		return api.ChannelPosted{}, 0, err
	}
	// Posted: an error from here on would have the agent post it again.
	unread, older, err := s.unread(c.ID, m.Author)
	if err != nil {
		slog.Warn("bots: read what a poster missed", "err", err)
		return api.ChannelPosted{}, id, nil
	}
	// A held wake that addresses the member hands its task over after this
	// turn; marking it read here would leave that wake nothing to carry.
	if !s.heldAddressed(c.ID, m.Author) {
		if err := s.store.MarkRead(c.ID, m.Author, id); err != nil {
			slog.Warn("bots: mark a poster's thread read", "err", err)
			return api.ChannelPosted{}, id, nil
		}
		s.emitChannels()
	}
	s.mu.Lock()
	key := wakeKey(c.ID, m.Author)
	since := s.returned[key]
	s.returned[key] = id
	s.mu.Unlock()
	before := slices.DeleteFunc(unread, func(u api.ChannelMessage) bool { return u.ID <= since || u.ID >= id })
	return api.ChannelPosted{Missed: s.asRead(from, before), Older: older}, id, nil
}

// unread is the newest readLimit of what member has not read in channelID,
// oldest first, and how many older unread ones it leaves out.
func (s *Service) unread(channelID, member string) ([]api.ChannelMessage, int, error) {
	msgs, err := s.store.Unread(channelID, member, readLimit)
	msgs = s.inWords(msgs)
	if err != nil || len(msgs) < readLimit {
		return msgs, 0, err
	}
	n, err := s.store.CountUnread(channelID, member)
	return msgs, max(0, n-len(msgs)), err
}

// countAgentPost counts an agent's message for root and answers how many
// there are now.
func (s *Service) countAgentPost(root int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agentPosts[root]++
	return s.agentPosts[root]
}

// wakeTargets is the members a message wakes, never its own author, and the
// ones it addresses: the member a task went to, the ones it names with @, and
// First for a message of the person's that names nobody. The person's message
// wakes every member; a bot's wakes only the ones it
// addresses, and the rest read it with their next wake.
func wakeTargets(c api.Channel, m api.ChannelMessage) (all []string, addressed map[string]bool) {
	if m.Kind != api.MessagePost && m.Kind != api.MessageHandoff {
		return nil, nil
	}
	addressed = mentioned(c, m.Text)
	if m.Kind == api.MessageHandoff && m.To != "" {
		addressed[m.To] = true
	}
	// Answering a member addresses it as naming it does; the person is no member.
	if m.ReplyTo != nil && m.ReplyTo.Author != "" {
		addressed[m.ReplyTo.Author] = true
	}
	delete(addressed, m.Author)
	if m.Author == "" && len(addressed) == 0 && c.First != "" {
		addressed[c.First] = true
	}
	for _, member := range c.Members {
		if member.SessionID != m.Author && (m.Author == "" || addressed[member.SessionID]) {
			all = append(all, member.SessionID)
		}
	}
	return all, addressed
}

// mentioned is the members text names with @label. A label may hold spaces,
// so each @ takes the longest label it starts, ending where a word does:
// "@Bots Engineer" names Bots Engineer, not a member labelled Bots.
func mentioned(c api.Channel, text string) map[string]bool {
	named := map[string]bool{}
	rest := strings.ToLower(text)
	for {
		_, after, ok := strings.Cut(rest, "@")
		if !ok {
			return named
		}
		nameLabelled(c, labelAt(c.Members, after), named)
		rest = after
	}
}

// nameLabelled adds to named the members of c labelled label, lowercased.
func nameLabelled(c api.Channel, label string, named map[string]bool) {
	for _, member := range c.Members {
		if label != "" && strings.ToLower(member.Label) == label {
			named[member.SessionID] = true
		}
	}
}

// labelAt is the longest member label, lowercased, that lowered text opens
// with as a whole word, or "" for none.
func labelAt(members []api.ChannelMember, text string) string {
	best := ""
	for _, member := range members {
		label := strings.ToLower(member.Label)
		if len(label) > len(best) && strings.HasPrefix(text, label) && !startsWord(text[len(label):]) {
			best = label
		}
	}
	return best
}

func startsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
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

// checkText refuses a message's text past messageLimit, or empty with no
// files to carry it.
func checkText(text string, files int) error {
	if strings.TrimSpace(text) == "" && files == 0 || len(text) > messageLimit {
		return fmt.Errorf("a channel message is 1 to %d bytes", messageLimit)
	}
	return nil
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

// wakeText is what wakes a member in its seat: the notice, the seat's brief
// on the first wake of its conversation, the newest of its unread thread under
// wakeBudget, and where its files are; kept is the messages it carries.
// Nothing is marked read here: the wake may not go. "" when the member has
// read all that was said meanwhile (a channel_post answers with what it missed),
// unless it is a chase, which has its own news.
func (s *Service) wakeText(c api.Channel, w *wake) (text string, kept []api.ChannelMessage) {
	words := prompt.For(s.relay.Lang())
	unread, cut, err := s.unread(c.ID, w.member)
	if err != nil {
		slog.Warn("bots: read a member's unread", "err", err)
	}
	if cut == 0 && nothingSaid(unread) && !w.chase {
		return "", nil
	}
	briefed := s.isBriefed(w.seat)
	notice, addressed := words.ChannelNotice, words.ChannelAddressed
	if briefed {
		notice, addressed = words.ChannelAgain, words.ChannelAgainAddressed
	}
	summary := fmt.Sprintf(notice, c.Name, ToolChannelPost, api.QuietMarker)
	topic := relay.TopicChannel
	if w.addressed {
		summary, topic = fmt.Sprintf(addressed, c.Name, ToolChannelPost), relay.TopicChannelTask
	}
	if w.chase {
		summary = s.chaseText(c, w)
	}
	if !briefed {
		summary += " " + s.seatBrief(c, w.member)
	}
	summary += s.notesOver(c, w.member)
	body, older, kept := s.unreadBody(unread, cut)
	if !briefed {
		body = append(s.earlier(c.ID, kept), body...)
	}
	return relay.Notice(topic, summary+older, body...), kept
}

// seatBrief is what a seat's conversation is told once: who it is, its
// files, who is in the channel, the conduct, its variables and its skills.
func (s *Service) seatBrief(c api.Channel, member string) string {
	lang, dir := s.relay.Lang(), s.notesDir(member)
	return fmt.Sprintf(prompt.For(lang).ChannelSeat, c.Name, filepath.Join(dir, instructionsFile),
		filepath.Join(dir, memoryFile), s.channelFile(member, c.Name), ToolChannelReply) + " " + s.membersNow(c) + " " + conductNote(lang) + " " + s.envNote(member, lang) + skillsNote(s.homeOf(member), lang)
}

// notesOver is overCeiling for member's memory and its notes on c.
func (s *Service) notesOver(c api.Channel, member string) string {
	return overCeiling(s.relay.Lang(), filepath.Join(s.notesDir(member), memoryFile), s.channelFile(member, c.Name))
}

func (s *Service) isBriefed(seat string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.briefed[seat]
}

func (s *Service) setBriefed(seat string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.briefed[seat] = true
}

// unreadBody is the newest of unread under wakeBudget as a member reads them,
// kept, and what it says of the older ones it left out, cut more than unread
// holds ("" for none).
func (s *Service) unreadBody(unread []api.ChannelMessage, cut int) (body []relay.Element, older string, kept []api.ChannelMessage) {
	kept = newestUnder(unread, wakeBudget)
	if n := cut + len(unread) - len(kept); n > 0 {
		older = " " + fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelOlder, n, ToolChannelRead, kept[0].ID)
	}
	body = make([]relay.Element, 0, len(kept))
	for _, m := range kept {
		body = append(body, s.messageElement(m))
	}
	return body, older, kept
}

// earlier is the newest seatHistory messages before kept, the ones a wake
// carries, as <earlier> lines in what kept leaves of wakeBudget: what a seat's
// new conversation is handed of the thread before it, read or left out as
// older; the newest of the thread when kept is empty (a chase). None when
// kept used the budget up.
func (s *Service) earlier(channelID string, kept []api.ChannelMessage) []relay.Element {
	budget := wakeBudget
	for _, m := range kept {
		budget -= lineCost(m)
	}
	if budget <= 0 {
		return nil
	}
	var before int64
	if len(kept) > 0 {
		before = kept[0].ID
	}
	msgs, err := s.store.Messages(channelID, before, readLimit)
	if err != nil {
		slog.Warn("bots: read a channel's earlier messages", "err", err)
	}
	msgs = slices.DeleteFunc(msgs, func(m api.ChannelMessage) bool { return m.Kind == api.MessageWorked })
	msgs = s.inWords(msgs[max(0, len(msgs)-seatHistory):])
	start := len(msgs)
	for start > 0 && lineCost(msgs[start-1]) <= budget {
		budget -= lineCost(msgs[start-1])
		start--
	}
	msgs = msgs[start:]
	out := make([]relay.Element, 0, len(msgs))
	for _, m := range msgs {
		e := s.messageElement(m)
		e.Tag = "earlier"
		out = append(out, e)
	}
	return out
}

// heldAddressed is whether member has a wake to come in channelID that
// addresses it: not sent yet, held, ahead in the channel's round or in one
// waiting on its triage. That wake hands it the message as one to answer, in a
// turn the channel follows, and a notice carrying it first would have it act
// on it twice.
func (s *Service) heldAddressed(channelID, member string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ahead := func(r round) bool { return r.addressed[member] && slices.Contains(r.left, member) }
	if r := s.rounds[channelID]; r != nil && ahead(*r) || slices.ContainsFunc(s.triages[channelID], ahead) {
		return true
	}
	if w := s.wakes[wakeKey(channelID, member)]; w != nil && !w.sent && w.addressed {
		return true
	}
	return slices.ContainsFunc(s.queued[channelID], func(w wake) bool { return w.member == member && w.addressed })
}

// SeatThread is what sessionID, a member's seat, has not read of its channel,
// for the relay to add to anything else it hands the seat (a merge, a
// worker's result, a task): a bot woken by one then knows what the channel
// already said, and the seat's brief when its conversation has none yet.
// commit marks it read, up to the newest it carries, once delivered. "" for a
// session that is no seat or has read it all.
func (s *Service) SeatThread(sessionID string) (text string, commit func()) {
	commit = func() {}
	channelID, member, ok, err := s.store.SeatOf(sessionID)
	if err != nil {
		slog.Warn("bots: read whose seat a session is", "err", err)
	}
	if !ok || s.heldAddressed(channelID, member) {
		return "", commit
	}
	c, err := s.channel(channelID)
	if err != nil {
		slog.Warn("bots: read a seat's channel", "err", err)
		return "", commit
	}
	unread, cut, err := s.unread(channelID, member)
	if err != nil {
		slog.Warn("bots: read a seat's unread", "err", err)
	}
	if len(unread) == 0 {
		return "", commit
	}
	body, older, kept := s.unreadBody(unread, cut)
	summary := fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelMissed, c.Name, ToolChannelPost) + older
	briefed := s.isBriefed(sessionID)
	if !briefed {
		summary += " " + s.seatBrief(c, member)
		body = append(s.earlier(channelID, kept), body...)
	}
	summary += s.notesOver(c, member)
	commit = func() {
		if !briefed {
			s.setBriefed(sessionID)
		}
		if err := s.store.MarkRead(channelID, member, kept[len(kept)-1].ID); err != nil {
			slog.Warn("bots: mark a seat thread read", "err", err)
		}
		s.emitChannels()
	}
	return relay.Notice(relay.TopicChannel, summary, body...), commit
}

// lineAttrs is what a message's line says of it beside the words: the id
// channel_reply takes, and the one it answers. A member joining or leaving is
// lich's own sentence, which nobody answers.
func lineAttrs(m api.ChannelMessage) []relay.Attr {
	if m.Kind != api.MessagePost && m.Kind != api.MessageHandoff {
		return nil
	}
	attrs := []relay.Attr{{Name: "id", Value: strconv.FormatInt(m.ID, 10)}}
	if m.ReplyTo != nil {
		attrs = append(attrs, relay.Attr{Name: "reply-to", Value: strconv.FormatInt(m.ReplyTo.ID, 10)})
	}
	return attrs
}

// lineCost is what m takes of wakeBudget: its text and its line's attributes.
func lineCost(m api.ChannelMessage) int {
	cost := len(m.Text)
	for _, a := range lineAttrs(m) {
		cost += len(a.Name) + len(a.Value) + len(` =""`)
	}
	return cost
}

// newestUnder is the newest of msgs whose text fits in budget, oldest first;
// the newest one always goes.
func newestUnder(msgs []api.ChannelMessage, budget int) []api.ChannelMessage {
	start, used := len(msgs), 0
	for start > 0 {
		used += lineCost(msgs[start-1])
		if used > budget && start < len(msgs) {
			break
		}
		start--
	}
	return msgs[start:]
}

// messageElement is m as a member reads it: a task handed on is its author's
// message to whom it went; the wake says whether it is addressed to the reader.
func (s *Service) messageElement(m api.ChannelMessage) relay.Element {
	if text, ok := s.membershipText(m); ok {
		return relay.Element{Tag: "message", Text: text}
	}
	author := m.AuthorLabel
	if m.Author == "" {
		author = prompt.For(s.relay.Lang()).ChannelPerson
	}
	if m.Kind == api.MessageHandoff {
		author += " → " + s.store.SessionLabel(m.To)
	}
	return relay.Element{Tag: "message", Attrs: lineAttrs(m), Text: author + ": " + m.Text}
}

// wakeMember delivers a wake, or holds it while the channel has
// channelParallel members working or the member is already woken there. A
// member holds one wake per channel: a later message joins the held one,
// whose turn reads the whole unread thread, so a bot has one conversation per
// channel and never two turns at once there.
func (s *Service) wakeMember(w *wake) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.startLocked(w)
}

// startLocked is wakeMember for callers that hold s.mu.
func (s *Service) startLocked(w *wake) {
	if s.busyLocked(w.channelID, w.member) || s.workingLocked(w.channelID) >= channelParallel {
		s.holdLocked(*w)
		return
	}
	w.woken = s.now()
	s.wakes[wakeKey(w.channelID, w.member)] = w
	s.delivering.Go(func() { s.deliverWake(w) })
}

func (s *Service) busyLocked(channelID, member string) bool {
	_, busy := s.wakes[wakeKey(channelID, member)]
	return busy
}

func (s *Service) workingLocked(channelID string) int {
	working := 0
	for _, other := range s.wakes {
		if other.channelID == channelID {
			working++
		}
	}
	return working
}

// holdLocked holds w, joined to the member's held wake when it has one: the
// newest message, addressed if either was, and the most recent request of the
// person. The newest message may answer an older request, nearer its cap.
func (s *Service) holdLocked(w wake) {
	w.fresh = false
	held := s.queued[w.channelID]
	for i := range held {
		if held[i].member == w.member {
			w.addressed = w.addressed || held[i].addressed
			w.root = max(w.root, held[i].root)
			held[i] = w
			return
		}
	}
	s.queued[w.channelID] = append(held, w)
}

// sendWake hands seat its wake with the files it carries, or the words alone
// when the files are refused (a file gone between the copy and the send), and
// marks read up to the newest it carried. Older ones it dropped are read too:
// leaving them unread would have every wake carry the same backlog, and the
// wake points at channel_read's before for them.
func (s *Service) sendWake(c api.Channel, w *wake, seat string) error {
	text, kept := s.wakeText(c, w)
	if text == "" {
		return errReadAll
	}
	files := s.seatFiles(seat, kept)
	err := s.relay.Deliver(seat, text, files)
	if err != nil && len(files) > 0 {
		slog.Warn("bots: channel wake refused its files, sending the words", "channel", c.Name, "err", err)
		err = s.relay.Deliver(seat, text, nil)
	}
	if err != nil {
		return err
	}
	s.setBriefed(seat)
	s.mu.Lock()
	w.sent = true
	s.mu.Unlock()
	if len(kept) == 0 {
		return nil
	}
	if err := s.store.MarkRead(c.ID, w.member, kept[len(kept)-1].ID); err != nil {
		slog.Warn("bots: mark a wake read", "err", err)
	}
	return nil
}

// errReadAll is a wake with nothing left to carry: its member read the
// thread meanwhile.
var errReadAll = errors.New("nothing unread")

func (s *Service) deliverWake(w *wake) {
	if w.fresh && !s.debounce(w) {
		s.dropWake(w)
		return
	}
	c, err := s.channel(w.channelID)
	if err != nil || !slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == w.member }) {
		s.dropWake(w)
		return
	}
	// A member that read everything meanwhile (a round's restart) is passed
	// over before its seat is started for nothing.
	if unread, cut, err := s.unread(c.ID, w.member); err == nil && cut == 0 && nothingSaid(unread) && !w.chase {
		s.dropWake(w)
		return
	}
	seat, err := s.seatFor(c, w.member)
	if err == nil {
		s.mu.Lock()
		w.seat = seat
		delete(s.idle, seat)
		s.mu.Unlock()
		err = s.sendWake(c, w, seat)
	}
	if err != nil {
		if !errors.Is(err, errReadAll) {
			slog.Warn("bots: channel wake not delivered", "channel", c.Name, "member", w.member, "err", err)
		}
		s.dropWake(w)
	}
}

// debounce waits wakeDebounce for a fresh wake, then takes into it the wake
// its member had held in the channel meanwhile: w's turn reads the whole
// unread thread, so the held one would only wake it again for nothing. w
// answers as addressed if either was, for the most recent request. false when
// lich is shutting down.
func (s *Service) debounce(w *wake) bool {
	select {
	case <-s.after(wakeDebounce):
	case <-s.quit:
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.fresh = false
	held := s.queued[w.channelID]
	i := slices.IndexFunc(held, func(h wake) bool { return h.member == w.member })
	if i < 0 {
		return true
	}
	w.addressed = w.addressed || held[i].addressed
	w.root = max(w.root, held[i].root)
	s.queued[w.channelID] = slices.Delete(held, i, i+1)
	return true
}

// dropWake ends a wake whose turn is not followed any more, and sends the
// next. A later wake of the member may hold the slot already: it stays.
func (s *Service) dropWake(w *wake) {
	key := wakeKey(w.channelID, w.member)
	s.mu.Lock()
	if s.wakes[key] == w {
		delete(s.wakes, key)
	}
	s.mu.Unlock()
	s.dequeue(w.channelID)
}

// endStaleWakes frees the slot of every wake whose turn was not seen starting
// within wakeStartLimit, or ending within maxRunLength of work (heldTime): the
// next message wakes its member again.
func (s *Service) endStaleWakes(now time.Time) {
	s.mu.Lock()
	var stale []*wake
	for _, w := range s.wakes {
		if !w.busy && now.Sub(w.woken) >= wakeStartLimit || w.held.worked(w.woken, now) >= maxRunLength {
			// Not idle: the turn may still run, and its end or exit says so.
			stale = append(stale, w)
		}
	}
	s.mu.Unlock()
	for _, w := range stale {
		s.dropWake(w)
	}
}

// seatExited frees the slot of the wake running in seat, whose process ended.
func (s *Service) seatExited(seat string) {
	s.mu.Lock()
	w := s.woken(seat)
	delete(s.idle, seat)
	delete(s.briefed, seat)
	s.mu.Unlock()
	if w != nil {
		s.dropWake(w)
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

// observeWake ends a woken member's turn in its seat: what it said when it
// posted nothing there and did not end quiet, and before it how long it
// worked, unless the turn stayed silent; then the next held wake goes out. A
// turn the person stopped says how long it ran and none of its words. One that
// changed files says so however it ended, unless it ended quiet.
func (s *Service) observeWake(seat, state string) {
	s.mu.Lock()
	w := s.woken(seat)
	if w == nil {
		s.mu.Unlock()
		return
	}
	switch state {
	case stateBusy:
		w.held.resume(s.now())
		if !w.busy {
			w.busy, w.started = true, s.now()
		}
		s.mu.Unlock()
		return
	case stateWaiting:
		w.held.stop(s.now())
		s.mu.Unlock()
		return
	}
	if (state != stateDone || !w.busy) && state != stateInterrupted {
		s.mu.Unlock()
		return
	}
	delete(s.wakes, wakeKey(w.channelID, w.member))
	s.idle[seat] = s.now()
	// The delivery may still be writing w (sendWake), so the rest reads a copy.
	ended := *w
	s.mu.Unlock()
	final, quiet, stopped := "", false, state == stateInterrupted
	// A chat ends a stopped turn as done, which the relay reads, so it is asked
	// for apart.
	if state == stateDone {
		if stopped = s.term.TurnWasStopped(seat); !stopped && !ended.posted {
			final, quiet = s.finalOf(seat)
		}
	}
	if ended.busy && !quiet {
		// A turn that failed or was cut by a limit ends as a done with no
		// message: its files are all there is to show for it.
		if changes := s.turnChanges(ended); ended.posted || stopped || final != "" || len(changes) > 0 {
			s.postWorked(ended, changes)
		}
	}
	if final != "" {
		s.postFinal(ended, final)
	}
	s.dequeue(ended.channelID)
}

func (s *Service) postWorked(w wake, changes []store.ChannelChange) {
	c, err := s.channel(w.channelID)
	if err != nil {
		return
	}
	s.addWorked(c, api.ChannelMessage{Author: w.member, AuthorLabel: s.store.SessionLabel(w.member), Kind: api.MessageWorked,
		Seconds: int64(s.now().Sub(w.started).Seconds())}, changes)
}

// finalOf is a seat's final message to post for it, "" for none, and whether
// it ended quiet: the member chose to stay silent.
func (s *Service) finalOf(seat string) (final string, quiet bool) {
	final, ok := s.term.FinalMessage(seat)
	if !ok {
		return "", false
	}
	if isQuiet(final) {
		return "", true
	}
	return strings.TrimSpace(final), false
}

// postFinal posts a woken member's final message for it: the channel works
// for an agent that cannot reach lich's tools, as a relayed task does.
func (s *Service) postFinal(w wake, final string) {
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

// dequeue sends the next held wake, then hands the round on when the members
// it waits on are done.
func (s *Service) dequeue(channelID string) {
	s.mu.Lock()
	s.sendHeldLocked(channelID)
	s.mu.Unlock()
	s.advanceRound(channelID)
}

// sendHeldLocked sends the first held wake that addresses its member, or the
// first one, passing over a member in a turn already: its wake would only be
// held again and leave the free slot unused.
func (s *Service) sendHeldLocked(channelID string) {
	if s.workingLocked(channelID) >= channelParallel {
		return
	}
	held := s.queued[channelID]
	free := func(w wake) bool { return !s.busyLocked(channelID, w.member) }
	i := slices.IndexFunc(held, func(w wake) bool { return w.addressed && free(w) })
	if i < 0 {
		i = slices.IndexFunc(held, free)
	}
	if i < 0 {
		return
	}
	next := held[i]
	s.queued[channelID] = slices.Delete(held, i, i+1)
	s.startLocked(&next)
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

// shownChannels is every channel as the window draws it: the store's, and who
// waits on the person, which only this service knows.
func (s *Service) shownChannels() ([]api.Channel, error) {
	chans, err := s.store.Channels()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range chans {
		for i, m := range c.Members {
			w := s.waits[wakeKey(c.ID, m.SessionID)]
			if w != nil && w.on == "" {
				c.Members[i].WaitingOnPerson, c.Members[i].WaitPost, c.Members[i].WaitText = true, w.post, w.text
			}
		}
	}
	return chans, nil
}

func (s *Service) emitChannels() {
	chans, err := s.shownChannels()
	if err != nil {
		slog.Warn("bots: read channels", "err", err)
		return
	}
	events.Send(s.window.Emit, api.ChannelsEvent, chans)
}

func (s *Service) validChannel(o api.SaveChannelOptions) error {
	if err := s.checkName(o.ProjectID, o.ID, o.Name); err != nil {
		return err
	}
	if o.First != "" && !slices.Contains(o.Members, o.First) {
		return store.ErrFirstOutside
	}
	return s.validMembers(o.ProjectID, o.Members)
}

// validChannelName takes a name api.ChannelName has been through.
func validChannelName(name string) error {
	breaksLine := func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) }
	if name == "" || utf8.RuneCountInString(name) > channelNameLimit || strings.ContainsFunc(name, breaksLine) {
		return fmt.Errorf("a channel name is one line of 1 to %d characters, with no tab or control character", channelNameLimit)
	}
	return nil
}

// validMembers is whether every one of ids is a bot of project.
func (s *Service) validMembers(project string, ids []string) error {
	for _, id := range ids {
		held, ok := s.store.SessionProject(id)
		if !ok || held != project {
			return fmt.Errorf("session %q is not in this project", id)
		}
		_, isBot, err := s.store.Bot(id)
		if err != nil {
			return err
		}
		if !isBot {
			return fmt.Errorf("%q is not a bot: only bots can be a channel's members, and a session becomes one when it gets a role", s.store.SessionLabel(id))
		}
	}
	return nil
}
