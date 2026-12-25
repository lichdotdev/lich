package main

import (
	"encoding/json"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/pointer"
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

// drawnContaining is the first path drawn holding part, "" for none.
func drawnContaining(r *frameRig, part string) string {
	for _, n := range r.nodes() {
		if strings.HasPrefix(n.Desc.Label, "/") && strings.Contains(n.Desc.Label, part) {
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
	cut := drawnContaining(r, "…")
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

// A path drawn whole has nothing left to say, and a tooltip would cover the row
// above.
func TestAWholeRecentPathHasNoTooltip(t *testing.T) {
	_, r, _ := homeRig(t)
	r.settle(t)
	r.hover(r.at(t, "why"))
	r.frames(3)
	said := 0
	for _, n := range r.nodes() {
		if n.Desc.Label == "/p/why" {
			said++
		}
	}
	if said != 1 {
		t.Errorf("the path reads %d times under the pointer, want once:\n%s", said, r.drawn())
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
	// At the row's far end, however short the path before it.
	column := int(homeColumn)
	if at := labelBox(t, r, "homelab").Min.X; at < r.size.X/2+column/2-90 {
		t.Errorf("the server's name starts at %d, short of the row's end", at)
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
	for _, label := range []string{i18n.T("shell.home.title"), i18n.T("tabs.openProjectMenu.addServer")} {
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

// halfLine is down into a line of small text from its top; a label's own
// bounds run on to the end of its constraints.
const halfLine = 8

// Small text never reads over the dotted field: the list stands on an opaque
// card, edged where a light theme would lose it, and with none there is none.
func TestTheRecentListStandsOnACard(t *testing.T) {
	for name, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
		t.Run(name, func(t *testing.T) {
			_, r, _ := homeRig(t)
			r.theme.Palette, r.theme.Surface = palette, palette.Sidebar
			r.ground = r.theme.Surface
			r.settle(t)
			header := labelBox(t, r, i18n.T("shell.home.recent"))
			for _, label := range []string{i18n.T("shell.home.recent"), "ex", "why"} {
				box := labelBox(t, r, label)
				if in := image.Pt(box.Min.X-3, box.Min.Y+halfLine); !pixelIs(t, r, in, r.theme.Popover) {
					t.Errorf("beside %q is %v, want the card's %v", label, pixelAt(t, r, in), r.theme.Popover)
				}
			}
			// The text starts the card's padding and the row's into the card.
			left := image.Pt(header.Min.X-int(ui.Space(4)), header.Min.Y+halfLine)
			if !pixelIs(t, r, left, r.theme.Border) {
				t.Errorf("the card's edge is %v, want %v", pixelAt(t, r, left), r.theme.Border)
			}
		})
	}
}

func TestNoRecentProjectDrawsNoCard(t *testing.T) {
	_, r, rpc := homeRig(t)
	rpc.mu.Lock()
	rpc.answer["/rpc/store.RecentProjects"] = []backend.RecentProject{}
	rpc.mu.Unlock()
	r.reading = nil
	r.ground = r.theme.Surface
	r.frames(3)
	title := labelBox(t, r, i18n.T("shell.home.title"))
	below := image.Pt(r.size.X/2, title.Min.Y+int(ui.Space(30)))
	if r.shows(i18n.T("shell.home.recent")) || !pixelIs(t, r, below, r.theme.Surface) {
		t.Errorf("a card stands with nothing in it: %v", pixelAt(t, r, below))
	}
}

// A list that changes under a held press must not hand the click to the
// project that took the row's place.
func TestAPressOnARecentRowNeverOpensAnotherProject(t *testing.T) {
	u, r, rpc := homeRig(t)
	r.settle(t)
	p := r.at(t, "ex")
	r.hover(p)
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
	r.frame()
	rpc.mu.Lock()
	rpc.answer["/rpc/store.RecentProjects"] = []backend.RecentProject{
		{ID: "z", Name: "newer", Path: "/p/newer"}, {ID: "x", Name: "ex", Path: longPath},
	}
	rpc.mu.Unlock()
	u.model.closed.stale()
	r.reading = func() bool { return u.model.closed.read("").rows[0].ID != "z" }
	r.settle(t)
	r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
	r.frames(2)
	// The row where it now stands still opens its own project, and by then an
	// open the release started would have reached the backend too.
	r.queueClick(r.at(t, "ex"))
	r.frames(2)
	added := func(id string) bool {
		return slices.ContainsFunc(rpc.seen(), func(call string) bool {
			return strings.HasPrefix(call, "/rpc/store.AddProject") && strings.Contains(call, `"id":"`+id+`"`)
		})
	}
	waitFor(t, "ex added", func() bool { return added("x") })
	if added("z") {
		t.Errorf("a press on ex opened the project that took its row:\n%v", rpc.seen())
	}
}

// emptyHome is the whole body on a Home with no session in it.
func emptyHome(t *testing.T) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f, _ := bodyRigIn(t, api.ViewTerminal)
	u.model.projects = append(u.model.projects, backend.Project{ID: "home", Name: "home", Path: "/home/x"})
	u.model.homeID = "home"
	u.model.showHome()
	r.settle(t)
	return u, r, f
}

func TestOpenFolderOpensThePicker(t *testing.T) {
	_, r, f := emptyHome(t)
	r.queueClick(r.at(t, i18n.T("tabs.openProjectMenu.openFolder")))
	r.frames(2)
	f.waitCall(t, "project.Open")
}

func TestTheScreenWithNoProjectStandsOffServices(t *testing.T) {
	u, r, _ := emptyHome(t)
	u.model.openServices("home")
	r.settle(t)
	if r.shows(i18n.T("shell.home.title")) {
		t.Errorf("an empty Home covers Services:\n%s", r.drawn())
	}
}

// This computer's page only fills a list that holds nothing: a whole one keeps
// the servers' rows while they answer again.
func TestAWholeListIsNotCutToThisComputersAlone(t *testing.T) {
	u, r, _ := homeRig(t)
	release := make(chan struct{})
	asked := make(chan struct{}, 2)
	addServerAt(t, u, func(w http.ResponseWriter, req *http.Request) {
		var answer any
		switch req.URL.Path {
		case "/rpc/store.RecentProjects":
			select {
			case asked <- struct{}{}:
			default:
			}
			if len(asked) == cap(asked) {
				<-release
			}
			answer = []backend.RecentProject{{ID: "n", Name: "far", Path: "/srv/far"}}
		case "/rpc/project.Missing":
			answer = []string{}
		}
		_ = json.NewEncoder(w).Encode(answer)
	})
	t.Cleanup(func() { close(release) })
	u.model.setRemotes([]backend.Server{{ID: "box", Name: "homelab", State: api.ServerReady}})
	r.reading = func() bool { return len(u.model.closed.read("").rows) < 3 }
	r.settle(t)
	u.model.closed.stale()
	r.reading = nil
	// This computer's page lands while the server is still being asked.
	for deadline := time.Now().Add(settleTimeout); len(asked) < cap(asked); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the server was never asked again")
		}
		r.frames(1)
	}
	time.Sleep(200 * time.Millisecond)
	r.frames(3)
	if !r.shows("far") {
		t.Errorf("the server's project left the list:\n%s", r.drawn())
	}
}

// The screen already says to open a project: the tour's first step waits under
// it, and goes on once one opens.
func TestTheToursFirstStepWaitsUnderTheScreenWithNoProject(t *testing.T) {
	u, r, _ := emptyHome(t)
	r.theme.Overlays = &ui.OverlayCount{}
	body := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.frameTour(gtx)
		u.tour.Layout(gtx, func(gtx C) D { body(gtx, th); return D{Size: gtx.Constraints.Max} })
	}
	u.startGuide(basicsID)
	r.frames(3)
	step := i18n.T("tour.basics.open.title")
	if r.shows(step) || !r.shows(i18n.T("shell.home.title")) {
		t.Fatalf("the tour's popover stands over the screen with no project:\n%s", r.drawn())
	}
	if !u.tour.Active() || u.tour.Index() != 0 {
		t.Fatalf("the tour did not wait on its first step: active %v, step %d", u.tour.Active(), u.tour.Index())
	}
	u.model.projects = append(u.model.projects, backend.Project{ID: "new", Name: "new", Path: "/p/new"})
	u.model.home = false
	u.model.setActiveProject("new")
	r.frames(3)
	if !u.tour.Active() || u.tour.Index() != 1 || !r.shows(i18n.T("tour.basics.start.title")) {
		t.Errorf("with a project open the tour is on step %d:\n%s", u.tour.Index(), r.drawn())
	}
}

// Not one dot behind the block, the field at its brightest: a floor over zero
// still lights the Bayer pattern's lowest cell, a dot in the middle of a word.
func TestNoDotLiesBehindTheBlock(t *testing.T) {
	f := newBackdropField(200, 120)
	for i := range f.coarse {
		f.coarse[i] = 1
	}
	f.block = image.Rect(40, 20, 160, 70)
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	var inks backdropInks
	for i := range inks {
		inks[i] = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	}
	f.paint(img, 120, 0, image.Pt(100, 60), image.Rectangle{}, &inks)
	lit := 0
	for y := f.block.Min.Y; y < f.block.Max.Y; y++ {
		for x := f.block.Min.X; x < f.block.Max.X; x++ {
			if img.RGBAAt(x, y).A != 0 {
				lit++
			}
		}
	}
	if lit != 0 {
		t.Errorf("%d dots lie behind the block", lit)
	}
}
