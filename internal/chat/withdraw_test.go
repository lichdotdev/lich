//go:build !windows

package chat

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// cancel is the person's Stop on the turn in flight.
func (r *rig) cancel() {
	r.t.Helper()
	if _, err := r.svc.Cancel(r.t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		r.t.Fatalf("Cancel: %v", err)
	}
}

// TestAStopBeforeAnyAnswerTakesTheMessageBack: stopped before the agent wrote
// anything, the turn's end hands the message back and the chat forgets it, the
// next message taking its place; stopped after, the message stays.
func TestAStopBeforeAnyAnswerTakesTheMessageBack(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OMP} {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("mute")
			r.eventually("the fake reading the message", func() bool { return strings.Contains(r.fakeLog(), "mute") })
			r.cancel()
			end := r.turnEnd(0)
			if end.StopReason != stopCancelled || end.Withdrawn == nil || end.Withdrawn.Text != "mute" {
				t.Fatalf("the stopped turn ended %+v, want the message back", end)
			}
			if got := strings.Join(r.userTexts(), "|"); got != "" {
				t.Errorf("the chat still holds %q", got)
			}

			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			r.cancel()
			if end := r.turnEnd(1); end.Withdrawn != nil {
				t.Errorf("a turn the agent answered gave back %+v", end.Withdrawn)
			}
			user, _ := r.item(api.ItemUser, "slow")
			if user.ID != "user-1" || user.Turn != 1 {
				t.Errorf("the next message is %s in turn %d, want the taken-back one's user-1", user.ID, user.Turn)
			}
		})
	}
}

// TestAClaudeTranscriptForgetsAMessageStoppedUnanswered: read back, a message
// followed by nothing but the interrupt is gone, as the stop left it live; one
// the agent answered before the interrupt stays.
func TestAClaudeTranscriptForgetsAMessageStoppedUnanswered(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-1")
	r.writeClaudeTranscript("conv-1",
		`{"type":"user","message":{"content":"fix the bugadino"}}`,
		`{"type":"user","message":{"content":"[Request interrupted by user]"}}`,
		`{"type":"user","message":{"content":"fix the bug"}}`,
		`{"type":"assistant","message":{"id":"a1","content":[{"type":"text","text":"on it"}]}}`,
		`{"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`,
		`{"type":"user","message":{"content":"go on"}}`,
	)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	if got, want := strings.Join(r.userTexts(), "|"), "fix the bug|go on"; got != want {
		t.Errorf("history holds the messages %q, want %q", got, want)
	}
	if it := r.mustItem(api.ItemAgent, "on it"); it.Turn != 1 {
		t.Errorf("the answer is in turn %d, want 1", it.Turn)
	}
}

// TestACodexHistoryForgetsATurnStoppedUnanswered: an interrupted turn that
// holds the person's message alone does not come back.
func TestACodexHistoryForgetsATurnStoppedUnanswered(t *testing.T) {
	r := newRig(t, providers.Codex)
	_ = r.db.SetProviderSession("s1", "codex-conv")
	r.writeCodexRollout("codex-conv")
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemAgent, "second")
	if got, want := strings.Join(r.userTexts(), "|"), "remember caju|and then?"; got != want {
		t.Errorf("history holds the messages %q, want %q", got, want)
	}
}
