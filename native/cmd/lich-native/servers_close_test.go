package main

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
)

// A server project's tab closed while its server is out of reach leaves at
// once, stays closed when the server comes back still listing it as open, is
// offered in Recent and reopens from there. Nothing is closed on the server.
func TestClosingAServerTabWhileItIsAwayHolds(t *testing.T) {
	u, local, events := followingServers(t)
	// The backend's servers.List says what its events say: the window reads it
	// again whenever it attaches.
	say := func(list ...backend.Server) {
		local.setAnswer(api.ServersList.Name, list)
		events <- backendEvent(api.ServersEvent.Name, list)
	}
	box := newServerBackend(t)
	key := backend.Key("box", "p")
	say(readyOn(box))
	waitFor(t, "the server's project arrived", func() bool { return slices.Contains(openProjectIDs(u.model), key) })
	u.model.setActiveProject(key)
	u.topbar = &topbar{}
	if _, err := u.model.status.apply(backendEvent(api.SessionStatusEvent.Name, api.SessionStatus{ID: backend.Key("box", "s1"), State: statusBusy}), time.Now()); err != nil {
		t.Fatal(err)
	}

	box.goAway()
	say(savedBox(api.ServerReconnecting))
	waitFor(t, "the tab reads detached", func() bool {
		tabs, _ := u.model.projectTabs()
		i := slices.IndexFunc(tabs, func(t projectTab) bool { return t.ID == key })
		return i >= 0 && tabs[i].detached
	})

	u.requestClose(key)
	if slices.Contains(openProjectIDs(u.model), key) {
		t.Fatal("the tab stayed after its close")
	}
	if u.topbar.confirm.open {
		t.Error("closing here asked to end sessions it leaves running")
	}
	if got := awaitClosedHere(t, local.gateBackend); !strings.Contains(got, closedHereKey) || !strings.Contains(got, "/repo") {
		t.Errorf("kept the close as %s", got)
	}

	back := newServerBackend(t)
	say(readyOn(back))
	back.await(t, api.ServicesList.Name)
	if slices.Contains(openProjectIDs(u.model), key) {
		t.Fatal("the tab came back on its own with its server")
	}
	noCall(t, back.gateBackend, api.StoreCloseProject.Name)

	var row backend.RecentProject
	waitFor(t, "Recent offers the project", func() bool {
		rows := u.model.closed.read("").rows
		i := slices.IndexFunc(rows, func(r backend.RecentProject) bool { return r.ID == key })
		if i >= 0 {
			row = rows[i]
		}
		return i >= 0
	})
	if err := u.adopt(row); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(openProjectIDs(u.model), key) {
		t.Error("reopening from Recent left the tab closed")
	}
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "/repo") {
		t.Errorf("a reopened project is still kept closed: %s", got)
	}
}

// A server tab leaves on the click, before its server answers: a call over a
// dead ssh forward hangs until ssh gives up. A refusal is said and the tab
// stays closed here; the server's own project-closed lets go of the entry.
func TestAServerTabLeavesOnTheClick(t *testing.T) {
	u, local, box := twoBackends(t)
	key := backend.Key("box", "p")
	box.failing.Store(api.StoreCloseProject.Name, true)
	u.closeProject(key)
	if slices.Contains(openProjectIDs(u.model), key) {
		t.Fatal("the tab waited for its server")
	}
	box.await(t, api.StoreCloseProject.Name)
	if got := awaitClosedHere(t, local.gateBackend); !strings.Contains(got, "/repo") {
		t.Errorf("kept the close as %s", got)
	}

	box.push <- backendEvent(api.ProjectClosedEvent.Name, api.ProjectClosed{ID: "p"})
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "/repo") {
		t.Errorf("a project its server closed is still kept: %s", got)
	}
}

// What was closed here holds across a restart, through the servers that
// reconnect on start; a project the server itself closed meanwhile is let go.
func TestClosedHereHoldsAcrossARestart(t *testing.T) {
	u, local, cancel := newReconnectWindow(t)
	t.Cleanup(cancel)
	key := backend.Key("box", "p")
	kept, _ := json.Marshal(map[string]backend.RecentProject{key: {ID: key, Name: "repo", Path: backend.Key("box", "/repo")}})
	local.setAnswer(api.StoreGetSetting.Name, string(kept))
	closed, err := loadClosedHere(t.Context(), u.client)
	if err != nil {
		t.Fatal(err)
	}
	u.model.closedHere = closed
	local.attached(t, u)

	box := newServerBackend(t)
	if err := u.addServer("box", runtimeOf(box.srv)); err != nil {
		t.Fatal(err)
	}
	box.await(t, api.ServicesList.Name)
	if slices.Contains(openProjectIDs(u.model), key) {
		t.Fatal("a project closed here came back when its server attached")
	}

	box.state = nil
	if err := u.model.reloadServer(t.Context(), u.model.clientOf("box")); err != nil {
		t.Fatal(err)
	}
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "/repo") {
		t.Errorf("a project the server closed is still kept: %s", got)
	}
}

