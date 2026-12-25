package main

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The rail's Sessions and Bots in peekFrames, and a point on each.
var (
	sessionsBox   = image.Rect(6, 8, 38, 36)
	botsBox       = image.Rect(6, 42, 38, 70)
	onSessionsBtn = f32.Pt(22, 22)
	onBotsBtn     = f32.Pt(22, 56)
	offSidebar    = f32.Pt(700, 300)
)

// peekSidebar is the collapsed sidebar with its rail buttons at fixed places,
// its list drawn over stage as the window draws it; a2 is a bot, so it is in
// the Bots list alone. acted is every action a click in the list asked for.
func peekSidebar(t *testing.T, stage func(C)) (s *sidebar, r *frameRig, m *model, acted *[]sidebarAction) {
	t.Helper()
	m = modelOn("a")
	m.setActive(t.Context(), "a1")
	m.bots.set("", []api.Bot{{SessionID: "a2", Label: "A two", Role: "r", ProjectID: "a"}})
	root := new(ui.Root)
	s = newSidebar(root)
	s.open = false
	s.away.snap(true)
	acted = new([]sidebarAction)
	r = newFrameRig(image.Pt(800, 600), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			s.peekDecide(gtx, m.botsListShown())
			if stage != nil {
				stage(gtx)
			}
			if a := s.peekLayout(gtx, th, m, "a1", image.Pt(int(appRailWidth+gutter), 0)); a.activate != "" || a.keepList {
				*acted = append(*acted, a)
			}
			s.watchLists(gtx, sessionsBox, botsBox)
			return D{Size: gtx.Constraints.Max}
		})
	})
	r.settle(t)
	return s, r, m, acted
}

// searchButtonAt is the middle of the magnifying glass in the list out: left
// of the collapse button, inside the island's padding.
func searchButtonAt(s *sidebar) f32.Point {
	b := s.peek.box
	return f32.Pt(float32(b.Max.X-8-28-4-14), float32(b.Min.Y+8+16))
}

// expandButtonAt is the middle of the list's last header button.
func expandButtonAt(s *sidebar) f32.Point {
	b := s.peek.box
	return f32.Pt(float32(b.Max.X-8-14), float32(b.Min.Y+8+16))
}

// rest leaves the pointer at p until the peek's delay has passed.
func rest(t *testing.T, r *frameRig, p f32.Point) {
	t.Helper()
	r.hover(p)
	r.now = r.now.Add(peekOpenDelay)
	r.settle(t)
}

func leaveFor(t *testing.T, r *frameRig, p f32.Point) {
	t.Helper()
	r.hover(p)
	r.now = r.now.Add(peekCloseDelay)
	r.settle(t)
}

func TestACollapsedListComesOutOnceThePointerRestsAndGoesBackOnceItLeaves(t *testing.T) {
	s, r, _, _ := peekSidebar(t, nil)
	r.hover(onSessionsBtn)
	if s.peek.shown || r.shows("A one") {
		t.Fatal("out before the pointer rested")
	}
	r.now = r.now.Add(peekOpenDelay)
	r.settle(t)
	if !r.shows("A one") || r.shows("A two") || s.open {
		t.Fatalf("want the Sessions list out and still collapsed:\n%s", r.drawn())
	}
	r.hover(f32.Pt(200, 300))
	r.now = r.now.Add(peekCloseDelay)
	r.settle(t)
	if !s.peek.shown {
		t.Fatal("went back with the pointer on the list")
	}
	leaveFor(t, r, offSidebar)
	if s.peek.shown || r.shows("A one") {
		t.Fatalf("still out once the pointer left:\n%s", r.drawn())
	}
}

func TestTheOtherButtonSwapsTheListAtOnce(t *testing.T) {
	s, r, m, _ := peekSidebar(t, nil)
	rest(t, r, onSessionsBtn)
	r.hover(onBotsBtn)
	r.frame()
	if !s.peek.shown || !r.shows("A two") || r.shows("A one") {
		t.Fatalf("want the Bots list at once:\n%s", r.drawn())
	}
	if m.botsListShown() {
		t.Error("hovering Bots moved the screen, which is what the rail lights")
	}
}

