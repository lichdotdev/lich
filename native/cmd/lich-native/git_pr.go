package main

// The Git panel's new pull request: what the header offers of the branch's
// pull request, and the draft of one per checkout and branch.

import (
	"context"
	"slices"
	"strings"
	"sync"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// gitPublished is whether the branch is on origin under its own name, the one
// head lich opens a pull request from: a branch tracking a fork is left alone.
func gitPublished(cur backend.DiffStats) bool {
	return cur.Branch != "" && cur.Upstream == "origin/"+cur.Branch
}

// gitPRWants is what the header shows of the branch's pull request: the way to
// open one, or the number of the one it has. read is that the forge answered
// for the branch, so a branch not looked up yet offers nothing.
func gitPRWants(cur backend.DiffStats, base *backend.BaseStatus, pr *backend.PullRequest, read bool) (create, number bool) {
	create = read && !isOpenPR(pr) && gitPublished(cur) && cur.Ahead == 0 && cur.Behind == 0 &&
		base != nil && base.Ahead > 0
	return create, pr != nil && !create
}

type gitPRKey struct{ path, branch string }

// gitPR is the header's pull request control and its drafts, which outlive the
// panel, the tab and the session, and go once created.
type gitPR struct {
	panel  ui.DropdownPanelState
	create ui.Clickable
	number ui.Clickable
	tip    ui.Tooltip
	// createTip names the header button when only its icon fits.
	createTip ui.Tooltip
	// shown is the draft the panel was last opened on.
	shown  gitPRKey
	drafts map[gitPRKey]*gitPRDraft
}

type gitPRDraft struct {
	title, body               widget.Editor
	titleHistory, bodyHistory ui.EditHistory
	draft                     ui.Bool
	submit                    ui.Clickable
	sparkle                   ui.IconActionState
	submitTip                 ui.Tooltip

	into      ui.Clickable
	intoPanel ui.DropdownPanelState
	filter    widget.Editor
	bases     widget.List
	rows      map[string]*ui.Clickable
	picked    string // the base chosen, "" for the default one

	// focused says the panel already put the keyboard in the title; seeded
	// that the template went into the description.
	focused, seeded bool

	mu gitPRState
}

// gitPRState is what the goroutines write, under its lock.
type gitPRState struct {
	sync.Mutex
	form backend.PullRequestForm
	// loaded says form answers for head and asked.
	loaded, loading   bool
	head, asked       string
	formErr, err      string
	creating, created bool
	// failed is a create that did not work, not yet told.
	failed  bool
	cancel  context.CancelFunc // a write running, nil for none
	written *backend.GitWrittenPullRequest
	read    backend.GitWrittenPullRequest // the last write's line counts
}

// gitPRView is one frame's copy of a draft's state.
type gitPRView struct {
	form                      backend.PullRequestForm
	loaded, writing, creating bool
	formErr, err              string
	read, total               int
}

func (d *gitPRDraft) view() gitPRView {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := &d.mu
	return gitPRView{form: s.form, loaded: s.loaded, writing: s.cancel != nil, creating: s.creating,
		formErr: s.formErr, err: s.err, read: s.read.Read, total: s.read.Total}
}

func (p *gitPR) draft(key gitPRKey) *gitPRDraft {
	if d, ok := p.drafts[key]; ok {
		return d
	}
	d := &gitPRDraft{rows: map[string]*ui.Clickable{}}
	d.title.Submit = true
	d.bases.Axis = layout.Vertical
	d.filter.SingleLine = true
	if p.drafts == nil {
		p.drafts = map[gitPRKey]*gitPRDraft{}
	}
	p.drafts[key] = d
	return d
}

// cancelWrite stops the write running, whose answer is then dropped.
func (d *gitPRDraft) cancelWrite() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mu.cancel != nil {
		d.mu.cancel()
		d.mu.cancel = nil
	}
}

// shut readies the draft for the panel's next opening: the keyboard goes to the
// title again, and what it starts from is read again.
func (d *gitPRDraft) shut() {
	d.focused = false
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mu.head = ""
}

// follow moves the control to the checkout and branch on screen: a panel is of
// one of them, and a write of another branch of the checkout is dropped.
func (p *gitPR) follow(key gitPRKey) {
	if key == p.shown {
		return
	}
	p.shown = key
	p.panel.Close()
	for other, d := range p.drafts {
		if other.path == key.path && other.branch != key.branch {
			d.cancelWrite()
		}
	}
}

// settlePR takes into the draft what the goroutines left for the UI goroutine,
// the only one that may touch the editors.
func (g *gitPanel) settlePR(key gitPRKey, d *gitPRDraft) {
	d.mu.Lock()
	s := &d.mu
	written, created, failed, err := s.written, s.created, s.failed, s.err
	s.written, s.failed = nil, false
	template := ""
	if s.loaded {
		template = s.form.Template
	}
	d.mu.Unlock()
	switch {
	case created:
		delete(g.pr.drafts, key)
		g.pr.panel.Close()
		return
	case written != nil:
		d.title.SetText(written.Title)
		d.body.SetText(written.Body)
		d.seeded = true
	case template != "" && !d.seeded && d.body.Len() == 0:
		d.body.SetText(template)
		d.seeded = true
	}
	// With the panel shut nothing else would say the pull request was not made.
	if failed && !g.pr.panel.Opened() {
		g.notify(ui.Toast{Variant: ui.ToastError, Title: err})
	}
}

