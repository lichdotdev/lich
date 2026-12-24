package main

import (
	"fmt"
	"image"
	"image/color"
	"sync"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// The PR island's padding under the toolbar strip: the sidebar's, an 8px
// island edge plus a tree row's 6px, so text starts in the column a ring
// does and a row's hover fill stops at the edge.
var (
	pullsRowEdge    = ui.Space(2)
	pullsRowPadX    = rowInset
	pullsPadX       = pullsRowEdge + pullsRowPadX
	pullsToolbarPad = ui.Space(2)
)

// pullsTitleMinWidth is the least the title keeps beside the actions; less
// and the actions move to their own line under it.
var pullsTitleMinWidth = unit.Dp(300)

// pullsAction is what the screen asks of the window this frame.
type pullsAction struct {
	session  *backend.PRDetail   // open (or go to) a session on its branch
	handoff  *api.RequestOptions // ... and hand it this request
	merge    string              // a method to merge with
	admin    bool
	approve  bool
	refresh  bool
	external string // a URL for the browser
	create   bool   // GitHub's new pull request page for the checkout's branch
	comment  string // a comment on the pull request itself
	reply    *threadReply
	resolve  *threadResolve
	threads  []backend.PRReviewThread // review threads for the PR's session
	edit     *commentEdit
	title    string  // a new title for the pull request
	body     *string // a new description; empty clears it
}

// open sends url to the browser: a link clicked in a Markdown body.
func (a *pullsAction) open(url string) { a.external = url }

// panelAt is the pull request and tab the panel's scroll belongs to.
type panelAt struct {
	url string
	tab pullsTab
}

// pullView is one pull request: its title and actions on one line, the tabs
// on the next, then the open tab's panel.
type pullView struct {
	session, handoff, moreClick ui.Clickable
	moreMenu                    ui.MenuState
	mergeClick                  ui.Clickable
	mergeMenu                   ui.MenuState
	back, prev, next            ui.Clickable
	tips                        map[string]*ui.Tooltip
	tabs                        ui.TabsState
	panel                       widget.List
	panelAt                     panelAt
	checksFact, branchFact      ui.Clickable
	commitOpen                  map[string]*ui.Bool
	commitClicks                map[string]*ui.Clickable
	checkClicks                 map[string]*ui.Clickable
	conflictsPanel              ui.DropdownPanelState
	conflictsRows               widget.List
	// files is the Files tab, the dock's Review cards in pull request mode;
	// viewed is each PR's ticks, by URL, read from the store once a window.
	files  *reviewPanel
	viewed map[string]*viewedTicks
	pick   commitPick
	log    logView
	// busy is the action in flight ("session", "approve", "merge"), which its
	// button says it is doing; set off the frame.
	busyMu sync.Mutex
	busy   map[string]string // by project path
	// at is the path of the project on screen.
	at    string
	after []func()

	talk      talkState
	tree      filesTree
	inline    inlineFrame
	root      *ui.Root
	md        markdown.Cache
	pending   map[string]*pendingReview // by PR URL
	submit    submitState
	mergeEdit mergeDialog
	edit      editState
	// shotMergeEdit is -pulls-merge-edit, opened once the detail is read.
	shotMergeEdit string
	// shotEdit is -pulls-edit, opened once the detail is read.
	shotEdit string
	// forge is the forge of the pull request in view, set as each frame
	// starts.
	forge string
}

// onFrame queues f to run at the start of the next frame: what a write off
// the frame leaves the widgets to do once it landed.
func (v *pullView) onFrame(f func()) {
	v.busyMu.Lock()
	v.after = append(v.after, f)
	v.busyMu.Unlock()
}

func (v *pullView) runQueued() {
	v.busyMu.Lock()
	after := v.after
	v.after = nil
	v.busyMu.Unlock()
	for _, f := range after {
		f()
	}
}

// setBusy is the action in flight on the project at path, "" once it ended.
func (v *pullView) setBusy(path, what string) {
	v.busyMu.Lock()
	v.busy[path] = what
	v.busyMu.Unlock()
}

func (v *pullView) busyNow() string {
	v.busyMu.Lock()
	defer v.busyMu.Unlock()
	return v.busy[v.at]
}

func (v *pullView) init() {
	v.panel.Axis = layout.Vertical
	v.conflictsRows.Axis = layout.Vertical
	v.busy = map[string]string{}
	v.tips = map[string]*ui.Tooltip{}
	v.commitOpen = map[string]*ui.Bool{}
	v.commitClicks = map[string]*ui.Clickable{}
	v.checkClicks = map[string]*ui.Clickable{}
	v.viewed = map[string]*viewedTicks{}
	v.pending = map[string]*pendingReview{}
	v.talk.init()
	v.md = markdown.Cache{}
	v.tree.closed = map[string]bool{}
	v.tree.rows.List.Axis = layout.Vertical
}

func (v *pullView) tip(key string) *ui.Tooltip {
	t, ok := v.tips[key]
	if !ok {
		t = new(ui.Tooltip)
		v.tips[key] = t
	}
	return t
}

func (v *pullView) layout(gtx C, th *ui.Theme, p *pullsScreen, act *pullsAction) D {
	v.runQueued()
	read := p.store.detail(p.project.Path, p.selected)
	switch {
	case read.val == nil && read.err != "":
		return v.withToolbar(gtx, th, p, nil, nil, func(gtx C) D { return pullsNote(gtx, th, read.err) })
	case read.val == nil && !read.loaded, read.val == nil && read.loading:
		return v.loadingLayout(gtx, th, p)
	case read.val == nil:
		return v.withToolbar(gtx, th, p, nil, nil, func(gtx C) D {
			return pullsNote(gtx, th, i18n.T(forgeKey(v.forge, "pulls.pullsEmptyState.none", "pulls.pullsEmptyState.noneGitLab")))
		})
	}
	d := v.edit.shown(*read.val, read, p.store.lastStale())
	if stillSettling(d) && !read.loading {
		gtx.Execute(op.InvalidateCmd{At: read.at.Add(pendingRecheck)})
	}
	if v.shotMergeEdit != "" {
		v.mergeEdit.show(v.shotMergeEdit, false, d)
		v.shotMergeEdit = ""
	}
	if v.shotEdit != "" {
		v.edit.openForShot(v.shotEdit, d)
		v.shotEdit = ""
	}
	heading := func(gtx C, island int, below layout.Widget) D { return v.titleRow(gtx, th, p, d, act, island, below) }
	tabs := func(gtx C) D { return v.tabStrip(gtx, th, p, d) }
	return v.withToolbar(gtx, th, p, heading, tabs, func(gtx C) D { return v.panelLayout(gtx, th, p, d, act) })
}

// loadingLayout is the pull request while it is read.
func (v *pullView) loadingLayout(gtx C, th *ui.Theme, p *pullsScreen) D {
	heading := func(gtx C, island int, below layout.Widget) D { return skeletonHeading(gtx, th, island, below) }
	return v.withToolbar(gtx, th, p, heading,
		func(gtx C) D { return v.skeletonTabs(gtx, th) }, func(gtx C) D { return v.skeletonTab(gtx, th, p) })
}

// pullHeading is the title row over the tabs, on an island that wide; below is
// the place in the index when the tabs' line has no room for it, nil while it
// has.
type pullHeading func(gtx C, island int, below layout.Widget) D

// withToolbar lays the pull request's head over w: back beside heading, the
// title row or its skeleton, then the tabs beside the place in the index.
// Both are nil when there is nothing to show of the pull request.
func (v *pullView) withToolbar(gtx C, th *ui.Theme, p *pullsScreen, heading pullHeading, tabs, w layout.Widget) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.UniformInset(pullsToolbarPad).Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return v.toolbar(gtx, th, p, heading, tabs)
			})
		}),
		layout.Flexed(1, w),
	)
}

