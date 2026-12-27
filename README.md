<div align="center">
  <img src="docs/media/appicon.svg" alt="lich" width="88" height="88" />
  <h1>lich</h1>
  <p><strong>English</strong> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.es.md">Español</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a></p>
  <p>
    <a href="https://github.com/lichdotdev/lich/releases"><img alt="Release" src="https://img.shields.io/github/v/release/lichdotdev/lich?color=4285F4&label=release" /></a>
    <img alt="Platform" src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-333" />
    <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-AGPL--3.0-blue" /></a>
    <a href="https://github.com/sponsors/omartelo"><img alt="Sponsor" src="https://img.shields.io/github/sponsors/omartelo?color=ea4aaa&logo=githubsponsors&label=sponsors" /></a>
  </p>
  <p>
    <strong>The agentic development environment.</strong><br/>
    Claude Code, Codex, opencode and five more coding agents in parallel, one git worktree per session, in a chat or a terminal, with an editor, the diff and the pull request in one window.
  </p>
  <h3><a href="#install">Download lich</a> · <a href="https://lichdotdev.github.io/lich/">lichdotdev.github.io/lich</a></h3>
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/chat-light.gif" /><img src="docs/media/window/chat-dark.gif" alt="A chat session at work: the task typed into a new chat, the agent's tool calls folding into one line, its edits listed with their line counts and the Review dock filling with the diff" width="1000" /></picture>
  <!-- sponsor-logos: company logos go here, between the screenshot and Features -->
</div>

## Features

<table>
<tr>
<td width="50%" valign="middle">

### Chat with the agent

Each session is a chat: tool calls fold into one line, every edit is a line you open into its diff, and a permission or a question waits for one click or key. Type `/` for the agent's commands, `@` for a file, `!` for a shell line. Prefer the CLI's TUI? The **GUI | TUI** switch moves the same conversation into the terminal and back.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/waiting-light.webp" /><img src="docs/media/window/waiting-dark.webp" alt="A chat whose agent waits for permission to run a command, with Allow and Deny, and the file it just wrote open in the Review dock" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### An editor that knows your code

Open any file on the whole stage. Errors, completions, docs and go to definition come from the language server on your `PATH`, the line under the cursor names who last changed it, and Vim mode runs Neovim with your config.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/editor-light.gif" /><img src="docs/media/window/editor-dark.gif" alt="The editor with gopls underlining a typo and its diagnostic in a tooltip" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### A worktree per task, the diff beside it

Branch a session off any base and lich copies your `.env` files and gives it a free dev-server port. Read what the agent changed next to its chat, comment on the lines that need work and send every note back as one prompt.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/review-light.webp" /><img src="docs/media/window/review-dark.webp" alt="A chat with its edited files and an inline diff, and the Review dock showing every change of the worktree" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Install and sign in from the Welcome

The first launch installs the agents you pick with each vendor's installer and signs in to each one. lich has no account and no API key.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/welcome-light.webp" /><img src="docs/media/window/welcome-dark.webp" alt="The Welcome: each agent as a book with Install or Sign in" width="100%" /></picture></td>
</tr>
</table>

And also:

- **Pull requests without the browser.** Check, review inline and merge GitHub pull requests and GitLab merge requests in Pulls, and ask the branch's agent to write one.
- **A browser the agent drives.** It opens a page beside the session, and you point at what's wrong, draw on it and leave notes it reads back as one prompt.
- **Sessions that delegate.** One agent hands a task to another session and gets the answer back; a subagent gets a card in the sidebar. The same works from your shell with the `lich` command ([docs](docs/cli.md)).
- **Know when you're needed.** A session's card turns amber the moment its agent waits on you, with a desktop notification naming it.
- **Layouts.** Put several sessions in one view and lich picks the grid from how many there are and the room the window has.
- **Your dev servers in the sidebar.** Save what a project keeps running and start or stop it with one click.
- **Your plan in sight.** Context, prompt cache, cost and what is left of your plan, with a profile for each account you sign in with.
- **Find anything.** `Ctrl`/`Cmd`+`P` jumps to a session by name or by something said in it, and resumes conversations you started outside lich.
- **Sandboxed agents.** Let an agent skip permission prompts inside a sandbox that can't see your keys, your credentials or your other repositories ([limits](docs/ceilings.md)).
- **Make it yours.** Try a theme from the catalog on the whole window before you keep it, or write one in JSON ([docs](docs/themes.md)); add the screen lich is missing with an [extension](docs/extensions.md).

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/lichdotdev/lich/main/install.sh | sh
```

One line: it detects your distro, checks the download and installs lich with your package manager.

| Platform | Get it |
| --- | --- |
| **Linux** | `install.sh` above, or AUR [`lich-bin`](https://aur.archlinux.org/packages/lich-bin) (`yay -S lich-bin`). Needs `zenity` and glibc 2.34 or newer (Debian 12, Ubuntu 22.04, RHEL 9 and up). |
| **macOS** | `brew install --cask lichdotdev/tap/lich` |
| **Windows** | Installer or portable zip from [Releases](https://github.com/lichdotdev/lich/releases), or `scoop install https://github.com/lichdotdev/lich/releases/latest/download/lich.json` |

