package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// sessionLabel is the label of session id in m's stores, "" for none.
func sessionLabel(m *model, id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, i := m.sessionAt(id); p != nil {
		return p.Sessions[i].Label
	}
	return ""
}

func openProjectIDs(m *model) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	for _, p := range m.projects {
		ids = append(ids, p.ID)
	}
	return ids
}

// withLocalSession gives the window's own project "p" a session "s1", the
// same ids its server holds.
func withLocalSession(u *window) {
	u.model.mu.Lock()
	defer u.model.mu.Unlock()
	u.model.projects[0].Sessions = []backend.Session{{ID: "s1", Label: "Local"}}
}

// A server's projects land in the stores under its keys, beside the window's
// own project of the same id and path.
func TestAServerProjectLandsInTheStores(t *testing.T) {
	u, _, _ := twoBackends(t)
	if got, want := openProjectIDs(u.model), []string{"p", backend.Key("box", "p")}; !slices.Equal(got, want) {
		t.Fatalf("projects %q, want %q", got, want)
	}
	u.model.mu.Lock()
	p := *u.model.projectByID(backend.Key("box", "p"))
	u.model.mu.Unlock()
	if p.Path != backend.Key("box", "/repo") || p.Sessions[0].ID != backend.Key("box", "s1") {
		t.Errorf("the server's project reads %+v: want its path and sessions keyed", p)
	}
}

// A server's events are applied to its own sessions, never to the window's
// own session that shares their id.
func TestAServerEventReachesOnlyItsOwnSession(t *testing.T) {
	u, _, box := twoBackends(t)
	withLocalSession(u)
	u.model.services.set("", []backend.Service{{ID: "svc", ProjectID: "p"}})

	box.push <- backendEvent(api.SessionTitleEvent.Name, api.SessionTitle{ID: "s1", Label: "Remote"})
	box.push <- backendEvent(api.ServicesEvent.Name, []backend.Service{{ID: "svc", ProjectID: "p"}})
	waitFor(t, "the server's services arrived", func() bool { return len(u.model.services.of(backend.Key("box", "p"))) == 1 })

	if got := sessionLabel(u.model, backend.Key("box", "s1")); got != "Remote" {
		t.Errorf("the server's session is labeled %q, want Remote", got)
	}
	if got := sessionLabel(u.model, "s1"); got != "Local" {
		t.Errorf("the window's own session became %q from a server's event", got)
	}
	if got := u.model.services.of("p"); len(got) != 1 || got[0].ID != "svc" {
		t.Errorf("the window's own services became %+v from a server's list", got)
	}
}

// A server cannot close the window, or speak for anything that is not its
// projects' and sessions'.
func TestAServerEventAboutTheWindowIsIgnored(t *testing.T) {
	u, _, box := twoBackends(t)
	left := make(chan struct{}, 1)
	u.model.leave = func() { left <- struct{}{} }

	box.push <- backendEvent(api.WindowCloseEvent.Name, nil)
	box.push <- backendEvent(api.SessionTitleEvent.Name, api.SessionTitle{ID: "s1", Label: "after"})
	waitFor(t, "the event after it was applied", func() bool { return sessionLabel(u.model, backend.Key("box", "s1")) == "after" })
	select {
	case <-left:
		t.Error("a server's window-close closed the window")
	default:
	}
}

// A server's drop reads the server again and leaves the window's own stores
// as they are.
func TestAServerDropKeepsTheLocalStores(t *testing.T) {
	u, local, box := twoBackends(t)
	withLocalSession(u)
	u.model.services.set("", []backend.Service{{ID: "svc", ProjectID: "p"}})

	box.ends <- 0
	box.await(t, api.StoreLoadState.Name)
	waitFor(t, "the server attached again", func() bool { return box.accepted.Load() == 2 && !u.model.serverDetached("box") })
	if sessionLabel(u.model, "s1") != "Local" || len(u.model.services.of("p")) != 1 {
		t.Error("a server's drop took the window's own stores away")
	}
	if !slices.Contains(openProjectIDs(u.model), backend.Key("box", "p")) {
		t.Error("the server's project is gone after it attached again")
	}
	noCall(t, local.gateBackend, api.StoreLoadState.Name)
}

