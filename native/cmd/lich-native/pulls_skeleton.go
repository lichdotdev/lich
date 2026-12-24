package main

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// skeletonHeading is titleRow: the title beside the actions Open in Session,
// Merge, and ⋯, as blocks of their size.
func skeletonHeading(gtx C, th *ui.Theme, island int) D {
	var session, merge, more ui.Clickable
	sessionB := th.Button(&session, i18n.T("pulls.pulls.openInSession"))
	sessionB.Icon, sessionB.Variant, sessionB.Size = icPullSession, ui.VariantSecondary, ui.SizeSM
	mergeB := th.Button(&merge, i18n.T("pulls.pullRequestView.merge"))
	mergeB.Icon, mergeB.Variant, mergeB.Size = icPullMerged, ui.VariantSecondary, ui.SizeSM
	moreB := th.Button(&more, "")
	moreB.Icon, moreB.Variant, moreB.Size = icPullMore, ui.VariantGhost, ui.SizeIconSM
	actions := func(gtx C) D {
		return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2), Justify: ui.JustifyEnd}.Layout(gtx,
			ui.WrapItem(th.SkeletonShape(sessionB.Layout).Layout),
			ui.WrapItem(th.SkeletonShape(mergeB.Layout).Layout),
		)
	}
	title := func(gtx C) D { return th.SkeletonText(ui.TextSM, ui.Space(64)).Layout(gtx) }
	return pullHead(gtx, island, title, actions, th.SkeletonShape(moreB.Layout).Layout)
}

// skeletonTabOrder is every tab a pull request can show, as tabsOf lists them.
var skeletonTabOrder = []pullsTab{tabConversation, tabCommits, tabFiles, tabChecks}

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

// skeletonConversationTab is conversationTab: the messages' shapes beside the
// facts, stacked the same way on an island too narrow for both.
func skeletonConversationTab(gtx C, th *ui.Theme, split unit.Dp, here []layout.Widget) D {
	facts := func(gtx C) D { return skeletonFacts(gtx, th, here) }
	return besideFacts(gtx, split, facts, func(gtx C, over layout.Widget) D {
		rows := func(gtx C) D { return skeletonConversation(gtx, th) }
		if over == nil {
			return rows(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(over), layout.Flexed(1, rows))
	})
}

// skeletonProseLines are a paragraph's ragged lines, as fractions of the
// reading width.
var skeletonProseLines = []float32{1, 0.96, 0.98, 0.93, 0.6}

// skeletonFacts is facts' first lines over here, the ones already known.
func skeletonFacts(gtx C, th *ui.Theme, here []layout.Widget) D {
	var children []layout.FlexChild
	for _, w := range []unit.Dp{ui.Space(35), ui.Space(27), ui.Space(40)} {
		children = append(children, layout.Rigid(th.SkeletonBar(w, factHeight, ui.Space(3)).Layout))
	}
	for _, line := range here {
		children = append(children, layout.Rigid(line))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// skeletonTab is the open tab's content while the pull request loads.
func (v *pullView) skeletonTab(gtx C, th *ui.Theme, p *pullsScreen) D {
	tab := tabConversation
	if i := v.tabs.Selected; i >= 0 && i < len(skeletonTabOrder) {
		tab = skeletonTabOrder[i]
	}
	switch tab {
	case tabCommits:
		return skeletonList(gtx, th)
	case tabFiles:
		return v.skeletonFiles(gtx, th)
	case tabChecks:
		return skeletonList(gtx, th)
	}
	return skeletonConversationTab(gtx, th, p.factsSplit(), p.hereLines(th, p.knownHead()))
}
