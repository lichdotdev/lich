package main

import (
	"image/color"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

func (s pullsState) label() string {
	switch s {
	case pullsClosed:
		return i18n.T("pulls.pullsStats.closed")
	case pullsMerged:
		return i18n.T("pulls.pullsStats.merged")
	}
	return i18n.T("pulls.pullsStats.open")
}

func (s pullsState) none() string {
	switch s {
	case pullsClosed:
		return i18n.T("pulls.pullsList.none.closed")
	case pullsMerged:
		return i18n.T("pulls.pullsList.none.merged")
	}
	return i18n.T("pulls.pullsList.none.open")
}

// noneMergeRequests is none for a GitLab project's merge requests.
func (s pullsState) noneMergeRequests() string {
	switch s {
	case pullsClosed:
		return i18n.T("pulls.pullsList.noneGitLab.closed")
	case pullsMerged:
		return i18n.T("pulls.pullsList.noneGitLab.merged")
	}
	return i18n.T("pulls.pullsList.noneGitLab.open")
}

// indexLayout is the list: the field, the state it lists and New on one line,
// then a line per pull request, grouped by what each one needs.
func (p *pullsScreen) indexLayout(gtx C, th *ui.Theme, list pullsRead[[]backend.PRSummary], act *pullsAction) D {
	if p.create.Clicked(gtx) {
		act.create = true
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return p.indexHeader(gtx, th) }),
		layout.Flexed(1, func(gtx C) D {
			return p.tour.Anchor(gtx, tourPullsList, func(gtx C) D { return p.rowList(gtx, th, list, p.visible(list.val)) })
		}),
	)
}

func (p *pullsScreen) indexHeader(gtx C, th *ui.Theme) D {
	create := i18n.T(forgeKey(p.forge(), "pulls.pullsNav.create", "pulls.pullsNav.createGitLab"))
	return th.ScreenHeader(gtx, "",
		layout.Flexed(1, func(gtx C) D {
			return p.tour.Anchor(gtx, tourPullsFilter, func(gtx C) D { return p.searchField(gtx, th) })
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return p.stateButton(gtx, th) }),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D {
			b := th.Button(&p.create, "")
			b.Icon, b.Variant, b.Size = icServerAdd, ui.VariantGhost, ui.SizeIconSM
			return p.view.withTip(gtx, th, p, "create", create, func(gtx C) D { return labeledGlyph(gtx, create, b.Layout) })
		}),
	)
}

// searchField is the filter: a raised field with its magnifier, and the ×
// that empties it while it has text.
func (p *pullsScreen) searchField(gtx C, th *ui.Theme) D {
	field := th.Input(&p.query, i18n.T(forgeKey(p.forge(), "pulls.pullsList.searchHint", "pulls.pullsList.searchHintGitLab")))
	field.Borderless, field.Height, field.TextSize = true, ui.ScreenHeaderHeight, ui.TextXS
	field.Leading, field.LeadingSize, field.Clear = icPullSearch, ui.Space(3.5), &p.clearQuery
	return field.Layout(gtx)
}

// stateButton is the state the index lists, a menu of the states it can list.
func (p *pullsScreen) stateButton(gtx C, th *ui.Theme) D {
	entries := make([]ui.MenuEntry, len(pullsStates))
	for i, s := range pullsStates {
		entries[i] = ui.MenuEntry{Kind: ui.MenuRadioItem, Label: s.label(), Checked: s == p.state, OnClick: func() { p.state = s }}
	}
	b := th.Button(&p.stateClick, p.state.label())
	b.TrailingIcon, b.Variant, b.Size = icPullDown, ui.VariantGhost, ui.SizeSM
	return th.DropdownMenu(p.root, &p.stateMenu, entries).Layout(gtx, b.Layout)
}

