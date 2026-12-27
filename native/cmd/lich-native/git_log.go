package main

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

const (
	// gitFilterDebounce waits out typing before the history is read again.
	gitFilterDebounce = 250 * time.Millisecond
	// gitLoadAhead is how many rows from the end the next page is asked for.
	gitLoadAhead = 40
	// gitMaxAuthors bounds the Author menu on a history with many hands.
	gitMaxAuthors = 40
)

var (
	gitStripHeight = ui.RowHeight // the search's line, and the filters'
	gitStripGap    = ui.Space(1.5)
	gitPathWidth   = unit.Dp(150)
	gitRefMaxWidth = unit.Dp(170)
	gitAuthorWidth = unit.Dp(96)
	gitWhenWidth   = unit.Dp(92) // "Dec 28, 2025", the widest date
	// gitAuthorMin is the narrowest log row that names its author.
	gitAuthorMin = unit.Dp(400)

	icGitFilter = icons.Lucide("list-filter")
)

// applyTyped takes what was typed in the filter fields once typing stops.
func (g *gitPanel) applyTyped(gtx C) {
	q, f := strings.TrimSpace(g.query.Text()), strings.TrimSpace(g.file.Text())
	if q != g.typedQuery || f != g.typedFile {
		g.typedQuery, g.typedFile, g.typedAt = q, f, gtx.Now
	}
	if q == g.filter.query && f == g.filter.file {
		return
	}
	if at := g.typedAt.Add(gitFilterDebounce); gtx.Now.Before(at) {
		gtx.Execute(op.InvalidateCmd{At: at})
		return
	}
	g.filter.query, g.filter.file = q, f
}

// filtersSet is whether anything but the search narrows the log.
func (g *gitPanel) filtersSet() bool {
	return g.filter.ref != "" || g.filter.author != "" || g.sinceDays != 0 || g.file.Len() > 0
}

func (g *gitPanel) clearFilters() {
	g.filter.ref, g.filterRef, g.filter.author = "", "", ""
	g.sinceDays, g.filter.since = 0, 0
	g.file.SetText("")
}

// history is the search over the log, with the filters' line between them
// once asked for.
func (g *gitPanel) history(gtx C, th *ui.Theme, view gitLogView) D {
	for g.filters.Click.Clicked(gtx) {
		if g.filtersSet() {
			g.clearFilters()
			g.filtering = false
		} else {
			g.filtering = !g.filtering
		}
	}
	for g.dropRef.Clicked(gtx) {
		g.filter.ref, g.filterRef = "", ""
	}
	strip := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: gitStripGap}.Layout(gtx, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitStripHeight)))
				return w(gtx)
			})
		})
	}
	kids := []layout.FlexChild{strip(func(gtx C) D { return g.searchLine(gtx, th) })}
	if g.filtering || g.filtersSet() {
		kids = append(kids, strip(func(gtx C) D { return g.filterLine(gtx, th, view) }))
	}
	kids = append(kids, layout.Flexed(1, func(gtx C) D { return g.logBody(gtx, th, view) }))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// searchLine is the search's raised field, the filters' toggle beside it.
func (g *gitPanel) searchLine(gtx C, th *ui.Theme) D {
	label := i18n.T("git.panel.filter")
	if g.filtersSet() {
		label = i18n.T("git.panel.clearFilters")
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			field := th.Input(&g.query, i18n.T("git.panel.searchPlaceholder"))
			field.Borderless, field.Height, field.TextSize = true, gitStripHeight, ui.TextXS
			field.Leading, field.LeadingSize = icPullSearch, ui.Space(3.5)
			return field.Layout(gtx)
		}),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D {
			return th.IconAction(g.root, &g.filters, icGitFilter, label, g.filtering || g.filtersSet()).Layout(gtx)
		}),
	)
}

// filterLine is the ref the log is narrowed to, when it is, then who, when
// and which path.
func (g *gitPanel) filterLine(gtx C, th *ui.Theme, view gitLogView) D {
	var kids []layout.FlexChild
	if g.filter.ref != "" {
		kids = append(kids, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(gitRefMaxWidth))
			b := th.Button(&g.dropRef, gitCleanLine(g.filterRef))
			b.Variant, b.Size, b.Icon = ui.VariantSecondary, ui.SizeXS, icPullX
			return b.Layout(gtx)
		}), ui.Gap(1))
	}
	kids = append(kids,
		layout.Rigid(func(gtx C) D { return g.authorFilter(gtx, th, view) }),
		layout.Rigid(func(gtx C) D { return g.dateFilter(gtx, th) }),
		layout.Rigid(func(gtx C) D {
			field := th.Input(&g.file, i18n.T("git.panel.pathPlaceholder"))
			field.Bare, field.Height, field.Width, field.TextSize = true, gitStripHeight, gitPathWidth, ui.TextXS
			return field.Layout(gtx)
		}),
	)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
}

