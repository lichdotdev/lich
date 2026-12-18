//go:build !windows

package chat

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// rewindTranscript is a conversation of one message and one answer per id,
// each message's uuid the id, chained as Claude Code chains them.
func rewindTranscript(ids ...string) []string {
	var lines []string
	parent := "null"
	for i, id := range ids {
		answer := fmt.Sprintf("a%d", i+1)
		lines = append(lines,
			fmt.Sprintf(`{"type":"user","uuid":%q,"parentUuid":%s,"message":{"content":"message %d"}}`, id, parent, i+1),
			fmt.Sprintf(`{"type":"assistant","uuid":%q,"parentUuid":%q,"message":{"id":"m%d","content":[{"type":"text","text":"answer %d"}]}}`, answer, id, i+1, i+1))
		parent = fmt.Sprintf("%q", answer)
	}
	return lines
}

// newRewindChat is a Claude Code chat resumed on a transcript of ids.
func newRewindChat(t *testing.T, ids ...string) *rig {
	t.Helper()
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r", rewindTranscript(ids...)...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemUser, fmt.Sprintf("message %d", len(ids)))
	return r
}

func (r *rig) rewind(turn int, files bool) (api.ChatRewound, error) {
	return r.svc.Rewind(r.t.Context(), api.ChatRewindOptions{ID: "s1", Turn: turn, Files: files})
}

// fakeRequests is the value of field in every control request of subtype the
// fake read, in order.
func (r *rig) fakeRequests(subtype, field string) []string {
	var got []string
	for line := range strings.SplitSeq(r.fakeLog(), "\n") {
		if !strings.Contains(line, `"subtype":"`+subtype+`"`) {
			continue
		}
		_, rest, _ := strings.Cut(line, `"`+field+`":"`)
		value, _, _ := strings.Cut(rest, `"`)
		got = append(got, value)
	}
	return got
}

func (r *rig) spawns() int { return strings.Count(r.fakeLog(), "argv ") }

// Every provider with a chat answers a rewind: Claude Code's goes back, its
// process keeping the file checkpoints that puts back, and the others refuse it
// as a provider that cannot, files preview included.
func TestRewindRefusesWhereTheProviderCannot(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			if got, want := strings.Contains(r.fakeLog(), "checkpoints=true"), kind == providers.Claude; got != want {
				t.Errorf("file checkpoints on = %v, want %v", got, want)
			}
			_, err := r.rewind(1, false)
			_, perr := r.svc.RewindFiles(t.Context(), api.ChatRewindOptions{ID: "s1", Turn: 1})
			if kind == providers.Claude {
				if err == nil || errors.Is(err, errNoRewind) || perr == nil || errors.Is(perr, errNoRewind) {
					t.Fatalf("Rewind = %v, RewindFiles = %v; want a chat with no message 1", err, perr)
				}
				return
			}
			if !errors.Is(err, errNoRewind) || !errors.Is(perr, errNoRewind) {
				t.Errorf("Rewind = %v, RewindFiles = %v; want %v", err, perr, errNoRewind)
			}
		})
	}
}

// Going back to message 2 of 3 takes the newest out first, then message 2,
// puts the files back first when asked, hands message 2 back and starts the
// chat again for the window to read.
func TestClaudeRewindGoesBackNewestFirst(t *testing.T) {
	for _, files := range []bool{false, true} {
		t.Run(fmt.Sprint("files=", files), func(t *testing.T) {
			r := newRewindChat(t, "u1", "u2", "u3")
			before, views := r.spawns(), r.viewSends()
			got, err := r.rewind(2, files)
			if err != nil {
				t.Fatalf("Rewind: %v", err)
			}
			if got.Text != "message 2" {
				t.Errorf("handed back %q, want message 2", got.Text)
			}
			if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, []string{"u3", "u2"}) {
				t.Errorf("rewind_conversation targets = %v, want [u3 u2]", steps)
			}
			want := []string(nil)
			if files {
				want = []string{"u2"}
			}
			if put := r.fakeRequests("rewind_files", "user_message_id"); !slices.Equal(put, want) {
				t.Errorf("rewind_files = %v, want %v", put, want)
			}
			if r.spawns() != before+1 {
				t.Errorf("spawns = %d, want the chat started again once after %d", r.spawns(), before)
			}
			if r.viewSends() == views {
				t.Error("the window was not told to read the conversation again")
			}
		})
	}
}

// Claude Code refuses a rewind for a moment after a turn's result: the rewind
// waits that out.
func TestClaudeRewindWaitsOutTheTurnClosing(t *testing.T) {
	r := newRewindChat(t, "u1", "busy-2")
	if _, err := r.rewind(2, false); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, []string{"busy-2", "busy-2"}) {
		t.Errorf("rewind_conversation targets = %v, want busy-2 twice", steps)
	}
}

