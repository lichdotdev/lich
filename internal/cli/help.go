package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// command is one subcommand as the help describes it. The spelling lives here
// and nowhere else: the general help, the per-command help and the "usage: …"
// line a malformed call is answered with all read this table, so a flag that
// moves is wrong in one place rather than right on one surface and stale on the
// other two.
type command struct {
	name string
	// args is everything after the name. Written on as many lines as it reads
	// well on; whitespace is collapsed wherever it has to be one line.
	args string
	// about is what the command does, in the words the general help lists it
	// with.
	about string
}

var commands = []command{
	{
		name: "sessions",
		args: "[--json]",
		about: "List the live sessions that can be reached. With --json, the one whose\n" +
			"card lich's window has on screen carries \"focused\": true.",
	},
	{
		name: "whoami",
		args: "[--json]",
		about: "Print the session this command runs in, which `sessions` never lists:\n" +
			"its label, project, provider, roster name, state and lich id. With --json,\n" +
			"\"focused\": true when its card is the one lich's window has on screen.",
	},
	{
		name: "send",
		args: "[--project <name>] [--timeout <seconds>] [--private] [--json] <session> <prompt>",
		about: "Put <prompt> at <session>'s prompt and wait for its agent to answer.\n" +
			"Prints the answer. If the wait runs out first it prints a ticket to\n" +
			"pick the answer up with. --private keeps the result to that ticket: no\n" +
			"note at the sending session's prompt, and `lich wait` without a ticket\n" +
			"never returns it — for a subagent or workflow step inside a session.",
	},
	{
		name: "insert",
		args: "([--project <name-or-path>] [--session <session>] | --focused)\n" +
			"[--timeout <seconds>] [--json] [<text> | -]",
		about: "Paste <text> at a session's prompt without sending it, for the person there\n" +
			"to finish and submit. The text is read from stdin when it is left out or is -.\n" +
			"--session names the target; without it --project names where to find one, by\n" +
			"name or by the absolute path of its directory, and exactly one live session\n" +
			"must be running there. --focused, alone, targets the card lich's window has\n" +
			"on screen. For an editor or file manager sending a selection or a file.\n" +
			"A session in the sandbox inserts only into those of its own project.",
	},
	{
		name: "focus",
		args: "[--project <name-or-path>] [--json] <session>",
		about: "Bring the lich window to the front with <session>'s card open, as if it\n" +
			"had been clicked. For an editor pointing the person at a session.",
	},
	{
		name: "wait",
		args: "[--timeout <seconds>] [--no-wait] [--json] [<ticket>]",
		about: "With a ticket, wait again on that errand. Without one, collect every\n" +
			"result that is ready, and when none is, wait for the next, unless\n" +
			"--no-wait asks to return at once with what is ready and who still owes one.",
	},
	{
		name: "reply",
		args: "[<ticket>] <answer>",
		about: "Send <answer> back to whoever is waiting on <ticket>. This is what a\n" +
			"relayed message asks you to run when you are done. Without a ticket it\n" +
			"answers the one request open against this session, for when the message\n" +
			"carrying the number is no longer in reach; with two open it is refused,\n" +
			"naming each ticket and what it asked, because nothing in an answer says\n" +
			"which request it belongs to.",
	},
	{
		name: "open",
		args: "[--project <name-or-path>] [--kind <provider>] [--worktree <branch>]\n" +
			"            [--base <branch>] [--model <model>] [--effort <level>] [--ultracode]\n" +
			"            [--fork] [--folder <name>] [--prompt <task> [--private | --subagent]]\n" +
			"            [--json]",
		about: "Open a new session and start it. --project takes a project already open,\n" +
			"by name, or the absolute path of a directory, which is opened as a\n" +
			"project first — one lich closed comes back with the sessions it was\n" +
			"closed with. A session in the sandbox opens in its own project only.\n" +
			"--worktree creates a git worktree of that branch name first\n" +
			"and roots the session in it. --model runs the provider on that model, and\n" +
			"--effort at that reasoning effort, both in the provider's own spelling.\n" +
			"--ultracode turns Claude Code's ultracode on, at whatever effort it runs.\n" +
			"--folder files it under that sidebar folder from its first frame; a bot's\n" +
			"session is filed in none.\n" +
			"--fork branches this session's conversation into the new one, in this\n" +
			"session's checkout unless --worktree names one (Claude Code, Codex and\n" +
			"opencode only).\n" +
			"--prompt hands the new session that task as soon as its agent is up, so\n" +
			"opening a worker for a task is one command rather than two, and\n" +
			"--private hands it over the way `send --private` does. --subagent opens\n" +
			"it as this session's subagent: in this session's checkout unless\n" +
			"--worktree names one, filed under a folder named after this session,\n" +
			"its report handed back whole (experimental: may change outside\n" +
			"semver). Prints the name the new session is addressed by.",
	},
	{
		name: "close",
		args: "[--project <name-or-path>] [--worktree keep|remove] [--force] [--self]\n" +
			"            [--json] <session>",
		about: "Close a session. Closing the last one in a worktree needs --worktree to\n" +
			"say whether the checkout stays; removing a dirty one needs --force; the\n" +
			"session the command runs in needs --self. A session in the sandbox closes\n" +
			"only those of its own project.",
	},
	{
		name: "handoff",
		args: "--done <text> --next <text> [--branch <branch>] [--commits <text>]\n" +
			"            [--gotchas <text>] [--kind <provider>] [--model <model>]\n" +
			"            [--effort <level>] [--profile <slug>] [--json]",
		about: "Hand this session's work off to a fresh session of itself at a clean\n" +
			"break: it opens in this session's checkout and folder, on this session's\n" +
			"provider, model and effort unless the flags name others and in its profile,\n" +
			"and the note, 8 KB at most, is typed at its prompt. --profile only suggests\n" +
			"a profile to the user, whose click is the only thing that moves the\n" +
			"successor there. This session stays open for the user to close.",
	},
	{
		name: "close-project",
		args: "[--json] <name-or-path>",
		about: "Close a project as its tab's close does: its sessions stop and stay with\n" +
			"it, so opening a session on its path reopens it. The project the command\n" +
			"runs in and the home project are refused, and any from the sandbox.",
	},
	{
		name: "service",
		args: "[--project <name-or-path>] [--name <name>] [--command <command>]\n" +
			"            [--start-with-lich[=false]] [--json]\n" +
			"            list | add <name> <command> | edit <service> | delete <service>\n" +
			"            | start <service> | stop <service> | force-stop <service>\n" +
			"            | restart <service> | start-all | stop-all | output <service>",
		about: "Manage a project's services, the commands lich runs on a console of their\n" +
			"own: list, save, change, delete, start, stop, kill or restart one, start\n" +
			"or stop them all, or print its console as it is now. Flags go before\n" +
			"the verb; edit changes only the ones given.",
	},
	{
		name: "rename",
		args: "[--project <name-or-path>] [--json] [<session>] <label>",
		about: "Rename a session's card. With <session> it renames that one, with only a\n" +
			"name it renames the session the command runs in. The name becomes the\n" +
			"user's: the provider's auto-title never overwrites it again. A session in\n" +
			"the sandbox renames only those of its own project.",
	},
	{
		name: "schedule",
		args: "(--when <time> | --on <condition> | --clear) [<prompt>]",
		about: "Type <prompt> in the session this command runs in, later. --when takes\n" +
			"45m, 2h30, 14:30 or \"2026-11-12 14:30\". --on waits for the pull request of\n" +
			"this branch: checks-failed (stays on until it closes, at most 3 runs),\n" +
			"checks-passed or review (once). What the person set stays until they\n" +
			"change it. --clear removes it.",
	},
	{
		name: "check-log",
		args: "[--lines <n>] [--json]",
		about: "Print why the checks failed on the pull request of the branch this\n" +
			"session runs on: each failed check with its link, and for a GitHub\n" +
			"Actions job the last --lines (default 80) of each failing step, without\n" +
			"timestamps or terminal escapes. Logs are read once no check is running.",
	},
	{
		name: "control",
		args: "[--project <name-or-path>] [--json] <session>\n" +
			"            prompt <text> | abort | model <model> | effort <level> |\n" +
			"            compact [<instructions>] | new | command <name> [<args>]",
		about: "Drive a session drawn as a chat: send it a prompt, stop its turn, set\n" +
			"its model or effort to one its chat offers, compact its conversation,\n" +
			"start it on a new one, or run one of its slash commands. Works on every agent with a chat, not on a session in its\n" +
			"terminal. Waits up to 10 seconds for a prompt's turn to start; one\n" +
			"queued behind the running turn exits 2, and still goes through.\n" +
			"A session in the sandbox drives only those of its own project.\n" +
			"Experimental: may change outside semver.",
	},
	{
		name: "browser",
		args: "<verb> [args]",
		about: "Drive this session's browser — the page its tab in the lich window shows.\n" +
			"Verbs: open [url], info, click, type, press <key>, screenshot [--annotate] [path], navigate <url>,\n" +
			"reload, back, forward, scroll, eval <script>, dialog [--text t] accept|dismiss, list, close,\n" +
			"tabs, tab new [url] | select <index> | close <index>.\n" +
			"A session in the sandbox saves a screenshot in its checkout or $LICH_ARTIFACT_DIR.",
	},
	{
		name: "worktrees",
		args: "[--project <name-or-path>] [--json]",
		about: "List a project's git worktrees: what is uncommitted in each and which\n" +
			"sessions are open in it.",
	},
	{
		name: "folders",
		args: "[--project <name-or-path>] [--json]",
		about: "List a project's sidebar folders and the sessions filed under each, in\n" +
			"the order the sidebar draws them.",
	},
	{
		name: "file",
		args: "[--project <name-or-path>] [--json] [<session>] <folder>",
		about: "Move a session into a sidebar folder. With <session> it files that one,\n" +
			"with only a folder it files the session the command runs in. A folder no\n" +
			"session carries yet starts existing with this one in it; an empty folder\n" +
			"('') takes the session out of the one it is in. Names are matched\n" +
			"exactly, so run folders first to reuse one. A session in the sandbox files\n" +
			"only those of its own project.",
	},
	{
		name: "rename-folder",
		args: "[--project <name-or-path>] [--json] <folder> <new-name>",
		about: "Rename a sidebar folder across every session filed under it. An empty\n" +
			"new name ('') takes the folder apart, and a name the project already has\n" +
			"merges the two. Prints every session that moved. A session in the sandbox\n" +
			"renames only its own project's.",
	},
	{
		name: "color-folder",
		args: "[--project <name-or-path>] [--json] <folder> <color>",
		about: "Paint every session filed under a sidebar folder: red, orange, amber,\n" +
			"green, teal, blue, violet or pink. An empty color ('') hands them back\n" +
			"to the theme. Prints every session painted. A session in the sandbox\n" +
			"paints only its own project's.",
	},
	{
		name: "cost",
		args: "[--project <name>] [--provider <provider>] [--since <window>]\n" +
			"            [--json|--csv]",
		about: "What the sessions lich remembers have cost, per project, at API prices.\n" +
			"--since keeps the ones active in a window (7d, 24h, 90m). The total\n" +
			"always says how many sessions it could not price: with any of those,\n" +
			"it is a lower bound. The source column says whose arithmetic a row's\n" +
			"money is — priced here, or reported by the provider that spent it.",
	},
	{
		name: "mcp",
		args: "",
		about: "Serve the session commands above as MCP tools over stdio, all but\n" +
			"whoami, insert, focus and cost. lich registers this itself for the\n" +
			"providers that support it; you only run it by hand to point another\n" +
			"MCP client at lich.",
	},
	{
		name: "native",
		args: "",
		about: "Open the window on the running lich, starting lich in the background\n" +
			"with no window when none runs. lich-native is looked up beside the lich\n" +
			"binary, or wherever LICH_NATIVE points.",
	},
	{
		name: "gallery",
		args: "",
		about: "Open the native UI kit gallery (experimental): every primitive of the\n" +
			"native window in each variant and state, with no lich running. The\n" +
			"gallery is looked up beside the lich binary as lich-gallery, or\n" +
			"wherever LICH_GALLERY points.",
	},
	{
		name: "theme",
		args: "[--json] list | switch <theme>",
		about: "List the installed themes, or switch the window to one by its id, or to\n" +
			"system. For a script that changes the desktop's theme to bring lich along.",
	},
	{
		name: "quit",
		args: "",
		about: "End the running lich: its window closes and every session in it ends.\n" +
			"Closing the window does not quit lich; its sessions keep running and\n" +
			"launching lich again opens a window on them. Returns once lich is gone.",
	},
	{
		name: "rage",
		args: "[--output <path>]",
		about: "Collect a bug report — versions, window, providers, plugin state and\n" +
			"the logs, with secrets masked — into one .tar.gz to attach to an issue.\n" +
			"Nothing is uploaded, and it works with no lich running.",
	},
	{
		name: "doctor",
		args: "",
		about: "Walk the boot lich walks — config dir, log, the pinned port, the\n" +
			"workspace database, the window, the providers — and say whether it\n" +
			"would start here. Exits non-zero when something would stop it.",
	},
	{
		name: "extension",
		args: "check <path>",
		about: "Run the checks an install runs on an extension's folder or on a release\n" +
			"archive, <id>_<goos>_<goarch>.tar.gz, installing nothing. Exits non-zero\n" +
			"naming what fails. Needs no lich running and no network.",
	},
}

