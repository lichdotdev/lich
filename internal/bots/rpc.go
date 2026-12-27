package bots

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/store"
)

// runsPage is how much history one call returns when the caller names no limit.
const runsPage = 50

// maxDailyLimit bounds what a person can set: a five-minute routine running
// all day and night.
const maxDailyLimit = 24 * 60 / minEvery

// List is every bot with its routines and its run in flight.
func (s *Service) List(_ context.Context, _ api.None) ([]api.Bot, error) {
	return s.list()
}

func (s *Service) list() ([]api.Bot, error) {
	bots, err := s.store.Bots()
	if err != nil {
		return nil, err
	}
	routines, err := s.store.Routines()
	if err != nil {
		return nil, err
	}
	now := s.now()
	spends, err := s.spends(now)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range bots {
		bots[i].Spend = spends[bots[i].SessionID]
		for _, r := range routines {
			if r.SessionID == bots[i].SessionID {
				bots[i].Routines = append(bots[i].Routines, withNext(r, now))
			}
		}
		for _, r := range s.runs {
			// Of two runs in flight, the one that waits on the person.
			if r.bot != bots[i].SessionID || bots[i].RunState == api.RunWaiting {
				continue
			}
			bots[i].Running, bots[i].RunState = r.routine.Name, api.RunRunning
			if r.held.waiting() {
				bots[i].RunState = api.RunWaiting
			}
		}
		bots[i].GitUnheld = s.gitUnheld(bots[i].SessionID, bots[i].Routines)
	}
	return bots, nil
}

func withNext(r store.StoredRoutine, now time.Time) api.Routine {
	out := r.Routine
	out.Next = 0
	if t, ok := next(r.Routine, time.Unix(r.Anchor, 0), now); ok && !r.Off {
		out.Next = t.Unix()
	}
	return out
}

// SetRole makes a session a bot, renames its role, or with no role ends it.
// The person removing a role also frees the switches the agent kept.
func (s *Service) SetRole(_ context.Context, o api.SetBotRoleOptions) (api.None, error) {
	if strings.TrimSpace(o.Role) == "" {
		if err := s.store.ForgetBotGit(o.SessionID); err != nil {
			return api.None{}, err
		}
	}
	return api.None{}, s.setRole(o.SessionID, o.Role)
}

// SetOwnRole is SetRole for the bot the calling agent is. A channel seat or a
// routine's session may not drop the role: that closes every seat, its own
// turn with them.
func (s *Service) SetOwnRole(_ context.Context, o api.SetOwnRoleOptions) (api.None, error) {
	bot, err := s.actsFor(o.From)
	if err != nil {
		return api.None{}, err
	}
	if bot != o.From && strings.TrimSpace(o.Role) == "" {
		return api.None{}, errors.New("a role is not removed from a channel or a routine's session: ask for it in the bot's own chat, or remove it in its Bot tab")
	}
	if strings.TrimSpace(o.Role) == "" {
		// Its switches stay on the session: a bot that drops its role to push
		// is still held (docs/hooks/bot-access.md).
		if err := s.store.KeepBotGit(bot); err != nil {
			return api.None{}, err
		}
	}
	return api.None{}, s.setRole(bot, o.Role)
}

// actsFor is the session a caller's role and routines are: a channel seat's
// member, the bot of the routine running in it, else from itself. A session a
// bot merely opened is not the bot.
func (s *Service) actsFor(from string) (string, error) {
	_, member, seat, err := s.store.SeatOf(from)
	if err != nil || seat {
		return member, err
	}
	bot, ok, err := s.store.RoutineSeatOf(from)
	if err != nil || ok {
		return bot, err
	}
	return from, nil
}

func (s *Service) setRole(sessionID, role string) error {
	return s.giveRole(sessionID, role, s.pickHome)
}

