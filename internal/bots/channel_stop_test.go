package bots

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A turn the person stopped leaves how long it ran and none of its words: they
// are half a sentence, and an @ in them would wake a member. A chat ends such a
// turn as any other, a terminal as interrupted.
func TestAStoppedTurnPostsOnlyTheWorkedLine(t *testing.T) {
	kinds := []string{providers.Claude, providers.Codex, providers.Antigravity, providers.OpenCode, providers.OMP, providers.Cursor, providers.Kiro}
	for _, kind := range kinds {
		for _, end := range []struct {
			name, state string
			chat        bool
		}{
			{"chat", stateDone, true},
			{"terminal", stateInterrupted, false},
		} {
			t.Run(kind+"/"+end.name, func(t *testing.T) {
				r := newChannelRigOf(t, kind, "ada", "linus")
				c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: "ada", Members: []string{"ada", "linus"}})
				if err != nil {
					t.Fatal(err)
				}
				r.post(t, c, "@ada status?")
				seat := r.wokeWith(t, c, "ada", "status?")
				r.f.mu.Lock()
				r.f.stoppedTurns[seat] = end.chat
				r.f.mu.Unlock()
				r.turn(seat, "All green, @linus please", end.state)

				th := r.thread(t, c)
				if len(th) != 2 || th[1].Kind != api.MessageWorked || th[1].Author != "ada" {
					t.Fatalf("thread = %+v, want the worked line alone", th)
				}
				if r.holds(c, "ada") {
					t.Error("ada's slot was not freed")
				}
				// The round of the person's message goes on to linus, as after
				// any silent turn, with none of the stopped words.
				next := r.wokeWith(t, c, "linus", "status?")
				for _, sent := range r.f.sent(next) {
					if strings.Contains(sent, "All green") {
						t.Errorf("linus was handed the stopped words:\n%s", sent)
					}
				}
			})
		}
	}
}
