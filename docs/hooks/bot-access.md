# Contract: bot access

A bot's git switches (the Bot tab's settings: push branches, push tags, merge pull
requests) are held by lich, not by the prompt. Before a session runs a shell
command or an MCP tool, the plugin's pre-tool hook asks lich, and lich answers
`deny` when the call would run a git action the bot the session works for is
switched off for. The hook turns that into the provider's own refusal, and the
model reads lich's reason.

The hook asks on every session; lich decides which ones work for a bot, so a
chat given a role after it started is held from its next tool call, with no
restart.

## Request

```
POST http://127.0.0.1:${LICH_PORT}/bot-access?token=${LICH_TOKEN}
Content-Type: application/json
X-Lich-Plugin: <plugin release>

{"session_id": "<LICH_SESSION_ID>",
 "provider_session_id": "<the conversation that called the tool>",
 "tool": "Bash",
 "command": "git push origin v1.2.3",
 "mcp_tool": "",
 "cwd": "/home/me/src/app"}
```

- `session_id`: required, `LICH_SESSION_ID`.
- `provider_session_id`: the provider's id for the conversation, as in
  [session-state.md](session-state.md); empty when the payload has none.
- `tool`: required, the provider's tool name as the hook received it.
- `command`: the command line a shell tool is about to run (below), else empty.
- `mcp_tool`: for an MCP tool, the tool's own name: the provider's name for it
  (`mcp__github__merge_pull_request`), or on Antigravity the `ToolName`
  argument of its `call_mcp_tool` step. Empty for anything else.
- `cwd`: the directory the command runs in, from the payload (`cwd`,
  Antigravity's first `workspacePaths`), else the hook's own working directory.

A request carries `command` or `mcp_tool`, or both. The body is held to 64 KiB.

## Response

`200` with a decision, always JSON:

```
{"decision": "deny",
 "reason": "lich blocked this: the person turned off pushing tags and creating releases for this bot. Do not try another way to do it; say what you would have run and leave it to the person.",
 "locked": true,
 "offline_reason": "lich is not answering, so this bot's git access cannot be checked. Do not run git, gh or glab until it is back; tell the person."}
```

```
{"decision": "allow", "locked": false}
```

- `deny`: the call runs a git action the session's bot is switched off for.
  `reason` is written by lich in the session's prompt language; the client
  passes it on untouched.
- `allow`: lich found nothing it holds.
- `locked`: the session works for a bot with at least one switch off. The
  client keeps it for when lich does not answer (Client rules).
- `offline_reason`: present with `locked`, the reason the client gives when it
  denies a call lich did not answer, in the session's prompt language, which
  the plugin has no way to read itself.

Other responses: `401` invalid token · `403` the token is another session's ·
`400` invalid body · `405` not a POST.

### Which session works for a bot

The bot's own session, its channel seats, its routine sessions, and any session
an agent of one of those opened (`open_session`, `handoff_session`, `lich open`,
a subagent card), at any depth. Each such session records its bot at its spawn
(`sessions.git_bot`, `SetSessionGitBot`), so the chain holds when a session in
the middle is deleted, and a resume or a move of the bot to a new session
carries it (`moveBotRows`). A session the person opens from a bot's card in the
window, a fork included, records none. A session that existed before and is only
sent a task (`send_to_session`) answers to its own bot, or to none, and so does
one an agent opened before this lich. Any session that takes a role starts
with every switch off, a session a bot opened included. A bot whose agent
removes its own role (`set_bot_role` with none) keeps its switches on the
session (`sessions.git_kept`, `KeepBotGit`), and takes them back with the role;
only the person frees it, by changing them (`bots.SetGit`) or removing the role
in the window (`bots.SetRole`), which forget the kept ones (`ForgetBotGit`).

### What counts as each action

lich reads the command line word by word: it splits commands on `&&`, `||`,
`;`, `|`, `&`, new lines, `$(` and backticks, honours quotes, skips
`VAR=value`, the shell's reserved words (`if`, `then`, `do`, `!`, `{` and the
rest), and the wrappers `env`, `sudo`, `doas`, `nice`, `timeout` (and its
duration), `stdbuf`, `xargs`, `command`, `exec` and `nohup` with their options,
and reads the `-c` argument of `sh`, `bash`, `zsh`, `dash`, `fish` and `ksh`,
combined flags included (`-lc`), as a line of its own.

