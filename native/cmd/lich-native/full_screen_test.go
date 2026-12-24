package main

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"

	"github.com/lichdotdev/lich/api"
)

// bodyRig is the window under the strip, 1440 wide, on a session's chat.
func bodyRig(t *testing.T) (*window, *frameRig, *int) {
	t.Helper()
	u, r, _, edge := bodyRigIn(t, api.ViewTerminal)
	return u, r, edge
}

// bodyRigIn is bodyRig with the session in view, and its backend.
func bodyRigIn(t *testing.T, view string) (*window, *frameRig, *chatBackend, *int) {
	t.Helper()
	u, r, f := chatFramesIn(t, view, image.Pt(1440, 900), busySession())
	u.model.activeProject = "p"
	u.model.setActive(context.Background(), "s1")
	u.appearance = &appearance{ctx: t.Context(), client: u.client, invalidate: r.invalidate}
	u.settings = newSettingsScreen(t.Context(), u.client, &u.root, r.invalidate)
	u.usageView = newUsageScreen(&u.root, t.Context(), func(context.Context, api.UsageReportOptions) (api.UsageReport, error) {
		return api.UsageReport{}, nil
	}, r.invalidate)
	u.extension = newExtensionScreen(&u.model.extensions, &u.root, func(string, extension.Message) {})
	u.pulls, u.extPanel, u.topbar = new(pullsScreen), new(extensionPanel), newTopbar(&u.root)
	u.dock = newDock(newCodeTab(u.client, r.invalidate, new(commentStore), func(ui.Toast) {}, func(string, string, int) {}), newArtifactsTab(new(artifactStore)), u.extension)
	u.dock.artifacts.peers = func(string) []backend.Session { return []backend.Session{{ID: "s1"}} }
	u.terms.client = u.client
	u.palette, u.worktree = &commandPalette{}, &worktreeDialog{}
	u.gate = &spawnGate{probe: &fakeProbe{live: true}, invalidate: r.invalidate, deciding: "another"}
	u.git = newGitPanel(u.ctx, u.client, &u.root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	u.footer.dock, u.footer.git = u.dock, u.git
	edge := new(int)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			var err error
			*edge, _, err = u.body(gtx, u.stageView(gtx.Now))
			if err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.settle(t)
	return u, r, f, edge
}

// slid runs the frames a slide takes, and past it.
func slid(t *testing.T, r *frameRig) {
	t.Helper()
	r.frame()
	r.now = r.now.Add(sidebarMorphDuration + time.Millisecond)
	r.frames(3)
}

var bareEdge = int(appRailWidth) + int(gutter)

func TestAScreenOfTheRailTakesTheWindowAndGivesItBack(t *testing.T) {
	for name, open := range map[string]func(*window){
		"settings":   func(u *window) { u.settings.open = true },
		"extensions": func(u *window) { u.toggleMarketplace() },
		"usage":      func(u *window) { u.usageView.open = true },
		"extension": func(u *window) {
			u.model.extensions.list = []backend.Extension{{ID: "board", Status: api.ExtensionRunning, Surfaces: []backend.ExtensionSurface{{ID: "main"}}}}
			u.extension.show(extensionKey{"board", "main"})
		},
		"services": func(u *window) { u.model.openServices("p") },
		"pulls": func(u *window) {
			u.pulls = newPullsScreen(newPullsStore(u.ctx, u.client, newForgeStore(u.client, u.model.invalidate), u.model.invalidate), &u.root)
			u.showPulls(0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, edge := bodyRig(t)
			beside, width := *edge, u.sidebar.widthRem
			drawnNew := i18n.T("sidebar.sessionSidebar.newSessionButton")
			if beside <= bareEdge || !r.shows(drawnNew) {
				t.Fatalf("no sidebar to take down: the stage starts at %d:\n%s", beside, r.drawn())
			}
			u.dock.tab = dockArtifacts
			open(u)
			r.frame()
			r.now = r.now.Add(sidebarMorphDuration / 2)
			r.frame()
			if *edge <= bareEdge || *edge >= beside {
				t.Errorf("halfway the stage starts at %d, want between %d and %d", *edge, bareEdge, beside)
			}
			slid(t, r)
			if *edge != bareEdge || u.islandAt.X != bareEdge {
				t.Errorf("the stage starts at %d, its island at %d, want %d", *edge, u.islandAt.X, bareEdge)
			}
			if r.shows(drawnNew) {
				t.Errorf("the sidebar is still drawn:\n%s", r.drawn())
			}
			if r.shows(i18n.T("dock.artifacts.empty")) {
				t.Error("the dock is drawn under the screen")
			}
			u.showAgents()
			slid(t, r)
			if *edge != beside || !r.shows(drawnNew) || u.sidebar.widthRem != width || !u.sidebar.open {
				t.Errorf("back on Agents the stage starts at %d, open %v, %v wide; want %d, open, %v",
					*edge, u.sidebar.open, u.sidebar.widthRem, beside, width)
			}
		})
	}
}

func TestEscapeLeavesAnExtensionsScreen(t *testing.T) {
	u, r, edge := bodyRig(t)
	beside := *edge
	u.model.extensions.list = []backend.Extension{{ID: "board", Status: api.ExtensionRunning, Surfaces: []backend.ExtensionSurface{{ID: "main"}}}}
	u.extension.show(extensionKey{"board", "main"})
	slid(t, r)
	r.chord(key.NameEscape, 0)
	slid(t, r)
	if u.extension.open || *edge != beside {
		t.Errorf("after Escape open %v, the stage at %d; want closed, at %d", u.extension.open, *edge, beside)
	}
}

var fullScreens = map[string]func(*window){
	"picture":  func(u *window) { u.viewer.show(messagePictures{attachedPicture("/tmp/a.md")}, "/tmp/a.md") },
	"settings": func(u *window) { u.settings.open = true },
	"usage":    func(u *window) { u.usageView.open = true },
	"services": func(u *window) { u.model.openServices("p") },
	"pulls": func(u *window) {
		if u.pulls == nil {
			u.pulls = new(pullsScreen)
		}
		u.pulls.open = true
	},
}

func TestShortcutsOnTheSessionAreGoneUnderAFullScreen(t *testing.T) {
	u, _, _ := bodyRig(t)
	unseen := []hotkeyID{hotkeyRenameSession, hotkeyCloseSession, hotkeyTogglePin, hotkeyZoomPane,
		hotkeyUnsplitPane, hotkeyRotateSplit, hotkeyToggleSidebar, hotkeyToggleDock}
	check := func(screen string, want bool) {
		t.Helper()
		for _, id := range unseen {
			if u.offered(id) != want || u.paletteAvailable(id) != want {
				t.Errorf("%s: %s offered %v, in the palette %v, want %v", screen, id, u.offered(id), u.paletteAvailable(id), want)
			}
		}
	}
	check("agents", true)
	for name, open := range fullScreens {
		open(u)
		check(name, false)
		u.showAgents()
	}
	u.git.open = true
	check("changes", true)
}

func TestAShortcutThatLeadsToASessionBringsTheSidebarBack(t *testing.T) {
	for name, run := range map[hotkeyID]func(*window){
		hotkeyOtherPane:     func(u *window) { u.hotkeyOtherPane(C{}) },
		hotkeySplitBeside:   func(u *window) { u.pickBeside(edgeRight) },
		hotkeyFocusTerminal: func(u *window) { u.hotkeyFocusTerminal(C{Ops: new(op.Ops)}) },
		hotkeySearchInFiles: func(u *window) { u.hotkeySearch(C{}) },
	} {
		for screen, open := range fullScreens {
			u, _, _ := bodyRig(t)
			open(u)
			run(u)
			if u.fullScreen() {
				t.Errorf("%s from %s left the screen up", name, screen)
			}
		}
	}
}

// Open terminal opens a session, which takes the screen down as it arrives.
func TestOpenTerminalBringsTheSidebarBack(t *testing.T) {
	for screen, open := range fullScreens {
		u, _ := newSessionsWindow(t)
		open(u)
		u.hotkeyTerminal(C{})
		deadline := time.Now().Add(5 * time.Second)
		for !u.model.takeOpened() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: no session opened", screen)
			}
			time.Sleep(time.Millisecond)
		}
		u.uncoverStage()
		if u.fullScreen() {
			t.Errorf("%s stayed up over the new terminal", screen)
		}
	}
}

