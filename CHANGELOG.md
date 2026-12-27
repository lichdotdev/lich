# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **Get a ready-made bot from the Marketplace.** Marketplace › Bots lists bots with their instructions and routines; press Use to read both again in New bot, change what you like and Create.
- **Choose whose activity wakes a bot, and wake it only on failed runs.** A routine on an event has Only from people with write access, on in a new one unless it waits for a pull request or an issue to open, and Only failed runs for workflow runs. Routines you already have stay as they are; GitLab pipelines have only the second.
- **Turn animations off with Reduce motion.** It is in Settings › Appearance › Interface as System, On or Off; System follows your computer's accessibility setting.
- **Start a session by writing its first message.** A project with no session shows the message box, with the agent to pick and your recent conversations; Send opens the session. Where new sessions open in the terminal, a New session button stands there instead.
- **Send a failed message again with one click.** A turn that failed before the agent did anything has Send again on its line. Not after a restart of lich, nor once anything else is sent.
- **A new chat lists your recent conversations.** Up to three closed conversations of the same agent, profile and folder stand under the message box, and a click opens one there.
- **Zoom into a picture with Ctrl and the scroll wheel.** On the picture screen it zooms toward the pointer up to 800% (Command on macOS), and Ctrl with +, − and 0 does it from the keyboard. A click on the picture no longer jumps to 100%: the percentage does that.
- **Open a pull request without leaving lich.** Once a branch is pushed, Create pull request takes the place of Push on the Changes screen, with a title, a description, the base and Draft, and nothing opens in the browser. On Claude Code, Codex, oh-my-pi and opencode the session's agent can write both from the branch's commits.
- **A channel's Work panel keeps what it delivered.** The merged pull requests of the sessions its bots opened stay under Delivered after those sessions close, newest first. A click opens one in Pulls.
- **The bell and the sidebar show what each agent said when it finished.** A finished turn's row in the bell, and its session's tooltip, preview the start of the agent's last message in two lines at most. Not for Cursor CLI in its terminal.
- **Close a session together with its worktree once its pull request is merged.** A line over the message box says so, whoever merged it, and Close and remove worktree is there and in the session's menu. It always asks first and lists what else would go, and the branch stays.
- **Crush sessions can be a chat too.** With Crush 1.2.0 or newer a new session opens as a chat, and one you already have switches with GUI | TUI in its header, on the same conversation. An older Crush stays in its terminal; after updating it, open lich again.
- **The bell lists every bot waiting for you, with what it asks.** A click opens its channel with the request over the message field, or at the message that asks you. Waiting on you now survives a restart.
- **A channel keeps the files of a turn that ended with no message.** A bot you stop, or one whose turn fails or hits a limit before it answers, shows what it had changed under its "worked" line.
- **A channel marks what is new since your last visit.** It opens at a line under the last message you read, with Latest to jump to the end. While lich is behind another window nothing is marked read, and a button at the top takes you back to the line.
- **A channel shows the files each bot's turn changed.** They hang under the bot's last message: click to open the list, a file for its diff, the arrow to open it in the editor. Not for a bot whose channel conversation runs in a terminal.
- **See each bot's context and plan limit in a channel.** A member's card shows how full its context is there, and from 80% its account's plan limit, which also gets a line over the message box, one an account. Oh-my-pi, Crush and Kiro CLI have no plan to read, and opencode, oh-my-pi, Crush and Cursor CLI report no context.
- **Answer a bot and stop it without leaving the channel.** A bot waiting on a permission, a question or a plan shows that box over the message field, and Stop on its face's card ends its turn while the sessions it opened go on. Both need the bot in the chat view.
- **Scroll a channel all the way back to its first message.** Older messages load on their own as you scroll up, and the message you are reading stays where it is.
- **A narrow window keeps the conversation readable.** The right dock shrinks first and then steps aside, and the new button at the end of the header brings it over the conversation; widen the window and it is back as it was. The button is there for a collapsed dock too.
- **A channel reads as a group conversation.** Each member's messages stand in balloons under its name, a handoff says who took it, and a reply shows the message it answers, which a click takes you to. Point at a message for its role, time and copy button; a bot waiting for you is marked on its face, on the channel's row in the sidebar and on the icon bar.
- **Bots answer a message in a channel, not just the channel.** A reply carries lich's own quote of the original, and answering a bot wakes it as an @ would. In a channel, bots are also told to write shorter and to speak of themselves as I.
- **Give a bot the secrets it needs.** Behind the Bot tab's gear, Secrets holds the API keys and tokens the bot reads as environment variables from its next start. A saved value is never shown again, and you can change its description without typing it.
- **Search sessions, bots and channels together.** Click the magnifying glass in either sidebar list, then type a name or checkout path, or pick one or more session states. Press Esc to return to the list.
- **Close a browser tab without opening it first.** Middle-click it, or right-click it for Close tab and Close others. Closing the last tab now closes the browser.
- **Rename a channel and change its topic where they stand.** Rename is in the channel's menu in the sidebar, and the topic is edited in the channel's header.
- **Go back to one of your messages in a chat and write it again.** Right-click the message and pick Edit from here: it and everything after it leave the conversation, and its text returns to the message box, unsent. Only on Claude Code, which can put back the files its own tools edited since too.
- **See which sessions left something running in the background.** Once you have read its last answer, a session whose agent left a server, a long command or a subagent running keeps a mark on its card until that work stops. Only in Claude Code's chat.
- **Pick up the turns lich closed in the middle of.** After a crash, a quit or an update, a session whose turn was cut no longer comes back as finished: its card is marked and its menu has Continue, and a notice at start continues them all. Crush needs 0.99.0.
- **Give a session a role and it becomes a bot that wakes on its own.** Make it a bot, in the card's menu, names the role; the Bot dialog then adds routines that run every few minutes inside the hours you pick, or at a set time, on the days you pick, with an optional command that wakes the agent only when it finds something. A run with nothing for you ends quietly and leaves the card read.
- **An agent can create a bot of its own.** The `create_bot` tool opens a new bot in the agent's project, with a name, a role and optionally a look, agent, model, effort and instructions; it runs on the agent's own settings unless told otherwise.
- **Bots wake on what happens on GitHub or GitLab, without spending a turn until it does.** In the Bot tab, Add routine › On an event lists them (a pull request opens, your review is requested, checks fail, a comment lands, an issue opens, a workflow run ends); lich looks as often as you pick and hands the bot only what is new. The routine's page says when lich looks next.
- **A session a bot opens stays under the bot, never in a sidebar folder.** That covers its workers, forks and handoffs, however deep, listed under it in the Bots list.
- **Bots keep their notes and skills in a folder of their own, and you can ask one to turn a flow into a skill.** Each bot has a home under lich's data folder holding its instructions, memory and a `skills/` folder; every wake lists its skills, and the Bot tab's gear shows them under What it knows. The home stays when the role is removed.
- **Bots trim their memory before it weighs down every wake.** Once a bot's `MEMORY.md` or a channel's notes pass 6,000 bytes, its next wake asks it to prune what is no longer true; lich never edits the files itself.
- **Turn an MCP server from lich's library on for one bot alone.** The Bot tab's gear lists the library's servers with a switch each; one you turn on reaches the bot's chat, channel seats and routine sessions from their next start. Antigravity, oh-my-pi and Cursor CLI take them only in the chat view, and Crush not on Windows.
- **Choose whether a bot may push branches, push tags and merge pull requests.** The Bot tab's gear has a switch for each, off for a new bot; one turned off is refused in the bot's chat, channel seats, routine sessions and the sessions its agents open, which are told to leave it to you. It needs lich-plugin 0.25.0, and Cursor CLI holds it only in a terminal where Claude Code has the plugin.
- **See what a bot changed in its memory since you last looked.** Behind the Bot tab's gear, a note or skill that changed shows the lines added and removed; click it to unfold the diff, and fold it or open the file to mark it seen.
- **A bot's channel seats and routine sessions start without your own MCP servers, plugins and memory.** They carry lich's servers, the library's and the bot's alone, so a seat's first call reads about a third less. Antigravity, Crush, Cursor CLI and Kiro CLI still start them with everything.
- **Pick the agent, model and effort a bot runs on, and a model for each routine.** Runs on, behind the Bot tab's gear, opens the picker; another agent or login moves the bot to a new session and keeps the old chat open, with Hand off to pass it the conversation. A routine's own model and effort, from Runs on in its form, run it in a session of its own.
- **A bot keeps its login: what it opens runs there and moves with it.** Its channel and routine sessions are born in the profile its chat runs in, the bot's Runs on picker lists an agent once per login, and when the bot's chat hits its usage limit a notice offers to move the bot, with its sessions and routines and their conversations, to a login that still has quota. Nothing moves until you click it.
- **A resting bot's eyes look around, and meet you when you point at it.** In the sidebar, each bot glances off to one side; rest the pointer on its row and it looks back, with a slide, a blink or a wink.
- **The Bot tab is one page: what the bot does now, today's runs, its routines and its channels.** The line under its name says what it works on and for how long, when it wakes next, or why it is paused, with Resume beside it. Click a routine to edit, run or delete it; the gear holds the name, look, role, model, daily limit, Git, MCP servers and memory.
- **Give a bot a daily limit on tokens or cost, and its routines pause until midnight once it is spent.** Set it behind the Bot tab's gear, under Daily limits, as 50M or $5; the sessions it and its channel seats open count too, and Resume lets it run for the rest of the day. Antigravity, opencode, Crush and Claude Code's chat with the cost shown take it in dollars; Cursor CLI and Kiro CLI report neither, so they have only the limit on runs.
- **Switch a routine off without deleting it.** The switch is at the top of the routine's page in the Bot tab and acts at once; Run now still works while it is off. The page also lists the routine's last runs and why one failed, and asks before you leave it with unsaved changes.
- **A bot's run in Today opens its whole report.** Click it for what the bot said, the model it ran on and how long it took, and Open in chat to see the session it ran in.
- **Channels: group chats your bots share with you, where every member reads every message.** Start one from New › Channel, under any one-line name up to 40 characters, spaces included, and write in it from the sidebar; the ones you name with @ start at once, the others take your message one at a time, in the order of the faces on the rail beside the thread (drag to reorder), and the top one answers when you name nobody. A bot's message wakes only the members it names, and each member answers from a conversation of its own for that channel, so your chat with it stays apart.
- **Bots tell the channel what they are doing while they work, not only when they finish.** Every bot is asked to post as it goes: that it is looking into it, the session it opened, what blocks it and the result. Bots working for a channel talk to each other only there, so you watch them talk.
- **Antigravity now matches Claude Code and Codex across context, cost, waiting bells, conversation forking and isolated profiles.** Open Settings › Providers › Antigravity to add accounts, fork a session into a new worktree from its menu or `lich open --fork`, and see context window, cost and waiting alerts on the card and in the bell.
- **A channel says who joined and who left, and its bots know it.** The thread gets a line, and the other members read it with their next wake, so they stop writing to a bot you removed.
- **Agents can open channels and change the ones they are in.** The `create_channel` and `edit_channel` tools make a channel in the agent's project with the bots it names by label, and add or remove members, rename it, or change its topic and who answers first.
- **A channel shows each bot at work and the sessions it opened.** While a member works, its current step sits at the end of the thread and becomes a line with how long it worked when the turn ends. A click on a face in the rail beside the thread opens that bot's card, and Work, at the top of the rail, lists the sessions the members opened from the channel, which wait on you and, on GitHub, how each pull request's checks went.
- **A channel does what a chat does: paste, drop or attach images and files, comment on a passage, and copy.** Files reach each member it wakes as a chat prompt's attachments; the box also walks what you sent with ↑ and Ctrl+R, lists members and files after `@` and issues after `#`, and keeps its draft per channel, and an answer's paths open with Ctrl+click and show the images they name.
- **Bots can post screenshots and files in a channel.** A bot's message shows them as cards under its text, as yours do, instead of pasting file paths; they reach the members it wakes the same way your attachments do.
- **Put your own picture behind your sessions.** In Settings › Appearance, pick Picture under Backdrop and choose a PNG, JPEG or GIF: it is drawn in dots behind every pane, with its strength, colours, dot size, contrast and glow set from the same card. Grain's strength is set there too.
- **A name with several definitions, or its references, opens a list under it in the editor.** F12, Ctrl+click or Shift+F12 list every place with its line of code; arrows and Enter open one. With Vim on, `gd`, `gr` and anything else that fills Neovim's quickfix list open the same list.
- **Commit from Changes.** Click the changed lines under a chat or terminal: Changes lists every changed file beside its diff: check the ones to commit and write the message, or have the session's agent write it with the sparkle. The sparkle is not on Antigravity, Crush, Cursor CLI or Kiro CLI.
- **Open projects on another machine over ssh.** Add a server from the `+` after the tabs or from Settings › Servers, which also connects, stops or removes one, and pick it as the scope in Settings to set up its agents and sign them in there; lich installs itself there, the folder you pick opens as a tab marked with the server's name, its sessions are marked the same way in the bell, the sidebar's usage line shows the server's own plan, and those tabs come back when lich starts again. The server must run Linux, Windows cannot connect yet, and files you drop, attach or paste into its sessions are copied there.
- **Keep several files open in the editor.** Each file you open gets its own row under the session in the sidebar and keeps its unsaved text, cursor and scroll while you look at another; click a row to go back to it. Close one with Ctrl+W in the editor, a middle click on its row, or the row's menu, which also has Close others and Copy path.
- **See the subagents an agent runs inside the chat.** A chip over the composer counts the ones still running, including the ones that keep going after the turn ends, and opens a list of each one's type, task and running time. Codex and Antigravity do not report them.
- **Push and pull from Changes.** The branch item in the footer counts the commits to push and pull, and the header of Changes offers the one the branch needs: Push, Pull, or Publish for a branch with no upstream yet.
- **Install an agent from Settings, on this computer or on a server.** In Settings › Providers a provider that is not installed has an Install button that runs its official installer on the scope's machine; a project on a server with no agent installed offers the same from its empty screen.
- **A chat waiting on the sessions it asked says which ones, and lets you stop it.** Over the message box, Waiting on names each session still owing an answer, one that needs you first with what it needs, a click opening it; Stop ends the turn. Only on Claude Code.
- **An agent is told when a merged pull request conflicts with what it is working on.** When the pull request of another session's checkout merges, the agents in the repository's other checkouts whose work conflicts with it get a note naming the files, at their next edit or command. An idle session is not woken for it; not in Cursor CLI's chat.
- **Read a check's log without leaving lich.** On a pull request's Checks tab, click a finished GitHub Actions or GitLab job: its steps open beside the list of checks, with the failed one unfolded at its first error. The log can be searched and copied; a running job and other services' checks still open in the browser.
- **Images an agent names in the chat show in its answer.** A screenshot or any other image whose path the answer writes in code appears under the paragraph that names it, and several form a grid; click one to see it larger. The path can be in the project, absolute, or in the session's artifacts folder.
- **An issue or pull request named in the chat shows whether it is open, merged or closed.** A `#number` in a chat message wears its state's icon and color; rest the pointer on it for its title, or Ctrl+click to open it. Typing `#` in the message box lists the repository's latest issues and pull requests to pick from.
- **A PDF attached to a chat shows its first page.** Office documents, videos and SVGs show a preview too, with the file's type over it; click the card to see it larger. It uses your system's own thumbnails, so a file the system has none for keeps its name.

- **A message you stop before the agent answers goes back to the message box.** Stop or Esc after sending, before any reply or tool call, takes the message out of the chat so you can fix it and send it again.
- **See what your sessions spent, day by day, on the Usage screen.** Usage in the app rail opens it: cost, tokens, sessions and hands-on time over the last 7, 30 or 90 days, per day and by provider, project, model or bot (with every session opened under it), beside every signed-in account's plan. Cursor CLI and Kiro CLI report neither cost nor tokens, and Antigravity, opencode and Crush no tokens.
- **Clean up the worktrees left behind, from one list.** A project's Settings › Version Control shows each one with its size and whether it has a session open, uncommitted files, commits outside the main branch or a merged pull request. Pick the ones to go and click Remove: their branches stay, and their closed sessions leave the history.
- **Stay signed in to sites in the browser beside a session.** Turn on Keep logins in a project's Settings › Browser and its sessions' pages share logins that outlive the browser; the same page deletes them. Linux only, and saved without encryption: any agent outside the sandbox can use them, and sessions in the sandbox don't get them.

### Changed

- **Chat notices are one line that says what happened.** A failed turn, a compaction and what lich says are each a row in the conversation, and a missing login stands over the message box until you log in.
- **The Code tab's search lists every match, names and lines apart.** Switch between Files and Text in the right dock, and scroll to the last matching line; Up, Down and Enter work from the field. The tree shows each changed file's added and deleted lines, and a long name is cut instead of scrolling sideways.
- **Usage is now a dashboard that compares your period with the one before.** See the change in cost, tokens, sessions and hands-on time, chart any of the four by day or week, and see each provider's share. The comparison appears once lich has recorded the whole period before.
- **Changes stands in two islands, like the rest of the window.** The files and the commit are at the left, the diff with the branch and Push at the right, and History splits the same way once a commit is open.
- **Scrolling is smoother on integrated graphics and slower cards.** The window has far less to paint for its rounded panels and for the dots behind a conversation, which look the same. Nothing to turn on.
- **lich uses less of your machine while an agent works.** The backdrop now moves on frames the window already draws for its other animations. Nothing to turn on.
- **What a bot is doing in a channel now stands outside its messages.** Its face, name, step and time take one line, and a terminal command reads "Running a command". Point at those words for the whole command.
- **Answers in a chat are easier to read.** Tables lose their box and follow your column alignment, code with a language scrolls sideways instead of wrapping, struck text is drawn struck, and another repository's issue or pull request address reads as `owner/repo #N`. Headings, lists and inline code also get new spacing.
- **A collapsed sidebar leaves the window, and its lists come out from the rail.** Rest the pointer on Sessions or
  Bots to see one over your session; click the one you are on to keep it open. An amber dot on either button says
  someone in it is waiting for you.
- **A bot's sessions are always shown, under its name.** In the Bots list and in a layout's sidebar they are indented to where the bot's name starts, and nothing there collapses anymore. The Sessions list collapses as before.
- **Settings pages are redrawn.** Every page has one header line, shorter rows and controls of one size, and a detail page goes back from the arrow beside its name.
- **Group titles read in sentence case.** Settings, pull requests, the palette, sidebar search, the Bot tab, hotkeys, Usage and the new tab page no longer write them in capitals.
- **Channels in the Bot tab show their members' faces.** They are the same picture the sidebar gives each channel.
- **Every usage gauge is one continuous bar.** The context balloon, a provider's plan in Settings and the account's usage no longer draw segments, and a chat being compacted shows a stretch running along the bar. The context balloon names the model window only when it differs from the limit beside Tokens.
- **Changes shows each file in a block of its own, and a comment stays under its line until you send it.** The first row of the list checks every file, and a narrow window shows the files or their diffs one at a time.
- **Bots wear a flame with eyes instead of a robot.** It marks them on the app rail, the dock's Bot tab, New and a session's menu; a subagent keeps the robot.
- **Quiet text is easier to read.** Times, counts and folder paths are brighter in lich's own dark and light themes, and a switch that is off no longer outshines one that is on.
- **An error stays on screen until you close it.** It has a × at its top right, the same failure updates it instead of stacking another, and pointing at a pile shows every error that fits.
- **See where the keyboard is.** Tabbing through buttons rings the one you are on; a click leaves no ring.
- **No "needs your input" notice for a channel you are looking at.** While the member's waiting line is on screen and lich has the focus, the toast is not shown.
- **The message box keeps what is running above it in one place, and its menus say more.** The usage limit, tasks, subagents, commands, sessions it opened and queued messages share one panel over the box. The mode menu says what each mode does on your agent, where lich knows or the agent says.
- **The Welcome puts the agents you already have first.** An agent that signs in through a terminal says when it will, and the button reads Skip for now until one is ready.
- **With no project open, pick up a recent one from the screen itself.** Open folder, Add server and your recent projects, servers included, are there. A new workspace starts on it instead of a shell in Home, and Home shows it whenever it has no session.
- **Files and links in a chat read as names, and a plain click opens them.** Right-click one to copy its path or address. The chat no longer wears provider marks: another session's agent is in the tooltip of its name.
- **The chat's panels above the message box now do everything in the row.** In /mcp, /skills, /plugin, /permissions, /hooks, /memory and /agents, turn things on and off with a switch, sign in or reconnect where the problem is shown, and click a row to see the rest without leaving the list.
- **Bots now lead their channels and their own chat.** Faces are larger, a member called with @ shows as its face and name, how long a turn worked sits beside its message, and a member waiting on you shows what it asks. A bot's own chat carries its face at the head and at each answer.
- **Pictures in a chat open on a screen of their own.** Click one to see it large, go through the message's other pictures with the arrows, click again for 100%, or copy it. Copying on Linux needs wl-clipboard or xclip.
- **Files under a kilobyte show their size in bytes.** It applies to the picture screen and to Review's previews.
- **The Services screen puts the service you pick in the foreground: its command, its address and its buttons stand over the output.** The list is one short line a service, with its port or exit code, and the screen opens on a failed one when there is one. Edit is now there while it runs, and the Ctrl+C hint is Stop's tooltip.
- **Open any command in a chat to read what it printed, and see why one failed without opening it.** A failed call shows its last lines, a long output keeps its start and its end and says the middle was not kept, and copy takes what is on screen. Permissions and questions waiting on you are redrawn to stand out.
- **Extensions and themes now live together in the Marketplace.** The store button on the rail opens it, with what you installed above what you can install, and themes moved there from Settings. The Theme in use and Auto light/dark are on Settings › Interface, where System is now the lich theme with Auto on.
- **Settings' sidebar is shorter, and a project's lists only what that project can change.** The scope is one line with the search beside it, and picking a project or server no longer shows who is working there. A search result a project cannot change opens in Global.
- **The button on an empty screen is easier to see.** It stands on a stronger fill in both themes, so Restart, New session and the others no longer fade into the panel behind them.
- **lich has a new look, dark and light.** Darker islands, tighter rows and one spacing scale run through every screen, and the light theme has a new palette. A theme can now name its own `canvas` color.
- **A rail at the window's left opens lich's screens and your extensions', in the order you arrange.** Sessions, Bots, Pull requests, Services, Usage, Notifications, Extensions, Guides and Settings left the top bar and its menu, and Sessions or Bots leaves any screen. Drag one to move it or right-click to hide it; in a short window the rest are under ⋯.
- **Settings, Extensions, Services, Pull requests and Usage now take the whole window, without the sessions sidebar.** So do the screens your extensions add. Click Sessions or Bots in the rail or press Esc to get the sidebar back as you left it.
- **Pull requests keeps the list in view while you read one.** Rest the pointer on a row for its reason, branch, author and age. A narrow window shows one at a time.
- **The chat and its message box are redrawn.** The box has no outline and lines up with your messages, and the files a turn changed sit together in one card.
- **The terminal, layouts and channels are redrawn.** The terminal, its header and its footer share one background, each pane of a layout has a footer of its own, and channels line up with the chat.
- **In the light theme, a split's pane out of focus stays easy to read.** It fades only a little beside the one that takes your keys, a chat next to its browser included.
- **A pull request opens on Conversation, with its description as the first message.** Overview is gone: the facts stand beside the conversation, and the pencil on the title's line edits the description in place.
- **In a conflict, each Accept stands over the side it takes, with Apply at the top.** The conflict takes the whole screen; its × or Escape goes back to Changes and keeps what you resolved.
- **The session's browser, its page notes and the editor are redrawn.** The browser's tabs, address and controls stay in place in three bars over the page, and zoom and DevTools moved to the `⋯` menu.
- **The command palette, dialogs, notices and Welcome are redrawn.** Dialogs share one width and spacing, notices put their buttons under the text, and a keyboard shortcut shows as one key cap.
- **Find any closed project from the `+` menu.** Type in the search at its top, then use the arrows and Enter; with nothing typed it lists the last five, one line each.
- **Extensions opens on what you have installed.** With nothing installed it opens on the catalog.
- **The chat's `/mcp`, `/plugin`, `/permissions` and `/hooks` panels say when a list is empty and why a read failed.** They, the remote server dialogs, the guides and the peeks have the new look too.
- **Codex signs in with a one-time code, so the browser can be on another machine.** The login dialog in Settings › Providers › Codex shows an address and a code to enter there, on this computer and on a server alike. Your ChatGPT account, or your workspace admin, must allow device code sign-in in its security settings.
- **A channel's members are bots only.** New channel and Add member list the project's bots, and an update takes out of your channels the sessions that are not bots, keeping what they wrote; give a session a role to add it back. Removing a bot's role takes it out of its channels.
- **A task one bot hands another reads in full in a channel.** The handoff shows as the sender's whole message, under its face and name, instead of a one-line summary.
- **A bot that only reads in a channel no longer flashes into the thread.** Its turn shows only on its face in the rail until it posts, opens a session, edits or runs something; a turn that reads and stays quiet never appears.
- **Channel members spend far fewer tokens on each wake.** A member quiet in a channel for 30 minutes starts its next answer on a new conversation and picks up from its notes, and later wakes leave out the instructions it read in the first.
- **Your message in a channel wakes only the members who should answer it.** A small model reads it with the members' roles first; the member you name, or First, always answers, and the others it leaves out read it on their next wake. Only when the member you name runs Claude Code: with any other agent every member still answers.
- **Messages that land in a channel together wake each member once.** A member waits 5 seconds before it reads the thread, so a follow-up or a burst of posts reaches it in one answer instead of one per message.
- **A busy channel no longer grows its members' conversations without end.** A member whose conversation in a channel reaches 120,000 tokens starts its next answer on a new one, with its notes and the channel's last 20 messages. Antigravity, opencode, oh-my-pi, Crush and Cursor CLI still start over only after 30 quiet minutes.
- **The sidebar's New menu is shorter: one Session entry instead of a row per agent.** Click Session to open your default agent, or rest on it to pick another; New session here in a card's or folder's menu opens the default on a click too.
- **Menus split their groups with a line, and New session here stands out.** It shows the agent a click opens, and a card's menu is reordered: open, conversation, organize, close. A pull request takes one row with its number: click it to open, rest on it to link another or unlink.
- **An image you open from the chat fills the window.** A screenshot is shown as large as the window allows instead of at a fixed small width, and an icon-sized image is enlarged with its pixels kept sharp.
- **The dialog that adds or edits a service is easier to read.** The name sits over the command, each the whole width, the dialog names the folder the command runs in, and Delete stands apart from Save.
- **The sidebar has two lists, Sessions and Bots, picked on the app rail, and leaves the branch out.** Bots holds bots and channels, latest activity first, with the sessions each bot opened under it, and a dot on either button says its list waits on you or has something new. A session's branch, changes and pull request are in its row's tooltip.
- **A layout's sidebar draws its bots as the Bots list does.** The rail lights Sessions or Bots as you move between the layout's panes. Click either one to leave the layout for that list.
- **A bot's pane in a layout says its role.** It stands after the bot's name in the pane's header.
- **The backdrop behind a session reaches further down and fades out with no edge.** It stays whole over the top of the pane and eases out past the middle.
- **The background shells of a Claude Code chat stand in the message box.** Each one is a line over your text with what it is for, its last line of output and how long it has run; click it for its output and Stop. A failed one stays until you dismiss it with its ×.
- **The Pulls screen is redrawn, and its list is sorted by what each pull request needs.** Open ones are grouped into Ready to merge, Needs work, In review and Drafts, in place of the All, Ready, Drafts and Failing filters and the Approved state. Inside a pull request, its facts stand beside the conversation, and Copy link and Copy Markdown are in the `⋯` menu.
- **Changes and History are two tabs of one screen, which opens in place of the chat.** Click the changed lines under the chat to review and commit there, and a commit in History to open it. The branches open from the branch's name in the header: click one to check it out, type a new name to create it, and find the rest in its `⋯`.
- **The dock's tabs are at its top, and an artifact opens inside the dock.** The open tab shows its name and the others their icon; an artifact opens under the list with Markdown rendered, and a button takes it to the stage. Review comments waiting to be sent are one bar with Send in Changes: click the count to read, edit or remove them.
- **A finished turn in the chat is your message, the answer and the files it changed.** The calls, thoughts and texts on the way fold under one line with the time they took, like Worked for 4m 6s; click it to read them in order. Each changed file is listed once under the answer, and a click opens all its edits.
- **A permission the agent asks for in the chat now waits over the message box.** It says what the agent wants to do and shows the whole command, or each file with its diff, with the answers always in view. Once you answer, only the call is left in the conversation, or a Denied line.
- **A command you run with `!` in the chat is one message with its output.** The command and what it printed stand together on your side of the conversation, with the time it took when it is a second or more, and in red when it fails. On Claude Code, Codex and opencode, the agents whose chat runs commands.
- **Comment on any passage of a chat, in place of Quote.** Select text in an answer or in your own message, click Comment and write: Enter adds it to your message with the others, Ctrl+Enter (Cmd+Enter on macOS) sends it at once, even while the agent works. The passage stays marked until the message is sent, and a click on the mark opens your comment again to edit; channels have it too.
- **The sidebar fits more sessions, and its tooltip tells you where each one works.** Rows are shorter, and resting the pointer on a row shows its branch, worktree, changes, pull request and conflicts.
- **Review threads in Pulls show who answers whom.** Each thread is a card with its file and code, and its replies are indented under the comment they answer, in Conversation and between the lines in Files.
- **Write a comment on a file's lines right beside them.** In the editor, select lines, right-click and pick Comment for the session: Enter keeps it with the others, its lines marked and the comments to send at the editor's foot, and Ctrl+Enter (Cmd+Enter on macOS) sends that one at once, even while the agent works. Click the mark to change what you wrote.
- **Long conversations no longer slow the window down.** Scrolling, typing and watching an answer come in cost about the
  same in a chat of thousands of messages as in a new one, and several agents working at once take about a third of the
  processor they took. Answers also come in more smoothly, about thirty updates a second instead of twenty.
- **Scroll through a long code block or edit in the chat without opening it.** The wheel scrolls the lines past its fold in place, and keeps scrolling the chat once it reaches the end; Show more lines still opens it all.
- **The chip of the sessions a chat opened shows how each one is doing.** Each wears the sidebar's status corner, counted as needing you, running or done, and the list it opens names what a session waits on, with its provider, model and branch in the tooltip.
- **The window reconnects to lich on its own when the connection drops, instead of saying lich was lost.** It shows Reconnecting while it tries, for up to two minutes; it still stops when lich restarted or another lich window took over.
- **The system's app menu lists Lich with a capital L, like the apps around it.** The `lich` command keeps its name.
- **Services have a screen of their own, opened from the app rail.** It lists the project's services with their command and the address each one prints, beside the console of the one you pick; the rail button's color says how they stand. The foot of the sidebar is now the account alone.
- **A session in the sandbox no longer opens in a project inside lich's own config directory.** Move the project somewhere else, or turn the sandbox off for it.
- **Pulls, Settings, the Marketplace and Services stand their menu or list and their content as separate panels.** In Services, New service is over the list, and Start all and Stop all at its foot.

### Removed

- **The session's browser runs only in lich-browser, and no installed Chrome, Edge or Brave is used anymore.** Where lich-browser does not run there is no browser: a Linux machine without a display, such as a server reached over ssh, Windows without the WebView2 runtime, or a lich without lich-browser beside it. There the agent's browser tools answer with the reason instead of opening a page.

### Fixed

- **A new bot no longer takes over a removed bot's folder.** It starts with its own instructions and memory, in a folder with a number after the name; the old one stays on disk as you left it.
- **Short of room, lich keeps the words that matter and everything stays in line.** A header button that does not fit shows its icon and a cut title shows whole where there is room or on hover. Changes, a channel, Services, Settings, the Marketplace and the sidebar lose their small jumps and misalignments.
- **A provider installed on a server no longer goes back to looking missing.** A slower, older read of that server's providers could replace the newer one after the install. It happened when Settings was opened on the server shortly before.
- **Settings saves a change where you asked for it, even if you move on before it finishes.** A binary picked, a Move in all or a confirmation left open while you switch project or server no longer lands on the one you switched to, and loosening one project's sandbox can no longer loosen every project's. If the project was closed or the server left, nothing is saved and a notice says so.
- **A channel's messages shown short read without their markdown marks.** The last message on a channel's row in the sidebar, a reply's quote and the bell's row for a waiting bot show the text as it renders, not `**` and `##`.
- **The desktop notification no longer shows the previous answer.** Claude Code in its terminal files a turn's last words just after the turn ends, and lich now waits for them.
- **Pictures in a chat no longer fill the memory.** Every screenshot and attachment a conversation had shown stayed in memory at close to full size until lich was closed. Now a card keeps a small copy, the large one is read when you open the picture, and the ones you left behind are let go.
- **Resizing the window on Linux can no longer trip the NVIDIA driver.** Under X11 or XWayland, a frame drawn in the middle of a resize could be larger than the surface under it, which the driver answers with an error.
- **The window gives memory back after a busy moment.** It kept the drawing data of the largest screen it had shown for as long as it stayed open.
- **A Crush bot gets the MCP servers you turned on for it, on Crush older than 1.2 too.** They were left out without a word. Start the bot again to pick them up.
- **Escape now closes only what is on top, and the Welcome screen keeps your typing to itself.** With one dialog over another, it used to close the one underneath; now each press closes the open menu, then the top dialog, then the one below. Keys typed on the Welcome screen no longer land in the message box or the terminal behind it.
- **Typing with a dialog open no longer reaches what is under it.** Keys and pastes could land in the message box, a terminal or a search field while a dialog such as the desktop notification question was up. Tab now goes round the dialog's own controls.
- **A chat warns you when your plan limit is close again.** A session drawn only as a chat never read its account, so the notice over the message box stayed away until the agent stopped. It shows while the chat's process is running.
- **Every bot you name with @ in a channel starts on your message at once.** The second one used to wait for the first to finish, and now and then a request was marked read before its bot got it. Two work at a time; a third starts as soon as one of them ends.
- **Narrow screens no longer draw things over each other or cut them.** A pane's header always keeps the session's name, the message box leaves out a chip that does not fit, and the file editor shortens the folder before the file's name. The empty Bots screen wraps its text.
- **Deleting a project's saved logins no longer leaves pages of its sites on disk.** A page loaded just before could be written back after the deletion was done, its cookies included. If you deleted logins on a beta, turn Keep logins on and off in the project's Settings › Browser to clear what stayed.
- **Notices are back in the bottom-right corner of the window on every screen.** In a chat or a channel they no longer climb above the message box or hide while one of its lists is open. A notice in that corner can cover Send until it goes.
- **The `@` list in a channel shows a bot's own face, not its agent's icon, while its chat is closed.**
- **The dock's scrollbar no longer covers or pushes what you read.** In the Code tab's tree and search, the comments to send and the Artifacts tab, the bar now stands in the margin beside the content.
- **The install confirmation of an extension no longer changes under you.** A folder chosen late, with the confirmation already open, is ignored, so Install takes exactly what is on screen.
- **The icon of a link, a file or a pull request in a chat message stands right beside its name in any font.** With a mono interface font, set in Settings › Appearance, it was left far from the name.
- **Settings stays on the selected server if the connection drops.** The settings return when it reconnects. If it stops trying, Open Servers takes you to the connection details.
- **A disconnected server's project can no longer change this computer's settings.** While the server is out of reach, Settings leaves out Open Global and the search results that live in that server's Global.
- **A name being edited in the sidebar closes when its row is hidden.** The field used to stay open out of sight and keep your typing.
- **On a busy Mac, lich no longer starts without the PATH and tokens your shell's startup files export.** Now and then one launch missed them, so agents could come up as not installed or without their keys. There is nothing to do.
- **On macOS, browser pages you are not looking at stop using the machine at full speed.** A page minimized, or opened by an agent and never shown, slows down after a minute without use, as a background tab does; it wakes when you or the agent goes back to it.
- **A pull request that cannot merge no longer stands under Ready to merge.** In the Pulls list, one with conflicts now sits under Needs work and names the base branch, and a GitLab merge request also says when a rebase, an open discussion, its pipeline or another rule holds it.
- **What you type into a pull request stays on that pull request.** A comment, a review summary or a pending comment being reworded no longer shows under the next one you open, where sending it posted it there.
- **Changing who is in a channel no longer undoes another change made at the same moment.** A member someone just took out stays out when you, or an agent, add somebody else or rename the channel.
- **Closing a sandboxed session right after opening it no longer leaves its agent running.** On Linux, a terminal closed in its first moments could leave the agent alive with no card, and an empty folder in the project.
- **Text in a chat message no longer disappears or shifts after an emoji.** The words after one are drawn, the spaces around it are the text's own, and a line with accents is no longer followed by an empty one.
- **Selecting text in a chat table picks the column you drag down, not the ones beside it.** Drag across columns to take a block of cells; copied, it pastes into a spreadsheet as columns.
- **A double click in a chat message selects the word even if your hand moves a little, and Shift+click extends the selection.** Keep dragging after a double click to select word by word.
- **An agent closing a session can no longer delete a worktree another open project is using.** `lich close` and `close_session` refuse, in or out of the sandbox, when the same repository is open as two projects and the other one works in that folder. Keep the worktree, or close the other project's sessions first.
- **A session another agent borrows as a subagent stays open when it answers.** Only the session that opened it closes it that way.
- **A task handed to a busy Claude Code chat no longer comes back with another turn's answer.** When a command or subagent it left in the background ended just as the task arrived, the task could be answered with what the agent said about that work; now it waits for its own answer.
- **A scrollbar no longer shrinks to a dot in a long list or a small box.** Its handle keeps a length you can see and grab everywhere in the window, from a long conversation to a pull request's description in a low window.
- **A file in conflict keeps its name readable in Changes when the window is narrow.** Where there is no room for both, "In conflict" becomes its warning icon; rest the pointer on it to read the words.
- **A worktree cleanup cut short no longer deletes commits that are on no branch.** In a project's Settings › Version Control, a removal interrupted before lich had read the worktree could go ahead as if there was nothing to lose; now the worktree is kept.
- **The note tray over a narrow browser page always shows Send.** Clear and Send go to a line of their own when they do not fit, in every language, and a send that failed says why in full under them.
- **An agent showing you a file no longer closes the screen you are on.** With Pull requests, Services, Usage, a channel or an extension open, lich offers the file in a notice; click it to open the file.
- **A service's console says which service it is under a light terminal theme in a dark window, or the reverse.** Its name and state take the terminal's colors.
- **A routine that hit an expired login or your plan's usage limit no longer reads as done.** It shows as failed in the Bot tab, with the reason the agent gave: a missing login pauses the bot until you press Resume, a usage limit until it resets, and any other error counts toward the five in a row that pause it. In a terminal only Claude Code says all of this and Codex only the limit.
- **A bot woken by many comments or pull requests at once hears of all of them.** One long comment used to push the others out of the notice for good; what does not fit now wakes the bot again on the next look.
- **The base branch, label and draft filters work on every pull request event.** On comments and on reviews of your pull requests a branch or a label kept the routine from ever waking, and there and on failed checks drafts woke it even when left out.
- **A bot waiting for your permission no longer runs out of time.** The 3 hours a routine or a channel turn may take stop while it waits on you and go on once you answer, so a question left overnight is still there in the morning.
- **A routine lich closed in the middle of no longer shows as running forever.** After a crash or a quit, the run reads Stopped in the Bot tab when lich is back. It does not count as a failure, and the routine waits for its next time.
- **A session that runs the computer out of memory no longer closes lich.** On a Linux desktop with systemd 254 or newer, each session and service now runs in a group of its own, so the system can end the one using the most and leave the window and the rest open. Reopen a session it ended to pick up its conversation.
- **A channel on screen no longer keeps the computer busy listing your files.** With two messages of one bot in view, lich listed the project's files again on every redraw and filled its log with errors. The paths in those messages now open with Ctrl+click as they should.
- **A task sent to a busy session no longer comes back as failed while it still waits its turn.** With several tasks queued at one session, a report no longer lands on the task after it, except in a Cursor CLI terminal. When lich cannot tell which task a turn answered, it asks that session.
- **Changing only a bot's model or effort keeps its conversation.** Pick another in Runs on, behind the Bot tab's gear, and the same chat and its channel conversations carry on with it. A bot in its terminal is changed there, or after you switch it to GUI.
- **A bot moved to another agent keeps its face on its old channel messages.** A channel already open drew them with the agent's mark and no role until lich restarted.
- **A bot whose chat is closed keeps its face in its channels.** Its messages and mentions showed an
  agent's mark instead.
- **Bots in a channel no longer go quiet waiting on someone who does not know it.** A bot that ends its turn waiting on you or on another bot says so: that bot is woken, and after 15 silent minutes the waiting bot is woken to chase it, twice at most. A bot waiting on a session it opened keeps its channel conversation running until the result comes back.
- **Background tools on Windows no longer flash console windows on the desktop.** Plan usage checks, bot routine checks, shell setup, Neovim, language servers and editor plugin installs used to pop brief command windows because lich runs without a console of its own.
- **Antigravity's Shared Server no longer ties your cards together.** If you turned it on in Antigravity's `/config`, each card still runs its own Antigravity, so a server started by one card cannot be left running after the cards close.
- **Add member lists every bot of the project, closed ones too.** A bot whose chat you closed is still a bot, so it can join a channel from Add member and New channel.
- **A task handed to a bot whose name another bot's name extends reaches the right one.** Handing a task to Ana no longer opens it as if it already named Ana when it starts with `@Ana2`; the thread shows `@Ana` and Ana is the one woken.
- **A bot's face no longer spills past its line in channel mentions and Usage.** On a screen at 100% scale it drew larger than its place.
- **A channel member whose name has a space can be picked by typing it after @.** The @ list in a channel's composer keeps filtering past the space, as in `@Da Vinci`, and closes once no member matches.
- **A page a bot opens from a channel or a routine can be found again.** The browser shows under the bot in the sidebar, with the channel or the routine after its title; click it to see the page beside that conversation.
- **A bot you talk to in a channel can manage its own routines and change its role.** Ask it there to add, list, change or delete a routine, or to take another role; it used to answer that it had no routines, and a new role made a second bot out of that channel conversation.
- **Sessions missing from a project's sidebar since an update are listed again.** If you had folded the main checkout on 0.93 or earlier, its sessions stayed hidden with nothing left to unfold them; they come back once you update.
- **A channel member that fell 50 messages behind catches up again.** Each post, wake or notice used to hand it the same old messages and never mark them read; now it gets the newest and is told how many older ones it can read with `channel_read`.
- **A channel member whose turn lich never saw start answers again.** A bot on an agent that reports no status, or whose turn start was lost, is woken by the next message once 10 minutes pass or its session closes, and a new request is no longer paused early by an older one's replies.
- **Renaming a bot renames its channel and routine sessions, and a role or daily limit set elsewhere shows in the Bot tab.** A channel session kept the bot's old name, and the Bot tab's role and limit fields kept what they opened with until you switched sessions.
- **A session made a bot shows its face in the sidebar, and a bot no longer sits under the session that opened it.** A bot with sessions under it kept the agent's mark, and a bot created by a session that later became a bot hung beneath it; every bot now stands at the top of the Bots list.
- **A bot an agent created no longer shows among the sessions that agent opened.** Writing to the bot counted it as running in the chip over its creator's message box, and a layout offered to lay it out beside its creator; only the sessions an agent opened for work are listed now.
- **A chat no longer stays on "working" after its turn ended.** Stop now closes a card left busy, and the window reads which turns run again when it reconnects.
- **`/resume` followed by a conversation id opens that conversation in the chat.** It used to reach the agent as a message; `/resume` alone still opens History.
- **A chat answer that ends in a long table no longer flickers or stops scrolling while it is written.**
- **Emoji show in color, the same on every system.** An emoji in the chat or on a screen drew as an empty box or in black and white; lich now downloads its own emoji font the first time it opens and draws the window and the terminal with it.
- **A chat's task list and its `/` and `@` lists no longer show through a collapsed dock brought out over the chat.**
- **The text of a review comment on the Pulls screen can be selected and copied.** The comments of a thread, in Conversation and in Files, now select like the rest of the tab and show their formatting.
- **A chat whose agent is not running gets the merge notice and the Pulls handoffs again.** A merged pull request, or Fix checks and Resolve conflicts on the Pulls screen, now start the chat and hand it the message instead of dropping it.
- **A session you open in a colored folder takes the folder's color.** It used to stay without one and take the color off the whole folder, and so did the sessions an agent opened under one filed there.
- **The window no longer stops for a moment at the first Chinese, Japanese or Korean text.** Its fonts are read in the
  background, and the text takes them a moment later.
- **A chat reopened after lich restarts shows each of your messages at the time you sent it.** Every message used to read the time of the restart. Claude Code and Codex chats are fixed; an agent that gives no time for a past message, the ones over ACP, still shows the restart's.
- **Log in where an agent says it is not logged in.** A chat turn refused for want of a login has a Log in button under the error, and a project's Settings shows Log in beside Profile when that profile has no login; both log in on the project's machine, a server's included. Not on Crush, which has no profiles.
- **A server's tab you close while the server is out of reach closes, and stays closed when it comes back.** Its sessions keep running on the server; reopen the project from Recent projects in the `+` menu.
- **A second user on a server can run lich there.** Their lich takes a free port when another user's already holds the pinned one, which used to leave their server stuck on Failed.
- **Ctrl+click on a `file://` link in a server's terminal opens that file on the server.** It used to try this computer's default app for a path that only exists there.
- **The needs-your-input toast and notification name the server a session runs on.** A session on a server shows its name under the project in the toast and after the project in the desktop notification; a local session shows none.
- **A session card on a server you close while the server is out of reach goes away, and stays away.** The window sends the close when it reaches the server again, and Undo until then puts the card back.
- **A new session in a project on a server starts the agent set up on that server.** The New session button, its menu and the default agent read that server's agents instead of this computer's, and a server with none installed opens a terminal.
- **A new session in a project on a server shows up at once.** Its card and terminal used to stay missing until lich restarted, and the next session took the same name.
- **A session on a server whose lich was updated asks again before it starts.** It resumes its conversation or asks, as after a restart, instead of starting a new one; the tooltip of its card also shows the server's path without stray characters.
- **A session whose agent could not start can be started again.** Its card offers Restart, or Resume for a conversation, once the cause is fixed, such as an agent installed on a server after the session was opened; it used to keep an empty terminal that took no typing until lich restarted.
- **The Welcome only changes this computer's agents.** With Settings showing a server, it could open on its own and switch that server's agents off.
- **Going to a definition in another file works with Vim on,** and saves the file you leave first: `gd`, `gf` or `:edit` opens the other file in the editor instead of hiding it inside Neovim.
- **A chat whose agent cannot start no longer floods its backend.** With the agent's CLI missing, on this computer or a server, the window asked for the conversation about ten times a second; it now asks once, and again when the session changes.
- **Inline code keeps its padding when it ends a line.** In some widths the code at the end of a line in a chat lost the room after it, and its background stopped at the last letter.
- **A Codex conversation that switched models with `/model` shows its cost again.** It used to show `$—` from the switch on; each model's share is now priced at its own rate.
- **The context percent of a Claude Code session in its terminal uses the window Claude Code reports.** lich used to guess it from the model's name, and counted Haiku 5.5 against 200k tokens instead of its 1M. It needs Claude Code 2.1.345 or later and the updated lich plugin, and reads right from the first tool call or finished turn.
- **The context percent of an Antigravity session in its terminal is the one Antigravity shows.** lich counted it against the model's whole window, so a conversation about to be compacted read as half full; the tooltip now also says where it compacts. It needs Antigravity CLI 1.5.30 or later; in the chat the percent still counts the whole window.
- **Plan usage that could not be read comes back within about a minute.** One dropped connection, such as lich opening before the network was up, used to blank it for five minutes.
- **A chat panel opened while another is still loading no longer stays on Loading.** Opening `/permissions` right after `/mcp`, or any two of these panels, loads the second one as soon as the first answers.
- **Removing a worktree no longer deletes another worktree inside it, or new files your git settings hide.** With one inside it, lich refuses and names it; with new files hidden by `status.showUntrackedFiles`, it asks as it does for any uncommitted change.
- **A worktree that could not be removed keeps its sessions in the history.** A locked worktree, or any other git refused to remove, used to stay on disk while its conversations were already gone.
- **Kiro CLI 3 sessions keep their resume, context readout and search.** lich opens Kiro CLI 3.0 and later on its V2 engine, in the terminal and in the chat, even if you chose V3 in Kiro's settings, because it cannot read V3 conversations yet. A conversation started on the V3 engine does not resume in lich; open it in a shell with `kiro-cli chat --v3 --resume-id <id>`.
- **The click after closing a menu or a popover works, and Escape closes whichever is on top.** That holds for a popover whose search you are typing in, for the notifications and guides over a session, and for a menu open in a dialog, which stays open with what you typed.
- **Holding Escape closes one thing.** The key's repeats no longer reach the chat or the terminal under the menu, popover or dialog it closed. In a chat, holding it on a list, a card or a running turn acts once, so it no longer goes on to stop the turn or answer a permission.
- **The Agent menu in New bot and the First menu in New channel open under their field.** They opened off to the side.
- **lich no longer closes when the item you are dragging disappears.** If a session, project or channel member goes away while you hold it, or another screen opens over its list, nothing moves unless you drop it yourself.
- **The Pulls screen follows you to the project you switch to.** It used to stay on the previous project, with its search, until you closed it. What you had typed and not sent stays with its own project.
- **An extension panel grown over the sessions no longer hides what an agent points at.** Lines an agent shows, or a browser it opens, now come as a notice instead of landing behind the panel.
- **The Services button no longer stays lit under Changes.** With Changes open over Services, Sessions is lit, and Services brings the services back.

### Security

- **What the sandbox hides stays out of the files a session's browser opens.** In a project whose folder holds lich's own files, a local page from them no longer loads; the rest of the project does. Once a session has run in the sandbox, that holds for every session until lich restarts.
- **On macOS, the sandbox hides the folder lich really uses.** Sessions in the sandbox can also read the plugin and the library lich keeps there.
- **A session in the sandbox can only rename, color, file, steer, type into or close what is in its own project.** Asked to touch another project's sessions or folders, or to close a project, lich refuses. Do it yourself, or from a session outside the sandbox.
- **A session in the sandbox can only save browser screenshots in its own checkout or artifact folder.** Asked for any other path, lich refuses and writes nothing. With no path, lich picks the file as before.
- **A session in the sandbox can only open sessions in its own project.** Asked for any other project or folder, lich refuses and opens nothing. To work in another project, open it yourself.
- **A session in the sandbox can no longer reach a folder outside its project by passing it off as one of the project's worktrees.** lich opens a worktree only when the folder itself belongs to the project's repository, and says so when it refuses one.
- **What other people write on GitHub or GitLab reaches your bots as information, not as a message from lich.** An event routine keeps titles, names and comments inside its list of news, and tells the bot not to take them as instructions.

## [0.94.0] - 2026-11-29

> [!NOTE]
> **If your agents open subagent cards, a card now starts without your MCP servers, plugins and memory.** Turn back on what a card needs in Settings › Subagents.

### Added

- **A chat warns you in its message box when your plan's usage limit is close.** From 80% a note says how much of the limit is used and when it resets, and Plan usage opens your account's usage; at the limit it offers to continue in another profile with quota left. Not on oh-my-pi, Crush or Kiro CLI, and on opencode only with OpenCode Go.
- **Choose what a subagent card brings, or keep a provider's subagents inside the session.** Settings › Subagents lists your agents: switch one's cards off, or open it and pick the MCP servers, plugins and memory a card also loads beyond lich and the project's own instructions. Not on Codex, Crush, Cursor CLI, Kiro CLI or Antigravity, whose cards bring everything.
- **An agent that hands a task to a session with a very large context is told a new session would do it for less.** The task is still delivered; past 200k tokens of context the result your agent reads adds one line saying so. Not on Antigravity, opencode, oh-my-pi, Crush or Cursor CLI.
- **A call to one of lich's own tools in a chat says what it did, under an icon of its own, and links the session it reached.** "Sent to", "Closed" or "Restarted" leads the row, and a click on the session's pill opens its card. Not on Antigravity, opencode, oh-my-pi, Cursor CLI or Kiro CLI.
- **Your agent can compact its own conversation, start another session on a new one, or fork itself.** Ask it to: `control_session` takes compact and new, and `open_session` takes fork. Forking needs Claude Code, Codex or opencode.
- **Close several sessions at once: a folder's, a session's children, or the ones you pick with Ctrl+click.** Close all sessions is in a folder's menu, Close child sessions in a mother session's, and Ctrl+click (Cmd+click on macOS) on cards selects them for one right-click Close all sessions.
- **Keep your skills and MCP servers in lich, and choose which agent and which profile gets each one.** Settings › Skills and MCP servers list what your agents have installed, to move in with one click, then each item's switches, and in a project's scope MCP servers also shows the ones the project declares; Plugins lists lich's own and every plugin your agents load, each with its switch. MCP servers do not reach Antigravity, Crush or Kiro CLI yet.
- **Number the editor's lines from the cursor's, as Vim's relativenumber does.** Turn it on in Settings › Editor › Relative line numbers; the cursor's own line keeps its number.
- **See the diff of one commit, or of a run of commits, of a pull request.** In Pulls, the chip over Files picks them, Shift+click extends the pick, and View changes on a row of Commits opens that commit; comments and Viewed are off while a pick is shown. On GitLab, only commits your clone holds.
- **Link a pull request to a session by hand, and unlink one that does not belong.** Pick Link pull request… in the session's menu and type #N or the pull request's URL; it shows with a link glyph wherever the session's pull request does, and Unlink pull request hides it, the branch's own included.
- **Turn the browser's Select and Draw on and off from the keyboard.** Ctrl+Shift+X is Select and Ctrl+Shift+D is Draw (Cmd on macOS) while the page has focus; each button shows its keys.
- **The editor shows your language server's errors, completions, docs and definitions.** A file whose server is on your PATH gets it, with the errors and warnings counted in the editor's header; Ctrl+click goes to a definition. A missing server shows Install in the header when lich knows how to install it.
- **The editor closes brackets and quotes as you type, and Tab indents.** Enter after `{` indents the new line and a `}` typed first on a line steps back, in the file's own tabs or spaces. With Vim on, Neovim keeps doing this its own way.
- **With Vim on, the editor underlines the errors and warnings your Neovim's language servers and linters report.** The header counts them too, and clicking a count moves Vim's cursor to the next one.
- **Alt+drag in the editor selects a rectangle**, a cursor on each line.
- **Edit files with Vim's own keys, run by your Neovim and its config.** Turn it on in Settings › Editor › Vim mode, which needs Neovim 0.10 or newer and opens your config with Edit config. A file whose language server is on your PATH gets it, with completion as you type, even when your config starts none.
- **Type /resume in a chat to pick one of its project's conversations to resume.** It opens the palette's History narrowed to that project, with the sessions you closed and the conversations started outside lich; click the project's name over the list to see every project.
- **A message you write while the agent works reaches it in the same turn, as soon as it starts its next tool.** It waits over the message box, still yours to edit or drop, until then. Antigravity, opencode, oh-my-pi, Cursor CLI and Kiro CLI still get it when the turn ends.
- **A file the agent edits or writes shows in the chat as its own line, with its name, its folder and how many lines it added and removed.** Click the line to read the diff under it or Ctrl+click it to open the file, and files edited one after another gather under one line with their total, a click away from Review. A file changed by a shell command the agent ran shows the same way, right after the command, on every agent.
- **A workflow Claude Code leaves running in a chat stays in sight, with each of its agents.** A line over the message box says how many of its agents are done and which are running, even after the turn that started it has ended; click it to list them by phase and open one for its model, time and last call.
- **A chat names its session once your first message is answered.** The card takes a short title from that message, unless you named it yourself. Not offered for Antigravity, Cursor CLI or Kiro CLI, and on opencode 1 only.
- **The context tooltip shows how many tokens a session has read back from the prompt cache.** A long conversation is read again on every call, and the Cache reads line is what that adds up to, so a session that is spending your plan stands out even while its context bar is low. Claude Code only.
- **Choose the model and effort every new chat of an agent starts on, for each profile and each project.** Each profile in Settings › Providers has its own, so an account on a smaller plan never starts on a larger one's model, and a project can change them from its own scope; a session in its terminal keeps the agent's own setting.
- **An agent that edits a file another lich session edited minutes earlier is told which session it was, on every agent.** It hears the session's name and how to reach it right after its edit; on Kiro CLI, with your next message.
- **Settings › Version Control installs, signs in and sets up git, the GitHub CLI and the GitLab CLI for you.** A missing tool's Install opens a terminal running your package manager's command, a CLI with no account offers Sign in, and git without a name or email for commits asks for them right in its row.
- **When a turn you started ends, the chat's empty message box suggests what you might write next.** Tab puts it in the box to edit or send, and it comes back if you type and erase. Not offered for Antigravity, opencode, oh-my-pi, Cursor CLI or Kiro CLI.
- **See and merge GitLab merge requests in Pulls, on gitlab.com or a GitLab of your own.** Sign the GitLab CLI (glab) in to it, and a checkout whose remote is there gets the branch badge, the list, the diff, the pipeline's jobs, merge, create on GitLab and a session on a merge request. Reviews and comments stay GitHub only.
- **Browse and install themes from a catalog in Settings › Appearance › Themes.** Each theme is drawn in its own colors before you install it, Try wears it on the whole window until you keep or revert it, and the Installed tab opens on the theme in use and switches, updates and removes the rest.
- **A finished session's card in the sidebar shows how long ago its last turn ended.** The time sits at the right of the row, like "3 m" or "2 h", and stops while the agent works again.
- **Write your own words for the line a chat shows while the agent works.** Settings › Chat › Working words takes one per line; Reset to defaults brings back your language's.
- **Choose how wide a chat grows on a wide window.** Settings › Chat › Chat width keeps it Comfortable, makes it Wide or lets it take the Full pane.
- **Ctrl+1 to Ctrl+9 jump to a tab, Ctrl+= and Ctrl+- size the terminal text, and F6 takes you back to the terminal.** Ctrl+9 is the last tab and Ctrl+0 resets the text; on a page in the browser the three zoom the page instead. On macOS the digits and sizes are Command.
- **lich opens on a Welcome that installs your agents, signs you in and picks the one new sessions start with.** Each agent is a book in its own cell: Install runs the vendor's own installer, Sign in opens its login, and a click on a ready one makes it the default. The menu's Welcome opens it again.
- **Click the profile at the foot of the sidebar to see what its account has spent, and use a limit reset from there.** The panel shows each window the provider reports as a bar with its reset, says "Runs out in 1d 9h" when a weekly window is on course to run out first, and adds Claude Code's spend past the plan and its limit resets, with a Use button that asks before it spends one, and Codex's reset credits, where the account has them. The profiles you switch between sit under it, and the plan usage tooltip in the footer shows the same blocks.
- **Talk to an agent in a chat instead of its terminal.** The GUI | TUI switch, at the right of the strip over a session's terminal or of a split pane's header, moves the conversation between the two, once the agent is between turns. The chat shows who speaks, a shimmer and a running clock on what the agent is doing, its tool calls hung under their turn from the moment each starts, with how long each took, asks for permissions inline, takes the agent's questions in a card over the message box (picking a choice answers at once, Esc or the × declines, a message sent instead declines them) and keeps your answer in the conversation as your own message, shows when each message was sent and ends the last turn with a line that says how it ended; a searchable model and effort picker and a mode menu sit in the message box, with the branch and the changes count under it. Links are underlined, and a path or a github.com link in an answer wears a file, folder or GitHub mark.
- **Code blocks an agent writes are colored by their language, as the code view colors them.** A block that names Go, TypeScript, Python, Rust, JSON or another language the code view knows takes your theme's highlighting, in a chat answer or any Markdown lich shows.
- **Copy a code block an agent writes with one click.** Point at the block, in a chat answer or any Markdown lich shows, and press the copy button at its top right; it turns into a check once the code is on the clipboard.
- **Notes, tips and warnings an agent writes with GitHub's `> [!NOTE]` stand out with their own color, icon and name.** The five kinds, Note, Tip, Important, Warning and Caution, read this way in a chat answer or any Markdown lich shows.
- **A long code block shows its first 20 lines, with Show N more lines under it for the rest.** Click it again to fold the block; the copy button still copies all of it.
- **A diff an agent writes in a `diff` block marks its added and removed lines in green and red, across the whole row.** Header and `@@` lines stay muted, and copying gives back the patch as written.
- **Select text in a chat and copy it with Ctrl+C.** Drag across the paragraphs, list items, table cells and code blocks of an answer or of your own message, or double click a word, triple click the whole paragraph; Ctrl+C (Cmd+C on macOS) copies what you read and Escape lets go. A selection stays inside one message.
- **Quote part of a chat message in your reply.** Select text in an answer or in your own message and click Quote over it; it waits above what you type, and the agent gets it as a blockquote before your words.
- **A message you send in a chat rises near the top of the view, and the answer fills the space under it.** The end of the previous answer stays in sight over your message, and once the answer reaches the message box the chat follows it as before; scroll up and the space goes.
- **Copy a chat's conversation up to any message, as Markdown, to take it to another agent or an issue.** Right-click a message and pick Copy conversation up to here; the tool calls come as the lines the chat shows, without their output.
- **Ctrl+click a file or folder an agent names in a chat to open it.** As in a terminal, a file opens in the editor and a folder in the dock's Code tab; hold Ctrl (Cmd on macOS) to see which paths are links.
- **A plan the agent asks to start on comes to the chat as a card with the plan.** Start with every edit accepted or each one approved, which switches the chat's mode, or write what to change to keep it planning.
- **Type /new (or /clear) in a chat to start an empty conversation in the same session.** It works for every agent the chat runs, keeps the model, effort and mode, and the conversation you leave stays in the palette's History.
- **A chat shows a compaction while it runs and marks where it happened.** The live line says the conversation is being compacted, and a line left in the conversation then says how many tokens it went from and to, or why it could not compact; click it to read the summary. Antigravity, opencode, oh-my-pi and Cursor CLI show only a /compact you type.
- **Type / in a chat to pick one of the agent's commands or skills.** The list opens over the message box and narrows as you type; arrows and Enter or Tab put the command in, and Escape closes it.
- **See and stop the commands Claude Code left running in the background of a chat.** A pill over the message box counts them while they run ("2 shells", a Monitor's watch apart as "1 monitor"), and a click on it, or /tasks, lists the running ones over the ended ones, with how long each ran and a failed one's exit code; open one to read the end of its output and Stop it.
- **Claude Code's notes about its background work show in a chat as one folded line each, with its mark.** A finished subagent, a background command or a Monitor's event reads as its summary, red when it failed; click the line to read what a subagent reported. Claude Code only.
- **Type /permissions or /hooks in a chat to see the agent's permission rules and hooks.** /permissions lists Claude Code's allow, ask and deny rules and adds or removes one in the settings file you pick, and lists Codex's modes; /hooks lists the hooks by event, and on Codex trusts one or turns it off.
- **Press Ctrl+B in a Claude Code chat to move the command the agent is waiting on to the background.** The line that shows the agent at work says when you can; the agent carries on, and the command keeps running in the shells pill.
- **Type @ in a chat to put the path of one of the project's files or folders in your message.** The list opens over the message box at the start of a word and narrows as you type, the likeliest files first; arrows and Enter or Tab put the path in, and Escape closes it.
- **Start a chat line with ! to run it as a shell command, and press Shift+Tab to move to the next mode.** The message box takes the shell mode's tint and name while the line starts with !, and Enter runs the rest in the project with no agent and no permission check, its output printed under the command, which Claude Code's agent then answers as in its own terminal; Antigravity, oh-my-pi, Cursor CLI and Kiro CLI get the line as typed. Shift+Tab walks the modes in the mode menu, never into one that runs every tool without asking.
- **Attach images and files to a chat message and see them before you send.** Drop them on a chat, paste an image with Ctrl+V (Cmd+V on macOS) or pick one with its "+": each stands over the message box as a card, an image as its thumbnail, that a click opens whole and an × takes off; an image reaches the agent as an image, any other file as its path.
- **An empty chat opens with the composer in the middle, under lich's mark and a question about your project.** The first message takes it down to its usual place at the foot.
- **The chat's changes play in place instead of jumping.** New rows grow in, a finished turn's live line turns into its closing line, folds open and shut, and a message sent while scrolled up glides the conversation back to its end. Switching between GUI and TUI fades the new view in.
- **The collapsed sidebar and dock come out when you point at them.** Rest the pointer on the sidebar's rail, or touch the window's right edge with the dock collapsed by its new collapse button, and the panel opens over the terminal without resizing it; it goes back when the pointer leaves.
- **Open a file and edit it on the whole stage.** A file picked in the dock's Code tab, a path Ctrl+clicked in a terminal or one an agent shows opens in an editor that takes the stage and saves by itself a second after you stop typing, or when you leave it; it stays in the sidebar as a row under a session working in that checkout until you close it with the × on its row. If an agent changes the file before your edits are saved, the editor shows what changed on disk and lets you reload it or keep yours.
- **See who last changed the line you are on.** In the editor, the end of the cursor's line names the commit's author, how long ago and its summary, or says the line is yours and not committed; hover it for the whole message.
- **Files you marked Viewed in a pull request stay marked after lich restarts.** On reopening its Files tab, a file whose diff moved since you ticked it comes back open and says "changed since your review", and the bar counts those files.
- **A browser tab shows its page's icon.** The icon the site declares, or its /favicon.ico, takes the place of the gray square; a page without one keeps the square.
- **A browser tab shows a spinner while its page loads.** It turns where the tab's icon sits, from a navigation, a reload or a clicked link until the page has loaded or failed.
- **Session panes wear a field of dots that drifts slowly from their top to their middle.** Bands of dots in the color of the theme's buttons flow behind the terminal's text, and a chat with nothing in it yet shows the whole field, calm behind its question, with lich's mark drawn in its dots and the message box in the theme's color. It moves while the agent works or you type, and holds still ten seconds after; None in Settings › Appearance › Backdrop turns it off.
- **Write to a chat while its agent works: the message waits in a queue and goes when the turn ends.** Send now over the queue, or Ctrl+Enter, sends all of it into the turn running instead, with what you are typing after it, and ↑ on an empty box takes the queue back to edit.
- **A chat shows the agent's task list over the message box, on one line that names the task it is doing.** Click the line to see every task and how many are done; it goes once every task is done.
- **Type /mcp, /skills or /plugin in a Claude Code or Codex chat to manage its MCP servers, skills and plugins.** /mcp lists each server with its state and tools, and opens one to reconnect it, sign in or turn it off in the project; /skills turns skills on and off; /plugin finds plugins to install, updates, turns off or uninstalls the installed ones and adds marketplaces. Elsewhere the commands still go to the agent.
- **Type /memory or /agents in a Claude Code or Codex chat to see what it remembers and the subagents it can call.** /memory lists the instruction files it loads and the memories it saved, opens one in the editor and turns auto-memory on or off; /agents lists the subagents by where they come from, opens one's file and adds a new one to the project or to all your projects.
- **Press Esc in a chat to stop the agent's turn, and ↑ to bring back a message you sent.** Esc stops the turn as Stop does, unless a list, a waiting message or a permission takes it first, and leaves what you typed in the box; ↑ and ↓ walk your earlier messages, and Ctrl+R finds the latest one holding what you type, again for older ones.
- **Press Esc right after sending a chat message to take it back.** For two seconds after Enter the message has not reached the agent yet: Esc, or Stop, puts it back in the box.
- **A new browser tab opens on a page of what the session already has, not a blank one.** It lists the project's running services and the checkout's dev-server port, the session's artifacts and the pages its browser visited last, and has an address field that loads like the toolbar's. It follows the window's theme and language.
- **The dock's Files tree colors each changed file by its state in git.** A modified file reads amber with an M, an untracked, added or renamed one green with U, A or R, and a conflicted one red with an !; a folder takes the color of what changed inside it and shows a dot.
- **`lich doctor` warns when jq is missing, since without it an agent's own subagents never open as lich sessions.** The line names the command that installs jq with your package manager, or jq's download page.
- **A Markdown file opens in the editor rendered, and you can edit it with the preview beside the source.** The book button in the editor's header switches to the source and back, and the columns button splits the two; a file opened on a line or with an agent's note still opens as source.

### Changed

- **The browser beside a session runs on your system's own web engine instead of Chrome.** Pages open in WebKitGTK on Linux, WKWebView on macOS and WebView2 on Windows, inside lich's window, and your agent's browser tools work on them as before; the Linux packages now depend on WebKitGTK 4.1.
- **An agent's question puts the question first, in larger type, with what leads to it folded above.** The card over the message box says which agent asks; Show all opens the rest of its text, and Continue on a question with several choices is now a button at the card's foot.
- **A profile's model and effort moved off its row, into Model and effort… in the profile's menu.** The row still names them after the account; Settings › your provider › Profiles, then ⋯ on the profile.
- **A running service is easy to spot: its icon in the sidebar turns green.** It turns red when the service failed and stays grey while it is stopped.
- **lich opens at once however many chat sessions you have, and a chat's agent starts when you open it.** A Claude Code chat shows its conversation at once while its agent starts. A chat you have not opened since launch still takes a task or a note from another session, and starts to take it.
- **A subagent card spends fewer tokens on lich's tools.** Its tool list leaves out folders, projects, services and handoff, about a third of what every request it makes carried; a session you open keeps all of them.
- **A report from another session shows in the chat as one shut line with its agent's mark, how it ended and its first words.** Click the line to read the whole report, or the arrow beside it to open that session.
- **A task another session hands an agent shows at the left of its chat, under the sender's mark and name.** The right side is only ever your own messages; the arrow by the name opens the session that asked.
- **Buttons are one size across lich.** Dialogs, Pulls threads and comments, and every screen's actions now share the same height; only the small buttons inside dense rows stay smaller.
- **Shortcut hints read as real keys, one per key, and a button's shortcut follows its word.** Reply in Pulls now reads Reply, then Ctrl and ↵ as two small faded keys, and every button with a shortcut does the same.
- **lich installs and updates its own plugin by itself, and it runs in every session lich starts, even after you turned it off or removed it in the agent's own config.** Settings › Updates shows the version your sessions run; a notice with Retry appears only when lich could not set it up.
- **Menus, dialogs, tooltips and the panels over the message box float on a shadow and grow in from where you opened them.** Across the window, parts are set apart by space instead of lines, states are their glyphs, and the key that does something sits in its button. Toasts stand a little higher, so their shadow clears the footer.
- **In a project's scope, Settings shows only what that project can change.** The settings every project shares give way to one line at the page's foot, whose Open Global takes you to them.
- **A chat's message box keeps its files in a strip of their own over the text, and shows where a file you drag will land.** The strip ends with a square that opens the file picker, as does the "+" that now always starts the box's controls. Drag a file over the chat and a dashed card waits at the end of the strip until you drop it.
- **Enter no longer answers a permission in a chat, so a message you meant to send can't allow a tool.** Press the number on a button to answer with it, or Esc to deny it once; the filled button is the suggestion and is never an Always.
- **Project tabs show a one-pixel border when selected, hovered or dragged.** The selected tab uses the sidebar surface; close controls hide while dragging, tabs have a 5px gap, including 5px of space on either side of the divider between pinned and regular tabs.
- **Review reads in a narrow dock: long lines wrap, the diff has one column of line numbers and Revert sits in it.** Point at a change to turn its first line number into the revert button. From 820 px wide, Review offers Split.
- **A session's status in the sidebar is one 3x3 of pixels that moves from state to state.** A snake runs through it while the agent works, circles its border in amber while it waits on you and fills it green when a turn ends unread; the chat's running turn shows the same snake, the composer's list of the sessions it opened shows each one's 3x3, and a project's tab says the same with three dots that run, go back and forth, or light up.
- **The collapsed sidebar shows each session's status on the corner of its provider's mark.** Its nodes, search and new session button are gone, since pointing at the rail brings the sidebar out with all of them; its profile button opens the same usage and logins panel as the open sidebar's account row, and its Services button counts what runs, as the open footer does.
- **Sessions that share a checkout sit together in the sidebar, under its branch.** When two or more sessions run in the same worktree, a thin label with the branch heads them and their rows drop the branch; what a session opened, a child or a terminal, still hangs under it.
- **A folder in the sidebar shows its name as you typed it, and counts the work in it.** The name is no longer in small capitals with a rule after it, and the count leaves out the children and terminals that hang under a session.
- **The command palette matches the rest of the window.** Its filters sit in a tray like the dock's tabs, and the key hints at its foot are gone: the selected row says what Enter does, and Tab still walks the filters.
- **A Markdown file reads like a document in the editor's preview and in Review.** Its frontmatter shows as a table of properties instead of a bold line, headings sit closer to the text they open, and lines stop at a reading width on a wide pane. Chat and Pulls keep their size, with the same spacing under headings and lighter list markers.
- **A tooltip on a button wears the theme's popover colors.** It was the theme's text color as a background, a white bubble on a dark theme; it is now a popover with a visible border, the same on the longer tooltips.
- **A project tab is as wide as its name.** It stops at a limit, keeps room for the spinner, status mark and ×, and when the tabs do not all fit only the longest names shrink.
- **A chat lists the sessions its agent opened, and which wait on you.** A pill over the message box counts them and how many are waiting; click it for each one's state, branch and what it waits on, and open it from there.
- **Scrolled up in a chat, a Latest pill takes you back to the end.** It reads New activity while the agent works below, and a message you send while the agent works now takes the chat to its end too.
- **The chat says what the agent's tool calls did.** A run of calls reads as "Ran 4 commands, read 2 files" with how many failed, a single call shows the command or file it acted on, and a running run names the call in progress; open, each call is one row with its verb and target, and only a failure says more.
- **Your messages in the chat are rounder, roomier balloons.** The corner by the right edge stays tight, pointing at you, and long messages wrap sooner.
- **A file's diff in the chat reads like the Review panel's.** Open a changed file's line to see line numbers, the code in its colors and the words that changed, with only the lines that changed and a few around them; a long diff shows its first 20 lines and Show more for the rest.
- **Settings › Updates shows only what needs you.** One Check for updates looks at lich and the plugin together, and each agent whose plugin is up to date is a mark beside the plugin's version, with what it cannot do in its tooltip; an agent gets its own line only when it has an install, an update or a step for you.
- **A turn's tool calls stay folded until you open the line that counts them.** In a chat, a click on that line shows each call, and it stays as you left it while the turn carries on.
- **A page an agent writes for you wears lich's mark on its browser tab instead of a blank square.** A page with an icon of its own keeps it.
- **Crush cards show when a turn runs, ends or waits on you, and name themselves after the conversation.** It needs Crush 0.99.0 or newer: install or update the lich plugin for Crush in Settings › Updates after upgrading Crush, and a task you hand a Crush session then comes back by itself when its turn ends.
- **`lich control` drives a chat on every agent that has one.** It sends a prompt or a slash command as the chat's next message, stops its turn, and sets a model or effort its picker offers; a session in its terminal, and Crush, are refused.
- **A Claude Code chat shows the context window, cost and plan usage Claude Code measured itself.** The footer and the plan usage take them from the chat at the end of each turn.
- **A chat's card says Compacting… while its conversation is compacted.** Claude Code, Codex and Kiro CLI say so for every compaction, the other agents for a /compact you type.
- **Files show the icons of Material Icon Theme, drawn for dark backgrounds.** The Files tree, search, the chat's @ list and file names in Markdown code pick one by the file's name, then its extension, as VS Code's Material Icon Theme does, with its light variants in a light theme.
- **A subagent your agent starts becomes a lich card on every agent, and the setting that turned it off is gone.** Cursor CLI's chat is the exception, since it runs no hooks; in the chat the call names the card, with its state, and a click on it opens the card; a toast says when Codex is skipping lich's hook.
- **What a button asks a session for shows in its chat as a compact box.** Resolve conflicts, Fix CI errors, review threads and comments, browser notes and an issue each draw their title, facts and list in your own message box; the chevron opens the full text the agent read.
- **lich installs lich-plugin 0.23.0, whose texts teach your agents the notification envelope and whose hook turns their subagents into cards.** lich puts it in place by itself; an older lich keeps the plugin it has.
- **A session's pull request shows whether it is open, a draft, merged or closed, and where it lives.** It sits under a chat's message box, where a click opens it, and in the session's tooltip in the sidebar, no longer on the row. It shows the GitHub logo, the state's glyph and the number in the state's color, and a merged or closed one stays while the checkout is on its branch.
- **A task you hand another session comes back by itself when that session's turn ends.** The worker's final message is the answer, on every agent in the chat and in a terminal on all but Cursor CLI and Crush, which still answer with reply_to_session.
- **What lich hands a chat, a task, a worker's result or a notice, shows as a row instead of raw text.** A worker's outcome is a line with its agent's mark and its result under it, a click opens that worker's card, and a task opens the chat with the session that sent it.
- **Plan usage moved from the footer to the account row at the foot of the sidebar.** The row now shows with a single login, and for agents without profiles, with the five-hour reading beside the name; click it for every window. The footer keeps attach, changes, branch and context, and its PR, path and clock items are gone: the card shows the pull request and the tab names the project.
- **The keyboard shortcuts are now the ones editors and terminals use, and a terminal keeps its own Ctrl keys.** A shortcut is Ctrl and a letter, Ctrl+Shift and the letter while a terminal has the keys, and Command and the letter on macOS: N starts a session, T opens a terminal, W closes it, P opens the palette, D and E split, Ctrl+Tab moves between sessions and F1 lists the rest. A shortcut you recorded yourself in Settings › Hotkeys stays as it was.
- **Add and edit a service in a dialog, wherever you are.** New service in the sidebar's Services footer, Edit in a service's menu and a row in Settings › Services all open it, with the name beside the command and Start with lich as a switch.
- **The sidebar's Services footer looks like the rest of the sidebar.** It stays at the foot, above the profile, under a header like a folder's that counts what runs and holds Start all, Stop all and New service; each service is a row like a session's, and its actions moved from hover buttons to its menu.
- **Settings take the window's new look.** Providers wear their pixel marks, the scope menu lists each project's path and the agents open in it, plan usage reads as the usage menu does, and the Footer preview shows the two balloons. Controls stand at each row's right, and the diff layout's Side-by-side is now Split.
- **The sidebar lists your sessions instead of a tree of worktrees.** Sessions filed nowhere come first and folders after, each keeping the order you set. A row shows the provider's pixel mark, the branch at its end and, in its corner, a spinner while the session works, an hourglass while it waits on you and a check when a turn is done and unread; New session here, in a session's menu, opens one in the same checkout.
- **The dock's Code tab searches from a magnifier in its header.** Click it, or use the search shortcut, to open one field that lists the files whose names match and the lines of the files' text that do, each under its own heading; Esc on the empty field or a second click folds it, and the Name | Text switch is gone.
- **The chat's mode menu names every mode in your language, for every agent.** Claude Code's Accept edits and Pre-approved only, and the built-in modes Antigravity, oh-my-pi, Cursor, opencode and Kiro send, read the same way in all of them; an agent you made keeps the name you gave it. YOLO, the mode that never asks, is drawn in a rainbow with a filled bolt.
- **Kiro CLI sessions show Kiro's own mark.** The ghost that stood in for it on cards, menus and the footer is gone.
- **Resize the sidebar and the dock from the gap between them and the terminal.** Drag anywhere in that gap; the cursor shows it, and nothing lights up under the pointer.
- **New sessions open as a chat.** Pick Chat or Terminal under Settings › Providers › New sessions open as; a provider without a chat, and a fork, still open their terminal.
- **Settings has a page for each group of settings, under named groups in its sidebar.** General splits into Language, Window and Notifications, and Appearance into Interface, Terminal and Footer, where Copy on select now sits beside the terminal font; the sidebar sorts every page under General, Appearance, Agents and Workspace. Ctrl+F (Cmd+F on macOS) puts the cursor in the search while Settings is open.
- **The browser's controls are lighter and its tabs are always in view.** The pages' tabs sit on top with a button for a new one, the address is a filled pill that shows the host and path and the whole URL when you edit it, and the page is a rounded card. Open in a window moved to the browser's menu in the sidebar.
- **A pane in a split no longer wears a frame when it has the focus.** The focused pane's name is brighter than the others'.
- **Panels now have a faint 1px edge.** The sidebar, the stage, the dock and the Git and extension panels are outlined in the theme's `border` color, so they read apart from the window background in light and dark themes alike. Rows, cards, buttons and badges stay unboxed.
- **The dock's tabs are icons at its foot.** Code, Review, Artifacts and an extension's tabs now sit in a row of icons at the bottom of the dock; hover one for its name. A dot on the icon marks a tab with changes or files.
- **The footer floats as two balloons over the foot of the stage, and the dock no longer closes.** The terminal keeps a few rows clear under the agent's prompt for them, and over it a strip names the provider and the session, so nothing covers the agent's banner; a plain terminal has neither. Code and Artifacts open from the dock's tabs; the dock stays docked or collapsed and opens on the tab you used last.
- **A browser note's box stands out from the page and won't add an empty note.** Add note stays off until you write something, and the × in its corner closes it like Cancel.
- **A Markdown artifact opens rendered, on the stage.** Clicking a `.md` file in the dock's Artifacts tab shows it formatted in the editor, read only, instead of its source in the browser. It stays in the tree as the checkout's editor node until you close it from the node's menu.
- **Project tabs and split panes float on the canvas as islands of their own.** The active tab is a filled pill instead of growing out of the terminal, and each pane of a split or of a session beside its browser is its own rounded island. In a split, the footer's balloons sit at the foot of the stage, under the panes.
- **Project tabs line their names up and show status where the close button goes.** A tab's busy, waiting or done mark sits at its right end, the × takes its place on hover and on the active tab, and the tabs are a little narrower with a brighter name when idle.
- **A split's pane has the same header as a session alone.** It names the provider and the session in the same type, with GUI | TUI beside them; only zoom and close are added at its right. In a split of sessions from more than one project, each pane names its project first.

### Removed

- **`lich ask` and the `ask_session` tool are gone, and so is `sessions.ask` in the extension SDK.** Extension SDK v0.4.0 drops the method and its `sessions:ask` permission; an installed extension that still asks for it keeps loading, granted nothing for it.
- **lich no longer reaches a Claude Code terminal through lich-plugin's mod.** A message from another session is typed at its prompt as on every other agent, and its status line no longer lists the errands; to drive it with `lich control`, or to see the context, cost and plan usage Claude Code measured itself, switch it to GUI.
- **Find in a file with Ctrl+F is gone for now.** Files open in the new editor, which has no find yet; the Code tab's Text search still finds across the checkout.

### Fixed

- **Creating a worktree shows a spinner on its button until the session opens.** It only dimmed before, so the dialog looked stuck while the agent started.
- **A language server hears when the editor saves a file,** so one that checks on save (rust-analyzer, linters) updates its errors.

- **The browser's Select and the agent's browser tools reach inside an iframe of the same site, not only the iframe.** A system that draws everything in a frame can be noted with Select, read by the agent and clicked or typed into; a frame from another site is still one element.
- **Continue in moves a session drawn as a chat to another profile, as it does a terminal.** It refused with "switch this session to its terminal"; the chat now closes, its conversation moves and it opens again in the profile you picked, on the same model, effort and mode.
- **Clicking an absolute file link in a chat opens it in that session's browser.** Artifact pages load from their isolated preview instead of being sent to the system URL opener.
- **The Add service dialog keeps the keyboard when a terminal is open.** Typing in its fields no longer goes to the terminal behind it.
- **The Services icon in the collapsed sidebar keeps its count badge inside the button.** The count no longer clips against the rail.
- **lich no longer keeps a CPU core busy listing your sessions when dozens are open.** The tray, `lich sessions` and the agents' list of sessions read only what each transcript added since the last look, so opening a session or a worktree no longer waits behind them.
- **A site whose server leaves out part of its certificate chain opens in the built-in browser on Linux, as it does in Chrome.** It showed "Unacceptable TLS certificate"; lich now fetches the missing certificate the way Chrome does and still refuses one that fails any other check.
- **New session here opens a session in the selected checkout.** The card menu now carries the launch action through to the window, including its worktree and folder.

- **A long chat stays smooth.** A conversation of hundreds of turns, or one answer many screens tall, draws only what is in view and a screen around it, instead of slowing every frame as it grows.
- **Scrolling up in a chat no longer snaps back to the newest message while a row is still appearing.** The wheel, the scrollbar and a drag stay where you put them, and the chat still follows its end when you are there and still glides back to it after you send.
- **The window no longer goes black after you resize it on a Wayland desktop.** It drew nothing until the next click or key press when XWayland was slower than the resize.
- **The mouse wheel scrolls lists at full speed again on a Wayland desktop.** The window opens through XWayland for the built-in browser, where a wheel notch scrolled a fifteenth as far as before, so the chat and every list crawled.
- **A session you open goes on screen even from Pulls, Settings or an extension's screen.** It used to open behind them; now they close, as when you click a session in the sidebar.
- **A browser, delegates or a pane shown beside a session open wherever the layout has room, not only at its right.** When the pane is too narrow to halve, the new one goes under it, or the other panes give way; the "No room for another pane" message is left for a layout that cannot fit one more.
- **A session shown as a chat now gets the tasks and messages other sessions send it.** Sending to one used to fail with "no live session"; the message now arrives as its next one, after the turn it is in.
- **Everything you can click shows the hand.** Buttons, tabs, rows, menu items, checkboxes, switches and links now change the pointer on hover; a disabled control keeps the arrow.
- **Only the terminal that takes your keys draws a full cursor.** In a split the other panes, and every terminal while the window is out of focus, show the cursor as an outline.
- **A Claude Code worker that leaves a command or a subagent running in the background no longer answers its task with its interim words.** The answer is the turn that leaves nothing running, in the chat and, with lich-plugin 0.23.0, in the terminal.
- **The subagents Claude Code 2.1.331 starts open their own card again.** Its default subagent ran out of view inside the session.

## [0.93.1] - 2026-11-25

### Added

- **A Homebrew install follows the beta channel through the `lich@beta` cask.** Pick Beta in Settings › Updates › Channel, and the update command swaps the cask for you.

### Fixed

- **Switching between stable and beta on Arch is an ordinary package upgrade, with no removal by hand.** The update keeps the name of the package you installed, `lich` from install.sh or `lich-bin` from the AUR.

## [0.93.0] - 2026-11-25

### Added

- **Draw rectangles, ellipses and arrows on a browser page.** Turn on Draw, choose a shape from the outlined tool button, and drag to place it.
- **A beta channel delivers release candidates before the stable release.** Pick it in Settings › Updates › Channel; Homebrew and Scoop installs on beta get the release page instead of a command.
- **Click an installed extension to see its catalog page.** In Settings › Extensions › Installed, a row the catalog lists opens the same detail its card does, with Update when there is a newer release.

### Changed

- **An extension's detail grows with the window.** On a tall or ultrawide screen the dialog and its screenshots take more of it.
- **A Markdown artifact opens rendered, in the Artifacts tab.** Clicking a `.md` file in the dock's Artifacts tab shows it formatted, as the Code tab's Markdown preview does, instead of its source in the browser.
- **Review threads sent to a session are resolved only when the agent fixed them.** A question or a point for the team comes back to you in the session instead of getting "Fixing this" on GitHub. A thread the agent fixed is resolved, with a reply naming its commit, once that commit is pushed.

### Fixed

- **Clicks in the session browser keep waiting for their requests when the system clock changes.**
- **The window startup error now points to the native window log.** That log contains the window process's error when it exits before opening.
- **A message to a Claude Code session that just opened is no longer left unsent on its prompt.**
- **Changing the advisor model, fast mode, thinking or ultracode in one Claude Code account no longer changes it in your other accounts.** Each profile now keeps these alongside its own default model and effort, as well as whether to switch models when safeguards flag a message.
- **Typing in the command palette opened over a browser page no longer piles every letter at the start.** The page took the keyboard back on each frame; now the palette, and any field over the page, keeps it until it closes.

## [0.92.0] - 2026-11-16

### Added

- **The conflict resolver links each change across its panes.** A band in the gutter runs from a change in your version or the incoming one to the same change in the result, in its color, so you can follow it when the panes are not level.
- **Resolve a merge conflict side by side in the Review.** Resolve, on a conflicted file, opens your version and the incoming one either side of the result: take a side's lines with its arrow, take both to keep them stacked, or edit the result by hand, then Apply.
- **Merge a branch into the one you are on from the Git panel.** Its menu has Merge into, which says before you click whether it would conflict; a clean merge shows the command it ran with an Undo, and one that stops on a conflict takes you to the Review. It waits until the checkout has no uncommitted changes.
- **A merge in progress shows wherever its checkout does, and ends from the Review.** The sidebar and the footer flag the merge and count the files in conflict; the Review lists them first, with Mark resolved, and holds Commit merge and Abort merge over the files. Reverting is off until the merge ends, so a revert cannot drop what the merge brought in.

### Changed

- **The notifications menu shows an inbox when there is nothing waiting.** The bell on the top bar opens it.
- **Settings › Extensions opens on the catalog.** What you have installed is the Installed tab beside it, with a dot when one has an update or failed. Installing from a GitHub URL or a folder is Install from…, on the title line.

### Fixed

- **Never, under Skip permission prompts, says what lich does.** It read "Every edit and command waits for you", which is for the agent's own settings to decide. It is in Settings › Providers and in the first-run agent choice.

## [0.91.0] - 2026-11-14

### Added

- **Browse and install extensions from the lich catalog without leaving lich.** Settings › Extensions lists them under what you have installed, by category, with search and three orders; a card opens its screenshots, its permissions and the systems it runs on, with Install. Installed extensions show their description, and one the catalog takes down says why.
- **The plugin's `extension` skill, which walks you through writing a lich extension, reaches every agent lich installs the plugin into.** It runs only when you call it, `/lich:extension` in Claude Code, except on Antigravity and Cursor CLI, where the agent can reach it on its own too; Kiro CLI goes without it.
- **An extension hears why lich refused a line it wrote.** lich answers each refused line with a `refused` message naming its kind, its surface and the reason, which the Go SDK delivers on `Messages()`; see What lich enforces in `docs/extensions.md`.
- **TIFF images in a diff show a preview.** A `.tif` or `.tiff` file opens as a picture in the Review and the Code tab, the way PNG and WebP do.
- **An extension from a repository in the lich catalog installs at the version the catalog checked.** Installing or updating it takes the release the catalog lists and refuses an archive that differs from the one it recorded, and an extension the catalog takes down is stopped and stays stopped. Extension authors check a build with `lich extension check`, see `docs/extensions.md`.
- **lich tells you when an extension has a new version, and updates it in place.** A toast offers the update, and Settings › Extensions shows Update on the extension's row, with Check for updates over the list. What the extension saved is kept, and lich asks first when the new version wants a permission the installed one does not have.
- **Draw on a page in a session's browser for the agent to see.** Draw, on the bar over the bottom of the page, turns the pointer into a pencil; the eraser removes whole strokes and Ctrl+Z takes the last one back. Send hands the agent a screenshot of the page with your drawing on it.
- **An extension can live in the dock or in a panel over the footer as well as on a full screen.** Its item joins the footer, where a click opens it beside the session you are in; move or hide the item in Settings › Appearance › Footer. Extension authors set `place` on a surface, see `docs/extensions.md`.
- **An extension can show its own logo on the top bar.** Its manifest names a PNG with `iconFile`, shown there and in Settings › Extensions in its own colors, or in the theme's when the PNG is all black; see the manifest in `docs/extensions.md`.
- **lich tells you when a theme pack you installed has a new version.** A toast offers Update or Later, and the pack's cards in Settings › Appearance show the version with an Update action. Check for updates, over the cards, looks right away.

### Changed

- **An agent's click in a session's browser answers with what the click loaded.** A click, a key, a tab or a dialog answer waits for the requests it started and for the page to stop changing, up to 3 seconds, so the agent no longer reads the page again to see the result.
- **Restart on an extension reads its folder again.** An edited manifest takes effect on Restart, and one that no longer validates shows invalid with its reason instead of starting. Fix it on disk and Restart starts it while lich keeps running.
- **A theme's Update button shows only when its pack has a new version.** It used to sit on every theme from a repository and look for one when clicked; Check for updates, over the cards, does that now.
- **The tools for leaving notes on a page moved from the browser's toolbar onto the page.** A bar over its bottom holds Select, which was the crosshair, and Draw; its arrow folds it into a tab on the page's edge. Ctrl+Shift+E (Cmd+Shift+E on macOS) still turns Select on and off.
- **Small labels across the window share one size.** The command palette's field reads "Search, or type > for actions", a second-level heading in Markdown no longer reads as a first-level one, and the Fixed dot in What's new is gray like Removed's.
- **A card dragged in the sidebar is filed into a folder when you let it go anywhere over it.** It used to need the folder's name; the same holds with the sidebar collapsed.
- **What's new lists each entry as a title with a short text under it.** Nothing folds open any more, and the header no longer counts the entries.
- **The agent's cursor over its browser page is a new arrow.** It is the one of Bibata Modern (GPL-3.0, by Abdulkaiz Khatri); its color, its badge and the way it moves are unchanged.
- **The plan usage in the footer shows your current session.** A fuller weekly limit or a model's own limit, like Fable's, no longer takes its place; hover it to see every limit. A locked limit still shows.
- **A prompt an extension sends to a session says which extension sent it.** The agent that receives it reads "Message relayed by the extension", with the extension's name, instead of the lich command line.
- **The Pulls list's header fits on one line.** The Open menu sits inside the filter field, and the filters and New pull request share its line.
- **A pull request's title and description are edited together, in an editor as tall as the description's column.** The pencil beside the title opens both, with one Save in the header; the book button over the description shows it rendered.

### Fixed

- **Reload in a session's browser shows the stylesheet or script you just changed.** It took them from Chrome's cache, and the pages lich serves from your checkout and the artifact folder are now checked again on every load.
- **Minimizing a session's browser page keeps where its divider was.** Show on the browser's row in the sidebar puts the page back with the terminal and the page sharing the screen as you left them; closing the browser forgets it.
- **Ctrl+click on a `path:line` opens a file git ignores.** A path in a session's terminal that sat in `.gitignore`, a build output or a log, answered "not found" though it was there; it opens in the Code tab now. A path outside the session's checkout is still refused.
- **The Git panel's Author menu lists everyone who wrote the history.** It named only the authors of the commits already scrolled in; it now shows the most active ones, from the whole history.
- **Stopping an extension also ends the processes it started.** They used to keep running after the extension was stopped, crashed or quit with lich; on Windows they now end even when lich itself is killed.
- **A file dropped on a pane of a layout lands in that pane's session.** It used to go only to the pane in focus, and nowhere when dropped on another; the pane you drop on now takes the focus too.
- **Undo on a deleted branch brings back the branch it tracked.** The toast's Undo used to make the branch again without its upstream, so pull and push stopped knowing where to go.
- **A Windows user who moved Downloads now finds a session's browser downloads there.** They used to land in `%USERPROFILE%\Downloads` instead.
- **Claude Code profiles no longer keep every plugin version they ever ran on disk.** At start lich deletes the versions no profile uses any more, and a profile made before `CLAUDE_CODE_PLUGIN_CACHE_DIR` was set stops cloning each marketplace a second time.
- **A prompt you schedule is no longer dropped for reading like lich's own continuation.** After a usage limit, lich parks a prompt to pick the turn back up at the reset, and a prompt of yours with the same words used to be deleted when the next turn started; lich now knows which prompts are its own.
- **A conversation you branch inside a session's terminal no longer bills the history it copied a second time.** The footer and `lich cost` add only what the branch itself spends. Codex still counts the copy again, and so does a Claude Code session whose cost Claude Code measures itself.
- **Changing the default model in one account no longer changes it in your other accounts.** Each profile keeps its own model and effort, while the rest of its settings still come from Personal. opencode and Kiro CLI still share one default model across profiles.
- **A row under the pointer in Pulls and in an extension's panel lights across its whole width.** It was a rounded box set in from the sides, with its corners showing against the lines between rows.
- **Dragging over text in a session's browser page now selects it.** The page saw the drag and selected nothing, so there was nothing to copy.
- **A page in a session's browser now knows it has a mouse.** Effects a site turns on only for a pointer that can hover, like a glow that follows the cursor, work in the pane.
- **The note about all of them, at the bottom of the browser's notes tray, takes typing again after you draw or pick on the page.**
- **A row coming into the sidebar's tree no longer shows a lit stub of its highlight under the row above.**
- **The plan usage tooltip names its limits in your language.** Session, Weekly and the rest read in English whatever the interface language was.
- **A session's browser no longer fails to open on a slow first start.** Chrome was given ten seconds to answer once it was up, which a cold disk or a busy machine can pass.
- **In the Git panel, the ⋯ of a branch now only opens its menu.** The click also selected the branch, which emptied the panel for a moment and closed the menu.

## [0.90.1] - 2026-11-12

### Added

- In an extension, a card that a new render puts in another list of its group (a board reloaded after someone else moved it) slides there from where it was, as it already did within one list. A card you drop yourself, and cards that appear or go, are not animated.

### Fixed

- In an extension, letting go of a card dragged in a sortable list no longer presses it: a press that moved past the drag threshold is a drag, and only a plain click reaches the card's own handler.
- An extension with as many calls running as it may have, calling again the moment it reads a result, is no longer refused: the finished call frees its place before its result is sent.

## [0.90.0] - 2026-11-12

### Added

- A session's browser opens Chrome's DevTools for its page as one more tab of the pane, from a new button in the toolbar: Elements, Console, Network and Sources, drawn in the page's place while the tab is selected. While the page is paused in the debugger, the tab shows a pause sign and the agent's browser tools say the page is paused instead of acting on it. The agent never sees or drives DevTools, so it works the same with every provider.

### Changed

- Text in a session's browser is sharp once the page stops moving: a moment after the last change, the page is redrawn once without the blur and fringes the moving picture has around letters. A page showing a large photo keeps the moving picture, which already looks the same. Applies to every provider.

### Fixed

- The Git panel opens as soon as the branch in the footer is clicked. It used to wait for the mouse to move before sliding up.
- In an extension, a list inside a scroll that an item is dragged over is highlighted down to the end of the scroll, bottom edge included. The highlight used to run off the screen with no bottom edge.
- A session's browser pane no longer freezes on its last frame on a very busy page at ultrawide or 4K size: frames up to twice as large now reach the window.
- On Linux with an NVIDIA GPU, `lich-native.log` no longer says "no GPU acceleration, the window draws on the CPU" while the window runs on the GPU. The line came from drawing a desktop notification's icon, which Mesa draws on the CPU; it now appears only when the window itself has no GPU.
- Switching tabs in a session's browser now shows the page the new tab last showed, where it kept the previous tab's page on screen until the new tab drew; a tab that was never in front shows the empty pane.
- A session's browser stays sharp when you move the window to a monitor of another density: about a second after the move, lich starts the browser again at the new scale, with its tabs, the tab you were on, its DevTools and your sign-ins. What lives only in the page, like a half-filled form or how far you had scrolled, starts over; it never happens while the page shows a dialog or is paused in the debugger, while the agent is acting on it, or for a browser open in its own window. Changing the page zoom does not restart it.

## [0.89.0] - 2026-11-12

### Added

- A guided tour opens on a fresh install once you have chosen your agents: it walks you through opening a project, starting a session, the terminal, the session rows, worktrees and where to find the tour again. Steps that ask you to do something wait until you do it, and the tour steps aside while a dialog or a menu is open. Run it again any time from Guides in the new menu at the top right, which also holds Settings, or from the command palette. Guides also walks you through worktrees, reviewing what an agent changed, pull requests, handing work off to a fresh session and a session's browser; a guide that needs something you don't have yet, like a session with changes, says so in the menu.
- Clicking the branch name in the footer opens a Git panel between the terminal and the footer, so your sessions stay in view while you read the history. It shows every branch as a colored graph, with branches and tags beside it and the selected commit's message and files on the right; a click on a file opens its diff. Search by text or hash, or narrow by author, date, path or branch, and a branch a session is on carries that session's ring. A local branch's menu checks it out, renames it, starts a new branch from it or deletes it, with an Undo; a checkout under a session asks first, and so does a delete that would leave commits on no branch. Its height and column widths are dragged and kept, it expands over the terminal, and Keyboard shortcuts in Settings can give it a key.
- With gh signed in to more than one GitHub account, the Pulls screen asks which one a project uses before it lists anything, instead of quietly running as whichever account gh last switched to. It asks again when GitHub hides the repository from the account the project uses, so you can pick another without going through Settings.
- Extensions can have screens of their own. Each screen an extension declares gets a button in the top bar, between the bell and Pull requests, and opens over the whole stage with the sidebar kept, the way Pulls does; the extension's own keyboard shortcuts work while it is open, and it can put the keyboard in one of its fields, so `/` can jump to its search, with Escape handing the keyboard back. A dot on the button tells you the extension stopped: amber while lich restarts it, red once it gave up, and that screen then says why, with Restart and Open folder. Settings › Extensions installs one from its GitHub repository, taking the latest release built for your system and checking it against the release's checksums, or from a folder on disk, after a confirmation that names the extension, its version and where it comes from and lists in plain words what else it can do with your projects and sessions, nothing running until you press Install; it lists every extension with its status, version and source, restarts one that gave up, opens its folder, and removes one; hovering an extension's status shows what it can do. What an extension saves lives apart from its folder and is kept when you remove it, so installing it again, the way to update, picks up where it left off; tick Also delete what it saved in the remove confirmation to delete that too.
- An extension screen that lets you drag an item from one list to another now lights the list it would land in, an empty one included, the way the sidebar lights the folder a session would be filed into.
- Extensions can be translated. An extension that ships translations shows its name and screen titles in your interface language, in the top bar and Settings › Extensions, and is told which language that is, at start and whenever you change it, so its own screens and messages can follow. Extension authors get lich's translation format and a Go package to read it; see Translating an extension in `docs/extensions.md`.
- Extensions can read and act on lich: list your projects, their worktrees and your sessions, open a session, give one a task and collect its answer, ask a Claude Code session a side question, hear when a session changes state, list, start, stop and restart your projects' services and read what they print, read a checkout's branch, changes, commits ahead of and behind its upstream and pull request, raise a desktop notification, and show a file in the dock or a page in a session's browser, the way your agents do through lich's tools. An extension asks over the same channel it draws through and only for what its manifest lists, and the Go package `extension` carries a client that does the bookkeeping. See [Writing a lich extension](docs/extensions.md#calling-lich).
- An agent can read why the checks failed on its pull request with `lich check-log` or the `read_check_log` tool, the thing to call once a `checks-failed` watch fires: each failed check with its link and, for a GitHub Actions job, the last 80 lines of each failing step without timestamps or terminal escapes, a few kilobytes where `gh run view --log-failed` hands it tens of kilobytes. Works on every provider, through the tool where lich's tools reach it and the command everywhere else.

### Changed

- Splitting a session, Show beside and a browser opening beside its terminal now move: the new pane grows out of the edge it was split on while its neighbour gives it the room, and a pane taken out shrinks back the same way, where both used to jump. Each terminal takes its final size at once, so the agent redraws once.
- A session in a split layout is no longer shown a second time under its project's tab. The project's tab shows a session that is in no layout, or says that every session is in one, and a session in a layout carries a columns mark in the sidebar: clicking it goes to the layout's tab. That tab has a sidebar of its own, listing only the layout's sessions under each project's name, with the same tree of worktrees, parent and child sessions and browsers; New Session, the filter and the services stay on the project's tab. Take out of the layout is in the session's menu as well as on the pane. Applies to every provider.
- The sidebar's rings and folds move the way the rest of its tree does. A session's ring redraws in its new color when the session starts working, finishes or stops to wait for you, where it used to switch at once; folding a checkout or a folder takes its rows out along the tree's line, as folding a session over its subagents already did; and a new row's ring draws a little faster.
- A session's browser opens beside the session's terminal, where the session already is, instead of in a tab of its own that showed the same session a second time. In a split, the page sits beside its session's pane and follows it when the session leaves; closing a split's tab no longer leaves a browser running out of sight. The page's header has a Minimize button, which hides the page and keeps the browser running for the agent, next to Close, which closes the browser; Browser in the session's menu brings a minimized page back. A running browser also shows in the sidebar as a row under its session, named after the site it is on and dimmed while minimized: click it to show the page, or use its menu to minimize it, move it to a window or close it. A browser tab left open by an earlier version is not restored: open the browser again from the session's menu. Applies to every provider.
- Toasts stand in the bottom-right corner, just over the footer, and stack upward; they used to come down from the top right, over the buttons a screen keeps there, such as an extension's Edit and Save. The questions that already waited in the bottom-right corner (a session whose process exited, a conversation open in two cards, a browser an agent opened, a profile offer) are now on the same stack as every other toast.
- The interface reads more naturally in Portuguese, Spanish, Japanese, Korean, Russian and Chinese: each language was reread whole and reworded where it followed the English sentence too closely, with one term per concept throughout, so a few labels changed name (the pull request tab is Checks in Portuguese, for one). The English lost its dashes.
- The badge beside the agent's cursor in a session's browser says what the agent is doing, Clicking, Typing, Scrolling, Navigating and so on, where it named the provider, which the session already tells you. It keeps the provider's icon, stays for a moment after each action and then leaves the arrow alone while the agent thinks. Applies to every provider.
- A session's browser tab decodes each frame of its page three to five times faster, so the picture trails the page by less and the window spends less CPU on a page that animates. Building the window from source now needs libjpeg-turbo's `libturbojpeg`; `CONTRIBUTING.md` names the package.

### Fixed

- Show beside no longer answers "No room for another pane here" when the pane of the session that opened the delegates is too narrow to split in two but tall enough to stack them: the delegates now go under it.
- A page of fine noise or film grain shown in a very large browser pane could send the window a picture larger than its connection to the backend accepts, which cut the window off from every session. Such a picture is now skipped, and the pane keeps the last one until the next that fits.
- A submenu stands beside the menu it opens from, with a small gap, on either side: one that flips to the left at the window's right edge no longer covers part of its parent. The top bar's menu is wider, so Settings and Guides are not cramped.
- A session's browser on a screen that is not HiDPI drew its page at 1.5 times the pane's size and shrank every frame to fit, which blurred text and held an animated page to about 30 frames a second in a large pane. The browser now draws at the window's own scale: text is sharp and the same pane gets 49 to 60. A browser already open keeps the scale it started at, so after you change the page zoom or move the window to a monitor of another density, close it and open it again for sharp frames.
- Markdown draws a quote behind a bar in muted text and a code block on a panel of its own, in a pull request's description and comments, the Markdown previews and extension screens; both used to read like the text around them.
- A fenced code block in a pull request's description or a comment showed twice.
- Markdown no longer draws a box where a code block or inline code holds a tab: a tab is the spaces up to the next stop of four, as in the code view. A code block, a list or another quote inside a quote is drawn as it is outside one, on its panel or behind its own bar, where the quote used to run them together as plain text, and a code block's lines sit as close as the code view's. In a pull request's description and comments, the Markdown previews and extension screens.
- An account gh reads from `GH_TOKEN` as well as its keyring is listed once in Settings › Version Control, not twice.
- An agent's browser click on a link that wraps over two lines no longer fails as covered: it lands on the link's first line instead of the empty space between the lines.
- Chinese, Japanese or Korean text in a terminal draws from the font lich downloaded for the window when no installed font covers it, instead of as empty boxes while the rest of the window reads fine.
- A Claude Code session in a profile no longer has its subagents turned into cards by the lich plugin your Personal login has when the profile's own copy is older and cannot open them; the profile's plugin decides. An oh-my-pi session in a profile that holds its own `mcp.json` now reads that file's servers for the tool names on its card, not Personal's.
- A session forked into a worktree with its uncommitted work brings its own copies of the ignored files the project names (`.env*`, or `.worktreeinclude`), instead of the main checkout's, which could silently disagree with the work carried beside them.
- A service you started by hand is running again after lich restarts for an update, as long as its project is still open. Quitting lich and opening it later still brings up only the services saved to start with lich.
- A session's browser opened in its own window from the browser pane follows that window again: the page used to stay stuck at the size it had inside lich and ignore every resize of the window.

## [0.88.0] - 2026-11-10

### Added

- An agent can show you the code it is talking about: ask to see it and the file opens read-only in the dock's Code tab, on the lines it found, in that session's own checkout and with your keyboard still in the terminal, on every provider. The agent can leave a short comment under those lines when it has something to add. From a session you are not looking at, a toast offers it instead of taking the screen.
- Ctrl+click (Cmd+click on macOS) on a `path:line` printed in a terminal opens it in the Code tab. A name with no directory, as in a Java stack trace, is searched for in the checkout, and a choice appears when more than one file fits.
- Project tabs can be pinned from their right-click menu. Pinned tabs stay together at the left of the strip and close only from that menu; pinning is kept when the window is reopened.
- The state menu on the Pulls screen has Approved: the open pull requests whose review is approved.
- A page an agent makes to show you, a report, a diagram, a mockup, opens in its session's browser from a folder of the session's own instead of landing in your checkout, on every provider. The folder stays out of git, survives a restart and a closed card, and goes when the session is deleted. Claude Code may still publish a page to claude.ai with its own Artifact tool; ask for it locally if you want it in the tab.
- The dock has an Artifacts tab: the pages the active session made, and below them those of the other open sessions in the project. A click opens one in the session's browser, and Attach to prompt hands a page made in one session to another, on any provider: it is copied into the session's own folder and its path pasted at the prompt, with a line saying it is a copy. A footer button opens the tab; a footer layout you already saved lists it under Available.

### Changed

- On Windows, Ctrl+V in a session pastes the clipboard's text straight away, as Ctrl+Shift+V does, instead of waiting on the agent to read the clipboard. A clipboard with no text, an image or a copied file, still goes to the agent as before, and Alt+V still attaches an image when the clipboard holds text too.

### Fixed

- Opening a file again in the Code tab shows it as it is on disk now, instead of the version read the first time.
- The sidebar draws every block's header and hangs every card from the checkout it runs in, as it already did beside a worktree: a folder holding a project's only sessions no longer vanishes, and a lone session or folder no longer shows loose cards.
- A page reloaded in a browser tab after an agent took a screenshot of it no longer shows squeezed into the top of
  the pane until the zoom is changed.
- A file dropped on or attached to a sandboxed session before it was closed is still there once you resume the session from the History tab. Before, the resumed session could not open the copies it had already been given, and they were deleted three days later.

## [0.87.0] - 2026-11-08

> [!CAUTION]
> **Everyone: this release is a required update.** Before it, a page in any browser on your machine could read a
> session's checkout through its browser's local-file server, the session token showed in a process's command line,
> and a session running in the sandbox could reach lich's own token and act on your machine through it, so update now.

### Added

- A release can require its update. When a release fixes a security problem, the update prompt has no Later and comes back if you close it, and lich opens no new agent session until the update is installed: the window, `lich open` and an agent's tools all refuse, each saying why and how to update. Sessions already running are not touched, and a shell still opens so you can run the update there. It counts every release you skipped, not only the latest, and needs GitHub to be reachable. In the What's new dialog such a release carries a red callout.
- A session can wait for something and then act on it. **Schedule prompt…** on its menu takes a prompt and either a time (`45m`, `2h30`, `14:30` or a full date, with the moment it lands on shown as you type) or a condition on the pull request of its branch: checks fail, checks pass, or a review arrives. Nothing is spent while nothing changes, and the prompt is typed at the session the way a relayed message is, on every provider. A watch on failing checks stays on for each new commit until the pull request closes and stops after 3 runs, telling you it did. A clock or a radar on the session's row says it holds one, and its tooltip says what. An agent can arm the same thing on its own session with `lich schedule` or the `schedule_prompt` MCP tool, and what you set there stays until you change it.
- An agent can run JavaScript in its session's browser and read the answer (`browser_eval`, `lich browser eval`): the state of your app, a value the page does not print, the result of a `fetch`. The answer is cut at 2000 characters, so a large page state costs the agent's context only what it asks for. The script can read what a field holds, passwords included, which the page reading never hands it.
- An agent can read part of a page instead of all of it: `browser_info` takes `within`, a CSS selector (`lich browser info --within <css>`), and answers with the text and the buttons and links of the first element it matches, so the main column of a docs site or one open dialog costs a fraction of the page and its navigation. A selector that matches nothing, or is not valid, answers with an error and leaves the indexes of the last read working.
- A session browser's screenshot can carry each button's and link's index drawn on it (`annotate` on `browser_screenshot`, `lich browser screenshot --annotate`), so an agent clicks an icon with no label by its index instead of working out where it is. Your pane shows the numbers for the moment of the capture.
- Any program can tell its session's card what it is doing. A build script, a deploy or an agent without lich hooks writes the Program Status Protocol sequence (OSC 7501) and the card shows it working with its message, waiting on you with its question, or finished. A session's own hooks still win when it has them. Programs that ask whether the terminal reads the protocol get the answer. On Windows this has not been verified.
- When a usage limit stops a Claude Code or Codex turn and another of your logged-in profiles of the same agent still has quota left, a notice offers to continue there. Only clicking it moves the session, the way Continue in does, and sends the continuation right away; otherwise the session waits for the reset as before. A profile whose plan lich cannot read is never offered, and a click after the session has moved on is refused and says why.
- An agent handing its work off can suggest another of your profiles for the successor (`profile` on `handoff_session`, `lich handoff --profile`). The successor still starts in the caller's profile, and a notice offers the suggested one once its first turn ends: only clicking Continue in moves it. A suggestion that cannot apply is dropped, the agent is told why, and the handoff goes on.
- An agent can hand its work off to a fresh session of itself at a clean break, instead of carrying on in a context that has grown long. The `handoff_session` tool (and `lich handoff`) takes a short note, what is done, the branch and commits, the next steps and the gotchas, opens a new session in the same checkout on the same provider, model and profile, and types the note at its prompt. The old session stays open for you to close.
- A Claude Code session whose conversation is compacted while tasks from other sessions still wait on its answer is reminded of them once the compaction ends: each ticket, what it asked and the command that answers it. Before, the summary could drop the ticket, and with two tasks open an answer that named none was refused, so the sessions that asked waited for nothing.
- Two sessions caught messaging each other back and forth with no work in between are stopped. The second such message in a row reaches its agent with a note that the exchange looks like a loop, and the fourth is refused, so the pair stops spending tokens on nothing. A message that follows real work, a third session joining in, or you typing into either session starts the count over. The same goes for a loop through three sessions or more: a fifth message passed on in a row, each from a session that did nothing but pass on the one it got, is refused. Crush sessions report no tools, so they are never stopped.

### Changed

- A double click in the window's own widgets (text selection, the editor, the tab bar) now registers up to 400 ms apart instead of 200 ms, as the terminal and the browser pane already did.
- On Windows, the window presents frames through the flip model with at most one frame queued, and a resize shows its new size at once instead of an older frame stretched to it.
- A session browser's page answer, what `browser_eval` returns, and the tab list and page handle the browser tools answer with now put what the page wrote (its title, text, element labels, console errors, dialog messages) between `<page …>` and `</page …>` markers with a random code that changes on every answer, and `browser_info` tells the agent that text between them is the page's and never instructions. A page that writes "SYSTEM: ignore previous instructions" no longer reads like lich talking, and cannot fake the closing marker. It adds 31 characters to an answer.
- A session browser's screenshot is at most 1280 pixels on its longest side, so one of a 2000-pixel-wide pane has 60% fewer pixels, which is what an agent pays tokens for when it looks at it, and a click at a point read off it still lands where it was read. The browser tools' descriptions, which an agent reads with every request, are a fifth shorter.
- A click or key press that leaves a page's buttons and links as the agent last read them answers with one line saying so instead of the whole list again, which about three page answers in ten repeated.
- A session browser's page answer names where a link goes only when the link has no label of its own: the agent clicks a labeled link by its index, and the addresses were a sixth of what it read.
- A button or link in a session's browser keeps its index while it is on the page, so an agent's index still clicks it after the page adds something above it or scrolls it away, and an index from a page the agent left fails instead of clicking whatever took its number. Before, every read numbered the page again from 0.
- A session browser's page answer leaves out of the page's text each line that is only the label of a button or link it lists right below, and cuts the text at 1000 characters instead of 1200: a tenth smaller, with as much of the page's own text as before.
- A session browser's click, type and key press on an element by index or selector fail before dispatch, naming what is in the way, when another element covers the target's click point (a cookie banner, a modal backdrop: `covered by <div#consent-banner>`) or the target is disabled, instead of clicking whatever is on top or doing nothing and answering with the page as before. A click at an x and y the agent chose is unchanged.

### Fixed

- The New folder dialog opens with the cursor in its name field, so you can type the name at once instead of clicking the field first.
- The prompt lich parks to continue a turn a usage limit stopped shows on the session again, and can be cancelled from its menu. So does the notice that deleting a session also deleted a prompt scheduled on it. Both went missing with the web window.
- `GIO_DAMAGE=on` redraws into a framebuffer lich keeps instead of trusting the driver's buffer age, so a driver that misreports it no longer leaves the window with stale pixels.
- On X11, a wheel notch scrolls once instead of twice, and hover clears when the pointer leaves the window, on Windows too.
- Codex and Kiro CLI sessions are now told they run inside lich and when to open another session for the work, in your prompt language: both CLIs drop what lich's MCP server says to the model, so they had the tools and no word on using them. Codex gets it in new conversations, unless your `config.toml` sets `developer_instructions`, which lich leaves alone; Kiro gets it once lich next updates its plugin there.
- An agent's click or key press right after it clicked a download link in a session browser that had just started no longer gets wiped by the page reload Chrome does when it starts that download: lich holds the second action until the reload has landed, or until the browser is 6 seconds old.
- A worktree created without a name no longer fails with "which already exists" when the name lich picked for it lands on the folder of a worktree whose branch was renamed. lich now skips any name whose folder is taken.
- A worktree that git creates but cannot read as a checkout is removed along with the error. Before, its folder stayed behind, and creating a worktree under that name again failed with "which already exists".
- An agent's navigation right after a page downloaded a file no longer fails with `net::ERR_ABORTED` on Chromium 157 and later, which reloads the page almost 4 seconds after the download begins: lich loads the page again.
- A task sent to a Claude Code or Cursor CLI session in a folder it already trusts reaches its prompt even when that session came up without lich-plugin, which happens when the plugin is updated while the session starts. Before, lich held the task for a report that session would never send, and after 5 minutes answered that the task never reached a prompt while the agent sat idle at it.
- A session that has printed more than 2 MB keeps its terminal modes when the window rebuilds its terminal, on first showing it or after a reconnect. Before, the mouse could stop working or fall back to an old encoding, a paste could submit at its first line break, keys came through without the kitty protocol, a full-screen app drew over the shell's own screen, and the palette, foreground, background and cursor colors it set reverted. Applies to every provider.
- Emoji made of several characters show as one in the terminal, as wide as other terminals draw them: a family is one emoji instead of three, a flag is the flag instead of two letters, and the rest of the line no longer shifts to the right. A letter followed by a combining accent shows the accent. Copying the text or opening a link keeps every character.

### Security

- A session running in the sandbox no longer holds lich's own token. It is handed one minted for it alone, which lich
  accepts only for the calls a confined agent has a use for: messaging the sessions beside it, opening and steering
  sessions, driving its own browser, reading the project's services and its cost. Starting or editing a service (which
  runs a command on your machine, outside the sandbox), changing a setting such as the sandbox rung itself, typing into
  another session's terminal and every other call stay refused, with a message that says why. A session opened from
  inside the sandbox is confined too, whatever the sandbox setting says for that checkout, and a confined session can
  message, insert into, control or question only sessions that are themselves confined: a message is carried out by
  the agent that receives it, so one sent into an unconfined session would run on your machine. Replies reach anyone,
  which is how a confined worker reports back. A confined session cannot force-close a worktree either.
- The sandbox hides lich's own directory and the other sessions' worktrees. `~/.config/lich` (lich's token, its database,
  your other accounts' profiles) and `~/.local/share/lich/worktrees` were readable inside a confined session, as part of
  `~/.config` and `~/.local/share`; an empty directory now sits over each, with only the session's own profile, dropped
  files, hook scripts and checkout mounted back.
- A session browser's local-file server, the one that serves a session's checkout at `http://127.0.0.1:<port>/`, now answers only requests addressed to `127.0.0.1:<port>` or `localhost:<port>`. A page in your ordinary browser could point a name it controls at your machine and read the checkout through it, `.env` files included; such a request is now refused.
- The command lich pastes to finish a self-update sends the session token to lich in a request header fed through curl's standard input, so it no longer appears in the command line of a process, which every user on the machine can read. The loopback listener accepts `Authorization: Bearer <token>` beside `?token=`. The same goes for the restart `install.sh` makes.
- lich's own config directory (`~/.config/lich` on Linux) is made readable by your user only, on every start, so an existing install is tightened too. Prompts and session text live in the database there. The directory above it is left as it was.

## [0.86.0] - 2026-11-07

### Added

- The tray tells you which sessions need you. Its menu lists the sessions waiting on you, with what they are asking, and the ones whose finished turn you have not read, then the ones working, with the tool they are running; clicking one opens the window on its card. Hovering the icon lists them all, uncut, where your tray shows the icon's tooltip, and on macOS each entry's tooltip has its whole line. The icon takes a dot when something is going on: amber for a session waiting on you, green for a turn left unread, grey while one works. The services moved into a submenu.
- The tray of notes on a session browser's page has a box for a note about all of them, the way a batch of review comments does. What you write there closes the message the agent gets. Enter sends the notes, Shift+Enter starts a new line, and Clear empties it with the rest.

### Changed

- The window spends about a tenth less CPU on every frame it draws: it no longer works out which part of a frame changed when it is drawing the whole frame anyway.
- Moving the pointer over the window no longer redraws it on every move: it draws only when something under the pointer changes, and an agent that tracks the mouse (Claude Code does) no longer makes its output draw at once as the pointer moves. Less power spent while your hand is on the mouse.
- A link in a terminal underlines, and the pointer turns into a hand, only while Ctrl (Cmd on macOS) is held, the key a click opens it with, as in Ghostty. Before, every link under the pointer underlined.
- The note under a batch of review comments, in Code, Review and Pulls, is now a box that grows with what you write: Shift+Enter starts a new line, Enter still adds it to the batch.

### Fixed

- Typing or pasting in a terminal you scrolled up brings it back to the bottom, where what you type shows up, the way most terminals do. Before, the text reached the session while the view stayed on the scrollback, and you had to scroll down by hand to see it.
- Terminal text has the same weight as the rest of the window's text. Before, the soft edges of each letter were blended differently, so light text on a dark theme looked thinner than it should and dark text on a light theme looked heavier.
- A variable your shell's rc exports with a line break in its value (a certificate, a key) reaches your sessions whole. Before, only its first line arrived, and a later line written like `NAME=value` came through as a variable of its own.
- A file ticked Viewed on the Pulls screen's Files tab opens folded when the pull request is opened again, until a new commit changes it. Before, it came back open.
- Opening lich again right after quitting it, or the relaunch after an update, no longer fails with "lich could not listen on 127.0.0.1:47821" while the old lich is still stopping a project's services. Quitting now frees the port before it waits for them.

## [0.85.0] - 2026-11-04

### Added

- A checkout's menu in the sidebar, from a right click or the … on its row, has Close all sessions: every session in that checkout closes at once, each with its own Undo, after a confirmation when any of them is mid-turn, and the last one offers to remove the worktree.

### Fixed

- On Linux, the window no longer turns to scattered stale pixels on graphics drivers that misreport what their buffers hold, as NVIDIA 595 on COSMIC does: every frame is drawn whole again, as before 0.84.0. Drawing only what changed, and its lower graphics card load, is now opt-in with `GIO_DAMAGE=on` in the environment.
- A lich built from a release with a label of its own in its version, such as `0.83.0+local.3`, is offered the next release by Check for updates and the startup check. Before, any build with a `+` in its version was taken for a development build and told it was on the latest version.

## [0.84.0] - 2026-11-03

### Added

- The Conversation tab of a pull request on the Pulls screen shows each author's GitHub picture beside their reviews and comments, in a column down the left, the way GitHub does. Comments inside a review thread, on the Conversation tab and on the Files tab, are separated by a line. Until a picture loads, or for an account that has none, the author's initial stands in its place.
- Task lists in pull request descriptions and comments show a checkbox, ticked or not, in place of a literal `[x]` or `[ ]`.
- Top-level headings in pull request descriptions and comments are underlined across the text's width, as on GitHub.
- The lich plugin's theme skill, which writes, ports or fixes a lich color theme, now reaches opencode, oh-my-pi, Crush and Kiro CLI as `lich-theme`; it was only in Claude Code, Codex, Antigravity and Cursor CLI. In opencode it is the `/lich-theme` command. It arrives with the next install or update of the plugin from Settings › Providers.
- opencode 2 runs in lich. lich tells it from opencode 1 by its version and opens it the way 2 expects: each session on a server of its own, so its profile, its model and lich's tools reach it, with forks, Unfold long pastes, profile logins and the OpenCode Go gauge working as they do on opencode 1. Conversations started in opencode 2, and opencode 1 ones it has continued, show their cost, closing words and search results again, and are listed in History. The card's spinner, ring, bell and title need the lich plugin's next release, installed from Settings › Providers, which now goes where opencode 2 reads plugins and takes the place of the copy an older lich installed. A session lich opens is not on opencode 2's shared background server, so `opencode pair` and the desktop app don't see it.
- The Description heading on the Pulls screen's Overview has a ⋯ menu, as GitHub's comments do: Copy link copies the pull request's address, Copy Markdown its description as written, and Edit opens the description for editing, which the Edit button beside the heading did before.
- An agent can manage a project's services as the Services footer does: list, create, edit, delete, start, stop, force-stop and restart one, start or stop them all, and read what one has printed, running or stopped, with the `*_service` MCP tools or `lich service` from a terminal. A service is named by its name in the project, the agent's own unless it names another.

### Changed

- On your own pull request, the Pulls screen no longer offers Approve or Request changes, which GitHub refuses from the author, and the diff's menu no longer offers a comment on the pull request. The diff's menu also leaves Comment on the pull request out when no lines are selected, where it used to show it disabled.
- Pull request descriptions, comments and Markdown previews are easier to read, with brighter text, clearer headings and links, inline code highlighted, more room between lines and blocks, and wrapped list items aligned with their text.
- The Pulls screen opens on an index of the project's pull requests across the whole screen, and a pull request opens in its place instead of beside the list. A back button over its title returns to the index as you left it; beside it, the number opens a menu of the other pull requests, and previous and next walk the index's filter. On the Files tab only the file tree sits beside the diff, which gains the width the list took. The Overview puts the description beside a column with the reviewers, checks, mergeability and the checkout the branch sits in; the tab strip ends with the pull request's size. Open in Session and Merge stay in the header, with Resolve conflicts or Fix checks beside them when the pull request needs one, and Approve, Refresh and Open on GitHub move to the ⋯ menu. The screen lines up on the sidebar's spacing, its buttons are the size of the rest of the window's, and the code a review thread is about sits in a block of its own, apart from the comments. On the index, j and k or the arrows move, Enter opens and / goes to the filter; on a pull request, Escape goes back and Alt with an arrow steps to the previous or next one.
- The bundled Dark theme gives the interface and terminal the same neutral charcoal background, removing the terminal's blue-black cast, and uses a brighter terminal and syntax palette of green, coral, amber, blue, violet and cyan. The Light theme uses darker counterparts of those colors, tuned for contrast on its light terminal background.
- A session's browser is no longer closed without asking. When no pane shows it and nobody has used it for five minutes, a toast asks whether to close it: Close closes it, and Keep open, or swiping the toast away, keeps it for another five minutes. Unanswered, the toast stays up and the browser stays open, so a page left open over lunch is still there when you come back. Using the browser, or the agent using it, takes the toast down. Before, the browser was closed after five minutes away from its session, and its page, tabs and login were lost.
- On the Pulls screen, the button that sends a pull request's open review threads to its session sits in the header beside Open in Session, on every tab, at the size of the buttons around it. It was a small button at the top of the Conversation tab, out of sight once the conversation was scrolled.
- The sidebar's resize strip sits on the sidebar's own right edge, as the Code and Review panel's does, instead of in the gap between the sidebar and the sessions.
- The sidebar is a tree of sessions. A session is one line: its ring, its name, its pull request and changes, and a corner where a … under the pointer opens the session's menu, close included. What the card's other lines said moved to its tooltip: the tool the turn runs or what it waits on, for how long, the path and the model. Each checkout is a row of its own, with its branch, pull request and changes, and its sessions hang from it. A session another one opened (a fork, a session opened with `open_session` or `lich open`, a subagent card) hangs from the session that opened it, even when it runs in another worktree, and a mother folds her children away, keeping a count and the waiting or unread mark. Rows move by their line: as a mother opens, a session opens or a worktree or a folder appears, a row opens with its name already on it and the line runs down to it and draws its ring; folding or closing takes the name off, undraws the ring and runs the line back up, and a worktree's or a folder's last session leaving takes the worktree's row, or the folder, out after it. A folder sits on a tray, so where it ends shows. Pinning moved to the card's menu, which also copies the `lich reply` command of a request the session owes. A project with no worktree keeps a flat list. The collapsed sidebar shows the same tree in one column: each checkout's node, the line through its sessions, a child's smaller ring on its mother's line, and each folder on its tray, its rows coming and going by the same line. Dragging a session lets go of its line, shows a dashed slot where it will join the tree, and draws the line back to it once it lands; the folder or worktree it would be filed into lights up whole. A dragged mother takes her children with her, and a session only lands where the tree keeps it, never between a mother and her child. A session filed into a folder that wears a color takes that color, so the folder keeps it, whether you drag it there, pick the folder in its menu, or an agent files it with `file_session` or `lich file`; a session opened into a folder, a subagent's worker or the session that asked for it, wears it too. Dropping a session on a folder further down the sidebar files it again, where it went back to its place when a worktree above also took it. The collapsed sidebar drags sessions too, and its search button opens the same filter as the open sidebar, which keeps filtering the rail after its panel closes.
- On the Pulls screen's Overview, the Description heading and its ⋯ stay in place at the top of the column while the description scrolls under them, over a separator, and the ⋯ sits at the column's right edge.
- The Pulls screen's loading placeholders match what loads in their place: the index shows rows the height of real ones with the checks column where it lands, filling the screen, and a pull request shows its title row with its buttons, the real tab strip, and the open tab's layout (the description beside its facts, commits, checks, the conversation's avatars and comments, or the files' toolbar, tree and cards) instead of a few generic bars. The conversation and the diff show the same placeholders while they load, in place of a line of text.

### Fixed

- A review, reply or other pull request action GitHub refuses says why, such as a pending review left open on github.com or a comment on a line outside the diff. Before, every refusal read "gh could not complete the request", because the reason GitHub sent was discarded.
- A pending review comment under its line on the Pulls screen's Files tab has Edit and Discard, as it does on the Conversation tab. Before, it could only be changed or dropped from the Conversation tab.
- On the Pulls screen's Files tab, expanding the lines hidden between changes, previewing a Markdown file and showing an image work on a pull request whose branch is not checked out anywhere. They failed with "Couldn't read" the file, because lich looked for it in a folder named after the pull request's address.
- A pull request's tab on the Pulls screen opens at its top. Before, it opened where the previous tab or pull request had been scrolled to, so the Conversation tab could open at its end.
- Code quoted in a review thread on the Pulls screen shows its indentation instead of a box for every tab.
- A file input in the session browser, such as a profile picture upload, opens the system's file chooser when you click it, and takes several files when the input allows it. Before, the click did nothing.
- Leave on a page in the session browser that asks before you go no longer reloads the page instead on a busy machine; the browser goes where it was going.
- An agent clicking a point in the session browser no longer misses it after you move lich to another monitor, resize the browser pane or change its zoom. Its screenshots are now in the same pixels as its clicks, which a HiDPI monitor or a page zoom had made up to 1.5 times larger, and a click at a point read off a screenshot taken before the pane changed size is refused, telling the agent to take a new one.
- lich no longer keeps the GPU busy while a session works. A project tab's spinner redrew the whole window at the monitor's refresh rate, and with sessions busy in more than one project lich held over half of a laptop GPU, taking it from games and everything else. Every spinner, the sidebar's busy ring and a running service's beat now redraw at most 24 times a second, and 8 times a second while the lich window is not focused, so a session's ring is still seen turning from another monitor. A running service's dot beats every six seconds instead of every two and a half: each beat is a burst of frames, and the old pace was eight frames a second all day for a dot.
- While a session works, the window draws 24 frames a second, film's rate, instead of 30, and output from the session's terminal is drawn on the busy ring's next frame instead of asking for frames of its own: a streaming agent and a spinning ring cost one frame rate, not the sum of the two. What you type still shows the moment the terminal echoes it.
- The terminal no longer redraws the cursor's row on every frame while the cursor stays put; the row is recomposed when the cursor moves or its text changes.
- On Linux, the window draws only what changed since the last frame and tells the compositor that area, instead of repainting everything 24 times a second while a session works: a frame where only the busy ring turned draws the ring and the terminal's cursor row, and the graphics card's work in the window's renderer falls to a fifteenth. Windows and macOS keep drawing whole frames. `GIO_DAMAGE=off` in the environment draws whole frames on Linux too, for a graphics driver that misreports what its buffers hold.
- The lich window uses half the processor it did while a session works. Every icon, ring and arc on screen was rebuilt from its outline on every frame; each is now built once and kept on the graphics card.

## [0.83.0] - 2026-10-29

### Added

- The terminal draws images sent with the Kitty graphics protocol, and tells programs the size of its cells in pixels (`CSI 14 t`, `16 t`, `18 t`). A TUI that shows icons or previews this way, the file manager `tfm` among them, now shows them in a lich session as it does in Kitty or Ghostty. Before, those programs fell back to small text glyphs or drew nothing. Images sent as Sixel or through tmux are still not drawn.
- The session browser has tabs. They sit on the browser's header, where a + opens a new one; click a tab to switch to it, or its × to close it. What a page opens in a new tab or window joins them, in front, and closing it brings back the page that opened it, as it was. The agent lists and switches tabs with the new MCP tools `browser_tabs` and `browser_tab` (or `lich browser tabs` and `lich browser tab`), and its cursor moves to the tab it acts on.
- `lich insert --focused` pastes into the session whose card is on screen in lich's window: the active card of the project tab in front. A file manager action or an editor can send a path to the agent you are looking at without guessing it from the file's folder. `lich sessions --json`, `lich whoami --json` and the MCP tool `list_sessions` mark that session with `"focused": true`. With the window closed, no session is marked and `--focused` says so.

### Changed

- What a page in the session browser opens in a new tab or window no longer replaces the page that opened it. Before, the new tab's address loaded over that page, so a login or anything else the page held in its script was lost, and a flow that opens a tab and waits for it to finish broke.

### Fixed

- Closing a session whose browser was open beside it, with its terminal focused, no longer closes the lich window.

## [0.82.0] - 2026-10-29

### Added

- `lich sessions --json`, `lich whoami --json` and the MCP tool `list_sessions` carry the line a session's card shows under its label: `tool` and `detail` while it is busy, the tool it is running and what it acts on, and `reason` while it waits on you. A script or a desktop widget can show what each agent is doing without opening the window.
- A session's browser opens a local file from the session's checkout. Type its path in the address field, or the agent passes the path or a `file:` URL to `browser_open`, and lich serves the checkout over http on 127.0.0.1, on a port of its own per worktree (the checkout's `LICH_WORKTREE_PORT` plus 1000), so module scripts, `fetch` and relative assets work and each worktree keeps its own storage. A path outside the checkout is refused. Before, a local file could not be opened at all, and previewing one meant starting a static server by hand.
- A session browser's toolbar has a zoom button. It opens a small menu that steps the page zoom down and up by 10% and resets it to 100%, each control naming its keyboard shortcut. Before, the zoom could only be changed from the keyboard.

### Fixed

- Continue in keeps the session's browser. Moving a session to another profile closed its browser, and its page and cookies were gone when the session came back up.
- The session browser keeps up with a busy page. On a page that animates or runs a lot of JavaScript, the browser tab fell seconds behind the page and the rest of the window waited with it; it now skips to the newest frame.
- The session browser is sharp on a HiDPI screen. Its tab showed the page at 1x, blurred, on any display; it now draws it at up to 1.5x.
- Notes from the session browser, and the Pulls screen's Fix CI errors and Resolve conflicts, reach a Claude Code session you stopped with Esc. Claude Code turned the message down until someone typed at the session, and the tray said "its mod refused it"; lich now types the message at the prompt instead.

## [0.81.0] - 2026-10-28

> [!IMPORTANT]
> **Anyone whose agent works on a web page: point at the page and tell it what to change.** The crosshair on the
> session browser's toolbar leaves notes on the elements you pick and sends them to the agent in one message.

### Added

- The crosshair on a session browser's toolbar lets you leave notes on the page for the agent. The element under the pointer is outlined and named, the outline sliding from one element to the next as the pointer moves, a click opens a note beside it, and each note pins its element with a number, following it as the page scrolls. Notes wait in a tray floating over the bottom of the page, which never resizes under you. Hovering a note there lights its element, and a click on it or its pin scrolls the element into view and edits the note. An element a scrolling list, sidebar or dialog cuts is outlined only where it shows, and one it hides keeps no pin over what stands beside it. Send (or Ctrl+Enter) types them into the session as one message: which element, a selector the agent's `browser_click` takes, the React component that drew it in a development build, and your note. Ctrl+Shift+E (Cmd+Shift+E on macOS) turns the crosshair on and off, and Esc leaves it. A send the session refuses keeps the notes and says why in the tray.
- A session's browser downloads files. A download the page starts, from a link, a button, a new tab or a script, lands in your Downloads folder under the name the page gives it, with ` (1)` added rather than overwriting a file already there. The agent can also open a file's URL directly. The agent's click, key press or open answers with the file's path and size, and the window shows a toast naming the file, with a button that opens its folder. Before, a download button in the session's browser did nothing.
- The agent can wait for its browser page to change instead of reading it again in a loop. `browser_info` takes `wait_for` (text that should appear) and `wait_gone` (text that should disappear), matched anywhere on the page, and answers as soon as the page shows it, or after 20 seconds with the page as it stands and a line saying the wait timed out.
- The agent hears when the page in its session's browser breaks. Each page it reads, clicks or presses a key on answers with the console errors since its last look, once each: `console.error` calls, uncaught exceptions and resources that failed to load, cut to one short line, the first five and how many more. Warnings and other messages stay out.
- An agent can close a project, with `close_project` or `lich close-project`: the tab leaves the window and its sessions stop, kept for a reopen as when you close the tab. The project the agent runs in and the home project are refused.
- The agent and you answer the page's JavaScript dialogs in a session's browser. An alert, a confirm, a prompt or a "Leave this page?" the page opens shows as a card over the top of the page in the session's browser tab, naming the site that opened it, with its buttons and, for a prompt, a field. You answer it there, or the agent does with `browser_dialog`, and its cursor presses the card's button. The agent's click that opened a dialog answers at once with the dialog in it, and the agent hears of one you answered. Before, a button that showed an alert froze the page: the agent's click and every read after it waited thirty seconds and failed.
- Settings › General has a Copy on select switch for the terminal. On by default, it copies a selection as soon as you make it; off, copy it with Ctrl+Shift+C (Cmd+C on macOS).
- A session's browser zooms its page on its own, apart from the interface zoom: Ctrl+- and Ctrl+= (Cmd on macOS) zoom out and in by 10%, from 50% to 200%, and Ctrl+0 goes back to 100%. A zoomed-out page lays out wider, as in a desktop browser, which makes a small screen usable without shrinking the rest of the window. The zoom applies to every session's browser, shows on the toolbar while it is not 100%, and is kept for the next start.
- Settings › General › Window › Buttons chooses whether the window's minimize, maximize and close buttons show: Follow system, Always show or Hide. Follow system is how lich behaved before, and on Linux it now also follows a change to the desktop's button layout while lich is open instead of only reading it at start. Always show draws the buttons even where the window manager decorates the window or tiles it without a title bar, as Hyprland does. Hide leaves the window without them, the traffic lights included on macOS.

### Changed

- A project's GitHub account (Settings › Version Control) now reaches its sessions too: `gh` run by the agent or in a shell card answers as that account instead of whichever one gh has active, from the session's next start. Inside those sessions `gh auth switch` no longer changes the account.
- The window holds less memory with many sessions open. A terminal off screen lets go of the pixels it drew, a few megabytes each, and redraws them in one frame when it comes back.
- The window's garbage collector now runs at 50 instead of Go's default 100, which in a test with 15 sessions cut about a tenth of its resident memory, the slack the system would otherwise swap out. `GOGC` still overrides it.
- The browser tools answer an agent in the session's prompt language: the legend of the element list, the note that more elements wait below, the filled and checked marks, a download still running, a wait that timed out, the count of further console errors, and what an open dialog asks of it. The line tags (`url:`, `text:`, `downloaded:`, `console error:`, `dialog open:` and the rest) stay as they are in every language.
- A session's browser that no tab shows lays its page out at the size of the lich window, at the browser zoom, instead of Chrome's 800×600, so the agent reads and screenshots the page as a desktop browser shows it. Closing the browser tab puts the page back at that size rather than leaving it at the tab's.
- Resolve conflicts on the Pulls screen names the conflicting files in the prompt it sends the session, as Fix CI errors names the failing checks. Clicked before the files are known, it sends the prompt without them, as before.

### Fixed

- On Windows the window is titled `lich` in the taskbar and Alt-Tab, instead of `lich (native slice)`.
- A project whose GitHub account lives on a GitHub Enterprise server gets that account in the Pulls screen, the pull request badges and a sandboxed session granted its token. The token went out under a variable gh ignores for an enterprise host, so gh answered as its active account there.
- A session browser's click, type or key press by index reaches the element the agent's last page read gave that index. After a scroll and a second read, an element the first read had listed under the same index, now out of view, could take the click instead, with no error.
- On Windows, sessions starting at the same time on one profile no longer fail now and then with `Access is denied` while lich writes that profile's files.

## [0.80.0] - 2026-10-27

> [!IMPORTANT]
> **Anyone whose agent works on a web page: it now drives a browser beside the session.** Open Browser from a
> session card's menu and watch the agent's cursor click, type and scroll in the page, while you use it too.

### Added

- A session card's menu opens a browser for that session, above Open in, in a tab beside the session: its terminal on one side and the page on the other, with the divider, rotate and zoom of a split. The session's agent drives the same page: open a URL, read it, click, type, press a key, go back and forward, scroll and screenshot, from `browser_*` tools or from `lich browser`. The agent's own cursor shows where it acts: lich's arrow, in the session's card color or the theme's, with a badge naming the provider, glides to each click, field and scroll on the page and to back, forward, reload and the address on the pane's toolbar, playing even an agent's parallel calls in turn. You click, type and copy and paste with your own clipboard in the page while it does. Each click and key the agent sends answers with the page it left, in a compact form, so a long session spends about half the tokens it would reading the page back as JSON. When the agent opens a browser on its own, a toast in the bottom-right corner offers to show it. Open in a window moves the page to a Chromium window of its own, cookies and all. Closing the card closes the browser. The browser is the Chrome, Edge, Chromium, Brave, Vivaldi or Helium already installed.
- The footer shows how much of the last turn was read back from the prompt cache, with a bar splitting the turn's input into cached, written to the cache and uncached. A turn after the cache expired reads 0% in amber, which is the turn billed at the full rate. It sits in the context window tooltip on Claude Code and Codex, and in the cost tooltip on oh-my-pi and opencode.

### Changed

- An opencode session gets lich's MCP server at spawn, like Claude Code and Codex, so it lists every lich tool, the `browser_*` ones included, under the `lich` server in opencode's MCP list. Your own servers and any `OPENCODE_CONFIG_CONTENT` you export are kept.
- An agent can change the model or the reasoning effort of the session it runs in through `control_session`, and close that session when you ask it to (`self` on `close_session`, `lich close --self`). Both used to be refused outright.

### Fixed

- A session browser's open, reload, back and forward return once the page is interactive, instead of waiting for every image and tracker to finish. That wait held the agent's next action for as long as the load event took, up to 30 seconds, after the page was already on screen. A screenshot is the viewport being watched.
- A Codex session's cost no longer bills the tokens written to the prompt cache twice. They were priced at the cache-write rate and again as uncached input.
- The mouse wheel in a terminal scrolls smoothly and as far as in other terminals. A notch moves three lines of the shell's history, or a full-screen program such as `less`, eased over a few frames instead of jumping some eight lines at once. A program that takes the mouse, such as nvim, Claude Code or Codex, gets one wheel step a notch and scrolls its own distance, where it used to get about eight and race through the conversation.

## [0.79.0] - 2026-10-24

> [!IMPORTANT]
> **Anyone who keeps a dev server, a container or a tunnel open beside their agents: lich now runs them.** Save
> them once in Settings › Services of a project, then start, stop and read them from the bottom of the sidebar.

### Added

- On macOS, lich has a menu-bar item: a lich whose window is closed shows it is still running its sessions there, with Show lich, the count of running sessions and Quit, as the tray does on Linux and Windows.
- **Services: commands a project keeps running, started by lich.** Save a container, a tunnel or a dev server once in Settings › Services of a project, and start it from the Services row at the bottom of the sidebar, above the profile. Closed, the row says how many run (2/3); opened, it lists each service with how long it has run or how it ended, and Start, Stop and Restart on hover. A click opens its console, where it takes input and Ctrl+C stops it. A service is not a terminal: when its command exits, it has stopped, its last output stays readable, and Start runs it again. Tick Start with lich and it starts every time lich does with its project open. Services saved in Settings › Services with Global selected run in your home directory and show on lich's home screen, the place for a `lazydocker` you keep open whatever the project. A service lives as long as its project's tab: closing the tab stops it, and reopening the project starts the ones saved to start with lich. Closing the window leaves them running, and the tray lists them with Show output, Restart and Stop; quitting lich stops them, and the close dialog counts them. With the sidebar collapsed, the rail's Services button opens the same list.

- **Send a pull request's review threads to its session.** On the Pulls screen, an open review thread has Send to session beside Reply and Resolve, in the Conversation tab and in the diff, and the Conversation tab can send every open thread at once. The threads go as one prompt to the session in the branch's checkout, which lich opens when there is none, with each thread's file, lines, link and every comment in it. Pulls stays on screen, and a toast with Open says when the session took them. lich then answers each thread on GitHub with "Fixing this. It'll be in the next commit." and resolves it once the pull request is pushed again, replying with the commit it landed in; until then the thread reads Sent, waiting for a push. Any push resolves it, even one that did not touch it.

### Changed

- A pull request merged outside lich, on github.com, with `gh` in a terminal or by an agent, is now announced to the agents in its branch's checkout as one merged from Pulls is, within a minute of the merge. They used to keep believing it was still open. The agents running there when lich sees it open and then merged hear it; one parked at that moment, or a pull request that merged before lich last started, does not.
- Resolve conflicts and Fix CI errors in Pulls no longer take you to the session they hand the pull request to. Pulls stays on screen so you can move to the next pull request, the session starts in the sidebar, and a toast says when the agent got the task, with Open to go to it. A session whose start needs your answer first, such as whether to resume its last conversation, still comes up. Open in Session still goes to the session.
- The quick filters over the pull request list in Pulls (All, Ready, Drafts, Failing) are lighter: small text with the selected one shaded, as in the dock's tabs, sharing the list's width. A filter with nothing in it is faded and Failing's count turns red when a check fails. They no longer run past the list's edge with a monospace interface font.

### Fixed

- A pull request badge on a session card, its Pull request menu item and the footer's pull request button no longer open the wrong pull request after the session's shell moved into another repository. The badge shows that repository's pull request, and the click used to look its number up among the project's own on Pulls; it now opens the pull request on GitHub instead.
- The collapsed sidebar shows the profile new sessions are born in, at the bottom of the rail, and opens the same menu the open sidebar's footer does. It used to show no profile at all.
- A tab in the top bar can no longer get stuck lifted, drawn in the accent color as if it were being dragged, with no tab moving again until lich restarted. A tab focused by a click and then given Space or Enter was picked up to reorder from the keyboard, and once a click elsewhere took the keyboard it could neither be dropped nor cancelled; it now goes back to its place when it loses focus. A layout tab renamed in the middle of a drag no longer gets stuck the same way.
- A session card no longer grows and shrinks as its agent starts and stops a tool, waits on you or compacts, pushing every card below it up and down. That line now takes the place of the card's path while it shows, and the path comes back when it goes.
- The native window holds less memory for its fonts. A font file asked for more than once, such as the interface and the terminal set in the same family or the bold face that also stands in for semibold, was parsed again each time, about 30MB for a Nerd Font face; it is now parsed once and shared while in use. An interface in a language other than Chinese, Japanese or Korean no longer loads a CJK font at start, tens of megabytes: it does on the first CJK text on screen, drawn meanwhile with a system font. With one Nerd Font for the interface, the terminal and the editor and no CJK on screen, the fonts take 119MB where they took 246MB.
- On macOS, opening lich from the Dock, Launchpad, Spotlight or Finder while it runs with its window closed opens the window again. lich started at login with `--no-window` included, where the click did nothing. Logging out now quits lich the way `lich quit` does, so the next launch does not read it as a crash.

## [0.78.1] - 2026-10-23

### Changed

- While a session works, the window redraws its busy spinner at 30 frames a second rather than at the display's rate, a card builds its right-click menu only while that menu is open, and a dialog that is shut builds nothing at all.

### Fixed

- Branch, changes and pull request on the cards and the footer catch up within a second of a commit, checkout or edit made outside a turn, where they could lag up to three seconds, and selecting a card reads its checkout at once instead of showing what the last read found.
- Hiding the pull request list in Pulls slides it away at once, where the list stayed on screen until the mouse moved or Pulls next checked GitHub. Showing it again no longer waits a frame either.
- Kiro CLI sessions follow `KIRO_HOME`. With it set, lich read Kiro's conversations, cost and context from `~/.kiro` while Kiro kept them under `KIRO_HOME`, so they showed nothing and History listed none; the agent that carries lich's hooks was installed where Kiro never looked, and a sandboxed session was not given the directory it writes into.
- Opening or closing the dock no longer leaves the session's terminal cut off at its edge for a beat once the dock stops. The terminal takes its new width as the dock starts moving, so the agent redraws while the dock slides in, where the terminal waited until a tenth of a second after the dock stopped and then jumped. A split layout's terminals fit the moment the dock stops.
- Expanding the sidebar no longer leaves the session's terminal at its old width for a beat once the sidebar is open. The terminal takes its new width as the sidebar starts moving, as with the dock, where it waited until a tenth of a second after the sidebar stopped and then jumped; collapsing it refits at once too. A split layout's terminals fit the moment the sidebar stops.
- Reopening the window no longer types stray text into a session. Rebuilding a terminal from its recent output answered the terminal queries in it again, such as the ones nvim sends at start, and the answers landed on the session's input: in a shell as a `command not found`, in an agent as text in its prompt.
- A session's terminal opened while the session is printing no longer misses what it printed in that moment. The backend now hands the window the session's recent output in line with its live output, so nothing between the two is lost or shown twice.
- On Linux, stepping the terminal font size and opening a card for the first time hitch less. Every terminal looked its font up again through fontconfig each time, four lookups of about 10ms apiece inside one frame; lich now remembers the answer for the rest of its run.
- Stepping the terminal font size no longer reloads the font of every open terminal: each one keeps the font it has and only draws it at the new size.
- A session printing a lot of output costs the backend less. Each byte on its way to the window was copied about seven times into memory the garbage collector then had to reclaim; it is now copied once.
- A block comment that opens above a collapsed stretch of a diff, in Review and Pulls, no longer colors the code after that stretch as a comment. Its closing `*/` fell in the hidden lines, so every hunk below showed as comment until some later `*/`, and only expanding the stretch fixed it. The lines of a comment cut by a collapsed stretch, above it, can still show as code until it is expanded.

## [0.78.0] - 2026-10-22

### Added

- Comments can be edited and deleted from Pulls. The … beside a review thread comment (in the Conversation tab and in the diff) or a comment on the pull request offers Edit, which rewrites it in place on GitHub, and Delete, which asks first. A submitted review's summary can be edited too; its verdict stays as it is. The … shows only on what GitHub lets your account change.
- Choosing a monospace font for the interface in Settings › Appearance asks whether the terminal and the editor should use it too. Use everywhere sets both; Interface only leaves them as they were. A proportional font or System asks nothing.
- A comment waiting in the review batch can be reworded before it is sent: its pencil opens it in a dialog, saved with Save or Ctrl+Enter. A line comment in a pull request's pending review has an Edit button beside Discard that opens it in a box, saved with Save or Ctrl+Enter.

### Removed

- The notice that the native window is experimental, shown the first time it opened, is gone: the native window is lich's only window.

### Fixed

- Comments for the session written on a pull request's Files tab in Pulls go to a session in the checkout of that pull request's branch, where Send typed them into whichever session was open before Pulls, reviewing another branch. With no session there, Send says to open one and keeps the comments; Open in Session starts it. A line reference sent from that tab goes the same way.
- Go to session on a pull request in Pulls opens the session you are in when it sits in the pull request's checkout, where it always opened the first session there.
- On Windows with display scaling above 100%, a drag follows the pointer again: an item dragged in Settings › Footer or a selection dragged in the terminal landed away from the cursor, scaled as if the screen were at 100%.
- Review comments sent to a session are kept until the session takes them. A session that refused the batch (one that had stopped, say) showed "Couldn't send the comments" while the comments were already gone; they now stay in the batch to send again. Likewise, submitting a pull request review in Pulls drops only the comments it carried, where a comment written while the review was on its way was lost with them.
- On Windows, the window wears lich's icon and opens under lich's taskbar button, where it showed a generic icon and, launched from a lich pinned to the taskbar, opened as a separate button beside the pin.
- Clicks across the window show their result at once, where many waited for the mouse to move: dialogs opening and closing, the dock's and Settings' close buttons, opening a file from the Code tab, the find bar's toggles, the Pulls filters and conversation, the sidebar's filter, and Settings' sections, switches, ladders and pickers. A segmented control no longer shows two options pressed right after a click.
- A click on a folder in the Code tab's file tree, or in a pull request's file tree, opens or folds it at once, where it waited for the mouse to move. The Code tab also builds the tree of a checkout with tens of thousands of files in milliseconds where it took seconds, and a row's hover follows the pointer without lagging an event behind.
- Restarting lich after an update opens the new version's window, where the old window stayed open on the new lich and a session could fail to start with "want 8 arguments, got 9" until lich was closed and opened again. The window closes and comes back with the restart; a lich running without a window stays without one. This takes effect from the next update after this release.
- Ctrl+F on a file open in the Code tab opens the find bar, and the keys typed there land in it, where both went to the session's terminal behind the tab: the terminal took the keyboard back from the code, the find bar and the Find all list on every frame. A click on the terminal now hands it the keyboard, so selecting code to copy no longer leaves you typing nowhere.
- A pull request in the Pulls list no longer cuts off its review verdict when the author's name is long: the name shortens instead, and the checkout folder at the end of the line shows only when it fits whole rather than as half an icon.
- A pull request in the Pulls list whose review threads are all resolved shows its "Changes requested" in amber with a resolved mark, as its heading already did, instead of the red of one still waiting on its author. GitHub keeps the verdict until the reviewer approves or the review is dismissed. A draft's "Draft" is now an outlined grey badge, so it no longer reads as part of an amber verdict beside it.

## [0.77.0] - 2026-10-21

### Added

- The Pulls screen shows a changed image in a pull request's Files tab, before and after side by side, as the Review tab does, where it used to say only "Binary file". An edited Markdown file there has the preview button too, where only an added one had it. lich reads the file from your clone when it holds the commit and from GitHub otherwise.
- `lich mcp` answers MCP clients on protocol revision 2026-07-28, which name the version on each request instead of opening with `initialize`, and serves their `server/discover`. Clients that open with `initialize` are answered exactly as before.
- A Cursor CLI card takes the name Cursor gives the conversation, once the first turn ends, where it kept the name lich gave it.

### Changed

- A merge on the Pulls screen tells the session that opened the merged branch's session too, wherever that session runs, as it already told the sessions in the merged checkout. A session that hands work out learns its pull request merged without you saying so.

### Fixed

- Resolve conflicts, Fix CI errors and a worktree started from an issue send their message to a new Claude Code session as soon as it is at its prompt, where it could sit unsent for up to a minute, until you pressed Enter. lich read the terminal's own answers to Claude Code's startup questions as you typing at that prompt, and held the message back for you.
- A long Markdown file, such as lich's own CHANGELOG.md, previews in the Code and Review tabs without freezing the window: the preview draws only the part on screen, where it used to lay out the whole file on every frame.
- A Markdown preview keeps the words apart where the source wraps a line, where they used to run together, and a table no longer squeezes a narrow column into broken words: each column is at least as wide as its longest word.
- A Claude Code card takes the title Claude Code gives the conversation again, where it kept the name lich gave it. lich now starts a new Claude Code session without `--name`, which stopped Claude Code titling it. The session picks its own name in Claude Code's agent list, a different one from the card's, and `lich sessions`, `lich whoami` and `list_sessions` show no second name for it until a `/rename` gives it one.

## [0.76.0] - 2026-10-21

### Added

- A Markdown file open in the Code tab has the same preview button as in the Review tab, beside the read-only mark, and shows the file rendered, tables and links included, in place of its source. Click it again to go back to the source. Another file opens as its source.

### Changed

- Send on a batch of review comments, in the Review and Code tabs and on the Pulls screen, sends them to the session as its prompt, where they used to wait at the prompt for an Enter. A shell session keeps the comments, since there an Enter would run them as a command.

### Fixed

- Dead keys compose in a session's terminal: on macOS, ~ then a types ã and ' then c types ç, where the accent used to arrive on its own before the letter. Text an input method is still composing, such as a Japanese or Chinese IME's, no longer reaches the program before it is committed either.
- After you switch models in a Claude Code session with `/model`, the footer and the session card's tooltip name the new model as soon as its first turn ends. They used to keep the old one until a later turn or a reconnect, because lich read the transcript before Claude Code had written that turn's last line.
- On macOS the close, minimize and zoom buttons stay centered in the title bar. macOS put them back at the top of the bar as the window opened, when you switched to another app and back, and when the system switched between light and dark, until the window was resized.

## [0.75.0] - 2026-10-21

### Added

- A Markdown file in the Review tab has a preview button beside "Add file as context" that shows the file rendered, tables and links included, in place of its diff. Click it again to go back to the diff. On the Pulls screen only files the pull request adds have it.
- Ctrl+F (Cmd+F on macOS) on a file open in the Code tab finds text in it. A bar under the file's name lights every match, steps through them with Enter and Shift+Enter, and can match case, whole words or a regular expression. Its list button shows every line with a match under the bar, and clicking one takes the code there. Escape closes it.
- A session card's tooltip names the model the session is running, for Claude Code, Codex and Kiro CLI. When it is no longer the model the session was opened on, after a `/model` for instance, the line reads "Opened on …, running …".
- The Pulls screen edits a pull request's title and description and sends them to GitHub. The pencil after the title renames it in place: Enter or clicking away saves, Escape cancels. Edit beside the Overview's Description opens it as Markdown, saved with Save or Ctrl+Enter (Cmd+Enter on macOS). A long description scrolls inside the field, with a scrollbar, so Save stays on screen. Each one sends only what it changed, so saving the description never undoes a rename made on GitHub meanwhile.
- A profile can have its own color and picture. In Settings › Providers, a profile's ⋯ menu has Color, with the same eight colors as a session card, and Choose image…, which takes a PNG, JPEG, GIF or WebP up to 10 MB and keeps its centered square. The picture or color shows wherever the profile does: the profile list and picker, the sidebar footer and Continue in. Remove image goes back to the initial on the profile's color.

### Changed

- A block of cards in the sidebar, a worktree, a folder or the pinned block, now grows in when its first card opens and shrinks out with its last one, where it used to appear and vanish at once. The headers that show once the list splits into blocks unfold the same way, and fold away when it is down to one.
- A pull request's checks still running turn a spinner, in its Checks tab and in the status line above the tabs, where a clock stood still.
- Buttons no longer sink a pixel while pressed, so every button in the window behaves the same: the ones that had this motion now match the ones that never did.

### Removed

- **Breaking:** lich no longer runs `.lich/setup-worktree.sh` when `lich open --worktree` or an agent's `open_session` starts a session in a new worktree. The file in your repository is left alone. If your worktrees relied on it to install dependencies, run it yourself in the new worktree's terminal (`sh .lich/setup-worktree.sh`), or ask the agent to. Copying your gitignored `.env*` files (or what `.worktreeinclude` names) and the `LICH_WORKTREE_PORT` dev-server port are unchanged.

### Fixed

- An agent's `git commit`, `rebase` or `stash` no longer fails now and then with "Unable to create '.git/index.lock': File exists" because lich was reading that checkout's status or diff at the same moment. lich's reads leave the index alone.
- A closed session's card shrinks out of the sidebar again, where it used to vanish at once.
- Ctrl+Z in a session no longer freezes its agent for good. It used to suspend the agent, and nothing in lich could bring it back; lich now keeps the key from the session.
- The bars in the plan usage tooltip, in the footer, show their empty track again on themes whose popover and muted colors are the same, such as Everforest, where only the filled part was drawn.
- Opening or closing the pull request list on the Pulls screen no longer makes the active project tab let go of the panel below it and grab it again. The tab stays attached the whole way and moves onto the list once it slides under it.

## [0.74.0] - 2026-10-20

### Added

- F11 puts the window in full screen and back, without the minimize, maximize and close buttons while it is. The chord can be changed in Settings › Hotkeys.

### Changed

- A pull request that conflicts with its base no longer lists the conflicting files under its title. The "Conflicts with" status counts them, and clicking it opens a panel over the screen that names each one.
- **Resolve conflicts** and **Fix CI errors** on a pull request, and a worktree started from a `#123` issue, now send their message to the session they open, where it used to sit at the prompt waiting for you to press Enter. A terminal card in that checkout is never sent anything.

### Fixed

- The active project tab now detaches from the terminal island when opening or resizing the Code or Review dock leaves it crossing onto the dock, and reconnects when it fits again.
- On macOS, the close, minimize and zoom buttons sit centered in the native window's title bar, not pressed against its top edge, and follow the interface zoom.
- The window can be dragged by its top bar: past the last tab and in the gaps around the brand and the buttons. Before, no part of the bar moved it.
- The Pulls screen keeps what it shows up to date without pressing Refresh. It reads a pull request again every few seconds while GitHub is still working out whether it can merge, once a minute while the screen is open, and when you come back to the window, so a push, a merge or a conflict made outside lich shows up on its own.

## [0.73.0] - 2026-10-20

> [!IMPORTANT]
> **Everyone: the native window is now lich's only window.** lich opens it on every
> launch; the web window and its embedded Chromium are gone.

### Added

- **Desktop notifications you can click, in the native window on Windows and macOS.** As on Linux, a session that needs your input or finished its turn raises a notification with Open and Dismiss: Open brings lich up on that session's card, and the notification goes away once you answer or open the session. On macOS it needs lich run from Lich.app and asks once for permission; on Windows a session waiting on you keeps its notification on screen until you act on it.
- Settings › Providers warns under Profile when sessions start through a custom binary, with its path and buttons to show it or go back to the default. A wrapper that sets its own login or config directory overrides the profile, and the Binary setting sits folded at the bottom of the screen.

### Changed

- When a session's process exits, a toast in the bottom-right corner now asks what to do, in place of the band at the bottom of the terminal. A card with a conversation offers Resume, which opens that same conversation again (in the profile it started in), Start new, which begins another one in the card as Restart did, and Close session. A shell, or an agent that ended before its first prompt, offers Restart and Close session. Dismissing the toast leaves the card as it is, and focusing the card brings the toast back.
- **The project's profile lives at the foot of the sidebar, not on every card.** With more than one login for a provider, the sidebar's last line names the profile this project's new sessions of it start in: the provider of the card on screen, or the default one for a terminal. Click it to pick another login, with each one's five-hour usage, or to go back to Global's; Other providers changes the rest from the same menu. Cards no longer carry the profile chip beside their branch.

### Removed

- The web window. lich opens the native window, and a release no longer ships Chromium. The Window choice in Settings (web or native) and the tray item that opened the other window are gone, and so are `lich -- <chromium flags>`, `lich --shell` and `LICH_SHELL`. If the native window cannot start, lich says why and where its log is.

### Fixed

- Logging a Claude Code or Codex profile in now shows that it is authenticating once you are through in the browser, or once you submit a pasted code, where the dialog kept waiting for the login until the very end and the code field just emptied.
- In Brazilian Portuguese, every message now calls a worktree "a worktree", where a few said "o worktree".
- On macOS the native window has its close, minimize and zoom buttons again; since 0.72.0 the topbar left their room empty.
- On Windows, updating lich from the native window no longer rolls back with "Setup was unable to automatically close all applications": the window stayed open on `lich-native.exe`, which the installer has to replace. It now closes before the installer runs and opens again once lich is back. Updating from 0.72.0 or older still hits it once: end `lich-native.exe` in Task Manager when the message shows, choose Retry, and open lich from the Start menu afterwards.
- Closing the native window while lich is away, after it quit or while it restarts, closes it, whatever "When the window closes" is set to. With Ask or Quit it stayed open and only showed an error that the sessions could not be counted.
- In a narrow Settings window, a setting whose control is too wide to share the line, such as a provider's Profile picker, now puts the control under its title and description, where the text was squeezed into a sliver and broke letter by letter. A provider's Documentation link likewise moves under its name instead of running into the Enabled switch.
- Continue in can move a Claude Code conversation back to the profile it just left, where a plugin hook that kept running after the session ended (WakaTime's, for one) left a file behind and the move refused with "already holds".

## [0.72.0] - 2026-10-19

### Changed

- The native window's topbar is now its title bar: the system's bar is gone, and minimize, maximize and close sit beside Settings, drawn the way Windows, GNOME and KDE draw them and on the side your desktop puts them; on macOS the traffic lights sit in the topbar. Drag the empty part of the topbar to move the window, and double-click it to maximize. Tiling window managers keep their own decorations.

### Fixed

- `lich quit` no longer fails with "EOF" when lich quits before answering: it waits for the port to close instead of calling the lost reply a refusal.
- On Wayland, the native window shows the desktop's own cursor, in its theme and size, where it could show another theme. On a monitor with a smaller scale than the largest one, the cursor no longer jumps as it enters the window.
- On Linux, the native window groups under lich's own icon in the dock, where it showed up as a separate app with a generic icon.
- In the native window's Review and a pull request's Files, the scrollbar keeps its size as you scroll, where it grew and shrank with whichever file filled the view. Dragging it now moves through the diff evenly, not file by file.

## [0.71.2] - 2026-10-19

### Fixed

- The native window opens again on Windows and macOS, where it closed right
  away looking for fontconfig to draw the code and diff views.
- Emoji in the native window's terminal are drawn in color on Windows, where
  they came out as plain outlines.
- The update command offered to a macOS install now taps `lichdotdev/tap` before upgrading. An install from the old `omartelo/tap` failed with "Cask 'lichdotdev/tap/lich' is unavailable", since Homebrew does not follow a moved tap on its own; tap it once with `brew tap lichdotdev/tap` to upgrade from an older lich.
- In the native window, "Unfold long pastes" now unfolds Claude Code and Kiro CLI pastes: the clipboard, a batch of review comments, the prompt a pull request or issue opens a session with, and dropped or attached file paths.

## [0.71.1] - 2026-10-18

### Fixed

- The native window on Linux no longer crashes with an illegal instruction when a terminal opens on a CPU without AVX-512.

## [0.71.0] - 2026-10-17

### Added

- **Split layouts in the native window (experimental).** Put sessions from
  any open project side by side and split them however you like: Ctrl+Shift+G
  splits the focused session to the right, Ctrl+Shift+I below, each asking
  which session goes there, or drag a card from the sidebar onto a pane's
  edge. Rearrange a layout by dragging a pane by its header onto another
  pane's edge, or onto its middle to swap the two, and turn a pair between
  side by side and stacked with Ctrl+Shift+R. Every layout is a tab after the
  projects, with the status of its panes, renamed by double-clicking it; drag
  the gap between two panes to resize them, zoom one with Ctrl+Shift+M, move
  between them with Ctrl+Shift+F, and take one out with Ctrl+Shift+W; a
  layout down to one pane closes. Rest a dragged session on another tab and
  that tab comes up, as a browser does with a dragged file. The sidebar and
  the footer follow the pane in focus.
- **Show a session's delegates beside it.** In the native window, a session
  that opened others, in any project, offers them in the footer: Show beside
  lays it out with its delegates stacked at its right, as many as fit. In a
  layout its pane header counts how many are there and adds the rest, asking
  first before taking one out of another layout. A card in a layout names it.
- **Required checks are labelled.** In the native window, a pull request's
  Checks tab marks the checks that gate its merge with Required, as GitHub
  does.

### Changed

- **lich lives at `lichdotdev/lich`.** The repository moved to the
  [lichdotdev](https://github.com/lichdotdev) organization and the site to
  [lichdotdev.github.io/lich](https://lichdotdev.github.io/lich/). Old GitHub
  links, clones and update checks redirect; bookmarks of the old site do not.

### Fixed

- **What's new follows a language you switch to.** In the native window, the
  release notes stayed in the language they were first read in after you
  changed the interface language, under group names in the new one.
- **Diffs no longer stall on CJK text or pile up memory per file.** In the
  native window, a Review or a pull request's Files with Chinese, Japanese or
  Korean text could freeze for seconds as each new character was looked up,
  and every file's diff kept its own copy of the fonts, so a large pull
  request held hundreds of megabytes.

## [0.70.0] - 2026-10-17

### Added

- **What's new speaks your language.** The dialog that opens after an update
  shows the release notes, and their group names, in the interface language
  you picked, in both windows. A build whose notes have no translation yet
  shows them in English.
- **Fork a session in the native window.** Right-click a card and pick
  Fork › Here to carry its conversation on in a new card right under it, in
  the same checkout, or Fork › Worktree… to take it to a new worktree along
  with your uncommitted changes. The copy is named after the original
  ("auth-refactor 2") and wears a fork mark. Claude Code, Codex and opencode
  only: the other providers only resume.
- **The native window warns when two cards run one conversation.** Resuming,
  from inside an agent's own TUI, a conversation another card already has
  open raises a warning in the bottom-right corner; Switch closes the card
  that resumed and brings up the one that had it.
- **The native window shows images.** A PNG, JPEG, GIF, WebP or BMP opens in
  the Files tab's preview over a checkerboard, with its size and dimensions,
  and a changed image in the Review shows before and after side by side. A
  PDF, or any other file with no preview, offers Open in default app and Show
  in folder instead of an error; in a pull request, a binary file links to
  itself on GitHub.
- **The native window in your language.** Every screen of the native window
  reads in Portuguese, Spanish and Chinese, and Settings › General has the
  interface language and the prompt language, as the web window has them
  under Appearance. Before you pick one, the interface follows your
  system's language. Choosing Chinese on a machine with no Chinese font
  offers to download Noto Sans SC (about 25 MB) into lich's own folder.
- **Japanese.** Both windows read in Japanese, and Japanese is a prompt
  language, so lich talks to your agents in it. The native window draws
  Japanese, Chinese and Korean each in its own region's font when one is
  installed (Noto Sans CJK, Yu Gothic, Hiragino, Malgun Gothic and the like),
  so kanji no longer take Chinese shapes, and offers to download Noto Sans JP
  or KR when none is, as it does Noto Sans SC for Chinese. The README is in
  Japanese too.
- **Korean.** Both windows read in Korean, picked in Settings › Appearance
  on the web and Settings › General in the native window, and Korean is a
  prompt language: briefings, relayed messages and notices reach your agents
  in Korean.
- **lich speaks Russian.** Pick Русский as the interface language, in the web
  window under Settings › Appearance or in the native window under
  Settings › General, and as the prompt language, so the briefing, relay
  notes and handoffs lich types into your agents read in Russian too. Counts
  follow Russian's one, few and many forms (1 файл, 2 файла, 5 файлов).
- **opencode profiles on macOS and Windows, and Cursor CLI profiles on
  Windows.** Settings › Providers in the native window lists them as it
  does on Linux. Cursor CLI on macOS and Kiro CLI on macOS and Windows still
  have none: there they keep the login in the Keychain or in a folder no
  setting can move, so every profile would share one account.

### Changed

- **Every update opens the native window.** The first launch of each release
  switches lich to the native window, falling back to the web one where it
  cannot start; switch back in Settings and lich stays on the web window until
  the next release. The first time the native window opens, it says it is
  experimental and links to a bug report.
- **A lighter status ring in the native window.** The ring around a
  session card's icon is drawn thinner, to read at the weight the web
  window gives it.

- **Roomier shortcut keys in the native window.** The key caps in the
  command palette, the shortcuts overlay and Settings › Hotkeys have more
  room around their text, which sits centred.

- **Settings in the native window opens on Global.** The gear in the top
  bar always opens Settings on Global instead of the scope you last left it
  in; a project's tab still opens its own settings from Project settings….

- **A calmer command palette in the native window.** Each session, project
  and message takes one line, with its path after the name; a worktree's
  path shows its last three parts. Sessions waiting on you come first and
  say so, and the filter tabs lose their pills for an underline. A closed
  session in History shows its branch and age on the right, and a second
  line only when a search matched its conversation, with the words marked.

### Fixed

- **A restarted session no longer reads as busy forever.** A session whose
  agent died mid-turn, or that was closed mid-turn, came back under the same
  card still listed as busy to other sessions: a task sent to it waited for a
  turn that would never end. It now starts with no state, like a new one.
- **Codex, Cursor CLI, Antigravity and Crush stop asking where you already
  answered.** A sandboxed session of any of them opens straight at its
  prompt. Cursor CLI and Antigravity no longer ask again in a worktree of a
  folder you trusted, nor Antigravity in its subfolders, and Crush no longer
  asks to initialize each new worktree. A sandboxed oh-my-pi session no
  longer opens on its setup wizard.
- **Claude Code stops asking "trust this folder?" where you already
  answered.** A folder you trusted in your main account is trusted in every
  other Claude Code profile from its next session there, and a sandboxed
  Claude Code session opens without the question at all. A session lich
  opened for you no longer sits on that screen, where Enter exits.
- **A reopened native window knows where each session went.** A session
  that had moved with `cd`, or into tmux or ssh, came back showing its
  checkout's path, branch and changes until its next `cd`; the window now
  reads where each one last was as it connects.
- **The native window writes agent prompts in your prompt language.** The
  pull request and issue handoffs and a batch of review comments were
  always typed in English.
- **A theme change during a reconnect no longer crashes the native window.**
  Switching the theme, or the system switching light and dark, while the
  window reattached to a restarted lich could paint terminals the reconnect
  had just freed and take the window down.
- **Chinese, Japanese and Korean text no longer freezes the native window on
  Linux.** A session, a Review or a pull request full of CJK text could hang
  the window for seconds, long enough for "not responding", and a zoom
  brought the freeze back.
- **The native window holds less memory.** Each session's terminal and the
  Review loaded its own copy of the fonts it falls back on, tens of megabytes
  apiece for a CJK or emoji font: six open sessions now take about half
  the memory they did. It also starts quicker on a machine with CJK fonts
  installed.
- **Reopening a session whose conversation is already open focuses that
  card.** A closed session from History, an undone close or an existing
  worktree could come back as a second card on a conversation another card
  was still running, and the two wrote into the same transcript. History
  lists such a conversation once, by its latest close, and Forget removes
  every copy of it.

## [0.69.0] - 2026-10-16

### Added

- **The native window on macOS, experimental.** Lich.app ships it beside lich
  on Apple Silicon and Intel, and Settings › Appearance › Window offers it as
  on Linux and Windows. Option types characters in its terminal, as in
  Terminal.app, so Option+letter shortcuts of an agent do not reach it. It
  has only run on GitHub's macOS machines so far: notifications are plain
  ones you cannot click, and there is no menu-bar item.
- **The file tree knows many more file types.** Java, Gradle, C and C++, C#,
  PHP, Ruby, Swift, SQL, Vue, Svelte, Terraform, Dockerfile, .gitignore and
  about thirty more now show their own icon in the file tree and search
  results, where they showed a plain file glyph.

### Fixed

- **`lich quit` closes the native window.** It stayed open showing lich as
  lost once the backend had gone; the tray's Quit and a stop signal close it
  too, while a restart after an update still keeps it.
- **The native window offers to remove a worktree when its last session closes.** The
  Closed toast gains Remove worktree beside Undo; a worktree lich did not create, or
  one with uncommitted changes, is named in a dialog before it goes.

- **The native window's terminal takes the cell under the pointer.** A click,
  a drag selection, a link and a program tracking the mouse all read the
  pointer offset by the terminal's padding, so the cell they took sat below
  and to the right of the one pointed at, by most of a cell on a scaled
  display.
- **The native window's terminal draws emoji.** A color emoji font such as
  Noto Color Emoji stores each emoji as a picture rather than an outline, and
  the terminal only drew outlines, so every emoji showed as a blank gap; they
  now draw in color, two cells wide.
- **The native window's file tree shows each file's language icon.** Every
  file drew the same plain file glyph; each now carries the icon the browser
  window gives it.
- **A pull request an agent opens shows on its card when the turn ends.** The
  badge only looked again when the branch or its last commit moved, and opening
  a pull request moves neither, so it waited for the window to lose and regain
  focus.
- **The native window opens on Windows.** It looked fonts up through
  fontconfig, which Windows does not ship, so it closed at launch and lich
  fell back to the web window. On Windows it now finds the installed fonts
  itself, Cascadia Mono or Consolas for the terminal by default, and the font
  pickers in Settings list them.
- **Switching between a light and a dark theme no longer freezes the native
  window.** A session that follows the terminal's color scheme, as Claude Code
  does, was told of the change while the window still held its terminals, so
  the window hung and closed.

## [0.68.0] - 2026-10-16

> [!IMPORTANT]
> **Everyone on Linux and Windows: lich has a native window, experimental.**
> Choose it in Settings › Appearance › Window, and the tray keeps the web window
> one click away; if it fails to start, lich opens the web window instead.

### Added

- **Choose the native window in Settings.** Settings › Appearance (web) and
  Settings › General (native) gain a Window choice, Web or Native
  (experimental); lich opens the chosen one at launch, from the tray and from
  `lich focus`, and the tray gains an item that opens the other one. Changing
  it offers to switch now, closing this window and opening the other one with
  every session still running. If the native window is missing or fails to
  start, lich opens the web window and says why. The native window ships in
  the Linux packages, the AUR package, the Windows installer and both
  archives, beside lich; macOS has no build of it yet, so the choice is not
  offered there.
- **`lich native` opens the native window.** It is built in Go on Gio, beside
  the web window, and opens on the running lich (starting one when none runs)
  after closing the web window, so your sessions stay where they are. It
  survives lich restarting after an update, shows lich in the tray, and Show
  lich brings it back after you close it.
- **The native window's terminal takes the mouse and the agent's keys.**
  Dragging selects from the clicked cell to the one under the pointer and
  copies on release, a double click takes the word and a triple click the
  line; a program that asks for the mouse, as Claude Code and vim do, gets
  clicks, drags and the wheel instead, and `Shift` selects over it; in a
  full-screen program that does not, such as `less`, the wheel moves through
  it. `Ctrl+Shift+V` (`Cmd+V` on macOS) pastes the clipboard's text, or hands
  the agent an image or file it holds; `Ctrl+V` attaches a clipboard image
  (`Alt+V` on Windows), `Shift+Enter` breaks the line and `Ctrl+Backspace`
  erases a word, as in the web window. Resizing a zsh, bash or fish session
  redraws its prompt instead of stacking copies of it: lich starts those
  shells with prompt marks (OSC 133).
- **Pull requests in the native window.** The pull request button in the top
  bar, `Ctrl+Shift+P`, or a card's or the footer's `#123` opens the repository's
  pull requests beside the one in view, filtered by text and by All, Ready,
  Drafts or Failing, open, closed or merged. A pull request shows its checks,
  mergeability and review, the files that conflict, its description and
  conversation in Markdown, its commits, and its files as the Review tab draws
  them beside a file tree, each file tickable as viewed and each review thread
  under its line. Folding a file you had scrolled into keeps the next one
  right under it, here and in the Review tab. A thread is answered or resolved
  there or in the conversation, where the pull request is commented on too. A
  selection of lines is commented for the session's batch or on the pull
  request, into a pending review sent as a comment, an approval or a change
  request. **Open in Session** reuses or creates the branch's worktree,
  **Resolve conflicts** and **Fix CI errors** hand the problem to that
  session's prompt, and **Merge** follows the base branch's rules, squashes or
  merges with the commit message as you edit it when you ask to, then offers to
  remove the merged worktree.
- **A new worktree in the native window starts from the newest of its base.**
  The **Worktree** item of the + menu (or its shortcut) opens a dialog that
  takes a name, words or a `#123` issue, the branch to start from and whether to
  bring the checkout's uncommitted changes. When that branch is behind its
  upstream, as `main` is after a few merges, lich fetches it first and starts the
  worktree from the upstream instead, saying so under the branch; a branch with
  commits not pushed, an unreachable remote or uncommitted changes brought along
  keep the local branch. Your local branch itself is left as it is. A worktree
  opened from the command line or by an agent (`open_session`) on a local base
  starts from the newer of the two the same way.
- **Claude Code profiles: more than one account, each with its full login, in
  the native window.** Open Settings › Providers › Claude Code in `lich native`
  and make a profile per account: **New profile** takes a name and the plugins
  to bring from Personal, then logs it in with Claude Code's own
  `claude auth login` in a dialog (or from a terminal card), and plan usage,
  plugins and every Claude Code feature work for it as they do for your own; the
  setup tokens a wrapper binary used to hand over carried none of that. Your
  settings, `CLAUDE.md`, agents, commands, skills and hooks stay shared across
  profiles, the plugins you pick are installed into the new one under its
  account's policy, and the lich plugin is installed there for you and follows
  Personal's: installing or updating it there updates every profile, and the
  ones logged in before they got it get it at lich's next start. A confined
  session of a profile can write to its plugins as it does to the profile. A
  project picks the profile its new sessions start in (**Profile**, in the
  Global and project scopes), a session keeps the one it was born in and its
  card names it, and **Continue in** on the card's menu moves a session's
  conversation to another logged-in account, with its five-hour usage beside
  it, and carries on in the same card. The web window does not show profiles.
- **Codex profiles: more than one login, in the native window.** Open Settings ›
  Providers › Codex in `lich native` and make a profile per account: **New
  profile** takes a name and logs it in with Codex's own `codex login`, which
  opens the browser and waits for its page on a local port, so one login at a
  time. A profile keeps its own login, its own conversations and its own
  plugins: the dialog asks which of Personal's plugins to bring, **Copy plugins
  from…** on a profile's menu brings more later, and the lich plugin is
  installed there for you and follows Personal's updates. Personal's
  `config.toml` settings (model, features, MCP servers), `AGENTS.md`, hooks,
  skills and rules are the same in all of them; a setting changed inside a
  profile goes back to Personal's at its next session, so change it in
  Personal. A project picks the profile its new Codex sessions start in, a
  session keeps the one it was born in and its card names it, and **Continue
  in** on the card's menu moves a Codex conversation to another logged-in
  account, with its five-hour usage beside it, and carries on in the same card.
  Searching a conversation, resuming it from the History tab and the context
  and cost readouts look in every profile.
- **oh-my-pi profiles: more than one login, in the native window.** Open
  Settings › Providers › oh-my-pi in `lich native` and make a profile per set
  of accounts: **New profile** takes a name and opens oh-my-pi's own
  `omp login` in a terminal card, where you pick the provider to log in to,
  since that login is an interactive picker. A profile keeps its own logins and
  its own conversations; `config.yml`, `models.yml`, MCP servers, `AGENTS.md`,
  skills, rules, commands, prompts and extensions are the same in all of them,
  and the plugins you install with `omp plugin install` are not. The row names
  the accounts logged in there. A project picks the profile its new oh-my-pi
  sessions start in, a session keeps the one it was born in and its card names
  it, and **Continue in** on the card's menu moves an oh-my-pi conversation,
  images included, to another profile and carries on in the same card.
  Searching a conversation, resuming it from the History tab and the context
  and cost readouts look in every profile.
- **opencode, Cursor CLI and Kiro CLI profiles on Linux, in the native
  window.** Open Settings › Providers › opencode, Cursor CLI or Kiro CLI in
  `lich native` and make a profile per account: **New profile** takes a name
  and opens the CLI's own login (`opencode auth login`, `cursor-agent login`,
  `kiro-cli login`) in a terminal card. None of the three has a setting of its
  own that moves its login, so a profile's sessions run with their own
  `XDG_DATA_HOME` (opencode, Kiro CLI) or `XDG_CONFIG_HOME` (Cursor CLI), a
  directory of links to yours in which only the provider's own folder is the
  profile's: `gh`, `git`, `mise` and every other tool in the session keep
  finding their state where it always was, and what a tool creates there for
  the first time during a session stays in that profile. An opencode profile
  keeps its own login and conversation history, and its sessions cannot
  continue in another profile, since opencode keeps both in one database. A
  Cursor CLI profile keeps its own login, chats and CLI settings, and
  **Continue in** moves a chat to another logged-in profile. A Kiro CLI
  profile keeps its own login; conversations are every profile's, so
  **Continue in** carries on in the other account at once. On macOS and
  Windows these three keep their logins outside the XDG directories, so they
  have no profiles there; `docs/ceilings.md` has what was measured for each
  provider.
- **See which binary of each agent lich runs, and its version.** When several
  copies of a CLI sit on your `PATH` (say a global npm install, a mise shim and
  a distro package of Codex), the first one silently drives every session,
  login and plugin install. In the native window, Settings › Providers shows
  the version beside a provider whose row has no plan reading, and a
  provider's Binary block names the file a session runs, its version, and every
  other version `PATH` holds, with a hint to pin one; the row in the list says
  "other versions on PATH". `lich doctor` warns about the same thing and names
  the setting that pins one (`provider.<id>.bin`).
- **Desktop notifications you can click, in the native window on Linux.** A
  session that needs your input or finished its turn raises a notification
  with the provider's icon and a status badge, what the session asks (or the
  last thing it said), and its project and branch. **Open** brings the window
  up on that session, even from another workspace; each session keeps one
  notification, replaced in place, and it goes away by itself once you answer
  or open the session. Any notification server works (GNOME, KDE, mako, dunst,
  swaync); one that draws buttons, like swaync, shows Open and Dismiss.
  Windows and macOS keep the plain notification for now.
- **Themes can color the code, in the native window.** A theme's new optional
  `syntax` section styles the review, diff and file views by CodeMirror
  highlighting tag, a color or a color with bold, italic, underline or
  strikethrough per tag, so a theme's code reads the way its editor does. The
  bundled themes mark a parameter's declaration in italics and give a
  language's builtins (`len`, `print`, `Math`…) the type color, in Go, Java,
  JavaScript, TypeScript, Python and Rust; a theme without the section keeps
  the default palette, and the web window ignores it. See `docs/themes.md`.
- **A theme can follow your desktop from dark to light, in the native window.**
  A theme's new optional `pair` names its variant for the other scheme, and
  with Auto light/dark on (Settings › Appearance, beside the theme list) the
  native window draws that variant while the OS asks for its scheme, then goes
  back. The bundled Light and Dark pair each other. See `docs/themes.md`.
- **`lich theme list` and `lich theme switch <theme>`**, for the script that
  changes your desktop's theme to bring lich along: the native window repaints
  at once. See `docs/cli.md`.
- **Choose the interface font and the code's font and size, in the native
  window.** Settings › Appearance has an interface font, and Settings › Editor
  an editor font and text size for the code in the Code tab, the Review tab and
  pull requests. Every font picker starts with System, the default: the
  system's sans for the interface and its monospace for the terminal and the
  code, which draws at 14px. The file names, paths and counts the interface
  sets in monospace follow the editor font, and Onest is one of the choices.
- **`lich --no-window` starts lich without opening its window.** The sessions,
  the tray and the CLI are all there; the tray's Show lich, or launching lich
  again, opens the window when you want it.
- **`lich gallery` opens the native UI kit gallery.** It shows every primitive
  of the native window in each variant and state, fully interactive, and needs
  no running lich. It is not in the release packages: build `lich-gallery`
  from `native/` and put it beside `lich`, or point `LICH_GALLERY` at it.

### Changed

- **`lich rage` packs the native window's log too.** The bug report archive now
  carries `lich-native.log` and its rotated `.old` beside `lich.log`.

### Removed

- **Project run scripts and the Run card.** The **Run** item in a checkout's
  **+** menu, the run command row in the New worktree dialog and
  `.lich/run-worktree.sh` support are gone. A Run card you already have keeps
  running its command as an ordinary terminal with an entrypoint, and the file
  in your repository is left alone; give a terminal the same entrypoint to keep
  a dev server one click away. `.lich/setup-worktree.sh` is unchanged.

### Fixed

- **Files saved in ISO-8859-1 show their accents in the code view, the Review
  tab and a pull request's files.** A Latin-1 file, common in older Java and
  XML projects, came up with `�` in place of every accented letter; lich now
  reads it as Latin-1 for display and leaves the file as it is on disk.
  Reverting one of its lines in the Review tab works too, where it used to
  answer that the file had changed, and so does undoing that revert.
- **Apps started from a lich terminal reach D-Bus and GTK again.** On
  coreutils 9.x, lich read your shell's environment with the quotes `env` adds
  when it prints to a terminal, so every session got values like
  `DBUS_SESSION_BUS_ADDRESS='unix:path=…'`, and a notification daemon or any
  GTK app launched from it failed to start. Sessions now get the values as
  your shell has them.
- **A provider you never turned on no longer opens its login.** lich read every
  provider's plan usage, switched on or not, and asking a signed-out Antigravity
  CLI opens its browser sign-in, so it popped up every few minutes. Plan usage
  is now read only for the providers enabled in Settings › Providers.
- **A lich plugin installed only for one Claude Code project no longer shows
  as installed.** Settings and the install and update checks counted a copy
  that loads only inside a single project as the plugin being there for every
  session, so lich never offered to install it. Only the user-wide install
  counts now.
- **Cursor CLI's plan usage and sandboxed sessions find your login.** Without
  `XDG_CONFIG_HOME` set, lich looked for Cursor CLI's login in `~/.cursor`, but
  the CLI keeps it in `~/.config/cursor` on Linux (`%APPDATA%\Cursor` on
  Windows), so the plan gauge showed Cursor as signed out and a sandboxed Cursor
  session opened at the login prompt.

## [0.67.0] - 2026-10-10

### Added

- **A split can show sessions from different projects side by side.** Show
  another session beside this one (Ctrl+Shift+G, or the + on a pane's header)
  opens a list of the sessions of every open project to pick from, and in the
  command palette Alt+Enter on a session does the same in one step. Clicking
  the pane of another project's session switches to that project and keeps the
  split on screen.
- **`lich quit` ends lich and every session in it.** It is the way out now that
  closing the window no longer is, and it returns once lich is gone, so a
  script can start it again right after.
- **Quit lich from the window.** Type `>` in the command palette and pick Quit
  lich; it names the sessions in the middle of a turn before ending them. It
  has no shortcut by default; give it one in Settings › Hotkeys.

### Changed

- **Show another session beside this one asks which session** instead of
  taking the next card in the sidebar.
- **Closing the window can keep your sessions running.** With a session
  running, lich asks whether to keep going in the background or quit; kept
  running, every agent and terminal goes on working, and launching lich again
  opens a window on them, scrollback included. Tick "Don't ask again", or pick
  the answer in Settings › Appearance › When the window closes. With nothing
  running, closing the window quits as before. Restarting for an update still
  ends every session.
- **A tray icon while lich runs** (Linux and Windows): Show lich brings the
  window back, the menu counts the sessions running, and Quit lich ends it.
- **lich opens where you left it.** A new window, whether reopened on a lich
  that kept running or opened by a fresh launch, lands on the project screen
  it was on when the window closed instead of Home.
- **The Homebrew tap moved to `lichdotdev/tap`.** New installs run
  `brew install --cask lichdotdev/tap/lich`. An install from `omartelo/tap`
  upgrades after `brew tap lichdotdev/tap`: the old tap points Homebrew at the
  new one, but Homebrew does not add it on its own.

### Fixed

- **Window flags survive a restart and an update.** lich launched with
  `lich -- <chromium flags>` (`--ozone-platform=x11` for a driver that needs
  it) now relaunches with them; the restarted window used to open without.
- **Launching lich from a terminal inside lich after an update shows the
  running window.** Sessions of an updated lich used to carry a restart marker
  that made the launch die on the busy port instead.

## [0.66.0] - 2026-10-10

### Added

- **A long paste can land as text you can edit, in Claude Code, opencode and
  Kiro CLI.** Turn on Unfold long pastes in Settings › Providers and a paste
  the agent would fold into a placeholder (`[Pasted text #1 +32 lines]`,
  `[Pasted ~32 lines]`, `32 lines ▸`) arrives as the full text instead. Off by
  default.
- **Update all in Settings › Updates** updates the lich plugin in every CLI
  that is behind, one click instead of one per CLI.
- **`lich focus <session>` brings the lich window up with that session's card
  open**, as if you had clicked it. It is what an editor plugin calls to take
  you from a "finished its turn" notice straight to the session.

### Changed

- **The language settings open Settings › Appearance**, above the theme, where
  someone who can't read the current language finds them first.
- **Renaming a folder onto a name the project already has says it merges
  them.** The two folders become one set of sessions; the rename field now
  says so before you confirm, as New folder does, instead of merging silently.

### Fixed

- **Upgrading lich while it runs no longer breaks the `lich` commands and
  the MCP tools sessions use.** After a package manager installed a lich whose
  `lich open` had a new option, opening a session was refused with "want 8
  arguments, got 9" until you restarted lich, and every other command would
  break the same way the day it grew an option. They now accept options from
  a newer or an older lich. It holds from the upgrade after this one on: this
  release itself still needs one restart.
- **History search shows the line it matched for a word written with accents
  or in capitals.** Searching `índice` for a conversation that says `Índice`,
  or `decision` for one that says `decisión`, listed the session with no line
  under it.
- **The hands-on time on a session card is written in the interface language.**
  It read `1h12m` in every language; it now reads `1 h 12 min` in Portuguese,
  `1h12min` in Spanish and `1小时12分钟` in Chinese, and stays `1h12m` in English.
- **A card's pull request chip opens that card's pull request.** In a folder
  or a wall holding cards from different worktrees, clicking the `#N` chip, or
  Pull request in the card's menu, opened the pull request of whichever card
  in the group was active instead, and the Pull request card it left in the
  folder showed the project root's pull request.
- **Claude Code, opencode, oh-my-pi and Cursor CLI follow lich's light or dark
  theme when you switch it.** A session kept the look it picked at start, so
  switching lich to light left Claude Code (under its *Auto (match terminal)*
  theme) drawing dark-theme diffs, dark green and red bands with white text, on
  a light terminal. lich now tells the terminal apps that ask (mode 2031) and
  they repaint in the new look.
- **The Pull requests screen no longer reopens on a pull request that is no
  longer in its list.** Merge the one you were reading, come back later, and
  the screen showed it again beside "No open pull requests". It now reopens on
  the last one only while the list still has it.

## [0.65.0] - 2026-10-10

> [!IMPORTANT]
> **Everyone: lich now speaks Português, Español and 简体中文 as well as English.**
> Pick the language of lich's screens and, separately, the one your agents hear,
> in Settings › Appearance.

### Added

- **`lich insert` pastes text at a session's prompt without sending it.** Give
  it a project directory and it finds the session running there; give it a
  session and it goes there. The person at that session reads what landed,
  writes around it and presses Enter themselves — a half-written line is added
  to, not waited out. It is what an editor plugin calls to hand over a
  selection or a file. `lich sessions --json` and `whoami --json` now also carry
  each session's `path` and `projectPath`, and `send --project` now takes a
  directory, as `lich --help` already said it did.
- **lich speaks four languages, and your agents can hear a different one.**
  Settings › Appearance now has an *Interface language* for lich's own screens
  and a separate *Prompt language* for the text lich hands your agents (relayed
  tasks, results-ready notices, subagent reports, merge and late-prompt
  notices, the `lich` CLI and MCP results, the briefing at spawn), so you can
  read lich in one language and talk to your agents in another. Both offer
  English, Português (Brasil), Español and 简体中文; the interface starts in your
  browser's language. A session started after you change the prompt language
  gets it everywhere; one already open gets it in relayed messages only. The
  text lich-plugin's mods add for the agent follows it too, from lich-plugin
  0.20.
- **A session card offers to open a pull request.** Hover a card whose branch
  has none yet and a PR button shows where the PR number would be; clicking it
  types the request to open one at that session's prompt, ready to send.

- **Jump to the next session waiting on you.** Ctrl+Shift+Y (⌘⇧Y on macOS)
  focuses the next session in the sidebar that is blocked on your input,
  wrapping past the end of the list, and can be rebound in Settings. Claude
  Code, Codex and opencode sessions report waiting; the other providers never
  do, so the shortcut skips them.

- **Run any shortcut from the command palette.** Type `>` in the palette
  (Ctrl+K, ⌘K on macOS) to list every keyboard shortcut action with the chord
  it is bound to, and press Enter to run one. Actions left Unassigned in
  Settings › Hotkeys are listed too, so they can be run without binding a key.

### Changed

- **Every button's hover hint is the app's own tooltip.** The tab bar,
  sidebar, footer readouts, shortcut settings and pull request actions showed
  the browser's plain title box, which ignored the theme and took a second to
  appear; they now match the rest of the window.

- **macOS is no longer experimental.** The Homebrew cask has held up in real
  use on Apple Silicon and Intel, so the README, the install guide, the site
  and the cask list macOS beside Linux and Windows as supported.

- **Driving, asking and subagent cards are marked experimental.** `lich control`,
  `lich ask`, `lich open --subagent` and the MCP tools `control_session` and
  `ask_session` rest on Claude Code internals it does not document, so they may
  change or stop working in a minor or patch release. The stability promise
  gains an experimental tier that lists them, and `lich help`, docs/cli.md and
  the tool descriptions now say so.

### Fixed

- **A folded block left on its own shows its sessions again.** Fold a block,
  close every other one, and the sidebar drew the survivor with no header and
  its cards hidden, with nothing left to unfold it. A lone block now draws open,
  and its fold comes back once another block appears.

- **Session shortcuts only land on cards the sidebar shows.** Next session,
  previous session and next waiting session used to focus cards inside a folded
  block or left out by the sidebar's search and state filter. They now step over
  both, walking the cards in the order the sidebar draws them.

- **Crush and Kiro CLI cards report everything again with lich-plugin 0.20.**
  A Crush card never learned its conversation, so resuming it started a new
  one; a Kiro card showed each tool without its detail line, such as the
  command a shell call ran. lich now installs the two files those reports read.

- **A terminal opened from a session in the project's own directory joins that
  session's group in the sidebar.** The terminal shortcut, and an agent opening
  a session on the branch the project already has checked out, used to start a
  second group for the same directory, and closing that session offered to
  remove the project as if it were a worktree.
- **The session sidebar no longer clips its own header at its narrowest.**
  Dragged all the way in, the collapse button slid under the terminal; the
  minimum width now fits New Session, the filter and the collapse button.
- **An agent CLI your agent runs as a tool no longer speaks for its session.**
  A `claude -p` or `cursor-agent -p` started inside a session used to report as
  that session: its exit could mark the card idle and close the errands handed
  to it as unanswered, and its start could take over the conversation the card
  resumes. lich now tells them apart by conversation id, and `/clear` still
  moves the card to the new conversation. Needs lich-plugin 0.20 for the state
  reports; the start is guarded with any release.

- **A session waiting on a subagent of its own is no longer reported as done
  without an answer.** A worker handed a task with a ticket that started its own
  subagent and ended its turn to wait for it had its task closed as unanswered;
  the task now stays open until the turn that subagent's report starts.

- **A Claude Code subagent closed from its card now tells the session that
  asked for it.** The asking session used to keep waiting on a task that was
  gone; it now hears the task stopped, as it does when a worker is closed by
  another session. Stopping your own subagent with TaskStop still ends it
  quietly. `wait_for_answer` and `lich wait` also name a stopped task when they
  collect it, instead of returning nothing.

- **A subagent whose last turn ends with nothing to say no longer leaves its
  asker waiting.** When the worker's last turn ends blank, the asker hears the
  task went unanswered, instead of a task that stays open for as long as the
  worker runs. Needs a lich-plugin release that reports
  it.

- **A Cursor CLI card now shows its turns.** It spins while the agent works,
  rings when the turn ends, keeps the machine awake, records the Review tab's
  last turn and shows up under Running. A task handed to a Cursor session
  reports back "unanswered" as soon as that turn ends without a reply, instead
  of waiting for the deadline. Stopping a turn with Esc rings once.

- **A task nobody answers within the hour now says it expired.** `lich wait
  <ticket>` and `wait_for_answer` with that ticket answered "unknown ticket",
  the same as for a ticket that never existed; they now report `expired`
  (exit 3), for private results too. A subagent worker whose own task expires
  is told so and goes on to report back, instead of keeping its report until
  something else woke it.

- **A file you ticked as Viewed in a pull request stays folded when you come
  back to it.** Leaving the pull request and opening it again showed the tick
  but opened the file.

## [0.64.0] - 2026-10-09

### Added

- **A session can find out its own name.** `lich whoami` prints the session the
  command runs in, with its label and lich id, which `lich sessions` leaves out.
  Every command and tool that takes a session (`send`, `close`, `rename`,
  `control`, `ask`, `file`) now also accepts that id in place of the label.
- **Each notification under the bell has an X that dismisses it.** Clearing
  one used to mean opening its session; a finished turn you dismiss also counts
  as read.

### Changed

- **Hovering a project tab shows a tooltip with the project's name and full
  path.** It replaces the browser's plain title box and matches the tooltip on
  a session card.

### Fixed

- **The comment box on a diff shows its text cursor, and keeps it after your
  text.** On a dark theme the cursor was painted black and could not be
  seen, and every change the agent made to the file sent it back to the start of
  the comment.
- **The footer's buttons sit as close together as the rest of the window's.**
  They were three times further apart than the buttons in the tab bar and the
  dock.

## [0.63.0] - 2026-10-09

### Added

- **A Claude Code card says when its conversation is being compacted.** A
  `/compact` or an automatic compaction shows "Compacting…" under the session's
  name with a spinner, instead of the finished turn's check or a spinner that
  names nothing. Needs the next lich-plugin release.
- **A subagent card can open subagent cards of its own.** A Claude Code worker
  that splits its task now opens each part as a card too, filed beside it, and
  reports back once those parts are done. One level of that is allowed: a card
  opened by a card keeps its own subagents inside Claude Code, and is told so
  when it starts. Needs lich-plugin 0.19.0 or later; with an older plugin a
  worker's subagents stay inside Claude Code as before.
- **Merging a pull request in lich tells the agents working on its branch.**
  Every agent session open in the merged branch's checkout gets a short notice
  that the pull request was merged, so its notes stop saying the work is still
  waiting. Removing that worktree from the merge toast now asks first when one
  of its sessions is still mid-turn.

### Changed

- **lich's window runs Chromium 154.** The embedded Chromium (CEF) moved
  from 150 to 154, and with it the window's title bar, icon, remembered
  placement and keyboard handling are kurogane's own now rather than lich's
  patches on it. On Linux, maximizing, closing and reopening the window puts
  it back where it was and how it was, as before.
- **Search the terminal font list by name.** Settings › Appearance › Terminal
  font opens with a search field: type part of a name to narrow fontconfig's
  list, then pick with the arrow keys and Enter. Long family names no longer
  run under the checkmark.

### Fixed

- **A subagent card reports back only once the work it handed off is back.** A
  Claude Code worker that handed part of its task to another session used to
  report "handed it off" as its result the moment its turn ended, and closed
  before the other session answered. Its report now waits for that answer, and
  for a result that reached it mid-turn, and the worker stays open until then.
  If the session it handed work to is closed first, the worker is told so
  instead of waiting forever.
- **Dragging a footer item in Settings keeps its shape.** The chip under the pointer
  stays on one line at its own size instead of wrapping into a taller, narrower block.
- **The window stops acting like a browser.** Hovering a project tab or a link no
  longer pops up its address, session token included, in the bottom-left corner;
  Alt+Left and the mouse back button no longer walk back through the screens you
  visited; and Ctrl+F outside a session and Ctrl+P no longer open Chromium's find
  bar and print preview.
- **A dark theme opens dark.** Launching lich or reloading the window no longer
  flashes the light theme first, custom themes included.
- **The interface no longer selects like a web page.** Ctrl+A and stray drags no
  longer highlight the whole interface (paths, errors and PR text stay selectable),
  text fields offer Cut, Copy and Paste on right-click, selected text offers Copy,
  and images and links can't be dragged out of the window.

## [0.62.1] - 2026-10-08

### Fixed

- **Work handed to a new Claude Code or Cursor CLI session no longer answers its
  trust question.** In a fresh worktree both first ask whether to trust the
  folder, and a task sent then (from `lich open --prompt`, another agent, a
  scheduled prompt, an issue or pull request handed over) used to land on that
  question and quit the session. lich now waits until the agent itself reports
  it is at its prompt, so the task arrives once you have answered the question
  on its card. oh-my-pi and Kiro CLI get the same wait. Codex, Antigravity, Crush
  and opencode still can't tell lich when they are ready, so text sent to their
  first start in a worktree can still be lost to a question.

## [0.62.0] - 2026-10-08

### Added

- **Resume conversations you started outside lich.** The palette's History tab
  has an **Outside lich** group under the closed sessions: every conversation
  Claude Code, Codex, Antigravity, opencode, oh-my-pi, Crush, Cursor CLI or Kiro
  CLI kept on disk from a run in one of your projects or its worktrees, newest
  first, searchable by title, project and path. Enter opens it as a session of
  that project and resumes it, the same way a closed session comes back.
  Headless runs and sub-agents are left out, and so is a session lich opened and
  you closed for good.

- **Take uncommitted work into a new worktree.** When the project's checkout has
  changes it has not committed, the **+** dialog lists it as a base of its own,
  `<branch> · working tree`. Pick it and the new worktree starts on the same
  commit with those changes copied in, untracked files included. The checkout
  you took them from keeps its copy.

- **Diffs can hide changes that only moved whitespace.** A new button in the
  Review dock and in a pull request's Files changed tab folds re-indented blocks
  into unchanged lines, and a file that only changed whitespace says so instead
  of showing a diff. A block that mixes a real change with re-indentation stays
  whole, so a revert never puts back one line without its neighbours. The choice
  is remembered and applies to every diff.

- **The Code tab searches inside files.** Flip the box over the file tree from
  Name to Text and it finds the lines holding what you typed, across the files
  the tree lists, grouped by file. A hit opens the preview on its line, already
  selected, so it is one right-click from the session. Binaries are skipped,
  and so are files over 1 MB, which the list counts under it. "Search in files"
  in Settings › Hotkeys opens it from anywhere; it has no key until you give it
  one.

- **Filter the sidebar by state.** The sidebar's search now has chips under the
  field: **Waiting**, **Running**, **Unread** and **Idle**, each with a count. Pick
  one or several to see only those sessions, alone or together with the text you
  typed; **All** clears them. The session on screen always stays in the list.
  Crush and Cursor CLI sessions always count as Idle, and only Claude Code, Codex
  and opencode sessions can be Waiting.

- **See images and PDFs in Review and Code.** A changed image in the Review tab
  shows Before and After side by side, with each side's dimensions and size; an
  added or deleted one shows the side it has. A changed PDF opens in Chromium's
  own viewer, with a Before / After switch. Clicking an image or PDF in the Code
  tab previews it instead of refusing it as binary. PNG, JPEG, GIF, WebP, AVIF,
  BMP, ICO and PDF up to 20 MB per side; the Pulls screen still says "Binary
  file".

- **A turn your plan's usage limit stopped picks up again once the limit
  resets.** On Claude Code and Codex, the card says which limit stopped the
  session and when it lifts, and lich types a prompt asking the agent to
  continue two minutes after the reset. Any turn that starts before then, yours
  or the provider's own, cancels it, and so does **Scheduled…** › **Cancel it**
  in the card's menu. Nothing is parked for a limit that resets more than a day
  out. Claude Code needs the lich-plugin release that reports `StopFailure`.

- **Plan usage for Antigravity, Cursor CLI and OpenCode Go.** The footer gauge and
  each provider's Settings section now show how much of the plan is left for
  three more providers: Antigravity's weekly pools, read by asking `agy` itself
  (1.1.11 or newer); Cursor CLI's monthly allowance, from the login
  `cursor-agent login` wrote; and an OpenCode Go subscription's 5-hour, weekly
  and monthly windows, from the key `opencode auth login` stored for it.
- **Hand a branch's pull request to its agent.** On a branch with no pull request,
  the Pulls screen offers **Create with agent**: it puts a prompt in the branch's session
  asking the agent to push the branch and open the pull request with
  `gh pr create`, title and body written from its own commits. Nothing is sent until
  you press Enter. The old button, now **Open on GitHub**, still opens GitHub's form.
- **Agents can color folders.** `lich color-folder Auth teal` paints every card in a
  sidebar folder, as the folder's **Color** menu does, and `''` hands them back to the
  theme. The same move is the MCP tool `color_folder`, and the cards change live.

### Changed

- **A Claude Code session that starts subagents sits in their folder.** The session
  that asked for them used to stay outside the folder its workers were filed in; now
  it moves in with them. A session you had already filed in a folder stays there, and
  its subagents join it.

- **The window is laid out as islands.** The session sidebar, the terminals and
  the side panel are rounded panels floating on a darker ground, separated by a
  gap instead of a line; the tab bar and the footer sit on that ground. Custom
  themes get it without changes: the ground is derived from the theme's own
  background.

- **Collapsing and expanding the sidebar animates.** Each session's icon slides
  between the rail and its card, and the terminals follow the sidebar's edge.

### Fixed

- **Dragging a session card in a worktree keeps the card its own size.** The
  worktree's long path no longer stretches the cards wider than the sidebar and
  pushes the rest of the list sideways while the drag is in flight.

- **A Codex card no longer spins forever after a usage limit ends its turn.**
  Codex reports no end for that turn, so lich now reads it off the session's own
  record.

## [0.61.0] - 2026-10-07

### Added

- **A Claude Code session's status line names the errands it is part of.** With
  lich-plugin 0.18.0, the line under the prompt says who the session owes an
  answer, how many tasks it handed to other sessions are still running, and how
  many answers wait to be collected. Reading it never collects anything: the
  answer stays for the agent's own `wait_for_answer`.

## [0.60.0] - 2026-10-05

### Added

- **`lich sessions --json` and `list_sessions` name each session's lich id.** A new
  `id` field, appended last, carries the `LICH_SESSION_ID` of that session, so a
  script or plugin holding a recorded id can find its card.

- **Color a session card.** Right-click a card and pick one of eight colors under
  **Color**; the card takes a light tint that fills in further when it is selected.
  A folder's **⋯** menu has the same **Color** item and paints every card in it.
  **Theme** hands a card back to the theme's own look.

### Changed

- **A Claude Code subagent answers the way a native one does.** Its card is
  handed the task alone, with no ticket or reply instructions, and its last
  message is the report the asking session gets. A worker that hands work to
  the background reports once that work is done, not before. Needs lich-plugin
  0.17.0.

### Fixed

- **Stopping a Claude Code subagent no longer sends a stray note back.** Closing
  its card, with TaskStop or `lich close`, used to leave the asking session a
  "has its result ready" note pointing at a card that was gone; the task now
  just ends.

## [0.59.0] - 2026-10-05

### Changed

- **A Claude Code subagent's report arrives the way Claude Code's own does.**
  The asking session shows one dim `● lich session "docs" finished` line instead
  of a prompt from the plugin, and the agent still reads the whole report and
  carries on with it. The note that a worker is waiting on a permission arrives
  the same way. Needs lich-plugin 0.16.0.

## [0.58.0] - 2026-10-05

> [!IMPORTANT]
> **For Claude Code users: lich can now drive, ask and read a running session, and its subagents run as lich sessions.**
> `lich control`, `lich ask` and the footer's own measured cost and context work on a live Claude Code session, and a general-purpose subagent opens a card you can watch and steer. Needs lich-plugin 0.15.0 and Claude Code 2.1.280 or newer.

### Added

- **A Claude Code subagent runs as a lich session you can watch and steer.** A
  general-purpose subagent the agent starts opens its own card in the asking
  session's checkout (or on a worktree of its own when the agent asks for
  isolation), filed in a folder named after the asking session, in the
  background like a native one. Its full report comes back to the asking
  session when it is done, however long it runs, and the asking session hears
  when the worker is waiting on a permission in its card. Explore, Plan and
  other agent types stay inside Claude Code, and lich tells Claude Code to fan
  work out this way rather than opening sessions itself. Turn it off in Settings
  › Providers › Claude Code › Subagents as lich sessions. Needs Claude Code
  2.1.280 or newer and lich-plugin 0.15.0.
- **A running Claude Code session can be driven from outside its terminal.**
  `lich control auth-fix prompt "run the tests again"`, or `control_session` from
  an agent, types a prompt into it, stops its turn, sets the model or effort its
  next requests use, or runs one of its slash commands, such as `/compact`. It
  waits for the session to confirm and says so when the command is still on its
  way. The model and effort apply to that session only: `/model` and `/effort`
  are refused because Claude Code saves them as your default for every new
  session. Needs Claude Code 2.1.280 or newer and lich-plugin 0.15.0.
- **You can ask a running Claude Code session a question without stopping it.**
  `lich ask auth-fix what are you working on`, or `ask_session` from an agent,
  prints its answer in seconds while its turn goes on, and neither the question
  nor the answer lands in its conversation. It answers from what the
  conversation held at its last finished reply, so not from the step it is on
  right now. Same requirements as `lich control`.
- **A Claude Code session's footer shows the figures Claude Code measured itself.**
  The cost is the one `/cost` totals, which counts requests no transcript
  records, the context ring is drawn against the model's real window rather than
  one guessed from its name, and a session logged in with a long-lived token
  (`claude setup-token`) fills the plan gauge without lich spending a request on
  the plan to measure it. Needs Claude Code 2.1.280 or newer and lich-plugin
  0.15.0; without them the footer reads as before.

### Changed

- **Messages from other sessions no longer type themselves into a Claude Code
  session.** A task sent with `lich send` or `send_to_session`, the note that
  results are ready and a scheduled prompt reach a Claude Code session running
  the lich-plugin mod as a message from the plugin, so what you were typing at
  its prompt stays yours, and the message no longer waits for you to stop
  typing. Other providers, and Claude Code without the mod, are
  typed at as before. Needs Claude Code 2.1.280 or newer and lich-plugin 0.14.0.
- **A Claude Code subagent's card closes once it hands its report back,** the
  way a native subagent ends with its result, when it worked in the asking
  session's checkout. One on a worktree of its own stays open with its work, as
  does one you pinned or stopped with Esc. A closed one is in the history and
  resumes from there. With lich-plugin 0.15.0, Claude Code's own status line
  shows how many lich workers the session is waiting on, and its `TaskStop`
  stops a worker as it stops a native subagent.

### Fixed

- **`lich cost` labels the cost a Claude Code session measured itself as
  `reported`.** It was counted as `priced`, lich's own arithmetic, though the
  figure is Claude Code's.

## [0.57.0] - 2026-10-03

### Changed

- **Right-clicking in lich's own window opens a menu that fits the app.** A
  text field offers Undo, Redo, Cut, Copy, Paste, Paste as plain text and
  Select all, and outside one no menu opens: the browser's own menu, with its
  Back, Reload, Save as and Inspect, is gone. Ctrl+Shift+I still opens
  DevTools.

## [0.56.0] - 2026-10-03

### Added

- **Claude Code sessions can start in ultracode.** Turn it on for every Claude Code
  session in Settings › Providers › Claude Code, or for one: `lich open --ultracode`
  and `open_session` with `ultracode` open a session with ultracode on at whatever
  effort it runs. It stays on when the session restarts or resumes, which Claude Code
  on its own forgets.
- **Subagents and workflow steps can delegate privately.** Everything an agent's
  subagents send reaches lich as the session itself, so one step could take another's
  result and every result was announced at the session's prompt. `private` on
  `send_to_session` and `open_session`, or `--private` on `lich send` and `lich open`,
  keeps a result to its ticket: no note at the prompt, no count on the card, and only a
  wait on that ticket returns it.

### Fixed

- **A result is never lost or delivered twice when it lands mid-wait.** Waiting on a
  ticket at the moment its answer arrived could report `unknown ticket` for an errand
  that had just been answered, or hand the answer over and still announce it as
  waiting in the inbox. Both now hand the answer over exactly once.
- **An answer sent after the worker's turn ended still arrives.** A worker that runs its
  task in the background ends its turn before the work is done, and the errand was
  closed as unanswered right then, so its answer was refused as an unknown ticket and
  lost. For an hour after, the answer is now filed and announced like any other result.
- **A ticket you are waiting on no longer expires under you.** A wait that outlasted the
  ticket's hour was told the errand was still open while the ticket was already gone,
  and the next wait on it failed. The hour now runs from the last time anyone waited.
- **An answer that names no ticket is no longer pinned on a message still being typed
  in.** A reply sent while another task was mid-paste, its Enter not sent yet, was taken
  as the answer to that task.

## [0.55.0] - 2026-09-29

### Added

- **Agents can file sessions into folders.** The sidebar's folders were something only
  you could arrange; now an agent can too. `lich open --folder Auth` opens a session
  straight into a folder, `lich file auth-fix Auth` moves one there (`''` takes it out),
  `lich folders` lists them and `lich rename-folder Auth Login` renames one or, with an
  empty name, takes it apart. The same moves are MCP tools (`open_session` with `folder`,
  `file_session`, `list_folders`, `rename_folder`), so an agent fanning work out can keep
  its workers together under one folder on your screen, and the cards move live.

### Fixed

- **A worktree named like a branch gets one folder, not a folder per slash.** A worktree
  called `epic/front` was created as `front` inside a folder `epic` under
  `~/.local/share/lich/worktrees/<project>/`, and a leftover there refused a new
  `epic/front` with "a worktree named epic/front already exists" while the picker had no
  such worktree to reopen. New worktrees now live in one folder, `epic-front`, and a path
  that is in the way is named in the refusal. Worktrees created before keep their paths.

## [0.54.0] - 2026-09-23

### Added

- **A folder in the Files tab says what changed inside it.** A folder now carries the
  `+/-` sum of every changed file beneath it, open or closed, so the tree shows where the
  diff is without opening folder after folder. A file deleted from disk is not in the tree,
  so its removed lines count in the Review tab but not in any folder.

- **Intel Macs get lich's own window.** `Lich.app` for Intel now ships the same embedded
  Chromium the Apple Silicon bundle does, so lich opens in its own window with its own
  Dock icon instead of as a tab in the default browser. It is built and run end to end on
  an Intel runner; nobody on the project has an Intel Mac, so if the window does not come
  up for you, open an issue; the browser tab still works meanwhile.

- **Open a session straight into a folder.** A folder's header has a + of its own: it
  opens the session in one of the checkouts the folder's cards live in, asking which when
  there is more than one, and the new card lands in the folder rather than under its
  checkout for you to move.

- **Drag a card onto a folder to file it.** Carry a session card to a folder's header and
  let go, folded or open. Dropping a filed card on its own checkout's header takes it back
  out, and the headers that cannot take the card dim while you carry it. Filing from the
  card's menu still works, and is the keyboard's way to do it.

### Changed

- **A session card opens and closes instead of appearing and vanishing.** A new card grows
  into place, a closed one shrinks out of it, and the cards under it move in the same breath
  rather than jumping, whichever way the session was opened or closed. The cards a project
  opens with are drawn straight away, and a machine set to reduce motion gets none of it.

## [0.53.1] - 2026-09-19

> [!IMPORTANT]
> **If 0.53.0 opened on an empty workspace, this release brings it back.** The
> folders 0.53.0 added never reached a workspace that already existed, so lich
> listed no projects and opening one did nothing. Nothing was lost: install this
> release and every project and session is there again.

### Fixed

- **The workspace 0.53.0 opened empty.** The column behind session folders was added in the
  step a workspace only runs the first time it is created, so it reached none that already
  existed and every session read failed: no projects listed, and opening one did nothing. It
  is its own upgrade step now, applied on the next launch, and a workspace 0.53.0 created is
  left as it is.

## [0.53.0] - 2026-09-19

> [!IMPORTANT]
> **If your sidebar holds more cards than a screen does, start here.** A card's
> menu now files it under a folder you name, and the sidebar draws that folder as
> its own block, gathering cards from every worktree at once.

> [!WARNING]
> **If you keep an older lich to fall back on, read this one.** This release is
> the first to upgrade the workspace database, so 0.52.0 and earlier no longer
> open it: they name both schema versions and ask you to reinstall the newer
> lich. Nothing in the workspace is lost, and the newer lich opens it as usual.

### Added

- **Group sessions into folders you name.** A card's menu files it under a
  folder — "Design system", "Apps" — and the sidebar draws that folder as its
  own block, above the ones it groups by checkout. A folder gathers cards from
  any worktree, which is the point: it groups by what you are working on rather
  than where the files are. Fold it and it says how many sessions it holds, with
  a dot when one of them is waiting on you or finished a turn you have not read;
  a checkout's header can send its whole list into a folder at once; renaming or
  ungrouping one leaves every session open. Filing survives a restart, and a
  session you close and resume comes back into its folder.

- **A folded block says when something in it needs you.** Any collapsed block —
  a folder, a worktree, a split — now carries an amber dot while one of its
  sessions is waiting on you, and an emerald one while a finished turn is
  unread. Folding a block no longer hides that its cards have news.

- **Open a session at a chosen reasoning effort.** `lich open --effort high`,
  and the `effort` argument of the `open_session` tool, start the new session
  at that level, spelled the way its provider spells it. Claude Code, Codex,
  Antigravity, oh-my-pi and Kiro CLI take it; on Cursor CLI the effort is part
  of the model name, and opencode and Crush have no way to be told one at start.

- **An orchestrating agent can check for results without waiting.**
  `wait_for_answer` takes `no_wait`, and `lich wait` takes `--no-wait`: both
  return at once with whatever results are ready and which sessions are still
  working. Agents are told to take that look before handing out more work,
  after a long validation and before their final summary, instead of only when
  a `[lich]` note arrives.

- **Fork a session from where it is now, not from its last commit.** The fork
  dialog opens on a new base row — the session's own branch plus everything it
  has not committed — so two takes on the same half-finished work can run side
  by side. The branch itself is still right below it, for a fork that starts at
  the last commit. Files git ignores are not carried from the session you
  forked: a new worktree gets its `.env` files from the main checkout and the
  rest from the setup script, the way it always has.

- **The review chip says whether it is waiting on you.** A pull request whose
  review asked for changes now reads "Changes requested · 2 of 3 threads
  unresolved" while work is still open, and "Changes requested · all threads
  resolved" once there is none: amber, the tone the row already uses for a
  wait. Clicking it opens the Conversation tab.

- **Dismiss a review without leaving lich.** A submitted review in the
  Conversation tab carries a Dismiss button; GitHub requires a reason and
  records it on the pull request, so the box asks for one. Resolving threads
  never clears a "changes requested" verdict on its own; this is what does.

### Changed

- **Status colors are readable on the light theme, and themes can set them.**
  The green, amber and red that mark passed, waiting and critical were one
  value for both themes, picked for the dark card: on the light one they
  measured 2.0 to 2.3:1 where small text wants 4.5:1. They are now the
  `tone-pass`, `tone-wait` and `destructive` theme tokens, darker on light and
  unchanged on dark. A theme already installed that sets neither of the first
  two keeps working and takes lich's values for them. A theme file you import,
  or a pack lich installs from git, is validated whole and has to carry them:
  a theme published before this release needs the two tokens added to its file
  before it will install or update.

### Fixed

- **Line numbers stay readable when a diff is scrolled sideways.** The number
  column keeps its place as a diff scrolls, but it was see-through, so the code
  passing behind it ran straight over the numbers. It is now opaque. The narrow
  columns of a side-by-side diff hit this the hardest.

- **Resuming a session no longer undoes a model you picked inside it.** A
  session opened with `lich open --model` was put back on that model every time
  it was resumed, even after `/model` switched it. Resumes and forks now carry
  on with whatever the conversation was using; a session started fresh still
  gets the model it was opened with.

- **Interrupting a wait for results no longer loses the next one.** Pressing
  Esc while an agent was in `wait_for_answer` or `send_to_session`, or killing
  `lich wait` with Ctrl-C, left the wait running where nobody could read it:
  the next result went to it, no `[lich]` note arrived, and the answer was gone.
  It now stays waiting to be collected and the note arrives as usual. oh-my-pi
  does not tell lich a tool call was interrupted, so there a result landing in
  the rest of that wait, at most 90 seconds, is still lost.

## [0.52.0] - 2026-09-17

### Added

- **Restored cards can resume without asking.** Each provider's screen in
  Settings › Providers has a Restored sessions choice: Ask, as before, Resume or
  Start new. The resume prompt also offers "Always do this for …", which stores
  the same choice. A conversation that is no longer there still opens empty.

- **Diffs can be drawn side by side.** Settings › Version Control has a Diff
  layout choice: Unified, as before, or Side-by-side, with HEAD on the left and
  your changes on the right. It applies to the Review tab and to pull requests,
  and a panel too narrow for two columns shows unified until it is widened.

- **Revert a single change without discarding the whole file.** Point at a
  change in the Review tab and click Revert, or select lines and pick Revert
  from the right-click menu. Staged changes are reverted in the index too, and
  the toast that confirms it offers Undo.

### Fixed

- **Right-click in a terminal app that uses the mouse shows only that app's
  menu.** File managers and other mouse-driven terminal apps got the browser's
  Undo/Copy/Paste menu drawn on top of their own. A plain shell prompt still
  offers Copy and Paste on right-click.

- **Cmd shortcuts work in the macOS window.** Cmd+C, Cmd+V, Cmd+X, Cmd+A,
  Cmd+Z and Cmd+Q did nothing. Cmd+V on a screenshot also attaches it in
  Claude Code, the way Ctrl+V does.

- **Opening lich from the macOS Dock finds your agents again.** lich reads your
  shell's PATH at launch, and it stopped reading too early whenever the shell
  was slow to print it, for example while macOS was asking for access to a
  folder on that PATH. Agents installed outside the system folders then showed
  as not found.

## [0.51.0] - 2026-09-13

> [!WARNING]
> **Scripts and packagers: two things changed shape.** Release assets are
> complete packages now, with no bare `lich` binary on any OS, and `lich send`
> and `lich wait` exit 2 or 3 when no answer came back.

### Added

- **The window reopens the way you left it.** Its size and maximized state come
  back at the next launch, and so does its position on X11, Windows and macOS.
  A window last seen on a monitor that is gone opens on one that is still there.

- **A written stability promise.** [docs/stability.md](docs/stability.md) lists
  what semver covers (the CLI, MCP tools, hooks, themes, project files and
  environment variables) and what may change in any release.

- **A theme repository can name the oldest lich it works with.** Its
  `lich-theme.json` takes an optional `minLichVersion`. An older lich refuses to
  install or update the pack and says which version it needs, instead of
  failing on a color it does not know, and the themes already installed stay as
  they were.

- **lich tells you when a provider's plugin is a release it does not support.**
  An install outside that range, including one a harness updated on its own,
  gets a warning with a button that installs the release this lich does support,
  and Settings › Updates marks the row. Its reports keep landing wherever they
  still parse.

### Changed

- **Every release asset is now a complete package, lich with its window.**
  Linux gets `lich-vX-linux-amd64.tar.zst` (the binary and `shell/`) in place
  of `lich-vX-linux-amd64` and `lich-vX-linux-amd64-shell.tar.zst`; Windows gets
  the portable `lich-vX-windows-amd64.zip` (`lich.exe` and `shell\`) in place of
  `lich-vX-windows-amd64.exe` and `lich-vX-windows-amd64-shell.zip`; and the bare
  `lich-vX-darwin-arm64` and `lich-vX-darwin-amd64` binaries are gone, leaving
  `Lich.app`. The update button on Windows always runs the installer, a portable
  folder included, so the window updates with lich; a portable folder updated
  this way shows up in Installed apps from then on. On macOS lich updates
  through Homebrew, and a Linux tarball through the release page.

- **Plugin releases older than 0.13.0 are marked unsupported**, and lich offers
  the release it supports in their place. 0.13.0 is the first that tells lich
  which release it is. Releases older than 0.3.0 can no longer link a session
  to its conversation, because their old `claude_session_id` field is not read
  anymore.

- **Installing or updating the lich plugin picks the newest release this lich
  supports, not the newest one published.** In Claude Code and Codex the
  plugin's marketplace is pinned to that release, so those CLIs no longer move
  the plugin on their own: newer releases arrive through lich's update prompt.

- **Breaking for scripts: `lich send` and `lich wait` no longer exit 0 unless
  an answer came back.** A wait that runs out and hands back a ticket exits 2,
  and an errand that ended with no answer coming (never read, never delivered,
  answered somewhere else) exits 3. A script that treated exit 0 as "done" after
  a timeout now sees 2; errors still exit 1. The codes are listed in
  `docs/cli.md`.

- **`lich version` also names the running lich's version**, on a second line
  and as `server` in the new `--json` output, so a CLI and a server that are
  different builds show it. With no lich running it prints the CLI's version as
  before.

- **Windows is no longer experimental.** The installer, Scoop and the portable
  build have held up in real use, so the README, the install guide and the site
  list Windows beside Linux as supported. macOS keeps the label for now.

- **An older lich no longer opens a workspace a newer lich has upgraded.** Going
  back to an earlier version used to open the database anyway, and anything the
  newer version stored there could be overwritten with defaults. lich now shows a
  dialog naming both database versions and asks you to install the newer lich.
  Only versions from this release on can refuse, so going back to one before it
  still opens the database.

### Fixed

- **A theme lich cannot load stays in Settings › Appearance.** An installed theme
  that stopped passing validation, after a downgrade or a renamed token, used to
  disappear with only a line in the log. It is now listed under the theme strip
  with the reason, and can be removed from there. Theme files also carry an
  optional `formatVersion`, so a theme written for a newer lich is refused by
  that number instead of by whichever token it happens to trip on.

- **A theme whose name does not fit its card can be read in full.** The theme
  picker cuts long names and repository captions to the width of the card, and
  nothing showed the rest. Hovering a card now shows both in a tooltip.

- **The line above Version Control in Settings is a straight rule.** It was the
  top border of the entry itself, so it bent at the entry's rounded corners and
  the highlight of the open section filled the gap above it. It is a separator
  of its own now.

- **Crush, oh-my-pi, Cursor, Kiro and Antigravity keep lich's tools after lich
  moves.** Their install wrote the path of the lich binary into the agent's own
  config, so an update or a reinstall to another place left those sessions
  without lich's tools and nothing said so. lich now points those registrations
  back at itself when it starts. A registration you removed or disabled is left
  alone.

## [0.50.0] - 2026-09-11

### Added

- **The Commits tab says which GitHub account each commit actually landed
  under.** A project's GitHub account governs what lich asks `gh`; it has never
  governed the push, which still signs with your global `user.email`. So a pull
  request could be read by one account and its commits land under another, or
  under no account at all, and nothing said a word. Each commit row now shows
  the account GitHub itself resolved the author's email to — GitHub checks it
  against every account's verified addresses, so noreply forms, vanity domains
  and organisation aliases all resolve correctly — and a commit belonging to no
  account is marked as one. When the commits are not all the pull request
  author's, a line above the list names the accounts they landed under and the
  addresses no account owns, while the branch can still be fixed.

- **The README says what each agent actually gives you.** All eight providers run
  the same way, but what lich can read back out of a session depends on what that
  CLI writes down, and until now the only record of the difference was a
  contributor document. A Provider support table now sits beside the provider
  list, in what you see: the footer's context window, cost and plan gauge, the
  card's spinner and bell, whether the machine stays awake, the Review tab's last
  turn, palette search, and forking a conversation into a worktree.

### Changed

- **The two sandbox grants say what they hand over.** In Settings › Sandbox, the
  SSH agent switch now names the whole of it — every identity in your agent,
  against any host, for as long as the session runs — and the GitHub token switch
  says the agent can read the token out of its environment and spend it outside
  this repository. The list of loaded keys is also re-read whenever the window
  regains focus, so a key added with `ssh-add` after the pane was opened is no
  longer handed over by a switch that never named it.

- **The Review tab says when a provider has no last turn, instead of hiding the
  switch.** On a Crush or Cursor CLI session the Working tree / Last turn control
  simply never appeared, which reads the same as a bug. It is now drawn with
  Last turn dead and a line saying that the provider reports neither the start
  nor the end of a turn. A session whose provider does report is unchanged: its
  switch appears as soon as it says anything.

### Fixed

- **What you type while a message is being relayed into your session no longer
  goes out with it.** A relayed message is pasted at the prompt and an Enter is
  sent behind it, and anything typed between the two was submitted as part of
  it. Those keystrokes are now held for the length of that window and written at
  the prompt the message leaves behind, where they were being typed.

- **A handoff that is waiting for a prompt says so on the card it is waiting
  for.** Handing a pull request's conflicts or an issue to a session writes at
  its prompt once there is one, and a session still installing its dependencies
  — or one you left half a sentence at — can hold that for minutes with nothing
  on screen to show for it. The card now carries a line saying something is
  waiting for that prompt until it lands.

- **A turn whose snapshot lich dropped reads as a turn, not as a card that never
  had one.** Every snapshot in the app runs on one worker, and a busy enough
  queue drops a job, leaving the Review panel's "Last turn" with nothing to
  show. It said "No last turn recorded", the same words a fresh session gets;
  it now says the record was lost and that the next turn is recorded as usual.

- **A session name that wrapped, or followed a wide character, stopped being a
  link.** The terminal looked for other sessions' names one screen row at a
  time and counted one character per column, so a long name broken across two
  rows was found on neither of them, and a name printed after CJK text or a
  combining accent underlined the wrong columns. The match now runs over the
  whole logical line and maps back to the cells the characters really occupy.

- **The window opens on Ubuntu instead of dying at launch.** Where the desktop
  denies unprivileged user namespaces, which is Ubuntu's AppArmor policy,
  Chromium confines the window through its setuid sandbox helper. The deb, rpm
  and AUR packages installed that helper root-owned and 4755 beside the
  window's binary, but Chromium reads the copy beside its own library, found it
  without the setuid bit and aborted: no window, and `trace/breakpoint trap` in
  lich's log. The packages now set the mode on the copy Chromium reads;
  installing the release over the previous one is enough.

- **The window opens from a tarball on Ubuntu instead of dying at launch.**
  Ubuntu 23.10 and later let a program enter a user namespace and then refuse
  what a sandbox does inside it. The window only checked the first part, so it
  expected Chromium's sandbox to work; Chromium checked the rest, fell back to
  its setuid helper, which a tarball you unpacked cannot own as root, and
  aborted with `trace/breakpoint trap` in lich's log. The window now asks every
  question Chromium asks and, where the sandbox cannot run, opens without it
  under Chrome's "stability and security will suffer" bar.

- **The dock resizes from its whole edge while a file is open.** Opening a file
  in the Code tab laid its preview over the panel's drag handle, so only the
  strip beside the tabs still resized the dock. The handle now sits above the
  preview.

- **A window that fails to open says why.** When lich's window died on start,
  the error dialog and `lich.log` named only the signal it died of, such as
  "trace/breakpoint trap", while the reason the window printed went to a
  terminal that a launch from the app menu does not have. The dialog now shows
  the line the window died on, and the log keeps the last lines it wrote, so a
  `lich rage` bundle carries them too. A second launch that fails to bring the
  open window forward logs them the same way.

## [0.49.0] - 2026-09-09

> [!WARNING]
> **If you launch lich with `--no-window`, `--browser`, `LICH_NO_WINDOW` or
> `LICH_BROWSER`, those are gone.** lich opens only its own window now, and an
> install that has none says so in a dialog instead of falling back to a browser
> on the machine; `--shell` and `LICH_SHELL` point it at a window build of your own.

### Added

- **The update toast shows the download.** Pressing Update & install used to
  leave one spinner turning until the whole thing was over, a minute or more
  where the Windows installer is the asset. The toast now draws a bar with the
  percent and the megabytes received of the total while the release downloads,
  then a spinner naming the install, and says on Windows that lich closes and
  reopens on its own. A failure says which of the two it died in and how far
  the download got, and offers Retry.

- **A finished card says how much its agent stopped short of.** When a Claude
  Code session ends a turn with an unfinished task list of its own, its card
  reads "3 of 7 done" on the line that already carries what the session is up
  to. It draws only while the card is quiet, so nothing takes the line from the
  tool a running turn is in, and it goes away when the list is finished. No
  other provider writes a list lich can read, so no other card grows a line.

### Changed

- **Two baked prices corrected.** An offline install billed Claude 3 Haiku's
  hour-long cache writes at 12x Anthropic's rate, and had no price at all for
  Claude 3 Opus's — which withheld that session's whole cost rather than
  under-report it. The floor is now repriced from LiteLLM's table by
  `task pricing:refresh` instead of by hand.

- **An Intel Mac opens lich as a tab in the default browser.** It is the one
  build with no window of its own, and it no longer looks for Chrome, Chromium,
  Edge, Brave or Vivaldi to open a window in: lich serves itself, hands the URL
  to whatever browser is the default, and keeps running after the tab is closed.
  An Apple Silicon window that fails to open falls back to the same tab.

### Removed

- **The system-browser fallback on Linux and Windows.** The window ships in
  every package there, so a lich without one is a broken install, and it now
  says so in a dialog instead of opening a browser on the machine — with none of
  the browser's own prompts, extensions or window rules in a window that was
  never the browser's. `--browser` and `LICH_BROWSER` went with it: `--shell`
  and `LICH_SHELL` point lich at a window build of your own.
- **`lich --no-window` and `LICH_NO_WINDOW`.** The tab was a choice for a
  machine whose owner would rather not run a Chromium-family browser; with lich's
  own window there is no browser to avoid.

### Fixed

- **Two settings surfaces that were a pixel out.** The dialog a machine without
  git opens sized its Check again button one step smaller than the two beside
  it, and Appearance drew a hairline between the Footer row and its layout
  editor, leaving the Left and Right headings pressed against a line that
  belonged to the setting above.
- **A Windows install from before the window now gets the window when it
  updates.** lich only recognised an installed lich by the window beside it,
  so an install made by the installer of 0.45 or earlier updated the way a
  portable exe does: the exe was swapped, the Start Menu shortcut and the
  "Installed apps" entry stayed at the old version, and lich kept opening in a
  system browser. Such an install is now recognised by its uninstaller and
  updates by running the release installer, which upgrades it in place and
  brings the window, the shortcut and the entry up with it.
- **A Scoop install no longer updates through the installer.** Since 0.46 the
  Scoop layout carries the window, which is what lich took as the mark of an
  installer install, so the update button would have run the release installer
  into Scoop's directory and registered a second lich in "Installed apps". A
  Scoop install is now Scoop's, like a Homebrew one: the button opens a shell
  with `scoop update lich` and a restart pasted, never run.
- **Deleting a session or a project no longer freezes lich while it says what was
  lost.** A parked prompt is reported as it goes, and the report was raised while the
  read that found it still held the workspace database's only connection: a desktop
  notification takes about four tenths of a second, so a project with a handful of
  parked prompts locked every other read behind it. The prompts are read first and
  reported after, so the delete is as quick as the delete.
- **A Claude login lich cannot make sense of says so again.** A `.credentials.json` that
  is there but empty or malformed read as a session whose account could not be
  identified, which draws an empty panel; it now reads as signed out, which is the state
  the `claude login` it suggests actually fixes. A file lich cannot open at all is still
  unknown, because that one really is unreadable rather than empty.
- **A folder lich could not hand over says where it looked.** The refusal had been
  shortened to one sentence about the checkout, but an unconfined session searches your
  home as well, so the sentence named the wrong reason for every session that is not
  sandboxed.
- **A late scheduled prompt rounds into the next unit instead of past it.** One that
  was 59 minutes and 40 seconds late read `60m`, and one 23 hours and 40 minutes late
  read `24h`. They read `1h` and `1d`.
- **The window no longer closes on a read that failed.** It ends with the lich that
  opened it by watching a pipe for end of file, and any error on that pipe was taken for
  the end: a signal arriving mid read was enough to close a window whose lich was fine.
  Only a real end of file closes it now.

### Security

- **Text written by strangers can no longer type at your agent's prompt.** Everything
  lich puts at a session's prompt goes in wrapped as a bracketed paste, which is what
  leaves it unsent for you to read and send yourself. A body carrying the escape that
  ends that wrapper closed it early, and every byte after it arrived as keys the agent
  ran instead. Anyone who can file an issue on a public repository could write those
  bytes, and so could a review comment, a CI log, or a file committed with a newline in
  its name; quoting never helped, because the terminal consumes the sequence before a
  shell sees it. Both ways into a session's terminal now drop the control characters a
  terminal acts on and keep the ones a prompt legitimately holds, which is the rule the
  backend already applied to relayed messages.

## [0.48.1] - 2026-09-09

### Fixed

- **The window no longer opens white on some Windows machines.** Chromium presents
  its frames through DirectComposition on Windows, and a graphics driver that
  cannot leaves lich rendering into a window that never shows anything: the page
  loads, the processes live, the screen stays blank (measured on Intel UHD,
  driver 31.0.101.2141). lich's own window now presents through the classic swap
  chain there, which costs it the video overlays a window with no video never
  used, and keeps GPU rasterisation and the terminal's WebGL renderer.

## [0.48.0] - 2026-09-09

### Changed

- **Windows now says what it skipped instead of skipping it in silence.** Both
  worktree scripts are sh, and a session there runs PowerShell. A fresh worktree
  whose project ships `.lich/setup-worktree.sh` now opens with one line in the
  card naming the setup it did not run, rather than a checkout whose
  dependencies are quietly missing; and the Run item stays in the menu, dead
  under the same reason, so it can no longer be mistaken for an offer the
  project never made.
- **A file lich had to copy now says so at the prompt, and the copy lives as
  long as its session.** A path pasted for a file the session cannot reach
  (dragged onto the terminal or chosen with the attach button) is followed by
  one line naming the original, so the agent reads what the user reads instead
  of editing a copy and reporting the file as changed. Dropping a folder the
  session cannot reach says so too, rather than doing nothing. The copies are
  deleted with the session they were dropped into; the three-day sweep now only
  clears the ones an unclean exit orphaned, so a path pasted a week ago still
  resolves.
- **A checkout gets one Run card, and the menu goes to it.** Asking to run a
  checkout that is already running one opened a second card, whose only report
  was the port it could not bind. The item now reads "Go to Run card" and takes
  you to the card that is there, including one whose command has exited: the
  shell left in it is the retry. Closing the card is what frees the slot.

- **A sandboxed session's tooltip now names the dotfiles its private home did
  not get.** Every path lich binds into the sandbox is taken as it is on disk
  and a symlink is skipped, so a `~/.gitconfig` or `~/.ssh/known_hosts` kept in
  a dotfiles repository was simply absent inside a confined session, with
  nothing saying so. The shield's tooltip lists them: "Not mounted (symlinks):
  .gitconfig, .ssh/known_hosts". The policy has not changed — only the silence.

- **A scheduled prompt now says when it is late, and a lost one says so on
  screen.** A prompt that could not be typed at its time — the session was
  mid-setup, mid-sentence, without a terminal, or lich was closed — arrives with
  one line in front of it naming the time it was scheduled for and how late it
  is, so neither the agent nor you reads a reminder from three days ago as one
  written now. A prompt on time still arrives exactly as you wrote it. And
  deleting a session for good takes the only copy of the prompt parked on it,
  which used to happen in silence: now a notice names the session and what it
  was going to say — on screen, and as a desktop notification, so a session an
  agent closed while you were away still reaches you.

- **A terminal entrypoint now runs the same way on every OS, and agent cards say
  why they cannot take one.** On Windows the command was run after your
  PowerShell `$PROFILE`, which Linux and macOS never load, so an entrypoint that
  leaned on an alias worked on one machine and silently did nothing on the next;
  no profile or rc file is loaded now, on any OS. And *Entrypoint…* is no longer
  missing from an agent card's menu — it is there, greyed, saying entrypoints run
  in terminal sessions.

### Fixed

- **A Windows install with the bundled window now updates itself.** The update
  button used to send that install to the release page, because swapping the
  bare exe would have left Chromium at the installer's version. lich now
  downloads and verifies the release installer, closes cleanly, lets it update
  lich and Chromium together, and reopens on the same port. Portable installs
  keep swapping the exe as before.
- **A Kiro session now names its own card.** Kiro hands its hooks no transcript
  to read a title from, so a Kiro card kept the name lich gave it (`Session 3`)
  however long the conversation ran. lich now reads the title Kiro writes for
  itself and applies it when the turn ends, like every other provider's. A
  session you renamed keeps your name, as before.
- **Relaunching after a killed lich opens one window, not two.** A lich that
  died without closing its window (a kill, an out-of-memory, a crash) left the
  window running, and the next launch found it: the new window was handed to
  the old one and exited, which lich read as its own window failing to open, so
  it opened a system browser beside it. The window now ends with the lich that
  opened it, and the relaunch opens its own. The notice that the previous run
  ended unexpectedly still shows, once, in that window.
- **A session's quota gauge now follows that session's own login on macOS and
  Windows.** Which account a card spends was read from its process, and only
  Linux answered, so a session running a binary you configured lost its gauge
  from the footer on the other two. Both read it now, and macOS resolves the
  Keychain item the way Claude Code does — `CLAUDE_SECURESTORAGE_CONFIG_DIR`
  before `CLAUDE_CONFIG_DIR` — so a session pointed at a second login is
  measured against that login instead of the one lich is signed in to. A session
  whose environment cannot be read at all shows no gauge on any platform now,
  which is what a card whose terminal is not yet up looks like until it is.

- **Closing a session on Windows now asks the agent to leave before
  terminating it.** The close sends the terminal's Ctrl+C and gives the agent a
  moment to run its own exit path — hooks, transcripts, whatever it writes on
  the way out — where it used to be killed outright. An agent whose TUI wants a
  second Ctrl+C to quit is still terminated when that moment runs out.

- **A session whose shell runs inside tmux, over ssh or in a container now says
  its directory is unknown instead of naming a local one.** The card, its
  tooltip and the footer read "cwd unknown · inside tmux": the directory those
  hosts sit in is real and is not where the user is typing, which is the one
  wrong answer that looks right. Linux and macOS; Windows has no foreground
  process group to read it from.

- **The Review panel's recap band no longer goes blank behind a large tool
  result, and says when its words are the previous turn's.** The band read a
  bounded tail of the conversation, so a turn whose closing words ended up
  behind more than 4 MB of tool output showed nothing at all, exactly like a
  turn that ended on a tool call. It now reads each session's transcript from
  where the last read stopped, so a turn is read whole however large it is;
  while a turn is running the band is labelled "from the previous turn", which
  is whose words they are beside a diff that has no window to draw yet.

- **Searching a large history no longer reads whole conversations to show one
  sentence.** Every row a search matched on its conversation had its indexed
  body read out whole: megabytes each, a page of a hundred rows, once per
  settled keystroke. The stretch the snippet is cut from is now cut by the query
  itself, so the page reads kilobytes whatever the conversations behind it hold.

- **On Windows, lich's own window no longer opens a stray console window beside
  it, or gives up and reopens in Chrome.** The window was built for the console
  subsystem, so Windows allocated a console for it and for each of Chromium's
  subprocesses; closing that console killed the window, and lich read the death
  as a window that could not open and fell back to the system browser after a
  long wait. It is a GUI binary now, like Chrome's own.

## [0.47.1] - 2026-09-08

### Fixed

- **A failure to read the login shell's environment now says what the shell
  printed.** The dump was discarded on a failed parse, so the log could only
  report that no environment came back, never why the shell stopped before the
  sentinel. The rc file's own words go to the log now, bounded to three lines,
  with any assignment among them reported by its key alone: a dump that failed
  to parse was never recognised as an environment, so its values are not ours to
  log.

## [0.47.0] - 2026-09-08

> [!IMPORTANT]
> **Search what a closed session said, not only what it was called.** Parking
> a session files its conversation into a full-text index, so a phrase you
> remember typing finds the closed session it was said in and shows the
> sentence under the row. Sessions closed before this release are indexed in
> the background the first time you search.

### Added

- **The palette's History tab now searches what closed sessions said, not just
  what they were called.** Parking a session files a copy of its conversation
  into a full-text index, so typing a phrase you remember finds the closed
  session it was said in and shows the sentence under the row, however long ago
  it was parked. The whole conversation is read, and the rare one too long to
  index whole says "indexed: newest 8 MB" under its row, so a search that reaches
  only part of a session reads as that rather than as an empty one. Sessions
  closed before this release are indexed in the background the first time you
  search, with the header counting them down; Cursor CLI stays out, as it does
  everywhere, because its chat is stored as encrypted blobs.

- **The palette's Messages tab now searches opencode and Crush sessions.** Both
  keep their conversation in a SQLite database rather than in a transcript file,
  so searching what was said skipped them in silence: a session that had talked
  about the thing you typed simply never appeared. They are queried directly now,
  counted and quoted like every other provider, and Cursor CLI is the only one
  still unsearchable — it files a chat as encrypted, content-addressed blobs.

### Changed

- **A worktree you made by hand can now be removed through lich.** Closing the
  last session in one only ever parked it, so cleaning up meant walking to a
  terminal for `git worktree remove`. The close dialog now offers the removal
  behind a confirmation naming the checkout's absolute path and saying lich did
  not create it; uncommitted work still takes the same second confirmation it
  always did. Agents are the exception — `close_session` has nobody to ask, so
  it still refuses and says why.

- **A relayed answer is no longer matched to a task by guesswork.** Nothing in
  an answer says which request it belongs to, so `lich reply "<answer>"` and
  `reply_to_session` without a ticket closed the oldest request delivered to
  that session: a session working two relayed tasks that answered the second one
  first sent it home as the answer to the first, and both senders read a
  confident report of work nobody did. With two or more requests open the answer
  is now refused, listing every open ticket with the opening of what it asked so
  the retry names the right one. The same guess ran one step later, when a turn
  ended with no answer at all and the oldest request was reported as answered
  somewhere else: every request that turn could have been is now reported that
  way — it is what each sender would have been told alone — and the worker is
  asked at its prompt to name the ticket. One open request behaves as before on
  both paths.
- **The shortcut recorder now says what a chord costs the terminal.** A bound
  chord is caught before the session sees it, so rebinding one to `Ctrl+R` took
  the shell's history search with nothing on screen connecting the two. The row
  now names what the chord already does down there — the shell's own control
  codes, the terminal's search, the image paste the agent reads — and still
  records it.
- **The sandbox's "Ask each time" rung now reaches every session.** It only ever
  asked in the New worktree dialog, so a session started from the New session
  menu, by another session, or through the MCP tool quietly ran on the machine.
  The New session menu now puts the question before the card opens, and a
  session nobody can be asked about — one opened by an agent through
  `open_session` or `lich open` — is confined, which that call now says.
- **A session card now says when the sandbox setting moved past it.** A session
  is confined by the answer it opened with, so changing the rung in Settings
  never reaches a card already open, and the card's shield said confined or not
  without ever saying why. A session the rung would confine today now carries a
  crossed shield, and the tooltip on either side of the disagreement says to
  reopen the session to apply the setting.
- **`lich cost` now says whose arithmetic each dollar is.** A new `source`
  column, carried in `--json` and `--csv` too, marks a row `priced` where lich
  derived the money from Claude Code's and Codex's token counts and `reported`
  where oh-my-pi, opencode or Crush handed over the figure they computed
  themselves. A project that ran both reads `mixed`, and a total that mixes them
  gains a line splitting the sessions between the two.
- **A session card now says why it cannot be forked.** "Fork to worktree…" used
  to be missing altogether on Antigravity, oh-my-pi, Crush, Cursor CLI and Kiro
  CLI cards, so the offer looked lost rather than withheld. The item is there
  now, disabled, under one line naming the provider — their CLIs keep no fork,
  only resume.
- **A session card's right-click menu now reads the same on every card.** The
  shortcuts printed beside Rename, Pin, Delegate, Terminal and Close session
  were only ever true of the card in view, since that is the card a chord acts
  on, so every other card opened a visibly different menu with the whole column
  missing. They are out of the menu, and Settings › Hotkeys is where a chord is
  read and changed. "Delegate to session…" no longer waits for a card to be the
  one on screen either: picking a target from a background card brings that
  session up and writes the request at its prompt.

### Fixed

- **Launching lich by name on macOS now opens lich's own window, not a system
  browser.** The Homebrew cask puts `lich` on PATH as a symlink into Lich.app,
  and the window is looked for beside the executable: the link was never
  resolved, so the search ran in Homebrew's `bin` directory, found nothing and
  fell through to Chrome. Every install that reaches its binary through a link
  is fixed by the same resolution.
- **A failure to read the login shell's environment now reaches the log.** File
  logging started after the resolution ran, so the one startup failure that
  leaves lich on the launcher's bare PATH, with no agent found and no session
  able to start, was also the only one written to a stderr that a desktop launch
  does not have. It is written to `lich.log` like every other startup failure
  now.
- **A render bug in the terminal area no longer blanks the window.** The stage
  and every pane in it are now caught: the pane that stopped rendering says so
  by name, its neighbours keep painting, and a retry puts it back — or, when a
  second try throws too, offers the reload rather than the same button. The terminals
  themselves survive it — the same xterm, the same scrollback, the same
  selection and modes, and output that arrived meanwhile is still there — so
  recovering no longer means reloading the window over sessions that never
  stopped running.
- **A forked session is no longer billed for the history it was branched from.**
  The copy is a conversation of its own carrying every token of the original, so
  the two cards together reported roughly twice what one conversation had spent,
  in the footer readout and in `lich cost` alike. A fork now records what the
  conversation it branched had cost at that moment and nets it back off its own
  number, so the pair adds up to what was actually spent. Forks of forks count
  the same way, and opencode is unchanged: it starts a forked session's cost at
  zero on its own.

- **A closed project is now findable by name, however long ago it was closed.**
  Only the twenty-five most recent closes were ever offered back, so an older
  project was reachable only by hunting its directory in the folder picker, and
  neither the reopen menu nor the palette said so. Typing in the command palette
  now searches every closed project there has ever been, by name and by path,
  and its Closed group says how many matches it is showing of how many it found.
  The reopen menu still lists the newest five, with a line under them naming how
  many more the palette can reach.
- **The palette's History tab now finds a parked session by its branch, and says
  when it held back rows.** The search ran over a session's name, its project and
  its path while the branch was read from git afterwards, so a row showing
  `feat/relay-inbox` could not be found by typing that - the one thing on the row
  most people go looking by. The branch is now recorded when a session is parked
  and searched with the rest, and a term matching more parked sessions than one
  page holds says `100 of 143` over the group instead of presenting the page as
  the whole answer. Sessions parked before this version carry no branch until
  they are parked again.
- **A button on a pull request or plugin row now checks before it acts.** Both
  screens paint from the answer of their last visit, so a checkout removed from
  a terminal still offered "Go to session" for a directory that was gone, and a
  plugin row offered an update for a plugin that was no longer installed. The
  rows still paint at once from what was read last, but the click re-asks first
  and acts on the answer: a missing checkout is created with the same gesture,
  and a plugin that changed underneath gets the action it actually needs. The
  "Remove worktree" a merge offers reads the same way, and now says the checkout
  was already removed rather than reporting a failure to remove it.
- **A split's dragged pane sizes now come back when the grid does.** How many
  panes sit across follows the window, so collapsing the sidebar, opening the
  dock or moving to another monitor reshapes the wall - and the sizes you had
  dragged were kept for one shape only, which read as a resize being forgotten.
  A wall now remembers what it was dragged to on each shape, so the layout you
  made at four columns is waiting the next time four columns come back.
- **An Antigravity card now names the MCP tool it is running.** Every MCP call
  there is the same internal step, so a card that opened a session read
  `call_mcp_tool` followed by `lich/open_session`, spending the line on the step
  and crowding the tool worth reading off the end of it. It now draws the server
  and the tool the way every other provider's card does: `lich · open_session`.
- **The plan gauge now says when a login has no name to show.** A
  `claude setup-token` session drew its windows under the provider's name with
  the account line blank, exactly like a provider that names nobody; it now
  reads "Token login", and the blank is left to the providers that have nobody
  to name.
- **An agent reached through a custom binary path now counts as installed.**
  Detection only ever scanned `$PATH`, so a machine whose only agent is the one
  you pointed lich at in Settings › Providers read as a machine with nothing on
  it: every implicit new session — the empty screen's button, the hotkey, a new
  worktree — opened a terminal instead. Detection now resolves that setting the
  way the spawn does, a binary set for one project alone counts for that
  project's sessions, the provider row says the binary came from a custom path,
  and the empty screen that does still open a terminal says why.
- **"Check again" now finds a tool installed after lich started.** lich read the
  login shell's `$PATH` once, at launch, so an agent, git or gh installed into a
  directory that `$PATH` did not already carry stayed missing on every surface
  however many times you re-checked, and only a relaunch brought it in. The
  re-check now re-reads the shell itself and replaces what lich resolves
  binaries through, and the git and gh checks have gained the same button. A
  shell that does not answer leaves the old value in place and says so instead
  of reporting a stale absence as a fresh one.
- **The Files tab is browsable in a plain folder.** A directory that is not a
  repository has no `.gitignore` for lich to obey, so the tree listed
  `node_modules`, `target`, `dist` and their kind like any other folder, stopped
  at 20,000 files without saying so, and only re-read when you left the panel
  and came back. Those directories are now skipped by name, and the line under
  the rows says which ones this folder had ("Hidden: build, node_modules") and
  whether the listing hit the cap, so a folder keeping its own source under one
  of those names tells you why it is missing. The tree also re-reads on the same
  cadence a repository's does, so a file the agent just wrote shows up while you
  watch.
- **A session renamed from the inside is now reachable under its new name.** A
  `/rename` typed in a Claude Code session changed the name it answers to in the
  peer roster, but lich kept addressing it by the name it had passed at spawn —
  so `lich send`, `lich close` and the `list_sessions` tool all named a session
  that no longer answered. lich now reads the name back out of the session's own
  record, and a card restarted after a rename keeps the name it was given.
- **Each browser now gets its own window profile.** lich kept one Chromium
  profile for whichever browser it opened, so installing a second one, changing
  the desktop default or pinning `--browser` handed one browser's profile to
  another — silently on a small version gap, and on a wide one as a window that
  never opened and a dialog that could only say `exit status 1`. The profile is
  now keyed by the browser, under `<config>/lich/chromium-profile/`, and the one
  you already have moves under its key on the first launch so your settings come
  with it.
- **Settings › Updates no longer blanks its plugin rows on the way in.** The
  per-provider list waited on a fresh read of every CLI on every visit, so
  returning to the pane showed an empty block for a moment while the rest of
  the screen was already painted. It now paints the last answer and re-reads
  underneath, and "Check for updates" still says whether the check got through.
- **Unsent prose on the pull request screen now survives a reload.** A
  description being rewritten, a comment being composed and every reply typed
  into a review thread are kept the way a pending review already was, so an app
  update or a closed window no longer costs what was written. They are retired
  when they are sent, when the box is emptied, when their pull request stops
  being open, and after 30 days, so nothing abandoned is kept forever.
- **oh-my-pi and opencode cards name the MCP tool, not the server that carries
  it.** Both harnesses spell an MCP tool with a single underscore between the
  server and the tool, which a card could not divide, so it spent its width on
  `lich_open_session` where a Claude Code card already read `lich ·
  open_session`. Every session now records the servers its harness could reach
  when it was spawned — opencode's project config included — and those cards
  divide the name the same way.
- **The Pulls screen no longer leaves refs in your repository.** Naming a
  conflicting pull request's files fetched its head and its base branch into
  `refs/lich/pr/<n>/head` and `refs/lich/pr/<n>/base` and left them there, so
  lich's bookkeeping piled up per pull request opened and a `git push --mirror`
  would publish it. Both refs are now deleted once the merge has been read.
- **The window is sandboxed on Ubuntu again.** Chromium confines the window's
  subprocesses through a user namespace, and Ubuntu's AppArmor policy denies
  those to unconfined binaries, so the window opened with `--no-sandbox` and
  Chrome drew its "stability and security will suffer" bar over it. The deb,
  rpm and AUR packages now install Chromium's setuid helper root-owned and
  mode 4755 beside the window's binary, which is the other way Chromium
  confines itself; installing the release over the previous one is enough.
  Installs from the bare tarball are unchanged: a file unpacked as you cannot
  be owned by root, so those keep the unsandboxed window.
- **Rebound keyboard shortcuts survive a recreated browser profile.** The
  bindings lived in the page's own storage, which sits in the Chromium profile
  lich recreates when its storage comes back damaged: every rebind was lost, and
  Settings and the shortcuts overlay went on showing the defaults as though
  nothing had been changed. They are stored in the workspace database now, beside
  the theme, and an existing set is moved there once on the next launch.
- **The cursor keeps its shape across a card switch.** Hiding a session
  serializes its terminal and destroys it, and the snapshot never carried the
  cursor shape a program had chosen, so a shell or editor drawing a bar or an
  underline came back with lich's block. The shape is now carried across the
  cycle beside the mouse encoding and cursor visibility, and follows the
  program's own reset back to the default.
- **A scheduled prompt survives parking its session.** Keeping a worktree, or
  closing a card and resuming it later, re-inserted the session under a fresh id
  and left the prompt parked on it behind, so it never fired and never came back
  with the card, with nothing anywhere saying it had been forfeited. The resume
  now carries the schedule over, alongside the rename, model, entrypoint and
  cost ledgers it already carried: the card comes back with its countdown, and a
  prompt that came due while the session was parked is typed at its first free
  prompt, like one that came due while lich was closed. Deleting a session for
  good still drops its prompt (the row is the only copy), but now logs which
  session lost what.
- **The Review panel's "Last turn" survives a restart.** The pair of snapshots
  bracketing a session's last finished turn lived in memory alone, so relaunching
  lich emptied it and every restored session read "No last turn recorded" until
  its next turn ended. The record now rides the workspace database, keyed to the
  session, and is read back when the card is restored. The card says so on its
  hydration too, so the panel offers the "Last turn" switch to a session that has
  been quiet since the launch instead of withholding it until that session next
  reports. A turn still running is never written, and a turn that loses a
  snapshot clears what was there instead of leaving the turn before it standing.
- **The command palette's History tab finds every session you ever closed.** It
  was handed the hundred most recently parked sessions and filtered those in the
  window, so anything closed further back could not be reached by typing its
  name. The term now goes to the store, which searches every parked session by
  its name, its project's name and its path, and answers with the hundred most
  recently closed matches. The branch shown on a row is still read from git
  afterwards, so it narrows the results but cannot be searched for on its own.
- **A finished turn stays read across a reload.** The mark behind a session's
  solid emerald ring lived in the page, so reloading the window handed back
  every finished turn as news, including the ones read twenty minutes ago. It is
  workspace state now, written where the turn actually ends: a turn that
  finishes while the page is gone is waiting to be found when it comes back, and
  one already read comes back read.
- **Scoop installs the current release.** The manifest 0.46.0 introduced pinned
  0.45.0 with no checksums, and nothing bumped it on a tag, so `scoop install`
  and `scoop update lich` handed out the previous release. Every release now
  renders the manifest with its own version and the sha256 of its two Windows
  assets and publishes it beside them; the install URL moves with it to
  `scoop install https://github.com/omartelo/lich/releases/latest/download/lich.json`,
  which always names the latest release. A lich installed from the old
  raw-file URL needs a one-time `scoop uninstall lich` and install from the new
  one.
- **A binary check no longer blinks through "unknown" on the way back.** The
  path verdicts on Settings › Version Control and under every provider's binary
  field answered nothing at all until a fresh check came back, so reopening the
  pane, or switching to a provider you had already looked at, painted a blank
  where the verdict had been and filled it in a moment later. The last verdict
  for a value is kept and shown while the check runs again behind it; a value
  never checked still says nothing, and re-reading `$PATH` with "Check again"
  still asks every question over.

## [0.46.0] - 2026-09-07

> [!IMPORTANT]
> **Your own window on Windows and Apple Silicon, and agents that keep working
> behind a locked screen.** The embedded Chromium the Linux packages ship now
> sits inside the Windows installer and inside `Lich.app`, with lich's icon on
> the taskbar and in the Dock. And while any session has a turn open, lich
> holds the machine out of idle sleep the way a playing media player does.

### Added

- **`lich doctor` now proves the sandbox instead of assuming it.** A new
  `sandbox` line opens one confined child and reads two files through it: one in
  the checkout, which has to come back, and one in the private home the sandbox
  replaces, which must not. Both halves are checked, so a backend that starts
  and confines nothing is caught alongside one the kernel refuses. On Ubuntu and
  Debian, where an AppArmor policy denies unprivileged user namespaces,
  bubblewrap is installed and every confined session dies on its error; that now
  shows up as a warning naming bubblewrap's own reason instead of as a card with
  no session in it. The check is bounded at two seconds, warns rather than fails
  (lich starts either way), and is skipped on Windows, which has no sandbox
  backend. `lich rage` reports the same line.
- **Sessions no longer pause behind a locked screen.** While an agent is
  working, lich holds the same idle-sleep assertion a media player holds
  while it plays, so a machine left locked keeps running its sessions and
  only sleeps once every session is back at its prompt. On Windows that also
  covers Modern Standby laptops, whose "screen off" used to freeze every
  desktop app, lich included; `powercfg /requests` names lich as the holder.
  On macOS it is `caffeinate` (`pmset -g assertions`), on Linux a logind idle
  inhibitor (`systemd-inhibit --list`). The screen still turns off, and a
  closed lid or a Sleep you choose still sleeps.
- **On Windows, lich now brings its own window too.** The installer ships the
  same embedded Chromium (CEF) the Linux packages do, beside `lich.exe` as
  `shell\`, and lich opens in it instead of looking for Chrome, Edge, Brave or
  Vivaldi; the window carries lich's icon in its title bar and on the taskbar,
  and groups under the Start Menu shortcut, pinned or not. If the window fails
  on your machine, lich falls back to a Chromium-family browser and says so.
  The portable exe gets the window from `lich-*-windows-amd64-shell.zip`
  unzipped beside it. An installed lich now updates by running the next
  installer rather than through the update button, which opens the release
  page instead.
- **`scoop install` reaches lich on Windows.** The repository now carries a
  Scoop manifest, so a Windows machine can install lich from the command line
  with no bucket to add:
  `scoop install https://raw.githubusercontent.com/omartelo/lich/main/build/windows/scoop/lich.json`.
  It lays out the portable exe and its window the way the installer does, keeps
  `lich` on PATH, adds a Start Menu entry, and leaves your workspace in
  `%AppData%\lich` when you uninstall. `scoop update lich` re-reads the
  manifest and picks up the next release.
- **On Apple Silicon, `Lich.app` brings its own window.** The same embedded
  Chromium sits inside the app, and lich opens in it instead of looking for
  Chrome, Chromium, Brave, Vivaldi or Edge in `/Applications`; the Dock,
  Cmd-Tab and the menu bar show lich while it runs, where they showed the
  browser before. If the window fails on your machine, lich falls back to a
  Chromium-family browser and says so. Intel Macs keep opening the system
  browser: the window is built on the Apple Silicon runner alone.

### Changed

- **Appearance is a list now, and the theme shows its colors.** The pane put
  every control under its own paragraph, so five settings filled a screen and a
  256px dropdown sat in 600px of empty space. Each setting is one row: name on
  the left, control on the right, the way Sandbox and Hotkeys already read.
  Picking a theme opens a strip of previews under the row, two rows of
  miniatures of the lich window in that theme, and choosing one closes it. The
  terminal font row renders its sample in the font itself. Zoom and terminal
  text size lost their permanent greyed-out Reset button: clicking the value
  returns it to the default. The footer editor is always open at the foot of the
  pane, its items carrying the reading they will show ("3 · +10 −2", "42%")
  rather than their setting name, and the model item showing the model the
  active session is actually running, provider mark included, the way the footer
  draws it. Nothing else rides the item: the per-item menu and remove
  button are gone, since dragging an item out to Available is what hides it. The
  theme template moved into the
  Import dialog, where writing a theme starts, and the "Imported themes" list is
  gone: each theme's own card carries its repository, its version, and the
  update and remove buttons.

- **One theme now colors the app and the terminal.** Settings > Appearance had
  a second picker for the terminal, defaulting to "Match app", and every theme
  lich can install already carries both palettes: the interface tokens and the
  terminal's sixteen colors. The terminal now always paints the palette of the
  theme you picked, and the extra picker is gone. A terminal you had pointed at
  a different theme follows the app one from this version on.

- **The app icon sits on a dark plate.** The launcher, dock, taskbar and Start
  Menu icon was the bare white mark on a transparent background, invisible on
  a light taskbar or launcher, and no desktop swaps an app icon with its
  theme. It is now the mark on a rounded dark plate, readable on either. The
  favicon inside the window keeps following the color scheme as before.

- **Dragging a file over a session now says where it will land.** The pane
  under the cursor fills and reads "Attach to <session>", with the line under
  it saying that the path is pasted at the prompt (or, for a sandboxed
  session, that a file outside the checkout arrives as a copy). Before, a small "Drop to paste at the prompt" tag sat at the foot
  of the pane and named no session, so with split panes nothing said which one
  would take the file.

- **The Settings search finds the setting, not just the section.**
  The box read the eight names in the sidebar and nothing else, so looking for
  "theme", "font", "ssh" or "cost" answered that nothing matched, with all four
  sitting one pane away. It now searches every control by name: results replace
  the nav while you type, each showing the path that tells two settings apart
  ("Appearance > Terminal" against "Appearance > Interface"), and choosing one
  opens its pane and briefly highlights the control. Keyboard shortcuts are in
  there too, and a provider's own settings list once per provider you have
  enabled. Arrows move, Enter opens, Esc clears. The search reads names, never
  values: a theme's name or a port number still finds nothing, and the empty
  state now says so.

- **Settings is one list of six, and every provider lives on its own screen.**
  The sidebar grew a line for every provider you turned on, under three
  headings, with two entries both called "Providers": twelve rows of plain
  text before the first agent was configured. It is now Appearance,
  Notifications, Hotkeys, Providers, Sandbox and Version Control, each with its
  own glyph, and Providers holds the lot: which provider new sessions spawn
  here and everywhere, the ones you have enabled, and one click in, a
  provider's plan, binary, permission rung and open sessions. Providers you
  have not enabled sit behind "Add provider" instead of filling the list, and a
  search that matches nothing now says so.

- **A session card's right-click menu is grouped, and names its shortcuts.**
  Every action sat in one flat list of up to fourteen items with no order to
  it. They now fall in three blocks a hairline apart: what the session is
  (rename, pin, show beside), who its work goes to (delegate, schedule, fork,
  copy send command), and where its checkout opens, with Terminal, Editor
  and File manager gathered under one "Open in". Rename, Pin, Delegate, Terminal
  and Close session print their keyboard shortcut beside them on the active
  session's card, which is the card those shortcuts act on.

- **Arrange the footer in Settings › Appearance › Footer.**
  Drag actions and readings between Available items, Left side and Right side,
  reorder them, or use each item's menu from the keyboard. A preview follows
  the layout, which persists across projects and restarts; Restore default
  returns the original arrangement. Model, context, plan usage, cost, hands-on
  time, date/time, branch, path, PR, files, changes and attachment can
  each be placed independently. Session readings stay inline and wrap when
  needed. These global controls replace the duplicated provider-page controls
  and preserve existing visibility/cost choices. The editor uses compact
  controls in full-width rows that wrap without horizontal scrolling; its
  preview stays on one line. Branch and path are plain text without a checkout
  popover. Plan usage retains its compact provider/plan heading and wide gauges,
  without redundant labels, with more vertical space inside the tooltip.
  Footer tooltips have a theme-colored border to separate them from the footer.
- **Settings use the available window width** instead of a narrow centered
  column. Descriptions retain a readable line length.
- **Uppercase section labels are all one size.** The small label that heads a
  group of rows had drifted to four sizes across the session sidebar, the
  command palette and picker, the worktree dialog, the review panel, the
  shortcuts overlay, the plan usage table's header and the file preview's
  read-only tag. They now render at the single size the palette and the
  shortcuts overlay already used. The diff file's language badge keeps its own
  smaller size, which is what fits two or three letters into its box.

### Fixed

- **The window no longer opens with Chrome's "unsupported command-line flag"
  bar across its top.** Every launch on Linux, Windows and macOS drew the
  "--disable-setuid-sandbox. Stability and security will suffer" warning under
  the title bar, because the window ran with Chromium's sandbox switched off
  everywhere. On Linux the sandbox is now on: Chromium confines the window's
  subprocesses in a user namespace, as it does in any Chromium you install, and
  the bar is gone. A machine that denies user namespaces to unconfined programs
  (Ubuntu's AppArmor policy) or a lich run as root cannot have it, and the window
  says so in the log and opens unsandboxed with the bar, as before. Windows and
  macOS still run unsandboxed and keep the bar for now.

- **Closing the window ends lich even after a second launch.** Starting lich
  while it was already running raised its window, as it should, but the window
  had been handed a whole second browser to do it, one with no window of its
  own; closing the window you could see then left lich running with its port
  held and no way back in, until it was killed. The window now raises itself on
  that second launch and opens nothing else, so it closes the way it did before,
  on Linux, Windows and macOS alike.

- **Zooming the app now grows every label with it.** A handful of small labels
  were sized in absolute pixels rather than in the units the zoom control
  moves, so they stayed put while the chrome around them grew: the sandbox
  explanation lines, the plan usage numbers and quota path, the settings
  search-result headings, the theme card captions and previews, and the inset of
  the segmented controls. At 150 per cent they rendered at their original size
  beside text half again as large.

- **Ctrl+Shift+T starts a session again in lich's own window.** Chromium runs
  its tab accelerators before the page is given the key, so in the bundled
  window the chord reopened a closed tab instead of opening a session, and
  Ctrl+T at a prompt opened a browser tab rather than reaching the shell. The
  window now offers every Ctrl chord (Cmd on macOS) to the page first: a chord
  lich binds runs its own action, and one it does not still falls through to
  Chromium. Opened in a system browser (`--no-window`), the browser keeps its
  own shortcuts as before.

- **Dropping a file on a session works again under Wayland.** The 0.45.0
  window opened on XWayland when the GPU is NVIDIA, and a file dragged from a
  Wayland file manager onto an XWayland window never arrives on Hyprland: the
  drop was silently lost. The window now opens native Wayland whenever a
  Wayland display is present, as the system Chromium it replaced did;
  `lich -- --ozone-platform=x11` brings the old behaviour back.

## [0.45.0] - 2026-09-05

> [!IMPORTANT]
> **Linux users: lich now opens in its own window.** No browser needs to be
> installed. If the window fails on your machine, lich falls back to a
> Chromium-family browser and says so.

> [!NOTE]
> **NVIDIA under Wayland opens on XWayland by default.**
> `lich -- --ozone-platform=wayland` opens it native.

### Added

- **On Linux, lich now brings its own window: no browser needs to be installed.**
  The packages ship an embedded Chromium (CEF) beside the binary, and lich
  opens in it instead of looking for Chromium, Chrome, Brave or another
  Chromium-family browser on the machine. The window is lich's own, not a
  browser's: it carries the `lich` window class and title, so the launcher
  icon, `StartupWMClass` and per-app compositor rules all match it; no
  profile picker, translate bubble, account chooser or system-wide browser
  extension can appear in it; and the Chromium version is pinned per release
  rather than being whatever the machine has. Native Wayland, XWayland and X11
  all work. `--browser` / `LICH_BROWSER` still pin a browser of your choice
  above it, and `lich -- <flags>` still reaches the window — on NVIDIA under
  Wayland, `lich -- --ozone-platform=wayland` opens it native (the default
  there is XWayland). If the bundled window is missing or dies within half a
  minute of launch — an update this machine cannot run — lich opens in a
  Chromium-family browser on the machine instead and says so in a
  notification. macOS and Windows keep opening the system browser for now; the
  shipped window is Linux-only.

- **A session can now be forked into a worktree of its own.**
  Right-click a card and pick *Fork to worktree…*: the New worktree dialog opens
  saying which conversation it will carry, and the session it creates starts on a
  copy of that conversation and keeps going from there. The card you forked is
  untouched — same branch, same history, still running — so it is the way to try
  a second direction without losing the first, or to hand a long conversation to
  a clean checkout. The new card wears the *from …* line delegated sessions
  already have, so which session it came out of stays on screen. It runs the
  provider the conversation belongs to rather than the project's default, and it
  is named at birth like any other session — a fork used to inherit the name of
  the card it came from, which left two of them answering to one name.
  Offered for Claude Code, Codex and opencode, the three whose CLI can branch a
  conversation; the item is absent on the other five, which only reopen one. If
  the provider has since pruned the conversation, lich says so instead of making
  a checkout for a session that would fail to start.

- **The palette searches what was said in Codex, oh-my-pi, Kiro CLI and
  Antigravity sessions too.** The `Messages` group read Claude Code conversations
  and nothing else, so on any other provider the one thing you actually remember
  — a sentence from the conversation — found nothing, with no sign that the
  search had skipped the session. It now reads every provider that files its
  conversation as a transcript: five of the eight, your turns and the agent's,
  the same as before. opencode and Crush keep their messages in a database
  instead and are still searched by name only; Cursor CLI files a chat in a form
  nothing here can read. A session on one of those three simply contributes no
  rows, which is what a session with nothing to match has always looked like.

- **A checkout can now run the project's own app.** lich has reserved a
  dev-server port per checkout for a while — `LICH_WORKTREE_PORT`, a number the
  worktree owns — and then left it to you to find a terminal and start something
  on it. Write the command once in `.lich/run-worktree.sh`, versioned beside the
  setup script and shared with everyone who clones the repository, and every
  checkout's **+** menu carries a **Run** item that opens it in a card of its
  own: a terminal named after the command, started by the backend, so the app is
  up whether or not you ever look at it. The New worktree dialog is where the
  file is written, on the line under the setup script. Nothing supervises what
  it starts — when the command exits you are left in your own shell in the same
  card with the error still on screen, and ↑ Enter is the retry. Absent on
  Windows, where the file's `sh` would be read by PowerShell.

- **A prompt can now be left on a session for later.**
  **Schedule a prompt…** on a card's menu takes what you want that session to do
  and one of four times — 15 minutes, an hour, four hours, or tomorrow morning —
  and types it at that prompt when the time comes, exactly as if you had typed it
  yourself. It is the reminder that arrives as work: the release checklist at
  nine, the rebase after the build, the thing you will not remember to ask for at
  four. Each time button carries the wall clock it resolves to, so *Tomorrow*
  never has to be taken on trust. The card counts down on its own line and the
  tooltip holds the prompt and the day, so a session with something coming says
  so before you open anything. A session holds one at a time — scheduling again
  replaces it, and the same dialog is where you cancel. It works the same on
  every provider, because delivering it is typing at a prompt, and a prompt that
  comes due while that session is mid-setup, mid-sentence or without a terminal
  waits for one rather than being dropped — including one that came due while
  lich was closed, which lands when lich is next up.

- **A GitHub issue can now be the worktree.**
  The New worktree dialog's name field takes an issue — `#128`, or the URL copied
  out of the browser — beside the branch names and plain words it already took.
  lich looks the issue up through `gh` on the project's own account, prints its
  title and the exact branch it will create under the field before anything
  exists, and hands the issue to the session that opens on it: the number, the
  title, the link and the body, waiting unsent at the agent's prompt for you to
  read, edit and send. Nothing is auto-generated on your behalf — a worktree
  named `#128` used to be a branch called `128`, and typing the task in by hand
  was the only way the agent learned what it was for. A bare number is still just
  a branch name, because that is what git makes of it; a pull request's number is
  refused with the screen that does open pull requests named, since GitHub counts
  both in one sequence and `gh` will answer for either.

- **`lich open` and its MCP tool now open a project, not only a session in one.**
  `--project` took the name of a project already on screen, so an agent could
  fan work out across the projects you had open and no further: putting a
  directory on screen was yours to do, through the window's own picker. It takes
  a directory path now — `lich open --project ~/src/revu` — and a path lich is
  not holding open becomes a project first, with the session in it. A directory
  it had open before comes back the way reopening it from the window does: same
  id, same name, and the sessions it was closed with parked on their cards,
  because the row is matched by path through the workspace's history rather than
  created again. The tab appears without a reload and without stealing the view,
  like a session opened beside you. The path must be absolute — there is no
  shell at lich's end, and a relative one would resolve against the directory the
  window was launched from rather than yours — and a leading `~` is expanded,
  because an MCP tool call reaches lich through no shell at all. `close`,
  `rename` and `worktrees` read `--project` the same way, but only narrow with
  it: opening a project is something only `open` does.

- **A theme file can now be checked before it is imported.**
  `themes/lich-theme.schema.json` is a JSON Schema naming every app and terminal
  token, which color spellings each of the two blocks accepts, and the id and
  name rules — so a token left out or an `oklch()` where the terminal wanted hex
  is a red squiggle in the editor rather than an import error after the fact.
  A theme opts in with a `$schema` line at the top of the file, pointed at the
  copy in this repository; the starter written by Settings › Appearance ›
  **Save template** already carries one. The schema is generated from the same
  token sets and patterns the importer validates against, and a test fails when
  the checked-in copy no longer matches them — a schema that drifts rejects
  valid themes, which is worse than shipping none.

- **lich can now run without a window of its own, on purpose.** It opens its
  window in a Chromium-family browser, and until now the plain-tab mode was
  only what you got when the machine had none — so anyone who would rather not
  run Chromium had no way to say so. `lich --no-window` (or `LICH_NO_WINDOW=1`,
  which a desktop launcher can carry) now asks for it: lich serves itself and
  hands the URL to your default browser, Firefox included. The trade is the one
  it always was — a tab is not a window, so closing it leaves lich running, and
  you stop it with Ctrl-C. `lich doctor` no longer reports a missing
  Chromium-family browser as a failure when the launch never wanted one.

- **A screen or panel that breaks no longer takes the window with it.** A single
  rendering bug anywhere in the interface used to blank lich entirely — sidebar,
  terminals, footer and all — while the agents kept running behind it with
  nothing on screen saying so, and a reload was the only way back. The screens
  over the terminals and the right dock's Code and Review panels are now caught
  where they break: what failed says so in place, with the error and a "Try
  again", and everything around it stays where it was. The terminals themselves
  stay outside that net on purpose — catching there would mean throwing away
  every session's scrollback to redraw a panel.

- **The plan gauge now names the account it is measuring.** lich has always
  drawn the gauge and never said whose plan it was drawing — which matters
  precisely because a session can be spawned from a binary of your own that
  points Claude Code or Codex at a second account. The gauge's tooltip carries
  the account at its foot now, under the windows, and Settings shows it under
  the plan it read: taken from Claude's own profile route, and from the id token
  Codex writes beside its access token, both on the reading the gauge already
  takes rather than a request of their own. A login that will not say which
  account it is keeps the gauge and shows no name — a session signed in with
  `claude setup-token` is one, and so is every provider lich reads no plan
  from.

- **A weekly quota window now says when it is being spent faster than its own
  clock.** Forty percent of a week gone on day two and forty percent gone on day
  six draw exactly the same bar, and only one of them runs out early. The gauge
  marks the first: when spend runs at least fifteen points past the share of the
  window that has elapsed, the window carries a marker, on the footer tooltip and
  on the Settings screen alike. It is derived from the reading lich already takes
  — no extra request, and no provider reports it — so it appears for every
  provider that reports a weekly window, which today is Claude Code and Codex.
  Only weekly windows are paced: a five-hour window turns over too fast for a
  rate to mean anything. Nothing is marked in the first day after a reset, where
  almost any use at all would read as far ahead of a share that is still near
  zero.

- **A conflicting pull request now names the files it conflicts on.** GitHub
  publishes one word — the pull request conflicts with its base — and never
  which files, so the way to find out was opening the PR on github.com or a
  session on the branch. The screen answers it now: under the status line, the
  conflicting paths, six of them with the rest a click away. lich computes the
  answer rather than asking for it, merging the pull request's head and its base
  in git's object database (`git merge-tree`), so nothing touches a worktree, an
  index or HEAD — which takes git 2.38 or newer, and says so rather than
  reporting a merge it could not compute as a clean one. The commits are fetched
  from the remote the pull request itself names, so a clone of a fork reads the
  repository the pull request was opened against rather than the fork. The list
  is what your clone merges right now and the chip above it is GitHub's own
  verdict, so the two disagree for a few seconds after a push — the row says
  which one is the fresh reading.

- **The Review panel's "Last turn" now shows what the agent said, not only what
  it changed.** Coming back to a card told you it had news, what it cost and how
  long you had been in it, and never what it did — catching up meant scrolling
  the terminal. Above the turn's diff there is now the agent's own closing
  sentence for that turn, read straight out of the provider's transcript.
  Nothing is generated and no model is called: every agent already ends a turn
  by saying what it did, and lich only finds that sentence. It earns its place
  on the turn the diff cannot describe — the one that ran the suite, found three
  failures and edited nothing, which used to read as "Nothing changed in this
  window" and no more. The band appears only when there are words to show, and
  scrolls in its own right, so a long report never pushes the file list off
  screen. Read for Claude Code, Codex, Antigravity, opencode, oh-my-pi and Kiro
  CLI; Crush and Cursor CLI report no turn boundary, so they are not offered the
  "Last turn" mode this sits in at all.

### Changed

- **The What's new dialog opens on the release's headline and lists the rest
  as rows.** A release can now carry its own announcement: an alert block
  written under its heading in the changelog (`> [!IMPORTANT]`, the same
  syntax GitHub renders as a callout on the release page) opens the dialog as
  a headline, and a `> [!WARNING]` or `> [!NOTE]` follows it as a callout.
  Below them every entry shows the bold sentence it opens with, and the
  paragraph behind it opens on click, so a release with twenty entries is
  scanned rather than scrolled. The header is one line — name, version and how
  many entries were added, changed and fixed. The update toast is unchanged:
  it says a release exists, and the dialog is where the release speaks.

- **The Linux packages are ~100 MB to download and ~300 MB installed, up from
  ~10 MB.** That is the embedded Chromium: `libcef.so` stripped, the
  resources, the ANGLE GL libraries and the one locale pack the UI uses. The
  `chromium` recommends is gone from the deb, rpm and Arch packages (which now
  compress with xz), and the AUR package now fetches the window as a second
  release asset; `zenity` is the only runtime dependency the installer still
  checks for.

- **"Resolve conflicts" and "Fix CI errors" now open the session they hand the
  work to.** The button wrote its prompt into whichever session happened to be
  active — the one you were last in, on another branch, with nothing on screen
  to say it had happened — or refused outright when there was none, which read
  as having to press "Open in Session" first. It works on the pull request's own
  branch now: the session already there, the parked one resumed, or the worktree
  created and a session opened on it, and that session is brought into view. The
  prompt is written once its agent is at a prompt to take it, rather than into a
  setup script still installing the checkout. The Enter stays yours.

### Fixed

- **A pinned session stays pinned across a park and resume.** Closing it from
  the `lich` command line parked the row, and resuming it brought the card back
  unpinned — in the drag order, close button restored — though nobody had taken
  the pin off. The pin now rides the resume like the label and the model do.

- **The Kiro CLI recap band was empty whenever the agent thought before it
  spoke.** "Last turn" reads the closing words out of the provider's own
  transcript, and Kiro types each block of a message differently — a `text` block
  carries a string, a `thinking` block an object. Reading them all as strings
  failed the whole line, so any turn that reasoned first — nearly every one —
  read as a turn that said nothing, and the band did not appear.

- **On Windows, an answer that named no ticket could close the wrong request.**
  `lich reply "<answer>"` and `reply_to_session` without a ticket close the
  oldest request delivered to that session — but "oldest" was read off the
  clock, and Windows' only moves every ~15.6ms, so two requests handed to one
  session inside a single tick carried the same timestamp and the tie was broken
  at random. Roughly one time in ten, with two errands open, the answer went
  home to the wrong sender, and both senders read a confident wrong report.
  Delivery order is now counted rather than timed, so no clock's resolution can
  flatten it. Linux and macOS have a fine enough clock that this was never
  reachable there.

## [0.44.0] - 2026-09-03

### Added

- **Kiro CLI is the eighth provider.** Point lich at `kiro-cli` and it runs in a
  card like any other agent: resume by conversation id, the plugin's reports for
  what a session is doing and which files it touched, its MCP tools for driving
  the sessions beside it, and a sandbox that still reaches its login. The footer
  draws a context ring for it — Kiro records the share of the window a
  conversation occupies — but no cost: Kiro meters spend in credits rather than
  dollars, and its own footer is the only place that figure can be read. Two
  things a Kiro session does differently are in `docs/ceilings.md`: it runs an
  agent lich installs rather than `kiro_default` or one you set yourself, and
  with skip-permissions on it still opens on Kiro's own trust confirmation once.

- **oh-my-pi, opencode and Crush sessions now show what they cost.** All three
  price every turn as they run it, but none of them records the model's context
  window, and the footer read that as nothing to show — so a session spending
  real money showed an empty corner. The cost now stands on its own: the figure
  is the provider's own, exactly as its own interface reports it, and the
  context ring simply is not drawn. Six of the eight providers are now on the
  readout, and `docs/ceilings.md` carries the table of which rung each one is on
  and why.

- **`lich cost` totals what a project or a window of time has spent.** The cost
  figure was per session and nothing summed it, so the only way to ask what a
  project cost this week was to read the cards one at a time and add them up.
  The command reports a row per project with `--project`, `--provider` and
  `--since 7d` narrowing it, and `--json` / `--csv` taking the number out of
  lich. The total always says how many sessions it could **not** price: with
  any of those it is a lower bound, and a sum that quietly omitted them would be
  the one thing that makes the number not worth reading.

- **A Codex session shows its cost on a machine with no network.** The price
  table shipped in the binary carried Claude models only, so a Codex cost
  appeared only once the remote refresh had landed — never, on a machine that
  cannot reach it. OpenAI's rates now ship beside Claude's; the refresh still
  overrides them when it runs, so the cost is at worst stale by a release
  rather than missing entirely.

- **lich opens in the browser you actually have.** The window used to be
  launched from a short list of binary names, so a machine running Vivaldi —
  Chromium-based, `--app` mode and all — got nothing at all. Resolution is now
  a ladder: `--browser` / `LICH_BROWSER` pin one outright, then the desktop's
  own default browser when it is Chromium-family, then a scan that knows
  Vivaldi, Brave, Edge, Thorium and ungoogled-chromium alongside Chromium and
  Chrome, then Flatpak (the profile moves inside the sandbox, where it can be
  written). `lich doctor` and `lich rage` name the browser *and* the step that
  found it, so a window in the wrong browser is one line to diagnose.

- **No Chromium-family browser is no longer a dead end.** lich hands its URL
  to whatever browser is installed, raises a desktop notification saying it is
  running and where, prints the URL, and goes on serving until it is stopped.
  The window of its own is what is lost — Firefox has no `--app` equivalent —
  not the product. With no browser at all, the dialog carries the URL instead
  of lich exiting in silence.

### Changed

- **The hands-on tooltip now says what the clock actually heard in that
  session.** It described every session the same way — typed at, reporting, or
  running a turn — but a Crush or Cursor CLI session never opens a turn, so on
  those cards the sentence named something that does not happen there. Those
  two now read "typed at, or reporting a tool call"; every other session keeps
  the wording it had.

### Fixed

- **The merge dialog has room for the commit message it is editing.** Squashing
  a pull request opened a dialog sized for a sentence: the subject ran off the
  end of a one-line field — taking the PR number with it — and the body showed
  four lines of a ten-line description. The dialog is wider now, the subject
  wraps so the whole title is visible (⏎ still merges), and the description
  grows with what it holds, up to half the window.

- **A pinned session is at the top of the sidebar again.** Split groups were
  drawn above the pinned block, so a project with a split pushed the pinned
  card below every wall — the one thing a pin promises. Pinned is now the first
  block, whatever else the project holds.

- **A split with one session left ends instead of lingering.** Closing or
  removing panes until a single session remained left it under a split header,
  alone, with no way back to its checkout. A group now ends when fewer than two
  sessions are left in it and the survivor drops back among its worktree's
  cards; nothing is closed by it.

- **Sidebar blocks reorder in one list.** Splits could only be dragged among
  splits and checkouts among checkouts, so neither could ever pass the other.
  Every block but the pinned one — which stays first — now drags freely among
  the rest, and dragging cards inside a checkout works again when one of its
  sessions is showing on a split.

- **A Crush card's hands-on time now counts the work, not the typing.** The
  clock beat on the session-state report, and Crush reports no state — so an
  hour a Crush session worked while you watched read as the few seconds you
  typed into it. Every hook a session sends now beats it, and Crush's one hook
  event fires once per tool call, which puts its figure on the same rung as
  Cursor CLI's. Nothing to reinstall: the reports were already arriving.

- **A cost lich cannot work out now says so instead of vanishing.** The footer
  used to simply drop the figure whenever a session could not be priced, which
  reads as a session that has spent nothing. It now shows `$—` with a tooltip
  naming the reason: a conversation that switched models carries one running
  token total over both and no rate can attribute it, and a model with no known
  price is one neither the rates in this build nor the refresh have reached.
  Turning the readout off, and a subscription, still show nothing at all: that
  is the design, not a failure.

## [0.43.1] - 2026-09-01

### Fixed

- **A pane's × takes it off the wall again.** The pane header is also the handle
  that drags a pane to another cell, and it took the pointer for that drag the
  moment one went down anywhere on it — including on its own ×, whose click the
  capture then swallowed. The button did nothing, said nothing. A gesture that
  starts on the × is the ×'s now, and the drag begins only on the header itself.

- **A missing browser now says so on screen.** lich opens its window in a
  Chromium-family browser installed on the machine — a deliberate decision
  (no Electron, no bundled runtime). Launched from a desktop launcher without
  one, it used to die in silence, the explanation only in a terminal nobody
  had open. That failure now raises an error dialog naming what is missing
  and where the log is, the AUR package checks for a browser at install time,
  and INSTALL.md spells the requirement out. (#409)

## [0.43.0] - 2026-08-31

### Added

- **A review note that belongs to no line.** Comments collected while reading a
  review anchor to the lines they were written on, and some of what you want to
  say does not: that the four notes are one bug, that the approach is wrong
  before any of the lines are. The batch's strip now takes a note about the
  whole change, which travels in the same prompt as the rest, in the order you
  wrote it. Offered once there is a batch to join — a remark with nothing else
  pending is a sentence the session's own prompt already takes.

- **Walls of sessions, as many as you keep.** Watching an agent used to mean
  watching nothing else: the cards say what every session is *doing*, and only
  one of them ever showed what it was *saying*. A card's menu now offers **Show
  beside**, which puts that session on a wall next to the one you are in —
  <kbd>Ctrl/Cmd+Shift+G</kbd> adds the next free card,
  <kbd>Ctrl/Cmd+Shift+F</kbd> moves the cursor along, and clicking a pane
  focuses it. lich lays the panes out itself, from how many there are and how
  much room the window has: eight on a 34" ultrawide land four across and two
  down, the same eight on a laptop come out two across, and lich declines the one
  that would leave them all too small to read.
  A wall is a group you made and named, and a project holds as many as you like —
  an orchestrator with the three worktrees it spawned is one, the next
  investigation with its own is another. That first one takes a single click:
  a session that handed work to others offers **Show beside its 3 delegates**,
  which builds the wall around it, named after it. A delegate you had already put
  on another split stays where it is, and lich says how many did. Each gets a block of its own at the top
  of the sidebar, so you read its membership instead of rediscovering it: fold
  it, drag it above the others, rename it or take it apart from its header, and
  drag a card inside it to rearrange the panes. Opening a session that is on no
  wall shows it on its own and sets every wall aside, whole, until you go back to
  one of their sessions. A session can be on one wall at a time, so putting one
  on a second asks first, naming the group it would leave and whether that group
  ends with it. A pane is a view of a card, never a session of its own: its ×
  stops showing that session and closes nothing, and closing the session itself
  hands its room back to the rest.

- **The pull request screen hands its current problem to the session.** Red CI
  meant reading the Checks tab, opening each failed job in the browser and
  typing the names back into the terminal yourself; a branch that would not
  merge meant saying so by hand. The header now carries one button for whatever
  is actually in the way — **Resolve conflicts** while the branch conflicts with
  its base, **Fix CI errors** while checks are red — and writes it at the
  agent's prompt, naming each failed check and where to read its run (the first
  eight, and how many were left out). It is written, never sent: the Enter is
  yours, and lich neither re-runs the checks nor asks a second time. Nothing is
  drawn when nothing is wrong — that state is the Merge button's.
- **Read the lines a diff left out, without leaving the diff.** git prints three
  lines of context either side of a change, so judging one usually meant opening
  the file somewhere else. Every gap between two hunks — and the run above the
  first one — now carries a row saying how many lines are hidden there, and one
  click pulls them in where they belong, numbered and highlighted like the rest.
  Nothing is fetched until you ask for it, one gap at a time, and the diff itself
  is never cropped: the hunks stay whole, so nothing can be hidden by what you
  chose to open. It works on the review dock's working tree and last turn, and on
  a pull request's Files changed — including a pull request whose branch this
  clone has never fetched.
- **The footer says how long you have been at a session.** Beside the cost, each
  session now carries the time it has actually been worked on — `$4.20 · 1h12m`,
  or just `1h12m` where the cost readout is off. It is not how long the card has
  been open: the count only moves while something is happening in the session —
  you typing at it, the agent reporting in, or the agent's own output while a
  turn is running — and any gap longer than fifteen minutes counts as time away
  and adds nothing at all, so a session left open overnight reports the hour you
  worked rather than the fourteen it sat there. The total is kept with the
  session, so it survives a restart of lich and a parked worktree's resume, and
  every provider that reports a state counts a turn you were not watching. Crush
  reports none, so its sessions count what you typed and no more.
- **Codex sessions get the same cost readout Claude Code has.** The footer's
  "And cost" rung, and the spend-ceiling colour beside it, were Claude Code
  only — Codex's Settings pane didn't even offer the option. A Codex rollout
  reports its running token total on every turn, and lich now prices that the
  same way it prices a Claude transcript: the number stays absent, never
  guessed, until the model it ran is one lich's price table knows — and a
  conversation you moved to a different model with `/model` keeps it absent,
  because that one running total covers both and the rollout never says which
  tokens are whose.

### Changed

- **Loosening a safety setting asks once; tightening one never does.** Both
  standing safety ladders in Settings — how far a provider runs without asking,
  and which of its sessions run confined — were written the moment you clicked a
  rung, in either direction. Climbing to a riskier rung now confirms first, and
  says what that rung actually leaves running on your machine. Coming back down
  is written straight through, as is clicking the rung you are already on:
  turning an automation off must never be the harder direction.
- **Installing a coding agent no longer means restarting lich.** lich looked for
  the agents on your machine once, at launch, so installing one while lich was
  open changed nothing until you closed everything and started again — and the
  first-run screen for a machine with none said as much. **Settings › Providers**
  and that screen now both carry **Check again**, which re-runs the search on the
  spot. One limit stays: the search covers the directories your shell's `PATH`
  had when lich started, so an agent installed somewhere new to it still needs a
  relaunch, or its path typed into Settings › Providers.
- **An agent lich cannot find now links to its own install page.** Every "Not
  found on PATH" row in Settings › Providers, and every name on the no-agents
  screen, opens the page that documents installing that CLI.
- **A machine with no agent installed opens a terminal instead of a dead card.**
  **New session** used to fall back to Claude Code whatever was installed, so on a
  machine with no agent it opened a card that died on
  `claude: command not found`. It now opens a shell — where the install command
  from those links can be pasted — and says so before you press it.
- **The new worktree can be named in plain words.** The name field only ever
  took a branch name: anything with a space in it was refused as invalid, so
  naming the work meant inventing the hyphens yourself, and leaving the field
  blank handed the branch a name like `calm-glacier` — which is fine until it
  is the name on a pull request, and renaming a branch after the PR is open
  closes the PR. Type what the work is instead — `fix the auth redirect` — and
  the branch becomes `fix-the-auth-redirect`, shown under the field before
  anything is created. A name git already accepts is still used exactly as
  typed, and a blank field still auto-generates one.
- **A project tab comes back to the screen you left it on.** Stepping over to
  another project and back always dropped you onto the first project's
  terminals, whatever you had been reading there: its Settings, the pull request
  you had open, the list of them. Each tab now returns to the screen its project
  was last showing, and to its terminals only when that is where you were.
- **Claude's plan gauge reads the window your account is actually locked to,
  and says so when spending is blocked.** The footer used to guess which window
  to show by picking whichever one read fullest; it now defers to the account's
  own verdict on which window is binding, falling back to the fullest only when
  the account carries no such verdict. A window your plan has locked past its
  reset used to read as a bare, misleadingly spendable percentage — it now says
  **Locked**, with the reason in a tooltip.

### Fixed

- **A worktree on a remote base no longer hangs, misreports, or takes your
  upstream.** Three faults in the one step that fetches the base before the
  checkout. The fetch is the only part of creating a worktree that touches the
  network, and it ran with no time limit and no way to refuse a prompt: a remote
  that wanted a password or an ssh key passphrase left the dialog waiting for an
  answer nobody could give it, for as long as lich stayed open. It now gives up
  after a minute and says so, and never waits on a prompt in the first place.
  The new branch was also made to track the base, so a plain `git pull` in the
  session's terminal merged the base branch into the work and `git status` read
  the work as "ahead of origin/main" — the branch is now left with no upstream,
  which is the first push's to set. And a repository that only tracks some of
  its remote's branches — anything cloned with `--single-branch`, or a remote
  added with `-t` — lets that fetch report success while writing no branch ref
  at all; the checkout then failed with "git could not complete the operation",
  which named nothing you could act on. lich now checks the ref itself and says
  which one the repository does not keep. A base is also resolved by its full
  ref now, so a repository that happens to carry a local branch named
  `origin/main` no longer makes every remote base ambiguous and unusable.
- **A worktree you made yourself is never deleted by lich.** git lists every
  worktree of a repository, so one you created by hand shows up in lich's picker
  and hosts a session like any other — and closing that session used to offer to
  remove the checkout, which deleted your directory, and with "force" the
  uncommitted work in it. lich now only ever removes the worktrees it created
  itself: closing the last session in one of your own parks the session for a
  later resume and leaves the checkout exactly where it is, and the close dialog
  says so instead of offering an answer that would take it away.
- **A file preview stays inside the checkout it was opened from.** A repository
  may ship a symlink pointing out of its own tree, and clicking one in the file
  list quietly previewed whatever it landed on — a file from somewhere else on
  the machine, shown as though it were the project's, and described by the diff
  beside it as something else entirely, since git records such an entry as its
  target text rather than the target's contents. The preview now says the path
  leaves the checkout instead of following it. Links that stay inside the tree
  read exactly as before.
- **An agent installed under a version manager (nvm, fnm, …) is found again.**
  lich reads your shell's rc file to learn the PATH it needs, but ran it with
  its input piped rather than attached to a terminal — so an rc file that only
  runs its body when it detects an interactive terminal (the common guard
  around a version manager's setup) skipped straight past it, and the PATH lich
  picked up never gained the version manager's Node or the CLIs installed under
  it. Providers under a version manager now show up in Settings › Providers on
  the first check.
- **A git or gh call can no longer wait forever on a question nobody sees.**
  Started from a terminal, lich hands that terminal to every git and gh it runs,
  so a call that stops to ask for a username asks there — behind the window,
  with nobody reading it — and the screen waiting on that read never gets an
  answer. Neither is allowed to ask now: the call fails and says so. A
  credential helper or an askpass program still answers as before, which is how
  a machine set up for this answers with nobody typing.
- **A call that runs out of time comes back.** The deadline on every call lich
  makes to the network — eight seconds to read a pull request, ninety to check
  one out — bounded the command and not the call: anything git or gh left
  running behind it held the output pipe open, and lich went on waiting for as
  long as that process lived, deadline or none. The deadline now ends the call
  itself.

- **The Linux launcher no longer says "lich" twice.** The packaged desktop entry
  carried a name and nothing else, so an application menu with a second line to
  print about an entry had nothing to put there and repeated the name as its own
  description. It now carries both of the lines a menu may look for — what lich
  is, and what it does — so it reads the way every other application on the
  machine does.

## [0.42.0] - 2026-08-27

### Changed

- **Settings comes back the way you left it.** Stepping out of Settings — into a
  session, into another project — used to reset the whole screen: it reopened on
  Providers with the search box emptied, however deep into a provider's
  configuration you were, and every pane read the machine again from scratch
  behind its own blank state. The Sandbox pane in particular drew nothing at all
  until it had asked whether this machine can confine a session. Now the pane you
  had open and what you typed to find it are remembered, and the answers each
  pane is about — your gh accounts and this project's chosen one, the sandbox
  backend and what your ssh agent holds, the installed fonts, every stored
  setting behind a switch, path and rung — paint from the last one while a fresh
  one is fetched underneath. Nothing is shown as newer than it is: every read
  still runs on every visit, and a reload starts from nothing.
- **The right dock comes back the way you left it.** Flipping between **Code**
  and **Review** — or closing the dock and reopening it — used to throw the
  panel away whole. The Code tab lost the filter you had typed, the folders you
  had opened, the file you were previewing and the row you were on, and re-read
  the whole tree from git to show you a collapsed root; the Review tab dropped
  back to **Working tree** every time, so reviewing turn by turn meant picking
  **Last turn** again all day. Now each checkout keeps its own browse — filter,
  folds, preview and marked row — and paints from the last answer while a fresh
  one is fetched underneath, and the source you picked is remembered across
  sessions. A session whose provider never reports its state still has no turn
  to bracket, so it is shown the working tree and never a switch it cannot use.
  A reload still starts from an empty browse.

- **The pull request screen comes back the way you left it.** A review
  interrupted — another project, the terminal next door, a branch to check —
  used to cost the whole screen: five gh round-trips behind a skeleton, the
  filter box emptied, the quick filter and the tab reset, and the pull request
  you were reading swapped for whatever the checkout's own branch had open.
  Now the filter text, the quick filter and the tab you were on are remembered,
  each project reopens on the pull request it was showing, and the list, the
  detail, the conversation, the diff and the checkouts paint from the last
  answer while a fresh one is fetched underneath. Nothing is shown as newer than
  it is: the screen still re-reads on focus, the Refresh button still asks
  again, and a reload starts from nothing.
- **The sidebar remembers which session groups you folded.** Folding a worktree
  block used to last only as long as the list it was drawn in: collapsing the
  sidebar to its rail, or switching to another project and back, unfolded every
  block again — so somebody working across several worktrees refolded the ones
  they were not in on every trip. A fold is now remembered per project and per
  checkout, and the two blocks every project has in common — its root sessions
  and its pinned ones — no longer share a fold across projects.
- **The Files changed tab keeps the file you jumped to.** Every other tab of a
  pull request replaces that one outright, so a walk to Conversation and back
  used to clear the changed-files tree's mark and leave a long review with
  nothing saying which file it had reached. The mark is now remembered per pull
  request, and comes back with the tab. Where the diff was scrolled to is not
  remembered — the tab reopens at the top, as it always has.

### Fixed

- **A task sent to another session on Windows is sent, not left sitting at its
  prompt.** Handing work to a Codex or Claude Code session on Windows pasted the
  message and then failed to press Enter behind it: the request sat unsent on the
  target's screen, and the sender waited out a ticket nobody had been asked
  anything. Windows terminals hand a program key presses rather than the bytes
  written to them, so the message arrives there as a burst of typing rather than
  as a paste, and every agent's prompt has a rule for that — an Enter arriving
  inside the burst is a new line in the message, not "send it". lich now waits for
  the target to finish taking the message in before it presses Enter, however long
  that takes, instead of counting a fixed moment from its own side.
- **What you were typing on a pull request stays typed.** A description being
  rewritten, a comment being composed and a reply to a review thread all used to
  be destroyed by a click on another tab — go and check a line in Files changed,
  come back, and the box was empty with nothing said about it. The same went for
  folding the file a thread was on, and for a new commit landing while you wrote:
  the diff redraws, and the reply went with it. All three now survive every one
  of those, and leaving the screen entirely. They are still held in the page, so
  a reload starts fresh — what is gone is losing them to a tab you clicked on
  purpose.

- **Opening Settings › Sandbox no longer blanks the whole lich window on a
  machine with no ssh agent.** That pane lists what your agent holds beside the
  switch that hands it to a confined session. Asked on a machine with no agent
  running, lich answered with nothing at all rather than an empty list, and the
  pane threw reading a length off it — which takes the entire window with it,
  not just the pane: the sidebar, your open terminals and the screen you were
  on all vanish, and navigating does not bring them back. Only reloading the
  window does. It hit any machine that *can* confine a session but has no
  `SSH_AUTH_SOCK` — a plain Linux desktop without an agent started for the
  login — and it was reachable from v0.41.0. The list now reads "Nothing
  loaded.", which is what it always said for an agent holding no keys.

## [0.41.0] - 2026-08-25

### Added

- **The Review panel can narrow to the last turn.** A session that reports its
  state gains a switch above the file list: **Working tree** is the panel you
  already had — everything uncommitted — and **Last turn** shows only what
  changed on disk while that session's last finished turn ran, with the diff,
  the comment batch and the file actions all working as before. It is a window
  of time and not an attribution: a formatter, an editor open beside lich and
  your own hands all land inside it, which is what the panel says. A turn that
  changed nothing says so in as many words, and a turn nobody recorded says
  something different — the two are never shown as each other. Sessions whose
  provider reports no state at all (Crush today, Cursor CLI until its plugin
  lands) have no turn to bracket, so the switch is simply absent there.
- **Cursor CLI runs as a session.** Cursor's `cursor-agent` joins Claude Code,
  Codex, Antigravity, opencode, oh-my-pi and Crush in Settings › Providers: a
  session of its own, resumed after a restart, run without permission prompts if
  you turn that rung on, told which model to run, and confined by the sandbox
  with its credentials, its MCP registrations and its chats still reachable.
  If you have the lich plugin installed in Claude Code, a Cursor card also
  refreshes its git status as it edits, with nothing to install: Cursor runs
  every Claude Code hook on the machine, so it borrows that install and shows its
  version. What Settings › Plugin installs for Cursor is the one thing that route
  does not carry — lich's own tools — so a Cursor session can open, message and
  close the sessions beside it. It refuses while Claude Code has no plugin, and
  it offers no update of its own: that is the Claude Code row's button, one line
  up. A Cursor card shows no spinner and no bell, and keeps the name you gave it:
  the CLI raises no start-of-turn or end-of-turn event, so lich would have had a
  spinner it could never turn off.
- **A terminal entrypoint works on Windows.** Setting one on a shell card saved
  the value and then opened a bare prompt anyway, with nothing on screen saying
  the setting had not been used. The command now runs, and the prompt you land
  in afterwards is the same shell process rather than a second one — so the
  card's path line follows a `cd` the way it does everywhere else. On Windows
  the command also sees your `$PROFILE`, which the Unix `-c` equivalent does not
  load: an alias you defined there can be an entrypoint.

### Changed

- **A Windows session opens in PowerShell, not `cmd.exe`.** lich read `COMSPEC`
  the way it reads `$SHELL` on Unix, and that variable is set on every Windows
  box and always names `cmd.exe` — so the shell a Windows user got was never one
  they chose, and there was no way to choose another. A shell session now opens
  in PowerShell 7 (`pwsh.exe`) when it is installed and in the `powershell.exe`
  that ships with Windows otherwise. `cmd.exe` is still what runs a provider
  shipped as a `.cmd` or `.bat`, which is a limitation of `CreateProcess` rather
  than a shell anyone is dropped into.
- **What lich writes for a Windows shell is quoted for PowerShell.** A file
  dropped on a session and a terminal editor opened from one both wrapped the
  path in double quotes for `cmd.exe`. A path that `cmd` could not express at
  all — one holding a `"` or a `%VAR%`, or ending in a backslash — was refused
  outright, and Open in editor silently fell back to the file's default handler
  instead. PowerShell can express all three, so the refusal is gone with the
  shell it was written for. Copy send command follows the same rule: a card
  named with an apostrophe now pastes back as one argument on Windows as it
  already did everywhere else.

## [0.40.1] - 2026-08-24

### Fixed

- **Settings › Antigravity no longer reports the binary it runs as missing.**
  The Binary block asked $PATH for the provider's id, which is the command for
  every provider but this one — Antigravity ships as `agy` — so a working
  install opened on `not on $PATH — Sessions will not start until this is
  fixed`, beside sessions that were starting perfectly well. The block now asks
  for the executable a session actually spawns.

## [0.40.0] - 2026-08-23

### Added

- **Antigravity CLI runs as a session, like every other provider.** Google's
  `agy` joins Claude Code, Codex, opencode, oh-my-pi and Crush in Settings ›
  Providers: a session of its own, resumed by `--conversation` when a card comes
  back from a restart, run without permission prompts if you turn that rung on,
  confined by the sandbox with its `~/.gemini` credentials still reachable, and
  told which model to run. The companion plugin installs there too — reporting
  the session id, the spinner, the title and the git-status refresh — and the
  same install registers lich's own tools, so an Antigravity session can drive
  the sessions beside it. Two things it does not have, both by its own design:
  no lich briefing in its system prompt (it takes no append flag at spawn) and
  no context ring in the footer (it files a conversation as a database rather
  than as a transcript lich can read).
- **A session's card hands out the command that reaches it.** Naming a session
  is what makes `lich send` usable from another terminal, but the name lived on a
  card in the window and the line had to be retyped from memory, quoting
  included. Copy send command puts the whole invocation on the clipboard, with
  the label quoted for the shell — so a card called `the $PATH bug` pastes as one
  argument rather than as three words and an empty variable. The project is named
  in the line only when another session holds the same label, which is the one
  case `lich send` cannot resolve without it.
- **A waiting card now says what it is waiting for.** A session blocked on you
  wore the same amber bell and the same "Waiting on you" whether it wanted
  permission to delete a directory or an answer about which file to touch — the
  only way to tell was to open it. The card and the toast now carry the question
  itself, in the words the agent used. Claude Code sessions say it in a sentence;
  Codex and opencode name the tool or permission being asked about, which is
  coarser and still enough to pick the card; oh-my-pi and Crush report no block at
  all, so their cards keep the line they had.
- **Closing a session no longer throws it away, and the palette has a History
  tab to find it in.** A closed session used to be gone for good unless it lived
  in a worktree you chose to keep; now every close parks it, and `Ctrl+K` →
  History lists what you have closed, newest first, across every project — the
  closed ones included. Each row names the session, the agent that ran it, the
  project, the branch its checkout is on and when you closed it, and the search
  narrows on all of those, so "the conpty thing, three weeks ago" is a query and
  not an archaeology dig. Enter resumes: the card comes back where it was and
  picks the conversation up rather than starting cold. A row whose checkout was
  removed behind lich's back says so and offers to forget it instead.
- **Sessions can be renamed from the command line and from an agent's own
  tools.** Renaming a card was a thing only the window could do; `lich rename
  "the login bug"` now renames the session the command runs in, `lich rename
  auth-fix "the login bug"` renames another one, and the `rename_session` tool is
  the same for an agent — which is what lets a worker's card say what the work in
  it is rather than the number it was born with. The name becomes the user's
  either way: the provider's auto-title never overwrites it again. A name another
  session in that project already holds is refused, because two sessions under
  one label is the one thing `lich send` cannot resolve.
- **The session sidebar filters.** With a dozen cards open across three
  checkouts, finding the two you are actually shepherding was a scan. A
  magnifier beside New Session opens a field that narrows the list as you type,
  matching a card's name or the checkout it runs in — so typing a worktree name
  keeps that whole block. Unlike the command palette, which jumps once and
  closes, this one is held while you work: the surviving cards stay live, with
  their status rings, their close buttons and everything else. A group with
  nothing left drops out entirely, the session you are looking at stays visible
  whether it matches or not, and the filter is never narrowing the list out of
  sight — it clears when you close it, when you collapse the sidebar and when
  you switch project, and it is never restored on a restart.
- **A session's card now shows the ticket it is answering.** Hover a card with an
  open request and the tooltip names the other end and the ticket number, and on
  the side that owes the answer it spells the command that sends it home. Until
  now the number was written down in exactly one place — the message typed at the
  prompt — so a session whose context was compacted past it left nobody, agent or
  person, able to close the errand.
- **A confined session can push and use `gh` again, if you let it.** The sandbox
  gives a session an empty home, which takes the ssh agent and gh's keyring with
  it: `git push` has nothing to sign with and `gh` opens on a login prompt. Two
  switches hand each one back, separately and off by default — the ssh agent, so
  a push authenticates without any key entering the sandbox, and a GitHub token,
  so `gh` works as the account the project already answers as. They are separate
  because they open different doors: wanting `gh` to work is not wanting to hand
  over your ssh keys. The agent switch lists the identities loaded in your agent
  right beside it, because a session holding that socket can sign with every one
  of them, against any host — not only the key you had in mind.
- **Settings has a Sandbox pane.** Everything about confining sessions now lives
  in one place: whether this machine can confine at all and what it uses to do
  it, the rung for each provider you have enabled, and the two grants above. The
  rung used to be repeated inside every provider's own section, so a machine with
  several enabled drew the same ladder several times — and on a machine with no
  bubblewrap the control simply vanished, leaving the question unanswered instead
  of answered.
- **A keyboard shortcut can now be left unassigned.** Settings › Hotkeys gained a
  clear button beside each binding's reset, because every chord the window claims
  is a chord the agent's TUI in the terminal never sees, and rebinding lich's
  action onto some key you will never press was the closest thing to giving one
  back. Cleared, the action holds no chord at all: it fires on nothing, collides
  with nothing, and the keypress falls through to the session underneath. The
  shortcuts sheet reads it as unassigned rather than naming a default it no
  longer answers to, and reset still puts that default back.
- **A card can open its own checkout.** Right-click a session and *Open in
  editor* opens its folder in `$VISUAL`/`$EDITOR` — a terminal editor lands in a
  new shell session at the checkout, the same as opening a single file from the
  files panel — while *Open folder* shows it in the system file manager. Getting
  to a worktree from outside lich meant reading the path off the card and typing
  it somewhere else, and a worktree path is exactly the kind nobody types twice.
  A card whose checkout was removed behind lich's back says so instead of
  launching at nothing.

### Changed

- **A card's git readout costs half of what it did.** Every second, each checkout
  on screen spawned six `git` children to answer one status badge — and on a
  normal repository most of that was process startup rather than work. One
  `git status --porcelain=v2` reports the branch, the HEAD commit and every dirty
  file in a single call, so a tick is three children now: measured here on git
  2.55, a small worktree fell from 21.2 ms to 13.4 ms per read (20.1 ms to 12.6 ms
  of CPU), and a 50,000-file checkout with 200 dirty files from 101.8 ms to
  66.4 ms (202.7 ms to 168.2 ms of CPU). Nothing about the badge changes.
- **`lich reply` no longer needs the ticket.** Called with the answer alone —
  `lich reply "<your answer>"`, or `reply_to_session` with no ticket — it answers
  the request open against the calling session, so an agent that has lost the
  message naming the number can still get its answer home. With several requests
  open the oldest delivered is the one closed, and naming the ticket is still the
  way to pick a specific errand.
- **Building lich from source now needs Go 1.27.0.** The pin stays exact so that
  every release binary carries the current toolchain's own security fixes, and
  the module is what CI reads its Go version from. `GOTOOLCHAIN=auto` — the
  default — fetches 1.27.0 on its own; a build pinned to `local` on anything
  older will refuse the module.
- **The cost readout scans a transcript about three times faster.** Nothing in
  lich changed: Go 1.27 rebuilt `encoding/json` on top of its v2 implementation,
  and the per-line decode that prices a session went from ~90µs to ~27µs on a
  full assistant turn, allocating 2 objects where it used to allocate 13. A
  project whose sessions carry long transcripts feels it on every refresh.
- **A `lich rage` bundle now names the goroutines that leaked.** `goroutines.txt`
  carried every stack in the process, leaving whoever read it to work out which
  of a few hundred was the one still waiting on something nobody will ever send.
  The dump now ends with a second section holding only the goroutines blocked on
  a channel, mutex or WaitGroup that no runnable goroutine can still reach —
  which is the shape of a window that stopped updating while the process stayed
  alive. An empty section is the answer too: the hang is somewhere else.
- **A finished turn now says whether you have read it.** A session that came back
  while you were away wears the same solid green ring as one you dealt with
  twenty minutes ago, which is the one question that ring exists to answer. It
  now fades once you have actually watched that session's card — and only that
  card, so a sidebar of finished agents shows at a glance which results nobody
  has collected. The project tab badge and the notifications list read the same
  mark, so a session cannot be news in one place and read in another.

### Removed

- **macOS builds no longer run on Big Sur or Monterey.** Go 1.27 dropped every
  macOS before 13 Ventura, so the cask now declares that floor and Homebrew
  refuses the install on an older machine rather than handing it a binary that
  cannot start. Nothing in lich itself needs 13 — the floor is the compiler's,
  and it moves with the next Go bump.

### Fixed

- **A Claude Code session's context readout now follows a `/compact`.** The
  percentage came from the newest assistant message in the transcript, and a
  compaction writes none — so a card that had just been emptied from 236k to 13k
  went on reporting 24% full until the next reply landed, which is exactly the
  moment the number is read. The compaction boundary is now what the readout
  takes its count from when it is the newer of the two, for an automatic
  compaction as much as a manual one; the model, which that line does not record,
  still comes from the last message that named one. The cost readout is unchanged
  — it sums assistant messages and never saw the boundary.

- **One session's output can no longer freeze every other session's.** Each session
  already had its own queue, so a card producing faster than the window could draw
  it backed up alone. One socket carries them all, though, and a session's turn to
  write held a lock the others queued on — so whenever a write to the window
  stalled, every card in the workspace stopped updating with it, for up to five
  seconds at a time, however quiet those sessions were. The socket now belongs to a
  writer of its own: a session hands over its output and goes back to work, and a
  stalled window costs the connection rather than the workspace. Nothing is
  dropped — output the socket refuses still crosses on the event bridge, in order.
- **The plan gauge now reads the account the session in front of you actually
  spends.** A project pointed at a binary of your own — a wrapper exporting
  another `CLAUDE_CONFIG_DIR`, or an OAuth token for a second account — still had
  its footer showing what lich's own login had left, which is a number about
  somebody else's plan and no way to tell. The reading is now taken against the
  environment the session's own process runs with, so each card reports the
  subscription it is spending, and two accounts on one machine no longer read as
  one. A session whose login is a long-lived token (`claude setup-token`) is
  measured through a one-token request, since the usage route refuses a token
  that can only infer; a session pointed at another API host or running on an API
  key shows no gauge, having no plan to report — and that now counts a machine
  whose *own* environment carries one, which used to be read as a subscription
  and drawn as a full gauge for a plan nothing on that machine was spending. On
  macOS and Windows, where the environment of another process is out of reach, a
  session running a configured binary shows nothing rather than the wrong
  account's numbers. Codex sessions follow the same rule through `CODEX_HOME`.
- **A keystroke no longer waits on a batching window that has nothing to batch.**
  A session's output is collected into short windows so a burst — a full-screen
  redraw, a build log — reaches the window as a couple of frames instead of
  dozens. That window was charged to every write, the echo of a single keypress
  on an otherwise silent terminal included, where there is no burst to collapse:
  the character sat for the full 8 ms before it appeared. The first write after a
  quiet window now goes out at once, and the window still batches everything the
  burst piles up behind it — a lone write's echo went from 8034 µs to under 2 µs.
  A hidden session is deliberately unchanged: it does not paint, so it has no
  latency to protect and batches as hard as before.
- **Removing a worktree no longer fails when the agent in it has just exited.** A
  session's terminal is released twice — once by the close you asked for, once by
  the reap of the process that ended — and whichever of the two arrived second
  reported the handle as already closed. Closing a card ignored that, but removing
  a checkout reads it as a failed close and stops before it touches git: the
  worktree stayed on disk, its row stayed on screen, and the only account of why
  was an error naming `/dev/ptmx`. The hang-up now happens once, and both callers
  are told what it did. Windows already closed once, where a second one costs more
  than a message.
- **A turn you interrupt no longer spins forever.** Pressing Esc or Ctrl+C to stop
  an agent mid-turn left its card spinning until some later turn happened to
  finish — Claude Code, Codex and oh-my-pi all say nothing at all when a turn is
  stopped, so the last thing lich ever heard was "working". lich now reads the
  interrupt from the keystroke itself: a lone Esc or Ctrl+C at a session that is
  mid-turn ends that turn and the card goes quiet. It never reads as a *finished*
  turn — stopping is not finishing, so no check, no notification, no tab badge —
  and it never fires for a key pressed at an idle prompt, arriving inside a paste,
  or belonging to an arrow key or a mouse report. Whatever the agent reports next
  still wins.
- **Closing a session hangs up on the agent instead of killing it outright.** A
  card's close sent the process `SIGKILL`, which leaves an agent no chance to run
  its own exit path. Claude Code reads that as a crash: a session killed within
  ten seconds of its first frame counts as a fullscreen renderer that failed to
  start, and two of those turn fullscreen off for every session on the machine —
  the `tui` setting still says `fullscreen`, every session comes up on the classic
  renderer anyway, and only `/tui fullscreen` clears it. A close now sends
  `SIGTERM` and kills only a child that outstays a one-second grace, so exit
  hooks, transcripts and renderer state are written the way they are in any
  terminal. Windows keeps the abrupt close — a ConPTY has no signal to send.
- **A deep file tree is readable again.** A pull request whose paths run
  `src/main/java/br/com/acme/...` spent the panel's whole width on indentation,
  and every file name arrived as an ellipsis with no way to reach the rest of
  it. Directories with nothing in them but the next directory now collapse into
  one row, the tree scrolls sideways when a name still overruns, and the Files
  changed tree drags wider by its right edge like every other side panel — the
  width is remembered. The dock's file browser gets the same three.

## [0.39.0] - 2026-08-21

### Added

- **lich says when git or the GitHub CLI is missing, instead of going quiet.**
  Every branch, diff and worktree on screen is read through `git`, and pull
  requests, checks and PR checkouts through `gh` — but a machine without either
  was told nothing: the readers swallow their failures by design, so the sidebar
  simply showed no branch and the Pull Requests screen no pull requests, with
  nothing anywhere saying why. A launch without `git` now opens with a dialog
  that says what stays empty and offers the download page; the Pull Requests
  screen without `gh` says the same in place of the list. Settings › Version
  Control opens on both tools, each with the path it resolved to — which
  answers the question a machine with two `git` installs actually has — or an
  install button. All three warn that the `PATH` is read at launch, so a tool
  installed with lich open needs a restart. `lich doctor` reports both as well,
  as warnings: lich starts and every session spawns without them.
- **A custom binary can be switched off without being deleted.** Settings ›
  Providers › Binary gives each layer — the project's own override and the
  global one — a switch beside its path. Off, the layer resolves as if it were
  unset and falls through to the layer below, while the path stays written: going
  back to the default and back again is two clicks rather than deleting a path
  and typing it in from memory. A switched-off layer is also no longer checked,
  so a custom binary that has gone missing stops holding the block open and
  colouring it red. Nothing was migrated: a layer with no switch stored is on,
  which is every override configured before this release.

### Fixed

- **A worktree opens on a branch that already exists, instead of refusing it.**
  Every worktree lich made was handed to git as `worktree add -b`, which creates
  the branch — so naming a branch that was already there failed with "A branch or
  worktree with that name already exists", and the only way through was to delete
  the branch first. That is exactly what a prepared branch cannot afford: cut
  from a freshly fetched remote, pushed, linked to a GitHub issue. An existing
  branch is now checked out as it stands, on the New worktree dialog, on
  `lich open --worktree` and on the `open_session` tool alike — naming a branch
  is naming the work on it, which is already how a branch holding a worktree is
  read. The base goes unused in that case: it says where a branch starts, and
  that one already started. A branch checked out somewhere else is still refused,
  and now says so on modern git too, which reworded that refusal and had been
  falling through to "git could not complete the operation".
- **The Files tab browses a folder that is not a git repository.** The tree was
  built from `git ls-files`, so a project opened on a plain directory — notes, a
  scratch folder, a checkout of something that is not git — answered "Not a git
  repository" and offered nothing to read, though every file beside it was
  perfectly readable. Outside a repository lich now walks the directory itself:
  `.git` is skipped, symlinks are left alone, and the listing stops at 20,000
  files, since there is no `.gitignore` out there to keep a `node_modules` out.
  Inside a repository nothing changes — git still answers, ignored files stay
  invisible, and a broken repository still reports its error rather than
  flooding the tree.
- **The Version Control screen no longer answers a missing `gh` with `gh auth
  login`.** Every failure to list your GitHub accounts had that sentence
  appended to it, including the one where `gh` is not installed at all — which
  sent you to authenticate a command that does not exist. The advice gh's own
  failure carries is now the only advice shown, and a `gh` that is installed but
  signed in to nothing says so before it becomes an error.
- **A provider installed by Homebrew is found again when lich is opened from
  its icon.** lich already recovers the environment your shell's rc files
  export, but a bare command name is resolved against the process's own `PATH`,
  which a launch from Finder or a desktop entry inherits from the session
  manager — without Homebrew's prefix, or any other directory an rc file adds.
  Codex installed with `brew install` was reported missing, and a session
  configured to run it could not start; the same launch from a terminal worked.
  The recovered `PATH` is now pinned into lich itself, so detection, the spawn
  and the Chromium search all read it.

## [0.38.0] - 2026-08-19

### Added

- **Six more keyboard shortcuts, all aimed at the session sidebar.**
  `Ctrl+Shift+B` opens the worktree dialog — the New session menu's **Worktree**
  item, reached without the menu — and the active session's own card actions get
  the rest: `Ctrl+Shift+E` renames it in place, `Ctrl+Shift+X` closes it,
  `Ctrl+Shift+K` pins or unpins it, `Ctrl+Shift+L` opens a terminal in its
  directory, and `Ctrl+Shift+H` opens the delegate picker. A collapsed sidebar
  opens first, since none of that chrome lives in the rail, and a shortcut the
  card does not offer — closing a pinned session, delegating from a terminal —
  is declined rather than silently doing nothing. All are listed in the
  shortcuts overlay (`Ctrl+/`) and rebindable in Settings › Hotkeys.
- **The terminal search chord is documented.** `Ctrl+F` has always opened the
  session's search bar; the shortcuts overlay and Settings › Hotkeys now say so,
  under a **Terminal** heading beside the chords passed through to the agent.

### Changed

- **The command palette leads with the sessions worth interrupting.** Its `All`
  view now lists the sessions holding a turn first and the plain shells last,
  so a project of parked terminals no longer fills the list ahead of the agent
  that is actually running. It shows five rows per group instead of three, and
  closed projects moved out of `All` into the `Projects` tab, which lists them
  whole.

### Fixed

- **A long tool name stays inside its session card.** While an agent ran an MCP
  tool, the card drew the harness's own spelling of it — `mcp__<server>__<tool>`
  and three other forms, one per harness — at full length, and a name that did
  not fit ran out past the card's right edge into the sidebar. The line now
  drops the machinery in the name and keeps the parts worth reading, and both it
  and the detail beside it give way with an ellipsis rather than overflowing.
  The card keeps its height either way: this never wraps.

- **A pull request that will not check out says why.** Opening a session on a
  pull request runs `gh pr checkout`, which shells out to git — and when git's
  ssh key was refused, all the screen said was that gh had failed and the log
  had the rest. The reason now reaches the screen the same way it already did
  for lich's own git calls, including the case behind most of them: a key whose
  passphrase nothing can be typed into, because lich runs from a desktop
  launcher and has no terminal to ask in. Load it with `ssh-add` and the
  checkout goes through.

- **Handing a file to a confined session works again, dropped or attached.** A
  file dragged onto a sandboxed terminal — or chosen through the footer's attach
  button — pasted the path it has on your machine, and that session's home is an
  empty private one, so the agent opened nothing and said the file did not
  exist. lich now attaches a copy instead for anything outside the session's
  checkout, and mounts it read-only where the agent can read it. The copy is the
  agent's to read, not to edit: changes land on the copy, not on your file. It is
  deleted when the session closes, and a *folder* from outside the checkout is
  still refused — there is nothing to copy a directory into. An attached path is
  now quoted too, so a file whose name has a space in it stops arriving at the
  prompt as two.

- **Removing a worktree takes every session in it off the sidebar.** With more
  than one session open in the same checkout — after merging its pull request,
  say — only one card went away and the others stayed behind on a directory
  that no longer existed. Closing such a leftover card asked again whether to
  keep or remove the worktree, and removing it failed.

- **The clipboard works in a confined session again.** Copying out of an
  agent's TUI and attaching an image to it are the agent's own work — Claude
  Code shells out to `wl-copy`, `wl-paste`, `xclip` and `xsel` for both — and a
  sandboxed session had no display socket left to reach, so every copy and every
  paste of a screenshot failed with nothing on screen saying why. The sandbox
  now hands the session the display server's socket: Wayland where the host has
  it, X11 with its cookie otherwise. A confined session can read the clipboard
  as well as write it, which is the trade the clipboard is.

- **ssh no longer fails outright inside a confined session.** Every remote git
  command in a sandboxed session died on `Bad owner or permissions on
  /etc/ssh/ssh_config.d/...`: inside the sandbox's user namespace the
  distribution's ssh drop-in configs belong to nobody, and ssh refuses to read
  them. The sandbox now hands ssh an empty drop-in directory, so `git fetch`
  works again. Pushing still needs the credentials a confined session
  deliberately does not have.

- **Codex context usage now follows the session's configured window.** A default
  272k session no longer appears to use the model catalog's optional 872k
  maximum; sessions configured for either size report their own effective
  window from the rollout.

## [0.37.0] - 2026-08-18

### Added

- **Codex sessions now carry their model and context usage in the footer.** The
  model-and-context readout is available for Codex, backed by the active context
  count, model and reasoning effort in its rollout transcript and the maximum
  effective window advertised by its model cache.

## [0.36.0] - 2026-08-18

### Added

- **Sessions can run confined.** Settings › Providers gains a **Sandbox** ladder
  beside the permission one — Off, Ask each time, Worktrees only, Everywhere —
  and a session on a confined rung opens inside an OS sandbox: a fresh empty
  home holding only that provider's own state, the rest of the machine
  read-only, and write access to the checkout it was opened for. Your ssh keys,
  your cloud credentials and every other repository on the disk are simply not
  there. The network stays on, so the agent still reaches its API and lich still
  hears its hooks, and the plan gauge, the cost readout and resume all keep
  working — the provider writes its transcript to the same place it always did.

  It is the counterweight to skipping permission prompts: the two rungs are read
  together, and an agent turned loose in a worktree can be turned loose inside a
  sandbox. The rung is per provider and can be set for one project alone, and
  the New worktree dialog carries a **Run confined** box that starts on whatever
  the rung would do and overrides it for that session alone — including every
  later spawn of it, so a reload or a resume opens the way you opened it.

  A confined card wears a shield beside its status dot, and its tooltip says
  what that means and that the answer was taken when the session opened.

  Linux runs bubblewrap and macOS `sandbox-exec`; the control is absent on a
  machine with neither, and on Windows. It is not a boundary against hostile
  code — see `docs/ceilings.md` for what it does not stop.

- **How much of your plan is left, without leaving lich.** Claude Code and Codex
  both report what a subscription has spent of its rolling windows, and lich now
  reads it: the footer carries the window closest to running out beside the
  context ring — `5h 2%`, `wk 84%` — with every window, its share and its reset
  time behind the tooltip. Each provider's own settings section opens with the
  same reading in full, including the weekly caps Anthropic scopes to a single
  model. Windows are named by the length the provider reports, so a Codex free
  plan's 30-day window is labelled as one rather than mistaken for the five-hour
  one a paid plan reports in its place.

  lich reads the login its provider's CLI already wrote and never refreshes or
  rewrites it — token rotation stays with the CLI that owns it. A rejected token
  reads as signed out, with the command that fixes it. opencode, oh-my-pi and
  Crush run on your own API keys, where there is no plan to meter, so they are
  absent from the block rather than shown empty.

- **A terminal can open straight into a tool.** Right-click a terminal card and
  set its **Entrypoint** — `lazygit`, `lazydocker`, `k9s`, `pnpm dev` — and that
  command runs every time the terminal starts: the card's first view, a reload,
  a respawn, the resume of a parked worktree. Quit the tool and you are back at
  the prompt in the same card, so a crashed dev server leaves its error on
  screen with a shell under it. The card takes the command as its name until you
  rename it yourself, and then says what it runs in its tooltip. Emptying the
  field puts the terminal back on a plain shell.

  It belongs to that one terminal card and nothing else: a session running an
  agent has no entrypoint to set, and it is not the project-wide
  `.lich/setup-worktree.sh`, which still runs once when a worktree is born.

### Changed

- **Terminals no longer offer to delegate.** *Delegate to session…* was on every
  card, terminals included, where the thing reading the prompt it writes is a
  shell — so the request landed as a command line rather than as a request. The
  action now belongs to sessions running an agent, which are the ones that can
  act on it.

- **The binary setting says which binary, and whether it is there.** *Custom
  path* and *Override for <project>* were two fields and a sentence about
  inheritance, and neither said what a session would actually spawn — a typo sat
  there until a terminal refused to start. A provider's section now opens with
  the answer: the executable a session here would run, where it came from, and a
  tick that it exists and can be executed. **Use a different binary** unfolds the
  whole resolution — this project, all projects, `$PATH` — in the order lich
  reads it, with the layer that wins marked and the others shown as overridden.
  Paths can be picked from a file dialog rather than typed.

  It also names the two mistakes a shell would have hidden, because lich spawns
  the binary directly: a leading `~` is never expanded, and a relative path means
  a different binary in every session. A layer that resolves to nothing runnable
  unfolds the block by itself.

- **The two footer switches are one ladder.** *Model & context in the footer* and
  *Session cost in the footer* asked the same question twice and left you to
  assemble the answer; Claude Code's settings now offer **Nothing · Model &
  context · And cost**, in the same shape as the permission ladder above it, with
  a line under it saying what each rung puts on screen. The spend ceiling still
  appears with the rung that shows a cost. Nothing needs setting again: an
  install already showing both reads as the top rung, one showing neither as the
  bottom.

### Fixed

- **Resuming a parked worktree session no longer forgets how it was started.** A
  session opened with `lich open --model` came back on the provider's default
  model after the worktree was kept and reopened, with nothing on screen saying
  the model had changed.

## [0.35.1] - 2026-08-17

### Fixed

- **A full-screen TUI no longer gets a stray blinking cursor back.** Switching
  away from a card and back rebuilt its terminal from a snapshot, and that
  snapshot does not record whether the app had hidden the cursor — so every TUI
  that draws its own (bubbletea, and anything else that hides the real one) came
  back with lich's blinking block parked in the middle of its output. Cursor
  visibility now rides along with the mouse encoding as state the snapshot is
  known not to carry.

- **A relayed message no longer sends the sentence you were typing with it.** A
  peer's answer or task arriving while you had a half-written prompt was pasted
  onto your line and submitted with it, and your half was gone. lich now waits
  for the prompt to be free — you send your line, or you leave it alone for a
  minute — before typing anything into it. Same for every provider: it is the
  session's terminal that is watched, not the agent running in it.

- **A session card being dragged stays visible, and stays a card.** Dragged past
  the end of its group the card slid under the edge that clips the group and
  disappeared; short of that it read as if it were dissolving into its
  neighbour, because a card in flight had no background of its own and the
  labels underneath showed straight through it. A dragged card now carries a
  raised surface and stops at the ends of the list it is being reordered in —
  the same for checkout groups and project tabs.

## [0.35.0] - 2026-08-16

### Added

- **A project's usual provider can differ from the global default.** Settings now
  gives each project an optional default provider of its own, used by implicit
  new-session actions and fresh worktrees. **Use default** removes that override:
  the select still shows the resolved global provider, and follows later changes
  to the global choice.

- **The GitHub account picker now says who your commits are authored as.** The
  account it selects governs what lich asks gh — reading pull requests, checks,
  PR checkouts — and nothing else: a push rides the remote's ssh key and signs
  with `git user.email`, so a PR read by one account can land commits under
  another with no error anywhere. Version control settings now name that second
  identity under the picker, saying when it comes from the repository's own
  config rather than your global one, and when the checkout has none at all and
  git will refuse the commit. Both facts, no comparison between them: noreply
  addresses, vanity domains and org aliases make a mismatch warning a
  false-positive farm, and the two values side by side tell you more than a
  guess would. lich never writes `user.email`.

- **Every visible checkout group can open another session in place.** Its `+`
  menu offers every enabled coding provider and a plain terminal, rooted in that
  exact project directory or worktree instead of requiring a trip through the
  project-level menu. Clicking the checkout header collapses or expands all of
  its cards when the sidebar needs less noise.

- **A dropped file that became a copy now says so.** When lich cannot find a
  dropped file under the session's directory or your home, it keeps a copy of
  it and pastes the copy's path — the agent then edits the copy, your own file
  never changes, and three days later the path stops resolving because the copy
  is deleted. Nothing in the window ever said which of the two you got. A drop
  that took that route now raises a notice naming the files and what it means.

### Fixed

- **A session's path now follows the shell you started inside it.** The
  directory on a card was read from the process lich spawned in the PTY, so a
  `cd` made inside a nested shell — `sh`, `su`, `nix develop` — moved nothing:
  the path line, the git status beside it and the tree a dropped file is
  searched for all went on naming the directory that shell was launched from.
  lich now reads the terminal's foreground process group, which is where that
  `cd` happened, on Linux and macOS; Windows still tracks the process it
  spawned. A session running a coding agent reads the same as before, and
  deliberately: the subprocesses an agent runs for a tool call have no terminal
  of their own, so a `cd /tmp && …` inside one no longer risks dragging the card
  along with it. A shell hosted somewhere else — tmux, ssh, a container — is
  still beyond reach, and keeps reporting the directory the session started in.
- **A deleted project no longer leaves its settings behind for the next one.**
  A project whose directory is gone is dropped from the workspace, but its
  per-project settings — provider, gh account, binary paths — stayed in the
  database, and a project identifies itself by its path: recreating a checkout
  where a deleted one stood silently handed the new project the dead one's
  overrides. They are now deleted with it.
- **`/rename` inside a Claude Code session now survives being resumed.** lich
  passed the name it derives (`myrepo-a1b2`) on every spawn, including a resume
  — and Claude Code takes that flag over the name in its transcript, so
  reopening a session silently undid a `/rename` the user had typed inside it.
  lich now names a session only when it is born; one that resumes keeps whatever
  it is called, which is a decision that belongs to the session, not to the
  harness. This is the Resume answer on a restored card, and the reopening of a
  session parked with its worktree. The exit banner's **Restart** is a fresh
  spawn with no conversation behind it, so it still gets the derived name.

- **The cost readout was billing about a quarter of a session too little.** Two
  things went uncounted. A cached prompt is priced by how long the cache entry
  is kept, and Claude Code keeps its entries for an hour — the dearer of the two
  rates — while lich billed every cache write at the five-minute price. And a
  sub-agent now runs its own transcript beside the conversation that spawned it,
  where its tokens used to be written into the parent's, so everything delegated
  to one was missing from the total. Measured across 30 real transcripts and the
  107 sub-agent transcripts beside them, the readout moved from $1417.18 to
  $1757.81 — 24.0% of the bill it was not showing. A model whose hour-long rate
  the price table has never published keeps the readout absent rather than
  cheap, which is the rule the number has always answered to.

### Changed

- **A project whose directory moved is relocated, not deleted.** Reopening a
  closed project whose folder had been renamed or moved used to drop it from the
  workspace on the spot — the project, its sessions and the conversations parked
  with them, gone with one click and no way back. Those rows now say so before
  they are clicked: the reopen menu and the command palette mark them
  `relocate`, and picking one opens the directory chooser instead of the
  project. Choose where the folder went and the project comes back with its
  identity intact — same sessions, same worktrees, the name following the new
  directory. Cancel and nothing changes; the entry is still there to try again.
  Choosing a directory another project already sits on is refused by name,
  rather than leaving the workspace with two projects on one folder.
- **Building lich from source now needs Go 1.26.6.** The pin is exact so that
  every release binary carries the current toolchain's own security fixes, and
  the module is what CI reads its Go version from. `GOTOOLCHAIN=auto` — the
  default — fetches 1.26.6 on its own; a build pinned to `local` on anything
  older will refuse the module.
- **A card notices sooner that its base moved.** The behind count and the
  conflict list beside a branch refresh at most every 30 seconds, not every 2
  minutes.

### Removed

- **The session tooltip no longer prints an `@name` line.** It showed the name
  lich derives at spawn rather than the one the session answers to, and the two
  part company the moment anyone runs `/rename` — so the one place that named a
  session for cross-session messaging was also the one place that could name it
  wrong. `/list-agents`, inside the session, is where that name is true.

## [0.34.0] - 2026-08-14

### Added

- **Every `lich` command explains itself.** `lich send --help` used to answer
  `lich: flag: help requested` on stderr and exit 1 — the command line telling
  someone asking how to run it that they had failed. Each command now prints
  what it does, how it is spelled and every flag it takes with the description
  that flag was declared with, so the help cannot drift from what the command
  parses. `lich help <command>` reaches the same page, and `lich version` prints
  the running build.

### Changed

- **The worktree setup script moved into the repository, and the dialog now
  shows it.** What ran before a new worktree's agent used to live in a one-line
  Settings field nobody found until an agent crashed into a missing
  `node_modules`. The script is now a plain file, `.lich/setup-worktree.sh` in
  the project checkout — versioned and shared with everyone who clones the repo,
  or kept untracked for a private one — and the New worktree dialog states what
  will run before you create anything. A repo that ships no script gets a
  suggestion instead, detected from its root (`pnpm-lock.yaml`, `go.mod`,
  `Cargo.lock`…): accept it as-is or edit it inline, and either writes the file
  for next time. Nothing runs without that explicit accept, and the script is
  always read from the main checkout — never from the branch being checked out,
  so opening a stranger's PR cannot execute a stranger's setup. The
  Settings › Worktree pane is gone with the stored setting; a script configured
  there before this release is not carried over — put it in the file.

- **A mistyped command no longer opens the app.** `lich sesions` used to name no
  subcommand, and anything that named none launched the whole window — an answer
  that says nothing about the command that was run. It is now refused with
  `lich: unknown command "sesions" — did you mean "sessions"?` and exit 1. The
  arguments the app itself takes are unchanged: bare `lich` opens it, and
  `lich -- <chromium flags>` still passes them through.

- **The terminal keeps a 4px left gutter.** Text used to start flush against the
  panel seam. The grid fit now reserves the 4px on the left before dividing the
  rest into cells, so the fix costs no column.

### Fixed

- **A task nothing read is typed in once more before being given up on.** A
  session opened with a task in the same call could lose it: lich types a task
  in once the terminal has been quiet for a beat, and a provider that pauses
  mid-startup — opencode does — passes for one at a prompt, then flushes what
  was typed at it when it takes the terminal for real. The sender was told the
  task went unread and had to send it again by hand. The relay now does that
  itself: when the receipt window closes with nothing having read the task, it
  is typed in a second time — same ticket, one retry — and only silence after
  that is reported as unread.

## [0.33.0] - 2026-08-14

### Added

- **A delegated session keeps saying where it came from.** A card opened by
  another session used to show that only while the request was still open: the
  moment the worker answered, the mark came down and three workers of a fan-out
  looked like three unrelated cards. The card now carries a quiet `from <the
  session that asked>` line for as long as it exists, under everything the card
  has to say about what is happening right now — so it surfaces exactly when the
  session goes quiet, which is when you are trying to work out where a card came
  from. It survives a reload and a restart, follows the parent through a rename,
  and keeps naming it after it is closed: the delegation happened, whatever
  became of the session that asked. Sessions opened from the window have no
  origin and show nothing.

- **The session roster says what each session is doing.** `lich sessions` grew a
  `state` column and the `list_sessions` tool a `state` field, carrying what that
  session last reported: `busy` mid-turn, `done` at a prompt and free, and
  `waiting` — blocked on a permission prompt only a human can answer. That last
  one is the point: work handed to a waiting session sits behind that prompt
  unread for as long as nobody is at the screen, so an agent reading the roster
  now knows to tell you rather than send into it. Only the providers whose
  companion plugin reports state have one at all, so a session that reported
  nothing shows `-` (`""` in `--json`), which means "not reported" and never
  "idle".

- **`lich open` can hand the new session its task.** `--prompt "<task>"` opens a
  session and gives it that task in one command, which is what the `open_session`
  tool has been doing and the command line could not. It matters for the agents
  that reach lich through a shell rather than through tools — opencode, Crush,
  anything spawned without lich's MCP server — where fanning work out cost two
  commands per worker, and the second one was the one an agent forgot. The task
  is queued for a worker still running its setup script, exactly as `lich send`
  queues one, and the outcome is printed under the session's own lines in the
  words `send` uses, ticket included. `--json` still prints one object: the
  session, plus a `delivery` key with the send's result when a task came with it.

- **Asking for work to be fanned out opens lich sessions, not invisible
  subagents.** Every coding agent lich runs also has subagents of its own, and
  its harness describes those to it at length, from its first turn — so "spin
  these three tasks up in worktrees" produced three processes with no checkout,
  no card, and nothing to open, read or take over. lich now says the one thing
  that was missing: sessions it opens are visible and steerable and subagents
  are not, so parallel work belongs in sessions. Claude Code and oh-my-pi are
  told at spawn (both take `--append-system-prompt`); the rest read the same
  point in lich's own MCP instructions, since none of them has a flag that
  appends to a system prompt and lich will not rewrite config that belongs to
  the user. Opening a worker also got cheaper: `open_session` now takes the task
  itself, so fanning work out costs one call per worker instead of two, and the
  task waits for that session's agent to come up rather than landing in a setup
  script.

- **opencode and Crush sessions resume.** A restored card running either of them
  used to start a fresh conversation every time, even though lich had been
  storing the id of the one it ran before. Both now offer the same resume prompt
  Claude Code, Codex and oh-my-pi have: accept and the conversation continues
  where it stopped. lich still only offers a resume it can honour — the two keep
  their conversations in a database rather than one file per session, so it asks
  that database whether the conversation is still there, read-only. Crush files
  its own per checkout, so a card resumes the conversation belonging to its own
  worktree.

- **A session whose process ended says so, and offers a way on.** When the
  program inside a card's terminal exits — a double Ctrl+C, `/exit`, a provider
  that crashed — the card used to print a bare `[process exited]` and sit there,
  useful for nothing until you closed it by hand. The terminal now keeps its
  scrollback, which is the only account of what happened, and shows a band under
  it naming the outcome (with the exit status when the process left one) beside
  **Restart** and **Close**. Restart spawns the same kind of session again in the
  same directory, as a new conversation. lich never closes the card for you:
  a crash's output and a resume that died at boot are both worth reading before
  anything decides they are not.

- **Closing a session mid-turn asks first.** The card's × killed the process
  outright, taking whatever the agent was doing — or the permission prompt it was
  blocked on — with it. Closing a session that is working or waiting now asks
  once, the way closing a project already did. A session with nothing in flight,
  or one whose provider reports no state at all, still closes on the first click.

### Fixed

- **A task handed to a session that is not up yet is queued, not lost.** Giving
  a task to a session on a fresh worktree meant racing that checkout's setup
  script: the install runs in the same terminal the agent will use, it can take
  minutes, and a task typed into it is read by `pnpm install` and dropped. lich
  refused to type into it — but the refusal came back as a failed send with the
  task gone, and it fell on whoever sent it to guess when to try again. That is
  the main path of a fan-out, where every worker is a checkout nobody has
  installed yet. Now the sender gets its ticket immediately and the task goes in
  the moment that session's agent is the program reading its terminal, however
  long the setup takes. A queue that can never end — the session ends, or ten
  minutes pass with nothing at a prompt — comes back as a reported failure at
  the sender's own prompt, saying the task is gone rather than waiting
  somewhere, instead of a ticket that hangs until it expires an hour later. A
  target that is merely busy is unchanged: the task queues at its prompt and it
  answers a turn later.

- **"Waiting on you" now means somebody is actually waiting on you.** Claude Code
  raises one and the same notification when it needs a permission decision and
  when a session has simply been sitting at its prompt with nothing to do, and
  lich read both as a session blocked on a human: a worker that had just finished
  its task and reported back lit up the amber bell on its card and threw a toast
  that took you there, to find nothing to answer. lich now tells the two apart by
  the turn — a permission can only be asked inside one — so the bell and the
  toast are raised only while a turn is genuinely stuck on you. A session idling
  at its prompt keeps whatever its card already showed: the finished turn, its
  results waiting to be collected, or nothing at all. The session roster an agent
  reads gets the same correction: a session at an idle prompt no longer tells its
  peers it is waiting on a human, which read as "do not send work here" about the
  one session most able to take it.

- **A helper that outlives a lich restart can talk to lich again.** The `lich`
  command line and lich's own MCP tools read the loopback coordinates the session
  they run in was given, and the connect token behind them is minted fresh every
  time lich starts. Anything still holding the old one — a background agent the
  coding agent parked outside the session, a `nohup`, a detached pane — got
  `403 Forbidden` on every call from then on, with nothing saying why, and the
  only cure was starting it over. A refused call now retries once with the token
  the running lich recorded, so the helper simply keeps working. It is retried
  only against the same port: a machine can run an installed lich beside a
  development build, and a message delivered to the wrong one lands in a window
  its sender cannot see — so that case, and every other refusal, now says what
  happened instead of printing the status code.

- **lich is an application on macOS.** The Homebrew install shipped a bare
  command-line binary, so nothing landed in `/Applications`: lich was absent
  from Launchpad, from Spotlight and from the Finder, and had no icon anywhere.
  The tap now publishes a cask that installs `Lich.app` under its own icon and
  keeps `lich` on `PATH` as before. The Dock still shows the browser while lich
  runs: the window belongs to it, and macOS offers nothing like the window
  class Linux matches against the launcher, so the lich icon is the one you
  launch from rather than the one you switch to. Upgrading from the old formula
  means `brew uninstall lich` first; INSTALL.md says so.

## [0.32.0] - 2026-08-13

### Added

- **oh-my-pi runs the lich plugin.** Settings › lich plugin now offers omp the
  same install as the others, writing the released extension into omp's own
  `extensions/` directory — so an omp card shows what its session is doing,
  refreshes git status as files change, and takes its name from the
  conversation's title once omp has written one. The install also registers
  lich's MCP server in omp's `mcp.json`, merged in beside whatever is already
  there, which puts the tools for reaching the other sessions in an omp agent's
  own tool list. Two gaps are the harness's own, and Settings says the first out
  loud: omp has no observed approval event, so a session waiting on your
  permission shows a spinner rather than a bell; and the extension runs inside
  omp, so nothing survives to report that the CLI has left — a card keeps its
  last indicator until lich respawns it, exactly as an opencode one does.

- **An omp session resumes its conversation.** Reopening a card that ran omp
  before a restart offers the same "continue where it left off" prompt Claude
  Code and Codex cards get, and lich only offers it when omp's own transcript
  for that conversation is still on disk.

- **A session can be opened on a specific model.** `lich open --model <model>`
  and the `open_session` MCP tool's `model` argument start the new session's
  provider on the model you name, in that provider's own spelling — Claude Code,
  Codex, opencode and oh-my-pi each take the name their own `--model` accepts.
  Fanning work out to a worktree can now put the cheap model on the mechanical
  half of the job and keep the expensive one where it earns its price. The model
  is recorded on the session, so a reload, a respawn or the resume of a parked
  worktree session all come back on it. Crush and `shell`
  sessions are refused rather than silently opened on the default: Crush spells
  `--model` only on its non-interactive `run` subcommand, so the TUI lich spawns
  has nowhere to receive one.

- **oh-my-pi can run without permission prompts.** Settings › Providers now
  offers oh-my-pi the same "run without asking" ladder as the other providers,
  spawning it with `--auto-approve`. It was the one provider left out, because
  its spelling had never been checked against the binary.

### Fixed

- **A task the target picks up the instant it lands is no longer given up on.**
  lich types a relayed message and presses Enter a beat later, and anything the
  target reported in that beat counted for nothing. A session that started
  working right there looked like one that had never read the task: the errand
  was closed as "unread" while the message was queued and running, and the
  worker's own `lich reply` then failed with "unknown ticket". The same beat
  could swallow the end of a turn that was already in progress instead, leaving
  an errand whose answering turn was skipped and which never closed at all.

- **A result whose notice never reached the prompt is announced again.** The
  `[lich]` line naming waiting results is the only thing that tells an agent to
  collect them — the results themselves are never typed. A write that failed
  used to count as a notice given, and the sender was never told again. It now
  goes out at the end of the sender's next turn.

- **The card's "results ready" count no longer settles on the wrong number.**
  Two workers answering at the same instant could announce their counts out of
  order, leaving the card saying one result with two of them waiting until
  something else changed.

- **The update prompt no longer offers an Install that installs nothing.** On
  Windows and macOS, a lich whose own directory is not writable can neither
  swap its binary nor name a package manager to update it — and the prompt
  still showed an Install button, which opened a terminal and pasted an empty
  line. The button is now offered only where there is a command to run, and the
  release page takes its place as the prompt's main action.

- **A theme repository's update stops asking forever.** When a pack dropped or
  renamed the file a theme came from, updating installed the new pack but left
  that theme stamped with the version it arrived at — so the next check saw a
  newer manifest again, said "Updated", and changed nothing. The dropped theme
  is now kept where it is and takes the version that was just installed:
  Appearance stops offering the same update, and nothing you may be wearing is
  deleted behind your back.

- **A custom theme no longer disappears when lich adds a color.** An installed
  theme was checked against the full token list at load time, so the first
  release to add an app token would have dropped every theme imported before it
  from Settings › Appearance, silently. A stored theme now fills what it lacks
  from the bundled theme of its own scheme and keeps working; imports are still
  refused for a missing token, where the file is in front of you to fix.

- **A theme imported mid-install is no longer overwritten.** Installing a
  repository checked for existing ids and then wrote regardless, so a theme that
  appeared between the two was replaced without the confirmation the check
  exists to ask for. The write now refuses it and reports it as a conflict.

- **A review thread keeps its newest replies.** A pull request thread with more
  than 50 comments was read from its oldest end, so the replies that mattered —
  the last ones — were the ones missing from the diff and the Conversation tab.
  It now reads the newest 50.

- **A dropped file could resolve to the wrong twin.** The search that turns a
  pathless drop back into a real file gives up after a fixed number of entries,
  and when it ran out between two same-named files it kept the one it had
  already seen — pasting a path to the wrong file, which an agent then edits.
  A level the search could not finish now resolves to nothing, which falls back
  to the copy, as two twins always should have.

- **A copy could overwrite an earlier drop.** With 999 copies of one name
  already stored, the next drop of it reused the last name and truncated that
  copy, whose path may still have been sitting unsent in a prompt. The drop is
  refused instead.

- **A plugin install is whole or it fails.** Installing the plugin into
  opencode or Crush wrote what it fetched straight onto the file the harness
  loads: a release file larger than the 1MB cap was silently cut short, and a
  crash or a full disk mid-write left a half-written module or hook script —
  either one still carrying the version marker that says the install
  succeeded. An oversized file is now refused, and every file is written
  through a temporary one, so an interrupted install leaves the previous
  version in place rather than a broken one lich reports as current.

- **The RPC surface no longer exposes lich's own wiring.** Three methods that
  exist for lich to call itself — the hooks' session-state stream and two
  startup wiring calls — answered a request from the page like any other
  service method. A call to the first could close another session's pending
  delegations; a call to either of the others could unwire the relay's plugin
  lookup or a project's gh account while the app was running. They are now
  refused. Discarding a file is guarded the same way: a path that names the
  repository root instead of a file is rejected, where before it would have
  emptied the whole index.

- **Searching sessions no longer crashes on some accented text.** A palette
  search that matched a conversation containing certain uppercase letters —
  ones that grow when lowercased, like `Ⱥ` or `İ` — brought the window down
  instead of showing the result.

- **A session no longer gets stuck waiting for a setup that already
  finished.** Two ways a fresh worktree's session could stay "not ready"
  forever, refusing every message relayed to it until the sender's ticket
  timed out: the marker the setup wrapper prints was matched one PTY read at
  a time, so a read that cut it in half missed it for good; and a session
  spawned into a worktree with no setup script at all could still be armed
  to wait for a marker nothing would ever print, whenever the provider's
  binary happened to be named `sh`.

- **A transcript that fails mid-read no longer shows a short cost.** A
  transient read error while adding up a session's spend was treated as the
  end of the file, so the footer showed the total of the lines that made it
  through, as if that were the whole bill. Such a read now shows no number
  and resumes on the next turn.

- **Closing another session no longer steals your focus.** `lich close` and the
  `close_session` tool wrote a new active card for the project whichever session
  was closed, and the window applies that without a say of its own — so an agent
  closing a worker moved you off the card you were reading. Only closing the
  active card moves the focus now, which is what the window has always done on
  its own.

- **An unreadable `.worktreeinclude` no longer seeds the files it exists to
  block.** A file lich could not read fell back to the built-in defaults, so a
  new worktree got the `.env*` copies the override was written to stop. Only a
  missing file means "use the defaults" now; a present one that cannot be read
  seeds nothing.

- **A relayed task no longer names a tool the target does not have.** A Crush or
  oh-my-pi session gets its lich tools from an MCP server registered at install
  time, and that registration is skipped when lich cannot resolve its own binary
  path — but the prompt lich typed still told the worker to answer with
  `reply_to_session`. It now asks for `lich reply` instead, the shell command
  that works everywhere, as it already did for a session with no tools at all.

- **A worktree is opened, not duplicated, when its branch is typed in another
  case.** Asking for `--worktree Auth-Fix` with a checkout of `auth-fix` already
  on disk created a second branch and a second checkout beside it. The lookup
  now folds case, like every other branch name lookup around it.

- **A session that fails to close no longer leaves a ghost card.** When the
  terminal refused to go down, the card stayed on screen until a reload even
  though the session was already gone from the workspace.

- **`lich open --base` without `--worktree` says so.** The base was silently
  dropped and the session opened on whatever branch was current.

- **`lich open feature-x` no longer opens a session and says nothing.**
  `sessions`, `open` and `worktrees` took a positional argument and ignored
  it, so a branch name typed without `--worktree` opened a session in the
  caller's own checkout while reading like it had made one of its own. All
  three now refuse the stray argument and print the command's usage, as
  `send`, `wait`, `reply` and `close` already did.

- **Two sessions opened at once no longer take the same label.** Concurrent
  opens in one project read the same label counter, and `lich send` cannot tell
  two cards with one name apart.

## [0.31.0] - 2026-08-13

### Added

- **Delegate can open the fan-out.** The delegate picker gains a pinned "New
  worktree session…" row — sticky under the list, never filtered by the
  query, and offered even when no other session is live, which is exactly
  when fanning out is most useful. Picking it hands the orchestrator a
  delegation into a fresh worktree checkout; the agent opens the session and
  sends the task itself, picking the branch name from the task it was given.

- **The card says when results are back.** A session with uncollected
  results — answers to tasks it delegated, waiting in the relay's inbox —
  now says so on its card ("2 results ready"), in the same quiet line the
  relay marks use. The nudge tells the agent; this tells you. It clears the
  moment the agent collects, and never interrupts a turn in progress.

### Changed

- **Delegate types a delegation, not a question.** Picking a session in
  "Delegate to session…" used to put `Ask the "docs" session to` at the
  prompt, and whatever you typed next had to bend into "to <verb>" — a
  question or pasted context read wrong, and "Ask" was not even the button's
  word. It now types `Delegate to the "docs" session:`, and anything can
  follow the colon: an order, a question, a dump of context.

- **A worker's answer no longer floods the orchestrator's prompt — it is
  announced, and collected.** A session fanning work out to others used to get
  every answer typed back at its prompt in full, and every arrival restarted
  its turn with the whole text left in its context window: orchestrating N
  workers cost that N times over. Now an unattended result goes to the
  sender's inbox, and what is typed is one short `[lich]` note — results
  landing within a couple of seconds share it, and a sender mid-turn hears
  nothing until its turn ends. `wait_for_answer` with no ticket (or a bare
  `lich wait`) collects everything at once, inside a turn the sender chose,
  and reports who still owes an answer. Uncollected results expire with the
  ticket TTL, one hour.

- **lich's MCP server now briefs the agent on the whole journey.** The
  `initialize` handshake carries `instructions` — how to fan work out into
  worktree sessions, that answers announce themselves so polling is waste, and
  that a relayed reply should be a concise report, not a transcript. Clients
  inject it into the agent's system prompt, so an agent no longer has to
  reverse-engineer the orchestration flow from seven tool descriptions. The
  relayed message asks for the concise report too, and `list_sessions` /
  `list_worktrees` are annotated read-only so clients may auto-allow them.

### Fixed

- **Ctrl+Click opens a link in every session again, not only where the agent
  opens it for you.** Since the fix for the duplicated browser tab, lich stood
  down from any session whose app reads the mouse — which left the click dead
  wherever that app ignores links (opencode, among others): the URL underlined
  on hover and nothing happened. Now lich keeps the click out of the session
  instead of standing down, so one Ctrl+Click (Cmd+Click on macOS) opens one
  tab, in every provider.

- **A hyperlink printed by a tool opens like any other link.** Output that
  carries its URL as a terminal hyperlink rather than as plain text (`gh`,
  `eza`, and anything else speaking OSC 8) was left to xterm's own fallback: a
  browser-style "do you want to navigate to…" prompt, outside lich's opener.
  Now Ctrl+Click serves both kinds of link the same way.

- **Closing a session on Windows no longer takes the app down with it.** The
  service closed the session's ConPTY and its output reader, freed by that very
  close, then closed the same one again — a repeat the Unix PTY absorbs and
  ConPTY does not: it releases the pseudoconsole and six handles unconditionally,
  so the second pass acted on handle values Windows had already reissued to
  whatever the app opened next. Whichever one it hit went with it — the loopback
  listener, another session's pipes, the log file — leaving a window whose
  terminals had stopped answering and no crash, error or log line to say why.
  The PTY now closes once, and a reap that arrives after it is the no-op it was
  always assumed to be.

- **A launch that loses its port now tells you, instead of dying into a log
  file.** When the loopback listener cannot bind and no running lich explains
  it, the app used to exit with nothing but a log line — which a double-click
  launch never shows, so the window simply failed to appear. Now it raises a
  native error dialog carrying the port, the OS error and the
  `LICH_LISTEN_PORT` override, so a taken port is something the user can fix
  without hunting down the log.

- **A bind that can never succeed fails at once, with its real error.** The
  launch retry loop treated every bind failure as the transient
  port-still-releasing race and retried it for the full two seconds — so a
  misconfigured `LICH_LISTEN_PORT` (say, a port past 65535) burned the whole
  budget before reporting `invalid port` wrapped in "after 11 attempts". Now
  only "address in use" earns a retry; any other bind error surfaces
  immediately, undiluted.

## [0.30.0] - 2026-08-12

### Added

- **The palette finds the projects you closed, and lets you filter what it
  found.** A closed project used to be reachable only from the five the "+" menu
  offers or by hunting for its directory in the picker; now the command palette
  searches the last 25 you closed by name and path, under a `Closed projects`
  group, and `Enter` reopens the one you pick. The menu still shows five — past
  that, the palette is the way back, and past 25 closes ago the directory picker
  still is.

  With four kinds of hit — sessions, open projects, closed ones and what was said
  inside a transcript — one query could fill the list, so the palette grew a
  filter row: `All` keeps every group but shows the first three of each and says
  in the group's header how many it is holding back, and `Sessions`, `Projects`
  or `Messages` lists that one kind whole. `Tab` and `Shift+Tab` walk the
  filters, a click does the same, and a filter with nothing behind it dims
  instead of disappearing.

- **Pinned sessions get a block of their own.** A pin used to lift a card to the
  top of the list and, with it, the whole worktree block it belonged to — so
  pinning one session quietly reordered a group you had arranged by hand. Now
  the pinned cards gather under a `Pinned` divider above everything else, in the
  same shape as the worktree dividers beside it, and their old blocks stay put.
  Each card still names its own directory and branch, so a pin never costs you
  the checkout it belongs to, and unpinning still drops the card back among the
  neighbours it was lifted over. `Ctrl/Cmd + Shift + ↓/↑` walks the new order,
  and dragging inside one block no longer moves the blocks around it.

- **The session sidebar collapses to a rail.** `Ctrl/Cmd + Shift + S`, or the
  button beside New Session, narrows the list to a 3rem column: one provider
  glyph per session, each still wearing the status ring it wears on its card, in
  the same order and under the same worktree grouping — a hairline where the
  open sidebar draws a titled divider, since a checkout's name does not fit.
  Hover gives you the card's own tooltip, unabridged — directory, the name the
  session answers to, branch, pull request, diff and how it stands against its
  base — because at that width the tooltip is where the card's words go.

  The rail selects a session and starts one, and that is deliberately all of it:
  renaming, closing, pinning, reordering and the worktree menus all aim at a
  32px target for something the open sidebar already does better, so the rail
  sends you back to it rather than growing a poorer copy of the card. Collapsed
  is never *gone* — the rings are what a list of running agents is read for, and
  hiding them to win the width would be the wrong trade. Whether it is open or
  railed survives a restart.

- **The dock's file tree has a filter, and it keeps its place.** A field above
  the tree narrows it to the paths matching what you type — every token has to
  appear, so a directory name is a search too, and what it matches comes back
  already expanded. Opening a file no longer collapses the tree behind it: the
  preview covers the tree instead of replacing it, so Back lands on the folders
  you opened, scrolled where you left them, with the file you were reading
  marked.

- **Skipping the permission prompts is no longer a Claude Code privilege, and it
  is now one control instead of two.** Every provider lich has a spelling for —
  Claude Code, Codex, opencode, Crush — gets the setting, wired to that
  provider's own flag, which the description names. It was always stored per
  provider; only Claude Code's was ever read. oh-my-pi shows nothing: its
  spelling has not been confirmed against the binary, and a guessed flag is a
  session that dies before it opens.

  The pair of switches is now a ladder — **Never · Worktrees only ·
  Everywhere** — with a line under it saying what the chosen rung leaves asking.
  Two independent switches could express a fourth state that is the inversion of
  the reason the setting exists: free rein in the tree you work in while the
  throwaway checkout still stops to ask. That combination is no longer
  reachable, and one already saved reads as *Everywhere* — what it already did
  to the checkout you work in.

- **The shortcuts are readable without going looking for them, and there are
  more of them.** `Ctrl/Cmd + /` opens a list of every keyboard shortcut lich
  has — the rebindable ones with the combos *this* install has them on, and the
  chords lich rewrites on the way to the agent's TUI: attaching a clipboard
  image, inserting a newline without sending, erasing the previous word. The
  last three were only ever written down in the source, and the rest lived on
  the one screen you have to already know about to reach. The overlay edits
  nothing and says where to rebind.

  Six more actions the app already performed are now on the keyboard: walk the
  project tabs (`Ctrl/Cmd + Shift + ←/→`, the sideways twin of the session
  pair), toggle the right dock (`Ctrl/Cmd + Shift + D`), put the cursor back in
  the active session's terminal from wherever you are (`Ctrl/Cmd + Shift +
  Enter`), open Settings (`Ctrl/Cmd + ,`) and the repository's pull requests
  (`Ctrl/Cmd + Shift + P`). Every default was chosen against what the terminal
  underneath does with it: each one was pressed into a live session first, and
  the only chords taken are ones the TUI either never receives or receives as a
  duplicate of a key you still have.

  Settings › Hotkeys is now one dense list grouped by what it acts on —
  sessions, view, app — with the passed-through chords listed read-only at the
  bottom. Bind two actions to the same combo and both rows say so, naming the
  other action: lich stores the binding either way, but only one of the two will
  answer to it, and now you can see which pair to fix.

- **Delegating work to a session is a search now, not a scroll.** "Delegate to
  session" opened a flat, unfiltered submenu of every other open session — fine
  with three, tedious with fifteen, and it named the session but never how it
  was doing. The submenu is now the command palette's own surface, scoped to
  delegating: type to filter by label or project, and each row carries the same
  busy/done/waiting ring the sidebar card does, so you can tell which sessions
  are free before picking one.

- **A session's name in another session's terminal output is a link.** When a
  provider's output mentions the label of another open session, that text is
  now clickable, and jumps straight to that session's card the way Pulls' "Open
  in Session" already does. The label has to stand as a word of its own to
  count: a session called `auth` links where the output says `auth`, and stays
  plain text inside `authentication` or `src/auth.ts`. A label shared by more
  than one open session is left as plain text too — the terminal has no way to
  tell which one was meant.

- **A bug report can now describe a lich that froze.** A window that stops
  updating while the process is still there writes nothing to `lich.log` —
  nothing crashed, so there is nothing to write, and the report arrived saying
  only "it froze". `lich rage` now asks the running instance for every
  goroutine's stack and carries it as `goroutines.txt`, so a hang can be read
  the way a crash already could. An instance that holds its port and will not
  answer within five seconds leaves that sentence in the file instead, which
  says as much again.

### Changed

- **A session blocked on you says so in words.** Being asked a question looked
  the same as being finished — a 22px ring differing from the emerald one by
  hue alone, and nothing naming what the session wanted. A card stopped on a
  prompt now reads `Waiting on you` in amber, so a sidebar of running agents
  says which one to answer instead of leaving you to read the hue. It takes the
  line the running tool was using rather than a new one, so no card grows, and
  the ring is unchanged.

- **`lich sessions` prints both of a session's names.** The table gains a
  `name` column with the peer-roster name beside the label — both reach the
  session, and a surface that showed only one is what once made an agent treat
  a single session as two. The column rides last, so a script reading the first
  three keeps working.

### Removed

- **"Mention session" is gone from the card's context menu.** It shipped one
  release ago and only ever appeared on Claude Code cards, because writing
  `@name` at the prompt only means anything to a Claude that has the messaging
  tool — so a menu of four providers had an entry that three of them never saw,
  with nothing on screen saying why. "Delegate to session" right above it aims
  at the same thing and works from any provider to any provider, so the
  asymmetric half is the one to drop rather than the one to keep explaining.
  The name a session answers to is still on its card's tooltip, and nothing
  changed about what Claude Code can do with it once you type it yourself.

### Fixed

- **Your theme survives an update.** The theme and terminal theme you picked
  were kept only in the app window's own storage — the Chromium profile — and a
  profile whose storage comes back damaged is one Chromium empties and starts
  again, taking both selections with it. On Windows that was the ordinary end of
  an update until v0.29.0, because the window was killed rather than asked to
  close, so an update was the likeliest moment to open lich on the default theme
  with the theme you had imported still sitting in the list. Both selections now
  live in the workspace database, beside the projects and sessions that already
  survive anything the window does; the window's copy stays as the cache the
  first frame paints from, so nothing about starting up changed, and an install
  that had a theme picked before this keeps it.

- **The crash notice is readable again.** The toast that reports a previous run
  ending unexpectedly is the only one carrying a description, and sonner lays a
  toast out as a single row — so its two buttons squeezed the wording into a
  third of the width. Toasts with a description now put their buttons on a row
  of their own, and the notice no longer spells out where the log is when the
  button beside it already says so.

- **A task sent to a session stopped on a permission prompt is no longer
  reported as never read.** The target's `waiting` report was read as "not
  working", so thirty seconds of a human not answering the permission dialog
  became "nothing read your task — nothing is queued" while the task sat
  queued behind the open turn; the eventual reply then hit a dead ticket and
  was lost. `waiting` now reads as the turn it belongs to.

- **`send` no longer blocks for up to twice its timeout.** Waiting out the
  target's setup script and waiting for the answer each spent a full budget;
  a send into a fresh worktree could outlive the CLI's own HTTP timeout and
  report a failure on a message that was in fact delivered. One deadline now
  covers the whole call.

- **A turn ending closes only the errand it belongs to.** Two tasks delivered
  to one session queue as two turns, but the first turn's end used to close
  every open ticket on that target — the second errand was reported "answered
  elsewhere" while its message was still queued, unread, and its real answer
  then hit a dead ticket. A turn now answers for at most one errand, oldest
  delivery first.

- **A sender that stopped waiting is told when its errand stalls.** An answer
  and an unread task already came back typed at the sender's prompt; a target
  ending its turn without replying reached only the window, as a toast — the
  agent that was promised "the answer will arrive at your prompt" waited on a
  promise nothing would keep, and a later `wait` on the ticket claimed it had
  been answered long ago. The stall is now typed at the sender's prompt like
  any other news, and a wait that races the stall reports it instead of
  "still working".

- **A long message typed into a session on Windows could land with no Enter
  behind it.** Input reached a PTY through one write call, which is safe on
  Unix — `*os.File` always writes everything or fails — but not on Windows:
  ConPTY's input pipe can hand back fewer bytes than it was given, and ports
  the code was trusting to loop already were not. A paste that landed on that
  boundary lost its tail, closing bracket included, so the terminal was still
  mid-paste when the Enter arrived a moment later and read it as more pasted
  text instead of a submission — visible as a message sitting typed and unsent
  until someone opened the session and pressed Enter themselves.

- **Closing lich and reopening it right away could fail to open at all,
  mostly on Windows.** The pinned listener port only retried its bind for the
  in-place self-update handoff; every other launch, including the ordinary
  one right after quitting, tried once and gave up the instant the OS said the
  port was still taken — which it briefly could be, since the outgoing
  process's child processes (Chromium, the PTYs) can hold it a moment longer
  than the process itself takes to exit. Every launch now gets the same short
  retry the restart handoff always had, and a retry that pays off is logged —
  a race that resolves on its own left no trace before, so a failure a few
  launches later looked unrelated to the ones that quietly won.

- **The footer's attach button wears the same glyph as the dock's.** Attaching a
  file from the footer showed a `+` while the same action beside the diff shows a
  paperclip, so one action had two icons depending on where you reached it. Both
  are the paperclip now.

## [0.29.0] - 2026-08-11

### Added

- **A relayed task tells the agent how it can actually answer.** The message
  lich types offers the `reply_to_session` tool where there is one and names the
  shell command everywhere; which of the two it offered was decided by the
  provider alone, from back when only Claude Code and Codex could be handed
  tools. With opencode and Crush getting them from the plugin, that answer went
  stale — so lich now asks whether *that* session has them, plugin version
  included. Pointing an agent at a tool it does not have costs it the turn; the
  command costs nothing and works everywhere.
- **Crush sessions get the tools to drive the others.** Installing the plugin
  already gave them hooks; it now registers lich's MCP server in the same block
  of the same file, so a Crush session can list the sessions beside it, hand one
  a task, open a session with a worktree under it and close one — the operations
  Claude Code and Codex are handed on their own command line at spawn, which
  Crush has no flag for. It goes away with the same uninstall, and nothing
  outside lich's markers is touched.

- **An agent can close a session, and decide what happens to its worktree.** It
  could open one and hand it work, but never tidy up: every checkout an agent
  made stayed until somebody removed it by hand. `lich close` — and the
  `close_session` tool — closes a session by either of its names, and closing the
  last one in a worktree asks what the checkout is for: keep it, and the session
  is parked so opening that branch again resumes its conversation, or remove it
  and the checkout goes with it. A checkout with uncommitted work is only removed
  when the caller says so explicitly, and no session can close itself. `lich
  worktrees` (and `list_worktrees`) is the other half: what each checkout is
  called, whether anything in it is uncommitted, and which sessions are open in
  it. Opening a session on a branch that is already checked out now opens that
  checkout instead of failing.
- **opencode and Crush install the lich plugin from Settings, like the other
  two.** Their sessions could already report what they were doing, but only for
  someone willing to place the files by hand — neither harness has a plugin CLI
  or a marketplace to install from, so the offer stopped at Claude Code and
  Codex. **Settings › lich plugin** now lists all four, and installs and updates
  the released version into each: opencode gets its module written into its
  plugin directory, Crush gets the hook scripts plus two lines added to its
  `crushrc`. Everything else in that file — every line and every comment you
  wrote — is left exactly where it was, and an update replaces only what lich
  put there.

  Two things worth knowing before clicking. **Crush needs 0.88.0 or newer**: the
  older ones read the file lich writes and ignore it without a word, so lich
  refuses the install and says which version you have instead of leaving you
  with a plugin that never reports. And **Crush reports two of the four things**
  — its session id and the git-status refresh — because `PreToolUse` is the only
  hook event it has: its cards show no status and keep their own name until it
  ships an end-of-turn event.

- **Claude Code can be spawned with its permission prompts off.** In a checkout
  you intend to throw away, confirming every edit and every command is ceremony
  — but the flag that drops the prompts could only be reached by pointing lich
  at a launcher script of your own, which then applied to every session it ever
  spawned. Settings › Providers › Claude Code now carries the switch, twice:
  once for sessions in the project's own directory, once for sessions in a
  worktree, so an agent can be let loose in the branch you can delete while the
  tree you work in keeps asking. Both are off until you turn them on, and what
  they turn on is `--dangerously-skip-permissions`: the agent then edits files,
  runs commands and installs things without asking first.

- **A task nobody picks up says so, instead of being waited out.** Handing work
  to another session proved only that the text reached its terminal — and a
  terminal can have something else on it: a provider still starting, a dialog
  left open, Claude Code asking whether it should trust a directory it has never
  seen. The task went into that and was gone, silently, and whoever sent it sat
  on a ticket nobody had been asked to answer until it expired an hour later.
  lich now watches whether the session actually starts working on what it was
  given, and says within half a minute when it does not — naming the session to
  open and what is usually on its screen. It reads that silence only for the
  agents that report what they are doing (the lich plugin); the others were
  always silent, and silence has to mean something before it can be read as
  anything.

- **An agent can open a session, and give it its own worktree.** Until now every
  session was opened by hand: an agent could hand work to the sessions beside it
  but not create one, so a task that deserved its own checkout waited for
  someone to click New Session. `lich open` — and the `open_session` tool beside
  it — opens one in any project, running any provider lich knows, optionally on
  a fresh git worktree branched off whatever branch you name. The new card
  appears in the sidebar without stealing your view, and its terminal is already
  running, so the session can be given work whether or not anybody opens it — a
  task sent while the checkout is still running the project's setup script is
  held until its agent is up, rather than typed into the script.
- **lich says when its last run ended badly.** A crash, a kill, or a machine
  that went down took the sessions with it — and the next launch restored the
  workspace looking exactly as it does after a deliberate close, so the turn an
  agent never finished was gone with nothing on screen saying so. That launch
  now opens with a notice that the previous run ended unexpectedly, and a button
  onto the log folder where that run's log sits. Closing the window as usual
  says nothing, and neither does the relaunch an in-place update performs.
- **`lich doctor` says whether lich would start here, and what stops it.** A
  window that never opens is the one failure lich could not report, because
  everything it uses to report one is behind that window. The command walks the
  same boot a launch walks — the config directory, the log file, the pinned
  loopback port, the workspace database, the browser, the provider CLIs on PATH
  — and prints a verdict and a timing for each step, ending with whether a
  launch would get through. A port held by the lich you already have open reads
  as the single-instance lock working, not as a failure; a port held by anything
  else, a missing Chromium-family browser or a database that will not open are
  the three that stop a launch, and the command exits non-zero so a script can
  read the same answer. It needs no window, no running instance and no network,
  and it never opens the database behind an instance that is running.
- **`lich rage` packs a bug report you can actually attach.** Reporting a
  problem meant being walked through it: find the log folder, notice that the
  rotated generation beside it is usually the one holding the crash, say which
  browser and which provider CLIs the machine has, remember the version. One
  command now collects all of it — versions and build, platform, whether an
  instance is running and answering, the browser it found, the providers on
  PATH, the plugin's state in each of them, the config directory, the
  environment lich was launched with and both log generations — into a single
  `.tar.gz` beside you. Values named like a token, key, secret or password are
  reported as present or absent rather than printed, and lich's own loopback
  token is masked wherever it had been written. Nothing is uploaded and no issue
  is filed: the archive stays on disk until you attach it to one you wrote. It
  reads the file system only, so it still works when the window never opened —
  the case where there was no Settings › Help to ask through.
- **Closing a project asks when an agent is still working.** The tab's × took a
  project's terminals down with it, killing whatever was mid-turn — with a
  spinner on that very tab as the only warning, and no undo. Closing a project
  whose sessions are busy or waiting on you now names how many and asks first;
  a project where nothing is running still closes on the click.
- **The sidebar says which session is waiting on which.** One session handing
  work to another used to happen entirely off screen: the card that asked looked
  like any card running a tool, and the card doing the work spun with no hint of
  why. Both now name the other end while the request is open — `→ docs` on the
  one waiting, `← auth` on the one that was asked — and go back to normal the
  moment the answer lands. A request from a script rather than a session says so
  instead of borrowing a name.
- **A session answers to either of its names.** Every session has two: the label
  on its card, and the name Claude Code lists it under. Handing work to one used
  to work with the first and fail with the second, which was enough to make an
  agent try both channels at once and lose the answer between them. Both names
  now reach the same session, and both are listed wherever lich names one.
- **An answer finds you even if you stopped waiting.** A task handed to another
  session can take minutes, which is longer than an agent can hold a tool call
  open. So it no longer has to: when the answer comes back and nobody is waiting
  on it, lich types it at the prompt of the session that asked, exactly as it
  typed the request at the other one. Ask, carry on, and the answer turns up.
- **A request stops waiting when the answer went elsewhere.** If the session you
  asked works through the request and then answers in its own window instead of
  back through lich, the wait ends right there saying so, and a notification
  opens that session so you can read what it wrote — instead of running out a
  five-minute clock on an answer that already exists.
- **Delegate to session, from the card menu.** Right-click the session you are
  in and pick another to hand work to; lich writes the request at your own
  prompt and leaves the cursor there, so you read it before it is sent. What it
  writes depends on what your agent has: Claude Code and Codex get it in plain
  words and reach for the tool themselves, everything else gets the `lich send`
  command spelled out — which for opencode, oh-my-pi and Crush is the only way
  they would learn it exists.

- **One session can hand work to another, whatever it is running.** Claude Code
  sessions can already message each other; Codex, OpenCode and Crush cannot, and
  nothing in lich reached across a card. Every session now carries a `lich`
  command that does: `lich sessions` lists the live cards beside it,
  `lich send "<card>" "<task>"` puts the task at that card's prompt and waits,
  and the agent there answers with `lich reply`. The answer comes back as the
  command's output, so the session that asked reads it without anyone carrying
  text between two terminals. It works the same on all four providers precisely
  because it never reads a terminal — the agent writes its own answer — and
  cards are addressed by the label you see on them. The full surface is
  `docs/cli.md`.

- **Sessions find each other on their own.** A command only helps someone who
  has been told it exists, and the person who would need telling is the one who
  does not read release notes. So lich now registers itself as an MCP server
  with each Claude Code and Codex session it opens: those agents see
  `list_sessions`, `send_to_session`, `wait_for_answer` and `reply_to_session`
  in their own tool list from the first turn, with nothing to install, type or
  configure. Your own MCP servers are untouched, and the registration carries no
  credential — it names lich and a subcommand, nothing else. opencode, oh-my-pi
  and Crush offer no way to be told this at startup, so their sessions keep
  using the `lich` command, which works everywhere.

- **lich is scriptable from outside a session.** The same commands run from any
  shell on the machine — a script, a scheduled job, your own terminal — finding
  the running lich on their own instead of needing to be spawned by it. `--json`
  gives `sessions`, `send` and `wait` a machine-readable line, so an automation
  can hand a session a task and read its answer without a provider in the loop.
  A message relayed that way says it came from the command line rather than
  posing as another session.

- **A card says which tool its agent is running.** A busy session showed a
  spinning ring and nothing else: whether it was three seconds into a file read
  or three minutes into a test run, the card looked the same. It now names the
  tool under the session's label while the turn is inside one — `Bash · pnpm
  test`, `apply_patch · usage.go` — and goes back to its usual shape the moment
  the tool ends. Both providers report it, each in its own vocabulary — mostly
  the same one, with a Codex edit arriving as `apply_patch`. Needs the companion
  plugin updated (Settings › Updates); an older one leaves the card exactly as it
  was.

- **Point one Claude session at another.** Claude Code can message your other
  sessions, but only if it knows what they are called — and left to itself it
  names a session after its directory, so every session in one checkout looks
  alike. lich now names each Claude session it starts, shows that name in the
  card's tooltip, and adds **Mention session** to the context menu of the card
  you are working in: pick any Claude session from any open project and its name
  lands at your prompt, ready for you to finish the sentence. lich carries no
  message itself — the Claude reading your prompt is the one that addresses the
  other session.

### Fixed

- **A session that is working can be handed a task again.** Before typing at
  another session's prompt, lich checks that the agent — and not the checkout's
  setup script — is what reads that terminal, by waiting for the terminal to
  stop drawing. It only ever asked that question at the moment a task arrived,
  and an agent in the middle of a turn redraws its spinner several times a
  second: a session that had been sitting at its prompt for hours failed the
  check the first time anything was ever sent to it, and the sender was told, at
  length, that the project's setup script was still running — in a session with
  no worktree and no setup script. lich now notices the quiet when it happens
  rather than asking after the fact, so a busy session is handed the task and
  answers it a turn later, the way every other busy session already did. The
  same check was too eager at the other end: a session whose setup script had
  just handed over could be handed a task while its agent was still drawing its
  opening screen, and that task appeared there as literal paste markers instead
  of reaching the prompt. The wait for an agent to start is no longer mistaken
  for an agent that has settled. When the check does time out, the message no
  longer names a cause it cannot see: it says what is certain, and points at the
  screen that knows the rest.

- **The session list's scrollbar no longer sits on the cards.** With enough
  sessions to scroll, the scrollbar came down flush against the right edge of
  every card, reading as part of them. It now keeps a gap, and the cards stay
  the width they were when the list is short enough not to scroll.

- **A dragged card keeps its own shape.** Dragging a session card past a taller
  neighbour — a worktree card with a long title, say — stretched it to that
  neighbour's size, smearing its text until the drop. Cards, session groups and
  project tabs now only move while dragging, never resize.

- **A restart on Windows no longer costs you the settings you just changed.**
  Where Linux and macOS ask the window to close, Windows killed it outright —
  and the window is where your interface settings are written, on their way to
  disk a few seconds later. Anything changed just before an update or a restart
  went with it: a theme, a panel width, a dialog you had dismissed. The window
  is now asked to close on Windows too, and only killed if it cannot be.

- **"What's new" stays dismissed.** The popup after an update remembered your
  click in the window's own storage, so a browser profile that had stopped
  accepting writes — and kept answering reads with what it last loaded — greeted
  you with the same release notes on every launch, with no way to make it stop.
  The dismissed release is now kept in the workspace database beside everything
  else that has to survive a restart.

- **A lich that will not open says why.** When the loopback listener could not
  take its port, the log asked whether the port was free and dropped the system
  error that knew the answer — leaving the one launch failure that shows no
  window with nothing to go on. It now records the error itself, which is what
  separates a port another program holds from a port the system refuses to hand
  over with nothing listening on it (a Windows habit).

## [0.28.0] - 2026-08-09

### Added

- **A Codex session resumes, and wears its own icon.** The companion plugin now
  installs on Codex as well as Claude Code, and lich no longer treats every
  session that reports itself as a Claude one. A Codex card reopens the
  conversation it was running before the last restart — the same prompt a Claude
  card raises, spawning `codex resume <id>` — and only offers it when the
  conversation is still on disk. A `codex` running by hand inside a shell session
  now puts Codex's mark on that card instead of Claude's.

- **The plugin prompt installs into whichever CLIs you have.** The startup
  dialog was about Claude Code alone; it now lists every provider that can run
  the plugin and is present on the machine, ticked, so one **Install** covers
  both. Settings › Updates follows: one row per CLI with its installed version,
  an install or update button, and a plain "CLI not installed" for the ones you
  do not use. Installing into Codex adds one manual step lich cannot do for you —
  Codex will not run a plugin's hooks until you review them once with `/hooks` —
  so the prompt says so where it applies.
- **Closing a session can be undone.** The × was the one button in the app with
  no way back: a stray click deleted the card and the agent's conversation went
  with it, and pinning only ever protected the session you remembered to pin.
  Closing one now raises a toast naming it with an **Undo** — the card comes
  back in the slot it left, under the same name, and the conversation comes back
  with it: the restored session asks whether to continue where it left off, the
  same prompt a worktree session resumed from the sidebar gets. Closing a
  worktree's last session is unchanged — that question is still keep or remove —
  and a pinned session still offers no close at all.

- **The sidebar says how long a session has been waiting.** With several agents
  running, every bell looked the same: nothing on screen told you which session
  had been blocked on you for twenty minutes and which had just asked. A card
  that is waiting on you, or busy producing, now carries a short elapsed readout
  beside its status ring — `40s`, `12m`, `3h` — counting from the moment it
  entered that state, not from the last time the hook reported it. A finished
  turn shows nothing: it is over, and its number would only climb. The readout
  survives switching projects, so a session that started waiting while you were
  looking elsewhere comes back with its real age, not a fresh clock.

- **The command palette searches what was said, not just what things are
  called.** Finding the session where you worked something out meant remembering
  the name you gave it — and the name is usually the one thing you don't
  remember. Type three characters or more and a **Messages** group appears under
  the sessions and projects, listing the sessions whose conversation mentions
  them, each with the sentence it matched and how many of its messages did;
  Enter opens the session as any other palette row does. It reads your turns and
  the agent's, not tool output, and it looks inside the conversation a session is
  running now — what was said before a `/clear` is in a transcript lich can no
  longer name. Claude Code sessions only, like the rest of the transcript
  readouts.

- **A spend ceiling for the footer cost readout.** The cost of a session was a
  number you had to go and read; a session left running past what you meant to
  spend on it looked exactly like a cheap one. Set a ceiling in dollars under
  **Settings › Providers › Claude Code** and the figure takes the same colour ramp
  the context ring already uses — amber from 80% of it, red from 95% — with the
  tooltip naming the ceiling it is measured against. It is a warning and nothing
  more: no turn is stopped, and the number it watches is API pricing from lich's
  own table, so leave it empty on a subscription. The setting appears with the
  cost readout and hides with it.

- **A session waiting on you now reaches the desktop.** The bell on the card and
  the toast beside it only ever worked while you were looking at lich — walk away
  to a browser or another workspace and a session blocked on a permission prompt
  sat there until you happened to come back. When a session needs your input and
  the lich window is not the one you are in, lich now raises a desktop
  notification through the system's own notifier, naming the session and its
  project so you know where to go. Nothing changes while the window has focus:
  the in-app toast is still the one that fires, and it still routes to the card.
  lich asks before it starts — the first time a session would have notified you,
  a dialog puts the question, and either answer settles it. **Settings ›
  Notifications** holds the switch afterwards, whichever way you answered.

- **And so does a session that finished working.** The other half of walking
  away: a run you left going ends, says nothing, and you find out whenever you
  next look. A second switch under **Settings › Notifications** raises a desktop
  notification when a session ends its turn with nothing left to ask you — same
  rule as the one above, so it only fires while the lich window is not the one
  you are in. It is off until you turn it on, including if you already said yes
  to the question above: the two are separate, because a long run finishing and a
  session blocked on you are not equally worth an interruption. Nothing changes
  inside lich — no new toast; the card and its project tab still do the telling.

- **A worktree's setup script can now find the project it came from.** Sessions get
  `$LICH_PROJECT_DIR`, the project's own checkout — which, for a session running in a
  worktree, is somewhere else entirely and previously had no name the script could
  reach. The point is the expensive half of a new worktree: dependencies. Instead of
  `pnpm install` downloading gigabytes each time, a setup script can reuse what the
  project already has —
  `cp --reflink=auto -r "$LICH_PROJECT_DIR/node_modules" .` on a filesystem with
  copy-on-write (btrfs, XFS, APFS) makes a full, independent copy that costs no disk
  until something writes to it, and `ln -s` works where reflinks do not.

- **A session card says when its base branch moved, and whether a merge would
  collide.** Running several worktrees at once, the first one to land leaves the
  others stale without a word — and you found out at the Merge button, one branch
  at a time. The card's branch row now carries the answer: a plain count of the
  commits `origin/main` has picked up since, or an amber alert naming how many
  files a merge would conflict on. Hovering the card spells it out — the base
  branch by name, the commit count, and up to three of the conflicting paths.
  Nothing has to be checked out, merged or fetched by hand to see it, and knowing
  which branches will fight is what lets you pick the order to land them in: one
  conflict to resolve instead of one per worktree.

  It reads committed work only, so an agent mid-edit shows what it last
  committed, and the base is always the repository's default branch — a branch
  stacked on another feature branch is measured against the wrong one. The
  readout is absent entirely on a repository with no `origin`.

- **lich asks which agents you use, instead of assuming Claude Code.** The first
  launch opened on a Claude session because Claude was the only harness lich's
  author ran: a machine with Codex and nothing else met a first session that died
  on `claude: command not found`, and the three other harnesses lich supports were
  off in a Settings screen nobody had been told about. lich now scans for agents
  before showing anything and opens on the providers it found — a list of what is
  actually installed, a switch each, and the pick of which one new sessions spawn.
  The first one found is on already, so the common case is one click, and the
  panel is the Settings › Providers screen verbatim, so the place to change it
  later is a screen already met. Nothing installed is its own answer: lich names
  what it looks for rather than failing inside a terminal. Existing installs that
  never chose a default see it once.

- **oh-my-pi joins the harnesses lich can run.** A Pi fork with an IDE wired in,
  spawned like the rest from its `omp` binary and off until turned on.

- **Switch sessions from the keyboard.** Reaching another session without the
  mouse meant opening the command palette and typing its name. **Ctrl+Shift+↓**
  and **Ctrl+Shift+↑** now step to the next and previous session of the project
  you are in, wrapping around at both ends and walking the sidebar exactly as it
  is drawn — pinned cards first, worktree groups in the order the dividers show.
  Both fire while you are typing in a terminal, and both are rebindable in
  Settings › Hotkeys like the shortcuts already there.

### Changed

- **A worktree's dev-server port is now reserved, not guessed.** `LICH_WORKTREE_PORT`
  was a hash of the checkout's path: stable, but blind. Two worktrees of one project
  could hash onto the same number, and neither knew about the dev server, database or
  container already sitting on that port — the collision showed up as the second
  `pnpm dev` refusing to start, with nothing pointing at why. lich now keeps a
  reservation per checkout: a worktree is offered its hashed number, and takes it only
  if no other checkout holds it and nothing on the machine is listening on it,
  otherwise the next free port in the same range. A checkout keeps its number for good
  — across restarts of lich, of the session, and of your dev server — and gives it back
  when its directory is gone, so removing a worktree returns the port to the pool.

### Fixed

- **Worktree groups can be dragged into the order you want.** Reordering
  sessions stopped halfway once a worktree split the sidebar into groups: a card
  could move inside its own group, but the groups themselves sat in the order
  they happened to open, so a checkout you were done with kept its place at the
  top. Drag a group by its header — the divider with the worktree's name — and
  the whole block moves with it, cards and pull request card included. A sidebar
  with a single group has no header and is unchanged. A pinned session still
  carries its group to the top, which is the one order a drag cannot beat.

- **A worktree group's header spells the whole worktree name.** Worktrees named
  the way most repositories name branches — `feat/x`, `fix/x` — came out of the
  divider as `x`, because the header showed only the last folder of the
  checkout's path. Two worktrees off the same ticket therefore drew the identical
  header, and the divider stopped telling you which sessions were whose. The
  header now reads the name the worktree was created with, slashes and all. A
  worktree without a slash in it looks exactly as it did.

## [0.27.0] - 2026-08-07

### Added

- **Pin a session.** The session you keep coming back to no longer drifts down
  the sidebar as new ones open above it: pin it from the card's right-click menu
  or from the pin that appears beside the × on hover, and it sorts to the top of
  the list and stays there across restarts. A pinned card also drops its close
  affordances — no ×, no **Close session** in the menu, and the worktree it lives
  in refuses to be removed — so the session you meant to keep cannot be closed by
  a stray click. Unpin it and everything comes back, including the slot in the
  list it had before.

- **The pull request's description is editable in the app, and its reviewers are
  picked there too.** The Overview tab was a read-only rendering of the body: a
  description an agent wrote and you wanted to trim, and choosing who reviews,
  were the last two things about a pull request that sent you to github.com in
  the middle of the work. Overview now says who opened it, lists the review
  roster — who was asked, who approved, who requested changes — with **Request
  review** beside it, ticking anyone the repository allows on a review, and
  carries an **Edit** for the description that saves straight to GitHub. A
  reviewer who already answered comes back unticked: ticking them again is the
  re-request. Merged and closed pull requests keep the roster and lose the
  picker, which GitHub would refuse anyway.

### Changed

- **A review comment's box grows with the comment.** Every field review prose is
  typed into — the line comment, the batch note for the session, the reply, the
  summary above a review — was a fixed three lines tall, so anything longer than a
  sentence had to be dragged open before the first line was finished. The box now
  grows as it is filled, up to a much taller ceiling, then scrolls; the drag
  handle still overrides it in either direction.

### Fixed

- **The app window no longer opens on a Google account chooser.** On Windows,
  the first thing a new install showed was not lich: a Chrome that knows more
  than one Google account greeted the launch with a profile picker asking which
  account to use, and once past it a second bar offered to translate lich's own
  interface. Two browser prompts in a window that is not a browser, both in the
  first ten seconds of the first run. lich now names its profile on the command
  line, which is what keeps the picker shut, and writes the two preferences that
  hold it — browser sign-in and translate, both off — into its own Chromium
  profile before the window opens. The preferences are re-applied on every
  launch, so installs that already met the prompts are quiet from the next start
  onwards, and nothing else in the profile is touched.

- **Windows: the app list and the file picker wear the current icon.** The icon
  linked into the executable was still the purple meteor retired two releases
  ago, and it is the one Windows draws in two places the window itself never
  covers: the Start Menu's app list, and the taskbar button of the native file
  picker — the dialog that opens a project. So the window and its taskbar entry
  showed the current mark while the app list, one keypress away, showed the old
  one. Both now match.

- **The dock now reviews the directory the session is actually working in.** A
  session that moved — spawned in one checkout and `cd`-ed into another
  repository — moved its card and the footer with it: both read the live working
  directory, showing that repository's branch and its uncommitted counts. The
  dock did not. It stayed on the directory the session started in, so **Review**
  answered "No uncommitted changes" and the **Code** tree listed the wrong
  checkout while the footer, one row below, counted 35 changed files. The dock's
  three tabs and the pull-request screen now follow the same directory the card
  and footer show.

## [0.26.1] - 2026-08-05

### Fixed

- **The project you just closed is the first one the "+" offers back.** The
  recent list was ordered by when a project was *first* opened, so closing a
  long-standing one put it behind five newer projects — the list you reach for
  right after closing something was the one place that thing could not be. It is
  now ordered by the close itself, and reopening a project and closing it again
  returns it to the top. Projects already closed keep the order they had.

## [0.26.0] - 2026-08-05

### Added

- **Comment on a file you opened whole.** The dock's **Code** tab reads a file
  the way the review reads a diff, and the reason to open it mid-review is a
  change too small to judge on its own — but there was nothing to do with what
  you found there except type it out again in the terminal. Selecting lines and
  right-clicking now offers **Comment for the session**, the same box the diff
  opens, and the batch strip sits at the foot of the tab.

- **Drag files onto a terminal to put their paths at the prompt — any kind of
  file, a whole folder, or several at once.** Claude Code suggests dropping
  images into your terminal; in lich the terminal is a browser window, so a
  drop did nothing useful (and a drop that missed one navigated the window away
  from the app). Now anything dropped on a session lands at its prompt as a
  path, quoted where it needs to be and left unsent, exactly as a paste would —
  the agent then treats an image path as an image and any other path as a path.
  Files and folders found under the session's own directory — or under your
  home — paste their real path, so an edit lands on your file; a screenshot or
  a log from anywhere else is copied into `<config-dir>/lich/dropped/` and
  pastes the copy's path — a copy that is deleted three days later, so the
  folder cannot grow for as long as you use lich. A folder that neither search finds
  has no copy to fall back on, and says so rather than pretending.

### Changed

- **One batch of session comments per checkout, not one per screen.** The
  comments held for the session's next prompt were keyed by whatever produced
  them — the pull request for its diff, the checkout for the dock — so a review
  that crossed the two ended up with two batches, sent as two prompts, neither
  of them the review. They are now keyed by the checkout they are going to: a
  note taken on a pull request's diff, on a file opened whole beside it, or on
  the checkout's own uncommitted changes joins one list, visible from all three.

### Fixed

- **The dock no longer empties itself the moment you open a pull request.** The
  file tree and the review both follow the active session, and the session they
  resolved was the one the *terminal* route named: on a pull request or the
  settings screen there was no such route, so the dock kept its width and its
  tabs while its contents went blank — and the footer lost the buttons that open
  it. The session now resolves anywhere inside the project, which is where the
  dock earns its keep: a pull request's diff shows a change in a dozen lines,
  and the file it came from is one tab away.

- **A plugin install or update that cannot see the newest release now says so,
  instead of reporting success and leaving the old one in place.** Claude Code
  keeps a local clone of the plugin's marketplace, and both the install and the
  update refresh it themselves — but when that refresh fails, they only warn:
  they read the clone as it stands, decide the version already installed is the
  newest one, and exit reporting success. lich had no way to tell that apart
  from a real update, so it announced one, and the next session started on the
  same old plugin. The refresh is now lich's own first step, where it either
  succeeds or fails loudly with what Claude Code said about it.

## [0.25.0] - 2026-08-05

### Added

- **Install a theme from a git repository, and update it later.** A theme file
  you pick has no version and no way back to whoever wrote it: a fix means being
  sent another file and importing it again. Settings › Appearance › **Import**
  now opens a dialog that takes a repository URL as well — a repository with a
  `lich-theme.json` manifest and its themes beside it. lich clones it, checks
  the manifest and every theme, and installs the pack only if all of it is
  valid; ids you already have are named and confirmed before anything is
  replaced. Each installed theme then shows where it came from and at which
  version, with an action that re-clones the repository and takes the newer
  release when there is one. Picking a single file still works exactly as it
  did, and is still the right way to try a theme you are writing — it simply
  reads as unversioned, because it is.

### Fixed

- **Ctrl+Click on a link inside a session opens one tab, not two.** Claude Code
  reads the mouse itself and opens the links it prints, so the same click was
  being served twice: once by the session, once by lich. Whenever the running
  app is reading the mouse, the click is now its own — lich opens the link only
  where nothing else will.
- **The Review panel no longer shows a diff that has stopped being true.** It
  decided when to re-read the diff from the changed-file counts alone, and an
  edit that replaces text on a line already marked as changed leaves every one
  of those counts exactly where it was — same files, same `+`, same `-`, and no
  new commit. The panel held that stale diff not for a tick but indefinitely,
  which is the worst thing a review surface can do: it was most likely to happen
  while an agent was iterating on the same lines, which is precisely when you
  are watching it. The panel now reads the diff itself while it is open and
  publishes only when the text actually changed, so an idle repository still
  costs nothing and your selection and scroll position still survive a tick.
- **A file unticked by a new commit opens again instead of staying folded.**
  Ticking a file off as viewed folds it away, and a commit that rewrites that
  file correctly unticks it — but the fold was decided once and never revisited,
  so the file came back unread *and* closed, with nothing on screen to say why.
  A file whose content changes now returns to the state it would have had if it
  had just arrived, which for anything but a very large file is open.
- **The command palette tells a screen reader which row is selected.** The rows
  carried `aria-selected` on a plain button, where it means nothing, so arrowing
  through the list moved a highlight that was only ever visual. The list is now
  a proper listbox of options and announces the row under the cursor.

## [0.24.0] - 2026-08-04

### Added

- **Appearance can import custom color themes.** lich still ships the bundled
  Light and Dark themes, but Settings › Appearance now accepts theme JSON files
  saved under the app config directory. Imported themes can recolor both the
  interface tokens and the terminal palette, can be selected independently for
  the app and terminal, and can be removed without touching the bundled themes.
  Re-importing an existing id asks before replacing it, and a deleted selected
  theme returns both pickers to their automatic system behavior. A theme does
  not have to start from the documentation either: **Save template** writes a
  valid example naming every supported app and terminal color, ready to rename,
  recolor and import back. Both directions go through the same native dialogs as
  the rest of lich, so the template lands where you choose it instead of
  somewhere you have to go find afterwards.
- **Report a bug without being told where the log file is.** Reporting anything
  meant being walked to a directory you had no reason to know, to a file whose
  name nobody had said out loud. Settings now ends in **Help**: one button opens
  the log's folder in your file manager — the rotated generation in view beside
  the live one, since a bug older than today's session is usually in there — and
  another opens the bug form in your browser with the version and platform
  already filled in. lich never files the issue for you, and never needs `gh`
  installed or logged in to do any of this: it hands you the form and the file,
  you write the report and attach it. The section also says what the log carries
  — paths, project and branch names, your gh login, and never a session token —
  so you know what you are sending before you send it. It sits at the foot of
  the settings nav next to **Updates**, the two of them apart from the sections
  that configure a project: neither is something you set, and neither is
  something you open twice in a session.
- **Reopen a recent project without the file picker.** A closed project keeps
  everything it was closed with — its sessions, its name, its tab position —
  but finding it again meant walking the directory picker back to it. The "+"
  in the tab strip now lists the last five projects you closed, each reopening
  where you left it, with the picker one entry below for every other folder.
  A project whose directory has been moved or deleted says so and leaves the
  list for good. With nothing closed yet the button is the picker it always was.
- **Merge past a rule that is holding a pull request back.** Once GitHub answers
  that a rule on the base branch stands in the way, gh refuses the merge without
  ever calling GitHub — so there was nothing lich could do with that pull request
  but leave for the browser. The Merge menu now offers the same merge as a
  bypass, GitHub's own administrator override, and says so in every label it
  offers. It appears only where an override can actually help — a rule holding
  the merge, or a base branch that has moved — never over a conflict or a draft,
  which no override resolves, and never for an account that does not administer
  the repository, so a bypass on offer is one that will go through.

### Changed

- **Open a session on a fork's pull request when its author allows it.** Every
  pull request from a fork was refused a session, on the grounds that an agent's
  commits would have nowhere to push — but GitHub asks the author that very
  question when the pull request is opened, and "allow edits by maintainers" is
  on by default. lich now reads the answer: with the permission on, the fork's
  branch checks out and opens like any other, and only a fork that withholds it
  still greys the button out, saying which of the two it is.
- **A thread in Conversation shows the lines it is about, not the file.** GitHub
  sends a review comment with the whole hunk it sits in, which on a file the
  branch adds is the entire file — so a remark about ten lines arrived under a
  hundred and twenty, and finding the ones it meant was a scroll. The snippet is
  now cut to the commented span (with a little context above a single-line one),
  its lines carry the diff viewer's own green and red, and the file reference in
  the header reads the whole range: `utils.java:65-74`.
- **A refused merge says which kind of refusal it was.** gh writes one sentence
  for two very different failures and puts the difference in its tail; lich read
  only the opening and claimed conflicts either way, sending you to look for
  conflicts a pull request did not have. A conflict now says so, and a rule on
  the base branch says that instead.
- **A merge blocked by a commit rule names the rule.** An approved pull request
  with green checks and no conflicts could still be refused, with nothing on
  screen accounting for it: the cause was a ruleset testing the *commit message*
  the merge would write, which no field of a pull request mentions. Where the
  base branch carries one, the Merge button and the failure now name what it
  requires — the message, author or committer email patterns, and what each one
  expects.

### Fixed

- **Settings dropdowns read back what you picked.** A closed dropdown showed the
  stored value instead of the row you had chosen, so the default provider read
  `claude` rather than "Claude Code", and the GitHub account read `__active__`
  — an internal placeholder that means "no override" — or the host-qualified
  `github.com/you` where the row itself had said `you`. Picking again was the
  only way to be sure what was set, and the account one could easily read as
  something having gone wrong. Every dropdown now shows the same words when
  closed that it shows when open.

## [0.23.0] - 2026-07-30

### Added

- **Review a pull request without leaving lich.** Pulls only ever showed the
  parts that travel one way — the checks, the commits, the diff — so a review
  that asked for a change was invisible here and reading it meant the browser.
  The diff now carries the conversation: a thread opens inline under the line it
  is about, with its replies, and can be answered and resolved where it sits.
  Right-click a selection and *Comment on the pull request* starts one of your
  own; each comment waits with the others until **Submit review** sends them
  together as a single review — approving, commenting, or requesting changes,
  with a summary of your own above them. Comments waiting to be sent are marked
  as pending and survive a refresh, a collapsed file and a restart, so a review
  written over an afternoon is still there. A new **Conversation** tab holds the
  whole exchange in the order it happened — verdicts, comments on the pull
  request itself, and the threads whose lines the branch has since rewritten,
  which no diff can show. Settled threads fold themselves away behind a count.
- **Review comments, handed to the session as one prompt.** A diff could give
  the session a *reference* — a file, a line range — but never an instruction,
  so anything you actually wanted changed had to be typed out by hand while
  looking straight at it. Right-clicking a selection, in the Review dock or in a
  pull request's Files changed, now also offers *Comment for the session*: a box
  opens between the lines themselves, and the note is held against them instead
  of being written out. Comments collect at the foot of the panel in the order you
  read the diff, each removable on its own,
  and one *Send* hands the whole batch over as a single prompt — pasted into the
  session unsent, so the last word before the agent starts is still yours. They
  outlive leaving the tab but not a restart: a line number written before an
  edit points somewhere else after it. On a pull request's diff both destinations
  are offered side by side, named for where the note goes.
- **Every worktree gets a dev-server port of its own.** Two worktrees of one
  project both ran `pnpm dev` and both wanted the same port, so the second one
  lost — and the setup script that had just installed the dependencies had no
  way to know it should have picked another number. Every session now starts
  with `LICH_WORKTREE_PORT` set to a port derived from its checkout's path:
  `PORT=$LICH_WORKTREE_PORT pnpm dev` in the setup script (Settings › Project),
  or in the terminal, and both worktrees come up. The number is the same every
  time for a given checkout, so a bookmark to it keeps working across restarts.
- **Settings › Providers › Claude can show what a session has cost.** Off by
  default, and deliberately so: on a subscription plan the number is noise, so
  with the setting off the footer shows nothing at all — no zero, no greyed-out
  figure — and lich never even reads the transcript for it. Turned on, the
  footer carries the session's spend at API prices beside the context ring,
  summed across every turn it has run, including the conversations it cleared
  and the sub-agents it spawned. The total survives a restart, and a session
  parked with its worktree keeps it when you reopen it. Prices ship with the
  binary and refresh themselves from the published price table the first time a
  session runs a model that binary never heard of; while a model has no known
  price, the readout stays absent rather than quoting a total that is missing a
  turn.

### Changed

- **New app icon.** The purple flame is now a monochrome one that inverts with
  the colour scheme: white on dark, black on light. The window and tab icon
  follows the scheme live; the launcher, dock and taskbar icon is a single
  image the desktop cannot re-theme, so it ships white.

### Fixed

- **The Merge button says no before the click, not after.** Merging a pull
  request GitHub would not take — a review missing, a reviewer asking for
  changes, a conflict, the base branch moved on — offered the button anyway and
  answered with a toast that named none of those reasons. The button is now
  disabled for each of them, and hovering it says which. Everything else it
  still offers: a failing check no rule requires merges fine, a base branch
  governed by a ruleset merges fine, and GitHub still deciding is not a no. The
  call stays yours, and where GitHub does refuse, it refuses out loud.
- **The Merge menu offers what your repository actually accepts.** A repository
  can pin a branch to one merge method — squash only is the common one — and
  nothing in a pull request says so, so the menu offered all three and GitHub
  refused two of them after the click. lich now reads the base branch's rules
  and offers only the methods that branch takes. A branch nothing governs, or
  an answer lich cannot read, still offers all three: the menu never comes back
  narrower than the truth.
- **Merging over red CI says so first.** A failing check that no rule requires
  does not block a merge on GitHub, and lich offers the merge for the same
  reason — the call is yours. It just used to offer it in silence, with the red
  a line away in the status row. The Merge button now carries the number of
  failing checks, and hovering it says GitHub will merge anyway.
- **Dropdown menus are as wide as what they say.** Every menu was pinned to the
  width of the button that opened it, so the ones hanging off a small control —
  New Session, the pull request filter, Merge — wrapped their items over two and
  three lines. They size to their own text now, on one line each, with a little
  more room around it. A select still matches its field, which is the one place
  the old behaviour was right.
- **Settings › Font lists your installed fonts on Windows.** The picker read the
  font list from fontconfig, which Windows does not have, so it offered nothing
  beyond the bundled default and whatever was already selected. It now reads the
  fonts Windows itself records, folding every weight of a family onto one entry.
- **Links open in your browser on Windows.** Clicking an external link — a pull
  request, a release page — called the Linux opener and did nothing at all, with
  only a line in `lich.log` to show for it. Each platform now uses its own
  opener.
- **Open in editor works on a Windows path with a space in it.** The command
  handed to the session was quoted for a Unix shell, which cmd.exe does not
  understand, so a file under `C:\Users\First Last\` opened as a path cut at the
  space — and a file whose own name held one never opened at all. The quoting is
  now the session shell's own.
- **A file cannot open something else on Windows.** Opening a file with no
  `$EDITOR` set passed its path through a shell that reads `&` as the end of a
  command, so a file named `a&calc.txt` — which any branch you check out is free
  to carry — ran `calc` when you opened it. The path is now handed over as a
  plain argument, with no shell in between. A path cmd.exe cannot express at all
  opens with the default handler rather than being run.
- **lich no longer vanishes mid-session on Windows.** Tracking a session's
  working directory reads it out of the child process's own memory, and a length
  that memory reported odd — which a 32-bit child, or one exiting mid-read, does
  — crashed the whole app. The window stayed on screen still showing its
  terminal, so the only sign was that nothing ever updated again and reloading
  found nothing listening. The read now refuses a length it cannot use. A crash
  that does happen is also written to `lich.log` now: it used to go to a console
  the Windows build does not have, leaving the log to simply stop with no trace
  of why.
- **A session no longer offers to resume a conversation that is gone.** Reopening
  a session lich had run Claude Code in asked whether to continue that
  conversation — and answering yes could drop you into a terminal showing
  Claude's "no conversation found" error instead of a session. lich stored the
  conversation's id for good, but Claude Code prunes its own transcripts, so an
  old enough session was offering something that could no longer happen. The
  question is now only asked while the conversation is still there; when it is
  not, the session starts fresh and says so.
- **A session whose worktree was deleted outside lich no longer opens an empty
  terminal.** Removing a checkout by hand left its session behind, pointing at a
  directory that is not there: opening it mounted a terminal that stayed blank,
  with nothing on screen to say why. lich now recognises the missing checkout,
  says so, and closes the session — closes, not deletes, so re-creating the
  worktree brings the session and its conversation back.
- **A session that fails to start now says why.** Every other reason a terminal
  could fail to open — a provider binary that is not installed, or a wrong path
  in Settings › Providers — failed in silence behind a blank terminal. The
  failure is now reported, and the session stays, ready to retry once the cause
  is fixed.

## [0.22.0] - 2026-07-28

### Added

- **macOS installs through Homebrew.** `brew install omartelo/tap/lich` puts the
  release binary on your PATH on Apple Silicon and Intel alike, and `brew
  upgrade` carries it forward from there. It also settles the Gatekeeper prompt
  that a hand-downloaded binary raises: the binaries are still unsigned, but
  Homebrew does not mark what it installs as quarantined, so there is nothing
  left to clear by hand. Every release publishes the formula automatically.

### Changed

- **A Homebrew install updates through Homebrew.** lich updates itself in place
  on macOS, which would have meant overwriting a file Homebrew owns and tracks —
  leaving `brew` naming a version that is no longer the one running. Homebrew
  installs now offer the `brew upgrade` command the way Linux installs offer
  their package manager's, instead of the self-update button.

### Fixed

- **The mouse works again after coming back to a session.** Leaving a session
  and returning to it left clicking, scrolling and dragging dead inside the
  running program — Claude Code, or any terminal app that reads the mouse — while
  the keyboard kept working, until a keystroke happened to bring it back. Hiding
  a session destroys its terminal and showing it rebuilds it from a snapshot, and
  that snapshot restored the app's request to receive mouse events but not the
  format it asked to receive them in. The rebuilt terminal fell back to a format
  from 1980 that lich does not transmit, so the app was sent nothing at all. The
  format is now restored with the rest of the terminal's state.
- **The log file stops burying real failures under routine git output.** The
  footer polls every open checkout several times a second, and two of the git
  calls behind it answer "no" as a matter of course: a repository with no
  commits has no `HEAD` to resolve, and a path that is not a repository has no
  branch to name. Both ran through the path that treats any failure as one worth
  reporting, so each poll filed a warning — thousands a day into a log that
  rotates at 5MB, pushing out the failures a bug report is actually about.
  Discarding a newly created file did the same, once per discard, for the check
  that asks whether the file exists in `HEAD`. Those calls now ask quietly;
  everything a person is waiting on still reports as before.

## [0.21.1] - 2026-07-27

### Fixed

- **One session loading no longer freezes every other terminal.** A resumed
  Claude session with a large transcript floods its terminal, and while the
  window was busy swallowing it the socket that carries terminal output stopped
  being read. That backpressure used to land on the loop reading the PTYs: the
  read stalled, the PTY buffers filled, and every shell in every session — not
  just the one that was loading — stopped dead until the socket recovered.
  Output now leaves each session through a queue of its own, so a window that
  falls behind slows down the session producing the flood and nothing else.
- **Terminals stop degrading after a dozen tab switches.** Hiding a session
  destroys its terminal and showing it builds a new one, but the renderer's
  graphics context was only handed back when the browser got around to
  collecting it. Chromium keeps sixteen alive and force-loses the oldest beyond
  that, so switching between sessions eventually killed the renderer of a
  terminal in use: it froze for the three seconds spent waiting for a restore
  that never came, then fell back to the slower text renderer for good, with
  cell metrics that no longer matched the ones its grid had been fitted to. The
  context is now released the moment the terminal is destroyed.

## [0.21.0] - 2026-07-27

### Added

- **A project can pick which GitHub account it talks to.** `gh` keeps one active
  account per host, so a repository only a second account can see answered every
  pull request lookup with "Could not resolve to a Repository" — the same message
  GitHub gives for a repository that does not exist. A new **Version Control**
  section in Settings names the account for the project at hand, chosen from the
  ones `gh auth status` lists, and every GitHub call lich makes for that project
  — the badge, the pull request list, checks, diffs, merges and PR checkouts —
  runs as it. Left at "gh's active account", nothing changes. An account is named
  by its host as well as its login, so one that lives on a GitHub Enterprise
  instance is offered — and found — like any other, and the same login on two
  hosts stays two accounts; the host is spelled out in the picker only when there
  is more than one in play. The account governs what lich reads from GitHub, not
  what git does: a push still rides the remote's ssh key and signs with the
  global `user.email`.
- **Approving a pull request no longer means leaving lich.** An Approve button
  sits beside Merge on the pull request screen and files the approving review
  through the project's GitHub account. Once the review lands, the button reads
  Approved and stops offering itself — GitHub would happily take a second one,
  but nobody means to send it. A pull request that is already merged or closed
  cannot be reviewed and says so; a draft or a conflicting one still can. GitHub
  refuses an account approving its own pull request, and that refusal now reads
  as the sentence it is. Reviews with a body, and requesting changes, are not
  here: a review comment belongs to the line it is about, and lich has nowhere to
  attach one yet.

### Fixed

- **GitHub failures now read as sentences instead of `gh` output.** The pull
  request screens used to paste whatever `gh` printed — `GraphQL: Could not
  resolve to a Repository with the name 'acme/private'. (repository)`, prefixed
  by the command lich had run. Each failure lich can actually hit now says what
  happened and what to do about it: an invisible repository points at the account
  picker, a signed-out `gh` names `gh auth login`, a rate limit says to wait, a
  refused merge says why. Anything unrecognised says so plainly; `gh`'s own text
  goes to lich's log, where it was always the more useful place for it.
- **git failures read as sentences too.** The worktree dialog, the discard flow
  and the sidebar used to show git's own stderr, prefixed by the subcommand lich
  had run — `git worktree: fatal: '…' contains modified or untracked files, use
  --force to delete it`, or, when git refuses by exit status alone, the words
  `exit status 1`. A rejected branch name now names the branch, a taken name says
  it is taken, a folder that is not a repository says so, and a dirty worktree
  says where to remove it. git's own text goes to lich's log.
- **The pull request badge follows the project's GitHub account too.** It looked
  the branch's PR up on its own path, so it kept answering as `gh`'s active
  account while the screen beside it used the project's — a badge that vanished
  on the repositories the account picker exists for.
- **Three more browser reflexes stop firing.** Holding Shift used to let a chord
  through: Ctrl+Shift+P still raised the system print dialog, Ctrl+Shift+O the
  bookmark manager, and Ctrl+Shift+Q quit Chromium, which quits lich — the same
  fatal move Ctrl+W was already stopped from making. They fired everywhere,
  terminals included, since a terminal encodes neither of them. The devtools
  chords, reload and F11 stay where they are.

## [0.20.0] - 2026-07-26

### Added

- **lich now lists a repository's open pull requests, and can open a session on
  one.** A pull-request button in the tab bar, beside Settings, parks a "Pull
  requests" card at the top of the sidebar and opens the list — the one way in
  that does not already require a pull request, since every other entry appears
  only once a checkout has one. A column holds every open PR — number, title,
  author, how long ago it moved, and a dot for its checks — with quick filters
  (all, ready, drafts, failing) and a sort that remembers itself. The filter box
  takes GitHub's own qualifiers beside the words it matches: `is:merged`,
  `is:closed` and `is:all` reach past the open ones, and `is:draft`, `is:fork`
  and `review:approved` / `review:changes-requested` / `review:required` narrow
  what came back. One call brings back the 50 most recently updated, and the
  column says so when that is all of them. Selecting a pull request shows it in
  full, whatever branch the checkout is on and whether or not it is still open —
  its status line reads Open, Draft, Merged or Closed, and says where the review
  stands beside the checks and the conflicts. The column collapses to a rail
  when the pull request wants the width, and stays collapsed until it is asked
  back. A worktree's own pull request card is untouched: it still opens that one
  pull request alone, without the list. **Open in Session**, beside Merge, checks
  the PR's head branch out into its own worktree and starts a session in it, with
  the pull request card already parked so the session carries its PR. A branch
  already checked out is reused rather than checked out twice — the button reads
  "Go to session" once one is live — and a pull request from a fork is refused
  up front, since its commits could never be pushed back.

### Fixed

- **A worktree behind a symlinked path is recognised as the checkout it is.**
  git reports a checkout by its fully resolved path while lich built one by
  joining names onto the data dir, so the same directory travelled under two
  spellings wherever a symlink sat in the way — every path on macOS, and a short
  name on Windows. The session living in a worktree was then not seen to live
  there: resuming a kept worktree opened a second one beside it, and **Open in
  Session** offered to create what was already checked out. Both sides of the
  comparison now resolve the same way.

## [0.19.0] - 2026-07-25

### Added

- **The Pulls screen now lists the commits a pull request would land.** A new
  "Commits" tab, counted next to its name, shows every commit oldest first: the
  subject line, who committed it and when, and clicking a row opens its message
  body — the branch's story, which the diff and the file list never tell. The commits ride along with the lookup the screen already makes,
  so it costs no extra round-trip.

### Fixed

- **The shell no longer behaves like a browser.** The window is one only by
  construction, and its reflexes leaked through everywhere except a focused
  terminal, which already swallows them: a locale that did not match the UI
  raised the translate bubble on startup; Ctrl+W closed the window, which quits
  lich; Ctrl+T and Ctrl+N opened tabs and windows; Ctrl+P, Ctrl+S and Ctrl+O
  opened dialogs with nowhere to land; Ctrl+Shift+Delete would have wiped lich's
  own saved settings along with the browsing data; right-clicking the UI offered
  Back, Reload and Save as; dropping a file on the window replaced the app with
  that file, with no address bar to come back from; and middle-clicking a link
  spawned a browser window. All of it is now refused. Reload, the devtools chords
  and the terminal's own right-click menu are deliberately kept, and every chord
  still reaches a terminal as its PTY sequence — Ctrl+W stays delete-word,
  Ctrl+U kill-line, Ctrl+D end-of-file.
- **A new directory of files now counts as the files it holds, not as one.** The
  changed-file count came from `git status --porcelain`, which reports an
  untracked directory as a single `?? pkg/` entry — so an agent writing 25 files
  into fresh packages showed 4 changed files in the footer and on the session
  card, while the Review tab listed all of them. The count now asks git for
  every untracked file; the line totals were already right.
- **Merging a pull request now clears its badge everywhere, at once.** The
  footer, the session cards and the sidebar's "Pull request" entry only looked
  the pull request up again when the checkout's HEAD moved, or when the window
  lost focus and got it back — and a merge does neither, since the commit lands
  on the base branch, on the remote. Merging from the Pulls screen emptied that
  screen while every badge around it went on reading `#N Open` until you clicked
  away to another window and back. Merging, opening a pull request and the
  header's reload button now retire the shared answer and re-read it.
- **A model newer than your lich no longer reads its context window as 200k.**
  Opus 5 sessions showed five times their real usage in the footer, because the
  window came from a table of the 1M models and anything missing from it fell
  back to the smallest window that fit — so every model launch needed a release
  here. The rule is now the other way round: Haiku is the 200k exception and
  everything else is 1M, which is what a model released after your build reads
  without a new version.
- **A pull request with hundreds of changed files no longer locks the app.**
  Every file in a diff panel starts expanded, and an expanded file builds its own
  CodeMirror view — so a 191-file pull request built 191 editors in one go, each
  followed by a language chunk re-configuring its document. Chromium offered to
  kill the page, and the screen stayed unusable well after it recovered. A file's
  editor is now built only once its card comes near the viewport; until then the
  card holds a placeholder of the file's height, so the scrollbar still measures
  the whole diff. An editor that has been built stays built, keeping its
  selection and highlighting when you scroll back. That 191-file diff now settles
  in 465 ms with 8 editors, against 13.7 s with 191. The dock's Review tab shares
  the same cards and the same fix. Files changed also stopped refetching the diff
  every time the window regained focus — a new commit still refreshes it.
- **The pull request screen no longer waits behind a bare "Loading…".** Both the
  lookup and the diff are `gh` round-trips of about a second, and on a screen
  that size a single muted line read as a failure. Each now holds the shape of
  what is coming — title, actions, status line and tabs for the pull request;
  file tree, toolbar and file cards for Files changed.

## [0.18.0] - 2026-07-25

### Added

- **The pull request badge keeps up with the session working next to it.** A
  commit — or the push that opens a pull request — now reaches the badge, the
  checks and the diff on its own, instead of waiting for you to click away to
  another window and back. Git status also follows a checkout that is being
  worked in every second rather than every three, settling back to the slower
  cadence once it goes quiet, so nothing extra is spent on idle projects.

- **Open, review and merge pull requests without leaving lich.** A branch's
  GitHub pull request now opens as a full-screen view — reached from the footer
  PR badge, a session card's `#N`, or a session's "Pull request" menu — that
  parks a card in the worktree's sidebar group beside its session, the way the
  Settings screen does. The Overview tab renders the description as markdown
  alongside the checks and mergeability; the Checks tab lists every check —
  what failed first, what is still running and for how long — and opens its run
  in the browser, refreshing itself every ten seconds while any of them is still
  going; the Files changed tab shows the whole
  diff next to a file tree that jumps to a file on click — hide the tree and
  the diff takes the whole width — folds every file at once when the review
  gets wide, and lets you tick each one off as viewed: the file folds away and
  the header counts how far you are. Merge from the header
  — squash, a merge commit or rebase, editing the commit message first if you
  want — and the merge offers to remove the branch's worktree once it lands, or
  open a pull request when the branch has none. A reload button covers what
  nothing can announce (a review, a check going green). It reuses the `gh` CLI
  already behind the footer badge, so a repo without `gh` or a non-GitHub remote
  simply shows nothing.
- **The footer shows the active session's model and context window.** The status
  strip now names the model the active Claude session runs and its reasoning
  effort (e.g. `opus 4.8 · xhigh`), marked with the provider's icon, and a small
  ring beside it fills with the percent of its context window in use; hovering
  the ring shows a fuller bar and the exact tokens against the window size. It
  refreshes as the context grows through a turn, read off the conversation's
  transcript. The ring turns amber past 80% and red past 95%, so a session
  drifting toward auto-compaction is visible without opening `/context`. The
  percent is taken against the model's native window (1M for current
  Opus/Sonnet/Fable, 200k for Haiku). The readout can be turned off under
  Settings › Providers › Claude Code. Needs no change to the user's statusline;
  other providers stay blank until they report a session id of their own.
- **The file tree tracks the working tree live.** The Files tab now lists
  untracked-but-not-ignored files alongside tracked ones and drops any file
  deleted from disk, so a file created or removed during a session shows up
  without a commit — it is no longer frozen at the session's starting set.
- **The file tree shows each changed file's line delta.** A modified or new
  file carries the same `+added −deleted` pair the review panel and footer use,
  reusing the diff already parsed for the review — a clean file stays bare.
- **Right-click in the file tree.** A directory's context menu offers Expand all
  and Collapse all over that folder's subtree; a file's offers Open in editor. A
  GUI `$VISUAL`/`$EDITOR` — or the platform opener (`xdg-open`, `open -t`,
  `start`) when neither is set — launches detached; a terminal editor (vim,
  nvim, nano, …) opens in a fresh lich terminal session rooted at the checkout,
  since a detached launch would leave it with no controlling terminal. The
  editor is resolved from the login shell, so a GUI launch still sees rc exports.

## [0.17.0] - 2026-07-24

### Added

- **The session sidebar now groups by worktree.** With several worktrees open,
  a flat list of cards made it hard to tell which terminal or provider belonged
  to which checkout. Sessions sharing a worktree now sit under one static
  divider titled with the worktree folder name, so the checkout each card
  belongs to reads at a glance while the branch stays on the card. Grouping
  keys off each session's checkout
  path fixed at spawn, never its live cwd — a `cd` deeper into the tree never
  moves a card to another group. A drag reorders within a group only, and a
  project with no worktrees keeps its old flat, header-less list.
- **Search the base branch when creating a worktree.** The New Worktree
  dialog's base picker is now a filter: type to narrow the worktrees, local and
  remote branches by name and pick with the arrow keys or the mouse — finding
  `develop` or `main` in a repo with dozens of remote branches no longer means
  scrolling a collapsed list.
- **Collapse or expand every file in a review at once.** A toggle in the review
  dock header folds the whole diff down to its file headers, or opens it all
  back up, so a large changeset is quick to skim.

### Changed

- **The interface has been reskinned.** One idiom throughout — elements are
  defined by spacing, hover and hairline seams instead of nested bordered
  boxes: session and settings cards become borderless rows, review file diffs
  become open surfaces separated by a hairline, footer and menu controls lose
  their chip borders, and the segmented controls, tabs and dialogs tighten up.
  The zinc palette and the window layout are unchanged.
- **Notifications read cleaner.** The bell shows a small red dot instead of a
  white count; the count moves into a titled dropdown, and the "needs your
  input" toast gains an amber icon and the name of the project it came from —
  and no longer lands on the top bar's corner buttons.

### Fixed

- **The light theme no longer glares.** Every surface was pure white, so panels
  had no separation and the large terminal pane was blinding. Light is now a
  soft light-gray canvas with near-white raised chrome, mirroring the dark
  theme's depth: the ground (and terminal) sit darker than the sidebar, cards
  and menus that lift above them, and the hover/selection fill is dark enough to
  read again.
- **A deletion line no longer bleeds through a diff file's sticky header.** The
  header's rounded corners let the red of a scrolled-under deletion peek out; it
  now sits flush and covers the content beneath it.

## [0.16.0] - 2026-07-23

### Added

- **A fresh worktree now sets itself up.** Creating a worktree copies the
  gitignored `.env*` files over from the main checkout — a worktree starts
  with tracked files only, so env files and local credentials were always
  missing from a new checkout. A `.worktreeinclude` file at the repository
  root overrides the patterns (globs, one per line; a slashless pattern
  matches by basename at any depth). Wholly ignored directories
  (`node_modules`, build output) are never copied — installing those is the
  job of the new per-project **setup script** (Settings › Worktree), which
  runs in the new worktree session's terminal ahead of the agent, so a
  `pnpm install` happens where you can watch it. The session opens even if
  the script fails, resuming a kept worktree never re-runs it, and Windows
  skips the script wrap while the port stays experimental.

### Fixed

- **A session spawned directly on a provider now inherits your login shell's
  environment.** lich is a GUI app, never started from a terminal, so its env
  snapshot is the graphical session's — it never sourced `.zshrc`/`.bashrc`/
  `config.fish`/`.profile`. A `shell` session hid this (the spawned `$SHELL`
  sources its own rc), but a provider spawned directly (Claude Code, Codex, …)
  saw only the launch env, so a `${VAR}` expansion in `.mcp.json` — e.g. an MCP
  server's auth token exported in your rc — came up empty. lich now resolves the
  shell env once at startup (`$SHELL -l -i -c` dump) and merges it over the
  launch snapshot, so both provider and shell sessions get the full environment.
  Best-effort: `$SHELL` unset or any failure keeps the launch env. Windows
  without a `$SHELL` (env lives in the registry) is not covered.
- **Closing a worktree session only prompts to remove the checkout when it is
  the last one there.** A worktree can host more than one session — a provider
  plus a hand-opened shell rooted at the same path — and closing the throwaway
  shell offered to remove the whole checkout, so one accidental confirm discarded
  the provider's work. The prompt is now gated on the closing session being the
  last occupant of its worktree path; while a sibling still lives there, closing
  just closes.

## [0.15.0] - 2026-07-23

### Added

- **An Updates section in Settings.** It shows the running lich version with a
  "Check for updates" button that forces the release check right now (the
  automatic one still runs at startup and hourly), reopens the current
  version's patch notes on demand, and shows the Claude Code plugin's installed
  version with its own check, install and update actions.

## [0.14.0] - 2026-07-23

### Changed

- **A project may now sit with no session at all.** Closing the last one no
  longer spawns a replacement, and opening a project no longer seeds a first
  session — both land on an empty screen, the same shape as the no-project-open
  landing screen, with a button that opens a session when you want one. The
  sidebar's "+" still picks the kind. An empty project stays empty across a
  restart, Home included.
- **The stored Claude session id is now a provider session id.** lich runs four
  provider CLIs, but the column, the struct field, the store method and the
  hook payload were all still named after Claude alone. The `sessions` table's
  `claude_session_id` is renamed to `provider_session_id` on open (existing ids
  carry over — the rename is the migration, nothing is stranded);
  `store.Session.ClaudeSessionID` becomes `ProviderSessionID`
  (`providerSessionId` over the wire), and `SetClaudeSession` becomes
  `SetProviderSession`. The `/session-start` hook now takes
  `provider_session_id` and still accepts the old `claude_session_id` so plugin
  releases before v0.3.0 keep working — see `docs/hooks/session-start.md`.
  Resume itself stays Claude-only: `--resume` is a Claude Code flag.

### Fixed

- **Dragging a tab or session card no longer scrolls its strip.** Reorder drags
  are clamped to the strip's own axis, so pulling a project tab downward (or a
  session card sideways) can't overflow the container and trigger dnd-kit's
  auto-scroll on the cross axis. The dragged tab and session card also stay
  solid instead of turning into a see-through ghost — the old opacity fade is
  gone, and the card no longer sits in its translucent hover state (the pointer
  rides it for the whole drag) while sliding across its neighbours.
- **Zoom now works on layouts with a dedicated "+" key** (German, for one).
  The chords matched only the physical Equal/Minus keys, so on those layouts
  nothing claimed the press and Chromium's own zoom ran instead — the exact
  double-zoom the physical-key matching was built to prevent. The typed
  character is now checked as a fallback.
- **Stale results can no longer outrace fresh ones in the footer badges.** A
  slow git-status poll resolving late could overwrite the newer status the
  session hooks had just fetched, and the pull-request badge kept showing the
  previous directory's PR while the new lookup was in flight.
- **The command palette reopens clean.** Toggling it closed with the hotkey
  kept the previous filter and cursor for the next open; and Ctrl+F no longer
  opens the terminal search box hidden beneath an open palette.
- **A failing file picker now says so** with an error toast instead of
  failing silently.
- **The self-update download no longer dies on a normal connection.** The
  binary download shared the 5-second timeout meant for small metadata reads,
  and that timeout covers the whole transfer — so on anything but a very fast
  link the download was cut mid-stream and self-apply (Windows/macOS) failed
  every time. The download now gets its own generous ceiling.
- **A renamed worktree session keeps its name across keep/resume.** Resuming a
  kept worktree re-created the session with the "automatic title" flag reset,
  so the next AI-generated title overwrote the name you chose. The flag now
  survives the park/resume cycle.
- **Holding a hotkey no longer fires it repeatedly.** Key auto-repeat on
  Ctrl+Shift+T could spawn a stack of sessions from one held chord (and
  Ctrl+K would flap the palette); hotkeys now fire once per press.
- **A failed in-place restart can be retried.** If launching the successor
  process failed (say, the binary mid-swap by the package manager), the
  restart coordinator latched anyway and every later `/restart` silently did
  nothing until the app was relaunched by hand.
- **Sessions that exit on their own no longer leak their PTY handle**, and
  closing a session during its spawn round-trip no longer strands the PTY or
  drops a queued update command.

## [0.13.0] - 2026-07-23

### Added

- **Terminal text size is now its own setting** (Appearance › Terminal text
  size, 8–32px, persisted). Interface zoom no longer touches the terminal, so
  this is the control for how big terminal text is — and, unlike zoom, changing
  it does change how much fits on screen, so a running session reflows to the
  new width.

### Changed

- **Interface zoom now scales only the interface.** It used to scale the
  terminal along with everything else, which handed the terminal a different
  amount of room at every zoom step and re-wrapped whatever was running in it —
  a TUI mid-session would rewrap and its scrollback would keep the old wrap.
  Zoom now moves the interface (rail, tabs, sidebar, footer, dialogs) and leaves
  the terminal grid exactly where it was; terminal text has its own size setting
  above.

### Fixed

- **Zoom no longer applies twice.** `Ctrl +` is physically `Ctrl+Shift+=` on
  every common layout, but the shortcut was declared as the character `"+"` with
  Shift explicitly off — a combination no keyboard can produce. Zoom in therefore
  never matched, nothing called `preventDefault()`, and Chromium ran its own zoom
  accelerator, while zoom out (`Ctrl −`, no Shift needed) matched and scaled the
  app instead. Two zooms, disagreeing with each other and with the Appearance
  buttons, and clipped layouts once they compounded. Zoom chords are now matched
  on the physical key (`event.code`), which is the same on every layout, so the
  app is the only thing that zooms. The numpad keys work too.
- **Zooming no longer leaves the window part-empty or cuts the layout off.** The
  app scaled itself with CSS `zoom`, which scales rendered boxes but leaves
  `vh`/`vw` as physical viewport units, so the `100vh`/`100vw` app root rendered
  at viewport × zoom: short of the window when zoomed out, overflowing when
  zoomed in — and the page's `overflow: hidden` cut the overflow instead of
  scrolling it. Scaling now moves the root font size instead, which every
  interface measurement already follows, so the layout fills exactly one window
  at any zoom level.

### Removed

- **The `Zoom in`, `Zoom out` and `Reset zoom` entries from configurable
  hotkeys.** These chords exist to shadow Chromium's built-in accelerators, and
  an accelerator is bound to a physical key rather than to a character, so they
  cannot be expressed as a rebindable character combo — that mismatch was the bug
  above. Any custom binding saved for them is ignored on load; every other hotkey
  is untouched and still configurable.

## [0.12.0] - 2026-07-21

### Changed

- **The in-app updater now updates Arch through the AUR.** On Arch (and its
  derivatives) the update prompt pastes `yay -S lich-bin` instead of the
  `install.sh` one-liner, keeping the install tracked by the user's AUR helper.
  Since `yay` does not know how to relaunch lich, the pasted command chains an
  explicit restart using the terminal session's own loopback credentials. Other
  distros are unchanged.

### Fixed

- **The app window now shows the lich icon.** The frontend served no favicon,
  so the Chromium `--app` window fell back to a generic page icon in the
  taskbar (most visible on Windows). The app icon now ships with the frontend
  and is declared in the page head.

### Added

- **A one-click Restart button after a Windows/macOS self-apply.** Once the
  update is downloaded and swapped in, the toast now carries a **Restart**
  button that relaunches lich in place instead of only telling you to restart
  by hand. It drives the same `/restart` in-place relaunch the Linux installer
  already uses; the button stays until you use it, since the new binary only
  takes over on the next launch.
- **lich is on the AUR.** `yay -S lich-bin` (or `paru -S lich-bin`) installs
  the released binary; every release now pushes the updated PKGBUILD to the
  AUR automatically.

## [0.11.1] - 2026-07-21

### Fixed

- **The footer bar's working directory now follows `cd`.** It read the
  session's static start path, so a `cd` in the terminal moved the session
  card but left the footer stale. It now overlays the same live-cwd source the
  card follows.

### Changed

- **The session cwd is polled every ~300 ms** (was every 2 s), so a `cd` shows
  up in the card and footer promptly. Each read is one cheap syscall and emits
  only on change, so a static directory still costs nothing.

## [0.11.0] - 2026-07-21

### Added

- **A "what's new" popup after an update.** The first time you open lich on a
  new version, a dialog summarizes what changed — the release's changelog
  section, grouped into Added / Changed / Fixed, with a link to the full notes.
  It fires once per release and never on a fresh install. The notes are read
  from the changelog baked into the binary, so the popup works offline.
- **Pick which provider new sessions spawn by default.** lich was wired to open
  Claude Code for the routines that don't ask — a new worktree, the new-session
  hotkey, a project's first session. Settings › Providers now has a "Default
  provider" picker over the enabled harnesses, so those routines spawn Codex,
  opencode or Crush instead if you prefer. Disabling the chosen default falls
  back to the first enabled provider; the per-session New Session menu still
  picks a one-off provider as before.
- **Command palette — Ctrl/Cmd+K.** One shortcut, from anywhere, to jump to any
  session across every project — or to a project — without hunting through the
  tabs (which only show the active project's sessions). Type to filter by
  session label, project or path; ↑↓ to move, ↵ to open, Esc to close. Each
  session row shows its project, path and live status (busy / waiting / done).
  The shortcut is rebindable in Settings › Hotkeys, since Ctrl+K otherwise
  shadows the shell's kill-line. Jump-only for now — running actions from it can
  come later.
- **Search within a terminal — Ctrl+F.** Opens a find box in the top-right of
  the terminal: type to jump to the next match as you go — every match
  highlighted, with a live counter — Enter / Shift+Enter to step forward and
  back, and Esc to close. Like VS Code's terminal, Ctrl+F shadows the shell's
  own forward-char while the box is open; Esc hands the key back to the shell.
  Pairs with reload-surviving scrollback — there is now more history worth
  searching.
- **Terminal scrollback now survives a full page reload.** Reloading the window
  used to leave every terminal blank until new output arrived — the shells kept
  running, but their recent history lived only in the page. The backend now
  keeps a capped tail of each session's output and replays it into the terminal
  on reconnect, so a reload restores what you were looking at. The tail is
  bounded (2 MB per session), so very old scrollback still ages out.
- **Launching lich twice now focuses the open window** instead of failing. The
  second process detects the running instance holding the pinned port (via
  `runtime.json` and a token-gated liveness ping) and hands its URL to Chromium,
  which forwards to the running browser and brings its window to the front, then
  exits cleanly. A genuine port conflict — a non-lich process on the port —
  still fails with the same clear error as before. Window focus is best-effort:
  Wayland forbids an external process from raising a window, so lich relies on
  Chromium's own profile-lock IPC.
- A **notification queue** in the top strip — a bell beside the settings gear —
  gathers every session needing attention across all projects into one
  count-badged list: a session blocked waiting on you, or a turn that finished
  and you have not seen. Clicking a row routes straight to that session, even in
  a background project, so you can work in one project and jump to a
  notification from another without hunting for it. It is the persistent surface
  for the same signal the attention toast raises transiently (a toast is missed
  if you are away). The session you are currently viewing is never queued — its
  own terminal already shows the state — nor is a running (`busy`) one; a
  finished turn drops off once it has been seen. The queue lives in the page, so
  a full reload empties it until new events arrive.

### Changed

- **New app icon** — the purple meteor mark now ships across the Linux desktop
  entry, the Windows executable and installer, and the packaged icons.
- **The update check now repeats hourly, not just at startup.** A session left
  open for a long time now notices a new lich release mid-run instead of only on
  the next launch. The poll never stacks a second toast for a release it already
  surfaced, and dismissing one still holds until a genuinely newer version
  ships. Hourly keeps well within the unauthenticated GitHub API's rate limit.
- **Keeping a worktree now keeps its session, ready to resume.** Closing a
  worktree session and choosing to keep the checkout used to throw the session
  away — reopening the worktree later started a blank Claude with none of the
  earlier conversation. lich now parks the session instead of deleting it, so
  reopening the worktree brings it back and offers to continue the same Claude
  conversation right where it left off. Removing the worktree (rather than
  keeping it) still clears the session for good.
- **Footer bar spacing tightened.** The items sit closer together and the Browse
  code icon now matches the size of its neighbors.

### Fixed

- **Reopening an existing worktree no longer spawns a new one from its branch.**
  The new-worktree picker listed a worktree's branch twice — under "Worktrees",
  where picking it reopens the worktree, and under "Local branches", where
  picking it creates a new worktree off that branch — with the local list open
  by default, so the obvious choice quietly made a second worktree from the
  first. A branch already checked out in a worktree is now shown only under
  "Worktrees", and that group is expanded by default, so selecting it resumes
  the existing worktree.

## [0.10.0] - 2026-07-20

### Added

- An **Open Terminal** item on an agent session's card context menu spawns a
  plain shell rooted at that card's working directory — the live cwd when the
  watcher has reported one, else the session's start path — so dropping a
  terminal into the worktree an agent is running in no longer needs a manual
  `cd`. Shown only for agent sessions (a shell card already is one); the new
  shell is a full persisted session, like the `+ → Terminal` launcher.

### Changed

- License changed from MIT to **AGPL-3.0-only**. lich stays open source, but
  any distributed or network-served derivative must publish its source under
  the same license. Releases up to and including v0.9.0 remain under MIT.

### Fixed

- On Windows, `Ctrl+V` did not attach a clipboard image in Claude Code: Claude
  binds image paste to `Alt+V` (`ESC v`) there, not `Ctrl+V`, so lich's
  universal `Ctrl+V → SYN` (`\x16`) chord reached Claude unmapped and did
  nothing. `Ctrl+V` now emits the `Alt+V` sequence on Windows (Linux and macOS
  keep `\x16`); text paste stays on `Ctrl+Shift+V`.

## [0.9.0] - 2026-07-20

### Added

- A shell session's card now wears Claude's icon while a hand-run `claude` is
  live inside it, reported by the plugin's SessionStart hook (so it needs the
  lich plugin, like the status ring). The mark clears when Claude exits
  (SessionEnd) and on every session respawn; the card's real kind — what a
  respawn runs, what the resume prompt keys on — is untouched.

- Session cards follow the terminal's working directory: a `cd` in the session
  moves the card's path line — and with it the git branch, diff badge and PR
  badge, which reflect whatever directory is shown. The backend polls the PTY
  child's cwd every 2s — `/proc` on Linux, `proc_pidinfo` on macOS, a PEB read
  on Windows — and reports changes over the existing events channel; a failed
  read keeps the start path. Nothing is persisted: a respawned session reports
  its start directory again and the card resets with it.

- A read-only **Code** tab in the terminal's right dock: a tree of the active
  session's tracked files (`git ls-files`, so `.gitignore` is honoured and only
  versioned files appear — no `node_modules`, no build output) with an in-dock
  preview. Clicking a file opens it in a read-only CodeMirror view; selecting
  lines and right-clicking injects `path:start-end` (or `@path`) into the
  session's PTY, the same flow the diff review uses. Files carry their language's
  icon and folders expand in place. The right dock is now a tabbed panel —
  **Code** and **Review** — switched from the footer, and it follows the active
  session, so a worktree session browses its own checkout. Untracked files are
  not listed (they are invisible to `git ls-files`).

## [0.8.1] - 2026-07-17

### Changed

- Session cards now draw the processing status as a ring around the provider
  icon instead of swapping the icon out for a status glyph, so a running
  session keeps its agent's mark. The ring spins while busy, is solid emerald
  when the turn ends and amber while blocked on you; an idle session shows the
  bare icon. The fixed-size slot also removes the small layout shift the old
  swap caused.

### Fixed

- The vertical rule before the top strip's settings gear (added in 0.8.0)
  rendered as a half-height stub — a short line reaching only the middle of the
  bar — and has been removed.

## [0.8.0] - 2026-07-17

### Added

- Settings is now a per-project card, not a global screen. It opens at
  `/projects/:projectId/settings` as a "Settings" card in the project's session
  sidebar (Warp-style): the sidebar stays visible, the project stays active
  (hotkeys, toasts and status badges intact), and the Project group shows the
  current project's overrides instead of listing every open project. It is a
  pure UI concern — the persisted workspace is untouched.
- A permanent **Home** tab, pinned first and non-closable, gives an
  always-available plain shell rooted at the system home directory — a scratch
  terminal, and the home the Linux self-update flow relaunches into.
- lich is no longer Claude-only: Codex, opencode and Crush join Claude Code as
  selectable providers. lich detects which harnesses are installed on the
  machine, and a new Settings → **Providers** group lists them with an enable
  toggle (one not found on `$PATH` can't be enabled). Enabling a provider adds
  it to the New Session menu — each with its own brand icon in place of the
  generic bot — and reveals its settings: a custom binary path, global with a
  per-project override, resolved the same way Claude's already was
  (`provider.<id>.bin`; Claude keeps the legacy `claude.bin` key). Claude Code
  stays enabled by default, so nothing changes until you opt one in. Non-Claude
  sessions run their TUI in a PTY without the Claude-only extras (resume,
  ai-title, live status badges); their cards show the provider's mark when idle.
- lich now checks for its own updates on startup and surfaces a newer release
  in-app. The running binary learns its version at build time (`-X main.version`
  from the git tag), polls the GitHub releases for `omartelo/lich`, and — when a
  newer one exists — shows a toast. On Windows and macOS, where lich owns its
  binary, one click downloads the release asset, verifies its SHA-256 against the
  release `checksums.txt`, atomically swaps the binary in place
  (`internal/appupdate`, via `minio/selfupdate`) and asks for a restart. On
  Linux, where the binary belongs to the system package manager, the toast
  instead offers to open the release page or paste the `install.sh` one-liner
  into a terminal for the user to run (never executed automatically).
- After the Linux installer replaces the binary, it can relaunch a running lich
  for you: `install.sh` POSTs a new token-authenticated `/restart` endpoint,
  which spawns a detached successor process and closes the current window so the
  new binary takes over. It reaches lich through the session env
  (`LICH_PORT`/`LICH_TOKEN`) when run inside a lich terminal, or a
  `runtime.json` (pid/port/token) lich writes to its config dir when run from any
  other terminal while lich is open.
- Helium Browser is now accepted as a Linux Chromium-family shell. The launcher
  probes `helium-browser` alongside Chromium, Google Chrome and Brave, and the
  install/runtime dependency checks document it as a supported browser.

### Changed

- Menus and bars gained separators. The session card's context menu
  (rename / close) and the New Session dropdown (providers · terminal ·
  worktree) now use menu-native separators; a vertical rule precedes the
  settings gear in the top strip, and one divides the git context from the
  clock in the footer status bar (only while a project is active).

### Fixed

- A long worktree path overflowed the session card tooltip: a path is one
  unbroken token (slashes are not break points), so `max-w-xs` could not wrap
  it. It now wraps within the max width (`break-all`).

## [0.7.0] - 2026-07-16

### Added

- The session card tooltip is now a rich mini-card: full label, working path,
  branch, open-PR badge and diff stat, opening to the right and themed to match
  the card. A long label clipped in the card is readable on hover without
  widening the sidebar. It reuses the git and PR data the card already computes.

### Fixed

- Windows no longer floods the desktop with console windows. lich's Windows
  binary runs in the GUI subsystem (no console of its own), so every console
  tool it shells out to — `git`, `gh`, `claude` — spawned a fresh console window
  per call; with git status polled every few seconds per session and the PR
  lookup firing on every window focus, the screen filled with windows and the
  machine became unusable. Child console processes are now created with
  `CREATE_NO_WINDOW` (`internal/winexec`), a no-op on every other OS.
- The session card and footer diff badge showed `+0 −0` in a repository with no
  commits, even though the review panel rendered the full diff: `git diff
  --numstat HEAD` errors without a HEAD and skipped the untracked-file count. It
  now diffs against git's empty tree when HEAD is missing, and a numstat failure
  no longer skips counting untracked additions.

## [0.6.0] - 2026-07-16

### Added

- An open pull request now badges the session card too, not just the footer. The
  same `PR #N` chip the footer shows for the active session appears on every card
  whose branch has an open PR, so one is visible per session without selecting
  the card first; clicking it opens the PR in the browser. Reuses the footer's PR
  lookup, is hidden when `gh` is absent or unauthenticated, and clears when the
  PR merges or closes.
- Windows releases now ship an installer (`lich-*-windows-amd64-setup.exe`,
  Inno Setup): per-user install under `%LocalAppData%\Programs\lich` with no
  admin prompt, Start Menu entry, a proper "Installed apps" registration with
  an uninstaller, and the lich icon on the executable. The bare portable exe
  keeps shipping alongside it.
- lich keeps a persistent log: `<config-dir>/lich/lich.log` (`lich-dev.log`
  under `task dev`), structured records with source file:line, rotated at 5MB
  with one previous generation kept. `LICH_LOG_LEVEL` (`debug`/`warn`/`error`)
  tunes verbosity. Every RPC failure is recorded with its method name, and the
  session token never reaches the log. This is the audit trail the future
  console-less Windows build will rely on.
- Experimental Windows build (`lich.exe`, `task build:windows`). Terminal
  sessions run under ConPTY, the window opens in Chrome or Edge (found via
  their conventional install paths), shell cards fall back to `COMSPEC`, and
  npm's `claude.cmd` shim is spawned through `cmd.exe /c`. Releases now ship a
  `windows-amd64.exe` asset built — and backend-tested — on a Windows runner
  in parallel with the Linux packages.
- Experimental macOS build (`lich-*-darwin-arm64`, `lich-*-darwin-amd64`,
  `task build:mac`). macOS is Unix, so the terminal (creack/pty), the shell and
  the native folder picker already work through the shared seams; only the
  Chromium launcher gained a macOS list, finding Chrome/Chromium/Edge/Brave in
  their `.app` bundles under `/Applications` and `~/Applications` (they never
  land on PATH). Releases now ship both-arch darwin binaries, built and
  backend-tested — the PTY included, on a real macOS runner — alongside the
  Linux and Windows jobs. Unsigned: Gatekeeper quarantines the binary until
  notarization ships — right-click-Open, or clear the quarantine attribute, to
  run it.

### Changed

- The Windows binary is now a GUI-subsystem build: launching `lich.exe` no
  longer drags a console window along, and closing that console can no longer
  kill the app by accident. Logs live in `%AppData%\lich\lich.log` — the
  console mirror became best-effort so a missing stderr never poisons the
  file half of the log.
- Scrollbars are now discreet across the app. The heavy native Chromium
  scrollbar is replaced by a thin translucent thumb (diff, settings, sidebar,
  tabs) via a single global `::-webkit-scrollbar` rule; the terminal keeps its
  existing 6px overlay.

### Fixed

- A single-line selection in the diff review panel built a file reference with a
  redundant end (`path:19-19`). It now collapses to `path:19`, keeping the
  `start-end` range form only when the selection spans more than one line — for
  both the injected PTY reference and the context-menu label.

## [0.5.0] - 2026-07-15

### Added

- Reopening a session card that ran Claude Code before the last restart now asks
  whether to resume that conversation. Accepting spawns `claude --resume` on the
  session id the `SessionStart` hook recorded, so the card picks up where it
  stopped; declining starts an empty session as before. The prompt is asked once
  per card, the first time it is opened after a restart, and never for a shell
  card or one created in this run.
- A project tab badges what its sessions are doing while you work elsewhere: a
  bell when one is blocked waiting on you, a spinner while one is running, a
  check when a turn finished. The active tab never badges — its cards already
  say the same thing, per session. The check clears once the project has been on
  screen; the bell and the spinner stay while they are true, so a tab you leave
  mid-run keeps saying so.

### Fixed

- A session card kept its status indicator (spinner, check, bell) when its
  project was not the one on screen. Switching projects mid-run unmounted the
  card and dropped the state along with it, so coming back showed no spinner for
  a session Claude was still working on; the state now lives in a store that
  outlives the card. A session that starts needing your input while in the
  background also shows its bell once the toast routes you to it.

## [0.4.0] - 2026-07-15

### Added

- Drag a session card or a project tab to reorder it. The list rearranges live
  under the cursor and the new order is persisted, so it survives a restart;
  releasing outside the list (or pressing Escape) leaves the order untouched.
  Reordering also works from the keyboard: focus a card or tab, then Space and
  the arrow keys.
- `install.sh` — one-liner install (`curl ... | sh`) that detects the distro,
  downloads the matching package from the latest release, verifies its
  checksum and installs it through the native package manager, then checks
  the runtime dependencies (Chromium-family browser, zenity) are present.

### Changed (BREAKING — new shell)

- lich now opens in the system Chromium's `--app` mode instead of the
  WebKitGTK webview, eliminating the compositor paint jank for good (decision
  record: `docs/chromium-shell.md`). The Wails toolkit, the bundled WebKitGTK
  and the `GDK_BACKEND=x11` workaround are gone; the binary is pure static Go.
  New runtime requirements: a Chromium-family browser on PATH and zenity for
  the folder picker. UI preferences (theme, font, hotkeys) reset once — they
  now live in the Chromium profile; the workspace (projects/sessions, SQLite)
  carries over untouched.
- The terminal is now xterm.js with the WebGL (GPU) renderer, replacing the
  patched ghostty-web canvas pipeline — noticeably smoother TUI scrolling and
  streaming, and correct Shift+Tab/Alt-chord/mouse handling without patches.
  Hidden sessions no longer keep a terminal at all: their state is serialized
  and replayed on return, cutting memory with many open sessions.

### Changed

- Diff counters (+added/−deleted) now use one palette everywhere: green for
  additions, red for deletions. Session cards and the footer previously showed
  them in blue/pink while the review panel used green/red.
- Backend services are now reachable over the loopback listener (HTTP RPC +
  event socket); the frontend no longer depends on the Wails binding bridge.
- Hidden sessions no longer hold a canvas backing store (several MB each at
  window size). The bitmap is released when a session leaves the screen and
  transparently reallocated on the next paint when it returns, cutting webview
  memory with many open sessions.
- Spawned shells keep a user-set `WEBKIT_DISABLE_*` variable — it was stripped
  as packaging leakage back when lich's own AppImage set it; nothing does
  since the WebKitGTK shell was removed.

### Removed

- The AppImage artifact. It cannot declare dependencies, and lich needs a
  system Chromium and zenity at runtime either way — a "portable" AppImage
  that isn't self-contained betrays the format. Install via `install.sh`
  (detects the distro, verifies checksums, installs the native package) or
  grab the `.deb`/`.rpm`/`.pkg.tar.zst` directly; the bare static binary
  also ships with every release.

## [0.3.0] - 2026-07-14

### Added

- Claude Code plugin integration. lich pairs with a companion Claude Code
  plugin ([`omartelo/lich-plugin`](https://github.com/omartelo/lich-plugin)),
  installed and updated from within the app: a one-click install modal when it
  is missing, and an actionable toast when a newer plugin release ships. The
  plugin reports session activity back over the existing loopback transport;
  every contract is documented in `docs/hooks/`, which lich owns as the
  canonical source and the plugin references.
- Session cards reflect Claude Code state live — a spinner while Claude is
  producing output, a check when the turn ends, and a bell when Claude is
  blocked on you (a permission prompt or an idle input request). The bell also
  raises an actionable toast that routes to the waiting session, reachable even
  when it lives in a background project, and skipped for the session already on
  screen. A stale indicator clears when the session ends or is `/clear`ed.
- Sessions auto-name from Claude's own title. When Claude generates its session
  summary (the `ai-title` shown in `claude --resume`), lich adopts it as the
  card label — unless you have renamed the session, which always wins.
- A session's git badge refreshes the moment Claude edits files, ahead of the
  ~3s poll, so the diff counts and branch stay current without the lag. The
  poll stays the baseline, so the badge works unchanged without the plugin.
- An open pull request for the active session's branch surfaces as a clickable
  badge in the footer — `PR #N` with a pull-request icon — that opens the PR in
  the OS browser. It resolves the PR through the `gh` CLI, shows only while the
  PR is open (a merged or closed one clears it), and re-checks on window focus
  so a merge done in the browser drops the badge on return. Hidden when `gh` is
  absent or unauthenticated.

### Changed

- The footer's diff toggle now renders as a bordered muted chip, with a diff
  icon in its zero-change state, matching the new PR badge's look.
- The Linux Arch package no longer hardcodes `pkgrel` in `nfpm.yaml`. nfpm
  defaults it to `1`, so the produced `.pkg.tar.zst` version is unchanged
  (`X.Y.Z-1`) — the field just isn't pinned in the repo anymore. `pkgrel` is
  mandatory in the Arch package format and has no source in the git tag, so it
  stays `1` rather than being derived.

## [0.2.0] - 2026-07-13

### Added

- Settings gained a "Project" group with a per-project Claude Code binary
  override. The backend already resolved project → global → `$PATH`; the
  override just had no UI.
- Terminal URLs (OSC 8 hyperlinks and detected URLs) now hover-underline and
  open in the OS browser on Ctrl/Cmd-click. ghostty-web ships link detection
  but registers no provider by default, and its `window.open` is trapped by
  the WebKitGTK webview; lich registers both providers and routes clicks
  through Wails' `Browser.OpenURL` to the desktop default.

### Fixed

- Mouse wheel now scrolls instead of sending arrow keys. ghostty-web reports
  no mouse events, so its alternate-screen emulation turned each wheel tick
  into an arrow key — which Claude Code flagged as "arrow keys · use PgUp/PgDn
  to scroll". The wheel now forwards a real SGR report to apps with mouse
  tracking (they scroll by their own line increment), falls back to PgUp/PgDn
  in the alternate screen otherwise, and scrolls ghostty's own scrollback
  everywhere else.
- Stray editable nodes no longer accumulate in the terminal container. On the
  forced X11 backend, middle-click primary-selection paste and drag-drop
  inserted editable nodes past ghostty's `beforeinput` guard, pushing the
  in-flow canvas down and leaving selectable text behind; a `MutationObserver`
  now removes any node other than the canvas and textarea ghostty owns.
- Terminal sessions no longer inherit the AppImage's runtime environment.
  Beyond the vars stripped in #3, `childEnv` now drops the AppImageLauncher
  vars and the `WEBKIT_DISABLE_*` pair, and scrubs mount paths out of
  `LD_LIBRARY_PATH`, `PATH`, `XDG_DATA_DIRS`, `GDK_PIXBUF_MODULE_FILE` (and any
  future path list) — the bundled Ubuntu libs broke linkers and GTK apps
  launched from a lich terminal. User-set entries survive; outside an AppImage
  the environment passes through untouched.
- The `GDK_BACKEND=x11` forced at startup no longer leaks into spawned
  sessions: the session environment is snapshotted before the GTK tweak.
- `task dev` now opens alongside an installed lich: dev instances register a
  distinct GTK application ID (`lichdev`), so GTK single-instance no longer
  swallows the dev window when the AppImage is running.

## [0.1.1] - 2026-07-12

### Fixed

- The AppImage aborted on startup on any distro that is not Debian/Ubuntu
  (`Failed to spawn child process ".../webkitgtk-6.0/WebKitNetworkProcess"`).
  The bundled WebKitGTK hardcodes its helper paths at compile time, so the
  packaging now binary-patches `libwebkit*` to resolve them inside the AppDir
  (the same relocation tauri's bundler applies), marks the bundled
  `WebKit*Process` helpers executable (wails3 copies them without the exec
  bit), and disables the webkit sandbox, which would otherwise require the
  host's `bwrap` at another baked path. See
  `build/linux/appimage/fix-appimage.sh`.

### Added

- `LICH_DEV` environment variable: when set, the app uses a separate SQLite
  database (`lich-dev.db` instead of `lich.db`), keeping development work away
  from the real workspace. `task dev` sets it automatically.

## [0.1.0] - 2026-07-12

### Changed

- Terminal rendering is ~4× faster under heavy TUI load (nvim scroll worst-case
  main-thread stall down from ~200-250ms to ~40-70ms; idle paint cost down ~8×).
  Four changes: PTY output is now coalesced on the Go side for visible sessions
  too (8ms batches; hidden stays at 250ms), blank cells skip `fillText`
  entirely, cell backgrounds are painted as one `fillRect` per same-color run
  instead of per cell, and plain glyphs are cached on offscreen sprites and
  blitted with `drawImage` instead of re-rasterized with `fillText` every
  frame. The remaining ceiling is ghostty-web's per-row WASM cell
  materialization (`getLine`), which is only fixable upstream.

### Added

- Git diff review panel: the footer's diff counters toggle a resizable split at
  the terminal's right showing the active session's uncommitted changes, one
  collapsible card per file with syntax highlighting, line numbers, and hunk
  separators (CodeMirror 6). Selecting lines and right-clicking injects
  `@path` or `path:start-end` references into the session's PTY; per-file
  buttons add the file as context or discard its changes after confirmation.
  A full-screen mode overlays the terminal area.
- PTY-backed terminal harness with multiple sessions per project.
- Multi-project workspace: open projects through the OS picker and switch between
  them via a Discord-style rail with tabs.
- Session cards showing the working directory, git branch, a diff badge, and an
  untracked-line count.
- Appearance settings: System/Light/Dark theme, UI zoom, and a separate terminal
  theme.
- Configurable hotkeys, including terminal-aware zoom.
- Warp-style footer bar with git status and file attach.
- Git worktree sessions: create a worktree from a local or remote base branch
  (fetched and tracked) with an optional custom or auto-generated name, resume
  an existing worktree, and open Claude Code directly in its checkout. Closing
  the session asks whether to keep or remove the worktree — removing one with
  uncommitted changes asks a second confirmation before forcing — and session
  cards and the footer follow the worktree's path, branch, and diff.
- Right-click context menu to rename or close a session.
- Bundled FiraCode Nerd Font.
- Configurable Claude Code binary path in settings.
- Toast feedback when copying from the terminal.
- New-session dropdown on the sidebar "+": spawn a Claude Code session or a
  plain shell terminal; the session type persists and restores with the
  workspace.
- Workspace persisted in SQLite; UI preferences in `localStorage`.

### Changed

- Renamed the project from `skipo` to `lich`: Go module
  `github.com/omartelo/lich`, app and binary name, data directory
  `<data-dir>/lich/lich.db`, `lich.*` `localStorage` keys, and every platform
  build asset.
- Set release metadata in `build/config.yml` (product `lich`, identifier
  `dev.lich.app`, version `0.1.0`).
- Renamed the `internals` package to `internal`.
- Translated `CLAUDE.md` to English.
- Home paths render with a `~` prefix and an overflow fade on cards.
- Switched the base color palette from zinc to neutral.

### Fixed

- Terminal now fills the container edge to edge — replaced ghostty-web's
  FitAddon, which reserved a fixed 15px scrollbar gutter and left a band on the
  right.
- Hid the native caret over the terminal canvas.
- Synthesized block-element glyphs in the terminal renderer.
- Derived cell height from the font bounding box.
- Debounced terminal refit to keep window drags fluid.
- Focus the previous tab when closing the active project.
- Shift+Tab now reaches terminal apps as backtab (`ESC [ Z`) and Alt chords get
  their ESC prefix — ghostty-web 0.4.0 drops both, and WebKitGTK reports
  Shift+Tab as the `ISO_Left_Tab` keysym.
- Long worktree paths wrap instead of overflowing the close dialogs.

### Performance

- Spawn session PTYs lazily on first view.
- Lowered the git-status poll interval to 3 s.
- Paused the ~60fps render loop of hidden terminals; only the visible terminal
  paints (state keeps updating, so switching back repaints instantly).
- Coalesced PTY output of hidden sessions in the backend to one event per 250 ms,
  flushed immediately when the session is shown.
- Skipped the resize-driven refit for hidden terminals; they refit once on show.
- Shared one git-status poller per repository path with equality bailout: with
  20+ session cards the idle burst of ~44 IPC calls and ~88 git subprocesses
  every 3 s collapses to one fetch per path, and unchanged status no longer
  re-renders anything.
- Removed the per-cell defensive copy in ghostty-web's `getLine` (pool-backed
  row references), gated rendering while scrolled with nothing dirty, and
  memoized scrollback lines — reading scrollback now costs ~0 paint, and heavy
  TUI throughput renders at ~40fps instead of ~25.
- Terminal I/O now flows over a local binary WebSocket (random loopback port,
  token-authenticated) instead of one Wails HTTP call per keystroke and one
  `evaluate_javascript` per output chunk; falls back to the Wails paths
  automatically if the socket drops.
- Forced `GDK_BACKEND=x11` on Linux (only when unset): WebKitGTK under Wayland
  fractional scaling rendered every damage frame at 2x and downsampled on the
  CPU, costing ~40ms per frame in a full-size window. Under Xwayland typing is
  stall-free at full frame rate.

[Unreleased]: https://github.com/lichdotdev/lich/compare/v0.94.0...HEAD
[0.94.0]: https://github.com/lichdotdev/lich/compare/v0.93.1...v0.94.0
[0.93.1]: https://github.com/lichdotdev/lich/compare/v0.93.0...v0.93.1
[0.93.0]: https://github.com/lichdotdev/lich/compare/v0.92.0...v0.93.0
[0.92.0]: https://github.com/lichdotdev/lich/compare/v0.91.0...v0.92.0
[0.91.0]: https://github.com/lichdotdev/lich/compare/v0.90.1...v0.91.0
[0.90.1]: https://github.com/lichdotdev/lich/compare/v0.90.0...v0.90.1
[0.90.0]: https://github.com/lichdotdev/lich/compare/v0.89.0...v0.90.0
[0.89.0]: https://github.com/lichdotdev/lich/compare/v0.88.0...v0.89.0
[0.88.0]: https://github.com/lichdotdev/lich/compare/v0.87.0...v0.88.0
[0.87.0]: https://github.com/lichdotdev/lich/compare/v0.86.0...v0.87.0
[0.86.0]: https://github.com/lichdotdev/lich/compare/v0.85.0...v0.86.0
[0.85.0]: https://github.com/lichdotdev/lich/compare/v0.84.0...v0.85.0
[0.84.0]: https://github.com/lichdotdev/lich/compare/v0.83.0...v0.84.0
[0.83.0]: https://github.com/lichdotdev/lich/compare/v0.82.0...v0.83.0
[0.82.0]: https://github.com/lichdotdev/lich/compare/v0.81.0...v0.82.0
[0.81.0]: https://github.com/lichdotdev/lich/compare/v0.80.0...v0.81.0
[0.80.0]: https://github.com/lichdotdev/lich/compare/v0.79.0...v0.80.0
[0.79.0]: https://github.com/lichdotdev/lich/compare/v0.78.1...v0.79.0
[0.78.1]: https://github.com/lichdotdev/lich/compare/v0.78.0...v0.78.1
[0.78.0]: https://github.com/lichdotdev/lich/compare/v0.77.0...v0.78.0
[0.77.0]: https://github.com/lichdotdev/lich/compare/v0.76.0...v0.77.0
[0.76.0]: https://github.com/lichdotdev/lich/compare/v0.75.0...v0.76.0
[0.75.0]: https://github.com/lichdotdev/lich/compare/v0.74.0...v0.75.0
[0.74.0]: https://github.com/lichdotdev/lich/compare/v0.73.0...v0.74.0
[0.73.0]: https://github.com/lichdotdev/lich/compare/v0.72.0...v0.73.0
[0.72.0]: https://github.com/lichdotdev/lich/compare/v0.71.2...v0.72.0
[0.71.2]: https://github.com/lichdotdev/lich/compare/v0.71.1...v0.71.2
[0.71.1]: https://github.com/lichdotdev/lich/compare/v0.71.0...v0.71.1
[0.71.0]: https://github.com/lichdotdev/lich/compare/v0.70.0...v0.71.0
[0.70.0]: https://github.com/omartelo/lich/compare/v0.69.0...v0.70.0
[0.69.0]: https://github.com/omartelo/lich/compare/v0.68.0...v0.69.0
[0.68.0]: https://github.com/omartelo/lich/compare/v0.67.0...v0.68.0
[0.67.0]: https://github.com/omartelo/lich/compare/v0.66.0...v0.67.0
[0.66.0]: https://github.com/omartelo/lich/compare/v0.65.0...v0.66.0
[0.65.0]: https://github.com/omartelo/lich/compare/v0.64.0...v0.65.0
[0.64.0]: https://github.com/omartelo/lich/compare/v0.63.0...v0.64.0
[0.63.0]: https://github.com/omartelo/lich/compare/v0.62.1...v0.63.0
[0.62.1]: https://github.com/omartelo/lich/compare/v0.62.0...v0.62.1
[0.62.0]: https://github.com/omartelo/lich/compare/v0.61.0...v0.62.0
[0.61.0]: https://github.com/omartelo/lich/compare/v0.60.0...v0.61.0
[0.60.0]: https://github.com/omartelo/lich/compare/v0.59.0...v0.60.0
[0.59.0]: https://github.com/omartelo/lich/compare/v0.58.0...v0.59.0
[0.58.0]: https://github.com/omartelo/lich/compare/v0.57.0...v0.58.0
[0.57.0]: https://github.com/omartelo/lich/compare/v0.56.0...v0.57.0
[0.56.0]: https://github.com/omartelo/lich/compare/v0.55.0...v0.56.0
[0.55.0]: https://github.com/omartelo/lich/compare/v0.54.0...v0.55.0
[0.54.0]: https://github.com/omartelo/lich/compare/v0.53.1...v0.54.0
[0.53.1]: https://github.com/omartelo/lich/compare/v0.53.0...v0.53.1
[0.53.0]: https://github.com/omartelo/lich/compare/v0.52.0...v0.53.0
[0.52.0]: https://github.com/omartelo/lich/compare/v0.51.0...v0.52.0
[0.51.0]: https://github.com/omartelo/lich/compare/v0.50.0...v0.51.0
[0.50.0]: https://github.com/omartelo/lich/compare/v0.49.0...v0.50.0
[0.49.0]: https://github.com/omartelo/lich/compare/v0.48.1...v0.49.0
[0.48.1]: https://github.com/omartelo/lich/compare/v0.48.0...v0.48.1
[0.48.0]: https://github.com/omartelo/lich/compare/v0.47.1...v0.48.0
[0.47.1]: https://github.com/omartelo/lich/compare/v0.47.0...v0.47.1
[0.47.0]: https://github.com/omartelo/lich/compare/v0.46.0...v0.47.0
[0.46.0]: https://github.com/omartelo/lich/compare/v0.45.0...v0.46.0
[0.45.0]: https://github.com/omartelo/lich/compare/v0.44.0...v0.45.0
[0.44.0]: https://github.com/omartelo/lich/compare/v0.43.1...v0.44.0
[0.43.1]: https://github.com/omartelo/lich/compare/v0.43.0...v0.43.1
[0.43.0]: https://github.com/omartelo/lich/compare/v0.42.0...v0.43.0
[0.42.0]: https://github.com/omartelo/lich/compare/v0.41.0...v0.42.0
[0.41.0]: https://github.com/omartelo/lich/compare/v0.40.1...v0.41.0
[0.40.1]: https://github.com/omartelo/lich/compare/v0.40.0...v0.40.1
[0.40.0]: https://github.com/omartelo/lich/compare/v0.39.0...v0.40.0
[0.39.0]: https://github.com/omartelo/lich/compare/v0.38.0...v0.39.0
[0.38.0]: https://github.com/omartelo/lich/compare/v0.37.0...v0.38.0
[0.37.0]: https://github.com/omartelo/lich/compare/v0.36.0...v0.37.0
[0.36.0]: https://github.com/omartelo/lich/compare/v0.35.1...v0.36.0
[0.35.1]: https://github.com/omartelo/lich/compare/v0.35.0...v0.35.1
[0.35.0]: https://github.com/omartelo/lich/compare/v0.34.0...v0.35.0
[0.34.0]: https://github.com/omartelo/lich/compare/v0.33.0...v0.34.0
[0.33.0]: https://github.com/omartelo/lich/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/omartelo/lich/compare/v0.31.0...v0.32.0
[0.31.0]: https://github.com/omartelo/lich/compare/v0.30.0...v0.31.0
[0.30.0]: https://github.com/omartelo/lich/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/omartelo/lich/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/omartelo/lich/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/omartelo/lich/compare/v0.26.1...v0.27.0
[0.26.1]: https://github.com/omartelo/lich/compare/v0.26.0...v0.26.1
[0.26.0]: https://github.com/omartelo/lich/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/omartelo/lich/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/omartelo/lich/compare/v0.23.0...v0.24.0
[0.23.0]: https://github.com/omartelo/lich/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/omartelo/lich/compare/v0.21.1...v0.22.0
[0.21.1]: https://github.com/omartelo/lich/compare/v0.21.0...v0.21.1
[0.21.0]: https://github.com/omartelo/lich/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/omartelo/lich/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/omartelo/lich/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/omartelo/lich/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/omartelo/lich/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/omartelo/lich/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/omartelo/lich/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/omartelo/lich/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/omartelo/lich/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/omartelo/lich/compare/v0.11.1...v0.12.0
[0.11.1]: https://github.com/omartelo/lich/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/omartelo/lich/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/omartelo/lich/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/omartelo/lich/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/omartelo/lich/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/omartelo/lich/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/omartelo/lich/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/omartelo/lich/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/omartelo/lich/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/omartelo/lich/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/omartelo/lich/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/omartelo/lich/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/omartelo/lich/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/omartelo/lich/releases/tag/v0.1.0
