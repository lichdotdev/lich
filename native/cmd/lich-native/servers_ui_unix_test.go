//go:build !windows

package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// The Add dialog saves the server on the window's own backend and connects
// to it from the dialog that opens next.
func TestAddingAServerSavesAndConnects(t *testing.T) {
	u, local := newGateWindow(t)
	local.answer["servers.Save"] = savedBox(api.ServerDisconnected)
	d := &dialogDriver{now: time.Unix(0, 0), draw: func(gtx C) { u.layoutServers(gtx, u.theme) }}
	u.startServerAdd()
	u.servers.add.host.SetText("devbox")
	d.open()
	d.press(t, &u.servers.add.add)
	if got := local.await(t, api.ServersSave.Name); got != `[{"id":"","name":"","destination":"devbox"}]` {
		t.Errorf("saved %s", got)
	}
	waitFor(t, "the save landed", func() bool {
		u.servers.add.mu.Lock()
		defer u.servers.add.mu.Unlock()
		return u.servers.add.saved != ""
	})
	d.frame()
	if got := local.await(t, api.ServersConnect.Name); got != `[{"id":"box"}]` {
		t.Errorf("connected %s", got)
	}
	if u.servers.add.open || !u.servers.open.open || u.servers.open.id != "box" {
		t.Error("Add server did not hand over to Open folder")
	}
}
