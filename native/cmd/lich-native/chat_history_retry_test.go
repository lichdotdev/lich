package main

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// countCalls is how many calls to method f has taken.
func (f *chatBackend) countCalls(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if m, _, _ := strings.Cut(c, " "); m == method {
			n++
		}
	}
	return n
}

// readSettled frames the chat and waits out any history read it started.
func readSettled(t *testing.T, u *window, r *frameRig) {
	t.Helper()
	r.frame()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		u.model.chat.mu.Lock()
		_, reading := u.model.chat.loading["s1"]
		u.model.chat.mu.Unlock()
		if !reading {
			return
		}
	}
	t.Fatal("the history read never ended")
}

// A chat whose history cannot be read (its provider's CLI is missing) was
// asked again every frame, each failure redrawing it: about ten reads a second
// for as long as it showed. It is asked once, and again only when something
// about the session changes.
func TestAFailedHistoryIsNotReadAgainEachFrame(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "opencode"} {
		t.Run(kind, func(t *testing.T) {
			u, r, f := chatFrames(t, api.ViewChat)
			u.model.client = u.client
			u.model.projects[0].Sessions[0].Kind = kind
			u.model.chat.kinds = []string{kind}
			f.fails = map[string]bool{api.ChatHistory.Name: true}
			for range 20 {
				readSettled(t, u, r)
			}
			if n := f.countCalls(api.ChatHistory.Name); n != 1 {
				t.Fatalf("read the history %d times over 20 frames, want once", n)
			}
			u.model.chatEvent(t.Context(), chatEventOf(t, api.ChatItemEvent, api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "1", Text: "hi"}}))
			for range 5 {
				readSettled(t, u, r)
			}
			if n := f.countCalls(api.ChatHistory.Name); n != 2 {
				t.Errorf("read the history %d times, want once more after an item was heard", n)
			}
		})
	}
}

// A failed read is asked again once the session's status moves (it restarted)
// or its server attaches anew, never on its own.
func TestAFailedHistoryIsReadAgainOnARealChange(t *testing.T) {
	remote := backend.Key("srv", "s2")
	var s chatStore
	for _, id := range []string{"s1", remote} {
		if !s.beginLoad(id) {
			t.Fatalf("beginLoad refused %s", id)
		}
		s.failLoad(id)
		if s.beginLoad(id) {
			t.Fatalf("beginLoad claimed %s's failed read again on its own", id)
		}
	}
	s.retry("s1")
	if !s.beginLoad("s1") {
		t.Error("beginLoad refused a read retried")
	}
	s.forgetKinds("srv")
	if !s.beginLoad(remote) {
		t.Error("beginLoad refused a read on a server forgotten")
	}
}