// awaitClosedHere is the next write of what is kept closed here.
func awaitClosedHere(t *testing.T, b *gateBackend) string {
	t.Helper()
	for {
		if got := b.await(t, api.StoreSetSetting.Name); strings.Contains(got, closedHereKey) {
			return got
		}
	}
}

// A server session's card closed while its server cannot take the close leaves
// at once and stays gone when the server lists it again; a card the server did
// close lets go of the entry.
func TestAServerCardClosedWhileTheServerFailsStaysClosed(t *testing.T) {
	u, local, box := twoBackends(t)
	key := backend.Key("box", "s1")
	box.failing.Store(api.StoreCloseSession.Name, true)
	u.closeSession(key)
	box.await(t, api.StoreCloseSession.Name)
	if got := awaitClosedHere(t, local.gateBackend); !strings.Contains(got, "s1") {
		t.Errorf("kept the close as %s", got)
	}

	if err := u.model.reloadServer(t.Context(), u.model.clientOf("box")); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := u.model.slotOf(key); ok {
		t.Fatal("the card came back on its own with its server's state")
	}

	box.state[0].Sessions = nil
	if err := u.model.reloadServer(t.Context(), u.model.clientOf("box")); err != nil {
		t.Fatal(err)
	}
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "s1") {
		t.Errorf("a card the server closed is still kept: %s", got)
	}
}

// A server session's report names its server, in the toast and in the
// desktop notification; a local one names none.
func TestAServerSessionReportNamesItsServer(t *testing.T) {
	u, _, _ := twoBackends(t)
	r, ok := u.model.statusReport(backend.Key("box", "s1"), "")
	if !ok || r.host != u.model.serverName("box") {
		t.Fatalf("report host = %q, want the server's name", r.host)
	}
	toast := needsInputToast(r, func(string, string) {})
	if last := toast.Lines[len(toast.Lines)-1]; last.Text != r.host || last.Icon != icServer {
		t.Errorf("toast lines %v do not end with the server's mark", toast.Lines)
	}
	if meta := noteFor(r, "x").meta; !strings.Contains(meta, r.host) {
		t.Errorf("notification meta %q lacks the server", meta)
	}
	local := needsInputToast(statusReport{project: "repo"}, func(string, string) {})
	if len(local.Lines) != 1 {
		t.Errorf("a local session's toast has lines %v, want the project only", local.Lines)
	}
}

// A file:// link in a server's terminal names a path on that server: it goes
// to the code pointer as a path whatever host it names, never to this computer's OpenExternal. A
// local session's still opens here.
func TestAFileLinkInAServerTerminalIsAPathThere(t *testing.T) {
	u, local, box := twoBackends(t)
	var got []string
	ts := &terminals{client: u.client, followCode: func(id string, ref gioterm.CodeRef) { got = append(got, id+" "+ref.Path) }}

	ts.openLink(backend.Key("box", "s1"), "file:///srv/my%20repo/a.go")
	ts.openLink(backend.Key("box", "s1"), "file://myserver/srv/a.go")
	key := backend.Key("box", "s1") + " "
	if want := []string{key + "/srv/my repo/a.go", key + "/srv/a.go"}; !slices.Equal(got, want) {
		t.Errorf("followed %q, want %q", got, want)
	}
	noCall(t, local.gateBackend, api.SystemOpenExternal.Name)
	noCall(t, box.gateBackend, api.SystemOpenExternal.Name)

	ts.openLink("local-s", "file:///home/me/a.go")
	local.await(t, api.SystemOpenExternal.Name)
}