The macOS and Windows builds are not signed yet, so Gatekeeper and SmartScreen
warn on a download from Releases; Homebrew skips the Gatekeeper prompt.
Per-distro packages, the Linux tarball, clearing the quarantine flag and
upgrading from the old Homebrew formula are in [INSTALL.md](INSTALL.md).

## Getting started

1. **Open a project.** The `+` in the tab strip lists what you closed recently
   and opens a folder picker. Point it at a git repository.
2. **Pick your agent.** The first launch lists the agents it found on your
   machine. Settings › Providers sets the default and each binary's path.
3. **Start a session.** *New* opens your agent in the project as a chat,
   or in its terminal if Settings › Providers says so. The `+` on a checkout's
   header opens any agent, or a plain terminal, in that checkout.
4. **Give it a worktree** *(optional)*. Create one from any base branch and lich
   opens a fresh session in it.

## Provider support

Every agent runs in a terminal, and also as a chat; each
resumes its conversation, works in the sandbox and reaches your other sessions. What changes from one to another is
what lich can read back out of it, since each CLI records different things.

<details>
<summary>See what each agent supports</summary>

| What you get | Claude Code | Codex | Antigravity | opencode | oh-my-pi | Crush | Cursor CLI | Kiro CLI |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| Install it from the Welcome, or from Settings › Providers here or on a server | yes | yes | yes | yes; not on Windows | yes | with npm, or Homebrew on macOS | yes | Linux and macOS |
| Sign in from the Welcome | yes | yes | in a terminal, with a project open | in a terminal, with a project open | in a terminal, with a project open | no, on its first run | in a terminal, with a project open; not on macOS | in a terminal, with a project open; Linux only |
| Sign in on a lich server, from its scope in Settings | yes | yes, with a device code | in a terminal there | in a terminal there; not a provider whose sign-in returns to localhost | in a terminal there; not a provider whose sign-in returns to localhost | no, on its first run there; not verified | in a terminal there | in a terminal there, with a device code |
| Context window in the footer | yes | yes | yes | no | no | no | no | yes |
| An agent that hands a task to a session past 200k tokens of context is told a new session would cost less | yes | yes | yes | no | no | no | no | yes |
| How much of the last turn came from the prompt cache, in the footer | yes | yes | yes | in the cost tooltip | in the cost tooltip | no | no | no |
| How many tokens the session has read back from the prompt cache across all its calls, in the context tooltip | yes | no | no | no | no | no | no | no |
| The card's tooltip names the model running, and the one it opened on if it changed | yes | yes | yes | no | no | no | no | yes |
| Cost in the footer | yes | yes | yes | yes | yes | yes | no | credits |
| Tokens recorded in lich's usage history, day by day | yes; in a chat, only while the cost is hidden | yes | no | no | yes | no | no | no |
| Cost by day, project, model and bot on the Usage screen | yes | yes | yes | yes | yes | yes | no | no |
| A conversation branched inside the agent's own terminal is billed once for the history it copies | yes, unless the cost is the one Claude Code measured itself | no | not verified | yes | yes, except a turn saved without a response id | cannot branch | no cost readout | no cost readout |
| How much of your plan is left | yes | yes | yes | OpenCode Go only | no | no | yes | no |
| In a chat, a notice in the message box says how much of your plan's limit is spent once it passes 80%, with a link to your plan usage | yes | yes | yes | OpenCode Go only | no | no | not verified | no |
| In a channel, a member's card shows how much of its context is in use there | yes | yes | yes | no | no | no | no | yes |
| In a channel, past 80% of a plan's limit a line over the message box, one an account, and the member's card say so | yes | yes | on the Personal profile | OpenCode Go only, on the Personal profile | no | no | on the Personal profile | no |
| A chat you open after starting lich shows its conversation before its agent is up | yes | once the agent is up | once the agent is up | once the agent is up | once the agent is up | once the agent is up | once the agent is up | once the agent is up |
| In the chat, go back to one of your messages, edit it and carry on from there | yes; it can also put back the files Claude Code's own edit tools changed since, not what a command changed | no | no | no | no | no | no | no |
| What you have spent past your plan, and its cap, in the usage tooltip | yes | no | no | no | no | no | no | no |
| Use a limit reset your plan grants, from the profile panel in the sidebar | yes | no | no | no | no | no | no | no |
| The on-demand resets your account holds, in the usage tooltip | no | yes | no | no | no | no | no | no |
| A turn your plan's usage limit stopped picks up again once the limit resets | yes | yes | no | its own retries | its own retries | no | no | no |
| After lich closes or crashes mid-turn, the session says so and Continue picks the turn up | yes | yes | yes | yes | yes | from Crush 0.99.0 | yes | yes |
| The card marks a session whose agent left work running in the background | in a chat | no | no | no | shows as working, in a terminal | no | shows as working, in a chat | no |
| When another of your profiles still has quota, a notice offers to continue there at once | yes | yes | no | no | no | no | no | no |
| When handing off, an agent can suggest one of your profiles for its successor, and a notice lets you choose to move it | yes | yes | yes | no | yes | no | Linux and Windows | Linux only |
| A bot's channel seats and routines run in the login its chat runs in, and follow it when you move the chat; the agent picker lists each login | yes | yes | yes | born in the login, but its chat cannot move to another | yes | no | yes | yes |
| When a bot's chat hits its usage limit and another login has quota, a notice offers to move the bot, its seats and its routines there | yes | yes | no | no | no | no | no | no |
| A bot moves to the top of the Bots list when it works | yes | yes | yes | yes | yes | from Crush 0.99.0 | yes | yes |
| Spinner while a turn runs, ring when it ends | yes | yes | yes | yes | yes | from Crush 0.99.0 | yes | yes |
| The card names itself after the conversation | yes | after your first prompt | after your first prompt | yes | yes, from the second turn | once the first turn ends, from Crush 0.99.0 | yes, once the first turn ends | after your first prompt, once the first turn ends |
| Write a commit message from the Changes screen with the session's agent | yes | yes | no | yes | yes | no | no | no |
| Have the session's agent write a pull request's title and description from the Changes screen | yes | yes | no | yes | yes | no | no | no |
| A pull request the agent opens shows on its card when the turn ends | yes | yes | yes | yes | yes | from Crush 0.99.0; before it, once the window regains focus | yes | yes |
| A task you hand an agent comes back by itself when its turn ends | yes | yes | yes | yes | yes | from Crush 0.99.0; before it, it answers with reply_to_session | in the chat; in a terminal it answers with reply_to_session | yes |
| A bot's routine that found nothing ends quietly, by lich's routine_quiet tool or by a last line of [[quiet]] | yes | yes | yes | yes | yes | from Crush 0.99.0; before it, a run counts as failed after 3 hours | in the chat; in a terminal only with routine_quiet | yes |
| A bot's routine whose turn ended on an error counts as failed, with the reason the agent gave, and five in a row pause the bot | yes | in the chat; in a terminal only a usage limit, with no reason | in the chat; in a terminal it reads as finished | in the chat; in a terminal it reads as finished | in the chat; in a terminal it reads as finished | in the chat; in a terminal it reads as finished | in the chat; in a terminal it reads as finished | in the chat; in a terminal it reads as finished |
| A bot whose login is missing pauses at the first failed routine, and one at its plan's usage limit waits for the reset | yes | the limit, yes; the login, in the chat | the login, in the chat, not verified; the limit only counts as a failure | the login, in the chat, not verified; the limit only counts as a failure | the login, in the chat, not verified; the limit only counts as a failure | the login, in the chat, not verified; the limit only counts as a failure | the login, in the chat, not verified; the limit only counts as a failure | the login, in the chat, not verified; the limit only counts as a failure |
| A bot's routines pause until midnight once it spends a daily limit you set | in tokens; in a chat with the cost shown, in dollars | in tokens | in dollars, with the cost shown | in dollars, with the cost shown | in tokens | in dollars, with the cost shown | no, only a number of runs | no, only a number of runs |
| Pick the agent, model and effort a bot runs on, and a model and effort for each of its routines | yes | yes | yes | model only | yes | no, it runs on its own default | model only; the effort is part of the model's name | yes |
| Change a bot's model or effort and keep its conversation; a bot in its terminal is refused | yes | yes; a model or effort applies from your next message | yes | model only | yes | no, it runs on its own default | not verified | yes, no effort, and a model only between turns |
| MCP servers from lich's library turned on for one bot alone (Bot tab › ⚙), reaching its chat, channel seats and routine sessions | yes | yes | in the chat only | yes | in the chat only | yes, not on Windows | in the chat only | yes |
| A bot's git switches (Bot tab › ⚙): pushing branches, pushing tags and merging pull requests turned off for it are refused in its chat, channel seats, routine sessions and the sessions its agents open | yes | yes | yes | yes | yes | yes | in a terminal, where Claude Code has lich-plugin | yes |
| In a channel, a member that posts nothing has its final message posted there for it, unless it ends with [[quiet]] | yes | yes | yes | yes | yes | from Crush 0.99.0; before it, it posts with channel_post and is woken at most once every 10 minutes | in the chat; in a terminal it posts with channel_post | yes |
| In a channel, a member at work shows the step it is on and the sessions it opened | yes | yes | yes | yes | yes | from Crush 0.99.0 | the step; the sessions it opened only in a terminal | yes |
| In a channel, a member or a session it opened that waits for you shows it: an amber dot on the member's face, and Waiting on you in Work | yes | yes | in a chat | yes | in a chat | from Crush 0.99.0 | in a chat | in a chat |
| The bell says what a waiting session asks; a bot waiting on you since its post says the post's first line, on every agent | yes | in a chat; in a terminal, the tool's name | in a chat | in a chat; in a terminal, the tool's name | in a chat | in a chat; in a terminal, the tool's name, from Crush 0.99.0 | in a chat | in a chat |
| In a channel, the files a member's turn changed hang under its last message, each with its diff | in a chat | in a chat | in a chat | in a chat | in a chat | in a chat | in a chat | in a chat |
| In a channel, you answer a member's permission, question or plan there, and stop its turn from its card; in a terminal, the waiting row opens its session | in a chat | in a chat | in a chat | in a chat | in a chat | in a chat | in a chat | in a chat |
| In a channel, a member that only reads stays out of the thread, on its face on the rail alone, until it does something else | yes | no, it enters on its first read: Codex reads through the shell | yes in a terminal; in a chat, not verified | yes in a terminal; in a chat, not verified | yes in a terminal; in a chat, not verified | in a chat; in a terminal from Crush 0.99.0, it enters on its first file read | yes in a terminal; in a chat, not verified | yes in a terminal; in a chat, not verified |
| In a channel, an image you attach reaches each member it wakes as an image where its chat takes one, and as its path otherwise | yes in a chat; in a terminal, its path | sent as an image in a chat; in a terminal, its path | sent as an image in a chat; in a terminal, its path | sent as an image in a chat; in a terminal, its path | sent as an image in a chat; in a terminal, its path | sent as an image in a chat; in a terminal, its path | not verified in a chat; in a terminal, its path | sent as an image in a chat; in a terminal, its path |
| In a channel, a member whose conversation there reaches 120k tokens of context starts its next answer on a new one, with its notes and the last 20 messages | yes | yes | no, only after 30 minutes quiet | no, only after 30 minutes quiet | no, only after 30 minutes quiet | no, only after 30 minutes quiet | no, only after 30 minutes quiet | yes |
| In a channel, a small model picks which members your message wakes, besides the one you name | yes | no, every member answers | no, every member answers | no, every member answers | no, every member answers | no, every member answers | no, every member answers | no, every member answers |
| A task waits for the commands and subagents the agent left running in the background, instead of coming back with its interim words | in a chat; in a terminal from lich-plugin's next release | no | no | no | in a terminal | no | background commands, in a chat | no |
| Repaints in the new look when you switch lich between a light and a dark theme | yes | no | no | yes | yes | no | yes | no |
| Bell when the agent is blocked on you | yes | yes | yes | yes | no | from Crush 0.99.0 | no | no |
| Ctrl+Shift+I jumps to the next session waiting on you | yes | yes | yes | yes | no | from Crush 0.99.0 | no | no |
| A program in the agent's terminal can set the card (OSC 7501) while the agent runs | no | no | no | no | no | before Crush 0.99.0 | no | no |
| Back at a shell without prompt marks after you quit the agent, a program can set the card again | yes | no | no | no | no | yes | yes | no |
| The tray lists the sessions waiting on you and the ones working, and its icon takes a dot | yes | yes | yes | yes | working only | from Crush 0.99.0 | working only | working only |
| The card says when the conversation is being compacted | in a chat | in a chat | only a /compact you type in a chat | only a /compact or /summarize you type in a chat | only a /compact you type in a chat | in a chat | not verified | in a chat |
| In a chat, a call to one of lich's own tools says what it did under its own icon, and the session it reached is a click away | yes | yes | no | no | no | no | no | no |
| Sidebar filter by state: Waiting, Running, Unread | yes | yes | yes | yes | no Waiting | from Crush 0.99.0; before it, always Idle | no Waiting | no Waiting |
| Run by your agent inside another session (`claude -p`, `cursor-agent -p`), it stays out of that session's card | yes | yes | yes | yes | yes | yes | yes | no |
| Besides the tools for reaching your other sessions, the agent is told when to use them (hand work to a session on its own worktree) | yes | yes, unless your `config.toml` sets `developer_instructions` | yes | yes | yes | yes | not measured | yes |
| Machine kept out of idle sleep while a turn runs | yes | yes | yes | yes | yes | from Crush 0.99.0 | yes | yes |
| Sessions trading messages with no work in between, two of them or round a loop of several, are stopped | yes | yes | yes | yes | yes | from Crush 0.99.0 | yes | yes |
| **Last turn** in Changes, with the agent's recap | yes | yes | yes | yes | yes | no | yes | yes |
| The bell and the sidebar's tooltip show the start of the agent's last message when a turn finishes | yes | yes | yes | yes | yes | in a chat; in a terminal, from Crush 0.99.0 while its process runs | in a chat only | yes |
| Search the conversation from the palette | yes | yes | yes | yes | yes | yes | no | yes |
| Resume a conversation started outside lich, from the palette's History tab | yes | yes | yes | yes | yes | Linux; macOS and Windows untested | yes | yes; not one started on Kiro's V3 engine |
| A long paste can land as editable text instead of a folded placeholder (Settings › Providers, off by default) | yes | no | no | yes | not measured | no, it becomes a `paste_N.txt` attachment | no | yes |
| Fork a conversation into a new worktree, or in its own checkout | yes | yes | yes | yes | no | no | no | no |
| An agent forks its own conversation (`lich open --fork`); into a new worktree it starts at the last commit, without the uncommitted changes | yes | yes | yes | yes | no | no | no | no |
| A fork hangs from its source session in the sidebar's tree | yes | yes | yes | yes | no | no | no | no |
| Warned when you resume, from the agent's own app, a conversation another card has open | yes | on your next prompt | on your next prompt, untested | no | yes | on your next prompt from Crush 0.99.0; before it, at its next tool call | no | yes |
| Told when it edits a file another session edited minutes before, and which session it was | yes | yes | yes | yes | yes | from Crush 0.99 | yes | with your next message |
| Told, at its next edit or command, when a pull request merged from another session's checkout conflicts with its work | yes | yes | yes | yes | yes | from Crush 0.99 | in a terminal | with your next message |
| Open a session at a chosen reasoning effort | yes | yes | yes | no | yes | no | in the model name | yes |
| Open a session with ultracode on | yes | no | no | no | no | no | no | no |
| Several accounts side by side as profiles, each with its own full login, and a session moved to another account carrying on in the same card (Settings › Providers) | yes, with its own plugins, default model and effort in each profile and Personal's other settings shared by all of them | yes, with its own plugins, default model and effort in each profile and Personal's other settings shared by all of them | yes, logged in from a terminal card, with plugins, hooks, skills and MCP servers in `~/.gemini/config` shared by every profile | yes, logged in from a terminal card; a session cannot move to another profile, since its conversations sit in the database that holds the login; the model picked last is every profile's default | yes, logged in from a terminal card, with its own default models in each profile and its other settings shared by every profile | not measured | Linux and Windows (on macOS its login is in the Keychain), logged in from a terminal card, with `mcp.json`, hooks and skills shared by every profile | Linux only (macOS keeps its login in the Keychain, and on Windows nothing moves it), logged in from a terminal card, with its conversations and default model shared by every profile |
| A folder you trusted in your main account opens without the "trust this folder?" question in every other profile | yes | yes | yes | asks nothing | asks nothing | not measured | yes | asks nothing |
| A sandboxed session opens without the "trust this folder?" question | yes | yes | yes | asks nothing | asks nothing | yes, and it no longer asks to initialize the project | yes | asks nothing |
| A worktree of a folder you trusted opens without the "trust this folder?" question | yes | yes | yes | asks nothing | asks nothing | yes, and it no longer asks to initialize the project | yes | asks nothing |
| Drive a session shown as a chat from `lich control` or an agent: prompt, stop, model, effort, compact, new conversation, slash command; a session in its terminal is refused | yes | yes; a model or effort applies from your next message | yes | yes | yes | yes, except compact | not verified | yes, no effort, and a model only between turns |
| A subagent the agent starts runs as a lich session with its own card, in the asking session's checkout, hands its full report back and closes once done; its own subagents get cards too, one level down | yes | yes | yes | yes | yes | yes | in a terminal; its chat runs no hooks | yes |
| A subagent card starts with lich and the project's instructions, plus only what you pick in Settings › Subagents | MCP servers, plugins and memory; your hooks always come | no, a card brings everything | no, a card brings everything | MCP servers and Claude Code's setup; plugins always come | extensions, skills and rules; MCP servers always come | no, a card brings everything | no, a card brings everything | no, a card brings everything |
| A bot's channel seats and routine sessions start with lich's MCP servers and the bot's, without your own setup or memory | yes; your hooks always come | MCP servers and memories; plugins always come | no, they bring everything | MCP servers and Claude Code's setup; plugins always come | extensions, skills and rules; MCP servers always come | no, they bring everything | no, they bring everything | no, they bring everything |
| Context, cost and plan usage as the CLI measured them itself | in a chat; in a terminal only the context window, from Claude Code 2.1.345 | context | context and cost; in a terminal, the percent Antigravity itself shows and where it compacts, from 1.5.30 | no | no | no | no | context |
| Delegate privately from a subagent or workflow step | yes | yes | yes | yes | yes | yes | yes | yes |
| A resumed session keeps the model and effort it was on | model only | yes | no | model | yes | in a chat | model | model; effort untested |
| A result still waits for you after you interrupt a wait for it | yes | yes | yes | yes | no | yes | yes | yes |
| A task you hand another session reports back "unanswered" as soon as that agent ends its turn without replying | yes | yes | yes | yes | yes | no, waits for the deadline | yes | yes |
| Tasks queued at a busy session each come back with their own answer | yes; in its terminal, two it reads in one turn may come back "unanswered" until it answers each | yes in a chat; its terminal not verified | yes in a chat; its terminal not verified | yes in a chat; its terminal not verified | yes in a chat; its terminal not verified | yes in a chat; its terminal not verified | yes in a chat; in its terminal, one queued behind another message may come back "unanswered" early | yes in a chat; its terminal not verified |
| lich's own messages to the agent (handed tasks, results ready, notices) in the prompt language you pick | yes | yes | yes | yes | yes | yes | yes | yes |
| Told at spawn, in the prompt language, to fan work out as lich sessions rather than hidden subagents | yes | no | no | no | yes | no | no | no |
| The session card opens a browser its agent drives, beside the session's terminal | yes | yes | yes | yes | yes | yes | yes | yes |
| A page the agent makes to show you (a report, a diagram, a mockup) opens in that browser from a folder of the session's own, outside the checkout, kept as long as the session | yes, though Claude Code may still publish it to claude.ai with its own Artifact tool | yes | yes | yes | yes | yes | yes | yes |
| A skill for writing a lich extension that runs only when you call it (`/lich:extension`) | yes | yes, as `$lich:extension` | yes, but the agent sees it every turn: Antigravity cannot keep a skill for manual use | yes, as `/lich-extension` (opencode 1) or from `/skills` (opencode 2) | yes, as `/skill:lich-extension` | yes, from the command palette | yes, but the agent sees it every turn: Cursor shows the agent every skill a plugin ships | no: Kiro cannot keep a skill out of the agent's context |
| The session can be drawn as a chat instead of its terminal, switching back and forth on the same conversation | yes | yes | yes | yes | yes | from Crush 1.2.0 | not verified | yes |
| A new session opens as a chat, or in its terminal when Settings › Providers says so | yes | yes | yes | yes | yes | from Crush 1.2.0; before it, always its terminal | not verified | yes |
| A project with no session shows the message box, and sending the first message opens the session | yes | yes | yes | yes | yes | from Crush 1.2.0; before it, a New session button | not verified | yes |
| A session shown as a chat takes the tasks and notes other sessions send it | yes | yes; answering with lich's tools from the chat not verified | yes; answering with lich's tools from the chat not verified | yes; answering with lich's tools from the chat not verified | yes; answering with lich's tools from the chat not verified | yes | not verified | yes; answering with lich's tools from the chat not verified |
| A chat whose turn waits on the sessions it asked shows which ones, with Stop | yes | not verified | not verified | not verified | not verified | not verified | not verified | not verified |
| In the chat, pick the model, effort and mode the agent offers | yes, including a mode that runs every tool without asking | yes, including a mode that runs every tool without asking; a change applies from your next message | yes | yes | yes | yes | not verified | model and mode, no effort |
| Settings › Providers names the model and effort a new chat starts on, for each profile and each project, from what the agent's last chat offered; a terminal keeps the agent's own setting | yes | yes | yes | yes | yes | yes | not verified | model only |
| In a chat, a turn the agent refuses for want of a login offers Log in over the message box, for the session's profile on its machine | yes | yes | not verified | not verified | not verified | no | not verified | not verified |
| In a chat read back after lich restarts, each of your messages shows the time you sent it | yes | yes: the time its turn started | no: it reads as the time of the restart | no: it reads as the time of the restart | no: it reads as the time of the restart | no: it reads as the time of the restart | no: it reads as the time of the restart | no: it reads as the time of the restart |
| In the chat, a permission the agent marks as one no stray key should allow suggests Deny and takes no number key | yes | no: it never marks one | no: it never marks one | no: it never marks one | no: it never marks one | no: it never marks one | no: it never marks one | no: it never marks one |
| In the chat, the agent's questions come as a card you answer by click or key | yes | not verified | yes | yes on opencode 1; opencode 2 not verified | yes | yes | not verified | no: Kiro asks in plain text |
| In the chat, a plan the agent asks to start on comes as a card with the plan, to start with every edit accepted or each one approved, or to keep planning with what to change | yes; the context-clearing, bypass, auto mode and Ultraplan choices of its terminal are not offered | no: the chat has no plan mode | not verified | not verified; opencode asks with its own question, which comes as a question card | not verified | no | not verified | not verified |
| In the chat, typing / at the start of a line lists the agent's commands and skills to complete | yes, skills marked as such | skills only, typed as `$name` | yes | yes | yes | yes | not verified | yes |
| In the chat, typing @ at the start of a word lists the project's files and folders, to put a path in your message | yes; Claude Code reads the file itself | yes; the path goes as text and the agent opens it with its own tools | yes; the path goes as text, what the agent does with it not verified | yes; the path goes as text, what the agent does with it not verified | yes; the path goes as text, what the agent does with it not verified | yes; the path goes as text, what the agent does with it not verified | not verified | yes; the path goes as text, what the agent does with it not verified |
| In the chat, a line that starts with ! runs as a shell command in the project, with no agent and no permission check | yes; the agent gets the output and answers it, as with Claude Code's own ! | yes; the agent sees it with your next message, and the chat does not show it after it restarts | no: the line goes to the agent as typed | yes on opencode 1, and the agent sees it; opencode 2 sends the line as typed | no: the line goes to the agent as typed | no: the line goes to the agent as typed | no: the line goes to the agent as typed | no: the line goes to the agent as typed |
| In the chat, a compaction shows while it runs and leaves a line with the tokens before and after | yes | yes | only a /compact you type | only a /compact or /summarize you type | only a /compact you type | the ones it runs by itself, not a /compact you type | not verified | yes, without the token counts |
| In the chat, Shift+Tab moves to the next mode the agent offers, never into one that runs every tool without asking | yes, in Claude Code's own order | yes | yes | yes | yes | yes | not verified | yes |
| In the chat, /mcp lists the agent's MCP servers and their tools, to turn one off or on, reconnect it or sign in, and /skills lists its skills to turn on or off | yes; a skill you turn off is written to the checkout's `.claude/settings.local.json` | yes; in a profile other than your main account, the change is undone the next time a session starts in it | no | no | no | no | no | no |
| In the chat, /plugin lists the agent's plugins to install, update, turn off or uninstall, and its marketplaces to add, update or remove | yes; an update runs once the chat restarts | yes; it installs for you only, from the marketplaces on your machine, and has no plugin update | no | no | no | no | no | no |
| lich's own plugin runs in every session lich starts, even when it was turned off or removed in the agent's own config | yes | turned back on as each session starts; a session already open gets it in its next conversation | turned back on as each session starts | yes | yes | no off switch; lich writes its lines back to crushrc if they are removed | yes | no off switch; lich writes its agent back if it is deleted |
| Skills and MCP servers from lich's library (Settings › Skills, MCP servers), turned on or off per provider and per profile | yes, per session | skills written into its skills folder, one switch for every profile; MCP servers per session | skills written into its skills folder; no MCP servers yet | yes, per session | skills per session; MCP servers written into its mcp.json, one switch for every profile | skills per session, not on Windows; no MCP servers yet | skills per session; MCP servers written into ~/.cursor/mcp.json, one switch for every profile | skills written into its skills folder, one switch for every profile; no MCP servers yet |
| A skill or MCP server a provider has installed shows in Settings to move into lich's library, turned off where it was, never deleted | yes; MCP servers through its own CLI, one that sends its own headers stays | yes; MCP servers through its own CLI, one that sends its own headers stays | yes | yes | yes | yes | yes | yes |
| A project's own MCP servers show in Settings › MCP servers in that project, never moved | yes, .mcp.json and its local scope | yes, .codex/config.toml | no | yes, opencode.json | no, not read yet | yes, crush.json | yes, .cursor/mcp.json | yes, .kiro/settings/mcp.json |
| Settings › Plugins lists the plugins the provider loads and turns each on or off | yes, per profile; in a project, written into .claude/settings.local.json | yes, per profile | yes | listed, no switch: opencode turns one off only by removing it | yes, one switch for every profile | no: it takes no plugins | loads Claude Code's, shown there | no: it takes no plugins |
| In the chat, /permissions lists the agent's allow, ask and deny rules and the folders it may work in, to add a rule to a settings file or remove one | yes; folders are listed, not added or removed | it lists the modes to pick one, Codex having no rules | no | no | no | no | no | no |
| In the chat, /hooks lists the agent's hooks by event | yes; to read, as in its own /hooks | yes; to trust a hook, or turn it off or on | no | no | no | no | no | no |
| In the chat, /memory lists the instruction files the agent loads and the memories it saved, to open and edit them, and turns auto-memory on or off; /agents lists its subagents, to open one's file or add one | yes | yes; /memory lists the AGENTS.md files the conversation loaded, and /agents the roles your `config.toml` declares, without the built-in ones and with no way to add one | no | no | no | no | no | no |
| In the chat, a tool call shows the moment it starts, its time counting, and keeps how long it took | yes | yes; a conversation read back shows no times | not verified | not verified | not verified | yes | not verified | not verified |
| In the chat, a message written while the agent works waits in a queue that goes into the turn as the agent starts its next tool, or when the turn ends, or is forced into the turn running | yes | yes | queued; forcing it stops the turn and sends it after | queued; forcing it stops the turn and sends it after | queued; forcing it stops the turn and sends it after | queued; forcing it stops the turn and sends it after | not verified | queued; forcing it stops the turn and sends it after |
| In the chat, the agent's task list stands over the message box while it has tasks left | yes; a `CLAUDE_CODE_ENABLE_TODO_TOOLS` you export yourself is kept, and set to 0 it hides the list on Claude 5 models | yes; a conversation read back shows it once the agent updates it | not verified | not verified | yes | not verified | not verified | not verified |
| In the chat, a line per command the agent left running in the background stands over the message box; open one to read their output and stop one | yes; they stop when the chat's process does, at a switch to TUI, /new or a switch to YOLO mode | no | no | no | no | no | no | no |
| In the chat, Ctrl+B moves a command the agent is waiting on to the background, where it keeps running while the agent carries on | yes; the line that shows the agent at work says when you can | no | no | no | no | no | no | no |
| In the chat, a workflow the agent left running stands over the message box, how many of its agents are done and which run, and opens to show each agent | yes; to watch only, and it ends when the chat's process does | no | no | no | no | no | no | no |
| In the chat, an image you attach reaches the agent as an image, and any other file as its path in your message | yes | sent as an image; whether the agent sees it not verified | sent as an image; whether the agent sees it not verified | sent as an image; whether the agent sees it not verified | sent as an image; whether the agent sees it not verified | yes, on a model that takes images; one sent with no text goes as its path | not verified | sent as an image; whether the agent sees it not verified |
| In the chat, when a turn you started ends, the empty message box suggests what you might write next, and Tab puts it in the box | yes | yes; lich asks the same model at low effort, which uses a little of your plan | no | no | no | no | no | no |
| In the chat, once your first message is answered, the session is named after it, by one call to the same agent at low effort, which uses a little of your plan | yes | yes; not verified on a live account | no: it would leave a conversation in its history | yes; opencode 1 only, and its throwaway session is deleted | yes; not verified on a live account | no: Crush names it itself | no: it would leave a chat in its history and change your default model | no: it would leave a conversation in its history |
| In the chat, a line over the message box counts the subagents the agent runs inside itself, and lists them | yes | no | no | yes | yes | yes | yes | yes |
| In the chat, the mode menu says what each mode does on that agent | yes | yes | its default mode; the others only where the agent describes them | Plan; the others in the agent's words, if any | its default mode; the others in the agent's words, if any | only where the agent describes them | only where the agent describes them | only where the agent describes them |
| A message you stop before the agent answers it goes back to the message box and leaves the chat | yes | yes | until the chat is opened again | until the chat is opened again | until the chat is opened again | until the chat is opened again | not verified | until the chat is opened again |

