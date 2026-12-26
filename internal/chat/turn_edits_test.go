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

// TestAStoppedTurnKeepsOnlyTheEditsThatFinished: an edit the Stop caught part
// way changed nothing lich can show.
func TestAStoppedTurnKeepsOnlyTheEditsThatFinished(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("half-edit")
			r.eventually("the turn under way", func() bool { _, ok := r.item(api.ItemAgent, "counting"); return ok })
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			r.turnEnd(0)
			_, edits := r.svc.TurnEdits("s1")
			if len(edits) != 1 || !strings.Contains(edits[0].Diff, "a.txt") {
				t.Fatalf("TurnEdits = %+v, want the edit of a.txt alone", edits)
			}
			if !r.svc.TurnWasStopped("s1") {
				t.Error("the turn was not taken as stopped")
			}
		})
	}
}