func (p *pullsScreen) rowList(gtx C, th *ui.Theme, list pullsRead[[]backend.PRSummary], rows []backend.PRSummary) D {
	switch {
	case !list.loaded:
		return listSkeleton(gtx, th)
	case list.err != "":
		return pullsNote(gtx, th, list.err)
	case len(list.val) == 0 && p.forge() == api.ForgeGitLab:
		return pullsNote(gtx, th, p.state.noneMergeRequests())
	case len(list.val) == 0:
		return pullsNote(gtx, th, p.state.none())
	case len(rows) == 0:
		return pullsNote(gtx, th, i18n.T("pulls.pullsList.noMatch"))
	}
	now := gtx.Now
	if p.cursorAt(rows) < 0 {
		p.cursor = rows[0].Number
	}
	items := indexItems(rows, p.state)
	return th.ThinScrollArea(&p.rows).Layout(gtx, len(items), func(gtx C, i int) D {
		item := items[i]
		if item.count == 0 {
			return p.row(gtx, th, rows[item.row], now)
		}
		top := ui.Space(3)
		if i == 0 {
			top = ui.Space(2)
		}
		return pullsHeading(gtx, th, item.group.label(), item.count, top)
	})
}

// cursorAt is the cursor's row in rows, -1 when it is not among them.
func (p *pullsScreen) cursorAt(rows []backend.PRSummary) int {
	return position(rows, p.cursor)
}

// row is one pull request's line, filled while it is the one in view, or the
// one the keyboard moved the cursor to. What the line has no room for stands
// in its tooltip, beside the list where there is a beside.
func (p *pullsScreen) row(gtx C, th *ui.Theme, pr backend.PRSummary, now time.Time) D {
	click := p.rowClicks[pr.Number]
	if click == nil {
		click = new(ui.Clickable)
		p.rowClicks[pr.Number] = click
	}
	on := pr.Number == p.selected
	if p.keyed {
		on = pr.Number == p.cursor
	}
	checkout, _ := p.checkedOut(pr.HeadRefName)
	tip := th.TooltipCard(p.root, p.view.tip("row:"+strconv.Itoa(pr.Number)), func(gtx C) D { return rowTip(gtx, th, pr, checkoutName(checkout), now) })
	tip.Side = ui.SideRight
	if p.single {
		tip.Side = ui.SideBottom
	}
	return tip.Layout(gtx, func(gtx C) D {
		return pullsLine(gtx, th, click, on, func(gtx C, th *ui.Theme) D {
			return rowContent(gtx, th, pr, p.forge(), on)
		})
	})
}

// rowContent is the line: what the pull request needs as a glyph, its title
// and number.
func rowContent(gtx C, th *ui.Theme, pr backend.PRSummary, forge string, on bool) D {
	ic, fg, word := rowNeed(th, pr)
	// A merge still being worked out has no word: the group's name would say ready.
	if word == "" && (pr.MergeState != api.MergeUnknown || needOf(pr) != needNothing) {
		word = needOf(pr).group().label()
	}
	ink := th.Soft()
	if on {
		ink = th.Foreground
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(lineGlyph(th, ic, word, fg)),
		layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
		layout.Flexed(1, ui.Spanning(th.Text(ui.TextSM, pr.Title).Weight(font.Medium).In(ink).Truncated().Layout)),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, changeRef(forge, pr.Number)).Mono().In(th.Dim()).Layout),
	)
}

// rowNeed is what a pull request needs: the glyph its line draws, and the
// reason in words, "" for nothing to say.
func rowNeed(th *ui.Theme, pr backend.PRSummary) (ic *icons.Icon, fg color.NRGBA, reason string) {
	switch pr.State {
	case "MERGED":
		return icPullMerged, th.MutedForeground, ""
	case "CLOSED":
		return icPullX, th.MutedForeground, ""
	}
	need := needOf(pr)
	switch need {
	case needConflict, needRebase, needDiscussions, needPipeline, needUnblock:
		return icPullX, th.Destructive, mergeReason(need, pr.BaseRefName)
	case needPipelineEnd, needWait:
		return icPullDashed, th.MutedForeground, mergeReason(need, pr.BaseRefName)
	case needFix:
		return icPullX, th.Destructive, i18n.T("pulls.pullsList.checksFailed", i18n.Args{"count": pr.Checks.Failed})
	case needChanges:
		return icPullX, th.Destructive, i18n.T("pulls.pullsStats.changesRequested")
	case needChecks:
		_, text, _, _ := checksStat(th, pr.Checks)
		return icPullRunning, th.ToneWait, text
	case needReviewer:
		return icPullCheck2, th.ToneWait, i18n.T("pulls.pullsList.threadsResolved")
	case needReview:
		return icPullDashed, th.MutedForeground, i18n.T("pulls.pullsStats.reviewRequired")
	case needReady:
		return icPullDashed, th.MutedForeground, ""
	}
	if pr.MergeState == api.MergeUnknown {
		return icPullDashed, th.MutedForeground, ""
	}
	return icPullCheck, th.TonePass, ""
}

