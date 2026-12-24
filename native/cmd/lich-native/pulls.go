package main

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icPullMerged  = icons.Lucide("git-merge")
	icPullClosed  = icons.Lucide("git-pull-request-closed")
	icPullBranch  = icons.Lucide("git-branch")
	icPullCheck   = icons.Lucide("check")
	icPullX       = icons.Lucide("x")
	icPullRunning = icons.Lucide("loader-circle")
	icPullDashed  = icons.Lucide("circle-dashed")
	icPullCheck2  = icons.Lucide("check-check")
	icPullRefresh = icons.Lucide("refresh-cw")
	icPullOut     = icons.Lucide("external-link")
	icPullSession = icons.Lucide("square-terminal")
	icPullWrench  = icons.Lucide("wrench")
	icPullDown    = icons.Lucide("chevron-down")
	icPullRight   = icons.Lucide("chevron-right")
	icPullBack    = icons.Lucide("chevron-left")
	icPullHide    = icons.Lucide("panel-left-close")
	icPullShow    = icons.Lucide("panel-left-open")
	icPullSearch  = icons.Lucide("search")
	icPullTeam    = icons.Lucide("users")
	icPullTalk    = icons.Lucide("message-square")
)

// pullsTab is the PR island's open tab.
type pullsTab int

const (
	tabConversation pullsTab = iota
	tabCommits
	tabFiles
	tabChecks
)

// pullsScreen is the Pulls screen over the stage, like Settings: the index of
// the project's pull requests, or one of them across the whole island. It reads through the window's pullsStore and
// leaves what an action means for the window (pullsAction).
type pullsScreen struct {
	store *pullsStore
	root  *ui.Root

	open bool
	// focused is whether the window has the user's focus.
	focused  bool
	project  backend.Project
	selected int // the PR in view, 0 for the index
	// branchPR is the PR of the checkout's branch, which the screen opens on.
	branchPR int
	branch   string // the checkout's branch, which the index's New names
	state    pullsState
	// cursor is the index row the keyboard is on, by number; it is drawn
	// only once the keyboard moved it, so a mouse user sees no selection.
	cursor int
	keyed  bool

	query      widget.Editor
	clearQuery ui.Clickable
	stateMenu  ui.MenuState
	stateClick ui.Clickable
	create     ui.Clickable
	rows       widget.List
	rowClicks  map[int]*ui.Clickable

	view pullView
	// drafts is the other projects' unsent boxes, by path.
	drafts  map[string]*pullDrafts
	account accountPicker
	confirm removeConfirm
	// files is what the Files tab draws with and sends through.
	files filesInput
	// sessionsIn is the project's sessions sitting in a checkout.
	sessionsIn func(projectID, path string) []string
	// sessionLabel names a session.
	sessionLabel func(id string) string
	// threadState is whether a review thread was handed to a session, and
	// whether its agent marked it fixed.
	threadState func(threadID string) (sent, fixed bool)
	// onAccount has the pull request badges ask gh again once the gate
	// stored a project's account.
	onAccount func()
	// tour is the window's guided tour, which points at the index and Open in Session.
	tour *driver.Tour
}

// knownHead is the head branch of the open pull request before its detail is
// read: the index's row or the checkout's chip has it, "" while neither does.
func (p *pullsScreen) knownHead() string {
	for _, row := range p.store.list(p.project.Path, p.state).val {
		if row.Number == p.selected {
			return row.HeadRefName
		}
	}
	if p.selected == p.branchPR {
		return p.branch
	}
	return ""
}

// reviewSession is where the pull request's comments go: a session in the
// checkout of its head branch, the window's active one when it sits there and
// the first otherwise, "" when none does. target keys its comment batch: that checkout, shared with its
// dock, or the PR's page while the branch has none.
func (p *pullsScreen) reviewSession(d backend.PRDetail) (id, target string) {
	wt, ok := p.checkedOut(d.HeadRefName)
	if !ok {
		return "", d.URL
	}
	ids := p.sessionsIn(p.project.ID, wt.Path)
	switch {
	case slices.Contains(ids, p.files.activeID):
		return p.files.activeID, wt.Path
	case len(ids) > 0:
		return ids[0], wt.Path
	}
	return "", wt.Path
}

// prCheckout is the clone the pull request's files are read from: its head
// branch's checkout, or the project's own while the branch has none, which
// reaches the head through GitHub.
func (p *pullsScreen) prCheckout(d backend.PRDetail) string {
	if wt, ok := p.checkedOut(d.HeadRefName); ok {
		return wt.Path
	}
	return p.project.Path
}

func newPullsScreen(store *pullsStore, root *ui.Root) *pullsScreen {
	p := &pullsScreen{store: store, root: root, state: pullsOpen, rowClicks: map[int]*ui.Clickable{}, drafts: map[string]*pullDrafts{}, tour: new(driver.Tour)}
	p.rows.Axis = layout.Vertical
	p.view.init()
	p.view.root = root
	return p
}

