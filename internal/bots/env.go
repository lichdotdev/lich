package bots

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/terminal"
)

// A bot's environment variables: the person writes them, the bot's agent reads
// them, and everybody else sees a name and a description (internal/botenv).

// Env is a bot's variables, never their values.
func (s *Service) Env(_ context.Context, o api.SessionIDOptions) (api.BotEnv, error) {
	id, ok, err := s.store.BotEnvID(o.ID)
	if err != nil {
		return api.BotEnv{}, err
	}
	if !ok {
		return api.BotEnv{}, fmt.Errorf("session %q is no bot", o.ID)
	}
	vars, err := s.env.List(id)
	if err != nil {
		return api.BotEnv{}, err
	}
	pending, err := s.envStale(o.ID, id)
	return api.BotEnv{SessionID: o.ID, Vars: vars, Pending: pending}, err
}

// envStale is whether a running session that serves bot was started with other
// variables than those kept under id now.
func (s *Service) envStale(bot, id string) (bool, error) {
	now, err := s.env.Environ(id)
	if err != nil {
		return false, err
	}
	sessions, err := s.store.Seats(bot)
	if err != nil {
		return false, err
	}
	routines, err := s.store.Routines()
	if err != nil {
		return false, err
	}
	for _, r := range routines {
		if r.SessionID == bot && r.Seat != "" {
			sessions = append(sessions, r.Seat)
		}
	}
	return slices.ContainsFunc(append(sessions, bot), func(session string) bool {
		given, running := s.term.BotEnvGiven(session)
		return running && given != terminal.SumEnv(now)
	}), nil
}

// SetEnv writes a variable for a bot's sessions born from now on: its chat's
// next start, its seats and its routine sessions.
func (s *Service) SetEnv(ctx context.Context, o api.SetBotEnvOptions) (api.None, error) {
	fresh, err := newID()
	if err != nil {
		return api.None{}, err
	}
	id, ok, err := s.store.EnsureBotEnvID(o.SessionID, fresh)
	if err != nil {
		return api.None{}, err
	}
	if !ok {
		return api.None{}, fmt.Errorf("session %q is no bot", o.SessionID)
	}
	if err := s.env.Set(id, o.Name, strings.TrimSpace(o.Description), o.Value); err != nil {
		return api.None{}, err
	}
	return api.None{}, s.emitEnv(ctx, o.SessionID)
}

// DeleteEnv removes a variable from a bot's sessions born from now on; one that
// runs keeps it until it ends.
func (s *Service) DeleteEnv(ctx context.Context, o api.BotEnvNameOptions) (api.None, error) {
	id, ok, err := s.store.BotEnvID(o.SessionID)
	if err != nil {
		return api.None{}, err
	}
	if !ok {
		return api.None{}, fmt.Errorf("session %q is no bot", o.SessionID)
	}
	if err := s.env.Delete(id, o.Name); err != nil {
		return api.None{}, err
	}
	return api.None{}, s.emitEnv(ctx, o.SessionID)
}

func (s *Service) emitEnv(ctx context.Context, sessionID string) error {
	s.envMu.Lock()
	defer s.envMu.Unlock()
	env, err := s.Env(ctx, api.SessionIDOptions{ID: sessionID})
	if err != nil {
		return err
	}
	s.envPending[sessionID] = env.Pending
	events.Send(s.window.Emit, api.BotEnvEvent, env)
	return nil
}

// noteEnvGiven announces a bot's variables once the start of session, or its
// end, changed whether they are pending.
func (s *Service) noteEnvGiven(session string) {
	bot, _, err := s.store.BotFor(session)
	if err != nil {
		slog.Warn("bots: read the bot of a session that started", "err", err)
		return
	}
	if bot.EnvID == "" {
		return
	}
	s.envMu.Lock()
	defer s.envMu.Unlock()
	env, err := s.Env(context.Background(), api.SessionIDOptions{ID: bot.SessionID})
	if err != nil {
		slog.Warn("bots: read a bot's variables", "err", err)
		return
	}
	if s.envPending[bot.SessionID] == env.Pending {
		return
	}
	s.envPending[bot.SessionID] = env.Pending
	events.Send(s.window.Emit, api.BotEnvEvent, env)
}

// EnvOf is the variables a session spawning now gets, as environment entries:
// its own as a bot, or its bot's as a channel seat or routine session
// (store.BotFor). None for any other, one a bot opened included.
func (s *Service) EnvOf(sessionID string) []string {
	bot, _, err := s.store.BotFor(sessionID)
	if err != nil {
		slog.Warn("bots: read the bot of a spawn", "err", err)
		return nil
	}
	env, err := s.env.Environ(bot.EnvID)
	if err != nil {
		slog.Warn("bots: a session starts without its bot's variables", "session", sessionID, "err", err)
	}
	return env
}

// envNote tells a bot which variables it has, one line each and a line break
// after them; "" for none.
func (s *Service) envNote(bot string, lang prompt.Lang) string {
	id, _, err := s.store.BotEnvID(bot)
	if err != nil {
		slog.Warn("bots: read a bot's variables", "err", err)
		return ""
	}
	vars, err := s.env.List(id)
	if err != nil {
		slog.Warn("bots: read a bot's variables", "err", err)
	}
	if len(vars) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(prompt.For(lang).BotEnv)
	for _, v := range vars {
		b.WriteString("\n- " + v.Name)
		if v.Description != "" {
			b.WriteString(": " + v.Description)
		}
	}
	return b.String() + "\n"
}

// sweepEnv erases the variables of every bot that is one no more: its role
// ended, or its session, worktree or project was deleted.
func (s *Service) sweepEnv() {
	if err := s.env.Sweep(s.store.BotEnvIDs); err != nil {
		slog.Warn("bots: erase the variables of bots that are gone", "err", err)
	}
}
