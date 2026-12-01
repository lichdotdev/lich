package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func threeProjects() []backend.Project {
	return []backend.Project{
		{ID: "a", Name: "alpha", ActiveSessionID: "a1", Sessions: []backend.Session{{ID: "a1", Label: "A one"}, {ID: "a2", Label: "A two"}}},
		{ID: "b", Name: "beta", ActiveSessionID: "b1", Sessions: []backend.Session{{ID: "b1", Label: "B one"}}},
		{ID: "c", Name: "gamma", ActiveSessionID: "c1", Sessions: []backend.Session{{ID: "c1", Label: "C one"}}},
	}
}

func modelOn(active string) *model {
	m := newModel(nil, func() {})
	m.projects = threeProjects()
	m.setActiveProject(active)
	return m
}

func report(t *testing.T, m *model, id, state string) {
	t.Helper()
	data, _ := json.Marshal(statusEvent{ID: id, State: state})
	if _, err := m.status.apply(backend.Event{Name: api.SessionStatusEvent.Name, Data: data}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestProjectTabsBadgeEveryTabButTheActive(t *testing.T) {
	m := modelOn("a")
	report(t, m, "a1", statusWaiting)
	report(t, m, "b1", statusBusy)
	report(t, m, "c1", statusDone)
	tabs, active := m.projectTabs()
	got := map[string]string{}
	for _, tab := range tabs {
		got[tab.ID] = tab.status
	}
	want := map[string]string{"a": statusNone, "b": statusBusy, "c": statusDone}
	if active != "a" || len(tabs) != 3 || got["a"] != want["a"] || got["b"] != want["b"] || got["c"] != want["c"] {
		t.Errorf("active %q, badges %v; want a and %v", active, got, want)
	}
	m.showHome()
	if tabs, active := m.projectTabs(); active != "" || tabs[0].status != statusWaiting {
		t.Errorf("on Home: active %q, a badges %q; want no active tab and a waiting", active, tabs[0].status)
	}
}

func TestProjectTabsGroupPinnedProjectsFirstWithoutChangingTheirRelativeOrder(t *testing.T) {
	m := modelOn("b")
	m.pinnedProjects = map[string]bool{"a": true, "c": true}
	tabs, active := m.projectTabs()
	ids := make([]string, len(tabs))
	for i, tab := range tabs {
		ids[i] = tab.ID
	}
	if !slices.Equal(ids, []string{"a", "c", "b"}) || active != "b" || !tabs[0].pinned || !tabs[1].pinned || tabs[2].pinned {
		t.Errorf("tabs %+v, active %q; want pinned a,c before b", tabs, active)
	}
	m.setProjectPinned("b", true)
	if got, _ := m.projectTabs(); !slices.Equal([]string{got[0].ID, got[1].ID, got[2].ID}, []string{"a", "b", "c"}) {
		t.Errorf("pinning b did not put it in the pinned group: %+v", got)
	}
	m.setProjectPinned("b", false)
	if got := m.moveProject("c", "a"); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("moving a pinned tab within its group stores %v, want c,a,b", got)
	}
}

func TestPinnedProjectsPersistAsGlobalSetting(t *testing.T) {
	var stored string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rpc/store.SetSetting":
			var args []api.SetSettingOptions
			if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
				t.Errorf("decode SetSetting: %v", err)
			} else if len(args) != 1 || args[0].Key != pinnedProjectsKey || args[0].ProjectID != "" {
				t.Errorf("SetSetting args %+v, want global %s", args, pinnedProjectsKey)
			} else {
				stored = args[0].Value
			}
			_ = json.NewEncoder(w).Encode(nil)
		case "/rpc/store.GetSetting":
			_ = json.NewEncoder(w).Encode(stored)
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := clientOf(srv)
	m := modelOn("a")
	m.client = c
	m.setProjectPinned("a", true)
	m.setProjectPinned("b", true)
	if err := m.persistPinnedProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := loadPinnedProjects(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if !got["a"] || !got["b"] || len(got) != 2 {
		t.Errorf("loaded pinned projects %v, want a and b", got)
	}
}

func TestCloseProjectMovesToItsNeighbour(t *testing.T) {
	cases := []struct {
		name, active, close string
		moved               bool
		next                string
	}{
		{"the middle, active", "b", "b", true, "a"},
		{"the first, active", "a", "a", true, "b"},
		{"a background one", "a", "c", false, ""},
	}
	for _, c := range cases {
		m := modelOn(c.active)
		got, ok := m.closeProject(c.close)
		if !ok || got.moved != c.moved || got.next != c.next {
			t.Errorf("%s: got %+v %v, want moved %v next %q", c.name, got, ok, c.moved, c.next)
		}
		if tabs, _ := m.projectTabs(); len(tabs) != 2 {
			t.Errorf("%s: %d tabs left, want 2", c.name, len(tabs))
		}
	}
	m := modelOn("a")
	m.projects = m.projects[:1]
	if got, _ := m.closeProject("a"); !got.moved || got.next != "" || !slices.Equal(got.sessions, []string{"a1", "a2"}) {
		t.Errorf("closing the last tab: %+v, want Home and its sessions", got)
	}
	if !m.onHome() {
		t.Error("no project left, yet Home is not on screen")
	}
	if _, ok := m.closeProject("gone"); ok {
		t.Error("closed a project that is not open")
	}
}

func TestMoveProjectReordersEveryID(t *testing.T) {
	m := modelOn("a")
	if got := m.moveProject("a", "c"); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("a over c stores %v, want b c a", got)
	}
	if tabs, _ := m.projectTabs(); tabs[0].ID != "b" || tabs[2].ID != "a" {
		t.Errorf("strip is %+v after the move", tabs)
	}
	if got := m.moveProject("b", "b"); got != nil {
		t.Errorf("a drop on itself stores %v, want nothing", got)
	}
}

