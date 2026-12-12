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
	branches, closed := 0, 0
	for _, t := range picked {
		if t.facts.Branch != "" {
			branches++
		}
		closed += t.facts.ClosedSessions
	}
	var text []string
	if branches > 0 {
		text = append(text, i18n.T("settings.worktrees.branchesKept", i18n.Args{"count": branches}))
	}
	if closed > 0 {
		text = append(text, i18n.T("settings.worktrees.sessionsLeave", i18n.Args{"count": closed}))
	}
	text = append(text, i18n.T("settings.worktrees.ignoredDeleted"))
	count := i18n.Args{"count": len(picked)}
	return i18n.T("settings.worktrees.removeTitle", count), strings.Join(text, " "), i18n.T("settings.worktrees.remove", count)
}

// takeWorktrees removes the confirmed worktrees, each read again first: one
// that changed since the question was asked is kept, and so is one git refuses,
// since nothing here forces it.
func (u *window) takeWorktrees(picked []worktreeRemoval) {
	project := picked[0].project
	fail := func(title string) { u.showToast(ui.Toast{Variant: ui.ToastError, Title: title}) }
	removable, err := u.settings.worktrees.removable(project)
	if err != nil {
		fail(i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)}))
		return
	}
	for _, t := range picked {
		same := func(wt api.WorktreeFacts) bool { return wt.Path == t.facts.Path && wt.Head == t.facts.Head }
		if !slices.ContainsFunc(removable, same) || u.model.checkoutInUse(t.facts.Path) {
			fail(i18n.T("settings.worktrees.kept", i18n.Args{"name": filepath.Base(t.facts.Path)}))
			continue
		}
		if err := u.takeCheckout(backend.Project{ID: project.id, Path: project.path}, t.facts.Path, false, false); err != nil {
			fail(i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)}))
		}
	}
}

// checkoutInUse is whether an open session of any project runs in path or has
// its shell there, or path is an open project itself.
func (m *model) checkoutInUse(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(m.projects, func(p backend.Project) bool {
		return p.Path == path || slices.ContainsFunc(p.Sessions, func(s backend.Session) bool {
			return sessionPath(p, s) == path || under(path, m.shownPath(p, s))
		})
	})
}

// worktreesChanged is api.WorktreesEvent: every list of checkouts the window
// keeps is read again.
func (u *window) worktreesChanged(path string) {
	u.settings.worktrees.store.changed(path)
	u.pulls.store.checkoutsChanged(path)
}
