package main

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// savedBox is a saved server "box" in state.
func savedBox(state string) backend.Server {
	return backend.Server{ID: "box", Name: "devbox", Destination: "ana@10.0.4.12", State: state}
}

// readyOn is server "box", ready at box's port.
func readyOn(box *serverBackend) backend.Server {
	s := savedBox(api.ServerReady)
	rt := runtimeOf(box.srv)
	s.Port, s.Token = rt.Port, rt.Token
	return s
}

// followingServers is a window attached to its own backend that applies the
// servers events it is handed the way /events does.
func followingServers(t *testing.T) (*window, *flakyBackend, chan backend.Event) {
	t.Helper()
	u, local, cancel := newReconnectWindow(t)
	t.Cleanup(cancel)
	local.attached(t, u)
	u.model.remotesChanged = func() { go u.syncServers() }
	events := make(chan backend.Event, 4)
	go u.model.follow(u.ctx, events)
	return u, local, events
}

// A server the servers event says is ready is attached and read; one that
// goes down is let go, and its projects leave the window.
func TestTheWindowHoldsTheServersThatAreReady(t *testing.T) {
	u, _, events := followingServers(t)
	box := newServerBackend(t)

	events <- backendEvent(api.ServersEvent.Name, []backend.Server{savedBox(api.ServerInstalling)})
	waitFor(t, "the store took the event", func() bool { s, _ := u.model.remotes.byID("box"); return s.State == api.ServerInstalling })
	if box.accepted.Load() != 0 {
		t.Fatal("the window attached to a server still installing")
	}

	events <- backendEvent(api.ServersEvent.Name, []backend.Server{readyOn(box)})
	waitFor(t, "the server's project arrived", func() bool { return slices.Contains(openProjectIDs(u.model), backend.Key("box", "p")) })

	events <- backendEvent(api.ServersEvent.Name, []backend.Server{savedBox(api.ServerDisconnected)})
	waitFor(t, "the server's project left", func() bool { return !slices.Contains(openProjectIDs(u.model), backend.Key("box", "p")) })
	if _, held := u.model.serverRuntime("box"); held {
		t.Error("a disconnected server is still held")
	}
}

// A server reconnecting keeps its attachment, whose own sockets redial; one
// that comes back on another port is attached there.
func TestAReconnectingServerStaysHeldUntilItMoves(t *testing.T) {
	u, _, events := followingServers(t)
	box := newServerBackend(t)
	events <- backendEvent(api.ServersEvent.Name, []backend.Server{readyOn(box)})
	waitFor(t, "the server attached", func() bool { _, held := u.model.serverRuntime("box"); return held })

	events <- backendEvent(api.ServersEvent.Name, []backend.Server{savedBox(api.ServerReconnecting)})
	time.Sleep(20 * time.Millisecond)
	if _, held := u.model.serverRuntime("box"); !held {
		t.Fatal("a reconnecting server was let go")
	}
	tabs, _ := u.model.projectTabs()
	if i := slices.IndexFunc(tabs, func(t projectTab) bool { return t.server == "box" }); i < 0 || !tabs[i].detached || tabs[i].host != "devbox" {
		t.Errorf("the server's tab reads %+v, want devbox, detached", tabs)
	}

	moved := newServerBackend(t)
	events <- backendEvent(api.ServersEvent.Name, []backend.Server{readyOn(moved)})
	waitFor(t, "the server attached on its new port", func() bool { rt, _ := u.model.serverRuntime("box"); return rt == runtimeOf(moved.srv) })
}

// Open on a server adds the folder the server names as a project there, under
// its own ids, and puts its key on screen.
func TestOpeningAFolderOnAServerAddsItThere(t *testing.T) {
	u, local, box := twoBackends(t)
	box.answer["project.Folders"] = backend.Folders{Project: api.OpenedProject{ID: "p", Name: "repo", Path: "/repo"}}

	key, err := u.adoptOn("box", "~/repo")
	if err != nil {
		t.Fatal(err)
	}
	if got := box.await(t, api.ProjectFolders.Name); got != `[{"path":"~/repo"}]` {
		t.Errorf("asked the server for %s", got)
	}
	if got := box.await(t, api.StoreAddProject.Name); got != `[{"id":"p","name":"repo","path":"/repo"}]` {
		t.Errorf("added %s on the server, want its own ids", got)
	}
	if key != backend.Key("box", "p") {
		t.Errorf("opened %q", key)
	}
	noCall(t, local.gateBackend, api.StoreAddProject.Name)
}

