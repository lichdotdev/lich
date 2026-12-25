package main

import (
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// openRig is the strip's "+" alone, over a backend answering each search term
// with its own rows.
type openRig struct {
	*frameRig
	bar   *topbar
	model *model
	// asked is what the last chosen rows asked for.
	asked topbarAction
}

func closed(names ...string) []backend.RecentProject {
	rows := make([]backend.RecentProject, len(names))
	for i, n := range names {
		rows[i] = backend.RecentProject{ID: n, Name: n, Path: "/srv/code/" + n}
	}
	return rows
}

// termOf is the search term of a store.RecentProjects call.
func termOf(r *http.Request) string {
	var args []api.SearchTermOptions
	if err := json.NewDecoder(r.Body).Decode(&args); err != nil || len(args) != 1 {
		return ""
	}
	return args[0].Term
}

// newOpenRig answers store.RecentProjects with search(term) and reports every
// directory of gone as missing.
func newOpenRig(t *testing.T, search func(term string) []backend.RecentProject, gone ...string) *openRig {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var answer any
		switch r.URL.Path {
		case "/rpc/store.RecentProjects":
			answer = search(termOf(r))
		case "/rpc/store.ClosedProjectCount":
			answer = 0
		case "/rpc/project.Missing":
			answer = gone
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)
	g := &openRig{frameRig: newFrameRig(image.Pt(600, 600), nil)}
	g.model = newModel(clientOf(srv), g.invalidate)
	var root ui.Root
	g.bar = newTopbar(&root)
	g.bar.open.closed, g.bar.open.remotes = g.model.closed, &g.model.remotes
	g.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			var act topbarAction
			g.bar.openButton(gtx, th, &act)
			if act.reopen != nil || act.pick || act.addServer || act.server != "" {
				g.asked = act
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	g.reading = func() bool { return !g.model.closed.read("").landed }
	g.settle(t)
	return g
}

func (g *openRig) openByMouse(t *testing.T) {
	t.Helper()
	g.queueClick(f32.Pt(14, 14))
	g.settle(t)
	if !g.bar.open.popover.Opened() {
		t.Fatal("the + did not open the menu")
	}
}

// search types s and waits for the list to answer it.
func (g *openRig) search(t *testing.T, s string) {
	t.Helper()
	g.typed(s)
	g.frames(2) // past the settle
	g.until(t, "the answer for "+g.bar.open.typed(), func() bool { return g.bar.open.foundTerm == g.bar.open.typed() })
	g.settle(t)
}

func (g *openRig) wantReopen(t *testing.T, id string) {
	t.Helper()
	if g.asked.reopen == nil || g.asked.reopen.ID != id {
		t.Fatalf("asked %+v, want %q reopened", g.asked, id)
	}
}

func byTerm(answers map[string][]backend.RecentProject) func(string) []backend.RecentProject {
	return func(term string) []backend.RecentProject { return answers[term] }
}

var sevenClosed = closed("one", "two", "three", "four", "five", "six", "seven")

func TestOpenMenuSearchReachesPastTheRecentFive(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed, "sev": sevenClosed[6:]}))
	g.openByMouse(t)
	if !g.shows("five") || g.shows("six") {
		t.Fatal("an empty search must show the five newest, and no more")
	}
	if !g.router.Source().Focused(&g.bar.open.field) {
		t.Fatal("the menu opened without the focus on its search")
	}
	g.search(t, "sev")
	if !g.shows("seven") || g.shows("one") {
		t.Fatal("the search did not show its match alone")
	}
	g.press(key.NameReturn)
	g.wantReopen(t, "seven")
	if g.bar.open.popover.Opened() {
		t.Fatal("choosing left the menu open")
	}
}

func TestOpenMenuArrowsChooseWhatEnterOpens(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed}))
	g.openByMouse(t)
	g.pressKeys(key.NameDownArrow, key.NameDownArrow, key.NameUpArrow, key.NameReturn)
	g.wantReopen(t, "two")
	// The arrows go round through the ways to open a folder.
	g.openByMouse(t)
	g.pressKeys(key.NameUpArrow, key.NameReturn)
	if !g.asked.addServer && serversOff == "" {
		t.Fatalf("Up from the first row asked %+v, want Add server", g.asked)
	}
	g.openByMouse(t)
	g.press(key.NameEscape)
	if g.bar.open.popover.Opened() {
		t.Fatal("Escape left the menu open")
	}
}

