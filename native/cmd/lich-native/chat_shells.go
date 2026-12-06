package main

import (
	"log"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/io/key"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The background shells of a chat (api.ChatShells) stand in the composer's
// box over its text, one line each, while one runs and after one failed until
// the × dismisses it; one that completed or was stopped leaves. A click on a
// line opens the end of its output under it, with Stop while it runs.

const (
	// chatTasksCommand and chatBashesCommand are Claude Code's commands for
	// its shells: here they open the first one's output.
	chatTasksCommand  = "/tasks"
	chatBashesCommand = "/bashes"
)

// chatShellKinds is the providers whose chat reports its background shells.
var chatShellKinds = []string{claudeKind}

const (
	// chatShellPoll is how often an open shell's output is read while it runs.
	chatShellPoll = time.Second
	// chatShellTailPoll is how often a closed one's is, for its last line.
	chatShellTailPoll = 3 * time.Second
	// shellOpenLines is how much of its output an open shell shows.
	shellOpenLines = 8
	// shellsFolded is how many shells the box lists before it folds the rest
	// under a line that counts them.
	shellsFolded = 3
)

// chatShellOut is the end of one shell's output, read off the frame.
type chatShellOut struct {
	text string
	read bool
	// state is the shell's state at the last read: one more read follows its end.
	state    string
	fetching bool
	next     time.Time
}

type chatShellRow struct {
	click, dismiss, stop ui.Clickable
	dismissTip           ui.Tooltip
}

// chatShells is a pane's shells in its composer: their output, their lines,
// the ones dismissed and the one open.
type chatShells struct {
	mu        sync.Mutex
	out       map[string]*chatShellOut
	rows      map[string]*chatShellRow
	dismissed map[string]bool
	open      string
	// unfolded lists the shells past shellsFolded.
	unfolded bool
	more     ui.Clickable
}

func (b *chatShells) row(id string) *chatShellRow {
	if b.rows == nil {
		b.rows = map[string]*chatShellRow{}
	}
	r, ok := b.rows[id]
	if !ok {
		r = new(chatShellRow)
		b.rows[id] = r
	}
	return r
}

// outOf is shell id's output; b.mu is held.
func (b *chatShells) outOf(id string) *chatShellOut {
	if b.out == nil {
		b.out = map[string]*chatShellOut{}
	}
	o, ok := b.out[id]
	if !ok {
		o = new(chatShellOut)
		b.out[id] = o
	}
	return o
}

// shown is the shells the composer lists, in the order they started: those
// running, those failed and not dismissed, and the one open whatever its state.
func (b *chatShells) shown(shells []backend.ChatShell) []backend.ChatShell {
	var out []backend.ChatShell
	for _, s := range shells {
		if s.State == api.ShellRunning || s.State == api.ShellFailed && !b.dismissed[s.ID] || s.ID == b.open {
			out = append(out, s)
		}
	}
	return out
}

// listed is the shown shells the box draws a line for: the first
// shellsFolded while folded, and how many it folds.
func (b *chatShells) listed(shown []backend.ChatShell) ([]backend.ChatShell, int) {
	if b.unfolded || len(shown) <= shellsFolded {
		return shown, 0
	}
	return shown[:shellsFolded], len(shown) - shellsFolded
}

// shellsActs runs the composer's shells: a line opens or shuts its output,
// the × dismisses a failed one and Stop stops the open one; the fold's line
// lists them all or folds them again.
func (u *window) shellsActs(gtx C, p *chatPane, id string) {
	b := &p.shells
	if b.more.Clicked(gtx) {
		b.unfolded = !b.unfolded
	}
	for _, s := range b.shown(u.model.chat.shellsOf(id)) {
		r := b.row(s.ID)
		if r.click.Clicked(gtx) {
			b.open = toggled(b.open, s.ID)
		}
		if r.dismiss.Clicked(gtx) {
			if b.dismissed == nil {
				b.dismissed = map[string]bool{}
			}
			b.dismissed[s.ID] = true
			if b.open == s.ID {
				b.open = ""
			}
		}
		if r.stop.Clicked(gtx) && s.State == api.ShellRunning {
			shell := s.ID
			go func() { u.chatFailed(u.client.For(id).ChatStopShell(u.ctx, id, shell)) }()
		}
	}
}

func toggled(open, id string) string {
	if open == id {
		return ""
	}
	return id
}

// openFirstShell answers /tasks: the first shell's output opens, or a toast
// says none runs.
func (u *window) openFirstShell(p *chatPane, id string) {
	shown := p.shells.shown(u.model.chat.shellsOf(id))
	if len(shown) == 0 {
		u.toaster.Show(ui.Toast{Variant: ui.ToastInfo, Title: i18n.T("chat.shells.none")})
		return
	}
	p.shells.open = shown[0].ID
}

// backgroundKeys takes Ctrl+B from the composer ahead of the editor while the
// turn waits on a command it moves, Claude Code's key on every system, and
// moves the command to the background.
func (u *window) backgroundKeys(gtx C, p *chatPane, id string) {
	if !u.model.chat.isRunning(id) || !movable(u.model.chat.of(id)) {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.editor, Name: "B", Required: key.ModCtrl})
		if !ok {
			return
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press {
			go func() { u.chatFailed(u.client.For(id).ChatBackground(u.ctx, id)) }()
		}
	}
}

