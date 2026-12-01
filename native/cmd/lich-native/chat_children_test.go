package main

import (
	"context"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// childFrames is s1's chat with three sessions it opened: one done, one
// working, one waiting on a permission.
func childFrames(t *testing.T) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.mu.Lock()
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions,
		backend.Session{ID: "k1", Label: "Fix #421: stale Docker docs", Kind: "omp", OriginSessionID: "s1"},
		backend.Session{ID: "k2", Label: "Fix #412: relay handshake", Kind: "codex", OriginSessionID: "s1"},
		backend.Session{ID: "k3", Label: "Fix #417: menu bar icon", Kind: "opencode", OriginSessionID: "s1"},
		backend.Session{ID: "x", Label: "Someone else's", Kind: "claude"},
	)
	u.model.mu.Unlock()
	for _, ev := range []statusEvent{{ID: "k1", State: statusDone}, {ID: "k2", State: statusBusy}, {ID: "k3", State: statusWaiting, Reason: "Permission to run: go test ./..."}} {
		if err := u.model.applyStatus(context.Background(), statusEv(t, ev)); err != nil {
			t.Fatal(err)
		}
	}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "fix the three bugs, one session each"}})
	// The working child's corner never goes still.
	r.frames(3)
	return u, r, f
}

// The chip counts the children by state in their tones; its list puts the
// one waiting first, with what it waits on, under no title and no key
// legend, and a row opens its session.
func TestTheComposerListsTheSessionsThisOneOpened(t *testing.T) {
	u, r, _ := childFrames(t)
	needs := i18n.T("chat.children.needYou", i18n.Args{"count": 1})
	running := i18n.T("chat.tools.running", i18n.Args{"count": 1})
	done := i18n.T("chat.children.done", i18n.Args{"count": 1})
	writeShot(t, r, "children-chip.png")
	if !r.showsAll(needs, running, done) {
		t.Fatalf("no chip counting the children by state:\n%s", r.drawn())
	}
	r.click(t, r.at(t, running))
	r.frames(3)
	writeShot(t, r, "children-open.png")
	for _, s := range []string{"Fix #417: menu bar icon", "Fix #412: relay handshake", "Fix #421: stale Docker docs", "Permission to run: go test ./..."} {
		if !r.shows(s) {
			t.Errorf("the list lacks %q:\n%s", s, r.drawn())
		}
	}
	if r.shows("Someone else's") {
		t.Errorf("the list holds a session this one did not open")
	}
	if r.shows(i18n.T("chat.tools.keys.close")) {
		t.Errorf("the list spells Esc out in a legend:\n%s", r.drawn())
	}
	if a, b := labelTop(t, r, "Fix #417: menu bar icon"), labelTop(t, r, "Fix #412: relay handshake"); a >= b {
		t.Errorf("the child waiting at y=%d is not over the one working at y=%d", a, b)
	}
	r.click(t, r.at(t, "Fix #412: relay handshake"))
	r.frames(3)
	if sv, ok := u.model.activeSession(); !ok || sv.ID != "k2" {
		t.Errorf("active session %q, want the row's k2", sv.ID)
	}
}

// A session that opened none has no chip.
func TestASessionThatOpenedNoneHasNoChip(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "hi"}})
	r.settle(t)
	if r.shows(i18n.T("chat.children.count", i18n.Args{"count": 0})) {
		t.Errorf("a chip with no children:\n%s", r.drawn())
	}
}

// A child counts and ranks by its corner: waiting on the person, working, a
// finished turn nobody read; a read one has no corner and no count.
func TestChildrenCountAndRankByTheirCorner(t *testing.T) {
	kids := []sessionView{
		{status: statusDone, unread: true},
		{status: statusDone},
		{status: statusBusy},
		{status: statusCompacting},
		{status: statusWaiting},
	}
	want := []int{2, 3, 1, 1, 0}
	for i, k := range kids {
		if got := childRank(k); got != want[i] {
			t.Errorf("kid %d (%s, unread %v): rank %d, want %d", i, k.status, k.unread, got, want[i])
		}
	}
	if got := countChildren(kids); got != (childCount{waiting: 1, working: 2, done: 1}) {
		t.Errorf("count %+v, want 1 waiting, 2 working, 1 done", got)
	}
}

