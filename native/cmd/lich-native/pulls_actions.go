package main

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// cleanupToastFor is how long the offer to remove a merged branch's worktree
// stays.
const cleanupToastFor = 10 * time.Second

var (
	flagPulls     = flag.Int("pulls", -1, "open the Pulls screen at start on this pull request (0 for the checkout's), for -shot")
	flagPullsTab  = flag.Int("pulls-tab", 0, "the tab -pulls opens on (0 Conversation, 1 Commits, 2 Files, 3 Checks)")
	flagMergeEdit = flag.String("pulls-merge-edit", "", "open the merge message dialog for this method (squash, merge) once -pulls loads, for -shot")
	flagPullsEdit = flag.String("pulls-edit", "", "open the title and description edit (edit, or preview to show the description rendered) once -pulls loads, for -shot")
)

// pullsShot opens the screen at start as -pulls asks.
func (u *window) pullsShot() {
	if *flagPulls >= 0 {
		u.showPulls(*flagPulls)
		u.pulls.view.tabs.Selected = *flagPullsTab
		u.pulls.view.shotMergeEdit = *flagMergeEdit
		u.pulls.view.shotEdit = *flagPullsEdit
	}
}

// showPulls opens the Pulls screen on the active project, at the PR of the
// active session's checkout when it has one.
func (u *window) showPulls(number int) {
	p, ok := u.model.project()
	if !ok {
		return
	}
	u.settings.hide()
	u.extension.hide()
	u.usageView.hide()
	branch, prNumber := u.checkoutPR(p)
	if number != 0 {
		prNumber = number
	}
	u.pulls.show(p, branch, prNumber)
	u.model.invalidate()
}

// openPR opens a card's pull request where prTarget sent it: number on the
// Pulls screen, else url in the browser; neither set opens nothing.
func (u *window) openPR(number int, url string) {
	switch {
	case number != 0:
		u.showPulls(number)
	case url != "":
		go func() { u.logErr("open pull request", u.client.OpenExternal(u.ctx, url)) }()
	}
}

// prTarget is where a click on a card's pull request goes. The badge reads the
// pull request where the shell is (shown); the Pulls screen lists the
// project's, so a shell that left the session's checkout for another
// repository has one whose number names something else there, and it opens
// in the browser instead. Another worktree of the same project goes there too:
// a cleaned path cannot tell it from another repository.
func prTarget(pr *backend.PullRequest, shown, checkout string) (number int, url string) {
	if under(checkout, shown) {
		return pr.Number, ""
	}
	return 0, pr.URL
}

// checkoutPR is the active session's branch and its open PR, the project's
// own checkout's without a session.
func (u *window) checkoutPR(p backend.Project) (string, int) {
	if sv, ok := u.model.activeSession(); ok {
		if isOpenPR(sv.branchPR) {
			return sv.git.Branch, sv.branchPR.Number
		}
		return sv.git.Branch, 0
	}
	g, _ := u.model.gitStatus(p.Path)
	return g.Branch, 0
}

func (u *window) togglePulls() {
	if u.pulls.open {
		u.pulls.hide()
		u.model.invalidate()
		return
	}
	u.showPulls(0)
}

