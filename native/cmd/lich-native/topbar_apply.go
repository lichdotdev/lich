package main

import (
	"fmt"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// closeConfirm asks before a project closes: closing a project kills its
// terminals, and an agent mid-turn dies with them.
type closeConfirm struct {
	dialog  ui.DialogState
	open    bool
	id      string
	name    string
	running int
	cancel  ui.Clickable
	confirm ui.Clickable
}

// layoutConfirm draws the dialog and answers the project its button closes,
// "" for none.
func (t *topbar) layoutConfirm(gtx C, th *ui.Theme) string {
	c := &t.confirm
	if !c.open && !c.dialog.Animating(gtx) {
		return ""
	}
	closed := ""
	if c.confirm.Clicked(gtx) && c.open {
		closed, c.open = c.id, false
	}
	if c.cancel.Clicked(gtx) {
		c.open = false
	}
	on := th.On(th.Popover)
	cancel := on.Button(&c.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	anyway := on.Button(&c.confirm, i18n.T("tabs.projectTabs.closeAnyway"))
	anyway.Variant = ui.VariantDestructive
	d := th.Dialog(&c.dialog, c.open, i18n.T("tabs.projectTabs.closeTitle"), closeBody(c.name, c.running))
	d.Actions = []layout.Widget{cancel.Layout, anyway.Layout}
	if d.Layout(gtx) {
		c.open = false
	}
	return closed
}

func closeBody(name string, running int) string {
	return i18n.T("tabs.projectTabs.closeBody", i18n.Args{"name": name, "count": running})
}

// applyTopbar carries out what the strip's clicks asked for.
func (u *window) applyTopbar(act topbarAction) {
	u.applySettingsAction(act)
	if act.tour != "" {
		u.startGuide(act.tour)
	}
	if act.welcome {
		u.reopenWelcome()
	}
	if act.captionClicked {
		// Off the frame: Window.Option waits on the event loop this frame
		// is holding.
		go u.performCaption(act.caption)
	}
	if act.agents {
		u.showAgents()
	}
	if act.sessions || act.bots {
		// Collapsed, the button of the screen already open keeps its list open.
		if !u.sidebar.open && u.listOnScreen(act.bots) {
			u.setSidebarOpen(layout.Context{}, true)
			u.model.invalidate()
		} else {
			u.showList(act.bots)
		}
	}
	if act.extensions {
		u.toggleMarketplace()
	}
	if act.home || act.show != "" {
		// A project tab leaves Pulls up, to follow it.
		if act.home {
			u.pulls.hide()
		}
		u.viewer.close()
		u.extension.hide()
		u.usageView.hide()
		u.git.open = false
	}
	if act.pulls {
		u.togglePulls()
	}
	if act.usage {
		u.toggleUsage()
	}
	if act.services {
		u.toggleServices()
	}
	if act.extension.ext != "" {
		u.toggleExtension(act.extension)
	}
	if act.home {
		u.model.showHome()
		u.model.invalidate()
		u.saveScreen("")
	}
	if act.show != "" {
		u.showStripTab(act.show)
	}
	if act.ask != "" {
		u.requestClose(act.ask)
	}
	if act.pinProject != "" {
		u.model.setProjectPinned(act.pinProject, act.pin)
		u.model.invalidate()
		go func() {
			if err := u.model.persistPinnedProjects(u.ctx); err != nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("tabs.topbarApply.pinProjectFailed", i18n.Args{"error": backend.ErrorText(err)})})
			}
		}()
	}
	if r := act.renamed; r.id != "" && u.model.renameLayout(r.id, r.name) {
		u.model.saveLayouts()
		u.model.invalidate()
	}
	if act.close != "" {
		u.closeProject(act.close)
	}
	if d := act.drop; d.ID != "" && u.model.moveLayout(d.ID, d.Over) {
		u.model.saveLayouts()
		u.model.invalidate()
	} else if d.ID != "" {
		if ids := u.model.moveProject(d.ID, d.Over); ids != nil {
			u.model.invalidate()
			go func() {
				if err := u.model.storeOrder(u.ctx, ids); err != nil {
					u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("tabs.topbarApply.reorderFailed", i18n.Args{"error": backend.ErrorText(err)})})
					u.model.invalidate()
				}
			}()
		}
	}
	if n := act.notify; n != nil {
		u.openNotification(*n)
	}
	if act.dismiss != "" {
		u.model.dismiss(u.ctx, act.dismiss)
		u.model.invalidate()
	}
	if act.pick {
		go u.pickProject()
	}
	if r := act.reopen; r != nil {
		go u.reopenProject(*r)
	}
	if act.server != "" {
		u.openServerFolder(act.server)
	}
	if act.addServer {
		u.startServerAdd()
	}
}

