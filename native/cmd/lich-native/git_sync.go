package main

// The Git panel's push and pull: the one action the branch's standing
// against its upstream calls for, in the header beside full screen.

import (
	"context"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icGitPush    = icons.Lucide("arrow-up")
	icGitPull    = icons.Lucide("arrow-down")
	icGitPublish = icons.Lucide("cloud-upload")
)

// gitSyncOp is a push, a pull or a publish.
type gitSyncOp uint8

const (
	gitSyncNone gitSyncOp = iota
	gitSyncPush
	gitSyncPull
	gitSyncPublish
)

// gitSync is the header's buttons and the operation running, if any.
type gitSync struct {
	push, pull, publish          ui.Clickable
	publishTip, pushTip, pullTip ui.Tooltip
	// running is written by the goroutine the op runs on; read under
	// branchOps.mu.
	running gitSyncOp
}

// gitSyncWants is what the header offers for a branch's standing: nothing
// on a detached HEAD or a branch even with its upstream.
func gitSyncWants(cur backend.DiffStats) (publish, push, pull bool) {
	switch {
	case cur.Branch == "":
		return false, false, false
	case cur.Upstream == "":
		return true, false, false
	}
	return false, cur.Ahead > 0, cur.Behind > 0
}

// syncActions reads the buttons' clicks and draws the ones the branch calls
// for. Diverged, Push waits on Pull: the remote would refuse it.
func (g *gitPanel) syncActions(gtx C, th *ui.Theme, in gitPanelInput) D {
	publish, push, pull := gitSyncWants(in.cur)
	g.mu.Lock()
	running := g.sync.running
	g.mu.Unlock()
	idle := running == gitSyncNone
	diverged := push && pull
	g.takeSyncClicks(gtx, in, idle, diverged)
	var kids []layout.FlexChild
	button := func(click *ui.Clickable, ic *icons.Icon, text string, op gitSyncOp, lead bool) ui.ButtonStyle {
		b := th.Button(click, text)
		b.Icon, b.Busy, b.Disabled = ic, running == op, !idle && running != op
		switch {
		case !lead:
			b.Variant = ui.VariantGhost
		case in.cur.Files > 0:
			// Commit is the view's filled button while there is something to commit.
			b.Variant = ui.VariantOutline
		}
		return b
	}
	if publish {
		b := button(&g.sync.publish, icGitPublish, i18n.T("git.sync.publish"), gitSyncPublish, true)
		kids = append(kids, layout.Rigid(func(gtx C) D { return fittedButton(gtx, th, g.root, &g.sync.publishTip, b, "") }))
	}
	if push {
		b := button(&g.sync.push, icGitPush, i18n.T("git.sync.push", i18n.Args{"count": in.cur.Ahead}), gitSyncPush, !diverged)
		b.Disabled = b.Disabled || diverged
		why := ""
		if diverged {
			why = i18n.T("git.sync.pullFirst", i18n.Args{"upstream": in.cur.Upstream, "count": in.cur.Behind})
		}
		kids = append(kids, layout.Rigid(func(gtx C) D { return fittedButton(gtx, th, g.root, &g.sync.pushTip, b, why) }))
	}
	if push && pull {
		kids = append(kids, ui.Gap(1))
	}
	if pull {
		b := button(&g.sync.pull, icGitPull, i18n.T("git.sync.pull", i18n.Args{"count": in.cur.Behind}), gitSyncPull, true)
		kids = append(kids, layout.Rigid(func(gtx C) D { return fittedButton(gtx, th, g.root, &g.sync.pullTip, b, "") }))
	}
	if len(kids) == 0 {
		return D{}
	}
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
	})
}

// takeSyncClicks starts what a button asked for, while nothing else runs.
func (g *gitPanel) takeSyncClicks(gtx C, in gitPanelInput, idle, diverged bool) {
	for g.sync.push.Clicked(gtx) {
		if idle && !diverged {
			g.runSync(gitSyncPush, in.cur.Branch)
		}
	}
	for g.sync.pull.Clicked(gtx) {
		if idle {
			g.askPull(in)
		}
	}
	for g.sync.publish.Clicked(gtx) {
		if idle {
			g.runSync(gitSyncPublish, in.cur.Branch)
		}
	}
}

// askPull pulls, after asking when a session works in the checkout: a pull
// changes files under its agent.
func (g *gitPanel) askPull(in gitPanelInput) {
	if in.here != nil {
		g.confirm = &gitConfirm{pull: true, row: gitRefRow{name: in.cur.Branch}, session: in.here.Label}
		return
	}
	g.runSync(gitSyncPull, in.cur.Branch)
}

// runSync runs op off the UI goroutine, toasts git's words when it fails and
// reads the refs again either way: a refused push may still have fetched.
func (g *gitPanel) runSync(op gitSyncOp, branch string) {
	g.mu.Lock()
	g.sync.running = op
	g.mu.Unlock()
	path := g.path
	go func() {
		err := gitSyncCall(op)(g.store.client, g.store.ctx, path)
		g.mu.Lock()
		g.sync.running = gitSyncNone
		g.mu.Unlock()
		if err != nil {
			g.notify(ui.Toast{Variant: ui.ToastError, Title: gitSyncFailed(op, branch), Description: backend.ErrorText(err)})
		}
		g.store.refresh()
		g.invalidate()
	}()
}

func gitSyncCall(op gitSyncOp) func(*backend.Client, context.Context, string) error {
	switch op {
	case gitSyncPull:
		return (*backend.Client).GitPull
	case gitSyncPublish:
		return (*backend.Client).GitPublish
	}
	return (*backend.Client).GitPush
}

func gitSyncFailed(op gitSyncOp, branch string) string {
	switch op {
	case gitSyncPull:
		return i18n.T("git.sync.pullFailed", i18n.Args{"branch": branch})
	case gitSyncPublish:
		return i18n.T("git.sync.publishFailed", i18n.Args{"branch": branch})
	}
	return i18n.T("git.sync.pushFailed", i18n.Args{"branch": branch})
}