func TestNotificationsJoinProjectsAndSkipTheFocusedSession(t *testing.T) {
	m := modelOn("a")
	report(t, m, "a1", statusWaiting) // on screen: dropped
	report(t, m, "a2", statusDone)
	report(t, m, "b1", statusWaiting)
	report(t, m, "gone", statusWaiting) // no session: dropped
	report(t, m, "c1", statusBusy)      // not pending
	got := m.notifications()
	want := []notification{
		{pendingStatus{"a2", statusDone}, "a", "alpha", "A two", ""},
		{pendingStatus{"b1", statusWaiting}, "b", "beta", "B one", ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("queue %+v, want %+v", got, want)
	}
	m.showHome()
	if n := len(m.notifications()); n != 3 {
		t.Errorf("on Home the queue has %d rows, want a1 back: nothing is focused", n)
	}
}

func TestDismissReadsAFinishedTurn(t *testing.T) {
	reads := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		reads <- r.URL.Path + " " + string(body)
		_ = json.NewEncoder(w).Encode(nil)
	}))
	defer srv.Close()
	m := modelOn("a")
	m.client = clientOf(srv)
	report(t, m, "b1", statusDone)
	m.dismiss(context.Background(), "b1")
	if len(m.notifications()) != 0 {
		t.Error("a dismissed row is still queued")
	}
	select {
	case got := <-reads:
		if got != `/rpc/store.SetSessionUnread [{"sessionId":"b1","unread":false}]` {
			t.Errorf("called %q, want b1 marked read", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("b1 was never marked read")
	}
}

func TestSaveLastScreenWritesTheWebsRoute(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.URL.Path+" "+string(body))
		_ = json.NewEncoder(w).Encode(nil)
	}))
	defer srv.Close()
	for _, id := range []string{"b", ""} {
		if err := saveLastScreen(context.Background(), clientOf(srv), id); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		`/rpc/store.SetSetting [{"key":"window.lastScreen","projectId":"","value":"/projects/b"}]`,
		`/rpc/store.SetSetting [{"key":"window.lastScreen","projectId":"","value":"/"}]`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("wrote %q, want %q", got, want)
	}
}

func clientOf(srv *httptest.Server) *backend.Client {
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return backend.New(backend.Runtime{Port: port, Token: "tok"})
}

func TestOpenHomeBringsTheHomeProjectBack(t *testing.T) {
	home := backend.Project{ID: "home", Name: "~", Path: "/home/me"}
	state := threeProjects()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var result any
		switch r.URL.Path {
		case "/rpc/store.LoadState":
			result = state
		case "/rpc/project.Home":
			result = home
		case "/rpc/store.AddProject":
			state = append(state, home)
		}
		_ = json.NewEncoder(w).Encode(result)
	}))
	defer srv.Close()
	m := modelOn("a")
	m.launched, m.projects = true, nil
	m.client = clientOf(srv)
	if err := m.openHome(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p, ok := m.project(); !ok || p.ID != home.ID || !m.onHome() {
		t.Errorf("project = %+v, %v, on Home %v; want Home in view", p, ok, m.onHome())
	}
}

func TestOpenHomeSeedsNoSession(t *testing.T) {
	home := backend.Project{ID: "home", Name: "~", Path: "/home/me"}
	state := threeProjects()
	seeded := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var result any
		switch r.URL.Path {
		case "/rpc/store.LoadState":
			result = state
		case "/rpc/project.Home":
			result = home
		case "/rpc/store.AddProject":
			state = append(state, home)
		case "/rpc/store.AddSession":
			seeded = true
		}
		_ = json.NewEncoder(w).Encode(result)
	}))
	defer srv.Close()
	m := modelOn("a")
	m.launched, m.projects = true, nil
	m.client = clientOf(srv)
	if err := m.openHome(context.Background()); err != nil {
		t.Fatal(err)
	}
	if seeded {
		t.Error("openHome seeded a session; the caller opens the one it needs")
	}
}

func TestAProjectTabNamesEachProviderItsSessionsRunOnceAndWhetherOneWorks(t *testing.T) {
	m := newModel(nil, func() {})
	m.projects = []backend.Project{{ID: "p", Name: "p", Sessions: []backend.Session{
		{ID: "s1", Kind: "claude"}, {ID: "s2", Kind: "shell"}, {ID: "s3", Kind: "codex"}, {ID: "s4", Kind: "claude"},
	}}}
	tabs, _ := m.projectTabs()
	if !slices.Equal(tabs[0].agents, []string{"claude", "codex"}) || tabs[0].working {
		t.Errorf("agents %v, working %v; want claude and codex once, no shell, nothing working", tabs[0].agents, tabs[0].working)
	}
	report(t, m, "s2", statusBusy)
	if tabs, _ := m.projectTabs(); tabs[0].working != true {
		t.Error("a busy session left the project not working")
	}
	report(t, m, "s2", statusWaiting)
	if tabs, _ := m.projectTabs(); tabs[0].working {
		t.Error("a session waiting on the user counts as working; the spinner is for a turn running")
	}
}
