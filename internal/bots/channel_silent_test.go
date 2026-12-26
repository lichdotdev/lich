package bots

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

func oneEdit(*rig, string) []api.ChatToolCall {
	return []api.ChatToolCall{edit("a.go", "@@ -1 +1 @@\n-x\n+y\n")}
}

// A turn that ends with no message keeps the files it changed, stopped or not:
// one that failed or was cut by a limit ends as a done that said nothing.
func TestTurnWithoutAMessageKeepsItsFiles(t *testing.T) {
	for _, kind := range providerKinds() {
		for name, end := range map[string]string{"stopped": stateInterrupted, "failed or cut": stateDone} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				r, c, _, worked := workedTurn(t, kind, "", end, oneEdit)
				if worked == nil || len(worked.Changes) != 1 || worked.Changes[0].Path != "a.go" {
					t.Fatalf("worked = %+v, want a line with a.go", worked)
				}
				th := r.thread(t, c)
				if len(th) != 2 {
					t.Errorf("thread = %+v, want no message of the member's", th)
				}
			})
		}
	}
}

func TestTurnWithoutAMessageOrFilesHasNoLine(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			_, _, _, worked := workedTurn(t, kind, "", stateDone, func(*rig, string) []api.ChatToolCall { return nil })
			if worked != nil {
				t.Errorf("worked = %+v, want none", worked)
			}
		})
	}
}

// Staying silent is how a member passes on a message, edits or not.
func TestQuietTurnThatEditedPostsNothing(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			_, _, _, worked := workedTurn(t, kind, "Not for me.\n"+api.QuietMarker, stateDone, oneEdit)
			if worked != nil {
				t.Errorf("worked = %+v, want none", worked)
			}
		})
	}
}
