//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// TestAnswerThatEndsTheTurnLeavesNoneOpen: an agent can end its turn before
// the answer's send returns, and the turn it ended stays ended, or the next
// message is refused as busy.
func TestAnswerThatEndsTheTurnLeavesNoneOpen(t *testing.T) {
	answers := map[string]func(c *chatSession, end func()){
		"question": func(c *chatSession, end func()) {
			c.question("q", api.ChatQuestion{Questions: []api.ChatAsk{{Text: "which?"}}}, func(api.ChatQReplied) error { end(); return nil })
			_ = c.reply("q", api.ChatQReplied{Declined: true})
		},
		"declined questions": func(c *chatSession, end func()) {
			c.question("q", api.ChatQuestion{Questions: []api.ChatAsk{{Text: "which?"}}}, func(api.ChatQReplied) error { end(); return nil })
			c.declineQuestions()
		},
		"permission": func(c *chatSession, end func()) {
			c.ask("p", api.ChatToolCall{}, permission{
				options: []api.ChatPermitOption{{ID: "once", Kind: "allow_once"}},
				reply:   func(api.ChatPermitOption) error { end(); return nil },
				dismiss: func() {},
			})
			_ = c.answer("p", "once")
		},
	}
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OMP} {
		for name, answer := range answers {
			t.Run(kind+"/"+name, func(t *testing.T) {
				r := newRig(t, kind)
				if err := r.setView(api.ViewChat); err != nil {
					t.Fatalf("SetView: %v", err)
				}
				c := r.svc.running("s1")
				if err := c.beginTurn(); err != nil {
					t.Fatalf("beginTurn: %v", err)
				}
				answer(c, func() { c.endTurn(stopEndTurn) })
				if r.svc.term.TurnOpen("s1") {
					t.Error("the turn the agent ended is still open")
				}
			})
		}
	}
}
