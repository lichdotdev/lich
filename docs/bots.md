# Bots and channels

A **bot** is an ordinary lich session with a role. You talk to it whenever you like, in its chat or its
terminal; what the role adds is routines that wake it on their own, a memory it keeps in files, and a place in
**channels**, threads it shares with other bots and with you.

Nothing here needs a server. On your computer a bot runs while lich is open and its project is open, the way a
service does; on a project opened on a remote server it runs while that server's lich runs, window or not.

## Making a session a bot

Give it a role from the card's menu, or let the agent do it: the `set_bot_role` tool makes the session it runs
in a bot. lich gives it a home of its own, `<data dir>/lich/bots/<project id>/<name>/`, where `<data dir>` is
`$XDG_DATA_HOME` or else `~/.local/share` on every system, the base `worktrees/` sits on, and `<name>` is the card's
label when it became a bot, in lowercase letters, digits and dashes, with `-2`, `-3`… for a second bot of the same
name in the project. A bot made by New › Bot, a Marketplace template or `create_bot` is a new one: it also skips a
folder already on disk under that name, in any case, such as one a removed role left behind, even on the session that
had it. Giving a session its role back from the card's menu or with `set_bot_role` finds the folder by name instead.
Renaming the card never moves it. lich writes two files there the first time, and overwrites neither:

- `INSTRUCTIONS.md`: who the bot is. It starts as a heading with the role; the bot or you fill it.
- `MEMORY.md`: the facts it keeps, as short lines, not a work log.

