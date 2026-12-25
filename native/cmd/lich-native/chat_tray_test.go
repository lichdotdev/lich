package main

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The group of the sessions a chat opened starts folded, unfolds only when
// the person asks, and holds as they left it. Esc folds it and never stops
// the turn.
func TestTheSessionsGroupUnfoldsOnlyOnAClickAndEscFoldsIt(t *testing.T) {
	u, r, f := childFrames(t)
	head := i18n.T("chat.children.count", i18n.Args{"count": 3})
	row := "Fix #421: stale Docker docs"
	if !r.shows(head) || r.shows(row) {
		t.Fatalf("the group does not start folded:\n%s", r.drawn())
	}
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	if r.shows(row) {
		t.Fatalf("the group unfolded by itself:\n%s", r.drawn())
	}
	r.click(t, r.at(t, head))
	r.frames(3)
	writeShot(t, r, "tray-group-open.png")
	if !r.shows(row) {
		t.Fatalf("a click on the head did not unfold:\n%s", r.drawn())
	}
	r.press(key.NameEscape)
	r.frames(3)
	if r.shows(row) || !r.shows(head) {
		t.Errorf("Esc did not fold the group:\n%s", r.drawn())
	}
	if n := f.callsOf(api.ChatCancel.Name); n != 0 {
		t.Errorf("Esc on the open group stopped the turn %d times", n)
	}
}

// Just unfolded, the arrows walk the rows and Enter opens one; once something
// is typed the keys are the box's.
func TestTheOpenGroupTakesTheArrowsUntilSomethingIsTyped(t *testing.T) {
	u, r, _ := childFrames(t)
	head := i18n.T("chat.children.count", i18n.Args{"count": 3})
	r.click(t, r.at(t, head))
	r.frames(3)
	r.press(key.NameDownArrow)
	r.press(key.NameReturn)
	r.frames(3)
	if sv, ok := u.model.activeSession(); !ok || sv.ID != "k2" {
		t.Fatalf("active session %q, want the second row's k2", sv.ID)
	}
	u, r, f := childFrames(t)
	r.click(t, r.at(t, head))
	r.frames(3)
	u.chats.pane("s1").editor.Insert("go on")
	r.frames(2)
	r.press(key.NameReturn)
	r.now = r.now.Add(chatSendHold + time.Second)
	r.frames(2)
	f.waitCall(t, api.ChatPrompt.Name)
	if sv, ok := u.model.activeSession(); ok && sv.ID != "s1" {
		t.Errorf("Enter with a message typed opened %q", sv.ID)
	}
}

// What opens over the box stands over the tray, covering none of it.
func TestTheSlashListOpensOverTheTray(t *testing.T) {
	u, r, _ := childFrames(t)
	head := i18n.T("chat.children.count", i18n.Args{"count": 3})
	u.chats.pane("s1").editor.Insert("/")
	r.frames(10)
	list, tray := labelBox(t, r, "/resume"), labelBox(t, r, head)
	// a label's bounds run to its constraints: a row is what it takes
	if list.Min.Y+int(ui.RowHeight) > tray.Min.Y {
		t.Errorf("the list at %v covers the tray's head at %v", list, tray)
	}
}