const helpHeader = "lich talks to the sessions open in the running lich window.\n\n"

const helpFooter = `
  lich version [--json]
      Print this build's version, and the running lich's when one answers.

Every command takes --help for its own flags.

Exit status: 0 done, 1 failed. send and wait also exit 2 when the wait ran
out and a ticket came back, and 3 when the errand ended with no answer
coming through lich (never read, never delivered, answered elsewhere).

With no command, lich opens its window, lich-native, looked up beside the
lich binary or wherever LICH_NATIVE points.

  lich --no-window
      Start lich without its window; the tray and lich native open it later.

Run inside a lich session these address the sessions beside it. Run anywhere
else on the machine they find the running lich on their own, and what they
relay is attributed to the command line rather than to a session.
`

// usage is the general help, built from the table so it cannot drift from the
// flags the commands actually parse.
var usage = buildUsage()

func buildUsage() string {
	var b strings.Builder
	b.WriteString(helpHeader)
	for _, cmd := range commands {
		b.WriteString("  " + cmd.spelling() + "\n")
		for line := range strings.SplitSeq(cmd.about, "\n") {
			b.WriteString("      " + line + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(strings.TrimPrefix(helpFooter, "\n"))
	return b.String()
}

// spelling is the command as the general help lists it, keeping the line breaks
// the table wrote into a long argument list.
func (c command) spelling() string {
	if c.args == "" {
		return "lich " + c.name
	}
	return "lich " + c.name + " " + c.args
}

// line is the command on one line, which is what an error has room for.
func (c command) line() string {
	return strings.Join(strings.Fields(c.spelling()), " ")
}

// lookup finds a command by name. A miss is impossible from the call sites here
// — every one passes a name the dispatch table already matched — so the zero
// value is enough of an answer.
func lookup(name string) command {
	for _, cmd := range commands {
		if cmd.name == name {
			return cmd
		}
	}
	return command{name: name}
}

// usageError is what a call with the wrong arguments is answered with. It is
// the same line the command's own help prints, so the two cannot disagree.
func usageError(name string) error {
	return fmt.Errorf("usage: %s", lookup(name).line())
}

// printHelp writes one command's own help: what it does, how it is spelled, and
// every flag it takes with the description it was declared with.
func printHelp(w io.Writer, flags *flag.FlagSet) {
	cmd := lookup(flags.Name())
	if cmd.about != "" {
		fmt.Fprintf(w, "%s\n\n", cmd.about)
	}
	fmt.Fprintf(w, "usage: %s\n", cmd.line())
	// Not flag.PrintDefaults: it spells every flag with one dash, and lich's
	// documented spelling — the one the plugin's tool calls use — is two.
	flags.VisitAll(func(f *flag.Flag) {
		kind, description := flag.UnquoteUsage(f)
		name := "  --" + f.Name
		if kind != "" {
			name += " " + kind
		}
		fmt.Fprintf(w, "%s\n        %s\n", name, description)
	})
}

// nearest is the command a word that named none was probably meant to be, or
// empty when nothing is close enough to be worth guessing at. Three edits apart
// is a different word, not a typo.
func nearest(word string) string {
	best, bestDistance := "", 4
	for _, cmd := range commands {
		if d := distance(word, cmd.name); d < bestDistance {
			best, bestDistance = cmd.name, d
		}
	}
	return best
}

// distance is the Levenshtein distance between two words, over two rows rather
// than the full matrix — the words here are one short command name each.
func distance(a, b string) int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}