// A refusal before anything went back leaves the chat as it ran; one part way
// says so and still starts the chat again, on what Claude Code resumes.
func TestClaudeRewindRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		ids      []string
		files    bool
		restarts int
	}{
		"the newest message":       {ids: []string{"u1", "stale-2"}},
		"part way":                 {ids: []string{"u1", "stale-2", "u3"}, restarts: 1},
		"files with no checkpoint": {ids: []string{"u1", "nocheck-2"}, files: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRewindChat(t, tc.ids...)
			before := r.spawns()
			if _, err := r.rewind(2, tc.files); err == nil || !strings.Contains(err.Error(), "Claude Code did not") {
				t.Fatalf("Rewind = %v, want Claude Code's refusal", err)
			}
			if got := r.spawns() - before; got != tc.restarts {
				t.Errorf("restarts = %d, want %d", got, tc.restarts)
			}
		})
	}
}

// The files preview is Claude Code's dry run, and says why when nothing can
// come back.
func TestClaudeRewindFilesPreview(t *testing.T) {
	r := newRewindChat(t, "u1", "u2")
	got, err := r.svc.RewindFiles(t.Context(), api.ChatRewindOptions{ID: "s1", Turn: 2})
	if err != nil {
		t.Fatalf("RewindFiles: %v", err)
	}
	if want := (api.ChatRewindPreview{Restorable: true, Files: []string{"/proj/a.go"}, Insertions: 2, Deletions: 1}); !slices.Equal(got.Files, want.Files) ||
		got.Restorable != want.Restorable || got.Insertions != want.Insertions || got.Deletions != want.Deletions {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); len(steps) != 0 {
		t.Errorf("the preview went back: %v", steps)
	}

	r = newRewindChat(t, "u1", "nocheck-2")
	got, err = r.svc.RewindFiles(t.Context(), api.ChatRewindOptions{ID: "s1", Turn: 2})
	if err != nil || got.Restorable || got.Reason == "" {
		t.Errorf("preview = %+v, %v; want nothing restorable, with the reason", got, err)
	}
}

// A message sent in this process that Claude Code's transcript does not hold
// is not the conversation lich would cut: refused, nothing sent.
func TestClaudeRewindRefusesATranscriptThatDisagrees(t *testing.T) {
	r := newRewindChat(t, "u1")
	r.prompt("hi")
	r.turnEnd(0)
	if _, err := r.rewind(2, false); err == nil || !strings.Contains(err.Error(), "does not hold") {
		t.Fatalf("Rewind = %v, want the transcript refused", err)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); len(steps) != 0 {
		t.Errorf("rewound on a transcript that disagrees: %v", steps)
	}
}

// No rewind while the agent works, in a turn or in the background.
func TestRewindWaitsForTheAgent(t *testing.T) {
	r := newRewindChat(t, "u1")
	r.prompt("slow")
	r.mustItem(api.ItemAgent, "counting")
	if _, err := r.rewind(1, false); !errors.Is(err, errBusy) {
		t.Errorf("Rewind during a turn = %v, want %v", err, errBusy)
	}

	r = newChat(t, providers.Claude)
	r.prompt("background")
	r.turnEnd(0)
	if _, err := r.rewind(1, false); !errors.Is(err, errBackgroundRewind) {
		t.Errorf("Rewind with background work = %v, want %v", err, errBackgroundRewind)
	}
}

// A conversation read back after a rewind is the branch Claude Code resumes:
// the messages it took out stay in the file and not in the chat.
func TestClaudeHistoryFollowsTheRewoundBranch(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	lines := rewindTranscript("u1", "u2")
	lines = append(lines,
		`{"type":"last-prompt","leafUuid":"a1","rewound":true,"cutUuid":"u2"}`,
		`{"type":"user","uuid":"u3","parentUuid":"a1","message":{"content":"message 2 again"}}`)
	r.writeClaudeTranscript("conv-r", lines...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemUser, "message 2 again")
	var users []string
	for _, it := range r.history() {
		if it.Kind == api.ItemUser {
			users = append(users, it.Text)
		}
	}
	if !slices.Equal(users, []string{"message 1", "message 2 again"}) {
		t.Errorf("messages read back = %q, want message 1 and message 2 again", users)
	}
	if _, ok := r.item(api.ItemAgent, "answer 2"); ok {
		t.Error("the answer the rewind took out was read back")
	}
}

// viewSends counts the times the window was told to read the chat again.
func (r *rig) viewSends() int {
	n := 0
	for _, e := range r.snapshot() {
		if e.name == api.SessionViewEvent.Name {
			n++
		}
	}
	return n
}
