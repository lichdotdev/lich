package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// boxSettings is twoBackends with Settings wired as the window wires it and
// the server "box" saved as devbox and ready, once the window's read of the
// server is done: the calls it made are drained.
func boxSettings(t *testing.T) (u *window, local *flakyBackend, box *serverBackend) {
	t.Helper()
	u, local, box = twoBackends(t)
	u.bindSettingsMachines()
	u.model.remotes.set([]backend.Server{{ID: "box", Name: "devbox", Destination: "me@box", State: api.ServerReady}})
	waitFor(t, "the server's providers were read", func() bool { return u.model.providersOn("box").snapshot().loaded })
	for len(box.calls) > 0 {
		<-box.calls
	}
	return u, local, box
}

// The scope menu lists this computer, each server the window reaches, then
// the projects, a server's under its key; a server out of reach is left out.
func TestTheScopeMenuListsTheServers(t *testing.T) {
	u, _, _ := boxSettings(t)
	s := u.settings
	s.projects = []settingsProject{{id: "p", name: "repo"}, {id: backend.Key("box", "p"), name: "repo", server: "devbox"}}
	var ids []string
	for _, p := range s.scopeEntries() {
		ids = append(ids, p.id)
	}
	if want := []string{"", serverScope("box"), "p", backend.Key("box", "p")}; !slices.Equal(ids, want) {
		t.Errorf("scope entries %q, want %q", ids, want)
	}
	if got := s.scopeNote(settingsProject{}, nil); got != "This computer" {
		t.Errorf("Global's note is %q with a server listed", got)
	}
	u.model.setServerReconnecting("box", true)
	if got := s.scopeServers(); len(got) != 0 {
		t.Errorf("a reconnecting server is listed: %+v", got)
	}
	// The contract changed: only the selected server stays in the menu during a drop.
	s.scope = serverScope("box")
	if s.scopeOf().name != "devbox" || s.reachable("box") {
		t.Errorf("selected offline server: %+v", s.scopeEntries())
	}
}

// A server's scope writes its settings to that server's lich, as its own
// Global, and reads its providers there; the window's backend hears nothing.
func TestAServerScopeWritesToItsLich(t *testing.T) {
	u, local, box := boxSettings(t)
	s := u.settings
	s.show(serverScope("box"), nil)
	if s.scope != serverScope("box") || s.shownServer != "box" {
		t.Fatalf("scope %q on %q, want the server's", s.scope, s.shownServer)
	}
	box.await(t, api.ProvidersDetect.Name)
	waitFor(t, "the server's sandbox was read", func() bool { return s.sandbox.snapshot().loaded })

	s.writeSandbox(sshAgentKey, "true")
	if got := box.await(t, api.StoreSetSetting.Name); !strings.Contains(got, `"projectId":""`) || !strings.Contains(got, sshAgentKey) {
		t.Errorf("the server got %s, want its Global", got)
	}
	s.setProviderEnabled("claude", false)
	box.await(t, api.StoreSetSetting.Name)
	noCall(t, local.gateBackend, api.StoreSetSetting.Name)
	noCall(t, local.gateBackend, api.ProvidersDetect.Name)
	if s.providers.book == u.model.providers {
		t.Error("the server's scope reads the window's own providers")
	}

	s.show("", nil)
	if s.providers.book != u.model.providers || s.shownServer != "" {
		t.Error("back on Global, the pages still read the server's providers")
	}
}

// A remote project's scope reads its settings from its server, by the id that
// server knows.
func TestARemoteProjectScopeReadsFromItsServer(t *testing.T) {
	u, local, box := boxSettings(t)
	if _, err := loadScopedValues(t.Context(), u.client, []settingsProject{{id: backend.Key("box", "p")}}); err != nil {
		t.Fatal(err)
	}
	if got := box.await(t, api.StoreGetSetting.Name); !strings.Contains(got, `"projectId":"p"`) {
		t.Errorf("the server got %s, want its own project id", got)
	}
	noCall(t, local.gateBackend, api.StoreGetSetting.Name)
}

// The window's own book never asks its backend about a server's project.
func TestTheLocalBookReadsOnlyItsOwnProjects(t *testing.T) {
	u, local, _ := boxSettings(t)
	u.model.providers.noteProjects(u.model.projects)
	if err := u.model.providers.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case call := <-local.calls:
			if strings.Contains(call, "\\u001f") {
				t.Errorf("the window's backend was asked about a server's key: %s", call)
			}
			continue
		default:
		}
		break
	}
}

