package main

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// machinesRead is boxSettings with this computer detecting Claude Code
// installed and the server detecting only Codex and OpenCode, missing, and
// both books read again for it.
func machinesRead(t *testing.T) (u *window, local *flakyBackend, box *serverBackend) {
	t.Helper()
	u, local, box = boxSettings(t)
	local.setAnswer(api.ProvidersDetect.Name, []backend.DetectedProvider{{ID: "claude", Name: "Claude Code", Installed: true, Installable: true}})
	box.setAnswer(api.ProvidersDetect.Name, []backend.DetectedProvider{
		{ID: "codex", Name: "Codex", Installable: true},
		{ID: "opencode", Name: "OpenCode", Installable: true},
	})
	for _, server := range []string{"", "box"} {
		if err := u.model.providersOn(server).reload(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return u, local, box
}

// The Welcome is this computer's: with Settings on a server's scope, it
// decides from this computer's providers and switches them here, and the
// server hears nothing.
func TestTheWelcomeFollowsThisComputer(t *testing.T) {
	for _, c := range []struct {
		name, localDefault string
		open               bool
	}{
		{"a default set here", "claude", false},
		{"no default anywhere", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, local, box := machinesRead(t)
			local.setAnswer(api.StoreGetSetting.Name, c.localDefault)
			if err := u.model.providers.reload(t.Context()); err != nil {
				t.Fatal(err)
			}
			u.settings.show(serverScope("box"), nil)
			box.await(t, api.ProvidersDetect.Name)
			waitFor(t, "the server's scope read its providers", func() bool { return u.settings.providers.book.snapshot().loaded })
			u.decideWelcome()
			if u.welcome.open != c.open {
				t.Fatalf("the Welcome open = %v, want %v", u.welcome.open, c.open)
			}
			if c.open {
				if got := local.await(t, api.StoreSetSetting.Name); got != `[{"key":"provider.claude.enabled","projectId":"","value":"1"}]` {
					t.Errorf("this computer got %s, want Claude Code switched on", got)
				}
			}
			u.settings.providersChanged()
			waitForProviderRead(t, u.settings.providers.book)
			noCall(t, box.gateBackend, api.StoreSetSetting.Name)
		})
	}
}

// A new session's kind and the launch menus follow the shown project's own
// machine: a server with nothing installed opens a shell and lists nothing,
// whatever this computer has.
func TestTheLaunchFollowsTheProjectsMachine(t *testing.T) {
	u, _, _ := machinesRead(t)
	for _, c := range []struct {
		name, project, kind string
		launch              []string
	}{
		{"local", "p", "claude", []string{"claude"}},
		{"server", backend.Key("box", "p"), "shell", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			u.showProject(c.project)
			if got := u.model.newSessionKind(); got != c.kind {
				t.Errorf("a new session spawns %q, want %q", got, c.kind)
			}
			var ids []string
			for _, p := range u.model.launchProviders() {
				ids = append(ids, p.id)
			}
			if !slices.Equal(ids, c.launch) {
				t.Errorf("the launch menus list %q, want %q", ids, c.launch)
			}
		})
	}
}
