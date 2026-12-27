package main

import (
	"context"
	"errors"
	"image"
	"log"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A session whose pull request merged can be closed with its worktree, from
// the line over its composer or its card's menu. The conversation goes with the
// folder, so both ask first, naming what else goes, and what the question did
// not name is asked about again instead of removed.

// createdStore is whether lich created each checkout, read the first time a
// merged pull request makes it matter. A checkout never changes sides.
type createdStore struct {
	mu   sync.Mutex
	made askOnce[bool]
}

// of answers false until the backend said lich created path.
func (s *createdStore) of(c *backend.Client, path string, invalidate func()) bool {
	made, _ := s.made.get(&s.mu, path, invalidate, func() (bool, bool) {
		adopted, err := c.For(path).WorktreeAdopted(context.Background(), path)
		if err != nil {
			log.Printf("who created %s: %v", path, err)
			time.AfterFunc(forgeRetry, func() {
				s.mu.Lock()
				delete(s.made.asked, path)
				s.mu.Unlock()
				invalidate()
			})
			return false, false
		}
		return !adopted, true
	})
	return made
}

// canCloseMerged is whether sv is offered Close and remove worktree: its pull
// request merged and none of its others is open, in a worktree lich created
// that nothing keeps. Callers hold m.mu.
func (m *model) canCloseMerged(p backend.Project, sv *sessionView) bool {
	if sv.pr == nil || sv.pr.State != prStateMerged || isOpenPR(sv.branchPR) || slices.ContainsFunc(sv.prOthers, isOpenPR) {
		return false
	}
	// On no branch, the folder may be all that holds its commits.
	if sv.path == p.Path || !under(sv.path, sv.shown) || sv.git.Branch == "" {
		return false
	}
	return m.worktreeKeeper(p.ID, sv.path) == keptByNothing && m.created.of(m.client, sv.path, m.invalidate)
}

// worktreeKeeper is what the window knows that keeps a worktree.
type worktreeKeeper int

const (
	keptByNothing worktreeKeeper = iota
	keptByPin
	keptByOther
)

// worktreeKeeper is what keeps the worktree at path of project projectID: a
// pinned session in it, or something open in it the question does not close,
// another project or a session that was not started at path. Callers hold m.mu.
func (m *model) worktreeKeeper(projectID, path string) worktreeKeeper {
	kept := keptByNothing
	for _, p := range m.projects {
		if under(path, p.Path) {
			return keptByOther
		}
		for _, s := range p.Sessions {
			at := sessionPath(p, s)
			switch {
			case p.ID == projectID && at == path:
				if s.Pinned {
					kept = keptByPin
				}
			case under(path, at) || under(path, m.shownPath(p, s)):
				return keptByOther
			}
		}
	}
	return kept
}

// passMerge takes the merged line off session id: its person wrote on.
func (m *model) passMerge(id string) {
	sv, ok := m.sessionViewOf(id)
	if !ok || !sv.closesMerged {
		return
	}
	m.mu.Lock()
	if m.pastMerges == nil {
		m.pastMerges = map[string]string{}
	}
	m.pastMerges[id] = sv.pr.URL
	m.mu.Unlock()
}

// composerMerged is the tray's row on a merged pull request: its number, what
// it merged into and the way to close the session with its worktree.
func (u *window) composerMerged(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	if !sv.closesMerged || sv.pastMerge || u.model.chat.holding(sv.ID) {
		return D{}
	}
	if p.merged.Clicked(gtx) {
		u.askCloseMerged(sv.ID)
	}
	number := th.Text(ui.TextXS, changeRef(sv.prForge(), sv.pr.Number)).Weight(font.Medium).In(th.ToneMerged)
	into := th.Text(ui.TextXS, i18n.T("sidebar.closeMerged.mergedInto", i18n.Args{"base": sv.pr.BaseRefName})).In(th.Soft())
	action := th.Button(&p.merged, i18n.T("sidebar.closeMerged.action"))
	action.Variant = ui.VariantSecondary
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
	return layout.Inset{Left: trayRowPad}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icPRMerged.Layout(gtx, shellGlyph, th.ToneMerged) }),
			ui.Gap(2),
			layout.Rigid(number.Layout),
			ui.Gap(2),
			// Out of room the words go whole: the icon and the number stay.
			layout.Flexed(1, func(gtx C) D {
				if naturalWidth(gtx, into.Layout) > gtx.Constraints.Max.X {
					return D{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				return into.Layout(gtx)
			}),
			ui.Gap(2),
			layout.Rigid(action.Layout),
		)
	})
}