func TestOpenMenuEnterWaitsForTheListToAnswerTheTerm(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed, "sev": sevenClosed[6:]}))
	g.openByMouse(t)
	g.typed("sev")
	g.press(key.NameReturn)
	if g.asked.reopen != nil {
		t.Fatalf("Enter opened %q, a row lit before the search answered", g.asked.reopen.ID)
	}
}

func TestOpenMenuSaysNothingMatches(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed}))
	g.openByMouse(t)
	g.search(t, "zzz")
	if !g.shows(i18n.T("tabs.openProjectMenu.noMatch")) || !g.shows(i18n.T("tabs.openProjectMenu.openFolder")) {
		t.Fatal("no match must be said, over the ways to open a folder")
	}
	g.press(key.NameReturn)
	if g.asked.pick || g.asked.reopen != nil {
		t.Fatalf("Enter with nothing lit asked %+v", g.asked)
	}
}

func TestOpenMenuWithNothingRecentHasNoSearch(t *testing.T) {
	g := newOpenRig(t, byTerm(nil))
	g.openByMouse(t)
	if g.shows(i18n.T("tabs.openProjectMenu.search")) || g.shows(i18n.T("tabs.openProjectMenu.noMatch")) {
		t.Fatal("a menu with nothing recent has no search")
	}
	g.press(key.NameReturn)
	if g.asked.pick {
		t.Fatal("Enter with nothing lit opened the folder picker")
	}
	g.pressKeys(key.NameDownArrow, key.NameReturn)
	if !g.asked.pick {
		t.Fatalf("asked %+v, want the folder picker", g.asked)
	}
}

func TestOpenMenuDropsALateAnswer(t *testing.T) {
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	slow := make(chan struct{}, 1)
	g := newOpenRig(t, func(term string) []backend.RecentProject {
		switch term {
		case "al":
			slow <- struct{}{}
			<-release
			return closed("stale")
		case "alp":
			return closed("alpha")
		}
		return sevenClosed
	})
	t.Cleanup(free) // before the server's Close, which waits for the handler
	g.openByMouse(t)
	g.typed("al")
	g.frames(2)
	g.until(t, "the slow search", func() bool { return len(slow) == 1 })
	g.search(t, "p")
	free()
	time.Sleep(50 * time.Millisecond)
	g.frames(3)
	if !g.shows("alpha") || g.shows("stale") {
		t.Fatal("an older answer replaced the newer one")
	}
}

func TestOpenMenuServerDoesNotHoldThisComputersMatches(t *testing.T) {
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rpc/store.RecentProjects" && termOf(r) != "" {
			<-release
			_ = json.NewEncoder(w).Encode(closed("remote-api"))
			return
		}
		_ = json.NewEncoder(w).Encode(nil)
	}))
	t.Cleanup(remote.Close)
	t.Cleanup(free)
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed, "o": closed("local-api")}))
	if _, err := g.model.client.AddServer("box", runtimeOf(remote)); err != nil {
		t.Fatal(err)
	}
	g.model.remotes.set([]backend.Server{{ID: "box", Name: "devbox", State: api.ServerReady}})
	g.settle(t)
	g.openByMouse(t)
	g.search(t, "o")
	if !g.shows("local-api") {
		t.Fatal("a server that has not answered held this computer's match back")
	}
	free()
	g.waitFor(t, "remote-api")
	if !g.shows("local-api") {
		t.Fatal("the server's answer dropped this computer's match")
	}
	g.press(key.NameReturn)
	g.wantReopen(t, "local-api")
}

func TestOpenMenuNamesEachSavedServer(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed}))
	g.model.remotes.set([]backend.Server{{ID: "box", Name: "devbox", State: api.ServerReady}})
	g.settle(t)
	g.openByMouse(t)
	g.clickLabel(t, i18n.T("tabs.openProjectMenu.openFolderOn", i18n.Args{"name": "devbox"}))
	if g.asked.server != "box" {
		t.Fatalf("asked %+v, want Open folder on box", g.asked)
	}
}

