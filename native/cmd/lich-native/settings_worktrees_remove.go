package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// askWorktrees reads the picked worktrees again and asks about them, so the
// question counts what a removal loses now and not when the list was drawn.
func (s *settingsScreen) askWorktrees() {
	p := &s.worktrees
	project := s.worktreeProjects()[0]
	var picked []string
	for path, b := range p.picks {
		if b.Value {
			picked = append(picked, path)
		}
	}
	p.reading.Store(true)
	go func() {
		removable, err := p.removable(project)
		p.reading.Store(false)
		if err != nil {
			p.fail(i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)}))
			return
		}
		var targets []worktreeRemoval
		for _, wt := range removable {
			if slices.Contains(picked, wt.Path) {
				targets = append(targets, worktreeRemoval{project: project, facts: wt})
			}
		}
		if len(targets) > 0 {
			p.ask(targets)
		}
		s.invalidate()
	}()
}

// removable are the project's worktrees that may go, read now. The list on
// screen is owed a read when it says something else.
func (p *worktreesSettings) removable(project settingsProject) ([]api.WorktreeFacts, error) {
	list, err := p.store.fresh(project.id, project.path)
	if err != nil {
		return nil, err
	}
	seen := p.store.of(project.path)
	if !slices.Equal(list, seen.list) {
		p.store.changed(project.path)
	}
	return slices.DeleteFunc(list, func(wt api.WorktreeFacts) bool {
		_, pickable := worktreeState(wt, p.inUse(wt.Path), seen.merged[wt.Head], "")
		return !pickable
	}), nil
}

// pickedCopy is the question about the picked worktrees: what stays, and what
// goes with them.
func pickedCopy(picked []worktreeRemoval) (title, desc, action string) {
	branch, closed := false, 0
	for _, t := range picked {
		branch = branch || t.facts.Branch != ""
		closed += t.facts.ClosedSessions
	}
	var text []string
	if branch {
		text = append(text, i18n.T("settings.worktrees.branchesKept", i18n.Args{"count": len(picked)}))
	}
	text = append(text, i18n.T("settings.worktrees.ignoredDeleted"))
	if closed > 0 {
		text = append(text, i18n.T("settings.worktrees.sessionsLeave", i18n.Args{"count": closed}))
	}
	count := i18n.Args{"count": len(picked)}
	return i18n.T("settings.worktrees.removeTitle", count), strings.Join(text, " "), i18n.T("settings.worktrees.remove", count)
}

// takeWorktrees removes the confirmed worktrees, the backend reading each again
// first; where a shell moved to is the one thing only the window knows. A
// worktree that is kept keeps its sessions in the history.
func (u *window) takeWorktrees(picked []worktreeRemoval) {
	fail := func(title string) { u.showToast(ui.Toast{Variant: ui.ToastError, Title: title}) }
	for _, t := range picked {
		if u.model.checkoutInUse(t.facts.Path) {
			fail(i18n.T("settings.worktrees.kept", i18n.Args{"name": filepath.Base(t.facts.Path)}))
			continue
		}
		if err := u.client.For(t.project.path).CleanUpWorktree(u.ctx, t.project.path, t.facts.Path, t.facts.Head); err != nil {
			u.settings.worktrees.store.changed(t.project.path)
			fail(i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)}))
			continue
		}
		u.logErr("purge worktree sessions", u.client.For(t.project.id).PurgeWorktreeSessions(u.ctx, t.project.id, t.facts.Path))
	}
	u.model.invalidate()
}

// checkoutInUse is whether an open session of any project runs in path or has
// its shell there, or an open project sits in it.
func (m *model) checkoutInUse(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(m.projects, func(p backend.Project) bool {
		return under(path, p.Path) || slices.ContainsFunc(p.Sessions, func(s backend.Session) bool {
			return under(path, sessionPath(p, s)) || under(path, m.shownPath(p, s))
		})
	})
}

// worktreesChanged is api.WorktreesEvent: every list of checkouts the window
// keeps is read again.
func (u *window) worktreesChanged(path string) {
	u.settings.worktrees.store.changed(path)
	u.pulls.store.checkoutsChanged(path)
}
