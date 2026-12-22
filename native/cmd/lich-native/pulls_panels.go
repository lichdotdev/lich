package main

import (
	"io"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// actions is the header's buttons, left to right: what the pull request's
// state asks for (the hand-off a failing or conflicting one offers, Send open
// threads, Submit review while one is written) and the session, secondary,
// then Merge, outlined, and ⋯. While the title and description are edited they are Cancel and Save.
func (v *pullView) actions(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	if v.edit.editing(d) {
		return v.editActions(gtx, th)
	}
	busy := v.busyNow()
	blocked := ""
	if d.IsCrossRepository && !d.MaintainerCanModify {
		blocked = i18n.T(forgeKey(p.forge(), "pulls.pulls.forkBlocked", "pulls.pulls.forkBlockedGitLab"))
	}
	if v.session.Clicked(gtx) && blocked == "" {
		act.session = &d
	}
	reviewBlocked := mergeReasonForReview(d)
	var items []ui.WrapChild
	if handoff := v.handoffButton(gtx, th, p, d, busy, blocked, act); handoff != nil {
		items = append(items, ui.WrapItem(handoff))
	}
	if threads := v.sendOpenThreads(gtx, th, p, d, busy, act); threads != nil {
		items = append(items, ui.WrapItem(threads))
	}
	if len(v.pendingOf(d.URL).snapshot()) > 0 {
		items = append(items, ui.WrapItem(func(gtx C) D { return v.reviewButton(gtx, th, p, d, reviewBlocked) }))
	}
	items = append(items,
		ui.WrapItem(func(gtx C) D { return v.sessionButton(gtx, th, p, d, busy, blocked) }),
		ui.WrapItem(func(gtx C) D { return v.mergeButton(gtx, th, p, d, busy, act) }),
		ui.WrapItem(func(gtx C) D { return v.moreButton(gtx, th, p, d, busy, reviewBlocked, act) }),
	)
	return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2), Justify: ui.JustifyEnd}.Layout(gtx, items...)
}

// moreButton is ⋯: Approve while no review is being written on somebody
// else's pull request (never on a GitLab merge request), the link and the
// description to copy, Refresh and Open on GitHub.
func (v *pullView) moreButton(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, busy, reviewBlocked string, act *pullsAction) D {
	var entries []ui.MenuEntry
	if len(v.pendingOf(d.URL).snapshot()) == 0 && !v.ownPR(p, d) && v.forge != api.ForgeGitLab {
		label := i18n.T("pulls.pullRequestView.approve")
		switch {
		case busy == "approve":
			label = i18n.T("pulls.pullRequestView.approving")
		case d.ReviewDecision == "APPROVED":
			label = i18n.T("pulls.pullRequestView.approved")
		}
		entries = append(entries, ui.MenuEntry{Label: label, Icon: icPullCheck,
			Disabled: busy != "" || reviewBlocked != "" || d.ReviewDecision == "APPROVED",
			OnClick:  func() { act.approve = true }})
	}
	url := d.URL
	var copied string
	entries = append(entries,
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("pulls.pullsOverview.copyLink"), Icon: icPRLinked, OnClick: func() { copied = url }},
		ui.MenuEntry{Label: i18n.T("pulls.pullsOverview.copyMarkdown"), Icon: icMenuCopy, Disabled: strings.TrimSpace(d.Body) == "", OnClick: func() { copied = d.Body }},
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("pulls.pullRequestView.refresh"), Icon: icPullRefresh, OnClick: func() { act.refresh = true }},
		ui.MenuEntry{Label: i18n.T(forgeKey(v.forge, "pulls.pullsEmptyState.openOnGitHub", "pulls.pullsEmptyState.openOnGitLab")), Icon: icPullOut, OnClick: func() { act.external = url }},
	)
	b := th.Button(&v.moreClick, "")
	b.Icon, b.Variant, b.Size = icPullMore, ui.VariantGhost, ui.SizeIconSM
	dims := v.withTip(gtx, th, p, "more", i18n.T("pulls.pullsNav.more"), func(gtx C) D {
		return th.DropdownMenu(p.root, &v.moreMenu, entries).Layout(gtx, b.Layout)
	})
	if copied != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(copied))})
	}
	return dims
}

