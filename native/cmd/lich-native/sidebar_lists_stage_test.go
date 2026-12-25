package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/input"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func oneBot(id string) []api.Bot {
	return []api.Bot{{SessionID: id, Label: id, Role: "r", ProjectID: "p"}}
}

// blockListRig draws the sidebar's list alone.
func blockListRig(m *model, s *sidebar) *frameRig {
	root, act := s.root, new(sidebarAction)
	return newFrameRig(image.Pt(280, 400), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D { return s.blockList(gtx, th, m.sidebarBlocks(sidebarFilter{}), "", act) })
	})
}

// Bots picked with nothing in it, then the session that was there comes back by
// a toast, the palette or its project's tab.
func TestASessionBackOnTheStageBringsItsListBack(t *testing.T) {
	m, _ := sidebarModel(t, ss("plain"))
	m.botsListShown()
	m.switchList(true)
	if !m.botsListShown() || !m.botsEmptyShown() {
		t.Fatal("Bots with nothing in it is not up")
	}
	m.setActive(t.Context(), "plain")
	if m.botsListShown() {
		t.Error("plain is on the stage and the sidebar shows Bots")
	}
}

func TestNoBotsYetGoesOnceThereIsARow(t *testing.T) {
	m, _ := sidebarModel(t, ss("plain"))
	m.botsListShown()
	m.switchList(true)
	m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}})
	if m.botsEmptyShown() {
		t.Error("a channel is listed and the stage says No bots yet")
	}
}

// A project keeps its own list: another with no session is not on the empty
// Bots, and coming back shows the list of what is on the stage.
func TestTheEmptyBotsListIsItsProjectsAlone(t *testing.T) {
	m, _ := sidebarModel(t, ss("plain"))
	m.projects[0].ActiveSessionID = "plain"
	m.projects = append(m.projects, backend.Project{ID: "q", Name: "q", Path: "/q"})
	m.botsListShown()
	m.switchList(true)
	m.setActiveProject("q")
	if m.botsListShown() || m.botsEmptyShown() {
		t.Error("a project with no session says No bots yet")
	}
	m.setActiveProject("p")
	if m.botsListShown() {
		t.Error("plain is on the stage and the sidebar shows Bots")
	}
}

// An empty list stays empty through a reload, either list: the session stored
// for the project is the other one's.
func TestAReloadKeepsAnEmptyList(t *testing.T) {
	for name, c := range map[string]struct {
		sessions []string
		// layout is the two panes of a layout, the first of them the stored session.
		layout []string
		bots   bool
	}{
		"Sessions in a project of bots":        {sessions: []string{"bot"}},
		"Bots in a project of sessions":        {sessions: []string{"plain"}, bots: true},
		"Sessions with all of them in layouts": {sessions: []string{"plain", "bot"}, layout: []string{"plain", "mate"}},
		"Bots with all of them in layouts":     {sessions: []string{"bot", "plain"}, layout: []string{"bot", "mate"}, bots: true},
	} {
		if c.layout != nil {
			c.sessions = append(c.sessions, c.layout[1])
		}
		m, _ := sidebarModel(t, ss(c.sessions...))
		m.bots.set("", oneBot("bot"))
		m.projects[0].ActiveSessionID = c.sessions[0]
		if c.layout != nil {
			// A row of the other list stays loose, for the window to jump to.
			m.layouts.open("l", c.layout[0], c.layout[1], edgeRight)
		}
		m.botsListShown()
		m.switchList(c.bots)
		m.mu.Lock()
		m.settleProjects()
		if m.active != "" || m.botsListShown() != c.bots {
			t.Errorf("%s: after a reload %q is on the stage, Bots %v", name, m.active, m.botsListShown())
		}
	}
}

// The layout notice applies to the displayed list, whether Sessions or Bots.
func TestAllInALayoutIsSaidOfTheListShown(t *testing.T) {
	for name, c := range map[string]struct {
		sessions []string
		bots     bool
		want     bool
	}{
		"Sessions all in layouts, a bot loose": {sessions: []string{"s1", "s2", "bot"}, want: true},
		"Bots all in layouts, a session loose": {sessions: []string{"bot", "s1", "s2"}, bots: true, want: true},
		"no Sessions at all":                   {sessions: []string{"bot", "bot2"}},
		"a Sessions row loose":                 {sessions: []string{"s1", "s2", "s3"}},
	} {
		m, _ := sidebarModel(t, ss(c.sessions...))
		m.bots.set("", []api.Bot{{SessionID: "bot", Role: "r", ProjectID: "p"}, {SessionID: "bot2", Role: "r", ProjectID: "p"}})
		m.layouts.open("l", c.sessions[0], c.sessions[1], edgeRight)
		m.active, m.list = "", sidebarList{project: "p", bots: c.bots}
		if got := m.everySessionInALayout(); got != c.want {
			t.Errorf("%s: all in a layout %v, want %v", name, got, c.want)
		}
	}
}

