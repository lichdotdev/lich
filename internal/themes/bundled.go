package themes

import (
	"encoding/json"
	"maps"

	themeassets "github.com/lichdotdev/lich/themes"
)

func set(keys ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		out[key] = struct{}{}
	}
	return out
}

func union(a, b map[string]struct{}) map[string]struct{} {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

func without(a, b map[string]struct{}) map[string]struct{} {
	out := maps.Clone(a)
	maps.DeleteFunc(out, func(key string, _ struct{}) bool { _, ok := b[key]; return ok })
	return out
}

func keySet(values map[string]string) map[string]struct{} {
	out := make(map[string]struct{}, len(values))
	for key := range values {
		out[key] = struct{}{}
	}
	return out
}

func mustBundledTheme(data []byte) Theme {
	var theme Theme
	if err := json.Unmarshal(data, &theme); err != nil {
		panic("invalid bundled theme: " + err.Error())
	}
	// The constant is the invariant, not the asset's own "origin": a typo
	// there would otherwise ship a theme the UI sorts and filters as neither
	// bundled nor custom.
	theme.Origin = OriginBundled
	return theme
}

var bundledThemes = []Theme{
	mustBundledTheme(themeassets.Light),
	mustBundledTheme(themeassets.Dark),
}

// appTokens are the required ones: a bundled theme may name an optional one.
var appTokens = without(keySet(bundledThemes[0].App), appOptionalTokens)

// appOptionalTokens may be left out of a theme, and no default stands in for
// them: the window derives what they name.
var appOptionalTokens = set("canvas")

var appAllowedTokens = union(appTokens, appOptionalTokens)

var terminalTokens = set(
	"background",
	"foreground",
	"cursor",
	"cursorAccent",
	"selectionBackground",
	"selectionForeground",
	"black",
	"red",
	"green",
	"yellow",
	"blue",
	"magenta",
	"cyan",
	"white",
	"brightBlack",
	"brightRed",
	"brightGreen",
	"brightYellow",
	"brightBlue",
	"brightMagenta",
	"brightCyan",
	"brightWhite",
)