// handoffButton is Resolve conflicts or Fix checks, handing the pull request
// to its session; nil when nothing is wrong with it.
func (v *pullView) handoffButton(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, busy, blocked string, act *pullsAction) layout.Widget {
	var conflicts []string
	if conflictsWithBase(d) {
		conflicts = p.store.conflictFiles(p.project.Path, &d).val
	}
	label, req, ok := pullHandoff(d, conflicts, v.forge)
	if !ok {
		return nil
	}
	disabled := blocked != "" || busy != ""
	if v.handoff.Clicked(gtx) && !disabled {
		act.session, act.handoff = &d, &req
	}
	return func(gtx C) D {
		b := th.Button(&v.handoff, label)
		b.Icon, b.Variant, b.Size, b.Disabled = icPullWrench, ui.VariantSecondary, ui.SizeSM, disabled
		return v.withTip(gtx, th, p, "handoff", blocked, b.Layout)
	}
}

// sessionButton is Open in Session, or Go to session when a session already
// sits in the branch's checkout.
func (v *pullView) sessionButton(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, busy, blocked string) D {
	label := i18n.T("pulls.pulls.openInSession")
	if id, _ := p.reviewSession(d); id != "" {
		label = i18n.T("pulls.pulls.goToSession")
	}
	if busy == "session" {
		label = i18n.T("pulls.pullRequestView.opening")
	}
	b := th.Button(&v.session, label)
	b.Icon, b.Variant, b.Size, b.Disabled = icPullSession, ui.VariantSecondary, ui.SizeSM, blocked != "" || busy != ""
	return p.tour.Anchor(gtx, tourPullsSession, func(gtx C) D { return v.withTip(gtx, th, p, "session", blocked, b.Layout) })
}

// mergeReasonForReview is why a review cannot be left: only a pull request
// that is over refuses one, so a draft or a conflict still takes it.
func mergeReasonForReview(d backend.PRDetail) string {
	switch d.State {
	case "OPEN":
		return ""
	case "MERGED":
		return i18n.T("pulls.mergeGate.merged")
	}
	return i18n.T("pulls.mergeGate.closed")
}

// withTip wraps w in a tooltip saying text, w alone for none.
func (v *pullView) withTip(gtx C, th *ui.Theme, p *pullsScreen, key, text string, w layout.Widget) D {
	if text == "" {
		return w(gtx)
	}
	return th.Tooltip(p.root, v.tip(key), text).Layout(gtx, w)
}

// mergeButton is the Merge menu: the methods the base's rules allow, every
// one a bypass or none, enabled past a block only where a bypass is offered.
// On a pull request that is over it only says how it ended.
func (v *pullView) mergeButton(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, busy string, act *pullsAction) D {
	if d.State != "OPEN" {
		over := th.Button(&v.mergeClick, i18n.T("pulls.pullsStats.merged"))
		over.Icon, over.Variant, over.Size, over.Disabled = icPullMerged, ui.VariantGhost, ui.SizeSM, true
		if d.State == "CLOSED" {
			over.Icon, over.Text = icPullX, i18n.T("pulls.pullsStats.closed")
		}
		return over.Layout(gtx)
	}
	rules := p.store.branchRules(p.project.Path, d.BaseRefName)
	bypass := canAdminOverride(d, rules)
	blocked := mergeBlockedReason(d, v.forge) != "" && !bypass
	var entries []ui.MenuEntry
	for _, m := range allowedMergeMethods(rules) {
		label := mergeMethodLabel(m)
		if bypass {
			label = i18n.T("pulls.pullRequestView.methodBypass", i18n.Args{"method": label})
		}
		entries = append(entries, ui.MenuEntry{Label: label, OnClick: func() { act.merge, act.admin = m, bypass }})
	}
	entries = append(entries, v.editEntries(allowedMergeMethods(rules), bypass, d)...)
	label := i18n.T("pulls.pullRequestView.merge")
	if busy == "merge" {
		label = i18n.T("pulls.pullRequestView.merging")
	}
	b := th.Button(&v.mergeClick, label)
	b.Icon, b.Variant, b.Size, b.Disabled = icPullMerged, ui.VariantOutline, ui.SizeSM, blocked || busy != ""
	if b.Disabled {
		return v.withTip(gtx, th, p, "merge", mergeHint(d, rules, v.forge), b.Layout)
	}
	menu := th.DropdownMenu(p.root, &v.mergeMenu, entries)
	return v.withTip(gtx, th, p, "merge", mergeHint(d, rules, v.forge), func(gtx C) D { return menu.Layout(gtx, b.Layout) })
}

