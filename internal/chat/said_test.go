// The rig lives in the Unix-only suite (rig_test.go), so this rides the same tag.
//go:build !windows

package chat

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

func (r *rig) said() string {
	r.t.Helper()
	got, err := r.term.LastTurnSaid(r.t.Context(), api.SessionIDOptions{ID: "s1"})
	if err != nil {
		r.t.Fatalf("LastTurnSaid: %v", err)
	}
	return got.Text
}

// A chat answers from what it holds: the turn's own answer, still there once
// its process is gone, and nothing for a turn that wrote none, never an older
// turn's words off the file.
func TestLastTurnSaidOfAChatIsItsLastTurnsAnswer(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			r.prompt("hi")
			r.turnEnd(0)
			answer := r.svc.LastAnswer("s1")
			if answer == "" || r.said() != answer {
				t.Fatalf("LastTurnSaid = %q, want the answer %q", r.said(), answer)
			}
			r.svc.End("s1")
			if got := r.said(); got != answer {
				t.Errorf("with the chat stopped, LastTurnSaid = %q, want %q", got, answer)
			}

			r.prompt("mute")
			r.eventually("the fake reading the message", func() bool { return strings.Contains(r.fakeLog(), "mute") })
			r.cancel()
			r.turnEnd(1)
			r.writeClaudeTranscript("older", `{"type":"assistant","message":{"content":[{"type":"text","text":"an older turn"}]}}`)
			if err := r.db.SetProviderSession("s1", "older"); err != nil {
				t.Fatal(err)
			}
			if got := r.said(); got != "" {
				t.Errorf("after a turn with no answer, LastTurnSaid = %q", got)
			}
		})
	}
}

// After a restart the chat holds nothing yet, and only the file has the words.
func TestLastTurnSaidOfAChatAfterARestartReadsTheFile(t *testing.T) {
	r := newChat(t, providers.Claude)
	r.writeClaudeTranscript("before", `{"type":"assistant","message":{"content":[{"type":"text","text":"from before"}]}}`)
	if err := r.db.SetProviderSession("s1", "before"); err != nil {
		t.Fatal(err)
	}
	if got := r.said(); got != "from before" {
		t.Errorf("LastTurnSaid = %q", got)
	}
}