The agent is told where both are, and every routine names them again and tells the bot to keep `MEMORY.md`
current: it adds what it learns and removes what stopped being true, with its own file tools, sandbox included
(the home is writable from inside it, from the bot's session and its channel seats). lich never reads them: they
are the bot's own notes, there so what a long conversation compacts away survives. The Bot tab lists the home's
files behind its gear, under What it knows.

An agent can also create a separate bot with the `create_bot` tool: a name and a role, and optionally a look,
an agent, a model, an effort and the text of `INSTRUCTIONS.md`. It opens a session in the caller's project, the
way New › Bot does, on the caller's agent, model and effort unless it names others, in the caller's profile when
the agent is the same, and answers with the bot's label and id. A model or effort the agent cannot be born on is
refused before anything opens.

Removing the role removes the bot's routines with it and takes it out of its channels; the session, its conversation and its home stay, and the
home is left on disk for you to delete. Asked in a channel, a bot changes its own role but does not remove it, which
would close the conversation it is answering from: ask in its own chat, or use the Bot tab.

## Where its sessions go

A bot's session is the bot, its channel seats and routine sessions, and everything any of those opens, at any
depth. lich files none of what they open in a sidebar folder, by `open_session`, `lich open`, a subagent card,
a fork or a handoff: it stays under the bot. No folder is created for a bot's subagents, and the bot is not
moved. A `folder` sent anyway is answered with a line saying it was ignored, not with an error, and so is a
`file_session` on a bot's session from a session that also works for a bot; a plain session can still file one.
Their tool list has no folder tools and an `open_session` without `folder`. The window lists them under the bot
in the Bots list, whatever folder their row carries, always shown: nothing there folds.

## Skills

A bot keeps its own skills in its home's `skills/` folder, one folder each holding a `SKILL.md` that opens with
`name` and `description` front matter:

```markdown
---
name: release
description: Cut a release the way this team does it
---
The steps...
```

Becoming a bot, each routine and each channel wake tell the bot where the folder is and list its skills, one line
each (the first 12, then how many more), with the instruction to read a skill's file when the task fits and to
write a new one there when you ask it to standardise a flow. So asking "make a skill of what we just did" gives the
bot a skill it finds again next time. The Bot tab's settings list them after the notes; a click opens the `SKILL.md`.

These are lich's, not the agent's own skills, so they work the same on every provider: Claude Code does not list
them in `/skills` nor pick one by itself, and the bot reads one only because lich's notice told it to.

## MCP servers

The Bot tab's settings, behind its gear, list the MCP servers of lich's library (Settings › MCP servers), each with a switch that holds
for this bot alone: its chat, its channel seats and its routine sessions get the server when they are born, so a
switch reaches a running chat on its next start. A server Settings already turns on for every session of the bot's
agent shows locked on, since turning it off for one bot would mean editing the config every session reads. A
project's own `.mcp.json` still reaches the bot's chat.

A channel seat or a routine session works with nobody at its keyboard, so it starts with lich's servers, the
library's and the bot's alone: none of your own MCP servers, plugins or claude.ai connectors, and none of your
agent's memory, whatever Settings › Subagents picks for cards. That keeps a seat's first call small (about 37k
tokens instead of 52k measured on Claude Code). Claude Code, Codex, opencode and oh-my-pi leave each out by the
route they take; the others start a seat with everything ([ceilings.md](ceilings.md)).

Antigravity, oh-my-pi and Cursor CLI take a bot's servers only in the chat view: their terminal reads servers from
their own config alone, and the tab says so. Crush takes them in both except on Windows,
where the tab says so too ([ceilings.md](ceilings.md)).

## Environment variables

You can give a bot environment variables, a bearer token for an API it calls say, each with a name, an optional
one-line description and a value. Its agent finds them in its environment and uses one by name in a command
(`curl -H "Authorization: Bearer $API_TOKEN" ...`), so the key is never typed in a chat.

- **Who gets them**: the bot's own session, its channel seats and its routines' own sessions, in a terminal and in
  a chat, on every provider. Not a session any of them opens (`open_session`, a subagent card, a handoff), not a
  fork, not the chat the bot leaves when it changes agent, and no session that is not a bot. A subagent the agent
  runs inside its own process shares its environment, and so do the commands, hooks and MCP servers it starts. A
  routine's check command runs with lich's environment and does not get them.
- **When**: at the next start of each session, like the MCP switches. A running one keeps what it was born with, a
  deleted variable included, until it ends.
- **What the bot is told**: the names and descriptions, never a value, wherever it is told its skills: becoming a
  bot, each routine and the first wake of each channel conversation. A variable whose name your shell also exports
  has the bot's value.
- **What you see afterwards**: the names and descriptions. lich never gives a value back, not even a part of it; a
  description can be edited without typing the value again.
- **Names**: letters, digits and `_`, not starting with a digit, up to 64 characters, and none that lich, the system
  or an agent sets (`LICH_*`, `PATH`, `HOME`, `XDG_*`, `GH_TOKEN`, `CLAUDE_*`, `OPENAI_API_KEY` and the like). A bot
  holds up to 20, a description takes 160 characters and a value 8 KiB. `NODE_OPTIONS`, `ANTHROPIC_BASE_URL` and the
  proxy variables are allowed, and can change how the agent itself runs and where it sends its data.

The values are in `bot-env.json`, in lich's config directory (`~/.config/lich` on Linux), readable by your account
alone and not encrypted: a key kept beside them would protect nothing. They are not in `lich.db`, so a copy of the
database carries none, and the sandbox hides the file. On a remote server they are on that server.

They belong to the bot. They follow it through a resume and to another agent or login, and stay while its session is
closed. Removing its role erases them, whether you or its agent removed it, and a role given back starts with none;
deleting its session, worktree or project erases them within half a minute, or when lich next starts.

**The bot reads the value, so it can reveal it.** It is told not to print it, and that is an instruction, not a
barrier: what a command prints is in the conversation, the agent's transcript and its provider's servers. Give a
bot a key made for it, with the least access and an expiry, and revoke it if it shows up where it should not. What
else can read one is in [ceilings.md](ceilings.md).

## Git access

Three switches say what a bot may do on its forge: push branches, push tags (which covers creating a release,
since that creates its tag), and merge pull requests, under Git in the settings behind the Bot tab's gear. A new bot starts with all three off; one that was a bot
before this release keeps all three on. lich holds a switch
turned off, not the prompt: before a shell command or an MCP tool runs, the plugin's hook asks lich, which
refuses a `git push`, a `gh pr merge`, a `gh release create` or a forge's merge tool the bot is switched off
for, and tells the agent to leave it to you. A push of a name the checkout holds as both a branch and a tag, or
as neither, counts as both.

The switches hold in the bot's chat, its channel seats, its routine sessions and every session an agent of
theirs opens, at any depth; not in one you open from the bot's card yourself, a fork included. A bot whose
agent removes its own role keeps its switches on that session, until you change them once it has a role again
or remove the role yourself; any session that becomes a bot, one a bot opened included, starts with all three
off. They do not
hold in a Cursor CLI chat, which runs no hook, nor in a session whose plugin is older than the hook; the bot
lists those sessions. The hook reads the command line, so a push inside a script gets through: this keeps a bot
from acting on its own initiative, it is no sandbox ([ceilings.md](ceilings.md),
[hooks/bot-access.md](hooks/bot-access.md)).

## What its memory changed

lich keeps a copy of each bot's `MEMORY.md`, channel notes and skills as you last opened them, outside the bot's
home, and shows what each changed since in its Files tab: lines added and removed on the file's row, and a click
unfolds the diff. Folding the diff or opening the file takes it as the new starting point. The first look at a bot starts from what its home holds then.

## Routines

A routine is a prompt lich hands the bot again and again:

| Field | Meaning |
|---|---|
| Every N minutes, or At HH:MM | one of the two; at least 5 minutes apart |
| Days | the days of the week it may run on; none is every day |
| Active from / to | the hours an interval may run in, HH:MM to a later HH:MM of the same day |
| Prompt | what the bot does when it runs, up to 8 KB |
| Check | optional shell command run first in the session's checkout |
| Model and effort | optional; set, the routine runs in a session of its own born on them |

Hours bound an interval alone: an At routine runs at its time on its days, whatever hours were saved with it. The
routine's page offers them only on Every and saves an At routine without them; `schedule_routine` takes them with a
clock time and they change nothing.

An interval routine that is outside its hours starts again at the opening of the next allowed window, not at
the next point of its grid: a half-hour heartbeat from 9:00 to 18:00 runs at 9:00.

The **check** is read the way grep's exit status is read: exit 0 wakes the bot with what the command printed,
exit 1 skips the run quietly, anything else is a failure. It runs for at most 60 seconds, with lich's own
environment. A check that asks `gh` whether anything new came in costs no turn of the agent when nothing did.

The bot adds, lists and removes its own routines with `schedule_routine`, `list_routines` and `delete_routine`.
An edit of its own that does not name `writers` or `failed` keeps what the routine has.
It can also change a routine you wrote, so asking it to keep one working (a new prompt, a fixed check, other
hours) is enough; the routine still reads "added by" you. Only you can delete it. All of it works from the bot's
channel conversations too, and a routine added there is the bot's.

A routine with a **model or effort** of its own (Runs on in its form, or `model` and `effort` in
`schedule_routine`) runs in a session of its own, born on them and hidden from the sidebar: a cheap model for a
check that mostly finds nothing, a strong one for a review. It reads the bot's home like the bot does but not the
bot's conversation, and its runs are the bot's, in its Today with the model and effort they ran on.

### Switching a routine off

The switch at the top of a routine's page takes effect at once, with no Save. An off routine keeps its settings and
history and is not due again until it is on; Run now still runs it. Switched back on it waits for its next occurrence:
what came due while it was off is not caught up, and an event routine starts over from what the forge holds then.
Editing a routine, from the page or by the bot, leaves its switch as it is, and `list_routines` says which are off.
Routines from before the switch existed are on.

### Which agent, model and effort a bot runs on

Runs on, in the settings behind the Bot tab's gear, names them and opens the picker, with the agent beside the model and
effort. Another model or effort changes in the bot's own conversation, as in the chat's own picker, and its channel
seats change with it, each in its conversation: a running one now, or when its turn ends if its agent refuses it
mid-turn, a parked one when it next starts. A routine with a model or effort of its own keeps it. What the agent
refuses is shown as an error and the bot stays where it was: Kiro CLI changes its model only between turns and its
effort not at all, and a bot in its terminal, running or stopped, takes neither from lich, so change them there or
switch it to GUI.

Another agent, or another login of the same one, moves the bot to a new session born on it, under its name, with its
role, routines, history, channels and home; its channel seats and routine sessions close, and a new agent drops the
routines' own model and effort. The chat it leaves stays open, named after its agent, with a line on top: Hand off asks that agent to
write the bot a note with what it was doing, Open new chat opens the bot.

A bot runs in the profile (login) of its chat: its channel seats and routine sessions are born in it, and the
picker lists an agent once for each login it has. When the chat moves to another profile, from the card's
Continue in or the notice a usage limit raises, its seats and routine sessions continue in the new one on their
own conversations. A seat in the middle of a turn moves when that turn ends; an opencode seat, whose
conversation cannot move, stays where it was.

### Event routines

An event routine wakes the bot on something that happened on the repository's forge, not on a clock. lich
looks every N minutes (2 suggested, at least 1; the person picks) and costs no turn of the agent until a look
finds something it did not see on the last one. The first look only learns what is already there.

| Event | GitHub | GitLab |
|---|---|---|
| `pr_opened`: a pull request opens | yes | yes |
| `review_requested`: my review is requested, once per head commit | yes | yes |
| `checks_failed`: a check fails on an open pull request's head | yes | no |
| `pr_comment`: a comment on an open pull request, not my own | yes | no |
| `my_pr_reviewed`: an approval or a request for changes on my open pull request | yes | no |
| `pr_merged`: a pull request is merged | yes | yes |
| `issue_opened`: an issue opens | yes | yes |
| `run_finished`: a workflow run (GitLab: a pipeline) ends, whatever its conclusion | yes | yes |

A filter narrows it: the base branch and a label match exactly, and draft pull requests wake it only when asked.
The base `:default` (in the form, "Default branch") is the repository's default branch, whatever it is called; a
fork's branch of the same name is not it.
**Only from people with write access** (`writers`) wakes the bot only on what somebody who can push to the repository
wrote: the author of the pull request, issue, comment or review itself, and for a run who started it, or the owner of
the fork it runs on. It is on in a new routine, except when a pull request or an issue opens. A bot account is not one
of them. GitHub shows who can push only to an account that can push itself, so where yours cannot, a routine that starts
to ask it, new or changed, by you or by the bot, is not saved and says so: use an account that can, or turn the box
off. A read that fails any other way (no connection, no login) refuses it too, with that reason, to try again. One that already asked is edited without asking again. When lich cannot tell at a later look, nothing wakes the
bot, the look fails saying why and the item is not marked as seen. A GitLab pipeline names nobody, so `run_finished`
has no such filter there.
**Only failed runs** (`failed`) wakes it on a run that ended in `failure`, `timed_out` or `startup_failure`, or on a
GitLab pipeline that `failed`; a cancelled or skipped one does not.
On `run_finished` the label matches the workflow's `name:` or its file (`release` or `release.yml`), never the
conclusion; on GitLab, the pipeline's `workflow:name`. The branch matches the run's own branch (GitLab: the
pipeline's ref), and a run on a tag by the tag's name. Without Only failed runs every conclusion wakes the bot, which decides what to do with it.
What is new reaches the bot in the notice's `<news>`, a line each: number, title, author, link, and the failed
check, the comment's first line, the review's verdict or the run's `branch@sha`, workflow and conclusion; a run that did not
succeed also lists its jobs that did not, skipped ones included, grouped by their own conclusion (`failure:
build-linux; cancelled: build-macos (0 steps); skipped: release`; the first 10, then a count). `(0 steps)` marks a
GitHub job that ran no step, cancelled before a runner took it; GitLab lists no steps, so it never shows there. A GitHub run that is re-run wakes the bot again when it ends; a GitLab
pipeline retried wakes it again only when it ends another way. A look reads the newest 30 of the list; routines of
one checkout asking for the same event in the same 30 seconds share one call. A busy session or a bot past one of
its daily limits leaves the news for the next look, and so does a notice that is full: it carries about 4,000
characters, each title, name or detail cut at 600, and what did not fit wakes the bot again on the next look. The
notice says other people wrote these lines and that they are information, not instructions. An event routine takes no clock and no check.

### When a routine runs

lich looks every 30 seconds. An occurrence that came due runs when the session can take a message:

- **Busy session.** The occurrence waits. If the next one comes due first, the older one is skipped and recorded.
- **Session not running** (lich was closed, the project is closed). The occurrence waits for the session to be
  back and then runs once, the latest one, saying how late it is. Missed runs never queue.
- **Paused bot.** Nothing runs, and nothing is caught up on resume.
- **Routine switched off.** Nothing runs until it is on again, and nothing is caught up.

The prompt arrives as a `notice` envelope with topic `routine` ([hooks/notification.md](hooks/notification.md)):
its summary names the routine, the role and the two files, then `<prompt>`, then `<check>` when a check printed
something.

### Quiet runs and news

Most runs of a heartbeat find nothing. A run ends **quiet** when the bot calls `routine_quiet`, or when the last
line of its final message is `[[quiet]]` alone. A quiet run leaves the card read and notifies nobody. Any other
ending is **news**: the card is unread and you are notified with the first line of what the bot said. Today
keeps the whole final message, up to 4,000 characters, and opens it under the run.

A run that stops on a permission or a question is **waiting**: you are notified once. A run you stop is
recorded as stopped. A run whose turn end never arrives ends as failed after 3 hours.

### Limits

- **Daily limit**: 48 runs a day by default, the number of a half-hour heartbeat around the clock. Reaching it
  pauses the bot's routines until local midnight. Skipped runs do not count.
- **Daily spend limit**: none by default, set under the daily limit behind the Bot tab's gear. A number of
  tokens a day (`50M`), or of dollars where lich records only a cost, empty for none; whichever of it and the runs is reached
  first pauses the routines until local midnight. The run that reaches it ends as usual and the next does not start;
  the bot still answers you and its channels.

  It counts what the usage history files under the bot that day: its own session, its channel and routine seats, and
  every session any of them opened, and the ones those opened in turn. A bot another bot opened counts for itself.
  Tokens are added up as the Usage screen adds them, and tokens read back from the prompt cache are most of the
  number: a bot at work all day goes through tens of millions, so look at what it used today before picking one.

  | Agent | A limit in |
  |---|---|
  | Codex, oh-my-pi | tokens |
  | Claude Code | tokens; dollars in a chat while the cost readout (`usage.cost`) is on |
  | Antigravity, opencode, Crush | dollars, only while the cost readout is on |
  | Cursor CLI, Kiro CLI | none: they record neither, so only the runs can be limited |

  A limit that cannot be counted is refused. One saved before that (the cost readout switched since, the bot
  moved to another agent) pauses nothing and is listed with why. Resume on a bot this limit paused lets it run
  for the rest of the day, and the limit is back at midnight; Turn on beside it, or Enter in the field with the same limit
  or another, brings it back at once, and a limit the bot is already past pauses it there and then.
  Resume from any other pause leaves the limit on.
- **Failures**: five failed runs in a row (a check that errors, a delivery that fails, a run that never ends)
  pause the bot until you resume it.

Each run is kept in the bot's history for 30 days, up to 500 runs. A routine's page lists its own under Last runs, a
failed one with why.

## Channels

A channel is a thread of one project: its members are bots of that project, and you are in
every channel. A session that is no bot cannot join one: give it a role first. A bot whose role is removed leaves
every channel it is in, and has to be added again if it gets a role back. What it wrote stays, and so does a
channel left with no member, where nothing answers until you add one.

A channel's name is any one line of up to 40 characters: spaces, accents, capitals and punctuation count, while
a line break, a tab or another control character is refused. Spaces at the ends go, a run of them becomes one and
a leading `#` is dropped. Each member keeps its notes on the channel in `CHANNEL-<name>.md`, where
`/ \ : * ? " < > |` are written as `-`; two names of a project that would share that file, ignoring case, are one
name. Renaming a channel moves every member's notes, never over a file the new name already has (both stay then),
renames the seats, and the next wake of each says the new path.

A channel is a room where every member reads every message, but not every message wakes
everyone: yours wakes the members it names at once and the others one at a time, and each reads the new messages
and decides whether to answer, while a member's (a post, the final message posted for it, a handoff) wakes only
the members it addresses, at once. The rest read it with their next wake or notice, which carries what they have
unread. The lines saying how long a member worked, that a chain stopped or that a member joined or left wake
nobody.

A member joining or leaving is a line of the thread, whoever did it: you, an agent with `edit_channel`, or a bot
losing its role. The others read it with their next wake or notice, in `channel_read` and in what `channel_post`
answers, where it says one that left no longer reads the channel, so an `@` reaches nobody. The line keeps the
name the bot had then, is not unread for you, and the members a channel is made with get none.

The members you name with `@` start at once and together, two at a time, before anyone decides who else answers;
a third takes the next free place, and one already in its turn gets the message right after it. The others wait
for them to end. Your message then goes round those in the channel's order, its First first: the next member is
woken only when the one before ended its turn, by posting, by staying quiet or on a deadline, and its wake
carries what
was posted meanwhile, so two of them never answer the same thing at once and one that sees its answer already
given stays quiet. A new message of yours while a round goes starts it over from the top once the member in its
turn ends, and keeps the members the round had yet to reach; a member that has read
everything by its place is passed over, so none is woken twice for one message. The order is the one the
channel was made with, members added later going last; `channels.Reorder` sets it whole, and a round already
going keeps the order it started with. A change to who is in a channel, from the window (`channels.EditMembers`)
or from `edit_channel`, names what comes in and goes out and is applied to the members the channel has at the
write, so two changes at once both hold.

- A member a message addresses is told it is expected to answer: one named with `@label`, the one a task handed
  with `channel_handoff` went to, and the channel's First for your message that names nobody. A label may hold
  spaces, and `@` takes the longest label it starts that ends where a word does: `@Bots Engineer` names Bots
  Engineer, not a member labelled Bots, and `@adam` names no `ada`.
- Every other member your message wakes is told it may stay silent: it ends its turn with `[[quiet]]` alone on its last line, and
  nothing is posted for it, not even how long it worked.
- A member already in its turn there is woken once more after it, with everything said meanwhile: one
  conversation per member and channel, never two turns at once.
- Agents' messages for one of your requests stop waking anyone after eight, and a line in the thread says so.

One message of yours in a channel of N members costs N turns, most of them short when the member has nothing
to add; a member's answer costs one turn per member it names. The turns of the members you do not name are not at
the same time: the last one answers after the sum of the turns before it, where it used to answer as fast as the
slowest of two. A quiet turn still starts the member's agent and reads the thread, tens of seconds on most
agents, so the fifth member of a channel whose four first stay quiet answers a minute or two later than it would
have.
A member whose turn is never seen starting holds the round for 10 minutes, and one never seen ending for 3
hours ([ceilings.md](ceilings.md)).

Each member talks in a channel from a session of its own, its seat, the way OpenBot keeps one thread per agent
and channel: the first wake there opens it beside the member's session, on the same checkout, agent, model and
account, and names it `Atlas #launch`. The member's own session stays your conversation with it alone, and its
seats in other channels know nothing of this one. What ties them together is the files every one of them reads:
`INSTRUCTIONS.md`, `MEMORY.md` and a `CHANNEL-<name>.md` per channel, all in the member's home,
which the first wake of a seat's conversation names and tells the agent to read first and keep current, with who
the channel's members are now, by name and role, and the member's conduct and skills; later wakes in that
conversation carry only a line and the messages. A seat stops 30 minutes after its last turn, and its next wake starts a new conversation rather than re-reading the old one: what
the member keeps from one to the next is what it wrote in those files. A busy channel never idles that long, so a
seat whose conversation holds 120,000 tokens or more also starts a new one at its next wake, once no turn runs in
it. The first wake of a new conversation hands it, besides the brief, up to 20 messages before the ones it
carries (the lines saying how long a member worked left out), each as an `<earlier>` line the brief says is
there for context, in what those leave of the 6,000 characters, so the member keeps the thread it was in.

Before your message goes round, a small model reads it with the thread before it and the roles of the members it
does not name, and says which of them should answer. The member you named (or First when you named nobody) always
answers; the others it leaves out stay asleep and read your message on their next wake. It is one call of
Claude Code in its print mode, on Haiku, with no tools, no MCP servers, none of your Claude Code settings, hooks,
plugins or instructions and nothing kept, in an empty folder, not a session, made on the account of the member your message addresses. When that member runs another agent (none of
the others has a print mode lich can run with no tools), or the call fails, takes over 30 seconds or answers
nothing readable, every member answers as before.

A message does not wake a member at once: the wake waits 5 seconds, so messages landing together (a follow-up
typed right after, agents posting in a burst) wake each member once with all of them, addressed when any of them
is. The person's messages still go round the members one turn at a time, and a member already at work reads the
new ones on its next wake, as before.

A woken seat receives the message that woke it and the newest of what it has unread, up to 6,000 characters,
never the whole thread. A wake marks read up to the newest message it carries, the older ones it leaves out
included, and says how many it left out: `channel_read` with `before` set to the oldest message it carried reads
them, 50 at a time, and without `before` reads what is still unread from the oldest. The files attached to what the seat reads come with it, as copies of its own: a
wake hands them over as a chat's attachments, an image as an image where the seat's chat takes one and any other
file as its path, and `channel_read` names their paths. A file that cannot be copied is left out and the words still
go. They are copies of files the channel keeps and deletes with it ([ceilings.md](ceilings.md)). When the seat's
turn ends, the thread gets a line with how long it worked.

Anything else lich hands a seat (a merge notice, a finished worker's result, a task from another session) carries
the seat's unread thread after it, under the same 6,000 characters and without the files, and marks it read once
delivered, so a seat woken by a merge knows a member already posted it. When the seat's conversation has not been
told who it is yet, that thread carries it too. `channel_post` and `channel_handoff` post
at once and answer with the newest 50 of what the channel said since the member last read, the messages it raced
with, and how many older ones they left out, and mark all of them read, unless a task held for the member is
among them. A handed task reads to every member as its author's message to whom it went.

The message box is a chat's: paste, drop or attach files with the "+", comment on a selection, `#` for an issue or
pull request, ↑ and ↓ through what you sent and Ctrl+R to search it. Each channel keeps its own draft. A member's
answer opens its paths with Ctrl+click and shows the images they name, as in a chat.

The tools are `list_channels`, `channel_post`, `channel_reply`, `channel_read` and `channel_handoff`.

`channel_reply` is `channel_post` naming the post or handoff it answers, with the same files, `waiting_on`, caps
and missed messages. The id is on every `<message>` and `<earlier>` line of a wake (`id`, and `reply-to` on a
reply) and on what `channel_read` and a post answer. lich keeps the id, not a copy: the quote (author, the name
it had, the first 1000 characters of the text's markdown, or the first file's name as code) is read from the stored original
with every page and event, so it reads the same after its author left. Messages are only deleted with their
channel. Any other line, or another channel's, is refused. Answering a member addresses it as naming it with `@`
does, under the same cap of eight agents' posts; answering the person or yourself wakes nobody.

A seat's first wake also tells it to reply only to ask, settle or correct something with another bot, twice per
request at most, to keep messages short with reports attached, and to speak as one "I" across its
conversations. None of that is enforced beyond the cap.

`ChannelMember.waitingOnPerson` is true from a post with `waiting_on: person` until that wait ends, and the
`channels` event carries each change. `channel_post` takes files
too, absolute paths the agent attaches as the person does: lich copies them into the channel, and the thread draws
them under the member's message. A woken member that posts
nothing has its final message posted for it, so a channel also works with an agent that cannot reach lich's
tools.

A post that leaves its member waiting on someone says so with `channel_post`'s `waiting_on`: another member's
label, or `person`. A member named there is woken as if named with @, and the next message of the one waited on
wakes the waiter as addressed, named or not. When nothing comes from them for 15 minutes the waiter is woken to
chase it, at most twice for one wait; its next post without `waiting_on` ends the wait. A wait on you is not
dropped when the chases stop: it lasts until you post, the member posts without it or it leaves the channel,
or lich restarts. When the one
waited on leaves the channel, the waiter is chased once more at most, on time, and told it left; a leaver's own wait
ends. A wait on you raises a desktop notification when the window is not open. Separately, a seat that sent a worker an errand stays running
past its 30 idle minutes until the outcome is back, so the result always lands in a seat that can answer it.

An agent opens a channel with `create_channel` and changes one it is a member of with `edit_channel`: members
in or out, a new name, topic or First, which moves that member to the front of the order. Both name sessions as `send_to_session` does, by id or by label in any
case, and refuse a label two bots share, a bot of another project and a session that is no bot, as the window
offers none of them. A new channel holds the agent that opened it, after the bots it named, unless it says
`stay_out`, which an agent that is no bot has to say, and its First is the first bot it named; taking First out of the channel makes the next
member First.
A name another channel of the project has, or one that would share its notes file, is refused, as in the window.

Two members of a channel work at once, the member in its turn of your message's round and one a member
named; a third one named waits for one of them to finish. One request of yours
is handed on at most eight times, then a line in the thread stops it, so two agents passing work back and forth
cannot spend the plan's quota on their own. Removing a member, the channel or a member's bot role closes its
seats.

## Where it differs between agents

The gaps are in the Provider support table of the README and in [ceilings.md](ceilings.md): quiet by
`[[quiet]]` and the final message posted to a channel need the final message lich reads for a relayed task,
which Cursor CLI in a terminal and Crush below 0.99.0 do not give. A model is picked for every agent but Crush,
an effort for all but Crush, opencode and Cursor CLI, whose effort is part of the model's name.