func (v *pullView) toolbar(gtx C, th *ui.Theme, p *pullsScreen, heading pullHeading, tabs layout.Widget) D {
	place := func(gtx C) D { return v.stepper(gtx, th, p) }
	island := gtx.Constraints.Max.X + 2*gtx.Dp(pullsToolbarPad)
	// The tabs neither shrink nor cut: the place moves off their line instead.
	var below layout.Widget
	if tabs != nil && naturalWidth(gtx, tabs)+naturalWidth(gtx, place) > gtx.Constraints.Max.X {
		below = place
	}
	lines := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return v.backButton(gtx, th, p) }),
			ui.Gap(1.5),
			layout.Flexed(1, func(gtx C) D {
				if heading == nil {
					return D{}
				}
				return heading(gtx, island, below)
			}),
		)
	})}
	if tabs != nil {
		lines = append(lines, ui.VGap(2), layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					full := gtx.Constraints.Max.X
					// The tabs share out any width they must fill.
					gtx.Constraints.Min.X = 0
					d := tabs(gtx)
					d.Size.X = full
					return d
				}),
				layout.Rigid(func(gtx C) D {
					if below != nil {
						return D{}
					}
					return place(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (v *pullView) backButton(gtx C, th *ui.Theme, p *pullsScreen) D {
	b := th.Button(&v.back, "")
	b.Icon, b.Variant, b.Size = icPullBack, ui.VariantGhost, ui.SizeIconSM
	return v.withTip(gtx, th, p, "back", i18n.T(forgeKey(v.forge, "pulls.pullsNav.back", "pulls.pullsNav.backGitLab")), b.Layout)
}

// titleRow is the pull request's title and actions, as pullHead places them.
func (v *pullView) titleRow(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction, island int, below layout.Widget) D {
	v.editClicks(gtx, d, act)
	title := func(gtx C) D { return v.heading(gtx, th, p, d, act) }
	actions := func(gtx C) D { return v.actions(gtx, th, p, d, act) }
	var more layout.Widget
	if !v.edit.editing(d) {
		more = func(gtx C) D { return v.moreButton(gtx, th, p, d, act) }
	}
	return pullHead(gtx, island, title, actions, more, below)
}

// pullHead is the title beside the actions, or over them where both do not
// fit, with more, when there is one, at the right end of the title's line
// either way; below, when there is one, stands under the title at the left.
// The loading head is laid out by it too. On a narrow island, the whole one
// island wide, the actions are always under: the loading head cannot know how
// many there will be.
func pullHead(gtx C, island int, title, actions, more, below layout.Widget) D {
	heading := func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.W.Layout(gtx, title)
	}
	moreRoom := 0
	var end []layout.FlexChild
	if more != nil {
		moreRoom = naturalWidth(gtx, more) + gtx.Dp(ui.Space(2))
		end = []layout.FlexChild{ui.Gap(2), layout.Rigid(more)}
	}
	line, size := recordActions(gtx, actions)
	stacked := island < gtx.Dp(factsSplitWidth) || size.Y > gtx.Dp(ui.Space(8)) || gtx.Constraints.Max.X-size.X-moreRoom < gtx.Dp(pullsTitleMinWidth)
	if stacked {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{}.Layout(gtx, append([]layout.FlexChild{layout.Flexed(1, heading)}, end...)...)
			}),
			ui.VGap(1),
			layout.Rigid(func(gtx C) D { return actionsLine(gtx, actions, size.Y, below) }),
		)
	}
	beside := func(gtx C) D {
		return layout.Flex{}.Layout(gtx, append([]layout.FlexChild{
			layout.Flexed(1, heading),
			ui.Gap(4),
			layout.Rigid(func(gtx C) D {
				line.Add(gtx.Ops)
				return D{Size: size}
			}),
		}, end...)...)
	}
	if below == nil {
		return beside(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(beside), ui.VGap(1), layout.Rigid(below))
}

