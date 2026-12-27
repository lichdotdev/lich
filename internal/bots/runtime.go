package bots

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/profilestore"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/spawn"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/terminal"
)

// A bot's model and effort change in the conversation it has (retune). A
// provider is a session's from its birth, so a bot changes provider or login by
// moving to a new session born on them, its name, role, routines, history,
// channels and home with it. The session it leaves stays open as a plain chat,
// named after its provider, and can hand its conversation over (HandOver).

// SetRuntime sets the provider, login, model and effort a bot runs on.
func (s *Service) SetRuntime(ctx context.Context, o api.SetBotRuntimeOptions) (api.None, error) {
	old := o.SessionID
	bot, ok, err := s.store.Bot(old)
	if err != nil || !ok {
		return api.None{}, errors.Join(err, fmt.Errorf("session %q is no bot", old))
	}
	if s.spawner == nil {
		return api.None{}, errors.New("no spawner to open the bot's new session with")
	}
	oldKind := s.store.SessionKind(old)
	kind := cmp.Or(o.Kind, oldKind)
	current, err := s.store.SessionProfile(old)
	if err != nil {
		return api.None{}, err
	}
	if kind == oldKind && (o.Profile == "" || slugOf(o.Profile) == slugOf(current)) {
		return api.None{}, s.retune(ctx, old, o.Model, o.Effort)
	}
	label := s.store.SessionLabel(old)
	// Closed before the relabel below, which would carry the provider's name
	// to them (Renamed); a failed move has them reborn on the next wake.
	s.closeSeats(old)
	s.closeRoutineSeats(old)
	// The bot keeps its name, which the relay addresses it by: the chat it
	// leaves takes its provider's beside it, before the new one is born.
	if err := s.relabel(ctx, old, fmt.Sprintf("%s (%s)", label, providerName(oldKind))); err != nil {
		return api.None{}, err
	}
	opened, err := s.spawner.OpenSeatOn(ctx, spawn.SeatOptions{Member: old, Label: label, Kind: kind, Model: o.Model, Effort: o.Effort, Profile: o.Profile})
	if opened.ID == "" {
		return api.None{}, errors.Join(err, s.relabel(ctx, old, label))
	}
	if err != nil {
		slog.Warn("bots: open a bot's new session", "bot", label, "err", err)
	}
	if err := s.store.MoveBot(old, opened.ID, kind == oldKind); err != nil {
		return api.None{}, err
	}
	s.becameBot(opened.ID, bot.Role)
	return api.None{}, nil
}

// retune sets a bot's model and effort in the conversation it has, "" leaving
// one as it is, and its channel seats' with it. A routine's session keeps the
// ones its routine names.
func (s *Service) retune(ctx context.Context, bot, model, effort string) error {
	wasModel, wasEffort := s.store.SessionModel(bot), s.store.SessionEffort(bot)
	if cmp.Or(model, wasModel) == wasModel && cmp.Or(effort, wasEffort) == wasEffort {
		return nil
	}
	if kind := s.store.SessionKind(bot); !providers.TakesModel(kind) {
		return fmt.Errorf("%s takes no model or effort from lich", providerName(kind))
	}
	// Refused even stopped: a terminal's resume is passed neither
	// (docs/ceilings.md), so a recorded change would name what it does not run.
	if s.store.SessionView(bot) != api.ViewChat {
		return fmt.Errorf("%q runs in a terminal, where lich cannot change its model or effort: "+
			"change them there, or switch it to GUI first", s.store.SessionLabel(bot))
	}
	err := s.spawner.Retune(ctx, bot, model, effort)
	// Read back, since a refused effort may leave the model changed, and a model
	// may change the effort.
	model, effort = s.store.SessionModel(bot), s.store.SessionEffort(bot)
	if model != wasModel || effort != wasEffort {
		s.retuneSeats(bot, model, effort)
	}
	return err
}

