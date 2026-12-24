package main

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

func outputItem(id string, t backend.ChatToolCall) backend.ChatItem {
	return backend.ChatItem{ID: id, Kind: api.ItemTool, Turn: 1, Tool: &t}
}

// callFrames is session s1 after a turn holding one call, its work unfolded so
// the call's row stands in view, before messages ahead of it.
func callFrames(t *testing.T, call backend.ChatToolCall, before int) (*window, *frameRig) {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	turn := before + 1
	it := outputItem("k1", call)
	it.Turn = turn
	items := append(userTurns(before), backend.ChatItem{ID: "u", Kind: api.ItemUser, Turn: turn, Text: "go"}, it)
	u.model.chat.history("s1", items)
	p := u.chats.pane("s1")
	p.fold("done:"+strconv.Itoa(turn)).open, p.refold = true, true
	r.settle(t)
	return u, r
}

func numbered(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %02d", i+1)
	}
	return strings.Join(lines, "\n")
}

func TestAClickOpensACallsOutputAndASecondShutsIt(t *testing.T) {
	_, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: api.ToolDone, Output: "all built"}, 0)
	if r.shows("all built") {
		t.Fatalf("the output shows before a click:\n%s", r.drawn())
	}
	r.clickLabel(t, "make")
	r.settle(t)
	writeShot(t, r, "call-open.png")
	if !r.shows("all built") {
		t.Fatalf("the click opened nothing:\n%s", r.drawn())
	}
	r.clickLabel(t, "make")
	r.settle(t)
	if r.shows("all built") {
		t.Errorf("the second click left it open:\n%s", r.drawn())
	}
}

// A row that opens takes the keyboard, the box leaving it there, and Enter
// and Space open it.
func TestTheKeyboardOpensACallsOutput(t *testing.T) {
	for _, name := range []key.Name{key.NameReturn, key.NameSpace} {
		u, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: api.ToolDone, Output: "all built"}, 0)
		click := &u.chats.pane("s1").fold("call:k1").click
		r.router.Source().Execute(key.FocusCmd{Tag: &click.Clickable})
		r.frame()
		r.press(name)
		r.settle(t)
		if !r.shows("all built") {
			t.Errorf("%s opened nothing:\n%s", name, r.drawn())
		}
	}
}

// A provider that reports no output leaves a row that does not open, failed or
// not.
func TestACallWithNoOutputDoesNotOpen(t *testing.T) {
	for _, state := range []string{api.ToolDone, api.ToolFailed, api.ToolRunning} {
		u, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: state}, 0)
		r.clickLabel(t, "make")
		if f := u.chats.pane("s1").fold("call:k1"); !f.turned.IsZero() {
			t.Errorf("%s: a row with nothing under it opened:\n%s", state, r.drawn())
		}
	}
}

// A failed call stands its last lines under it, where the error is, the rest
// a click away.
func TestAFailedCallShowsItsLastLines(t *testing.T) {
	_, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: api.ToolFailed, Output: numbered(12)}, 0)
	writeShot(t, r, "call-failed.png")
	more := i18n.T("chat.view.shellMore", i18n.Args{"count": 4})
	if !r.showsAll(i18n.T("chat.view.call.failed"), "line 05", "line 12", more) || r.shows("line 04") {
		t.Fatalf("want the last 8 lines over %q:\n%s", more, r.drawn())
	}
	r.clickLabel(t, more)
	r.settle(t)
	if !r.shows("line 01") {
		t.Errorf("Show more left the start out:\n%s", r.drawn())
	}
	r.clickLabel(t, "make")
	r.settle(t)
	if r.shows("line 12") {
		t.Errorf("a click did not shut it:\n%s", r.drawn())
	}
}

// Where the middle of an output was not kept, a line says so between its two
// ends, and the copy button takes what is shown.
func TestACutOutputSaysItsMiddleIsGoneAndCopiesWhatItShows(t *testing.T) {
	_, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: api.ToolDone, Output: "first\nsecond", OutputEnd: "last"}, 0)
	r.clickLabel(t, "make")
	r.settle(t)
	note := i18n.T("chat.view.outputCut")
	if !r.showsAll("first", note, "last") {
		t.Fatalf("want both ends and the note:\n%s", r.drawn())
	}
	// the row held still, so the well opens under the view's foot
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(600, 400), Scroll: f32.Pt(0, 1000)})
	r.settle(t)
	// the button has no label: it is the one square of its size in the well
	var button image.Rectangle
	for _, n := range r.nodes() {
		if b := n.Desc.Bounds; b.Dx() == int(chatCopyHit) && b.Dy() == int(chatCopyHit) {
			button = b
		}
	}
	r.queueClick(centre(button))
	r.frame()
	if got, want := clipboardText(t, r), "first\nsecond\n"+note+"\nlast"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

// Opening a call's output never moves its row from under the pointer: not at
// the end of a long conversation, nor in one too short to fill the view.
func TestOpeningACallKeepsItsRowInPlace(t *testing.T) {
	for name, before := range map[string]int{"long": 30, "short": 0} {
		t.Run(name, func(t *testing.T) {
			_, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: api.ToolDone, Output: numbered(30)}, before)
			was := labelTop(t, r, "make")
			r.clickLabel(t, "make")
			for range 30 {
				r.now = r.now.Add(20 * time.Millisecond)
				r.frame()
			}
			r.settle(t)
			if now := labelTop(t, r, "make"); now != was {
				t.Errorf("the row moved from y=%d to y=%d", was, now)
			}
		})
	}
}

// A read file is its name, which opens it, and its folder; the rest of the row
// opens the output.
func TestAFileNameOpensTheFileAndTheRowTheOutput(t *testing.T) {
	u, _, _ := chatFrames(t, api.ViewChat)
	p := u.chats.pane("s1")
	var opened string
	p.paths = &markdown.Paths{Link: func(string) bool { return true }, Open: func(f string) { opened = f }}
	it := outputItem("k1", backend.ChatToolCall{Name: "Read", Title: "pkg/a.go", State: api.ToolDone, Output: "84 lines"})
	r := newFrameRig(image.Pt(600, 200), func(gtx C, th *ui.Theme) {
		u.chatCall(gtx, th, p, sessionView{}, it, false, nil, 0)
	})
	r.frame()
	r.clickLabel(t, "a.go")
	if f := p.fold("call:k1"); opened != "pkg/a.go" || f.open {
		t.Fatalf("opened %q, output open %v", opened, f.open)
	}
	opened = ""
	r.clickLabel(t, "pkg")
	if f := p.fold("call:k1"); opened != "" || !f.open {
		t.Errorf("opened %q, output open %v", opened, f.open)
	}
}

// Show more grows a failed call's well under a row that stays.
func TestShowMoreKeepsTheRowInPlace(t *testing.T) {
	for name, before := range map[string]int{"long": 30, "short": 0} {
		t.Run(name, func(t *testing.T) {
			_, r := callFrames(t, backend.ChatToolCall{Name: "Bash", Title: "make", State: api.ToolFailed, Output: numbered(40)}, before)
			was := labelTop(t, r, "make")
			r.clickLabel(t, i18n.T("chat.view.shellMore", i18n.Args{"count": 32}))
			for range 30 {
				r.now = r.now.Add(20 * time.Millisecond)
				r.frame()
			}
			r.settle(t)
			if now := labelTop(t, r, "make"); now != was {
				t.Errorf("the row moved from y=%d to y=%d", was, now)
			}
		})
	}
}
