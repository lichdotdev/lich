//go:build !windows

package chat

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// TestTurnEditsAreTheLastTurnsAlone: every provider's chat hands back the
// edits of the turn that just ended, and none of an earlier one.
func TestTurnEditsAreTheLastTurnsAlone(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			// Codex's "tool" turn declines its patch.
			editing := "tool"
			if kind == providers.Codex {
				editing = "patch"
			}
			r.prompt(editing)
			r.turnEnd(0)
			dir, edits := r.svc.TurnEdits("s1")
			if dir == "" || len(edits) == 0 || !strings.Contains(edits[0].Diff, "a.txt") {
				t.Fatalf("TurnEdits = %q, %+v, want the edit of a.txt", dir, edits)
			}
			r.prompt("hi")
			r.turnEnd(1)
			if _, edits := r.svc.TurnEdits("s1"); len(edits) != 0 {
				t.Errorf("TurnEdits after a turn with no edit = %+v", edits)
			}
		})
	}
}
