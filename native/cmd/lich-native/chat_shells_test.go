package main

import (
	"fmt"
	"github.com/lichdotdev/lich/native/i18n"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// shellsFrames is session s1 drawn as a Claude Code chat with two shells
// running and one ended, the backend answering a shell's output.
func shellsFrames(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
	t.Helper()
	u, r, f := chatFrames(t, api.ViewChat)
	f.answers = map[string]any{api.ChatShellOutput.Name: "ready on :5173\nwatching for changes\n"}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	start := r.now.Add(-75 * time.Second).UnixMilli()
	u.model.chat.setShells("s1", []backend.ChatShell{
		{ID: "b1", Command: "npm run dev", Description: "Start the dev server", State: api.ShellRunning, Started: start},
		{ID: "b2", Command: "go test ./...", State: api.ShellFailed, Started: start, Ended: start + 4000},
		{ID: "b3", Command: "tail -f log.txt", State: api.ShellRunning, Started: start},
	})
	// a running shell's state shimmers, so the screen never goes still
	r.frames(3)
	return u, r, f, u.chats.pane("s1")
}

// waitShellReads waits for the output reads in flight to land, and draws
// what they brought.
func waitShellReads(t *testing.T, r *frameRig, p *chatPane) {
	t.Helper()
	reading := func() bool {
		p.shells.mu.Lock()
		defer p.shells.mu.Unlock()
		for _, o := range p.shells.out {
			if o.fetching || !o.read {
				return true
			}
		}
		return false
	}
	for deadline := time.Now().Add(5 * time.Second); reading(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the shells' output was not read")
		}
		r.frame()
	}
	r.frame()
	r.frame()
}