func TestAListInUseStaysOutOnceThePointerLeaves(t *testing.T) {
	for name, use := range map[string]func(*testing.T, *sidebar, *frameRig){
		"search field": func(t *testing.T, s *sidebar, r *frameRig) {
			r.click(t, searchButtonAt(s))
		},
		"card menu": func(_ *testing.T, s *sidebar, _ *frameRig) { s.menus["a1"].OpenAt(image.Pt(100, 100)) },
		"new menu":  func(_ *testing.T, s *sidebar, _ *frameRig) { s.header.newMenu.OpenAt(image.Pt(100, 40)) },
	} {
		t.Run(name, func(t *testing.T) {
			s, r, _, _ := peekSidebar(t, nil)
			rest(t, r, onSessionsBtn)
			use(t, s, r)
			r.frames(2)
			r.hover(offSidebar)
			r.now = r.now.Add(peekCloseDelay)
			r.frames(2)
			if !s.peek.shown {
				t.Fatal("went back while in use")
			}
		})
	}
}

func TestAPickInTheListSendsItBack(t *testing.T) {
	s, r, _, acted := peekSidebar(t, nil)
	rest(t, r, onSessionsBtn)
	r.click(t, r.at(t, "A one"))
	if len(*acted) != 1 || (*acted)[0].activate != "a1" {
		t.Fatalf("asked %+v, want a1 activated", *acted)
	}
	if s.peek.shown {
		t.Error("still out after a session was picked in it")
	}
}

// A list out by the pointer alone takes no press off the conversation beside
// it: the first one lands.
func TestTheListTakesItsOwnPressesAndNoOthers(t *testing.T) {
	presses := new(int)
	stage := func(gtx C) {
		area := clip.Rect{Min: image.Pt(int(appRailWidth), 0), Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, presses)
		area.Pop()
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: presses, Kinds: pointer.Press})
			if !ok {
				break
			}
			if _, ok := ev.(pointer.Event); ok {
				*presses++
			}
		}
	}
	s, r, _, _ := peekSidebar(t, stage)
	rest(t, r, onSessionsBtn)
	r.click(t, f32.Pt(150, 450))
	if *presses != 0 || !s.peek.shown {
		t.Fatalf("a click on the list reached the conversation %d times; out %v", *presses, s.peek.shown)
	}
	r.click(t, f32.Pt(600, 450))
	if *presses != 1 {
		t.Fatalf("a click beside the list reached the conversation %d times, want 1", *presses)
	}
}

func TestKeepingAListOpenKeepsThatList(t *testing.T) {
	for name, c := range map[string]struct {
		button f32.Point
		bots   bool
	}{"Sessions": {onSessionsBtn, false}, "Bots": {onBotsBtn, true}} {
		t.Run(name, func(t *testing.T) {
			s, r, _, acted := peekSidebar(t, nil)
			rest(t, r, c.button)
			r.click(t, expandButtonAt(s))
			if !s.open || s.away.shown != 0 || s.away.open {
				t.Fatalf("open %v, slide %+v, want it open where it stands", s.open, s.away)
			}
			if len(*acted) != 1 || !(*acted)[0].saveOpen || (*acted)[0].keepBots != c.bots {
				t.Fatalf("asked %+v, want the choice stored and the %s list kept", *acted, name)
			}
		})
	}
}

// A guide pointing into the list brings it out, or its step would have
// nothing to point at.
func TestAGuideOnTheListBringsItOut(t *testing.T) {
	s, r, _, _ := peekSidebar(t, nil)
	s.tour.Steps = append(s.tour.Steps, basicsStepOn(t, tourSession))
	s.tour.Start()
	r.frames(3)
	if !s.peek.shown {
		t.Fatal("the list stayed in under a step pointing at a session")
	}
}

