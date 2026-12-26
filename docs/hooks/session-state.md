# Contract: session state

Reports a session's processing state to lich so its card shows a spinner while
the agent is working, a check when the turn ends, and a bell when it is blocked
on the user — plus a toast that routes to the waiting card, and a "Compacting…"
line while the conversation is being folded into a summary. A `busy` report may
also name the tool the agent is about to run, and a `waiting` what it is blocked
on; the card shows either one under the session's label.

See [README.md](README.md) for the shared transport (`LICH_PORT` / `LICH_TOKEN`
/ `LICH_SESSION_ID`) and the client rules every hook follows.

## Request

```
POST http://127.0.0.1:${LICH_PORT}/hook?token=${LICH_TOKEN}
Content-Type: application/json

{"session_id": "<LICH_SESSION_ID>", "state": "<busy|done|waiting|idle|compacting>",
 "tool": "<tool name>", "detail": "<what it acts on>",
 "reason": "<what the agent is blocked on>",
 "provider_session_id": "<the conversation that reported>",
 "background": true,
 "model": "<the model the conversation runs>", "window": 1000000}
```

States: `busy`, `done`, `waiting`, `idle`, `compacting`. lich rejects anything else — the
`interrupted` state it publishes to its own window included (see below).

`tool` and `detail` are optional and belong to the pre-tool report alone (see
below). Both are trimmed and capped at 120 characters — they decorate a state
that has to land either way, so an over-long value is truncated, never a reason
to reject the report. A `detail` with no `tool` to qualify names nothing and is
dropped.

`reason` is the same kind of field for the other half of the contract: optional,
trimmed, capped at 120, and belonging to the `waiting` report alone — it says
what the agent is blocked on, and no other state is a question. A `reason` on
any other state is dropped, and one that is absent, empty or over-long is never
a reason to refuse the report: the bell has to land either way.

`background` is optional and belongs to the `done` report alone: `true` says the
turn ended with work the agent started still running in the background, a
command or a subagent, which starts a turn of its own when it ends. lich then
answers no errand by that turn's end; the next `done` without it does
([notification.md](notification.md), Which errands use it). Claude Code's `Stop`
payload lists that work in `background_tasks` (measured on 2.1.330: entries of
`type` `shell` or `subagent` with `status` `running`, `[]` on the turn that
leaves none), so its hook sends `background: true` when the list is not empty.
Antigravity's `Stop` says the same as `fullyIdle` false (read in its embedded Stop
contract, not forwarded yet); oh-my-pi needs no field, holding its `session_stop`
until its async work is done; the rest name none (docs/ceilings.md). On any other
state it is dropped, and an absent one is `false`.

`provider_session_id` is optional: the provider's own id for the conversation
that fired the hook, the same id `/session-start` reports (the stdin payload's
`session_id`, or Antigravity's `conversationId`). lich drops a report whose id
names a conversation other than the one bound to the session, and still answers
`204`. A report without it is taken as before (see Nested agent CLIs below).

`model` and `window` are optional and travel together: the model the conversation
runs, as the harness names it, and the size of its context window in tokens, as
the harness measured it. They may ride any state. lich reads the context percent
against that window instead of the one it names from the model
(`internal/terminal/chatusage.go`), and only for the conversation in
`provider_session_id` while its transcript still names that model, compared
without the `-YYYYMMDD` a transcript may pin and the `[1m]` a 1M variant may
carry. A window the conversation's tokens no longer fit is not used either. A pair with either half missing or a window of zero or less is dropped,
and neither is a reason to refuse the report. Only Claude Code sends it: from
2.1.345 the payloads of `PreToolUse`, `PostToolUse`, `Stop` and `StopFailure` carry
`model` and `context_window.context_window_size` (measured on 2.1.346), while
`SessionStart`, `UserPromptSubmit` and `SessionEnd` do not. A subagent's tool
events carry the subagent's own pair, which the client never sends (Nested agent
CLIs below). The model alone does not say the window: the same Opus 5.5 reports
1000000, and 200000 under `CLAUDE_CODE_DISABLE_1M_CONTEXT=1`.

Responses: `204` ok (a dropped report included) · `401` invalid token · `400`
invalid body.

Both sides test against the payloads in
[`fixtures/session-state.jsonl`](fixtures/session-state.jsonl).

## Nested agent CLIs

An agent CLI the session's agent runs as a tool (`claude -p`, `cursor-agent -p`)
inherits `LICH_SESSION_ID`, `LICH_PORT` and `LICH_TOKEN`, and a harness that runs
the plugin's hooks reports from inside it too. Its reports name the host card:
measured, a nested `cursor-agent -p` exiting sent `SessionEnd` as the host's
`idle`, and the relay closed every errand delivered to the host.

The conversation id is what tells them apart:

- **State reports** carrying `provider_session_id` are dropped when it differs
  from the id the session is bound to (`/session-start`). Nothing bound yet, or
  no id on the report, and the report is taken.
