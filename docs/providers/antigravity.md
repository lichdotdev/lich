# Antigravity

`agy` (`internal/providers.Registry`). Its state lives under `~/.gemini`, read off the home alone: 1.1.19 falls
back to a hardcoded `.gemini` when it cannot resolve the home and honours no environment variable of its own.
The OAuth credentials sit at that root, the customizations under `config/`, and a conversation is SQLite at
`antigravity-cli/conversations/<id>.db` with its JSONL beside it under
`antigravity-cli/brain/<id>/.system_generated/logs/`. The limits these sit under are in
[`../ceilings.md`](../ceilings.md).

## Spawn

lich appends nothing to the agent's system prompt (`internal/terminal/command.go`, `briefingFlags`): Antigravity
has no per-spawn append flag, so the point the briefing makes exists only in lich's MCP instructions.
Antigravity does hand those to the model (measured 2026-11-07 on 1.4.12, `agy -p` with a probe server added by
`agy mcp add`: the model quoted a marker that lived only in the server's initialize `instructions`).

In a fresh worktree Antigravity asks whether the folder is trusted, and text typed then is lost to a second
screen (measured 2026-10-08); it reports nothing before its first turn, so the start gate has only a quiet screen
to read. It trusts only the exact folders in `~/.gemini/antigravity-cli/settings.json` `trustedWorkspaces`, so
worktrees and subfolders of a trusted repository asked again (measured on 1.3.5): before each spawn lich adds the
folder when its checkout's top or main checkout is listed, and every confined folder whatever the list says, so a
folder once opened confined stays trusted outside the sandbox (in the profile's own settings or Personal's,
`internal/terminal/antigravity_trust.go`).

Interactive spawns also pass `--settings` with a per-session `statusLine` command (`lich antigravity-statusline`,
forwarding any user-configured `statusLine`) without touching `settings.json`, so `agy` pushes exact
`context_window.context_window_size` and `cost.total_usd` updates to `/antigravity-status`
(`internal/terminal/antigravity_statusline.go`). For `--fork`, `lich` branches the conversation via `agy acp`
`session/fork` (1.5.23+) before spawning `--conversation` on the copy (`internal/terminal/antigravity_fork.go`).

A misspelled effort level starts without a word. On resume 1.1.25 comes back on the saved default its own
`/model` and `/effort` write (`settings.json`), not on the conversation's, so a model or level lich set at birth
falls back to that default.

## Hooks

Antigravity's own hooks do not raise a `waiting` event when a permission prompt or `ask_question` opens, so
during an open turn `lich` lets Antigravity's built-in OSC 7501 `blocked` / `working` reports surface `waiting`
with the pending prompt reason (and clear back to `busy`) while keeping hooks authoritative for turn start and
`Stop` (`internal/terminal/progrecords.go`, `progwire.go`; the mapping table is in
[`../hooks/session-state.md`](../hooks/session-state.md)).

Antigravity 1.4.0 carries the conversation id on every `PreInvocation` (read in the binary, not run), which is
what reports a conversation switched inside the app.

## Transcript & cost

Context occupancy is read from `PLANNER_RESPONSE` lines in
`brain/<id>/.system_generated/logs/transcript.jsonl` (`input_tokens + cache_read_tokens` and prompt cache counts,
`internal/terminal/usage_antigravity.go`), refined with exact `context_window_size` and `cost.total_usd`
reported by `agy`'s per-session `statusLine` (and ACP `usage_update` in chat mode, `internal/chat/acp_compact.go`).

## Plugin install

Antigravity has a plugin CLI and lich installs around it (`internal/agentplugin/antigravity.go`): `agy plugin
install` takes a directory, and its only remote form clones that repository's default branch, while lich
installs a *release*, whose version is what a card reports and what the next update compares against. So lich
writes the customization directory itself (`~/.gemini/config/plugins/lich/`), with three consequences. The
installed version lives in the manifest lich writes rather than in a marker line, since the directory is lich's
outright, and a copy the user installed through `agy plugin install` carries no version, so it reads as not
installed. The registration's commands are relative, resolved against the directory holding `hooks.json`
(Antigravity runs a hook through `sh -c` from there and sets no plugin-root variable of its own, both measured
on 1.1.19), so moving that directory by hand breaks every report until the next install. And lich writes the
hooks and their scripts only: the plugin's skills come with `agy plugin install`, not with this, which is the
same thing already true of opencode, oh-my-pi and Crush.

## MCP

Nothing provider-specific.

## Account

`~/.gemini/oauth_creds.json` carries the same `email` claim Codex's id token does, and it is deliberately not
read (`internal/quota`, `Plan.Account`): the gauge comes from asking `agy` for `/usage` (`antigravityPlan`),
whose reply names no account, so the Antigravity gauge carries no name.

Antigravity keeps its Google login in the OS keyring and mints its own token, so lich runs `agy -p /usage
--output-format json` (measured on agy 1.2.5: no turn, no tokens, no conversation) with the session's own
environment and the `agy` on lich's PATH, never a configured binary that may be a wrapper. An agy older than
1.1.11 answers that as a prompt and spends a turn, so it is never asked; a newer one that answers with a turn
anyway stops being asked until lich restarts. A machine with no `agy` shows no Antigravity plan at all. That run
takes two to three seconds per reading.

Antigravity profiles (`internal/xdgprofile/antigravity.go`) use a link home pointing `HOME` (or `USERPROFILE` on
Windows) at `<lich config dir>/profiles/antigravity/<slug>/` with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`, which
bypasses the OS keyring so each profile holds its own `.gemini/` login, conversations and settings while linking
`.gemini/config` back to Personal's so plugins, hooks, skills and MCP servers stay shared. Profiles sign in via
`agy acp --login` in a terminal card, `Continue in` moves `conversations/<id>.db` and `brain/<id>/`, and
`antigravityPlan` runs with the profile's environment so each account reads its own quota.

## Sandbox

Nothing provider-specific.

## Known limits

A long paste folds by a constant with no setting and no key that unfolds it, so Unfold long pastes has no switch
here.

Antigravity reads the terminal's background once at boot and never hears of a theme switch.
