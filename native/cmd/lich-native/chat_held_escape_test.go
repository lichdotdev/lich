package main

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// countEscapes draws r as the window's frame does around its overlays.
func countEscapes(r *frameRig) {
	r.theme.Overlays = &ui.OverlayCount{}
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		th.Overlays.Frame()
		th.Overlays.TakeHeldEscape(gtx)
		draw(gtx, th)
		th.Overlays.Settle(gtx)
	}
}

// A held Escape does one thing in a chat with a turn running: it shuts what
// stands over the box, or answers what waits, or stops the turn, and no repeat
// reaches what was under that.
func TestAHeldEscapeDoesOneThingInAChat(t *testing.T) {
	running := func(u *window) { u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true}) }
	// The card goes once answered, as the backend's next items say, leaving the
	// box under it.
	var u *window
	answered := func() {
		u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "set it up"}})
	}
	cases := map[string]struct {
		// up draws the case and reports whether what Escape shuts is showing.
		up func(t *testing.T) (*frameRig, *chatBackend, func() bool)
		// acts is how many answers and cancels the held Escape itself makes.
		acts int
		// then is what the chat does while the key is still down.
		then func()
	}{
		"slash list": {up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			u, r, f, p := slashFrames(t)
			running(u)
			countEscapes(r)
			typeIn(r, p, "/re")
			return r, f, func() bool { return r.shows("/review") }
		}},
		"@ list": {up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			r, f, p := mentionSentFrames(t, true)
			countEscapes(r)
			typeIn(r, p, "@ap")
			return r, f, func() bool { return r.shows("app.go") }
		}},
		"# list": {up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			u, r, f, p := mentionFrames(t)
			f.mu.Lock()
			f.answers[api.ProjectReferences.Name] = []api.Ref{{Number: 812, State: api.RefOpen, Title: "Hover shows nothing"}}
			f.mu.Unlock()
			running(u)
			countEscapes(r)
			typeIn(r, p, "look at #")
			r.until(t, "the issues", func() bool { return r.shows("Hover shows nothing") })
			return r, f, func() bool { return r.shows("Hover shows nothing") }
		}},
		"message search": {up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			r, f, p := mentionSentFrames(t, true)
			countEscapes(r)
			r.pressWith("R", key.ModCtrl)
			r.frame()
			return r, f, func() bool { return p.search.open }
		}},
		// The chip is disabled while a turn works, as under a message on hold.
		"model picker": {then: func() { running(u) }, up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			w, r, f := openPicker(t, manyModels())
			u = w
			countEscapes(r)
			r.frames(3)
			return r, f, u.chats.pane("s1").picker.panel.Opened
		}},
		"permission card": {acts: 1, then: answered, up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			w, r, f := permissionFrames(t)
			u = w
			countEscapes(r)
			r.frame()
			return r, f, nil
		}},
		"question card": {acts: 1, then: answered, up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			w, r, f := questionFrames(t, nil, askFruit)
			u = w
			running(u)
			countEscapes(r)
			r.settle(t)
			return r, f, nil
		}},
		"question field": {acts: 1, then: answered, up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			w, r, f := questionFrames(t, nil, askFruit)
			u = w
			running(u)
			countEscapes(r)
			r.settle(t)
			r.click(t, r.at(t, i18n.T("chat.question.write")))
			r.frame()
			return r, f, nil
		}},
		"rewind strip": {up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			u, r, f, p := rewindFrames(t, rewindTwoFiles)
			countEscapes(r)
			openStrip(t, r, p, rewindSecond)
			running(u)
			r.frame()
			return r, f, func() bool { return p.rewind != nil }
		}},
		// No turn runs under a message on hold; one the agent starts by itself
		// while the key is down must not be stopped.
		"message on hold": {then: func() { running(u) }, up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			w, r, f, p := holdFrames(t, "rename the flag")
			u = w
			countEscapes(r)
			r.frame()
			return r, f, func() bool { return p.editor.Text() == "" }
		}},
		"tools panel": {up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			u, r, f, p := toolsFrames(t, "/mcp")
			running(u)
			countEscapes(r)
			r.frame()
			return r, f, p.tools.opened
		}},
		"the turn itself": {acts: 1, up: func(t *testing.T) (*frameRig, *chatBackend, func() bool) {
			u, r, f := chatFrames(t, api.ViewChat)
			running(u)
			countEscapes(r)
			r.frame()
			return r, f, nil
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r, f, showing := tc.up(t)
			acted := func() int {
				time.Sleep(60 * time.Millisecond)
				return f.callsOf(api.ChatCancel.Name) + f.callsOf(api.ChatAnswer.Name) + f.callsOf(api.ChatReply.Name)
			}
			if showing != nil && !showing() {
				t.Fatalf("nothing to shut:\n%s", r.drawn())
			}
			for i := range 3 {
				r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
				r.frame()
				r.frame()
				if i == 0 && tc.then != nil {
					acted()
					tc.then()
					r.frames(2)
				}
			}
			if got := acted(); got != tc.acts {
				t.Errorf("held Escape made %d answers and cancels, want %d", got, tc.acts)
			}
			if showing != nil && showing() {
				t.Errorf("held Escape left it up:\n%s", r.drawn())
			}
		})
	}
}
