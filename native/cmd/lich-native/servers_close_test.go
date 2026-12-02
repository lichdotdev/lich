package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// A server project's tab closed while its server is out of reach leaves at
// once, stays closed when the server comes back still listing it as open, is
// offered in Recent and reopens from there. Nothing is closed on the server.
func TestClosingAServerTabWhileItIsAwayHolds(t *testing.T) {
	u, local, events := followingServers(t)
	box := newServerBackend(t)
	key := backend.Key("box", "p")
	events <- backendEvent(api.ServersEvent.Name, []backend.Server{readyOn(box)})
	waitFor(t, "the server's project arrived", func() bool { return slices.Contains(openProjectIDs(u.model), key) })
	u.model.setActiveProject(key)
	u.topbar = &topbar{}
	if _, err := u.model.status.apply(backendEvent(api.SessionStatusEvent.Name, api.SessionStatus{ID: backend.Key("box", "s1"), State: statusBusy}), time.Now()); err != nil {
		t.Fatal(err)
	}

	box.goAway()
	events <- backendEvent(api.ServersEvent.Name, []backend.Server{savedBox(api.ServerReconnecting)})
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
	events <- backendEvent(api.ServersEvent.Name, []backend.Server{readyOn(back)})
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

// A close the server never answered, the connection gone under it, closes the
// tab here; one the server refused stays a refusal.
func TestAServerCloseThatCannotArriveClosesHere(t *testing.T) {
	u, _, box := twoBackends(t)
	key := backend.Key("box", "p")
	box.failing.Store(api.StoreCloseProject.Name, true)
	u.closeProject(key)
	box.await(t, api.StoreCloseProject.Name)
	if !slices.Contains(openProjectIDs(u.model), key) {
		t.Fatal("a close the server refused took the tab")
	}

	box.goAway()
	u.closeProject(key)
	waitFor(t, "the tab left", func() bool { return !slices.Contains(openProjectIDs(u.model), key) })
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