// actionsLine is the actions on their own line, with below in the room at
// their left when that wraps them no further than height, or under them.
func actionsLine(gtx C, actions layout.Widget, height int, below layout.Widget) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if below == nil {
		return actions(gtx)
	}
	room := gtx
	room.Constraints.Max.X -= naturalWidth(gtx, below) + gtx.Dp(ui.Space(2))
	room.Constraints.Min.X = room.Constraints.Max.X
	if _, narrowed := recordActions(room, actions); narrowed.Y > height {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(actions), ui.VGap(1), layout.Rigid(below))
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(below),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return actions(gtx)
		}),
	)
}

// navClicks carries out the head's navigation before the frame draws the pull
// request, so the frame that took a click already draws where it leads.
func (v *pullView) navClicks(gtx C, p *pullsScreen, rows []backend.PRSummary) {
	if v.back.Clicked(gtx) {
		p.backToIndex()
	}
	if v.prev.Clicked(gtx) {
		p.stepPR(rows, -1)
	}
	if v.next.Clicked(gtx) {
		p.stepPR(rows, 1)
	}
}

// stepper is "N of M" between previous and next, along the index as it is
// filtered; nothing for a pull request the index does not show.
func (v *pullView) stepper(gtx C, th *ui.Theme, p *pullsScreen) D {
	rows := p.visible(p.store.list(p.project.Path, p.state).val)
	at, total := position(rows, p.selected), len(rows)
	if at < 0 {
		return D{}
	}
	arrow := func(click *ui.Clickable, ic *icons.Icon, key, tip string, disabled bool) layout.Widget {
		return func(gtx C) D {
			b := th.Button(click, "")
			b.Icon, b.Variant, b.Size, b.Disabled = ic, ui.VariantGhost, ui.SizeIconSM, disabled
			return v.withTip(gtx, th, p, key, tip, b.Layout)
		}
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(arrow(&v.prev, icPullBack, "prev", i18n.T(forgeKey(v.forge, "pulls.pullsNav.previous", "pulls.pullsNav.previousGitLab")), at == 0)),
		ui.Gap(1),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("pulls.pullsNav.position", i18n.Args{"index": at + 1, "total": total})).Mono().Muted().Layout),
		ui.Gap(1),
		layout.Rigid(arrow(&v.next, icPullRight, "next", i18n.T(forgeKey(v.forge, "pulls.pullsNav.next", "pulls.pullsNav.nextGitLab")), at == total-1)),
	)
}