func TestModelNameReadsAClaudeIDAsPeopleDo(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-5":           "Opus 5.5",
		"claude-haiku-4-5-20251001": "Haiku 4.5",
		"gpt-5.6":                   "gpt-5.6",
	} {
		if got := modelName(id); got != want {
			t.Errorf("modelName(%q) = %q, want %q", id, got, want)
		}
	}
}

// The tooltip names the branch only when the name is not it already.
func TestChildMetaLeavesOutABranchTheNameRepeats(t *testing.T) {
	u, _, _ := childFrames(t)
	k := sessionView{Label: "feat/native-reconnect", Kind: "claude", Model: "claude-opus-5-5"}
	k.git.Branch = "feat/native-reconnect"
	if got := u.childMeta(k); !strings.HasSuffix(got, " · Opus 5.5") {
		t.Errorf("meta %q, want the provider and the model alone", got)
	}
	k.Label = "Review the PR"
	if got := u.childMeta(k); !strings.HasSuffix(got, " · Opus 5.5 · feat/native-reconnect") {
		t.Errorf("meta %q, want the branch after the model", got)
	}
}

// awaitFrames is childFrames with s1's turn running and blocked on on.
func awaitFrames(t *testing.T, on ...string) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := childFrames(t)
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	send(u.model, api.SessionAwaitingEvent.Name, api.SessionAwaiting{ID: "s1", On: on})
	r.frames(3)
	return u, r, f
}

// A turn blocked on sessions that work says on whom, a name opening its
// session, and Stop ends the turn.
func TestAWaitingTurnSaysOnWhom(t *testing.T) {
	u, r, f := awaitFrames(t, "k2", "k1")
	before, _ := aroundValue("chat.children.awaitingOn", "names")
	writeShot(t, r, "children-awaiting.png")
	if !r.showsAll(before, "Fix #412: relay handshake", "Fix #421: stale Docker docs", i18n.T("chat.composer.stop")) {
		t.Fatalf("no line naming the sessions the turn waits on:\n%s", r.drawn())
	}
	if r.shows(i18n.T("chat.tools.running", i18n.Args{"count": 1})) {
		t.Errorf("the chip stands beside the waiting line:\n%s", r.drawn())
	}
	r.click(t, r.at(t, i18n.T("chat.composer.stop")))
	f.waitCall(t, api.ChatCancel.Name)
	r.click(t, r.at(t, "Fix #412: relay handshake"))
	r.frames(3)
	if sv, ok := u.model.activeSession(); !ok || sv.ID != "k2" {
		t.Errorf("active session %q, want the named k2", sv.ID)
	}
}

// One the turn waits on that waits on the person comes first, with what it
// waits on, and Enter on the empty box opens it.
func TestAWaitedSessionThatNeedsYouLeadsTheLine(t *testing.T) {
	u, r, _ := awaitFrames(t, "k2", "k3")
	before, after := aroundValue("chat.children.needsYouFor", "name", i18n.Args{"reason": "Permission to run: go test ./..."})
	more := " · " + i18n.T("chat.children.awaitingMore", i18n.Args{"count": 1})
	writeShot(t, r, "children-needs-you.png")
	if !r.showsAll("Fix #417: menu bar icon", after, more, i18n.T("chat.children.open"), i18n.T("chat.composer.stop")) {
		t.Fatalf("the one waiting on the person does not lead the line:\n%s", r.drawn())
	}
	if before != "" && !r.shows(before) {
		t.Errorf("the line lacks %q:\n%s", before, r.drawn())
	}
	if r.shows("Fix #412: relay handshake") {
		t.Errorf("the line names the working session past the one that needs you:\n%s", r.drawn())
	}
	r.press(key.NameReturn)
	r.frames(3)
	if sv, ok := u.model.activeSession(); !ok || sv.ID != "k3" {
		t.Errorf("active session %q, want Enter to open k3", sv.ID)
	}
}

// Once the wait lets go the strip is the chip again.
func TestTheChipComesBackWhenTheWaitEnds(t *testing.T) {
	u, r, _ := awaitFrames(t, "k2")
	send(u.model, api.SessionAwaitingEvent.Name, api.SessionAwaiting{ID: "s1"})
	r.frames(3)
	before, _ := aroundValue("chat.children.awaitingOn", "names")
	if r.shows(before) || !r.shows(i18n.T("chat.tools.running", i18n.Args{"count": 1})) {
		t.Errorf("the strip did not go back to the chip:\n%s", r.drawn())
	}
}
