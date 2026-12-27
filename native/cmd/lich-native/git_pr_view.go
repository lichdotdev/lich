package main

// The new pull request's header button and the panel hanging from it.

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	gitPRWidth     = unit.Dp(440)
	gitPRBaseWidth = unit.Dp(220)
	// gitPRFilterAt is how many bases bring up the field that narrows them.
	gitPRFilterAt = 8
)

var (
	gitPRBodyHeight = unit.Dp(204)
	gitPRBaseHeight = unit.Dp(240)
)

// prControl is the header's end: the way to open a pull request of the branch,
// or its number.
func (g *gitPanel) prControl(gtx C, th *ui.Theme, in gitPanelInput) D {
	p := &g.pr
	key := gitPRKey{in.path, in.cur.Branch}
	p.follow(key)
	d := p.draft(key)
	g.settlePR(key, d)
	create, number := gitPRWants(in.cur, in.base, in.branchPR, in.prRead)
	if isOpenPR(in.branchPR) {
		p.panel.Close()
	}
	forge := in.forge
	create = create && forge != ""
	for p.create.Clicked(gtx) {
		p.panel.OpenFromKeys()
	}
	for p.number.Clicked(gtx) {
		g.openPR(in)
	}
	var kids []layout.FlexChild
	if create || p.panel.Opened() {
		kids = append(kids, layout.Rigid(func(gtx C) D {
			width := min(gitPRWidth, gtx.Metric.PxToDp(g.width)-2*gtx.Metric.PxToDp(gtx.Dp(gutter)))
			pop := th.DropdownPanel(g.root, &p.panel, width, func(gtx C, th *ui.Theme) D { return g.prForm(gtx, th, in, d) })
			pop.AlignEnd = true
			return pop.Rounded(ui.RadiusIsland).Layout(gtx, func(gtx C) D {
				if !create {
					return D{}
				}
				b := th.Button(&p.create, i18n.T(forgeKey(forge, "git.pr.create", "git.pr.createGitLab")))
				b.Icon = icPROpen
				if in.cur.Files > 0 {
					// Commit is the view's filled button while there is something to commit.
					b.Variant = ui.VariantOutline
				}
				return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D { return fittedButton(gtx, th, g.root, &p.createTip, b, "") })
			})
		}))
	}
	if !p.panel.Opened() {
		d.shut()
	}
	if number && forge != "" {
		kids = append(kids, layout.Rigid(func(gtx C) D { return g.prNumber(gtx, th, in) }))
	}
	if len(kids) == 0 {
		return D{}
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
}

// openPR opens the branch's pull request where a card's goes.
func (g *gitPanel) openPR(in gitPanelInput) {
	if g.showPR == nil || in.branchPR == nil {
		return
	}
	number, url := in.branchPR.Number, ""
	if in.here != nil {
		number, url = prTarget(in.branchPR, in.here.shown, in.here.path)
	}
	g.showPR(number, url)
}

// prNumber is the branch's pull request by its state's glyph and number.
func (g *gitPanel) prNumber(gtx C, th *ui.Theme, in gitPanelInput) D {
	p := &g.pr
	l := prLookOf(th, in.branchPR, in.forge)
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return th.Tooltip(g.root, &p.tip, in.branchPR.Title).Layout(gtx, func(gtx C) D {
			return p.number.Layout(gtx, func(gtx C) D {
				return layout.Background{}.Layout(gtx,
					func(gtx C) D {
						if p.number.Hovered() {
							ui.Fill(gtx, th.Accent, ui.RadiusLG)
						}
						return D{Size: gtx.Constraints.Min}
					},
					func(gtx C) D {
						gtx.Constraints.Min = image.Pt(0, gtx.Dp(ui.Space(7)))
						return layout.Center.Layout(gtx, func(gtx C) D {
							gtx.Constraints.Min = image.Point{}
							return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return l.glyph.Layout(gtx, ui.Space(3.5), th.Ink(l.tone)) }),
									ui.Gap(1.5),
									layout.Rigid(th.Text(ui.TextXS, l.number).Weight(font.Medium).In(th.Ink(l.tone)).Layout),
								)
							})
						})
					})
			})
		})
	})
}