| Action | Command |
|---|---|
| push | `git push` with no refspec (the branch `push.default` picks); a refspec with a `refs/heads/` side, `HEAD` or `@`; `--all`, `--branches`; `gh repo create --push`, `glab mr create --push` |
| tag | `--tags` (alone it pushes only tags); a push of a branch with `--follow-tags`, or with `push.followTags` from `git -c` or the checkout, unless `--no-follow-tags`; a refspec with a `refs/tags/` side; `tag <name>`; `gh release create` and `new`, `glab release create` and `new` |
| push and tag | `--mirror`; a bare name the checkout holds as both a branch and a tag, or as neither |
| merge | `gh pr merge` (any flag, `--auto` included), `glab mr merge` and `accept`; `gh api` or `glab api` with a path ending in `/pulls/<n>/merge`, `/merges` or `/merge_requests/<n>/merge`, or an argument naming `mergePullRequest`, `enablePullRequestAutoMerge` or `mergeRequestAccept`; an MCP tool whose name holds `merge_pull_request` or `merge_merge_request` |

A bare name is read from the checkout in `cwd` (after `git -C`): `git show-ref
--verify refs/heads/<name>` and `refs/tags/<name>`, each bounded to 2 seconds. A
deletion (`--delete`, `:<name>`) counts by the name it deletes. Anything else is
allowed: a command inside a script, a function, a git, gh or glab alias, `eval`,
`env -S`, a `$(` inside double quotes, a `curl` to the forge's API. The reader
is POSIX shell's, so on PowerShell it misses what PowerShell writes its own
way: a Windows path with backslashes (`C:\Git\cmd\git.exe push`), a backtick
escape, `pwsh -Command`, `powershell -Command` and `Start-Process`.

### Timing

lich answers without waiting on anything but the store and those git reads. The
client waits 5 seconds.

## Client rules for this hook

- Ask only for a shell tool (with its command line) and an MCP tool. Every
  other tool is allowed without a request.
- A `200` whose `decision` is `deny` is a refusal even with an empty
  `reason`; the client then gives `offline_reason`, or text of its own.