- **A `/session-start` naming another conversation** rebinds the session only
  when no turn is open. `/clear`, `/resume` and a new conversation start at the
  prompt, after the turn before them ended; a nested CLI is started by a tool
  call, inside the host's turn, and its start is dropped (`204`). A turn is only
  opened by a report from the bound conversation, so a nested CLI cannot hold
  one open against a later `/clear`.

A subagent inside the session's own harness is the case the id cannot catch:
Claude Code fires the session's `PreToolUse` and `PostToolUse` for its
subagents' tools with the session's own `session_id`, adding an `agent_id` the
main conversation never sends (2.1.302). Those tools can run after `Stop` (a
background agent, and the fork that writes the next prompt suggestion), so the
client sends no `busy` for a payload carrying `agent_id`. While a subagent works
inside a turn, the card's tool line keeps naming the call that started it.

## Event → state mapping

| Claude Code hook   | Codex hook          | Antigravity hook | opencode event           | oh-my-pi event | Crush hook | Cursor CLI hook    | Kiro CLI hook      | state     |
|--------------------|---------------------|------------------|--------------------------|----------------|------------|--------------------|--------------------|-----------|
| `UserPromptSubmit` | `UserPromptSubmit`  | `PreInvocation`  | `session.status` (`busy`) | `input`        | `TurnStart` | `UserPromptSubmit` | `userPromptSubmit` | `busy`    |
| `PreToolUse`       | `PreToolUse`        | `PreToolUse`     | `tool.execute.before`    | `tool_call`    | `PreToolUse` | `PreToolUse`       | `preToolUse`       | `busy` + `tool` |
| `PostToolUse`      | `PostToolUse`       | —                | `tool.execute.after`     | `turn_start`   | `PostToolUse`, `PostToolUseFailure` | `PostToolUse`      | `postToolUse`      | `busy`    |
| `Notification`     | `PermissionRequest` | —                | any `*.asked`            | —              | `PermissionRequest` | —                  | —                  | `waiting` + `reason` |
| `Stop`, `StopFailure` | `Stop`              | `Stop`           | `session.status` (`idle`) | `session_stop` | `TurnEnd`, `StopFailure` | `Stop`             | `stop`             | `done`    |
| `SessionEnd`       | —                   | —                | —                        | —              | `SessionEnd` | `SessionEnd`       | —                  | `idle`    |

**Kiro closes four of the six rows and neither of the other two.** It has no
permission event, so a Kiro session waiting on a confirmation reads as `busy`
rather than `waiting` — the card says it is working, which is true, and does not
say what it is waiting for. It has no session-end event either, so the card keeps
the provider's mark until the PTY itself goes (docs/providers/kiro.md).

Kiro is also the one harness that reads a hook's **stdout back into the
conversation as context** — that is what its hooks are for. Every report script
is silent by contract already, which is what makes them observations; on Kiro
that stops being a style choice, because anything printed would arrive in front
of the model as if the user had typed it.

opencode is the one harness that reports a state rather than an event: its
`session.status` carries `busy`, `idle` or `retry` for the session named in the
same payload. Its `idle` means the turn ended, which is lich's `done` — not
lich's `idle`, which says the CLI itself has left. Nothing in opencode's event
list says that, so like Codex it never reports `idle`.

**Claude Code ends a turn an API error stopped with `StopFailure`, not `Stop`.**
It fires instead of `Stop` when a usage limit, an overload or a failed login ends
the turn (2.1.293), and a client that registers only `Stop` leaves the card
spinning until the next prompt. It reports `done` like `Stop`: the turn is over
either way. Which error it was is not in the report: lich reads it off the
transcript on every `done`, and a usage limit it finds there parks the turn's
continuation for when the limit resets (docs/ceilings.md). A bot's routine
reads the same line to end its run as failed (docs/ceilings.md).

**Codex reports no end at all for a turn a usage limit stopped**: measured on
0.144.5, `UserPromptSubmit` fires and `Stop` never does. lich ends that turn
itself, reading the rollout of every open Codex turn, and publishes it as
`interrupted`, the state it already raises for a turn that ended without the
provider saying so.

**oh-my-pi carries `busy` on `turn_start` rather than after a tool.** Its
non-interactive runs never emit `input` at all, so the turn boundary is the one
event every turn passes through — the same place the title is re-read, since omp
writes it asynchronously after the turn.

**opencode's `waiting` is a rule, not an event name.** It asks the user in more
than one way — a permission decision and an interactive question, each with a
`.v2.` spelling published alongside — so the client reports `waiting` for any
event type ending in `.asked` rather than for a list of names. Its catalogue is
not exhaustive to enumerate against: a real run emits types (`server.heartbeat`)
that the 94 event schemas its own `/doc` publishes do not list. Nothing is
registered for the answer: replying raises `session.status busy` and dismissing
raises `session.status idle`, each within ~100ms, so the card re-arms itself.

