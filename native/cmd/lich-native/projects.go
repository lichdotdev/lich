package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
)

// homeScreen is the route saved for Home.
const homeScreen = "/"

const pinnedProjectsKey = "window.pinnedProjects"

// screenPath is the route saved under lastScreenKey for a project's screen,
// Home for "".
func screenPath(projectID string) string {
	if projectID == "" {
		return homeScreen
	}
	return "/projects/" + projectID
}

// saveLastScreen saves the screen the next window opens on, a global setting.
func saveLastScreen(ctx context.Context, c *backend.Client, projectID string) error {
	return c.SetSetting(ctx, lastScreenKey, "", screenPath(projectID))
}

// projectTab is what one project tab draws.
type projectTab struct {
	ID, Name, Path string
	pinned         bool
	// status is the badge, statusNone on the active tab: its cards are on
	// screen saying the same, per session.
	status string
	// layout marks a split layout's tab, whose Path lists its sessions.
	layout bool
	// agents are the providers the project's sessions run, each once, and
	// working whether one of them is mid-turn: Settings' scope menu shows them.
	agents  []string
	working bool
	// server is the server the project lives on, "" for this machine, with
	// its name, where ssh reaches it, and whether the window lost its way to
	// it for now.
	server, host, destination string
	detached                  bool
}

// projectTabs is the strip: every open project in order with its badge, and
// the one on screen, "" on Home.
func (m *model) projectTabs() (tabs []projectTab, active string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.shownProject(); p != nil && !m.home {
		active = p.ID
	}
	for _, p := range m.shownOrder() {
		if p.ID == m.homeID {
			continue
		}
		t := projectTab{ID: p.ID, Name: p.Name, Path: p.Path, pinned: m.pinnedProjects[p.ID], server: backend.ServerOf(p.ID)}
		if t.server != "" {
			t.host, t.destination, t.detached = m.serverTab(t.server)
		}
		t.agents, t.working = m.projectAgents(p)
		if p.ID != active {
			t.status = m.status.projectStatus(sessionIDs(p))
		}
		tabs = append(tabs, t)
	}
	return tabs, active
}

func loadPinnedProjects(ctx context.Context, c *backend.Client) (map[string]bool, error) {
	raw, err := c.GetSetting(ctx, pinnedProjectsKey, "")
	if err != nil {
		return nil, err
	}
	pinned := make(map[string]bool)
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &pinned); err != nil {
			return nil, err
		}
	}
	return pinned, nil
}

func (m *model) setProjectPinned(id string, pinned bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pinnedProjects == nil {
		m.pinnedProjects = make(map[string]bool)
	}
	if pinned {
		m.pinnedProjects[id] = true
	} else {
		delete(m.pinnedProjects, id)
	}
}

func (m *model) persistPinnedProjects(ctx context.Context) error {
	m.pinnedWriteMu.Lock()
	defer m.pinnedWriteMu.Unlock()
	m.mu.Lock()
	data, err := json.Marshal(m.pinnedProjects)
	m.mu.Unlock()
	if err != nil {
		return err
	}
	return m.client.SetSetting(ctx, pinnedProjectsKey, "", string(data))
}

// projectAgents is the providers p's sessions run, each once in the order its
// sessions stand, and whether one of them is mid-turn.
func (m *model) projectAgents(p backend.Project) (kinds []string, working bool) {
	for _, s := range p.Sessions {
		if s.Kind != "shell" && !slices.Contains(kinds, s.Kind) {
			kinds = append(kinds, s.Kind)
		}
		switch m.status.status(s.ID) {
		case statusBusy, statusCompacting:
			working = true
		}
	}
	return kinds, working
}

func sessionIDs(p backend.Project) []string {
	ids := make([]string, len(p.Sessions))
	for i, s := range p.Sessions {
		ids[i] = s.ID
	}
	return ids
}

// showHome puts Home on screen. The active project is kept, so the sidebar
// and footer have nothing to show until a tab is chosen again.
func (m *model) showHome() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.home, m.shownLayout, m.editorOn = true, "", ""
	if p := m.projectByID(m.homeID); p != nil {
		m.active = p.ActiveSessionID
	}
	m.aloneLocked()
}