// pollShells reads the output of the shells the composer lists: at once,
// every chatShellPoll for the open one and chatShellTailPoll for the rest
// while they run, and once more when one ends. The output of a shell gone from
// the chat is let go.
func (u *window) pollShells(gtx C, p *chatPane, id string, all, shown []backend.ChatShell) {
	b := &p.shells
	b.mu.Lock()
	for sid := range b.out {
		if !slices.ContainsFunc(all, func(s backend.ChatShell) bool { return s.ID == sid }) {
			delete(b.out, sid)
		}
	}
	b.mu.Unlock()
	for _, s := range shown {
		every := chatShellTailPoll
		if s.ID == b.open {
			every = chatShellPoll
		}
		u.pollShell(gtx, b, id, s, every)
	}
}

func (u *window) pollShell(gtx C, b *chatShells, id string, s backend.ChatShell, every time.Duration) {
	b.mu.Lock()
	o := b.outOf(s.ID)
	// a shell just opened reads at once rather than at its line's pace
	if s.ID == b.open && o.next.After(gtx.Now.Add(every)) {
		o.next = gtx.Now
	}
	due := !o.read || o.state != s.State || s.State == api.ShellRunning && !gtx.Now.Before(o.next)
	fetch := due && !o.fetching
	if fetch {
		o.fetching, o.next = true, gtx.Now.Add(every)
	}
	next := o.next
	b.mu.Unlock()
	if s.State == api.ShellRunning && !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	if !fetch {
		return
	}
	state := s.State
	go func() {
		text, err := u.client.For(id).ChatShellOutput(u.ctx, id, s.ID)
		b.mu.Lock()
		o.fetching, o.read, o.state = false, true, state
		if err == nil {
			o.text = text
		}
		b.mu.Unlock()
		if err != nil {
			log.Printf("output of shell %s: %v", s.ID, err)
		}
		u.model.invalidate()
	}()
}

// lastLine is the last line of text with something on it.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for _, line := range slices.Backward(lines) {
		if l := strings.TrimSpace(line); l != "" {
			return l
		}
	}
	return ""
}

// shellProgramIcons is the file whose icon stands for a program a shell runs:
// its language's source, or the file the tool reads.
var shellProgramIcons = map[string]string{
	"go": "main.go", "gofmt": "main.go", "golangci-lint": "main.go",
	"node": "main.js", "npm": "package.json", "npx": "package.json",
	"pnpm": "pnpm-lock.yaml", "yarn": "yarn.lock", "bun": "bun.lockb", "deno": "deno.json",
	"python": "main.py", "python3": "main.py", "pip": "main.py", "pip3": "main.py",
	"uv": "main.py", "pytest": "main.py", "poetry": "main.py",
	"cargo": "Cargo.toml", "rustc": "main.rs",
	"docker": "Dockerfile", "docker-compose": "docker-compose.yml", "podman": "Dockerfile",
	"make": "Makefile", "task": "Taskfile.yml",
	"git":  ".gitignore",
	"ruby": "main.rb", "bundle": "Gemfile", "rails": "Gemfile",
	"mvn": "pom.xml", "gradle": "build.gradle", "./gradlew": "build.gradle",
	"terraform": "main.tf", "vite": "vite.config.ts",
}

// shellWrappers are the words before the program that run it rather than name it.
var shellWrappers = []string{"sudo", "env", "time", "nohup", "exec", "command"}

// shellProgram is the program command runs: the first word of its first part
// that is not a cd or an export, past the variables it sets and what wraps it.
func shellProgram(command string) string {
	for part := range strings.FieldsFuncSeq(command, func(r rune) bool { return r == '&' || r == '|' || r == ';' || r == '\n' }) {
		words := strings.Fields(part)
		for len(words) > 0 && (slices.Contains(shellWrappers, words[0]) || strings.Contains(words[0], "=")) {
			words = words[1:]
		}
		if len(words) > 1 && words[0] == "timeout" {
			words = words[2:]
		}
		if len(words) == 0 || words[0] == "cd" || words[0] == "export" {
			continue
		}
		if _, ok := shellProgramIcons[words[0]]; ok {
			return words[0]
		}
		return path.Base(words[0])
	}
	return ""
}

// shellIconFile is the file whose icon stands for the program s runs, ""
// for none and once it failed: the icon's own colors cannot say it failed.
func shellIconFile(s backend.ChatShell) string {
	if s.State == api.ShellFailed {
		return ""
	}
	return shellProgramIcons[shellProgram(s.Command)]
}