// applySettingsAction opens or closes Settings from the strip: its button,
// a tab's "Project settings…", and a tab or Home leaving it for the stage.
func (u *window) applySettingsAction(act topbarAction) {
	open := func(scope string) {
		tabs, _ := u.model.projectTabs()
		u.settings.leaveMarket()
		u.settings.show(scope, settingsProjectsOf(tabs))
	}
	leaving := act.home || act.show != ""
	switch {
	case act.projectSettings != "":
		open(act.projectSettings)
	case act.settings && u.settings.open && !u.settings.onMarket(), leaving && u.settings.open:
		u.settings.hide()
	case act.settings:
		open("")
	default:
		return
	}
	u.model.invalidate()
}

// showAgents is the rail's way back to the sessions from any screen it
// opened.
func (u *window) showAgents() {
	u.uncoverStage()
	if u.model.servicesShown() {
		u.model.closeServices()
	}
	u.model.invalidate()
}

// toggleMarketplace opens the Marketplace, this computer's, or closes it
// while it is open.
func (u *window) toggleMarketplace() {
	if u.settings.open && u.settings.onMarket() {
		u.settings.hide()
	} else {
		u.uncoverStage()
		tabs, _ := u.model.projectTabs()
		u.settings.openSection(sectionExtensions)
		u.settings.show("", settingsProjectsOf(tabs))
	}
	u.model.invalidate()
}

// customizeFooter is the footer menu's Customize footer…: Settings opens on
// the Footer row, lit.
func (u *window) customizeFooter() {
	tabs, _ := u.model.projectTabs()
	u.settings.reveal(sectionAppearance, i18n.T("settings.footerSettings.title"), settingsProjectsOf(tabs))
	u.model.invalidate()
}

// showProject puts a tab's project on screen and records it as the screen
// the next window opens on.
func (u *window) showProject(id string) {
	if !u.model.setActiveProject(id) {
		return
	}
	u.model.invalidate()
	u.saveScreen(id)
}

// showStripTab puts a strip tab on screen: a project, or a layout. A project
// keeps Pulls up, which follows it; a layout is its sessions, and the tab of
// the project already on screen is the way back to them.
func (u *window) showStripTab(id string) {
	if id == u.model.shownProjectID() {
		u.pulls.hide()
	}
	u.uncoverForProject()
	if u.model.showLayout(u.ctx, id) {
		u.pulls.hide()
		u.model.invalidate()
		return
	}
	u.showProject(id)
}

func (u *window) saveScreen(projectID string) {
	go func() { u.logErr("save last screen", saveLastScreen(u.ctx, u.client, projectID)) }()
}

// requestClose closes a project at once, or asks first while any of its
// sessions is mid-turn.
func (u *window) requestClose(id string) {
	if u.model.isLayout(id) {
		u.model.closeLayout(u.ctx, id)
		u.model.invalidate()
		return
	}
	// Its server cannot be told, nor counted on for what runs there.
	if u.model.awayFrom(id) {
		u.closeHere(id)
		return
	}
	running := u.model.runningIn(id)
	if running == 0 {
		u.closeProject(id)
		return
	}
	tabs, _ := u.model.projectTabs()
	for _, tab := range tabs {
		if tab.ID == id {
			c := &u.topbar.confirm
			c.open, c.id, c.name, c.running = true, id, tab.Name, running
			// The dialog was laid out at the top of this frame, closed.
			u.model.invalidate()
		}
	}
}