// mergedClose is the question about closing session id with its worktree at
// path, and everything it names as going with them.
type mergedClose struct {
	project          backend.Project
	id, path, branch string
	sessions         []backend.Session // every one started at path
	working          []string          // those at work
	files            []string          // the uncommitted ones
	closed           int               // conversations of the history that ran there
}

// covers is whether q named all that now would remove.
func (q mergedClose) covers(now mergedClose) bool {
	unnamed := func(named []string) func(string) bool {
		return func(s string) bool { return !slices.Contains(named, s) }
	}
	return q.branch == now.branch && now.closed <= q.closed &&
		!slices.ContainsFunc(idsOf(now.sessions), unnamed(idsOf(q.sessions))) &&
		!slices.ContainsFunc(now.working, unnamed(q.working)) &&
		!slices.ContainsFunc(now.files, unnamed(q.files))
}

func idsOf(list []backend.Session) []string {
	ids := make([]string, len(list))
	for i, s := range list {
		ids[i] = s.ID
	}
	return ids
}

// readMergedClose is the question about q's session as things stand now, an
// error when its worktree has to stay. What the window knows is read last, with
// no call to the backend between it and the caller.
func (u *window) readMergedClose(q mergedClose) (mergedClose, error) {
	client := u.client.For(q.path)
	if err := u.refuseNested(q.path); err != nil {
		return q, err
	}
	git, err := client.Diff(u.ctx, q.path)
	if err != nil {
		return q, err
	}
	// Diff answers a checkout it cannot read with no error and no branch.
	if git.Branch == "" {
		return q, errors.New("The worktree is on no branch, or git could not read it.")
	}
	files, err := client.UncommittedFiles(u.ctx, q.path)
	if err != nil {
		return q, err
	}
	q.branch, q.files = git.Branch, files
	if q.closed, err = client.ClosedSessionsAt(u.ctx, q.project.ID, q.path); err != nil {
		return q, err
	}
	if q.sessions, q.working, err = u.model.closingAt(q.project.ID, q.path); err != nil {
		return q, err
	}
	for _, id := range idsOf(q.sessions) {
		if u.model.chat.isRunning(id) && !slices.Contains(q.working, id) {
			q.working = append(q.working, id)
		}
	}
	return q, nil
}

// closingAt is the sessions of project projectID started at path, and those of
// them at work, an error when something keeps the worktree.
func (m *model) closingAt(projectID, path string) (sessions []backend.Session, working []string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch m.worktreeKeeper(projectID, path) {
	case keptByPin:
		return nil, nil, errors.New(i18n.T("pulls.pulls.pinnedSession"))
	case keptByOther:
		return nil, nil, errors.New(i18n.T("sidebar.closeMerged.inUse"))
	}
	for _, p := range m.projects {
		if p.ID != projectID {
			continue
		}
		for _, s := range p.Sessions {
			if sessionPath(p, s) == path {
				sessions = append(sessions, s)
			}
		}
	}
	return sessions, m.status.running(idsOf(sessions)), nil
}

// askCloseMerged reads what closing session id with its worktree would take and
// puts the question up. A click while a read runs starts no other.
func (u *window) askCloseMerged(id string) {
	sv, ok := u.model.sessionViewOf(id)
	if !ok || !sv.closesMerged {
		return
	}
	project := backend.Project{ID: sv.projectID, Path: u.model.projectPath(sv.projectID)}
	if project.Path == "" || !u.closeWorktree.reading.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer u.model.invalidate()
		defer u.closeWorktree.reading.Store(false)
		q, err := u.readMergedClose(mergedClose{project: project, id: id, path: sv.path})
		if err != nil {
			u.mergedCloseFailed(err)
			return
		}
		u.closeWorktree.askMerged(q)
	}()
}

