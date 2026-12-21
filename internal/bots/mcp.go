package bots

import (
	"context"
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

// botMCP is the MCP part of the Bot tab's settings for bot id: the library's servers
// as it has them, and where its provider takes none of them.
func (s *Service) botMCP(id string, out *api.BotFiles) {
	kind := s.store.SessionKind(id)
	out.MCP = s.botServers(id, kind)
	out.MCPChatOnly, out.MCPNone = library.ChatOnlyMCP(kind), library.NoBotMCP(kind)
}

// botServers are the library's servers as bot id, on provider kind, has them.
func (s *Service) botServers(id, kind string) []api.BotMCPServer {
	if s.library == nil {
		return []api.BotMCPServer{}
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
	return servers
}

// SetMCP switches one of the library's MCP servers for a bot's sessions born
// from now on: its chat's next start, its seats and its routine sessions.
func (s *Service) SetMCP(_ context.Context, o api.SetBotMCPOptions) (api.None, error) {
	_, ok, err := s.store.Bot(o.SessionID)
	if err != nil {
		return api.None{}, err
	}
	if !ok {
		return api.None{}, fmt.Errorf("session %q is no bot", o.SessionID)
	}
	if !s.inLibrary(o.SessionID, o.Name) {
		return api.None{}, fmt.Errorf("lich's library holds no MCP server %q", o.Name)
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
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

// inLibrary is whether name is one of the library's servers, as the bot's
// Files lists them.
func (s *Service) inLibrary(id, name string) bool {
	servers := s.botServers(id, s.store.SessionKind(id))
	return slices.ContainsFunc(servers, func(sv api.BotMCPServer) bool { return sv.Name == name })
}