// A question ssh asks is answered once, on the window's own backend.
func TestAnSSHQuestionIsAnsweredOnce(t *testing.T) {
	u, local := newGateWindow(t)
	s := savedBox(api.ServerConnecting)
	s.Question = &api.ServerQuestion{ID: "q1", Prompt: "ana@10.0.4.12's password: "}
	u.model.remotes.set([]backend.Server{s})
	d := &dialogDriver{now: time.Unix(0, 0), draw: func(gtx C) { u.layoutServers(gtx, u.theme) }}
	d.open()
	if !u.servers.ask.open {
		t.Fatal("the question did not open")
	}
	u.servers.ask.secret.SetText("hunter2")
	d.press(t, &u.servers.ask.ok)
	if got := local.await(t, api.ServersAnswer.Name); got != `[{"id":"q1","answer":"hunter2","cancel":false}]` {
		t.Errorf("answered %s", got)
	}
	d.frame()
	if u.servers.ask.open {
		t.Error("an answered question opened again before the event took it away")
	}
}

// An outdated server asks before Update, and Update is what replaces it.
func TestAnOutdatedServerAsksBeforeUpdating(t *testing.T) {
	u, local := newGateWindow(t)
	s := savedBox(api.ServerOutdated)
	s.Version, s.Sessions = "0.9.0", 2
	u.model.remotes.set([]backend.Server{s})
	u.openServerFolder("box")
	local.await(t, api.ServersConnect.Name)
	d := &dialogDriver{now: time.Unix(0, 0), draw: func(gtx C) { u.layoutServers(gtx, u.theme) }}
	d.open()
	d.press(t, &u.servers.outdated.update)
	if got := local.await(t, api.ServersUpdate.Name); got != `[{"id":"box"}]` {
		t.Errorf("updated %s", got)
	}
}

func TestServerStoreFlowsHelpers(t *testing.T) {
	held := func(id string) (backend.Runtime, bool) { return backend.Runtime{Port: 1}, id == "b" }
	list := []backend.Server{
		{ID: "a", State: api.ServerReady, Port: 7, Token: "t"},
		{ID: "b", State: api.ServerReconnecting},
		{ID: "c", State: api.ServerReconnecting},
		{ID: "d", State: api.ServerFailed},
	}
	want := map[string]backend.Runtime{"a": {Port: 7, Token: "t"}, "b": {Port: 1}}
	got := serverWants(list, held)
	if len(got) != len(want) || got["a"] != want["a"] || got["b"] != want["b"] {
		t.Errorf("serverWants = %+v, want %+v", got, want)
	}
}

func TestHostAndFolderMatches(t *testing.T) {
	hosts := []backend.SSHHost{{Name: "devbox", User: "ana", HostName: "10.0.4.12"}, {Name: "dev-staging"}, {Name: "gpu-box"}}
	if got := hostMatches(hosts, "DEV"); len(got) != 2 || got[0].Name != "devbox" {
		t.Errorf("hostMatches(DEV) = %+v", got)
	}
	if got := hostMatches(hosts, "devbox"); len(got) != 0 {
		t.Errorf("a host typed in full is still suggested: %+v", got)
	}
	if hostDetail(hosts[0]) != "ana@10.0.4.12" || hostDetail(hosts[1]) != "" {
		t.Error("hostDetail")
	}
	for typed, want := range map[string][2]string{"~/src/ap": {"~/src/", "ap"}, "~/": {"~/", ""}, "/": {"/", ""}, "src": {"", "src"}} {
		if dir, prefix := typedFolder(typed); dir != want[0] || prefix != want[1] {
			t.Errorf("typedFolder(%q) = %q, %q", typed, dir, prefix)
		}
	}
	folders := []string{".cache", "Api", "api-gateway", "billing"}
	if got := folderMatches(folders, "ap"); !slices.Equal(got, []string{"Api", "api-gateway"}) {
		t.Errorf("folderMatches(ap) = %q", got)
	}
	if got := folderMatches(folders, ""); slices.Contains(got, ".cache") {
		t.Error("a hidden folder listed before a dot was typed")
	}
	if got := folderMatches(folders, "."); !slices.Equal(got, []string{".cache"}) {
		t.Errorf("folderMatches(.) = %q", got)
	}
}