**Antigravity says `busy` before the model rather than after a tool.** It has no
prompt event: `PreInvocation` fires before every model call, which is the turn's
own first step, so it carries both the session id and `busy`. Its `PostToolUse`
is registered for the touched contract only — `PreInvocation` runs again between
tool calls, so a `busy` there would say what has just been said. Its hooks still
do not emit `waiting`, so during an open turn `lich` accepts Antigravity's own
OSC 7501 `blocked` / `working` reports (`internal/terminal/progrecords.go`) for
`waiting` (with the pending command or question as reason) and clearing back to
`busy`, while hooks still own `done`. Nothing reports `idle` either — there is no
event for the CLI leaving.

**Antigravity reads a verdict off every hook's stdout**, which is why its
registration appends one to each command rather than letting the shared scripts
answer. Measured on 1.1.19: an empty stdout leaves the tool call to Antigravity's
own permission check, `{"decision":"allow"}` does the same — the hook declines to
block, and a command the user has not permitted is still refused — and `{}`, an
object carrying no `decision` at all, **denies** it. The trap is that last one: a
report that starts printing JSON without a verdict stops that session from using
tools, and nothing says why.

**Cursor CLI's column is Claude Code's registration, fired by Cursor.** lich
installs nothing there: the CLI runs the Claude Code plugin lich hands it with `--plugin-dir` and maps
its `UserPromptSubmit` and `Stop` onto its own `beforeSubmitPrompt` and `stop`
(measured on the interactive TUI, 2026.08.11 through 2026.10.01; `cursor-agent -p`
fires neither). It has no `Notification`, so a Cursor session never reports
`waiting`. **Esc ends a Cursor turn twice**: two `stop` hooks for the same
generation, `aborted` then `error`, about 60ms apart. lich drops a Cursor `done`
that finds no turn open (`terminal.repeatedEnding`), because the second one would
ring the card again and close an errand the relay delivered in between.

**Crush reports state from 0.99.0, the release that added its lifecycle
events.** Below it `PreToolUse` is the only event, a `busy` with nothing that can
end it would leave a spinner on the card until the next turn, and lich registers
none of this contract: the card carries no indicator. From 0.99.0 the install
writes the column above into lich's block in crushrc, and only from it, since the
block lich wrote for an older Crush stays as it was until the next install
(`internal/agentplugin/crush.go`). Measured on 0.100.0 in the TUI, the mode lich
spawns, against a probe on all 13 events:

- `TurnStart` fires once per prompt, before any tool, and carries the
  conversation id, so the session-start report rides it as well as
  `SessionStart`. A session resumed with `--session` or picked in Crush's own
  session list fires no `SessionStart`, only `TurnStart`. Crush runs one
  event's hooks in parallel, so the start and the `busy` on it reach lich in
  either order. A new conversation (first prompt, Ctrl+N) is bound by
  `SessionStart` before `TurnStart` runs. A conversation picked in Crush's list
  is not: when its `busy` lands first it is dropped as another conversation's
  (`internal/terminal/nested.go`), the start then rebinds, since no turn is
  open, and the card spins only from the turn's first tool report. A turn
  there that calls no tool shows no spinner at all, only its end.
- `PermissionRequest` carries `tool_name` and `tool_input`, so the reason is the
  tool and its detail, as on Codex.
- **`PermissionResult` is not registered.** Crush fires the two permission
  events on a goroutine of their own, beside the tool's flow: after a denial its
  `PermissionResult` started 35 ms before `TurnEnd`, so a `busy` there can reach
  lich after the turn's `done` and leave the card spinning. The tool events
  re-arm the card instead: `PostToolUse` after a grant, `PostToolUseFailure`
  (`User denied permission`) after a denial, and both fire before `TurnEnd`.
- **`Interrupt` is not registered.** It replaces `TurnEnd` when the user stops a
  turn, and the only word the contract has for it is `done`, which would draw a
  finished turn; lich reads the keystroke itself (below).
- `StopFailure` replaces `TurnEnd` on a provider error, reported `done` like
  Claude Code's.
- Subagents fire no tool or turn event at all, so no report needs the
  `agent_id` filter.

Compaction is the one pair left out; see "A conversation being compacted".

`Notification` fires when Claude needs a permission decision **or** when the
session has simply been sitting at its prompt with nothing to do. Only the first
of those blocks a human, and lich reads the difference off the report before it
rather than off the event, so the client reports `waiting` for both and **lich
decides which one arrived** (see `turnLog` below). Claude Code does now label the
two — `notification_type` is one of 14 values, `permission_prompt` and
`idle_prompt` among them (2.1.240) — but that is one harness of five: Codex's
`PermissionRequest` and opencode's `.asked` events carry no such label, and a
plugin older than the field sends nothing. The rule has to hold for all of them,
so the label is not what decides. Codex has no `Notification`:
the permission half arrives as `PermissionRequest`, where a hook exiting `2`
would *deny* the request — which is why the contract's client rules (silent,
always exit 0) are load-bearing there and not merely polite.

`SessionEnd → idle` clears the card's indicator (no spinner/check/bell). It
fires when the Claude session ends or is reset, so a stale state does not linger
on a dead session, and a `/clear` starts the next session with a clean card.