// onHome reports whether Home is on screen: chosen, or no project is open.
func (m *model) onHome() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.home || m.shownProject() == nil
}

// projectByID is the open project with id, nil when none is. Callers hold m.mu.
func (m *model) projectByID(id string) *backend.Project {
	if i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == id }); i >= 0 {
		return &m.projects[i]
	}
	return nil
}

// projectName is the name of the open project with id, "" when none is.
func (m *model) projectName(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.projectByID(id); p != nil {
		return p.Name
	}
	return ""
}

// projectDir is where project id's commands run, as displayPath shows it.
func (m *model) projectDir(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.projectByID(id); p != nil {
		return displayPath(p.Path)
	}
	return ""
}

// homeSessionLabel and homeNextSeq seed the home project's first shell the
// way newSession numbers one.
const (
	homeSessionLabel = "Shell 1"
	homeNextSeq      = 1
)

// ensureHome opens the home directory's project with a shell in it when the
// workspace does not hold it, and returns the workspace as it stands after.
func (m *model) ensureHome(ctx context.Context, ps []backend.Project) ([]backend.Project, error) {
	home, added, err := m.addHome(ctx, ps)
	if err != nil || !added {
		return ps, err
	}
	if err := m.client.For(home.ID).AddSession(ctx, home.ID, backend.Key(backend.ServerOf(home.ID), strings.ToLower(rand.Text())), homeSessionLabel, "shell", "", homeNextSeq); err != nil {
		return nil, err
	}
	return m.client.LoadState(ctx)
}

// addHome opens the home directory's project, with no session, when ps does
// not hold it, and reports whether it did.
func (m *model) addHome(ctx context.Context, ps []backend.Project) (backend.Project, bool, error) {
	home, err := m.client.HomeProject(ctx)
	if err != nil {
		return home, false, err
	}
	m.mu.Lock()
	m.homeID = home.ID
	m.mu.Unlock()
	if slices.ContainsFunc(ps, func(p backend.Project) bool { return p.ID == home.ID }) {
		return home, false, nil
	}
	return home, true, m.client.AddProject(ctx, home.ID, home.Name, home.Path)
}

// openHome opens the home directory's project when the workspace lost it and
// puts Home on screen. No session is seeded: the caller opens the one it needs.
func (m *model) openHome(ctx context.Context) error {
	ps, err := m.client.LoadState(ctx)
	if err != nil {
		return err
	}
	if _, _, err := m.addHome(ctx, ps); err != nil {
		return err
	}
	if err := m.reload(ctx); err != nil {
		return err
	}
	m.showHome()
	return nil
}

// runningIn counts a project's sessions holding a turn, which closing it would
// kill.
func (m *model) runningIn(projectID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == projectID })
	if i < 0 {
		return 0
	}
	return len(m.status.running(sessionIDs(m.projects[i])))
}

// closedProject is what closing a project leaves to do: stop its sessions'
// terminals and, when it was on screen, show next ("" for Home).
type closedProject struct {
	sessions []string
	moved    bool
	next     string
}

// closeProject drops a project from the strip. Closing the one on screen moves
// to the tab before it, else the one after, else Home; any other leaves the
// screen alone. ok is false when no open project has that id.
func (m *model) closeProject(id string) (closedProject, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == id })
	if i < 0 {
		return closedProject{}, false
	}
	shown := m.shownProject()
	out := closedProject{sessions: sessionIDs(m.projects[i]), moved: shown != nil && shown.ID == id}
	if out.moved {
		switch {
		case i > 0:
			out.next = m.projects[i-1].ID
		case i+1 < len(m.projects):
			out.next = m.projects[i+1].ID
		}
	}
	m.projects = slices.Delete(m.projects, i, i+1)
	return out, true
}

// shownOrder is the open projects as the strip draws them: pending drag order
// over stored order, with pinned projects grouped first. Callers hold m.mu.
func (m *model) shownOrder() []backend.Project {
	var ordered []backend.Project
	if m.pendingOrder == nil {
		ordered = slices.Clone(m.projects)
	} else {
		ordered = orderedBy(m.projects, m.pendingOrder)
	}
	slices.SortStableFunc(ordered, func(a, b backend.Project) int {
		if m.pinnedProjects[a.ID] == m.pinnedProjects[b.ID] {
			return 0
		}
		if m.pinnedProjects[a.ID] {
			return -1
		}
		return 1
	})
	return ordered
}

