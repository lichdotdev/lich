package main

import (
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// askWorktrees reads the picked worktrees again and opens the question about
// them, so it counts what a removal loses now and not when the list was drawn.
func (s *settingsScreen) askWorktrees() {
	p := &s.worktrees
	picked := map[string]bool{}
	for path, b := range p.picks {
		picked[path] = b.Value
	}
	projects := s.worktreeProjects()
	p.mu.Lock()
	p.reading = true
	p.mu.Unlock()
	go func() {
		targets, err := p.freshTargets(projects, picked)
		p.mu.Lock()
		p.reading = false
		if err == nil && len(targets) > 0 {
			p.targets, p.asking = targets, true
		}
		p.mu.Unlock()
		if err != nil {
			p.fail(i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)}))
		}
		s.invalidate()
	}()
}

// freshTargets are the picked worktrees as they are now, without the ones that
// may no longer go. The list on screen is read again when one changed.
func (p *worktreesSettings) freshTargets(projects []settingsProject, picked map[string]bool) ([]worktreeRemoval, error) {
	var targets []worktreeRemoval
	for _, proj := range projects {
		seen := p.store.of(proj.path)
		if !slices.ContainsFunc(seen.list, func(wt api.WorktreeFacts) bool { return picked[wt.Path] }) {
			continue
		}
		list, err := p.store.fresh(proj.id, proj.path)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(list, seen.list) {
			p.store.changed(proj.path)
		}
		for _, wt := range list {
			if _, pickable := worktreeState(wt, p.inUse(wt.Path), backend.PullRequest{}); picked[wt.Path] && pickable {
				targets = append(targets, worktreeRemoval{project: proj, facts: wt})
			}
		}
	}
	return targets, nil
}

// worktreesWarning is the question's body: what goes with the worktrees, each
// sentence only when it is true of one of them.
func worktreesWarning(targets []worktreeRemoval) string {
	branches, unreached, closed := 0, 0, 0
	for _, t := range targets {
		if t.facts.Branch != "" {
			branches++
		}
		unreached += t.facts.Unreached
		closed += t.facts.ClosedSessions
	}
	var text []string
	if branches > 0 {
		text = append(text, i18n.T("settings.worktrees.branchesKept", i18n.Args{"count": branches}))
	}
	text = append(text, i18n.T("settings.worktrees.ignoredDeleted"))
	if unreached > 0 {
		text = append(text, i18n.T("settings.worktrees.commitsLost", i18n.Args{"count": unreached}))
	}
	if closed > 0 {
		text = append(text, i18n.T("settings.worktrees.sessionsLeave", i18n.Args{"count": closed}))
	}
	return strings.Join(text, " ")
}

// layoutWorktreesDialog draws the question and removes on its yes.
func (s *settingsScreen) layoutWorktreesDialog(gtx C, th *ui.Theme) {
	p := &s.worktrees
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.asking && !p.dialog.Animating(gtx) {
		return
	}
	if p.confirm.Clicked(gtx) && p.asking {
		p.asking = false
		targets := p.targets
		go func() {
			for _, t := range targets {
				p.take(t)
			}
		}()
	}
	if p.cancel.Clicked(gtx) {
		p.asking = false
	}
	count := i18n.Args{"count": len(p.targets)}
	on := th.On(th.Popover)
	cancel := on.Button(&p.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantOutline
	remove := on.Button(&p.confirm, i18n.T("settings.worktrees.remove", count))
	remove.Variant = ui.VariantDestructive
	d := th.Dialog(&p.dialog, p.asking, i18n.T("settings.worktrees.removeTitle", count), worktreesWarning(p.targets))
	d.Actions = []layout.Widget{cancel.Layout, remove.Layout}
	if d.Layout(gtx) {
		p.asking = false
	}
}

// takeWorktree removes a worktree confirmed on the Worktrees page. One lich did
// not create, or one holding uncommitted work, is named in the closed toast's
// own question first.
func (u *window) takeWorktree(t worktreeRemoval) {
	project, path := backend.Project{ID: t.project.id, Name: t.project.name, Path: t.project.path}, t.facts.Path
	if u.keptInUse(path) {
		return
	}
	if t.facts.Adopted || t.facts.Changes > 0 {
		u.closeWorktree.ask(project, path, t.facts.Adopted, t.facts.Changes > 0)
		u.model.invalidate()
		return
	}
	if err := u.takeCheckout(project, path, false, false); err != nil {
		u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)})})
	}
}

// keptInUse is whether something opened in the checkout since its removal was
// asked about, which it then says.
func (u *window) keptInUse(path string) bool {
	if !u.model.checkoutInUse(path) {
		return false
	}
	u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("settings.worktrees.kept", i18n.Args{"name": filepath.Base(path)})})
	return true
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
