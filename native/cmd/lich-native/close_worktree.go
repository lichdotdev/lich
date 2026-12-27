package main

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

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
	// merged is the question about a session whose pull request merged, nil
	// for the others.
	merged *mergedClose
	// waiting puts up, in order, the questions asked while another was on
	// screen.
	waiting []func()
	// reading is a read running for the question about a merged session.
	reading atomic.Bool
	// cancel and confirm are this question's alone, so a press begun on the one
	// before it answers nothing here; shown is when it was first drawn.
	cancel, confirm *ui.Clickable
	shown           time.Time
}

// unreadAnswer is how long a question is up before an answer to it counts: the
// longest gap between the halves of a double click, Windows' default.
const unreadAnswer = 500 * time.Millisecond

func (c *closeWorktreeConfirm) ask(project backend.Project, path string, adopted, dirty bool) {
	c.mu.Lock()
	c.waiting = append(c.waiting, func() {
		c.project, c.path, c.adopted, c.dirty, c.picked = project, path, adopted, dirty, nil
		c.merged = nil
	})
	c.mu.Unlock()
}

// askPicked is the question about the worktrees picked in Settings.
func (c *closeWorktreeConfirm) askPicked(picked []worktreeRemoval) {
	c.mu.Lock()
	c.waiting = append(c.waiting, func() { c.picked, c.merged = picked, nil })
	c.mu.Unlock()
}

// next puts up the question waiting first, once the one before has left the
// screen, and answers whether there is one to draw. Call it under mu.
func (c *closeWorktreeConfirm) next(gtx C) bool {
	if c.open || c.dialog.Animating(gtx) {
		return true
	}
	if len(c.waiting) == 0 {
		return false
	}
	c.waiting[0]()
	c.waiting = c.waiting[1:]
	c.open, c.cancel, c.confirm, c.shown = true, new(ui.Clickable), new(ui.Clickable), gtx.Now
	return true
}

// clicked is a click on b, one of the question's buttons, that began once the
// question had been up long enough to be read.
func (c *closeWorktreeConfirm) clicked(gtx C, b *ui.Clickable) bool {
	if !b.Clicked(gtx) || !c.open {
		return false
	}
	began := gtx.Now
	if presses := b.History(); len(presses) > 0 {
		began = presses[len(presses)-1].Start
	}
	return began.Sub(c.shown) >= unreadAnswer
}

// copy is the dialog's title, description and action for what the checkout
// holds. A dirty one is removed with force, and the adopted sentence leads
// when both apply, so the directory is named as the user's before it goes.
func (c *closeWorktreeConfirm) copy() (title, desc, action string) {
	if c.merged != nil {
		return c.merged.copy()
	}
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
	if !c.next(gtx) {
		return
	}
	if c.clicked(gtx, c.confirm) {
		c.open = false
		switch {
		case c.merged != nil:
			go u.closeMerged(*c.merged)
		case len(c.picked) == 0:
			go u.removeCheckout(c.project, c.path, c.dirty, true)
		default:
			go u.takeWorktrees(c.picked)
		}
	}
	if c.clicked(gtx, c.cancel) {
		c.open = false
	}
	title, desc, action := c.copy()
	on := th.On(th.Popover)
	cancel := on.Button(c.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	remove := on.Button(c.confirm, action)
	remove.Variant = ui.VariantDestructive
	d := th.Dialog(&c.dialog, c.open, title, desc)
	d.Actions = []layout.Widget{cancel.Layout, remove.Layout}
	if c.merged != nil {
		d.Body = c.merged.body(on)
	}
	if d.Layout(gtx) && gtx.Now.Sub(c.shown) >= unreadAnswer {
		c.open = false
	}
	if !c.open && len(c.waiting) > 0 {
		gtx.Execute(op.InvalidateCmd{})
	}
}