// A folder's rename field left open as a layout takes the sidebar goes with
// its folder, or it would hold the keyboard the pane should have.
func TestAFoldersRenameClosesUnderALayout(t *testing.T) {
	m, _ := newLayoutsModel(t)
	m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "plain", Label: "plain"})
	m.projects[0].Sessions[1].Folder = "F"
	m.splitBeside(t.Context(), "orch", "plain", edgeRight, false)
	m.setActive(t.Context(), "notes")
	root := new(ui.Root)
	s := newSidebar(root)
	s.open, s.widthRem = true, 20
	r := newFrameRig(image.Pt(400, 400), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			s.layout(gtx, th, m, m.active)
			return D{Size: gtx.Constraints.Max}
		})
	})
	r.settle(t)
	s.blocks[foldKey("lich", folderKey("F"))].rename.Start("F")
	r.frames(4)
	if !s.holdsKeys() {
		t.Fatal("no field to start with")
	}
	m.setActive(t.Context(), "orch")
	r.frames(4)
	if s.holdsKeys() {
		t.Error("a field nobody sees keeps the keyboard")
	}
}

func TestBotsBringsBackASeatOrARoutineSession(t *testing.T) {
	for _, seat := range []string{"seat", "routine"} {
		m := seatBrowserModel(t)
		m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "plain", Label: "plain"})
		m.setActive(t.Context(), seat)
		m.botsListShown()
		m.setActive(t.Context(), "plain")
		m.botsListShown()
		if c, s := m.switchList(true); s != seat {
			t.Errorf("back to Bots opened channel %q session %q, want %q", c, s, seat)
		}
	}
}

// A wait in the list that is not up is one chord away, as the rail's dot says.
func TestNextWaitingReachesTheOtherList(t *testing.T) {
	for waiting, on := range map[string]string{"bot": "plain", "plain": "bot"} {
		m, _ := sidebarModel(t, ss("bot", "plain"))
		m.bots.set("", oneBot("bot"))
		m.active = on
		reportStatus(m, waiting, statusWaiting)
		u := &window{model: m, sidebar: newSidebar(&ui.Root{})}
		if got := u.waitingTarget(); got != waiting {
			t.Errorf("from %s the waiting target is %q, want %q", on, got, waiting)
		}
	}
}

func TestClosingASessionStaysOnItsList(t *testing.T) {
	for closed, want := range map[string]string{"plain1": "plain2", "plain2": "plain1"} {
		m, _ := sidebarModel(t, ss("plain1", "bot", "plain2"))
		m.bots.set("", oneBot("bot"))
		m.active = closed
		m.botsListShown()
		m.closeSession(closed)
		if m.active != want || m.botsListShown() {
			t.Errorf("closing %s put %q on the stage, Bots %v; want %q", closed, m.active, m.botsListShown(), want)
		}
	}
}

// A seat's worker, or one whose opener is gone, is in its bot's block: indented
// under it, and gone with it while its card is in the air.
func TestEverySessionOfABotStandsUnderIt(t *testing.T) {
	m := seatBrowserModel(t)
	m.projects[0].Sessions = append(m.projects[0].Sessions,
		backend.Session{ID: "sw", Label: "sw", OriginSessionID: "seat", GitBot: "orch"},
		backend.Session{ID: "lost", Label: "lost", OriginSessionID: "gone", GitBot: "orch"})
	b := m.sidebarBlocks(sidebarFilter{}).blocks[0]
	rows := blockRows(b, b.sessions)
	for _, r := range rows[1:] {
		if r.inset == 0 {
			t.Errorf("%s stands at the bot's own indent", r.key)
		}
	}
	if got := rows[0].kids; got != 3 {
		t.Errorf("the bot counts %d sessions, want 3", got)
	}
	b.motherFolds = map[string]bool{"orch": true}
	if got := rowShape(blockRows(b, b.sessions)); len(got) != 1 {
		t.Errorf("the folded bot still shows %v", got)
	}
}

func TestRenameIsNotOfferedForASessionWithNoRow(t *testing.T) {
	m, _ := sidebarModel(t, ss("bot", "plain"))
	m.bots.set("", oneBot("bot"))
	m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}})
	m.active = "plain"
	m.openChannel("c")
	u := &window{model: m, sidebar: newSidebar(&ui.Root{})}
	u.sidebar.open = true
	if u.canRename() {
		t.Error("a session under a channel offers Rename")
	}
	u.hotkeyRename(C{Ops: new(op.Ops), Source: new(input.Router).Source()})
	if u.sidebar.holdsKeys() {
		t.Error("a rename nobody sees holds the keyboard from the terminal")
	}
}

func TestARenameWhoseRowIsGoneLetsTheKeyboardGo(t *testing.T) {
	m, _ := sidebarModel(t, ss("aa"))
	m.bots.set("", oneBot("aa"))
	m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}})
	m.active = "aa"
	s := newSidebar(new(ui.Root))
	r := blockListRig(m, s)
	r.play(30)
	s.renames[channelRowPrefix+"c"].Start("launch")
	r.play(5)
	m.channels.set("", nil)
	r.play(5)
	if s.holdsKeys() {
		t.Error("the deleted channel's field still holds the keyboard")
	}
}

func TestBackOnSessionsNothingPlaysItsEntrance(t *testing.T) {
	m, _ := sidebarModel(t, ss("aa", "s1", "s2", "s3"))
	m.bots.set("", oneBot("aa"))
	m.active = "s1"
	s := newSidebar(new(ui.Root))
	r := blockListRig(m, s)
	r.play(60)
	m.active = "aa"
	r.play(60)
	m.active = "s1"
	r.play(3)
	var runs []int
	for _, b := range s.blocks {
		runs = append(runs, len(b.tree.runs))
	}
	if slices.ContainsFunc(runs, func(n int) bool { return n > 0 }) {
		t.Errorf("rows animate in on the switch: %v", runs)
	}
}