// loadPRForm reads what the draft starts from, again once the head moved or
// another base was picked.
func (g *gitPanel) loadPRForm(path, head string, d *gitPRDraft) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := &d.mu
	asked := d.picked
	if s.loading || s.head == head && s.asked == asked && (s.loaded || s.formErr != "") {
		return
	}
	s.loading, s.loaded = true, false
	go func() {
		form, err := g.store.client.For(path).PullRequestForm(g.store.ctx, path, asked)
		s.Lock()
		s.loading, s.head, s.asked, s.formErr = false, head, asked, ""
		if err != nil {
			s.formErr = i18n.T("git.pr.formFailed", i18n.Args{"error": backend.ErrorText(err)})
		} else {
			s.form, s.loaded = form, true
		}
		s.Unlock()
		g.invalidate()
	}()
}

// submitPR opens the pull request, once: a second call while one runs does
// nothing.
func (g *gitPanel) submitPR(d *gitPRDraft, opts backend.NewPullRequestOptions) {
	d.cancelWrite()
	d.mu.Lock()
	defer d.mu.Unlock()
	s := &d.mu
	if s.creating {
		return
	}
	s.creating, s.err = true, ""
	go func() {
		client := g.store.client.For(opts.Path)
		_, err := client.SubmitPullRequest(g.store.ctx, opts)
		s.Lock()
		s.creating = false
		if err != nil {
			s.err, s.failed = backend.ErrorText(err), true
		} else {
			s.created = true
		}
		s.Unlock()
		if err != nil {
			// The store learns of one the lost answer left behind.
			_ = client.RecheckPullRequest(g.store.ctx, opts.Path)
		}
		g.store.refresh()
		g.invalidate()
	}()
}

// gitPRAgent is the session in the checkout whose agent writes, nil with none
// or a terminal.
func gitPRAgent(in gitPanelInput) *sessionView {
	if in.here == nil || in.here.Kind == "shell" {
		return nil
	}
	return in.here
}

// gitPRCanWrite is whether the provider that would write has a print mode:
// the session's in the checkout, else the one a new session starts with, ""
// being the backend's default, Claude Code.
func gitPRCanWrite(in gitPanelInput) bool {
	kind := in.newKind
	if here := gitPRAgent(in); here != nil && here.Kind != "" {
		kind = here.Kind
	}
	return kind == "" || slices.Contains(api.PrintProviders, kind)
}

// writePR asks the agent for a title and description, or cancels the one it is
// writing.
func (g *gitPanel) writePR(in gitPanelInput, d *gitPRDraft, base string) {
	if d.view().writing {
		d.cancelWrite()
		return
	}
	opts := api.GitWritePullRequestOptions{Path: in.path, Base: base, Kind: in.newKind}
	if here := gitPRAgent(in); here != nil {
		opts.ProjectID, opts.SessionID = here.projectID, here.ID
	}
	ctx, cancel := context.WithCancel(g.store.ctx)
	d.mu.Lock()
	defer d.mu.Unlock()
	s := &d.mu
	s.cancel, s.err = cancel, ""
	go func() {
		got, err := g.store.client.For(opts.Path).GitWritePullRequest(ctx, opts)
		s.Lock()
		defer g.invalidate()
		defer s.Unlock()
		if ctx.Err() != nil {
			return
		}
		s.cancel = nil
		cancel()
		if err != nil {
			s.err = i18n.T("git.pr.writeFailed", i18n.Args{"error": backend.ErrorText(err)})
			return
		}
		s.written, s.read = &got, got
	}()
}

// gitPRBlocked is why the draft cannot be opened as the branch stands, "" when
// it can.
func gitPRBlocked(cur backend.DiffStats, v gitPRView) string {
	switch {
	case !gitPublished(cur) || cur.Ahead > 0:
		return i18n.T("git.pr.pushFirst")
	case cur.Behind > 0:
		return i18n.T("git.pr.pullFirst")
	case v.loaded && v.form.Base == "":
		return i18n.T("git.pr.noBase")
	case v.loaded && v.form.Commits == 0:
		return i18n.T("git.pr.noCommits", i18n.Args{"base": v.form.Base})
	}
	return ""
}

// gitPRBases is the bases whose name holds typed.
func gitPRBases(bases []string, typed string) []string {
	typed = strings.ToLower(strings.TrimSpace(typed))
	return slices.DeleteFunc(slices.Clone(bases), func(b string) bool { return !strings.Contains(strings.ToLower(b), typed) })
}
