# Contract: notification envelope

Everything lich hands an agent arrives in one envelope, the same on all eight
providers: a task, a worker's result, a worker blocked on a permission, a merge,
an errand that ran out, every other note lich types today, and what the person
asks for from the window's buttons. It replaces the prose notes lich used to
type and the `<task-notification>` the Claude Code mod rendered.

The envelope is what lich writes; the plugin never builds one. The plugin's side
is the briefing: the text each provider is handed at spawn says what the
envelope is and how to answer it, in the prompt language
(`LICH_PROMPT_LANG`). A briefing that describes this shape is the plugin's half
of the contract.

## Shape

```xml
<lich-notification version="1" kind="worker-finished" from="Fix #412" ticket="4b9bc94e">
<status>answered</status>
<result>The handshake raced on reconnect; fixed in relay/conn.go, tests added.</result>
</lich-notification>
```

- One root element, `lich-notification`, with `version` and `kind` always set.
- Attributes carry what identifies the notice; child elements carry text.
- Tag names, attribute names and every enumerated value (`kind`, `status`) are
  English and never translated. Text inside the elements is in the prompt
  language when lich wrote it, and verbatim when an agent did (a result, a
  task).
- `version` is `1`. A change that adds a kind, an attribute or an element keeps
  `1`; one that renames or removes any of them moves it.

### Attributes