// A search with nothing found says so in the list out from the rail, and is
// gone once the sidebar is out of sight, where it would narrow the
// next-session shortcuts with nothing on screen to say why.
func TestASearchInACollapsedSidebar(t *testing.T) {
	s, r, _, _ := peekSidebar(t, nil)
	rest(t, r, onSessionsBtn)
	r.click(t, searchButtonAt(s))
	r.router.Queue(key.EditEvent{Text: "nothing-like-it"})
	r.frames(3)
	if !r.shows(i18n.T("sidebar.sessionSidebar.noResults")) {
		t.Fatalf("an empty search says nothing:\n%s", r.drawn())
	}
	r.press(key.NameEscape)
	if s.header.open {
		t.Fatal("Escape left the search open")
	}
	// A search left with its field unfocused, as after a result is picked.
	s.header.open = true
	s.header.query.SetText("nothing-like-it")
	r.frame()
	leaveFor(t, r, offSidebar)
	r.frames(3)
	if s.peek.shown || s.header.open {
		t.Fatalf("out %v, search open %v, want both gone", s.peek.shown, s.header.open)
	}
}

// The stage's width is what its terminal is fit to, and every new width is a
// resize sent to the PTY: collapsing and expanding take the old width and the
// new one and nothing between, and the terminal refits while the sidebar is
// still moving.
func TestCollapsingResizesTheStageOnce(t *testing.T) {
	for _, opening := range []bool{true, false} {
		u, r, edge := bodyRig(t)
		if opening {
			u.sidebar.open = false
			r.settle(t)
		}
		widths := []int{*edge}
		var act sidebarAction
		u.sidebar.setOpen(C{Metric: unit.Metric{PxPerDp: 1}, Ops: new(op.Ops), Now: r.now}, opening, &act)
		for range 2 + int(slideDuration/frameStep) + 2 {
			r.frame()
			widths = append(widths, *edge)
			r.now = r.now.Add(frameStep)
		}
		r.settle(t)
		open := bareEdge + int(u.sidebar.widthRem*remDp) + int(gutter)
		want := map[bool]int{true: open, false: bareEdge}[opening]
		if got := *edge; got != want {
			t.Fatalf("opening=%v: the stage starts at %d, want %d", opening, got, want)
		}
		if !slices.ContainsFunc(widths, func(x int) bool { return x > bareEdge && x < open }) {
			t.Errorf("opening=%v: the stage's edge went %v, want it sliding between %d and %d", opening, widths, bareEdge, open)
		}
	}
}

// windowRig is bodyRig with the rail over it and the collapsed sidebar's list
// drawn and watched as the window draws them.
func windowRig(t *testing.T) (*window, *frameRig) {
	t.Helper()
	return windowRigIn(t, api.ViewTerminal)
}

// windowRigIn is windowRig with the session in view.
func windowRigIn(t *testing.T, view string) (*window, *frameRig) {
	t.Helper()
	u, r, _, _ := bodyRigIn(t, view)
	u.caption.Store(&captionLayout{})
	u.model.client = u.client
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			v := u.stageView(gtx.Now)
			edge, act, err := u.body(gtx, v)
			if err != nil {
				t.Fatal(err)
			}
			peek := u.sidebar.peekLayout(gtx, th, u.model, sidebarActive(v), image.Pt(gtx.Dp(appRailWidth+gutter), gtx.Dp(topbarHeight)))
			var top topbarAction
			u.topbar.rail(gtx, th, u.topbarFrame(gtx, v, edge), &top)
			u.watchRailLists(gtx)
			u.apply(act)
			u.apply(peek)
			u.applyTopbar(top)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.settle(t)
	return u, r
}

// railPoint is the middle of rail button id.
func railPoint(t *testing.T, u *window, id string) f32.Point {
	t.Helper()
	for _, spot := range u.topbar.arrange.spots {
		if spot.id == id {
			c := spot.box.Min.Add(spot.box.Max).Div(2)
			return f32.Pt(float32(c.X), float32(c.Y+int(topbarHeight)))
		}
	}
	t.Fatalf("no %s on the rail", id)
	return f32.Point{}
}