- After every answer, keep `locked` in the file `<LICH_SESSION_ID>` of a
  directory only the user can write: `$XDG_RUNTIME_DIR/lich-bot-access/` when
  `XDG_RUNTIME_DIR` is set, else `${TMPDIR:-/tmp}/lich-bot-access-<uid>/`, and
  on Windows `lich-bot-access\` under the user's own temporary folder. The
  client creates it with mode `0700`. A directory that is a symlink, belongs to
  another user, or that group or others can write is no lock: the client
  neither reads nor writes there, and acts as with no file. The file exists,
  holding `offline_reason`, while the last answer said `true`, and is removed
  when it said `false`, which is how turning a switch back on clears it. It is
  written to a new file in that directory (opened exclusively, never through a
  symlink) and renamed over the old one. A release that moves this path
  reads only its own: right after a plugin update, a call lich does not answer
  finds no lock and is allowed until lich answers once, and the directory the
  release before wrote is left on disk (`${TMPDIR:-/tmp}/lich-bot-access/` for
  a build of #116 from before this path).
- When lich does not answer (no listener, a timeout, any status but `200`) and
  that file exists, deny a call that may run a held action: a command any of
  whose commands starts with `git`, `gh` or `glab`, read as lich reads them
  (`internal/bots/gitpush.go`, `gitcmd.go`): quotes and backslashes join a
  word (`g""it`, `\git`), the same separators, `VAR=value`, reserved words,
  wrappers and shell `-c` lines, and the command's base name compared in
  lowercase without `.exe` (`/usr/bin/GIT`, `git.exe`); or an MCP tool whose
  name holds `merge_pull_request` or `merge_merge_request`. The reason is the
  `offline_reason` the file holds. Anything else is allowed, and with no file
  everything is.
- Outside lich (`LICH_PORT` unset) the hook allows everything and exits 0.

## Event → veto mapping

The refusal each provider takes is the one the subagent veto uses
([subagent-cards.md](subagent-cards.md), Event → veto mapping).

| Provider | Hook | Shell tool → `command` | MCP tool → `mcp_tool` |
|---|---|---|---|
| Claude Code | `PreToolUse` | `Bash`, `Monitor` and, on Windows, `PowerShell`: `tool_input.command` (a `Monitor` on a WebSocket has none and is allowed) | `mcp__<server>__<tool>` |
| Codex 0.170.0 | `PreToolUse` | `Bash`: `tool_input.command` | `mcp__<server>__<tool>`, which reaches the hook |
| opencode 1.19.4 | plugin `tool.execute.before` | `bash`: `args.command` | `<server>_<tool>`, which nothing marks as MCP: the client asks for every tool name with `_` but `apply_patch` |
| oh-my-pi 19.1.1 | extension `tool_call` | `bash`: `input.command` | `mcp__<server>_<tool>` |
| Antigravity 1.6.1 | `PreToolUse` | `run_command`: `toolCall.args.CommandLine` | `call_mcp_tool`: `ToolName`, without the server |
| Kiro CLI 2.21.0 | `preToolUse`, every tool | `shell` (`execute_bash` with `--no-interactive`): `tool_input.command` | `@<server>/<tool>` |
| Crush 0.100.0 | `PreToolUse`, every tool | `bash`: `tool_input.command` | `mcp_<server>_<tool>`; `mcp__<server>__<tool>` on 1.2.1 |
| Cursor CLI 2026.11.19 | the Claude Code install's `PreToolUse`, terminal only | `Shell`: `tool_input.command` | `MCP:<tool>` |

Measured on 2026-12-19 against a stub MCP server and a hook that recorded the
payload; Kiro's ACP chat and Windows were not measured. Claude Code's `Monitor`
input is read from its tool schema on 2.1.353. Its `PowerShell` tool, served
only on Windows, is unmeasured: the client sends its `tool_input.command` as it
does `Bash`'s, and lich reads it as a POSIX shell line (What counts as each
action). Every MCP name holds the
tool's own name, so `merge_pull_request` and `merge_merge_request` match it
whatever the prefix. `cursor-agent -p` runs no tool hook.

Cursor CLI's chat (ACP) runs no hook, so a bot's switches do not hold there,
and a Cursor CLI terminal holds them only on a machine where Claude Code has
lich-plugin installed. The window shows both as a session where the lock does
not hold (`api.Bot.GitUnheld`, `no-hooks`), with a plugin release older than
this contract (`old-plugin`).

### Registration lich writes

From `agentplugin.BotAccessRelease`, the release this contract ships in, lich
installs `hooks/bot-access.sh` for Antigravity, Kiro CLI and Crush, and
registers it where it writes the hooks:

| Harness | Event | Matcher | Command | Timeout |
|---|---|---|---|---|
| Kiro CLI | `preToolUse` | `*` | `"<plugin>/hooks/bot-access.sh" kiro` | none written |
| Crush | `PreToolUse` | every tool | `"<plugin>/hooks/bot-access.sh" crush` | 10 |
| Antigravity | `PreToolUse` | as the plugin's `hooks.json` ships it | as shipped | as shipped |

Kiro and Crush match every tool because neither names its MCP tools in a way a
matcher can pick out; the script asks only for the two kinds above.

## lich server side

- `/bot-access` is a hook endpoint like `/subagent`: the session's token, the
  same confinement (`internal/scope`), the same `X-Lich-Plugin` record.
- `internal/bots` (`Access`) answers: `store.GitBotOf` finds the bot, and
  `gitActions` and `mcpActions` read the call.
- The switches live on the bot's row (`bots.git_off`) and change only through
  `bots.SetGit`, which no agent tool reaches: the Bot tab's settings. A new bot
  starts with all three off, and a bot from before the switches with all on.
- `api.Bot.GitUnheld` lists the bot's own session, channel seats and routine
  sessions where the switches do not hold, and `bots` is emitted again when one
  of them reports another plugin release.

## Versioning and fixtures

A new endpoint is a contract change: plugin minor 0.25, lich's ceiling 0.26.0.
Both sides test against `fixtures/bot-access.jsonl`; its accept cases carry
`bot`, the switches of the bot `s1` works for (none when absent), and `refs`,
what the checkout holds by each bare name, which `internal/bots` reads to
assert `answer`.