`waiting` clears the moment Claude resumes. A typed reply raises
`UserPromptSubmit`, but a **permission approval, plan approval or answered
question does not** — those resume by running a tool, so `PostToolUse → busy` is
what re-arms the spinner after them. Every tool re-reports `busy` (idempotent);
`Stop → done` ends the turn.

## A conversation being compacted

`compacting` says the agent is folding its conversation into a summary. It is
the one state that brackets something rather than standing for where the turn
is: the client reports it when the compaction starts, and when it settles
(finished or failed) reports the state the session is back in. That closing
report is what clears it, like any later state would.

No provider hook sends it. lich reports it itself for a session drawn as a
chat, where the provider's protocol says a compaction started, once per
compaction however often the provider repeats it, and never for one read back
from the conversation's history:

| Chat         | What starts it                                          |
|--------------|---------------------------------------------------------|
| Claude Code  | `system/status` with `status: "compacting"`             |
| Codex        | a `contextCompaction` item started                      |
| Kiro CLI     | `_kiro.dev/compaction/status` with type `started`       |
| any chat     | the person's `/compact` or `/summarize`, where the provider lists it |

opencode, oh-my-pi, Antigravity and Cursor CLI report only the typed one: none
sends ACP's `compaction_update` yet. The report that closes it is `busy` when
the compaction ends inside a running turn, and the turn's own `done` otherwise.
A session in its terminal reports no compaction on any provider.

lich still accepts `compacting` on `/hook`: a lich-plugin older than its mod's
removal sends it from that mod's `session.compact`, closed by the turn's state
(`busy` while a turn is open, `done` when none is).

Crush has the events, `PreCompact` and `PostCompact`, and lich still registers
neither. A Crush hook outside the tool events takes no matcher, so one script
with one fixed state would have to close all three shapes measured on 0.100.0:
a `/compact` at the prompt (`trigger: manual`), which nothing follows and which
closes as `done`; an auto-compaction cut into a turn with tool calls pending
(`trigger: auto`), which Crush continues as a new `TurnStart` with no `TurnEnd`
between; and one at the turn's last step, followed by `TurnEnd`. A `done` on
`PostCompact` would end the second kind mid-task, the end of turn a relayed task
is answered at; a `busy` would leave the first spinning.

In Crush's chat (1.2.0 on) its ACP reports the compaction, and the card takes it
from there.

lich reads `compacting` as a bracket everywhere it keeps turn accounting: it
neither opens nor closes a turn. Three consequences a client can rely on:

- A `waiting` after `compacting` is read against the turn before it, so a
  permission prompt right after an auto-compaction still rings the bell.
- The `done` that closes a `/compact` does not raise a desktop "has finished
  working" notification: the turn it follows was already announced.
- The report that closes it reminds the session of the relayed tasks it still
  owes an answer (see the peer roster below).

## The tool a turn is running

`PreToolUse` reports `busy` like every other event, and adds two fields: `tool`,
the harness's own name for what is about to run, and `detail`, its own words for
what that tool acts on. Both are passed through as sent — lich does not
translate between vocabularies, because the word on the card should be the word
in the terminal beside it.

The vocabularies overlap more than the harnesses' own tool sets do. Codex's
hook payload reports a shell call as `Bash`, the same name and the same
`tool_input.command` string Claude Code sends, and routes reading and searching
through it; the one word of its own that reaches a card is `apply_patch`.
opencode spells the same set in lower case:

| Action        | Claude Code                | Codex                    | opencode         |
|---------------|----------------------------|--------------------------|------------------|
| run a command | `Bash`                     | `Bash`                   | `bash`           |
| edit a file   | `Edit` / `Write`           | `apply_patch`            | `edit` / `write` |
| read a file   | `Read`                     | — (goes through `Bash`)  | `read`           |
| search        | `Grep` / `Glob`            | — (goes through `Bash`)  | `grep` / `glob`  |

Each row was taken off a real run of the CLIs against a stub listener, not from
their documentation. MCP tools are absent from the table above because no two
harnesses name them alike; they have their own table below. A harness is free to
report a name outside either table; the card shows whatever arrives, minus the
MCP machinery it can prove — that prefix costs a card its whole width before the
part worth reading starts:

| Harness           | MCP tool name             | On the card                       |
|-------------------|---------------------------|-----------------------------------|
| Claude Code       | `mcp__lich__open_session` | `lich · open_session`             |
| Codex             | `mcp__srv__tool`          | `srv · tool`                      |
| Antigravity       | `call_mcp_tool`           | `lich · open_session`             |
| oh-my-pi          | `mcp__lich_list_sessions` | `lich · list_sessions`            |
| opencode          | `lichprobe_list_sessions` | `lichprobe · list_sessions`       |

Measured against opencode 1.18.18, omp 17.3.7 and Antigravity 1.1.19 by running
each CLI against a `lich mcp` server and reading the name off the handler the
plugin already has — `input.tool`, `event.toolName`, and `toolCall.name` on the
hook payload.

