//go:build !windows

package terminal

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/subagent"
)

// leanSpawn is the argv and environment one spawn of kind in cwd runs with,
// its session lean or not, for a person with cardSetup's setup who picked
// every item for their subagent cards.
func leanSpawn(t *testing.T, kind, cwd string, lean bool) ptySpec {
	t.Helper()
	picks := cardPicks{kind: {"mcp:ai-memory", "mcp:github", "plugin:ponytail@ponytail", api.SubagentAlsoMemory}}
	cards := subagent.NewCards(picks, cardSetup{}, nil)
	svc := New(stubBins{lean: lean}, nil, events.New())
	svc.SetCards(cards.Card)
	svc.SetSeatCard(cards.Seat)
	svc.mu.Lock()
	defer svc.mu.Unlock()
	l, err := svc.prepareSpawnLocked(api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: cwd, Kind: kind}, "", "", false, false, ptyArgs)
	if err != nil {
		t.Fatalf("prepare %s: %v", kind, err)
	}
	return l.spec
}

// spawnEnv is env without the coordinates each Service draws for itself.
func spawnEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(e string) bool {
		return strings.HasPrefix(e, "LICH_PORT=") || strings.HasPrefix(e, "LICH_TOKEN=")
	})
}

// A lean session leaves out the person's own servers, plugins and memory by
// every route its provider takes, whatever the subagent cards pick, keeps the
// library's, and a session that is not lean starts exactly as before.
func TestLeanSessionLeavesOutThePersonsSetup(t *testing.T) {
	withClaudePlugin(t, "0.23.0")
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			cwd := t.TempDir()
			plain, lean := leanSpawn(t, p.ID, cwd, false), leanSpawn(t, p.ID, cwd, true)
			args := strings.Join(lean.args, "\n")
			switch p.ID {
			case providers.Claude:
				settings := lean.args[slices.Index(lean.args, claudeSettingsFlag)+1]
				if !slices.Contains(lean.args, claudeStrictMCPFlag) || !slices.Contains(lean.env, claudeDisableMemoryVar+"=1") ||
					!strings.Contains(settings, `"ai-memory"`) || !strings.Contains(settings, `"ponytail@ponytail":false`) || strings.Contains(settings, "github") {
					t.Errorf("args %v; want strict MCP, ai-memory denied, ponytail off, github kept and memory off", lean.args)
				}
				if !slices.ContainsFunc(lean.args, func(a string) bool {
					return strings.HasPrefix(a, pluginDirFlag) && strings.HasSuffix(a, filepath.Join("releases", "0.23.0"))
				}) {
					t.Errorf("args %v, want lich's plugin on --plugin-dir", lean.args)
				}
				if strings.Contains(settings, `"lich`) {
					t.Errorf("settings %s turn lich's own plugin off", settings)
				}
			case providers.Codex:
				if !strings.Contains(args, "mcp_servers.ai-memory.enabled=false") || !strings.Contains(args, codexNoMemories) ||
					strings.Contains(args, "mcp_servers.github.enabled=false") {
					t.Errorf("args %v, want ai-memory and memories off, the library's github left on", lean.args)
				}
			case providers.OpenCode:
				config := map[string]any{}
				_ = json.Unmarshal([]byte(lastEnvValue(lean.env, opencodeConfigContentVar)), &config)
				servers, _ := config[opencodeMCPKey].(map[string]any)
				memory, _ := servers["ai-memory"].(map[string]any)
				if memory["enabled"] != false || servers["github"] != nil || !slices.Contains(lean.env, opencodeDisableClaudeVar+"=1") {
					t.Errorf("inline servers %v; want ai-memory off, github untouched and Claude Code's setup off", servers)
				}
			case providers.OMP:
				for _, flag := range ompAlsoFlags {
					if !slices.Contains(lean.args, flag) {
						t.Errorf("args %v, want %s", lean.args, flag)
					}
				}
			default:
				if !slices.Equal(plain.args, lean.args) || !slices.Equal(spawnEnv(plain.env), spawnEnv(lean.env)) {
					t.Errorf("a lean %s spawn changed:\nargs %q\nplain %q", p.ID, lean.args, plain.args)
				}
			}
			plainArgs := strings.Join(plain.args, " ")
			if strings.Contains(plainArgs, claudeStrictMCPFlag) || strings.Contains(plainArgs, ".enabled=false") || strings.Contains(plainArgs, "--no-") ||
				slices.Contains(plain.env, claudeDisableMemoryVar+"=1") {
				t.Errorf("a session that is not lean was started lean: %v", plain.args)
			}
		})
	}
}

// A chat takes the flags too: Claude Code's before the variadic --mcp-config,
// Codex's before app-server.
func TestLeanChatArgsKeepTheirPlace(t *testing.T) {
	card := subagent.Card{Lean: true, Brought: []string{}, Left: []api.SubagentCardItem{{ID: "mcp:gmail", Kind: api.SubagentBringMCP, Name: "gmail"}}}
	none := library.Delivery{}
	claude := chatArgs(spawnArgs{kind: providers.Claude, lichBin: "/usr/bin/lich", lang: prompt.English, lean: leanArgs(providers.Claude, card, none)}, ChatLaunch{})
	strict, mcp := slices.Index(claude, claudeStrictMCPFlag), slices.Index(claude, claudeMCPFlag)
	if strict < 0 || mcp < strict || mcp != len(claude)-2 {
		t.Errorf("args %v, want --strict-mcp-config before a last --mcp-config", claude)
	}
	codex := chatArgs(spawnArgs{kind: providers.Codex, lang: prompt.English, lean: leanArgs(providers.Codex, card, none)}, ChatLaunch{})
	if codex[len(codex)-1] != codexAppServerSubcmd || !slices.Contains(codex, "mcp_servers.gmail.enabled=false") {
		t.Errorf("args %v, want the overrides before app-server", codex)
	}
}