// applyPulls carries out what the screen asked for, off the frame.
func (u *window) applyPulls(act pullsAction) {
	p := u.pulls
	if act.close {
		u.showAgents()
		return
	}
	path := p.project.Path
	if p.forge() == api.ForgeGitLab {
		act = mergeRequestAction(act)
	}
	if act.refresh {
		u.prChanged()
	}
	if act.external != "" {
		url := act.external
		go func() { u.logErr("open pull request", u.client.OpenExternal(u.ctx, url)) }()
	}
	if act.create {
		go func() {
			checkout := u.checkoutPath(path)
			if err := u.client.For(checkout).CreatePullRequest(u.ctx, checkout); err != nil {
				key := forgeKey(p.forge(), "pulls.pullsEmptyState.openFailed", "pulls.pullsEmptyState.openFailedGitLab")
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T(key, i18n.Args{"error": backend.ErrorText(err)})})
			}
		}()
	}
	if act.session != nil {
		d, req := *act.session, act.handoff
		go u.openPRSession(p.project, d, req)
	}
	if p.selected != 0 {
		u.applyTalk(path, p.selected, act)
		u.applyEdit(path, p.selected, act)
	}
	if len(act.threads) > 0 && p.selected != 0 {
		if d := p.store.detail(path, p.selected).val; d != nil {
			go u.sendThreads(p.project, *d, act.threads)
		}
	}
	if act.approve && p.selected != 0 {
		go u.approvePR(path, p.selected)
	}
	if act.merge != "" && p.selected != 0 {
		if d := p.store.detail(path, p.selected).val; d != nil {
			go u.mergePR(p.project, *d, act.merge, act.admin, "", "")
		}
	}
}

// mergeRequestAction is what of act a GitLab merge request takes: lich does
// not review, comment on, edit or merge past the rules of one yet.
func mergeRequestAction(act pullsAction) pullsAction {
	return pullsAction{session: act.session, handoff: act.handoff, merge: act.merge, refresh: act.refresh,
		external: act.external, create: act.create}
}

// checkoutPath is the active session's checkout, the project's own without
// one: where gh finds the branch a new PR is for.
func (u *window) checkoutPath(projectPath string) string {
	if sv, ok := u.model.activeSession(); ok {
		return sv.path
	}
	return projectPath
}

// prChanged is PRChangedEvent, and the Refresh button: every pull request read
// is owed a newer answer, the cards' badges too.
func (u *window) prChanged() {
	u.pulls.store.stale()
	u.model.mu.Lock()
	u.model.stalePullRequests()
	u.model.mu.Unlock()
	u.model.invalidate()
}

func (u *window) approvePR(path string, number int) {
	u.pulls.view.setBusy(path, "approve")
	defer u.pulls.view.setBusy(path, "")
	if err := u.client.For(path).SubmitReview(u.ctx, path, number, "approve", "", "", nil); err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pullRequestView.reviewFailed", i18n.Args{"error": backend.ErrorText(err)})})
		return
	}
	u.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("pulls.pullRequestView.approvedToast", i18n.Args{"number": number})})
}

// openPRSession opens the PR in a session: a checkout already holding the
// branch is reused, its live session or a new one; else the PR is checked out
// into a new worktree. The checkouts are read fresh, never from what drew the
// button. A handoff (req not nil) leaves the Pulls screen up, the session
// spawned off screen and an Open on the toast that says the request landed;
// only a spawn waiting on the user brings the session up.
func (u *window) openPRSession(project backend.Project, d backend.PRDetail, req *api.RequestOptions) {
	u.pulls.view.setBusy(project.Path, "session")
	id, err := u.prSession(project, d)
	u.pulls.view.setBusy(project.Path, "")
	if err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.openSessionFailed", i18n.Args{"error": backend.ErrorText(err)})})
		return
	}
	u.model.invalidate()
	if req == nil {
		u.showPRSession(project.ID, id)
		return
	}
	if u.handOffPR(project.ID, id, *req) {
		key := forgeKey(u.model.forgeOf(project.Path), "pulls.pulls.handedOff", "pulls.pulls.handedOffGitLab")
		u.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T(key, i18n.Args{"number": d.Number, "session": u.model.sessionLabel(id)}),
			Action: u.openPRButton(project.ID, id)})
	}
}

func (u *window) showPRSession(projectID, id string) {
	u.pulls.hide()
	u.openSession(projectID, id)
}

// openPRButton is a toast's Open, bringing session id up over Pulls.
func (u *window) openPRButton(projectID, id string) *ui.ToastButton {
	return &ui.ToastButton{Label: i18n.T("shell.projectEvents.open"), OnClick: func() { u.showPRSession(projectID, id) }}
}

