package main

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// Edit… saves the server in place, under its id, and connects to nothing.
func TestEditingAServerSavesItInPlace(t *testing.T) {
	u, local := newGateWindow(t)
	local.answer["servers.Save"] = savedBox(api.ServerDisconnected)
	d := &dialogDriver{now: time.Unix(0, 0), draw: func(gtx C) { u.layoutServers(gtx, u.theme) }}
	u.startServerEdit(savedBox(api.ServerDisconnected))
	if got := u.servers.add.host.Text(); got != "ana@10.0.4.12" {
		t.Fatalf("Edit opened on host %q", got)
	}
	u.servers.add.name.SetText("work")
	d.open()
	d.press(t, &u.servers.add.add)
	if got := local.await(t, api.ServersSave.Name); got != `[{"id":"box","name":"work","destination":"ana@10.0.4.12"}]` {
		t.Errorf("saved %s", got)
	}
	waitFor(t, "the save landed", func() bool {
		u.servers.add.mu.Lock()
		defer u.servers.add.mu.Unlock()
		return u.servers.add.saved != ""
	})
	d.frame()
	if u.servers.add.open || u.servers.open.open {
		t.Error("Edit stayed open, or went on to Open folder")
	}
	noCall(t, local, api.ServersConnect.Name)
}

// Stop asks first, with the sessions the window holds there, and then stops
// lich on the window's own backend.
func TestStoppingAServerAsksThenStops(t *testing.T) {
	u, local := newGateWindow(t)
	u.model.remotes.set([]backend.Server{savedBox(api.ServerReady)})
	u.model.mu.Lock()
	u.model.projects = append(u.model.projects, backend.Project{ID: backend.Key("box", "p"),
		Sessions: []backend.Session{{ID: backend.Key("box", "a")}, {ID: backend.Key("box", "b")}}})
	u.model.mu.Unlock()
	if got := stopBody(savedBox(api.ServerReady), u.model.serverSessions("box")); !strings.Contains(got, "2 sessions") {
		t.Errorf("Stop says %q, want the 2 sessions it ends", got)
	}
	d := &dialogDriver{now: time.Unix(0, 0), draw: func(gtx C) { u.layoutServers(gtx, u.theme) }}
	u.servers.settings.stop.begin("box")
	d.open()
	d.press(t, &u.servers.settings.stop.cancel)
	noCall(t, local, api.ServersStop.Name)

	u.servers.settings.stop.begin("box")
	d.open()
	d.press(t, &u.servers.settings.stop.stop)
	if got := local.await(t, api.ServersStop.Name); got != `[{"id":"box"}]` {
		t.Errorf("stopped %s", got)
	}
}

func TestStopBodySaysWhatEnds(t *testing.T) {
	for _, tc := range []struct {
		state    string
		sessions int
		want     string
	}{
		{api.ServerReady, 1, "The session running there ends with it."},
		{api.ServerReady, 3, "The 3 sessions running there end with it."},
		{api.ServerReady, 0, "No session runs there."},
		{api.ServerDisconnected, 0, "Every session running there ends with it."},
		{api.ServerFailed, 2, "Every session running there ends with it."},
	} {
		if got := stopBody(savedBox(tc.state), tc.sessions); got != tc.want {
			t.Errorf("stopBody(%s, %d) = %q, want %q", tc.state, tc.sessions, got, tc.want)
		}
	}
}

// Disconnect and Remove act on the window's own backend, by the server's id.
func TestDisconnectAndRemoveReachTheWindowsBackend(t *testing.T) {
	u, local := newGateWindow(t)
	u.changeServer(savedBox(api.ServerReady), u.client.DisconnectServer)
	if got := local.await(t, api.ServersDisconnect.Name); got != `[{"id":"box"}]` {
		t.Errorf("disconnected %s", got)
	}
	u.changeServer(savedBox(api.ServerDisconnected), u.client.DeleteServer)
	if got := local.await(t, api.ServersDelete.Name); got != `[{"id":"box"}]` {
		t.Errorf("removed %s", got)
	}
}

func TestServerSeenLine(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	if got := serverSeenLine(api.ServerSeen{}, now); got != "" {
		t.Errorf("a server never reached reads %q", got)
	}
	seen := api.ServerSeen{At: now.Add(-2 * time.Hour), Version: "0.95.0"}
	if got := serverSeenLine(seen, now); got != "lich 0.95.0 · connected 2h ago" {
		t.Errorf("seen line = %q", got)
	}
}

func TestServerDownIsAConnectionNothingHolds(t *testing.T) {
	for state, want := range map[string]bool{
		api.ServerDisconnected: true, api.ServerFailed: true, api.ServerOutdated: true,
		api.ServerConnecting: false, api.ServerReady: false, api.ServerReconnecting: false,
	} {
		if got := serverDown(state); got != want {
			t.Errorf("serverDown(%s) = %v, want %v", state, got, want)
		}
	}
}
