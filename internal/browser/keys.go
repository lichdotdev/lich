package browser

import (
	"fmt"
	"strings"
)

// domKey is a key as a DOM KeyboardEvent names it.
type domKey struct{ Key, Code string }

// namedKeys maps the names agents and `lich browser press` use to the key
// they send. Aliases are folded in normalizeKey; this table is the canonical
// spellings.
var namedKeys = map[string]domKey{
	"enter":      {"Enter", "Enter"},
	"tab":        {"Tab", "Tab"},
	"escape":     {"Escape", "Escape"},
	"backspace":  {"Backspace", "Backspace"},
	"delete":     {"Delete", "Delete"},
	"space":      {" ", "Space"},
	"arrowup":    {"ArrowUp", "ArrowUp"},
	"arrowdown":  {"ArrowDown", "ArrowDown"},
	"arrowleft":  {"ArrowLeft", "ArrowLeft"},
	"arrowright": {"ArrowRight", "ArrowRight"},
	"home":       {"Home", "Home"},
	"end":        {"End", "End"},
	"pageup":     {"PageUp", "PageUp"},
	"pagedown":   {"PageDown", "PageDown"},
}

// keyAliases fold common short names onto the table above.
var keyAliases = map[string]string{
	"return": "enter",
	"esc":    "escape",
	"bs":     "backspace",
	"del":    "delete",
	"up":     "arrowup",
	"down":   "arrowdown",
	"left":   "arrowleft",
	"right":  "arrowright",
	"pgup":   "pageup",
	"pgdn":   "pagedown",
}

// keyNamed is the key a name stands for. Unknown names are refused so agents cannot invent chords or paste text here —
// that is what Type is for.
func keyNamed(name string) (domKey, error) {
	n := normalizeKey(name)
	if n == "" {
		return domKey{}, fmt.Errorf("press needs a key name (Enter, Tab, Escape, …)")
	}
	k, ok := namedKeys[n]
	if !ok {
		return domKey{}, fmt.Errorf("unknown key %q — use Enter, Tab, Escape, Backspace, Delete, Space, ArrowUp/Down/Left/Right, Home, End, PageUp, PageDown", name)
	}
	return k, nil
}

func normalizeKey(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.ReplaceAll(n, "-", "")
	n = strings.ReplaceAll(n, "_", "")
	n = strings.ReplaceAll(n, " ", "")
	if alias, ok := keyAliases[n]; ok {
		return alias
	}
	return n
}