// Window-only pages exist only in this computer's Global: neither a server's
// nor a project of either machine has them.
func TestWindowPagesStayOnThisComputer(t *testing.T) {
	server := serverScope("box")
	for _, c := range []struct {
		section, scope string
		want           bool
	}{
		{sectionAppearance, "", true},
		{sectionAppearance, server, false},
		{sectionGeneral, server, false},
		{sectionServers, server, false},
		{sectionProviders, server, true},
		{sectionSandbox, server, true},
		{sectionVersionControl, server, true},
		{sectionAppearance, backend.Key("box", "p"), false},
		{sectionServices, backend.Key("box", "p"), true},
	} {
		if got := shownIn(c.section, c.scope); got != c.want {
			t.Errorf("shownIn(%s, %q) = %v, want %v", c.section, c.scope, got, c.want)
		}
	}
}

// A server's Global counts as overridden only by that server's projects.
func TestAServerGlobalIsOverriddenOnlyByItsProjects(t *testing.T) {
	e := settingEntry{key: sshAgentKey, scope: scopeOverridable}
	projects := []settingsProject{{id: "p", name: "local"}, {id: backend.Key("box", "p"), name: "remote"}}
	values := scopedValues{sshAgentKey: {"p": "true"}}
	if got := rowKindOf(e, serverScope("box"), projects, values); got != rowPlain {
		t.Errorf("a local project's value overrides the server's Global: %v", got)
	}
	if got := overriders(e, "", projects, values); !slices.Equal(got, []string{"local"}) {
		t.Errorf("this computer's Global is overridden by %q", got)
	}
}

// A sign-in on a server runs where it cannot open a browser or reach its
// localhost: each provider's command as it is typed there.
func TestServerLoginLines(t *testing.T) {
	for _, c := range []struct{ kind, want string }{
		{claudeKind, "claude auth login"},
		{codexKind, "codex login --device-auth"},
		{ompKind, "omp login"},
		{opencodeKind, "opencode auth login"},
		{cursorKind, "NO_OPEN_BROWSER=1 cursor-agent login"},
		{kiroKind, "kiro-cli login --use-device-flow"},
	} {
		line := strings.TrimSuffix(strings.TrimPrefix(c.want, "NO_OPEN_BROWSER=1 "), " --use-device-flow")
		if got := serverLoginLine(c.kind, line); got != c.want {
			t.Errorf("%s on a server types %q, want %q", c.kind, got, c.want)
		}
	}
}

// Codex on a server signs in from the dialog, run by the server's lich: its
// device flow needs no browser on the server's machine.
func TestCodexSignsInOnAServerFromTheDialog(t *testing.T) {
	u, _, box := boxSettings(t)
	s := u.settings
	s.show(serverScope("box"), nil)
	s.providers.profiles(codexKind).openTerminal = func(server, command string) bool {
		t.Errorf("the login was typed into a terminal on %q: %s", server, command)
		return true
	}
	s.startLogin(s.providers.profiles(codexKind), backend.Profile{Slug: "work"}, nil)
	deadline := time.After(10 * time.Second)
	for {
		select {
		case call := <-box.calls:
			if strings.HasPrefix(call, "codexprofile.Login ") {
				return
			}
		case <-deadline:
			t.Fatal("the dialog never asked box's lich to log in")
		}
	}
}

// A login event from a server reaches Settings as that server's, and a
// window-side login of the same provider is left alone.
func TestAServerLoginEventIsThatServers(t *testing.T) {
	u, _, box := boxSettings(t)
	heard := make(chan string, 2)
	u.model.loginProgress = func(server, kind string, _ backend.ProfileLogin) { heard <- server + "/" + kind }
	box.push <- backendEvent(api.ClaudeProfileLoginEvent.Name, backend.ProfileLogin{Profile: "work", URL: "https://claude.ai/x"})
	if got := <-heard; got != "box/claude" {
		t.Errorf("the login step was heard as %q", got)
	}
}