// show opens the screen on project, at its checkout's PR when it has one.
func (p *pullsScreen) show(project backend.Project, branch string, branchPR int) {
	if p.project.ID != project.ID {
		p.startOn(project)
	}
	p.open, p.project, p.branch, p.branchPR = true, project, branch, branchPR
	if branchPR != 0 {
		p.selected = branchPR
	}
	p.store.stale()
}

func (p *pullsScreen) hide() {
	if p != nil {
		p.open = false
	}
}

// setFocused follows the window's focus: coming back to it reads again what
// the screen shows, which may have moved on GitHub meanwhile.
func (p *pullsScreen) setFocused(focused bool) {
	if focused && !p.focused && p.open {
		p.store.stale()
	}
	p.focused = focused
}

// prRecheck is how long the Pulls screen believes what it shows before reading
// it again.
const prRecheck = time.Minute

// recheck owes what the screen shows a newer answer once prRecheck has passed
// since the last one: a push or a merge made outside lich announces nothing.
// It answers when the next one is due.
func (p *pullsScreen) recheck(now time.Time) time.Time {
	due := p.store.lastStale().Add(prRecheck)
	if now.Before(due) {
		return due
	}
	p.store.stale()
	return now.Add(prRecheck)
}

// layout draws the island across gtx and answers what was asked of the
// window; th is on the window's canvas.
func (p *pullsScreen) layout(gtx C, th *ui.Theme) pullsAction {
	var act pullsAction
	gtx.Constraints.Min = gtx.Constraints.Max
	p.view.forge = p.forge()
	p.view.mergeEdit.forge = p.view.forge
	if p.focused {
		gtx.Execute(op.InvalidateCmd{At: p.recheck(gtx.Now)})
	}
	rows := p.store.list(p.project.Path, p.state)
	p.keys(gtx, rows.val)
	for n, click := range p.rowClicks {
		if p.selected == 0 && click.Clicked(gtx) {
			p.keyed = false
			p.openPR(n)
		}
	}
	if p.selected != 0 {
		p.view.navClicks(gtx, p, p.visible(rows.val))
	}
	pullsIsland(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D {
		if _, known := p.store.forges.of(p.project.Path); !known {
			return p.awaitAccount(gtx, th, &act)
		}
		account := p.store.account(p.project.Path)
		if !account.loaded {
			return p.awaitAccount(gtx, th, &act)
		}
		if d, ok := p.accountGateLayout(gtx, th, account.val); ok {
			return d
		}
		if p.selected == 0 {
			return p.indexLayout(gtx, th, rows, &act)
		}
		return p.view.layout(gtx, th, p, &act)
	})
	return act
}

// awaitAccount is the screen's skeleton while it does not know yet the
// project's forge, or whether the gate stands in front of it.
func (p *pullsScreen) awaitAccount(gtx C, th *ui.Theme, act *pullsAction) D {
	if p.selected == 0 {
		return p.indexLayout(gtx, th, pullsRead[[]backend.PRSummary]{}, act)
	}
	return p.view.loadingLayout(gtx, th, p)
}

// visible is the index's rows under its query, the order the
// detail's previous and next walk.
func (p *pullsScreen) visible(rows []backend.PRSummary) []backend.PRSummary {
	return filterPulls(rows, p.state, p.query.Text())
}

// openPR shows pull request n, the index's cursor following it. Both it and
// backToIndex ask for a frame: a menu's choice lands after the frame drew.
func (p *pullsScreen) openPR(n int) {
	p.selected, p.cursor = n, n
	p.store.invalidate()
}

// backToIndex leaves the pull request for the index, its query and
// cursor as they were.
func (p *pullsScreen) backToIndex() {
	if p.selected != 0 {
		p.cursor = p.selected
	}
	p.selected = 0
	p.view.log.close()
	p.store.invalidate()
}

// pullsIsland is an island of bg the size of gtx.
func pullsIsland(gtx C, th *ui.Theme, bg color.NRGBA, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	r := gtx.Dp(ui.RadiusIsland)
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Op(gtx.Ops))
	on := th.On(bg)
	defer on.IslandEdge(gtx, gtx.Constraints.Max, bg)
	return w(gtx, on)
}

// forge is the project's forge, "" while it is read.
func (p *pullsScreen) forge() string {
	forge, _ := p.store.forges.of(p.project.Path)
	return forge
}

// checkedOut is the checkout holding branch, ok false when none does.
func (p *pullsScreen) checkedOut(branch string) (backend.Worktree, bool) {
	for _, c := range p.store.checkoutsOf(p.project.Path) {
		if c.Name == branch {
			return c, true
		}
	}
	return backend.Worktree{}, false
}