// closeProject has the backend close a project. A local tab leaves, and the
// screen moves, when project-closed comes back (projectClosed), and a refusal
// is a toast with the strip as it was. A server's tab leaves at once and stays
// closed here until its server confirms: a call over an ssh forward that died
// hangs until ssh gives up, and the click would look swallowed.
func (u *window) closeProject(id string) {
	remote := backend.ServerOf(id) != ""
	var shown []string
	if remote {
		shown = u.closeHere(id)
	}
	go func() {
		sessions, err := u.model.askClose(u.ctx, id)
		if err != nil && cannotReach(id, err) {
			return
		}
		if err != nil {
			u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("tabs.topbarApply.closeProjectFailed", i18n.Args{"error": backend.ErrorText(err)})})
			return
		}
		if remote {
			sessions = shown
		}
		for _, s := range sessions {
			u.logErr("close terminal", u.client.For(s).CloseTerminal(u.ctx, s))
		}
	}()
}

// closeHere closes a server project's tab without waiting on its server, and
// keeps it closed when the server lists it again (closed_here.go). It answers
// the sessions the tab held.
func (u *window) closeHere(id string) []string {
	out, ok := u.model.closeHere(id)
	if !ok {
		return nil
	}
	u.projectClosed(out)
	u.model.closed.stale()
	u.model.invalidate()
	go func() { u.logErr("save the projects closed here", u.model.persistClosedHere(u.ctx)) }()
	return out.sessions
}

// projectClosed carries out what a project leaving the strip leaves to do:
// stop its sessions' terminals, forget their spawn decisions (the processes
// they were made for end with it) and move the screen off it.
func (u *window) projectClosed(out closedProject) {
	for _, s := range out.sessions {
		u.terms.drop(s)
		u.gate.forget(s)
	}
	if out.moved {
		if out.next == "" || !u.model.setActiveProject(out.next) {
			u.model.showHome()
		}
		u.saveScreen(out.next)
	}
}

// openNotification routes a queue row to its project and session.
func (u *window) openNotification(n notification) { u.openSession(n.projectID, n.ID) }

// openSession puts a session of any open project on screen.
func (u *window) openSession(projectID, id string) {
	if !u.model.setActiveProject(projectID) {
		return
	}
	u.model.setActive(u.ctx, id)
	u.uncover.Store(true)
	u.model.invalidate()
	u.saveScreen(projectID)
	go func() { u.logErr("set active session", u.client.For(projectID).SetActiveSession(u.ctx, projectID, id)) }()
}

// focusSession is `lich focus`: the card comes up, over any screen covering
// it too.
func (u *window) focusSession(projectID, id string) {
	u.openSession(projectID, id)
}

// pickProject opens the directory picker and adopts what it answers.
func (u *window) pickProject() {
	p, err := u.client.PickProject(u.ctx)
	if err != nil || p == nil {
		u.logErr("open project", err)
		return
	}
	u.logErr("open project", u.adopt(*p))
}

// reopenProject opens a recent project; one whose directory is gone asks the
// picker where it went, keeping its id, or Open folder on its server.
func (u *window) reopenProject(r backend.RecentProject) {
	there, err := u.client.For(r.Path).PathExists(u.ctx, r.Path)
	if err != nil {
		u.logErr("reopen project", err)
		return
	}
	if there {
		u.logErr("reopen project", u.adopt(r))
		return
	}
	if backend.ServerOf(r.ID) != "" {
		u.relocateServerFolder(r)
		return
	}
	moved, err := u.client.For(r.ID).RelocateProject(u.ctx, r.ID)
	if err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("shell.projects.relocateFailed", i18n.Args{"error": backend.ErrorText(err)})})
		return
	}
	if moved == nil {
		return
	}
	if err := u.adopt(*moved); err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("shell.projects.relocateFailed", i18n.Args{"error": backend.ErrorText(err)})})
		return
	}
	u.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("shell.projects.relocated", i18n.Args{"name": moved.Name, "path": displayPath(moved.Path)})})
}

// adopt adds (or reopens) the project, reloads, and puts it on screen.
func (u *window) adopt(p backend.RecentProject) error {
	if err := u.client.For(p.ID).AddProject(u.ctx, p.ID, p.Name, p.Path); err != nil {
		return fmt.Errorf("add project: %w", err)
	}
	if u.model.reopenHere(p.ID) {
		go func() { u.logErr("save the projects closed here", u.model.persistClosedHere(u.ctx)) }()
	}
	if err := u.model.reloadBackend(u.ctx, backend.ServerOf(p.ID)); err != nil {
		return fmt.Errorf("reload: %w", err)
	}
	u.logErr("load folds", u.model.loadFolds(u.ctx))
	u.showProject(p.ID)
	return nil
}
