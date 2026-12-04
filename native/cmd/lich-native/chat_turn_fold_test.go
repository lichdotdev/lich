package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// endedRows is items as the view draws them once their turns are folded, the
// last one having stopped for stop.
func endedRows(items []backend.ChatItem, running bool, stop string) []chatRow {
	rows, _ := turnFold{stop: func(turn int) string {
		if turn == items[len(items)-1].Turn {
			return stop
		}
		return ""
	}, checkout: "/repo"}.rows(time.Time{}, items, claudeKind, running, time.UnixMilli(1<<40))
	return rows
}

// drawRows names each row, the ones a shut fold hides in brackets.
func drawRows(rows []chatRow) []string {
	var out []string
	for _, r := range rows {
		s := chatRowKey(r)
		if r.kind == chatRowDone {
			s += " " + chatDoneLabel(r.reason, r.took)
		}
		if r.foot {
			s += " foot"
		}
		if r.tucked != "" {
			s = "[" + s + "]"
		}
		out = append(out, s)
	}
	return out
}

func turnItem(turn int, id, kind string, sec int64) backend.ChatItem {
	return backend.ChatItem{ID: id, Kind: kind, Turn: turn, At: sec * 1000, Text: id}
}

func turnCall(turn int, id, state string, sec int64) backend.ChatItem {
	it := turnItem(turn, id, api.ItemTool, sec)
	it.Text, it.Tool = "", &backend.ChatToolCall{Name: "Bash", Title: id, State: state, Ended: sec*1000 + 500}
	return it
}

func turnEdit(turn int, id, path, state string, sec int64) backend.ChatItem {
	it := turnCall(turn, id, state, sec)
	it.Tool.Name, it.Tool.Diff = "Edit", "--- a"+path+"\n+++ b"+path+"\n@@ -1 +1,2 @@\n-a\n+b\n+c\n"
	return it
}

