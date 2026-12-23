//go:build !windows

package chat

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/terminal"
)

// Every provider with a chat says at the turn's end how it failed, by the time
// its `done` is reported: a routine reads it there.
func TestATurnsFaultIsKnownAtItsEnd(t *testing.T) {
	login := map[string]string{providers.Claude: "Not logged in", providers.Codex: "401 Unauthorized"}
	other := map[string]string{providers.Claude: "API Error: 401", providers.Codex: "The model is not supported"}
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			ends := make(chan terminal.TurnFault, 1)
			r.term.SetSessionState(func(id, state string) {
				if state == stateDone {
					fault, _ := r.term.TurnFault(id)
					ends <- fault
				}
			})
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			loginSays, otherSays := login[kind], other[kind]
			fail := "fail"
			if loginSays == "" {
				loginSays, otherSays, fail = "Authentication required", "Model access is disabled", "err"
			}
			for i, tc := range []struct {
				prompt, says string
				login        bool
			}{
				{"noauth", loginSays, true},
				{fail, otherSays, false},
				{"hi", "", false},
			} {
				r.prompt(tc.prompt)
				got := <-ends
				r.turnEnd(i)
				if got.Failed != (tc.says != "") || !strings.Contains(got.Reason, tc.says) || (tc.says == "") != (got.Reason == "") || got.Login != tc.login || got.Cut {
					t.Errorf("fault of %q = %+v", tc.prompt, got)
				}
			}
			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			r.svc.Shutdown()
			if got := <-ends; !got.Cut {
				t.Errorf("fault of a turn lich quit under = %+v, want it cut", got)
			}
		})
	}
}

// A turn's end is told while its chat is still there, though lich quits under
// the telling: an ACP turn ends off the goroutine that sees the process die, and
// a chat forgotten by then would answer that nothing went wrong.
func TestAChatOutlivesTheTellingOfItsTurnsEnd(t *testing.T) {
	const quitTime = 300 * time.Millisecond
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			ends := make(chan terminal.TurnFault, 1)
			var quit sync.WaitGroup
			r.term.SetSessionState(func(id, state string) {
				if state != stateDone {
					return
				}
				quit.Go(r.svc.Shutdown)
				for deadline := time.Now().Add(quitTime); r.svc.running(id) != nil && time.Now().Before(deadline); {
					time.Sleep(time.Millisecond)
				}
				fault, _ := r.term.TurnFault(id)
				ends <- fault
			})
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("noauth")
			if got := <-ends; !got.Login {
				t.Errorf("fault = %+v, want the missing login", got)
			}
			quit.Wait()
		})
	}
}

// A turn the person stopped did not fail.
func TestAStoppedTurnHasNoFault(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			r.turnEnd(0)
			if got, _ := r.term.TurnFault("s1"); got != (terminal.TurnFault{}) {
				t.Errorf("fault = %+v, want none", got)
			}
		})
	}
}
