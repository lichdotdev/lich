package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A bot's own MCP servers (api.BotMCPServer): library servers it switched on
// for the sessions it is born in, on top of what Settings hands every session,
// by the route each provider takes for one session alone (docs/ceilings.md).

// crushConfigFile and crushMCPKey are Crush's global config document and the
// key holding its servers.
const (
	crushConfigFile = "crush.json"
	crushMCPKey     = "mcp"
)

// kiroBotAgentPrefix names the agents lich writes for a Kiro bot: its own
// agent's copy carrying the bot's servers.
const kiroBotAgentPrefix = providers.KiroAgentName + "-bot-"

// ChatOnlyMCP is whether provider takes a server for one session only in its
// chat, over ACP's session/new: its terminal reads none but its config's
// (Antigravity's mcp_config.json, oh-my-pi's and Cursor CLI's mcp.json, with
// no flag or variable that moves them; measured on agy 1.5.26, omp 19.1.1 and
// cursor-agent 2026.11.19).
func ChatOnlyMCP(provider string) bool {
	switch provider {
	case providers.Antigravity, providers.OMP, providers.Cursor:
		return true
	}
	return false
}

// NoBotMCP is whether provider takes no server of a bot's own on this
// system: Crush on Windows, whose composed config folder needs links
// (linksFolders).
func NoBotMCP(provider string) bool {
	return provider == providers.Crush && !linksFolders
}

// handsEverySession is whether Settings' switch reaches provider's sessions
// at all (Deliver); Antigravity's, Crush's and Kiro CLI's reach none yet.
func handsEverySession(provider string) bool {
	switch provider {
	case providers.Claude, providers.Codex, providers.OpenCode, providers.OMP, providers.Cursor:
		return true
	}
	return false
}

// BotServers are the library's servers as a bot on provider in profile sees
// them, Everywhere set where Settings already hands one to every session.
func (s *Service) BotServers(provider, profile string) []api.BotMCPServer {
	all, err := s.libraryServers()
	if err != nil {
		slog.Warn("library: read the MCP servers", "err", err)
	}
	if oneMCP(provider) != "" {
		profile = ""
	}
	out := []api.BotMCPServer{}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		out = append(out, api.BotMCPServer{
			Name: name, Command: all[name].commandLine(),
			Everywhere: handsEverySession(provider) && s.On(api.LibraryMCP, name, provider, profile),
		})
	}
	return out
}

// botOnly are the servers named in bot that Settings does not already hand
// provider's sessions (on), as the library keeps them.
func (s *Service) botOnly(provider string, bot []string, on map[string]Server) map[string]Server {
	if len(bot) == 0 {
		return nil
	}
	all, err := s.libraryServers()
	if err != nil {
		return nil
	}
	out := map[string]Server{}
	for _, name := range bot {
		sv, ok := all[name]
		if _, given := on[name]; ok && !(given && handsEverySession(provider)) {
			out[name] = sv
		}
	}
	return out
}

// buildCrushConfig composes the folder CRUSH_GLOBAL_CONFIG names: Crush's own
// global crush.json with servers added under its "mcp", and a link to every
// other entry of its global folder, crushrc (lich's hooks) among them, since
// the variable moves the whole folder Crush reads both from (measured on
// 0.100.0). Named by content and never rewritten, like build; "" on any
// failure, so the session keeps Crush's own folder.
func (s *Service) buildCrushConfig(servers map[string]Server) (string, error) {
	theirs, err := s.crushConfigDir()
	if err != nil {
		return "", err
	}
	config, err := readDoc(filepath.Join(theirs, crushConfigFile))
	if err != nil {
		return "", err
	}
	entries, _ := config[crushMCPKey].(map[string]any)
	if entries == nil {
		entries = map[string]any{}
	}
	for name, sv := range servers {
		entries[name] = crushServer(sv)
	}
	config[crushMCPKey] = entries
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	listing, _ := os.ReadDir(theirs)
	var names []string
	for _, e := range listing {
		if e.Name() != crushConfigFile {
			names = append(names, e.Name())
		}
	}
	lib, err := s.libraryDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(lib, buildDir, "crush-config-"+contentKey(body, names))
	err = buildOnce(dir, func(tmp string) error {
		if err := writeFile(filepath.Join(tmp, crushConfigFile), append(body, '\n')); err != nil {
			return err
		}
		for _, name := range names {
			if err := os.Symlink(filepath.Join(theirs, name), filepath.Join(tmp, name)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// crushConfigDir is the global folder Crush reads crush.json and crushrc
// from, as Crush itself names it (the first path of `crush dirs`, which
// follows XDG_CONFIG_HOME and CRUSH_GLOBAL_CONFIG; agentplugin.crushrcPath).
// It answers on stderr on 0.100.0 and on stdout on 1.2.1, so stdout is read
// first, and a line that is no path is a warning.
func (s *Service) crushConfigDir() (string, error) {
	var stderr bytes.Buffer
	out, err := s.cli(command{provider: providers.Crush, args: []string{"dirs"}, stderr: &stderr})
	if err != nil {
		return "", fmt.Errorf("%w%s", err, strings.TrimSpace(stderr.String()))
	}
	for line := range strings.Lines(string(out) + "\n" + stderr.String()) {
		if dir := strings.TrimSpace(line); filepath.IsAbs(dir) {
			return dir, nil
		}
	}
	return "", fmt.Errorf("crush dirs printed no config directory")
}

// crushServer is sv in Crush's shape, which names stdio's type.
func crushServer(sv Server) Server {
	if sv.Type == "" {
		sv.Type = sv.transport()
	}
	return sv
}

// writeKiroAgent writes, beside lich's own Kiro agent, a copy carrying
// servers under its mcpServers, which Kiro starts for the sessions spawned
// with it (`--agent`; measured on 2.21.0), and answers its name, "" on any
// failure. lich's hooks and its own registration ride the copy. Named by
// content.
func (s *Service) writeKiroAgent(servers map[string]Server) (string, error) {
	path, err := providers.KiroAgentPath()
	if err != nil {
		return "", err
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var agent map[string]any
	if err := json.Unmarshal(body, &agent); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	own, _ := agent[mcpServers].(map[string]any)
	if own == nil {
		own = map[string]any{}
	}
	for name, sv := range servers {
		own[name] = sv
	}
	agent[mcpServers] = own
	extra, err := json.Marshal(servers)
	if err != nil {
		return "", err
	}
	name := kiroBotAgentPrefix + contentKey(body, []string{string(extra)})
	agent["name"] = name
	out, err := json.MarshalIndent(agent, "", "  ")
	if err != nil {
		return "", err
	}
	target := filepath.Join(filepath.Dir(path), name+".json")
	if _, err := os.Stat(target); err == nil {
		return name, nil
	}
	if err := writeFile(target, append(out, '\n')); err != nil {
		return "", err
	}
	return name, nil
}

// contentKey names a built thing by what it holds.
func contentKey(body []byte, extra []string) string {
	h := sha256.New()
	h.Write(body)
	for _, e := range extra {
		fmt.Fprintf(h, "\n%s", e)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// buildOnce fills dir through fill on a temporary folder, once: a folder
// already there is kept, so a session keeps the one it started with.
func buildOnce(dir string, fill func(tmp string) error) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if err := fill(tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		if _, statErr := os.Stat(dir); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}
