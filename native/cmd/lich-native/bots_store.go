package main

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// botsStore is every bot as the backend last announced them (api.BotsEvent),
// and the outcome of each bot's latest routine run (api.BotRunEvent): the
// sidebar, the card menu and the bot dialog read it, only the events write it.
type botsStore struct {
	mu   sync.Mutex
	list []api.Bot
	// held is the sessions whose finished turn waits on its run's outcome
	// before it counts as unread, by when it was held.
	held map[string]time.Time
	// ended is the outcome of a run that ended before its turn's report came,
	// by session: the report then reads it instead of waiting.
	ended map[string]endedRun
	// quiet is when each bot's latest run that had nothing to say ended, the
	// moment its look plays the quiet pose.
	quiet map[string]time.Time
	// memory counts the times each bot's notes came to differ otherwise from
	// what the person last opened (api.BotMemoryEvent), for the Bot tab to read
	// the diff again.
	memory map[string]int
	// runs counts the runs of each bot that started, waited or ended
	// (api.BotRunEvent), for the Bot tab to read its history again.
	runs map[string]int
	// env is each bot's secrets, names and descriptions, as the backend last
	// said them (api.BotEnvEvent, or a read of them); envSaid counts the events.
	env     map[string]api.BotEnv
	envSaid map[string]int
}

// setEnv takes a BotEnvEvent.
func (s *botsStore) setEnv(env api.BotEnv) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.envSaid == nil {
		s.envSaid = map[string]int{}
	}
	s.envSaid[env.SessionID]++
	s.keepEnv(env)
}

func (s *botsStore) keepEnv(env api.BotEnv) {
	if s.env == nil {
		s.env = map[string]api.BotEnv{}
	}
	s.env[env.SessionID] = env
}

// envOf is bot id's secrets, false while they were never read, as on a tab
// with no store (the tests').
func (s *botsStore) envOf(id string) (api.BotEnv, bool) {
	if s == nil {
		return api.BotEnv{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	env, ok := s.env[id]
	return env, ok
}

// readEnv reads bot id's secrets; an event that came meanwhile is newer than
// the answer, which is then dropped.
func (s *botsStore) readEnv(ctx context.Context, client *backend.Client, id string) error {
	s.mu.Lock()
	said := s.envSaid[id]
	s.mu.Unlock()
	env, err := client.BotEnv(ctx, id)
	if err != nil {
		return err
	}
	env.SessionID = id
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.envSaid[id] == said {
		s.keepEnv(env)
	}
	return nil
}

// reloadEnv reads again the secrets held of client's server, after a drop that
// may have lost their events.
func (s *botsStore) reloadEnv(ctx context.Context, client *backend.Client) error {
	s.mu.Lock()
	var ids []string
	for id := range s.env {
		if backend.ServerOf(id) == client.Server() {
			ids = append(ids, id)
		}
	}
	s.mu.Unlock()
	var errs []error
	for _, id := range ids {
		errs = append(errs, s.readEnv(ctx, client, id))
	}
	return errors.Join(errs...)
}

// ran takes a BotRunEvent.
func (s *botsStore) ran(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs == nil {
		s.runs = map[string]int{}
	}
	s.runs[id]++
}

// runGeneration is how many run events bot id had.
func (s *botsStore) runGeneration(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[id]
}

// memoryChanged takes a BotMemoryEvent.
func (s *botsStore) memoryChanged(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.memory == nil {
		s.memory = map[string]int{}
	}
	s.memory[id]++
}

// memoryGeneration is how many times bot id's memory diff changed, 0 on a
// tab with no store (the tests').
func (s *botsStore) memoryGeneration(id string) int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.memory[id]
}

// quietAt is when session id's latest quiet run ended, zero for none.
func (s *botsStore) quietAt(id string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quiet[id]
}

type endedRun struct {
	outcome string
	at      time.Time
}

func (s *botsStore) set(server string, list []api.Bot) {
	s.mu.Lock()
	s.list = fromServer(s.list, server, list, func(b api.Bot) string { return b.SessionID })
	s.mu.Unlock()
}

func (s *botsStore) load(ctx context.Context, client *backend.Client) error {
	list, err := client.Bots(ctx)
	if err != nil {
		return err
	}
	s.set(client.Server(), list)
	return nil
}

// of is session id's bot, false for a session that is none.
func (s *botsStore) of(id string) (api.Bot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.list, func(b api.Bot) bool { return b.SessionID == id })
	if i < 0 {
		return api.Bot{}, false
	}
	return s.list[i], true
}

