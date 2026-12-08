//go:build !windows

package chat

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// Resume opens the chat again on the conversation the person named, on each
// of the chat's three paths.
func TestResumeOpensTheNamedConversation(t *testing.T) {
	for _, tc := range []struct {
		kind, conv string
		write      func(r *rig, id string)
	}{
		{providers.Claude, "claude-conv", func(r *rig, id string) {
			r.writeClaudeTranscript(id, `{"type":"user","message":{"content":"earlier question"}}`)
		}},
		{providers.Codex, "codex-conv", (*rig).writeCodexRollout},
		{providers.OMP, "omp-conv", (*rig).writeOMPSession},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r := newChat(t, tc.kind)
			tc.write(r, tc.conv)
			first := r.svc.running("s1")

			if _, err := r.svc.Resume(t.Context(), api.ChatResumeOptions{ID: "s1", Conversation: tc.conv}); err != nil {
				t.Fatalf("Resume: %v", err)
			}
			if next := r.svc.running("s1"); next == nil || next == first {
				t.Fatal("the chat was not opened again")
			}
			if conv, _ := r.db.ProviderSession("s1"); conv != tc.conv {
				t.Errorf("bound conversation = %q, want %q", conv, tc.conv)
			}
			if !strings.Contains(r.fakeLog(), tc.conv) {
				t.Errorf("the provider was never asked for %s: %q", tc.conv, r.fakeLog())
			}
			if _, lost := r.item(api.ItemNotice, "did not come back"); lost {
				t.Error("the resume lost the conversation")
			}
		})
	}
}

// A conversation the provider does not have, or an id that is a path or a
// flag, is refused, and the chat keeps the one it had.
func TestResumeRefusesAnUnknownConversation(t *testing.T) {
	r := newChat(t, providers.Claude)
	r.writeClaudeTranscript("real", `{"type":"user","message":{"content":"hi"}}`)
	first := r.svc.running("s1")
	for _, conv := range []string{"nowhere", "", "../real", `x\real`, "--help", ".."} {
		if _, err := r.svc.Resume(t.Context(), api.ChatResumeOptions{ID: "s1", Conversation: conv}); err == nil {
			t.Errorf("Resume took %q", conv)
		}
	}
	if r.svc.running("s1") != first {
		t.Error("a refused resume restarted the chat")
	}
}
