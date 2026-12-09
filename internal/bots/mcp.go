package bots

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/profilestore"
)

// Library is lich's library of MCP servers (internal/library), which a bot
// switches on for itself on top of what Settings hands every session.
type Library interface {
	BotServers(provider, profile string) []api.BotMCPServer
}

// SetLibrary wires the library the Bot tab lists. Startup wiring.
func (s *Service) SetLibrary(l Library) {
	s.library = l
}

// botServers are the library's servers as bot id has them, and whether its
// provider takes them only in a chat.
func (s *Service) botServers(id string) ([]api.BotMCPServer, bool) {
	kind := s.store.SessionKind(id)
	chatOnly := library.ChatOnlyMCP(kind)
	if s.library == nil {
		return []api.BotMCPServer{}, chatOnly
	}
	profile, err := s.store.SessionProfile(id)
	if err != nil {
		slog.Warn("bots: read a bot's profile", "err", err)
	}
	if profile == profilestore.Personal {
		profile = ""
	}
	on, err := s.store.BotMCP(id)
	if err != nil {
		slog.Warn("bots: read a bot's MCP servers", "err", err)
	}
	servers := s.library.BotServers(kind, profile)
	for i := range servers {
		servers[i].On = servers[i].Everywhere || slices.Contains(on, servers[i].Name)
	}
	return servers, chatOnly
}

// SetMCP switches one of the library's MCP servers for a bot's sessions born
// from now on: its chat's next start, its seats and its routine sessions.
func (s *Service) SetMCP(_ context.Context, o api.SetBotMCPOptions) (api.None, error) {
	if _, ok, err := s.store.Bot(o.SessionID); err != nil || !ok {
		return api.None{}, errors.Join(err, fmt.Errorf("session %q is no bot", o.SessionID))
	}
	names, err := s.store.BotMCP(o.SessionID)
	if err != nil {
		return api.None{}, err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == o.Name })
	if o.On {
		names = append(names, o.Name)
		slices.Sort(names)
	}
	return api.None{}, s.store.SetBotMCP(o.SessionID, names)
}

// MCPOf are the library servers switched on by the bot session sessionID
// works for (botOf), none for a session that works for no bot.
func (s *Service) MCPOf(sessionID string) []string {
	b, ok := s.botOf(sessionID)
	if !ok {
		return nil
	}
	names, err := s.store.BotMCP(b.SessionID)
	if err != nil {
		slog.Warn("bots: read a bot's MCP servers", "err", err)
	}
	return names
}