// recordActions lays the actions at the width they want on one line, for
// pullHead to place or to drop for the stacked layout.
func recordActions(gtx C, actions layout.Widget) (op.CallOp, image.Point) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	size := actions(gtx).Size
	return macro.Stop(), size
}

// heading is the title on one line, the pencil that edits it (none on a
// GitLab merge request), the number and the diff's size; the field while the
// title is edited.
func (v *pullView) heading(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	if v.edit.editing(d) {
		return v.titleField(gtx, th, d, act)
	}
	title := th.Text(ui.TextSM, d.Title).Weight(font.SemiBold)
	want, pencil := naturalWidth(gtx, title.Layout), 0
	if v.forge != api.ForgeGitLab {
		pencil = gtx.Dp(ui.Space(7))
	}
	face := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-pencil, 0)
				whole := ""
				if want > gtx.Constraints.Max.X {
					whole = d.Title
				}
				return v.withTip(gtx, th, p, "title", whole, title.Layout)
			}),
			layout.Rigid(func(gtx C) D {
				if pencil == 0 {
					return D{}
				}
				return layout.Inset{Left: ui.Space(1)}.Layout(gtx, func(gtx C) D {
					return th.IconAction(p.root, &v.edit.open, icPullEdit, i18n.T("pulls.pullRequestView.edit"), false).Layout(gtx)
				})
			}),
		)
	}
	facts := []layout.Widget{th.Text(ui.TextXS, changeRef(v.forge, d.Number)).Mono().In(th.Dim()).Layout}
	if d.Additions != 0 || d.Deletions != 0 {
		facts = append(facts, th.DiffStat(d.Additions, d.Deletions).Layout)
	}
	return lineText(gtx, want+pencil, face, facts...)
}

// pullState is a state the glyph says alone: ic in fg, word its name for
// screen readers.
func pullState(gtx C, th *ui.Theme, ic *icons.Icon, word string, fg color.NRGBA) D {
	return labeledGlyph(gtx, word, func(gtx C) D { return pullGlyph(gtx, th, ic, ui.Space(3.5), fg) })
}

