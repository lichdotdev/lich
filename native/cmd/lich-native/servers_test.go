package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// serverBackend is a flakyBackend holding the same project and session as the
// window's own backend, id "p" at /repo with session "s1": the ids two
// machines share for one path. Its /events sends what push is given.
type serverBackend struct {
	*flakyBackend
	push chan backend.Event
}

func newServerBackend(t *testing.T) *serverBackend {
	t.Helper()
	gate := &gateBackend{calls: make(chan string, 256), dropEvents: make(chan struct{}),
		answer: map[string]any{
			api.LibraryList.Name:    backend.Library{Found: []api.LibraryFound{{Name: "remote-skill", Paths: []string{"/srv/skill"}}}},
			api.SubagentCards.Name:  []api.SubagentCardProvider{{Provider: "claude", Cards: true}},
			api.ChatKinds.Name:      []string{"claude"},
			api.SubagentVetoed.Name: []api.SubagentVeto{{SessionID: "s1", ToolUseID: "t1", Sessions: []api.SubagentOpened{{ID: "s2"}}}},
		},
		state: []backend.Project{{ID: "p", Name: "repo", Path: "/repo", DefaultProvider: "codex",
			Sessions: []backend.Session{{ID: "s1", Label: "Shell 1"}}}}}
	b := &serverBackend{flakyBackend: &flakyBackend{gateBackend: gate, ends: make(chan websocket.StatusCode, 1)},
		push: make(chan backend.Event, 8)}
	gate.srv = httptest.NewServer(http.HandlerFunc(b.serve))
	t.Cleanup(gate.srv.Close)
	return b
}

func (b *serverBackend) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/events" || b.refuse.Load() != 0 {
		b.flakyBackend.serve(w, r)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	b.accepted.Add(1)
	gone := conn.CloseRead(r.Context())
	for {
		select {
		case ev := <-b.push:
			data, _ := json.Marshal(ev)
			_ = conn.Write(gone, websocket.MessageText, data)
		case code := <-b.ends:
			if code == 0 {
				conn.CloseNow()
				return
			}
			_ = conn.Close(code, "")
			return
		case <-gone.Done():
			return
		}
	}
}

// backendEvent is name with data as its payload.
func backendEvent(name string, data any) backend.Event {
	raw, _ := json.Marshal(data)
	return backend.Event{Name: name, Data: raw}
}

func runtimeOf(srv *httptest.Server) backend.Runtime {
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return backend.Runtime{Port: port, Token: "tok"}
}

