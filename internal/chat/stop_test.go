//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// internal/bots reads this at a seat's turn end, which is a done either way:
// it posts none of a stopped turn's words.
func TestAStoppedTurnSaysSoAtItsEnd(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			ends := make(chan bool, 4)
			r.term.SetSessionState(func(id, state string) {
				if state == stateDone {
					ends <- r.term.TurnWasStopped(id)
				}
			})
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			r.turnEnd(0)
			if !<-ends {
				t.Error("the stopped turn did not say it was")
			}
			r.prompt("hi")
			r.turnEnd(1)
			if <-ends {
				t.Error("the next turn still says it was stopped")
			}
		})
	}
}