// handOffPR sends prompt to session id, spawned off screen unless its spawn
// needs the user, and reports whether it landed; a toast with Open says why
// not.
func (u *window) handOffPR(projectID, id string, req api.RequestOptions) bool {
	if !u.startUnseen(id) {
		u.showPRSession(projectID, id)
	}
	if err := u.handOff(id, req); err != nil {
		t := handoffLostToast(err)
		t.Action = u.openPRButton(projectID, id)
		u.toaster.Show(t)
		return false
	}
	return true
}

// startUnseen spawns session id as its first view would, false when it cannot
// start without the user and has to come up on screen; a failed Start is
// left for that view to report. A chat has no terminal to start: the backend
// starts it when the handoff asks whether it is ready.
func (u *window) startUnseen(id string) bool {
	s, ok := u.model.sessionViewOf(id)
	if !ok {
		return false
	}
	if s.View == api.ViewChat {
		return true
	}
	resume, ok := u.gate.unseen(u.ctx, s)
	if !ok {
		return false
	}
	if err := u.terms.start(u.ctx, s, resume, 0, 0); err != nil {
		u.logErr("start session off screen", err)
		return false
	}
	return true
}

// prSession is the session the PR opens in, its card loaded but not on
// screen.
func (u *window) prSession(project backend.Project, d backend.PRDetail) (string, error) {
	checkouts, err := u.pulls.store.freshCheckouts(project.Path)
	if err != nil {
		return "", err
	}
	var existing *backend.Worktree
	if i := slices.IndexFunc(checkouts, func(c backend.Worktree) bool { return c.Name == d.HeadRefName }); i >= 0 {
		existing = &checkouts[i]
		if id, ok := u.model.sessionToOpenAt(project.ID, existing.Path); ok {
			return id, nil
		}
	}
	id, err := u.recordPRSession(project, d, existing)
	if err != nil {
		return "", err
	}
	return id, u.loadSessions(id)
}

// recordPRSession records a session for the PR at existing, a checkout with
// no session in it, or in a new worktree for nil.
func (u *window) recordPRSession(project backend.Project, d backend.PRDetail, existing *backend.Worktree) (string, error) {
	r := worktreeRequest{project: project, kind: u.model.sessionKindIn(project.ID)}
	if existing == nil {
		wt, err := u.client.For(project.Path).CreateWorktreeFromPR(u.ctx, project.Path, project.ID, d.Number)
		if err != nil {
			return "", err
		}
		return u.recordWorktreeSession(r, wt, "")
	}
	if existing.Path == project.Path {
		return u.recordSessionAt(project, existing.Path)
	}
	restored, err := u.client.For(project.ID).ReopenWorktreeSession(u.ctx, project.ID, existing.Path, backend.Key(backend.ServerOf(project.ID), strings.ToLower(rand.Text())))
	if err != nil {
		return "", err
	}
	if restored == nil {
		return u.recordWorktreeSession(r, &backend.Worktree{Name: filepath.Base(existing.Path), Path: existing.Path}, "")
	}
	return restored.ID, nil
}

// recordSessionAt records a session of the kind a new one spawns in the
// project's own checkout.
func (u *window) recordSessionAt(project backend.Project, path string) (string, error) {
	kind := u.model.sessionKindIn(project.ID)
	id := backend.Key(backend.ServerOf(project.ID), strings.ToLower(rand.Text()))
	label := fmt.Sprintf("%s %d", strings.ToUpper(kind[:1])+kind[1:], project.NextSeq+1)
	return id, u.client.For(project.ID).AddSessionInFolder(u.ctx, project.ID, id, label, kind, path, project.NextSeq+1, "")
}