// giveRole is setRole with home naming the folder of a session that becomes a
// bot, before anything is written there.
func (s *Service) giveRole(sessionID, role string, home func(sessionID string) error) error {
	role = strings.TrimSpace(role)
	if err := validRole(role); err != nil {
		return err
	}
	if _, ok := s.store.SessionProject(sessionID); !ok {
		return fmt.Errorf("no session %q", sessionID)
	}
	if role == "" {
		s.closeRoutineSeats(sessionID)
		change, err := s.store.LeaveChannels(sessionID)
		if err != nil {
			return err
		}
		s.membersChanged(change)
		s.emitChannels()
	}
	was, err := s.store.SetBotRole(sessionID, role, defaultDailyLimit)
	if err != nil {
		return err
	}
	if role == "" && was {
		s.sweepEnv()
		s.emitChannels()
	}
	if role != "" && !was {
		if err := s.store.SetBotLook(sessionID, s.freeLook(sessionID)); err != nil {
			return err
		}
		if err := home(sessionID); err != nil {
			return err
		}
		s.becameBot(sessionID, role)
	}
	s.emitBots()
	return nil
}

// becameBot writes the bot's two files and tells its agent about them.
func (s *Service) becameBot(sessionID, role string) {
	dir := s.homeOf(sessionID)
	instructions, memory := filepath.Join(dir, instructionsFile), filepath.Join(dir, memoryFile)
	if err := writeIfMissing(instructions, "# "+role+"\n"); err != nil {
		slog.Warn("bots: write instructions", "err", err)
	}
	if err := writeIfMissing(memory, ""); err != nil {
		slog.Warn("bots: write memory", "err", err)
	}
	if !s.reachable(sessionID) {
		return
	}
	lang := s.relay.Lang()
	text := relay.Notice(relay.TopicBot, fmt.Sprintf(prompt.For(lang).BotNotice, role, ToolSaveRoutine, instructions, memory)+" "+conductNote(lang)+" "+s.envNote(sessionID, lang)+skillsNote(dir, lang))
	go func() {
		if err := s.relay.Deliver(sessionID, text, nil); err != nil {
			slog.Warn("bots: tell a new bot", "session", sessionID, "err", err)
		}
	}()
}

// ToolSaveRoutine is the MCP tool a bot adds its own routines with.
const ToolSaveRoutine = "schedule_routine"

