package bots

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/profilestore"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/spawn"
	"github.com/lichdotdev/lich/internal/store"
)

// A provider, a model and an effort are a session's from its birth
// (docs/ceilings.md), so a bot changes runtime by moving to a new session born
// on them, its name, role, routines, history, channels and home with it. The
// session it leaves stays open as a plain chat, named after its provider, and
// can hand its conversation over (HandOver).

// SetRuntime moves a bot to a new session born on o's provider, model and
// effort.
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
	if kind == oldKind && o.Model == s.store.SessionModel(old) && o.Effort == s.store.SessionEffort(old) &&
		(o.Profile == "" || slugOf(o.Profile) == slugOf(current)) {
		return api.None{}, nil
	}
	label := s.store.SessionLabel(old)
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
	s.closeSeats(old)
	s.closeRoutineSeats(old)
	if err := s.store.MoveBot(old, opened.ID, kind == oldKind); err != nil {
		return api.None{}, err
	}
	s.becameBot(opened.ID, bot.Role)
	s.emitBots()
	s.emitChannels()
	return api.None{}, nil
}

// slugOf is a profile's slug with Personal spelled "".
func slugOf(profile string) string {
	if profilestore.IsPersonal(profile) {
		return ""
	}
	return profile
}

// ObserveEvent follows the profile of a bot's chat: what the bot opened (its
// channel seats and routine sessions) belongs to the profile it was born in,
// so it closes and is born again in the new one on its next wake.
func (s *Service) ObserveEvent(name string, data any) {
	moved, ok := data.(api.SessionProfile)
	if name != api.SessionProfileEvent.Name || !ok {
		return
	}
	if _, isBot, err := s.store.Bot(moved.ID); err != nil || !isBot {
		return
	}
	s.closeSeats(moved.ID)
	s.closeRoutineSeats(moved.ID)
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
		return api.None{}, s.relay.Deliver(o.ID, text)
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
	label := fmt.Sprintf("%s · %s", s.store.SessionLabel(r.SessionID), r.Name)
	opened, err := s.spawner.OpenSeatOn(context.Background(), spawn.SeatOptions{Member: r.SessionID, Label: label, Model: r.Model, Effort: r.Effort})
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
