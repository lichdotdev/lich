package bots

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func edit(path, body string) api.ChatToolCall {
	return api.ChatToolCall{State: api.ToolDone, Diff: "--- a/" + path + "\n+++ b/" + path + "\n" + body}
}

// workedTurn wakes ada, plays its seat's turn with edits, ending on end, and
// returns the channel, the seat and the thread's worked line.
func workedTurn(t *testing.T, kind, final, end string, edits func(r *rig, dir string) []api.ChatToolCall) (*rig, api.Channel, string, *api.ChannelMessage) {
	t.Helper()
	r := newChannelRigOf(t, kind, "ada")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada"}})
	if err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "go")
	seat := r.wokeWith(t, c, "ada", "go")
	dir := t.TempDir()
	calls := edits(r, dir)
	r.f.mu.Lock()
	r.f.dirs[seat], r.f.edits[seat] = dir, calls
	r.f.mu.Unlock()
	r.turn(seat, final, end)
	for _, m := range r.thread(t, c) {
		if m.Kind == api.MessageWorked {
			return r, c, seat, &m
		}
	}
	return r, c, seat, nil
}

// The worked line keeps one entry a file with all its edits, leaves the bot's
// own home out, and keeps them once the seat's conversation is forgotten.
func TestWorkedLineKeepsTheTurnsFiles(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, seat, worked := workedTurn(t, kind, "done", stateDone, func(r *rig, dir string) []api.ChatToolCall {
				return []api.ChatToolCall{
					edit("a.go", "@@ -1,1 +1,2 @@\n-x\n+y\n+z\n"),
					edit(filepath.Join(r.notesDir("ada"), "MEMORY.md"), "@@ -0,0 +1 @@\n+note\n"),
					// one call with two files, a removed line reading like a header
					{State: api.ToolDone, Diff: "--- a/a.go\n+++ b/a.go\n@@ -5 +5 @@\n--- old\n+new\n--- a/b.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n"},
				}
			})
			want := []api.ChannelChange{{Path: "a.go", Added: 3, Removed: 2}, {Path: "b.go", Removed: 1}}
			if worked == nil || len(worked.Changes) != 2 || worked.Changes[0] != want[0] || worked.Changes[1] != want[1] {
				t.Fatalf("worked = %+v, want changes %+v", worked, want)
			}
			if !r.stopSeat(seat, "idle") {
				t.Fatal("seat not stopped")
			}
			d, err := r.ChangeDiff(t.Context(), api.ChannelDiffOptions{ID: c.ID, MessageID: worked.ID, Path: "a.go"})
			if err != nil || len(d.Diffs) != 2 || d.Cut || !strings.Contains(d.Diffs[1], "--- old") {
				t.Fatalf("ChangeDiff = %+v, %v", d, err)
			}
			if _, err := r.ChangeDiff(t.Context(), api.ChannelDiffOptions{ID: "other", MessageID: worked.ID, Path: "a.go"}); err == nil {
				t.Error("another channel read the diff")
			}
		})
	}
}

// A stopped turn that said nothing has its worked line alone, which keeps the
// files.
func TestStoppedTurnWithoutAMessageKeepsItsFiles(t *testing.T) {
	_, _, _, worked := workedTurn(t, "claude", "", stateInterrupted, func(*rig, string) []api.ChatToolCall {
		return []api.ChatToolCall{edit("a.go", "@@ -1 +1 @@\n-x\n+y\n")}
	})
	if worked == nil || len(worked.Changes) != 1 {
		t.Errorf("worked = %+v, want a line with a.go", worked)
	}
}

func TestLongDiffIsCutAndStillADiff(t *testing.T) {
	r, c, _, worked := workedTurn(t, "claude", "done", stateDone, func(*rig, string) []api.ChatToolCall {
		var calls []api.ChatToolCall
		for _, name := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"} {
			calls = append(calls, edit(name, "@@ -0,0 +1,9000 @@\n"+strings.Repeat("+0123456789\n", 9000)))
		}
		return calls
	})
	if worked == nil || len(worked.Changes) != 10 || worked.Changes[9].Added != 9000 {
		t.Fatalf("worked = %+v", worked)
	}
	total := 0
	for _, ch := range worked.Changes {
		d, err := r.ChangeDiff(t.Context(), api.ChannelDiffOptions{ID: c.ID, MessageID: worked.ID, Path: ch.Path})
		if err != nil || !d.Cut {
			t.Fatalf("%s: %+v, %v", ch.Path, d.Cut, err)
		}
		for _, diff := range d.Diffs {
			total += len(diff)
			if len(diff) > fileDiffLimit {
				t.Errorf("%s keeps %d bytes", ch.Path, len(diff))
			}
			lines := strings.Count(diff, "\n+0123456789")
			if want := "@@ -0,0 +1," + strconv.Itoa(lines) + " @@"; !strings.Contains(diff, want) {
				t.Errorf("%s: header does not count its %d lines", ch.Path, lines)
			}
		}
	}
	if total > turnDiffLimit+64 {
		t.Errorf("the turn keeps %d bytes", total)
	}
}