// The shells stand in the composer's box, a line each (contract changed: a
// chip and its panel listed them): what the agent said one is for, or its
// command, the last line of its output and its state. A click opens its
// output under it, and Stop stops it.
func TestShellsStandInTheComposerAndOpenTheirOutput(t *testing.T) {
	_, r, f, p := shellsFrames(t)
	waitShellReads(t, r, p)
	writeShot(t, r, "shells-composer.png")
	if !r.showsAll("Start the dev server", "tail -f log.txt", "watching for changes", "failed") || !strings.Contains(r.drawn(), `"running · 1m`) {
		t.Fatalf("the shells are not drawn in the box:\n%s", r.drawn())
	}
	if r.shows("Background shells") || r.shows("2 shells") {
		t.Errorf("the chip or its panel is still drawn:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "Start the dev server"))
	waitShellReads(t, r, p)
	writeShot(t, r, "shells-composer-open.png")
	if !r.showsAll("ready on :5173", "watching for changes", "Stop") {
		t.Fatalf("the open shell's output is not drawn:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "Stop"))
	if body := f.waitCall(t, api.ChatStopShell.Name); !strings.Contains(body, `"shell":"b1"`) {
		t.Errorf("Stop asked %s", body)
	}
	r.click(t, r.at(t, "Start the dev server"))
	r.frames(2)
	if r.shows("Stop") {
		t.Errorf("a second click left the output open:\n%s", r.drawn())
	}
}

// A failed shell names its exit code where the provider gave one, offers no
// Stop, and its × dismisses it; one that completed leaves the box on its own.
func TestAFailedShellStaysUntilDismissedAndACompletedOneLeaves(t *testing.T) {
	u, r, _, p := shellsFrames(t)
	code := 3
	shells := u.model.chat.shellsOf("s1")
	shells[1].ExitCode = &code
	u.model.chat.setShells("s1", shells)
	r.frames(2)
	if !r.shows("failed · exit 3") {
		t.Fatalf("the exit code is not drawn:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "go test ./..."))
	waitShellReads(t, r, p)
	if r.shows("Stop") {
		t.Errorf("a failed shell offers Stop:\n%s", r.drawn())
	}
	r.click(t, r.controlOf(t, "failed · exit 3"))
	r.frames(2)
	if r.shows("go test ./...") {
		t.Errorf("the × left the failed shell in the box:\n%s", r.drawn())
	}
	shells[0].State, shells[0].Ended = api.ShellCompleted, shells[0].Started+2000
	u.model.chat.setShells("s1", shells)
	r.frames(2)
	if r.shows("Start the dev server") || !r.shows("tail -f log.txt") {
		t.Errorf("a completed shell stayed, or a running one left:\n%s", r.drawn())
	}
}

// A Monitor's watch is named a monitor where a shell says it runs.
func TestAMonitorIsNamedOne(t *testing.T) {
	u, r, _, _ := shellsFrames(t)
	start := r.now.Add(-5 * time.Second).UnixMilli()
	u.model.chat.setShells("s1", []backend.ChatShell{{ID: "m1", Command: "tail -f build.log", State: api.ShellRunning, Started: start, Monitor: true}})
	r.frames(2)
	if !r.shows("tail -f build.log") || !strings.Contains(r.drawn(), `"monitor · `) {
		t.Errorf("the monitor is not named:\n%s", r.drawn())
	}
}

// A shut shell's output is read at its line's pace, an open one's every
// second.
func TestAShutShellIsReadLessOftenThanAnOpenOne(t *testing.T) {
	u, r, f, p := shellsFrames(t)
	u.model.chat.setShells("s1", u.model.chat.shellsOf("s1")[:1])
	waitShellReads(t, r, p)
	readsOver := func(span time.Duration) int {
		from := f.callsOf(api.ChatShellOutput.Name)
		for end := r.now.Add(span); r.now.Before(end); {
			r.now = r.now.Add(chatShellPoll / 2)
			r.frame()
			waitShellReads(t, r, p)
		}
		return f.callsOf(api.ChatShellOutput.Name) - from
	}
	span := 2 * chatShellTailPoll
	if n := readsOver(span); n != 2 {
		t.Errorf("a shut shell was read %d times in %v", n, span)
	}
	r.click(t, r.at(t, "Start the dev server"))
	waitShellReads(t, r, p)
	if n, want := readsOver(span), int(span/chatShellPoll); n != want {
		t.Errorf("an open shell was read %d times in %v, want %d", n, span, want)
	}
}

// /tasks, typed as in Claude Code, opens the first shell's output instead of
// reaching the agent (contract changed: it opened the shells' panel).
func TestTasksCommandOpensTheFirstShell(t *testing.T) {
	u, r, f, p := shellsFrames(t)
	typeIn(r, p, "/tasks")
	r.press(key.NameReturn)
	waitShellReads(t, r, p)
	if p.shells.open != "b1" || !r.shows("ready on :5173") || u.model.chat.isRunning("s1") || f.callsOf(api.ChatPrompt.Name) != 0 {
		t.Errorf("/tasks did not open the first shell:\n%s", r.drawn())
	}
}

// A shell the agent leaves running after its turn ends reaches the box
// through /events, the way the backend sends it.
func TestShellsEventThroughTheStreamShowsTheShell(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	events := make(chan backend.Event, 1)
	events <- chatEventOf(t, api.ChatShellsEvent, api.ChatShellsUpdate{SessionID: "s1", Shells: []backend.ChatShell{
		{ID: "bkjocc3vb", Command: "sleep 300", State: api.ShellRunning, Started: r.now.UnixMilli()},
	}})
	close(events)
	u.model.follow(t.Context(), events)
	r.frames(2)
	if !r.shows("sleep 300") {
		t.Errorf("no line for the shell the event brought:\n%s", r.drawn())
	}
}

// The shells event replaces the session's shells in the store.
func TestShellsEventReachesTheStore(t *testing.T) {
	u, r, _, _ := shellsFrames(t)
	u.model.chatEvent(t.Context(), chatEventOf(t, api.ChatShellsEvent, api.ChatShellsUpdate{SessionID: "s1", Shells: []backend.ChatShell{}}))
	r.frames(2)
	if len(u.model.chat.shellsOf("s1")) != 0 || r.shows("Start the dev server") {
		t.Errorf("the event left %v and its line:\n%s", u.model.chat.shellsOf("s1"), r.drawn())
	}
}

// A turn waiting on a command Claude Code can move shows its Ctrl+B hint in
// the live line, and Ctrl+B in the box moves it; a call that cannot move
// shows no hint and leaves the key alone.
func TestCtrlBMovesTheCommandTheTurnWaitsOn(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	call := backend.ChatItem{ID: "toolu_1", Kind: api.ItemTool, Turn: 1, At: r.now.Add(-3 * time.Second).UnixMilli(),
		Tool: &backend.ChatToolCall{Name: "Bash", Title: "npm test", State: api.ToolRunning, Movable: true}}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go", At: r.now.Add(-12 * time.Second).UnixMilli()}, call})
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	writeShot(t, r, "chat-background-hint.png")
	// Ctrl+B in a cap beside what it does (contract changed: it was a sentence)
	if !r.showsAll("Ctrl+B", i18n.T("chat.shells.move")) {
		t.Fatalf("no hint while the turn waits on a command:\n%s", r.drawn())
	}
	r.pressWith("B", key.ModCtrl)
	f.waitCall(t, api.ChatBackground.Name)

	// An earlier turn's call left unended is not the turn in flight's.
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}, call, {ID: "u2", Kind: api.ItemUser, Turn: 2, Text: "and now"}})
	r.frames(2)
	if r.shows("Ctrl+B") {
		t.Errorf("a hint for an earlier turn's call:\n%s", r.drawn())
	}
	call.Tool.Movable = false
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}, call})
	r.frames(2)
	if r.shows("Ctrl+B") {
		t.Errorf("a hint for a call that cannot move:\n%s", r.drawn())
	}
	r.pressWith("B", key.ModCtrl)
	time.Sleep(20 * time.Millisecond)
	if n := f.callsOf(api.ChatBackground.Name); n != 1 {
		t.Errorf("Ctrl+B with nothing to move asked %d times in all", n)
	}
}