// A server card closed while its server is away is recorded at the click and
// nothing is sent; when the window attaches to the server again it delivers the
// close and the terminal's, and lets go of the entry.
func TestAServerCardClosedWhileAwayIsDeliveredOnAttach(t *testing.T) {
	u, local, box := twoBackends(t)
	key := backend.Key("box", "s1")
	u.model.setServerReconnecting("box", true)
	u.closeSession(key)
	if _, _, ok := u.model.slotOf(key); ok {
		t.Fatal("the card stayed")
	}
	if got := awaitClosedHere(t, local.gateBackend); !strings.Contains(got, "s1") {
		t.Fatalf("the click was not recorded: %s", got)
	}
	noCall(t, box.gateBackend, api.StoreCloseSession.Name)

	u.model.setServerReconnecting("box", false)
	client := u.model.clientOf("box")
	if err := u.serverAttachment(t.Context(), client).catchUp(); err != nil {
		t.Fatal(err)
	}
	box.await(t, api.StoreCloseSession.Name)
	box.await(t, api.TerminalClose.Name)
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "s1") {
		t.Errorf("a delivered close is still kept: %s", got)
	}
}

// Undo before the close was delivered only drops the entry and puts the card
// back; the server is never told.
func TestUndoingAHeldServerCardCloseBringsItBack(t *testing.T) {
	u, local, box := twoBackends(t)
	key := backend.Key("box", "s1")
	card, index, _ := u.model.slotOf(key)
	u.model.setServerReconnecting("box", true)
	u.closeSession(key)
	awaitClosedHere(t, local.gateBackend)

	u.undoClose(backend.Key("box", "p"), card, index, make(chan error, 1))
	if _, _, ok := u.model.slotOf(key); !ok {
		t.Fatal("the card did not come back")
	}
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "s1") {
		t.Errorf("an undone close is still kept: %s", got)
	}
	u.model.setServerReconnecting("box", false)
	if err := u.serverAttachment(t.Context(), u.model.clientOf("box")).catchUp(); err != nil {
		t.Fatal(err)
	}
	noCall(t, box.gateBackend, api.StoreCloseSession.Name)
}

// holdOn keeps method unanswered on b until the returned release is called.
func holdOn(t *testing.T, b *gateBackend, method string) (release func()) {
	t.Helper()
	ch := make(chan struct{})
	b.holds.Store(method, ch)
	var once sync.Once
	release = func() { once.Do(func() { close(ch) }) }
	t.Cleanup(release)
	return release
}

// undoDone runs Undo of the card closed with parked, and says when it returned.
func undoDone(u *window, key string, card backend.Session, index int, parked chan error) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.undoClose(backend.Key("box", "p"), card, index, parked)
	}()
	return done
}

// An Undo while the close is on its way to a reachable server waits for its
// outcome: the server took it, so the card comes back through ReopenSession,
// never as a local card whose row the server already closed. The entry is gone
// as soon as the server has the close, before the terminal's wait.
func TestUndoWhileAServerCardCloseIsInFlightReopensIt(t *testing.T) {
	for _, method := range []string{api.StoreCloseSession.Name, api.TerminalClose.Name} {
		t.Run(method, func(t *testing.T) {
			u, local, box := twoBackends(t)
			key := backend.Key("box", "s1")
			card, index, _ := u.model.slotOf(key)
			release := holdOn(t, box.gateBackend, method)
			parked := make(chan error, 1)
			u.closeServerCard(backend.Key("box", "p"), key, card.Label, "", parked)
			box.await(t, method)
			if method == api.TerminalClose.Name {
				if got := awaitClosedHere(t, local.gateBackend); !strings.Contains(got, "s1") {
					t.Fatalf("the click was not recorded: %s", got)
				}
				if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "s1") {
					t.Errorf("the entry outlived the server's close: %s", got)
				}
			}

			done := undoDone(u, key, card, index, parked)
			if method == api.StoreCloseSession.Name {
				select {
				case <-done:
					t.Fatal("Undo did not wait for the close in flight")
				case <-time.After(200 * time.Millisecond):
				}
			}
			release()
			<-done
			box.await(t, api.StoreReopenSession.Name)
		})
	}
}

// An Undo after the close was delivered on attach takes ReopenSession too.
func TestUndoAfterAHeldServerCardCloseWasDeliveredReopensIt(t *testing.T) {
	u, local, box := twoBackends(t)
	key := backend.Key("box", "s1")
	card, index, _ := u.model.slotOf(key)
	u.model.setServerReconnecting("box", true)
	parked := make(chan error, 1)
	u.closeServerCard(backend.Key("box", "p"), key, card.Label, "", parked)
	awaitClosedHere(t, local.gateBackend)

	u.model.setServerReconnecting("box", false)
	u.deliverClosedCards(u.model.clientOf("box"))
	box.await(t, api.StoreCloseSession.Name)
	if got := awaitClosedHere(t, local.gateBackend); strings.Contains(got, "s1") {
		t.Fatalf("a delivered close is still kept: %s", got)
	}

	<-undoDone(u, key, card, index, parked)
	box.await(t, api.StoreReopenSession.Name)
}
