//go:build !windows

package chat

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// subagents is the last subagents event the window was sent, waiting for one
// that cond holds.
func (r *rig) subagents(what string, cond func([]api.ChatSubagent) bool) []api.ChatSubagent {
	r.t.Helper()
	var got []api.ChatSubagent
	r.eventually(what, func() bool {
		for _, e := range slices.Backward(r.snapshot()) {
			if u, ok := e.data.(api.ChatSubagentsUpdate); ok && e.name == api.ChatSubagentsEvent.Name {
				got = u.Subagents
				return cond(got)
			}
		}
		return false
	})
	return got
}

func TestClaudeSubagentsReachTheWindowAndGoWithTheProcess(t *testing.T) {
	r := newChat(t, providers.Claude)
	r.prompt("subagents")
	r.turnEnd(0)
	r.subagents("both subagents ended", func(s []api.ChatSubagent) bool {
		return len(s) == 2 && s[0].State == api.SubagentCompleted && s[1].State == api.SubagentCompleted
	})
	listed, err := r.svc.Subagents(t.Context(), api.SessionIDOptions{ID: "s1"})
	if err != nil || len(listed) != 2 || listed[0].Type != "Explore" {
		t.Fatalf("Subagents = %+v, %v", listed, err)
	}
	if err := r.setView(api.ViewTerminal); err != nil {
		t.Fatalf("to terminal: %v", err)
	}
	r.subagents("the subagents gone with the process", func(s []api.ChatSubagent) bool { return len(s) == 0 })
}