// orderedBy is ps in the order of ids, a project ids does not name last.
func orderedBy(ps []backend.Project, ids []string) []backend.Project {
	out := slices.Clone(ps)
	rank := func(p backend.Project) int {
		if i := slices.Index(ids, p.ID); i >= 0 {
			return i
		}
		return len(ids)
	}
	slices.SortStableFunc(out, func(a, b backend.Project) int { return rank(a) - rank(b) })
	return out
}

// moveProject shows a tab dropped over another at once and returns the full
// order to store, nil when nothing moved. What it shows is a drag in flight,
// not the store's order: that changes when projects-reordered arrives.
func (m *model) moveProject(id, over string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	shown := m.shownOrder()
	ids := make([]string, len(shown))
	for i, p := range shown {
		ids[i] = p.ID
	}
	next := arrayMove(ids, id, over)
	if slices.Equal(next, ids) {
		return nil
	}
	m.pendingOrder = next
	return next
}

// storeOrder asks the backend to keep the order a drag showed. A refusal takes
// the drag back, so the strip returns to what is stored.
func (m *model) storeOrder(ctx context.Context, ids []string) error {
	err := m.client.ReorderProjects(ctx, ids)
	if err != nil {
		m.mu.Lock()
		if slices.Equal(m.pendingOrder, ids) {
			m.pendingOrder = nil
		}
		m.mu.Unlock()
	}
	return err
}

// applyOrder is projects-reordered: the order the backend stored, from this
// window's drag or from another client. It settles the drag it confirms.
func (m *model) applyOrder(server string, ids []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects = fromServer(m.projects, server, orderedBy(projectsOf(m.projects, server), ids), projectKey)
	if slices.Equal(m.pendingOrder, ids) {
		m.pendingOrder = nil
	}
}

// errHomeIsPermanent refuses closing the home project: Home always has one.
var errHomeIsPermanent = errors.New("the home project cannot be closed")

// askClose has the backend close a project and answers the sessions it held,
// whose terminals the caller stops once the close went through. No tab moves
// here: it leaves the strip when project-closed comes back.
func (m *model) askClose(ctx context.Context, id string) ([]string, error) {
	m.mu.Lock()
	if id == m.homeID {
		m.mu.Unlock()
		return nil, errHomeIsPermanent
	}
	i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == id })
	var sessions []string
	if i >= 0 {
		sessions = sessionIDs(m.projects[i])
	}
	m.mu.Unlock()
	if err := m.client.For(id).CloseProject(ctx, id); err != nil {
		return nil, err
	}
	return sessions, nil
}

// notification is a row of the bell's queue.
type notification struct {
	pendingStatus
	projectID, projectName, sessionLabel string
	// host is the name of the server the session runs on, "" for a local one.
	host string
}

// notifications joins the pending queue to the open projects, dropping a
// session that is gone (nowhere to route) and the focused one, whose own
// terminal already shows its state.
func (m *model) notifications() []notification {
	m.mu.Lock()
	defer m.mu.Unlock()
	focused := ""
	if p := m.shownProject(); p != nil {
		focused = m.active
	}
	var out []notification
	for _, item := range m.status.pending() {
		p, i := m.sessionAt(item.ID)
		if p == nil || item.ID == focused {
			continue
		}
		n := notification{pendingStatus: item, projectID: p.ID, projectName: p.Name, sessionLabel: p.Sessions[i].Label}
		if server := backend.ServerOf(p.ID); server != "" {
			n.host = m.serverName(server)
		}
		out = append(out, n)
	}
	return out
}

// dismiss takes a session out of the bell's queue; dismissing a finished
// turn reads it.
func (m *model) dismiss(ctx context.Context, id string) {
	m.mu.Lock()
	read := m.status.dismiss(id)
	m.mu.Unlock()
	if read {
		m.markRead(ctx, id)
	}
}