// conflictsPanelWidth and conflictsPanelHeight bound the conflicting files'
// panel; a longer list scrolls inside it.
const (
	conflictsPanelWidth  = unit.Dp(520)
	conflictsPanelHeight = unit.Dp(260)
)

// conflictsFact is the "Conflicts with" fact: once the files are known it
// counts them and opens a panel naming them, and until then its tooltip says
// why not.
func (v *pullView) conflictsFact(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	text := i18n.T("pulls.pullsStats.conflictsWith", i18n.Args{"base": d.BaseRefName})
	read := p.store.conflictFiles(p.project.Path, &d)
	if hint := conflictsHint(read); hint != "" {
		return v.withTip(gtx, th, p, "conflicts", hint, func(gtx C) D {
			return factLine(gtx, th, nil, icPullX, th.Destructive, text, "")
		})
	}
	files := read.val
	pop := th.DropdownPanel(p.root, &v.conflictsPanel, conflictsPanelWidth, func(gtx C, th *ui.Theme) D {
		return v.conflictsList(gtx, th, files)
	})
	count := i18n.T("pulls.pullsStats.conflictFiles", i18n.Args{"count": len(files)})
	return pop.Layout(gtx, func(gtx C) D { return factLine(gtx, th, nil, icPullX, th.Destructive, text, count) })
}

// conflictsHint is why the conflicting files cannot be listed yet, empty
// once they can.
func conflictsHint(read pullsRead[[]string]) string {
	switch {
	case !read.loaded:
		return i18n.T("pulls.pullsConflicts.loading")
	case read.err != "":
		return i18n.T("pulls.pullsConflicts.failed", i18n.Args{"error": read.err})
	case len(read.val) == 0:
		return i18n.T("pulls.pullsConflicts.stale")
	}
	return ""
}

// conflictsList is the panel's content: a row per file.
func (v *pullView) conflictsList(gtx C, th *ui.Theme, files []string) D {
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(conflictsPanelHeight))
	return th.ScrollArea(&v.conflictsRows).Layout(gtx, len(files), func(gtx C, i int) D { return conflictRow(gtx, th, files[i]) })
}

// conflictRow is one conflicting file: its name, then its directory dimmed,
// the directory cut first when the row runs out of room.
func conflictRow(gtx C, th *ui.Theme, file string) D {
	dir, base := splitPath(file)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Text(ui.TextXS, base).Mono().Weight(font.Medium).Truncated().Layout(gtx) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D { return th.Text(ui.TextXS, dir).Mono().Muted().Truncated().Layout(gtx) }),
		)
	})
}

func (v *pullView) panelLayout(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	v.panelScroll(d)
	var rows []layout.Widget
	switch v.openTab(d) {
	case tabFiles:
		return v.filesTab(gtx, th, p, d, act)
	case tabConversation:
		if read := p.store.conversation(p.project.Path, d.Number); read.val == nil && read.err == "" {
			return skeletonConversation(gtx, th)
		}
		rows = v.conversationRows(gtx, th, p, d, act)
	case tabCommits:
		rows = v.commitRows(gtx, th, d)
	case tabChecks:
		return v.checksTab(gtx, th, p, d, act)
	default:
		return v.overview(gtx, th, p, d, act)
	}
	return v.panelList(gtx, th, rows)
}

// panelScroll opens the panel at its top when the tab or the pull request
// changes: the tabs share one list, so it would keep the last one's place.
func (v *pullView) panelScroll(d backend.PRDetail) {
	at := panelAt{url: d.URL, tab: v.openTab(d)}
	if at != v.panelAt {
		v.panel.Position, v.panelAt = layout.Position{}, at
		v.log.close()
	}
}

func (v *pullView) panelList(gtx C, th *ui.Theme, rows []layout.Widget) D {
	list := th.ScrollArea(&v.panel)
	// The bar overlays the rows so their hover keeps the same edge on both sides.
	list.AnchorStrategy = material.Overlay
	return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return list.Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
	})
}

func boolOf(m map[string]*ui.Bool, id string) *ui.Bool {
	b, ok := m[id]
	if !ok {
		b = new(ui.Bool)
		m[id] = b
	}
	return b
}