func (u *window) mergedCloseFailed(err error) {
	u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("pulls.pulls.removeFailed", i18n.Args{"error": backend.ErrorText(err)})})
}

// closeMerged closes q's sessions and removes its worktree once it was
// answered yes, unless something it did not name is there now, which is asked
// about instead.
func (u *window) closeMerged(q mergedClose) {
	defer u.model.invalidate()
	now, err := u.readMergedClose(q)
	if err != nil {
		u.mergedCloseFailed(err)
		return
	}
	if !q.covers(now) {
		u.closeWorktree.askMerged(now)
		return
	}
	opts := api.RemoveWorktreeOptions{ProjectPath: q.project.Path, WorktreePath: q.path, Force: len(now.files) > 0, Listed: now.files}
	if err := u.closeAndRemove(q.project, idsOf(now.sessions), opts); err != nil {
		u.mergedCloseFailed(err)
		return
	}
	u.showToast(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("sidebar.closeMerged.done", i18n.Args{"name": filepath.Base(q.path)})})
}

// askMerged puts q up, unless the question about its worktree already is.
func (c *closeWorktreeConfirm) askMerged(q mergedClose) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open && c.merged != nil && c.merged.path == q.path {
		return
	}
	c.waiting = append(c.waiting, func() { c.picked, c.merged = nil, &q })
}

func (q *mergedClose) copy() (title, desc, action string) {
	return i18n.T("sidebar.closeMerged.title"),
		i18n.T("sidebar.closeMerged.description", i18n.Args{"name": filepath.Base(q.path), "branch": q.branch}),
		i18n.T("sidebar.closeMerged.confirm")
}

// closeMergedListed is how many sessions, and files, the question names before
// it counts the rest.
const closeMergedListed = 5

// body is what else goes, nil when nothing does.
func (q *mergedClose) body(th *ui.Theme) layout.Widget {
	line := func(text string) layout.Widget { return th.Text(ui.TextXS, text).Wrapped().Layout }
	var blocks []layout.Widget
	switch n := len(q.working); {
	case n == 1 && q.working[0] == q.id:
		blocks = append(blocks, line(i18n.T("sidebar.closeMerged.working")))
	case n > 0:
		blocks = append(blocks, line(i18n.T("sidebar.closeMerged.workingHere", i18n.Args{"count": n})))
	}
	others := slices.DeleteFunc(slices.Clone(q.sessions), func(s backend.Session) bool { return s.ID == q.id })
	if n := len(others); n > 0 {
		blocks = append(blocks, closingList(th, i18n.T("sidebar.closeMerged.sessions", i18n.Args{"count": n}), n, func(i int) (layout.Widget, string) {
			return func(gtx C) D { return providerGlyph(gtx, th, others[i].Kind, ui.Space(3.5), markPixel) }, others[i].Label
		}))
	}
	if n := len(q.files); n > 0 {
		blocks = append(blocks, closingList(th, i18n.T("sidebar.closeMerged.files", i18n.Args{"count": n}), n, func(i int) (layout.Widget, string) {
			return th.FileIcon(q.files[i], ui.Space(3.5)).Layout, q.files[i]
		}))
	}
	if q.closed > 0 {
		blocks = append(blocks, line(i18n.T("sidebar.closeMerged.closed", i18n.Args{"count": q.closed})))
	}
	if len(blocks) == 0 {
		return nil
	}
	return ui.Stack(3, blocks...)
}

// closingList is head over the first of n rows, each a glyph and a name, and
// how many more there are.
func closingList(th *ui.Theme, head string, n int, row func(i int) (layout.Widget, string)) layout.Widget {
	lines := []layout.Widget{th.Text(ui.TextXS, head).Wrapped().Layout}
	for i := range min(n, closeMergedListed) {
		glyph, name := row(i)
		lines = append(lines, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(glyph), ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, name).In(th.Soft()).Truncated().Layout))
		})
	}
	if rest := n - closeMergedListed; rest > 0 {
		lines = append(lines, th.Text(ui.TextXS, i18n.T("sidebar.closeMerged.more", i18n.Args{"count": rest})).Muted().Layout)
	}
	return ui.Stack(1.5, lines...)
}