// retuneSeats records model and effort on every channel seat of bot, which a
// parked one reads on its next start, and changes the running chats off the
// call, each in its own conversation.
func (s *Service) retuneSeats(bot, model, effort string) {
	seats, err := s.store.Seats(bot)
	if err != nil {
		slog.Warn("bots: read a bot's seats to change their model", "err", err)
	}
	for _, seat := range seats {
		var err error
		if model != "" {
			err = s.store.SetSessionModel(seat, model)
		}
		if effort != "" {
			err = errors.Join(err, s.store.SetSessionEffort(seat, effort))
		}
		if err != nil {
			slog.Warn("bots: record a seat's model", "seat", seat, "err", err)
		}
		go s.retuneSeat(seat)
	}
}

// retuneSeat has seat's running chat take the model and effort recorded for
// it. One that refuses, as Kiro CLI does mid-turn, is asked again when its turn
// ends (retuneAfter).
func (s *Service) retuneSeat(seat string) {
	if s.store.SessionView(seat) != api.ViewChat || !s.reachable(seat) {
		return
	}
	if err := s.spawner.Retune(context.Background(), seat, s.store.SessionModel(seat), s.store.SessionEffort(seat)); err != nil {
		slog.Warn("bots: change a seat's model with its bot's", "seat", seat, "err", err)
		s.mu.Lock()
		s.retuneAfterTurn[seat] = true
		s.mu.Unlock()
	}
}

func (s *Service) retuneAfter(seat, state string) {
	if state != stateDone && state != stateInterrupted {
		return
	}
	s.mu.Lock()
	waiting := s.retuneAfterTurn[seat]
	delete(s.retuneAfterTurn, seat)
	s.mu.Unlock()
	if waiting {
		go s.retuneSeat(seat)
	}
}

// slugOf is a profile's slug with Personal spelled "".
func slugOf(profile string) string {
	if profilestore.IsPersonal(profile) {
		return ""
	}
	return profile
}

// ObserveEvent follows the profile of a bot's chat: what the bot opened (its
// channel seats and routine sessions) runs in the bot's profile, so it moves
// there too, off the event's goroutine since each move respawns a session. A
// seat whose process ends gives its channel slot back, and a start or an end
// may settle a change of the bot's variables.
func (s *Service) ObserveEvent(name string, data any) {
	if seat, ok := api.TerminalExitEvents.ID(name); ok {
		s.seatExited(seat)
		go s.noteEnvGiven(seat)
		return
	}
	// The last thing a start reports, a chat's or a terminal's.
	if agent, ok := data.(api.SessionAgent); ok {
		go s.noteEnvGiven(agent.ID)
		return
	}
	moved, ok := data.(api.SessionProfile)
	if name != api.SessionProfileEvent.Name || !ok {
		return
	}
	if _, isBot, err := s.store.Bot(moved.ID); err != nil || !isBot {
		return
	}
	go s.followProfile(moved.ID, moved.Profile)
}

// HandOver asks the chat a bot left (its Former) to write the bot a handoff
// note in its new session.
func (s *Service) HandOver(_ context.Context, o api.SessionIDOptions) (api.None, error) {
	bots, err := s.store.Bots()
	if err != nil {
		return api.None{}, err
	}
	for _, b := range bots {
		if b.Former != o.ID {
			continue
		}
		lang := s.relay.Lang()
		text := relay.Notice(relay.TopicBot, fmt.Sprintf(prompt.For(lang).BotHandOver,
			s.store.SessionLabel(b.SessionID), providerName(s.store.SessionKind(b.SessionID))))
		return api.None{}, s.relay.Deliver(o.ID, text, nil)
	}
	return api.None{}, fmt.Errorf("session %q is no chat a bot left", o.ID)
}

func (s *Service) relabel(ctx context.Context, id, label string) error {
	if _, err := s.store.RenameSession(ctx, api.LabelSessionOptions{SessionID: id, Label: label}); err != nil {
		return err
	}
	events.Send(s.window.Emit, api.SessionTitleEvent, api.SessionTitle{ID: id, Label: label})
	return nil
}