// all is every bot; the list is replaced whole and never written to.
func (s *botsStore) all() []api.Bot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list
}

// among is the bots of project projectID, open or closed, the ones a channel
// may hold.
func (s *botsStore) among(projectID string) []backend.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []backend.Session
	for _, b := range s.list {
		if b.ProjectID == projectID {
			out = append(out, backend.Session{ID: b.SessionID, Label: b.Label})
		}
	}
	return out
}

// running is whether session id has a routine run in flight.
// ofRoutineSeat is the routine that runs in session id, its SessionID the
// bot's, false for a session that runs none.
func (s *botsStore) ofRoutineSeat(id string) (api.Routine, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.list {
		for _, r := range b.Routines {
			if r.Seat == id {
				r.SessionID = b.SessionID
				return r, true
			}
		}
	}
	return api.Routine{}, false
}

// routineSeats are the sessions bots' routines run in, which the sidebar never
// lists.
func (s *botsStore) routineSeats() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for _, b := range s.list {
		for _, r := range b.Routines {
			if r.Seat != "" {
				out[r.Seat] = true
			}
		}
	}
	return out
}

// leftBy is the bot that ran in session id before it moved to its runtime's
// new session, false for none.
func (s *botsStore) leftBy(id string) (api.Bot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.list, func(b api.Bot) bool { return b.Former == id })
	if i < 0 {
		return api.Bot{}, false
	}
	return s.list[i], true
}

func (s *botsStore) running(id string) bool {
	b, ok := s.of(id)
	return ok && b.Running != ""
}

// endedRecently is the window a run's outcome and its turn's report may land
// apart in, either first.
const endedRecently = 10 * time.Second

// holdTurn reports whether a finished turn of session id is a routine's, to
// be held until the run's outcome says whether it is news. quiet is set when
// the outcome already came and said it is not.
func (s *botsStore) holdTurn(id string, running bool) (hold, quiet bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.ended[id]; ok {
		delete(s.ended, id)
		if time.Since(e.at) < endedRecently {
			return true, e.outcome != api.RunReported && e.outcome != api.RunFailed
		}
	}
	if !running {
		return false, false
	}
	if s.held == nil {
		s.held = map[string]time.Time{}
	}
	s.held[id] = time.Now()
	return true, false
}

// runEnded takes a run's outcome; it reports whether a turn was held for it.
// A run that ends before its turn's report is kept for that report.
func (s *botsStore) runEnded(id, outcome string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if outcome == api.RunQuiet {
		if s.quiet == nil {
			s.quiet = map[string]time.Time{}
		}
		s.quiet[id] = time.Now()
	}
	if _, ok := s.held[id]; ok {
		delete(s.held, id)
		return true
	}
	if s.ended == nil {
		s.ended = map[string]endedRun{}
	}
	s.ended[id] = endedRun{outcome, time.Now()}
	return false
}

// channelsStore is every channel and the threads read so far
// (api.ChannelsEvent, api.ChannelMessageEvent, api.BotMovedEvent).
type channelsStore struct {
	mu      sync.Mutex
	list    []api.Channel
	threads map[string][]api.ChannelMessage
	// lost are the quoted messages no page of their thread holds any more.
	lost map[int64]bool
	// quoted and asked are what the quotes and the waiting posts read as, by
	// their markdown: screens ask while drawing.
	quoted, asked map[string]string
	// heard is what arrived in a thread while its first read ran, failed the
	// threads whose first read failed, true once asked again, and paging each
	// thread's reading back.
	heard  map[string][]api.ChannelMessage
	failed map[string]bool
	paging map[string]*channelPaging
}