// prForm is the panel: the base, the title, the description, then the sparkle,
// Draft and Create.
func (g *gitPanel) prForm(gtx C, th *ui.Theme, in gitPanelInput, d *gitPRDraft) D {
	g.loadPRForm(in.path, in.cur.Head, d)
	st := g.prClicks(gtx, in, d)
	if !d.focused {
		d.focused = true
		gtx.Execute(key.FocusCmd{Tag: &d.title})
	}
	v := st.view
	label := func(key string) layout.Widget {
		return th.Text(ui.TextXS, i18n.T(key)).Muted().Weight(font.Medium).Layout
	}
	gtx.Constraints.Min.Y = 0
	return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return g.prHeading(gtx, th, in.forge, d, v) }),
			ui.VGap(4),
			layout.Rigid(label("git.pr.titleField")),
			ui.VGap(1.5),
			layout.Rigid(func(gtx C) D { return prField(gtx, th, &d.title, &d.titleHistory, v, 0) }),
			ui.VGap(3),
			layout.Rigid(label("git.pr.description")),
			ui.VGap(1.5),
			layout.Rigid(func(gtx C) D { return prField(gtx, th, &d.body, &d.bodyHistory, v, gitPRBodyHeight) }),
			layout.Rigid(func(gtx C) D { return prNote(gtx, th, v, st.blocked) }),
			ui.VGap(3),
			layout.Rigid(func(gtx C) D { return g.prFoot(gtx, th, d, st) }),
		)
	})
}

// prState is what the panel draws after the frame's clicks: why the branch
// cannot be opened as it stands, why Create cannot run, and whether the
// session's provider can write.
type prState struct {
	view         gitPRView
	blocked, why string
	ready, can   bool
}

// prClicks starts what Create or the sparkle asked for.
func (g *gitPanel) prClicks(gtx C, in gitPanelInput, d *gitPRDraft) prState {
	v := d.view()
	st := prState{blocked: gitPRBlocked(in.cur, v), can: gitPRCanWrite(in)}
	st.why = st.blocked
	title := strings.TrimSpace(d.title.Text())
	if st.why == "" && title == "" {
		st.why = i18n.T("git.pr.writeTitle")
	}
	st.ready = st.why == "" && v.loaded && !v.writing && !v.creating
	for d.submit.Clicked(gtx) {
		if st.ready {
			g.submitPR(d, backend.NewPullRequestOptions{Path: in.path, Branch: in.cur.Branch, Base: v.form.Base,
				Title: title, Body: d.body.Text(), Draft: d.draft.Value})
		}
	}
	for d.sparkle.Click.Clicked(gtx) {
		if st.can && (v.writing || v.loaded && st.blocked == "" && !v.creating) {
			g.writePR(in, d, v.form.Base)
		}
	}
	st.view = d.view()
	return st
}

// prHeading is the panel's name, with the base at its end.
func (g *gitPanel) prHeading(gtx C, th *ui.Theme, forge string, d *gitPRDraft, v gitPRView) D {
	heading := forgeKey(forge, "git.pr.heading", "git.pr.headingGitLab")
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, th.Text(ui.TextSM, i18n.T(heading)).Weight(font.SemiBold).Truncated().Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("git.pr.into")).Muted().Layout),
		ui.Gap(1.5),
		layout.Rigid(func(gtx C) D { return g.prBase(gtx, th, d, v) }),
	)
}

// prNote is the line over the foot: what failed, why the branch cannot be
// opened as it stands, or how much of the diff the agent read.
func prNote(gtx C, th *ui.Theme, v gitPRView, blocked string) D {
	line := th.Text(ui.TextXS, "")
	switch {
	case v.err != "":
		line = th.Text(ui.TextXS, v.err).In(th.Ink(th.Destructive))
	case v.formErr != "":
		line = th.Text(ui.TextXS, v.formErr).In(th.Ink(th.Destructive))
	case blocked != "":
		line = th.Text(ui.TextXS, blocked).Muted()
	case v.read < v.total:
		line = th.Text(ui.TextXS, i18n.T("git.commit.readPart", i18n.Args{"read": strconv.Itoa(v.read), "total": strconv.Itoa(v.total)})).Muted()
	default:
		return D{}
	}
	return layout.Inset{Top: ui.Space(3)}.Layout(gtx, para(line).Layout)
}

// prField is a text of the pull request, read only while the agent writes or
// the pull request is being opened; height 0 grows with the text.
func prField(gtx C, th *ui.Theme, ed *widget.Editor, history *ui.EditHistory, v gitPRView, height unit.Dp) D {
	ta := th.Textarea(ed, "")
	ta.History, ta.Disabled = history, v.writing || v.creating
	ta.Compact, ta.PadX, ta.PadY = true, ui.Space(2.5), ui.Space(1.75)
	ta.MinHeight, ta.MaxHeight = height, height
	return ta.Layout(gtx)
}

