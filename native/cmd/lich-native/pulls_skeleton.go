package main

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// skeletonHeading is titleRow: the title beside the actions Open in Session,
// Merge and ⋯ as blocks of their size.
func skeletonHeading(gtx C, th *ui.Theme, below layout.Widget) D {
	var session, merge, more ui.Clickable
	sessionB := th.Button(&session, i18n.T("pulls.pulls.openInSession"))
	sessionB.Icon, sessionB.Variant, sessionB.Size = icPullSession, ui.VariantSecondary, ui.SizeSM
	mergeB := th.Button(&merge, i18n.T("pulls.pullRequestView.merge"))
	mergeB.Icon, mergeB.Variant, mergeB.Size = icPullMerged, ui.VariantOutline, ui.SizeSM
	moreB := th.Button(&more, "")
	moreB.Icon, moreB.Variant, moreB.Size = icPullMore, ui.VariantGhost, ui.SizeIconSM
	actions := func(gtx C) D {
		return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2), Justify: ui.JustifyEnd}.Layout(gtx,
			ui.WrapItem(th.SkeletonShape(sessionB.Layout).Layout),
			ui.WrapItem(th.SkeletonShape(mergeB.Layout).Layout),
			ui.WrapItem(th.SkeletonShape(moreB.Layout).Layout),
		)
	}
	title := func(gtx C) D { return th.SkeletonText(ui.TextSM, ui.Space(64)).Layout(gtx) }
	return pullHead(gtx, title, actions, below)
}

// skeletonTabOrder is every tab a pull request can show, as tabsOf lists them.
var skeletonTabOrder = []pullsTab{tabOverview, tabConversation, tabCommits, tabFiles, tabChecks}

// skeletonTabs is tabStrip with every tab's label, known before the pull
// request is, and no counts.
func (v *pullView) skeletonTabs(gtx C, th *ui.Theme) D {
	var triggers []ui.TabsTrigger
	for _, t := range skeletonTabOrder {
		triggers = append(triggers, ui.TabsTrigger{Text: t.label()})
	}
	tabs := th.Tabs(&v.tabs, triggers...)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
	return tabs.Layout(gtx)
}

// skeletonOverview is overview: the description's prose filling its column
// beside the facts, stacked the same way on an island too narrow for both.
func skeletonOverview(gtx C, th *ui.Theme) D {
	prose := func(gtx C) D {
		size := gtx.Constraints.Max
		proseColumn(gtx, func(gtx C) D { return skeletonProse(gtx, th) })
		return D{Size: size}
	}
	facts := func(gtx C) D { return skeletonFacts(gtx, th) }
	if gtx.Constraints.Max.X < gtx.Dp(overviewSplitWidth) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: pullsPadX, Right: pullsPadX, Top: ui.Space(2)}.Layout(gtx, facts)
			}),
			layout.Flexed(1, prose),
		)
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, prose),
		ui.Gap(6),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: overviewTop, Right: pullsPadX}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(overviewFactsWidth), gtx.Dp(overviewFactsWidth)
				return facts(gtx)
			})
		}),
	)
}

// skeletonProseLines are a paragraph's ragged lines, as fractions of the
// reading width.
var skeletonProseLines = []float32{1, 0.96, 0.98, 0.93, 0.6}

// skeletonProse is the description's Markdown as paragraphs of body lines,
// a block gap apart, down to the bottom of the column.
func skeletonProse(gtx C, th *ui.Theme) D {
	full := gtx.Metric.PxToDp(gtx.Constraints.Max.X)
	line := unit.Dp(gtx.Metric.PxToDp(int(float32(gtx.Sp(markdown.BodySize)) * markdown.LineHeightScale)))
	bar := unit.Dp(gtx.Metric.PxToDp(gtx.Sp(markdown.BodySize)))
	var children []layout.FlexChild
	y, gap := 0, gtx.Dp(ui.Space(markdown.BlockGap))
	for y < gtx.Constraints.Max.Y {
		if len(children) > 0 {
			children = append(children, ui.VGap(markdown.BlockGap))
			y += gap
		}
		for _, w := range skeletonProseLines {
			children = append(children, layout.Rigid(th.SkeletonBar(full*unit.Dp(w), line, bar).Layout))
			y += gtx.Dp(line)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// skeletonFacts is facts' first lines.
func skeletonFacts(gtx C, th *ui.Theme) D {
	var children []layout.FlexChild
	for _, w := range []unit.Dp{ui.Space(35), ui.Space(27), ui.Space(40)} {
		children = append(children, layout.Rigid(th.SkeletonBar(w, factHeight, ui.Space(3)).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// skeletonTab is the open tab's content while the pull request loads.
func (v *pullView) skeletonTab(gtx C, th *ui.Theme) D {
	tab := tabOverview
	if i := v.tabs.Selected; i >= 0 && i < len(skeletonTabOrder) {
		tab = skeletonTabOrder[i]
	}
	switch tab {
	case tabConversation:
		return skeletonConversation(gtx, th)
	case tabCommits:
		return skeletonList(gtx, th)
	case tabFiles:
		return v.skeletonFiles(gtx, th)
	case tabChecks:
		return skeletonList(gtx, th)
	}
	return skeletonOverview(gtx, th)
}