// gitAuthors are the authors of the commits loaded, newest first.
func gitAuthors(commits []backend.GitCommit) []string {
	seen := map[string]bool{}
	var names []string
	for _, c := range commits {
		if !seen[c.Author] {
			seen[c.Author] = true
			names = append(names, c.Author)
		}
	}
	return gitTopAuthors(names)
}

// gitTopAuthors keeps the first gitMaxAuthors of names, which come with the
// most active first, and lists them alphabetically.
func gitTopAuthors(names []string) []string {
	names = slices.Clone(names[:min(len(names), gitMaxAuthors)])
	slices.Sort(names)
	return names
}

func (g *gitPanel) authorFilter(gtx C, th *ui.Theme, view gitLogView) D {
	entries := []ui.MenuEntry{{Kind: ui.MenuRadioItem, Label: i18n.T("git.panel.authorAny"), Checked: g.filter.author == "", OnClick: func() { g.filter.author = "" }}}
	for _, name := range g.store.authorsOf(view) {
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuRadioItem, Label: name, Checked: g.filter.author == name, OnClick: func() { g.filter.author = name }})
	}
	label := i18n.T("git.panel.author")
	if g.filter.author != "" {
		label = g.filter.author
	}
	b := th.Button(&g.author, gitCleanLine(label))
	b.Variant, b.Size, b.TrailingIcon = ui.VariantGhost, ui.SizeXS, icPullDown
	return th.DropdownMenu(g.root, &g.authorMenu, entries).Layout(gtx, b.Layout)
}

// gitDateLabel names a date filter by how many days back it reaches.
func gitDateLabel(days int) string {
	switch days {
	case 1:
		return i18n.T("git.panel.dateDay")
	case 7:
		return i18n.T("git.panel.dateWeek")
	case 30:
		return i18n.T("git.panel.dateMonth")
	}
	return i18n.T("git.panel.dateAny")
}

func (g *gitPanel) dateFilter(gtx C, th *ui.Theme) D {
	now := gtx.Now
	var entries []ui.MenuEntry
	for _, days := range []int{0, 1, 7, 30} {
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuRadioItem, Label: gitDateLabel(days), Checked: g.sinceDays == days, OnClick: func() {
			g.sinceDays, g.filter.since = days, 0
			if days > 0 {
				g.filter.since = now.AddDate(0, 0, -days).Unix()
			}
		}})
	}
	label := i18n.T("git.panel.date")
	if g.sinceDays != 0 {
		label = gitDateLabel(g.sinceDays)
	}
	b := th.Button(&g.date, label)
	b.Variant, b.Size, b.TrailingIcon = ui.VariantGhost, ui.SizeXS, icPullDown
	return th.DropdownMenu(g.root, &g.dateMenu, entries).Layout(gtx, b.Layout)
}

// logBody is the commits.
func (g *gitPanel) logBody(gtx C, th *ui.Theme, view gitLogView) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	switch {
	case !view.loaded:
		return gitLogSkeleton(gtx, th)
	case view.err != "":
		return gitNotice(gtx, th, i18n.T("git.panel.loadFailed", i18n.Args{"error": view.err}))
	case len(view.commits) == 0:
		return gitNotice(gtx, th, i18n.T("git.panel.noCommits"))
	}
	list := gitScroll(th, &g.log)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return list.Layout(gtx, len(view.commits), func(gtx C, i int) D { return g.logRow(gtx, th, view, i) })
	})
}

// gitLogSkeleton is the log's rows as bars, in the rows' own measures.
func gitLogSkeleton(gtx C, th *ui.Theme) D {
	row := gtx.Dp(gitRowHeight)
	graph := gitGraphWidth(gtx, 2)
	for y := 0; y+row <= gtx.Constraints.Max.Y; y += row {
		func() {
			defer op.Offset(image.Pt(graph, y)).Push(gtx.Ops).Pop()
			cell := gtx
			cell.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-graph, 0), row))
			layout.Center.Layout(cell, th.SkeletonText(ui.TextSM, unit.Dp(0)).Layout)
		}()
	}
	return D{Size: gtx.Constraints.Max}
}