</details>

Every gap is deliberate, and [`docs/ceilings.md`](docs/ceilings.md) says what was
measured behind each one.

## Configuration

- **Providers.** Settings › Providers sets each agent's binary and the default
  for every project; a project can override it. With no path set, lich runs
  the first binary on your login shell's `PATH` and `lich doctor` warns when
  there is more than one version.
- **Chat.** Settings › Chat sets how wide a chat grows and the words it shows
  while the agent works.
- **Editor.** A file whose language server is on your `PATH` gets it, nothing
  to configure. Settings › Editor turns on Vim mode (Neovim 0.10 or newer) and
  relative line numbers.
- **Footer.** Settings › Appearance: drag its items to choose what it shows.
  The cost starts hidden, since it only means something when you pay per token.
- **Worktrees.** A `.worktreeinclude` file in the project picks which gitignored
  files a new worktree gets.
- **Session hooks.** Install the [lich plugin](https://github.com/lichdotdev/lich-plugin)
  from Settings and a session names its card and refreshes git the moment
  it writes a file.
- **Scripting.** [docs/stability.md](docs/stability.md) says which parts of lich
  are safe to script against.

## Privacy & updates

Everything runs on your machine: no account, no sign-in, no telemetry. lich
only goes to the network for:

- **Updates**: a version check against GitHub Releases at startup and hourly,
  and the lich plugin's release list at startup.
- **Plan usage**: each provider's usage endpoint (Anthropic, OpenAI, Cursor,
  OpenCode Go), with the login the agent already uses, at most every five
  minutes. Antigravity's plan is read from `agy` itself.
