package main

// The Code tab while the field holds a query: a switch between the files whose
// names match and the lines holding the query, each list whole and scrolling
// on its own.

import (
	"context"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/filetree"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	searchNameRow   = ui.Space(6)
	searchFileRow   = ui.Space(7)
	searchLineRow   = unit.Dp(22)
	searchWellPad   = ui.Space(1)
	searchFileGap   = ui.Space(2)
	searchFoldedGap = ui.Space(1)
	// searchNumberWidth is the line numbers' column, wider only for a number
	// that does not fit it.
	searchNumberWidth = ui.Space(7)
)

// searchPageAhead is how many rows before the end the next page is asked for.
const searchPageAhead = 100

// searchUnread is the count of a text not read yet.
const searchUnread = "–"

func searchCount(n int) string {
	return groupDigits(strconv.Itoa(n), moneyStyleOf(i18n.Current()).group)
}

// searchBody is the switch over the list it picks.
func (c *codeTab) searchBody(gtx C, th *ui.Theme) D {
	s := c.hits
	query := strings.TrimSpace(c.query.Text())
	settled, next := c.settle.at(query, gtx.Now)
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	fetch := c.searchFetcher(settled)
	still := s.textList.Position.First == 0 && s.textList.Position.Offset == 0
	if c.treeKey != "" {
		s.text.want(settled, c.treeKey, still, fetch)
	}
	if s.text.take() {
		s.restart()
	}
	tree, _, _ := c.tree.get()
	names := s.nameMatches(tree, query)
	known := s.text.query == query
	c.searchClicks(gtx)
	if tree != nil {
		s.decide(query, len(names), known)
	}
	if known && len(names) == 0 && len(s.text.matches) == 0 && s.text.err == nil {
		return dockEmpty(gtx, th, i18n.T("dock.searchResults.noMatch", i18n.Args{"query": query}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return c.searchSwitch(gtx, th, tree != nil, len(names), known) }),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Inset{Left: botMargin, Right: botMargin}.Layout(gtx, func(gtx C) D {
				if s.textShown {
					c.textList(gtx, th)
				} else {
					c.nameList(gtx, th)
				}
				s.clicks.flip()
				return D{Size: gtx.Constraints.Max}
			})
		}),
		layout.Rigid(func(gtx C) D {
			note := c.searchNote()
			if note == "" {
				return D{}
			}
			return th.Footnote(note).Layout(gtx)
		}),
	)
}

// searchFetcher asks the checkout's server for a page of query's lines.
func (c *codeTab) searchFetcher(query string) searchFetch {
	client, path := c.client, c.checkout
	return func(ctx context.Context, after searchMatch) (searchResult, error) {
		return client.For(path).Search(ctx, api.SearchOptions{Path: path, Query: query, AfterPath: after.Path, AfterLine: after.Line})
	}
}

func (c *codeTab) searchNote() string {
	note := c.listingNote()
	if s := c.hits; s.textShown {
		text := &s.text
		// A page that failed outranks what the listing and the search left out.
		if text.moreErr != nil {
			return backend.ErrorText(text.moreErr)
		}
		note = strings.TrimSpace(note + " " + searchFootnote(searchResult{
			Matches: text.matches, Cut: text.cut && text.lines == 0, TooLarge: text.tooLarge,
		}))
	}
	return note
}

// searchClicks runs the clicks of the rows drawn last, before this frame reads
// what they change.
func (c *codeTab) searchClicks(gtx C) {
	s := c.hits
	for s.foldButton.Click.Clicked(gtx) {
		s.toggleAll()
	}
	pinned := s.textList.Position.First
	for s.sticky.Clicked(gtx) {
		if pinned < len(s.rows) {
			g := s.rows[pinned].group
			s.toggle(s.groups[g].path)
			s.build()
			for i, r := range s.rows {
				if r.kind == searchRowFile && r.group == g {
					s.textList.ScrollTo(i)
				}
			}
		}
	}
	for row, click := range s.clicks.drawn {
		if !click.Clicked(gtx) {
			continue
		}
		switch {
		case !s.textShown && row < len(s.names):
			s.litName = row
			c.openLit()
		case s.textShown && row < len(s.rows) && s.rows[row].kind == searchRowFile:
			s.toggle(s.groups[s.rows[row].group].path)
		case s.textShown && row < len(s.rows) && s.rows[row].kind == searchRowLine:
			s.litHit = s.rows[row].hit
			c.openLit()
		}
	}
	if s.tabs.Update(gtx); s.tabs.Changed() {
		s.textShown, s.picked = s.tabs.Selected == 1, true
		s.clicks.reset()
	}
}

