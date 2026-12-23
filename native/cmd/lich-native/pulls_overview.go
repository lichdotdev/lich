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

// The Overview's columns: the description held to a reading width, the facts
// at the right edge; an island narrower than overviewSplitWidth puts the
// facts over the description.
var (
	overviewProseWidth = unit.Dp(748)
	overviewFactsWidth = unit.Dp(260)
	overviewSplitWidth = unit.Dp(760)
	// overviewTop is the room between the head and the panel's content.
	overviewTop = ui.Space(2)
	// editorTop and editorEdge set the description's box out by the room it
	// keeps around its text, which stays where the prose was.
	editorTop  = ui.Space(1.5)
	editorEdge = pullsRowEdge
	// previewInset is the preview toggle's room in the box's corner.
	previewInset = ui.Space(1.5)
)

// overview is the description beside the pull request's facts.
func (v *pullView) overview(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	facts := func(gtx C) D { return v.facts(gtx, th, p, d) }
	if gtx.Constraints.Max.X < gtx.Dp(overviewSplitWidth) {
		// Under the facts, the editor is as tall as the panel.
		height := gtx.Constraints.Max.Y
		return v.panelList(gtx, th, []layout.Widget{
			func(gtx C) D {
				return layout.Inset{Left: pullsPadX, Right: pullsPadX, Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, facts)
			},
			func(gtx C) D { return v.description(gtx, th, p, d, act, height) },
		})
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, ui.Spanning(func(gtx C) D {
			if v.edit.editing(d) && !v.edit.previewing {
				return v.description(gtx, th, p, d, act, gtx.Constraints.Max.Y)
			}
			return v.panelList(gtx, th, []layout.Widget{func(gtx C) D { return v.description(gtx, th, p, d, act, 0) }})
		})),
		ui.Gap(6),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: overviewTop, Right: pullsPadX}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(overviewFactsWidth), gtx.Dp(overviewFactsWidth)
				return facts(gtx)
			})
		}),
	)
}

// description is the pull request's Markdown, or while it is edited the box
// holding it, height tall, with the toggle that previews it in the corner.
func (v *pullView) description(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction, height int) D {
	s := &v.edit
	if !s.editing(d) {
		return proseColumn(gtx, func(gtx C) D { return v.prose(gtx, th, d.URL, d.Body, act) })
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(overviewProseWidth+2*pullsPadX-editorEdge))
	return layout.Stack{Alignment: layout.NE}.Layout(gtx,
		layout.Stacked(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if s.previewing {
				return proseColumn(gtx, func(gtx C) D { return v.prose(gtx, th, d.URL, s.body.Text(), act) })
			}
			return layout.Inset{Left: editorEdge, Top: editorTop, Bottom: pullsPadX}.Layout(gtx, func(gtx C) D {
				return v.descriptionEditor(gtx, th, d, act, max(height-gtx.Dp(editorTop+pullsPadX), 0))
			})
		}),
		layout.Stacked(func(gtx C) D {
			return layout.Inset{Top: editorTop + previewInset, Right: previewInset}.Layout(gtx, func(gtx C) D { return v.previewToggle(gtx, th, p) })
		}),
	)
}

func (v *pullView) prose(gtx C, th *ui.Theme, url, body string, act *pullsAction) D {
	body = strings.TrimSpace(body)
	if body == "" {
		return th.Text(ui.TextSM, i18n.T("pulls.pullsOverview.noDescription")).Muted().Layout(gtx)
	}
	return v.md.Layout(gtx, th, "body:"+url, body, act.open)
}

// proseColumn is the description's column: the reading width, inset as the
// lists' rows.
func proseColumn(gtx C, w layout.Widget) D {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(overviewProseWidth+2*pullsPadX))
	return layout.Inset{Left: pullsPadX, Right: pullsPadX, Top: overviewTop, Bottom: ui.Space(6)}.Layout(gtx, w)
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
	lines = append(lines, v.reviewerLines(gtx, th, p, d)...)
	if wt, ok := p.checkedOut(d.HeadRefName); ok {
		lines = append(lines, layout.Spacer{Height: ui.Space(3)}.Layout)
		for _, id := range p.sessionsIn(p.project.ID, wt.Path) {
			lines = append(lines, func(gtx C) D {
				return factLine(gtx, th, nil, icPullSession, th.MutedForeground, p.sessionLabel(id), "")
			})
		}
		lines = append(lines, func(gtx C) D { return factLine(gtx, th, nil, icCheckout, th.MutedForeground, checkoutName(wt), "") })
	}
	children := make([]layout.FlexChild, len(lines))
	for i, w := range lines {
		children[i] = layout.Rigid(w)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// branchesFact is the head and base under the state's glyph; who opened the
// pull request is in its tooltip.
func (v *pullView) branchesFact(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	ic, fg, word := stateStat(th, d)
	note := ""
	if d.IsDraft && d.State == "OPEN" {
		note = word
	}
	by := i18n.T("pulls.pullsOverview.openedBy", i18n.Args{"author": d.Author})
	return v.withTip(gtx, th, p, "branches", by, func(gtx C) D {
		return factLine(gtx, th, nil, ic, fg, d.HeadRefName+" → "+d.BaseRefName, note)
	})
}

// reviewerLines is a line per reviewer, what each said beside the name, which
// opens the conversation. A review the base asks for and nobody was named for
// is a line of its own.
func (v *pullView) reviewerLines(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) []layout.Widget {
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
		click := clickableOf(v.reviewerFacts, r.Login)
		if click.Clicked(gtx) {
			v.showTab(d, tabConversation)
		}
		ic, fg, note := reviewerState(th, r, open, total)
		if v.forge == api.ForgeGitLab {
			click = nil
		}
		lines = append(lines, func(gtx C) D { return factLine(gtx, th, click, ic, fg, r.Login, note) })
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