// lich draws an island under its own states alone: a live surface, and its
// last tree dimmed through a restart, draw their own on the canvas.
func TestOnlyLichsOwnStatesStandOnAnIsland(t *testing.T) {
	for name, c := range map[string]struct {
		status string
		tree   bool
		island bool
	}{
		"starting":               {api.ExtensionRunning, false, true},
		"restarting, never drew": {api.ExtensionRestarting, false, true},
		"stopped":                {api.ExtensionFailed, true, true},
		"live":                   {api.ExtensionRunning, true, false},
		"restarting":             {api.ExtensionRestarting, true, false},
	} {
		key := extensionKey{"board", "main"}
		store := &extensionStore{list: []backend.Extension{{ID: "board", Status: c.status, Surfaces: []backend.ExtensionSurface{{ID: "main"}}}}}
		if c.tree {
			store.renders = map[extensionKey]extension.RenderData{key: {Surface: "main", Root: extension.Box.New(extension.BoxProps{})}}
		}
		s := newExtensionScreen(store, &ui.Root{}, func(string, extension.Message) {})
		s.show(key)
		var canvas, island color.NRGBA
		r := newFrameRig(image.Pt(600, 400), func(gtx C, th *ui.Theme) {
			canvas, island = th.Canvas, th.Sidebar
			paint.Fill(gtx.Ops, canvas)
			s.layout(gtx, th, false)
		})
		r.frame()
		want := canvas
		if c.island {
			want = island
		}
		if got := renderRig(t, r).RGBAAt(20, 20); !inkNear(got, want) {
			t.Errorf("%s: %v under the screen, want %v", name, got, want)
		}
	}
}