// mergePR merges with subject and body as the commit message (gh's own for an
// empty subject), tells the agents in the merged branch's checkout, and
// offers to remove that checkout when it is a worktree. It reports whether
// the merge went through.
func (u *window) mergePR(project backend.Project, d backend.PRDetail, method string, admin bool, subject, body string) bool {
	u.pulls.view.setBusy(project.Path, "merge")
	defer u.pulls.view.setBusy(project.Path, "")
	if err := u.client.For(project.Path).MergePullRequest(u.ctx, project.Path, d.Number, method, subject, body, admin); err != nil {
		text := backend.ErrorText(err)
		if note := mergeRuleNote(d, u.pulls.store.branchRules(project.Path, d.BaseRefName)); note != "" {
			text += " " + note
		}
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pullRequestView.mergeFailed", i18n.Args{"error": text})})
		return false
	}
	key := forgeKey(u.model.forgeOf(project.Path), "pulls.pulls.merged", "pulls.pulls.mergedGitLab")
	merged := ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T(key, i18n.Args{"number": d.Number, "base": d.BaseRefName})}
	checkouts, err := u.pulls.store.freshCheckouts(project.Path)
	u.logErr("list checkouts", err)
	i := slices.IndexFunc(checkouts, func(c backend.Worktree) bool { return c.Name == d.HeadRefName })
	if i < 0 {
		u.toaster.Show(merged)
		return true
	}
	wt := checkouts[i]
	if err := u.client.For(wt.Path).AnnounceMerge(u.ctx, wt.Path, d.Number, d.Title, d.HeadRefName, d.BaseRefName, u.model.forgeOf(project.Path)); err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.announceFailed", i18n.Args{"name": filepath.Base(wt.Path), "error": backend.ErrorText(err)})})
	}
	if wt.Path != project.Path {
		merged.Duration = cleanupToastFor
		merged.Action = &ui.ToastButton{Label: i18n.T("pulls.pulls.removeWorktree"), OnClick: func() { go u.removePRWorktree(project, wt.Path) }}
	}
	u.toaster.Show(merged)
	return true
}

// removePRWorktree removes a PR's worktree: the refusals first, the
// question about running sessions last, a click the refusals would make moot.
func (u *window) removePRWorktree(project backend.Project, path string) {
	name := filepath.Base(path)
	checkouts, err := u.pulls.store.freshCheckouts(project.Path)
	if err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)})})
		return
	}
	if !slices.ContainsFunc(checkouts, func(c backend.Worktree) bool { return c.Path == path }) {
		u.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("pulls.pulls.alreadyRemoved", i18n.Args{"name": name})})
		return
	}
	_, pinned, running := u.model.sessionsAt(project.ID, path)
	if pinned {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.pinnedSession")})
		return
	}
	if adopted, err := u.client.For(path).WorktreeAdopted(u.ctx, path); err != nil || adopted {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.notCreatedByLich")})
		return
	}
	if dirty, err := u.client.For(path).WorktreeDirty(u.ctx, path); err == nil && dirty {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.dirty")})
		return
	}
	if running > 0 {
		u.pulls.confirm.ask(project, path, running)
		u.model.invalidate()
		return
	}
	u.removeCheckout(project, path, false, false)
}

// removeCheckout is takeCheckout, its outcome said in a toast.
func (u *window) removeCheckout(project backend.Project, path string, force, adoptedAck bool) {
	if err := u.takeCheckout(project, path, force, adoptedAck); err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)})})
		return
	}
	u.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("pulls.pulls.removed", i18n.Args{"name": filepath.Base(path)})})
}

// takeCheckout parks the sessions rooted in path, removes the worktree, then
// discards them, so none survives to offer a resume in a directory that is
// gone. A removal git refuses leaves them in the history, and one another
// worktree inside path forbids leaves them open. force and adoptedAck are
// RemoveWorktree's.
func (u *window) takeCheckout(project backend.Project, path string, force, adoptedAck bool) error {
	if err := u.refuseNested(path); err != nil {
		return err
	}
	ids, _, _ := u.model.sessionsAt(project.ID, path)
	return u.closeAndRemove(project, ids, api.RemoveWorktreeOptions{ProjectPath: project.Path, WorktreePath: path, Force: force, AdoptedAck: adoptedAck})
}