func TestConnectSteps(t *testing.T) {
	type step = connectStep
	cases := []struct {
		name      string
		s         backend.Server
		installed bool
		at        string
		want      []step
	}{
		{"connecting", savedBox(api.ServerConnecting), false, "", []step{{stepSignIn, stepRunning}, {stepStart, stepTodo}}},
		{"installing", savedBox(api.ServerInstalling), true, "", []step{{stepSignIn, stepDone}, {stepInstall, stepRunning}, {stepStart, stepTodo}}},
		{"starting after an install", savedBox(api.ServerStarting), true, "", []step{{stepSignIn, stepDone}, {stepInstall, stepDone}, {stepStart, stepRunning}}},
		{"failed signing in", savedBox(api.ServerFailed), false, api.ServerConnecting, []step{{stepSignIn, stepFailed}, {stepStart, stepTodo}}},
		{"failed installing", savedBox(api.ServerFailed), true, api.ServerInstalling, []step{{stepSignIn, stepDone}, {stepInstall, stepFailed}, {stepStart, stepTodo}}},
		{"failed before any step", savedBox(api.ServerFailed), false, "", []step{{stepSignIn, stepFailed}, {stepStart, stepTodo}}},
	}
	for _, tc := range cases {
		if got := connectSteps(tc.s, tc.installed, tc.at); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	s := savedBox(api.ServerInstalling)
	s.Received, s.Total = 14<<20, 31<<20
	if got := installProgress(s); !strings.Contains(got, "/") || installProgress(savedBox(api.ServerInstalling)) != "" {
		t.Errorf("installProgress = %q", got)
	}
}

func TestQuestionAndOutdatedText(t *testing.T) {
	trust := api.ServerQuestion{Confirm: true, Prompt: "The authenticity of host 'devbox' can't be established.\nED25519 key fingerprint is SHA256:p2Qx7cW9vR1kZt0yHq3m.\nAre you sure you want to continue connecting (yes/no/[fingerprint])? "}
	if _, _, detail := askText("devbox", trust); detail != "ED25519 SHA256:p2Qx7cW9vR1kZt0yHq3m" {
		t.Errorf("trust detail %q", detail)
	}
	if title, _, detail := askText("devbox", api.ServerQuestion{Prompt: "ana@10.0.4.12's password: "}); !strings.Contains(title, "ana@10.0.4.12") || detail != "" {
		t.Errorf("password reads %q / %q", title, detail)
	}
	if _, _, detail := askText("devbox", api.ServerQuestion{Prompt: "Enter passphrase for key '/k': "}); detail != "Enter passphrase for key '/k':" {
		t.Errorf("another secret's detail %q", detail)
	}
	asked := savedBox(api.ServerConnecting)
	asked.Question = &api.ServerQuestion{ID: "q"}
	if _, ok := pendingQuestion([]backend.Server{savedBox(api.ServerReady), asked}, map[string]bool{}); !ok {
		t.Error("an open question is not pending")
	}
	if _, ok := pendingQuestion([]backend.Server{asked}, map[string]bool{"q": true}); ok {
		t.Error("an answered question is still pending")
	}
	s := savedBox(api.ServerOutdated)
	s.Version, s.Sessions = "0.9.0", 2
	if got := outdatedBody(s); !strings.Contains(got, "2 sessions") || !strings.Contains(got, "0.9.0") {
		t.Errorf("outdated body %q", got)
	}
	s.Sessions = api.ServerSessionsUnknown
	if got := outdatedBody(s); strings.Contains(got, "-1") {
		t.Errorf("unknown sessions read %q", got)
	}
}

// A server's closed projects reach the menu under its keys, with their
// missing check asked of the server itself.
func TestClosedProjectsIncludeTheServers(t *testing.T) {
	u, local, box := twoBackends(t)
	box.answer[api.StoreRecentProjects.Name] = []backend.RecentProject{{ID: "q", Name: "api", Path: "/srv/api"}}
	box.answer[api.ProjectMissing.Name] = []string{"/srv/api"}
	got, err := fetchClosed(t.Context(), u.client, "", func(closedAnswer) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.rows) != 1 || got.rows[0].ID != backend.Key("box", "q") || !got.missing[backend.Key("box", "/srv/api")] {
		t.Errorf("closed projects %+v", got)
	}
	if args := box.await(t, api.ProjectMissing.Name); args != `[{"paths":["/srv/api"]}]` {
		t.Errorf("the server was asked about %s", args)
	}
	noCall(t, local.gateBackend, api.ProjectMissing.Name)
}

func TestRemoteTabPathAndCover(t *testing.T) {
	tab := projectTab{ID: backend.Key("box", "p"), Path: backend.Key("box", "/home/ana/api"), server: "box", host: "devbox", destination: "ana@10.0.4.12", detached: true}
	if got := tabPath(tab); got != "ana@10.0.4.12 · /home/ana/api" {
		t.Errorf("tabPath = %q", got)
	}
	if _, ok := detachedTab([]projectTab{tab}, tab.ID); !ok {
		t.Error("a detached server's tab is not covered")
	}
	tab.detached = false
	if _, ok := detachedTab([]projectTab{tab}, tab.ID); ok {
		t.Error("an attached server's tab is covered")
	}
}

// A directory read with nothing to list says so under the field, and one that
// matches nothing typed says that instead.
func TestAServerFolderListWithNothingSaysSo(t *testing.T) {
	cases := []struct{ path, note string }{
		{"~/", "No folder here."},
		{"~/zz", "No folder matches."},
	}
	for _, c := range cases {
		u := &window{model: newModel(nil, func() {})}
		u.model.remotes.set([]backend.Server{savedBox(api.ServerReady)})
		o := &u.servers.open
		o.start("box")
		o.path.SetText(c.path)
		o.listing = folderListing{asked: "~/", read: true, dir: "~/"}
		r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) {
			u.theme = th
			u.layoutServerOpen(gtx, th)
		})
		r.frames(3)
		if !r.shows(c.note) {
			t.Errorf("%s: %q is not drawn:\n%s", c.path, c.note, r.drawn())
		}
	}
}