// An extension's screen keeps the project's tab lit, and a click on it goes
// back to the sessions.
func TestTheLitTabLeavesAnExtensionsScreen(t *testing.T) {
	u, _, _ := bodyRig(t)
	u.extension.show(extensionKey{"board", "main"})
	u.caption.Store(&captionLayout{})
	f := u.topbarFrame(C{}, u.stageView(time.Time{}), bareEdge)
	if f.active != "p" {
		t.Fatalf("the lit tab is %q, want p", f.active)
	}
	bar := newTopbar(&ui.Root{})
	f.tabs = []projectTab{{ID: "p", Name: "lich"}}
	r := newFrameRig(image.Pt(600, 60), func(gtx C, th *ui.Theme) { u.applyTopbar(bar.layout(gtx, th, f)) })
	r.frame()
	r.click(t, r.at(t, "lich"))
	if u.extension.open {
		t.Error("a click on the lit tab left the screen open")
	}
}

// A menu open in the sidebar as a shortcut brings a screen up is never drawn
// again there to be dismissed, and would keep the keyboard off the screen.
func TestAFullScreenShutsTheSidebarsMenus(t *testing.T) {
	for name, open := range map[string]func(*sidebar){
		"card":     func(s *sidebar) { s.menus["s1"].OpenAt(image.Pt(80, 200)) },
		"new":      func(s *sidebar) { s.header.newMenu.OpenAt(image.Pt(80, 100)) },
		"rail new": func(s *sidebar) { s.open = false; s.rail.foot.newMenu.OpenAt(image.Pt(60, 100)) },
		"account":  func(s *sidebar) { s.profile.panel.OpenAt(image.Pt(80, 700)) },
	} {
		u, r, _ := bodyRig(t)
		open(u.sidebar)
		r.frames(3)
		if !u.sidebar.holdsKeys() {
			t.Fatalf("%s: the menu is not open", name)
		}
		u.model.extensions.list = []backend.Extension{{ID: "board", Status: api.ExtensionRunning, Surfaces: []backend.ExtensionSurface{{ID: "main"}}}}
		u.extension.show(extensionKey{"board", "main"})
		slid(t, r)
		r.chord(key.NameEscape, 0)
		slid(t, r)
		if u.sidebar.holdsKeys() || u.extension.open {
			t.Errorf("%s: holds keys %v, screen open %v after Escape", name, u.sidebar.holdsKeys(), u.extension.open)
		}
	}
}