// openLit opens the lit row of the shown list.
func (c *codeTab) openLit() {
	s := c.hits
	switch {
	case !s.textShown && s.litName < len(s.names):
		c.open(s.names[s.litName], 0)
	case s.textShown && s.litHit < len(s.text.matches) && !s.folded(s.text.matches[s.litHit].Path):
		// A line folded away is not opened by a key that cannot show it.
		m := s.text.matches[s.litHit]
		c.open(m.Path, m.Line)
	}
}

// searchSwitch is the two lists' tabs, each with its count, and in Text the
// button that folds or opens every file.
func (c *codeTab) searchSwitch(gtx C, th *ui.Theme, listed bool, names int, known bool) D {
	s := c.hits
	files, lines := searchUnread, searchUnread
	if listed {
		files = searchCount(names)
	}
	if known && s.text.err == nil {
		switch {
		case s.text.lines > 0:
			lines = searchCount(s.text.lines)
		case s.text.cut:
			lines = searchCount(len(s.text.matches)) + "+"
		default:
			lines = searchCount(len(s.text.matches))
		}
	}
	s.tabs.Selected = 0
	if s.textShown {
		s.tabs.Selected = 1
	}
	count := func(n string) layout.Widget {
		return th.Text(ui.Text2XS, n).Mono().In(th.Dim()).Layout
	}
	return layout.Inset{Left: botMargin, Right: botMargin, Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				tabs := th.Tabs(&s.tabs,
					ui.TabsTrigger{Text: i18n.T("dock.searchResults.files"), Trailing: count(files)},
					ui.TabsTrigger{Text: i18n.T("dock.searchResults.text"), Trailing: count(lines)},
				)
				// At its own width each tab is as wide as what it says.
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
				return tabs.Layout(gtx)
			}),
			ui.FlexSpace(),
			layout.Rigid(func(gtx C) D {
				if !s.textShown || len(s.text.matches) == 0 {
					return D{}
				}
				icon, label := icCollapseAll, i18n.T("diff.diffBulk.collapseAll")
				if s.foldAll {
					icon, label = icExpandAll, i18n.T("diff.diffBulk.expandAll")
				}
				return th.IconAction(c.root, &s.foldButton, icon, label, false).Layout(gtx)
			}),
		)
	})
}

func (c *codeTab) nameList(gtx C, th *ui.Theme) {
	s := c.hits
	scrolledList(gtx, th, &s.list, len(s.names), func(gtx C, i int) D {
		return c.nameRow(gtx, th, s.clicks.of(i), s.names[i], i == s.litName)
	})
}

// searchRowFill is a row's ground: lit, under the pointer, or none.
func searchRowFill(th *ui.Theme, lit, hovered bool) *ui.Theme {
	switch {
	case lit:
		return th.On(th.Accent)
	case hovered:
		return th.On(th.Over(ui.Alpha(th.Accent, 0.5)))
	}
	return th
}

// nameRow is a file whose name matches: its icon, the name with the query
// marked, then its folder.
func (c *codeTab) nameRow(gtx C, th *ui.Theme, click *ui.Clickable, path string, lit bool) D {
	dir, base := splitPath(path)
	query := c.hits.namesFor
	return click.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(searchNameRow))
		gtx.Constraints = layout.Exact(size)
		semantic.LabelOp(path).Add(gtx.Ops)
		on := searchRowFill(th, lit, click.Hovered())
		if on != th {
			ui.Fill(gtx, on.Surface, ui.RadiusLG)
		}
		layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(on.FileIcon(path, filetree.Glyph).Layout),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D {
					return markedRun(gtx, on, highlightSegments(base, query), func(t *ui.Theme, s string) ui.LabelStyle {
						return t.Text(ui.TextXS, s)
					})
				}),
				layout.Flexed(1, func(gtx C) D {
					return layout.Inset{Left: ui.Space(2)}.Layout(gtx, on.Text(ui.TextXS, dir).In(on.Dim()).Truncated().Layout)
				}),
			)
		})
		return D{Size: size}
	})
}