func writeIfMissing(path, content string) error {
	// A bot with no home (no bots root) has relative paths: never write those
	// into the backend's working directory.
	if !filepath.IsAbs(path) {
		return fmt.Errorf("no bot home for %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	return errors.Join(err, f.Close())
}

// SaveRoutine is the person writing a routine.
func (s *Service) SaveRoutine(_ context.Context, o api.SaveRoutineOptions) (api.Routine, error) {
	return s.saveRoutine(o.Routine, "")
}

// SaveOwnRoutine is a bot writing one of its own routines. What the person
// wrote stays until they change it.
func (s *Service) SaveOwnRoutine(_ context.Context, o api.SaveOwnRoutineOptions) (api.Routine, error) {
	bot, err := s.actsFor(o.From)
	if err != nil {
		return api.Routine{}, err
	}
	o.Routine.SessionID = bot
	if old, ok := s.runsIn(o.Routine.ID, o.From); ok && (old.Model != o.Routine.Model || old.Effort != o.Routine.Effort) {
		return api.Routine{}, errFromRoutineSeat
	}
	if o.Routine.Filter, err = s.ownFilter(o, bot); err != nil {
		return api.Routine{}, err
	}
	return s.saveRoutine(o.Routine, api.ScheduledByAgent)
}

// errFromRoutineSeat refuses what would close a routine's session while its
// own turn asks for it.
var errFromRoutineSeat = errors.New("a routine is not deleted, nor its model or effort changed, from its own session: ask for it in the bot's own chat, or in its Bot tab")

// runsIn is routine id when it runs in session from.
func (s *Service) runsIn(id, from string) (store.StoredRoutine, bool) {
	old, ok, err := s.store.Routine(id)
	return old, err == nil && ok && old.Seat != "" && old.Seat == from
}

func (s *Service) saveRoutine(r api.Routine, by string) (api.Routine, error) {
	if err := validate(r); err != nil {
		return api.Routine{}, err
	}
	if _, ok, err := s.store.Bot(r.SessionID); err != nil || !ok {
		return api.Routine{}, errors.Join(errors.New("routines are for bots: give the session a role first"), err)
	}
	if err := bornOn(s.store.SessionKind(r.SessionID), r.Model, r.Effort); err != nil {
		return api.Routine{}, err
	}
	var old store.StoredRoutine
	if r.ID != "" {
		var err error
		if old, err = s.ownedRoutine(r.ID, r.SessionID, by); err != nil {
			return api.Routine{}, err
		}
	}
	if err := s.forgeTakes(r, old.Routine); err != nil {
		return api.Routine{}, err
	}
	r.By = by
	r.Off = false
	stored := store.StoredRoutine{Routine: r, Anchor: s.now().Unix()}
	if r.ID == "" {
		id, err := newID()
		if err != nil {
			return api.Routine{}, err
		}
		stored.ID = id
	} else {
		stored.Anchor, stored.LastDue, stored.By, stored.Off = old.Anchor, old.LastDue, old.By, old.Off
		if old.Model != r.Model || old.Effort != r.Effort {
			s.closeSeat(old.Seat)
		}
	}
	if err := s.store.SaveRoutine(stored); err != nil {
		return api.Routine{}, err
	}
	s.emitBots()
	return withNext(stored, s.now()), nil
}

// ownedRoutine is routine id when the caller may change it: the person any
// routine, a bot its own session's, the person's included, so it can keep
// one the person set current; the edit keeps By (SaveRoutine).
func (s *Service) ownedRoutine(id, sessionID, by string) (store.StoredRoutine, error) {
	old, ok, err := s.store.Routine(id)
	if err != nil {
		return old, err
	}
	if !ok || (by != "" && old.SessionID != sessionID) {
		return old, fmt.Errorf("no routine %q", id)
	}
	return old, nil
}

// DeleteRoutine is the person removing a routine.
func (s *Service) DeleteRoutine(_ context.Context, o api.RoutineIDOptions) (api.None, error) {
	return api.None{}, s.deleteRoutine(o.ID, "", "")
}

// DeleteOwnRoutine is a bot removing a routine it wrote.
func (s *Service) DeleteOwnRoutine(_ context.Context, o api.OwnRoutineIDOptions) (api.None, error) {
	bot, err := s.actsFor(o.From)
	if err != nil {
		return api.None{}, err
	}
	if _, ok := s.runsIn(o.ID, o.From); ok {
		return api.None{}, errFromRoutineSeat
	}
	return api.None{}, s.deleteRoutine(o.ID, bot, api.ScheduledByAgent)
}

func (s *Service) deleteRoutine(id, sessionID, by string) error {
	old, err := s.ownedRoutine(id, sessionID, by)
	if err != nil {
		return err
	}
	// A bot maintains what the person set but never removes it: deleting is
	// the person's call, editing is not.
	if by != "" && old.By == "" {
		return errors.New("the person set this routine, so only they can delete it")
	}
	s.closeSeat(old.Seat)
	if err := s.store.DeleteRoutine(id); err != nil {
		return err
	}
	s.emitBots()
	return nil
}

// SwitchRoutine turns a routine off, or on again: on, it waits for its next
// occurrence and runs none it missed. A run in flight goes on.
func (s *Service) SwitchRoutine(_ context.Context, o api.SwitchRoutineOptions) (api.None, error) {
	r, ok, err := s.store.Routine(o.ID)
	if err != nil {
		return api.None{}, err
	}
	if !ok {
		return api.None{}, fmt.Errorf("no routine %q", o.ID)
	}
	if r.Off != o.On {
		return api.None{}, nil
	}
	s.mu.Lock()
	delete(s.pending, o.ID)
	s.mu.Unlock()
	if err := s.store.SwitchRoutine(o.ID, o.On, s.now().Unix()); err != nil {
		return api.None{}, err
	}
	s.emitBots()
	return api.None{}, nil
}

// OwnRoutines is the calling bot's routines.
func (s *Service) OwnRoutines(_ context.Context, o api.FromOptions) ([]api.Routine, error) {
	bot, err := s.actsFor(o.From)
	if err != nil {
		return nil, err
	}
	routines, err := s.store.Routines()
	if err != nil {
		return nil, err
	}
	var out []api.Routine
	for _, r := range routines {
		if r.SessionID == bot {
			out = append(out, withNext(r, s.now()))
		}
	}
	return out, nil
}

// RunNow runs a routine at once, paused or off as it may be, when its session is free.
func (s *Service) RunNow(_ context.Context, o api.RoutineIDOptions) (api.None, error) {
	r, ok, err := s.store.Routine(o.ID)
	if err != nil || !ok {
		return api.None{}, errors.Join(fmt.Errorf("no routine %q", o.ID), err)
	}
	if !s.reachable(r.SessionID) || !s.freeFor(r) {
		return api.None{}, errors.New("the session is busy or not running; try again once its turn is over")
	}
	now := s.now()
	s.startChecked(r, s.checked(r), now, now)
	return api.None{}, nil
}

// Runs is a bot's history, newest first.
func (s *Service) Runs(_ context.Context, o api.BotRunsOptions) ([]api.RoutineRun, error) {
	limit := o.Limit
	if limit <= 0 {
		limit = runsPage
	}
	runs, err := s.store.Runs(o.SessionID, limit)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.runs {
		if i := slices.IndexFunc(runs, func(rr api.RoutineRun) bool { return rr.ID == r.id }); i >= 0 && r.held.waiting() {
			runs[i].Outcome = api.RunWaiting
		}
	}
	return runs, nil
}

// Resume lifts a bot's pause, whatever set it. One its spend limit paused runs
// past it until midnight, or its next routine would pause it again; one paused
// for anything else keeps the limit, which its person was not told of.
func (s *Service) Resume(_ context.Context, o api.SessionIDOptions) (api.None, error) {
	now := s.now()
	bot, _, err := s.store.Bot(o.ID)
	if err != nil {
		return api.None{}, err
	}
	spends, err := s.spends(now)
	if err != nil {
		return api.None{}, err
	}
	if bot.PausedUntil > now.Unix() && bot.PausedReason == api.PausedSpend && overSpend(spends[o.ID]) {
		if err := s.store.ResumeBotSpend(o.ID, now.Format(time.DateOnly)); err != nil {
			return api.None{}, err
		}
	}
	if err := s.store.SetBotPause(o.ID, 0, ""); err != nil {
		return api.None{}, err
	}
	s.emitBots()
	return api.None{}, nil
}

// SetLimit sets how many routine runs a bot starts per day.
func (s *Service) SetLimit(_ context.Context, o api.SetBotLimitOptions) (api.None, error) {
	if o.DailyLimit < 1 || o.DailyLimit > maxDailyLimit {
		return api.None{}, fmt.Errorf("a daily limit is 1 to %d runs", maxDailyLimit)
	}
	if err := s.store.SetBotLimit(o.SessionID, o.DailyLimit); err != nil {
		return api.None{}, err
	}
	s.emitBots()
	return api.None{}, nil
}

// SetLook sets the character a bot is drawn as.
func (s *Service) SetLook(_ context.Context, o api.SetBotLookOptions) (api.None, error) {
	if !slices.Contains(api.Looks, o.Look) {
		return api.None{}, fmt.Errorf("no look %q: one of %s", o.Look, strings.Join(api.Looks, ", "))
	}
	if _, ok, err := s.store.Bot(o.SessionID); err != nil || !ok {
		return api.None{}, errors.Join(err, fmt.Errorf("session %q is no bot", o.SessionID))
	}
	if err := s.store.SetBotLook(o.SessionID, o.Look); err != nil {
		return api.None{}, err
	}
	s.emitBots()
	return api.None{}, nil
}

// freeLook is the look sessionID's project uses least among its other bots.
func (s *Service) freeLook(sessionID string) string {
	bots, err := s.store.Bots()
	if err != nil {
		slog.Warn("bots: read bots for a look", "err", err)
	}
	project, _ := s.store.SessionProject(sessionID)
	var taken []string
	for _, b := range bots {
		if b.ProjectID == project && b.SessionID != sessionID {
			taken = append(taken, b.Look)
		}
	}
	return leastUsed(api.Looks, taken)
}

// leastUsed is the first of looks taken holds fewest times.
func leastUsed(looks, taken []string) string {
	best, fewest := looks[0], len(taken)+1
	for _, look := range looks {
		if n := countOf(taken, look); n < fewest {
			best, fewest = look, n
		}
	}
	return best
}

func countOf(list []string, v string) int {
	n := 0
	for _, x := range list {
		if x == v {
			n++
		}
	}
	return n
}

// Quiet marks the calling bot's routine turn as one with nothing for the person.
func (s *Service) Quiet(_ context.Context, o api.FromOptions) (api.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.runs[o.From]
	if !ok {
		return api.None{}, errors.New("no routine is running in this session: quiet only applies to a routine's turn")
	}
	r.quiet = true
	return api.None{}, nil
}

// ChannelList is every channel of the open projects.
func (s *Service) ChannelList(_ context.Context, _ api.None) ([]api.Channel, error) {
	return s.shownChannels()
}

// SaveChannel writes a channel: a new one when its id is "".
func (s *Service) SaveChannel(_ context.Context, o api.SaveChannelOptions) (api.Channel, error) {
	o.Name = api.ChannelName(o.Name)
	if err := s.validChannel(o); err != nil {
		return api.Channel{}, err
	}
	var before api.Channel
	if o.ID == "" {
		id, err := newID()
		if err != nil {
			return api.Channel{}, err
		}
		o.ID = id
	} else {
		// An id no channel has yet has no name to move from.
		before, _ = s.channel(o.ID)
	}
	o.Members = s.answerOrder(o)
	change, err := s.store.SaveChannel(o)
	if err != nil {
		return api.Channel{}, err
	}
	s.membersChanged(change)
	s.channelRenamed(before, o.Name)
	s.emitChannels()
	return s.channel(o.ID)
}

// answerOrder is o's members in the order they answer: the channel's own
// for the ones it has, then the new ones as o names them, First moved ahead.
func (s *Service) answerOrder(o api.SaveChannelOptions) []string {
	var order []string
	if c, err := s.channel(o.ID); err == nil {
		for _, m := range c.Members {
			if slices.Contains(o.Members, m.SessionID) {
				order = append(order, m.SessionID)
			}
		}
	}
	for _, id := range o.Members {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	if i := slices.Index(order, o.First); i > 0 {
		order = slices.Insert(slices.Delete(order, i, i+1), 0, o.First)
	}
	return order
}

// EditChannel renames a channel or changes its topic.
func (s *Service) EditChannel(_ context.Context, o api.EditChannelOptions) (api.Channel, error) {
	c, err := s.channel(o.ID)
	if err != nil {
		return api.Channel{}, err
	}
	return s.editChannel(c.ProjectID, store.ChannelEdit{ID: c.ID, Name: o.Name, Topic: o.Topic})
}

// EditChannelMembers brings members in and takes members out of a channel.
func (s *Service) EditChannelMembers(_ context.Context, o api.EditChannelMembersOptions) (api.Channel, error) {
	c, err := s.channel(o.ID)
	if err != nil {
		return api.Channel{}, err
	}
	return s.editChannel(c.ProjectID, store.ChannelEdit{ID: c.ID, Add: o.Add, Remove: o.Remove})
}

// editChannel applies e to a channel of project.
func (s *Service) editChannel(project string, e store.ChannelEdit) (api.Channel, error) {
	var before api.Channel
	if e.Name != nil {
		name := api.ChannelName(*e.Name)
		if err := s.checkName(project, e.ID, name); err != nil {
			return api.Channel{}, err
		}
		e.Name = &name
		var err error
		if before, err = s.channel(e.ID); err != nil {
			return api.Channel{}, err
		}
	}
	if err := s.validMembers(project, e.Add); err != nil {
		return api.Channel{}, err
	}
	change, err := s.store.EditChannel(e)
	if err != nil {
		return api.Channel{}, err
	}
	s.membersChanged(change)
	if e.Name != nil {
		s.channelRenamed(before, *e.Name)
	}
	s.emitChannels()
	return s.channel(e.ID)
}

// ReorderChannel sets the order c's members answer the person in. A turn
// already going round keeps the order it started with.
func (s *Service) ReorderChannel(_ context.Context, o api.ReorderChannelOptions) (api.Channel, error) {
	c, err := s.channel(o.ID)
	if err != nil {
		return api.Channel{}, err
	}
	current := make([]string, 0, len(c.Members))
	for _, m := range c.Members {
		current = append(current, m.SessionID)
	}
	if !samePeople(current, o.Members) {
		return api.Channel{}, errors.New("the new order has to name every member of the channel once")
	}
	if err := s.store.ReorderChannel(c.ID, o.Members); err != nil {
		return api.Channel{}, err
	}
	s.emitChannels()
	return s.channel(o.ID)
}

func samePeople(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// DeleteChannel removes a channel and its thread.
func (s *Service) DeleteChannel(_ context.Context, o api.ChannelIDOptions) (api.None, error) {
	if c, err := s.channel(o.ID); err == nil {
		for _, m := range c.Members {
			s.closeSeat(m.Seat)
		}
	}
	if err := s.store.DeleteChannel(o.ID); err != nil {
		return api.None{}, err
	}
	s.dropChannelWaits(o.ID)
	if s.drops != nil {
		s.drops.PurgeChannel(o.ID)
	}
	s.emitChannels()
	return api.None{}, nil
}

// Messages is a page of a channel's thread.
func (s *Service) Messages(_ context.Context, o api.ChannelMessagesOptions) ([]api.ChannelMessage, error) {
	limit := o.Limit
	if limit <= 0 {
		limit = api.ChannelPage
	}
	return s.store.Messages(o.ID, o.Before, limit)
}

// Post is the person writing in a channel.
func (s *Service) Post(_ context.Context, o api.ChannelPostOptions) (api.None, error) {
	c, err := s.channel(o.ID)
	if err != nil {
		return api.None{}, err
	}
	files, err := s.channelFiles(c.ID, o.Attachments)
	if err != nil {
		return api.None{}, err
	}
	_, err = s.post(c, api.ChannelMessage{Kind: api.MessagePost, Text: o.Text, Files: files}, 0)
	return api.None{}, err
}

// MarkRead marks a channel read for the person, up to the last message shown.
func (s *Service) MarkRead(_ context.Context, o api.MarkChannelReadOptions) (api.None, error) {
	if err := s.store.MarkPersonRead(o.ID, o.UpTo); err != nil {
		return api.None{}, err
	}
	s.emitChannels()
	return api.None{}, nil
}

// Own is the channels the calling agent is a member of.
func (s *Service) Own(_ context.Context, o api.FromOptions) ([]api.Channel, error) {
	return s.ownChannels(o.From)
}

// Send is an agent posting in one of its channels.
func (s *Service) Send(_ context.Context, o api.ChannelSendOptions) (api.ChannelPosted, error) {
	c, err := s.memberChannel(o.From, o.Channel)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	member, _, err := s.speaker(o.From)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	if err := checkText(o.Text, len(o.Files)); err != nil {
		return api.ChannelPosted{}, err
	}
	quote, err := s.quoteOf(c, o.ReplyTo)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	on, waits, err := waitTarget(c, member, o.WaitingOn)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	text := o.Text
	if waits && on != "" {
		text = addressed(c.Members, text, s.store.SessionLabel(on))
	}
	files, err := s.agentFiles(o.From, member, c.ID, o.Files)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	m := api.ChannelMessage{Author: member, AuthorLabel: s.store.SessionLabel(member), Kind: api.MessagePost, Text: text, Files: files, ReplyTo: quote}
	// Before the post lands: a reply racing it must find the wait to end.
	root := s.rootOf(o.From, c.ID, false)
	undo := s.setWait(c.ID, member, on, waits, root)
	posted, id, err := s.speak(c, m, o.From)
	if err != nil {
		undo()
		s.emitChannels()
		removeCopies(files)
		return posted, err
	}
	if waits {
		s.postWait(c.ID, member, id, text)
	}
	if waits && on == "" {
		// The post's own emit went out before the wait knew its post.
		s.emitChannels()
		s.tell(member, clipTo(firstLine(text), tellLimit))
	}
	return posted, nil
}

// quoteOf is what a reply in c to message to carries of the stored original,
// nil when to is 0, a message that answers none.
func (s *Service) quoteOf(c api.Channel, to int64) (*api.ChannelQuote, error) {
	if to == 0 {
		return nil, nil
	}
	msgs, err := s.store.Messages(c.ID, to+1, 1)
	if err != nil {
		return nil, err
	}
	if len(msgs) != 1 || msgs[0].ID != to || msgs[0].Kind != api.MessagePost && msgs[0].Kind != api.MessageHandoff {
		return nil, fmt.Errorf("message %d is no post or handoff of #%s: take the id of one from a wake, %s or what a post "+
			"answered, or write with %s", to, c.Name, ToolChannelRead, ToolChannelPost)
	}
	m := msgs[0]
	return &api.ChannelQuote{ID: m.ID, Author: m.Author, AuthorLabel: m.AuthorLabel, Text: store.QuoteText(m.Text, m.Files)}, nil
}

// Read is what the calling agent has not read in a channel, marked read, or
// with Before the page before that id, as read. A request on its way to a
// member's seat (heldAddressed) stays unread when the member's own chat reads.
func (s *Service) Read(_ context.Context, o api.ChannelReadOptions) ([]api.ChannelMessage, error) {
	c, err := s.memberChannel(o.From, o.Channel)
	if err != nil {
		return nil, err
	}
	member, seatOf, err := s.speaker(o.From)
	if err != nil {
		return nil, err
	}
	if o.Before > 0 {
		msgs, err := s.store.Messages(c.ID, o.Before, readLimit)
		msgs = slices.DeleteFunc(msgs, func(m api.ChannelMessage) bool { return m.Kind == api.MessageWorked })
		return s.asRead(o.From, msgs), err
	}
	if seatOf == "" && s.heldAddressed(c.ID, member) {
		msgs, err := s.store.Unread(c.ID, member, readLimit)
		return s.asRead(o.From, msgs), err
	}
	msgs, err := s.store.TakeUnread(c.ID, member, readLimit)
	s.emitChannels()
	return s.asRead(o.From, msgs), err
}

// asRead is msgs as the calling agent reads them: a member joining or leaving
// in words, and files pointed at copies of the caller's own, since the
// channel's lie where a confined seat cannot read them.
func (s *Service) asRead(from string, msgs []api.ChannelMessage) []api.ChannelMessage {
	for i := range s.inWords(msgs) {
		if len(msgs[i].Files) > 0 {
			msgs[i].Files = filePaths(s.seatFiles(from, msgs[i:i+1]))
		}
	}
	return msgs
}

// Handoff passes a task to a member by label, who is woken with it.
func (s *Service) Handoff(_ context.Context, o api.ChannelHandoffOptions) (api.ChannelPosted, error) {
	c, err := s.memberChannel(o.From, o.Channel)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	to := slices.IndexFunc(c.Members, func(m api.ChannelMember) bool {
		return strings.EqualFold(strings.TrimPrefix(o.To, "@"), m.Label) || m.SessionID == o.To
	})
	if to < 0 {
		return api.ChannelPosted{}, fmt.Errorf("%q is not a member of #%s", o.To, c.Name)
	}
	member, _, err := s.speaker(o.From)
	if err != nil {
		return api.ChannelPosted{}, err
	}
	m := api.ChannelMessage{Author: member, AuthorLabel: s.store.SessionLabel(member), Kind: api.MessageHandoff,
		Text: addressed(c.Members, o.Task, c.Members[to].Label), To: c.Members[to].SessionID}
	posted, _, err := s.speak(c, m, o.From)
	return posted, err
}

// addressed is task opening with "@label": the thread draws a handoff as its
// text alone, so the @ is what tells the person who took it. The opening @ is
// read the way mentioned reads it: "@Ana2" or "@Bots Engineer" does not
// already name Ana or Bots.
func addressed(members []api.ChannelMember, task, label string) string {
	if rest, ok := strings.CutPrefix(task, "@"); ok && labelAt(members, strings.ToLower(rest)) == strings.ToLower(label) {
		return task
	}
	return "@" + label + " " + task
}

func filePaths(files []api.DropAttachment) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}
