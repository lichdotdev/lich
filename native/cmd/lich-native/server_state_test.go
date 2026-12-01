package main

import (
	"encoding/json"
	"slices"
	"testing"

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

func TestKeyEventKeysWhatNamesTheServersThings(t *testing.T) {
	for _, tc := range []struct {
		ev       backend.Event
		name     string
		data     string
		applied  bool
		testName string
	}{
		{backendEvent(api.SessionCwdEvent.Name, api.SessionCwd{ID: "s1", Cwd: "/repo"}), api.SessionCwdEvent.Name,
			`{"cwd":"\u001fbox\u001f/repo","host":"","id":"\u001fbox\u001fs1"}`, true, "named members"},
		{backendEvent(api.SessionsFiledEvent.Name, api.SessionsFiled{ProjectID: "p", IDs: []string{"a", ""}}), api.SessionsFiledEvent.Name,
			`{"folder":"","ids":["\u001fbox\u001fa",""],"projectId":"\u001fbox\u001fp"}`, true, "lists, an empty id left empty"},
		{backendEvent(api.ThreadFixesEvent.Name, []api.ThreadFix{{Path: "/repo", CommentID: 9007199254740993}}), api.ThreadFixesEvent.Name,
			`[{"commentId":9007199254740993,"number":0,"path":"\u001fbox\u001f/repo","threadId":""}]`, true, "nested, numbers kept whole"},
		{backend.Event{Name: api.TerminalExitEvents.Prefix + "s1", Data: json.RawMessage(`{}`)},
			api.TerminalExitEvents.Prefix + backend.Key("box", "s1"), `{}`, true, "an id in the name"},
		{backendEvent(api.WindowCloseEvent.Name, nil), api.WindowCloseEvent.Name, `null`, false, "about the window"},
	} {
		got, applied, err := keyEvent("box", tc.ev)
		if err != nil {
			t.Fatalf("%s: %v", tc.testName, err)
		}
		if applied != tc.applied || got.Name != tc.name || (applied && string(got.Data) != tc.data) {
			t.Errorf("%s: got %s %s applied=%v, want %s %s applied=%v", tc.testName, got.Name, got.Data, applied, tc.name, tc.data, tc.applied)
		}
	}
}
