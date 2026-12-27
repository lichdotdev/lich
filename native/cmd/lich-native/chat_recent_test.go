package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

const recentLabel = "Reconnect the terminal after a sleep"

// recentChat is a chat with nothing in it, its backend holding one closed
// conversation.
func recentChat(t *testing.T, size image.Point) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := chatFramesIn(t, api.ViewChat, size, busySession())
	f.answers = map[string]any{api.ChatRecent.Name: []api.ChatRecentConversation{{Conversation: "conv-old", Label: recentLabel, ClosedAt: 1}}}
	u.model.projects[0].Sessions[0].ProviderSessionID = ""
	u.model.chat.history("s1", nil)
	r.settle(t)
	return u, r, f
}

// The list stands under the box without moving it, and leaves while something
// is typed.
func TestANewConversationOffersTheRecentOnes(t *testing.T) {
	u, r, _ := recentChat(t, rigWindow)
	r.waitFor(t, recentLabel)
	p := u.chats.pane("s1")
	with := p.start.top
	r.typed("a")
	r.settle(t)
	if r.shows(recentLabel) {
		t.Errorf("the list stands while something is typed:\n%s", r.drawn())
	}
	if p.start.top != with {
		t.Errorf("the box moved from %d to %d", with, p.start.top)
	}
	p.editor.SetText("")
	r.settle(t)
	if !r.shows(recentLabel) {
		t.Errorf("the list did not come back:\n%s", r.drawn())
	}
}

// Two clicks resume once.
func TestARecentConversationResumesOnce(t *testing.T) {
	_, r, f := recentChat(t, rigWindow)
	r.waitFor(t, recentLabel)
	// the click starts a read, which may land before the next frame
	at := r.at(t, recentLabel)
	for range 2 {
		r.queueClick(at)
		r.frame()
	}
	if body := f.waitCall(t, api.ChatResume.Name); !strings.Contains(body, `"conversation":"conv-old"`) {
		t.Errorf("resumed %s", body)
	}
	r.settle(t)
	if n := r.calls(f, api.ChatResume.Name); n != 1 {
		t.Errorf("resumed %d times", n)
	}
}

// One taken meanwhile is not opened twice.
func TestARecentConversationNoLongerListedIsNotResumed(t *testing.T) {
	_, r, f := recentChat(t, rigWindow)
	r.waitFor(t, recentLabel)
	at := r.at(t, recentLabel)
	f.mu.Lock()
	f.answers = map[string]any{api.ChatRecent.Name: []api.ChatRecentConversation{}}
	f.mu.Unlock()
	r.queueClick(at)
	r.until(t, "the list read again", func() bool { r.frame(); return !r.shows(recentLabel) })
	if n := r.calls(f, api.ChatResume.Name); n != 0 {
		t.Errorf("resumed %d times", n)
	}
}

// Tab reaches it from the box and Enter opens it; until then the box keeps
// the keyboard.
func TestARecentConversationOpensByKeyboard(t *testing.T) {
	u, r, f := recentChat(t, rigWindow)
	r.waitFor(t, recentLabel)
	p := u.chats.pane("s1")
	r.press(key.NameDownArrow)
	r.press(key.NameReturn)
	if n := r.calls(f, api.ChatResume.Name); n != 0 || !r.router.Source().Focused(&p.editor) {
		t.Fatalf("arrows and Enter left the box: %d resumes", n)
	}
	r.press(key.NameTab)
	r.frames(2)
	if !p.recent.focused(r.router.Source()) {
		t.Fatalf("Tab did not reach the list:\n%s", r.drawn())
	}
	r.press(key.NameReturn)
	f.waitCall(t, api.ChatResume.Name)
}

// A low pane drops the list before anything else, and a session another one
// opened has none.
func TestTheRecentListGoesFirstWhereThereIsNoRoom(t *testing.T) {
	low, r, _ := recentChat(t, image.Pt(rigWindow.X, 420))
	r.frameUntil(t, "the list read", func() bool { return len(low.chats.pane("s1").recent.shown()) > 0 })
	r.settle(t)
	if r.shows(recentLabel) {
		t.Errorf("a low pane draws the list:\n%s", r.drawn())
	}
	u, r2, f := chatFrames(t, api.ViewChat)
	s := &u.model.projects[0].Sessions[0]
	s.ProviderSessionID, s.OriginSessionID = "", "parent"
	u.model.chat.history("s1", []backend.ChatItem{})
	r2.settle(t)
	if n := r2.calls(f, api.ChatRecent.Name); n != 0 {
		t.Errorf("a session opened by another asked for recent conversations")
	}
}
