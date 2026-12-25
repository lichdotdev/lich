package main

import (
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const longPath = "/srv/work/clients/a-rather-long-client-name/repositories/platform/services/notes-api"

// homeRig is a window showing the screen with no project open, two projects
// closed on this computer, the second one's folder gone.
func homeRig(t *testing.T) (*window, *frameRig, *rpcLog) {
	t.Helper()
	rpc := &rpcLog{answer: map[string]any{
		"/rpc/store.RecentProjects": []backend.RecentProject{
			{ID: "x", Name: "ex", Path: longPath}, {ID: "y", Name: "why", Path: "/p/why"},
		},
		"/rpc/store.ClosedProjectCount": 2,
		"/rpc/project.Missing":          []string{"/p/why"},
		"/rpc/project.Exists":           true,
	}}
	r := newFrameRig(rigWindow, nil)
	u := &window{ctx: t.Context(), client: rpc.client(t)}
	u.model = newModel(u.client, r.invalidate)
	u.topbar = newTopbar(&u.root)
	u.topbar.open.closed, u.topbar.open.remotes = u.model.closed, &u.model.remotes
	r.draw = func(gtx C, th *ui.Theme) {
		u.root.Layout(gtx, func(gtx C) D { return u.homeView(gtx, th) })
	}
	r.reading = func() bool { return len(u.model.closed.read("").rows) == 0 }
	return u, r, rpc
}

// addServerAt gives the window a server, "box", answered by handler.
func addServerAt(t *testing.T, u *window, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	at, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(at.Port())
	if _, err := u.client.AddServer("box", backend.Runtime{Port: port, Token: "tok"}); err != nil {
		t.Fatal(err)
	}
}

// drawnContaining is the first label holding part, "" for none.
func drawnContaining(r *frameRig, part string) string {
	for _, n := range r.nodes() {
		if strings.Contains(n.Desc.Label, part) {
			return n.Desc.Label
		}
	}
	return ""
}

func TestNoProjectOpenOffersTheRecentOnes(t *testing.T) {
	_, r, _ := homeRig(t)
	r.settle(t)
	for _, label := range []string{
		i18n.T("shell.home.title"), i18n.T("tabs.openProjectMenu.openFolder"), i18n.T("tabs.openProjectMenu.addServer"),
		i18n.T("shell.home.recent"), "ex", "why", i18n.T("tabs.openProjectMenu.relocate"),
	} {
		if !r.shows(label) {
			t.Errorf("no %q drawn:\n%s", label, r.drawn())
		}
	}
}

func TestARecentPathIsCutInTheMiddle(t *testing.T) {
	_, r, _ := homeRig(t)
	r.size.X = 420
	r.settle(t)
	cut := drawnContaining(r, "…/")
	if cut == "" {
		cut = drawnContaining(r, "…")
	}
	head, tail, ok := strings.Cut(cut, "…")
	if !ok || !strings.HasPrefix(longPath, head) || !strings.HasSuffix(longPath, tail) || head == "" || tail == "" {
		t.Fatalf("path drawn as %q:\n%s", cut, r.drawn())
	}
	r.hover(r.at(t, "ex"))
	r.frames(3)
	if !r.shows(longPath) {
		t.Errorf("the tooltip holds no whole path:\n%s", r.drawn())
	}
}

func TestARecentRowReopensItsProject(t *testing.T) {
	_, r, rpc := homeRig(t)
	r.settle(t)
	r.queueClick(r.at(t, "ex"))
	r.frames(2)
	waitFor(t, "the project added", func() bool {
		for _, call := range rpc.seen() {
			if strings.HasPrefix(call, "/rpc/store.AddProject") {
				return true
			}
		}
		return false
	})
}

func TestAddServerOpensItsDialog(t *testing.T) {
	if serversOff != "" {
		t.Skip("no servers on this system")
	}
	u, r, _ := homeRig(t)
	r.settle(t)
	r.queueClick(r.at(t, i18n.T("tabs.openProjectMenu.addServer")))
	r.frames(2)
	if !u.servers.add.open {
		t.Fatal("Add server opened nothing")
	}
}

// A server that never answers must not keep this computer's projects off the
// screen.
func TestAHungServerHoldsNoRecentProjectUp(t *testing.T) {
	u, r, _ := homeRig(t)
	release := make(chan struct{})
	addServerAt(t, u, func(http.ResponseWriter, *http.Request) { <-release })
	// Registered after the server, so it runs first and lets Close return.
	t.Cleanup(func() { close(release) })
	r.settle(t)
	if !r.shows("ex") || !r.shows(i18n.T("tabs.openProjectMenu.relocate")) {
		t.Fatalf("this computer's projects wait on the server:\n%s", r.drawn())
	}
}

func TestAServerProjectCarriesItsName(t *testing.T) {
	u, r, _ := homeRig(t)
	remote := map[string]any{
		"/rpc/store.RecentProjects": []backend.RecentProject{{ID: "n", Name: "far", Path: "/srv/far"}},
		"/rpc/project.Missing":      []string{},
	}
	addServerAt(t, u, func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(remote[r.URL.Path]) })
	u.model.setRemotes([]backend.Server{{ID: "box", Name: "homelab", State: api.ServerReady}})
	r.reading = func() bool { return len(u.model.closed.read("").rows) < 3 }
	r.settle(t)
	if !r.shows("far") || !r.shows("homelab") {
		t.Fatalf("no server project with its server's name:\n%s", r.drawn())
	}
}

