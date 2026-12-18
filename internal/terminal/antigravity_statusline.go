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
// It also pins `sharedServer` to off: 1.6.0 lets the person's own settings attach
// every terminal to one server that outlives the card that started it. It is a key,
// not `--no-server`, which an agy before 1.6.0 would reject.
func antigravityStatusLineArgs(kind, lichBin, profileDir string) []string {
	if kind != providers.Antigravity {
		return nil
	}
	payload := map[string]any{"sharedServer": "off"}
	if lichBin != "" {
		payload["statusLine"] = antigravityStatusLine(lichBin, profileDir)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return []string{antigravitySettingsFlag, string(raw)}
}

func antigravityStatusLine(lichBin, profileDir string) map[string]any {
	home := userHome()
	if profileDir != "" {
		home = profileDir
	}
	user, _ := readAntigravityUserStatusLine(home)
	stack := true
	if user.StackWithDefault != nil {
		stack = *user.StackWithDefault
	}
	return map[string]any{
		"type":               "command",
		"command":            antigravityStatusLineCommand(lichBin),
		"padding":            user.Padding,
		"stack_with_default": stack,
	}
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