func TestOpenMenuRowsSayWhereAProjectIs(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": {
		{ID: "a", Name: "lich", Path: "/home/ana/code/lich"},
		{ID: "b", Name: "why", Path: "/srv/www"},
	}}), "/srv/www")
	g.openByMouse(t)
	for _, label := range []string{"~/code", "/srv/www", i18n.T("tabs.openProjectMenu.relocate"), "Enter"} {
		if !g.shows(label) {
			t.Errorf("no %q in the menu:\n%s", label, strings.TrimSpace(g.drawn()))
		}
	}
}

func TestProjectPlace(t *testing.T) {
	for _, tc := range []struct{ name, path, want string }{
		{"lich", "/home/ana/code/lich", "~/code"},
		{"lich", "/home/ana/lich", "~"},
		{"lich", "/lich", "/"},
		{"site", "/srv/www", "/srv/www"},
		{"lich", "/srv/code/lich/", "/srv/code"},
		{"lich", `C:\Users\ana\code\lich`, `~\code`},
		{"lich", `D:\work\lich`, `D:\work`},
		{"lich", `D:\lich`, `D:\`},
		{"site", `D:\www`, `D:\www`},
		{"lich", backend.Key("box", "/home/ana/code/lich"), "~/code"},
	} {
		if got := projectPlace(tc.name, tc.path); got != tc.want {
			t.Errorf("projectPlace(%q, %q) = %q, want %q", tc.name, tc.path, got, tc.want)
		}
	}
}

func TestOpenMenuReturnsTheFocusToThePlus(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed}))
	g.tab()
	plus := &g.bar.open.plus.Clickable
	if !g.router.Source().Focused(plus) {
		t.Fatal("Tab did not reach the +")
	}
	g.press(key.NameReturn)
	g.settle(t)
	if !g.router.Source().Focused(&g.bar.open.field) {
		t.Fatal("Enter on the + did not open the menu on its search")
	}
	g.press(key.NameEscape)
	g.settle(t)
	if g.bar.open.popover.Opened() || !g.router.Source().Focused(plus) {
		t.Fatalf("open %v, focus on + %v: want closed with the focus back", g.bar.open.popover.Opened(), g.router.Source().Focused(plus))
	}
}

func TestOpenMenuTabStillWalksTheRows(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed}))
	g.openByMouse(t)
	g.tab()
	g.settle(t)
	if g.router.Source().Focused(&g.bar.open.field) {
		t.Fatal("the search took the focus back from Tab")
	}
}

// Keys can land in the frame their letters do: Enter must see the letters.
func TestOpenMenuEnterInTheFrameOfItsLetters(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{
		"": sevenClosed, "s": closed("six", "seven"), "sev": closed("seven"),
	}))
	g.openByMouse(t)
	g.search(t, "s")
	g.router.Queue(
		key.EditEvent{Range: key.Range{Start: 1 << 20, End: 1 << 20}, Text: "ev"},
		key.Event{Name: key.NameReturn, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Release},
	)
	g.frames(1)
	if g.asked.reopen != nil {
		t.Fatalf("Enter opened %q, lit under \"s\" with \"sev\" typed", g.asked.reopen.ID)
	}
}

func (g *openRig) listed() []string {
	var ids []string
	for _, it := range g.bar.open.items {
		if it.kind == openRecent {
			ids = append(ids, it.project.ID)
		}
	}
	return ids
}

func TestOpenMenuSearchOrder(t *testing.T) {
	found := []backend.RecentProject{
		{ID: "path", Name: "x", Path: "/srv/ap/x"},
		{ID: "has", Name: "snap", Path: "/srv/snap"},
		{ID: "gone", Name: "apex", Path: "/gone/apex"},
		{ID: "Starts", Name: "Apollo", Path: "/srv/Apollo"},
		{ID: "starts", Name: "api", Path: "/srv/api"},
		{ID: "has2", Name: "kAPpa", Path: "/srv/kAPpa"},
	}
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": found, "ap": found}), "/gone/apex")
	g.openByMouse(t)
	if got, want := g.listed(), []string{"path", "has", "gone", "Starts", "starts"}; !slices.Equal(got, want) {
		t.Fatalf("recent = %v, want the order they were closed in, %v", got, want)
	}
	g.search(t, "ap")
	if got, want := g.listed(), []string{"Starts", "starts", "has", "has2", "path", "gone"}; !slices.Equal(got, want) {
		t.Fatalf("found = %v, want %v", got, want)
	}
}

// lateServerRig is a menu searching "ap": this computer's two matches are
// drawn, and a server's better one lands when answer is called.
func lateServerRig(t *testing.T) (g *openRig, answer func()) {
	t.Helper()
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rpc/store.RecentProjects" && termOf(r) != "" {
			<-release
			_ = json.NewEncoder(w).Encode(closed("apple"))
			return
		}
		_ = json.NewEncoder(w).Encode(nil)
	}))
	t.Cleanup(remote.Close)
	t.Cleanup(free)
	g = newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed, "ap": closed("snap", "map")}))
	if _, err := g.model.client.AddServer("box", runtimeOf(remote)); err != nil {
		t.Fatal(err)
	}
	g.settle(t)
	g.openByMouse(t)
	g.search(t, "ap")
	return g, func() {
		free()
		g.waitFor(t, "apple")
		if got := g.listed(); len(got) != 3 || got[1] != "snap" {
			t.Fatalf("found = %v, want apple over snap and map", got)
		}
	}
}

func TestOpenMenuUntouchedLightsTheFirstOfALateAnswer(t *testing.T) {
	g, answer := lateServerRig(t)
	answer()
	g.press(key.NameReturn)
	g.wantReopen(t, backend.Key("box", "apple"))
}

func TestOpenMenuKeepsTheRowTheArrowsLit(t *testing.T) {
	g, answer := lateServerRig(t)
	g.pressKeys(key.NameDownArrow, key.NameUpArrow)
	answer()
	g.press(key.NameReturn)
	g.wantReopen(t, "snap")
}

func TestOpenMenuKeepsTheRowThePointerLit(t *testing.T) {
	g, answer := lateServerRig(t)
	g.hover(g.at(t, "map"))
	answer()
	g.press(key.NameReturn)
	g.wantReopen(t, "map")
}

// A row the list moves under a resting pointer was not chosen by anyone.
func TestOpenMenuRestingPointerLightsNothing(t *testing.T) {
	g := newOpenRig(t, byTerm(map[string][]backend.RecentProject{"": sevenClosed, "t": closed("two", "three")}))
	g.openByMouse(t)
	g.hover(g.at(t, "two"))
	g.pressKeys(key.NameDownArrow)
	g.search(t, "t")
	g.press(key.NameReturn)
	g.wantReopen(t, "two")
}

func TestOpenMenuClosesUnderThePalette(t *testing.T) {
	var searches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var answer any
		switch r.URL.Path {
		case "/rpc/store.RecentProjects":
			searches.Add(1)
			answer = sevenClosed
		case "/rpc/store.ClosedProjectCount":
			answer = 7
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)
	u, r := layoutFrames(t)
	store := newClosedProjects(clientOf(srv), r.invalidate)
	u.topbar.open.closed, u.palette.closed = store, store
	drawFor := func(n int) {
		for range n {
			r.frames(1)
			time.Sleep(time.Millisecond)
		}
	}
	u.topbar.open.shotOpen = true
	drawFor(10)
	r.typed("one")
	drawFor(10)
	u.hotkeyPalette(C{})
	drawFor(10)
	r.typed("two") // the palette searches its own term
	drawFor(20)
	if u.topbar.open.popover.Opened() {
		t.Error("the menu stayed open under the palette")
	}
	settled := searches.Load()
	drawFor(20)
	if more := searches.Load() - settled; more != 0 {
		t.Errorf("%d more searches in 20 still frames: the two drop each other's answer", more)
	}
}

func TestOpenMenuLitRowReadsAGoneName(t *testing.T) {
	for _, p := range []ui.Palette{ui.Dark, ui.Light} {
		th := (&ui.Theme{Palette: p, Surface: p.Background}).Floating()
		lit := th.On(th.Popover).On(th.Accent)
		name, place := recentInks(lit, true, true)
		// Thin glyphs never reach their own color on screen, so the floor alone
		// is not enough room: the name takes the tone the place reads at.
		if name != place {
			t.Errorf("lit gone name %v, want the place's %v (contrast %.2f)", name, place, ui.Contrast(name, lit.Surface))
		}
		rest := th.On(th.Popover)
		if name, _ := recentInks(rest, false, true); name != rest.Dim() {
			t.Errorf("gone name at rest %v, want Dim %v", name, rest.Dim())
		}
	}
}