// mergeReason is a merge need in words; base is the branch a conflict is with.
func mergeReason(need pullNeed, base string) string {
	switch need {
	case needConflict:
		return i18n.T("pulls.mergeGate.conflicts", i18n.Args{"base": base})
	case needRebase:
		return i18n.T("pulls.pullsList.needsRebase")
	case needDiscussions:
		return i18n.T("pulls.pullsList.openDiscussions")
	case needPipeline:
		return i18n.T("pulls.pullsList.pipelineMustPass")
	case needPipelineEnd:
		return i18n.T("pulls.pullsList.pipelineRunning")
	case needWait:
		return i18n.T("pulls.pullsList.cantMergeYet")
	}
	return i18n.T("pulls.pullsList.mergeBlocked")
}

// rowTip is what a line has no room for: the whole title, the reason in its
// tone, branch, author and age, then where the branch is checked out, whether
// it is a fork's, the checks the reason leaves out and the approval.
func rowTip(gtx C, th *ui.Theme, pr backend.PRSummary, checkout string, now time.Time) D {
	on := th.On(th.Popover)
	lines := []layout.FlexChild{layout.Rigid(on.Text(ui.TextXS, pr.Title).Weight(font.Medium).Wrapped().Layout)}
	add := func(t ui.LabelStyle) {
		lines = append(lines, ui.VGap(1), layout.Rigid(t.Wrapped().Layout))
	}
	if _, fg, reason := rowNeed(on, pr); reason != "" {
		add(on.Text(ui.TextXS, reason).In(fg))
	}
	var meta []string
	for _, s := range []string{pr.HeadRefName, shownLogin(pr.Author), shortAge(pr.UpdatedAt, now)} {
		if s != "" {
			meta = append(meta, s)
		}
	}
	if len(meta) > 0 {
		add(on.Text(ui.TextXS, strings.Join(meta, " · ")).Muted())
	}
	var facts []string
	if checkout != "" {
		facts = append(facts, i18n.T("pulls.pullsList.checkedOutIn", i18n.Args{"name": checkout}))
	}
	if pr.IsCrossRepository {
		facts = append(facts, i18n.T("pulls.pullsList.fork"))
	}
	if need := needOf(pr); need != needFix && need != needChecks {
		if _, text, _, ok := checksStat(th, pr.Checks); ok {
			facts = append(facts, text)
		}
	}
	if pr.ReviewDecision == "APPROVED" {
		facts = append(facts, i18n.T("pulls.pullsStats.approved"))
	}
	if len(facts) > 0 {
		add(on.Text(ui.TextXS, strings.Join(facts, " · ")).Muted())
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

// checkoutName is the folder a PR's branch is checked out in, the name its
// block in the sidebar carries; "" when it is checked out nowhere.
func checkoutName(w backend.Worktree) string {
	if w.Path == "" {
		return ""
	}
	return filepath.Base(w.Path)
}

// waitsOnReviewer is a CHANGES_REQUESTED verdict whose every thread is
// resolved: GitHub keeps the verdict until the reviewer moves.
func waitsOnReviewer(pr backend.PRSummary) bool {
	return pr.ReviewDecision == "CHANGES_REQUESTED" && pr.Threads.Total > 0 && pr.Threads.Open == 0
}

// listSkeletonMaxRows bounds the skeleton under an unbounded height; no
// island is that tall.
const listSkeletonMaxRows = 60

// skeletonTitles are the lines' title widths, of the room they have.
var skeletonTitles = []float32{0.42, 0.32, 0.5, 0.38, 0.28, 0.46, 0.35}

// skeletonGroups are the lines of listSkeleton a group's heading stands on.
var skeletonGroups = []int{0, 2, 5, 8}

// listSkeleton is a list while it loads: as many lines as the island holds,
// under their groups' headings.
func listSkeleton(gtx C, th *ui.Theme) D {
	return skeletonRows.Layout(gtx, func(gtx C, i int) D {
		if slices.Contains(skeletonGroups, i) {
			top := ui.Space(3)
			if i == 0 {
				top = ui.Space(2)
			}
			return skeletonHeadingLine(gtx, th, top)
		}
		return skeletonIndexLine(gtx, th, skeletonTitles[i%len(skeletonTitles)])
	})
}
