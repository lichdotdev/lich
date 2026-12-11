//go:build linux

package xdgprofile

// providersHere are the providers with link-home profiles on Linux: OpenCode,
// Cursor and Kiro keep their logins under an XDG base directory, and
// Antigravity keeps its file token under ~/.gemini.
var providersHere = []*Provider{OpenCode, Cursor, Kiro, Antigravity}