func TestRemovingAServerDropsWhatCameFromIt(t *testing.T) {
	u, _, box := twoBackends(t)
	box.push <- backendEvent(api.ServicesEvent.Name, []backend.Service{{ID: "svc", ProjectID: "p"}})
	box.push <- backendEvent(api.SessionCwdEvent.Name, api.SessionCwd{ID: "s1", Cwd: "/repo/sub"})
	waitFor(t, "the server's services arrived", func() bool { return len(u.model.services.of(backend.Key("box", "p"))) == 1 })

	u.removeServer("box")
	if got := openProjectIDs(u.model); !slices.Equal(got, []string{"p"}) {
		t.Errorf("projects after removing the server: %q, want the window's own", got)
	}
	u.model.mu.Lock()
	_, cwd := u.model.cwd[backend.Key("box", "s1")]
	u.model.mu.Unlock()
	if cwd || len(u.model.services.of(backend.Key("box", "p"))) != 0 {
		t.Error("a removed server's stores stayed")
	}
}

// What a server says about its own machine is read into the stores beside
// the local backend's, keyed: its library, subagent settings and vetoes, chat
// providers and each project's default provider.
func TestAServerMachineFactsAreRead(t *testing.T) {
	u, _, _ := twoBackends(t)
	lib, ok := u.model.library.ofServer("box")
	if !ok || len(lib.Found) != 1 || lib.Found[0].Paths[0] != backend.Key("box", "/srv/skill") {
		t.Errorf("the server's library reads %+v, %v: want its skill at its keyed path", lib, ok)
	}
	if cards, ok := u.model.subagentCards.ofServer("box"); !ok || len(cards) != 1 {
		t.Errorf("the server's subagent cards read %+v, %v", cards, ok)
	}
	if _, ok := u.model.subagentCards.provider("", "claude"); ok {
		t.Error("the server's subagent cards landed as the window's own")
	}
	if !u.model.chat.offers(backend.Key("box", "s1"), "claude") || u.model.chat.offers("s1", "claude") {
		t.Error("a session's chat providers are not its own backend's")
	}
	if opened, ok := u.model.vetoes.opened(backend.Key("box", "s1"), "t1"); !ok || opened[0].ID != backend.Key("box", "s2") {
		t.Errorf("the server's veto reads %+v, %v: want its opened session keyed", opened, ok)
	}
	u.model.providers.mu.Lock()
	def := u.model.providers.machine.projectDefaults[backend.Key("box", "p")]
	u.model.providers.mu.Unlock()
	if def != "codex" {
		t.Errorf("the server project's default provider is %q, want codex", def)
	}
	u.removeServer("box")
	if _, ok := u.model.library.ofServer("box"); ok || u.model.chat.offers(backend.Key("box", "s1"), "claude") {
		t.Error("a removed server's machine facts stayed")
	}
}

// A session the window opens on a server's project is named by a key of that
// server, which reaches the server as its own id.
func TestANewSessionOnAServerIsKeyed(t *testing.T) {
	u, _, box := twoBackends(t)
	u.model.mu.Lock()
	p := *u.model.projectByID(backend.Key("box", "p"))
	u.model.mu.Unlock()
	id, err := u.recordWorktreeSession(worktreeRequest{project: p, kind: "shell"}, &backend.Worktree{Name: "wt", Path: backend.Key("box", "/repo-wt")}, "")
	if err != nil {
		t.Fatal(err)
	}
	if backend.ServerOf(id) != "box" {
		t.Fatalf("the new session is %q, not a key of its server", id)
	}
	got := box.await(t, api.StoreAddSession.Name)
	if raw := strings.TrimPrefix(id, backend.Key("box", "")); !strings.Contains(got, `"sessionId":"`+raw+`"`) || strings.Contains(got, "\\u001f") {
		t.Errorf("the server got %s, want its own ids for session %q", got, raw)
	}
}

// An event a server sent just before it was removed never lands after the
// stores let the server go: one still queued behind the event being applied
// when the removal starts is applied first, then dropped with the rest.
func TestRemovingAServerOutlastsItsEventsInFlight(t *testing.T) {
	u, _, box := twoBackends(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	u.model.exited = func(string, sessionExit) {
		entered <- struct{}{}
		<-release
	}
	box.push <- backend.Event{Name: api.TerminalExitEvents.Prefix + "s1", Data: []byte(`{}`)}
	<-entered
	box.push <- backendEvent(api.SessionCwdEvent.Name, api.SessionCwd{ID: "s1", Cwd: "/repo/sub"})
	waitFor(t, "the server sent the queued event", func() bool { return len(box.push) == 0 })
	time.Sleep(100 * time.Millisecond) // the client reads it into its queue
	removed := make(chan struct{})
	go func() {
		u.removeServer("box")
		close(removed)
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)
	<-removed
	time.Sleep(100 * time.Millisecond) // anything still applying lands by now
	u.model.mu.Lock()
	_, cwd := u.model.cwd[backend.Key("box", "s1")]
	u.model.mu.Unlock()
	if cwd {
		t.Error("a removed server's event landed after its stores were emptied")
	}
}