// pullGlyph is ic at size, icPullRunning drawn as a BusyRing.
func pullGlyph(gtx C, th *ui.Theme, ic *icons.Icon, size unit.Dp, fg color.NRGBA) D {
	if ic == icPullRunning {
		return th.BusyRing(gtx, size, fg, th.RingTrack(fg))
	}
	return ic.Layout(gtx, size, fg)
}

func checksStat(th *ui.Theme, c backend.ChecksRollup) (*icons.Icon, string, color.NRGBA, bool) {
	switch verdictOf(c) {
	case verdictFailed:
		return icPullX, i18n.T("pulls.pullsStats.checksFailing", i18n.Args{"failed": c.Failed, "total": c.Total}), th.Destructive, true
	case verdictPending:
		return icPullRunning, i18n.T("pulls.pullsStats.checksRunning", i18n.Args{"done": c.Total - c.Pending, "total": c.Total}), th.ToneWait, true
	case verdictPassed:
		return icPullCheck, i18n.T("pulls.pullsStats.checksPassed", i18n.Args{"count": c.Passed}), th.TonePass, true
	}
	return nil, "", color.NRGBA{}, false
}

func mergeableStat(th *ui.Theme, d backend.PRDetail) (*icons.Icon, string, color.NRGBA, bool) {
	switch {
	case d.State != "OPEN":
		return nil, "", color.NRGBA{}, false
	case conflictsWithBase(d):
		return icPullX, i18n.T("pulls.pullsStats.conflictsWith", i18n.Args{"base": d.BaseRefName}), th.Destructive, true
	case d.Mergeable == "MERGEABLE":
		// nothing stands in the way: the line says only what asks for work
		return nil, "", color.NRGBA{}, false
	}
	return icPullDashed, i18n.T("pulls.pullsStats.checkingMergeability"), th.MutedForeground, true
}

// tabsOf is the tabs a pull request shows, in order: Checks only when it has
// any.
func tabsOf(d backend.PRDetail) []pullsTab {
	tabs := []pullsTab{tabConversation, tabCommits, tabFiles}
	if d.Checks.Total > 0 {
		tabs = append(tabs, tabChecks)
	}
	return tabs
}

// openTab is the tab on screen; one the PR does not show falls back to
// Conversation.
func (v *pullView) openTab(d backend.PRDetail) pullsTab {
	tabs := tabsOf(d)
	if v.tabs.Selected < 0 || v.tabs.Selected >= len(tabs) {
		return tabConversation
	}
	return tabs[v.tabs.Selected]
}

func (v *pullView) showTab(d backend.PRDetail, tab pullsTab) {
	for i, t := range tabsOf(d) {
		if t == tab {
			v.tabs.Selected = i
		}
	}
}

func (t pullsTab) label() string {
	switch t {
	case tabCommits:
		return i18n.T("pulls.pullRequestView.tab.commits")
	case tabFiles:
		return i18n.T("pulls.pullsView.tabFiles")
	case tabChecks:
		return i18n.T("pulls.pullRequestView.tab.checks")
	}
	return i18n.T("pulls.pullRequestView.tab.conversation")
}

func (v *pullView) tabStrip(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	items, resolved := conversationTimeline(p.store.conversation(p.project.Path, d.Number).val)
	counts := map[pullsTab]int{tabConversation: len(items) + len(resolved), tabCommits: len(d.Commits), tabFiles: v.filesCount(d), tabChecks: d.Checks.Total}
	var triggers []ui.TabsTrigger
	for _, t := range tabsOf(d) {
		trigger := ui.TabsTrigger{Text: t.label()}
		if n := counts[t]; n > 0 {
			trigger.Trailing = th.Text(ui.TextXS, fmt.Sprint(n)).Muted().Layout
		}
		triggers = append(triggers, trigger)
	}
	if v.openTab(d) == tabConversation {
		v.tabs.Selected = 0
	}
	tabs := th.Tabs(&v.tabs, triggers...)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
	return tabs.Layout(gtx)
}
