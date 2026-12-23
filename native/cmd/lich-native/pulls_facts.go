package main

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The facts' column at the island's right edge; an island narrower than
// factsSplitWidth puts the facts over the conversation.
var (
	factsWidth      = unit.Dp(260)
	factsSplitWidth = unit.Dp(760)
)

// besideFacts lays the conversation's column beside the facts, which stand
// still while it scrolls; on a narrow island over holds the facts for the
// column to put at its top.
func besideFacts(gtx C, facts layout.Widget, column func(gtx C, over layout.Widget) D) D {
	if gtx.Constraints.Max.X < gtx.Dp(factsSplitWidth) {
		return column(gtx, func(gtx C) D {
			return layout.Inset{Left: pullsPadX, Right: pullsPadX, Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, facts)
		})
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, ui.Spanning(func(gtx C) D { return column(gtx, nil) })),
		ui.Gap(6),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: talkTop, Right: pullsPadX}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(factsWidth), gtx.Dp(factsWidth)
				return facts(gtx)
			})
		}),
	)
}

// factHeight is a fact's line, closer than a list's: the facts are one block.
var factHeight = unit.Dp(26)

// factLine is one fact: a glyph, what it says, and a muted note. click nil is
// a fact that leads nowhere.
func factLine(gtx C, th *ui.Theme, click *ui.Clickable, ic *icons.Icon, fg color.NRGBA, text, note string) D {
	content := func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		label := th.Text(ui.TextXS, text).In(th.Soft())
		children := []layout.FlexChild{
			layout.Rigid(inNodeColumn(func(gtx C) D { return pullGlyph(gtx, th, ic, ui.Space(3.5), fg) })),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
		}
		if note == "" {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(children, layout.Flexed(1, ui.Spanning(label.Layout)))...)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(children,
			layout.Rigid(label.Layout),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
			layout.Flexed(1, ui.Spanning(th.Text(ui.TextXS, note).Muted().Layout)),
		)...)
	}
	if click != nil {
		return th.NavRow(gtx, click, false, factHeight, 0, content)
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(factHeight))
	return layout.W.Layout(gtx, func(gtx C) D { return content(gtx, th) })
}

