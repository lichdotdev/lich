package terminal

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"sort"

	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/providers"
)

// How a session is handed the items lich's library has on for its provider
// (internal/library): the routes are the ones the plugin takes (plugin.go),
// and the MCP servers ride beside lich's own on the providers that take one
// at spawn.

// Librarian works out what a spawn is handed from the library.
type Librarian interface {
	Deliver(provider, profile, profileDir string, bot []string) library.Delivery
}

// SetLibrary wires the library spawns read. Startup wiring, before any spawn.
func (s *Service) SetLibrary(l Librarian) { s.library = l }

// SetBotMCP wires the library servers the bot a spawning session works for
// switched on (bots.Service.MCPOf). Startup wiring, before any spawn.
func (s *Service) SetBotMCP(fn func(sessionID string) []string) { s.botMCP = fn }

// libraryFor is what session id's spawn of kind in profile is handed,
// nothing without a library.
func (s *Service) libraryFor(id, kind, profile, profileDir string) library.Delivery {
	if s.library == nil || !providers.Known(kind) {
		return library.Delivery{}
	}
	var bot []string
	if s.botMCP != nil {
		bot = s.botMCP(id)
	}
	return s.library.Deliver(kind, profile, profileDir, bot)
}

const ompConfigFlag = "--config"

// librarySkillArgs are the arguments that load the library's skills: a second
// plugin folder for Claude Code and Cursor CLI, an overlay for oh-my-pi.
func librarySkillArgs(kind string, lib library.Delivery) []string {
	switch kind {
	case providers.Claude, providers.Cursor:
		if lib.PluginDir != "" {
			return []string{pluginDirFlag + lib.PluginDir}
		}
	case providers.OMP:
		if lib.OMPConfig != "" {
			return []string{ompConfigFlag, lib.OMPConfig}
		}
	}
	return nil
}

// crushSkillsVar replaces Crush's whole global skill search, so the folder it
// names holds Crush's own skills beside the library's (library.buildCrush).
// crushConfigVar moves the folder Crush reads crush.json and crushrc from, to
// one holding a bot's servers beside the person's (library.buildCrushConfig).
const (
	crushSkillsVar = "CRUSH_SKILLS_DIR"
	crushConfigVar = "CRUSH_GLOBAL_CONFIG"
)

// libraryEnv hands opencode the skills folder and servers through its inline
// config, and Crush its composed skills and config folders.
func libraryEnv(env []string, kind string, lib library.Delivery) []string {
	switch kind {
	case providers.Crush:
		if lib.CrushSkills != "" {
			env = append(env, crushSkillsVar+"="+lib.CrushSkills)
		}
		if lib.CrushConfig != "" {
			env = append(env, crushConfigVar+"="+lib.CrushConfig)
		}
	case providers.OpenCode:
		if lib.SkillsDir == "" && len(lib.MCP) == 0 {
			return env
		}
		extended, err := extendInlineConfig(env, opencodeConfigContentVar, func(config map[string]any) error {
			if lib.SkillsDir != "" {
				skills, err := objectAt(config, "skills")
				if err != nil {
					return err
				}
				paths, _ := skills["paths"].([]any)
				skills["paths"] = append(paths, lib.SkillsDir)
			}
			if len(lib.MCP) == 0 {
				return nil
			}
			servers, err := objectAt(config, opencodeMCPKey)
			if err == nil {
				for name, sv := range lib.MCP {
					servers[name] = opencodeServer(sv)
				}
			}
			return err
		})
		if err != nil {
			slog.Warn("library skipped", "provider", kind, "err", err)
			return env
		}
		return extended
	}
	return env
}

// opencodeServer is a library server in opencode's own shape.
func opencodeServer(sv library.Server) map[string]any {
	if sv.URL != "" {
		return map[string]any{"type": "remote", "url": sv.URL}
	}
	out := map[string]any{"type": "local", "command": append([]string{sv.Command}, sv.Args...)}
	if len(sv.Env) > 0 {
		out["environment"] = sv.Env
	}
	return out
}