func serverSettingsFrames(u *window, scope string) (*frameRig, *[]settingsProject) {
	s := u.settings
	projects := []settingsProject{{id: backend.Key("box", "p"), name: "repo", server: "devbox"}}
	r := newFrameRig(rigWindow, nil)
	s.root, s.invalidate = new(ui.Root), r.invalidate
	s.serverRows = u.serverSettingsRows
	r.draw = func(gtx C, th *ui.Theme) {
		s.root.Layout(gtx, func(gtx C) D {
			s.layoutSandboxDialog(gtx, th)
			s.layout(gtx, th, projects)
			return D{Size: gtx.Constraints.Max}
		})
	}
	s.show(scope, projects)
	s.section = sectionSandbox
	return r, &projects
}

func TestSettingsServerDrop(t *testing.T) {
	for name, id := range map[string]string{"Global": "", "project": "p"} {
		t.Run(name, func(t *testing.T) {
			u, local, box := boxSettings(t)
			s := u.settings
			scope := backend.Key("box", id)
			r, projects := serverSettingsFrames(u, scope)
			waitFor(t, "sandbox loaded", func() bool { return s.sandbox.snapshot().loaded })
			r.frames(3)
			s.chooseRung(launchProvider{id: claudeKind, name: "Claude Code"}, rungAsk, rungOff)
			s.sandbox.confirm.Click()
			u.model.setServerReconnecting("box", true)
			r.frames(4)
			s.writeSandbox(sshAgentKey, "true")
			s.choose(C{}, settingHit{section: sectionProviders})
			r.frames(2)
			if s.scope != scope || !r.shows("Reconnecting to devbox…") || s.section != sectionProviders {
				t.Errorf("drop: scope %q, want %q and reconnecting", s.scope, scope)
			}
			noCall(t, local.gateBackend, api.StoreSetSetting.Name)
			noCall(t, box.gateBackend, api.StoreSetSetting.Name)
			u.model.setServerReconnecting("box", false)
			r.frames(4)
			if s.scope != scope || s.machine().Server() != "box" || r.shows("Reconnecting to devbox…") || s.sandbox.asking {
				t.Errorf("return: scope %q on %q", s.scope, s.machine().Server())
			}
			u.model.remotes.set([]backend.Server{{ID: "box", Name: "devbox", State: api.ServerFailed}})
			*projects = nil
			r.frames(3)
			if s.scope != scope || !r.shows("Not connected to devbox") || !r.shows("Open Servers") {
				t.Error("missing Servers action")
			}
			u.model.remotes.set(nil)
			r.frames(3)
			if s.scope != "" || s.section != sectionServers {
				t.Errorf("removed: %q on %q", s.section, s.scope)
			}
		})
	}
}

func TestSettingsRemoteTabClosed(t *testing.T) {
	for name, outage := range map[string]bool{"server up": false, "during the outage": true} {
		t.Run(name, func(t *testing.T) {
			u, local, box := boxSettings(t)
			s := u.settings
			scope := backend.Key("box", "p")
			r, projects := serverSettingsFrames(u, scope)
			waitFor(t, "sandbox loaded", func() bool { return s.sandbox.snapshot().loaded })
			r.frames(3)
			if outage {
				u.model.setServerReconnecting("box", true)
				r.frames(3)
			}
			*projects = nil
			r.frames(3)
			if outage {
				if s.scope != scope || !r.shows("Reconnecting to devbox…") {
					t.Errorf("outage: scope %q, want %q and reconnecting", s.scope, scope)
				}
				u.model.setServerReconnecting("box", false)
				r.frames(4)
			}
			if s.scope != serverScope("box") || s.section != sectionSandbox {
				t.Errorf("closed: %q on %q, want the server's Global", s.section, s.scope)
			}
			waitFor(t, "the server's sandbox was read", func() bool { return s.sandbox.snapshot().loaded })
			s.writeSandbox(sshAgentKey, "true")
			box.await(t, api.StoreSetSetting.Name)
			noCall(t, local.gateBackend, api.StoreSetSetting.Name)
		})
	}
}

func TestStoppedServerOpensServers(t *testing.T) {
	for _, state := range []string{api.ServerDisconnected, api.ServerOutdated, api.ServerFailed} {
		t.Run(state, func(t *testing.T) {
			u, _, _ := boxSettings(t)
			r, _ := serverSettingsFrames(u, serverScope("box"))
			u.model.remotes.set([]backend.Server{{ID: "box", Name: "devbox", State: state}})
			r.frames(3)
			r.queueClick(r.at(t, "Open Servers"))
			r.frames(3)
			if s := u.settings; s.scope != "" || s.section != sectionServers {
				t.Errorf("Open Servers: %q on %q", s.section, s.scope)
			}
		})
	}
}
