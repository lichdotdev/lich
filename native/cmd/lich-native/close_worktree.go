package main

import (
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// worktreeLeftBy is the project and the worktree whose last open session is
// id, the close that decides that checkout's fate. path is empty when the
// session shares its checkout or runs in the project's own directory.
func (m *model) worktreeLeftBy(id string) (project backend.Project, path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, i := m.sessionAt(id)
	if p == nil || p.Sessions[i].Path == "" {
		return backend.Project{}, ""
	}
	path = p.Sessions[i].Path
	if slices.ContainsFunc(p.Sessions, func(s backend.Session) bool { return s.ID != id && s.Path == path }) {
		return backend.Project{}, ""
	}
	return *p, path
}

// removeClosedWorktree is the closed toast's Remove worktree: the close
// already parked the session, so what is left is the checkout. One lich did
// not create, or one holding uncommitted work, is named in a dialog before it
// goes, as useWorktreeClose does; a failed check reads as the half that asks.
func (u *window) removeClosedWorktree(project backend.Project, path string, parked <-chan error) {
	if err := <-parked; err != nil {
		return // closeSession logged it; the session still holds the checkout
	}
	adopted, err := u.client.For(path).WorktreeAdopted(u.ctx, path)
	adopted = adopted || err != nil
	dirty, err := u.client.For(path).WorktreeDirty(u.ctx, path)
	u.logErr("worktree dirty", err)
	if adopted || dirty {
		u.closeWorktree.ask(project, path, adopted, dirty)
		u.model.invalidate()
		return
	}
	u.removeCheckout(project, path, false, false)
}

// closeWorktreeConfirm asks before the closed toast removes a worktree lich
// did not create or one with uncommitted changes.
type closeWorktreeConfirm struct {
	dialog ui.DialogState
	// mu guards the question, which the removal asks off the frame.
	mu             sync.Mutex
	open           bool
	project        backend.Project
	path           string
	adopted, dirty bool
	// picked are the worktrees of Settings' list the question is about, nil
	// for the closed toast's one.
	picked []worktreeRemoval
	// cancel and confirm are this question's alone, so a press begun on the one
	// before it answers nothing here; shown is when it was first drawn.
	cancel, confirm *ui.Clickable
	shown           time.Time
}

// unreadAnswer is how long a question is up before a click on it counts: the
// longest gap between the halves of a double click, Windows' default.
const unreadAnswer = 500 * time.Millisecond

// fresh readies the dialog for another question. Call it under mu.
func (c *closeWorktreeConfirm) fresh() {
	c.open, c.cancel, c.confirm, c.shown = true, new(ui.Clickable), new(ui.Clickable), time.Time{}
}

// answered is a yes to the question on screen, from a click that began once it
// had been there long enough to be read.
func (c *closeWorktreeConfirm) answered(gtx C) bool {
	if c.shown.IsZero() {
		c.shown = gtx.Now
	}
	if !c.confirm.Clicked(gtx) || !c.open {
		return false
	}
	began := gtx.Now
	if presses := c.confirm.History(); len(presses) > 0 {
		began = presses[len(presses)-1].Start
	}
	return began.Sub(c.shown) >= unreadAnswer
}

func (c *closeWorktreeConfirm) ask(project backend.Project, path string, adopted, dirty bool) {
	c.mu.Lock()
	c.fresh()
	c.project, c.path, c.adopted, c.dirty, c.picked = project, path, adopted, dirty, nil
	c.mu.Unlock()
}

// askPicked is the question about the worktrees picked in Settings.
func (c *closeWorktreeConfirm) askPicked(picked []worktreeRemoval) {
	c.mu.Lock()
	c.fresh()
	c.picked = picked
	c.mu.Unlock()
}

// copy is the dialog's title, description and action for what the checkout
// holds. A dirty one is removed with force, and the adopted sentence leads
// when both apply, so the directory is named as the user's before it goes.
func (c *closeWorktreeConfirm) copy() (title, desc, action string) {
	if len(c.picked) > 0 {
		return pickedCopy(c.picked)
	}
	title, action = i18n.T("sidebar.worktreeCloseDialogs.closeTitle"), i18n.T("sidebar.worktreeCloseDialogs.remove")
	if c.adopted {
		desc = i18n.T("sidebar.closeWorktree.adopted", i18n.Args{"path": c.path})
	}
	if c.dirty {
		title, action = i18n.T("sidebar.worktreeCloseDialogs.dirtyTitle"), i18n.T("sidebar.worktreeCloseDialogs.discardAndRemove")
		desc = strings.TrimSpace(desc + " " + i18n.T("sidebar.worktreeCloseDialogs.dirtyDescription", i18n.Args{"path": c.path}))
	}
	return title, desc, action
}

// layoutCloseWorktreeConfirm draws the question and removes on its yes. The
// removal acknowledges an adopted checkout: the dialog just named it.
func (u *window) layoutCloseWorktreeConfirm(gtx C, th *ui.Theme) {
	c := &u.closeWorktree
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.open && !c.dialog.Animating(gtx) {
		return
	}
	if c.answered(gtx) {
		c.open = false
		if project, path, force := c.project, c.path, c.dirty; len(c.picked) == 0 {
			go u.removeCheckout(project, path, force, true)
		} else {
			go u.takeWorktrees(c.picked)
		}
	}
	if c.cancel.Clicked(gtx) {
		c.open = false
	}
	title, desc, action := c.copy()
	on := th.On(th.Popover)
	cancel := on.Button(c.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantOutline
	remove := on.Button(c.confirm, action)
	remove.Variant = ui.VariantDestructive
	d := th.Dialog(&c.dialog, c.open, title, desc)
	d.Actions = []layout.Widget{cancel.Layout, remove.Layout}
	if d.Layout(gtx) {
		c.open = false
	}
}