// set keeps list with each last message as its row reads it.
func (s *channelsStore) set(server string, list []api.Channel) {
	for i := range list {
		list[i].LastText = plainPreview(list[i].LastText)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = fromServer(s.list, server, list, func(c api.Channel) string { return c.ID })
	asked := map[string]string{}
	for _, c := range s.list {
		for _, m := range c.Members {
			if m.WaitingOnPerson {
				asked[m.WaitText] = cmp.Or(s.asked[m.WaitText], markdown.FirstLine(m.WaitText))
			}
		}
	}
	s.asked = asked
}

// askedLine is the first line of a waiting post's text as it reads.
func (s *channelsStore) askedLine(text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[text]
}

// quoteText is a quote's markdown as it reads, parsed once.
func (s *channelsStore) quoteText(src string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	line, ok := s.quoted[src]
	if !ok {
		if s.quoted == nil {
			s.quoted = map[string]string{}
		}
		line = plainPreview(src)
		s.quoted[src] = line
	}
	return line
}

// plainPreview is a message's markdown on one line without its marks. One with
// nothing to read, as a rule or bare HTML, stays as written: empty, its channel
// would read as having no message.
func plainPreview(src string) string {
	return cmp.Or(markdown.PlainLine(src), markdown.FirstLine(src), src)
}

func (s *channelsStore) load(ctx context.Context, client *backend.Client) error {
	list, err := client.Channels(ctx)
	if err != nil {
		return err
	}
	s.set(client.Server(), list)
	return nil
}

// all is every channel; the list is replaced whole and never written to.
func (s *channelsStore) all() []api.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list
}

// of is projectID's channels, by name.
func (s *channelsStore) of(projectID string) []api.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.Channel
	for _, c := range s.list {
		if c.ProjectID == projectID {
			out = append(out, c)
		}
	}
	return out
}

func (s *channelsStore) byID(id string) (api.Channel, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.list, func(c api.Channel) bool { return c.ID == id })
	if i < 0 {
		return api.Channel{}, false
	}
	return s.list[i], true
}

// withMember is the channels session id is a member of.
func (s *channelsStore) withMember(id string) []api.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.Channel
	for _, c := range s.list {
		if slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == id }) {
			out = append(out, c)
		}
	}
	return out
}

// seats is every member's seat in a channel, the sessions the sidebar leaves
// out.
func (s *channelsStore) seats() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for _, c := range s.list {
		for _, m := range c.Members {
			if m.Seat != "" {
				out[m.Seat] = true
			}
		}
	}
	return out
}

// seatOf is the channel and member whose seat session id is, false for a
// session that is none.
func (s *channelsStore) seatOf(id string) (api.Channel, api.ChannelMember, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.list {
		for _, m := range c.Members {
			if m.Seat == id && id != "" {
				return c, m, true
			}
		}
	}
	return api.Channel{}, api.ChannelMember{}, false
}

// unread is how many messages the person has not read in projectID's channels.
func (s *channelsStore) unread(projectID string) int {
	n := 0
	for _, c := range s.of(projectID) {
		n += c.Unread
	}
	return n
}

// thread is a channel's messages as read, and whether it was read at all.
func (s *channelsStore) thread(id string) ([]api.ChannelMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.threads[id]
	return t, ok
}

func (s *channelsStore) setThread(id string, msgs []api.ChannelMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.threads == nil {
		s.threads = map[string][]api.ChannelMessage{}
	}
	for _, m := range s.heard[id] {
		if len(msgs) == 0 || m.ID > msgs[len(msgs)-1].ID {
			msgs = append(msgs, m)
		}
	}
	delete(s.heard, id)
	s.threads[id] = msgs
}

func (s *channelsStore) lose(msg int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lost == nil {
		s.lost = map[int64]bool{}
	}
	s.lost[msg] = true
}

func (s *channelsStore) isLost(msg int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lost[msg]
}

// botMoved has the threads read so far name the session a bot runs in now, as
// the backend's rows do. A thread is copied: the frame drawing it holds the
// slice.
func (s *channelsStore) botMoved(from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, t := range s.threads {
		t = slices.Clone(t)
		for i := range t {
			if t[i].Author == from {
				t[i].Author = to
			}
		}
		s.threads[id] = t
	}
}

// add appends a new message to its thread when that thread was read; one not
// read yet is read whole when it is opened.
func (s *channelsStore) add(m api.ChannelMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.threads[m.ChannelID]
	if h, reading := s.heard[m.ChannelID]; reading && !ok {
		s.heard[m.ChannelID] = append(h, m)
	}
	s.retryLocked(m.ChannelID)
	if !ok || slices.ContainsFunc(t, func(old api.ChannelMessage) bool { return old.ID == m.ID }) {
		return
	}
	s.threads[m.ChannelID] = append(t, m)
}