**Antigravity is the one harness whose tool name is not the tool.** Every MCP
call there is the single step `call_mcp_tool`, and which server and which tool
are two of its arguments (`args.ServerName`, `args.ToolName`) — so the client
reads them and sends them as `detail`, spelled `<server>/<tool>`. That row is
the only one whose card line is split out of the *other* field: the label takes
the detail whole and nothing is drawn beside it. A `detail` shaped any other
way, and a plugin too old to send one at all, leaves the step name on the card
the way any name that cannot be split is left.

Of the names that *are* the tool, only the doubled underscore divides on the
string alone: `mcp__lich_list_sessions` reads as `lich` + `list_sessions` or
`lich_list` + `sessions`, and opencode's form carries no marker at all. What says
which is the list of servers that session's own spawn found registered with its
provider — read from the harness's own config documents and the session's
directory, recorded on its row (`store.Session`'s `mcpServers`) and announced as
`session-mcp`. The card takes the longest server name the tool name spells, and
leaves a name no server claims whole. Crush is not in the table: its MCP
tools reach `PreToolUse` as `mcp_<server>_<tool>` on 0.100.0 and
`mcp__<server>__<tool>` on 1.2.1, and the card shows whatever arrives.

`detail` is whatever identifies the call at a glance — the command line, the
file path, the pattern, and on Antigravity the MCP tool its step name does not
carry. It is free text: a harness that offers nothing usable sends only `tool`,
and the card shows only the name. The client is what makes it readable (the
harnesses report absolute paths, which no 240px card can show); lich takes what
it is given.

**A report holds the tool until the state leaves `busy`.** `PostToolUse` fires
between tools with no `tool` field, so treating "no tool" as "clear" would blink
the line off and on at every step. lich therefore keeps the last name for as
long as the session is `busy`, and drops it on `done`, `waiting` and `idle` —
never on `idle` alone, which Codex has no event for.

`PreToolUse` is the first contract event on the agent's critical path: in both
harnesses a hook exiting `2` there **blocks the tool call**. Until now the worst
a broken script could do was lose a status report.

## What a turn is waiting for

A chat has no hook: lich writes the `reason` itself (`Service.ReportChatState`), from the permission's title,
the question's first line or the plan's, else the tool's name, on every provider drawn as a chat. It holds the
same 120 characters and ends in "…" when cut or when lines of it are left out; a hook's `reason` is cut with no mark.

A `waiting` may carry `reason`: one short line naming what the agent is blocked
on, shown on the card in place of its "Waiting on you" and under the session's
name in the toast. Free text, passed through as sent — the same rule the tool
pair follows, and for the same reason: the word on the card should be the word
in the terminal beside it.

The card is where the user decides which of five sessions to open, and a bare
bell makes every one of them look alike: a permission prompt for a destructive
command and a question about which file to touch are the same badge until one is
opened. What each harness can say about it differs, because none of these events
was written to be read this way:

| Harness     | Waiting event          | What the event carries                            | Reason to send            |
|-------------|------------------------|---------------------------------------------------|---------------------------|
| Claude Code | `Notification`         | `message`, `title`, `notification_type`            | `message` — its own sentence, already written for a human |
| Codex       | `PermissionRequest`    | `tool_name`, `tool_input`, and no message of its own | `tool_name`, qualified from `tool_input` the way `detail` already is |
| opencode    | `permission.asked`     | `permission`, `patterns`, `metadata`               | `permission`              |
| opencode    | `permission.v2.asked`  | `action`, `resources`                              | `action`                  |
| opencode    | `question(.v2).asked`  | `questions[]` of `question` / `header` / `options` | `questions[0].header` — the ≤30-char label the question already carries for narrow surfaces |
| oh-my-pi    | —                      | —                                                  | — (reports no `waiting` at all) |
| Crush       | `PermissionRequest`    | `tool_name`, `tool_input`                          | `tool_name`, qualified from `tool_input` the way `detail` already is |

Read off what each harness ships rather than off its documentation: Claude Code
2.1.240's own hook-input builder, the `permission-request.command.input` schema
embedded in Codex 0.147.0, and opencode 1.18.x's `/doc` — which is also where the
four `.asked` types the client matches on are enumerated (`permission.asked`,
`permission.v2.asked`, `question.asked`, `question.v2.asked`).

Only Claude Code hands over a sentence. Codex and opencode name the thing being
asked about and nothing else, so their cards read `Bash` or `edit` where a Claude
card reads "Claude needs your permission to use Bash" — coarser, and still the
difference between opening the right card and opening three. A harness with
nothing to say sends no `reason`, and its card keeps the bare "Waiting on you": a
missing reason never costs a bell.

## A program's own report (OSC 7501)

A session has a second source of state that no hook sends: a program in its PTY
writing the Program Status Protocol, OSC 7501 revision 0.2
([specification](https://www.superlogical.com/rex/docs/build/program-status)).
The backend reads it off the PTY output (`internal/terminal/progscan.go`,
`progstatus.go`) and publishes it as the same `session-status` event, so the
store and every screen read it the way they read a hook's:

| OSC 7501 state | Published | Fields |
|----------------|-----------|--------|
| `working`      | `busy`    | `tool` is `app` (or `title`), `detail` is `msg` |
| `blocked`      | `waiting` | `reason` is `msg` (or `title`) |
| `done`, `error` | `done`   | — |
| `idle`, and no record left | `idle` | — |

A hook outranks it: from the first hook state the window hears until a hook reports
`idle` or the shell starts a prompt (OSC 133 A, the agent CLI having left), the
program's reports change nothing the window is told
(`programStatus.hooked`). The relay never hears them. The event carries
`program: true`, which no hook report sets: the store takes it like any other, so
the card always shows the program's current state, and only the alerts are limited
(`programAlerts`, `native/cmd/lich-native/program_alerts.go`). What a hook's report
also means does not follow from a program's: a `program` `done` does not refresh the
pull request or the plan's usage, a `program` `idle` does not say the provider CLI
left, and a `program` `busy` with no `tool` clears the tool line where a hook's keeps
it. The limits and the record lifetime are in `docs/ceilings.md`.

## lich server side

- **Env injection** — `internal/terminal/terminal.go`, `Service.sessionEnv`:
  adds the three `LICH_*` vars to each PTY's environment.
- **Endpoint** — `internal/terminal/transport.go`, `transport.hook`: validates
  the token and body (`parseHookRequest`) on the same loopback listener as
  terminal I/O, then forwards the whole report. A report from another conversation is
  dropped before anything else reads it (`fromBoundConversation`,
  `internal/terminal/nested.go`); only the hands-on beat sees it. The free text is trimmed and
  capped there, and each field is dropped on the states it does not belong to:
  `detail` with no `tool`, `reason` on anything but `waiting`, `model` and `window`
  without each other. The window goes to the session's usage report
  (`usageReports`, `internal/terminal/chatusage.go`), in memory.
- **UI push** — `internal/terminal/terminal.go`: emits the global app event
  `session-status` (`{id, state, tool, detail, reason, program}`). Global rather than
  per-session because its consumers outlive any one card.
- **What `waiting` meant** — `internal/terminal/hookstate.go`, `turnLog`: the one
  report lich does not pass through as sent. A permission decision only ever
  happens inside a turn, so the report before it settles which `Notification`
  arrived: after `busy` a human is blocking an open turn and the report is
  published; after `done`, after `idle`, or after nothing at all, the session is
  merely idle at its prompt and **nothing is emitted** — no bell, no toast, no
  desktop notification. The card keeps whatever it was already showing (the
  finished turn, an inbox count, nothing), which is what an unchanged session
  should show. `waiting` itself is not recorded: it interrupts a turn rather than
  replacing it, so two permission prompts in one turn are two blocks.
  `compacting` is not recorded for the same reason: an auto-compaction runs
  inside a turn and a `/compact` between two, and the report after it is read
  against whichever it was.
- **The interrupt lich reads itself** — `internal/terminal/draft.go` and
  `Service.noteInterrupt`: no harness event says "the user stopped this turn"
  (see Known ceilings below), so lich takes it from the keystrokes going into the
  PTY, which is the one place every provider is alike. A lone `Ctrl+C` or
  `Escape` — never a byte inside an escape sequence, never one carried in by a
  bracketed paste — ends a turn `turnLog` already has open, and lich emits
  `session-status` with the state **`interrupted`**. That state is outbound
  only: the hook endpoint rejects it like any other unknown word, because it
  says something only lich is in a position to know. It is deliberately not
  `done` — stopping a turn is not finishing one, so an interrupted card must
  not wear the check a completed turn earns. Consumers that know only the
  contract states read it as "no state" and clear the indicator, which is the
  right reading for a session sitting at its prompt with nothing to show. And
  it is a fallback, never a source of truth: it only ever ends a turn lich
  heard start, so a `Ctrl+C` clearing a line at an idle prompt says nothing, and
  the provider's next report overwrites whatever it concluded.
- **The peer roster** — `internal/relay`, `Observe` and `roster.go`: reads the
  same stream raw, for two questions of its own. Which turn an errand belongs to
  is one (`s.state`, where a mid-turn `waiting` has to keep reading as `busy`).
  What each session is doing, published to an agent listing its peers
  (`Peer.State`, `lich list`, `list_sessions`), is the other — and it applies the
  same rule as `turnLog`: a `waiting` inside a turn is published, because it is
  the state that means "do not send work here", and one outside a turn is not,
  because a session idle at its prompt is the most available it will ever be.
  `compacting` reaches neither: `Observe` drops it on arrival, so a session
  compacting mid-turn keeps reading as `busy` to its errands and to its peers.
  All it leaves is a mark (`compactReminderLocked`): the report that closes the
  compaction types the errands the session still owes back at its prompt, each
  ticket with what it asked and its `lich reply` line, because a relayed task is
  a turn of the conversation and the summary may have folded its ticket away.
  Once per compaction, nothing when none is owed, and never an errand the
  session answers by finishing its turn. That is every errand at a chat, and on
  purpose: an answer that is the turn's final message needs no ticket
  remembered, so a chat is never reminded.
- **Store** — `statusStore` (`native/cmd/lich-native/status.go`): fed by the
  window's one `/events` subscription, it keeps the last state of every session,
  keyed by id. The card cannot hold it: the sidebar only draws cards for the
  active project, and a status reported meanwhile would be lost. The tool pair
  rides in the same entry (`applyTool`), read on every report so a repeat
  `busy`, which `applyState` collapses into no change at all, still moves the
  tool line. The `waiting` reason is held by the
  status store itself, beside the state it belongs to: it is the only field whose
  own state is the thing that clears it, and a second prompt in one turn moves the
  line because the store weighs the reason alongside the state. The status store
  also keeps whether each session's state has been **read**: `markSeen` is called
  for the one session whose terminal is on screen, while the window has focus, and
  a fresh report clears the mark again. Only `done` reads it — the live states say
  what they say whether or not anybody is watching.
- **Render** — `native/cmd/lich-native/sidebar_card.go` (`statusRing`) and
  `statusrung.go` (`statusRung`): read the store and draw a ring round the
  provider mark that spins (`busy` and `compacting`), is amber (`waiting`) or
  emerald (`done`); any other value, including
  `idle` and `interrupted`, clears the indicator. A `done` is drawn at two weights
  (`statusRing`, `statusStore.unread`): solid while the finished turn is
  still unread, faded once the user has watched that card. It is the same mark
  the tab badge and the notification queue read, so one session cannot be news
  in one place and read in another. A reported reason takes the waiting line's
  whole width — the amber glyph beside it is what still says "waiting on you", so
  spending the line on that phrase again would cost the card the only words on it
  the user does not already know. The tool line sits under the session's label and exists only while
  one is reported, so a card outside a turn is exactly the card it was before.
  `compacting` takes that line for "Compacting…" (`statusRung`): the
  spinner alone reads as a turn running a tool it does not name.
- **Tab badge** — `projectTabs` (`native/cmd/lich-native/projects.go`): reduces a
  project's sessions to one indicator (`statusStore.projectStatus`, ranking `waiting` over
  `busy` over `compacting` over `done`, the middle two drawn as the same spinner), shown only while the project is not the active one. A
  `done` stops badging once *that session's* card has been watched, so a project
  left with three finished agents in it still badges for the two nobody opened;
  `busy` and `waiting` badge for as long as they hold, being live states rather
  than notifications.
- **Toast + route** — `attentionToast` (`native/cmd/lich-native/attention.go`): raises an actionable toast
  that navigates to the session's card when a report says `waiting`, carrying the
  reason under the session's name, skipped for the session already focused. It reads the raw event rather than the store: the
  store collapses a repeat state into no notification, which would swallow a
  toast.
- **Desktop notification** — `notifier` (`native/cmd/lich-native/notify.go`),
  fed the same report, through the desktop's own notification server where the
  window talks to one (`desktop_notes_<os>.go`) and the backend's `system.Notify`
  (`internal/system/system.go`) elsewhere. It answers to the window's focus, not
  to the toast's rule: with the window unfocused every
  `waiting` session is unseen, the focused one included, so that exclusion does
  not apply here. The window decides, the backend only delivers: focus is a fact
  only the window holds. Gated on an opt-in (`lich.notifications.desktop`, tri-state
  so "refused" and "not asked" stay apart): the first report that would have
  notified puts the dialog instead (`layoutNotifyOptIn`,
  `native/cmd/lich-native/notify_prompt.go`), and **Settings ›
  Notifications** owns the switch from then on.

## Known ceilings

- **An interrupted turn is lich's own reading, not a report.** Three harnesses
  raise nothing when the user stops a turn — measured by driving each CLI at a
  real PTY against a stub listener and pressing the key mid-turn: Claude Code
  and Codex both go quiet after their last `busy` (Codex's rollout keeps the
  `task_started` with no completion beside it), and omp cancels the running
  tool and reports `busy` again without ever raising `session_stop`. opencode is
  the exception: an abort raises `session.status idle` within the same second,
  so its card closes the turn on its own — as a *finished* one, which is the
  only word its event has. lich therefore reads the interrupt off the PTY
  instead (below), and the state it publishes is not `done`.
- The attention toast auto-dismisses on a timer (`attentionToastDuration`); it does
  not clear when the session leaves `waiting` (user handled it in the terminal).
  Fix path: track the toast id per session and dismiss it on the next
  busy/done.
- **Two `waiting` reports for one prompt are two toasts and two desktop
  notifications.** The toast reads the raw event by design (a repeat state is no
  change to the store, which would swallow the second one), and
  `decideStatusNotice` weighs `previous` for `done` but never for `waiting` — a
  session already waiting notifies again. Harmless while a harness raises one
  event per prompt, which every one of them does today; it is the cost a client
  pays for reporting the same block twice, and the reason to dedupe on the
  client rather than here.
- **A block lich never heard start is not read as a block.** `turnLog` lives in
  memory, so a `waiting` arriving with no `busy` on record for that session — the
  first report after lich restarts under a session already mid-turn — is read as
  an idle prompt and shows nothing. Every provider opens a turn before it can ask
  for a permission, so the normal path never hits this; the card catches up on
  the session's next report either way.
- `PostToolUse → busy` recovers from `waiting` only when Claude runs a tool. Deny
  a permission and let Claude end the turn without another tool and the card
  stays `waiting` until `Stop → done`. Rare, and it self-corrects on the next
  turn.
- **Codex never reports `idle`.** It has no `SessionEnd` event (0.144.5 ships a
  schema for every other event in the table and none for that one), so a Codex
  card keeps its last indicator — and the `session-agent` mark from
  [session-start](session-start.md) — after the CLI exits. Both clear on the
  next PTY spawn, so what lingers is a check on a card whose provider has left.
  The plugin registers a `SessionEnd` hook anyway: an unknown event name is
  ignored rather than rejected, so it starts working the day Codex adds one.
- **opencode never reports `idle` either**, for its own reason: its plugin is
  loaded by the opencode server, so the event that would say "the CLI has left"
  is the server going away with the plugin inside it. Nothing survives to report
  it. An opencode card therefore keeps its last indicator until lich respawns
  that PTY, exactly like a Codex one.
- **oh-my-pi reports neither `waiting` nor `idle`.** Its extension runs
  in-process, so `idle` dies with the process that would send it, exactly as
  opencode's does. `waiting` is absent for a different reason: omp declares a
  `tool_approval_requested` event, but no real run was ever observed emitting it
  — and a report wired to an event name that never fires is one that silently
  never arrives. So an omp session waiting on a permission shows a spinner
  rather than a bell, which Settings says out loud (`pluginHints`,
  `native/cmd/lich-native/settings_updates_plugin.go`) because
  a missing bell reads as a broken install.
- **An opencode report is only as precise as the server it runs in.** The plugin
  reads `LICH_SESSION_ID` from the environment of the process it was loaded by,
  and one opencode server can hold several conversations. Sub-sessions (the
  `task` tool) are excluded by their `parentID` — without that, a sub-agent
  finishing would report `done` while the real turn is still running — but two
  *top-level* sessions in one server would both report onto the same card. A
  session lich spawns gets its own server, so this is the shape of the failure,
  not something the normal path hits.
- The desktop notification is not clickable: clicking it focuses nothing and
  routes nowhere, which is why its text names the session and the project — the
  user navigates by hand. Making it actionable is per-OS and none of it is
  cheap: Linux needs `notify-send --wait --action`, holding a process per
  notification; macOS needs lich shipped as a signed `.app` bundle with
  `UNUserNotificationCenter`; Windows needs a registered AppUserModelID with a
  COM activation handler.
- **Only Claude Code says what it is waiting for in words.** Codex's
  `PermissionRequest` and opencode's `.asked` events carry the thing being asked
  about (`tool_name`, `permission`, `action`) and no sentence, so those cards read
  a bare `Bash` or `edit` where a Claude card reads why; Crush's
  `PermissionRequest` is the same shape. oh-my-pi sends no `reason` at all,
  because it reports no `waiting` in the first place (see the two bullets above),
  so its card keeps today's "Waiting on you".
- **A reason is only as fresh as the report that carried it.** It lives beside the
  state in the window's status store, so it clears when the state leaves `waiting`.
  A window that attaches to a session already blocked takes the reason from the
  backend's snapshot (`terminal.TurnStates`, `hydrateTurnStates` in
  `native/cmd/lich-native/model.go`) along with the state. Two prompts in one turn
  do move the line: the store weighs the reason alongside the state, so a repeat
  `waiting` with different words is a change rather than a no-op.
- **The tool line names the call, not its progress.** It appears when the tool
  starts and holds that name for however long the tool runs — a 3-minute build
  and a 30ms read look identical. Nothing reports a tool finishing on its own:
  `PostToolUse` says `busy` with no tool, which by the rule above changes
  nothing.
- **Only a chat says it is compacting.** A session in its terminal, on every
  provider, looks like whatever state the compaction started in: a finished
  turn's check for a `/compact`, a bare spinner for one mid-turn. Of the chats,
  opencode, oh-my-pi, Antigravity and Cursor CLI say so only for a compaction the
  person typed.
- **A compaction typed in an ACP chat holds the card on "Compacting…"** until the
  turn ends: nothing the agent sends says the compaction itself is over. One
  that starts and ends with no turn running gets no closing report at all and
  holds it until the next turn; whether Claude Code compacts while idle over
  stream-json, as its TUI does, was not measured.
- Adding another state beyond `busy`/`done`/`waiting`/`idle`/`compacting` is a contract
  change — see the versioning note in the README.