// twoBackends is a window attached to its own backend local and to server
// "box" on box.
func twoBackends(t *testing.T) (u *window, local *flakyBackend, box *serverBackend) {
	t.Helper()
	u, local, cancel := newReconnectWindow(t)
	t.Cleanup(cancel)
	local.attached(t, u)
	box = newServerBackend(t)
	if err := u.addServer("box", runtimeOf(box.srv)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the window attached to the server", func() bool { return box.accepted.Load() == 1 })
	return u, local, box
}

// noCall fails when b was called method since its calls were last read.
func noCall(t *testing.T, b *gateBackend, method string) {
	t.Helper()
	for {
		select {
		case call := <-b.calls:
			if strings.HasPrefix(call, method+" ") {
				t.Errorf("%s reached the wrong backend: %s", method, call)
			}
		default:
			return
		}
	}
}

// A call on a project, session or checkout reaches the backend its key names,
// with the id that backend knows, even where both hold the same id.
func TestACallReachesTheBackendItsKeyNames(t *testing.T) {
	u, local, box := twoBackends(t)
	ctx := t.Context()

	u.model.refreshPath(ctx, backend.Key("box", "/repo"))
	if got := box.await(t, api.ProjectDiff.Name); got != `[{"path":"/repo"}]` {
		t.Errorf("the server got %s, want its own path", got)
	}
	noCall(t, local.gateBackend, api.ProjectDiff.Name)

	u.model.refreshPath(ctx, "/repo")
	if got := local.await(t, api.ProjectDiff.Name); got != `[{"path":"/repo"}]` {
		t.Errorf("the local backend got %s", got)
	}
	noCall(t, box.gateBackend, api.ProjectDiff.Name)

	if _, err := u.model.askClose(ctx, backend.Key("box", "p")); err != nil {
		t.Fatal(err)
	}
	if got := box.await(t, api.StoreCloseProject.Name); got != `[{"id":"p"}]` {
		t.Errorf("the server got %s, want its own project id", got)
	}
	noCall(t, local.gateBackend, api.StoreCloseProject.Name)

	if _, err := (routedProbe{u.client}).Live(ctx, backend.Key("box", "s1")); err != nil {
		t.Fatal(err)
	}
	if got := box.await(t, api.TerminalLive.Name); got != `[{"id":"s1"}]` {
		t.Errorf("the server got %s, want its own session id", got)
	}
	noCall(t, local.gateBackend, api.TerminalLive.Name)
}

// A server's drop is that server's: it attaches again on its own, and the
// window's own backend is never detached, dialed again or read again.
func TestAServerDropLeavesTheLocalBackendAlone(t *testing.T) {
	u, local, box := twoBackends(t)
	box.ends <- 0
	waitFor(t, "the server attached again", func() bool {
		return box.accepted.Load() == 2 && !u.model.serverDetached("box")
	})
	if u.model.detached() || local.accepted.Load() != 1 {
		t.Errorf("a server's drop detached the window (%v) or dialed its backend again (%d)", u.model.detached(), local.accepted.Load())
	}
	noCall(t, local.gateBackend, api.StoreLoadState.Name)
}

// A server that refuses the window's token is given up alone.
func TestALostServerLeavesTheWindowAttached(t *testing.T) {
	u, local, box := twoBackends(t)
	box.refuse.Store(http.StatusForbidden)
	box.ends <- 0
	waitFor(t, "the window gave the server up", func() bool { return u.model.serverDetached("box") })
	if u.model.connectionLost() || u.model.detached() || local.accepted.Load() != 1 {
		t.Error("losing a server lost the window's own backend")
	}
}

// The window's own backend dropping leaves a server attached.
func TestALocalDropLeavesAServerAlone(t *testing.T) {
	u, local, box := twoBackends(t)
	local.ends <- 0
	waitFor(t, "the window attached again", func() bool { return local.accepted.Load() == 2 && !u.model.detached() })
	if u.model.serverDetached("box") || box.accepted.Load() != 1 {
		t.Error("the window's own drop touched the server")
	}
}

func TestARemovedServerRefusesItsKeys(t *testing.T) {
	u, _, _ := twoBackends(t)
	u.removeServer("box")
	if _, err := u.client.For(backend.Key("box", "/repo")).Diff(t.Context(), backend.Key("box", "/repo")); !errors.Is(err, backend.ErrServerGone) {
		t.Errorf("a call on a removed server = %v, want ErrServerGone", err)
	}
	if !u.model.serverDetached("box") {
		t.Error("a removed server is not detached")
	}
	if err := u.addServer("box", backend.Runtime{Port: 1, Token: "tok"}); err == nil {
		t.Error("a server that does not answer was added")
	}
}

// What is typed into a session goes out through its own backend's /ws.
func TestTypingGoesThroughTheSessionsBackend(t *testing.T) {
	local, box := &backend.Stream{}, &backend.Stream{}
	ts := &terminals{stream: local}
	ts.setStream("box", box)
	if ts.streamOf("s1") != local || ts.streamOf(backend.Key("box", "s1")) != box {
		t.Error("a session's keystrokes go through another backend's /ws")
	}
	ts.setStream("box", nil)
	if ts.streamOf(backend.Key("box", "s1")) != nil {
		t.Error("a removed server's /ws still takes keystrokes")
	}
}

func TestAddingAServerTwiceIsRefused(t *testing.T) {
	u, _, box := twoBackends(t)
	if err := u.addServer("box", runtimeOf(box.srv)); err == nil {
		t.Error("the same server was added twice")
	}
}

// A session added to a server's project is read back from that server, so its
// card and terminal appear; the window's own backend is not asked.
func TestANewSessionOnAServerIsReadFromIt(t *testing.T) {
	u, local, box := twoBackends(t)
	waitFor(t, "the server's project", func() bool { return u.model.setActiveProject(backend.Key("box", "p")) })
	for _, b := range []*gateBackend{box.gateBackend, local.gateBackend} {
		for len(b.calls) > 0 {
			<-b.calls
		}
	}

	if !u.newSession(launchRequest{kind: "shell"}, "") {
		t.Fatal("the session was not added")
	}
	box.await(t, api.StoreAddSessionInFolder.Name)
	box.await(t, api.StoreLoadState.Name)
	noCall(t, local.gateBackend, api.StoreLoadState.Name)
}

// A server let go of (an update replaces its lich, which ends its sessions)
// takes its sessions' spawn decisions with it: once it is back, a card
// shown again asks whether its process runs and what it resumes, instead of
// starting it on what was decided for the process that ended.
func TestALetGoServerForgetsItsSpawnDecisions(t *testing.T) {
	u, _, _ := twoBackends(t)
	u.model.projectClosed = u.projectClosed
	u.gate = &spawnGate{probe: &fakeProbe{live: true}, invalidate: func() {}, notify: func(ui.Toast) {}}
	id := backend.Key("box", "s1")
	waitFor(t, "the server's session", func() bool { _, ok := u.firstSessionOf("box"); return ok })
	u.gate.releaseLocked(id, "")

	u.removeServer("box")
	if _, ok := u.gate.release(t.Context(), sessionView{ID: id}); ok {
		t.Error("a session of the server let go of still spawns on its old decision")
	}
}