// logRow is one commit. A click opens it beside the log, and shuts it when it
// was the one open.
func (g *gitPanel) logRow(gtx C, th *ui.Theme, view gitLogView, i int) D {
	c := view.commits[i]
	r := gitRow(g.rows, c.Hash)
	for r.click.Clicked(gtx) {
		g.openCommit(c.Hash)
		// The body took its columns before this row: draw it again.
		gtx.Execute(op.InvalidateCmd{})
	}
	if i >= len(view.commits)-gitLoadAhead {
		g.store.more()
	}
	return r.click.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitRowHeight))
		gtx.Constraints = layout.Exact(size)
		selected, hovered := c.Hash == g.selected, r.click.Hovered()
		rowFill(gtx, th, selected, hovered)
		graph := gitGraphWidth(gtx, view.lanes)
		if view.rows != nil {
			n := gitNode{ground: rowGround(th, selected, hovered), merge: len(c.Parents) > 1, head: c.Head}
			drawGitRow(gtx, th, view.rows[i], image.Pt(graph, size.Y), n)
		}
		left := max(graph+gtx.Dp(ui.Space(1.5)), gtx.Dp(ui.Space(2)))
		return layout.Inset{Left: gtx.Metric.PxToDp(left), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return logRowText(gtx, th, c, selected)
		})
	})
}

func (g *gitPanel) openCommit(hash string) {
	if g.selected == hash {
		hash = ""
	}
	g.selected = hash
	g.detail.closeFile()
}

// logRowText is the subject with the commit's ref right after it, then who,
// while the row has the room, and when in its column at the right.
func logRowText(gtx C, th *ui.Theme, c backend.GitCommit, selected bool) D {
	fixed := func(width unit.Dp, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(width), gtx.Constraints.Max.Y))
			return layout.W.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return w(gtx)
			})
		})
	}
	when := th.Text(ui.TextXS, gitWhen(c.When, gtx.Now)).Mono().In(th.Dim())
	when.Align = text.End
	wide := gtx.Constraints.Max.X >= gtx.Dp(gitAuthorMin)
	kids := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return subjectAndRef(gtx, th, c, selected) }), ui.Gap(2)}
	if wide {
		who := th.Text(ui.TextXS, gitCleanLine(c.Author)).Muted().Truncated()
		// Only what the name takes: the rest is the subject's.
		kids = append(kids, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(gitAuthorWidth))
			return who.Layout(gtx)
		}), ui.Gap(2))
	}
	kids = append(kids, fixed(gitWhenWidth, when.Layout))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
}

// subjectAndRef lays the ref out first, so a long subject is cut short of it
// rather than pushing it off the row.
func subjectAndRef(gtx C, th *ui.Theme, c backend.GitCommit, selected bool) D {
	ref := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	rd := refCell(cgtx, th, c)
	refCall := ref.Stop()
	subject := gtx
	subject.Constraints.Min = image.Point{}
	subject.Constraints.Max.X = max(gtx.Constraints.Max.X-rd.Size.X, 0)
	line := op.Record(gtx.Ops)
	ink := th.Soft()
	if selected {
		ink = th.Foreground
	}
	sd := th.Text(ui.TextSM, gitCleanLine(c.Subject)).Truncated().In(ink).Layout(subject)
	lineCall := line.Stop()
	off := op.Offset(image.Pt(0, (gtx.Constraints.Max.Y-sd.Size.Y)/2)).Push(gtx.Ops)
	lineCall.Add(gtx.Ops)
	off.Pop()
	off = op.Offset(image.Pt(sd.Size.X, (gtx.Constraints.Max.Y-rd.Size.Y)/2)).Push(gtx.Ops)
	refCall.Add(gtx.Ops)
	off.Pop()
	return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}
}

// refCell is the row's one ref, its glyph and name dim: the graph already
// has the lane's color.
func refCell(gtx C, th *ui.Theme, c backend.GitCommit) D {
	label, ok := gitRefLabelOf(c.Refs)
	if !ok {
		return D{}
	}
	text := label.text
	if label.extra > 0 {
		text += " +" + strconv.Itoa(label.extra)
	}
	ic := icBranch
	if label.kind == backend.GitRefTag {
		ic = icGitTag
	}
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(3), th.Dim()) }),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(gitRefMaxWidth))
				return th.Text(ui.TextXS, text).Mono().Truncated().In(th.Dim()).Layout(gtx)
			}),
		)
	})
}
