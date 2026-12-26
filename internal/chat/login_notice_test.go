//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A turn the provider refuses for want of a login ends on a notice marked
// Login, which the window offers to log in under; any other failure is not
// marked. One provider of each of the chat's three drivers.
func TestATurnRefusedForALoginIsMarked(t *testing.T) {
	for _, tc := range []struct {
		kind, notice, other string
	}{
		{providers.Claude, "Not logged in", "API Error: 401"},
		{providers.Codex, "401 Unauthorized", "The model is not supported"},
		{providers.OMP, "Authentication required", "Model access is disabled"},
		{providers.Crush, "Authentication required", "Model access is disabled"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r := newRig(t, tc.kind)
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("noauth")
			if turn := r.turnEnd(0); turn.StopReason != stopError {
				t.Errorf("turn ended %q", turn.StopReason)
			}
			if it := r.mustItem(api.ItemNotice, tc.notice); !it.Login {
				t.Errorf("the notice %q is not marked as a login refusal", it.Text)
			}
			if _, ok := r.item(api.ItemAgent, "Not logged in"); ok {
				t.Error("the refusal was said twice, once as the agent's text")
			}
			r.prompt(failPrompt(tc.kind))
			r.turnEnd(1)
			if it := r.mustItem(api.ItemNotice, tc.other); it.Login {
				t.Errorf("another failure was marked as a login refusal: %q", it.Text)
			}
		})
	}
}

// failPrompt is what has each fake fail its turn for a reason other than a
// login.
func failPrompt(kind string) string {
	if kind == providers.OMP || kind == providers.Crush {
		return "err"
	}
	return "fail"
}

// TestAClaudeLoginRefusalReadsBackAsTheNotice: Claude Code keeps the message it
// refused a turn with in its transcript (measured on 2.1.334), so a chat read
// back after lich restarts draws it as the login notice, not as an answer.
func TestAClaudeLoginRefusalReadsBackAsTheNotice(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-1")
	r.writeClaudeTranscript("conv-1",
		`{"type":"user","message":{"content":"hi"},"timestamp":"2026-12-02T13:26:20Z"}`,
		`{"type":"assistant","message":{"id":"m1","model":"<synthetic>","content":[{"type":"text","text":"Not logged in · Please run /login"}]},"apiError":"no_credential","error":"authentication_failed","isApiErrorMessage":true}`,
	)
	if _, err := r.term.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: r.home, Kind: providers.Claude, Resume: "conv-1", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	if it, ok := r.item(api.ItemNotice, "Not logged in"); !ok || !it.Login {
		t.Errorf("the refusal read back as %+v, want a login notice", it)
	}
	if _, ok := r.item(api.ItemAgent, "Not logged in"); ok {
		t.Error("the refusal read back as an answer")
	}
}