// facts is what the pull request is: its branches, whether it merges, its
// checks and reviewers, then the sessions and the checkout its branch has
// here. What it does not have is left out.
func (v *pullView) facts(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	if v.checksFact.Clicked(gtx) {
		v.showTab(d, tabChecks)
	}
	lines := []layout.Widget{func(gtx C) D { return v.branchesFact(gtx, th, p, d) }}
	if ic, text, fg, ok := mergeableStat(th, d); ok {
		lines = append(lines, func(gtx C) D {
			if conflictsWithBase(d) && v.forge != api.ForgeGitLab {
				return v.conflictsFact(gtx, th, p, d)
			}
			return factLine(gtx, th, nil, ic, fg, text, "")
		})
	}
	if ic, text, fg, ok := checksStat(th, d.Checks); ok {
		lines = append(lines, func(gtx C) D { return factLine(gtx, th, &v.checksFact, ic, fg, text, "") })
	}
	lines = append(lines, v.reviewerLines(th, p, d)...)
	lines = append(lines, p.hereLines(th, d.HeadRefName)...)
	children := make([]layout.FlexChild, len(lines))
	for i, w := range lines {
		children[i] = layout.Rigid(w)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// hereLines are the sessions and the checkout branch has here, set off from
// what GitHub says; none while no checkout holds it.
func (p *pullsScreen) hereLines(th *ui.Theme, branch string) []layout.Widget {
	wt, ok := p.checkedOut(branch)
	if !ok {
		return nil
	}
	lines := []layout.Widget{layout.Spacer{Height: ui.Space(3)}.Layout}
	for _, id := range p.sessionsIn(p.project.ID, wt.Path) {
		lines = append(lines, func(gtx C) D {
			return factLine(gtx, th, nil, icPullSession, th.MutedForeground, p.sessionLabel(id), "")
		})
	}
	return append(lines, func(gtx C) D { return factLine(gtx, th, nil, icCheckout, th.MutedForeground, checkoutName(wt), "") })
}

// shownLogin drops the "app/" gh puts before a bot's login on a pull request,
// which its comments do not carry.
func shownLogin(login string) string { return strings.TrimPrefix(login, "app/") }

// branchesFact is the head and base under the state's glyph; who opened the
// pull request is in its tooltip.
func (v *pullView) branchesFact(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	ic, fg, word := stateStat(th, d)
	note := ""
	if d.IsDraft && d.State == "OPEN" {
		note = word
	}
	by := i18n.T("pulls.pullsOverview.openedBy", i18n.Args{"author": shownLogin(d.Author)})
	return v.withTip(gtx, th, p, "branches", by, func(gtx C) D {
		return factLine(gtx, th, nil, ic, fg, d.HeadRefName+" → "+d.BaseRefName, note)
	})
}

// reviewerLines is a line per reviewer, what each said beside the name. A
// review the base asks for and nobody was named for is a line of its own.
func (v *pullView) reviewerLines(th *ui.Theme, p *pullsScreen, d backend.PRDetail) []layout.Widget {
	if len(d.Reviewers) == 0 {
		if d.ReviewDecision != "REVIEW_REQUIRED" || d.State != "OPEN" {
			return nil
		}
		return []layout.Widget{func(gtx C) D {
			return factLine(gtx, th, nil, icPullDashed, th.MutedForeground, i18n.T("pulls.pullsStats.reviewRequired"), "")
		}}
	}
	open, total := 0, 0
	if asked := slices.IndexFunc(d.Reviewers, asksForChanges); asked >= 0 && !slices.ContainsFunc(d.Reviewers[asked+1:], asksForChanges) {
		// The threads do not say whose verdict they hold, so only one that
		// stands alone is told by them.
		open, total = threadTally(p.store.conversation(p.project.Path, d.Number).val)
	}
	var lines []layout.Widget
	for _, r := range d.Reviewers {
		ic, fg, note := reviewerState(th, r, open, total)
		lines = append(lines, func(gtx C) D { return factLine(gtx, th, nil, ic, fg, r.Login, note) })
	}
	return lines
}

func asksForChanges(r backend.PRReviewer) bool { return r.State == "CHANGES_REQUESTED" }

// reviewerState is a reviewer's verdict: its glyph and what it says. Asked
// changes are told by their threads, open of total, when there are any:
// GitHub keeps the verdict until the reviewer moves.
func reviewerState(th *ui.Theme, r backend.PRReviewer, open, total int) (*icons.Icon, color.NRGBA, string) {
	verdict, _ := reviewVerdict(r.State)
	switch {
	case r.State == "APPROVED":
		return icPullCheck, th.TonePass, verdict
	case asksForChanges(r) && total > 0 && open == 0:
		return icPullCheck2, th.ToneWait, i18n.T("pulls.pullsOverview.threadsResolved")
	case asksForChanges(r) && total > 0:
		return icPullX, th.Destructive, i18n.T("pulls.pullsOverview.threadsOpen", i18n.Args{"open": open, "total": total})
	case asksForChanges(r):
		return icPullX, th.Destructive, verdict
	case r.State == "":
		verdict = i18n.T("pulls.verdict.requested")
	}
	if r.IsTeam {
		return icPullTeam, th.MutedForeground, verdict
	}
	return icPullDashed, th.MutedForeground, verdict
}

// stateStat is the pull request's state as a glyph and the word for it.
func stateStat(th *ui.Theme, d backend.PRDetail) (*icons.Icon, color.NRGBA, string) {
	switch {
	case d.State == "MERGED":
		return icPullMerged, th.MutedForeground, i18n.T("pulls.pullsStats.merged")
	case d.State == "CLOSED":
		return icPullX, th.MutedForeground, i18n.T("pulls.pullsStats.closed")
	case d.IsDraft:
		// muted as in the list: amber is a verdict waiting on its reviewer
		return icPullDashed, th.MutedForeground, i18n.T("pulls.pullsStats.draft")
	}
	return icPullRequests, th.TonePass, i18n.T("pulls.pullsStats.open")
}

// reviewVerdict is what a review state says its author did, ok false for a
// state GitHub has but this window has no words for.
func reviewVerdict(state string) (text string, ok bool) {
	switch state {
	case "APPROVED":
		return i18n.T("pulls.verdict.approved"), true
	case "CHANGES_REQUESTED":
		return i18n.T("pulls.verdict.changesRequested"), true
	case "COMMENTED":
		return i18n.T("pulls.verdict.commented"), true
	case "DISMISSED":
		return i18n.T("pulls.verdict.dismissed"), true
	}
	return "", false
}
