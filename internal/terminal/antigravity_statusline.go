package terminal

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/lichdotdev/lich/internal/providers"
)

const antigravitySettingsFlag = "--settings"

type antigravityStatusLineBlock struct {
	Type             string `json:"type"`
	Command          string `json:"command"`
	Padding          int    `json:"padding,omitempty"`
	Enabled          *bool  `json:"enabled,omitempty"`
	StackWithDefault *bool  `json:"stack_with_default,omitempty"`
}

// antigravityStatusLineArgs returns the per-session `--settings` override that
// wires lich's statusLine collector into Antigravity without touching settings.json.
//
// When the person's settings.json carries a `sharedServer` other than off, it pins
// it off: 1.6.0 then attaches every terminal to one server that outlives the card
// that started it. A key is sent only where the file already has it, because an agy
// that does not know a key refuses the whole `--settings` (measured on 1.6.0 with an
// unknown key, and on 1.5.15 with a plugin key), and one that wrote it knows it.
func antigravityStatusLineArgs(kind, lichBin, profileDir string) []string {
	if kind != providers.Antigravity || lichBin == "" {
		return nil
	}
	home := userHome()
	if profileDir != "" {
		home = profileDir
	}
	user, _ := readAntigravityUserStatusLine(home)
	stack := true
	if user.StackWithDefault != nil {
		stack = *user.StackWithDefault
	}
	payload := map[string]any{
		"statusLine": map[string]any{
			"type":               "command",
			"command":            antigravityStatusLineCommand(lichBin),
			"padding":            user.Padding,
			"stack_with_default": stack,
		},
	}
	if antigravitySharesServer(home) {
		payload["sharedServer"] = "off"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return []string{antigravitySettingsFlag, string(raw)}
}

// antigravitySharesServer reports whether the settings under home turn the
// shared server on (`attach` or `auto-start`).
func antigravitySharesServer(home string) bool {
	data, err := os.ReadFile(filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"))
	if err != nil {
		return false
	}
	var doc struct {
		SharedServer *string `json:"sharedServer"`
	}
	return json.Unmarshal(data, &doc) == nil && doc.SharedServer != nil && *doc.SharedServer != "off"
}

// antigravityStatusLineEnv forwards the user's configured statusLine command so
// lich's collector keeps rendering it instead of replacing it.
func antigravityStatusLineEnv(env []string, kind, lichBin, profileDir string) []string {
	if kind != providers.Antigravity || lichBin == "" {
		return env
	}
	home := userHome()
	if profileDir != "" {
		home = profileDir
	}
	if user, ok := readAntigravityUserStatusLine(home); ok {
		env = append(env, providers.AntigravityUserStatusLineEnv+"="+user.Command)
	}
	return env
}

func readAntigravityUserStatusLine(home string) (antigravityStatusLineBlock, bool) {
	if home == "" {
		return antigravityStatusLineBlock{}, false
	}
	data, err := os.ReadFile(filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"))
	if err != nil {
		return antigravityStatusLineBlock{}, false
	}
	var doc struct {
		StatusLine json.RawMessage `json:"statusLine"`
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.StatusLine) == 0 {
		return antigravityStatusLineBlock{}, false
	}
	var sl antigravityStatusLineBlock
	if json.Unmarshal(doc.StatusLine, &sl) != nil {
		return antigravityStatusLineBlock{}, false
	}
	if sl.Enabled != nil && !*sl.Enabled {
		return antigravityStatusLineBlock{}, false
	}
	if (sl.Type != "" && sl.Type != "command") || sl.Command == "" {
		return antigravityStatusLineBlock{}, false
	}
	return sl, true
}
