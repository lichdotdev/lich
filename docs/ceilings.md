# Known Ceilings

Deliberate limits and shortcuts, and the traps they set. A bullet earns its place by naming something that breaks
work when nobody knows it and that the call site never shows. The mechanism and the history stay in the code and
`CHANGELOG.md`; this file is the trap alone. Provider-specific behaviour is reference, not a trap, and lives in
[`providers/`](providers/).

## Spawn, start and resume

- **`LICH_WORKTREE_PORT` is reserved, never held** (`internal/terminal/worktreeport.go`): the number is a name the
  checkout owns, nothing binds it, and anything on the machine can take the port before the dev server starts.
- **A session is ready for work only once its agent reports from its own prompt, where it can**
  (`internal/terminal/startgate.go`): in a fresh worktree several providers ask a question first (trust the
  folder, initialize the project), and anything typed then (a relayed task, `lich open --prompt`, a scheduled
  prompt, an issue or pull request handed over, a handoff note) goes into the question, with the Enter behind it answering it
  (what each provider then does: `docs/providers/`, Spawn). Claude Code, Cursor CLI, oh-my-pi and Kiro CLI stay
  unready until their session-start report, which their hooks send only from the agent's prompt. That hold needs
  lich-plugin's hooks in the provider: without them nothing would ever release it, so nothing is held and the
  typed text lands in the question. Claude Code and Cursor CLI are not held in a folder lich reads as trusted
  already (`trustAnswered`): no question is coming, and the quiet screen is the answer. The hold trusts the
  plugin on disk at spawn to be the one that process runs, so a session whose provider came up without the hooks
  (the plugin reinstalled while it started) stays unready until the delivery runs out: on Claude Code and Cursor
  CLI only in a folder not trusted yet, on oh-my-pi and Kiro CLI always. Codex, Antigravity, Crush and opencode
  report nothing before their first turn, so a quiet screen is still all lich has for them.
- **A card whose Antigravity settings turn the Shared Server on is pinned off, and only then**
  (`antigravityStatusLineArgs`, `internal/terminal/antigravity_statusline.go`; measured on 1.6.0, 2026-12-18): when
  the home's `settings.json` carries `sharedServer` as `attach` or `auto-start`, the per-session `--settings` adds
  `"sharedServer": "off"`, so each card still gets its own `agy`. Left on, a terminal from another project attaches
  to the server the first one started, and that server outlives every card: closing the first with SIGTERM, as
  lich does, left the server and the second terminal running, and nothing stopped the server afterwards. Not
  measured (it needs a turn on a signed-in home): whose environment and sandbox an attached session's tools run
  in. If they are the server's, a confined card could run unconfined and its hooks could report to the wrong
  card. The key goes out only where the file already has it because an agy that does not know a `--settings` key
  exits at start (measured on 1.6.0 with an unknown key; 1.5.15 refused plugin keys the same way), and one that
  wrote the key knows it; without it the setting is off, and `--no-server` would fail the same way on an older
  agy. A session lich starts without its binary gets no `--settings` at all. The chat (`agy acp`) never
  attaches, whatever the setting. What is lost: `/detach`, and a turn that keeps running after its card closes.
  On the other seven providers nothing shared starts at idle. oh-my-pi's daemon (`omp ps`) comes up only when a
  turn starts a named service, and each service carries a lifetime (`persist`, `session` or `detached`) that the
  agent or the person sets, so one that outlives its card is what they asked for; lich signals only the `omp`
  process of the card. That a service survives its card was read in omp 19.1.1's help and strings, not run.
- **Kiro CLI 3 runs on its V2 engine, and a V3 conversation does not open in lich**
  (`internal/terminal/kiro_engine.go`): 3.x opens V3 unless told otherwise, and V3 files its conversations under
  `~/.kiro/sessions/<hash>/`, while lich reads `~/.kiro/sessions/cli/` for resume, context and search. So from 3.0.0
  on a terminal gets `--v2` and a chat `--agent-engine v2`, **even for someone who chose V3 in Kiro's settings**:
  the choice still holds for a Kiro started in a shell, and lich has no setting to follow it while it cannot read
  V3's conversations. What is lost: a conversation started on V3, in a shell or by an earlier lich, cannot be
  resumed from a card (`kiro-cli chat --v3 --resume-id <id>` in a shell opens it), V2 gets no new features from
  Kiro, and the hooks only V3 has (`PermissionRequest`, `SessionEnd`, `SubagentStop`, `PreCompact`, `PostCompact`),
  which would report waiting, idle and compaction, stay unused. The version comes from `kiro-cli --version`: one
  that cannot be read, or takes over two seconds, gets no flag, and a 3.x then opens on the engine Kiro picks. Kiro
  CLI only: no other provider has a second engine to choose.
- **A handoff leaves two sessions in one checkout** (`internal/spawn/handoff.go`, `internal/cli/handoff.go`):
  `handoff_session` and `lich handoff` never close the caller, so until the user does, both agents can edit the
  same files; the caller is only told to stop. The note is the caller's own account of its work, checked against
  nothing, and waits 45 seconds for the successor's prompt (inside the 120 seconds an MCP client gives the call),
  where a relayed task waits five minutes; past that the session is open without it. The successor inherits the
  model, effort, ultracode and profile the caller was opened with or last picked in its chat, not one switched
  inside its terminal (`/model`). It
  reaches every provider through spawn and `relay.Submit`. The successor always starts on the caller's profile,
  because lich moves work to another account only on the user's click; a `profile` on the call is only a suggestion
  put to the user as a toast once the successor's first turn has ended, so its button works when it appears: the
  first turn runs on the caller's account (`internal/terminal/limit_switch.go` `SuggestProfile`, the same offer as
  a usage limit's and the same `TakeProfileOffer`). It reaches the providers whose conversations can change profile where they have
  profiles: Claude Code, Codex, Antigravity, oh-my-pi, Cursor CLI (Linux and Windows) and Kiro CLI (Linux only). Crush has no profiles and opencode's conversations cannot move, so there the suggestion is dropped and the result
  says why, and the handoff goes on. Whether the profile is logged in is not checked. The toast waits for a `done`
  with a turn open, whichever turn that is: all six report one through lich's hooks, so a session of any of them
  without its lich plugin or extension installed, or a Codex turn a usage limit ended (Codex reports no end for
  those), never shows it, and the card's Continue in stays available. Unlike a limit's, the offer stands through
  later turns: a click on one that started since is Continue in's own refusal naming the turn, and the offer goes
  back to waiting and shows again when that turn ends, because the click took the toast down. A toast standing when
  the backend restarts is forgotten by the process and refused on click.
- **opencode 2 is told apart by its `--version`, and every 2.x session runs a server of its own**
  (`internal/providers/version.go` `IsOpencode2`, `internal/terminal/opencode2.go`): 2.x keeps 1.x's binary name,
  config and database but not its argv, so the spawn asks the binary for its major, once per path, size and
  modification time. A wrapper whose `--version` answers for another opencode than the one it runs (a
  version-manager shim that picks one per directory) spawns with the other generation's argv, which dies on an
  unknown flag. A 2.x session runs `--standalone`, because the background service 2.x attaches to by default
  holds the environment of whichever command started it, which would leave a session without its profile, its
  model or lich's MCP server. The price is that a lich session is not on that service, so the user's other
  opencode clients (`opencode pair`, the desktop app) do not see it, and each one boots a server of its own. A
  fork goes through 2.x's own route (`POST /api/session/{id}/fork`, run before the spawn) because its terminal
  interface has no `--fork`; a fork that route refuses is refused, not reopened as a resume.
- **A reasoning effort is refused where the TUI would drop it, and never validated**
  (`internal/terminal/command.go`, `effortFlags`): `lich open --effort` and `open_session`'s `effort` are refused
  for opencode, Crush and Cursor CLI, whose interactive CLI takes no level, rather than handing back a session on
  its default (why each: `docs/providers/`, Spawn). The level itself is never validated,
  so a misspelled one is each provider's to handle, and most start without a word.
- **An ultracode turned off inside a Claude Code session comes back on its next restart**
  (`internal/terminal/command.go`, `ultracodeArgs`): Claude Code drops ultracode on `--resume`, so lich passes it
  on every spawn (`docs/providers/claude.md`, Spawn), and nothing turns it off for one session while the
  provider-wide switch is on.
- **A new chat's model and effort come from its project, else from the profile it is born in, never from another
  profile** (`internal/store/settings.go`, `ProviderModel`): Personal's are the provider's global keys and a named
  profile's are its own (`provider.<id>.model@<slug>`), so a profile with none set starts on the provider's default
  even when Personal names Opus. That is the point: an account on a smaller plan must not inherit a larger one's
  model. The list to pick from is
  one per provider, what its last chat offered under whichever profile, so a smaller account can list a model it
  cannot run. Terminals read none of this.
- **A model or effort is a birth value, and some providers forget it on resume** (`internal/terminal/command.go`,
  `modelArgs`, `effortArgs`): lich passes neither when it resumes or forks a conversation, because a `/model` or
  `/effort` typed inside the session is the user's decision and re-sending the birth value would undo it. A pick
  in the session's chat replaces the recorded model and effort, which a new conversation reads, and which a chat
  sets again over the protocol each time it opens, a lich restart included (`internal/chat/options.go`,
  `storedCarry`): the birth, a pick in the chat and any change the open chat hears of are recorded, a `/model` or
  `/effort` typed in it included, on every provider as it reports one: Codex in `thread/settings/updated`, the ACP
  servers (Antigravity, opencode, oh-my-pi, Crush, Cursor CLI, Kiro CLI) in `config_option_update`, and Claude Code
  on no line, so lich asks `get_settings` again after each of its local commands (not measured against a real
  Claude Code). A provider that offers no effort (opencode's TUI, Crush, Cursor CLI) records none. A `/model` or
  `/effort` typed in the terminal is not heard, and the recorded value undoes it the next time the chat opens. A terminal's resume still leaves them to the provider. Claude
  Code's effort and all of Antigravity resume on the saved default rather than on the conversation's (each
  measurement in `docs/providers/`, Spawn), so a change made inside the session survives while a level or model
  lich set at birth falls back to that default. Cursor CLI also writes whatever model a spawn or resume runs on into
  `cli-config.json` as the default for every later `cursor-agent`, so `lich open --kind cursor --model` changes
  the user's Cursor default too.
- **Start new leaves the old conversation reachable only through History search**
  (`native/cmd/lich-native/exit_toast.go`): once the new conversation's session-start report arrives, the backend
  writes its id over the card's `provider_session_id`, and nothing on the card points back at the old one. Start
  new asks no confirmation for that reason.
- **A provider's "trust this folder?" answer is carried only where lich can find the person's own answer,
  and a confined session is told to skip the question** (`internal/claudeprofile/trust.go`,
  `internal/terminal/cursor_trust.go`, `antigravity_trust.go`, `crush_init.go`, `confinedEnv` and
  `confinedTrustArgs` in `internal/terminal/sandbox.go`; each provider in `docs/providers/`, Spawn and Sandbox):
  before a spawn into a worktree or a profile lich writes a provider's trust for the folder only when the person
  already trusted it in Personal or trusted its main checkout, and it never trusts a folder nobody trusted. A
  confined session skips the question, because what it guards against, a folder's own settings running on the
  machine, is what the sandbox confines; on Cursor CLI and Antigravity skipping it writes the trust down, so a
  folder once opened confined stays trusted outside the sandbox too. Whether Codex's trust and Cursor CLI's
  `--trust` loosen anything beyond the question was not measured.
- **A session runs its chat or its terminal, never both, and only the providers in `chat.Kinds` have a chat**
  (`internal/chat`, `internal/terminal/chat.go`): the structured modes keep no lock on a conversation, so two
  processes on one would write one transcript from two histories; a switch stops one side, waits for it to exit
  and resumes the other, and refuses while a turn runs. Each speaks over stdio: Claude Code's stream-json, Codex's
  app-server (`codex_*.go`), or ACP for the other six.
  A Codex chat's thread is the rollout `codex resume <id>` opens, both ways (measured on 0.170.0: a thread the
  app-server opened took a turn in the TUI, and one the TUI wrote reopened in the app-server); `codex exec resume`
  of an older Codex refuses these threads (`paginated_threads is not supported yet`), and lich never runs it. A
  Codex resume that fails leaves a notice and opens a new thread. app-server takes the terminal's `-c` overrides
  (trust, briefing, lich's MCP server) and no other flag of lich's, so a checkout that skips permissions opens the
  thread on the never-ask, no-sandbox policy over the protocol. Cursor CLI's ACP server was measured only up to its login, so its chat is wired
  and unverified. A resume is checked after the switch: an ACP load that fails or replays nothing (Kiro was
  measured opening a new conversation in silence) and a Claude Code `system/init` naming another id each leave a
  notice, but Claude Code names its conversation only once the first message is sent, so until then the only
  check is that the transcript exists. An ACP server takes far fewer flags than its terminal: lich passes only
  what each `acp --help` lists, sets the birth model and effort over the protocol, and answers every permission
  yes itself where the checkout skips permissions, on every provider, a skip flag on its argv or not: Claude Code
  launched with `--dangerously-skip-permissions` still asks through `can_use_tool` (a compound Bash command with
  `default_to_no`, 2.1.331), and a chat that skips permissions shows no permission card. lich serves no ACP client
  method (`fs/*`, `terminal/*`): a file the agent asked lich to write would land outside the sandbox. The text of
  lich's own notices is English, like backend error text.
- **A chat draws a tool call running only when its provider reports the call before its end, and times it only
  when someone saw it end** (`internal/chat/conversation.go`, `claude.go`, `codex.go`, `acp.go`): Claude Code's
  stream-json writes the `tool_use` before the tool runs and Codex's app-server sends `item/started`, so both show
  the call as it starts. An ACP server reports a call with `tool_call`, pending or in progress, and the chat draws
  it at once; that each of Antigravity, opencode, oh-my-pi, Cursor CLI and Kiro CLI sends it before the end was not
  measured, and one that reports a call only once finished shows it ended, with no running time. The time a call
  took is its result's time in a Claude Code transcript, and otherwise the moment lich first saw it ended live: a
  conversation read back from Codex or an ACP server carries no end, so its calls show no time. A call the
  provider left running when its turn ended (interrupted) ends at the turn's end, live; read back, it has no end.
- **A chat call's output is its two ends, not the whole** (`internal/chat/tool.go`, `keptEnds`): past 4,000 bytes
  (`outputLimit`, lich's own) the first 1,000 and the last 3,000 are kept, cut at a line where one is near, and the
  middle is gone: `ChatToolCall.OutputEnd` is how the window knows. Terminal escapes and control characters are
  stripped and a line a `\r` rewrote keeps its last writing, so colors and progress bars do not show. Every
  provider's chat cuts the same way; a call whose provider sends no output does not open. The 8 lines a failed call
  shows are lines of the text, so one long line wraps whole. No key leads from the composer into the conversation's
  rows.
- **A chat edit is numbered only where something proves where it sits** (`internal/chat/place.go`,
  `ChatToolCall.Unplaced`): Claude Code's result says it (`structuredPatch`, live and read back) and Codex's patch
  carries it. Otherwise, a Claude Code edit waiting or running and every ACP edit (Antigravity, opencode,
  oh-my-pi, Cursor CLI, Kiro CLI) are placed by reading the file, on the backend's machine, while the session
  works: the text before or after the edit must stand in it exactly once. A text that repeats, a file that changed
  since, one past 4 MiB, a conversation read back from an ACP server, or a Claude Code edit read back with no
  patch draws with no line numbers. A new file's are its own.
- **A chat draws a call to one of lich's own tools with its icon, verb and session link only on Claude Code and
  Codex** (`native/cmd/lich-native/chat_lich.go`, `internal/chat/claude.go` `claudeTool`, `codex_items.go`
  `argsTitle`): the window knows a lich tool by the name it is called under (`mcp__lich__…`, and the single
  underscore and bare forms `toolline.go` lists), and a session by the `session` argument read into the call's
  title. An ACP chat names a call after its kind, or Antigravity's `call_mcp_tool` and Kiro CLI's own name, and
  titles it as its server does, so on Antigravity, opencode, oh-my-pi, Crush, Cursor CLI and Kiro CLI a lich call is a
  plain MCP call. The pill shows only when the session is still open and its label is unique
  in the project, and a failed call keeps its row so its reason shows.
- **A chat makes a file's name a link only when the checkout's listing holds it**
  (`native/cmd/lich-native/chat_paths.go`): the listing is git's, so a file git ignores or one outside the
  checkout stays code, with no Show in Code to reach it, and so does one the listing has not been read again for.
  A chat opened before its first listing arrives draws its paths as code, then as names. A name several files end
  in opens the list of them, with no Show in Code or Copy path. A sent file with no picture shows no size on a
  server (`chat_attach.go` `fileFacts`).
- **A chat draws a compaction only where its provider reports one, or where the person typed the provider's own
  command for it** (`internal/chat/compaction.go`, `claude_compact.go`, `codex_compact.go`, `acp_compact.go`):
  Claude Code (2.1.330) and Codex (0.170.0) report a compaction's start and end, typed or automatic, with the
  tokens on each side (Claude Code's `compact_boundary`, Codex's token usage before and after). Kiro CLI (2.21.0)
  reports it in `_kiro.dev/compaction/status`, with no token count: its metadata gives a percentage alone. lich
  advertises ACP's `session.compaction` and reads `compaction_update`, which Crush (1.2.1) alone sends, for the
  compactions it runs by itself: live and read back, with its summary, whose end keeps Crush's own `<compaction_info
  …/>` tag. Its ACP lists no /compact, so one typed there reaches the model as text, and a chat read back after a
  compaction in the middle of a turn shows the line Crush gave its agent ("The previous session was interrupted
  because it got too long…") as a message of the person's.
  Antigravity (1.5.14), opencode (1.19.4) and oh-my-pi (18.8.9) say nothing of a compaction: a /compact the person
  types (or opencode's /summarize), where the agent lists it, makes its turn the compaction, done when the turn
  ends, its tokens the agent's `usage_update` before and after where it sends one; a compaction they run on their
  own draws nothing, and oh-my-pi's "Compaction complete" reply stays a message. Cursor CLI gets the same for a
  /summarize its command list offers, not measured. In its terminal, Crush's card does not say it compacts: its
  PreCompact and PostCompact take no matcher, and one fixed closing state cannot tell a `/compact`
  at the prompt from an auto-compaction mid-turn (`docs/hooks/session-state.md`, compaction). Read back, a Claude Code compaction comes
  from the transcript's boundary and summary, and a Codex one from its `contextCompaction` item, typed when its
  turn holds no message of the person's; an ACP agent draws one only where its replay sends `compaction_update`.
  Codex runs `thread/compact/start` as a turn of its own (measured on 0.170.0): a failed one never completes its
  item, and the failed turn ends it with its reason. Not measured, read from the binary: Claude Code's live order
  of its compaction lines, its live `post_tokens`, and that it lists /compact at initialize. A compaction a chat
  draws live reaches the card and the relay as `compacting`, once per compaction, and as `busy` again when it ends
  inside a running turn (docs/hooks/session-state.md); one read back reaches neither, and a session in its
  terminal reports no compaction on any provider.
- **The start screen's message box knows only what lich knows before an agent runs** (`start_screen.go`): `@`
  files and `#` refs complete, `/` commands do not, and `!` and lich's own `/resume`, `/mcp` and the like are sent
  to the agent as text. No mode either: the first message runs on the agent's default. A model or effort is offered
  only once a chat of that agent listed them, and a server with an older lich ignores the pick and lists no recent
  conversations. What is typed lives in the window's memory, gone with a restart, and a pasted image removed from
  the box stays in the temp folder.
- **Crush has a chat from 1.2.0, the release that added `crush acp`, and an older one keeps its terminal alone**
  (`internal/chat/service.go` `Offers`, `internal/providers/version.go` `CrushHasACP`): lich asks the binary
  `--version`, and one it cannot read counts as old. The window's list of chats goes by the binary Global names and is
  read as the window connects, so an updated Crush shows GUI | TUI on the sessions already open after the window is
  opened again; a project with a binary of its own is born, switched and refused by that one. A session on its chat
  whose Crush was downgraded opens to an error naming the version, and keeps the switch back to its terminal. Measured
  on 1.2.1 on Linux against a local model, never a real account: the conversation is the one `.crush/crush.db` holds,
  resumed from the terminal and back under one id. What its ACP does differently:
  - An error's message is its code's name ("Internal error"), so lich shows the reason in `data.error`.
  - A permission names its call by id alone, so the box says what the call itself reported.
  - A question has no field for the person's own words, but takes them in place of a choice; its context stands over
    the question; a yes or no is drawn with the window's own words.
  - Moving to a model that takes no images drops the image from the message with nothing said, and whether Crush takes
    images at all is fixed when the chat starts, by the model it starts on.
  - The count of context on the first turn can include the call Crush makes to name the conversation.
- **A new session is born as a chat only where its provider is in `chat.Kinds`, and a fork never is**
  (`internal/store/sessionview.go`, `internal/spawn`): the store writes the view with the row, a chat unless the
  global `session.view` (Settings › Providers › New sessions open as) asks for the terminal, so the window, the
  `lich` CLI, `open_session` and a handoff all get it from the same insert. A provider outside `chat.Kinds`, and a
  Crush below 1.2.0, opens
  its terminal whatever the setting says. A fork opens its terminal too (`MarkForked` clears the view): its first
  start branches its source's conversation, and only the terminal's resume flag does that; the chat resumes a
  conversation, it cannot branch one. The setting decides the birth only: a resumed or restored session keeps
  the view it had.
- **An agent forks only its own conversation, and only on Claude Code, Codex, opencode and Antigravity** (`internal/spawn/fork.go`):
  `lich open --fork` and `open_session`'s `fork` branch the caller's conversation (`providers.SupportsFork`); the
  other four are refused, as the window's Fork is. The fork runs the caller's agent on the conversation's own model
  and effort, so naming a kind, model, effort or ultracode is refused rather than dropped, and so is another
  project. Without a worktree it opens in the caller's checkout, where both agents edit the same files. Into a new
  worktree it starts at the branch's last commit: the window's Fork carries the source's uncommitted work
  (`seedWorktree`), and this does not. A caller with no conversation yet, or one its provider pruned, is refused.
- **A chat goes back to an earlier message only on Claude Code, and puts files back only for edits its Write
  and Edit tools made in a chat spawned with checkpoints** (`internal/chat/rewind.go`, `claude_rewind.go`,
  `docs/providers/claude.md` › Chat rewind): `chat.Rewind` takes the message and every one after it out, then
  starts the chat again on the conversation, so the window reads what Claude Code resumes. The other providers
  refuse it for now, and `chat.RewindKinds` leaves them out, so their messages' menu has no Edit from here. It is refused while a turn runs or the agent has work in the background, since only ACP's
  draft promises to stop the work of the messages it takes out, and while it runs the chat takes no message.
  Claude Code takes back one line per call, newest first: a refusal part way leaves the conversation cut there,
  and the chat restarts on it and says so (`ChatRewound.Partial`). The files go back after the conversation, so a refused cut leaves them
  alone; once the conversation went back, the message comes back for the box even if the files or the restart
  failed. An edit made through Bash, or by a chat spawned before lich turned checkpoints on, never comes back.
  The strip offers to put files back only where Claude Code's dry run lists some; that the rest stay is said only
  when a call of the conversation shows a file changed, and an older backend's chats offer no rewind at all.
  The conversation read back leaves out what a rewind cut, but the cost and token ledger keeps it: those answers
  were billed.
- **A session drawn as a chat takes the relay's tasks and notes as its next message, and nothing that needs its
  terminal** (`internal/chat/relay.go`, `internal/terminal/chatprompt.go`): `ChatPrompt` hands the text to the
  chat, which sends it at once or queues it, oldest first, behind the turn running; the receipt is acked when its
  turn starts. What still needs a terminal refuses a chat with an error rather than writing nothing: Insert types
  at a prompt a chat does not have. A chat's process starts when the window shows it, at
  its birth, or on the first message the relay holds for it (`ChatOpened` starts it, and the next poll delivers):
  a chat nobody opened since launch is in the roster, and the message waits the few seconds its agent takes to
  resume. Shown, only a Claude Code chat draws its conversation before its agent is up: `History` answers with
  the transcript lich reads itself and the handshake ends behind it (`begin`), while Codex and every ACP provider
  replay the conversation in the handshake, so theirs appears once the agent is up. An ACP
  chat opens its conversation with no MCP servers of its own (`mcpServers: []`), so whether its agent answers a
  task with lich's tools rests on the provider loading lich's registration in its ACP mode, which was measured on
  Crush alone (1.2.1, whose `crush acp` loads the servers and hooks of `crushrc`); Claude Code's chat is given
  `--mcp-config` like its terminal.
- **A chat says its turn waits on other sessions only while the turn is blocked in one of lich's own waits, and
  only Claude Code is known to reach them from the chat** (`internal/relay/awaiting.go`,
  `native/cmd/lich-native/chat_awaiting.go`): the relay announces `session-awaiting` while a `send_to_session`
  that waits or a `wait_for_answer` holds the call, naming the sessions it waits on. A turn that handed its work
  to subagent cards and ended is not blocked, so it keeps the chip rather than the line, and a window that
  connects mid-wait shows nothing until the next one: the event is live, never replayed. An ACP chat opens with
  no MCP servers of its own (above), so on Antigravity, opencode, oh-my-pi, Cursor CLI and Kiro CLI the line
  shows only if the agent loaded lich's registration, which was not measured (Crush's loads it, above), and a Codex
  chat calling lich's tools was not verified either. Only sessions still working or waiting on the person are
  named: one that finished leaves the line though its ticket stays open until the turn collects it, and with
  none left the strip shows the chip.
- **A message the chat's queue forces into the turn running reaches the agent in that turn only on Claude Code
  and Codex** (`internal/chat/service.go` `Steer`, each driver's `follow`): Claude Code reads a user message
  written mid-turn, and Codex takes it as `turn/steer`. ACP takes no message during a turn, so on Antigravity,
  opencode, oh-my-pi, Crush, Cursor CLI and Kiro CLI forcing stops the turn and sends the message as the next one. The
  queue itself is the window's (`native/cmd/lich-native/chat_queue.go`): on Claude Code and Codex it is steered,
  joined, into the turn when a tool starts (`steerQueue`), which the agent reads as that tool ends, as Claude
  Code's own queue does (measured on 2.1.331); a fast tool can end before the steer lands, and the message then
  waits for the next tool or becomes the next turn. Steered, it is shown in the chat at once and can no longer
  be edited or dropped. Elsewhere, and with no tool in the turn, it is sent, joined, when the turn ends as
  anything but stopped, and lost if the window closes before. The arrow on a comment in the file editor goes the same
  way (`relay.RequestNow`, `Service.SteerRunning`); a session in its terminal has it typed at its prompt like the
  batch, for the agent's own queue to hold. The batch itself waits for the
  turn's end in every chat.
- **A chat runs a line that starts with `!` as the person's own shell command only on Claude Code, Codex and
  opencode 1, and has no `#` memory line on any** (`internal/chat/shell.go`, `claude_shell.go`, `codex.go`
  `shell`, `opencode_shell.go`, `native/cmd/lich-native/chat_shell.go`): each runs it the way its TUI's `!` does,
  with no model and no permission check, through its structured mode, measured on Claude Code 2.1.330, Codex
  0.170.0 and opencode 1.19.4. Claude Code's stream-json `bash_command` runs it beside the conversation, in a
  one-shot `sh -c` whose working directory does not carry over, and writes nothing of it to the transcript
  (stream-json joins it only on a cloud worker). So lich then hands the agent what the TUI's `!` does
  (`processBashCommand` in 2.1.330): the `<bash-input>` and `<bash-stdout>`/`<bash-stderr>` lines as the person's
  message, its output cut to the 30000 characters the Bash tool gives the model inline, which starts a turn the
  agent answers, and lands in the transcript, so a chat read back shows the command. As the TUI does, a command
  the person stopped or Claude Code refused never reaches the agent, and so is gone from a chat read back. The
  TUI's `respondToBashCommands` setting is not read: the agent always answers. Codex's
  `thread/shellCommand` runs it unsandboxed in a turn of its own, and the rollout files it for the agent's next
  turn as a `<user_shell_command>` message, with no answer (measured on app-server 0.144.5; that its TUI's `!`
  starts no turn either was read from its code, not run), but
  `thread/turns/list` gives that turn back empty, so a chat read back no longer shows it.
  opencode's `/session/{id}/shell`, on the server its ACP runs beside, runs it under the agent in force and files
  it in the conversation, where the agent sees it on the next turn and does not answer it (measured on the server; the TUI calls the
  same route, read from its code, not run); read back, the call
  comes without the person's line, since the user message opencode files it under is addressed to the agent alone. Stop ends it on all three (Claude Code prints `[interrupted]`,
  Codex interrupts the turn, opencode's `session/cancel` aborts the command), though opencode's turn then ends as
  done, not stopped. One runs at a time, never while a turn runs, and never from the queue: joined with the queued
  messages it would reach the agent as text. ACP has no such method, so on Antigravity, oh-my-pi, Crush, Cursor CLI,
  Kiro CLI and opencode 2 (which runs no server) a `!` line goes to the agent as typed; this was read from their ACP
  code and extension methods, not run. On opencode 2 the box still wears the shell mode, since the window cannot
  tell it from opencode 1, and the agent's first call after the line is drawn as the command's, its output
  open: the window knows the command's call only as the one right after a `!` message. Claude Code 2.1.330 has no
  `#` memory mode (its prompt has only `prompt` and `bash` modes, and `?` lists `! for shell mode` alone), and
  no other provider has one, so `#` is text everywhere. Shift+Tab walks the mode option's choices, Claude Code's
  in its own order (default, accept edits, plan, auto where the model has it, back to default; dontAsk goes to
  default), but never into a `Danger` one: Claude Code cycles into bypass only when launched for it, and lich
  launches it so only for a person who picked bypass in the menu. While the agent works it does nothing, as the
  mode's chip takes no click then, where Claude Code's prompt switches mode mid-turn.
- **A chat shows the agent's task list only where its provider reports one, and every Claude Code spawn is
  given its task tools for it** (`internal/chat/claude_plan.go`, `codex_items.go` `codexPlan`, `acp.go` `acpPlan`,
  `internal/terminal/claude_todo.go`, `native/cmd/lich-native/chat_plan.go`): Claude Code 2.1.330 offers its task
  tools only to the Claude 4 and older models unless `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` (measured: a Claude 5 model
  gets neither TaskCreate nor TodoWrite), so lich sets it on every Claude Code spawn, terminal and chat alike. A
  value the person's environment already carries stays as it is: set to 0, a Claude 5 model keeps no list, and
  the chat shows none. The terminal's agent gets the tools too, and its TUI draws the list its own way. lich reads the list off TaskCreate, whose result names the
  task's id, TaskUpdate and TodoWrite, as Claude Code's own SDK does; a subagent's calls are not the session's
  list. Codex sends `turn/plan/updated` with no words for a step while it runs, and `thread/turns/list` holds no
  plan, so a resumed Codex chat shows none until the agent updates it. ACP's `plan` update is read for every ACP
  provider, an empty one clearing the list: oh-my-pi and Cursor CLI were read sending it in their code, and
  Crush's code sends its todos there too, and whether opencode 1.19.4, Antigravity and Kiro 2.21.0 send one is not
  verified (each carries the schema, none
  was seen emitting it). The window shows the latest turn's list while a task is left, so a new message hides
  a list the agent does not update in the new turn.
- **A chat asks to start on the agent's plan with a card only for Claude Code** (`internal/chat/claude_proposal.go`,
  `native/cmd/lich-native/chat_proposal.go`): ExitPlanMode reaches the chat as a `can_use_tool` holding the plan
  and its file, which the card draws as Markdown under the two approvals Claude Code's TUI offers when the
  context is kept, each an allow with a `setMode` to `acceptEdits` or `default`, and a field that denies it
  with the person's words; Esc or a message sent instead denies it with none, which keeps plan mode (measured on
  2.1.330, where an empty deny message fails the next API call, so lich always writes one). The allow leaves
  the input empty, as the TUI's does, which approves the plan as written; a plan in it would read as edited by
  the user and be written back to its file (read in Claude Code's code, not run).
  The TUI's other rows are not offered: clearing the context (`showClearContextOnPlanAccept`), bypass
  permissions or a return to auto mode in place of accepting edits, Ultraplan, and approving with feedback. A
  conversation read back shows a plan approved without the mode it started in, and a deny without its words. Codex's plan mode is a collaboration mode lich's Codex chat never sets, and its "Implement
  this plan?" is the TUI's own prompt, not an app-server request (0.170.0 schema). No ACP provider was measured
  leaving a plan mode; read from their binaries, opencode's `plan_exit` asks with its own question (the question
  card) and Antigravity's `exit_plan_mode` starts the work without asking, and Cursor CLI, oh-my-pi and Kiro CLI
  are not verified. Crush's ACP offers no plan mode (1.2.1).
- **A chat lists the agent's background shells only on Claude Code, and they end with the chat's process**
  (`internal/chat/claude_shells.go`, `shells.go`, `native/cmd/lich-native/chat_shells.go`): Claude Code 2.1.330
  reports a command its Bash tool runs in the background as a `local_bash` task (`system/task_started` with
  `is_backgrounded`, then `task_updated` and `task_notification` on its end), and lich stops one with the
  `stop_task` control request and reads the end of its output with `read_file`, through Claude Code, since a
  sandbox's private /tmp hides the file from lich (measured outside a sandbox; that `read_file` reaches the file
  inside bubblewrap is inferred, Claude Code reading through its own view of the filesystem). A Monitor's
  watch is the same `local_bash` task (measured), told apart only by its call's tool name and counted apart as
  Claude Code's TUI does; its result names no output file, only its `task_notification` does, so its output
  reads only once it has ended. A subagent's shells are listed with the session's, read in its code and not
  seen. The move of a foreground command to the background is measured: `task_updated` patching
  `is_backgrounded` to true. The shells run in the chat's process, so a switch to TUI, /new or a switch to YOLO mode,
  which start a new one, stops them, and a conversation read back has none. A shell that ends after the turn
  makes Claude Code answer on its own (measured): `background_tasks_changed` empties and a `system/init` opens a
  turn no message started, which the chat runs as a turn of its own (`claudeWake`), busy and done on the card.
  A failed shell's exit code is read from the prose of its `task_notification` summary ("failed with exit code 3",
  measured on 2.1.332), the one place Claude Code writes it: a summary worded otherwise leaves the failure with no
  code, said as "failed".
  Codex lists its background terminals only on its experimental app-server API
  (`thread/backgroundTerminals/list`, 0.170.0's schema), with no event and no output, and lich opens Codex on the
  stable one; ACP has no such report, its `terminal/*` methods being the client running commands for the agent,
  which lich does not offer (`terminal: false`). Their chats show no shells.
- **A chat shows a running workflow only on Claude Code, and only to watch it**
  (`internal/chat/claude_workflows.go`, `native/cmd/lich-native/chat_workflows.go`): Claude Code 2.1.330 reports
  its Workflow tool as a `local_workflow` task (measured): `system/task_started` with `workflow_name`, then
  `task_progress` whose `workflow_progress` lists the script's agents by index (label, phase, model, state
  start/done/error, start, tokens, tool calls, last call, the start of the prompt and of the result), a line
  sometimes carrying only part of them, and `task_updated` and `task_notification` on its end. None of it is a
  contract: a field renamed in a later release leaves the line empty, not wrong. The workflow's agents are no
  cards and lich cannot stop one: they run inside Claude Code, where no hook converts them
  (`docs/hooks/subagent-cards.md`), and the panel only shows them. One workflow is drawn at a time, the newest
  running; a failed one stays until the person's next message, a completed or stopped one leaves at once. They
  run in the chat's process and end with it, as the shells do. A terminal session shows Claude Code's own view of
  the workflow and lich draws nothing over it. No other provider has a workflow tool.
- **A chat lists its native subagents on Claude Code, opencode, oh-my-pi, Cursor CLI and Kiro CLI, not on Codex or
  Antigravity** (`internal/chat/claude_subagents.go`, `acp_subagents.go`,
  `native/cmd/lich-native/chat_subagents.go`): a native subagent is one the agent runs inside its own process,
  the types lich keeps native or every type when cards are off (`docs/hooks/subagent-cards.md`). Claude Code
  2.1.333 reports one as a `local_agent` task, in the foreground and the background alike: `system/task_started`
  with `subagent_type` and `description`, `task_updated` and `task_notification` on its end (measured). On ACP the
  subagent is its tool's call (opencode 1.19.4 `task` by the first report's title, oh-my-pi 19.1.1 `name` `task`,
  Kiro 2.21.0 `_meta.kiro.toolName` `subagent`, Cursor 2026.11.19 `rawInput._toolName` `task`), and it runs as
  long as the call does; oh-my-pi completes the call once it is spawned, runs it again and completes it a second
  time when it ends, so the last report wins. Antigravity 1.5.21's `invoke_subagent` completes the moment it spawns
  and nothing reports the end, so lich leaves it out rather than show it finished while it runs. Codex's
  `collabAgentToolCall` item was not measured (its quota ran out), so a Codex chat shows none. The list starts with
  the chat's process: a resumed chat shows only the subagents started since, and they end with it. Kiro CLI also
  sends `_kiro.dev/subagent/list_update` with each running subagent, which lich does not read. None of it opens: a
  native subagent is no lich session, and lich cannot stop one.
- **Ctrl+B moves a running command to the background only in a Claude Code chat** (`internal/chat/claude_shells.go`,
  `native/cmd/lich-native/chat_shells.go`). Read in Claude Code 2.1.330's code: its Bash and PowerShell tools
  register a foreground command as a `local_bash` task once it has run 2000ms, and offer Ctrl+B from then on,
  unless background tasks are off (`backgroundTasksDisabled` in managed settings, `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS`,
  `CLAUDE_CODE_SIMPLE` or `--bare`) or the command runs on a remote-tools machine whose profile forbids it; a
  foreground `sleep N; …` is refused before it runs (measured). The task reaches stream-json as `task_started`
  with `is_backgrounded` false (measured, 4.1s after the call was written in a fresh config), and only then does
  the window show the hint in the turn's live line and take Ctrl+B in the message box, ahead of the window
  hotkey bound to it (New worktree's default outside macOS), which works everywhere else. A Monitor's watch starts
  in the background (measured), so it never offers it. Ctrl+B sends the `background_tasks` control request with
  no `tool_use_id`, Claude Code's own Ctrl+B (measured): `task_updated` patches `is_backgrounded` true, the call
  returns at once with "Command was manually backgrounded by user", the turn carries on, and the command joins
  the background shells. What follows when it settles is the background shell's, measured above. The same
  request also moves a subagent the turn waits on (read in its code, not measured; its hint waits 2000ms too
  and is off where background agents are), which no chip lists; a turn that waits on a subagent alone shows no
  hint, and neither does a command run inside a subagent, since lich keeps no item for a subagent's calls.
  Codex has no request that moves a running command (codex-cli 0.170.0 app-server schema, `--experimental`
  included: only `thread/backgroundTerminals/list`, `clean` and `terminate`), and ACP's schema has none either,
  its `terminal/*` methods being the agent's requests to the client.
- **A chat message waits two seconds in the window before it reaches the agent**
  (`native/cmd/lich-native/chat_hold.go`): Esc or Stop takes it back meanwhile, and nothing reached the agent.
  It is drawn sent with its turn running from Enter, so the wait does not show, and a window closed inside it
  loses the message. Written in the wait, Enter and Ctrl+Enter queue: steered, the text would reach the agent
  before it. A message sent while the agent's questions wait goes at once, since Esc there declines them.
- **A chat names its session only on Claude Code, Codex, oh-my-pi and opencode 1** (`internal/chat/title.go`,
  `claude_tools.go`, `codex_suggest.go` and `acp_title.go` `titleArgs`). As the first turn of a conversation lich
  did not replay ends, and only when it opened with a message the person wrote, lich runs the provider's print mode
  once (`claude -p`, `codex exec`, `omp -p`, `opencode run`), ephemeral where the CLI can be, no tools, at low
  effort, with `LICH_PORT`, `LICH_TOKEN` and `LICH_SESSION_ID` removed from its environment: every hook reads
  those, and a call that kept them would report a turn and a title as the session itself (measured: `codex exec`
  ran lich's `UserPromptSubmit` hook; Antigravity's `/session-title` hook posted the prompt as the title). The card
  takes the first line of the reply through the guarded write a reported title takes, so a name the person chose
  stays. A failure is silence and is not retried: the call is made once per chat process, and a conversation
  reopened with turns already in it is never asked. The Codex and oh-my-pi calls were written from `--help` and
  never answered: the accounts they were built on refused every model (Codex), or held an expired key and a spent
  limit (oh-my-pi), so their stdout and what they leave behind on a success are inferred. opencode has no
  ephemeral flag: `run` always saves a session, so lich reads its id from `--format json`, runs
  `opencode session delete <id>` once the call ends, and takes its title agent (no tool) and the session's model
  as provider/model, since its own default can be a free tier that hangs until the timeout. A call killed before
  it printed an id leaves its session in opencode's history, and opencode 2.x was not measured. Antigravity,
  Cursor CLI and Kiro CLI are out, because each call leaves a conversation in the provider's history that lich
  has no safe way to delete (Antigravity has no delete command; Kiro's id is printed only by an engine v2 JSON
  mode, and Cursor's two directories are its own), and Cursor's `--model` rewrites the user's default model. Crush is
  out because it names its conversation itself, and lich reads that name as the turn ends.
- **The Changes screen's agent writes a commit message only on Claude Code, Codex, oh-my-pi and opencode**
  (`internal/commitmsg`). The sparkle runs the print mode of the provider of the session working in that checkout,
  on its profile, or with none the provider a new session would start with (the window's default, switched off
  providers left out) on Personal, once and outside any session: the same split and
  the same environment as a chat's title (above), with the prompt, the staged diff cut to 48 KiB and the last ten
  subjects, on stdin, measured to be read there by all four. The model is the cheapest the CLI lets lich name:
  `haiku` on Claude Code, the `@smol` role on oh-my-pi, opencode's title agent (its small model); Codex names
  none, since its catalog is the account's and a model one account has another refuses (measured: the default
  and a named mini model both refused on a ChatGPT account), so it runs on the user's default at low effort, and
  its successful reply is inferred, the account having hit its limit. opencode's run saves a session lich deletes
  by the id its JSON prints. Antigravity, Cursor CLI and Kiro CLI are out for the title's reasons. Crush is out
  too: its `run` can be kept out of the user's history with a throwaway `--data-dir` (measured: the session lands
  there), but it cannot run without its tools in the checkout and cannot be told to answer on its small model
  (`--small-model` only sets which one that is). An unsupported provider answers "<Provider> can't write commit
  messages."
- **Create pull request opens one only from a branch `origin` holds under its own name**
  (`internal/project/prnew.go`, `native/cmd/lich-native/git_pr.go`). A branch tracking a fork or another remote
  offers no button, and a clone whose `origin` is a fork is not handled: the bases are origin's and gh resolves the
  repository itself. No button either while the forge read fails (no `gh` or `glab`, signed out, a remote that is
  neither), nor without `refs/remotes/origin/HEAD`, which is what says the branch holds commits outside the default
  one. GitLab goes through `glab api`, so the description never rides on a command line, and Draft is the `Draft:`
  title prefix. The description starts from one template: `pull_request_template.md` in `.github/`, the root or
  `docs/`, or GitLab's `Default.md`; a folder of several templates is not offered. A draft typed is kept while lich
  runs, not after. The agent writes it on the providers that write a commit message (above), with the same
  arguments, from the commits and the diff cut to 48 KiB each.
- **A chat suggests the next message only on Claude Code and Codex, or an ACP agent that sends its own, and only
  in the chat** (`internal/chat/suggest.go`, `internal/chat/codex_suggest.go`,
  `native/cmd/lich-native/chat_suggest.go`). Claude Code writes `prompt_suggestion` right after `result` once
  initialize asks for `promptSuggestions` (2.1.330, measured 1.0 to 1.9s after the turn ends); it writes none
  before its second answer (`early_conversation` in its code) and stays silent when the next step is not obvious:
  in a ten-turn rig session it wrote three. Codex has no such message, so lich forks the thread (`thread/fork`,
  ephemeral, read-only, approval never, `features.shell_tool` and `features.unified_exec` off, since read-only
  alone let the model run `ls`) and asks Claude Code's suggestion prompt once, on the model that answered last, at
  low effort. Measured on 0.170.0 (0.144.5 and 0.147.0 refuse the fork's `excludeTurns`, as they refuse it on
  `thread/resume`, without the experimental API): the suggestion 1.7 to 2.4s after the turn ends, about 22.5k
  input tokens per suggestion of which about 16.4k came from the cache, and a handful of output tokens; with the
  tools left on it was 20.2k with 16.1k cached. Those tokens count against the plan; lich's cost readout never
  sees them, as it reads the rollout an ephemeral fork never writes, and thread/list never lists the fork. Codex
  0.170.0 has no `thread/close` and refuses `thread/archive` and `thread/delete` for an ephemeral thread, so lich
  unsubscribes from the fork and Codex unloads it about a minute later (62s measured), its MCP servers exiting
  with it: a turn every few seconds keeps several forks loaded at once. A non-ephemeral fork that `thread/delete`
  unloads at once was not taken, since it writes a rollout in the meantime and a crash would leave it. An ACP agent's
  suggestion shows only when the agent sends ACP's unstable `prompt_suggestions_update` (schema v1.34.1), which
  lich asks for in initialize (`clientCapabilities.session.promptSuggestions`) and which none sends yet (opencode
  1.19.4, oh-my-pi 18.8.9, Antigravity 1.5.14, Crush 1.2.1, Kiro CLI 2.21.0 and Cursor CLI, read in their code, not
  run). lich
  makes none for them: opencode, oh-my-pi and Antigravity (1.5.23+) have `session/fork`, but the fork is saved and listed among their
  sessions (opencode's ACP closes a session, never deletes it, and Antigravity has no delete command); Kiro CLI and Cursor CLI have no fork,
  and their one-shot modes (`kiro-cli chat --no-interactive --resume-id`, `cursor-agent
  -p --resume`) write into the real conversation. No suggestion follows a turn lich's relay
  opened (its message is an envelope) or a `!` shell command, and none comes in a worker (a session another
  opened, or a subagent card) until the person writes in it: that mark is the backend's memory, so after lich
  restarts a worker waits for them again. Claude Code is sent `set_prompt_suggestions_paused` for a worker, which
  2.1.330 acknowledges and ignores (its own description says a build where it is not enabled keeps generating), so
  lich drops what it writes. A suggestion is no part of the history: a window that connects again shows none until
  the next turn ends.
- **A chat permission suggests Deny, and takes no digit, only on Claude Code** (`internal/chat/claude.go`
  `default_to_no`, `native/cmd/lich-native/chat_permit.go`). Claude Code's `can_use_tool` carries
  `default_to_no` (measured on 2.1.331) for an ask no stray key may allow: the box then fills the first one-time
  reject and answers to no digit, as Claude Code's own prompt takes none, and Esc still rejects. Codex's approvals
  and ACP's `session/request_permission` (`options{optionId,name,kind}`) carry no such field, so on Codex and the
  six ACP agents (Antigravity, opencode, oh-my-pi, Crush, Cursor CLI, Kiro CLI) the suggestion is always the first
  one-time allow and every digit answers. On every provider Enter answers nothing and an
  "always" option is never the suggestion; a digit typed on an empty composer the instant the box comes still
  answers, since nothing holds the keys for a moment after it shows.
- **A chat permission finds its call by name and target, not by id** (`native/cmd/lich-native/chat_rows.go`,
  `asksAbout`). A permission item carries a copy of the call and no id of it, so the window hides the call while it
  waits, and once denied, by the nearest one before it in the turn with the same name and title that did not go
  well. A provider whose ask words the call otherwise than the call itself shows both: the call's line, and the box
  or its Denied line. It never hides a call that went well.
- **A chat turn's count of changes is a difference of two numstat readings, not a record of what the agent did**
  (`internal/chat/changes.go`, `internal/project/lines.go`): lich reads `git diff --numstat HEAD` and the untracked
  files before the message goes out and again when the turn ends, and counts the files whose numbers differ. It
  therefore counts whatever else changed the checkout in between (a person's edit, a build), and misses an edit
  that leaves a file's added and removed counts as they were (a line rewritten in a file already changed by as many
  lines), and a binary file that stays binary. A turn that moved HEAD (the agent committed) has no count, since the
  two readings are against different commits; so does a checkout that is not a repository, or whose reading takes
  more than five seconds. The window draws the files the turn's own edits changed and not this
  count, which the turn's end event carries. The count is not kept: a chat read back from the provider's history
  has none. A session opened in a subdirectory
  counts only that subdirectory. Every provider with a chat reads it the same way.
- **The files a shell command or any call with no diff of its own changed are the same numstat reading, taken when
  each call ends** (`internal/chat/files.go`, `ChatToolCall.Files`): every call that ends reads the checkout once and
  takes the files whose counts moved since the reading before (the turn's start for the first), each with its
  `git diff HEAD`. So a file's diff is its whole change against HEAD, not only that call's part; an edit that leaves
  a file's counts as they were is missed, as in the turn's count; calls that run side by side hand a file to the
  first to end, whichever wrote it; and a person's edit or a build landing mid-call is the call's. A call with a
  diff of its own (Edit, Write, a patch) shows that diff and is handed none. The files are lich's, not the
  provider's: a chat read back from history shows the calls without them. Every provider reads them the same way,
  one `git` reading per call, bounded at five seconds.
- **An answer names the model and effort that wrote it only as far as its provider says** (`ChatItem.Model`,
  `Effort`; `internal/chat/claude.go`, `claude_options.go`, `acp_options.go`, `codex_items.go`): Claude Code puts `message.model` on
  every message, live and in the transcript, which lich names with the display name of the `initialize` model that
  resolves to it (an alias other than `default` first); the effort is the one the process runs on when the message
  arrives, and the transcript keeps none, so a resumed conversation's answers name a model and no effort. An id
  that `initialize` does not list stays as the id. An ACP server says neither on a message: an item takes the
  current model and effort when it begins, and what `session/load` replays names nothing, so a resumed ACP chat's
  old answers carry no model. Codex says neither on an item either: a live one takes the model and effort its
  turn started on, and a resumed thread's answers take those of the `turn_context` the rollout wrote for their
  turn, so they name both; an id `model/list` does not list stays as the id. The header then shows less, never
  the model the chat is set to now.
- **A chat recognises Claude Code's own lines in a conversation by their exact text** (`internal/chat/local_command.go`,
  `claude.go`): `[Request interrupted by user]` and its `for tool use` form, a local command's `<command-name>`,
  `<command-message>`, `<command-args>` and `<local-command-stdout>` lines (one muted notice, "/model haiku ·
  Set model to haiku"), and the answer `No response requested.` written after one are Claude Code's, not the
  person's or the agent's, and are left out or made a notice. Any other tag, `<local-command-stderr>` among them, or
  text that only contains one of these, stays as written. Only Claude Code writes them; an ACP server has no such lines.
- **A chat offers only the model, effort and mode its provider offers, and two of them restart its process**
  (`internal/chat/options.go`, `claude_options.go`, `acp_options.go`, `codex_options.go`): Claude Code's come from its `initialize`
  (the models, each with its efforts and whether it has an auto mode) and from the permission modes its `--help`
  lists, `bypassPermissions` marked as dangerous; an ACP server's from its `configOptions`, or its older `modes`
  and `models` where it has no option of that category. Labels are the provider's words where it has some; Claude
  Code names neither its options, nor its efforts, nor its modes, so the window names those by id. Every one is
  set over the protocol but two, which resume the conversation in a process started for them and are refused
  while a turn runs: Claude Code's `bypassPermissions`, refused to a process launched without
  `--allow-dangerously-skip-permissions`, and Kiro CLI's model, whose `session/set_model` never answers and
  changes nothing (2.21.0) while `acp --model` holds on a load. Codex's model and effort come from `model/list`
  (hidden models left out, the efforts each model lists), its modes are its three built-in permission profiles
  (`:read-only` and `:workspace` asking before what the sandbox does not allow, `:danger-full-access` never
  asking, marked as dangerous), named by the window by id; each is sent with the next `turn/start` and holds for
  the turns after it, so a change made during a turn applies from the next message. The mode shown is read off
  the thread's sandbox alone: a config.toml approval policy other than the profile's (`untrusted`) shows as the
  mode of its sandbox until a mode is picked, and an external sandbox shows as none. A config.toml model that
  `model/list` leaves out (one the account cannot run) stays the current choice, with no effort offered. Of the ACP
  servers only Crush offers modes that run every tool without asking, Yolo and Sysadmin, marked as Claude Code's
  bypass is so Shift+Tab never lands on one; the checkout's skip-permissions setting still answers every question yes
  (above). Kiro CLI offers no effort over ACP, opencode and Crush one only for a model that has one, and what Cursor
  CLI offers was not measured past its login. The model and effort picked become the session's own, which a new
  conversation starts on, and only that session's. A new session drawn as a chat is born on the model and effort
  Settings › Providers names for its provider, global rather than per project or profile, so it starts on them in
  every project and under every account; one that account cannot run is not set and the chat says so where its
  protocol answers. A session born in its terminal is passed neither and runs on the provider's own configuration,
  and one switched to a chat later keeps what it was born on. Settings lists what the provider's last chat offered,
  so a provider never opened in a chat lists nothing yet, and Claude Code's efforts are those of the model that chat
  ran. Crush's rows wait for its first chat, since one below 1.2.0 never has any. The mode is kept for the session's
  later chats, because
  Claude Code resumes on the mode of the last turn, not one picked after it, and oh-my-pi on its default. A later
  chat leaves the model and effort to the provider's resume, which for Claude Code loses the effort and, after a
  turn in plan mode, came back on
  another model than the turn's (2.1.327). A terminal resumed after the chat is passed none of them (the
  birth-value bullet), so there Claude Code's effort, and Antigravity's model and effort, come back on the
  provider's default.
- **A chat draws the agent's questions only where the provider hands them to the client** (`internal/chat/question.go`,
  `claude_question.go`, `acp_question.go`, `codex_question.go`): every request is read into Claude Code's AskUserQuestion shape. Claude
  Code asks through `can_use_tool` for `AskUserQuestion`, even in `bypassPermissions` (2.1.328), and takes the
  answers in the allowed input, several picks and the person's own words joined by ", ", or a deny with a word to
  the agent from the prompt catalog. Antigravity (1.5.3) and oh-my-pi (18.8.9) ask over ACP's `elicitation/create`
  in form mode once the client declares it: lich reads the schema's properties in name order, folds `<key>__other`
  and `<key>_other` into the question they belong to as its own words, and answers with each choice's `const`; a
  form that is not one, or a mode other than form, is declined. opencode (1.19.4) leaves its `question` tool out
  of an ACP session and, switched on, hands its questions to no ACP client: they wait on the HTTP server `opencode
  acp` runs beside the protocol. lich starts an opencode chat with `OPENCODE_ENABLE_QUESTION_TOOL=1`, `--port` on a
  free loopback port and `OPENCODE_SERVER_PASSWORD` set to a password of its own (without one that server answers
  any process on the machine), finds the request behind the `question` tool call on `GET /question` by its call id,
  and answers on `POST /question/{id}/reply`, the person's own words as one more label, or `/reject`. The port is
  picked free and then handed over, so another process can take it in between; the chat then says it could not
  read the question, and the turn waits until the person stops it. opencode 2's ACP server was not measured and
  runs without any of it, so its agent asks in plain text.
  Codex (0.170.0) asks through `item/tool/requestUserInput`, answered by each question's id with the labels
  picked and the person's own words, and an MCP server's form through `mcpServer/elicitation/request`, read as an
  ACP form is; a URL or other form dialect is declined. Neither was seen live: both are implemented from the
  schema `codex app-server generate-ts` writes. Its command, patch and extra-permission approvals are permission
  cards, a permission granted as asked for the turn or the session; one Codex resolves itself (a turn interrupted
  under it) stops asking, and a request lich does not serve (a dynamic tool call) is refused as an unknown method.
  Kiro CLI (2.21.0) has no question tool and asks in
  plain text; Cursor CLI was not measured past its login. Nothing answers a
  question on the person's behalf, a checkout that skips permissions included. A message sent while questions wait
  declines them and goes to the agent: Claude Code takes it in the turn running, and so does Codex (`turn/steer`); ACP takes no message during a
  turn, so lich stops the turn and sends it once the turn ended. A question the process never got an answer to, read
  back from a transcript, shows as not answered. The window learns a turn is running from its start event, so one
  opened mid-turn knows it only from a question still waiting.
- **An image attached to a chat reaches the agent as an image only where its protocol takes one, and every
  other file as its path** (`internal/chat/attach.go`, each driver's `prompt`; `native/cmd/lich-native/chat_attach.go`):
  a drop, the attach "+" or an artifact sent to a chat is a card over the composer, and the message carries the
  files as `api.ChatPromptOptions.Attachments`. A PNG, JPEG, GIF or WebP, told by its bytes and no larger than
  3.75 MB (Claude Code's own cap for an image, whose base64 stays under 5 MB), goes as an image: Claude Code gets an image block
  in the user message (measured on 2.1.330: seen with and without text), Codex a `localImage` it reads itself
  (0.170.0's app-server schema, not sent to a real thread; that it shows the model the image was not measured), and an ACP agent an image block when its `initialize`
  says `promptCapabilities.image`, which opencode 1.19.4, oh-my-pi 18.8.9, Antigravity 1.5.11, Kiro CLI 2.21.0 and
  Cursor CLI all declare, and Crush 1.2.1 for a model that takes them; that each one shows the model the image was
  measured on Crush alone, which refuses a message of images with no text, so those go there as paths. Any other file,
  a larger
  image, and an image for an ACP agent that declares none go as their paths under the text, quoted where they
  hold a space, with the copy notice a confined session's file outside its checkout gets, and the agent opens
  them with tools of its own. The window reads the file to draw its thumbnail, and the backend reads it again to
  send it, so a file changed between the two goes as it is at the send. The person's message keeps its cards
  for as long as the chat's process runs: a conversation read back shows its text alone, and a message of
  images alone read back from Claude Code or replayed by an ACP agent shows no message at all. So going back to a
  message of a Claude Code chat opened again hands its text back without its images, with nothing said, and one of
  images alone, a turn all the same (`skipTurn`), can be gone back past but not to.
- **A channel reads back a page at a time** (`native/cmd/lich-native/channel_older.go`): the window holds the
  newest 100 messages and reads older pages as the thread is scrolled up, so ↑ and Ctrl+R in the composer and a
  message's "copy up to here" reach only what has been read. A first read that fails is asked again when the
  channel is opened or a message arrives in it, an older page once the thread is scrolled away and back.
- **A file attached in a channel is a copy, and reaches a member as a chat prompt's attachment only where its seat
  is drawn as a chat** (`internal/bots/channels.go`, `internal/drop`, `internal/relay/deliver.go`): the window uploads
  every file, pasted, dropped or picked, to the channel's own folder in the dropped files' directory (`channel-<id>`), so a file over 32 MB
  is refused and the agents edit a copy, never the person's file. A wake copies each file of the messages it carries
  into the woken seat's own copies, which a confined seat reads, and hands them over as the chat does above; a seat
  in a terminal gets their paths typed under the wake, with the copy notice, and opens them with its own tools, so an
  image reaches it as a path whatever the provider.
  `channels.Post` refuses a path outside the channel's copies: any agent holds the token that reaches it, and a path
  it named would otherwise be copied into a sandbox. An agent attaches its own files with `channel_post`'s `files`:
  absolute paths of regular files, never a symlink, at most 10 a message and 32 MB each, copied into the channel's
  folder before the message is kept, so the thread never names the agent's own file and a later change to it does
  not reach the channel. Any file type goes, as the person's do, and every copy is readable by the user alone.
  A refused message, for its text or for any one file, leaves no copy behind.
- **An agent's attachment crosses into confined seats, so lich's own files are refused**
  (`internal/bots/agent_files.go`): `channels.Send` is not on a confined session's token, so the poster already
  reads the file itself, but every member the message wakes gets a copy, a confined seat included. A file under
  lich's config folder (the database, tokens, provider logins, every session's copies and artifacts) or under the
  bots' homes is refused, followed through any link in its folders; the poster's own bot folder and its own
  artifacts folder, where its prints and mockups live, still post. Anything else the poster reads, `~/.ssh`
  included, is not refused: an unconfined agent could paste those bytes into the channel as text all the same. The
  copies go with the channel, and only with it: a file
  attached and never sent (a card taken off, a draft the window closed on) stays in the channel's folder until
  the channel is deleted, since the cleanup keeps a live channel's folder whole rather than read its thread.
- **A document's card is a picture only where the OS makes one** (`native/cmd/lich-native/attach_thumb*.go`): a
  PDF, Office document, video, SVG, HEIC or AVIF attached to a chat is drawn by the machine's own thumbnailer, run
  unconfined as the file manager runs it, and shows its name and type when there is none. Linux runs the
  `.thumbnailer` files under the XDG data dirs, which GNOME's apps and ffmpegthumbnailer install and KDE's do not;
  a PDF alone falls back to poppler's `pdftocairo`. `gsf-office-thumbnailer` only takes out the preview an Office
  file was saved with, so one saved without it has none. macOS asks Quick Look (`QLThumbnailGenerator`). Windows draws a PDF with
  `Windows.Data.Pdf` and asks the shell for the rest, through PowerShell. No Mac or Windows machine here, so neither
  was seen in a window: `TestTheOSPicturesAPDF` runs a PDF through them on CI, and the other types there are not
  measured. Text files are never pictured. A file on a server is not on the window's machine, so only an image of one
  is pictured, read through `/blob` (20 MiB at most).
- **Copying a picture needs the OS's own tool, and nothing tells that another app took it** (`native/cmd/lich-native/
  clipboard_image*.go`): the Gio fork writes text alone, so Copy on the picture screen runs `wl-copy` or `xclip`
  (the session's display first), `osascript` or PowerShell. A tool still up after 3s is taken to be holding the
  clipboard, so one that fails later than that says nothing. A picture that is not a PNG is copied as one, a GIF as
  its first frame. Linux only is tested; the macOS and Windows commands are compiled and never run.
- **The picture screen reads a whole file past what its preview holds, up to 40 megapixels** (`picture_load.go`):
  cut into 2048 px textures, about 200 MB of GPU memory at that bound, held until the screen moves on. Past the
  bound, and while the file is being read, the 2048 px preview is stretched.
- **A settled picture under 100% is read again for each drawn size** (`picture_sharp.go`): a resize or a zoom
  that stops somewhere new decodes the file and reduces it, about 70 ms for 1440x900 and 200 ms for 3440x1440
  (measured on the author's machine), and a server's file is downloaded again. One reduction is held, 64 MB at
  most; a drawn size over that is left to the GPU, which softens it.
- **A touchpad pinch does not zoom a picture** (`native/cmd/lich-native/picture_zoom.go`): the Gio fork has no
  pinch event, so the wheel with Ctrl (Command on macOS) and the keys are the ways. Read in the fork's source,
  not measured on a touchpad: on Linux it takes neither Wayland's `zwp_pointer_gestures` nor X11's XI 2.4
  gestures; on macOS it has no `magnifyWithEvent:`; on Windows a precision touchpad's pinch is a wheel flagged
  `MK_CONTROL` with no key down, and the fork reads Ctrl from the keyboard, so there a pinch scrolls the picture.
- **The cards' pictures hold 64 MB together, and one let go is read again when it comes back**
  (`native/cmd/lich-native/picture_held.go`): a card keeps a picture at the size it is drawn, half a MB for a
  screenshot at 1x, and the picture screen reads its own copy at 2048 px while it is up. Past the bound the one longest
  out of sight goes, never one on screen. Until it is read again its box holds a 48 px copy, stretched, which is also
  what stays when the file is gone or its server is out of reach; that read is tried again the next time the card comes
  into sight. A file written over since shows its new picture then, at its new size.
- **A pasted image becomes a card only where the window can read it off the clipboard, and never beside text**
  (`native/cmd/lich-native/chat_paste.go`, `clipboard_image*.go`): Ctrl+V (Cmd+V on macOS) in a chat's composer
  pastes text through the editor as before, and beside it asks the OS for an image, since the Gio fork reads
  the clipboard as text alone. A clipboard that offers any text type gives text and no card, where Claude Code's
  own Ctrl+V takes the image (its text paste is another key). The image is stored through `/drop` as
  `pasted-image.<type>` in the session's copies, so it goes when the session does, and carries no copy notice.
  Linux runs `wl-paste` (wl-clipboard) then `xclip`, the session's display first, with Claude Code 2.1.330's
  commands, type order and timeouts; measured on X11 (Xvfb). The Gio fork answers a text read the clipboard's
  owner refuses empty on X11 as on Wayland (`app/os_x11.go`), which is what keeps the next text paste working
  after an image: unanswered, the router asked for no later read for that editor (measured on Xvfb, before and
  after). With neither `wl-paste` nor `xclip` installed the first Ctrl+V of a window toasts once, text or not,
  since nothing tells an image was there. On a compositor without data-control
  `wl-paste` may take the keyboard focus for a moment on every Ctrl+V: not measured. macOS (`osascript`, the
  clipboard as «class PNGf», nothing over text) and Windows (PowerShell, `Clipboard.GetImage`, nothing over
  text) are written from Claude Code's own commands and only cross-compiled: no Mac or Windows machine here,
  so neither is measured. Every provider with a chat takes the card as any other attachment.
- **A path picked from a chat's @ list reaches every agent as the `@path` typed, and only Claude Code reads the
  file from it** (`native/cmd/lich-native/chat_mention.go`, `chat_mention_rank.go`): the list puts `@path ` in the
  text, and the text goes as it is. Claude Code reads the file into the message before its model sees it (measured
  on 2.1.330 in stream-json with every tool off: it answered from the file), but only from a text block
  that ends the message: with the text before an attached image it left the mention unread, so lich sends a
  message's images first (`internal/chat/claude.go` `claudeContent`). Codex passes it on as text (measured
  on `codex exec` 0.170.0: the model said the file was not in the message) and opens the path with its own tools
  when it wants it. An ACP agent (opencode, oh-my-pi, Antigravity, Crush, Kiro CLI, Cursor CLI) gets it inside the
  text
  block; ACP carries a file as a `resource_link` block, which lich does not send, so what each does with the text
  was not measured. The list is the checkout's listing the chat already reads to make an answer's paths links
  (`project.Tree`: `git ls-files --cached --others --exclude-standard`, Claude Code's own listing), read again as
  the conversation grows and not as you type, so a file created since the last message is missing until the
  next one. It ranks the way Claude Code 2.1.330's file index does, its 15 best; a bare @ offers the listing's top
  level, where Claude Code reads the directory, so an ignored folder such as `node_modules` is not offered. Claude
  Code's @ also lists agents and MCP resources, and takes a quoted `@"path with spaces"` as typed; lich's lists
  files and folders, and quotes a path with a space only when it puts one in.
- **`lich insert` cannot reach a session drawn as a chat** (`internal/relay/insert.go` `refuseChat`): it leaves text
  at a prompt unsent, and a chat's unsent text lives in the window's composer, which the backend has no way to type
  into. It is refused, saying so, where it used to wait out its timeout and report the session stopped. Inside the
  window a drop, a pasted image, the attach "+" and an artifact sent to a chat add a card to its composer
  (`window.attachAtPrompt`), and a Code tab, editor or pull request reference types in it (`window.injector`); `send`, `submit` and the browser's notes reach a chat as a message.
- **A chat lists the commands its provider names, and a picked one is sent as text** (`internal/chat/commands.go`,
  `claude_commands.go`, `acp_commands.go`, `codex_commands.go`). Claude Code lists them in its initialize answer
  (2.1.329), but says which are skills, and which five only its TUI runs, only in `system/init`, written once the
  first message arrives: until then every one shows as a command and those five are listed. One sent as text runs
  (measured: `/context` answered locally at no cost). opencode (1.19.4), oh-my-pi (18.8.9) and Antigravity (1.5.11)
  list theirs in ACP's `available_commands_update` and do not tell skills apart. Crush (1.2.1) lists there only the
  person's own commands and skills, none of its TUI's. Kiro CLI (2.21.0) lists its own in
  `_kiro.dev/commands/available`, the ones it marks local left out, and runs one sent as text (measured with
  `/usage`). Codex lists no commands over app-server, its slash commands being its TUI's: the list holds the
  enabled skills `skills/list` gives, typed `$name` as its TUI takes them, and a message naming one also hands
  `turn/start` the skill as the schema has it; that this loads the skill was not measured. Cursor CLI was not
  measured past its login. lich adds one command of its own, `/new` (`internal/chat/new.go`):
  the chat's process is started again with nothing to resume, which every provider opens as an empty
  conversation, after the session forgets the one it leaves; that conversation stays the provider's, reopened from
  the palette's History, which lists a conversation no row holds (Cursor CLI's not). `/clear` and `/reset`,
  Claude Code's own aliases for a new session (2.1.330), are caught as `/new` for every provider: sent to Claude
  Code they opened a conversation under another id, which the chat refused as one that did not come back.
- **A chat's /mcp and /skills panels show what Claude Code and Codex report, and nothing for any other provider**
  (`internal/chat/tools.go`, `claude_tools.go`, `codex_tools.go`). Claude Code (2.1.330) lists its servers with
  `mcp_status` and its skills with `get_skills_dialog`, a request it marks @internal: a refusal or a reshaped
  answer reads as nothing reported, never an error. Turning a server off is `mcp_toggle`, written to
  `projects[<cwd>].disabledMcpServers` of the profile's `.claude.json`, so it holds for that checkout only.
  Turning a skill off has no request: lich runs `claude edit-skill-overrides --json` in the checkout, outside the
  sandbox and without `CLAUDE_CODE_CHILD_SESSION` (it refuses to run with it), which writes the person's
  `.claude/settings.local.json` there, then `reload_skills` gives the slash list without it. Codex (0.170.0) lists
  servers with `mcpServerStatus/list`; whether one is off and its URL or command come from `config/read`, since
  `runtimeStatus` stayed null with the server on or off, a thread open or not (measured). Turning one off is
  `config/value/write` of `mcp_servers.<name>.enabled` then `config/mcpServer/reload`, and a skill is
  `skills/config/write` of its path, both into the session's `config.toml`; in a profile other than Personal that
  file takes its MCP servers and skills from Personal's at every spawn (`internal/codexprofile/config.go`), so the
  change lasts until a session next starts in that profile. Codex refuses the write for a server `config.toml` does
  not declare (measured with a name it lacks), which `codex_apps` and a plugin's are. Sign-in on both was built from the schema, never called: Claude Code's
  `mcp_authenticate` answers the page, refused when its callback would need relaying (no `callbackPort`), Codex's
  `mcpServer/oauth/login` its `authorizationUrl`. lich's own server, injected at spawn, cannot be turned off. A
  server's target is its URL or command line, never its env or headers, though an argument or a query string can
  still carry a token. The ACP providers, Crush and Kiro CLI included, report neither list.
- **A chat's /plugin panel runs the CLI on Claude Code and the app-server on Codex, and nothing elsewhere**
  (`internal/chat/plugins.go`, `claude_plugins.go`, `codex_plugins.go`). Claude Code (2.1.330) has no stream-json
  request for plugins: lich runs `claude plugin list --json --available` and `claude plugin marketplace list
  --json` in the checkout, outside the sandbox and without `CLAUDE_CODE_CHILD_SESSION`. Its installed list holds
  every project's installs, so lich keeps the user ones and those whose `projectPath` is the checkout. What a
  plugin brings and its always-on cost come from `claude plugin details`, which has no --json and answers only for
  an installed plugin: lich reads its text, runs at most four at once and keeps each answer by install path, and a
  wording it cannot read leaves the row without it. A newer version is known only for a plugin read from a folder
  (`folderVersion`): the CLI's list says nothing of one for any other, and lich does not read the marketplace's
  manifest, where most plugins measured named no version anyway. So Update is offered on every installed plugin (in
  its unfolded row where no newer version is known) and says when it was already the latest. Each change is the
  CLI with `--json` and the plugin's scope, then `reload_plugins` so the running chat takes it (measured on a
  turned-off plugin, whose skill left the slash list); an update says it applies on a restart, which the panel
  repeats, and was measured only on a plugin read from a folder. lich never passes `-y`, so an install whose marketplace declares a command to run is refused
  by the CLI (not measured). Codex (0.170.0) installs for the person only, so it has one Install. Its catalog is
  `plugin/list` with `marketplaceKinds: ["local"]`, since the remote one ran past 14,000 plugins and 43 MB; a remote
  plugin is listed once installed (`plugin/installed`) but cannot be installed from the panel. Turning a plugin off
  has no method: it is `config/value/write` of `plugins."<id>".enabled`, the key Codex writes itself, after which
  `skills/list` drops its skills (measured). Codex has no plugin update and says nothing of a newer version, so the
  panel offers none there; `marketplace/upgrade` updates a git marketplace and refuses any other. Whether a running
  Codex chat picks up a plugin's hooks or MCP servers before it restarts is not measured. lich's own plugin and its
  marketplace take no action in the panel: lich installs and pins them itself (Plugin install and upgrades). The
  ACP providers and Kiro CLI report no plugins.
- **A chat's /memory and /agents panels show what Claude Code and Codex report, and Claude Code has no /agents
  screen to mirror** (`internal/chat/memory.go`, `claude_memory.go`, `codex_memory.go`). Claude Code (2.1.330)
  answers `get_memory_dialog`, marked @internal, with the rows its /memory dialog draws: the instruction files that
  load, the saved memories of the auto-memory folder and the auto-memory and auto-dream settings. A refusal reads
  as nothing reported. Its folder rows (the auto-memory, team and agent memory folders) are left out: lich's
  editor opens files, and the auto-memory folder's files are listed one by one. The memory settings are written by
  `claude edit-memory-settings --json`, run as `edit-skill-overrides` is, into the profile's `settings.json`, so a
  change holds for every project of that profile; the running chat reads it at once (measured). Only the user and
  project files the dialog lists as missing can be created, empty, from the panel. Claude Code's /agents wizard is
  gone (it prints where the files go), so the /agents panel is lich's: `initialize` lists every subagent by name,
  description and model, `get_context_usage` (no turn) the source and file of each one not built in, and the
  tools come from the file's frontmatter, read without a YAML library: a folded or multi-line value reads as
  empty. Adding one writes `<name>.md` with its name and description, which Claude Code refuses to list without
  (measured), into the checkout's `.claude/agents/` or the profile's `agents/`, never over a file, and opens it to
  write its prompt; Claude Code watches those folders, so the chat lists it at once. There is no delete and no
  "generate with Claude". A plugin's or a managed subagent opens read only. A subagent whose file goes away
  mid-session still reads as built in until the chat restarts. Codex (0.170.0) has neither screen: /memory lists
  `instructionSources` of `thread/start` and `thread/resume`, the AGENTS.md files the thread loaded, fixed for the
  thread's life, with no setting; /agents lists the roles `config/read`'s `agents` table declares, opened by their
  `config_file`, without Codex's built-in roles, which no method lists, and with no add, since a role is declared
  in `config.toml`. A memory file outside the checkout opens in the checkout's stage editor and saves in place.
  The ACP providers, Crush and Kiro CLI included, report neither.

- **A chat's /permissions and /hooks panels show what Claude Code and Codex report, and nothing elsewhere**
  (`internal/chat/permissions.go`, `claude_permissions.go`, `claude_hooks.go`, `codex_hooks.go`). Claude Code
  (2.1.330) lists its rules, with their source and the folders it may work in, through `list_permission_rules`,
  and its hooks through `get_hooks_listing`; no stream-json request changes a rule, so lich runs `claude
  edit-permission-rules --json`, the writer its VS Code extension runs, outside the sandbox and without
  `CLAUDE_CODE_CHILD_SESSION`. That writer refuses a rule that holds a secret or would land in a file git tracks,
  and its reason is the toast. The running chat watches its settings files and lists an edit about a second later,
  so the call waits up to four seconds for the list to show it. In a git worktree the local file is the main
  checkout's `.claude/settings.local.json`, which the CLI picks, not lich. Its /hooks is read only ("To add or
  change a hook, edit settings.json or ask Claude"), and so is lich's, though `claude edit-hook --json` exists for
  the VS Code extension. Left out of its /permissions: adding or removing a folder (the TUI's /add-dir answers are
  a session-only grant no request makes, or a write of `additionalDirectories` no CLI does; `list_permission_rules`
  also names a user settings folder `localSettings`, so its source cannot pick the file), the recent denials of
  auto mode and the auto mode rules tabs. A rule of an untrusted folder's project settings is not listed by
  Claude Code itself. Codex (0.170.0) has no permission rules: its /permissions is the permission profile, the
  mode the chat already sets, which the panel lists to pick. Its hooks come from `hooks/list`; trusting one writes
  `trusted_hash` of the hash the person saw, and turning one off `enabled = false`, both in its `hooks.state`
  entry of `config.toml` through `config/batchWrite` with an upsert, which keeps every other entry and field
  (lich-plugin's trust among them), and `reloadUserConfig`. Its /hooks "trust all" is not offered: each hook is
  trusted from its own row. Antigravity, opencode, oh-my-pi, Crush, Cursor CLI and Kiro CLI report neither over
  ACP, so /permissions and /hooks go to their agent as typed, as /plugin does there.

- **The Welcome and Settings › Providers install a provider with the vendor's own command, and only where that
  runs as you** (`internal/providers/install_recipes.go`). Settings runs it on the scope's machine, a server's
  through that server's lich, so the gaps below are that machine's OS, and what the installer needs (curl, npm)
  must be on the server. Each line is the vendor's install page word for word, run with no
  terminal and no stdin, `SUDO_ASKPASS` and the askpass hooks emptied, refused outright when lich runs as root: a
  step that would ask for a password fails on its own last line instead of waiting. Two have no install on
  Windows, so their cell opens the install page: opencode, whose page offers a zip and says Windows package
  managers are not supported, and Kiro CLI, whose page gives Windows the same `curl … | bash` line, which runs only
  under bash (WSL or Git Bash). Crush has no script: it needs npm on Linux and Windows and Homebrew on macOS, and
  the rest need curl with bash or sh, or PowerShell. An npm whose global prefix belongs to root fails with its own EACCES line,
  never through sudo.
- **An install's progress is an estimate** (`installProgress`): no vendor script states a percentage, so the bar
  follows the lines the installer prints, rising toward 0.9, and lands on 1 when it exits.
- **lich puts an installer's folder on PATH itself** (`putOnPath`, `terminal.AddToShellRC`). The login shell's
  PATH is read again first, so an installer that edits the rc file is found. One that only prints the export line
  (oh-my-pi's unix script, and Cursor's, which tells you to add `~/.local/bin` by hand) leaves its binary in the
  folder its recipe names: lich puts that folder ahead on the PATH it resolves binaries through and hands its
  sessions, for the rest of the run, and appends one marked line to the shell's startup file (`.zshrc` under
  `ZDOTDIR`, `.bashrc`, or `.bash_profile` on macOS, a `conf.d` file for fish, `.profile` for any other shell)
  unless it already names the folder, which carries it to the next launch and to terminals outside lich. A
  terminal already open keeps its old PATH. Only a binary found in that folder counts: anything else still ends
  on "installed, but omp is not on PATH". On Windows the scripts put their folder on the user's PATH themselves,
  and lich adds it to its own for the run.
  Cursor's pages name the binary `agent`; its script links `cursor-agent` beside it (on Windows,
  `cursor-agent.cmd` beside `agent.cmd`), which is the one lich spawns. Kiro CLI's script adds `~/.local/bin` to
  the rc files itself, but asks before replacing an install it finds, so a reinstall over one off PATH fails on
  that question.
- **A server that does not answer freezes the Recent list at this computer's first answer** (`closedProjects`):
  local rows are shown before any server is asked, but the fetch ends only when every server's call does, so a
  project closed meanwhile does not appear until then. The `+` menu, the palette and the screen with no project
  open read that one list.
- **The Welcome signs in only where lich runs the login or can open it in a terminal** (`welcomeFacts`). Claude
  Code and Codex sign in in lich's own login dialog. oh-my-pi, opencode, Cursor CLI (Linux and Windows) and Kiro
  CLI (Linux) log in in a shell card, so their Sign in needs a project (Home counts); where there is none the
  book says it signs in with the first project instead. Antigravity and Crush, and Cursor CLI on macOS and Kiro CLI on
  macOS and Windows, have no login lich can read: they show Ready once installed and sign in, or take a key, on
  their first session.

- **Each session runs in a systemd scope of its own, on a Linux desktop only** (`internal/terminal/ownscope_linux.go`):
  systemd-oomd kills a whole cgroup, and with every session in lich's it took the window down (measured 2026-12-22,
  twice in one morning). Every provider's terminal and chat, a shell and a service all start through `ownScope`. The
  agent and what it runs share one scope, so a build that eats the memory still ends its own session, and nothing
  caps what a session spends. Extensions, lich-browser and a bot's check commands stay in lich's cgroup. There is no
  scope on systemd older than 254 (`--expand-environment`), without a user manager, or when lich has no display: the
  user manager owns the scopes and stops at an ssh logout, which a server's sessions outlive. The answer is probed
  once per run. lich killed alone no longer takes a chat's builds with it: one can run on to its end.

## Session state and hooks

- **A turn lich ended under waits for a click, and some sessions never offer one** (`internal/store/turns.go`,
  `internal/relay/request.go`): a turn's row opens with it and closes with it, and one still open when the
  backend wins its port was cut, by a crash, a quit, a restart or an update alike. Nothing is sent on its own:
  the agent's last step may have gone through, and only the person knows whether to run it again. A bot's
  channel seats and routine sessions are left out (their next wake is their own), and so are a session with no
  conversation on record yet, since there is nothing to continue in, and a shell. A turn the person
  interrupted is closed, on the Stop itself in a chat, whether or not the agent confirmed it. The mark goes with
  the conversation it was made in: another one, `/clear` and `/new` included, takes it down as soon as lich hears
  of it. A chat and the terminals of Claude Code, oh-my-pi and Kiro CLI tell at once. In the other five terminals
  the mark stays until the next message: Codex, Crush and Antigravity name the new conversation only with that
  message, and Cursor CLI and opencode report no switch at all. Whoever switches there and clicks Continue before
  writing anything continues the conversation now on screen, not the one that was cut. The mark follows what the
  provider reports, on all eight: Crush before 0.99.0 reports no state, and a terminal whose plugin hooks are
  missing reports none either, so neither is ever marked. An agent
  that died alone while lich kept running leaves its terminal's turn open, and the next start marks it. A turn
  that ends in the seconds between lich letting its port go and the process exiting is marked as well: a terminal's
  hook has nowhere to report by then, and a chat's end lands after a quick relaunch read the row. A restart ends
  the chats first. A turn
  that ended with work still running in the background (a shell, a subagent, an answer another session owes) is
  over and is never marked: a dev server left running would otherwise bring its session back as cut every time,
  so a session that was only waiting on another one comes back with nothing to say it was. The notice at start
  speaks for this computer's sessions: a server's are marked on their cards alone, since its backend may have
  restarted at any time.
- **Only Claude Code's chat marks the work it left in the background** (`internal/chat/background.go`,
  `api.SessionBackgroundEvent`): the mark needs the provider to say when that work stops, or it would stay on the
  card for good. The chat's `background_tasks_changed` says it at once, whoever stopped it. In its terminal only
  the `Stop` hook lists the work, and a shell the person stops from `/tasks` starts no turn and fires no hook
  (measured on 2.1.346), so that card is not marked; Antigravity's terminal says as much, at a turn's end alone.
  oh-my-pi's terminal and Cursor CLI's chat keep the turn running until such work ends, and the card shows it
  working. Codex, opencode, Crush, Kiro CLI and Cursor CLI's terminal report none of it. The mark comes after
  the unread one and changes neither it nor the notification, so a server left running says nothing new, and a
  session waiting on another session's answer is not marked: the tooltip names that one.
- **The sidebar's status filters read the ring, nothing more** (`native/cmd/lich-native/sidebar_filter.go`):
  Waiting, Running and Unread are the card's amber, spinning and unread green ring, and Idle is everything
  else, a read turn included. A provider that cannot raise a state cannot be filtered into it: Crush
  below 0.99.0 reports no turn at all and always sits under Idle; Antigravity, oh-my-pi, Kiro CLI and Cursor CLI raise no
  permission event, so they never reach Waiting (a Kiro or Cursor session blocked on a confirmation counts as
  Running).
  Channels match by name alone and drop out when a state is picked. Counts exclude hidden seats
  and parents kept solely for context. The active session can fall out of the results as its status changes.
  It keeps the stage. From there next and previous start at opposite ends of the visible cards.
  There is no error filter: no provider reports one, and a process that exited is known only to its terminal,
  not to a store the sidebar reads. The filters are not persisted, like the query.
- **Next waiting session reads the same ring** (`waitingTarget`, `native/cmd/lich-native/hotkeys_dispatch.go`):
  it jumps only to a card whose last report is Waiting, so it never lands on the five providers the filters above
  never put under Waiting. It walks the order next session walks,
  the cards the sidebar shows (`hotkeyCards`): a card in a folded block, under a folded mother, or left out by the
  search and state filter is skipped rather than unfolded, so a waiting session folded away is reached only through
  its block's mark. The active card never counts: when it is the only one waiting, the chord does nothing and
  goes on to the terminal.
- **A hotkey in a terminal is Ctrl+Shift+letter** (`hotkeyFilters`, `native/cmd/lich-native/hotkeys_keys.go`):
  off macOS a Ctrl+letter hotkey answers to Ctrl+Shift+letter while a terminal holds the keyboard, so Ctrl+letter
  stays the program's control code; elsewhere both fire. Which one is live follows the focus of the frame before,
  so the first key after the focus moves can still meet the old set. A Ctrl+Shift+letter whose action declines
  reaches the program as a CSI u sequence (`ESC [110;6u` for N), which a shell without the kitty protocol may
  print. On macOS a letter hotkey is Command only: Ctrl+letter never fires one.
- **An interrupted turn is read off the keystrokes, not from the provider** (`internal/terminal/draft.go`,
  `hookstate.go`, `Service.noteInterrupt`): Claude Code, Codex and oh-my-pi all skip the hook that ends a turn when
  the user stops one, so lich publishes `interrupted` itself when a lone Ctrl+C or Escape reaches a session it knows
  is mid-turn. It is also raised with no keystroke when a usage limit ends a Codex turn (`internal/terminal/limit.go`). It is a guess made from bytes, and it has three
  edges. A provider session running a tool that owns the terminal — an editor opened through a shell command — takes
  Escape as the interrupt and clears the ring while the turn is still running; the next report from the provider
  puts it back. A provider that reports its own abort as the turn finishing wears the solid ring a completed turn
  does, because the provider's own word outranks the keystroke (opencode, `docs/providers/opencode.md`), and one
  that reports no state at all has no turn to end (Crush below 0.99.0). And an errand the relay delivered survives an interrupt
  on purpose: stopping a turn is not answering the request, so the sender keeps waiting for the target's next turn
  rather than being told the work is over.
- **A finished turn is unread until its own card is watched** (`native/cmd/lich-native/cardstate.go`,
  `setFocused`): the solid emerald ring means "back from the agent, not read yet", and it
  fades only for the session whose terminal is on screen **while the window has focus**. A card left focused in a
  background window keeps its ring solid until the window is touched again, which is the point, but it also means
  a desktop that reports focus oddly never fades one.
- **Crush reports state only from 0.99.0, and only from a block written for one** (`internal/agentplugin/crush.go`,
  `crushEventsVersion`; `docs/hooks/session-state.md`, Crush). Below it `PreToolUse` is Crush's only event, so
  nothing that waits for `done` fires: a task handed to such a session gets `answer="reply"` and waits out its
  ticket if the agent never calls `reply_to_session`, and its card is never named after the conversation. The
  install reads `crush --version` and writes the lifecycle hooks only when it answers 0.99.0 or newer, and a block
  is rewritten only by an install or a plugin update: a Crush upgraded past 0.99.0 under an existing block keeps
  reporting nothing until lich's next pass writes the block again (at start and every hour, `crushBlockBehind`
  asks `crush --version`), and the relay reads it that way (`Installed` asks whether lich's block registers
  `TurnEnd`). A Crush downgraded under a block written for 0.99.0 is the other way round: the events it does not
  know are recorded and never fire (0.98.1's `hook add` takes any name), so the relay waits for a `done` that does
  not come until the ticket's deadline. A conversation picked in Crush's own session list is bound by
  the `TurnStart` that also carries its first `busy`, and Crush runs the two hooks in parallel: when the `busy`
  lands first it is dropped as another conversation's, so that turn spins only from its first tool report.
  Of the 13 events lich leaves three out on purpose: `PermissionResult`,
  which runs beside the tool's flow and can land after the turn's `done`; `Interrupt`, whose only contract word
  would be `done`; and the compaction pair.
- **A CLI run as a tool inside a session is told apart by conversation id, and Kiro has none to tell by**
  (`internal/terminal/nested.go`, docs/hooks/session-state.md "Nested agent CLIs"): a `claude -p` the agent runs
  inherits the card's `LICH_*` env and reports as it. A state report naming another conversation is dropped, and a
  session-start naming one is dropped while the card's turn is open. A scripted Kiro CLI run (`--no-interactive`, how
  an agent runs one) carries no id in any hook payload (measured on 2.21.0), so a nested `kiro-cli` still reports
  as its host. The
  start guard reads lich's own turn, so a host lich never sees open cannot use it: a Crush session below 0.99.0
  reports no turn at all, so a nested CLI's start can still move what its card resumes. A plugin older than 0.20 sends no id on state reports, which are then taken as
  before.
- **Keep-awake follows the session-state report, and only that** (`internal/awake`, `turnLog.onOpen`): the
  machine is held out of idle sleep while a hook says a turn is open, so what a provider reports decides whether
  the machine stays up at all (`docs/providers/`). Linux holds it through `systemd-inhibit --what=idle`: a distro
  without systemd logs one warning per burst of work and sleeps, and a desktop that ignores logind idle
  inhibitors sleeps silently. The hold was measured on Linux only; on Windows and macOS CI proves the request
  is registered (`powercfg /requests`, `pmset -g assertions`), not that the machine stays up.
- **The two-cards-one-conversation warning reaches only the providers that report an in-app switch**
  (`internal/terminal/terminal.go` `reportDuplicate`, `native/cmd/lich-native/duplicate.go`): lich learns
  which conversation a card runs from its session-start report, so a resume typed inside the agent's own app
  is warned about only once that report names the new id. Some report it only with their next prompt or tool
  call, so a turn may already have run in both cards, and Cursor CLI and opencode report nothing at all: their
  row keeps the old id and a restart resumes the conversation the card opened with (each provider's version:
  `docs/providers/`, Hooks). Reopening from lich itself is not this gap: every door through `store.reopen`
  focuses the card that holds the conversation.
- **Only a session drawn as a chat can be driven** (`spawn.Control`, `internal/spawn/control.go`): `lich control` and
  `control_session` act through the chat of any of the eight providers, the way the person would there: a prompt or a
  slash
  command goes in as the chat's next message, an abort is the chat's Stop, and a model or an effort is set through
  the chat's own picker. A session on its terminal is refused on every provider until it is switched to GUI, since
  lich has no way into a TUI but typing, and so is a Crush below 1.2.0, which has no chat. The traps a caller walks
  into:
  - A prompt or a slash command queues behind a running turn, and the call waits up to 10 seconds (`promptWait`)
    for its turn to start: past that it reports `delivered` (exit 2) and the message still goes in when the turn
    ends. An abort with no turn running is refused.
  - A model or an effort must be one of the choices that chat's picker offers, and the error lists them. A value
    is required: there is no going back to the session's own. Codex applies the change from the next message.
    Kiro CLI's chat offers no effort and takes a model only by restarting its process, which is refused while a
    turn runs. Cursor CLI's chat is not verified.
  - `/model` and `/effort` are refused as slash commands: Claude Code's TUI writes them to
    `~/.claude/settings.json`, the default for every new session (2.1.288), and a chat's was not measured. The
    `model` and `effort` actions are the per-session route.
  - A session cannot control itself past `model`, `effort` and `compact`: an abort would end the asking turn, a new
    conversation would drop the one it runs in, and a prompt or a slash command would only run after it. Its own
    `compact` is taken as its next message, so it runs once the asking turn ends, and nothing tells the agent when.
  - `compact` sends the compaction command the chat lists (`/compact`, `/summarize`, `internal/chat/compaction.go`)
    and is refused on a chat that lists neither, Crush's among them (1.2.1); which providers list one is whatever each
    reports at its start.
  - A slash command reaches the agent as the text of a message, never the window: the commands the chat's own
    box answers itself (`/new`, `/clear`, `/reset`, and the `/mcp`, `/memory`, `/permissions` panels) are
    sent to the agent as typed, and what each agent makes of them in its structured mode was not measured.
- **A program's own status (OSC 7501) is a second source, and the hook outranks it** (`internal/terminal/progwire.go`):
  from the first hook state the window hears until a hook reports `idle` or the shell starts a prompt (OSC 133 A),
  the program's records are kept and the card is the hook's. Only Claude Code, Cursor CLI and Crush from 0.99.0
  report `idle`, so in a session lich spawned as any other provider, and in a shell lich does not integrate where one of them ran, a
  program never drives the card again (Provider support table, README). Crush below 0.99.0 reports no state, so a
  program in such a Crush session drives the card throughout. A command an agent runs through its shell tool usually writes to a pipe
  the agent reads, not to the PTY, so its report never reaches lich at all.
  - A `working`, `blocked` or `idle` record ends at a shell prompt (OSC 133 A, which lich's shell integration marks
    for bash, zsh and fish), at the next report, at a full reset (RIS) or when the session's process exits. There
    is no foreground process watch: in a shell lich does not integrate, a program that exits without reporting
    `done` or `error` leaves its state on the card until one of those. `done` and `error` end when you type or paste
    from the clipboard into the terminal (the window says so in a text frame on `/ws`); an emulator's automatic reply,
    a mouse report, a dropped or attached file and looking at the card do not end them.
  - The card shows one record: `blocked`, then `working`, then `error`, `done` and `idle`. `working` outranks the
    finished states on purpose, because they outlive a prompt and the card reads them as a finished turn; tuios
    ranks them the other way. The card has no error state, so `error` shows as a finished turn. `kind` and
    `progress` are read and dropped: the card has no place for either. The relay never sees these states, so a
    delivery does not wait on a program that says it is working, and they do not keep the machine awake.
  - A program's state reaches the card and the tray at once, at most 10 times a second per session, a burst folding
    into its newest state. Only the alerts it raises (the toast and the desktop notification, sound included) are
    limited further, in the window (`programAlerts`, `native/cmd/lich-native/program_alerts.go`), to one per session
    in 30 seconds: inside them the newest alert is held and goes out when they end, if the session is still in that
    state, so a second question arrives up to 30 seconds late rather than not at all. A hook's alerts are not limited.
    The tray's dot and menu read the current state, so they are not alerts and follow a program that flips.
  - Nothing else a report causes outside the terminal runs per report. The unread mark is written when it changes, at most
    four times in 30 seconds, and past that not at all: under a flood the mark may be out of date when a window
    reopens, which beats a late write undoing a card you read. A program's `done` does not look the pull request up
    again, re-read the plan's usage or quote the agent's last reply in its notification, and its `idle` does not
    clear the provider's mark, an in-flight relay mark or the footer's numbers, which a hook's `idle` does.
  - The backend answers `OSC 7501 ; ?`, because the window's libghostty-vt answers it only when the window sets a
    program status callback (`GHOSTTY_TERMINAL_OPT_PROGRAM_STATUS`). `native/gioterm` sets none; one that did
    would answer the query a second time. One goroutine per session writes the answers, so a child that stops
    reading its input costs one blocked write however often it asks.
  - **Unverified on Windows.** The PTY opens ConPTY without passthrough (`internal/terminal/pty_windows.go`), which
    may drop an OSC it does not know before lich reads it. Nobody has measured it there, so a report may simply never
    arrive.
- **The edit-overlap note forgets on restart, and on Kiro CLI it waits for the next prompt**
  (`internal/relay/editnote.go`, `docs/hooks/session-touched.md`). Who last wrote each path is kept in memory for the
  10-minute window, so a lich restart forgets every edit and every held note, and the first edit after one tells
  nobody. Kiro shows the model nothing a `postToolUse` hook prints, so its note is held and handed over by the next
  `userPromptSubmit`: an agent mid-turn learns of the other session only when someone next sends it a message, and
  not at all when that comes after the other session's edit left the window. Antigravity's `PostToolUse` output is
  not read either, but its `PreInvocation` runs before every model call, so there the note arrives before the next
  step. Crush older than v0.99.0 has no `PostToolUse` and gets no note. Edits made through a shell tool name no
  path and are never seen.
- **A merge conflict note is read once, at the session's next write, and only for a merge lich saw**
  (`internal/relay/mergenote.go`, `internal/project/mergecollision.go`). `AnnounceMerge` leaves the merge to every
  live agent in another checkout, and the session's next touched report has it read against its work, uncommitted
  work included; the note is the answer to a later report, since the read fetches and the hook gives up after a
  second. So an idle session costs nothing and hears nothing until it works again, one whose turn ends first hears
  in its next turn, and a conflict it makes after that one read is not told. The merges are those of the merge
  notice below (a pull request from no checkout lich follows is never seen), and a restart forgets the ones not yet
  told. The base is read from `origin`: a fork whose pull requests merge on another remote gets no note, nor does a
  fetch that fails or a git older than 2.38. Only a conflict counts, not a shared file: of 299 neighbouring merges
  of this repository 75% shared a file and 30% conflicted, so the same work done in two different files is not
  caught. It rides the hooks of the edit-overlap note and has its gaps: none on a Crush older than v0.99.0, with
  the next prompt on Kiro CLI, and none in Cursor CLI's chat, which runs no hooks.

## Transcripts, cost and plan usage

- **The words the bell, the sidebar's tooltip and the desktop notification preview come from two places**
  (`terminal.LastTurnSaid`). A chat answers from memory with its last turn's final message. A session in a terminal,
  and a chat that ended no turn since lich started, are read off the conversation on record, `turnEndFlushLag` after
  the turn's `done`: an agent slower than that to file its last line previews the turn before, and the window reads a
  turn once. After a restart, a chat turn that ended with no answer previews the last one on file. Cursor CLI in a
  terminal previews nothing, having no conversation lich can read (docs/providers/cursor.md). Crush's database is
  found through the folder of its live process, so a terminal whose process ended before the first read previews
  nothing. A failed read is not retried, and a turn read before a restart of lich comes back with no status, so no
  words either.

- **The cost readout bills per `(session, transcript)`** (`internal/pricing`, `internal/terminal/usage_cost.go`):
  each sub-agent's own transcript is counted in, so one unreadable or unpriceable sub-agent withholds the whole
  session's number. A conversation branched inside the PTY bills each response once by the provider's id for it
  (`billedResponses`), so the copy is billed again wherever the figure carries no such id: a Codex rollout,
  priced from the running total a fork carries forward (measured on 0.153.4) rather than its per-response
  records; an oh-my-pi turn written without a `responseId` (40 of 1,585 measured); and a Claude Code chat
  whose stream-json reports a cost, which is not scanned at all: the report replaces the transcript and its
  sub-agents' rows. That once is per session, because a fork lich spawns is
  netted by its fork offset instead (`SaveForkCostOffset`): skipping a response billed in another session would
  take that history off twice. A withheld number is marked `$—` on the footer
  only when the reason is standing (`costMiss.spoken` in `internal/terminal/usage_cost.go`): a transcript that
  merely could not be read this turn says nothing and keeps the last figure, so a reader cannot tell that
  absence from a session still on its first turn.
- **The daily usage ledger dates spend by the day lich counted it, and takes tokens from four providers only**
  (`internal/store/usage.go`, `usage_daily`): every save of a cost ledger files what it adds to the last one
  under the local calendar day of the save, the session, the provider that spent it and a model, with the project
  and bot copied onto the row so a deleted session, worktree or project keeps its history. A turn counted after a
  restart of lich lands on the day of the restart, and the spend kept before the ledger existed was filed whole on
  the day its session last counted a turn, with no tokens and no model. A conversation that ran before
  the ledger files nothing lich had missed of it: the update marks every conversation a session held
  (`usage_untracked`, `internal/store/recount.go`), and the first count that goes through all of one takes the mark
  off. A transcript with no row (the readout always off, a Codex conversation's later models, a sub-agent's) starts at
  what that count reads, tokens and cost. So does a row that stopped part way, where the readout was off at the
  update; where it was on the row was up to date, and the cost that count adds is new. The tokens such a row lacks
  are counted then and not filed (`readStretch` for a Claude Code row, which goes on from its offset). The footer and
  `lich cost` still show the whole conversation's cost. What follows: a turn that ended after the update and before that
  first count is taken for history, which for Antigravity, counted only by its reports, is its first turn; a row the
  readout left behind when it was turned off and on again before the update, and not since used, files that stretch
  on the day of its first count; a conversation no session held at the update, opened in lich later, is not marked and
  files its history on the day of its first count; and the save that first prices a history drops all its cost but that
  of the tokens owed since, so it drops as well what pricing those from their total misses (a 1-hour cache write's
  difference) and, under a reported figure, a turn after the update that nothing can price. Tokens come from the Claude Code transcript
  scan, the Codex rollout total and the oh-my-pi session file; Antigravity, opencode and Crush give dollars only, a
  Claude Code chat with the cost readout on is counted from the cost it reports, which carries no tokens (the row
  keeps the tokens the scan had counted before the report replaced it), and Kiro CLI and Cursor CLI report no
  dollars at all, so they file hands-on time alone. A Codex conversation that ran `/model` files each model the
  share of the running total counted under it (one row per model, `conv#model`); elsewhere the model is the one
  on the last line a scan counted, so a stretch spanning a `/model` switch is filed under the newer one; opencode, Crush, Antigravity and a reported Claude Code figure take the model the context readout names,
  empty where it names none. A fork's inherited history is taken off the
  fork's own counts as they come, figure by figure and once per fork however often its spawn runs, so nothing
  negative is filed and a fork that never counts a turn files nothing. A fork of a conversation from before the ledger
  that lich has not counted since reads that history off the parent's transcript when it spawns (`readHistory`); one
  made with the readout off has it priced later, whole, whatever the parent's row shows. Cost is
  recorded only while the cost readout (`usage.cost`) is on; tokens (`store.TokenLedger`) and hands-on time
  always are, so the transcripts are read on every report whether or not anybody pays per token. With the readout off a scan prices nothing and
  never asks the price table, so no refresh is fetched, and a row it saves keeps the cost it had and is marked
  unpriced (`store.Ledger.Unpriced`), and so is a row with a turn nothing can price (an oh-my-pi turn with no
  cost, a model newer than the build): its tokens are filed all the same. The tokens an unpriced save filed are
  owed their cost (`internal/store/owed.go`, `usage_owed`) on the day they landed: once a read can price them,
  that cost is filed on their day and taken off the day of the read, and a cost counted while the readout was
  off is filed on its own day when it is turned on. Owed tokens are priced from their total, so a 1-hour cache
  write is priced as a 5-minute one and the difference lands on the day of the read; owed cost of a session that
  never saves again stays owed. A Claude Code transcript left unpriced is read again from the top only once the
  line that had no price has one (`blockedLines` in `internal/terminal/usage_cost.go`), or once each time
  lich restarts or the session's process ends, since that line is kept in memory; until then each report resumes where the last one stopped, counting tokens alone.
  A reread that a read error stops saves nothing, so its tokens
  are not taken back, and nothing negative is ever filed: a count from the top below what its row held (a
  transcript or rollout replaced under the same name) is the row's new starting point, so the replaced file's
  history stays filed and only what the new one gains is added. A fork whose parent was counted with the readout off holds the history's tokens instead of
  its stale cost (`store.ForkHistoryTokens`); the first count with prices on prices them at the session's model
  and nets that from then on, so a parent that ran several models is netted at one rate, and until a count can
  price them the fork's cost is not netted.
- **The Usage screen sums this computer's ledger, read when it opens** (`native/cmd/lich-native/usage_screen.go`):
  a project on a server files its spend in that server's lich, so it is neither in the totals nor in the project
  picker, and a turn that ends while the screen is open shows once the screen is opened again or its period or
  project changes. The cost total names as unpriced the sessions of every provider that filed no dollars in the
  period (Kiro CLI, Cursor CLI, a terminal), counted by provider: a Claude Code session that ran while the readout
  was off, in a period where other Claude Code sessions were priced, is in neither the total nor that count.
- **The Usage screen's change is against whatever the ledger holds** (`native/cmd/lich-native/usage_data.go`): it
  shows once some project had a row on or before the first day of the period before, read by asking the report of
  all history up to that day, an aggregate that grows with the ledger and runs on every open. A readout or a
  token count that was off for part of the period before reads as a rise. A period past 30 days reads one report a
  week, and one more for each week before, since daily rows cannot say how many sessions a week had. The reads are
  separate transactions, so a turn counted between them is in one and not the other. A total's ten bars add the
  days up, so a session of several days counts in each.
- **A Claude Code chat reports its own cost and window only at a turn's end, and a terminal session its window alone**
  (`internal/chat/claude_usage.go`, `internal/terminal/chatusage.go`): Claude Code's stream-json (measured on
  2.1.330) carries the conversation's whole cost (`total_cost_usd`, carried over a resume) and each model's
  `contextWindow` in its `result`, and the plan's five-hour and seven-day windows in a `rate_limit_event` sent once
  per process, not per turn. lich puts that cost in place of the transcript scan for the conversation and that
  window under the footer's readout. Nothing in it lands mid-turn, it gives no context percentage or token count
  of its own (the tokens stay the transcript's), and when the session's model alias matches no `modelUsage` key
  and several models ran it names no window, so the readout keeps the one named from the model. The reports live
  in memory: a lich restarted before a chat's next turn scans that conversation's transcript again until one
  lands, from the top and in place of the reported figure, so until then the footer shows the scan's figure, which
  leaves out what no transcript records. The daily usage ledger files none of that again
  (`internal/store/recount.go`): the tokens each transcript had counted are kept apart when a report takes their place
  (`usage_covered`), and the cost filed beyond what the rows add up to (`usage_recount`) is taken off the scan and then
  off the next report, today's part first and then the days owed, oldest first. So a turn the report held and no price
  was on when its transcript was read may land on the day of the report. A report below what the scan came to leaves
  the larger figure filed, and one above it with no new turn, the spend no transcript records, files the difference on
  the day it lands, the first time only. A Claude Code session in its terminal names its window through
  lich-plugin's hooks (`model` and `window`, `docs/hooks/session-state.md`) and nothing else, so its cost is the
  transcript scan. That takes Claude Code 2.1.345 and lich-plugin 0.24, and the window is kept in memory for one
  conversation and one model: after a `/clear`, a model change or a restart of lich, and on an older CLI or
  plugin, the window is guessed from the model's name (`windowForModel`: 200k for Haiku up to that use, 1M for the
  rest) until the next tool call or turn end reports it, since no prompt or session start carries it. The guess is
  wrong on Haiku 5.5 (1M) and under `CLAUDE_CODE_DISABLE_1M_CONTEXT=1` (200k), both measured on 2.1.346. A switch
  between the 200k and the 1M variant of one model (`[1m]`) is no model change here, since the transcript names
  both the same: the percent stays against the window measured before it until the next report, or until the
  tokens pass that window, which drops it for the guess. A model id the hook and the transcript spell differently
  beyond a release date or a `[1m]` mark keeps the guess. The other terminals: Codex, Antigravity and Kiro CLI
  have their measured window already (the rollout, the `statusLine`, Kiro's own session file); opencode, oh-my-pi,
  Crush and Cursor CLI record none lich reads, so they show no context percent. A chat switched to its terminal
  keeps the last cost its chat reported, frozen while the terminal works on, until the chat reports again or lich
  restarts: the reported row replaced the scan's place in the transcript, so the scan cannot pick up where the
  report left off without counting the conversation twice.
- **ACP `usage_update` reports context window and USD cost on the ACP chat providers that send one, without plan rate limits**
  (`internal/chat/acp_compact.go`, `internal/terminal/chatusage.go`): `usageUpdate` forwards `size` and USD
  `cost.amount` to `ReportChatUsage` for every ACP provider in `chat.Kinds` (Antigravity, opencode, oh-my-pi,
  Crush, Cursor CLI and Kiro CLI), but neither Cursor CLI (2026.11.19) nor Kiro CLI (2.21.0) sends a `usage_update` at
  all:
  Kiro reports its spend in credits on `_kiro.dev/metadata` (`meteringUsage`), so neither has a cost to file. On
  Kiro CLI an ACP `size` overrides the window Kiro records itself. Neither ACP
  `usage_update` nor Antigravity's `statusLine` carries plan rate limits, so Antigravity reports context and cost
  only. On Windows `statusLine` runs `"<lich.exe>" antigravity-statusline`
  (`internal/terminal/antigravity_statusline_windows.go`), which works under `cmd.exe` but would be parsed as a
  string without `&` in PowerShell; which shell `agy` uses for `statusLine` on Windows has not been measured.
- **Antigravity's context percent is the one it shows only in a terminal, from 1.5.30**
  (`internal/cli/antigravity_statusline.go`, `internal/terminal/chatusage.go`): that release counts the percent over
  the limit it compacts at, 512,000 tokens on Gemini 4 Hydrogen against a window of 1,048,576, and only its
  `statusLine` says so. In the chat, `usage_update` carries the tokens and the raw window alone (measured on 1.5.30,
  where `size` was 1048576), so a chat's percent is over the whole window and reads about 49% when Antigravity
  compacts. A terminal before its first report, after a restart of lich, or on an older `agy` reads the same way.
  Beside that percent the context tooltip says "59.6K · compacts at 512K": the count is Antigravity's own total,
  2,000 to 5,000 over the newest answer's input, and the two divide into the percent. For the 300 ms or so in which
  the transcript is an answer ahead of the report, the count is that answer's input instead. Everywhere else,
  the other seven providers included, the line stays tokens over the window: lich reads a compaction limit from
  none of them. After a `/compact` typed in the terminal neither side gives the new count until the next answer:
  the payload repeats the percent from before it and the transcript's `CHECKPOINT` counts the summary call, so lich drops the percent and reads the tokens from before the compaction over the whole window.
  Antigravity showed 3% there and the card 5%. An automatic compaction closes that gap with the answer that
  follows it, a second or so later. Kiro CLI's percent is its own as well; Claude Code and Codex are read as tokens
  over the window, and the rest show none.
- **An opencode database can hold two generations, and each conversation is read from the newer one it is in**
  (`internal/terminal/sessiondb.go`, `opencode2Session`): opencode 2 copies a 1.x conversation into `session_v2`
  the first time it touches it and stops writing the 1.x tables, which it leaves in place (measured on 2.2.5
  over a 1.19.4 database). lich reads a conversation from `session_v2` when it is there and from the 1.x tables
  otherwise, so one continued under 1.x after 2.x copied it (a downgrade) shows its 2.x state.
- **The session readout is each provider's own record, and Claude Code, Codex, Antigravity and Kiro CLI fill context**
  (`internal/terminal/usage.go`, `usageSourceFor`; who shows what is README's provider table, and what each records
  is `docs/providers/`, Transcript & cost): which reading a provider gets is decided by what it writes down, not by
  what lich chose to read. The cost-only figures (oh-my-pi, opencode, Crush) are the providers' own arithmetic,
  never re-priced here, so each inherits what its own accounting leaves out, and how a sub-agent's spend reaches its
  parent's figure is measured behaviour of another tool's schema, not a promise it made: the day one changes its
  mind, the footer is silently wrong in one direction or the other, with nothing on screen saying so. Their usage
  event carries a zero window, which is what tells the footer to drop the ring (`contextReadout`,
  `native/cmd/lich-native/footer_readout.go`). A zero from any of the three is an answer and not a gap: it is what
  they record for a free model and for a subscription. The last turn's cache line (`api.SessionCache`) sits in the context
  tooltip on Claude Code, Codex and Antigravity, and in the cost tooltip on oh-my-pi and opencode, which record the split but
  no window. Crush folds its cache counts into the prompt and completion totals, Kiro files every token count as
  zero, and Cursor has no usage reader, so the three show none. The context tooltip's Cache reads line, the tokens every call of the session read back from the cache, is Claude Code only: it is summed from the transcript and its sub-agents' (`internal/terminal/usage_reread.go`), in memory and not in the cost ledger, so it works with the cost readout off and a restart of lich rescans each transcript once. A conversation branched inside the session's terminal opens with a copy of its parent's responses, and they are summed again. Codex is the one provider lich prices itself, from a slice of
  rates baked into the release (`internal/pricing/prices.json`), so an offline Codex session shows a cost at the
  rate that shipped — **stale by however long it has been since the release**, until the refresh
  (`internal/pricing/pricing.go`) lands and overrides it. What is left with no price at all is a model newer than
  the build, or one LiteLLM never priced — and with no network the refresh that would settle it never runs.
  **That absence is spoken; the staleness is not.** A session lich cannot price draws `$—` with a tooltip naming why
  (`usageEvent.CostMiss`, `costMissReasonKeys` in `native/cmd/lich-native/footer_cost.go`), while a cost billed at a
  rate the release froze reads as an ordinary figure with nothing beside it. The marker also names the reason and
  never the model or the turn, so a session whose sub-agent alone is unpriced looks like one whose every turn is.
- **Footer choices cannot add readings a provider never reports** (`native/cmd/lich-native/footer_layout.go`):
  selecting a reading the session's provider does not record renders nothing, never a zero, and hiding a reading
  hides its warning too. Cost still uses the backend setting because it controls whether
  transcripts are priced: when another profile disables it, an old layout cannot enable pricing just by
  moving an unrelated item. The editor takes no change until that setting has loaded.
  An item without data can occupy an editor slot while drawing
  nothing in the live footer — the changes outside a git checkout, or an unsupported provider reading.
- **The card's tooltip names the running model only where the readout above has one**
  (`modelRuns`, `native/cmd/lich-native/sessiontooltip.go`): the line comes from the model the session-usage
  event carries, which only Claude Code, Codex, Antigravity and Kiro CLI record (`docs/providers/`, Transcript & cost), so
  oh-my-pi, opencode, Crush and Cursor CLI get no line at all, never the model the session was born
  on standing in for one nobody read. When that model differs from the birth model (`model` column,
  `SetSessionModel`, which a pick in the session's chat replaces) the line reads "Opened on …, running …". The comparison is a heuristic, not a lookup:
  equal once both are shortened (`formatModel`), or the birth model is the family alias of the running id
  (`opus` against `claude-opus-5-5`, a `[1m]` suffix dropped). Any other alias the CLI accepts (`default`,
  `opusplan`) reads as a change, and so does a `/model` the user typed, which is intended.
- **Hands-on time on a Crush card below 0.99.0 misses every turn that calls no tool**
  (`internal/terminal/handson.go`, `noteOutput`): the figure beside the cost counts the gap between consecutive
  signs of life in a session — any hook report naming it, a keystroke at its PTY, or its own output while a turn
  is open — and drops any gap longer than `handsOnIdleGap`. The output signal is gated on the provider having
  reported `busy`, because a `tail -f`, a dev server or a TUI repainting would otherwise bill hours nobody
  worked. A Crush below 0.99.0 opens no turn (`docs/hooks/session-state.md`) and is counted only through the
  reports its tool calls fire (`docs/providers/crush.md`), so a long answer written straight out, with no
  keystroke and no report between the prompt and the reply, is worth only the gap the prompt itself closed. The
  tooltip under the figure still says the session listened to a turn (`handsOnDetail`,
  `native/cmd/lich-native/footer_handson.go`): the window reads it per provider and cannot see which Crush the
  block was written for. A plain shell session is keystrokes-only by design and not a gap: there is no agent in
  it whose work could be missed.
- **The plan gauge answers to undocumented routes, and three providers have none** (`internal/quota`; each route
  is in `docs/providers/`, Account): every route is what a provider's own CLI or dashboard polls, and none is
  published API. oh-my-pi, Crush and Kiro CLI report no plan lich can read, and opencode reports one only for an
  OpenCode Go subscription. A field renamed upstream drops the window it fed rather than
  raising anything, so a new kind of limit is invisible instead of wrong. lich reads those logins and never
  writes them: it does not refresh a token, so an expired one reads as signed out until the provider's own CLI
  rotates it. A reading is cached for five minutes because the endpoints rate-limit hard; the number on screen is
  up to that old, and nothing on it says so. A failed one replaces the numbers: a provider that was not reached (no
  connection, a 5xx) is asked again after a minute, and any other failure, a rate limit included, waits out the
  five. Antigravity always waits the five, since asking it starts its CLI. The reason is in `lich.log` alone.
- **A mode's line in the chat's menu is lich's only where the behaviour was sourced**
  (`native/cmd/lich-native/chat_modes.go` `modeDetails`): Claude Code, Codex, Antigravity's default, oh-my-pi's
  default and opencode's Plan. Crush, Cursor CLI, Kiro CLI, opencode's Build and the other Antigravity and oh-my-pi
  modes show the provider's own description, or no line; what opencode's Build may do follows the person's own config.
  A line states the provider's behaviour as documented or measured when written, and nothing
  checks it against a newer release.
- **The usage limit notice is a chat's alone, follows only a plan lich reads, and forgets a dismissal on restart**
  (`native/cmd/lich-native/chat_limit.go`): its row over the composer reads the session's own plan quota,
  so it shows on the providers the plan gauge reads (above) and in no terminal, where the agent's own TUI holds the
  prompt. A chat's account is read off its running process (`terminal.SessionAccount`), so a chat whose process has
  stopped reads as unknown and draws no row. It shows at 80%, comes back at 95% and at the limit, and reads the window that binds (a locked one, else
  the provider's active verdict, else the fullest), so a weekly cap past 80% shows over a session window that is not.
  A dismissal lives in the window's memory, per pane, until the step rises or the window starts over; a restart
  shows it again. The reading is up to five minutes old (the cache above), so the notice can arrive after the
  limit did. At the limit, Continue in offers the first other login with quota, on the providers whose
  conversations change profile (Claude Code and Codex), and Use reset only opens the account's usage, where the
  reset is spent, on Claude Code alone. "Plan usage" opens the sidebar's account panel in a dialog: the account
  new sessions of the focused provider start in, which is not the session's own when it runs in another profile.
- **A channel's context and limit are the seat's, and its limit is read by profile, not by process**
  (`native/cmd/lich-native/channel_limit.go`): a member never woken in the channel has no seat, so its card shows
  neither and it joins no line. Context shows where the footer reads it (Claude Code, Codex, Antigravity, Kiro CLI);
  opencode, oh-my-pi, Crush and Cursor CLI report none. A limit shows where the plan gauge reads one: Claude Code,
  Codex, Antigravity, Cursor CLI and opencode (a Go key alone); oh-my-pi, Crush and Kiro CLI have none.
  Antigravity, Cursor CLI and opencode are read for the machine's login alone, on a server too, so a seat in a profile
  other than Personal has no line and no limit on its card rather than Personal's numbers. The account
  is the server, the provider and the profile of the seat, since a reading by session needs a running process
  and a stopped seat has none: a configured binary that switches login is read as the profile's own, and
  two profiles signed in to one login show two lines. A dismissal is per account and channel, in the window's
  memory, so a restart shows the line again.
- **A turn a usage limit stopped is picked back up on two providers only** (`internal/terminal/limit.go`,
  `internal/relay/resume.go`): Claude Code and Codex are the two that write the limit down with its reset. On
  Antigravity, Crush, Cursor CLI and Kiro CLI nothing marks a limit at all, so the card keeps spinning until the
  next prompt; opencode and oh-my-pi retry by themselves and lich adds nothing on top. Claude Code's end arrives
  only as `StopFailure`, which an older lich-plugin does not report. Codex raises no hook for it, so an open
  Codex turn is read off its rollout every 30 seconds, and the limit is *inferred*: a turn completing with
  nothing said right after a window shows 100% spent (measured on `codex exec` 0.144.5, never on the TUI); a
  change to that shape stops the read without a word. Nothing is parked for a reset already past or more than 24
  hours out (Claude Code's own auto-continue gives up at the same horizon), nor over a prompt already parked
  there. Any turn starting before it is due drops it, which is also what keeps it from landing behind Claude
  Code's own `autoContinueAtUsageLimit`, a setting the server enables per account, which is why the prompt is due
  two minutes after the reset rather than at it. The window draws neither the limit nor the parked prompt on the card.
- **A session a usage limit stopped is offered another profile only on Claude Code and Codex, and only one whose
  plan reads** (`internal/terminal/limit_switch.go`, `internal/quota` `HasQuotaLeft`): the wait for the reset runs
  as ever, and when another logged-in profile of the same provider reads with every window under 100%, a toast
  offers it. Nothing moves without the click, because a profile can be another account and which account holds a
  conversation is the person's to say. A profile whose plan cannot be read (signed out, an error, an account lich
  may not ask about) or reads with no windows counts as having none. The readings are cached for five minutes, so
  a profile a limit stopped a turn in is not offered again before its own reset, whatever its reading says; that
  memory, like a standing offer, lives in the backend's process and a restart forgets it, and with no window
  attached the offer goes nowhere and the session just waits. Only the first profile with quota is offered. The
  toast stays until answered and is not taken down when the session moves on: a turn starting, the card closing or
  moving, or the process ending withdraws the offer, and a click after that is refused and says so. The click's
  continuation takes the row the reset's prompt sits on, so it is typed once, up to 30 seconds later, once the
  respawned session is at its prompt, and one that waits past that for a slow start carries the late notice. A
  prompt a person parked there stays and goes out at its own time, so that click moves the session and sends
  nothing. The other six providers record no limit lich can read (above), so none of them is offered anything;
  opencode's conversations could not move between profiles anyway. Nothing crosses providers.
- **The runs-out projection is a straight line over borrowed calibration, and it is silent far more often than it
  is wrong** (`internal/quota/pace.go`): a weekly window that, spent at its average rate so far, would reach 100%
  before it resets carries a time ("Runs out in 1d 9h"); every other window carries nothing. The line is the
  whole cycle's average, not the last hours' rate, so a burst reads as a rate and a quiet day pulls it back. The
  twenty-four hour grace after a reset, in which nothing is projected, is the claude-swap project's measurement
  (`src/claude_swap/pace.py`, its issue #125), not lich's own, and nothing here has been tuned against a lich
  user's accounts. The consequence to know before debugging a projection that "never appears": a window ninety
  percent spent on the first day of its cycle is deliberately unprojected, because just after a reset the rate is
  one request divided by almost nothing. Only the weekly window is projected, so the five-hour one and Codex's
  monthly free-tier window carry nothing however they are spent. The verdict is derived from the window's own
  reset time, which is the next reset and never the start (the start is that time rolled back whole windows),
  so a provider that stops reporting a reset time silently drops the projection rather than the gauge. It is
  computed when a reading is taken and so is up to the five-minute cache old; "% left at reset" is not shown.
- **Extra usage is Claude Code's alone, and Codex's reset credits are Codex's alone** (`internal/quota/claude.go`,
  `codex.go`; the usage panel and tooltip, `native/cmd/lich-native/usage_tip.go`): the Claude usage route's `extra_usage`
  block (pay-as-you-go spend past the plan, with its monthly cap) and the Codex route's
  `rate_limit_reset_credits.available_count` (how many on-demand window resets the account holds) are read from
  the payloads lich already polls and shown as one more block of the usage panel, only when the account has them on:
  an `extra_usage` that is disabled, and a count of zero, draw nothing. No other provider's route reports either,
  so the other six show their windows alone. The sidebar's account row reads per-profile plans only for Claude Code
  and Codex: Cursor CLI's and opencode's plans are read for the machine's login alone, so on their profiles other
  than Personal (and on oh-my-pi's and Kiro CLI's, which have none) its panel says usage is not measured per profile
  rather than draw another account's numbers, and the row shows no readout. The row reads the account new sessions
  spend, not the open card's: after Continue in moves a card to another login, the row still shows the project's. A `claude setup-token` login reads its windows off response headers
  (see the bullet below), which carry neither, so its panel never has the extra-usage block. The extra block's shape was
  written against the field names and a disabled account's nulls: an enabled one has not been seen in a live
  payload, so a currency or unit the route does not spell the documented way would draw a wrong amount. The
  currency symbol is known for five currencies; any other shows its ISO code. Codex's payload also carries an
  `applicable_available_count` beside the count lich reads, which says how many credits fit the window in hand;
  lich reads and shows the first.
- **Claude Code's limit resets appear only while the server believes lich is the CLI, and spending one is
  irreversible** (`internal/quota/claude.go`, `resets`, and `resets.go`, `UseReset`; the usage panel): the grants
  come in the usage route's `cedar_ember` block, which the server fills only for the user agent the CLI itself
  sends and a version it still supports. The agent lich sends is `claude-cli/<version> (external, cli)` with the
  version of the `claude` binary installed (`claude --version`, cached by path, size and modification time, one
  probe per install), and `claude-cli/2.1.328 (external, cli)` when none can be read. A machine whose `claude` is
  older than the server's floor reads `eligible: false` (`ineligible_reason: "cli_version"`) and the block silently
  disappears while the windows keep reading; the same version is sent when spending. Spending is the `Use` button of
  a grant, after an inline confirmation: `POST /api/organizations/<organization>/reset_rate_limits` with the grant,
  the program `cedar_ember` and a request id. The organization is read from the account's own `.claude.json`
  (`oauthAccount.organizationUuid`, in `CLAUDE_CONFIG_DIR` when the profile has one, else `~/.claude.json`), so an
  account that never started Claude Code has none and the spend says so rather than guess. The request id of an
  attempt is kept in the backend until the provider answers, so a retry after an error carries the id of the attempt
  that may have gone through and the server counts one spend, not two; a restart of lich forgets it. The answer
  decoding (`status` or `result`: `reset`, `already_used`, `not_limited`, `ineligible`, `cooldown`, and a
  `cooldown_until`) is written from the statuses the Claude CLI's own messages name, never from a spend: no reset was
  spent to measure the body, so a different shape reads as an error that says Claude did not say whether it went
  through. The token is only read: a 401 or 403 is "sign in to Claude Code again", never a refresh. A reset that went
  through drops the cached reading so the next one sees the limit cleared. The button exists on the sidebar footer's
  panel only; the rail's profile button keeps the old menu. Any caller that holds the lich token can call
  `quota.UseReset`, a session's own `lich` CLI included, as with every RPC method: nothing scopes a method to the
  window. Only Claude Code has grants, and a `claude setup-token` login
  has none (its windows come off headers). A grant is named for what it clears: "Full" for the weekly window, the
  model of the plan's scoped weekly cap for a model-scoped one (the server's own label when the plan has no such
  cap); the "N left" counts held grants too. The request does not send `skip_spend=1` as the CLI does: measured live, it removes the `extra_usage` block
  altogether, and with it the extra spend the panel shows.
- **Measuring a token-only Claude Code login costs a request against the very plan it measures**
  (`internal/quota/claude.go`): the usage route refuses a `claude setup-token` token, so the gauge reads that
  account the way Claude Code reads it for itself, with one message (`docs/providers/claude.md`, Account).
  Reading the gauge therefore spends quota (negligibly) and appears in the account's own usage, once per cache
  window. A Claude Code chat on that login stands in for the request with the windows its stream-json reports
  (`internal/quota/reported.go`) until one of them resets, so the request is only spent for an account no chat
  has spoken for since, though that path was not measured on a token login. A session in its
  terminal reports nothing, so a token login worked from terminals pays the request every cache window, where
  the lich-plugin mod's report used to spare it. A credentials login never uses a report: its usage route also
  names the plan, the account and the model-scoped caps a report does not carry.

## Relay, errands and subagents

- **An errand between sessions does not outlive the backend** (`internal/relay/relay.go`): tickets, waits and
  the results not collected yet live in memory, so a crash, a quit or an update drops them. Continue picks up the
  worker's turn, but its answer goes to nobody: the session that asked is not told, and has to ask again.
- **Only Claude Code, Codex, Antigravity and Kiro CLI warn a sender that its target's context is large**
  (`internal/relay/largecontext.go`, `largeContextTokens`; `terminal.ContextTokens`): a task handed to a session
  whose context is past 200k tokens is delivered as any other, and the sender's result says how big that context
  is and that an independent task costs less in a new session. The size is the footer's context readout, so the
  providers that record no window (opencode, oh-my-pi, Crush, Cursor CLI) never warn. It is read
  once, when the task is sent: a target that grows past the line while it works, or a task held until the target
  is at a prompt, is not warned again.
- **A compaction can cost a terminal worker its ticket, and nothing reminds it** (`internal/relay/observe.go`,
  `compactReminderLocked`; docs/hooks/session-state.md): a relayed task is a turn of the worker's conversation,
  and a compaction may summarise its ticket away; with two errands open an answer that names none is refused, so
  the worker cannot answer either. The reminder after a compaction lists only the errands answered by their
  ticket. A chat is never reminded, and that is intended: every errand there is answered by the turn's final
  message, so there is no ticket to remember. Claude Code, Codex, Crush and Kiro CLI chats report each compaction they
  run live; Antigravity, opencode, oh-my-pi and Cursor CLI report only a /compact or /summarize the person types
  where the provider lists it. A session in its terminal reports no compaction on any provider, so a terminal
  worker answered by its ticket (Cursor CLI, Crush, a provider without the plugin) can lose it to a compaction
  with nothing to remind it, and its card keeps the finished turn's check or shows a spinner with no tool line
  while it compacts, which reads as a stuck turn. A Claude Code terminal under a lich-plugin older than 0.22.0
  still has its mod post `compacting` to `/hook`, which lich takes, but lich reads that terminal's final message,
  so it has no ticket errand to be reminded of either.
- **A delegated task comes back by itself only where lich reads the worker's final message**
  (`internal/relay/workeranswer.go`, `answerByTurn`; `terminal.FinalMessage`; docs/hooks/notification.md, Which
  errands use it): a task is answered by its worker's last message when the turn ends, read from the chat's driver
  in a chat and from the provider's conversation in a terminal at its `done`. A terminal of Cursor CLI (no
  conversation lich can read) and of Crush below 0.99.0 (no turn end reported), or of any provider whose plugin is not
  installed,
  gets `answer="reply"` and has to call `reply_to_session`. In a terminal, a turn whose final message is word for word the one on
  record when its task went in reads as a turn that wrote nothing and ends `unanswered`; a final message that
  reaches the transcript more than 1.5 s after the `done` (`defaultFinalSettle`, not measured per provider) does too,
  and either can still be answered late by the ticket. A turn that could have been either of two open errands
  answers neither, as before.
- **Which turn a queued task runs in is exact in a chat and read off the conversation in a terminal**
  (`internal/relay/observe.go`, `turnCandidates`, `begins`; `chat.Take`, `terminal.Took`): a chat keeps the queue
  itself, on every provider that has one, runs one message a turn and says when each starts. Claude Code can still
  run a turn of its own ahead of it, for a message steered in after the last tool or for background work that
  ended: `internal/chat/claude.go`, `answersTurn`, tells its result apart by the message ids it lists (measured on
  2.1.356) and by the `origin` `task-notification` of a turn background work started (2.1.354 to 2.1.357). A Codex
  turn starts only from lich's message, and an ACP turn ends only on the response to its own `session/prompt`. In a
  terminal the queue is the provider's, so at a turn's end lich looks for the task's envelope among
  the messages that provider's conversation says the agent was given, however it runs its queue: Claude Code joins
  a queued message into the turn running when a tool ends (measured), and for the others neither the order nor the
  joining was measured. What the person typed at that session is never reported to the relay in either view: it is
  only known not to be the task, so its turn ends no task still queued behind it. What stays:
  - A task read inside a turn that was already another's leaves that turn's answer to the first
    (`ownTurnLocked`): it stays open and the worker is asked for it once. Two tasks read inside a turn that was
    neither's cannot be told apart by its end: both come back `unanswered` and the worker is asked to name each
    ticket, which still takes its answer.
  - A turn stopped by the person answers nothing, and the task it had read stays open: the end of the next task's
    turn answers that one alone, and the worker is asked for the first.
  - A Claude Code whose results list no message ids gives no sign of which one a result answers. After a message
    steered in with no tool left to end, the tasks queued behind that turn come back `unanswered`, and so does one
    that raced the turn background work starts. Where it names no `origin` either and the work ended inside the turn
    before, the task right behind that turn still takes the words of the one the work started: nothing says whether
    the notice was read in the turn it came in.
  - An ACP agent (Antigravity, opencode, oh-my-pi, Kiro CLI) that starts a turn of its own while a task's is open
    sends its words as updates nothing tells from the task's: they never end the task's turn, but with no tool call
    between they join the start of its answer (read in `internal/chat/acp.go`, never seen from a real agent).
  - A task whose turn ended on background work, or on an errand of its own, stays open while the next one runs.
    That one's end answers it alone, and the worker is asked once for the first, whose work may have ended
    inside that turn; the turn after answers it, one the person starts included. Background work
    that outlives the next task's turn too leaves both waiting, and two waiting at once both end `unanswered`.
  - Cursor CLI in a terminal keeps no conversation lich reads, so there only the turn running when the task went in
    is discounted: behind another queued message, a task can still come back `unanswered` before it is read. Not
    discounted further because a queue that joins would then leave the ticket open for good.
  - A provider that starts the next queued message before lich has read the end of the turn before it has that
    message on record already, and its task takes the wrong turn's words. Claude Code waits on its `Stop` hook;
    the others were not measured.
  - An hour with nobody waiting on it still drops a ticket whose task is queued or running (`ticketTTL`): the report
    then reaches nobody, where it used to answer the next task's ticket.
- **A worker's background work holds its answer only on Claude Code, oh-my-pi in a terminal and Cursor CLI's
  chat** (`internal/relay/observe.go`, `turnCandidates`; `terminal.BackgroundWork`; `internal/chat/claude_shells.go`,
  `claudeWake`; docs/hooks/session-state.md, `background`): a turn that ends with a command or a subagent of the
  provider's own still running answers no errand, and the turn the work's end starts does. Claude Code 2.1.330
  (measured, shell and background subagent): its chat lists the work in `background_tasks_changed` and its `Stop`
  in `background_tasks`, and the work's end starts a turn whose prompt is a task notification; in a terminal the
  `done` carries it as `background` only from the lich-plugin release that forwards `background_tasks`, and
  answers early until then. oh-my-pi holds its `session_stop` while async work is pending (read in its source,
  not measured), and Cursor CLI's chat holds `session/prompt` open on the shells it watches, running the follow-up
  turns itself (read in its bundle; background subagents only with the `subagents` client capability, which lich
  does not send). Everywhere else a turn's end answers with the interim words, for one of two reasons. Codex
  (measured on 0.170.0: a unified-exec command and a spawned agent both outlive the turn) starts no turn when
  either ends, so holding the errand would hold it forever: its turn's end stays the answer, the honest one,
  since the agent never learns the work finished either; its stable app-server API and its closed `Stop` schema
  name no background work. The rest start a turn lich cannot tell from a finished one: opencode (background
  subagents, behind `OPENCODE_EXPERIMENTAL_BACKGROUND_SUBAGENTS`; its `session.status` goes idle with the child
  busy), Crush (`TurnEnd` carries only the last message), Kiro CLI (a delegate's result waits for the next
  prompt; its chat's `_kiro.dev/subagent/list_update` is not read), Antigravity (its `Stop` has `fullyIdle`, which
  lich-plugin does not forward) and Cursor CLI's terminal (its `stop` names none); in a chat the ACP providers'
  self-started turn arrives as updates with no `session/prompt` running, which the ACP driver does not run as a
  turn. All read from shipped binaries, not measured.
- **A subagent card is not listed lich's folder, project, service and handoff tools** (`internal/cli/mcp.go`,
  `cardTools`): every request a card makes carries its tool list, and a card does the task it was handed. A
  card asked to file sessions, close a project, run a service or hand off says it has no tool for it; a call by
  name still runs, so a client that kept an older list loses nothing. Same on every provider that reaches
  `lich mcp`: the depth is read from the backend by `LICH_SESSION_ID`, which every tool already needs.
- **Codex and Kiro CLI sessions get the spawn briefing, not lich's MCP instructions** (`internal/cli/mcp.go`,
  `mcpInstructions`; `internal/terminal/command.go`, `codexBriefingArgs`, `briefingEnv`): both initialize the
  server, list its tools and never hand its initialize `instructions` to the model (measured 2026-11-07 on
  0.162.1 and 2.21.0, `docs/providers/codex.md`, `docs/providers/kiro.md`). Each now gets the short briefing by a
  route of its own (a `developer_instructions` override on Codex, an `agentSpawn` hook on Kiro), so the longer text
  about waiting without polling and answering tickets still stops at each tool's own description there. On Codex,
  a user whose `config.toml` sets `developer_instructions` keeps their text and gets no briefing, since a `-c`
  would replace it; a project's `.codex/config.toml` setting it is replaced for the session, unread; and a
  conversation resumed or forked keeps whatever it was born with, none if it began before this or outside lich.
  On Kiro, the hook is written by the plugin install, so an agent installed earlier briefs nothing until the next
  one. Claude Code, Antigravity, opencode and Crush were measured passing the instructions on; Cursor CLI was not
  measured (no login on the measuring machine), and oh-my-pi is briefed on its command line whatever its MCP
  client does.
- **A new Claude Code session's roster name is its own, and lich does not know it** (`internal/terminal`,
  `nameArgs`; `internal/relay`, `RosterNameOf`): lich spawns it without `--name`, because a name passed there is
  the user's to Claude Code and a session holding one never writes the `ai-title` its card is titled from
  (measured on 2.1.306). It names itself after its directory and a random suffix, which keeps the roster
  unambiguous, but writes that name only into `~/.claude/sessions/<pid>.json`, keyed by a pid a confined
  session's namespace hides. So `list_sessions`, `lich sessions` and `lich whoami` show no second name for it,
  and a name an agent read off Claude Code's own `/list-agents` is not one lich resolves: that agent reaches the
  session through its own messaging or by the card's label. A `/rename` or a fork puts a name on record, and from
  then on lich answers to it; a fork pays for it with its `ai-title`.
- **A prompt in use is recognised from the bytes going in, never from the line itself**
  (`internal/terminal/draft.go`; typed deliveries only, a session drawn as a chat takes the message as its next one): a relayed message pastes at the prompt and sends an Enter behind it, so lich
  holds the delivery back while the user has unsent input there. What it counts is printable input since the last
  Enter, escape sequences skipped — it cannot see the line, so an edit that leaves it empty by another route
  (Ctrl+W, a click into the middle of it) reads as a draft that is still there, and a delivery waits out
  `draftIdle` for nothing. The stale-draft release is what keeps that a delay instead of a wedged relay. The hold
  is not drawn on the card: a delivery held there answers to its sender, through the ticket. What stays open is the provider that takes keystrokes through anything other than this PTY, which is
  invisible to every part of this.
- **`lich insert` pastes and leaves it, so what the person sees is the provider's own paste handling**
  (`internal/relay/insert.go`, `internal/terminal` `AtPrompt`): it types a bracketed paste at the PTY of all eight
  providers alike and presses nothing. The same gaps as a typed
  delivery apply and are not closed here. On Windows (ConPTY) the paste markers are dropped, so a multi-line
  selection reaches the TUI as typed characters and each provider's burst heuristic decides whether a newline
  inside it submits the line — measured on none of them, since there is no Windows hardware here. A provider that
  collapses a long paste (Claude Code's `[Pasted text #1 +40 lines]`) shows the placeholder, not the text, and the
  person cannot edit what is inside it. And a prompt lich cannot see — a trust dialog, a question of the provider's
  own — takes the text as an answer: `AtPrompt` only knows the agent has gone quiet, which `waiting` (reported by
  some providers) is what refuses; the rest are on the same footing as `send`. It ignores the user's unsent draft
  on purpose, unlike `send`, because it adds to the line instead of sending it; the draft heuristic's blind spots
  (above) do not apply to it for that reason.
- **`lich focus` raises the window the way a second launch does, with the same gaps**
  (`internal/relay/focus.go`, `SetRaiseWindow`): the card is opened by an event to the window, and the window
  is brought to the front, or opened when none is, best-effort as for a second launch. It reaches only live sessions other than the caller's own, as every
  command resolving a target does.
- **An interrupted wait lets go only when the caller says so, and oh-my-pi never says so**
  (`internal/cli/mcp.go`, `runMCP`; `internal/relay/inbox.go`, `collect`): a wait whose caller is gone must not
  take a result, because nothing reads it and the nudge was skipped for its sake. `lich wait` killed with Ctrl-C
  closes its connection and the backend sees the request's context end. An MCP tool call interrupted with Esc
  does not close anything: the `lich mcp` process lives on, so the backend only lets go when the client sends
  `notifications/cancelled`. The MCP clients of Claude Code, Codex, Antigravity, opencode, Crush, Cursor CLI and
  Kiro CLI carry that message (read in their shipped binaries, not measured Esc by Esc); oh-my-pi's does not, so
  an interrupted `wait_for_answer` or `send_to_session` there keeps holding the line until its own timeout, at most
  90 seconds (`mcpMaxWait`), and a result landing in that window is taken by a wait nobody reads. And even where
  the cancellation arrives, delivery is not acknowledged: a result drained in the instant before the hang-up
  reaches the backend, or already written back when the client withdraws the call, is lost with the reply. The
  window is the round-trip of one message, not the length of the wait.
- **A private errand is opt-in, because lich cannot tell a subagent from its session** (`internal/relay`,
  `SendPrivate`): a subagent or workflow step reaches lich through the session's own `lich mcp` and
  `LICH_SESSION_ID`, and an MCP call carries nothing that names its caller (Claude Code 2.1.288 sends only
  `claudecode/toolUseId` and `progressToken`). One that sends without `private` is the session to lich: a sibling's
  no-ticket collect can take its result and the note lands at the session's prompt, both measured on 2026-10-03.
  A private result is announced nowhere, so only its ticket recovers it, and when the ticket's hour runs out only a
  wait on that ticket hears it expired: one that comes back after another hour, or never, is told nothing. It covers tickets, not ownership: the sessions and worktrees a step opens still come from the session, their
  marks and stalled toasts land on its card, and closing them is the workflow's own job.
- **A relayed Enter is timed against silence, not against the target** (`internal/relay`, `awaitSettled`; typed deliveries only, a session drawn as a chat takes the message as its next one): lich
  presses Enter once the target's PTY has been quiet for `defaultSubmitDelay`, because nothing here can read a TUI's
  screen to know it has taken the paste in. The window that opens on the target's own keyboard is closed rather
  than lived with: from the paste to the Enter its keystrokes are held and written at the prompt the Enter leaves
  behind (`terminal.HoldInput`), so what a person types there is late by the length of the window instead of
  submitted inside somebody else's message. Held, not dropped — but held is still not typed: an interrupt reached
  for in that window lands after the delivery, on the turn the delivery started. On Windows that quiet is the whole instrument — ConPTY hands a child key
  events rather than bytes, the bracketed paste markers do not survive, and every provider TUI then guesses at where
  a paste ends from timing alone. A target that repaints on a timer of its own never goes quiet and gets its Enter
  at `defaultSettleLimit` regardless, which is the case this cannot tell from a paste still arriving.
- **A relayed message reaches a session drawn as a chat as its next message, and every terminal by typing**
  (`internal/relay`, `deliver`, `handOff` and `handToChat`; `terminal.ChatPrompt`): a task, a result and a
  scheduled prompt, each in its notification envelope (docs/hooks/notification.md), are typed at a terminal
  session of every provider, Claude Code's TUI included, with every trap the typed-delivery bullets above
  describe; a session drawn as a chat takes the envelope as its next message instead. A Claude Code TUI is typed
  at once it is ready, with nothing inside it waited for. A lich-plugin older than 0.22.0 still loads
  that mod, and a message typed while the mod attached was measured left on the prompt with its Enter lost
  (2.1.326): under such a plugin a new session's first message can be left on its prompt unsent, and updating
  the plugin is the fix.
- **A merge is announced only to a card running at that moment, and one made outside lich up to a minute late**
  (`internal/relay`, `AnnounceMerge`; called from the Pulls screen's merge and by the pull request watch,
  `internal/project` `RunBranchPRWatch`): a merge on github.com, with `gh` in a terminal or by an agent is found by
  the watch, the one reader of a checkout's pull request, which the cards' badges hear too. Each minute it reads,
  one `gh pr view` (`glab mr list` on GitLab) each, every checkout a live agent runs in and every one whose last read found an open pull
  request; any other is read only when a window asks (its branch or head moved, a turn ended there, the window came
  back into focus). A merge is announced only when one read saw the pull request open and a later one sees it
  merged, so one that merged while lich was closed, or before any read saw it open, is never announced; a card
  parked while the merge is seen, or never opened, stays believing it is open. What was read and what was announced
  live in memory, so a restart forgets both: a merge already announced is not repeated, because the next read
  finds it merged without having seen it open. The session that opened one of the checkout's sessions hears it
  too, wherever it runs, but only that one: the session that opened the opener does not. The notice also lands as
  a delivery like any other, so a cleanup clicked in the second before it starts a turn finds no session mid-turn,
  asks nothing, and removes the checkout with the notice still on its way.
- **A provider's own subagent becomes a lich card only where its hooks run** (`internal/subagent`;
  docs/hooks/subagent-cards.md; before lich-plugin 0.22.0, the Claude Code mod's `hooks/agent-cards.js`): the
  plugin's pre-tool hook asks `/subagent` before the provider's subagent tool runs, and lich opens a
  general-purpose task as a lich session and vetoes the native call. The card opens in the asking session's checkout
  (`spawn.OpenSubagent`), unless the call asked for worktree isolation, which opens a worktree of its own; it is
  filed with the asker (in the asker's folder, or one named after it that the asker is filed under too, and in
  none when the asker works for a bot), its
  errand is kept past `ticketTTL` for as long as the worker runs,
  the asker hears once per block when the worker waits on a permission, and the report comes back in a
  `worker-finished` envelope (docs/hooks/notification.md), whole as the asker's next chat message, cut at 4000
  characters with `truncated` saying how much waits on the ticket. At an asker in its terminal the envelope is
  typed without its `<result>`, and the report waits for `wait_for_answer`. The worker answers by its turn's final
  message wherever lich reads one, so its task envelope says `answer="last-message"`, and by the ticket elsewhere
  (the delegated-task bullet above). A worker's report,
  and a turn end that would call a ticket-carrying errand unanswered (`relay.turnCandidates`), wait for the
  errands it sent itself (`relay.awaitsOutcomeLocked`); one of those that ages out on `ticketTTL` is filed in the worker's inbox as `expired`
  (`relay.sweep`, run on the scheduled-prompt tick, so it lands up to 30 seconds late), and that notice starts
  the turn whose report is the answer. Closing a worker
  ends its errand (`relay.SessionClosed`, wired before the PTY is killed so the SessionEnd its CLI reports finds
  nothing to call unanswered) without a word to an asker that closed it itself, as TaskStop does; closed from
  its card or by another session, the asker is told it `stopped`. Who closed it is the session `lich close` runs
  in (`terminal.CloseBy`), so a TaskStop run from anywhere but the asker's own process reads as someone else's. A worker in
  the asker's checkout is parked once it answered and the turn it answered in ended (`relay.SetWorkerFinished`,
  `spawn.CloseFinishedWorker`) with nothing it sent still out, only when the asker is the session that opened it, so typing into its card after its report means resuming it from the history; one
  on its own worktree, pinned, stopped with Esc, holding another errand, or whose asker is gone stays open. Esc in
  the asker leaves its workers running, as it leaves Claude Code's own background agents (measured on 2.1.289);
  under a lich-plugin older than 0.22.0 the mod's TaskStop stops one and Claude Code's `ctrl+x ctrl+k` does not.
  Cards
  nest two levels deep (`subagent.MaxDepth`): a worker turns its own subagents into cards,
  and a worker it opened spawns with `LICH_SUBAGENT_CARDS=off`, so that one's stay native, and is briefed to fan
  out with them rather than with new lich sessions; nothing but that briefing stops it opening plain sessions
  with `lich open`. A worker needs lich-plugin 0.19.0 to nest, since an older mod tells a worker only by
  `LICH_SUBAGENT_CARDS=off`; under one every worker keeps its subagents native. A nested card's report climbs
  back through each worker above it, and each answers only once its own outcomes are in, so a card stopped deep
  in the tree reaches its asker as a stop, not as silence. Closing a worker leaves the cards it opened running,
  as it leaves its own. Under a lich-plugin older than 0.22.0 only Claude Code's mod converts a call, and the other
  seven providers' subagents stay inside their CLI. Each provider keeps its read-only exploration type native
  (Claude Code every type but general-purpose and claude, Codex `explorer`, opencode `explore`, oh-my-pi `scout`, Antigravity
  `research`, Cursor CLI `explore`), and a call that mixes one with other tasks stays native as a whole, since a
  veto is the call's; so do a workflow step, another plugin's spawn, a call from inside a native subagent and the
  subagents of a worker two levels down, and the worker is reached with `send_to_session` or `lich send`, never with
  the provider's own message tool. Settings › Subagents turns a provider's cards off, and a plugin older than the
  hook still reads `LICH_SUBAGENT_CARDS=off`, which lich exports to a worker past the depth cards nest to and, under
  such a plugin, to every Claude Code session whose cards are off.
  A call lich cannot open within 5 s runs natively, and what it opened after that is closed; so is a call whose
  hook gave up before lich answered.
- **A subagent card starts lean only on Claude Code, opencode and oh-my-pi** (`internal/subagent/cards.go`,
  docs/hooks/subagent-cards.md, What a card brings): a card brings lich, the project's own instructions and what
  Settings › Subagents has it bring, nothing else by default. Codex, Crush, Cursor CLI, Kiro CLI and Antigravity
  have no way lich uses to start a session with less (no per-spawn knob for MCP, plugins or memory in their
  `--help`; Codex's `-c plugins."<id>".enabled=false` and `--disable apps` are documented but not measured yet, and
  Kiro injects AGENTS.md, README.md and its skills on its own), so a card of theirs brings everything; the switch that turns their cards off still works.
  What always comes even where a card is lean: Claude Code's user hooks from `settings.json` (no knob drops them
  without lich's), claude.ai connectors and a project's or local-scope MCP servers (not listed, since lich does
  not read them without a session), opencode's plugins and oh-my-pi's MCP servers. A card the user takes over
  keeps what it was born with until it is restarted. A Claude Code card no longer reads the user's auto memory
  unless Memory is picked, which a user upgrading has to turn back on.
- **A bot's channel seats and routine sessions leave the person's setup out only on Claude Code, Codex, opencode
  and oh-my-pi** (`internal/subagent/cards.go` Seat, `internal/terminal/lean.go`): a session `OpenLeanSeat` opens
  is marked lean on its row before its agent starts, and every spawn of it, a restart or resume included, runs as a
  subagent card that brings the library's servers and nothing else of the person's, whatever Settings › Subagents
  picks; the bot's own servers ride as before. On top of a card's routes, Claude Code gets `--strict-mcp-config`,
  which drops the claude.ai connectors and a project's `.mcp.json` too (lich's, the library's and the bot's are all on
  `--mcp-config`), and Codex gets `-c mcp_servers.<name>.enabled=false` for each server of the person's
  `config.toml` and `-c features.memories=false` (measured on 0.170.0: `-c mcp_servers={}` merges rather than
  replaces, so each is named). Measured on a replay of a seat's argv (Claude Code 2.1.337, Opus, first call): 51.6k
  to 53.4k tokens before, 36.7k after; `--strict-mcp-config` and the auto memory alone took it to 33.9k, and turning
  the person's plugins off cost 2.8k back on that machine, where one plugin's absence grew the prompt by 4.6k.
  What still comes: on Claude Code the hooks of the person's `settings.json` (`--setting-sources project,local`
  would drop them and with them their permissions and environment, for 1.9k measured) and their CLAUDE.md
  (`CLAUDE_CODE_DISABLE_CLAUDE_MDS` drops the project's too); on Codex its plugins and a project's
  `.codex/config.toml` servers; the rest as a card's, above. Antigravity, Crush, Cursor CLI and Kiro CLI start a
  seat with everything, as their cards; Crush's composed `CRUSH_GLOBAL_CONFIG` and Kiro CLI's agent copy
  (`includeMcpJson`) could carry less and are not used for it yet. A bot's chat, its own session, is never lean.
  A server of the person's own config named like one of the library's or the bot's knocks that one out of a seat:
  `library.CardItems` lists the person's first, so the seat leaves the name out, and Claude Code's
  `deniedMcpServers` blocks it on `--mcp-config` too while `cardLibrary` drops it from the delivery
  (`internal/subagent/cards.go`, `internal/terminal/cards.go`). A Codex server whose name the `-c` dotted path cannot
  carry (anything outside letters, digits, `_` and `-`) stays on in a seat, with no warning.
- **Cursor CLI's chat runs no hooks** (docs/hooks/subagent-cards.md, Known ceilings): `cursor-agent acp` runs
  neither Cursor's hooks nor the Claude Code install's, so a Cursor chat's subagent runs natively and never becomes a
  card; in a terminal it does.
- **Codex skips a changed lich hook in silence**: Codex trusts a hook by its hash and runs one whose content changed
  not at all, with no warning (measured on 0.170.0), so its subagents run natively until the person trusts lich's
  hook again. The first Codex session of a lich run reads `hooks/list` (`internal/codexhooks`): a chat through its
  own app-server, a terminal session through a short-lived `codex app-server` started on the session's binary,
  directory and `CODEX_HOME`, under a second (measured on 0.170.0), which only reads. When lich-plugin's PreToolUse
  entry is `modified` or `untrusted` a toast says so and opens that session's chat `/hooks` panel, switching a
  terminal session to its chat first; the person trusts the hook there, lich never does. One check per run: a hook
  changed while lich runs is told on the next start. lich ends that app-server by closing its stdin and kills it after
  2 seconds (`endGrace`): the kill reaches only the process lich started, so a binary under an npm shim that ignores
  its stdin that long outlives the session.
- **A disabled lich plugin is turned back on, or never read, wherever lich can do it** (`internal/agentplugin`,
  `internal/terminal/plugin.go`): Claude Code, Cursor CLI, opencode and oh-my-pi sessions load lich's own copy of
  the plugin on their command line or inline config (Plugin install and upgrades), so a plugin the person turned off
  or removed in their config costs a lich session nothing. Codex and Antigravity take no plugin per session (Codex
  0.170.0 runs no hook from a `-c` override, and ignores a `-c` that turns a plugin on or off; Antigravity 1.5.15's
  `--settings` refuses every plugin key), so they keep the install and lich turns it back on before each spawn:
  `enabled = false` under `[plugins."lich@lich-plugin"]` in the `config.toml` of the home the session runs in
  becomes `true`, and Antigravity runs `agy plugin enable lich` when `plugins.lich.enabled` in
  `~/.gemini/config/config.json` is false. A Codex session already open does not pick it up: Codex reads the switch
  when a conversation starts, so it reaches the next conversation of the same process, a `/new` in its terminal
  included (measured on 0.170.0). A Codex chat's `/plugin` detail also offers Turn on. Crush and Kiro
  CLI have no switch for the files lich writes, beyond removing them, which costs their sessions the plugin until
  lich's next pass writes them again.
- **Codex runs every lich MCP tool without asking** (`internal/terminal/command.go`, `mcpArgs`): a Codex session
  is spawned with `-c mcp_servers.lich.default_tools_approval_mode="approve"`, so the `open_session` a vetoed or
  sealed subagent call is sent to never waits on an approval, and neither does any other lich tool. The tools only
  reach lich's own loopback API with the session's token.
- **Codex's default multi-agent (v2) hands lich the task encrypted**: lich opens nothing for it and its reason sends
  the model to `open_session` with the task in clear, which is an ordinary errand; a `wait_agent` after it is vetoed
  too while no native subagent can be running (docs/hooks/subagent-cards.md).
- **The subagent veto needs jq, and only `lich doctor` checks for it**: `hooks/veto-subagent.sh` lets every call
  run natively when `jq` is missing, as the reports already go silent without it. No install step brings jq and the
  window says nothing, so a machine without jq sees no card for an agent's own subagent; `lich doctor` warns and
  names the command that installs it.
- **oh-my-pi's chat takes the plugin's extension only on its root, before `acp`**: `acp` takes no flags of its own,
  and the root's (`-e`, `--config`, a lean card's `--no-extensions`, `--no-skills`, `--no-rules`) are passed before it
  (measured on 19.1.1), so without the extension there a chat's subagent runs natively.
- **A vetoed call is drawn as opened only where the chat's tool item carries the hook's `tool_use_id`**
  (`native/cmd/lich-native/chat_veto.go`): Claude Code's chat does (its item id is the `toolu_` id). Codex's
  app-server chat draws no item at all for a vetoed spawn, so nothing there is drawn as failed, and the redirect's
  `open_session` item carries the hook's id (`exec-…`) (measured). The ACP chats' item ids were not measured against
  their hooks' ids; where they differ the call is still drawn as the failed call the provider reports.
- **The ping-pong breaker knows a turn did no work only from the tools its hooks named** (`internal/relay/pingpong.go`):
  a message between the same two sessions counts toward the streak only when the sending turn reported tools through
  `PreToolUse` and every one was a relay tool (`send_to_session`, `reply_to_session`, `wait_for_answer`,
  `list_sessions`). The second such message in a row carries a warning and the fourth is refused. Crush below 0.99.0
  reports no tools, and neither does a provider without the plugin installed, so a message from or to such a
  session never counts: it may be working unseen. A turn that reaches the relay through the command line
  (`lich send`, `"$LICH_BIN" reply`) ran a shell tool, which reads as work, so an exchange held that way is not caught
  either. A report that reaches lich after the send it precedes reads the same way: the breaker errs toward letting a
  message through. Only `send_to_session` and `lich send` count as hops; a reply closes an errand and is never
  refused. The streak ends when either session messages a
  third one, when a person sends a line at either prompt from the window, or when either session runs anything but a
  relay tool, so a worker's work between a coordinator's tasks ends it.
- **The chain limit follows a message only through the errand it was sent on** (`internal/relay/chain.go`): a
  message is one deeper than the deepest relayed task its sender still owes an answer to, and the fifth in a chain is
  refused. That is read off the relay's own tickets, so it is the same on all eight providers. A session that replies
  to its task before passing it on, or whose turn ended and closed the errand unanswered, owes nothing and starts
  the chain over, and so does a turn that worked, on the ping-pong breaker's rule and with its gaps (Crush below 0.99.0 is
  never counted). A turn the user started while an errand is still owed keeps that errand's depth.
- **A pull request linked to a session by hand shows on its badges, and nothing else follows it**
  (`internal/project/sessionpr.go`, `native/cmd/lich-native/sessionpr_store.go`). The watch, its merge notice and
  the Schedule dialog's pull request conditions still read the branch's, even one the person unlinked. A link is
  read again on the minute tick only while its session is live, and only while it is open or its last read
  failed, so a closed card's link keeps the state it last read and a merged one is never read again. A link made
  by number opens on Pulls, one made by URL in the browser, since Pulls lists the project's repository only. With
  several links the newest one is the badge and the rest are named in its tooltip, the branch's among them; an
  unlink of the branch's pull request hides it from that session for good, until it is linked again.
- **A session's watch reads only what the pull request of its branch says** (`internal/relay/watch.go`,
  `internal/project/branchpr.go`). GitHub only, through `gh`, and the window cannot tell a remote gh does not
  speak to: such a session's dialog says "no pull request yet" for good. Checks count once none is pending, so
  a long matrix reports a failure only when it ends. `review` means a submitted review; a plain comment on the
  conversation does not fire it, and reviews already there when the watch is armed are the baseline. A read is
  once a minute per checkout, one more `gh` call for a checkout that holds a watch. The run limit
  (`api.WatchRunLimit`, 3) counts per pull request and an agent re-arming keeps its count; a person arming starts
  it over. It is checked when the condition holds again, so the third run succeeding says nothing. A session
  holds one trigger, a time or a condition, but lich's own continuation after a usage limit may sit beside a
  watch, and Remove takes off the watch first. `lich schedule` acts only on the session it runs in, and a time
  or condition the person set refuses it.
- **Only a GitHub Actions job carries a log in `lich check-log`** (`internal/project/checklog.go`): the job is
  read off the check's `detailsUrl` (`.../actions/runs/<run>/job/<job>`), so a commit status or another app's
  check is listed by name and link with nothing more. Logs are read only once no check is pending, since gh
  refuses a job's log while its run goes on. When GitHub's archive does not split a job by step (gh names every
  line `UNKNOWN STEP`, which is what this repository's runs get), the failing step is guessed from the runner's
  own markers: the last `##[group]Run` before the job's last `##[error]`. A job with two failing steps under
  `continue-on-error` then shows the last one only, and a step that prints its own `##[group]Run` line is cut
  there. Nothing parses a test framework's output: the tail is whatever the step printed last.
- **A bot's routine runs only while its session has a process** (`internal/bots`, `consider`). On the desktop that
  is while lich is open and the session's project is open; a session whose project is closed keeps its routine's
  occurrence and runs it once, the latest one, when it is back, with the late notice the relay writes. Missed
  occurrences never queue. On a remote server the backend does not close with the window, so the bot runs on.
  A session busy past its routine's next occurrence skips the older one, recorded as skipped in its history.
- **A routine run ends with its session's turn, so it needs the turn's end and final message**
  (`internal/bots`, `observeRun`). Quiet by `[[quiet]]` reads the final message, which lich cannot read for
  Cursor CLI in a terminal (only `routine_quiet` works there) nor for Crush below 0.99.0, which reports no turn
  end at all: its run stays in flight until `maxRunLength` (3 hours) ends it as failed, holding that bot's
  routines meanwhile. The 3 hours leave out the time the turn waits on the person (`heldTime`), so a question
  nobody answers holds the bot's routines until somebody does or the session's process ends. A done that arrives
  before the session reported busy is the turn already running when the routine was handed over, and is skipped; a
  provider that reports no busy leaves its run waiting for the same 3 hours. Five failed runs in a row pause the bot
  until the person resumes it, and the daily limit (48 runs by default) pauses it until local midnight.
- **A bot's daily spend limit holds what the usage ledger filed, after it filed it** (`internal/store/bot_spend.go`,
  `internal/bots/spend.go`). `spendUnit` decides the unit from the provider of the bot's own session, its view and
  `usage.cost`: tokens on Codex, oh-my-pi and Claude Code, but dollars in a Claude Code chat with the cost readout on, whose
  report carries no tokens; dollars on Antigravity, opencode and Crush with the readout on; nothing on Cursor CLI and
  Kiro CLI, nor on those three with it off. So the readout, the view or the agent changing under a saved limit turns it off
  (`api.BotSpend.Off`) until it is set again or the unit is back, while a pause it had already set stays until
  midnight or Resume. The limit is looked at when it is set and when a routine comes due, and never cuts a turn, so a run, or a worker
  the bot opened, can go past it by any amount. A turn's tokens are read as its end is reported and again 0.5
  seconds later (`turnEndFlushLag`), and routines are looked at every 30 seconds, so a look landing in that gap
  starts one more run; a chat's reported cost lands only at a turn's end, and a turn read after a restart of lich
  counts on that day. Only the bot's unit is added up: a worker on an agent that does not record it, or a Claude
  Code seat drawn the other way with the readout on, is left out. `usageBotOf` finds the bot by going up the
  sessions that opened one another, as they stand when the spend is filed, so a chain broken on the way up leaves
  what is under the break to no bot: a session deleted, a closed card resumed (it comes back under a new id, which
  the sessions it had opened do not name), or a bot moved to another agent, login or session: the ones it and its
  old seats had opened still lead to the chat it left, so what they spend after the move counts for no bot. A seat that starts a new conversation keeps its id, and one replaced after its card closed still
  leads to its member. Days filed before stay under the bot, or none, they were filed under. A session made a bot mid-day has that whole day
  counted, and a chat a bot left for another agent still counts under the bot until midnight when it had spent
  that day. The window hears of new spend within a tick (`noteSpend`).
- **A routine's failed turn is known in every chat, and in a terminal only on Claude Code and Codex**
  (`internal/terminal/turnfault.go`, `internal/bots`, `conclude`). A provider reports a failed turn's end as any
  other (`done`), so the cause is read where it is kept. A chat's driver has every error, in the provider's words;
  a missing login is told apart as the Log in notice tells it (`loginFailure`), on the ACP providers by a code only
  Crush was measured sending, with no model provider configured. In a terminal, Claude Code's transcript names the
  error and Codex's rollout shows
  only a usage limit, with no words for it, so that run reads failed with no reason: a Codex turn refused for its
  login, and any failed turn of Antigravity, opencode, oh-my-pi, Crush, Cursor CLI and Kiro CLI, still ends its run as
  reported and clears the failures before it. A missing login pauses the bot at the first failure until the person
  resumes it, even once logged in again; a usage limit pauses it until its reset where lich reads one (Claude Code and
  Codex, `usageLimitFor`), and moving the bot to a login with quota does not lift that pause: Resume does. Any other
  failure, a limit with no reset included, counts toward the five in a row. The occurrences a pause covers are
  skipped. Claude Code writes a turn's last line after its hook ran, so a run there ends up to 1.5 seconds after its
  turn (`turnSettle`), and a line later than that reads as a turn that finished. A run whose chat process ended under
  it, by a crash or by lich quitting, is stopped and counts neither way, since the two are not told apart. A channel's
  wake looks at none of this.
- **A run lich ended under is stopped at the next start, with no length and no second try**
  (`internal/store/bots.go`, `StopOpenRuns`): nothing written on the way out is trusted, so when it was cut is not
  known and the run ends where it started. It neither counts as a failure nor clears the ones before it, and the
  occurrence is spent: the routine runs again when it next comes due.
- **A routine's check command runs on the routine clock, one at a time** (`internal/bots`, `runCheck`), through
  `/bin/sh -c` or `cmd.exe /C`, with lich's own environment rather than a login shell's, for at most 60 seconds.
  Exit 0 wakes the agent with the output, exit 1 skips quietly, anything else is a failure. A slow check delays
  every other routine's tick by as much.
- **Active hours cannot wrap past midnight** (`internal/bots`, `validate`): 22:00 to 06:00 is refused and is two
  routines. Times are the backend machine's local time, so a bot on a server in another time zone runs on the
  server's clock.
- **The person's channel message wakes the members it names at once and the others one at a time, a member's
  wakes only those it names, and both work through the relay's delivery** (`internal/bots`, `wakeTargets`,
  `wakeMember`, `channel_rounds.go`). Each person's message costs a turn per member: a member with nothing to
  add still spends
  a short turn deciding so, and since the members the message does not name take turns in the channel's order, the
  last one answers after the sum of the turns before it. The named ones start together, without seeing each other's
  answer, two at a time; a third takes the next free slot, ahead of the round, and one already in a turn there gets
  the message after it. A round waits on the named members and then on the one in its turn, so one whose start or
  end is never seen holds every member after it until the deadline below; a new message of the person joins the
  round from the top, with the members it had yet to reach, and passes over a member that has read everything. A
  request on its way to a member's seat stays unread when the member's own chat reads the channel, so that chat and
  the seat may both act on it. A member's post, final message or handoff wakes only the members it names with
  `@` or hands a task to, so a bot that answers without
  naming anyone leaves the rest unaware until their next wake or notice; a bot that wants another to act has to
  name it. A mention is `@` plus a member's card label, the longest label that ends where a word does, so
  `@Bots Engineer` never also addresses a member labelled Bots. Agents' messages for one
  request of the person stop waking anyone after eight, with one line in the thread. At most two members of a
  channel work at once; the others wait, each holding one wake that its turn reads the whole unread thread from.
  A woken member that posts nothing has its final message posted for it unless it ends with `[[quiet]]`, which
  needs the final message lich reads for a relayed task: Cursor CLI in a terminal and Crush below 0.99.0 post
  only by calling `channel_post`, and stay silent otherwise. A member's turn ends when its seat reports the end
  after a start, its process exits, or a deadline passes (`endStaleWakes`): 10 minutes with no start seen, 3 hours
  with no end. The time it waits on the person is left out of the 3 hours, so a question nobody answers keeps the
  slot until somebody does or the seat's process ends. A seat that reports no status (Crush below 0.99.0), or whose
  start the hooks lost, holds the member's slot until that deadline, so messages meanwhile reach it at most once every
  10 minutes, and a turn longer than that can be handed the next wake while it still runs. Members are sessions of the
  channel's project.
- **A member leaving a channel is told to the others only when something else wakes them** (`internal/bots`,
  `membersChanged`, `nothingSaid`). The line is unread for every member and starts no turn: a wake left with nothing
  but such lines is dropped, so a bot at work can still name one that left until its next post answers with the
  line. A bot waiting on the one that left is still woken, by its wait's chase (below) and not by the line. Only a save of the channel and the removal of the bot's role take a member out: one whose session is closed
  or deleted stays listed, with no line, until somebody removes it.
- **A bot that waits on someone in a channel is chased only if it says so, twice**
  (`internal/bots/channel_waits.go`). A post's `waiting_on` (a member's label, or `person`) is the
  only way lich learns a bot waits: one that writes "waiting on Marcelo" in its text alone is never chased, and
  the conduct every seat is handed is all that asks it to declare. A member named there is woken as if named with
  @, and the next message of the one waited on, the person's or that member's, wakes the waiter as addressed even
  when it names nobody. Nothing from them for 15 minutes (`followUpAfter`) wakes the waiter to chase it, twice
  (`followUpLimit`), counted per wait so re-declaring it does not start over; a post of the waiter's with no
  `waiting_on` ends it, and so does its member leaving the channel. When the one waited on leaves, the
  wait gets one chase more at most, on its usual 15 minutes, which names who left and says an `@` no longer reaches
  it: until then a waiter nothing else wakes does not know. A wait on the person raises a desktop notification only while
  the window is not attached: in the window it is the channel's unread count, the chase's post and the member's
  `waitingOnPerson`. A wait on the person is kept after its chases until the person answers, the member posts
  without it or leaves. The waits are kept in the database (`channel_waits`), with their chase count and time: a
  restart starts no chase over, and one that came due while lich was closed waits `followUpAfter` again. A final message lich posts for a member ends no wait. A wait keeps the request its post answered, and its chase wakes the member on that
  request: what it posts counts toward the same cap of eight agents' posts, and a wait whose request already
  passed the cap is never chased (one on a member is dropped), so two bots waiting on each other stop at the cap's line in the thread. It reaches every provider alike: `waiting_on` rides `channel_post`, and the chase
  is a channel wake.
- **The bell says what waits only as far as somebody said it** (`native/cmd/lich-native/bell_rows.go`). A
  session's line is its status report's `reason`: lich's own in a chat (the permission's title, the question's
  first line, the plan's), Claude Code's sentence in a terminal, the tool's name from Codex, opencode and Crush
  0.99.0 there. Antigravity, oh-my-pi, Kiro CLI and Cursor CLI in a terminal report no wait, so they never reach
  the bell, and a report with nothing to say leaves the project alone. A reason is one line cut at 120 runes, so
  the tooltip has no more than that; a chat's ends in "…" when cut or when lines are left out, a hook's does
  not. A post's row is its first line as it reads rendered and its
  tooltip the post up to 280 with `**` and backticks taken out and the rest of its markdown left as written, on
  every provider, `waiting_on` being lich's own tool; a post with no text shows the project alone, and a server older than this names no post, so
  its row opens the channel at the newest message. The × lives in the window: a restart brings a post's row back.
  What waits in the channel open in the window is left out even while a dialog or Settings covers it.
- **A channel's row and a reply's quote read the first 1000 characters of a message** (`internal/store/channels.go`
  `previewRunes`, `native/cmd/lich-native/bots_store.go` `plainPreview`), on every provider. A link whose address
  runs past that shows as written, a message that is only a table shows its first cell, and a heading is left out
  where there is text to read. A window older than its server draws the row's first line alone, marks and all; a
  newer one gets the older cut, so a long quote can end with no ellipsis.
- **A member at work in a channel shows its seat's step and the sessions the seat opened, and nothing else of its
  turn** (`native/cmd/lich-native/channel_live.go`). The step is the tool its seat's status reports, from the
  provider's `PreToolUse` hook in a terminal and from the chat's own report in a chat, so a seat whose provider
  reports no status (Crush below 0.99.0) draws no block at all. The sessions are the seat's children by
  `OriginSessionID`, which a native subagent becomes only through the subagent-cards hook
  (`docs/hooks/subagent-cards.md`): Cursor CLI drawn as a chat runs no hooks, so its subagents stay inside it and
  the block lists none, and a subagent type kept native is not listed on any provider. Who it asked is read off
  its `channel_handoff` lines since the seat went busy. A terminal
  command reads "Running a command" with the command in a tooltip, which has only what the report carried: a
  terminal's hook sends its first line, cut at 120 runes with no "…", a chat the whole command.
- **"worked 3m" finds its message by clocks, and a bot's own chat says it only for a turn that folded something**
  (`native/cmd/lich-native/channel_worked.go`, `bot_chat.go`). A channel's messages carry no turn, so the line
  joins the author's last message inside the turn's time, else one posted within 2s after the line; a final message
  posted later than that, or left outside the loaded list, leaves the line on its own. In a bot's chat a turn of
  text alone has no time beside its name, and one that ran no work has nothing to open, on every provider. A 48dp
  face is 1.5 times its 32px frame, uneven on a 1x screen.
- **The files under a channel message are what the seat's chat saw its own edits do** (`internal/bots/channel_changes.go`,
  `internal/chat` `TurnEdits`). Only a seat drawn as a chat has them, and one in its terminal shows none. A file a
  shell command changed (`ChatToolCall.Files`) is left out, unlike in the chat's own card, since another
  session in the same checkout may have written it; so is the bot's own home, and whatever the sessions the seat opened
  changed. They are kept when the turn ends, on its `worked` line, which stands alone and draws them itself when the
  turn left no message: a turn that ended quiet writes no line, so its files are not shown; a turn that ran before the
  upgrade shows none (one stopped since #1507 does), a lich that quit mid-turn may show none, and one the person
  starts in the seat's chat is no channel turn. A file keeps 64 KiB of diff and a turn 512 KiB, past which the open row says only the start was kept;
  paths and counts are always whole. A file is its path as written, so an edit through a symlink lists it twice.
- **The channel's rail and Work panel show only what a session reports** (`native/cmd/lich-native/channel_work.go`).
  Work lists the open sessions whose `OriginSessionID` is a member's seat in this channel: one closed leaves it,
  there is no history, and a session a member opened from its own chat is not there. An open pull request's
  glyph is its checks', from the branch read behind the sidebar's badge (`internal/project/branchpr.go`). CI that
  ends with nothing else happening reaches it at the next tick, up to 60 s plus the `gh` reads ahead of it in the
  cycle (about 0.5 s each, one after another), sooner when the window regains focus. On GitLab the row keeps the
  merge request's state: `glab mr list` carries no pipeline, and no second call is made for it. A GitHub token
  that cannot read check runs gets the badge without them, at the cost of a second `gh` call on every read.
  The face's pose and dot, the card's step and Work's groups read the status: a seat or a session whose provider
  reports none (Crush below 0.99.0) holds a still face with no dot, its card says nothing about what it does, and
  its sessions stand under Done with no mark. The amber dot and Waiting on you also need a waiting report: in a
  terminal, Antigravity, oh-my-pi, Kiro CLI and Cursor CLI raise no permission event, so one blocked on a
  confirmation reads as working there. In a chat lich reports the wait itself (`internal/chat/session.go`). A
  provider whose subagents stay inside it (Cursor CLI drawn as a chat) lists none of them.
- **Only a seat drawn as a chat is answered or stopped from its channel** (`native/cmd/lich-native/channel_ask.go`,
  `memberCard`). Its permission, question or plan shows over the composer, and Stop on the member's card cancels
  its turn (`chat.Cancel`). A seat in its terminal keeps the row that opens it, where its provider reports the
  wait (Claude Code, Codex, opencode and Crush from 0.99.0), and has no Stop; Antigravity, oh-my-pi, Kiro CLI and
  Cursor CLI report none there, so their channel shows nothing.
- **A stopped turn posts none of its words in its channel**, only how long it worked, an answer it had all but
  finished included (`observeWake`, `internal/bots/channels.go`). A chat ends such a turn as `done`, which the
  relay reads, so `observeWake` asks `TurnWasStopped` apart. Nothing else does: a routine run stopped in its chat
  is filed as reported with the half sentence, and a task's sender is still handed it.
- **A member's turn enters a channel's thread only from its first step that is not reading**
  (`native/cmd/lich-native/channel_live.go`, `reads`). Reading is a tool the chat counts as a read or a search
  (`kindOf`), a step that only plans (Claude Code's `ToolSearch` and `TodoWrite`, ACP's `think`), and lich's
  read-only tools (`channel_read`, the `list_*` tools, `read_service_output`, `read_check_log`); anything else
  latches the turn into the thread until it ends, a read after it included. A turn restored after the window
  reconnects counts as acted, since the steps it ran before are unknown, and a seat whose process exits starts
  its next turn unacted. An ACP chat (Antigravity, opencode, oh-my-pi, Cursor CLI, Kiro CLI) names an MCP call by
  its kind, `other`, or Antigravity's `call_mcp_tool`, and lich's read-only tool is recognised only when the
  call's title names it in one of `lichPrefixes`' spellings or as `lich/<tool>`; how each server titles an MCP
  call is not measured, so such a chat seat may enter the thread on its first `channel_read`. Crush's chat titles one
  `mcp__lich__<tool>` (1.2.1), so its seat stays out. Codex reads and searches through `Bash`, so a Codex member
  enters on its first read. In its terminal, Crush names its file read `view` and its listing `ls`, which the chat's
  tool table does not hold, so a Crush member there enters on its first file read; its `grep` and `glob` stay off the
  thread. A read-only turn shows on the
  member's face on the rail alone, and one ending in `[[quiet]]` leaves no trace in the thread.
- **A bot's git switches hold at the tool call, not in git** (`internal/bots/access.go`, `gitcmd.go`,
  docs/hooks/bot-access.md). lich-plugin's pre-tool hook asks `/bot-access` before every shell command and MCP
  tool, and lich reads the command line: `git push`, `gh`/`glab` merges, releases and `--push`, their API merge
  paths and GraphQL mutations, the forges' MCP merge tools, past reserved words, wrappers and `sh -c`. What it
  does not read passes: a push inside a script, a shell function, a git, gh or glab alias of the person's,
  `eval`, `env -S`, a `$(` inside double quotes, a `curl` to the forge's API, an MCP tool that writes a branch
  (GitHub's `push_files`). The reader is POSIX shell's, so Claude Code's PowerShell tool on Windows passes a
  Windows path with backslashes, a backtick escape, `pwsh -Command`, `powershell -Command` and `Start-Process`.
  The switches hold in the bot's chat, seats, routine sessions and every session an
  agent of theirs opened, recorded at its spawn (`sessions.git_bot`); not in a session the person opened from
  the bot's card (a fork), one an agent opened before this lich, nor one that existed before and is only sent a
  task. A held bot that drops its own role through `set_bot_role` keeps its switches on that session
  (`sessions.git_kept`) until the person changes them or removes the role, and a session it opened that takes a role
  starts with all three off. An agent outside the sandbox holds lich's own
  token, so it could call `bots.SetGit` or the window's merge itself; only a confined one is kept from it
  (`internal/scope`). Cursor CLI's chat runs no hook, and its terminal runs Claude Code's, so a Cursor bot is
  held only in a terminal on a machine where Claude Code has the plugin; a session on a plugin older than 0.25.0
  is not held at all. The window lists both under the bot (`api.Bot.GitUnheld`); a session that has not
  reported yet is not listed. With lich not answering, the hook denies only `git`, `gh` and `glab` commands and
  the merge tools, and only in a session whose last answer said it was locked.
- **A bot's memory diff starts at the first look and covers its notes and skills only**
  (`internal/bots/memory.go`). The copy the person last opened is kept per bot home under `bots-seen/`, beside
  the homes and outside the bot's sandbox; the first diff of a bot takes what its home holds then, so what it
  wrote before that is never shown as changed. Only `MEMORY.md`, `CHANNEL-*.md` and `skills/*/SKILL.md` are
  compared, CRLF read as LF, and `bot.memory` is checked when a turn of the bot's sessions ends, so a hand edit
  between turns shows at the next turn's end or the next time the window asks.
- **A bot's memory is capped by asking, never by cutting** (`internal/bots`, `noteCeiling`, `overCeiling`). A
  bot's `MEMORY.md` and its `CHANNEL-<name>.md` are read on every wake, so once one passes 6,000 bytes (the
  thread a seat's wake carries, `wakeBudget`) every channel wake and routine notice names it and how far over,
  and asks the bot to prune it that turn. lich never truncates or edits the files: a bot that ignores the ask
  keeps growing them and is asked again on each wake. The text is the relay's, so it reaches every provider
  alike, the bot's own chat included when a routine with no model of its own runs there (`routineChat`). A turn
  the person starts by typing in the bot's chat carries no ask, so a bot with no routine and no channel is never
  asked, and neither is one with no home (`homeOf` empty).
- **A renamed channel's notes move under a seat that may still be writing them** (`internal/bots/seats.go`,
  `channelRenamed`). Seats learn the new path on their next wake, so one in the middle of a turn can write the old
  path again, and a wake composed before the rename and delivered after it leaves that conversation on the old path
  until it starts over. Notes are never merged: when the new name already has a file, the old one stays in the
  bot's home and nothing reads it. A member that left before the rename keeps its file under the old name.
- **A member talks in each channel from a session of its own, its seat** (`internal/bots/seats.go`,
  `internal/spawn/seat.go`). The first wake in a channel opens it as the member's handoff successor (the member's
  checkout, provider, model, effort and profile, so a member whose session is not open is not woken) sharing the
  member's files key, so the sandbox binds it the member's home,
  and names it `<member> #<channel>`; the member's own session never gets a channel
  wake again. A seat carries what it was woken with and the newest of its unread thread under 6,000 characters,
  not the whole thread, and nothing of the member's other conversations but the files every one of them reads and
  writes: `INSTRUCTIONS.md`, `MEMORY.md` and `CHANNEL-<name>.md`. lich does not inject them, so a member that
  skips reading them knows nothing it learned elsewhere, and two seats writing `MEMORY.md` at once can lose a
  line. A seat's process stops 30 minutes after its last turn (`stopIdleSeats`), unless it awaits an errand it
  sent, still out or with its outcome not yet named by a notice (`relay.Awaits`): the relay types that outcome at
  the seat's prompt, and a stopped seat would hear it only when the channel next woke it. An errand stays out
  until its worker answers or it expires (an hour after anyone last waited on it, `ticketTTL`), so a seat keeps
  an idle process up as long as its worker works; an outcome already named holds nothing, collected or not.
  Once stopped, lich forgets its
  conversation (`terminal.ForgetConversation`), so the next wake starts a new one, on every provider: resuming
  had each wake re-read the whole history, often to end quiet. Whatever the member did not write to its files
  is gone, and the seat's card no longer resumes the old conversation either. Only the first wake of a seat's
  conversation carries its brief (the files, the channel's members, the conduct, the skills;
  `Service.briefed`), and a notice the relay hands an unbriefed seat carries it instead. That mark is in memory and is dropped when the seat's
  conversation is forgotten, when its process exits on its own or when a wake has to restart it, so a crash, a
  closed card or a restarted backend repeats the brief once. A conversation the person resets inside the seat
  (`/clear`) keeps the mark and gets no brief until the seat next idles out, and one the provider compacts keeps
  it only as well as its summary does. A seat whose conversation cannot be forgotten is left running. A seat
  whose conversation holds `seatContextLimit` (120k) tokens or more is stopped and started over the same way when
  its next wake goes out and its hooks report no turn running (`relay.Working`, not `Deliverable`, which a
  terminal fallen silent mid-turn passes) (`Service.full`). That first wake carries the newest `seatHistory` (20)
  messages before the ones it delivers as `<earlier>` lines, read or left out as older, each whole and only in
  what the delivered ones leave of the wake's 6,000 characters, so none when they fill it.
  The size is read with `terminal.ContextTokens`, the footer's reader, so only Claude Code, Codex, Antigravity and Kiro CLI
  start over by size: opencode, oh-my-pi, Crush and Cursor CLI record no context window lich reads,
  and their seats start over only after the 30 idle minutes. A seat working on something the relay handed it,
  or owing an errand (a task whose asker waits on its reply, lapsed ones included: `relay.Owes`), or awaiting
  one it sent (`relay.Awaits`), keeps its
  conversation until a later wake finds it free, since stopping it would end the errand with it; a seat that
  never stops owing grows as it did before. A handoff or an @ to the member is a channel message and reaches
  the new conversation's first wake as one to answer. A routine's own
  session stops after the same 30 minutes and still resumes. The person's message is triaged before its round,
  while the members it names already work (`bots/triage.go`): one print-mode call of the addressed member's
  provider (`commitmsg.Ask`, the commit-message path) decides which untagged members answer, in an empty
  temporary folder and with `--setting-sources project`,
  so neither the project's instructions and memory nor the account's hooks, plugins and global CLAUDE.md load:
  measured on 2.1.337, a plain `-p` ran the account's SessionStart, UserPromptSubmit and Stop hooks (a session
  another tool records that never was) and read 30k tokens in a checkout, 10k in an empty folder, 6.4k with no
  user settings. lich's own plugin is never loaded there (it rides `--plugin-dir` on spawns alone), and
  `PrintCommand` drops the variables its hooks read, so the call reports nothing to lich. Channel text can carry what a web page said, so the call must have no
  tool to act with: only Claude Code's print mode is measured to (`--tools ""` and `--strict-mcp-config`, 2.1.337,
  on Haiku). Codex's keeps its shell under `-s read-only` and the person's MCP servers, opencode's title agent
  allows every permission (`opencode debug agent title`, 1.19.4), oh-my-pi's `--no-tools` leaves its extensions
  loaded, and Antigravity, Crush, Cursor CLI and Kiro CLI have no print mode lich runs. A channel whose addressed
  member runs on any of those seven wakes every member, as does a call that fails, runs past `triageTimeout` (30s)
  or answers neither a plain list of members, with `@` or without, nor `none`: a sentence naming one wakes everyone,
  since the name may be of one the model rules out, and so does a `none` the model translated. The triage adds its
  call (about 1 s on Haiku) before the round's first wake. A member it leaves out
  was wrongly left out only until its next wake, which carries the message unread. A wake a new message starts waits `wakeDebounce`
  (5s) before it reads the thread and takes in the member's wake held meanwhile (`Service.debounce`), so every
  answer in a channel starts 5 seconds later, and a message landing just after the window still wakes the member
  again after its turn. An @ a waiting wake carries counts as held (`heldAddressed`), so the member's own post or
  a notice lich hands its seat during the wait leaves the @ unread for the wake. Shutting lich down ends the wait
  and drops the wake. Each seat is a full session and spends from the
  plan like one, and with the lich backend restarted the idle clock starts again, so a seat left running stays up
  until its next turn ends. The window hides seats from the sidebar by `ChannelMember.Seat`; the relay, `lich
  sessions` and `list_sessions` still list them.
- **Renaming a member renames its seats and routine sessions, a name given to one by hand included**
  (`internal/bots/runtime.go`, `Renamed`). A rename through the store (the window, `rename_session`) names each
  seat `<member> #<channel>` and each routine session `<member> · <routine>` again, so a seat the person renamed
  loses that name. The title a provider gives a session it was not named by hand (`SetSessionTitle`) is not a
  rename: its seats keep the old name until the member is renamed.
- **A bot changes model or effort only through its chat** (`internal/bots/runtime.go`, `retune`;
  `internal/spawn/control.go`, `Retune`). Both change in the bot's own conversation, the model first since it decides
  the efforts; an effort the bot already had that the new model does not offer is let go without a word, one asked
  for is refused with the model already changed, and the error says so. A bot in its terminal is refused, running or
  stopped, on every provider: lich has no channel into a TUI and a terminal's resume is passed neither (the
  birth-value bullet), so a recorded change would name what it does not run. Claude Code, Codex, Antigravity, opencode
  and oh-my-pi change in flight, Codex from the next message; Cursor CLI goes the same way, not verified past its login;
  Kiro CLI changes its model by restarting the chat, so not mid-turn, and offers no effort over ACP; Crush takes
  neither, as it is born on none (below). A parked chat is started to be changed. A channel seat has the change
  recorded for its next
  start and its running chat changed too, tried again as each of its turns ends while its agent refuses it, which a
  lich restart forgets: the seat then reads the record when its chat opens. A seat the person switched to its terminal
  runs on the change from its next conversation. A routine's session keeps what it was born on, the half its routine
  leaves to the bot included.
- **A bot changes agent or login by moving to a new session** (`internal/bots/runtime.go`, `SetRuntime`).
  An agent is a session's from its birth, so the bot's name, role, routines, history, channels and home move to a
  session born on the new ones, and the chat it leaves stays open as a plain one renamed `<bot> (<agent>)`. Nothing
  of that conversation is carried: its Hand off only asks that agent to write the bot a note with
  `send_to_session`. The bot's channel seats and routine sessions close, and a new agent drops every routine's own
  model and effort, which named the old one's. A routine with a model or effort of its own runs in a session of its
  own (`routineChat`), opened as a seat is, named `<bot> · <routine>`, with the bot's home but none of its
  conversation, reused run after run and stopped 30 minutes after its last turn; the window hides it by
  `Routine.Seat`. Crush is born on no model or effort, opencode and Cursor CLI on no effort (Cursor names it in
  the model's id), so the window offers neither there and the backend refuses them
  (`providers.TakesModel`, `TakesEffort`). The models listed are what the agent's last chat offered (Settings ›
  Providers), so an agent never opened as a chat lists none and runs on its default.
- **A bot's profile is its chat's, and what it opens follows it** (`internal/bots/runtime.go`, `ObserveEvent`;
  `internal/spawn/seat.go`, `SeatOptions.Profile`). A channel seat and a routine's own session are born in the
  profile of the bot's chat (`inheritCaller`), and when the chat changes profile (`session-profile`) each moves
  there through Continue in, keeping its conversation (`followSeat`). A seat mid-turn moves when that turn ends,
  and one with no conversation yet closes and is born in the new profile on its next wake. An opencode seat,
  whose conversation cannot move, stays in the profile it was in until it closes on its own: born again it would
  lose what it was doing. The agent picker lists an agent once per logged-in profile and a bot moved onto one is
  born in it. The usage-limit notice offering to move a bot is the profile offer of Claude Code and Codex, the
  only providers lich reads a limit for; Crush has no profiles, and an opencode chat cannot move to another profile, so there and on Antigravity it
  is only the picker that starts the bot in a login.
- **A bot's sessions are kept out of folders by the backend; their tool list only follows when it is next read**
  (`store.BotSession`, `spawn.openSession`, `spawn.File`, `internal/cli/mcp.go`, `botSessionTools`). The list is
  read when a conversation starts, so a session made a bot mid-conversation keeps the folder tools and
  `open_session`'s `folder` until its next one: the folder is ignored and said so. `rename_folder` and
  `color_folder` called anyway still act on folders other sessions are in. A session filed before this stays
  where it is, and one opened in the window (a fork from a bot's card) wears whatever the window gives it. Same on
  all eight providers, which reach both through `lich mcp` or the `lich` command.
- **A bot's skills are notes lich points at, not the agent's own skills** (`internal/bots/home.go`). They live in
  the bot's home, `<data dir>/lich/bots/<project id>/<name>/skills/<skill>/SKILL.md`, outside every provider's
  skill folders, so no provider lists or loads them: Claude Code's `/skills` does not show them and its model does
  not pick one by itself. lich names the first 12 (name and description) in every notice, the becoming, each
  routine and each channel wake, and the agent reads the file because the notice says to, the same on all eight
  providers; one past the cap is only counted. A bot's home is named once, from its label, and stays where it was
  through a rename, and removing the role leaves it on disk.
- **A bot's environment variables are kept from other sessions, not from the bot nor from your account**
  (`internal/botenv`, `internal/bots/env.go`, `internal/terminal/botenv.go`). The values are plain text in
  `bot-env.json`, mode 0600, in lich's config directory (`bot-env-dev.json` under `LICH_DEV`, beside its database: a
  lich sweeping the other's file would erase it). On Windows the mode means nothing and the profile's own
  permissions are what keep it. What holds a value, and what does not:
  - The agent can print it, write it to a file or send it anywhere, sandbox or not: the network is never cut. The
    notice telling it not to is only an instruction.
  - Once the agent prints one (`env`, `echo $X`), lich cannot take it back, and it stays wherever the conversation
    does: the provider's transcript and servers, the card's screen and scrollback, a file the agent wrote (its
    notes included, with the copy `bots-seen/` keeps), and `lich.db`, whose search index takes a session's
    transcript as it closes and which holds a routine run's final message and what a bot posts in a channel.
    Nothing lich writes or hands an agent carries a value (`TestABotsValueIsNowhereElse`, not run on Windows).
  - Only the person edits them: no MCP tool nor `lich` command does. What lich can tell apart is a confined session,
    whose token is refused `bots.Env`, `bots.SetEnv` and `bots.DeleteEnv` (`internal/scope`, deny by default). An
    agent outside the sandbox holds the window's own `LICH_TOKEN`: it can call the three, though no answer carries a
    value, and as your account it can read the file, or `/proc/<pid>/environ` of a bot's process. Only the sandbox
    keeps one bot's values from another agent.
  - The variables are added to the agent's process alone, last, in `prepareSpawnLocked`: a title, Codex's hook check
    and a print call run without them, and so does whatever a chat runs its CLI for, so an MCP server of `.mcp.json`
    that expands one can be listed there as failing. What the agent itself starts inherits them.
  - Codex writes its environment, values included, to `shell_snapshots/` in its home while a session runs and
    deletes it at the end (measured on 0.179.0, mode 0644); a Codex killed leaves it. lich does not turn that off.
  - The agent's shell has to hand them on, names holding TOKEN or KEY included, which some agents filter: measured
    to arrive on Claude Code 2.1.358, Codex 0.179.0, opencode 1.19.4, Crush 0.100.0 and oh-my-pi 19.1.1.
    Antigravity, Cursor CLI and Kiro CLI were not measured: there the variable is in the agent's process, and
    whether its shell tool shows it is the agent's.
  - They are erased by a sweep of what no bot's row names (`Store.Sweep`), at a role's removal and on the routine
    clock. A `lich.db` put back from before a bot had its variables therefore loses them. An agent that removes
    its own role with `set_bot_role` erases them too. Erasing is unlinking: a snapshot of the disk keeps them.
  - A session that runs keeps its values until it ends, after a delete, after the role goes, and in the chat a bot
    left for another agent. A name saved since is told to it before it has the value; the notice says so.
- **An event routine looks at the forge on a clock and reads only the newest 30** (`internal/bots/events.go`,
  `internal/project/events.go`). Each look is a `gh` or `glab` call against the account's API limit (GitHub:
  5,000 requests an hour), so the floor is one minute and two minutes is the suggestion; more than 30 new items
  between two looks lose the oldest. What a look saw is a set of keys, so an item that leaves the list and comes
  back wakes the bot again. `review_requested` alone keeps its keys past the look, up to the newest 1,000
  (`seenKept`), so a review asked again is news only on a new head commit. A GitHub run is keyed by its id and attempt; a GitLab pipeline has no attempt, a retry runs in the
  same pipeline, so it is keyed by its id and status and a retry that ends the same way does not wake. A GitLab
  pipeline is named only when its config says so, so a workflow-name filter matches nothing there without one.
  A run that did not succeed costs one more call, for its jobs, made only when it is about to wake a bot
  (`Detailed`); a run whose jobs cannot be read wakes it without them, and a GitLab pipeline's jobs past its
  first 100 are not read.
  A notice carries whole items up to 4,000 characters (`newsLimit`), one item at least, and only those count as
  seen. The rest wakes the bot on the next look, newest first again and against the daily limit, so an item that
  leaves the newest 30 before its turn is lost. News is text anybody on the forge may have written: `newsField`
  keeps a field from leaving its line or its element, and the notice says it is not an instruction, but what the
  agent makes of the words is the model's.
  **Who has write access is read whole, once in 10 minutes a checkout** (`factFor`, `internal/bots/writers.go`):
  GitHub's collaborators with push, GitLab's active members from Developer up. An author's association is not used, as
  a member or collaborator may only read. So access given or taken counts within 10 minutes, the default branch too;
  on GitHub the account must be able to push itself (403 otherwise). Saving a routine that starts to ask reads the list
  and is refused when it cannot (`forgeTakes`), offline too; one that already asked is not read again, so an account
  that loses push later fails every look until it can, or until the box is off, which counts to the bot's pause as any
  failed look does. App and bot accounts are
  never on the list, so with the box on a run started by a merge queue or Dependabot does not wake. A run on a fork
  answers to the fork's owner, not to its actor, who may be the maintainer that labelled it; a run an issue or comment
  started answers to whoever caused that, though its title may be another's. A GitLab pipeline names nobody, so
  `writers` is refused there on `run_finished`. Turning the box off makes what strangers have open news at once.
  The keys are one routine's own: two routines, or a routine and a channel handoff of the same pull request,
  each wake the bot, and nothing dedupes across them.
  GitLab answers new, merged and review-requested merge requests, new issues and finished pipelines only: a
  failed pipeline, a comment and a review verdict each need a call per merge request, so `checks_failed`,
  `pr_comment` and `my_pr_reviewed` are refused there when the routine is saved.
  `pr_comment` leaves out comments the account itself wrote (gh's `viewerDidAuthor`), so a bot answering on a
  pull request does not wake on its own answer; reviews other than on the account's own pull requests are not
  read.
- **A bot's instructions and memory are files in its home folder** (`INSTRUCTIONS.md`,
  `MEMORY.md`), named in every routine's notice. lich writes them once, when the session becomes a bot, and never
  reads them: keeping them current is the agent's job, and a provider that compacts its conversation keeps only
  what was written there.

## Git, worktrees and review

- **A project's gh account governs gh, not git**: `vcs.account` (`internal/project/ghaccount.go`) puts one
  account's token in `GH_TOKEN` (`GH_ENTERPRISE_TOKEN` on an enterprise host) for every gh call lich makes for
  that project, and in the environment of every session it spawns there (`internal/terminal/sandbox.go`
  `withAccountToken`; a confined one only through the sandbox's own grant). A project's Services
  (`internal/terminal/service.go`) are spawned without it and run gh as gh's active account. Inside such a
  session `gh auth switch` changes nothing, and the token is the one read at the spawn: an account logged in
  again or revoked reaches the session only when it is spawned again. An https push through gh's credential helper follows the
  token; an ssh push still rides the remote's ssh key and signs with the global `user.email`, so a PR can be
  *read* by one account and its commits *land* under another. lich never writes `user.email`, and the Version Control settings still print both identities
  without comparing them — noreply forms, vanity domains and org aliases make a string comparison a
  false-positive farm. The Commits tab of the Pulls screen lists each commit's author and compares it with
  nothing either, so a branch built under the wrong identity says so nowhere in lich.
- **A channel's Delivered holds only the merges of pull requests lich saw open** (`internal/project/delivered.go`,
  `internal/store/deliveries.go`): the branch's and hand-linked ones of the sessions opened from a member's seat,
  direct children only. One opened and merged before any read of its checkout (the watch is a minute apart, and a
  window asks on a turn end or a moved branch), or while lich was closed, is never recorded, and nothing merged
  before this table existed is brought in. Once seen open it is not lost: the close of its session asks the forge
  by its URL from the project's folder, and while still open it is asked again each minute, across restarts, until
  it merges or closes; a forge that keeps refusing (an account that cannot see that repository) is asked for good.
  A merge made while lich was closed, its session already gone, is found by the first of those reads (covered by a
  test that restarts the service, not measured against GitHub). Sessions sharing a checkout share its branch's
  pull request, so one opened from a channel in the project's own folder counts whatever is open on the branch
  there, whoever opened it. The window is sent every delivery of every channel on each change.
- **A check's log opens in the window only once its job is over, and only for GitHub Actions and GitLab jobs**
  (`internal/project/joblog.go`): neither forge serves a running job's log whole, and another service's check is
  a link. Such a check opens its page in the browser. GitHub's log is one text with no step in it, so it is cut
  at the steps' own start times, which are whole seconds: a line printed in the second a step changed can stand
  under its neighbour. A GitLab trace names its sections only by the runner's own words for them, so it opens as
  one log with no steps.
- **Ready to merge on the Pulls list is what a list row says** (`needOf`, `native/cmd/lich-native/pulls_logic.go`):
  no draft, no failing or running check, no review asked for or refused, and nothing else the list reports holding
  the merge (`PRSummary.MergeState`). A GitHub row reports only a conflict: a branch behind its base or a rule it
  does not meet shows when the pull request is opened. A merge the forge is still working out, and a GitLab status
  lich does not know, keep the row's group with a dashed circle and no words, so one can stand there without its
  check.
- **A checkout is GitLab only when its remote says so, and glab is the judge of a self-hosted one**
  (`internal/project/forge.go` `forgeOf`): the remote is origin, else the first one git lists. github.com is
  GitHub, gitlab.com is GitLab, and any other host is GitLab only when `glab config get token --host <host>`
  answers a token, the one key glab does not answer with a default for a host it has never seen (glab 1.131).
  A GitHub Enterprise remote, a host glab is not signed in to and a checkout with no remote stay GitHub. The
  answer is kept a minute per host (`glabProbeTTL`), so a `glab auth login` made meanwhile is seen within one.
  A changed answer reaches the windows as `api.ForgeEvent`, and only when the backend next picks the forge for
  that checkout, on its next pull request read (the badge watch, the Pulls screen); a forge that changed while
  the backend was down is not announced.
  An ssh host alias (`git@work:group/repo`) names no host glab knows, and reads as GitHub.
- **On GitLab, the Pulls screen reads, merges and checks out, and the rest stays GitHub only**
  (`internal/project/gitlab.go`, `gitlabchecks.go`): the badge, the watch and its merge notice, the list, a
  merge request's detail, diff and pipeline jobs, `read_check_log`, Create (GitLab's page, through
  `glab mr create --fill --web`, which pushes first), Merge and Open a session on one go through glab. Reviews
  and their threads, comments, editing the title or the description, fixing a thread, avatars, the base
  branch's rules, the merge base an image's old side is read at, and `#N` from an issue are gh calls, and on a
  GitLab checkout gh answers "This checkout's git remotes do not point at GitHub." The conflicting files are
  read from GitHub's own `refs/pull/<n>/head`, which a GitLab remote does not have, so that fetch fails. The Conversation tab
  of a merge request holds the description and the facts alone. Within
  what works, GitLab answers less than GitHub:
  - glab runs as its own signed-in account. The project's Version Control account, the token a session is
    spawned with (`GHTokenEnv`) and the account picker are gh's, so a session's own glab answers as whoever
    glab is signed in as.
  - A list row carries no checks: GitLab lists a merge request without its pipeline (measured), and a read per
    row is not a list. A pipeline shows only where `detailed_merge_status` says `ci_must_pass` or
    `ci_still_running`; that field names one blocker, so another named ahead of them hides it, and a failing
    pipeline the project does not require is not shown. Its review decision is only "review required" or "changes
    requested", from `not_approved` and `requested_changes`. The list does not ask GitLab to recompute
    mergeability, so a row can stay uncomputed.
  - A detail's reviewers are the requested ones and whoever approved, never "changes requested" (GitLab has no
    such verdict); a commit names no account (GitLab does not say whose an email is), and "approved" needs an
    approver: GitLab's `approved` alone may hold for a merge request no rule asks anything of.
  - A job allowed to fail passes, whatever became of it, and a manual job that is not allowed to fail is pending
    until someone starts it, so the check log waits on it like a running one. A failed job's log is the tail of
    its `step_script` section, or of the whole trace when it never got that far; a canceled one has no log.
    The first 100 jobs of a pipeline and the first 100 commits of a merge request are read.
  - A watch for a review never fires: a GitLab review has no id the watch could tell a new one by.
  - A run of commits picked over Files (`internal/project/commitrange.go`) is diffed by git alone: GitLab's
    compare answers JSON hunks, not a diff, and is not read. A merge request whose commits the clone never
    fetched answers "these commits are not in this clone"; on GitHub the compare API answers for them.
  - An administrator merge is refused: GitLab has no bypass of a branch's rules from the merge call. Merge,
    squash and rebase map onto glab's own; glab's rebase rebases the branch on GitLab and then merges it.
  - GitLab finds a branch's merge request by the branch's name alone, so a fork's merge request counts only
    when the branch tracks that branch of a project other than the target (`tracksFork`), as
    `glab mr checkout` leaves it: a stranger's merge request from a branch named like yours never badges
    yours. A branch checked out by hand from a fork, with no upstream set, gets no badge, and two forks that
    both hold the branch name the tracked one has are not told apart. A branch with several is read as its
    open one, else the newest.
- **A worktree off a local branch waits on a fetch first** (`internal/spawn/spawn.go` `newerOf`,
  `internal/project/freshness.go`): `lich open --worktree`, a subagent's worktree and `open_session` fetch the
  base's upstream to start from the newer of the two, so against a remote that does not answer the session
  appears only once the fetch gives up (`baseFetchBudget`, 60s). A failed fetch starts from the local branch,
  which may be behind without anything saying so. The create reuses that fetch for `baseRefReuse` (15s,
  `internal/project/worktree.go`) instead of fetching again, so a commit pushed in between is not in the
  worktree.
- **The Worktrees list removes a checkout and never its branch** (a project's Settings › Version Control;
  `internal/project/worktreefacts.go`, `native/cmd/lich-native/settings_worktrees.go`): cleaning up leaves a branch
  per worktree behind, deleted one by one in the Changes screen. What else it does not say or do:
  - Nothing is forced, so a worktree with uncommitted files, one lich did not create, one git could not read, one with
    another worktree inside it and one with a session or a project open in it cannot be picked; nor can one on no branch whose commits are in
    no merged pull request, since nothing else would reach them. A locked worktree, or one with submodules, can be
    picked, and git refuses it. The backend reads all of it again on the yes (`CleanUpWorktree`) except where a shell
    moved to, which only the window knows.
  - Another worktree inside one (an agent's own `.claude/worktrees`, usually ignored) stops its removal everywhere,
    forced or not (`project.RemoveWorktree`): git deletes the inner one's files without a word. Only worktrees
    registered in the same repository are seen; a clone of something else in an ignored folder goes as any ignored
    file does.
  - `lich close` and `close_session` refuse to remove a worktree another open project sits in, or has a session in
    (`usedElsewhere`, `internal/spawn/close.go`), whoever asks and forced or not. The refusal does not name the
    project. The window's own removals after a close and from Pulls look at the sessions of their project alone.
  - Close and remove worktree (`native/cmd/lich-native/close_merged.go`), offered once a session's pull request
    merged, is refused by both, by a session of the same project below the folder and by a shell that moved into it.
    It reads everything again on the yes and asks again about a file, session, turn or branch the question did not
    name; `RemoveWorktreeOptions.Listed` holds the forced removal to the files it named, since an agent may write one
    while it is being closed. A listed file that changed again is not noticed, nor an ignored one, which goes unsaid.
    Conversations closed earlier in that folder leave the history with it, counted by the history's own rule: one a
    session outside it holds open, or parked later, stays and is not counted. Work left in the background (a dev
    server) stops and is not called working.
    The line goes when the person writes on, in this window's memory alone: it is back after a restart.
    A server's worktree takes the same path, and needs a lich there that has `project.UncommittedFiles`: an older one
    answers with an error and nothing is removed.
  - Uncommitted files are counted with `--untracked-files=normal` whatever the user's `status.showUntrackedFiles` says,
    before any unforced removal: git's own refusal follows that setting and deletes the files it hides.
  - Commits "outside main" are counted against `origin/HEAD` as it is on disk, with no fetch: a branch merged on the
    forge reads as outside until something fetches. A repository with no `origin/HEAD` has nothing to compare with,
    so none of its worktrees can be picked (`git remote set-head origin --auto` gives it one).
  - A merged pull request is looked up by the worktree's commit, never by its branch's name, which later work uses
    again. It is asked only of commits outside the base, since every commit of the base belongs to the pull request
    that brought it in. Merged means into whatever it targeted, which may not be the base. GitLab is asked once per
    commit, and only a merge request whose head is that commit counts, so a worktree behind its merged branch reads
    as outside. With no gh or glab, or a failed read, the row says what git says.
  - A size is the sum of the files' lengths, ignored ones included: files shared by hard links or copy-on-write
    (pnpm's store, a btrfs or APFS clone) count whole, so a removal may free less. Leaving the page ends the walk; a
    forge lookup already running ends on its own timeout (`prReadTimeout`).
  - No date says when one was last used, since nothing records it: a session's close is not its last use, and the
    reflog's own date moves with every `git gc`.
  - A service and a program outside lich running in a worktree are not looked for.
  - Its event (`api.WorktreesEvent`) follows what lich creates and removes; a `git worktree` command typed in a
    terminal shows at the page's next visit.
  - `native/slice.sh` moves the config and not the data directory, so a rig's worktrees are the installed lich's own
    (`worktreesRoot`): a removal there is a real one.
- **A working-tree row carries what git can name, and nothing else**
  (`internal/project/carry.go`): the copy is `git diff HEAD --binary` applied to the new checkout plus the
  untracked files `--exclude-standard` lists. What `.gitignore` covers is not carried from the forked
  session, except the ignored files the project names (`.env*`, or `.worktreeinclude`, read from the main
  checkout): `seedWorktree` copies those from the forked session's checkout, and one that session does not
  have stays absent. `node_modules` and the rest of the build output are not carried at all. Everything
  arrives unstaged: which changes the source had staged is a fact about the commit *it* is preparing. The row is
  offered only when the base is the forked session's own branch, because the patch is read against that
  checkout's HEAD; picking any other base branches off it at its last commit, the way every fork did before.
  And it rides on the fork entry itself, so the five providers whose CLI only resumes (README's provider
  table) cannot reach it either.
  The **+** dialog offers the same row for the project's own checkout, never preselected. No provider is
  out there, because the worktree exists before any session opens on it. What it adds is a snapshot that is not
  atomic: a session still writing in that checkout while the diff is read and the untracked files are copied
  can leave the new worktree with a mix of two moments. The source is only ever read, never cleaned, so
  nothing is lost there.
- **git status is polled**: every shown path is re-read each `gitPoll` (`native/cmd/lich-native/model.go`,
  `pollGit`); the lich plugin's `session-touched` hook nudges an immediate refresh.
- **The History tab is paged by re-walking it** (`internal/project/gitlog.go`): every page is a `git log
  --date-order --skip=N`, and ordering walks the whole history first, so on a very large repository without a
  commit-graph each page costs seconds and one over `gitLogBudget` (30s) fails with a message rather than a partial
  list. `--skip` also means a commit landing while you scroll can repeat or hide a row until the next read, which
  the ref poll (`gitLogPoll`, only while the panel is open) triggers. The graph clips past `gitMaxLanes`.
- **A branch delete's Undo is a new branch at the old commit** (`internal/project/gitbranch.go`): the toast's Undo
  makes the branch again where it pointed, without its reflog, and only for as long as the
  toast is up. The dialog asks first only when commits would be on no branch, remote branch or tag
  (`GitBranchOnly`); a branch whose commits are on a remote is deleted at once, even when that remote branch is the
  only copy left. A checkout in a checkout with a session confirms, then switches under the agent with whatever it
  has not committed: git refuses only edits the switch would overwrite.
- **A narrowed history has no graph** (`native/cmd/lich-native/git_store.go`, `narrowed`): text, author, date and path
  leave parents out of the page, so a line would join commits that are not adjacent. Narrowing by a branch keeps the
  graph, since that page holds the branch's whole ancestry. A merge's files and diff are against its first parent;
  the changes it brought from the other side as a conflict resolution do not show separately.
- **A read must not write the index** (`internal/project/git.go`, `readOnlyGit`): git status and git diff refresh a
  stat-stale index and take `.git/index.lock` to save it, so a poll that does so fails an agent's own `git commit`
  in the same checkout on "index.lock: File exists" (measured at 5% of commits against a busy poll). `gitQuiet`
  and `readGit` run every call as `readOnlyGit`. A new call that diffs or stats the work tree goes through one of
  them, never plain `runGit`; `--no-optional-locks` alone is not enough, because porcelain diff ignores it and
  only stops refreshing with `diff.autoRefreshIndex=false`.
- **The status badge has a single source** (`internal/project/status.go`): the branch, the HEAD commit and the
  dirty count all come out of one `git status --porcelain=v2 --branch` parse. A git release that changes those
  records breaks all three together rather than one at a time, and there is no second call left to disagree with
  the first — `Branch` still asks `symbolic-ref`, but nothing on the polled path calls it.
- **A project opened from outside the window is matched by the spelling of its path**
  (`internal/project/project.go`, `Identify`; `internal/spawn/projects.go`): `lich open --project <dir>` normalizes
  what it is handed — `~` expanded, cleaned, refused unless absolute — and then matches that string against the
  open projects and the workspace's history. It stops there. A symlink to a directory, or a bind mount of it, is a
  different string and opens a second project on the same real directory: two rows, two ids, two tabs, and every
  path-addressed lookup lich makes (which project a checkout belongs to, which gh account its calls run as)
  answering with whichever the query reached first. The window's picker has the same hole — it takes the path
  zenity hands back — so resolving symlinks here would make the two surfaces disagree about which project a
  directory *is*, which is worse than the duplicate. The trap is a workspace where `/home/you/work` and
  `/home/you/src/work` are the same checkout: nothing on screen says the two tabs are one directory.
  Any directory on the machine is one `open_session` away from a tab, with no confirmation on the way, except from
  the sandbox (below, Sandbox). It is not a new privilege — the agent already runs as you, in a shell that can read
  the same disk — but it is new visibility, and a card it opens there is a card with a PTY in it.
- **A diff's context expander reads GitHub, one round-trip per gap** (`internal/project/filelines.go`):
  `FileLines` tries the local object first and asks the contents API when the clone does not have it, which
  on the Pulls screen is the normal case — the branch under review is usually not one this clone ever
  fetched. The call site is a promise from an RPC, so nothing there says a click costs a network round-trip
  and a rate-limit unit against the project's gh token. Anything that multiplies the clicks multiplies
  that: prefetching a file's gaps on mount, incremental ±20 stepping, or an "expand everything" control
  would each turn one reader's file into dozens of calls. The per-request line cap is the only bound, and
  a gap wider than it is several calls already. Two things follow from the same shape. The expander needs
  the revision the diff's new side stands at, so a source that cannot name one has no expander at all
  rather than a wrong one — a pull request whose detail carries no commits.
  And there is no expanding *past the last hunk*: a unified diff carries
  no file length, so nothing here knows whether anything follows it, and an affordance drawn there would
  be a no-op on every file whose change reaches the end.
- **The description's author has no picture on some pull requests** (`loginAvatar`,
  `internal/project/pravatar.go`): gh's `pr view` carries none, so it rides the required-checks lookup, and a pull
  request with no checks takes the github.com address of the login instead. A bot or a GitHub Enterprise instance
  with no checks shows the initial.
- **A pull request's loading head can still be shorter than the loaded one** (`pullHead`,
  `native/cmd/lich-native/pulls_view.go`): it knows Open in Session and Merge, not the buttons the pull request's
  state adds. The content moves down when they wrap to a second line on a narrow island, or push the actions under
  the title on an island just past narrow. On a narrow island the conversation under the facts also moves by a
  line for each fact past or short of the three drawn loading, and by the session and checkout lines where neither
  the index row nor the checkout's chip named the branch in time.
- **A pull request's image costs GitHub calls the clone could not answer** (`internal/project/blob.go`): `/blob`
  reads an object this clone lacks from the contents API, the way `FileLines` does, and the old side stands on
  the merge base, which gh does not report (`baseRefOid` is the base branch's tip, wrong once the base moved).
  `PullRequestMergeBase` asks GitHub for both tips, and computes the merge base locally only when the clone
  holds both, else asks the compare API too. The window asks it once per pull request head, shared by every
  image card, and again only after a failure; each image side the clone lacks is still one contents call, and
  a GitHub read is checked against the size cap only after the whole body arrived. SVG is refused on purpose:
  git diffs it as text, and the window has no SVG renderer. One side
  is capped at `maxPreviewBytes` (20 MiB) and held whole in memory, and a Git LFS file shows the pointer's
  text diff, never the image. The window decodes in Go (`native/cmd/lich-native/blob_preview.go`) and `/blob` serves only what it
  decodes: PNG, JPEG, GIF (its first frame only), WebP, BMP and TIFF, so AVIF, ICO, HEIC and PSD show the
  no-preview state. It refuses an
  image whose header claims more than 40 MP before decoding it, holds it scaled to 2048 px on its longest
  side (no zoom), and never draws a PDF: Open in default app (`system.OpenFile`) reaches only a file in the
  working tree, so the old side of a change and a pull request's file have no way out but GitHub's page.
- **A line revert rebuilds its patch, and some of it cannot be done** (`internal/project/revertlines.go`): the
  panel sends line numbers and the text it drew, never a patch, so a file that moved since the draw is refused
  instead of reverting whatever those numbers point at now. The index is reverted with the working tree when it
  holds the change; when it holds a third version of the same lines (staged, then edited again) the revert is
  refused whole and Discard is the way out. A renamed file offers no line revert, since its old side lives under
  a path the one-file diff cannot see. The Undo is the reversed patch the window keeps for as long as the toast
  is on screen (`revertUndoFor`, `native/cmd/lich-native/dock_review.go`); nothing on disk records it after that. And a revert does exactly the lines it
  names: reverting part of a block can leave code that no longer compiles, which is the reader's call to make.
- **The resolver lines chunks up from git's own diffs, and only text files open in it**
  (`internal/project/conflict.go`, `native/cmd/lich-native/dock_review_resolver*.go`): the three versions are the
  index's stages 1 to 3, and the chunks come from `git diff -U0` of the base against each side, joined where the
  two touch on the base. git's merge refines a conflict more than that, so a chunk here can be wider than the
  markers git wrote, and a chunk git merged on its own can show as one side's change. A file deleted on one side,
  a binary one or one not in UTF-8 refuses to open, since the resolver writes back the text it shows; the
  terminal or an agent resolves those. The result opens as the base, nothing taken, and Apply waits on the conflicts alone: a change only one side made and never taken is left out of the file without a word. A side left out with ✕ is undone by the result's own Ctrl+Z, riding a change that rewrites the same text, so a file with no text at all cannot undo one. A conflict is done once its lines are no longer the base's, a side
  taken or typed over, or both sides dismissed; Apply writes the result and stages it. The panes keep level by
  following the one scrolled, line for line through the chunks, so a long chunk on one side scrolls past while
  the other side's short one holds, and a side shorter than the result stops at its own end while the result scrolls on. A band in a gutter joins a chunk in that side to the same chunk in the result, only for a chunk that side changed, and whether or not it is on screen in both. What is typed into a result
  stays while the resolver is closed and the file is still in conflict, and is lost with the window.
- **Merge into waits for a clean checkout, and its Undo lasts as long as the toast**
  (`internal/project/merge.go` `GitMerge`, `native/cmd/lich-native/git_merge.go`): the entry is disabled while the
  checkout has any uncommitted change, untracked files included, so Abort always lands where the merge started; git
  itself would merge over edits it does not touch. What the entry says ahead of the click comes from
  `git merge-tree`, read once per ref and HEAD when its menu opens, so a git older than 2.38 shows no prediction and
  the merge still runs. The Undo is `git reset --keep` to the commit the merge left, offered only while the toast is
  up and refused once HEAD moved past the merge. Merge brings commits only: a branch whose worktree has uncommitted
  files says so in the toast, and only when the window reads that worktree's status, which it does for a checkout
  on screen.
- **A diff's line numbers take no pointer** (`dock_review_file.go`). godemirror's `DiffView` exposes nothing of its
  gutter, neither the row under the pointer nor a press on it, so there is no `+` on a line and no dragging over the
  numbers: a comment is opened from the lines' menu over a selection. Closing it takes an API in godemirror.
- **A merge is read from the files git leaves, and only a merge has an end in the Review**
  (`internal/project/merge.go`, `native/cmd/lich-native/dock_review_merge.go`): git status does not say a merge is
  running, so the poll reads `MERGE_HEAD` in the checkout's git directory, which it asks git for once per path and
  keeps. What is coming in is the first quoted name of `MERGE_MSG`, git's own English wording; a message written
  with `-m` names nothing and the commit's short hash stands in. A rebase, a cherry-pick or a stash pop that stops
  on a conflict shows its conflicted files in the sidebar, the footer and the Review, with Mark resolved, but no
  strip: Commit merge and Abort merge would run the wrong command there, so the way out is the terminal or an
  agent. Mid-merge the Review offers no revert on any file, and the backend refuses one: going back to HEAD would
  drop what the merge brought in with nothing saying so, and Abort is the way back. Mark resolved waits for the
  diff to stop adding git's markers, which a file whose own text has a line of exactly seven `=` holds back too;
  Commit merge runs `git commit --no-edit`, so a commit hook or a signing key that asks for a passphrase fails it
  with the generic message, and the terminal finishes it.
- **A Markdown preview shows the file's new version, never the change** (`native/cmd/lich-native/dock_review_markdown.go`):
  the Review card's preview renders the whole file as the Pulls screen renders a PR body, with nothing marking
  what was added or removed, no line to hang a review comment on and no selection to inject. It reads the
  working tree (`project.ReadFile`, as the stage editor does); on the Pulls screen an added file renders its patch,
  and an edited one is read at the pull request's head (`project.ReadFileAt`), from GitHub when the clone does
  not hold it, under ReadFile's size cap. A relative image
  shows its alt text (the renderer fetches nothing) and raw HTML is left out. A new version of the file puts
  the card back on its diff, as it reopens or folds a card by its size.
- **A thread sent to a session is resolved only on the commit its agent names** (`internal/project/threadfix.go`):
  Send to session on the Pulls screen says nothing on GitHub. The agent calls `mark_thread_fixed` with the
  commit that fixes a thread, and lich resolves the thread once the pull request's head holds that commit,
  replying with its short sha; a question or a point for the team is never marked, and stays open for the
  person. lich trusts the agent's word: a commit marked for a thread it did not fix resolves it all the same.
  A session with no lich MCP tools (Crush, oh-my-pi, Antigravity, Cursor CLI or Kiro CLI whose plugin install
  could not register lich's server) cannot mark, so its threads stay sent and are resolved by hand.
  Only a thread sent from the Pulls screen can be marked. The head is checked against the commit in the pull
  request's checkout, so a head pushed from elsewhere and never fetched leaves the thread waiting, and a
  marked commit amended, rebased or squashed away never lands and waits until the pull request closes. The
  pull requests with a marked thread are read once a minute, so the resolve lands up to a minute after the
  push; one with only unmarked threads is read once per launch, which drops them once it has closed. A thread
  sent before this release keeps its "Fixing this" reply and waits unmarked. A pull request that closes, or a
  checkout that is gone, drops its threads without a word on GitHub. A thread whose resolve GitHub keeps
  refusing (deleted since) is retried every minute until its pull request closes. The reply is written in
  English, whatever the interface and prompt languages: the reviewer reading it is someone else.
- **A `#number` in the chat is read from the forge, and may be five minutes behind it** (`internal/project/refs.go`,
  `native/cmd/lich-native/refs_store.go`). The first number a checkout's chat draws reads its hundred issues and
  pull requests touched last in one call (GitHub's issues endpoint, `glab issue list`); a number not among them
  is read alone, four at a time. Each answer, a miss too, stands for five minutes, so a pull request merged from
  another tab turns purple up to five minutes later, and a `#1` that names nothing costs one forge call per five
  minutes while it is on screen. On GitLab a `#number` is an issue: a merge request is `!number`, which the chat
  does not mark, so the `#` list in the composer lists issues only. GitLab records no reason an issue closed, so a
  closed one is always drawn done, never not planned. With gh or glab missing or signed out every number stays
  plain text, and the backend log says why.

## Persistence and history

- **A message stopped before any answer leaves the chat, but stays in the agent's context**
  (`internal/chat/conversation.go`, `withdraw`): when the person stops a turn whose only item is their message,
  the turn's end hands it back to the box (`ChatTurn.Withdrawn`) and the chat drops it. The agent already
  received it, so its conversation still holds it; lich only stops showing it. Read back, Claude Code's
  transcript (the message followed by nothing but `[Request interrupted by user]`) and Codex's interrupted turns
  drop it the same way. ACP's `session/load` replays messages with no turn boundary or stop reason, so on
  Antigravity, opencode, oh-my-pi, Cursor CLI and Kiro CLI the message may come back once the chat is opened
  again. Only the person's Stop takes it back: ACP's cancel for a follow-up message leaves it in place.
- **A workspace database only moves forward** (`internal/store/migrate.go`): `PRAGMA user_version` counts
  the migrations applied, and a lich that finds a number above the ones it knows refuses to open the database,
  in a dialog naming both, rather than write its defaults over columns it has never heard of. There is no
  migration down: going back to an older lich means installing the newer one again or starting a fresh
  workspace. The refusal only exists from the release that stamped version 1; a lich before it reads no version
  and opens anything, which costs nothing until the first migration after version 1 adds a column. The trap for
  a contributor: `schema` and `legacyAlters` are frozen at the version-1 shape and every change after it is an
  appended entry in `migrations`, never an edit to the `CREATE TABLE` and never a line in `legacyAlters`: the
  version-1 step is the one step every database that already exists has long since run, so a column added
  there reaches none of them and every read of that table fails.
- **The workspace database is three files while lich runs** (`internal/store/store.go`, `open`): WAL mode
  appends commits to `lich.db-wal` beside `lich.db`, with `lich.db-shm` as its index, and folds them back into
  `lich.db` at checkpoints and on a clean close. Copying `lich.db` alone off a running lich, as a backup or a
  move, leaves the commits since the last checkpoint behind; copy all three, or close lich first. With
  `synchronous(NORMAL)` a power loss can drop the last commits, never corrupt the file.
- **The history's branch is read live, so a row whose checkout is gone has none** (`internal/project.BranchesOf`):
  the branch a row shows is not the one it stores — a worktree keeps the name it was created with while an
  agent moves the branch inside it, so the stored snapshot dates the close and only git can say what the
  checkout is on now, which is what the row draws. The batch runs once per settled search, which
  also means a branch that moved while the palette is up is stale until the query changes or the palette is
  reopened. A checkout removed behind lich's back has no branch to read and no session to resume: that row
  says `checkout gone` and offers to forget
  itself, which is the only way such a row is ever collected — `PurgeWorktreeSessions` never ran for it,
  because the removal never went through the app.
- **The history's external conversations are told from lich's own by a stone, and stones only start at schema
  version 8** (`internal/store/external.go`, `internal/terminal/conversations.go`): a provider keeps its
  transcript after lich deletes the session row, so the listing leaves out ids a row holds and ids a deleted row
  held (`provider_session_tombstones`, kept by triggers). A row deleted before that table existed left no stone,
  so its conversation lists once, as if started outside lich, on every provider but Claude Code, which carries
  the name lich spawned it under (`docs/providers/claude.md`, Transcript & cost).
- **A pull request's Viewed ticks are kept by its page URL, on this machine, for 90 days after the last one**
  (`internal/store/viewedfiles.go`, `native/cmd/lich-native/pulls_viewed.go`): a tick stores a hash of the
  file's diff against the base, never the diff, so a file that moved comes back unticked and flagged "changed
  since your review" and shows its whole diff again, not the change since the tick. A repository renamed or
  transferred has new URLs and starts with none, and ticks follow no GitHub account: a review made on another
  machine, or in GitHub's own page, is not seen. Nothing collects the rows of a merged or closed pull request;
  instead, each start drops every pull request whose latest tick is older than `viewedFilesTTL`, so one still
  under review keeps them all. A window reads a pull request's ticks once, when its Files tab first opens, so a
  second window already showing it does not see a tick the first one made until it restarts.
- **An external conversation matches a project only in a checkout's own directory** (`store.ExternalSessions`):
  a conversation started in a subdirectory of a project is not offered, because a session lich opens runs in
  the project's directory or a worktree and nowhere below it. Checkouts come from `git worktree list`, run for
  every project with a `.git` on each listing (about 300 ms over 30 projects); a project that is not a
  repository owns only its own directory. Search reaches an external conversation by its title, project and
  path; what was said in it is indexed only after it is adopted and closed, the same as any session.

## Plugin install and upgrades

- **Claude Code, Cursor CLI, opencode and oh-my-pi load lich's copy of the plugin per session, and nothing outside
  lich loads it** (`internal/agentplugin/bundle.go`, `internal/terminal/plugin.go`): lich unpacks the newest plugin
  release inside the range it speaks into `<config>/lich/plugin/releases/<version>/`, once, on a first start, and
  hands it to every spawn: `--plugin-dir=` to Claude Code and Cursor CLI, `-e omp/lich.js` to oh-my-pi (before
  `acp` in its chat), and `file://…/opencode/lich.js` appended to the `plugin` list of `OPENCODE_CONFIG_CONTENT`
  for opencode, the person's own list kept. That one module serves both opencode generations: 1.x runs its
  default export's `server()` (measured on 1.18.23 and 1.19.4), 2.x its `setup()`. A release is never written again once unpacked, so a session runs on
  the files it started with while a newer one lands beside it. A release goes once it is neither the current one
  nor one a live session was spawned with (`pruneReleases`, after each pass that has a release there): the
  terminal records the release each process was handed for as long as it lives, and answers under the lock a
  spawn holds from reading the release to recording itself, so no spawn is handed a directory being removed. A
  removal that fails is logged and tried again on the next pass. A newer
  compatible release is unpacked by lich's next pass (agentplugin.Ensure: at start, every hour, and on a spawn
  that finds the plugin missing), with no prompt. Each of those loads its own config's
  plugins beside lich's, so lich takes out the install a lich of the past put there once a release is unpacked:
  `claude plugin uninstall lich@lich-plugin` and its marketplace in Personal and every Claude Code profile (Cursor
  runs every plugin installed in Claude Code beside `--plugin-dir`, which would report every event twice, measured
  on 2026.11.19; the uninstall leaves the release in Claude Code's cache, so a session started on it runs on), and
  the module or extension lich wrote into opencode's `plugins/` and `plugin/` and oh-my-pi's `extensions/`. A
  Claude Code plugin named `lich` from `--plugin-dir` replaces an installed one of that name rather than loading
  beside it (measured on 2.1.332). What it costs: an agent started by hand, outside lich or typed into a lich shell
  session, runs without lich's hooks and skills, so a `claude` typed into a shell card reports nothing to it; a
  first start offline leaves those four on the install of the past, or with no plugin at all, until the release
  arrives; opencode 2 is handed the module the same way, not measured on 2.x; Cursor's chat (its ACP server) runs
  no plugin hooks either way (measured on 2026.11.19). opencode and oh-my-pi still get the theme skill copied into
  their own skills directory, and oh-my-pi its MCP registration, by lich's pass.
- **The plugin sets itself up for the providers you turned on, and says so only when it cannot**
  (`internal/agentplugin/ensure.go`): a pass at start, every hour and on a spawn or report that finds the plugin
  missing unpacks the newest compatible release, takes out the install of the past, installs or updates the plugin
  in each provider that still takes an install, and trusts lich's own Codex hooks at their current hash (the
  `hooks.state` write a Codex chat's /hooks makes), so Codex needs no /hooks step. A provider turned off in
  Settings › Providers, or whose CLI is not on PATH, is never written to; turning one on reaches it at its first
  spawn. There is nothing to press: Settings › Updates shows the release sessions run. What a pass could not do (no
  release unpacked, or a provider whose install failed) is one warning toast with the failure's text and Retry,
  and the next start or spawn retries on its own; a session spawned meanwhile starts without the hooks. A failed
  update leaves the release that is there in use and is only logged.
- **lich's library hands skills and MCP servers to each provider by the route it takes, and some by none yet**
  (`internal/library`, `internal/terminal/library.go`): the library is `<config>/lich/library/` (`skills/`,
  `mcp.json`), shared by every profile, and each switch is a settings key in lich.db; a switch never stored is off,
  so an item reaches only the providers it was moved in from. Skills reach Claude Code and Cursor CLI as a second
  `--plugin-dir` (a plugin named `lich-library`, so a skill shows as `lich-library:<name>`), opencode through
  `skills.paths` in its inline config, oh-my-pi through a `--config` overlay, and Crush through a composed
  `CRUSH_SKILLS_DIR` that links Crush's four global folders beside the library's copies, since the variable
  replaces its whole search (measured 109 skills to 110); that composition needs symlinks, so on Windows Crush gets
  none. Codex, Antigravity and Kiro CLI take no skill per session, so lich copies each one on into their skills
  folder before a spawn, marked with a `.lich-library` file, and removes only marked copies when it is turned off;
  a folder of that name the person made stays theirs. MCP servers reach Claude Code (a second `--mcp-config`
  document), Codex (`-c mcp_servers.*`; a name with a dot is left out) and opencode per session, and oh-my-pi and
  Cursor CLI by an entry lich writes into their `mcp.json` and tracks by name; Antigravity, Crush and Kiro CLI get
  none yet, and each one's row says so. A built folder is named by its content and never rewritten, so a session
  keeps what it started with; old ones are not removed yet. Moving in copies the item and turns it off where it
  was, never deleting: a skill folder's `SKILL.md` becomes `SKILL.md.lich-moved` (a link is renamed instead), and an
  MCP entry moves under a `lichMoved_<key>` key beside the provider's own. Claude Code's user servers in
  `~/.claude.json`, which it rewrites while it runs, leave through `claude mcp remove -s user`, whose change a
  running Claude Code keeps (measured on 2.1.332), and Codex's in `config.toml` through `codex mcp get --json` and
  `codex mcp remove`: lich does not rewrite either file. A server that sends its own headers (an `Authorization`
  header, Codex's `bearer_token_env_var`) is refused, since the library has nowhere to keep them yet, and an
  `opencode.jsonc` with comments is never rewritten, since JSON would drop them. A project's own servers show in
  that project's scope, never moved: Claude Code's `.mcp.json` and its local scope in `~/.claude.json`, Codex's
  `.codex/config.toml`, opencode's `opencode.json(c)`, Crush's `crush.json` and `.crush.json`, Cursor CLI's
  `.cursor/mcp.json` and Kiro CLI's `.kiro/settings/mcp.json`; Antigravity and oh-my-pi read no project file lich
  knows of yet. What the providers hold, and what the projects a screen showed declare, is read again every 30
  seconds (go.mod carries no file watcher). A provider with profiles (Claude
  Code, Codex and oh-my-pi, and opencode, Cursor CLI and Kiro CLI where `internal/xdgprofile` gives them some) gets
  one switch per profile; a move in turns the item on for all of them at once, and a profile's own switch wins once
  set. Where lich writes one file or folder that every profile of a provider reads, a split could not be kept, so
  that provider gets one switch saying why: Codex's and Kiro CLI's skills (Codex's profiles link Personal's
  `skills/`, and Kiro CLI's read one `~/.kiro/skills`), and oh-my-pi's and Cursor CLI's MCP servers (one `mcp.json`
  each).
- **A bot's own MCP servers reach Antigravity, oh-my-pi and Cursor CLI only in the chat, and Crush not on
  Windows** (`internal/library/bot.go`, `internal/bots/mcp.go`, `internal/chat/acp.go`): the Bot tab's settings
  switch a library server on for one bot, stored on its row, and every session born for it gets the server: its
  own, and the channel seats and routine sessions that share its files key. Each provider takes it by a route for
  that session alone: Claude Code, Codex and opencode beside the library's own (above); Crush through
  `CRUSH_GLOBAL_CONFIG` naming a folder lich composes, its `crush.json` with the bot's servers added and a link to
  every other entry of Crush's global folder, `crushrc` among them, since the variable moves where Crush reads both
  (measured on 0.100.0), the folder Crush's own `crush dirs` names, in its terminal and in its chat alike (1.2.1
  starts a server twice when ACP hands it over too, so its chat is handed none); on Windows, which grants symlinks
  only to some
  accounts, lich composes no folder at all (`internal/library/links_windows.go`), so a Crush bot there gets none of
  its servers and the tab says so, and a folder that fails to compose anywhere hands the session no variable at all
  rather than one that would cost it its own `crush.json` and `crushrc`; Kiro CLI's
  terminal through a copy of lich's agent carrying them, `lich-bot-<hash>.json` beside it, which `--agent` names
  only once the copy is written;
  and every other ACP chat, Kiro CLI's included, through `session/new` and `session/load` (measured on Antigravity
  1.5.26, opencode, oh-my-pi 19.1.1, Cursor CLI 2026.11.19 and Kiro CLI 2.21.0; Cursor's `session/load` unmeasured,
  since it keeps no conversation without a turn), a remote server only where the agent's `mcpCapabilities` name its
  transport. Antigravity's, oh-my-pi's and Cursor CLI's terminals read no server but their config's (no flag or
  variable moves `mcp_config.json` or `mcp.json`; oh-my-pi's `--config` overlay ignores `mcpServers`), so a bot of
  theirs in a terminal gets none, and the tab says so. A server Settings already hands every session of the bot's
  provider is listed locked on: turning it off for one bot would mean editing the config every session reads. A
  switch reaches the sessions born after it, never a running one. The composed Crush folders and the Kiro agent
  copies are named by content and not removed yet, so Kiro's agent list gains one per set of servers and lich
  release.
- **Settings › Plugins switches the providers' own plugins through their own CLI, and some providers have no
  switch** (`internal/library/plugins.go`): lich lists the plugins each provider loads in the screen's scope and
  never holds or moves one. Claude Code's are the `enabledPlugins` of each profile's `settings.json`, one switch per
  profile through `claude plugin enable|disable --scope user` with the profile's `CLAUDE_CONFIG_DIR`; in a project
  they are Personal's as the project's `.claude/settings.json` and then `settings.local.json` override them, behind
  one switch that runs `--scope local` in the project and so writes `settings.local.json`, never the committed
  `settings.json`. A project that commits `settings.local.json` too gets no switch, saying why. Codex has no plugin
  switch in its CLI (0.170.0), so lich flips the `enabled` line of the plugin's table in each profile's
  `config.toml`, the file it already rewrites to turn its own plugin back on; Codex installs plugins for the user
  alone. Antigravity's go through `agy plugin enable|disable`, oh-my-pi's through `omp plugin enable|disable`,
  which flips them for every profile at once (its `--scope project` writes nothing, measured on 19.1.1). opencode
  turns a plugin off only by removing it, so its plugins show without a switch, saying so. Crush and Kiro CLI take
  no plugins, and Cursor CLI loads the ones Claude Code installed, which show under Claude Code.
- **A plugin install is pinned, so the harness never updates it on its own** (`internal/agentplugin/compat.go`,
  `codex.go` `codexPinMarketplace`): for the providers that still install it (Codex, Antigravity, Crush, Kiro CLI),
  lich installs the newest plugin release inside the range it speaks and declares Codex's marketplace at that
  release's tag, so a plugin release this lich would not parse never arrives behind its back. The price is that a
  newer compatible release lands at lich's next pass rather than when the harness refreshes, and a marketplace the
  user pointed somewhere else is re-pointed on the next install. Codex cannot change a declared ref, so an install removes the marketplace
  and adds it back. An install that was already outside the range, from before the pin or by hand, is caught at
  startup from its installed version, and again by the `X-Lich-Plugin` header its hooks send (docs/hooks/README.md)
  once a session reports. A report whose payload lich refuses never reaches that check, so a plugin old enough to
  send one only shows up in the log, until the next pass reinstalls it.
- **The `extension` skill stays out of Kiro CLI, and on Antigravity and Cursor CLI the agent sees it every turn**
  (`internal/agentplugin/skill.go`): the plugin's `extension` skill is manual only, kept out of the agent's context
  by its frontmatter on Claude Code, oh-my-pi, Crush and opencode 2 and by `agents/openai.yaml` on Codex, because
  few people write an extension and everyone else would pay for its description on every turn. opencode 1 ignores
  that frontmatter and lists every skill that has a description, so lich's opencode copy goes without one
  (`installOpencodeSkills`); opencode 2 hides it either way. Kiro CLI has no such setting, so lich's Kiro install
  copies only the theme skill, and a Kiro user writes an extension from `docs/extensions.md`. Antigravity and
  Cursor CLI have none either and read the skill from the plugin themselves (Cursor from lich's release,
  listing every skill a plugin ships), so there it is listed to the agent like any other and the agent
  may load it on its own. lich copies it into opencode, oh-my-pi and Crush from plugin 0.21.1 on, the first
  release that ships it (`ExtensionSkillRelease`).
- **A `lich` upgraded under a running lich is refused by a call the backend does not have**
  (`internal/rpc/rpc.go`): a package manager replaces the binary without restarting the backend it is serving,
  so the new CLI, and the `lich mcp` of every session opened after the upgrade, speaks to an older backend until
  lich is restarted. Every call they make takes one options object (`spawn.OpenOptions`, `relay.SendOptions`,
  `store.CostTotalsOptions` and their siblings), so an option the backend does not know yet is dropped and one
  an older client does not send is its zero value; the version probe `system.Diagnostics` takes nothing at all,
  which has nothing to misalign. What is left: a method newer than the backend is refused as unknown, and the
  release that moves a call to the object (a parameterless one included, the day it takes one) is refused by a
  lich from before it, once, with "want 1 arguments, got N" (or the other way round); a backend from the typed
  contract on reads an empty argument list as the zero options, so only the older one refuses. Every call `lich`
  and `lich mcp` make goes through a method `api` declares (`callMethod` in `internal/cli/transport.go` is the
  one way the CLI posts), whose request `api`'s `TestEveryRequestIsOneObject` holds to one struct, and
  `internal/cli/wire_test.go` posts each one as a client of another release. The window's calls go through the
  same declarations (`native/backend`), so a window from another build, pinned with `LICH_NATIVE` or replaced
  on disk by an upgrade under a running backend, is answered the way a `lich` of another release is, and reads
  the `/events` stream through the same declarations.
- **A release's highlight is read from the binary, so fixing it after the tag fixes nothing a user sees**
  (`internal/patchnotes`): the What's new dialog parses the `CHANGELOG.md` embedded at build time — the alert
  blocks under the version heading included. Editing that release on GitHub, or the changelog on `main`,
  changes the release page and no dialog anywhere; the users who already updated have recorded the version as
  seen, and the ones who have not will read the binary they install. A wrong headline is a patch release. The
  update check reads one thing from the published notes, whether a release is required (next bullet), and
  nothing else: the toast says a release exists, and the dialog is where it speaks.
- **A required update is a `> [!CAUTION]` block in a release's notes, and only a lich that knows the signal
  obeys it** (`internal/appupdate`, `patchnotes.RequiresUpdate`): the check reads the releases list, the same
  one request an hour that names the latest release, and reports `Required` when any release newer than the
  running build carries the block, so skipping three releases does not skip the one that was a security fix.
  A lich older than the release that introduced this reads nothing but the tag and shows the ordinary toast
  with Later, so the first required release cannot require itself of the liches before it. The list is one
  page of 100 releases: a build further behind sees only the newest hundred. Unlike the What's new dialog,
  this reads the notes GitHub publishes, not the binary: adding the block to a release after its tag makes it
  required for everyone still behind it, and removing it lifts the gate at the next check.
- **No GitHub, no gate**: a lookup that fails (offline, rate limited, a proxy that blocks api.github.com)
  reports no update and nothing required, and a restart forgets the last answer. The gate is pressure on a
  user who can update, not containment, and blocking the lookup lifts it.
- **A required update refuses new agent sessions and never touches one lich already holds**
  (`store.SessionRefused`, asked by every session insert and by `internal/spawn` before it creates a
  worktree): the window, `lich open`, the MCP tools, a handoff, a fork and a subagent card are refused on
  every provider, with an error naming the release and the way this install updates. A running session
  keeps running, respawns after the restart, resumes, and comes back from the closed list. A shell session
  still opens, on purpose: the prompt's Install action is a shell with the command typed into it, and that
  command restarts lich through the `LICH_PORT` and `LICH_TOKEN` only a lich session exports. An agent
  started by hand in that shell is therefore not stopped. The backend answers from the last lookup for two
  hours and then looks again itself, so a lich with no window open still learns of the release, and the one
  open that finds the answer stale waits on GitHub for up to five seconds. A worktree asked for in the
  window's New worktree dialog, or for a pull request, is created before its session is refused and stays;
  the next try reuses it.
- **A package-manager install still needs the user to run the command**: only the Windows installer updates
  from the prompt's button. Everywhere else the required prompt types the command into a shell, or links the
  release page for a tarball, and lich never runs it. The prompt has no Later, comes back when swiped away,
  and every hourly check raises it again once its action closed it. `lich.appUpdateDismissed` is not read for
  a required release.
- **The beta channel does not reach Scoop, and reaches Homebrew through a second cask** (`internal/appupdate`,
  `betaInstallCommand`, `brewCommand`): a pre-release never goes to the AUR, the Scoop manifest or the tap's
  `lich` cask, so a Scoop install on beta gets the release page instead of a command. The tap's `lich@beta` cask
  follows every release and pre-release, and installs the same `Lich.app` as `lich`, so moving a cask install
  between channels swaps one cask for the other (`brew uninstall` without `--zap`, which leaves lich's data). A
  lich learns which one holds it from the `lich@beta` directory under `/opt/homebrew/Caskroom` or
  `/usr/local/Caskroom`; a Homebrew under any other prefix is taken for `lich`. The Windows installer updates
  from the button as on stable; a deb or rpm install pins `install.sh` to the tag (`LICH_TAG`), and Arch builds the PKGBUILD the
  pre-release ships with `LICH_PKGNAME` set to the installed package's own name — `lich-bin` from the AUR
  (`/usr/bin`), `lich` from install.sh (`/usr/local/bin`) — so pacman takes it as an upgrade and the next
  stable release replaces it under that name. A different name is a package conflict, which `--noconfirm`
  refuses, and the stable command follows the same split: the AUR helper for `lich-bin`, install.sh for `lich`.
  Back on stable, a pre-release build is never moved down: it waits for the release it precedes. Only tags
  shaped `X.Y.Z-label.N` count as pre-releases (`semver.IsPreRelease`); a build between tags never updates.

## Profiles

- **A profile is one provider's** (`internal/profilestore`): which providers have profiles on which OS is
  README's provider table, and how each is laid out, logged in and moved is `docs/providers/`, Profiles.
  `internal/xdgprofile` lists the link-home providers each platform has (`supported_linux.go`,
  `supported_windows.go`, `supported_other.go`), and the native window shows profile rows for the same ones
  (`profiles_xdg_*.go`). The
  profile slug of a session row belongs to that row's provider: a Codex profile named "work" and a Claude Code one
  named "work" are two profiles.
- **A profile that links to your own directories shares their writes, and keeps what a tool creates inside it**
  (`internal/profilestore/linkhome.go`, `layout.go`, `internal/claudeprofile/profile.go`, `internal/ompprofile`):
  Claude Code, oh-my-pi, opencode, Cursor CLI and Kiro CLI profiles link Personal's own content, and a tool writes
  through a link into its target. An entry the profile already holds, link or file, is never replaced: whatever a
  tool creates inside a profile is the profile's from then on, and an entry you make later with the same name is
  not linked there. An oh-my-pi profile with an `extensions/` of its own does not get lich's extension through it
  and its sessions report nothing, and a Kiro update that replaces `tui.js` by a rename inside a profile leaves
  that profile its own copy, which no later update in yours reaches. On Windows a file link needs Developer Mode:
  without it Claude Code's, oh-my-pi's and Codex's linked files are copies that drift on the first edit, and an
  opencode, Cursor CLI or Kiro CLI profile leaves the file out until the first spawn after Developer Mode is on.
  A sandboxed session gets the profile bound writable, and its links reach only what the sandbox already exposes
  at their targets.
- **opencode 2's `auth` runs on a private server, and only a stored login counts** (`internal/xdgprofile`,
  `opencode2Status`): 2.x sends `auth list` and `auth login` to the background service every opencode shares,
  which holds the data home of whichever profile started it, so lich passes `--standalone` to both. Its list
  names no account and no count: a row ending in `stored` is the profile's login, and a key found in the
  environment (`environment`) is not. The OpenCode Go gauge reads 2.x's key from the `credential` table of
  `opencode.db`, before `auth.json`, which 2.x no longer writes (`internal/quota`, `opencodeGoKey`).
- **An oh-my-pi, opencode, Cursor CLI or Kiro CLI profile still sees the provider API keys in lich's
  environment** (`internal/ompprofile`, `internal/xdgprofile`): each drops the variables that would point it at
  another account or another profile's state (`docs/providers/`, Profiles), but `ANTHROPIC_API_KEY`,
  `OPENAI_API_KEY` and the rest are passed through, so a profile that has no login for a provider spends the key
  the environment has, as Personal does.
- **Continue in refuses a turn in progress only where the session-state hooks report one**
  (`terminal.ContinueIn`; what each provider moves and leaves behind is `docs/providers/`, Profiles): a Claude
  Code without the lich plugin, or an oh-my-pi without the lich extension, reports no turn and is moved mid-turn.
  On Claude Code the prompt history and the project's `lastSessionId` stay in the profile the conversation left,
  so `claude --continue` there points at a conversation it no longer holds. On Antigravity moving a conversation
  carries `conversations/<id>.db` and `brain/<id>`, not its row in `conversation_summaries.db`, so the moved
  conversation drops out of both profiles' History lists. A session born in a profile deleted
  since is refused at spawn with "claude profile no longer exists", including its resume: the conversation was
  deleted with the profile.
- **A Claude Code profile's plugin versions live in a store lich sweeps only at its start**
  (`internal/claudeprofile/plugincache.go`, `pluginsweep.go`; the layout is `docs/providers/claude.md`, Profiles):
  each version a profile names is moved into `plugin_cache/` beside the profiles and linked back, which is what
  keeps Claude Code's 14-day orphan sweep from deleting a plugin only one profile has. A version no profile names
  any more stays until the next lich start, and one a `claude` run outside lich with a profile's directory is
  using is kept only by the in-use marker Claude Code writes for it.
- **A profile's directory never moves, and lich's config dir decides where it is**: on macOS Claude Code keeps a
  login in the Keychain under a service named after a hash of the config directory string
  (`internal/quota/claude_storage.go`), so a renamed profile keeps its slug and directory and changes only its
  name, and a moved one would lose its login. Deleting a profile deletes that Keychain item with
  `security delete-generic-password` (`quota.ForgetClaudeLogin`), which has not run on a Mac yet. The
  directory is built from `os.UserConfigDir()` on every call, so an `XDG_CONFIG_HOME` (or `APPDATA`) that
  changes between launches points lich at another, empty set of profiles. A `task dev` rig has its own set
  (`profiles-dev`), so its profiles need their own login.
- **The version Settings shows is the one lich's own environment gets** (`internal/providers/version.go`):
  `--version` runs in lich's working directory with lich's environment, not in a session's checkout. A
  version-manager shim that picks its tool per directory (mise, asdf) can answer one version there and start
  another in a project that pins its own, and the "Also on PATH" list compares those same per-lich answers.
  All eight providers print a version (measured on Claude Code 2.1.299, Codex 0.162.1, Antigravity 1.3.5,
  opencode 1.18.35, oh-my-pi 18.8.9, Crush 0.98.1, Cursor CLI 2026.10.01, Kiro CLI 2.21.0); a CLI whose
  `--version` hangs past 10 s or prints no version shows its path alone.
- **The binary setting still answers for Personal**: a profile's session runs the configured Claude Code
  binary, so a wrapper that exports its own `CLAUDE_CONFIG_DIR` or a token still wins over the profile, and the
  same binary answers the profile's `auth status` and installs its plugins.
- **A profile's lich plugin follows Personal's, after it and in the background**
  (`internal/agentplugin/profiles.go`): an install or update of the lich plugin for Claude Code or Codex,
  from Settings or anywhere else, runs in Personal and returns; then the same pinned install runs as each
  other profile of that provider whose version differs, one at a time, logged in or not. A backend start makes
  the same pass, which is what reaches a profile logged in before profiles got the plugin at login; it is the
  start and not the next spawn because a pass clones the marketplace, and a spawn would wait on it. A start asks
  for the release list only when a provider has a profile besides Personal. While Personal itself is behind the
  newest release this lich speaks, a profile that has the plugin keeps its version and one that has none gets the
  newest, so the two can differ until Personal is updated. A profile whose install failed is named in an error
  toast of the native window, in the CLI's own words, and is tried again at the next start or update. A Claude
  Code profile's pass removes the marketplace clone it links to Personal's and clones it back, so a Personal
  session starting during a pass can find the clone missing for the seconds that takes.
- **A setting changed inside a Claude Code profile does not last, past its model choices and plugins**
  (`internal/claudeprofile/settings.go`): the profile's `settings.json` is rebuilt from Personal's before every
  spawn, keeping only the profile's own `model`, `effortLevel`, `modelSettings`, `advisorModel`, `fastMode`,
  `fastModePerSessionOptIn`, `alwaysThinkingEnabled`, `switchModelsOnFlag`, `ultracode`, `enabledPlugins` and
  `extraKnownMarketplaces`. So a hook or permission added through `/config` inside a profile is gone at its next
  session, a change to Personal's reaches a running profile session only once it is spawned again, and a
  `settings.json` a profile held as its own before this rule (made before Personal had one, or replaced by hand)
  lost its other keys at its first spawn. A Personal with no `settings.json` leaves the profile's alone, and one
  that is not JSON fails the spawn, naming the file. A profile that still linked to Personal's file keeps the
  model choices and plugins it ran on, which are Personal's at that moment.
- **A setting changed inside an oh-my-pi profile does not last, past its models** (`internal/ompprofile/config.go`):
  the profile's `config.yml` is rebuilt from Personal's before every spawn, keeping only the profile's own
  `modelRoles` and `defaultThinkingLevel` blocks. The cut is by top-level key at the start of a line, the block
  style omp writes: a comment above one of those keys stays with the block before it, and a flow collection
  continued at the start of a line is cut there. Otherwise as for Claude Code above, a missing `config.yml` in
  Personal leaving the profile's alone.
- **A setting changed inside a Codex profile does not last, past its model** (`internal/codexprofile/config.go`;
  the layout is `docs/providers/codex.md`, Profiles): the profile's `config.toml` is rebuilt from Personal's
  before every spawn, keeping the profile's own top-level `model` and `model_reasoning_effort`, so a `features
  enable` or MCP server added inside a profile is gone at its next session, a setting Personal removes leaves
  every profile then, and a trust answer only Personal withdrew stays in the profiles that gave it.
- **opencode and Kiro CLI keep one default model for every profile** (`internal/xdgprofile`): opencode opens a
  session on the model picked last, recorded in `model.json` under `XDG_STATE_HOME` (measured on 1.19.4), and
  Kiro CLI keeps `chat.defaultModel` in `~/.kiro/settings/cli.json` (measured on 2.21.0), and no profile moves
  either directory. So a default model chosen under one profile is every profile's. Moving them would take along
  what sits beside the model: opencode's prompt history, interface settings and locks, and Kiro's settings,
  agents, skills and conversations.
- **Send again is offered only while the chat's process that failed still runs, and only for a turn with nothing
  in it** (`internal/chat/again.go`). The message and its files are kept in memory: a restart of lich, a process
  that died under the turn or a conversation read back has no button, nor does a turn a queued or steered message
  joined, or a `!` command's. The provider keeps the refused message in its own history where it wrote it there
  (Claude Code and Codex write it before asking the model; read, not measured against a real account), so the
  agent sees it twice; the ACP agents' own handling was not measured.
- **The login row goes when lich sees that login happen** (`native/cmd/lich-native/chat_login.go`): a login run
  from lich on a Claude Code or Codex profile, or a profile the list reads as signed out and then in. A login
  made again outside lich on a profile that still read as logged in leaves the row until the next message.
- **A new chat's recent conversations are only the ones lich itself parked** (`internal/store/recent.go`): same
  project, provider, profile and folder, among the 20 last closed, and still resumable. A conversation started
  outside lich is not listed, unlike `/resume <id>`, which opens it. Sessions a bot or an agent opened are left
  out, a handoff's successor among them, even one the person asked for; an agent's fork stays, since its row
  reads the same as a fork the person made.
- **A chat offers Log in under a refused turn only where lich can tell the refusal is a missing login, and only
  for a provider with profiles** (`internal/chat`, `loginFailure`; `native/cmd/lich-native/chat_login.go`). Claude
  Code says so on the assistant line (`error: "authentication_failed"`, measured on 2.1.334); Codex says only
  `other` on the failed turn, so the 401 its retries report in an `error` notification marks the turn first
  (measured on 0.144.5); the ACP providers are read by the protocol's `auth_required` code, -32000, which only Crush
  was measured sending (1.2.1, with no model provider configured). Any other wording stays a plain notice. The notice
  is lich's own, so a backend that
  restarted reads it back only from Claude Code, whose transcript keeps the refusal; a Codex or ACP turn refused
  before the restart reads back with neither the notice nor its failure mark: Codex's rollout ends such a turn in a
  plain `task_complete` with no error recorded (measured on 0.144.5 with a rejected API key), and lich stores
  no chat items. Crush has no profiles, so
  there is nothing for the button to log in. The button logs in the profile the session runs in, not the one the
  project would start a new session in; a project's Settings row offers that one.

- **A chat read back after a restart shows a past message at the time the agent recorded it, and the ACP providers
  record none** (`internal/chat`, `userMessageAt`). Claude Code stamps every transcript line and a Codex turn says
  when it started, so their messages keep their time; an ACP `session/load` replay sends the text alone, and
  what it replays reads at the time of the restart.

## Sandbox

- **The sandbox confines a working agent, not hostile code** (`internal/sandbox`): namespaces and mounts on
  Linux, a path policy on macOS, and nothing else — no seccomp filter, no Landlock ruleset. The network is
  never cut (the agent needs its API and the plugin's hooks report over loopback), so anything readable
  inside is exfiltrable, and `~/.config` *is* readable: a token stored there is in reach. `gh`'s is not
  one of them — it lives in the system keyring, which is why reaching it takes the flag below. lich's own
  directory under it (`~/.config/lich`: the launch token in `runtime.json`, the database, every account's
  profile) and the worktrees of every other session (`~/.local/share/lich/worktrees`) are taken back out:
  an empty directory sits over each, and only what the session owns is mounted back on top (its profile and
  plugin store, the hook scripts under `plugin/`, its dropped files, its own checkout). A checkout that holds
  them, a project opened on the home or on `~/.config`, uncovers them, so they are covered once more after it
  (`Spec.hideAgain`): the rest of that checkout the session reads and writes. A confined session is refused,
  never opened without the sandbox, when its checkout or the repository's common git directory resolves inside
  lich's own config directory (`Spec.refuse`, in `sandbox.Wrap`). On Linux the sandbox runs the agent only in the
  checkout it checked: lich's own binary, mounted at `/.lich-sandbox`, compares both directories and every mount
  with what `Wrap` judged before it becomes the agent, and exits 1 without it when they differ or cannot be read
  (`checked_linux.go`). A checkout that also holds lich's config directory under another name, where that is a
  mount, is refused the same way. A worktree the repository registers counts only when its directory's own `.git`
  leads back to that repository (`internal/project/worktreelink.go`), since a confined agent writes the
  registration: any other is left out of every list a session is opened from, and its branch name is refused, not
  created. The repository has to name the project back too (`OwnCommonDir`), or nothing of it is listed and the
  confined session is refused: a linked worktree moved by hand is, until `git worktree repair`. A separate git
  directory, a bare one named by a `.git` file and a submodule's name no checkout, so any of those is taken at the
  `.git` file's word. The listing is checked when it is read: a session reopened in a checkout it already had gets
  the repository's check and the ones above, not the listing's. lich's worktrees and bots' homes open wherever they are, one directory for
  `XDG_CONFIG_HOME` and `XDG_DATA_HOME` included. The two paths are spelled in `internal/sandbox` as well as where
  lich creates them, and a lich directory moved elsewhere by
  `XDG_CONFIG_HOME` or `XDG_DATA_HOME` is followed, a symlinked one to its target. A confined session is also
  handed a token of its own instead of the launch-wide `LICH_TOKEN` (`internal/terminal`, `scoped.go`): it
  reaches the hook endpoints for its own session only, and the RPC through `internal/scope`'s allowlist, deny
  by default. What is out is every call that acts on the machine outside the sandbox or belongs to the window:
  `services.*` except the reads (a service's command runs unconfined), `store.SetSetting` (the rung),
  `terminal.*` except `Ready`, `project.*`, `drop.Attach`, `system.*` except `Diagnostics`, the window's
  browser methods, `/events`, `/ws`, `/blob`, `/drop`, `/restart`, `/debug/goroutines`. On the methods that
  name their caller (`from`, a browser's `id`) the name must be the token's session, so a confined agent
  cannot speak to the relay as another session. A session it opens (`open_session`, `lich open`, a handoff, a
  subagent card) is confined whatever the rung says, since `SandboxDefault` answers no for the main checkout
  under "Worktrees only". It opens in the caller's own project only, a worktree of it included
  (`scope.Project`, applied in `ensureProject`, `internal/spawn/projects.go`, which every open goes through): the
  new session's checkout is mounted writable, so a project the agent picked would be its way out. The project is
  read off the row of the token's session, and any other name or path gets one refusal, whether or not the folder
  exists, before anything is written. The cost: a confined agent cannot open another project, not even one already
  on screen; the person opens it. What changes a session, a folder or a project is held to the same rule
  (`changeable`, same file): `spawn.Close`, `Control`, `File`, `Rename`, `RenameFolder` and `ColorFolder` reach the
  caller's own project only, a session in another getting the answer of one that does not exist, and `CloseProject`
  closes nothing, since a caller's own was always refused. So is raw text at a prompt, `relay.Submit` and `Insert`
  (`rawTargets`, `internal/relay/roster.go`): a slash command in it runs as one, an inserted one as soon as anything
  sends the line. Reading other projects (`Worktrees`, `Folders`, `Peers`) and messages to their confined sessions
  stay, since a message arrives in lich's own envelope. The calls that only narrow by project (`projectFilter`) compare the path with the
  open projects and never ask the disk, for every caller, so they do not tell a missing folder from one nobody has
  open, and their errors name no open project to a confined session. `list_sessions` still names the project of each
  live session. The relay's calls match a project's path for it by the spelling alone too (`sameDirectory`,
  `internal/relay/insert.go`), so a project named through a link is found only from outside the sandbox. The token is minted per spawn and lives in the backend's memory: a respawn, a parked
  session resumed and a backend restart each issue a new one, and a caller that outlives its process (a
  background agent) is refused from then on and cannot fall back on `runtime.json`, which it cannot read; the
  `lich` CLI says so. The relay stays, held to one more rule where each method resolves its target
  (`scope.Target`, called from `internal/relay` and `internal/spawn`, never from the transport, which cannot
  turn a label into a row): a confined session speaks to confined sessions and answers anyone. `relay.Send`,
  `SendPrivate`, `SendSubagent`, `Insert`, `Submit` and `spawn.Control` put text at the target's
  prompt, and the receiving agent carries it out as its task, so a target whose row is not confined is refused
  by label with the reason; `relay.Reply` reaches any ticket, since a reply is read as a result, and it is how a
  confined worker reports to the unconfined session that opened it. `spawn.Close` refuses `force` from the
  sandbox: the checkout it would remove is outside it and the uncommitted work there exists nowhere else. The
  cost is the deliberate one: a confined session cannot delegate to an unconfined one, only to sessions it
  opens (which are confined) or that were already confined. The eight providers
  are untouched by the scoping: every hook and `lich mcp` reads `LICH_TOKEN` from the environment
  (`docs/hooks/`), none reads `runtime.json`. The window's own flows run on the launch token and lose
  nothing. A method that reads a host path it was *handed* would copy anything into reach of the sandbox,
  which is why the attach flow opens the picker inside the backend (`drop.Attach`) instead of taking a path, and why it is not on the allowlist. The private home is writable and vanishes with the session, so a dotfile an agent writes is gone
  next spawn with nothing saying so. On Ubuntu and Debian the kernel may refuse the user namespace outright
  (an AppArmor policy), which surfaces as bubblewrap's own error in the card and no session: `Available` is
  `exec.LookPath` and stays that way, because only a spawn can ask the kernel, so nothing before the card
  can refuse the rung. What answers ahead of time is `lich doctor`, whose `sandbox` check opens one confined
  child and reads a file in the checkout and a file in the home the backend replaces: it is a diagnosis, not
  a gate, and a machine where the probe fails still lets the user turn the sandbox on and watch it fail. `~/.ssh` is not
  mounted at all: a push over ssh from inside a confined session fails unless the project hands over the ssh
  agent (below), and lich's own PR flows run outside the sandbox and are unaffected either way. The distribution's `/etc/ssh/ssh_config.d` drop-ins are replaced by an empty
  directory, because inside the namespace they belong to nobody and ssh refuses to read a config file it
  does not own — so a host whose ssh depends on one of them (a corporate `ProxyCommand`, say) does not have
  it inside the sandbox. The display server's socket *is* mounted, because the agent's own copy and its
  clipboard image paste shell out to `wl-copy` and `xclip` and both fail without it: a confined session can
  therefore read whatever you copy, a password manager's paste included. A host without Wayland gets the
  X11 socket and its cookie instead, the wider of the two — X clients are not isolated from one another —
  and macOS gets neither, its pasteboard being a mach service rather than a socket, so a confined session
  there has no clipboard at all. macOS has no hardware here — its profile is unit-tested and has never run.
- **The display socket hands over whatever the compositor advertises, not only the clipboard**
  (`internal/sandbox`, `displaySockets`). A Wayland socket is one connection to the compositor, and the
  compositor decides what a client on it may do; the sandbox cannot narrow it. On the wlroots family (sway,
  Hyprland, river, labwc and the rest) `wayland-info` run inside a confined session lists
  `zwlr_screencopy_manager_v1` and `ext_image_copy_capture_manager_v1` (capture the screen, any window),
  `zwp_virtual_keyboard_manager_v1` and `zwlr_virtual_pointer_manager_v1` (type and click into windows
  outside the sandbox, a terminal with the user's shell included) and `zwlr_data_control_manager_v1` (read
  and set the clipboard without focus), all measured on one such compositor. KDE's KWin exposes its own
  capture and input protocols to every client too; GNOME's Mutter exposes neither and routes both through
  the portal, which the sandbox's empty runtime directory does not hand over. Which family a host runs is
  therefore the whole answer to "can a confined agent watch my screen and type at my shell", and only a
  compositor that filters clients by security context (`wp_security_context_v1`, which bubblewrap does not
  set up) closes it. The mount stays: without it the agent's copy and image paste fail, and the cost is
  written here rather than hidden behind a sandbox that looks tighter than it is.
- **The two sandbox grants are all-or-nothing** (`internal/store/settings.go`, `internal/sandbox`,
  `internal/terminal/sandbox.go`): a confined session reaches the network as the user only where the project
  turned one of them on, and each is all-or-nothing. The ssh agent is handed over as a socket, so nothing
  private enters the sandbox — but the session signs with **every** identity loaded in that agent, against any
  host it can reach, for as long as it runs. OpenSSH can pin a key to one destination, and only when the key
  is added on the host (`ssh-add -h`); lich is given a socket that is already populated and can only pass it
  on whole. The socket does not travel alone: `~/.ssh/known_hosts` is mounted read-only beside it, because
  without it ssh cannot verify github.com, has no tty to ask on, and fails with "Host key verification failed"
  before the key is ever offered — the grant would hand over the credential and not the push. That file is
  public host keys, never a secret; what a confined session learns from it is the list of machines the user
  connects to. Read-only, so a host the user has never connected to *outside* the sandbox still fails inside
  it and cannot be learned there — blind trust-on-first-use is not a thing to grant an unattended agent. And a
  `known_hosts` symlinked out of a dotfiles repository is dropped like every other link in the home
  (`internal/sandbox`, `mounts.keep`; the card names it from `SkippedLinks`), which takes the whole grant down with it. That is why Settings lists what
  is in the agent, and re-reads the list every time the window regains focus: `ssh-add` is run in a terminal
  outside lich, so the tab back is the frame where a key loaded a moment ago has to already be named by the
  switch that hands it over. The GitHub token is one account's, the project's own (`vcs.account`), and it
  rides in the session's environment: the agent can read it back out of its own environment and spend it on
  anything that account's scopes allow, this repository or not. Both switches say that much in the sentence
  under them — a grant is decided in a settings pane beside a sandbox whose whole promise is that the user's
  credentials are not in there, and a switch read as "let it push with my GitHub key" is read as a smaller
  promise than it makes. Neither grant is keyed by provider — a grant describes what is inside the sandbox,
  not who runs in it — so turning one on turns it on for every provider confined in that project. It is
  resolved once per spawn, so a token gh rotates mid-session goes stale with nothing saying so, and a `gh auth
  token` that fails leaves the session with no token rather than failing the spawn. Both are off by default,
  and both are Linux in practice: the macOS profile denies reads *inside* the home while a launchd agent
  socket and gh's keyring live outside it, so a confined macOS session never lost either and the switches
  change nothing there — they are inert rather than hidden, and there is no macOS hardware here to prove it
  further. Windows has no sandbox backend, so neither switch exists.

## Terminal

- **"Unfold long pastes" copies two providers' fold rules, and nothing tells lich when they move**
  (`native/cmd/lich-native/paste_unfold.go`, `internal/terminal/paste_unfold.go`): the switch is off until turned
  on, and for Claude Code and Kiro CLI it predicts the fold from a rule copied out of one measured version
  (`docs/providers/`, Known limits). Codex, Antigravity, Crush and Cursor CLI fold with a constant and no key that
  unfolds, so they have no switch, and oh-my-pi was not measured. A paste lich thinks folds and Claude
  Code does not lands twice, one it thinks does not stays a chip, and a paste into one of Claude Code's own
  dialogs that does not fold gets the text twice; a paste lich misjudges for Kiro CLI gets a Tab, which in the
  `/` menu picks an entry. The window also unfolds what it writes as a paste itself (a batch of review comments,
  a pull request's or an issue's prompt, dropped and attached file paths), measured against the session's own
  terminal; one written into a session whose terminal the window never opened has no height to measure and lands
  folded. No caller does that today: each writes into the session on screen, or waits for a session it just
  opened to reach its prompt, which only happens after the window started its terminal.
- **A split stage puts every pane on the visible cadence** (`internal/terminal/coalescer.go`,
  `native/cmd/lich-native/terminals.go`, `setVisible`): the coalescer batches a *visible* session's output
  every 8ms and a hidden one's every 250ms, and until the stage could divide, exactly one session per window
  was ever visible — `Service.SetVisible` had one true at a time. A layout of eight makes eight,
  deliberately: a pane nobody demoted is the entire point of opening it. So the window's hot path carries
  as many streams as there are panes, and anything reasoning about that cadence from the constants alone
  will read a number that was true for one terminal.
- **A theme switch reaches only the apps that asked** (`native/gioterm/scheme.go`, `setScheme`): lich answers
  mode 2031 and sends the light or dark report on a switch, only to a terminal whose app turned the mode on. An
  app that reads the background once at boot keeps the old look until it restarts: Codex, Antigravity and Kiro
  CLI do, and Crush reads it not at all.
- **Only zsh, bash and fish get their prompt cleared on a resize** (`internal/shellintegration`,
  `native/gioterm/prompt.go`): a shell session's shell is started with scripts that mark its prompt with
  OSC 133 and ask the terminal to clear it on a resize (`redraw=1`, `redraw=last` for bash, which redraws only
  the last line). sh, PowerShell and a shell started by hand inside a session are unmarked, and a prompt line
  as wide as the terminal (a right prompt) leaves its wrapped head on screen after a narrowing, the way any
  terminal without shell integration does. Agent sessions are untouched: they run no shell rc and draw their
  own screen. The scripts are rewritten under lich's config dir at every start, so two lich builds running at once
  share the newer one's. bash marks where a command's output starts from `PS0`, which it has since 4.4: the bash 3.2 macOS
  ships marks its prompt but not that, which the resize clearing does not need.
- **A session close is a hang-up on Unix and a Ctrl+C on Windows** (`internal/terminal/pty_unix.go`,
  `pty_windows.go`): closing a card signals the agent and gives it `closeGrace` to leave, so its exit path runs —
  hooks, transcripts, whatever it writes on the way out. A ConPTY has no signal to deliver, so Windows sends the
  terminal's own Ctrl+C instead, and that is a weaker ask: an agent whose TUI reads one Ctrl+C as "interrupt the
  turn" and wants a second one to quit — Claude Code does — is still killed when the grace runs out, and nothing
  on screen says so. That the byte arrives at all depends on `heedCtrlC`: a lich started by a service passes an
  inherited "ignore Ctrl+C" to every agent it spawns, and clearing it before the first spawn is what the Windows
  close rests on.
- **The shell-env pty read ends on a printed end marker, not on the child's exit, and Windows never gets one**
  (`internal/terminal/shellenv_unix.go`, `runShellDump`): resolving PATH and friends runs the login shell on a
  pty rather than a pipe so an rc guarded on `[ -t 0 ]`/`tty -s` (nvm's and fnm's own init, among others) loads —
  but neither closing that pty from another goroutine nor `SetReadDeadline` interrupts a read already blocked in
  it (both measured directly against a blocked read: Close returns without error and the read stays parked in
  the kernel regardless, and the deadline is never enforced on this fd). So the read is driven from a goroutine
  free to outlive the call, and the dump is `stty -opost; echo <start>; env -0; echo <end>`: the read returns the moment the end
  marker arrives, which is what lets an rc that backgrounds a job (an `ssh-agent`/`gpg-agent` eval, a prompt
  tool) still hand back the dump instead of paying the full `shellEnvTimeout`. Two edges follow. A shell that
  never prints the end marker (a hung rc, a prompt waiting on input, an
  unanswered privacy prompt) is bounded only by the 5s ceiling, and a dump cut there is discarded whole rather
  than merged half-read. A shell still alive after printing it (a slow `.zlogout`, an rc that `exec`s into
  something holding the pty) also waits out the 5s, dump kept: the read ends on the marker *and* the shell's
  exit, because the marker alone called a shell milliseconds from exiting parked and refused the next
  resolution. And the reader goroutine outlives the call for whatever still holds the pty: the fd,
  the goroutine and the zombie child persist until that holder exits on its own or lich itself does, one leak
  per resolution that hits this edge, not a recurring one.
  lich holds the slave side open until the shell is reaped (`startHoldingTTY`), where `pty.Start` closes it before
  anything reads: at the last close of a slave, XNU gives the master at most 600ms to read what is queued and then
  discards it, so a shell that finished before that close lost its whole dump and still exited 0. With the slave
  held, the shell's exit waits for the read instead. A session's own terminal still starts through `pty.Start`
  (`pty_unix.go`), so on macOS the last output of a command that exits while its reader is stalled can be lost.
  The `-0` is what keeps a value spanning newlines whole, and it holds the dump to an `env` that has it (GNU
  coreutils does): an `env` without it prints its usage, no entry parses, and the session gets
  the launch env with a logged warning, as on any other failed dump.
  The `stty -opost` in front is what keeps the bytes as `env` printed them: under ONLCR a macOS pty sends a `"\n"`
  that meets a full output queue as `"\r\r\n"`, which no undo tells from a value's own `"\r\n"`. A shell that
  skips the stty (a fake one in a test, a broken PATH) is caught by its sentinel line still ending in `"\r\n"`, and
  its dump falls back to undoing every `"\r\n"`, the one path where a value's own `"\r"` is lost.
  And **Windows gets none of this**: `SHELL` is normally unset there, so `ResolveShellEnv` returns before
  `shellenv_windows.go`'s pipe-based `runShellDump` ever runs — but on a machine where the user sets it anyway
  (Git Bash, a POSIX-ish shell reached through PATH), that path still runs over a pipe, so an rc guarded the
  same way is skipped there, with no ConPTY wired in to close the gap.
- **A session's cwd readout names the host it cannot see into, and only Unix has one to name**
  (`internal/terminal/cwd.go`, `cwd_unix.go`, `cwd_windows.go`): the directory is polled off the terminal's
  foreground process group, and a foreground job that is itself hosting the shell somewhere else (tmux, ssh, a
  container) has a directory of its own that is readable and wrong. The unix readers match that job's comm
  against `shellHosts` and publish the host with no path, so the card, its tooltip and the footer draw
  `cwd unknown · inside tmux` rather than a real local directory nobody is standing in. Windows has no
  foreground process group to read a comm from and so has no host to report: a session hosted elsewhere there
  goes on naming a local path that is not where the user is typing, with nothing on screen saying so. There is
  no Windows hardware here to build the replacement against.
- **A terminal is rebuilt from a 2MB replay ring** (`internal/terminal/replay.go`,
  `native/cmd/lich-native/terminals.go`): the window builds a session's terminal from the backend's ring when it is
  first shown, and again after it reconnects. Scrollback past the ring is gone, not paged. The modes set in bytes
  that have left it survive: `internal/terminal/modestate.go` reads each evicted byte and the replay opens with the
  state at the ring head (DEC private modes with their XTSAVE values and DECSTR's reset, kitty keyboard stacks,
  modifyOtherKeys, each screen's cursor style with its blink, OSC 4/10/11/12 colors and the same colors through OSC
  21), then the sequence the head cut in two. What it does not track is lost the old way: the screen's contents
  under an alternate screen still active (the primary screen starts blank), the cursor position, the title, scroll
  margins (libghostty resets them on a resize, which the bytes do not show) and charsets (it restores them with the
  saved cursor), and a sequence the head cuts that cannot be replayed from its middle, which is skipped: an OSC
  longer than 8 KB (an OSC 52 copy) or a DCS or APC string (a kitty image chunk). A service's output (`lich service`, `read_service_output`, the console of a stopped one) is
  the tail alone, with no preamble: it is read as text.
- **Images are Kitty graphics sent in the stream, and only placed ones** (`native/gioterm/kitty.go`): a terminal
  takes images sent inline (`t=d`), PNG or raw pixels, up to `imageStorageLimit` (64 MB decoded per terminal;
  Kitty's own default is 320 MB). The file, temporary file and shared memory media stay off: honoring them would
  let any program on the PTY have the window read a path of its choosing. Sixel and the iTerm2 protocol are not
  implemented, and neither are Unicode placeholders (`U=1`, the form tmux passthrough needs), so a program that
  only speaks those draws its text fallback. The row renderer composes a row's text and backgrounds in one image,
  so a placement between the backgrounds and the text (`z` from `INT32_MIN/2` to `-1`) draws under a colored
  cell's background as well, the same as one below the backgrounds. Images live in the window's terminal, not in
  the replay ring: a terminal rebuilt from the ring gets back the images whose bytes are still in it, which a
  program that repaints (a TUI) recovers from and an image printed once at a shell prompt does not.
- **A PNG is decoded with the terminal locked** (`native/gioterm/kitty.go`): libghostty calls the decoder from
  inside `ghostty_terminal_vt_write`, so `goDecodePng` runs under `Terminal.mu`, and the frame waits for that lock
  in `Update`. One 1080p PNG holds it about 20 ms, a dropped frame for the whole window. Releasing the lock inside
  the callback would let the frame into libghostty mid-write. The two ways out, if a slow window is ever reported:
  decode ahead in `Write` (parse the Kitty APC chunks, `o=z` included, and hand the callback a cached result), or
  let the frame skip a locked terminal and redraw its last snapshot, which every frame-side call that takes
  `Terminal.mu` would need too.
- **One socket carries every session's output** (`internal/terminal/writequeue.go`): the per-session outbox
  decouples the *producers*, never the wire. A window that stops reading stalls the connection's single writer,
  so after `wsWriteTimeout` (5s) every session's output switches to the `/events` bridge at once. That is a
  second socket, and the window reads the two independently: a frame that fell back can land ahead of one still
  sitting in the stalled connection's buffer, so output is never dropped but its order across that switch is not
  guaranteed. Until then the queue holds `writeQueueDepth` frames for the whole app, and two things still wait on
  it across sessions: a push that finds it full, and the flush a session runs before its exit banner so the banner
  cannot overtake its own last bytes.
- **An emoji sequence is only as whole as the emoji font's ligatures** (`native/glyphs/cluster.go`, `cluster`): the
  terminal gives a ZWJ sequence or a flag one two-column cell whatever the font holds, and draws the one glyph
  shaping turns it into. A sequence the font has no ligature for draws its first glyph only, the rest of it still
  in the cell and in what a copy returns. Windows always hits this for flags: Segoe UI Emoji has no flag glyphs, so
  a regional-indicator pair draws its first letter alone. The renderers differ where it shows: a stack of combining
  marks taller than a row is cut at its row on `rows`, the default, and paints over the rows beside it on `atlas`
  and `paths`; `paths` leaves the font to Gio's shaper, so an emoji asked for with VS16 draws monochrome and a keycap
  draws as its plain digit.

## Services

- **A service is up exactly as long as its command runs** (`internal/services`, `internal/terminal/service.go`):
  there is no shell behind it and no supervisor. A command that detaches (`docker compose up -d`, a trailing
  `&`, a tool that daemonizes) exits 0 at once and the service shows stopped while its work carries on, and a
  service that fails stays failed until someone presses Start. Stop types Ctrl+C at the PTY, so a command that
  ignores it stays stopping until Force stop. Force stop and quitting lich end the process lich started
  (SIGTERM, then SIGKILL past the PTY's grace), not what it handed off to: a container `docker compose up`
  started survives the kill of that command.
- **A service's command loads no rc file, except under fish** (`serviceArgs`): `$SHELL -c` on Linux and macOS,
  PowerShell `-NoProfile` on Windows, so an alias, a function or a `PATH` entry from the user's rc is not there.
  fish reads `config.fish` even for `-c`, so the same line can work there and nowhere else.
- **A service lives as long as its project's tab** (`services.ProjectChanged`, `main.go`): closing the tab asks
  its services to stop and kills what is still up after 10 seconds, without asking first, and reopening the
  project starts only the ones saved to start with lich; one started by hand stays down. Closing the window
  stops nothing. Quitting lich stops everything the same way, and the next launch starts only the services saved
  to start with lich in the projects it opens with. After an in-place restart nothing comes up until the outgoing
  lich has finished stopping its services, up to its 10 second grace, or a command holding a port would lose it to
  its own second copy. Home's services, edited from Settings › Services in Global, run for as long as lich does,
  since Home has no tab to close.
- **What a stopped service printed is kept in memory only** (`services.Output`): the tail of its last run, as
  long as a session's replay, until it starts again or lich exits. After a restart of lich a service that has
  not run yet has no output to show.
- **The tray names at most eight running services, and eight sessions per group** (`internal/tray`,
  `serviceSlots`, `sessionSlots`): the menu is built once and its entries shown and hidden, so past eight the
  services' count says how many run, a "more" line counts the sessions past the slots, and the window lists
  them all. The menu and the icon's badge are read every five seconds, not on each report, so a badge can be
  that late. A session sorts into Needs you or Working by the state its provider's hooks report, the one its
  card draws: a provider that reports none for a turn (Crush below 0.99.0 reports no `busy`) counts as idle there too. A
  finished turn leaves Needs you only once its card is read in the window. The badge's dot is drawn in the
  window's dark-theme tones whatever the bar's colour. The tray's host draws the menu at its own width and cuts a long
  line there, and a menu entry has no tooltip on Linux (dbusmenu carries none) or Windows: the full lines go
  in the icon's tooltip instead, which a host may show cut, on one line, or not at all. Only macOS gives each
  entry a tooltip of its own. The macOS menu-bar entries were never run on a Mac: they compile, and the logic they share with
  Linux and Windows is tested.
- **On Windows, Stop is Ctrl+C through ConPTY** (`InterruptService`): it reaches the console's processes as
  `CTRL_C_EVENT`, which a process that left the console or turned the event off never sees. Not measured: the
  service tests spawn real PTYs and run on Linux and macOS only.

## Remote servers

- **A server must run Linux, and the computer connecting to it Linux or macOS** (`internal/servers`): the probe
  refuses any other `uname -s`, and a processor other than x86_64 or arm64. A connection rides one ssh master
  (`ControlMaster`), which the OpenSSH that ships with Windows does not have, so a Windows lich refuses to connect
  (`askpass_windows.go`), and the window shows Add server disabled there (`servers_windows.go`). The suite drives a fake `ssh` and a fake server directory; the real thing was run only
  against OpenSSH 10.6 on the same machine, key and host-key question, never a password.
- **lich installs itself on the server, and the fallback has limits** (`install`, `source`): it goes to
  `~/.local/share/lich/bin/lich`, no sudo, unless the lich on the server's `PATH` already is this version. A
  local lich built for linux and the server's processor uploads its own binary. Any other one downloads its
  release's archive, checks it against the release's `checksums.txt` and uploads that, which the server unpacks
  with `tar --zstd`: a server without zstd fails there. Releases ship linux/amd64 only, so an arm64 server is
  reachable only from a linux/arm64 lich, and a development build installs nothing but itself.
- **Connecting never ends sessions; updating the server's lich does** (`outdated`, `update`): lich on the server
  runs the same version as the one connecting. A lich of another version running there with no session is quit
  and replaced on connect. One running sessions, or one that cannot say (`lich sessions --json` fails), stops the
  connect at `outdated`, with its version and how many sessions it runs, and only Update replaces it, ending them.
  After the local lich updates, every server running sessions stops there until Update, and a lich replaced on
  the server under a live connection ends that connection at `outdated` instead of reconnecting.
- **Stop ends lich on the server and every session it runs** (`stop`), whatever version it is: it signs in when
  nothing is connected and installs nothing. Disconnect, Delete, closing the window and quitting the local
  lich end the tunnel and leave the server's lich and sessions running. A local lich that crashes leaves its ssh
  masters running until they lose the server.
- **A password is asked again on every dial and kept nowhere** (`ask`): ssh runs `lich ssh-askpass`, which puts
  the question to the window and hands the answer straight back to ssh. A reconnect after a drop dials again, so
  a server signed into with a password asks it again; a question nobody answers within two minutes fails the
  dial, and only one question per server is open at a time. The question reaches only a backend that started
  that ssh (a key in its environment), not any process holding the token.
- **The server's lich takes the pinned port when it is free** (`singleton.DefaultPort`, 47821, on the server's
  loopback): a lich started with `--no-window` finds the port held by another user's lich and binds a free
  one instead (`singleton.ServerPort`), which its runtime file records and the window reads. It stays on
  47821 while it is free, and follows the same user's own running lich to the port that one recorded, whose
  duplicate launch the bind settles. A restart successor takes the recorded port without probing, so it waits
  for its predecessor on that port instead of drifting. The port is chosen at start, so a port another program
  takes in between still fails the start.
- **A dropped connection is redialed until it comes back or is disconnected** (`supervise`): ssh exiting, or the
  server's lich not answering a ping every five seconds, starts a reconnect spaced from one second to thirty; a
  lich that hangs without dying keeps it reconnecting. The local port is kept when it is still free.
- **lich connects again on start every server it left connected** (`Reconnect`, the `reconnect` column): the
  window holds a server while the backend says it is ready, and a server reached once stays marked until
  Disconnect or Stop, which closing the window or quitting lich are not. So a server whose tabs were all closed
  without Disconnect is still connected on start, one signed into with a password asks it again as lich starts,
  and one that fails there shows Failed in Settings › Servers rather than a toast.
- **A server's session gets copies of this computer's files, and what opens here is off**
  (`native/cmd/lich-native`: `resolveDrop`, `serverImageKey`, `attachHere`, `hereOnly`): a file dropped on
  it, picked with attach or pasted as an image goes to the server's `/drop` and the session gets the copy's
  path there, sandbox or not; a folder cannot go, nor a file over 32 MB. The image key (Ctrl+V, Alt+V on
  Windows) in its terminal is lich's: the agent there would read the server's clipboard, so lich reads this
  one and pastes the copy's path, and sends the key on when there is no image or the session is a shell.
  The editor and file manager of Open in, Show in file manager, Show in folder, Open in default app and a
  download's folder are dead or absent for a server's project, since they would run here on a path that only
  exists there. Its files get no language server either: one would run on this computer. Vim mode is left as it
  is: this computer's Neovim edits the text, under a buffer name that is no path here, so a language server
  your Neovim config starts for it finds nothing. A Ctrl+click on a `file://` link in a server's terminal is
  followed as a path on that server (`serverFileLink`), as a printed path:line is, whatever host the link
  names: tools there print the server's own hostname in it. A relocate whose folder is gone asks in
  Open folder on the server (`project.RelocateTo`), the server having no display for a picker.
- **A tab closed while its server is out of reach only closes here** (`native/cmd/lich-native/closed_here.go`):
  a server's tab leaves on the click, before the server answers, since a call over an ssh forward that died
  hangs until ssh gives up. While the window shows the server reconnecting nothing is sent, and a close that
  fails on the way is not retried: the project stays open on the server, sessions running, since a close
  delivered later would end sessions nobody confirmed ending. The window keeps it closed in the local `window.closedHere` setting through
  reconnects and restarts and offers it first in Recent projects, which reopens it. A lich connected to the same
  server from another computer still shows it, and once the server itself closes the project the entry is let go.
  A session card on a server is kept closed from the click in the same setting, and its close is sent when the
  window can reach the server and again at every attach until the server has it (`deliverClosedCards`), with the
  terminal's; no confirmation is asked, as for any card. The entry goes as soon as the server has the close,
  before the terminal's wait. Undo before a send only drops the entry and puts the card back; during a send it
  waits for the outcome (the server's row is closed, so `ReopenSession` brings it back, and a refusal drops the
  entry); after one it reopens the row. The send and the Undo are decided under the model's lock. An entry the
  server stops listing is let go.
- **A server's project has no profile to pick** (`native/cmd/lich-native/sidebar_account.go`): the sidebar's
  account line of a project on a server reads the plan of the login on that server, for every provider alike,
  and the profiles it would switch between are this machine's, so on a server it offers none.
- **A server's scope in Settings edits that lich, and only its machine pages** (`settings_machine.go`): the scope
  selector lists reachable servers and keeps the selected server during an outage. Its Global and its projects
  cannot be edited until it returns, even if a project tab disappears. Removing the saved server opens Servers.
  A server's scope reads and writes its own Global there:
  Providers with their profiles and sign-in, Subagents, Skills, MCP servers, Plugins, Sandbox and Version control,
  read from that server's own provider and profile books (`server_machine.go`). General, Hotkeys, Appearance,
  Editor, Chat, Services, Extensions, Servers, Updates and Help exist only in this computer's Global, so a
  server's prompt language is its own lich's default and nothing in the window sets it. A remote project's scope
  writes to its server. A write goes to the scope it was asked in (`settings_write.go`), which names its machine:
  a picker, a question or a run of moves left open while the scope changes ends there or fails with a toast, never
  in the scope on screen, and a question closes with its scope. An answer for a project closed meanwhile is not
  kept for when it reopens. There, a provider's binary has no Browse and a profile no Choose image (the file dialog
  browses this computer), and a profile shows no plan, since a plan reading names no machine.
- **Signing in on a server runs where no browser opens** (`serverLoginLine`, `openLoginTerminal`): Claude Code
  signs in from the dialog, its address opened on this computer and the code pasted back, and Codex from the
  dialog with its device flow, `--device-auth` everywhere (its other login waits for a callback on the CLI's
  localhost:1455). Every other login is
  typed into a shell card on the server, which needs one of its projects open (the dialog says so otherwise):
  Kiro CLI with
  `--use-device-flow`, Cursor CLI with `NO_OPEN_BROWSER=1`, which prints the address and waits. oh-my-pi and
  opencode open their own picker of providers, and one whose sign-in page returns to localhost cannot finish
  there. Crush has no sign-in in lich; it asks on its first run, in the session's terminal on
  the server, which was not tried. Antigravity signs in via `agy acp --login` in a terminal card. Measured with no browser on Linux, never signed in to the end: codex-cli
  0.170.0 prints `https://auth.openai.com/codex/device` and a code, cursor-agent a cursor.com address and a code,
  kiro-cli a code.
- **The Add dialog's suggestions are read from `~/.ssh/config` by hand** (`sshHosts`): plain `Host` names, with
  the first `User` and `HostName` under them, `Include` followed. Patterns, `Match` blocks and what `ssh -G`
  would resolve are left out.

## Extensions

- **An extension runs unsandboxed, as the user, and placing its directory is the only consent** (`internal/extensions`):
  every directory under `<config dir>/lich/extensions` (`extensions-dev` under `LICH_DEV`) with a valid manifest is
  started when the backend boots. There is no prompt and no signature, the manifest's permissions bound only what
  it asks lich for (below), and the sandbox of `internal/sandbox` does not apply, so an extension can read and do
  whatever the user can. The
  directory is read once per launch: an extension added by hand takes a restart of lich, while one installed or
  removed through `extensions.CommitInstall` and `extensions.Remove` is started or stopped at once.
- **Installing runs code from the internet as the user, vouched for only by its own release**
  (`internal/extensions/install.go`): the archive is checked against the `checksums.txt` the same release carries,
  which proves the download arrived whole, not who built it or what it does. Whoever controls the repository
  controls what runs. Only `https://github.com/<owner>/<repo>` is accepted, only its latest release that is neither
  a draft nor a pre-release (the catalog's tag, for a repository it lists), only the archive named for this OS and
  architecture (`docs/extensions.md`), and only
  public repositories: the GitHub API is read without a token, so its unauthenticated rate limit applies. An update
  is the same download under the same checks, offered when the latest release's tag is a later
  `MAJOR.MINOR.PATCH` version than the one installed (`internal/extensions/update.go`): an extension whose tags are
  not versions is never offered one. lich looks at start and every six hours (`updateCheckEvery`), one
  request per extension the catalog does not list (a listed one is compared with the catalog's `version`), and
  never updates on its own. An extension installed from a folder or placed by hand has
  no release, so no update: remove it and install it again. A prepared install waits in an `.installing-*` directory
  that discovery skips until its confirmation is answered, for at most 15 minutes (`internal/extensions/staged.go`,
  `stagedTTL`): a person who takes longer gets an error naming the expired install and starts again. A download
  lich is killed in the middle of stays on disk until lich next starts, which deletes every `.installing-*`
  directory. Remove deletes the directory, or only the
  link when it is a symlink, and what the extension wrote elsewhere stays.
- **Listed in the catalog is not reviewed** (`internal/extensions/catalog.go`): a listing says the release passed
  `lich extension check` and a maintainer approved the repository once. Nobody reads its code, and the binary runs
  unsandboxed as the user like any other. The sha256 the catalog recorded stops an archive replaced after the
  catalog saw it, not a malicious new release: the author's next release is picked up by the same checks and no
  person.
- **A catalog lich cannot read is no catalog** (`internal/extensions/catalog.go`): `catalog.json` is read at start,
  on the six-hour update tick and before an install or update while none is held, at most 4 MiB
  (`maxCatalogBytes`), with `If-None-Match`. A failed read, a body that is not a catalog and a `formatVersion`
  newer than `extension.CatalogFormat` are logged and keep the last good copy; with none, a listed repository
  installs and updates as an unlisted one does, from GitHub's latest release checked against its `checksums.txt`
  only. The copy lives in memory, so each launch starts with none.
- **Revocation reaches only a lich that reads the catalog, and matches by repository URL**
  (`internal/extensions/catalog.go`, `revoke`): at the next read, an installed extension whose recorded source URL
  equals a `revoked` repository, case aside, is stopped, marked in its `.lich-source.json` so it stays stopped
  across restarts with no catalog, and listed invalid with the reason. `repoId` is not compared, since an install
  records no id. What escapes: a lich that never reads the catalog (offline, blocked, or older than it); an
  extension installed from a folder or placed by hand, which records no repository; one installed under a URL
  the repository was renamed or transferred away from, which GitHub redirects but no longer matches; and the
  extension itself, which runs as the user and can rewrite its own record. Remove still works and keeps the data,
  and the mark goes with the directory, so installing the repository again is refused only while the catalog in
  memory names it.
- **An extension's data directory outlives it, and nothing bounds its size** (`internal/extensions`):
  `<config dir>/lich/extension-data/<id>` is created before each start and handed over in `LICH_EXTENSION_DATA`.
  Remove keeps it, so a reinstall of the same id finds it, and so does any other extension later installed under
  that id. It goes only through `extensions.DeleteData`, which the remove confirmation calls when its box is
  ticked, and which refuses an installed id; data left behind by an extension removed without the box stays on
  disk until it is deleted by hand. lich does not limit how much an extension writes there.
- **Installing from a folder copies it once, and refuses links** (`internal/extensions/installdir.go`): the picked
  folder is copied under the same bounds as an archive (1 GiB, 1000 entries) and validated as discovery does. A
  symlink anywhere in it, the folder itself included, fails the install rather than being followed. The copy is
  what runs: editing the folder afterwards changes nothing until the extension is removed and installed again,
  so to develop in place symlink the folder into the extensions directory instead. Its source is the folder's
  path, with no release, and nothing checks who wrote what is in it.
- **What an extension writes is input** (`internal/extensions/inbound.go`): a line over 3 MiB, JSON nested over 512
  levels, a tree over 5000 nodes or 64 deep, a kind that only travels from lich to the extension, and
  `openExternal` with anything but an http or https URL are refused and written to lich's log, and the process
  goes on. Its log is budgeted at 100 lines a minute each for stderr and for refusals, so past that a refusal
  leaves no trace beyond the count of lines dropped. That count reaches the extension only with its next
  `refused`, so one that goes quiet after a burst never hears it. The surface a `render` names is not checked
  against the manifest.
- **lich translates only an extension's name and surface titles** (`internal/extensions/locales.go`,
  `extension/i18n`): it reads them from the extension's own catalogs (`locales/<tag>/extension.json`), falling
  back to English and then to the manifest. Toasts and every string in a tree are the extension's to translate:
  lich hands it the language (`LICH_LANGUAGE` at start, `language` on each change and start, and in
  `surface.opened`) and the `extension/i18n` package, and never looks a tree's text up itself. `LICH_LANGUAGE`
  is the backend's best guess: with no language chosen it reads the environment's locale, which macOS and
  Windows leave out, so there an extension starts in English until a window attaches and sends `language`. A
  plural `manifest.name` or title is ignored.
- **An extension with `sessions:write` drives the person's sessions, and the install is the only consent**
  (`internal/extensions/calls.go`): it can open a session in any open project or directory path, on any provider,
  in a new or existing worktree, and type any prompt into any live session, as `open_session` and
  `send_to_session` do for an agent. The install confirmation lists every permission the staged manifest declares,
  this one in the wait tone, and lich asks nothing past it: there is no per-call prompt and no way to grant part of
  the list. The lines are lich's words for a permission name, so they say what the call can reach, not what the
  extension says it does with it. The permissions bound only the calls: the process itself is
  unsandboxed. Every provider is reached exactly as those MCP tools reach it, with their gaps (the Provider support
  table: a session whose provider reports no state lists an empty state and sends no `session.status`).
- **A session an extension opens has no origin on its card** (`internal/extensions/methods.go`):
  lich records who asked only as the origin session of a new session, and an extension is none, so nothing on the
  card or the row says which extension opened it.
- **An extension collects a pending send only by its ticket, and only its own** (`internal/extensions/methods.go`):
  a send from no session goes to no inbox and no note announces its answer, so `sessions.answer` with the ticket
  is the one way to it, each wait at most 90 seconds. The relay redeems a ticket for any caller, so the extension
  layer keeps the tickets each extension's `sessions.send` and `sessions.open` returned `pending` and refuses any
  other; an extension cannot read another's answers, nor a session's, by guessing a ticket. A ticket is spent
  once its outcome is not `pending`. The tickets are kept in memory: a lich restart forgets them, and the relay
  with them.
- **An extension with `services:write` runs the commands a project saved, and `services:read` reads what they
  print** (`internal/extensions/methods_services.go`): it starts, stops and restarts any saved service of any
  open project, as the service tools do for an agent, but cannot create, edit or delete one. A console read may
  carry tokens a dev server prints. `service.status` fires per service whose state changed between two
  services events; a service lich has not listed before fires only when it is not stopped, and one deleted
  fires nothing.
- **`git.status` reads git on each call, and counts against the upstream without fetching**
  (`internal/extensions/methods_window.go`): the window keeps the git state it shows in its own process, so the
  backend has no store to answer from and runs the reads a card runs (`project.Diff`, `project.BaseStatus`),
  plus `project.UpstreamCounts`. Ahead and behind come from the refs on disk, as `git status` counts them, so
  they are as fresh as the last fetch. `git.pullRequest` reads the branch watch's store and makes one `gh` call
  only for a checkout the watch never read, which it does not then start following; a repository with no
  remote answers no pull request without one.
- **An extension's notifications obey no notification setting, only a bound** (`internal/extensions/methods_window.go`):
  `notify` goes through `system.Notify`, the path lich's backend raises its own on (a schedule forfeited). lich's
  two notification settings are about sessions (one needing input, one finishing a turn), so neither applies,
  and the window's focus does not either: the notification goes up while the person is in lich. Each extension
  raises at most 3 a minute (`maxNotifications`), the bound kept across its restarts; the rest are refused with
  an error. There is no click action, and a call that returns fine says only that the notification was handed
  off: on a Linux desktop with no notification server it still returns without error and nothing shows (measured
  on a rig with no session bus).
- **An extension with `window` acts on screen in a session's name** (`internal/extensions/methods_window.go`):
  `window.showCode` opens any file of a live session's checkout in the dock and `window.openURL` loads any http
  or https page in a session's browser, both as the session's own tools do, and the person sees them as that
  session's. Both need a window attached to `/events`, and refuse otherwise. `window.openURL` takes neither a
  local file nor the artifact folder, which `browser_open` serves, and drives no page past the load.
- **Calls are bounded per extension, not across them** (`internal/extensions/calls.go`): 8 running at once, the
  ninth refused, each cut at 2 minutes, which is also where a `sessions.open` slower than that ends while the
  session it was opening may still appear. A result or event the extension does not read in time, past the 64
  lines its stdin queue holds, is dropped and logged.
- **A message sent while no window is attached is dropped** (`internal/events`): an extension's lines ride
  `/events` like every event, with no queue and no replay, and the extension is not told. A window that attaches
  later sees nothing until the extension renders again, and no footer text until the extension answers the
  `context` that window sends it. One slow window stalls that extension's stdout rather than
  queueing, and a write stalled past 5 seconds drops the `/events` socket for every session.
- **A dock or panel surface tells its extension the active session, with no permission**
  (`native/cmd/lich-native/extension_places.go`, `activeContext`): an extension with one hears `context`, the
  session's id, its project's and its checkout's path, on every switch of the active session, whether the surface
  is open or not, though it may list no `sessions:read`. That is what the surface is drawn for.
- **A dock or panel surface's footer texts and trees live in the window, by checkout**
  (`native/cmd/lich-native/extension_store.go`): a footer text is kept only for a checkout `context` named, and
  goes when the extension fails, is removed, or the window restarts. A tree drawn for another checkout than the
  active one shows a placeholder, and an extension that never draws one for the new checkout leaves it there.
- **The dock is never narrower than its tabs** (`native/cmd/lich-native/dock.go`, `fitTabs`): each extension with a
  dock surface adds an icon button, 28px and a 2px gap, to the dock's header, so from the third extension on the
  dock cannot be dragged down to its narrowest and the terminal beside it loses the columns. The title is in the
  tooltip, and beside the icon while the tab is open.
- **The button that brings the dock over a narrow window lives in a header** (`dock_peek.go`, `dockOffer`): a plain
  terminal and a screen with no session have none, so there a dock off the stage comes only by the window's edge,
  the hotkey or a tab opened from elsewhere.
- **`render` is coalesced, at 30 a second per surface** (`internal/extensions/throttle.go`): the first goes out at
  once, and while the interval has not passed only the newest is kept and sent when it ends, so a loop of renders
  costs the window a frame rate and the newest tree always arrives. The older ones in between never reach the
  window. A surface the manifest does not list shares one gate with every other such surface, so naming a new
  surface each time is no way around the limit, and of those only the newest render arrives. Other kinds (toasts,
  `openExternal`, clipboard) are not limited: a loop of those still reaches the window line by line, and a process
  that exits drops the render it had pending.
- **Restart is the way back from failed** (`Service.Restart`, `extensions.Restart`): it stops a running extension
  as lich stops it on exit, starts it again and starts its crash count over.
- **Any exit lich did not ask for counts as a crash** (`internal/extensions/supervise.go`), a clean exit 0 included.
  It restarts after 1 second, doubling, capped at 30, and lich gives up after 5 crashes in a row, each within 30
  seconds of its start: the extension shows failed until lich launches again. A file that cannot be executed at
  all fails at once, with no retries.
- **Stopping gives an extension 3 seconds after stdin closes** (`internal/extensions/supervise.go`, `tree_*.go`):
  then its process group (Unix) or job object (Windows) is killed, and what it started goes too as soon as the
  extension itself is gone. A process that moves to a group of its own, or on Windows one started on the
  extension's behalf by another process or in the instant before lich puts the extension in its job, is not
  reached. If lich itself is killed on Linux or macOS, stdin ending is the only signal an extension gets and
  nothing it started is killed. During an in-place restart the outgoing lich stops its extensions while its
  successor starts them, so two copies can overlap for up to that grace.

## Window, sidebar and settings

- **A role given back finds its home by name, not by who had it** (`internal/bots/home.go`, `pickHome`). Removing a
  role forgets which folder was the session's, so the role given back takes the first name no bot holds: with two
  removed bots of one name (`merlin`, `merlin-2`), either session gets `merlin`. A bot being born (`bots.SetUp`,
  `create_bot`) takes no folder that is on disk, so their left-over folders pile up until you delete them.

- **A bot template is text from the network that becomes a bot's instructions** (`internal/bots/catalog.go`).
  lich checks its shape and sizes and refuses characters the screen would not show; it cannot check what the words
  ask for. What guards that is the review of `lichdotdev/bots` and the person reading the instructions and each
  prompt before Create. The last good copy is held in memory only, so a lich started offline has no catalog. Making
  the bot is several calls (the session, `bots.SetUp`, one `bots.SaveRoutine` each): a refused routine is named in
  a toast and left out. The check before Create (`bots.CheckEvents`) is one look at the forge and holds no Create.

- **The Code tab's Text list is a read of one moment** (`native/cmd/lich-native/dock_search_pages.go`,
  `internal/project/search.go`). It is read again on a change of the tree only while nobody has scrolled it, and
  its pages are asked for by place, so a file written meanwhile can leave the count a few lines off the list until
  the next query. Every first page reads the whole tree to count, about 150ms over 35 MB; nothing is indexed. A
  server from before pages answers its first 500 lines, and the tab says so.
- **A field that takes the focus on its own must ask `OverlayCount.Modal` first** (`native/ui/dialog.go`): Gio
  has no focus scope, so a dialog holds the keys only while nothing under it asks for them. A `FocusCmd` run
  every frame, or on news from outside (a page's prompt), that skips the question types under the next dialog.
  A dialog also cannot know what was focused before it: the terminal and the chat's composer take the keys back
  on their own, any other field does not.
- **What is on top is what was laid out last** (`OverlayCount.OnTop`): a dialog, or a screen over the window that
  called `Hold` as the Welcome does, reads Escape only when nothing was laid out after it. A dialog a shortcut
  opens from a place `main.go` lays out earlier is drawn under the one already up, and waits its turn for Escape
  while its field may hold the keyboard. A screen that covers the window without calling `Hold` leaves the keys
  to whatever is under it.
- **A channel's unread line is the window's memory** (`native/cmd/lich-native/channel_news.go`): it is read off the
  channel's mark and lasts until the person leaves or sends there, so a restart loses it once
  the channel was marked read. A channel never opened has no mark, and reads back page by page to its first
  message; Latest gives that up. A window that never hears a focus event marks nothing read.
- **The keyboard's ring is drawn over everything that is not deferred after it** (`native/ui/focus.go`): deferring is
  what keeps a list or a bar from cutting it, so a control behind a dialog that takes the focus is ringed over
  the dialog. Only a `Clickable`, a `Toggle` and an `Enum` option are ringed: a
  control that lays its own focus out gets none.
- **An error toast with no ID of its own is the same failure when its title is** (`native/ui/toast.go`,
  `failure`): two actions that fail under one generic title would replace each other, so a call site whose title
  does not name what failed gives the toast an `ID`, as `bots.failed` and `chat.view.failed` do with the backend's
  words.
- **A new shortcut on the session has to choose under a full screen** (`native/cmd/lich-native/hotkeys_dispatch.go`,
  `unseenHotkeys`): one that acts on the session where it stands is listed there, or it acts on what nobody sees;
  one that leads to a session calls `leaveFullScreen`. Nothing fails when it does neither.
- **Pinned project tabs are a window preference, not a close lock** (`native/cmd/lich-native/projects.go`,
  `pinnedProjectsKey`): the global setting keeps project ids even while their tabs are closed, so reopening one
  brings it back to the pinned group. The tab's × is hidden, but Close project in its right-click menu and
  `close_project` still close it.
- **A frame is drawn in part only with `GIO_DAMAGE=on`, and only on OpenGL 3 or OpenGL ES 3 and up**
  (`lichdotdev/gio`, `gpu/damage.go`): with it, the window diffs a frame's draw operations against the last
  frame's, redraws only the rectangles that changed into an sRGB framebuffer the renderer keeps, and blits that
  whole to the back buffer before a plain full swap, which is what keeps a spinning ring from repainting the
  window 24 times a second. It no longer reads the buffer age, so a driver misreporting it cannot show stale
  pixels. It costs width x height x 4 bytes of texture and is opt-in because frames with stencilled paths can
  differ from the same frame drawn whole by one level per channel, as whole frames already differ from each other
  with their paths at other atlas positions. Off, on other backends, on js, and on a frame with a translucent
  clear, every frame is drawn whole even when opted in. The diff sees operations, not pixels: a path is told apart by its
  content hash and transform, an image by its handle, so an image mutated in place behind the same `ImageOp` is
  not seen as a change (`gioterm` makes a new one per changed row).
- **The Bots list orders by the status a bot reports** (`internal/bots/bots.go`, `noteActive`; `store.TouchBot`):
  a bot moves up when its chat, a channel seat or a routine session of it changes state, so one on an agent that
  reports none (Crush below 0.99.0) never moves, and the work of the sessions it opened does not move it. A bot or
  channel from before the column has no time until it is used, so those stand by name at the foot. A new channel
  sorts by when it was created.
- **Next waiting session reaches a session with a row, so not a channel seat or a routine session**
  (`native/cmd/lich-native/hotkeys_dispatch.go`, `waitingTarget`). Their wait dots Bots on the rail
  (`listMarks`), and the channel or the bot is where it is answered.
- **A bot-opened session is listed under the nearest bot up its origin chain** (`botOwners`,
  `native/cmd/lich-native/sidebar_lists.go`), past a closed opener by the `git_bot` its row carries. A session
  with neither (opened in the window under one since closed) is in Sessions, and so is everything a closed bot
  opened, since there is no row to stand under. The stored order and folder of such a session are untouched.
- **A closed card outlives its session by 180ms** (`native/cmd/lich-native/sidebar_closing.go`, `exitDuration`):
  the card animates out, so the closed session is held and drawn for the length of that exit. For those frames
  the sidebar draws a card for a session the state no longer holds, and anything counting or measuring cards
  sees one card too many.
- **A child sits with the session that opened it, not with its checkout** (`native/cmd/lich-native/sidebar_tree.go`):
  the sidebar's tree is read off `OriginSessionID`, so a session opened from another hangs from it in the
  mother's block even when it runs in another worktree, under a row for that worktree inside the mother's
  group; that worktree's own block does not list it. Each generation hangs a level deeper, so a deep tree
  cuts its titles short at the sidebar's default width. A child whose mother closed, or lives in another
  project, is a root again. A child pinned or filed in a folder on its own leaves the tree for that block.
  How rich the tree is depends on the provider: only Claude Code, Codex and opencode fork, a subagent card
  exists only on Claude Code with lich-plugin, and `open_session` reaches the providers with lich's MCP. A mother's fold is stored per session (`lich.sidebar.collapsed.__session__:<id>`)
  and stays stored after the session closes. The Bots list folds nothing and reads none of them, so a fold stored
  for a bot's session comes back only if that session ever moves to Sessions.
- **A checkout row reads the facts of its path, not of the sessions under it** (`checkoutFactsOf`,
  `native/cmd/lich-native/sidebar_blocks.go`): the row shows the branch, pull request and changes of the
  checkout's own path, which the git reader polls only while some session shows it. A checkout every
  session under it left with `cd` shows nothing until one comes back. A checkout with no open session has no
  row: the window learns of checkouts only through sessions. Inside a folder or the pinned block, the checkouts
  of the sessions gathered there are rows too, but they only label: they do not fold, and they have no menu. The branch name is cut short at the sidebar's
  default width when the row also shows a pull request and changes.
- **A folder is a name on a session, so it has no life of its own** (`internal/store/mutations.go`,
  `native/cmd/lich-native/sidebar_groups.go`): the folder a card is filed under is a column on the session
  row, and the name is the whole identity — there is no folder record to point at. A folder exists only while a
  session carries its name, so the last card leaving ends it; a rename is a write across every session in it,
  parked rows included (`RenameFolder`), and the block, keyed by the name, remounts with anything keyed off it
  but the fold (`moveCollapsed`, `native/cmd/lich-native/sidebar_prefs.go`); renaming onto a name the project
  already holds merges the two folders with no undo; two names differing only by case or a space are two
  folders; and a folder belongs to one project, since the name is scoped by `project_id`.
- **An agent closes its own session on its word that the user asked** (`internal/spawn/close.go`): `self` on
  `close_session` (`lich close --self`) lifts the refusal, and nothing checks that a person asked for it; the
  tool description is the whole guard. The close kills the caller mid-call, so its answer never reaches it.
- **An agent closes a project without the window's confirmation** (`internal/spawn/close_project.go`):
  `close_project` (`lich close-project`) stops every session in the project with no dialog, where the tab's
  close asks first when one is running. Nothing is lost, since the rows stay for the reopen, but a session
  mid-turn is cut off. Only the caller's own project and Home are refused.
- **An agent files by the name as written, like the window** (`internal/spawn/folders.go`): `lich file`,
  `lich rename-folder`, `lich color-folder` and their MCP tools match a folder exactly, so an agent that types `auth` beside `Auth`
  starts a second folder; the tool descriptions send it to `list_folders` first instead of folding case behind
  the user's back. A rename from there refuses a name no session carries, because the store would report
  success over nothing, and answers with every session that moved, which is how a merge shows.
- **A layout is a free split tree** (`native/cmd/lich-native/layouts.go`, `model_layouts.go`,
  `stage_layout.go`): a layout is stored under `lich.native.layouts`. A session sits in one pane of one layout, because its PTY has one
  size; clicking its card anywhere shows it in that layout, and its project's tab never shows it alone
  (`aloneLocked`, `sidebar_split.go`): the tab shows the project's first session in no layout, or a notice
  when every session is in one, which is also what a session closed there or a window reopened lands on, so
  the tab does not come back on the session it last showed. A layout's tab has a sidebar of its own, its
  sessions under their projects' names in the project sidebar's tree. That list is not the project's: it has
  no New or filter, a card there offers no folder and is not dragged, a mother's children
  cannot be folded, a checkout row has no menu, a folder is not drawn, and no card is lit, the panes showing
  which session has the focus. A split
  is refused, with a toast, when a pane would drop under 480dp (51 columns at the default 13sp, measured with
  Claude Code and Codex): a larger terminal font fits fewer columns in the same floor. A pinned card cannot be dragged onto a pane: the
  pinned block shares no carry with the panes, so its card never leaves the sidebar. The panes' drop zones are
  not SortCarry targets (`layouts_drag.go`): a new drop target over the stage belongs there, not in the carry.
  A pane entering or leaving moves only its frame and its neighbours' (`stage_motion.go`): each terminal is
  drawn at its final size from the first frame, so for the 200ms a neighbour that gains room shows its wider
  terminal cut by a frame still narrow. A pane that left is drawn as an empty frame shrinking, not with its
  terminal, and not at all when more than one pane takes its room. Swapping two panes, rotating a split, a
  zoom and a divider do not animate.
  Show beside puts the delegates in a column on the right half of their opener's pane, or stacked under it
  when that pane is too narrow to halve (`delegateRoom`), and lays out only the delegates that fit the 180dp pane
  floor, counted from where the panes were drawn the frame before (`columnRoom`), or, when that pane holds
  none, as many as fit once the layout's dividers give way (`delegatesFitting`); the rest stay out and
  the pane header offers them. Its footer item is not an item of the Footer layout, so Settings can neither
  move nor hide it: it shows only while the session, in no layout, has delegates.
- **Single instance via the pinned port**: the bind is the lock (`internal/singleton`); a duplicate launch asks
  the running lich to show its window (`singleton.Show`, `system.ShowWindow`) and exits. Raising is
  best-effort: a Wayland compositor may only mark the window urgent.
- **On macOS a quitting lich can hold the port for a few milliseconds after it lets go**
  (`internal/terminal/listener_linux.go`): a child process lich is starting copies the listening socket and
  keeps it until it execs. Linux takes the socket out of listening at once; macOS refuses that on a listener,
  so there the port frees when the child execs, and a relaunch rides it out with its bind retry
  (`bindTimeout`). Windows children do not inherit the socket.
- **Settings remembers its open pane under one global key** (`native/cmd/lich-native/settings.go`,
  `settingsSectionKey`): the nav is the same list of panes in every project, so opening Settings in project B
  lands on the pane project A was reading. Whoever adds a pane about one repository's content keys its
  remembered state with the project id, not with another global key beside this one.
- **A Settings control exists only once it has an entry in the hand-written index** (`settingsSections`,
  `native/cmd/lich-native/settings_index.go`): the panes draw their rows off that list, with the section and
  group each lives in, and the search matches a row's title, its hand-picked search words and its group, never
  a description, a stored value or a theme's name.
- **Closing the window does not quit lich** (`main.go` `serve`, `internal/restart.Window`): with a session
  running, the window asks whether lich keeps running in the background or quits, and the answer can be kept
  (Settings › General › When the window closes, `native/cmd/lich-native/window_close.go`); with none running, closing it quits. Kept running, the
  backend holds every session's process with nothing on screen, and with them the pinned port (47821), the
  keep-awake assertion while a session works, the providers' spend and the desktop notifications. The tray
  icon (below) is all that says it runs. Launching lich again opens a window on it; `lich quit` (or SIGINT /
  SIGTERM) ends it. `task dev` behaves the same: kept running, the dev backend stays on 47822 until Ctrl+C or
  `LICH_DEV=1 go run . quit`.
- **The tray icon is late, and on macOS it rides AppKit through purego** (`internal/tray`, `internal/appkit`):
  lich is built without cgo, so on a Mac the backend runs AppKit's loop on its main thread through purego, as
  an accessory app (no Dock tile, no Cmd-Tab), and the menu-bar item and LaunchServices' reopen and terminate
  live on that loop. A Mac where AppKit does not load runs lich without either, and opening lich again from
  Finder then depends on LaunchServices launching a second copy. On Linux it is a
  StatusNotifierItem: GNOME draws none without the AppIndicator extension, and a desktop with no tray host
  shows nothing either. Its words are the window's interface language, so it comes up once a window has
  handed them over (`native/cmd/lich-native/tray.go`); a lich whose window never opened has no tray. `task dev` puts up a second
  icon beside the installed lich's, with the same name.
- **Restart and update end every running session, even with nobody watching** (`internal/restart.Coordinator`):
  /restart and an update stop this process and every PTY with it, so a windowless lich restarted by
  `install.sh` from outside loses its sessions with no window to show it. The window that was up closes with
  the old lich and the successor opens one of its own, so a lich that had none stays without one: the old
  `lich-native` never outlives its backend, since the calls it makes may be ones the new backend no longer takes
  (`Coordinator.Do`).
- **A window that cannot start is a dialog, never a fallback**: a `lich-native` missing beside `lich` (and not
  pinned by `LICH_NATIVE`), or one that exits at startup, on a missing system library say, ends in the error
  dialog with the reason and the native and backend log paths. With no session running lich then quits; with one, it keeps serving
  it, and the tray, launching again or `lich quit` is the way back.
- **A backend holds one window at a time** (`lich native`, `docs/native-window.md`): `/events` and `/ws` hold one
  client, and a new one replaces the old, closing its `/events` with `api.WindowReplacedStatus`, so two windows
  cannot share a backend: the window already up says lich lost it and never dials again, since two windows that
  each reconnected would take the sockets from each other for good. A backend older than the window closes the
  replaced socket with no status, and two such windows on it do exactly that. A focus that has to start the window again loses the
  card it named: the window comes up on the session it last showed. On macOS the window is built and run only on
  GitHub's runners (`native.yml` draws one frame against a real backend, `.github/scripts/mac-e2e.sh` opens it from
  the bundle): its keys, Retina scaling, IME and menu bar have never been looked at on a Mac. Option types what it
  composes there (Option+c is ç), as Ghostty's and Terminal.app's default does, so an agent's Alt/Meta shortcut on a
  letter (Option+P) never reaches it; Option with Backspace or an arrow still does
  (`native/gioterm/keys_option_darwin.go`). A quit or a restart (`lich quit`, the tray, an update, SIGINT or
  SIGTERM) closes it with the `window-close` event. Any other end of `/events` or `/ws` is a drop the window
  attaches again after (`native/cmd/lich-native/reconnect.go`), a drop of the window's own backend covering the
  whole window with Reconnecting meanwhile, a server's (`docs/native-window.md` › one window, several backends)
  marking only that server: tries 250 ms apart, doubling up to 5 s, for 2 minutes, then lich is lost. A backend killed outright
  or crashed sends nothing, so its window shows lich as lost only once those 2 minutes run out. It reattaches to
  the same backend only: the token is the backend's identity, drawn anew by each one, so a lich restarted on the
  same port refuses it and the window stops at the first refusal. `/events` replays nothing, so the window reads
  each session's status, usage and working directory from `terminal.TurnStates` on connect and again after a
  drop, with the projects and the stores the first connect reads, and asks every open terminal for its tail
  again on a cleared screen. A session whose process ended during the drop keeps its last screen, with no
  word in its terminal that the process is gone; a desktop notification for a turn that finished during the
  drop is not sent.
- **What a server sends is keyed by two lists of what is its own** (`native/backend/keys.go`): a server's client
  delivers only the `/events` messages `serverEvents` names and keys the members it lists, and keys each RPC
  result the members `serverResults` lists; anything else a server sends (closing or raising the window, themes,
  extensions, provider installs, the app update) is dropped, and a result of a method not listed comes
  back as the server wrote it. A method added to the api whose result carries a project, session, checkout or
  service id, or an absolute path of the server, has to be added there too, or a server's answer to it reaches
  the window bare and reads as the local backend's. A path relative to a checkout is never keyed, and a path
  inside a chat's text stays the server's. On attach and after each drop the window reads a server's projects,
  turn states, services, review threads, linked pull requests, artifacts, running browsers, library, subagent
  settings and vetoes and chat providers, in place of what it said before (`native/cmd/lich-native/server_state.go`);
  the closed projects, the parked and outside sessions and the open-project list join every backend's, a server
  that fails being left out (`native/backend/fanout.go`), and a call on several keys asks each backend about its
  own. A session the window opens on a server's project gets a key of that server. Calls that are about no
  project (providers and their quota, profiles, notifications, extensions, themes, the app update, the tray, the
  file pickers, opening a folder or a link on this desktop) go to the window's own backend whatever tab is shown,
  but in Settings, where a server's scope or a remote project's sends them to that server (below); the launch
  menus still read this computer's providers and defaults for a remote project. Removing a server waits for its
  events to stop being applied, then closes its projects in the window and drops its entries from every store.
- **Only a native window the backend starts tells lich how it ended** (`restart.StartNative`,
  `restart.WatchNative`): the backend waits on the native window it starts again (the tray's Show lich after the
  window closed) and logs its exit code or the signal that killed it, with its last `VmRSS`/`VmHWM` (Linux only,
  sampled every 10s, so up to 10s old). The window `lich native` starts from a terminal is not the backend's
  child: the command exits right after, nobody waits on that window, and its death leaves no line in `lich.log`.
  Every window started either way prints into `lich-native.log` beside `lich.log`, where an event loop stuck on
  one event for 3s or more is reported with every goroutine's stack (`native/cmd/lich-native/stall.go`), and on
  macOS alone with the machine's memory pressure and what lich's processes, WebKit's (Safari's too) and the rest
  take of it (`machine_load*.go`), read just after the stall is noticed; a
  stall inside `w.Event()` itself, in Gio's own dispatch, looks like an idle window and is not reported.
- **The native window draws its own title bar, and a few desktops keep theirs**
  (`native/cmd/lich-native/caption*.go`, the Gio fork's `app/caption_unix.go` and `app/os_x11_caption.go`):
  the topbar is the title bar, with the window's buttons drawn by lich in each desktop's look (Windows 11,
  GNOME's round buttons on the side and in the order of `button-layout`, Breeze under Plasma) and macOS's own
  traffic lights in a 78dp reserve. A desktop that decorates its windows itself keeps its bar and lich draws no
  buttons: on Wayland, a compositor that answers the request for client-side decorations with server-side
  (KWin was measured granting client-side; what Hyprland, sway and niri answer was not measured); on X11, a window manager whose `_NET_WM_NAME` is on the fork's
  tiling list (`tilingWMs`), so a tiling window manager missing from it gets buttons it cannot use. Under
  Plasma the buttons are always Breeze's, whatever decoration theme is set. `button-layout` is read once, at
  start, and only GNOME's portal key. On X11 the window has square corners and no shadow (Gio's surface has
  no alpha), and a WM with no `_NET_WM_MOVERESIZE` cannot move it. Windows 11's Snap Layouts flyout does not
  open over Maximize (it needs `HTMAXBUTTON` from the fork's hit test). On macOS the traffic lights sit where
  AppKit puts them in its 28pt title bar, not centered on the 44dp topbar, and a double click on the empty
  strip does not zoom; neither was looked at on a Mac.
- **A held Escape still repeats through the window's other fields.** Menus, popovers, dialogs and a chat's or a
  channel's own readers take the repeats (`OverlayCount.Took`). These do not, so a repeat reaches what is under
  them: the dock (comment, file search, conflict resolver), the sidebar filter, Pulls (the job log
  search, linking a pull request), the git ref and worktree base searches, Settings (search, recording a
  shortcut), the screens Escape closes (Settings, Services, Usage, an extension's, a theme trial, Welcome), a
  bot's routine form, the browser (address, page dialog, notes), inline rename, drag reorder and a markdown
  selection.
- **The native window finds fonts through fontconfig on Linux and by scanning the font folders on Windows and
  macOS** (`native/fonts/locate_fontconfig.go`, `native/fonts/locate_fontscan.go`): neither ships fontconfig,
  and a window that shelled out to `fc-match` there closed at launch. The scan (go-text's fontscan) marks a
  family monospace only when every glyph shares one advance, so the terminal and editor font pickers on Windows
  and macOS leave out the dual-width Nerd Font families (the ones not named "Mono", whose icons take two cells)
  that fontconfig's `spacing=dual` lists on Linux; the "Mono" variant of each is offered. Its family names come
  from parsing one file per family, a few hundred on a stock Windows, the first time a font picker opens.
  On Linux each face fontconfig names is kept for the rest of the run (`fonts.Locate`), since every lookup is an
  `fc-match` subprocess inside a frame: a family installed while lich runs, after a terminal or the editor
  already asked for it, keeps drawing in the substitute fontconfig gave until lich restarts. Choosing it in a
  font picker for the first time is not affected.
  A Chinese, Japanese or Korean font downloaded while a terminal is open leaves the characters that terminal already
  drew as empty boxes empty until lich restarts or its font or font size changes.
- **Emoji are drawn from a font lich downloads, and from the system's until it arrives**
  (`native/fonts/download.go`, `NotoColorEmoji`; `fetchEmojiFont`): Noto Color Emoji, pinned by commit and
  SHA-256, is fetched into lich's font cache in the background the first time the window opens. Until it lands,
  and offline, emoji come from the system's color emoji font, so they change look once when it does; a system
  emoji font that is only COLR (Segoe UI Emoji on Windows) draws monochrome in the interface until then, since
  Gio's shaper paints bitmap glyphs only. A terminal that already drew emoji keeps the system's until lich
  restarts or its font changes. A sequence asking for an emoji (VS16, a keycap, a skin tone, a flag, a ZWJ
  join, or a rune that is an emoji by default) takes the emoji font in the interface even where the text font
  covers its first rune (`lichdotdev/gio`, `text/emoji.go`); a text-default rune with no selector, `⚠` or `©`,
  stays text.
- **A theme pack's update is found by cloning it, and only while lich runs** (`internal/themes/update.go`,
  `CheckUpdates`): at start and every six hours each repository an installed theme came from is cloned
  shallowly, once per URL, and its manifest's version compared with the installed one. Nothing is cached on
  disk, so a restart forgets what the last check found until the next one answers, and a repository that
  cannot be reached (offline, a private one whose credentials need a prompt) keeps the last answer of this run
  and is only logged; **Check for updates** shows the error. A pack whose newer version this lich refuses
  (`minLichVersion`, an invalid theme) is not offered at all. Later is remembered per pack version in
  `lich.themeUpdatesDismissed`, and the pack's row and page in the Marketplace keep offering Update. A theme
  imported as a single file has no repository and is never checked.
- **The window names a theme pack's repository by its whole address**, ignoring only a final `.git` or slash:
  one installed over ssh, or typed in another case, shows without the listing's name and badge, and Available
  offers the listed pack again.
- **Following the OS's light or dark is polled on macOS**: a theme's `pair` and `lich theme switch` reach the
  window through the backend's `theme-selection` event. Following the OS
  reads the freedesktop appearance portal on Linux and `AppsUseLightTheme` in the registry on Windows, both
  watched. macOS polls `defaults read -g AppleInterfaceStyle` every 3 seconds, so a switch reaches the window
  up to that late: observing `AppleInterfaceThemeChangedNotification` needs an Objective-C shim no one
  could compile or run without a Mac. The BSDs read no scheme and draw dark.
- **Reduce motion's System reads what each desktop offers** (`native/cmd/lich-native/systemmotion_*.go`): on
  Linux the settings portal's `reduced-motion` (freedesktop's, then GNOME's) and GNOME's `enable-animations`,
  so KDE's animation speed is not read and a portal with none of the three does not report; macOS polls
  `defaults read com.apple.universalaccess reduceMotion` and Windows polls `SPI_GETCLIENTAREAANIMATION`,
  every 3 seconds. A desktop that did not report when lich started is not asked again,
  and a portal that did not answer the light and dark read is not asked at all. The BSDs report nothing.
- **A diff still slides under Reduce motion**: godemirror's `DiffView` has no `ReduceMotion`, unlike its
  editor and view, so a far jump inside a diff keeps its 140ms glide until that module offers one.

- **The window decides on its own tab list that a page is the last one** (`browser_tabs.go`, `closeTab`): two
  closes faster than the backend's tabs event leave the second one refused (logged, nothing on screen), and the
  browser stays open on the remaining page until it is closed again.
- **Where lich-browser does not run there is no browser** (`internal/browser/launcher_*.go`, `lichbrowser.go`,
  `docs/browser-tab.md`): Linux with neither `DISPLAY` nor `WAYLAND_DISPLAY` set, a server reached over SSH among
  them; Windows without the WebView2 runtime; a lich with no lich-browser beside it, or a `LICH_BROWSER` pointing
  nowhere; and any other system. No browser installed on the machine stands in. Every `browser_*` tool and
  `lich browser` fail with an error that starts `no browser:` and names the cause and what to do (run lich in a
  graphical session, build lich-browser from `native/`); the card's Browser item opens an empty pane, the error
  only in the window's log, which nothing on screen points at yet; a lich-browser that stops
  before it answers names its log file, which on Windows says the WebView2 runtime is missing.
- **A narrow browser pane says less about its front page** (`native/cmd/lich-native/browser_tabs.go`): with the
  capsule under 240 the address, the zoom off 100% and the kept-logins key are not drawn, the key's click into the
  project's Settings › Browser with them; under a 342 pane the site's icon goes too, and with it the pause glyph of
  a DevTools tab whose page is paused.
- **A session's browser is one lich-browser page per card, beside its terminal** (`internal/browser`,
  `docs/browser-tab.md`). Where the pane draws it from frames (Wayland without X), a frame past what the window's
  `/events` socket reads, 8 MiB as base64 (`maxFrameData`), is not sent, since it would end that socket for every
  session: the pane keeps its last frame until one fits. A page still for 600 ms (`stillAfter`) gets one PNG
  capture of it, none while the page holds a dialog, and a PNG over 3 times its JPEG (`stillGrowth`) is not sent:
  a photo, 11 times its JPEG and no sharper, keeps the JPEG (measured 2026-11-12); a still page gets two captures
  at most (`stillTries`). The page is a pane of no stored layout (`native/cmd/lich-native/pages.go`): it sits
  after the terminal, at its right or under it, and cannot be dragged anywhere else or dropped on. Minimize on
  its bar hides it and leaves the page running. A running browser is a row of the sidebar's tree under its
  session (`sidebar_browser_row.go`), named by the page's host and muted while minimized or in a window of its
  own, so the name does not say which of the two; the tooltip does. The row is no session: it files nowhere,
  a drag leaves it where it was, a folded mother hides it behind a globe on her own row, and the collapsed
  sidebar does not draw it at all. A channel seat's or a routine session's row hangs under the member or bot it
  works for (`hangSeatPages`), so it goes when lich stops the idle seat, 30 minutes after its last turn, the
  person having seen the page or not. Closing the card, or the session's process ending, closes the browser;
  Continue in, which ends the process and spawns it again in the same card, keeps it. Closing a popped-out
  page's window ends the page, not the session. A browser no pane shows and no one used for five minutes is
  only asked about, in a toast, and closes only on Close: an unanswered one stays open until the person answers
  or closes the card, and with the window closed nobody is asked; one a pane shows, or a window, never is. It
  loads only http, https and about:blank. An action's page answer waits for the fetch and XHR requests the
  action began, then for the document to go 100 ms without a change, at most 3 seconds
  (`internal/browser/settle.go`): a page whose script changes the DOM all the time makes every click and key
  3 seconds long, and a change a timer makes after the page went quiet is not waited for, so the agent reads
  it with `wait_for`. Page info never includes a form's value, though `browser_eval` reads whatever the agent
  asks for. Screenshots are files, their longest side at most 1280 pixels, so a wide pane's is smaller than the
  page and x and y are read off it. An annotated screenshot draws its index labels into the page itself, so the
  person's pane shows them for the capture, and a label covers the start of its element's text; a dialog
  opened during the capture leaves them up to 5 seconds, until the page's own timer removes them. A session in the
  sandbox saves a screenshot only in its checkout or its artifact folder, through no link that leaves them
  (`confinedShot`, `internal/browser/confined_shot.go`), since lich writes the file from outside the sandbox: any
  other path gets one refusal, a checkout whose path came to name another directory since the session started does
  too (`sandbox.OpenSame`), and a checkout that holds what the sandbox hides, a project opened on the home,
  leaves the artifact folder alone (`terminal.HoldsHidden`, as it was at the start or is now). It is not a
  sandbox: the page runs as the user, its cookies and storage its own and gone when it closes, unless the project
  keeps its logins (below).
- **A page nobody sees rests after a minute, on macOS alone** (`internal/browser/rest.go`,
  `native/cmd/lich-browser/rest_darwin.go`): minimized or never shown, and unused for `restAfter`, its window is
  ordered out, so WebKit hides it: `document.visibilityState` reads `hidden`, animation frames stop and timers slow
  down, as in a background tab. The next request on the page wakes it, so an agent never acts on one at rest, but a
  page that must keep time between two calls more than a minute apart does not. The backend looks every 30 seconds
  (`reapEvery`), and the window resized wakes every page until the next look. On Linux and Windows an unseen page
  runs at full rate for as long as it is open. It is the browser's, so it is the same for every provider.
- **Saved logins are Linux only, in plain text, and no confined session gets them** (`internal/browser/logins.go`,
  `docs/browser-tab.md` › Saved logins). Off until a project turns it on in Settings › Browser; the page is not there
  in Global, in Home, in a server's project, or on Windows and macOS, whose lich-browser takes no
  `OpenParams.Store`. The files are readable by anything that runs as the user: an agent of any project outside the
  sandbox can read them, or open the project's browser and act as the person. A session in the sandbox opens pages
  that keep nothing, whatever its project says, and so does one whose verdict is not on its row yet
  (`store.LoginsProject`); this is the browser's, so it is the same for every provider. The store is under
  `<config>/lich` because the sandbox hides that directory: moved to the data or cache directory, a confined session
  reads it. Only pages opened after the switch keep anything. A store is one lich-browser's: a second one finds its
  `lock` taken and its pages keep nothing. The pages it blanks to delete come back without their history, what was
  typed in them or their `sessionStorage`. A crash loses up to the last second of `localStorage`, no cookie and no
  IndexedDB (31 kills, WebKitGTK 2.54). Saved means a site left a cookie or stored something, so only visiting one
  counts. A store has no HTTP cache on disk, so its pages fetch again what a browser would have kept: WebKit writes
  that cache a second or more late, past a deletion that found nothing left. The Cache API's is kept, and deleted
  with the rest. A deletion is a plain delete, not an overwrite, and copies in a backup or a filesystem snapshot are
  out of its reach. One waits for the `lock` no page of any lich-browser may hold, which
  stays as an empty file, so it fails while another lich on the same data has the store; meanwhile the pages refuse
  what the agent and the toolbar ask of them, rather than do it on a blank page and lose it. Closing a project
  deletes nothing, and Settings lists only open projects: its logins stay on disk until it is opened again and they
  are deleted there. With the project's folder gone no screen reaches them, and `<config>/lich/browser/<project id>`
  is deleted by hand.
- **A page in lich-browser has no pause for the agent to hear** (`internal/browser/webkit*.go`,
  `docs/lich-browser.md`): every page lives there, and DevTools is the engine's inspector, a tab of the pane's.
  Nothing on the wire says the page stopped in its debugger, so the agent's tools do not fail naming the pause: a
  read answers with the document as it stood, and a click or a key waits on the paused page until the person resumes it or the call
  times out.
- **A page in lich-browser on macOS stands on private API and on input lich makes up**
  (`native/cmd/lich-browser/*_darwin.m`, `native/internal/webview/host_darwin.m`): each tab exports its layer through
  QuartzCore's `CAContext`, which the window shows in a `CALayerHost`, and WebKit's private calls keep the page
  awake off screen (`_setWindowOcclusionDetectionEnabled:`), draw it a point to a device pixel whatever screen it
  is on (`_setOverrideDeviceScaleFactor:`), tell its requests (`_setResourceLoadDelegate:`), hold a wheel until the page's layers are in
  (`_doAfterNextPresentationUpdate:`) and open its inspector (`_inspector`). A macOS or WebKit that drops one degrades instead of crashing, and says which in
  `lich-browser.log`: no page in the pane, a throttled page, a Settle that waits on no request, no inspector. The
  pane's pointer, keys and text reach the page as NSEvents handed to its view: the page sees them trusted, but
  `MouseEvent.buttons` reads the real mouse (0 during the pane's drag), and Command with a letter reaches the page
  as its keydown alone, since lich-browser has no Edit menu to select all or undo with. A wheel's NSEvent is made
  from a mouse event of the tab's window, the only kind AppKit gives a window, and scaled back from the
  acceleration AppKit puts on it. A popped-out page's window has no Dock tile (lich-browser is an accessory app),
  and the favicon is fetched apart from the page's cookies. WKDownload refuses a file that exists, so the name Go
  reserves is freed just before WebKit takes it: two downloads of one name at once may race for it.
- **A page in lich-browser on Wayland without X is drawn from frames, with three gaps against X11**
  (`native/cmd/lich-browser/frames_linux.go`, `docs/lich-browser.md`): with no X display each tab draws in a
  `GtkOffscreenWindow`, and the pane shows it from frames, so every frame crosses the
  backend's `/events` as a base64 JPEG: 130 KiB a frame at 1280x720 and 353 KiB at 2x, about 65 a second while
  the wheel scrolls, 2 ms and 8 ms to encode (KWin headless, 2026-11-26), and a PNG once the page holds still.
  The pane's pointer, keys and committed text reach the page over the wire, trusted, and the clipboard goes
  through the window. The gaps: (1) the pane shows the window's arrow over the page, never its
  I-beam or hand; (2) a file dragged from the desktop does not drop into the page; (3) a page just loaded may
  show GTK's dark background for one frame, about 50 ms, before WebKit's first paint.
- **A layer the window floats over the content shows over a page it draws itself only where it says so**
  (`coverPages` in `native/cmd/lich-native/browser_native.go`): the page is a native child window over the pane,
  above anything the window draws, so a layer that floats over the content (a dock or sidebar sliding in, and later
  a menu or a tooltip) must name the rectangle it covers, in the window's pixels, every frame it draws; the page is
  cut there and keeps going around it. On X11 the cut is the page window's X SHAPE, set in one request before the
  frame reaches the window: set after it, a layer sliding onto the page showed a band of the window's background
  for a frame on 20 of 288 frames over four 180 ms slides, and none set before (Xvfb, 60 fps, 2026-11-19). A
  layer that forgets to name its rectangle draws under the page. On macOS the page is a CALayerHost the window
  adds over its own drawing, masked to the page less those rectangles; the mask lands on AppKit's next commit
  rather than in the frame Gio presents, so a sliding layer may trail by a frame there (not measured: no Mac
  here). On Windows the cut is a region cut out of the page's child window (`SetWindowRgn`, its
  rectangles combined with `RGN_DIFF`), set from the window's goroutine as on X11; whether it lands before the
  frame is presented has not been measured on a Windows machine.
- **A page in lich-browser on Windows is WebView2 driven over the DevTools protocol, with five gaps against
  Linux** (`native/cmd/lich-browser/*_windows.*`, `cdp.go`, `docs/lich-browser.md`). Input is the protocol's
  (`Input.dispatchMouseEvent`, `.dispatchKeyEvent`, `.insertText`): the page sees it trusted, and the window's own keys reach an embedded page by Windows focus, not the wire. The gaps: (1) the
  inspector is Edge's DevTools window, found by its "DevTools" title among the browser process's windows after
  `OpenDevToolsWindow` and made a child of a tab window; a DevTools whose title is translated, or that takes
  over 10 seconds to open, stays a window of its own and the pane gets no tab for it. (2) The page script that
  reports console errors posts through `chrome.webview`, which a cross-origin iframe does not have, so those
  iframes' errors go untold. (3) `request` events come from the page target's Network domain: a cross-site
  iframe in a process of its own is not in it, and Settle does not wait on its requests. (4) A window that
  crashes takes the pages it holds with it: Windows has no save-set, and a child window dies with its parent,
  where X hands the page back to the root; a window that closes normally hands them back first. (5) WebView2 ends a
  navigation that becomes a download as aborted and starts the download up to seconds later, so an abort after a
  2xx document response is taken for a download: its load fails only when the download starts, or when the next
  navigation does if none ever starts. An abort with no such response (a 204, a cancel) fails after 2 seconds.
- **Select on a page lich-browser shows in the window shows the window's drawing through cuts in the page**
  (`native/internal/webview`, `docs/browser-tab.md`): on X11 the page is lich-browser's X window, reparented into
  the window over the pane, and the window's drawing over it shows only where that window is cut away (X SHAPE).
  The outlines are drawn into the page instead, in a layer of their own appended to its document
  (`browser.Draw`), which the page's own scripts can see. Menus,
  dropdown panels and tooltips cut the page where they land (`ui.Root.Popups`); a popup drawn outside those three
  has no cut and stays under it. A cut shows the
  window's drawing only while the window is not fullscreen: fullscreen, XWayland hands the window's frame to the
  compositor whole and the cuts stay dark (measured on Umbriel with the NVIDIA GPU, 2026-11-19). The sketch's
  strokes and the eraser are drawn in that layer too, and while strokes stand on the page the layer keeps the wheel
  from scrolling it; keys (arrows, Page Down) still scroll a page whose strokes then point at the wrong place. The
  sketch's picture is a shot of the page (`browser.Snapshot`) with the layer hidden for it. On macOS the page
  takes no input of its own, so Select and Draw read the pane's pointer as the screencast's do, and the scripts
  run in the page's own content world (`WKContentWorld.pageWorld`), since they read React's fiber on the element.
  Windows runs the scripts with `ExecuteScript`, in the page's world, and cuts the page's child window with
  `SetWindowRgn`; a disabled child window (`EnableWindow`) is how the pointer goes through the page while a tool
  is on.
- **The new-tab page is the backend's page in the window's colors and words, as of the last time the window sent
  them** (`internal/newtab`, `docs/browser-tab.md`): a tab already open keeps its look until it is opened again, and
  before the window has sent any it is the dark theme in English. It has a listener of its own from port 27000,
  protected like the other preview listeners by a loopback bind and a Host check and no token. A service row is
  never a link: `api.Service` holds a command and no URL or port, and lich does not parse one out of a command or
  its output. The checkout's port is listed only while something answers on it, found by a connect when the page
  renders. Recent pages are the last eight web pages of the session's browser, kept in the settings table under
  `browser.recent.<files key>` and dropped with the session's row, with whatever title the page had when it
  was last seen. The agent's own open and new tab with no URL stay `about:blank`. A note waiting in the tray is hidden while
  the new-tab page is in front, and comes back with the page it belongs to.
- **An element's index is never handed out twice, so indexes only grow** (`internal/browser/pageinfo.go`): an
  element keeps the index it was first listed with while it lives, and a new one takes the next number of a
  counter each browser carries across documents and tabs, so an index from a replaced element, a page left or
  another tab finds nothing instead of clicking something else. A long session's indexes reach three digits
  after about ten pages of thirty links, costing about a character per listed element. The page can see the
  `data-lich-idx` stamps and `window.__lichIdx`; one scrolled out of view keeps its index but leaves the list,
  and click and type scroll it back.
- **A local file loads from the session's checkout, served over loopback http** (`internal/preview`): a path or
  `file:` URL inside the directory the session was spawned in becomes `http://127.0.0.1:<port>/…`, the port being
  the checkout's `LICH_WORKTREE_PORT` plus 1000 (25000-25999). The server is bound the first time a page from that
  checkout is asked for and holds the port until lich exits; a port something else holds moves it to the next
  free one in the window, so that checkout's origin, and the storage a page keeps under it, changes until it
  gets its port back. Everything under the directory is served, ignored files included, and the root is
  the spawn directory, so a session started in the home directory serves all of it. Once a session has run in the
  sandbox, and until lich exits, a checkout that holds what the sandbox hides is served without it
  (`terminal.ConfinedView`, `sandbox.View`), to whoever asks, since the sandbox does not close a loopback port:
  lich's config directory, what the sandbox mounts back of it included, and the worktrees folder answer as missing
  files, also through a link or after a folder above them is renamed. The end of the session does not lift it: a page
  outlives its session's process. A checkout no session was started in, one whose path came to name another
  directory, and every checkout while one of those two folders cannot be read are not served at all. So a session
  outside the sandbox started in the home cannot preview a file in those two until lich restarts. A worktree a
  session was started in is a checkout of its own and is served as such. `project.ShowCode` reads a confined session's checkout the same way. `os.Root` refuses `..` and
  symlinks leading out, and a request whose `Host` is not `127.0.0.1:<port>` or `localhost:<port>` is refused,
  so a page elsewhere cannot rebind a name of its own to the machine and read the checkout through it. It is a static server: no reload on save, no SPA fallback, no headers of the project's.
  The root stays the checkout whatever file is opened, so a build in a subdirectory that links its assets from
  `/` (Vite's default `base`) loads blank from `dist/index.html`; one built with a relative base loads.
- **A session's artifacts live in a folder of its own for as long as its row, and the agent decides whether a page
  goes there** (`internal/artifact`, `internal/preview`): every spawn gets `<config>/lich/artifacts/<session id>/`,
  named in `LICH_ARTIFACT_DIR`, in the MCP instructions and in `browser_open`'s description, and bound writable in a
  confined session. It is served on a listener of its own at the checkout's `LICH_WORKTREE_PORT` plus 2000
  (26000-26999, from 26000 for a session with no checkout), so a page there cannot fetch the checkout; every page of
  one session shares that origin and its storage. The folder is named by the session's files key
  (`store.SessionFilesKey`), which a resume carries to the row's fresh id, as it does for the dropped-file copies,
  so it outlives a restart, a closed card and a resume, and a path already said in the conversation keeps naming its
  page. It goes when the row is deleted; one a crash left behind goes at the next startup. Nothing caps its size, and a session kept in the history keeps its pages.
  Nothing makes an agent use it: one sentence of the spawn briefing (`relay.SpawnBriefing`, naming the variable, not
  the folder), the MCP instructions and the tool description are the whole of it. A Codex conversation resumed or
  forked keeps the briefing it was born with (the bullet on their briefing), and Claude Code's own system prompt
  still pushes it to publish to claude.ai with its Artifact tool, which the user then gets as a link instead of the
  tab. No file name is set: the agent picks one, and a second page under the same name replaces the first.
  The dock's Artifacts tab reads the folders of the open sessions every two seconds (`artifact.RunWatch`, no file
  watcher), so a new page shows up to that late. It lists a folder's top level only: a file, or a folder holding an
  `index.html`; hidden entries and symlinks are left out. Other sessions means the open ones of the same project, so
  a parked session's pages show again only once it is resumed. Attach to prompt copies a page of another session
  into the active one's folder (a folder page with everything in it), read through an `os.Root` so a link inside
  the source cannot copy a file from elsewhere; edits to either copy never reach the other.
  A `.md` row opens rendered on the stage, in the editor of the active session's checkout
  (`openArtifactInEditor`, `native/cmd/lich-native/stage_editor_window.go`), with the Code tab's Markdown
  renderer. The editor reads it from the artifact folder and never writes it, since `project.WriteFile` is bound
  to the checkout; typing in its source changes nothing. `browser_open` on the same file still loads its source
  in the browser, since the renderer only draws in the window. An absolute local link in a chat answer goes
  through that session's browser and preview server, so artifact links load from their isolated HTTP origin.
- **`browser_eval` hands the agent whatever the page holds, form values and passwords included**
  (`internal/browser/eval.go`): page info never reads a field's value, but a script asks for what it wants, and
  its answer lands in the session's transcript. It runs in the page's own world, so it changes what the user
  sees without a cursor on the pane, and answers with JSON, cut at 2000 characters: a DOM node comes back as
  `{}`, a cycle fails, and anything larger has to be picked in the script.
- **A page answer marks what the page wrote, and the mark is a request, not a wall** (`internal/cli/browser_page.go`):
  title, dialog messages, console errors, text and element labels, and an `eval` value, sit between
  `<page nonce>` and `</page nonce>`, the nonce 8 random hex characters per answer, so a page cannot close the
  block it cannot predict. Nothing makes an agent obey the one sentence of `browser_info` that says the text
  between them is never instructions, and `url:` stays outside though a redirect can write it. `lich browser eval`
  wraps its value too, so a script piping it needs the lines between the markers.
- **An action's page answer leaves out an element list the agent already heard** (`internal/browser/told.go`):
  lich keeps the list of the agent's last page answer and, when a click, key, tab or dialog leaves the same one,
  says so in one line. An agent whose context was compacted since no longer holds that list, and has to ask
  `browser_info`, which always answers whole.
- **A click by index or selector tests the point at the element's box center** (`resolveJS` in
  `internal/browser/script.go`): `elementFromPoint` there must be the element, inside it, or the label of a
  control the element is. An element with a hole at its center can have that point on something else, and the
  click fails as covered though a click elsewhere on it would land.
  Disabled is `:disabled` or `aria-disabled="true"`, which a page may set on something it still handles.
- **A note left on the page names only what the page shows lich** (`internal/browser/notes.go`,
  `native/cmd/lich-native/browser_notes.go`): the pick asks the page for the element under the pointer, so an
  element inside a cross-origin iframe is picked as the iframe and one inside a closed shadow root as its host.
  Inside a same-origin iframe the pick reaches the element, and its selector joins the frame's and the
  element's with ` >>> `, which `browser_click` and the agent's other targets and `within` follow too. A
  selector picked inside an open shadow root finds it again only from that root, where `browser_click` does
  not look. The React component comes from the page's fiber, there only in a development build, and its file
  and line from `_debugSource`, which React 19 dropped. Pins follow their elements by looking them up again
  every 400 ms while notes wait, and every 30 ms for a moment after the wheel turns, so an element the page
  moves on its own is outlined late. A pin is cut to every ancestor whose overflow is not visible, up to a
  fixed one, so an absolutely positioned element that escapes such an ancestor is cut anyway, and one a
  sibling covers keeps its pin. Notes not sent yet
  live in the window: closing it, or the browser, loses them.
- **The agent reads into a same-origin iframe only** (`internal/browser/pageinfo.go`, `pagescript/pagescript.go`):
  a page's script reaches a frame's document only on its own origin, so a cross-origin frame's text and elements
  stay out of `browser_info` and ` >>> ` does not step into it; a click at x and y off a screenshot still lands
  there. A frame's text follows the page's, so the 1000-character cut can leave it out of a long page.
- **A sketch on the page is a picture of what the pane showed, and only an agent that reads images sees it**
  (`native/cmd/lich-native/browser_sketch.go`): the strokes are in the pane's coordinates, not the page's, so
  the wheel is held while there are any, a navigation drops them, and a pane resized under them leaves them
  where they were while the page reflows. The picture is the last frame the window received with the strokes
  drawn on it, so a page that animates is caught wherever it was when Send was pressed. It reaches every
  provider the same way, as a PNG's path in the message; what the agent makes of a path is its harness's, and
  one whose model reads no images gets the notes and a file it cannot look at. One sketch a message.

- **A session browser's downloads go straight to the user's Downloads folder** (`session_downloads.go`,
  `downloads_dir_*.go`, `docs/browser-tab.md`): `XDG_DOWNLOAD_DIR` on Linux, `~/Downloads` on macOS, the Downloads
  known folder on Windows, where lich-browser writes each one under a name made unique there. A download still
  running after ten seconds is reported in progress and named again when it ends. No tool lists past downloads or
  cancels one, nothing caps their size, and closing the browser cancels one still running.
- **A dialog a session's page opens holds the page until someone answers it** (`internal/browser/dialogs.go`,
  `webkit.go`, `docs/browser-tab.md`): nothing answers it on its own, so an agent that never calls
  `browser_dialog` and a person who never looks at the pane leave the page frozen, every other agent call failing
  with the dialog's name, until the browser is closed. The agent's click that opened it answers with the page as it
  stood, not as the dialog's answer left it. A dialog the page opens on a timer interrupts whichever call is
  running. The agent hears of a dialog the person
  answered, at most twenty between two page answers, but not of one the agent itself answered. A held page cannot lay
  out, so a pane opened or resized meanwhile shows it at the size it had, and lays it out at the pane's once the
  dialog closes; a screenshot fails until then. A window opened with Open in a window was not tried with a dialog.

- **A file input in a session's page opens the OS file chooser only while a pane shows the page**
  (`internal/browser/files.go`, `webkit.go`): lich-browser hands the page's chooser to lich, which opens the one
  the attach button uses, one file or several as the input asks. An agent's click on a file
  input in a page nobody is looking at leaves the input empty, and no tool fills one; an agent's click while a
  pane shows the page opens the chooser in front of the person. The input's `accept` filter is not passed on: the
  chooser lists every file and the page refuses a type it does not take.

- **Showing code is one file per checkout, in the session's own checkout.** `show_code`, a Ctrl+click on a
  `path:line` and a file picked in the Code tab open the checkout's stage editor, and a new file replaces the one
  on screen, with no history to go back through, and an agent's comment on the lines goes with it. The file on
  screen is saved first, and asks Save, Discard or Cancel only when its save failed or a disk change waits on
  the user; an agent's `show_code` never asks: while the editor is on the stage, or holds such a file, it only
  offers the lines in a toast. A path outside the session's checkout (a dependency's sources, the JDK, another worktree) is refused.
  A session in the sandbox gets that refusal whatever is there (`confinedText`, `internal/project/showcode.go`):
  its path is read as spelled, from the checkout's own path or the one its links resolve to, and only links that
  never leave the checkout are followed, so an absolute link is refused even when it points back inside.
  The terminal underlines by the text alone, because the
  hover runs every frame and cannot touch the disk: a `path:line` naming nothing still underlines, and the
  click answers with a toast, as it does for a host written like `example.com:443`. Only a soft-wrapped path is
  joined. Claude Code and Kiro CLI, measured at 44 columns, break a path wider than the terminal with a real
  line break, so the click reads only the half under the pointer; the other providers are not measured.

- **The stage editor has no find, and an agent's note sits over the code** (`native/cmd/lich-native/stage_editor*.go`):
  it is godemirror v0.9.0's `Editor`, which has neither the read-only `View`'s search nor its widgets under a
  line, so Ctrl+F finds nothing in a file (the Code tab's Text search still finds across the checkout), and the
  agent's `show_code` comment sits in a strip over the code, naming the lines; the session comment box floats by
  its lines instead. A comment waiting follows its lines through edits, the agent's included, while its file is
  open in the editor; a change made with the file closed leaves it on the numbers it had. The editor writes only a file that is UTF-8 on disk (`project.WriteFile`): another encoding is read decoded as
  Windows-1252 and would be written back changed, so saving one fails with a toast. It saves by itself a second
  after the last edit and when it is left (another file, session or node, Close, the window losing the focus),
  so a window that closes loses at most that last second, never asking; a failed save keeps the dot and asks
  only when its text is about to be left. A save first reads the file and writes nothing when it no longer
  holds what the editor read: the disk's change is put to the user instead. An agent that writes in the moment
  between that read and the write is still overwritten. An editor whose checkout row leaves the
  tree (its last session closed) keeps its buffer with no node to reach it until a file of that checkout opens
  again. A disk change made outside any session shows within `editorDiskTick` (5 s) while the editor is on the
  stage, and when it comes back to it. The cursor line's blame (`project.GitBlame`) is read when the file is
  opened, saved or reloaded, never on a timer, so a commit made meanwhile shows at the next of those. Its
  room counts the line's runes as cells, so a line with tabs or wide characters cuts it at the code area's
  edge without the "…".
- **The editor's language servers come from godemirror's catalog, one per server and project folder**
  (`native/cmd/lich-native/lsp_*.go`, `stage_editor_lsp.go`, off while Vim mode is on, where the person's
  Neovim runs its own): a file gets the first server of `servers.Lookup` whose program is on the PATH or among
  those lich installed, started at the nearest folder holding one of its root markers up to the checkout, and
  kept for the window's life; a server whose lspconfig command is computed in Lua (no `Command` in the catalog)
  is never started, a file outside the checkout gets none, and a server that exits is not restarted until the
  file is opened again. Install runs mason-registry's recipe in the background into lich's cache folder
  (`lich/lsp/<server>`), for Go, npm, PyPI and Cargo packages when go, npm, python3 or cargo is on the PATH; a
  GitHub release (rust-analyzer, lua-language-server, clangd and most others) gets no Install yet. A definition
  in another file of the checkout opens in the editor, one outside it read only; a rename's or a code action's
  edits to other files are written to disk as they stand there, so an unsaved change in an editor of another
  checkout is not seen. Find references, the outline and formatting have no place in the window yet.
- **Vim mode is the person's own Neovim behind the editor, not an emulation** (`native/cmd/lich-native/vim*.go`,
  Settings › Editor › Vim mode, off by default): the window starts one `nvim --embed` with the person's config at
  the first key, every editor holds a buffer in it named as its file (so the filetype and its settings apply,
  and the person's plugins and LSP attach as they would), and keys go there through `nvim_input`; lich only draws
  what Neovim reports. It needs Neovim 0.10 or newer on the PATH (`getregionpos`), and the row stays disabled
  without it. While the editor has the keyboard it keeps Ctrl+letter as a focused terminal does: a Ctrl+letter
  hotkey of Settings › Hotkeys answers to Ctrl+Shift+letter there (the row's hint still says "in a terminal"),
  and the other shortcuts, Ctrl+S included, are read before the editor, so a Vim mapping on one of them never
  fires; on macOS the hotkeys are Command and win as they do everywhere. Neovim's grid is never drawn, so a
  floating window, a completion menu or a plugin's UI (a statusline among them) does not show, and only the mode,
  named in Vim's own English whatever 'showmode' says, the command line, the last message and the partial command
  reach the strip under the code; the cursor takes 'guicursor''s shape but not
  its blink or colors; `:w` saves through lich (`BufWriteCmd`); `:q`, `:qa`, `:wq`, `:x`, `:xa`, `ZZ` and `ZQ`
  close the file in lich instead of quitting Neovim (the command line is swapped for lich's at `CmdlineLeave`),
  `:qa` closing only that file, and a `:q` over changes not yet saved fails with E37 as Vim's does (an
  auto-save clears 'modified'); a Neovim that quits anyway (`:cq`, a plugin) restarts at the next key with the
  buffers rebuilt from the editors' text, losing undo, registers and marks; the search's matches ('hlsearch',
  'incsearch'), a `:s`'s pattern and its 'inccommand' preview (run by Neovim on a scratch copy of the visible
  lines, so `~` and `:&` take the last preview's replacement once one is abandoned), the matchparen pair and, when
  the person's config lights yanks itself, a yank's flash are laid over the text on the visible lines only, and
  one broken over a wrapped row is not; a message of many lines (`:ls`, `:reg`, `:messages`) shows its last
  15 in the strip, with no pager; the completion menu is Neovim's popupmenu (Ctrl-N, Ctrl-X Ctrl-O, which an
  attached LSP fills, and the built-in LSP completion), drawn by lich under the word, each item's kind a badge
  (LSP's kind names and Vim's letters, an unknown one a dot), its detail (the item's menu) at the right and the
  chosen item's info beside the menu as plain text, Markdown fences dropped and cut at 14 lines; a plugin that draws its own
  floating windows (nvim-cmp, blink.cmp) shows no menu, and the command line's completion is not drawn; a file whose filetype has a server in vim.lua's
  short table (gopls, typescript-language-server, basedpyright or pyright, rust-analyzer, clangd,
  lua-language-server, jdtls) gets it started by lich, with completion as you type, when the person's config has
  attached none 1.5 s after the file opens, and the strip names the servers attached or the one not on the PATH;
  a server lich started that exits before attaching (a version manager's shim with no version for the folder)
  shows as "failed to start", with the first line of its stderr as lsp.log keeps it in a tooltip, while one the
  person's config started and lost leaves the strip silent; a missing or failed gopls, basedpyright or
  rust-analyzer offers Install when go, pipx or pip, or rustup is on the PATH, which runs the install in the
  background at the project, the strip saying so, and starts the server once it ends; a failed install shows its
  output's last line in a tooltip and the rest in lich-native.log, and an installed server that lands outside the
  PATH (go install's GOBIN, pip's user folder) still shows as not found (clangd, lua-language-server and jdtls come from the system's package manager, and get no Install); Settings › Editor › Vim mode › Edit config opens init.lua or
  init.vim of the config folder Neovim reports (NVIM_APPNAME and XDG_CONFIG_HOME followed), writing an empty
  init.lua where there is none, and saving any file under that folder restarts Neovim, as Restart Neovim in the
  palette does;
  a click moves Vim's cursor and a drag starts a characterwise Visual selection, but
  the wheel only sets the top line, and with wrap off a long line never scrolls sideways to the cursor; a smooth
  scroll of the config (snacks.nvim's, mini.animate's) is off in lich's buffers, since the editor follows every top
  line Neovim reports. A click, a wheel or a save that reaches Neovim while it waits for the rest of a typed
  command (a count, an operator's motion, the character of an `f`) cancels that command with Esc, as a click does
  in Vim: Neovim answers no other call until the command ends. A key typed while Neovim is still starting is lost.

## Languages

- **The prompt language reaches a running session only through lich itself** (`internal/prompt`): text lich
  composes in its own process (relay messages, nudges) follows the setting at once, but anything composed
  inside the session (the `lich` CLI, its MCP results, the plugin's hooks) reads `LICH_PROMPT_LANG`, which is
  fixed when the session spawns. Change the language and an open session can get relay messages in the new
  language and CLI output in the old one until it is restarted. The spawn briefing is likewise fixed at spawn:
  Claude Code and oh-my-pi take it on the command line that appends to their system prompt (`briefingFlags`),
  Codex as a `developer_instructions` override and Kiro CLI from an `agentSpawn` hook. opencode, Crush and
  Antigravity read lich's MCP instructions instead, composed at spawn too (`LICH_PROMPT_LANG`), and Cursor CLI's
  is unmeasured (the bullet above on Codex and Kiro CLI, under Relay). MCP tool
  descriptions, `--help` and error returns stay English in every language. A usage-limit continuation parked
  before the setting changed keeps the language it was parked in.
- **Some interface text stays English in every language**: the exit marker written into a terminal's scrollback
  (`exitMarker`, `native/cmd/lich-native/terminal_exit.go`), because it is data in the replay and not a label;
  the `Session N` label a session gets when nothing names it (`internal/spawn/spawn.go`), because
  it is persisted and would otherwise change language on the next launch only for the rows made afterwards;
  every error and the output of `backend.ErrorText`, which show backend and library text as it came; the
  CHANGELOG group labels in the What's new dialog (`native/cmd/lich-native/settings_updates_notes.go`), which
  render a file that is English;
  and MCP tool descriptions and the `lich` CLI's `--help`, which agents read and which do not follow the prompt
  language either.

## Developing lich

- **A test that writes a script and runs it writes it with `testexec.WriteFile`**, never `os.WriteFile`: a
  parallel test's fork inherits the descriptor still open for writing, and the exec then fails with "text file
  busy" (golang/go#22315; 16 runs in 200 of the Antigravity fork test with `-cpu 8`, measured 2026-12-27). Nothing
  checks it: a new test can use `os.WriteFile` and pass for months.
- **The gate run inside lich kills lich's window** (measured 2026-10-10): `go vet`, `go test ./...` and the
  cross-compile loop started together from a session ran the machine out of memory, and the lich window died
  with SIGBUS; the window took the session that ran the gate down with it. `/tmp` is tmpfs on many distributions, so the Go
  build's temporaries count as RAM too. Nothing in lich bounds what a session spends; a
  session's own scope (Spawn, start and resume) only keeps the kill off the window. The way around it is
  in CLAUDE.md › Local Gate: every step through `.claude/skills/lich-build-dev/gate.sh`, which puts the steps of
  every session in one systemd slice with a single memory and CPU limit sized from the machine, with
  `GOTMPDIR`/`TMPDIR` on a short path on disk (`/var/tmp/lich-gate`; under `~/.cache` the sandbox suite's
  Unix sockets outgrew the 108-byte limit); there a step over the limit is the one killed. macOS and Windows have no
  equivalent here.
