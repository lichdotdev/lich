//go:build !windows

package chat

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// fakeHoldOpenEnv names a file the fake waits for before it answers the
// handshake's initialize, the way a CLI slow to start would.
const fakeHoldOpenEnv = "LICH_CHAT_FAKE_HOLD_OPEN"

func holdOpen() {
	path := os.Getenv(fakeHoldOpenEnv)
	if path == "" {
		return
	}
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// heldRig is a rig whose session s1 is drawn as a chat on conversation conv,
// its process not started, and whose fake holds the handshake until release.
func heldRig(t *testing.T, kind, conv string) (r *rig, release func()) {
	t.Helper()
	gate := filepath.Join(t.TempDir(), "open")
	t.Setenv(fakeHoldOpenEnv, gate)
	r = newRig(t, kind)
	_ = r.db.SetProviderSession("s1", conv)
	if err := r.db.SetSessionView("s1", api.ViewChat); err != nil {
		t.Fatalf("SetSessionView: %v", err)
	}
	return r, func() { _ = os.WriteFile(gate, nil, 0o600) }
}

// TestHistoryShowsTheTranscriptBeforeTheHandshake: a Claude Code chat nobody
// opened since launch shows the transcript lich reads itself while the agent
// still starts, and a message written meanwhile waits for the conversation
// to open. Codex and ACP replay the conversation in the handshake, so their
// History waits it out.
func TestHistoryShowsTheTranscriptBeforeTheHandshake(t *testing.T) {
	for _, tc := range []struct {
		kind, conv string
		early      bool
	}{
		{providers.Claude, "conv-1", true},
		{providers.Codex, "codex-conv", false},
		{providers.OMP, "omp-conv", false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r, release := heldRig(t, tc.kind, tc.conv)
			if tc.kind == providers.Claude {
				r.writeClaudeTranscript(tc.conv,
					`{"type":"user","message":{"content":"q1"}}`,
					`{"type":"assistant","message":{"id":"h1","model":"claude-opus-5-5","content":[{"type":"text","text":"from the transcript"}]}}`,
				)
			}
			history := make(chan []api.ChatItem, 1)
			go func() {
				items, err := r.svc.History(t.Context(), api.SessionIDOptions{ID: "s1"})
				if err != nil {
					t.Errorf("History: %v", err)
				}
				history <- items
			}()
			prompted := make(chan error, 1)
			if tc.early {
				items := waitFor(t, history, "History before the handshake")
				if !holds(items, "from the transcript") {
					t.Errorf("History = %+v, want the transcript", items)
				}
				r.eventually("the chat to run", func() bool { return r.svc.running("s1") != nil })
				go func() {
					_, err := r.svc.Prompt(t.Context(), api.ChatPromptOptions{ID: "s1", Text: "hi"})
					prompted <- err
				}()
			}
			select {
			case <-history:
				t.Fatal("History answered before the handshake ended")
			case err := <-prompted:
				t.Fatalf("Prompt answered before the handshake ended: %v", err)
			case <-time.After(200 * time.Millisecond):
			}
			release()
			if tc.early {
				if err := waitFor(t, prompted, "Prompt"); err != nil {
					t.Fatalf("Prompt: %v", err)
				}
				r.turnEnd(0)
				r.eventually("the transcript's model named", func() bool { return r.renamed("from the transcript", "Opus 5.5") })
				return
			}
			waitFor(t, history, "History after the handshake")
		})
	}
}

// TestHistoryTellsAFailedHandshake: when the agent that History started
// behind a transcript fails to open, the chat says so and the next message
// starts it again.
func TestHistoryTellsAFailedHandshake(t *testing.T) {
	r, release := heldRig(t, providers.Claude, "conv-1")
	r.writeClaudeTranscript("conv-1", `{"type":"user","message":{"content":"q1"}}`)
	if _, err := r.svc.History(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		t.Fatalf("History: %v", err)
	}
	c := r.svc.running("s1")
	c.proc.Close()
	r.eventually("the failure notice", func() bool { return r.sent(api.ItemNotice, "did not start its chat") })
	r.eventually("the chat to stop", func() bool { return r.svc.running("s1") == nil })
	release()
	if _, err := r.svc.Prompt(t.Context(), api.ChatPromptOptions{ID: "s1", Text: "hi"}); err != nil {
		t.Fatalf("Prompt after the failure: %v", err)
	}
	r.turnEnd(0)
}

func waitFor[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
	var zero T
	return zero
}

// renamed reports whether the window was sent the item holding text named by
// model.
func (r *rig) renamed(text, model string) bool {
	for _, e := range r.snapshot() {
		if u, ok := e.data.(api.ChatItemUpdate); ok && u.Item.Text == text && u.Item.Model == model {
			return true
		}
	}
	return false
}

func holds(items []api.ChatItem, text string) bool {
	for _, it := range items {
		if it.Text == text {
			return true
		}
	}
	return false
}