// Services stays on as the last project closes, and Home does not show it.
func TestHomeKeepsItsSidebarWithServicesLeftOn(t *testing.T) {
	u, r, _ := bodyRig(t)
	u.model.openServices("p")
	slid(t, r)
	u.model.mu.Lock()
	u.model.projects, u.model.activeProject = nil, ""
	u.model.mu.Unlock()
	slid(t, r)
	if !u.model.servicesShown() || u.fullScreen() {
		t.Errorf("services on %v, sidebar gone %v; want on and there", u.model.servicesShown(), u.fullScreen())
	}
}

// A collapsed sidebar comes out on hover, and must not under a full screen.
func TestACollapsedSidebarStaysInUnderAFullScreen(t *testing.T) {
	u, r, edge := bodyRig(t)
	u.sidebar.open = false
	r.settle(t)
	rail := *edge
	u.settings.open = true
	slid(t, r)
	r.hover(f32.Pt(float32(bareEdge+10), 400))
	r.now = r.now.Add(peekOpenDelay)
	r.settle(t)
	if u.sidebar.peek.out {
		t.Fatal("the collapsed sidebar came out over the screen")
	}
	u.showAgents()
	slid(t, r)
	if *edge != rail || u.sidebar.open {
		t.Errorf("back at %d, open %v, want the rail's %d", *edge, u.sidebar.open, rail)
	}
}

// Home has a project of its own, so Pulls opens over it too.
func TestPullsOverHomeTakesTheWindow(t *testing.T) {
	u, _, _ := bodyRig(t)
	u.model.homeID, u.model.home = "p", true
	u.pulls.open = true
	if !u.fullScreen() {
		t.Error("Pulls over Home kept the sidebar")
	}
}

func TestChangesKeepsTheSidebar(t *testing.T) {
	u, _, _ := bodyRig(t)
	u.model.openServices("p")
	u.git.open = true
	if u.fullScreen() {
		t.Error("Changes took the sidebar down")
	}
}

func TestTheTabsStartOnTheIslandsEdgeClearOfTheWindowsButtons(t *testing.T) {
	for name, c := range map[string]struct {
		caption captionLayout
		want    int
	}{
		"linux": {captionLayout{}, bareEdge},
		"macOS": {captionLayout{leftReserve: 78}, 78 + int(appRailWidth+barGap)},
	} {
		bar := newTopbar(&ui.Root{})
		f := topbarFrame{stripX: bareEdge, caption: c.caption, tabs: []projectTab{{ID: "p", Name: "lich"}}}
		newFrameRig(image.Pt(1440, int(topbarHeight)), func(gtx C, th *ui.Theme) { bar.layout(gtx, th, f) }).frame()
		if got := bar.laid[0].rect.Min.X; got != c.want {
			t.Errorf("%s: the first tab starts at %d, want %d", name, got, c.want)
		}
	}
}

// At 1440 wide the drawing's Marketplace has two rows to a line, and a form
// its cap. The contract changed: rows took the place of the catalog's cards.
func TestAFullScreensCardsAndFormAtTheDrawingsWidth(t *testing.T) {
	u, r, _ := bodyRig(t)
	pane := 1440 - bareEdge - int(gutter) - 2*int(ui.Space(4))
	var cards, form int
	r.draw = func(gtx C, th *ui.Theme) {
		gtx.Constraints.Max.X = pane
		cards = marketColumns(gtx, pane-int(settingsNavWidth)-2*int(marketPad))
		u.settings.section = sectionProviders
		u.settings.readingColumn(gtx, func(gtx C) D { form = gtx.Constraints.Max.X; return D{} })
	}
	r.frame()
	if cards != 2 || form != int(settingsColumn) {
		t.Errorf("%d columns, a form %d wide; want 2 and %d", cards, form, int(settingsColumn))
	}
}