// prBase is the branch merged into, and the menu of origin's others.
func (g *gitPanel) prBase(gtx C, th *ui.Theme, d *gitPRDraft, v gitPRView) D {
	if d.intoPanel.Opened() && v.creating {
		d.intoPanel.Close()
	}
	for d.into.Clicked(gtx) {
		d.filter.SetText("")
		d.intoPanel.OpenFromKeys()
	}
	name := v.form.Base
	if name == "" {
		name = "–"
	}
	trigger := th.Button(&d.into, gitCleanLine(name))
	trigger.Variant, trigger.Size, trigger.TrailingIcon = ui.VariantSecondary, ui.SizeXS, icChevronDown
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(gitPRBaseWidth))
	pop := th.DropdownPanel(g.root, &d.intoPanel, gitPRBaseWidth, func(gtx C, th *ui.Theme) D { return g.prBaseList(gtx, th, d, v.form.Bases) })
	pop.AlignEnd, pop.MaxHeight = true, gitPRBaseHeight
	if v.creating || len(v.form.Bases) == 0 {
		trigger.Disabled = true
		return trigger.Layout(gtx)
	}
	return pop.Layout(gtx, trigger.Layout)
}

func (g *gitPanel) prBaseList(gtx C, th *ui.Theme, d *gitPRDraft, all []string) D {
	bases := gitPRBases(all, d.filter.Text())
	for _, name := range bases {
		for mapItem(d.rows, name).Clicked(gtx) {
			d.picked = name
			d.intoPanel.Close()
		}
	}
	rows := func(gtx C) D {
		gtx.Constraints.Min.Y = 0
		return scrolled(gtx, th, &d.bases, prBaseRows(th, d, bases))
	}
	if len(all) <= gitPRFilterAt {
		return rows(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			field := th.Input(&d.filter, i18n.T("git.pr.filterBases"))
			field.Bare, field.Height, field.Leading, field.LeadingSize = true, ui.Space(8), icPullSearch, ui.Space(3.5)
			return field.Layout(gtx)
		}),
		ui.VGap(1),
		layout.Flexed(1, rows),
	)
}

func prBaseRows(th *ui.Theme, d *gitPRDraft, bases []string) []layout.Widget {
	rows := make([]layout.Widget, len(bases))
	for i, name := range bases {
		rows[i] = th.PopoverRow(mapItem(d.rows, name), func(gtx C, th *ui.Theme) D {
			return th.Text(ui.TextXS, gitCleanLine(name)).Truncated().Layout(gtx)
		}).Layout
	}
	return rows
}

// prFoot is the sparkle and Draft, then Create; while the agent writes, the
// spinner that cancels and what it is writing from.
func (g *gitPanel) prFoot(gtx C, th *ui.Theme, d *gitPRDraft, st prState) D {
	v := st.view
	submit := th.Button(&d.submit, i18n.T("git.pr.submit"))
	submit.Disabled, submit.Busy = !st.ready && !v.creating, v.creating
	var kids []layout.FlexChild
	if st.can || v.writing {
		kids = append(kids, layout.Rigid(func(gtx C) D { return g.prSparkle(gtx, th, d, v) }), ui.Gap(2))
	}
	if v.writing {
		kids = append(kids, layout.Flexed(1, th.Text(ui.TextXS, i18n.T("git.pr.writing", i18n.Args{"count": v.form.Commits})).Muted().Truncated().Layout))
	} else {
		box := th.Checkbox(&d.draft)
		box.Disabled = v.creating
		kids = append(kids,
			layout.Rigid(box.Layout),
			ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("git.pr.draft")).Layout),
			ui.FlexSpace(),
		)
	}
	kids = append(kids, ui.Gap(2), layout.Rigid(func(gtx C) D {
		if st.why == "" || v.creating {
			return submit.Layout(gtx)
		}
		return th.Tooltip(g.root, &d.submitTip, st.why).Layout(gtx, submit.Layout)
	}))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
}

// prSparkle has the agent write, and while it writes is the spinner that
// cancels.
func (g *gitPanel) prSparkle(gtx C, th *ui.Theme, d *gitPRDraft, v gitPRView) D {
	label := i18n.T("git.pr.write")
	if v.writing {
		label = i18n.T("git.pr.cancelWrite")
	}
	return writeSparkle(gtx, th, g.root, &d.sparkle, label, v.writing)
}
