package providers

// ModelFlags is how each provider is told which model to run, for a session
// opened with one named (internal/spawn, internal/terminal). Read off each provider's own `--help`,
// like terminal's skipPermissionFlags, and every one of them takes the value as a separate
// argument.
//
// Crush is absent and stays absent: its `-m` lives on the non-interactive `run`
// subcommand only, and the TUI lich spawns has no model flag at all (measured
// against 0.88.0). Naming a model there would mean writing the config file the
// user owns, which is the same line lich already draws for MCP registration.
var ModelFlags = map[string]string{
	Claude:      "--model",
	Codex:       "--model",
	Antigravity: "--model",
	OpenCode:    "--model",
	OMP:         "--model",
	Cursor:      "--model",
	Kiro:        "--model",
}

// TakesModel reports whether a provider is told a model at its birth.
func TakesModel(kind string) bool {
	_, ok := ModelFlags[kind]
	return ok
}

// EffortFlags is how each provider is told how hard to reason, for a session
// opened with an effort named (internal/spawn). Read off `--help` like
// ModelFlags: Claude Code 2.1.274, Antigravity 1.1.25, Kiro 2.21.0 (a `chat`
// flag, like --model) and oh-my-pi 18.0.10, whose flag is --thinking. Codex has
// no flag and takes a config override instead (terminal's codexEffortKey, 0.154.0).
//
// Three are out. opencode's --variant exists on `run` only (1.18.31) and Crush
// has nothing (0.88.0), the same wall ModelFlags hits. Cursor names the effort
// inside the model id (`claude-opus-4-8-high`), which --model already passes;
// the `model[effort=high]` override its `--help` advertises is refused as
// "Cannot use this model" at spawn (2026.08.11), so there is nothing to compose.
var EffortFlags = map[string]string{
	Claude:      "--effort",
	Antigravity: "--effort",
	OMP:         "--thinking",
	Kiro:        "--effort",
}

// TakesEffort reports whether a provider is told a reasoning effort at its
// birth.
func TakesEffort(kind string) bool {
	_, ok := EffortFlags[kind]
	return ok || kind == Codex
}