func routineLabel(bot, routine string) string {
	return fmt.Sprintf("%s · %s", bot, routine)
}

// Moved announces a bot whose rows now name session to, and the bots and
// channels that do.
func (s *Service) Moved(from, to string) {
	s.loadWaits()
	events.Send(s.window.Emit, api.BotMovedEvent, api.BotMoved{From: from, To: to})
	s.emitBots()
	s.emitChannels()
}

// Renamed carries a session's new name into the seats named after it at
// birth, its channel seats and routine sessions, and announces the channels
// again for the member's own name. A seat renamed by hand is renamed too.
func (s *Service) Renamed(id, label string) {
	ctx := context.Background()
	chans, err := s.store.Channels()
	if err != nil {
		slog.Warn("bots: read channels to rename seats", "err", err)
	}
	member := false
	for _, c := range chans {
		for _, m := range c.Members {
			if m.SessionID != id {
				continue
			}
			member = true
			if m.Seat != "" {
				s.renameSeat(ctx, m.Seat, seatLabel(label, c.Name))
			}
		}
	}
	routines, err := s.store.Routines()
	if err != nil {
		slog.Warn("bots: read routines to rename their sessions", "err", err)
	}
	for _, r := range routines {
		if r.SessionID == id && r.Seat != "" {
			s.renameSeat(ctx, r.Seat, routineLabel(label, r.Name))
		}
	}
	if member {
		s.emitChannels()
	}
	if _, isBot, err := s.store.Bot(id); err != nil {
		slog.Warn("bots: read a renamed session's bot", "err", err)
	} else if isBot {
		s.emitBots()
	}
}

// renameSeat goes through the store, whose rename hook tells the windows.
func (s *Service) renameSeat(ctx context.Context, seat, label string) {
	if _, err := s.store.RenameSession(ctx, api.LabelSessionOptions{SessionID: seat, Label: label}); err != nil {
		slog.Warn("bots: rename a seat", "seat", seat, "err", err)
	}
}

func providerName(kind string) string {
	for _, p := range providers.Registry {
		if p.ID == kind {
			return p.Name
		}
	}
	return kind
}

// bornOn refuses a model or an effort kind cannot be born on, which its
// session would drop in silence.
func bornOn(kind, model, effort string) error {
	if model != "" && !providers.TakesModel(kind) {
		return fmt.Errorf("%s cannot be started on a model lich names: leave the model out", providerName(kind))
	}
	if effort != "" && !providers.TakesEffort(kind) {
		return fmt.Errorf("%s cannot be started on a reasoning effort lich names: leave the effort out", providerName(kind))
	}
	return nil
}

// ownChat is whether r runs in a session of its own: it names a model or an
// effort its bot's session was not born on.
func ownChat(r api.Routine) bool {
	return r.Model != "" || r.Effort != ""
}

// routineChat is the running session r is delivered to: its bot's, or its own,
// opened on r's model and effort or restarted for this run.
func (s *Service) routineChat(r store.StoredRoutine) (string, error) {
	if !ownChat(r.Routine) {
		return r.SessionID, nil
	}
	if r.Seat != "" && s.reachable(r.Seat) {
		return r.Seat, nil
	}
	if s.spawner == nil {
		return "", errors.New("no spawner to open the routine's session with")
	}
	if r.Seat != "" {
		err := s.spawner.Restart(context.Background(), r.Seat)
		if err == nil {
			return r.Seat, nil
		}
		slog.Warn("bots: restart a routine's session", "routine", r.Name, "err", err)
	}
	label := routineLabel(s.store.SessionLabel(r.SessionID), r.Name)
	opened, err := s.spawner.OpenLeanSeat(context.Background(), spawn.SeatOptions{Member: r.SessionID, Label: label, Model: r.Model, Effort: r.Effort})
	if opened.ID == "" {
		return "", err
	}
	if err != nil {
		slog.Warn("bots: open a routine's session", "routine", r.Name, "err", err)
	}
	if err := s.store.SetRoutineSeat(r.ID, opened.ID); err != nil {
		return "", err
	}
	s.emitBots()
	return opened.ID, nil
}