| Attribute | On | Meaning |
|---|---|---|
| `version` | every kind | `1` |
| `kind` | every kind | one of the kinds below |
| `from` | every kind but `merged` and `request` | the label of the session the notice is about (the asker on `task`, the worker otherwise; the predecessor on a `handoff` notice) |
| `session` | every kind but `merged` and `request` | that session's lich id, which `send_to_session` and `close_session` take |
| `ticket` | `task`, every `worker-*`, `expired` | the errand's ticket |
| `answer` | `task` | how the worker's answer is taken: `last-message` (its turn's final message is the answer, nothing to call) or `reply` (call `reply_to_session` with the ticket) |
| `truncated` | `worker-finished` | how many characters of the result were cut; absent when nothing was |
| `pr`, `branch` | `merged`, `notice` about a pull request, and the `request` topics `conflicts`, `checks` and `review-thread` | the pull request number (a GitLab merge request's `!N` number) and its branch |
| `base` | `request` with topic `conflicts` | the branch the pull request merges into |
| `url` | `request` with topic `browser-notes` or `issue` | the page the notes were left on, or the issue |
| `image` | `request` with topic `browser-notes` | the path of the sketch the person drew on the page, when there is one |
| `issue`, `title` | `request` with topic `issue` | the issue's number and title |
| `title` | `notice` with topic `routine` | the routine's name |
| `topic` | `notice`, `request` | what the notice is: `checks-failed`, `checks-passed`, `review`, `scheduled`, `usage-reset`, `compacted`, `unanswered`, `loop`, `handoff`, `edit-overlap`, `merge-conflict`, `routine`, `bot`, `channel`, `channel-task`; what the request is: `conflicts`, `checks`, `review-thread`, `review-comments`, `browser-notes`, `issue`, `resume` |

### Kinds

| Kind | Sent to | Children |
|---|---|---|
| `task` | a worker, when its task is handed over | `<summary>` when `answer` is `reply`: one line saying to answer with `reply_to_session` and this ticket (`"$LICH_BIN" reply <ticket>` where the session has no lich MCP tools); then `<prompt>` |
| `worker-finished` | the asker | `<status>answered</status>`, then `<result>` in a chat or `<summary>` in a terminal (see Delivery) |
| `worker-failed` | the asker | `<status>failed</status>`, `<error>`: that the worker's turn ended without an answer, and that what it produced is read in its card |
| `worker-stopped` | the asker, when someone other than the asker closed the worker | `<status>stopped</status>`, `<by>`: the label of who closed it, or `user` |
| `worker-waiting` | the asker, once per block | `<status>waiting</status>`, `<request>`: what the worker is blocked on (a permission, a question) |
| `expired` | the asker, when a ticket ran out unanswered | `<status>expired</status>` |
| `merged` | every live session of the checkout, and the session that opened it | `<summary>` |
| `notice` | the session it concerns | `<summary>`, and `<prompt>` when the notice carries a task (a scheduled prompt, a watch's prompt, the continuation after a usage reset, a handoff note's sections, a bot's routine); a `routine` notice adds `<check>` with what its check command printed, or `<news>` with what an event routine found, one line per item, a `channel` notice one `<message>` per unread line it carries, oldest first, each `author: text`, except a member joining or leaving, which has no author and is lich's sentence alone (`Cleber left the channel: …`), the name in it on one line, cut to 80 characters and with `<` written `&lt;`; a post or handoff line carries `id` (what `channel_reply` takes) and, when it answers another, `reply-to`; and before them, on the first wake of a seat's new conversation, one `<earlier>` per message before them (already read, or left out as older), in the same shape and within the notice's 6,000 characters, and a `channel-task` notice those lines with the handoff itself as `<task>` |
| `request` | the session the person acted on, as their own turn | `<summary>`: the box's title; zero or more `<item>`, one per row of the box's list; `<prompt>`: the whole text the agent acts on |

`request` is what lich writes when the person clicks an action in the window:
resolve a pull request's conflicts, fix its failing checks, address review
threads, send a batch of review comments or browser notes, start on an issue,
continue a turn lich ended under (`resume`, sent once however often it is asked).
It starts the person's turn, and no ticket or answer is owed. The window sends
what was asked (`relay.Request`); the backend words it in the prompt language,
so one composer writes every envelope. One the person sends at once
(`relay.RequestNow`: the arrow on a comment in the file editor) goes into the turn
the session's chat is running (see Delivery). Each `<item>` carries its row in
attributes and its excerpt as text, and is self-closing when it has none:

| Topic | Item attributes | Item text |
|---|---|---|
| `conflicts` | `path` | none |
| `checks` | `check` | none |
| `review-thread` | `path`, `lines`, `id`, and `outdated="true"` on a thread on code that moved | the thread's first comment |
| `review-comments` | `path`, `line` | the comment |
| `browser-notes` | `label`, `url`, `selector` | the person's note, none for an element they only marked |
| `issue` | (no items) | |
| `resume` | (no items) | |

A checks request names at most eight checks; the rest are counted, in the
summary and the prompt alike, and only the named checks are items. A
`review-comments` or `browser-notes` request ends its prompt with the note the
person wrote to close it, when there is one.

`notice` carries every other note lich types today (`internal/prompt`): a
pull request's checks or a new review, a scheduled prompt, a usage limit that
reset, the errands a compaction may have summarised away, a turn that ended with
requests unanswered, a loop warning between two sessions, a file another
session wrote minutes before this one did (`edit-overlap`, the answer of a
[session-touched](session-touched.md) report rather than a typed note), a merge
that conflicts with the session's work (`merge-conflict`, answered the same
way), and the
note a session hands its successor (`handoff`: a notice and not a task, since nothing is owed
back to a session done with the work). A scheduled prompt gets its envelope
whether it is late or on time: its summary says when it was due, and how late
when it is.
`topic` is its one structured field; a new topic is a new value, not a new
version.

`worker-waiting` tells the asker; it does not hand it the decision. Answering a
worker's permission from the asker is not part of version 1.

### Text

- Attribute values are escaped, an `<item>`'s included: `&` as `&amp;`, `<` as `&lt;`, `>` as `&gt;`,
  `"` as `&quot;`.
- Element text goes in **unescaped**, byte for byte as written, an `<item>`'s
  included. The model reads
  the envelope as text, not through a parser, so an escaped `a && b` would reach
  it as `a &amp;&amp; b`; a `</result>` inside a worker's message still reaches
  the model as written (measured with the mod's `<task-notification>` on Claude
  Code 2.1.289). The envelope is therefore
  not well-formed XML by design, and nothing should parse it as XML.
- `<news>` is the exception. Its titles, names, branches and comments are
  written by whoever can write on the forge, so in each field `<` goes in as
  `&lt;` (the only character escaped), a run of control characters or line
  separators becomes one space, and what passes 600 characters is cut with `…`.
  One item is one line, and nothing in it closes the envelope or opens another.
- Tabs and newlines stay as they are; nothing is wrapped in CDATA.
- `<result>` holds the worker's final message, cut at 4000 characters, the cut
  `terminal.LastTurnSaid` already makes. The rest
  is collected whole with `wait_for_answer` and the ticket; `truncated` says how
  much is waiting there.
- `<prompt>` holds the task as sent, under the 8 KB `send_to_session` already
  caps it at.
- Every errand is a `task`, whoever sends it: an `open_session` with a prompt,
  `send_to_session`, `lich send` or an extension.

## Delivery

| Where the session runs | How the envelope arrives |
|---|---|
| Chat (GUI), the seven providers with one | the chat's next user message, queued while a turn runs and sent when it ends; never written into the running turn, but for a request sent with `relay.RequestNow`, which goes in as the queue's Send now does |
| Terminal (TUI), every provider, Crush always | typed at the prompt by the relay, with every trap the typed-delivery ceilings describe |

In a terminal, a `worker-finished` leaves `<result>` out and the envelope's
`<summary>` says to collect it with `wait_for_answer` and the ticket: a long
report typed into a TUI is what the relay avoids
(a provider may collapse it, and on Windows a newline inside it may submit half).

Several envelopes ready at once go in one message, oldest first, one blank line
apart. A `task` is never batched with another kind, but for the `loop` notice
that warns about it, which rides behind it in the same message.

## Which errands use it

Every errand, not only a native subagent turned into a card: a task handed over
by `open_session` with a prompt, by `send_to_session` or by `lich send` arrives
as a `task` envelope, and its worker's outcome reaches the asker as a `worker-*`
envelope. `answer="last-message"` applies to all of them wherever lich can read
the worker's final message (its chat driver, or `terminal.LastTurnSaid` in a
terminal), so a worker on any provider answers by finishing its turn, the way
Paseo's `notifyOnFinish` works. `reply_to_session` stays for the worker lich
cannot read (Cursor in a terminal, and a Crush below 0.99.0, which reports no
turn end) and
for answering before the turn ends. The first answer wins: a
`reply_to_session` and the turn's end each close the errand by the same path,
and the later one is dropped. A turn that ends
while an errand of the worker's own is still out answers nothing; the turn its
outcome starts is the one that answers. So does a turn that ends with work of
the worker's own still running in the background, a command (the gate run in
the background while it waits) or a native subagent: its last words are the
interim ones, and the turn the work's end starts is the one that answers. lich
knows of that work only where the provider says so: Claude Code's chat
(`background_tasks_changed`) and its `Stop` hook (`background_tasks`, sent as the
`done` report's `background`, [session-state.md](session-state.md)); oh-my-pi in
a terminal and Cursor CLI's chat hold the turn's end themselves until the work is
done. Everywhere else a turn's end answers as before (docs/ceilings.md).

## Fixtures

[`fixtures/notification.json`](fixtures/notification.json) holds the envelopes
lich writes, byte for byte, one per kind and view, with the escaping and the
batching cases, in English (the prompt language's source). lich's composer is
asserted against it.
The plugin builds no envelope, so it has no side to test; its briefing is
checked by reading.

## lich server side

- One new composer in `internal/relay` builds every envelope; no other code writes
  `<lich-notification`. The texts lich writes inside it come from the prompt
  catalogs, like every agent-facing string.
- The chat drivers (`internal/chat`) take an envelope as a user message: Claude
  Code's stream-json `user` message, Codex's app-server `turn/start` input,
  ACP's `session/prompt`. The queue is the chat's own (`queued`).

## Known ceilings

- An agent can still ignore an envelope: nothing in it is enforced, it is text
  the model reads. The briefing is the only thing teaching it the shape.
- A TUI delivery is typed, so a long envelope reaches a provider that collapses
  a paste (Claude Code's `[Pasted text #1 +40 lines]`) as a placeholder on
  screen; the model still gets the text.
- A Codex or Kiro session gets the short spawn briefing, not lich's MCP
  instructions (ceilings.md), so on those two the envelope's explanation must
  fit in that briefing.
