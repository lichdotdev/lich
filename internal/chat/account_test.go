//go:build !windows

package chat

import (
	"os"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// The plan gauge reads the account a session spends off its process
// (terminal.SessionAccount), and a chat has no PTY to read it from. Over every
// provider with a plan to read that draws a chat.
func TestAChatAnswersWhichAccountItSpends(t *testing.T) {
	cases := map[string]func(*testing.T) *rig{
		providers.Claude:      func(t *testing.T) *rig { return newChat(t, providers.Claude) },
		providers.Codex:       newCodexChat,
		providers.OpenCode:    func(t *testing.T) *rig { return newChat(t, providers.OpenCode) },
		providers.Antigravity: func(t *testing.T) *rig { return newChat(t, providers.Antigravity) },
		providers.Cursor:      func(t *testing.T) *rig { return newChat(t, providers.Cursor) },
	}
	for kind, open := range cases {
		t.Run(kind, func(t *testing.T) {
			r := open(t)

			env, read := r.term.SessionAccount("s1")

			// The variable the rig hands its providers and lich's own
			// environment lacks: the machine's login is never the answer.
			if !read || env[fakeEnv] != "1" || os.Getenv(fakeEnv) != "" {
				t.Fatalf("read = %v, %s = %q, want the chat process's own environment", read, fakeEnv, env[fakeEnv])
			}

			if _, err := r.term.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatal(err)
			}
			r.svc.Shutdown()
			if env, read := r.term.SessionAccount("s1"); read || env != nil {
				t.Errorf("stopped chat: read = %v, env = %v, want nothing", read, env)
			}
		})
	}
}
