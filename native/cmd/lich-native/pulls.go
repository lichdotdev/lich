package main

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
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

// Under pullsSingleWidth the island shows the list or the pull request, not
// both.
var (
	pullsSingleWidth = unit.Dp(860)
	pullsListWidth   = unit.Dp(320)
)

// pullsScreen is the Pulls screen, the whole window under the tabs: the list of
// the project's pull requests and the one being read. It reads through the window's pullsStore and
// leaves what an action means for the window (pullsAction).
type pullsScreen struct {
	store *pullsStore
	root  *ui.Root

	open bool
	// focused is whether the window has the user's focus.
	focused  bool
	project  backend.Project
	selected int // the PR in view, 0 for none
	// lastRead is the pull request last in view, by project path.
	lastRead map[string]int
	// single is whether the island holds one of list and pull request only.
	single bool
	// picked is whether the person opened one from the list since the screen
	// showed, which the guided tour waits on.
	picked bool
	// chose is whether they went to a pull request or back to the list since
	// then, which the branch's arriving late must not undo.
	chose bool
	// arrived owes that late one its opening.
	arrived bool
	// branchPR is the PR of the checkout's branch, which the screen opens on.
	branchPR int
	branch   string // the checkout's branch, which the index's New names
	state    pullsState
	// cursor is the list row the keyboard is on, by number; it takes the fill
	// from the pull request in view only once the keyboard moved it.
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
	drafts map[string]*pullDrafts
	// unsent is what was typed into the pull requests out of view.
	unsent  map[prKey]*prBoxes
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
	p := &pullsScreen{store: store, root: root, state: pullsOpen, rowClicks: map[int]*ui.Clickable{}, drafts: map[string]*pullDrafts{}, unsent: map[prKey]*prBoxes{}, lastRead: map[string]int{}, tour: new(driver.Tour)}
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
	p.picked, p.chose, p.arrived = false, false, false
	if branchPR != 0 {
		p.selectPR(branchPR)
		p.cursor, p.keyed = branchPR, false
	}
	p.store.stale()
}

// branchArrived takes the branch's pull request, read only after the screen
// opened.
func (p *pullsScreen) branchArrived(branch string, number int) {
	if number == 0 || p.branch != "" && branch != p.branch {
		return
	}
	p.branch, p.branchPR, p.arrived = branch, number, true
}

// openArrived opens it, unless the person chose one, is typing or has a dialog
// or menu up.
func (p *pullsScreen) openArrived(gtx C, th *ui.Theme) {
	if !p.arrived {
		return
	}
	p.arrived = false
	if !p.chose && gtx.Source.Focused(nil) && !p.view.dialogUp() && !th.Overlays.Open() {
		p.openPR(p.branchPR)
		p.keyed = false
	}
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
	p.single = gtx.Constraints.Max.X < gtx.Dp(pullsSingleWidth)
	rows := p.store.list(p.project.Path, p.state)
	p.keys(gtx, th, rows.val, &act)
	for n, click := range p.rowClicks {
		if click.Clicked(gtx) {
			p.keyed, p.picked, p.chose = false, true, true
			// From the filter too, or it would keep the screen's keys.
			gtx.Execute(key.FocusCmd{})
			p.openPR(n)
		}
	}
	if p.selected != 0 && p.view.back.Clicked(gtx) {
		p.backToIndex()
	}
	p.openArrived(gtx, th)
	p.readOn(rows.val)
	if p.selected != 0 {
		p.lastRead[p.project.Path] = p.selected
	}
	pullsIsland(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D {
		reading := func() D {
			return p.panes(gtx, th, pullsRead[[]backend.PRSummary]{}, &act, func(gtx C) D { return p.view.loadingLayout(gtx, th, p) })
		}
		// The account is gh's: nothing asks for one before the forge is known.
		if _, known := p.store.forges.of(p.project.Path); !known {
			return reading()
		}
		account := p.store.account(p.project.Path)
		if !account.loaded {
			return reading()
		}
		if d, ok := p.accountGateLayout(gtx, th, account.val); ok {
			return d
		}
		return p.panes(gtx, th, rows, &act, func(gtx C) D { return p.view.layout(gtx, th, p, &act) })
	})
	return act
}

// readOn puts a pull request beside the list while both are in sight: the last
// one read in this project, else the first of the list.
func (p *pullsScreen) readOn(list []backend.PRSummary) {
	if p.single || p.selected != 0 {
		return
	}
	if n := p.lastRead[p.project.Path]; n != 0 {
		p.openPR(n)
		return
	}
	rows := p.visible(list)
	for _, item := range indexItems(rows, p.state) {
		if item.count == 0 {
			p.openPR(rows[item.row].Number)
			return
		}
	}
}

// panes is the list beside the pull request, or whichever of them a
// narrow island has room for. page draws the pull request.
func (p *pullsScreen) panes(gtx C, th *ui.Theme, rows pullsRead[[]backend.PRSummary], act *pullsAction, page layout.Widget) D {
	list := func(gtx C) D { return p.indexLayout(gtx, th, rows, act) }
	if p.single {
		if p.selected == 0 {
			return list(gtx)
		}
		return page(gtx)
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(pullsListWidth), gtx.Dp(pullsListWidth)
			return list(gtx)
		}),
		layout.Rigid(th.VerticalRule),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			if p.selected == 0 {
				return D{Size: gtx.Constraints.Max}
			}
			return page(gtx)
		}),
	)
}

// factsSplit is the width under which a pull request's facts stand over its
// conversation: any pane of a window that holds one at a time.
func (p *pullsScreen) factsSplit() unit.Dp {
	if p.single {
		return pullsSingleWidth
	}
	return factsSplitWidth
}

// visible is the index's rows under its query, the order the
// detail's previous and next walk.
func (p *pullsScreen) visible(rows []backend.PRSummary) []backend.PRSummary {
	return filterPulls(rows, p.state, p.query.Text())
}

// selectPR changes the pull request in view, and ends what was chosen on the
// one it leaves.
func (p *pullsScreen) selectPR(n int) {
	if n == p.selected {
		return
	}
	p.swapBoxes(n)
	p.view.tree.chosen = false
	p.selected = n
}

// openPR shows pull request n, the index's cursor following it. Both it and
// backToIndex ask for a frame: a menu's choice lands after the frame drew.
func (p *pullsScreen) openPR(n int) {
	p.selectPR(n)
	p.cursor = n
	p.view.log.close()
	p.store.invalidate()
}

// backToIndex leaves the pull request for the index, its query and
// cursor as they were.
func (p *pullsScreen) backToIndex() {
	if p.selected != 0 {
		p.cursor = p.selected
	}
	p.chose = true
	p.selectPR(0)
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