// markedRun draws segments one after the other in the face label gives, the
// marked ones on the highlight in the full ink, cut at the right edge.
func markedRun(gtx C, th *ui.Theme, segments []ui.MarkedSegment, label func(*ui.Theme, string) ui.LabelStyle) D {
	mark := th.Over(ui.Alpha(th.ToneWait, 0.3))
	room := gtx.Constraints.Max.X
	var size image.Point
	for _, seg := range segments {
		if room <= 0 {
			break
		}
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(room, gtx.Constraints.Max.Y)}
		text := label(th, seg.Text)
		// A match cut by the edge is left unmarked: the mark would be on the
		// ellipsis.
		if seg.Marked && naturalWidth(gtx, text.Layout) > room {
			seg.Marked = false
		}
		if seg.Marked {
			text = label(th.On(mark), seg.Text).In(th.On(mark).Foreground)
		}
		macro := op.Record(gtx.Ops)
		dims := text.Truncated().Layout(g)
		call := macro.Stop()
		off := op.Offset(image.Pt(size.X, 0)).Push(gtx.Ops)
		if seg.Marked {
			bg := gtx
			bg.Constraints = layout.Exact(dims.Size)
			ui.Fill(bg, mark, ui.RadiusSM)
		}
		call.Add(gtx.Ops)
		off.Pop()
		size = image.Pt(size.X+dims.Size.X, max(size.Y, dims.Size.Y))
		room -= dims.Size.X
	}
	return D{Size: size}
}

// textList is the matching lines, each file's in a well under its name, which
// stays at the top while they scroll.
func (c *codeTab) textList(gtx C, th *ui.Theme) {
	s := c.hits
	s.build()
	if s.text.err != nil && len(s.text.matches) == 0 {
		th.PanelNotice(backend.ErrorText(s.text.err), ui.Space(2)).Layout(gtx)
		return
	}
	run := monoRun(gtx, th)
	scrolledList(gtx, th, &s.textList, len(s.rows), func(gtx C, i int) D {
		switch r := s.rows[i]; r.kind {
		case searchRowFile:
			return c.fileHeader(gtx, th, s.clicks.of(i), r.group)
		case searchRowLine:
			return c.lineRow(gtx, th, s.clicks.of(i), r, run)
		default:
			gap := searchFileGap
			if s.folded(s.groups[r.group].path) {
				gap = searchFoldedGap
			}
			return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(gap))}
		}
	})
	c.pinnedHeader(gtx, th)
	p := s.textList.Position
	if s.text.due(p.First+p.Count >= len(s.rows)-searchPageAhead, !p.BeforeEnd) {
		s.text.more(c.searchFetcher(s.text.query))
	}
}

// monoProbe columns are measured at once, so a column's fraction of a pixel
// does not add up to a column over a line.
const monoProbe = 100

// monoRun is the width of monoProbe columns of the lines' face.
func monoRun(gtx C, th *ui.Theme) int {
	return max(naturalWidth(gtx, th.Text(ui.TextXS, strings.Repeat("0", monoProbe)).Mono().Layout), 1)
}

// pinnedHeader draws the name of the file whose lines the list is scrolled
// into again at the top, pushed out by the next one.
func (c *codeTab) pinnedHeader(gtx C, th *ui.Theme) {
	s := c.hits
	p := s.textList.Position
	if p.First >= len(s.rows) || (s.rows[p.First].kind == searchRowFile && p.Offset == 0) {
		return
	}
	height := gtx.Dp(searchFileRow)
	shift := 0
	for i, y := p.First, -p.Offset; i < len(s.rows) && y < height; i++ {
		if i > p.First && s.rows[i].kind == searchRowFile {
			shift = y - height
			break
		}
		y += s.rowHeight(gtx, i)
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(0, shift)).Push(gtx.Ops).Pop()
	gtx.Constraints.Min.Y = 0
	paint.FillShape(gtx.Ops, th.Surface, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, height)}.Op())
	c.fileHeader(gtx, th, &s.sticky, s.rows[p.First].group)
}

// lineEnds is whether rows[i] is the first and the last line of its well.
func (s *searchState) lineEnds(i int) (first, last bool) {
	g := s.groups[s.rows[i].group]
	return s.rows[i].hit == g.from, s.rows[i].hit == g.to-1
}

func (s *searchState) rowHeight(gtx C, i int) int {
	switch r := s.rows[i]; r.kind {
	case searchRowFile:
		return gtx.Dp(searchFileRow)
	case searchRowLine:
		h := gtx.Dp(searchLineRow)
		first, last := s.lineEnds(i)
		if first {
			h += gtx.Dp(searchWellPad)
		}
		if last {
			h += gtx.Dp(searchWellPad)
		}
		return h
	default:
		if s.folded(s.groups[r.group].path) {
			return gtx.Dp(searchFoldedGap)
		}
		return gtx.Dp(searchFileGap)
	}
}

