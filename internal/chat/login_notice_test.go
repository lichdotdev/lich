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
	if kind == providers.OMP {
		return "err"
	}
	return "fail"
}