func TestAServerFolderRowIsAListRow(t *testing.T) {
	var o serverOpen
	var got, want int
	r := newFrameRig(image.Pt(400, 200), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		got, want = o.folderRow(gtx, th, 0, "api").Size.Y, gtx.Dp(ui.RowHeight)
	})
	r.frames(1)
	if got != want {
		t.Errorf("folder row is %d tall, want %d", got, want)
	}
}

// folderDialog is "Open folder on" box as drawn, over a ready server.
func folderDialog(u *window) *frameRig {
	u.model.remotes.set([]backend.Server{savedBox(api.ServerReady)})
	u.servers.open.start("box")
	return newFrameRig(rigWindow, func(gtx C, th *ui.Theme) {
		u.theme = th
		u.layoutServerOpen(gtx, th)
	})
}

// Why Open refused stays said while the folder typed next is being read.
func TestARefusedOpenStaysSaidWhileAFolderLoads(t *testing.T) {
	u := &window{model: newModel(nil, func() {})}
	r := folderDialog(u)
	o := &u.servers.open
	o.path.SetText("/srv/nope/")
	o.listing, o.failure = folderListing{asked: "/srv/nope/", dir: "~/"}, "no such folder"
	r.frames(3)
	if !r.shows("no such folder") {
		t.Errorf("the refusal is not drawn:\n%s", r.drawn())
	}
}

// A folder with only hidden ones is not empty: typing a dot lists them.
func TestOnlyHiddenFoldersAreNotNoFolder(t *testing.T) {
	u, _, box := twoBackends(t)
	box.answer[api.ProjectFolders.Name] = backend.Folders{Folders: []string{".ssh"}}
	r := folderDialog(u)
	r.settle(t)
	box.await(t, api.ProjectFolders.Name)
	u.servers.open.path.SetText("~/.")
	r.waitFor(t, ".ssh")
	u.servers.open.path.SetText("~/")
	r.frames(3)
	if r.shows("No folder here.") {
		t.Errorf("a folder with a hidden one is called empty:\n%s", r.drawn())
	}
}

// A name typed with no slash narrows the start folder's read as "~/zz" does.
func TestANameWithNoSlashThatMatchesNothingSaysSo(t *testing.T) {
	u, _, box := twoBackends(t)
	box.answer[api.ProjectFolders.Name] = backend.Folders{Folders: []string{"api"}}
	r := folderDialog(u)
	r.waitFor(t, "api")
	u.servers.open.path.SetText("zz")
	r.waitFor(t, "No folder matches.")
}
