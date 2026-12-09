package library

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// botRig is a library holding gockup and postgres, postgres switched on in
// Settings for provider.
func botRig(t *testing.T, provider string) rig {
	t.Helper()
	r := newRig(t)
	writeJSON(t, filepath.Join(r.config, "lich", "library", mcpFile), map[string]any{"mcpServers": map[string]any{
		"gockup":   map[string]any{"command": "gockup", "args": []string{"mcp"}},
		"postgres": map[string]any{"command": "npx", "args": []string{"pg"}},
	}})
	if _, err := r.Set(t.Context(), api.LibrarySwitchOptions{Kind: api.LibraryMCP, Name: "postgres", Provider: provider, On: true}); err != nil {
		t.Fatal(err)
	}
	return r
}

// A bot's own servers reach each provider's session by its own route, beside
// what Settings hands every session, and never twice.
func TestDeliverBotServersEveryProvider(t *testing.T) {
	both, gockup := []string{"gockup", "postgres"}, []string{"gockup"}
	for _, tc := range []struct {
		provider        string
		mcp, bot, wrote []string
	}{
		{provider: providers.Claude, mcp: both},
		{provider: providers.Codex, mcp: both},
		{provider: providers.OpenCode, mcp: both},
		{provider: providers.OMP, bot: gockup, wrote: []string{"postgres"}},
		{provider: providers.Cursor, bot: gockup, wrote: []string{"postgres"}},
		{provider: providers.Antigravity, bot: both},
		{provider: providers.Crush, bot: crushBot(both)},
		{provider: providers.Kiro, bot: both},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			r := botRig(t, tc.provider)
			kiroAgent := writeKiroAgentFixture(t, r)
			writeCrushFixture(t, r)

			d := r.Deliver(tc.provider, "", "", both)

			if got := slices.Sorted(maps.Keys(d.MCP)); !slices.Equal(got, tc.mcp) {
				t.Errorf("MCP = %v, want %v", got, tc.mcp)
			}
			if got := slices.Sorted(maps.Keys(d.BotMCP)); !slices.Equal(got, tc.bot) {
				t.Errorf("BotMCP = %v, want %v", got, tc.bot)
			}
			if tc.wrote != nil {
				if got := serversHanded(t, r, tc.provider, d); !slices.Equal(got, tc.wrote) {
					t.Errorf("written into its config %v, want %v", got, tc.wrote)
				}
			}
			switch tc.provider {
			case providers.Crush:
				if linksFolders {
					assertCrushConfig(t, d.CrushConfig)
				} else if d.CrushConfig != "" {
					t.Errorf("Crush folder %q composed where links are not granted", d.CrushConfig)
				}
			case providers.Kiro:
				assertKiroAgent(t, kiroAgent, d.KiroAgent)
			default:
				if d.CrushConfig != "" || d.KiroAgent != "" {
					t.Errorf("Crush folder %q, Kiro agent %q handed to %s", d.CrushConfig, d.KiroAgent, tc.provider)
				}
			}
		})
	}
}

// crushBot is what a Crush bot is handed: nothing where lich composes no
// folder of links.
func crushBot(names []string) []string {
	if !linksFolders {
		return nil
	}
	return names
}

