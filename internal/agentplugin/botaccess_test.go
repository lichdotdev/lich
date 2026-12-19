package agentplugin

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/shquote"
)

// preBotAccessRelease ships no bot-access.sh: an install of it that asked for
// the script would 404.
const preBotAccessRelease = "0.24.0"

// The harnesses lich registers by files ask /bot-access from BotAccessRelease
// on, on every tool, since the script tells shell and MCP tools apart
// (docs/hooks/bot-access.md, Registration lich writes).
func TestBotAccessRegisteredFromItsRelease(t *testing.T) {
	cases := []struct {
		provider   string
		registered func(version string) bool
	}{
		{providers.Kiro, func(version string) bool {
			hooks := decodeKiroAgent(t, version, "/opt/lich/hooks")["hooks"].(map[string]any)
			for _, entry := range hooks["preToolUse"].([]any) {
				e := entry.(map[string]any)
				if e["command"] == kiroCommand("/opt/lich/hooks", botAccessScript, providers.Kiro) && e["matcher"] == "*" {
					return slices.Contains(kiroScripts(version), botAccessScript)
				}
			}
			return false
		}},
		{providers.Crush, func(version string) bool {
			command := shquote.Quote(shquote.Quote(filepath.Join("/opt/lich/hooks", "bot-access.sh")) + " crush")
			want := "hook add PreToolUse --name lich-bot-access --command " + command + " --timeout 10"
			return strings.Contains(crushrcBlock(version, "", "/opt/lich/hooks", ""), want)
		}},
		{providers.Antigravity, func(version string) bool {
			return slices.Contains(antigravityScriptsFor(version), botAccessScript)
		}},
	}
	for _, c := range cases {
		for version, want := range map[string]bool{BotAccessRelease: true, preBotAccessRelease: false} {
			if got := c.registered(version); got != want {
				t.Errorf("%s at %s: bot-access registered %v, want %v", c.provider, version, got, want)
			}
		}
	}
}

func TestHoldsBotAccess(t *testing.T) {
	for version, want := range map[string]bool{"": false, preBotAccessRelease: false, BotAccessRelease: true, "0.25.3": true} {
		if got := HoldsBotAccess(version); got != want {
			t.Errorf("HoldsBotAccess(%q) = %v, want %v", version, got, want)
		}
	}
}
