//go:build !windows

package chat

import (
	"testing"
	"time"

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

// TestRunningListsTheTurnsInFlight: a window that missed a turn's start or end
// reads where each chat stands from Running.
func TestRunningListsTheTurnsInFlight(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OpenCode} {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			ids := func() []string {
				got, err := r.svc.Running(t.Context(), api.None{})
				if err != nil {
					t.Fatalf("Running: %v", err)
				}
				return got
			}
			if got := ids(); len(got) != 0 {
				t.Fatalf("before a turn: %v", got)
			}
			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			if got := ids(); len(got) != 1 || got[0] != "s1" {
				t.Errorf("mid-turn: %v, want [s1]", got)
			}
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			r.turnEnd(0)
			if got := ids(); len(got) != 0 {
				t.Errorf("after the turn: %v", got)
			}
		})
	}
}

// TestToolStartedNeverReportsBusyAfterTheEnd forces the turn's end between
// toolStarted's check and its report: the card must end done, not busy.
func TestToolStartedNeverReportsBusyAfterTheEnd(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OpenCode} {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			c := r.svc.running("s1")
			ended := make(chan struct{})
			c.afterToolCheck = func() {
				go func() {
					c.endTurn(stopEndTurn)
					close(ended)
				}()
				// Without the lock the end lands here; with it, it waits.
				select {
				case <-ended:
				case <-time.After(100 * time.Millisecond):
				}
			}
			c.toolStarted("Bash", "ls")
			<-ended
			if got := r.term.Status("s1").State; got != stateDone {
				t.Errorf("card state = %q, want done", got)
			}
		})
	}
}
