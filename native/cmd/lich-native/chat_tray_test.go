package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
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
	list, tray := labelBox(t, r, chatAgentsCommand), labelBox(t, r, head)
	// a label's bounds run to its constraints: a row is what it takes
	if list.Min.Y+int(ui.RowHeight) > tray.Min.Y {
		t.Errorf("the list's last row at %v covers the tray's head at %v", list, tray)
	}
}

// The task's line is a row of the tray, as tall as every other.
func TestTheTasksLineIsARowOfTheTray(t *testing.T) {
	r := planFrames(t, planItems(1, fivePlan...))
	at := labelBox(t, r, "Accepting +hh:mm and Z").Min.Add(image.Pt(2, 2))
	row, ok := r.smallestClickAt(at)
	if !ok || row.Dy() != int(ui.RowHeight) {
		t.Errorf("the task's line is %v, want %dpx tall", row, int(ui.RowHeight))
	}
}

// The × of a failed shell stands in the column of the limit's ×.
func TestTheTraysCrossesShareOneColumn(t *testing.T) {
	u, r, _ := limitFrames(t, claudePlan(85, time.Hour))
	u.model.chat.setShells("s1", []backend.ChatShell{{ID: "b1", Command: "go test ./...", State: api.ShellFailed, Started: 1, Ended: 4000}})
	r.frames(3)
	var rights []int
	for _, n := range r.nodes() {
		if n.Desc.Class == semantic.Button && n.Desc.Label == "" && n.Desc.Bounds.Dx() == int(ui.Space(6)) && n.Desc.Bounds.Min.X > r.size.X/2 {
			rights = append(rights, n.Desc.Bounds.Max.X)
		}
	}
	if len(rights) != 2 || rights[0] != rights[1] {
		t.Errorf("the ×s end at %v, want both in one column:\n%s", rights, r.drawn())
	}
}

// A group the waiting line stands for takes no key: Esc stops the turn the
// first time, and Enter opens the session waited for, not the hidden cursor's.
func TestAGroupBehindTheWaitingLineTakesNoKeys(t *testing.T) {
	unfolded := func(t *testing.T, on string) (*window, *frameRig, *chatBackend) {
		u, r, f := childFrames(t)
		r.click(t, r.at(t, i18n.T("chat.children.count", i18n.Args{"count": 3})))
		u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
		send(u.model, api.SessionAwaitingEvent.Name, api.SessionAwaiting{ID: "s1", On: []string{on}})
		r.frames(3)
		return u, r, f
	}
	t.Run("esc", func(t *testing.T) {
		_, r, f := unfolded(t, "k2")
		r.press(key.NameEscape)
		r.frames(3)
		f.waitCall(t, api.ChatCancel.Name)
	})
	t.Run("enter", func(t *testing.T) {
		u, r, _ := unfolded(t, "k3")
		r.press(key.NameDownArrow)
		r.press(key.NameReturn)
		r.frames(3)
		if sv, ok := u.model.activeSession(); !ok || sv.ID != "k3" {
			t.Errorf("Enter opened %q, want k3, the one waiting", sv.ID)
		}
	})
}

// A panel opens over the tray and inside a low window; Esc shuts it before it
// folds the group, and neither press stops the agent.
func TestAPanelStandsOverTheTrayAndTakesEscFirst(t *testing.T) {
	u, r, f := childFrames(t)
	f.answers = map[string]any{api.ChatMCP.Name: toolsServers}
	u.model.client = u.client
	head := i18n.T("chat.children.count", i18n.Args{"count": 3})
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.size.Y = 460
	r.frames(3)
	r.click(t, r.at(t, head))
	p := u.chats.pane("s1")
	typeIn(r, p, "/mcp")
	r.press(key.NameReturn)
	r.press(key.NameReturn)
	toolsSettle(r)
	title, tray := labelBox(t, r, i18n.T("chat.tools.mcpTitle")), labelBox(t, r, head)
	if title.Min.Y < 0 || title.Min.Y+int(ui.RowHeight) > tray.Min.Y {
		t.Fatalf("the panel's title at %v is not between the window's top and the tray at %v", title, tray)
	}
	if last := labelBox(t, r, "ai-memory"); last.Min.Y+int(ui.RowHeight) > tray.Min.Y {
		t.Errorf("the panel's last row at %v covers the tray at %v", last, tray)
	}
	r.press(key.NameEscape)
	r.frames(10)
	if p.tools.opened() || !p.children.open {
		t.Fatalf("the first Esc left panel %v, group %v", p.tools.opened(), p.children.open)
	}
	r.press(key.NameEscape)
	r.frames(10)
	if p.children.open {
		t.Error("the second Esc left the group unfolded")
	}
	if f.countCalls(api.ChatCancel.Name) != 0 {
		t.Error("an Esc stopped the agent")
	}
}