// refuseNested fails when another worktree is registered inside path.
func (u *window) refuseNested(path string) error {
	nested, err := u.client.For(path).NestedWorktree(u.ctx, path)
	if err != nil {
		return err
	}
	if nested != "" {
		return errors.New(i18n.T("settings.worktrees.contains", i18n.Args{"name": filepath.Base(nested)}))
	}
	return nil
}

// closeAndRemove is takeCheckout once nothing inside the worktree forbids it,
// ids the sessions it parks.
func (u *window) closeAndRemove(project backend.Project, ids []string, opts api.RemoveWorktreeOptions) error {
	for _, id := range ids {
		u.parkSession(id)
		u.terms.drop(id)
		u.logErr("close terminal", u.client.For(id).CloseTerminal(u.ctx, id))
	}
	defer u.model.invalidate()
	if err := u.client.For(project.Path).RemoveWorktree(u.ctx, opts); err != nil {
		return err
	}
	u.logErr("purge worktree sessions", u.client.For(project.ID).PurgeWorktreeSessions(u.ctx, project.ID, opts.WorktreePath))
	return nil
}

// sessionsAt is the project's open sessions rooted in path, whether any is
// pinned, and how many hold a turn.
func (m *model) sessionsAt(projectID, path string) (ids []string, pinned bool, running int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == projectID })
	if i < 0 {
		return nil, false, 0
	}
	p := m.projects[i]
	for _, s := range p.Sessions {
		if sessionPath(p, s) == path {
			ids = append(ids, s.ID)
			pinned = pinned || s.Pinned
		}
	}
	return ids, pinned, len(m.status.running(ids))
}

// sessionToOpenAt is the session the window brings up for path: the one on
// screen when it sits there, else the first; false when none does.
func (m *model) sessionToOpenAt(projectID, path string) (string, bool) {
	ids, _, _ := m.sessionsAt(projectID, path)
	if len(ids) == 0 {
		return "", false
	}
	m.mu.Lock()
	active := m.active
	m.mu.Unlock()
	if slices.Contains(ids, active) {
		return active, true
	}
	return ids[0], true
}

// removeConfirm asks before removing a worktree whose sessions are mid-turn,
// which the merge notice likely just woke.
type removeConfirm struct {
	dialog ui.DialogState
	// mu guards the question, which the removal asks off the frame.
	mu      sync.Mutex
	open    bool
	project backend.Project
	path    string
	running int
	cancel  ui.Clickable
	confirm ui.Clickable
}

func (c *removeConfirm) ask(project backend.Project, path string, running int) {
	c.mu.Lock()
	c.open, c.project, c.path, c.running = true, project, path, running
	c.mu.Unlock()
}

// layoutRemoveConfirm draws the question and removes on its yes.
func (u *window) layoutRemoveConfirm(gtx C, th *ui.Theme) {
	c := &u.pulls.confirm
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.open && !c.dialog.Animating(gtx) {
		return
	}
	if c.confirm.Clicked(gtx) && c.open {
		c.open = false
		project, path := c.project, c.path
		go u.removeCheckout(project, path, false, false)
	}
	if c.cancel.Clicked(gtx) {
		c.open = false
	}
	body := i18n.T("pulls.pullsActions.running", i18n.Args{"count": c.running, "name": filepath.Base(c.path)})
	on := th.On(th.Popover)
	cancel := on.Button(&c.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	anyway := on.Button(&c.confirm, i18n.T("pulls.pulls.runningRemoval.removeAnyway"))
	anyway.Variant = ui.VariantDestructive
	d := th.Dialog(&c.dialog, c.open, i18n.T("pulls.pullsActions.runningTitle"), body)
	d.Actions = []layout.Widget{cancel.Layout, anyway.Layout}
	if d.Layout(gtx) {
		c.open = false
	}
}