func collapseRig(t *testing.T, u *window, r *frameRig) {
	t.Helper()
	u.sidebar.open = false
	u.sidebar.away.snap(true)
	r.settle(t)
}

func TestARailClickOnTheOpenScreenKeepsItsListOpen(t *testing.T) {
	u, r := windowRig(t)
	collapseRig(t, u, r)
	r.click(t, railPoint(t, u, railSessions))
	if !u.sidebar.open {
		t.Fatal("a click on the screen already open left the sidebar collapsed")
	}
}

func TestARailClickOnAnotherScreenGoesThereCollapsed(t *testing.T) {
	for name, c := range map[string]struct {
		leave  func(*window)
		button string
	}{
		"the other list":     {func(*window) {}, railBots},
		"back from Settings": {func(u *window) { u.settings.open = true }, railSessions},
		"back from Changes":  {func(u *window) { u.git.open = true }, railSessions},
	} {
		t.Run(name, func(t *testing.T) {
			u, r := windowRig(t)
			collapseRig(t, u, r)
			c.leave(u)
			slid(t, r)
			r.click(t, railPoint(t, u, c.button))
			slid(t, r)
			if u.sidebar.open {
				t.Error("going to a screen opened the sidebar")
			}
			if u.stageCovered() || u.model.botsListShown() != (c.button == railBots) {
				t.Errorf("covered %v, Bots %v: not on the screen clicked", u.stageCovered(), u.model.botsListShown())
			}
		})
	}
}

func TestAFullScreenBringsNoListOut(t *testing.T) {
	u, r := windowRig(t)
	collapseRig(t, u, r)
	u.settings.open = true
	slid(t, r)
	rest(t, r, railPoint(t, u, railSessions))
	if u.sidebar.peek.shown {
		t.Fatal("the pointer brought a list out over a full screen")
	}
}

// The list out floats over the stage, which keeps its width, and a page under
// it is cut out of itself.
func TestTheListOutLeavesTheStageItsWidth(t *testing.T) {
	u, r := windowRig(t)
	collapseRig(t, u, r)
	rest(t, r, railPoint(t, u, railSessions))
	if !u.sidebar.peek.shown || u.sidebar.open {
		t.Fatal("no list out over the collapsed sidebar")
	}
	box := u.sidebar.peek.box
	if box.Min.X != bareEdge || box.Dx() != int(u.sidebar.widthRem*remDp) {
		t.Errorf("the list floats at %v, want it where the open sidebar stands", box)
	}
	if !slices.Contains(u.floatingBoxes(), box) {
		t.Error("a page under the list is not cut out of itself")
	}
}

func TestEscapeInTheListLeavesTheDockOutOverTheStage(t *testing.T) {
	u, r := windowRig(t)
	collapseRig(t, u, r)
	rest(t, r, railPoint(t, u, railSessions))
	r.click(t, searchButtonAt(u.sidebar))
	u.dock.tab, u.dock.collapsed = dockArtifacts, true
	u.dock.pin()
	r.frames(3)
	r.press(key.NameEscape)
	r.frames(2)
	if u.sidebar.header.open || !u.dock.peek.pinned {
		t.Fatalf("first Escape: search open %v, dock pinned %v", u.sidebar.header.open, u.dock.peek.pinned)
	}
	r.press(key.NameEscape)
	r.frames(2)
	if u.dock.peek.pinned {
		t.Fatal("the second Escape left the dock out")
	}
}

// The amber dot is on both buttons whatever the sidebar is doing, and for a
// session of every provider.
func TestTheRailSaysSomeoneWaitsCollapsedOrOpen(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			u, _ := windowRig(t)
			m := u.model
			m.projects[0].Sessions = append(m.projects[0].Sessions,
				sessionOfKind("asks", kind), sessionOfKind("bot", kind))
			m.bots.set("", []api.Bot{{SessionID: "bot", Label: "bot", Role: "r", ProjectID: "p"}})
			report(t, m, "asks", statusWaiting)
			report(t, m, "bot", statusWaiting)
			for _, open := range []bool{true, false} {
				u.sidebar.open = open
				f := u.topbarFrame(C{}, u.stageView(time.Time{}), bareEdge)
				if !f.sessionsWait || !f.botsWait {
					t.Errorf("open=%v: Sessions %v, Bots %v, want both waiting", open, f.sessionsWait, f.botsWait)
				}
			}
		})
	}
}