// fileHeader is a file's name on the panel over its well; a click folds it.
func (c *codeTab) fileHeader(gtx C, th *ui.Theme, click *ui.Clickable, group int) D {
	s := c.hits
	g := s.groups[group]
	dir, base := splitPath(g.path)
	count := searchCount(g.to - g.from)
	if s.text.paged() && g.to == len(s.text.matches) {
		count += "+"
	}
	chevron := icChevronDown
	if s.folded(g.path) {
		chevron = icChevronRight
	}
	return click.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(searchFileRow))
		gtx.Constraints = layout.Exact(size)
		semantic.LabelOp(g.path).Add(gtx.Ops)
		on := searchRowFill(th, false, click.Hovered())
		if on != th {
			ui.Fill(gtx, on.Surface, ui.RadiusLG)
		}
		layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			// Center, not W: the row's height as a minimum would reach the
			// labels and stand each at its top.
			return layout.Center.Layout(gtx, func(gtx C) D { return c.fileTitle(gtx, on, chevron, g.path, dir, base, count) })
		})
		return D{Size: size}
	})
}

func (c *codeTab) fileTitle(gtx C, on *ui.Theme, chevron *icons.Icon, path, dir, base, count string) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, filetree.Glyph, on.Dim()) }),
		ui.Gap(2),
		layout.Rigid(on.FileIcon(path, filetree.Glyph).Layout),
		ui.Gap(2),
		layout.Rigid(on.Text(ui.TextXS, base).Weight(font.SemiBold).Truncated().Layout),
		layout.Flexed(1, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx,
				on.Text(ui.TextXS, dir).In(on.Dim()).Truncated().Layout)
		}),
		layout.Rigid(on.Text(ui.Text2XS, count).Mono().In(on.Dim()).Layout),
	)
}

// lineSlack is what a line may run past its column: each run's width rounds up
// to a pixel.
var lineSlack = ui.Space(1)

// matchLine is a line cut to the column, its match whole and marked.
func matchLine(gtx C, th *ui.Theme, line, query string, run int, ink color.NRGBA) D {
	label := func(t *ui.Theme, str string) ui.LabelStyle { return t.Text(ui.TextXS, str).Mono().In(ink) }
	room := gtx.Constraints.Max.X
	cols := room * monoProbe / run
	runs := lineRuns(line, query, cols)
	// A glyph of a fallback face may be wider than the cells counted for it.
	for ; cols > 1 && naturalWidth(gtx, label(th, joinRuns(runs)).Layout) > room+gtx.Dp(lineSlack); cols-- {
		runs = lineRuns(line, query, cols-1)
	}
	// Already cut, so no run is cut again: a cut run would lose its mark.
	wide := gtx
	wide.Constraints.Max.X = maxLineWidth
	d := markedRun(wide, th, runs, label)
	d.Size.X = min(d.Size.X, room)
	return d
}

// lineRow is one matching line of a well: its number, then the text with the
// query marked.
func (c *codeTab) lineRow(gtx C, th *ui.Theme, click *ui.Clickable, r textRow, run int) D {
	s := c.hits
	m := s.text.matches[r.hit]
	g := s.groups[r.group]
	top, bottom := 0, 0
	radius := gtx.Dp(ui.RadiusLG)
	var corners clip.RRect
	if r.hit == g.from {
		top = gtx.Dp(searchWellPad)
		corners.NW, corners.NE = radius, radius
	}
	if r.hit == g.to-1 {
		bottom = gtx.Dp(searchWellPad)
		corners.SW, corners.SE = radius, radius
	}
	line := gtx.Dp(searchLineRow)
	size := image.Pt(gtx.Constraints.Max.X, top+line+bottom)
	corners.Rect = image.Rectangle{Max: size}
	defer corners.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, th.Background)
	defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, line))
	click.Layout(gtx, func(gtx C) D {
		well := th.On(th.Background)
		on := searchRowFill(well, r.hit == s.litHit, click.Hovered())
		ink := on.MutedForeground
		if on != well {
			paint.Fill(gtx.Ops, on.Surface)
		}
		if r.hit == s.litHit {
			ink = on.Foreground
		}
		semantic.LabelOp(m.Path + ":" + strconv.Itoa(m.Line)).Add(gtx.Ops)
		layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			number := on.Text(ui.TextXS, strconv.Itoa(m.Line)).Mono().In(on.Dim())
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(searchNumberWidth)
					return layout.E.Layout(gtx, number.Layout)
				}),
				ui.Gap(3),
				layout.Flexed(1, func(gtx C) D {
					line := strings.ReplaceAll(m.Text, "\t", " ")
					return matchLine(gtx, on, line, s.text.query, run, ink)
				}),
			)
		})
		return D{Size: gtx.Constraints.Max}
	})
	return D{Size: size}
}
