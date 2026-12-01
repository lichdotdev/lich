package main

import "testing"

// Windows cannot connect to a server, so Add server opens nothing there.
func TestAddServerOpensNothingOnWindows(t *testing.T) {
	u, _ := newGateWindow(t)
	u.startServerAdd()
	if u.servers.add.open {
		t.Error("Add server opened on Windows, which cannot connect to one")
	}
}