- **Prices**: LiteLLM's public price table on GitHub, once, for a model the
  bundled table does not know.

The Windows installer updates in place; Homebrew, Scoop, AUR and the Linux
packages update through their package manager, and lich gives you the command.
Something broken? `lich doctor` checks your setup and `lich rage` packs a bug
report into one archive without uploading it. Settings › Help says what the log
carries (paths, project and branch names, your gh login, never a session token)
before you attach it. Bugs and feature requests go to
[Issues](https://github.com/lichdotdev/lich/issues); what changed in each
version is in [CHANGELOG.md](CHANGELOG.md).

## Build from source

lich is two binaries: `lich`, a static pure-Go backend, and `lich-native`, the
window, built with cgo from `native/`. You need **Go 1.27.0+** and
**[Task](https://taskfile.dev)**; the window also needs a C toolchain, Gio's
system packages, libjpeg-turbo's `libturbojpeg` on Linux and a `libghostty-vt` built
from the commit in
`native/GHOSTTY_COMMIT`. [`native/slice.sh`](native/slice.sh) says how, and
[`docs/native-window.md`](docs/native-window.md) covers the window.

```bash
task build          # backend binary -> bin/lich
task build:native   # window -> bin/lich-native
task run            # build + run
task test           # Go suites
task package        # .deb + .rpm + Arch .pkg.tar.zst in bin/ (needs nfpm)
```

Adding another agent touches a dozen files across two repositories:
[`docs/adding-a-provider.md`](docs/adding-a-provider.md) is the map.

## Sponsors

lich is written and maintained by one person. Sponsoring pays for the time that
goes into it and keeps the project independent: there is no paid tier of the app
and there will not be one.

[**Become a sponsor**](https://github.com/sponsors/omartelo)

<!-- sponsor-names: monthly sponsors go here -->

### Backers

<!-- backers: one-time supporters go here -->

Nobody yet.

## License

[AGPL-3.0-only](LICENSE) © 2026 omartelo

lich is free software: you can use, study, modify and redistribute it under
the terms of the GNU Affero General Public License v3. Any distributed or
network-served derivative must be released under the same license. Releases
up to and including v0.9.0 remain MIT-licensed.
