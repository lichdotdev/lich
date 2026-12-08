//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// TestCancelClearsABusyCardWithNoTurn: a card that reads busy while its chat
// runs no turn (a busy report that landed after the turn's end) offers Stop,
// and Stop has to clear it instead of failing with "no turn is running".
func TestCancelClearsABusyCardWithNoTurn(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OpenCode} {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			r.prompt("hi")
			r.turnEnd(0)
			r.term.ReportChatState("s1", stateBusy, "", "")
			if got := r.term.Status("s1").State; got != stateBusy {
				t.Fatalf("setup: card state = %q, want busy", got)
			}
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			if got := r.term.Status("s1").State; got != stateDone {
				t.Errorf("card state = %q, want done", got)
			}
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err == nil {
				t.Error("Cancel on an idle card succeeded, want errNoTurn")
			}
		})
	}
}