// Ctrl+B is also New worktree's default chord, read before the panes: while
// the box holds it for a command to move, the chord is the chat's.
func TestCtrlBInTheComposerIsNotNewWorktree(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	u.settings = new(settingsScreen)
	var fired []hotkeyID
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		// the window reads its chords before it lays the panes out
		keeps := u.chatKeeps(gtx, "linux", false)
		fired = append(fired, pollChords(gtx, &u.settings.hotkeys, "linux", false, func(id hotkeyID) bool {
			return id == hotkeyNewWorktree && !keeps(id)
		})...)
		draw(gtx, th)
	}
	call := backend.ChatItem{ID: "toolu_1", Kind: api.ItemTool, Turn: 1, At: r.now.Add(-3 * time.Second).UnixMilli(),
		Tool: &backend.ChatToolCall{Name: "Bash", Title: "npm test", State: api.ToolRunning, Movable: true}}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}, call})
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	r.pressWith("B", key.ModCtrl)
	f.waitCall(t, api.ChatBackground.Name)
	if slices.Contains(fired, hotkeyNewWorktree) {
		t.Errorf("Ctrl+B in the box also ran New worktree: %v", fired)
	}
}

// The program a shell runs is read past what sets it up, and the programs
// with an icon each name a file the icon set knows.
func TestAShellsProgramPicksItsIcon(t *testing.T) {
	for _, c := range []struct{ command, program string }{
		{"go test ./...", "go"},
		{"cd native && go vet ./...", "go"},
		{"CGO_ENABLED=0 go build .", "go"},
		{"sudo docker compose up", "docker"},
		{"timeout 30 pnpm dev", "pnpm"},
		{"/usr/bin/python3 -m http.server", "python3"},
		{"export A=1; npm run dev", "npm"},
		{"tail -f log.txt | grep err", "tail"},
		{"", ""},
	} {
		if got := shellProgram(c.command); got != c.program {
			t.Errorf("shellProgram(%q) = %q, want %q", c.command, got, c.program)
		}
	}
	if shellIconFile(backend.ChatShell{Command: "tail -f log.txt"}) != "" {
		t.Error("a program with no icon was given one")
	}
	for program, file := range shellProgramIcons {
		if icons.DarkFileIcons.For(file) == nil {
			t.Errorf("%s's icon file %q has no icon", program, file)
		}
	}
}

// A failed shell wears the terminal glyph in Destructive whatever program it
// ran: a program's own icon has colors of its own that cannot say it failed.
func TestAFailedShellDropsItsProgramsIcon(t *testing.T) {
	running := backend.ChatShell{Command: "go test ./...", State: api.ShellRunning}
	if shellIconFile(running) == "" {
		t.Fatal("a running go shell has no icon")
	}
	failed := running
	failed.State = api.ShellFailed
	if file := shellIconFile(failed); file != "" {
		t.Errorf("a failed go shell wears %q", file)
	}
}

// Past three, the shells fold under a line that counts the rest, and a click
// on it lists them all, with a line that folds them again.
func TestMoreThanThreeShellsFold(t *testing.T) {
	u, r, f, p := shellsFrames(t)
	start := r.now.Add(-5 * time.Second).UnixMilli()
	var shells []backend.ChatShell
	for i := range 5 {
		shells = append(shells, backend.ChatShell{ID: fmt.Sprintf("s%d", i), Command: fmt.Sprintf("sleep %d", 100+i), State: api.ShellRunning, Started: start})
	}
	u.model.chat.setShells("s1", shells)
	r.frames(2)
	more := i18n.T("chat.shells.more", i18n.Args{"count": 2})
	writeShot(t, r, "shells-folded.png")
	if !r.showsAll("sleep 100", "sleep 102", more) || r.shows("sleep 103") {
		t.Fatalf("five shells are not folded to three and %q:\n%s", more, r.drawn())
	}
	// The click lists shells nothing has read yet: their output is held until
	// it is judged, or it could land between its two frames.
	waitShellReads(t, r, p)
	f.mu.Lock()
	r.click(t, r.at(t, more))
	f.mu.Unlock()
	waitShellReads(t, r, p)
	if !r.showsAll("sleep 103", "sleep 104", i18n.T("chat.view.shellLess")) {
		t.Fatalf("the click did not list them all:\n%s", r.drawn())
	}
	r.click(t, r.at(t, i18n.T("chat.view.shellLess")))
	r.frames(2)
	if r.shows("sleep 104") {
		t.Errorf("Show less left them all listed:\n%s", r.drawn())
	}
}