// codexKey is a server name Codex's -c dotted path takes as written.
var codexKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// libraryMCPArgs adds the library's servers to mcp, the arguments that hand
// lich's own: one more JSON document on Claude Code's --mcp-config, -c
// overrides on Codex's. A name Codex's dotted path cannot carry is left out.
func libraryMCPArgs(kind string, mcp []string, servers map[string]library.Server) []string {
	if len(servers) == 0 {
		return mcp
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	switch kind {
	case providers.Claude:
		doc := map[string]any{}
		for _, name := range names {
			sv := servers[name]
			if sv.URL != "" && sv.Type == "" {
				sv.Type = "http"
			}
			doc[name] = sv
		}
		raw, err := json.Marshal(map[string]any{"mcpServers": doc})
		if err != nil {
			return mcp
		}
		if len(mcp) == 0 {
			return []string{claudeMCPFlag, string(raw)}
		}
		return append(mcp, string(raw))
	case providers.Codex:
		for _, name := range names {
			if !codexKey.MatchString(name) {
				slog.Warn("library: an MCP server name Codex cannot take", "name", name)
				continue
			}
			mcp = append(mcp, codexServerArgs(name, servers[name])...)
		}
	}
	return mcp
}

// codexServerArgs are the -c overrides of one server in Codex's mcp_servers
// table.
func codexServerArgs(name string, sv library.Server) []string {
	key := "mcp_servers." + name
	if sv.URL != "" {
		return []string{codexConfigFlag, fmt.Sprintf("%s.url=%q", key, sv.URL)}
	}
	args, _ := json.Marshal(sv.Args)
	out := []string{
		codexConfigFlag, fmt.Sprintf("%s.command=%q", key, sv.Command),
		codexConfigFlag, fmt.Sprintf("%s.args=%s", key, args),
	}
	for k, v := range sv.Env {
		if codexKey.MatchString(k) {
			out = append(out, codexConfigFlag, fmt.Sprintf("%s.env.%s=%q", key, k, v))
		}
	}
	return out
}

// libraryAgent is the Kiro agent a spawn runs: the one holding its bot's
// servers when the library wrote one, else lich's own.
func libraryAgent(kind string, lib library.Delivery) string {
	if lib.KiroAgent != "" {
		return lib.KiroAgent
	}
	return kiroPluginAgent(kind)
}

// acpServers are a bot's own servers in the shape ACP's session/new and
// session/load take, for the chats that hand them over the protocol
// (ChatProcess.MCP; chat.acpTakes keeps a remote one only where the agent
// takes its transport).
func acpServers(servers map[string]library.Server) []ACPServer {
	out := make([]ACPServer, 0, len(servers))
	for _, name := range slices.Sorted(maps.Keys(servers)) {
		sv := servers[name]
		if sv.URL != "" {
			typ := sv.Type
			if typ == "" || typ == "stdio" {
				typ = "http"
			}
			out = append(out, ACPServer{Type: typ, Name: name, URL: sv.URL})
			continue
		}
		var env []ACPPair
		for _, k := range slices.Sorted(maps.Keys(sv.Env)) {
			env = append(env, ACPPair{Name: k, Value: sv.Env[k]})
		}
		out = append(out, ACPServer{Name: name, Command: sv.Command, Args: sv.Args, Env: env})
	}
	return out
}

// ACPServer is one MCP server as ACP names it: stdio by Command, else Type
// ("http" or "sse") at URL.
type ACPServer struct {
	Type, Name, Command, URL string
	Args                     []string
	Env, Headers             []ACPPair
}

// MarshalJSON writes the shape ACP's schema requires of each transport, every
// list present even when empty, keys in alphabetical order.
func (sv ACPServer) MarshalJSON() ([]byte, error) {
	if sv.Type != "" {
		return json.Marshal(struct {
			Headers []ACPPair `json:"headers"`
			Name    string    `json:"name"`
			Type    string    `json:"type"`
			URL     string    `json:"url"`
		}{listed(sv.Headers), sv.Name, sv.Type, sv.URL})
	}
	return json.Marshal(struct {
		Args    []string  `json:"args"`
		Command string    `json:"command"`
		Env     []ACPPair `json:"env"`
		Name    string    `json:"name"`
	}{listed(sv.Args), sv.Command, listed(sv.Env), sv.Name})
}

// listed is list, empty rather than null when it holds nothing.
func listed[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// ACPPair is an environment variable or a header, as ACP lists them.
type ACPPair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