func sessionOfKind(id, kind string) backend.Session {
	return backend.Session{ID: id, Label: id, Kind: kind}
}

func basicsStepOn(t *testing.T, anchor string) driver.Step {
	t.Helper()
	i := slices.IndexFunc(basicsTour, func(s tourStep) bool { return s.anchor == anchor })
	if i < 0 {
		t.Fatalf("Basics points at no %s", anchor)
	}
	return driver.Step{Anchor: anchor, Side: basicsTour[i].side}
}

// The stage is laid out before the list out over it, so it must not take the
// keyboard back in the frame between the click on Search and the field's
// focus.
func TestSearchInTheListOutTakesTheKeyboard(t *testing.T) {
	for _, view := range []string{api.ViewTerminal, api.ViewChat} {
		t.Run(view, func(t *testing.T) {
			u, r := windowRigIn(t, view)
			collapseRig(t, u, r)
			rest(t, r, railPoint(t, u, railSessions))
			r.click(t, searchButtonAt(u.sidebar))
			r.frames(3)
			r.typed("zzz")
			if got := u.sidebar.header.query.Text(); got != "zzz" {
				t.Fatalf("the field holds %q, want what was typed", got)
			}
		})
	}
}

// Stored collapsed under the column the sidebar used to leave, it comes back
// collapsed, and out of sight from the first frame.
func TestASidebarStoredCollapsedStartsOutOfSight(t *testing.T) {
	u, r, edge := bodyRig(t)
	f, c := newSidebarBackend(t)
	f.settings = map[string]string{"lich.sidebar.open@": "false"}
	u.client, u.model.client, u.model.providers = c, c, newProviderBook(c, func() {})
	if err := u.loadSidebar(); err != nil {
		t.Fatal(err)
	}
	r.frame()
	if u.sidebar.open || *edge != bareEdge {
		t.Fatalf("open %v, stage from %d; want collapsed and %d on the first frame", u.sidebar.open, *edge, bareEdge)
	}
}

func TestKeepingTheBotsListOpenTakesTheStageToIt(t *testing.T) {
	u, r := windowRig(t)
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "bot", Label: "bot"})
	u.model.bots.set("", []api.Bot{{SessionID: "bot", Label: "bot", Role: "r", ProjectID: "p"}})
	collapseRig(t, u, r)
	rest(t, r, railPoint(t, u, railBots))
	if u.model.botsListShown() {
		t.Fatal("the pointer alone moved the screen")
	}
	r.click(t, expandButtonAt(u.sidebar))
	slid(t, r)
	if !u.sidebar.open || !u.model.botsListShown() {
		t.Fatalf("open %v, Bots %v: want the Bots list kept open", u.sidebar.open, u.model.botsListShown())
	}
}

// A layout's sidebar is what either button brings out, and the new-session
// shortcut needs none of it.
func TestACollapsedLayoutBringsItsOwnSidebarOut(t *testing.T) {
	for _, button := range []string{railSessions, railBots} {
		t.Run(button, func(t *testing.T) {
			u, r := windowRig(t)
			m := u.model
			m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "s2", Label: "s2"})
			m.splitBeside(t.Context(), "s2", "s1", edgeRight, false)
			m.setActive(t.Context(), "s1")
			collapseRig(t, u, r)
			rest(t, r, railPoint(t, u, button))
			_, name, _, ok := m.splitSidebar(time.Now())
			if !ok || !u.sidebar.peek.shown || !r.shows(name) {
				t.Fatalf("layout %v, out %v, want %q drawn", ok, u.sidebar.peek.shown, name)
			}
			if !u.offered(hotkeyNewSession) {
				t.Error("collapsed, the new-session shortcut is gone")
			}
		})
	}
}