// followProfile moves the channel seats and routine sessions of bot into
// profile (followSeat).
func (s *Service) followProfile(bot, profile string) {
	seats, err := s.store.Seats(bot)
	if err != nil {
		slog.Warn("bots: read a bot's seats to move them", "err", err)
	}
	routines, err := s.store.Routines()
	if err != nil {
		slog.Warn("bots: read routines to move their sessions", "err", err)
	}
	for _, r := range routines {
		if r.SessionID == bot && r.Seat != "" {
			seats = append(seats, r.Seat)
		}
	}
	for _, seat := range seats {
		s.followSeat(seat, profile)
	}
}

// followSeat moves seat into profile on its own conversation (Continue in). A
// seat with no conversation yet closes instead, to be born in profile on its
// next wake with nothing lost; one mid-turn moves when that turn ends
// (followAfter). Any other refusal, such as a conversation its provider cannot
// move, leaves it where it is: born again it would lose its conversation.
func (s *Service) followSeat(seat, profile string) {
	if now, err := s.store.SessionProfile(seat); err == nil && slugOf(now) == slugOf(profile) {
		return
	}
	_, err := s.term.ContinueIn(context.Background(), api.ContinueInOptions{ID: seat, Profile: profile})
	switch {
	case err == nil:
	case errors.Is(err, terminal.ErrNoConversation):
		s.dropSeat(seat)
	case errors.Is(err, terminal.ErrMidTurn):
		s.mu.Lock()
		s.followAfterTurn[seat] = profile
		s.mu.Unlock()
	default:
		slog.Warn("bots: move a seat with its bot's profile", "seat", seat, "profile", profile, "err", err)
	}
}

// followAfter moves a seat its bot left behind mid-turn, now that turn ended.
func (s *Service) followAfter(seat, state string) {
	if state != stateDone && state != stateInterrupted {
		return
	}
	s.mu.Lock()
	profile, ok := s.followAfterTurn[seat]
	delete(s.followAfterTurn, seat)
	s.mu.Unlock()
	if ok {
		go s.followSeat(seat, profile)
	}
}

// dropSeat closes seat and forgets it in its channel or routine, whose next
// wake opens another.
func (s *Service) dropSeat(seat string) {
	s.closeSeat(seat)
	if channelID, member, ok, err := s.store.SeatOf(seat); err == nil && ok {
		if err := s.store.SetSeat(channelID, member, ""); err != nil {
			slog.Warn("bots: forget a seat", "err", err)
		}
		s.emitChannels()
	}
	routines, err := s.store.Routines()
	if err != nil {
		slog.Warn("bots: read routines to forget a session", "err", err)
	}
	for _, r := range routines {
		if r.Seat == seat {
			if err := s.store.SetRoutineSeat(r.ID, ""); err != nil {
				slog.Warn("bots: forget a routine's session", "routine", r.Name, "err", err)
			}
		}
	}
}

// closeRoutineSeats parks the sessions bot's routines run in.
func (s *Service) closeRoutineSeats(bot string) {
	routines, err := s.store.Routines()
	if err != nil {
		slog.Warn("bots: read routines to close their sessions", "err", err)
		return
	}
	for _, r := range routines {
		if r.SessionID != bot || r.Seat == "" {
			continue
		}
		s.closeSeat(r.Seat)
		if err := s.store.SetRoutineSeat(r.ID, ""); err != nil {
			slog.Warn("bots: forget a routine's session", "routine", r.Name, "err", err)
		}
	}
}