func TestAFinishedTurnFoldsToItsAnswerAndItsFiles(t *testing.T) {
	user := turnItem(1, "u", api.ItemUser, 10)
	answered := turnItem(1, "q", api.ItemQuestion, 30)
	answered.Question = &backend.ChatQuestion{Reply: &api.ChatQReplied{}}
	login := turnItem(1, "n", api.ItemNotice, 12)
	login.Login = true
	for name, c := range map[string]struct {
		items   []backend.ChatItem
		running bool
		stop    string
		want    []string
	}{
		"the way to the answer": {
			items: []backend.ChatItem{user, turnItem(1, "a1", api.ItemAgent, 11), turnCall(1, "k1", api.ToolDone, 12), turnItem(1, "th", api.ItemThought, 13),
				turnItem(1, "a2", api.ItemAgent, 14), turnItem(1, "a3", api.ItemAgent, 76)},
			want: []string{"u", "done:1 Worked for 1m 6s", "[a1]", "[work:k1]", "[th]", "a2", "a3 foot"},
		},
		"while it runs nothing folds": {
			items:   []backend.ChatItem{user, turnItem(1, "a1", api.ItemAgent, 11), turnCall(1, "k1", api.ToolDone, 12), turnItem(1, "a2", api.ItemAgent, 14)},
			running: true, want: []string{"u", "a1", "work:k1", "a2", "live"},
		},
		"an answer alone": {items: []backend.ChatItem{user, turnItem(1, "a", api.ItemAgent, 11)}, want: []string{"u", "a foot"}},
		"each file once, under the answer": {
			items: []backend.ChatItem{user, turnEdit(1, "e1", "/x.go", api.ToolDone, 11), turnItem(1, "a1", api.ItemAgent, 12),
				turnEdit(1, "e2", "/y.go", api.ToolDone, 13), turnEdit(1, "e3", "/x.go", api.ToolDone, 14), turnEdit(1, "e4", "/z.go", api.ToolFailed, 15), turnItem(1, "a2", api.ItemAgent, 16)},
			want: []string{"u", "done:1 Worked for 6s", "[a1]", "[e4]", "a2 foot", "files:1", "changed:1#x.go", "changed:1#y.go"},
		},
		"one file has no head": {items: []backend.ChatItem{user, turnEdit(1, "e1", "/x.go", api.ToolDone, 11), turnItem(1, "a", api.ItemAgent, 12)},
			want: []string{"u", "a foot", "changed:1#x.go"}},
		"what the person said mid turn stays, and parts the work": {
			items: []backend.ChatItem{user, turnCall(1, "k1", api.ToolDone, 11), turnItem(1, "a1", api.ItemAgent, 12), answered,
				turnCall(1, "k2", api.ToolDone, 40), turnItem(1, "u2", api.ItemUser, 50), turnCall(1, "k3", api.ToolDone, 55), turnItem(1, "a2", api.ItemAgent, 60)},
			want: []string{"u", "done:1 Worked for 2s", "[work:k1]", "a1 foot", "q", "done:1:1 Worked", "[work:k2]", "u2", "done:1:2 Worked for 10s", "[work:k3]", "a2 foot"},
		},
		"stopped with nothing said": {items: []backend.ChatItem{user, turnCall(1, "k1", api.ToolRunning, 50)}, stop: stopCancelled,
			want: []string{"u", "done:1 Stopped after 40s", "[work:k1]"}},
		"stopped with nothing done": {items: []backend.ChatItem{user}, stop: stopCancelled, want: []string{"u", "done:1 Stopped"}},
		"failed":                    {items: []backend.ChatItem{user, turnItem(1, "n", api.ItemNotice, 22)}, stop: stopError, want: []string{"u", "done:1 Failed after 12s", "n"}},
		"refused for want of a login, whether or not its end was heard": {items: []backend.ChatItem{user, login}, want: []string{"u", "done:1 Failed after 2s", "n"}},
		"the turns before one running": {
			items:   []backend.ChatItem{user, turnCall(1, "k1", api.ToolDone, 11), turnItem(1, "a1", api.ItemAgent, 12), turnItem(2, "u2", api.ItemUser, 20), turnCall(2, "k2", api.ToolDone, 21), turnItem(2, "a2", api.ItemAgent, 22)},
			running: true, want: []string{"u", "done:1 Worked for 2s", "[work:k1]", "a1 foot", "u2", "work:k2", "a2", "live"},
		},
		"a turn a late item split is left as it came": {
			items: []backend.ChatItem{user, turnCall(1, "k1", api.ToolDone, 11), turnItem(1, "a1", api.ItemAgent, 12), turnItem(2, "u2", api.ItemUser, 20), turnItem(1, "late", api.ItemAgent, 21)},
			want:  []string{"u", "work:k1", "a1", "u2", "late"},
		},
		"no times read back": {items: []backend.ChatItem{{ID: "u", Kind: api.ItemUser, Turn: 1}, {ID: "k", Kind: api.ItemTool, Turn: 1, Tool: &backend.ChatToolCall{Name: "Bash", State: api.ToolDone}}, {ID: "a", Kind: api.ItemAgent, Turn: 1}},
			want: []string{"u", "done:1 Worked", "[work:k]", "a foot"}},
	} {
		if got := drawRows(endedRows(c.items, c.running, c.stop)); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}

// A waiting permission or question holds its turn open (contract changed: the
// permission's box stands over the composer, not in a row).
func TestATurnThatWaitsOnThePersonDoesNotFold(t *testing.T) {
	ask := turnItem(1, "p", api.ItemPermission, 12)
	ask.Permission = &backend.ChatPermission{}
	items := []backend.ChatItem{turnItem(1, "u", api.ItemUser, 10), turnCall(1, "k", api.ToolDone, 11), ask}
	if got, want := drawRows(endedRows(items, false, "")), []string{"u", "work:k"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestALongListOfFilesShowsItsFirstOnes(t *testing.T) {
	files := func(n int) []string {
		items := []backend.ChatItem{turnItem(1, "u", api.ItemUser, 10)}
		for i := range n {
			items = append(items, turnEdit(1, "e"+strconv.Itoa(i), fmt.Sprintf("/f%d.go", i), api.ToolDone, 11))
		}
		return drawRows(endedRows(items, false, ""))[2:]
	}
	if got := files(chatFilesShown + 1); strings.Contains(strings.Join(got, " "), "rest") || len(got) != chatFilesShown+1 {
		t.Errorf("one file past the cap: %q, want it shown, not a line in its place", got)
	}
	got := files(chatFilesShown + 2)
	want := []string{"changed:1#f0.go", "changed:1#f1.go", "changed:1#f2.go", "changed:1#f3.go", "changed:1#f4.go", "[changed:1#f5.go]", "[changed:1#f6.go]", "files-rest:1"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// foldFrames is a chat of one turn running, of a text and a call a step and a
// file written. Markdown has no label to find it by: the file's row, which
// stands under the answer once the turn ends, tells the answer is in view.
func foldFrames(t *testing.T, calls int) (*window, *frameRig) {
	t.Helper()
	items := []backend.ChatItem{
		{ID: "ask", Kind: api.ItemUser, Turn: 1, At: novDay(18, 17, 50), Text: "go"},
	}
	for i := range calls {
		n := strconv.Itoa(i)
		items = append(items,
			backend.ChatItem{ID: "m" + n, Kind: api.ItemAgent, Turn: 1, At: novDay(18, 17, 51), Text: "step " + n},
			backend.ChatItem{ID: "k" + n, Kind: api.ItemTool, Turn: 1, At: novDay(18, 17, 51), Tool: &backend.ChatToolCall{Name: "Bash", Title: "cmd-" + n, State: api.ToolDone}})
	}
	write := turnEdit(1, "w", "/out.go", api.ToolDone, 0)
	write.At, write.Tool.Ended = novDay(18, 17, 51), novDay(18, 17, 51)
	items = append(items, write, backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 1, At: novDay(18, 17, 52), Text: "the answer"})
	return lifeFrames(t, items, true)
}

// The turn ending folds its work away and leaves the answer; a click on the
// line shows it, in order and over the answer, and another hides it.
func TestTheTurnEndingFoldsItsWorkAndAClickShowsIt(t *testing.T) {
	u, r := foldFrames(t, 2)
	r.play(20)
	if !r.shows("cmd-0") || !r.shows("cmd-1") || r.shows("Worked for 2m 0s") {
		t.Fatalf("the work of a turn running is not in view:\n%s", r.drawn())
	}
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
	r.frame()
	r.play(3)
	if !r.shows("cmd-0") {
		t.Error("the work left at once: it does not fold")
	}
	r.settle(t)
	if r.shows("cmd-0") || r.shows("cmd-1") || !r.shows("out.go") || !r.shows("Worked for 2m 0s") {
		t.Fatalf("a finished turn is not its line and its answer:\n%s", r.drawn())
	}
	r.clickLabel(t, "Worked for 2m 0s")
	r.settle(t)
	line, step, call, answer := labelTop(t, r, "Worked for 2m 0s"), labelTop(t, r, "cmd-0"), labelTop(t, r, "cmd-1"), labelTop(t, r, "out.go")
	if !(line < step && step < call && call < answer) {
		t.Errorf("line at y=%d, first call %d, second %d, answer's file %d: want them in order", line, step, call, answer)
	}
	r.clickLabel(t, "Worked for 2m 0s")
	r.settle(t)
	if r.shows("cmd-0") || !r.shows("out.go") {
		t.Errorf("a second click left the work open:\n%s", r.drawn())
	}
}

// Work taller than the view opens under its line: at the end of the
// conversation the list would otherwise push the line it was clicked on away.
func TestOpenedWorkTallerThanTheViewKeepsItsLineInView(t *testing.T) {
	for name, turns := range map[string]int{"a conversation that fit the view": 0, "one already past it": 30} {
		for _, steps := range []int{chatMoved / 4, chatMoved} {
			u, r := foldFrames(t, steps)
			items := userTurns(turns)
			for i := range items {
				items[i].Turn -= turns
			}
			u.model.chat.history("s1", append(items, u.model.chat.of("s1")...))
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
			r.settle(t)
			was := labelTop(t, r, "Worked for 2m 0s")
			r.clickLabel(t, "Worked for 2m 0s")
			r.settle(t)
			if !r.shows("Worked for 2m 0s") || !r.shows("cmd-0") || r.shows("out.go") {
				t.Fatalf("%s, %d steps: the opened work does not stand under its line:\n%s", name, steps, r.drawn())
			}
			if at := labelTop(t, r, "Worked for 2m 0s"); turns > 0 && abs(at-was) > 2 {
				t.Errorf("%s, %d steps: the line moved from y=%d to %d when clicked", name, steps, was, at)
			}
			r.clickLabel(t, "Worked for 2m 0s")
			r.settle(t)
			if !r.shows("out.go") {
				t.Errorf("%s, %d steps: shut again, the answer is not in view:\n%s", name, steps, r.drawn())
			}
		}
	}
}

// A person scrolled up in the turn's work when it ends keeps reading it.
func TestATurnThatEndsWhileReadStaysOpenWhereItWas(t *testing.T) {
	u, r := foldFrames(t, 30)
	r.play(20)
	p := u.chats.pane("s1")
	p.list.Position.First, p.list.Position.Offset, p.list.Position.BeforeEnd = 21, 0, true
	r.play(3)
	was := labelTop(t, r, "cmd-12")
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
	r.settle(t)
	if at := labelTop(t, r, "cmd-12"); !r.shows("cmd-12") || abs(at-was) > 24 {
		t.Errorf("the step being read went from y=%d to %d:\n%s", was, at, r.drawn())
	}
	if !p.fold("done:1").open {
		t.Error("the turn folded under the person's eyes")
	}
}

// The way to the answer reads muted, and the answer's foot is its own: the
// texts over it keep no empty line for one.
func TestOnlyTheAnswerKeepsAFoot(t *testing.T) {
	u, r := foldFrames(t, 1)
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
	u.chats.pane("s1").fold("done:1").open = true
	r.settle(t)
	overAnswer(r, t, clockFor(r, novDay(18, 17, 52)))
	if !r.shows(clockFor(r, novDay(18, 17, 52))) {
		t.Errorf("no time under the answer the pointer is over:\n%s", r.drawn())
	}
	if h := u.chats.pane("s1").heights; h["m0"] >= h["a1"] {
		t.Errorf("a step is %dpx tall and the answer %d: the step keeps room for a foot", h["m0"], h["a1"])
	}
}

func TestEveryLanguageSaysHowATurnEnded(t *testing.T) {
	defer i18n.SetCurrent(i18n.EN)
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		seen := map[string]bool{}
		for _, reason := range []string{"end_turn", stopCancelled, stopError} {
			for _, took := range []time.Duration{0, 48 * time.Second} {
				s := chatDoneLabel(reason, took)
				if s == "" || seen[s] || strings.Contains(s, "{") {
					t.Errorf("%s: a turn that stopped for %q after %v reads %q", l, reason, took, s)
				}
				seen[s] = true
			}
		}
	}
}

// A file edited by a tool and by a shell command opens on both edits: git's
// diff and a provider's, which has no line of git's, one after the other.
func TestAFilesEditsOpenTogether(t *testing.T) {
	tool := turnEdit(1, "e1", "/x.go", api.ToolDone, 11)
	shell := turnEdit(1, "e2", "/x.go", api.ToolDone, 12)
	shell.Tool.Diff = gitPatch(shell.Tool.Diff)
	for _, edits := range [][]backend.ChatItem{{tool, shell}, {shell, tool}} {
		files, err := parsePatchFiles(gitPatch(joinDiffs(edits)))
		if err != nil || len(files) != 2 {
			t.Errorf("%d diffs read of two edits, %v", len(files), err)
		}
	}
}