// A failure to compose Crush's folder or to write Kiro's agent hands the
// session neither, rather than a path to nothing that would cost it Crush's
// own config or start Kiro on an agent that is not there.
func TestDeliverBotServersFailureHandsNoPath(t *testing.T) {
	r := botRig(t, providers.Crush)
	if d := r.Deliver(providers.Crush, "", "", []string{"gockup"}); d.CrushConfig != "" {
		t.Errorf("Crush folder %q when `crush dirs` named none", d.CrushConfig)
	}
	writeCrushFixture(t, r)
	// A file where the built folders go: the folder cannot be made.
	if err := os.WriteFile(filepath.Join(r.config, "lich", "library", buildDir), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if d := r.Deliver(providers.Crush, "", "", []string{"gockup"}); d.CrushConfig != "" {
		t.Errorf("Crush folder %q that could not be built", d.CrushConfig)
	}

	r = botRig(t, providers.Kiro)
	if d := r.Deliver(providers.Kiro, "", "", []string{"gockup"}); d.KiroAgent != "" {
		t.Errorf("Kiro agent %q with no agent of lich's to copy", d.KiroAgent)
	}
	own := writeKiroAgentFixture(t, r)
	name := r.Deliver(providers.Kiro, "", "", []string{"gockup"}).KiroAgent
	if name == "" {
		t.Fatal("no Kiro agent written where one can be")
	}
	// A folder where the copy's temporary file goes: the copy cannot be written.
	target := filepath.Join(filepath.Dir(own), name+".json")
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	if d := r.Deliver(providers.Kiro, "", "", []string{"gockup"}); d.KiroAgent != "" {
		t.Errorf("Kiro agent %q that could not be written", d.KiroAgent)
	}
}

// A session that works for no bot is handed what Settings switched on alone.
func TestDeliverWithoutBotHandsNoBotServers(t *testing.T) {
	r := botRig(t, providers.Kiro)
	writeKiroAgentFixture(t, r)
	d := r.Deliver(providers.Kiro, "", "", nil)
	if d.BotMCP != nil || d.KiroAgent != "" {
		t.Errorf("BotMCP %v, agent %q for a session of no bot", d.BotMCP, d.KiroAgent)
	}
}

// Everywhere is set only where Settings' switch reaches a provider's sessions.
func TestBotServersEverywhere(t *testing.T) {
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			got := botRig(t, p.ID).BotServers(p.ID, "")
			want := []api.BotMCPServer{
				{Name: "gockup", Command: "gockup mcp"},
				{Name: "postgres", Command: "npx pg", Everywhere: handsEverySession(p.ID)},
			}
			if !slices.Equal(got, want) {
				t.Errorf("BotServers = %+v, want %+v", got, want)
			}
		})
	}
}

func writeKiroAgentFixture(t *testing.T, r rig) string {
	t.Helper()
	path := filepath.Join(r.home, ".kiro", "agents", providers.KiroAgentName+".json")
	writeJSON(t, path, map[string]any{"name": providers.KiroAgentName, "includeMcpJson": true, "hooks": map[string]any{"stop": []any{}}})
	return path
}

// writeCrushFixture is Crush's own global folder: a server of the person's
// and the crushrc lich's hooks live in.
// It sits where `crush dirs` says, not under ~/.config, as with an
// XDG_CONFIG_HOME of the person's own.
func writeCrushFixture(t *testing.T, r rig) {
	t.Helper()
	theirs := filepath.Join(r.home, "xdg", "crush")
	r.answers["crush dirs"] = theirs + "\n" + filepath.Join(r.home, "data") + "\n"
	writeJSON(t, filepath.Join(theirs, "crush.json"), map[string]any{"mcp": map[string]any{"mine": map[string]any{"type": "stdio", "command": "mine"}}})
	if err := os.WriteFile(filepath.Join(theirs, "crushrc"), []byte("hook add x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertCrushConfig(t *testing.T, dir string) {
	t.Helper()
	if dir == "" {
		t.Fatal("no Crush config folder")
	}
	config, err := readDoc(filepath.Join(dir, "crush.json"))
	if err != nil {
		t.Fatal(err)
	}
	servers, _ := config["mcp"].(map[string]any)
	if got := slices.Sorted(maps.Keys(servers)); !slices.Equal(got, []string{"gockup", "mine", "postgres"}) {
		t.Errorf("Crush config servers %v, want the person's beside the bot's", got)
	}
	if rc, err := os.ReadFile(filepath.Join(dir, "crushrc")); err != nil || string(rc) != "hook add x\n" {
		t.Errorf("crushrc in the composed folder = %q, %v; want the person's", rc, err)
	}
	if typ, _ := servers["gockup"].(map[string]any)["type"].(string); typ != "stdio" {
		t.Errorf("gockup's type %q, want stdio", typ)
	}
}

func assertKiroAgent(t *testing.T, own, name string) {
	t.Helper()
	if name == "" {
		t.Fatal("no Kiro agent")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(own), name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var agent map[string]any
	if err := json.Unmarshal(data, &agent); err != nil {
		t.Fatal(err)
	}
	servers, _ := agent["mcpServers"].(map[string]any)
	if agent["name"] != name || agent["hooks"] == nil || len(servers) != 2 {
		t.Errorf("agent %s: %s", name, data)
	}
}