// CreateOwn opens a new bot in the project of the calling agent's session:
// its own session, named at birth, with the role, look and instructions given.
func (s *Service) CreateOwn(ctx context.Context, o api.CreateBotOptions) (api.CreatedBot, error) {
	o.Name, o.Role = strings.TrimSpace(o.Name), strings.TrimSpace(o.Role)
	if o.Name == "" || o.Role == "" {
		return api.CreatedBot{}, errors.New("a bot needs a name and a role")
	}
	if err := validRole(o.Role); err != nil {
		return api.CreatedBot{}, err
	}
	if o.Look != "" && !slices.Contains(api.Looks, o.Look) {
		return api.CreatedBot{}, fmt.Errorf("no look %q: one of %s", o.Look, strings.Join(api.Looks, ", "))
	}
	if _, ok := s.store.SessionProject(o.From); !ok {
		return api.CreatedBot{}, fmt.Errorf("no session %q", o.From)
	}
	if s.spawner == nil {
		return api.CreatedBot{}, errors.New("no spawner to open the bot's session with")
	}
	kind := cmp.Or(o.Kind, s.store.SessionKind(o.From))
	if err := bornOn(kind, o.Model, o.Effort); err != nil {
		return api.CreatedBot{}, err
	}
	opened, err := s.spawner.OpenBot(ctx, spawn.SeatOptions{Member: o.From, Label: o.Name, Kind: o.Kind, Model: o.Model, Effort: o.Effort})
	if opened.ID == "" {
		return api.CreatedBot{}, err
	}
	if err != nil {
		slog.Warn("bots: open a new bot's session", "bot", o.Name, "err", err)
	}
	// The session stays open whatever fails after it, as in the window.
	if err := s.setUp(opened.ID, o.Role, o.Look, o.Instructions); err != nil {
		return api.CreatedBot{}, err
	}
	return api.CreatedBot{ID: opened.ID, Label: opened.Label}, nil
}

// SetUp is the window's half of CreateOwn: the session it just opened becomes
// a bot, its instructions on disk before the agent can read them.
func (s *Service) SetUp(_ context.Context, o api.SetUpBotOptions) (api.None, error) {
	if strings.TrimSpace(o.Role) == "" {
		return api.None{}, errors.New("a bot needs a role")
	}
	if o.Look != "" && !slices.Contains(api.Looks, o.Look) {
		return api.None{}, fmt.Errorf("no look %q: one of %s", o.Look, strings.Join(api.Looks, ", "))
	}
	return api.None{}, s.setUp(o.SessionID, strings.TrimSpace(o.Role), o.Look, o.Instructions)
}

func (s *Service) setUp(id, role, look, instructions string) error {
	furnish := func(id string) error { return s.furnish(id, role, instructions) }
	if err := s.giveRole(id, role, furnish); err != nil {
		return fmt.Errorf("session %q is open but is no bot: %w", id, err)
	}
	if look != "" {
		if err := s.store.SetBotLook(id, look); err != nil {
			return fmt.Errorf("bot %q is open but its look was not set: %w", id, err)
		}
		s.emitBots()
	}
	// Again for a retry: a bot already, whose first try may have stopped short.
	if err := furnish(id); err != nil {
		return fmt.Errorf("bot %q is open but its instructions were not written: %w", id, err)
	}
	return nil
}

// furnish gives the bot id a home of its own, unless it has one, and its
// instructions, unless that file is there: it overwrites nothing.
func (s *Service) furnish(id, role, instructions string) error {
	if err := s.pickNewHome(id); err != nil || instructions == "" {
		return err
	}
	text := "# " + role + "\n\n" + strings.TrimSpace(instructions) + "\n"
	return writeIfMissing(filepath.Join(s.homeOf(id), instructionsFile), text)
}

// CheckEvents says before a bot is made what would fail its event routines:
// a forge with no such event, no remote, no account.
func (s *Service) CheckEvents(_ context.Context, o api.CheckBotEventsOptions) (api.None, error) {
	if s.forge == nil {
		return api.None{}, nil
	}
	for _, event := range o.Events {
		if err := s.forge.EventSupported(o.Path, event); err != nil {
			return api.None{}, err
		}
		if _, err := s.forge.Events(o.Path, event); err != nil {
			return api.None{}, err
		}
	}
	return api.None{}, nil
}