// The screen's canvas is a new conversation's: the whole island, the mark in
// its dots.
func TestNoProjectOpenWearsTheStartCanvas(t *testing.T) {
	u, r, _ := homeRig(t)
	var cover float32 = -1
	var mark backdropMark
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		cover, mark = u.backdropCover(gtx, homeBackdropID), u.backdropMark(gtx, homeBackdropID, 0)
		layout.Stack{}.Layout(gtx, layout.Stacked(func(gtx C) D { draw(gtx, th); return D{Size: gtx.Constraints.Max} }))
	}
	r.settle(t)
	if got := stageBackdropID(stageView{noProject: true}); got != homeBackdropID {
		t.Errorf("Home's canvas is %q", got)
	}
	if cover != 0 || mark.fade != 1 || mark.at.X == 0 || mark.at.Y == 0 {
		t.Errorf("cover %v, mark %+v; want the whole island with the mark on it", cover, mark)
	}
	cell := max(1, int(backdropCell))
	for _, label := range []string{i18n.T("shell.home.title"), "ex", "why", i18n.T("tabs.openProjectMenu.relocate")} {
		if at := r.glyph(t, label).Div(cell); !at.In(mark.block) {
			t.Errorf("%q at cell %v is outside the hushed block %v", label, at, mark.block)
		}
	}
}

// Home always exists as a project: with no session in it, the person has no
// project open.
func TestHomeWithNoSessionOffersToOpenAProject(t *testing.T) {
	u, r, _, _ := bodyRigIn(t, api.ViewTerminal)
	title := i18n.T("shell.home.title")
	if r.shows(title) {
		t.Fatal("a project on screen offers to open one")
	}
	u.model.projects = append(u.model.projects, backend.Project{ID: "home", Name: "home", Path: "/home/x"})
	u.model.homeID = "home"
	u.model.showHome()
	r.settle(t)
	if !r.shows(title) {
		t.Fatalf("an empty Home offers nothing:\n%s", r.drawn())
	}
	if v := u.stageView(r.now); u.balloonsShown(v) {
		t.Error("the footer's balloons stand over a screen with no project")
	}
}

// Behind the block the field hushes, rows far from its middle included, so a
// path reads over it; away from the block it is what it was.
func TestTheFieldHushesBehindTheWholeBlock(t *testing.T) {
	block := image.Rect(20, 10, 180, 120)
	if got := hush(170, 115, block); got != hushFloor {
		t.Errorf("a corner of the block shows %v of the field, want %v", got, hushFloor)
	}
	if got := hush(block.Max.X+hushReach, 60, block); got != 1 {
		t.Errorf("past its reach the field shows %v", got)
	}
	if got := hush(5, 5, image.Rectangle{}); got != 1 {
		t.Errorf("a screen with no block hushes to %v", got)
	}
}
