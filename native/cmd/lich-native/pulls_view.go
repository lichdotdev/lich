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
var pullsTitleMinWidth = unit.Dp(320)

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
	reviewerFacts               map[string]*ui.Clickable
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
	busy   string
	after  []func()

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

func (v *pullView) setBusy(what string) {
	v.busyMu.Lock()
	v.busy = what
	v.busyMu.Unlock()
}

func (v *pullView) busyNow() string {
	v.busyMu.Lock()
	defer v.busyMu.Unlock()
	return v.busy
}

func (v *pullView) init() {
	v.panel.Axis = layout.Vertical
	v.conflictsRows.Axis = layout.Vertical
	v.tips = map[string]*ui.Tooltip{}
	v.commitOpen = map[string]*ui.Bool{}
	v.commitClicks = map[string]*ui.Clickable{}
	v.checkClicks = map[string]*ui.Clickable{}
	v.viewed = map[string]*viewedTicks{}
	v.reviewerFacts = map[string]*ui.Clickable{}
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
	heading := func(gtx C) D { return v.titleRow(gtx, th, p, d, act) }
	tabs := func(gtx C) D { return v.tabStrip(gtx, th, p, d) }
	return v.withToolbar(gtx, th, p, heading, tabs, func(gtx C) D { return v.panelLayout(gtx, th, p, d, act) })
}

// loadingLayout is the pull request while it is read.
func (v *pullView) loadingLayout(gtx C, th *ui.Theme, p *pullsScreen) D {
	return v.withToolbar(gtx, th, p, func(gtx C) D { return skeletonHeading(gtx, th) },
		func(gtx C) D { return v.skeletonTabs(gtx, th) }, func(gtx C) D { return v.skeletonTab(gtx, th) })
}

// withToolbar lays the pull request's head over w: back beside heading, the
// title row or its skeleton, then the tabs beside the place in the index.
// Both are nil when there is nothing to show of the pull request.
func (v *pullView) withToolbar(gtx C, th *ui.Theme, p *pullsScreen, heading, tabs, w layout.Widget) D {
	lines := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return v.backButton(gtx, th, p) }),
			ui.Gap(1.5),
			layout.Flexed(1, func(gtx C) D {
				if heading == nil {
					return D{}
				}
				return heading(gtx)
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
				layout.Rigid(func(gtx C) D { return v.stepper(gtx, th, p) }),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.UniformInset(pullsToolbarPad).Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			})
		}),
		layout.Flexed(1, w),
	)
}

func (v *pullView) backButton(gtx C, th *ui.Theme, p *pullsScreen) D {
	b := th.Button(&v.back, "")
	b.Icon, b.Variant, b.Size = icPullBack, ui.VariantGhost, ui.SizeIconSM
	return v.withTip(gtx, th, p, "back", i18n.T(forgeKey(v.forge, "pulls.pullsNav.back", "pulls.pullsNav.backGitLab")), b.Layout)
}

// titleRow is the title beside the actions, or over them where both do not
// fit.
func (v *pullView) titleRow(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	v.editClicks(gtx, d, act)
	heading := func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.W.Layout(gtx, func(gtx C) D { return v.heading(gtx, th, p, d, act) })
	}
	actions, size := v.recordActions(gtx, th, p, d, act)
	if size.Y > gtx.Dp(ui.Space(8)) || gtx.Constraints.Max.X-size.X < gtx.Dp(pullsTitleMinWidth) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(heading),
			ui.VGap(1),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return v.actions(gtx, th, p, d, act)
			}),
		)
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, heading),
		ui.Gap(4),
		layout.Rigid(func(gtx C) D {
			actions.Add(gtx.Ops)
			return D{Size: size}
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
// withToolbar to place or to drop for the stacked layout.
func (v *pullView) recordActions(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) (op.CallOp, image.Point) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	size := v.actions(gtx, th, p, d, act).Size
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
// any, Conversation not on a GitLab merge request, whose threads lich does not
// read yet.
func tabsOf(d backend.PRDetail, forge string) []pullsTab {
	tabs := []pullsTab{tabOverview}
	if forge != api.ForgeGitLab {
		tabs = append(tabs, tabConversation)
	}
	tabs = append(tabs, tabCommits, tabFiles)
	if d.Checks.Total > 0 {
		tabs = append(tabs, tabChecks)
	}
	return tabs
}

// openTab is the tab on screen; one the PR does not show falls back to
// Overview.
func (v *pullView) openTab(d backend.PRDetail) pullsTab {
	tabs := tabsOf(d, v.forge)
	if v.tabs.Selected < 0 || v.tabs.Selected >= len(tabs) {
		return tabOverview
	}
	return tabs[v.tabs.Selected]
}

func (v *pullView) showTab(d backend.PRDetail, tab pullsTab) {
	for i, t := range tabsOf(d, v.forge) {
		if t == tab {
			v.tabs.Selected = i
		}
	}
}

func (t pullsTab) label() string {
	switch t {
	case tabConversation:
		return i18n.T("pulls.pullRequestView.tab.conversation")
	case tabCommits:
		return i18n.T("pulls.pullRequestView.tab.commits")
	case tabFiles:
		return i18n.T("pulls.pullsView.tabFiles")
	case tabChecks:
		return i18n.T("pulls.pullRequestView.tab.checks")
	}
	return i18n.T("pulls.pullRequestView.tab.overview")
}

func (v *pullView) tabStrip(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	items, resolved := conversationTimeline(p.store.conversation(p.project.Path, d.Number).val)
	counts := map[pullsTab]int{tabConversation: len(items) + len(resolved), tabCommits: len(d.Commits), tabFiles: v.filesCount(d), tabChecks: d.Checks.Total}
	var triggers []ui.TabsTrigger
	for _, t := range tabsOf(d, v.forge) {
		trigger := ui.TabsTrigger{Text: t.label()}
		if n := counts[t]; n > 0 {
			trigger.Trailing = th.Text(ui.TextXS, fmt.Sprint(n)).Muted().Layout
		}
		triggers = append(triggers, trigger)
	}
	if v.openTab(d) == tabOverview {
		v.tabs.Selected = 0
	}
	tabs := th.Tabs(&v.tabs, triggers...)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
	return tabs.Layout(gtx)
}
