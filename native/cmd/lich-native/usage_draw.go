package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// The share's bar shrinks from its widest before the names give up
	// usageNameRoom, and goes where they would have less than usageNameLeast.
	usageShareMost  = unit.Dp(300)
	usageShareLeast = unit.Dp(60)
	usageNameRoom   = unit.Dp(340)
	usageNameLeast  = unit.Dp(80)
	usageCountW     = ui.Space(16)
	usageFigureW    = unit.Dp(72)
	// usageBotMarkW is a bot's look on its row.
	usageBotMarkW = ui.Space(5.5)
	usageReasonW  = unit.Dp(290)
)

// usage tabs, in the order the tabs list shows them.
const (
	usageByProject = iota
	usageByModel
	usageByBot
	usageByProvider
)

// usageRow is one line of the table.
type usageRow struct {
	key, name string
	lead      layout.Widget
	api.UsageFigures
	// missing says what a provider's "—" stands for and why, "" when it
	// reported both figures.
	missing, why string
}

// report is the islands of a loaded report.
func (s *usageScreen) report(read usageRead, in usageInput) usageParts {
	return usageParts{
		totals:   s.totals(read),
		chart:    s.chart(read),
		provider: s.byProvider(read, in.name),
		table:    s.table(read.report, in),
	}
}

// tableMetric is what the table's shares, order and strong column follow: the
// chart's choice, but on Model with hands-on chosen, which no model has.
func (s *usageScreen) tableMetric(r api.UsageReport) usageMetric {
	m := s.metricFor(r)
	if s.tabs.Selected == usageByModel && m == usageByHandsOn {
		if usageCostShown(r) {
			return usageByCost
		}
		return usageByTokens
	}
	return m
}

// table is the island of the breakdowns: its tabs and column heads, then a
// line per row.
func (s *usageScreen) table(r api.UsageReport, in usageInput) usagePart {
	return func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.Y = 0
		return usageTableInset.Layout(gtx, func(gtx C) D {
			var rows []usageRow
			var cols []usageColumn
			head := func(gtx C) D {
				return s.tableHead(gtx, th, func(gtx C) []usageColumn {
					rows = s.rows(th, r, in)
					cols = s.columns(gtx, th, r, rows)
					return cols
				})
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(head), ui.VGap(1.5),
				layout.Rigid(func(gtx C) D { return s.tableRows(gtx, th, r, rows, cols) }),
			)
		})
	}
}

var usageTableInset = layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2), Left: ui.Space(2), Right: ui.Space(4)}

func (s *usageScreen) tableRows(gtx C, th *ui.Theme, r api.UsageReport, rows []usageRow, cols []usageColumn) D {
	weigh := s.tableMetric(r).of
	weights := make([]float64, len(rows))
	for i, row := range rows {
		weights[i] = weigh(row.UsageFigures)
	}
	// Provider's rows are the ring's parts, shared out of their sum as it is.
	total := weigh(r.Total)
	if s.tabs.Selected == usageByProvider {
		total = usageSum(weights)
	}
	shares := usageShares(weights, total)
	lines := make([]layout.Widget, 0, len(rows)+1)
	for i, row := range rows {
		lines = append(lines, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D { return usageRowLine(gtx, th, row, shares[i], cols) })
		})
	}
	note := func(text string, size unit.Sp) layout.Widget {
		return func(gtx C) D {
			return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min = image.Pt(0, gtx.Dp(ui.RowHeight))
				return layout.W.Layout(gtx, th.Text(size, text).Muted().Wrapped().Layout)
			})
		}
	}
	if len(rows) == 0 {
		lines = append(lines, note(s.noRows(), ui.TextSM))
	}
	if rest := usageBotsRest(r); s.tabs.Selected == usageByBot && len(rows) > 0 && rest != "" {
		lines = append(lines, note(rest, ui.TextXS))
	}
	return ui.Stack(0, lines...)(gtx)
}

// noRows is what a tab with no row says. Every session has a provider and a
// project, so only Model and Bot can be empty in a period with sessions.
func (s *usageScreen) noRows() string {
	if s.tabs.Selected == usageByModel {
		return i18n.T("usage.model.none")
	}
	return i18n.T("usage.bots.none")
}

func (s *usageScreen) tabsStyle(th *ui.Theme) ui.TabsStyle {
	return th.Tabs(&s.tabs,
		ui.TabsTrigger{Text: i18n.T("usage.tab.project")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.model")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.bot")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.provider")},
	)
}

// tableHead is the tabs with the column heads at their end, or over them where
// the two do not fit a line. columns is read after the tabs took their click.
func (s *usageScreen) tableHead(gtx C, th *ui.Theme, columns func(C) []usageColumn) D {
	full := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	tabs := s.tabsStyle(th)
	tabsW := min(tabs.NaturalWidth(gtx), full)
	list := gtx
	list.Constraints.Max.X = tabsW
	d := tabs.Layout(list)
	if s.tabs.Changed() {
		gtx.Execute(op.InvalidateCmd{})
	}
	cols := columns(gtx)
	var cells []layout.FlexChild
	colsW := 0
	for _, c := range cols {
		colsW += gtx.Dp(c.width) + gtx.Dp(ui.Space(3))
		cells = append(cells, ui.Gap(3), ui.FixedColumn(c.width, ui.AlignEnd(th.SectionHeading(c.head).Layout)))
	}
	y := 0
	if tabsW+colsW > full {
		y = d.Size.Y + gtx.Dp(ui.Space(2))
	}
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	line := gtx
	line.Constraints = layout.Exact(image.Pt(full, gtx.Dp(ui.RowHeight)))
	layout.Flex{Alignment: layout.Middle}.Layout(line, append([]layout.FlexChild{ui.FlexSpace()}, cells...)...)
	at.Pop()
	return D{Size: image.Pt(full, y+d.Size.Y)}
}

// usageColumn is one figure the table gives every row.
type usageColumn struct {
	head  string
	width unit.Dp
	cell  func(usageRow) layout.Widget
}

// columns is the table's figures: sessions, tokens, cost while there is one to
// show, and hands-on time, which no model is filed with. The chart's choice is
// the strong one, and each is as wide as its widest.
func (s *usageScreen) columns(gtx C, th *ui.Theme, r api.UsageReport, rows []usageRow) []usageColumn {
	strong := s.tableMetric(r)
	ink := func(m usageMetric) color.NRGBA {
		if m == strong {
			return th.Foreground
		}
		return th.MutedForeground
	}
	column := func(m usageMetric, least unit.Dp, has func(usageRow) bool, reason string) usageColumn {
		w := max(gtx.Dp(least), textWidth(gtx, th.Text(ui.TextXS, m.label()).Weight(font.SemiBold)))
		for _, row := range rows {
			w = max(w, textWidth(gtx, th.Text(ui.TextXS, m.format(m.of(row.UsageFigures))).Mono()))
		}
		return usageColumn{m.label(), gtx.Metric.PxToDp(w), func(row usageRow) layout.Widget {
			return s.figure(th, row, reason, has(row), m.format(m.of(row.UsageFigures)), ink(m))
		}}
	}
	cols := []usageColumn{
		column(usageBySessions, usageCountW, func(usageRow) bool { return true }, ""),
		column(usageByTokens, usageCountW, func(row usageRow) bool { return usageTokens(row.UsageFigures) > 0 }, "tokens"),
	}
	if usageCostShown(r) {
		cols = append(cols, column(usageByCost, usageFigureW, func(row usageRow) bool { return row.CostUSD > 0 }, "cost"))
	}
	if s.tabs.Selected != usageByModel {
		cols = append(cols, column(usageByHandsOn, usageFigureW, func(row usageRow) bool { return row.HandsOnSeconds > 0 }, ""))
	}
	return cols
}

// rows is the tab's breakdown, the heaviest first.
func (s *usageScreen) rows(th *ui.Theme, r api.UsageReport, in usageInput) []usageRow {
	var rows []usageRow
	switch s.tabs.Selected {
	case usageByProvider:
		row := usageProviderRow
		if !r.Readout {
			row = usageProviderTokensRow
		}
		for _, g := range r.Providers {
			rows = append(rows, row(th, g, in.name(g.Key)))
		}
	case usageByProject:
		for _, g := range r.Projects {
			rows = append(rows, usageRow{key: g.Key, name: cmp.Or(g.Name, g.Key), UsageFigures: g.UsageFigures})
		}
	case usageByModel:
		for _, g := range r.Models {
			// Hands-on time is filed with no model, and so is spend older than
			// the ledger: a nameless row stays only for a figure on screen.
			costShown := r.Readout && g.CostUSD != 0
			if g.Key == "" && !costShown && usageTokens(g.UsageFigures) == 0 {
				continue
			}
			rows = append(rows, usageRow{key: g.Key, name: cmp.Or(g.Key, i18n.T("usage.model.unnamed")), UsageFigures: g.UsageFigures})
		}
	case usageByBot:
		for _, g := range r.Bots {
			rows = append(rows, usageBotRow(g, in.look(g.Key)))
		}
	}
	weigh := s.tableMetric(r).of
	slices.SortStableFunc(rows, func(a, b usageRow) int {
		return cmp.Or(cmp.Compare(weigh(b.UsageFigures), weigh(a.UsageFigures)), cmp.Compare(b.Sessions, a.Sessions))
	})
	return rows
}

// usageProviderLine is a provider's mark, name and figures.
func usageProviderLine(th *ui.Theme, g api.UsageGroup, name string) usageRow {
	if g.Key == shellKind {
		name = i18n.T("usage.provider.shell")
	}
	return usageRow{key: g.Key, name: name, UsageFigures: g.UsageFigures,
		lead: func(gtx C) D { return providerGlyph(gtx, th, g.Key, ui.Space(3.5), markPixel) }}
}

// usageProviderRow is a provider's line. A provider that filed no dollars, or
// dollars and no tokens, says which and why on the "—".
func usageProviderRow(th *ui.Theme, g api.UsageGroup, name string) usageRow {
	row := usageProviderLine(th, g, name)
	switch {
	case g.Key == shellKind:
	case g.CostUSD == 0 && usageTokens(g.UsageFigures) > 0:
		row.missing, row.why = i18n.T("usage.missing.unpriced", i18n.Args{"provider": name}), i18n.T("usage.missing.unpricedWhy")
	case g.Key == kiroKind:
		row.missing, row.why = i18n.T("usage.missing.nothing", i18n.Args{"provider": name}), i18n.T("usage.missing.credits")
	case g.CostUSD == 0:
		row.missing, row.why = i18n.T("usage.missing.nothing", i18n.Args{"provider": name}), i18n.T("usage.missing.handsOnOnly")
	case usageTokens(g.UsageFigures) == 0:
		row.missing, row.why = i18n.T("usage.missing.tokens", i18n.Args{"provider": name}), i18n.T("usage.missing.reportedCost")
	}
	return row
}

// usageProviderTokensRow is a provider's line while the cost readout is off: the
// "—" speaks of its tokens alone.
func usageProviderTokensRow(th *ui.Theme, g api.UsageGroup, name string) usageRow {
	row := usageProviderLine(th, g, name)
	if g.Key == shellKind || usageTokens(g.UsageFigures) > 0 {
		return row
	}
	row.missing, row.why = i18n.T("usage.missing.tokens", i18n.Args{"provider": name}), i18n.T("usage.missing.handsOnOnly")
	switch {
	case g.Key == kiroKind:
		row.why = i18n.T("usage.missing.credits")
	case slices.Contains(usageCostOnlyKinds, g.Key):
		row.why = i18n.T("usage.missing.reportedCost")
	}
	return row
}

// usageBotRow is a bot's line, drawn as its look still; a bot deleted since
// has no look left, and keeps its column so the names stay on one line.
func usageBotRow(g api.UsageGroup, look string) usageRow {
	row := usageRow{key: g.Key, name: cmp.Or(g.Name, g.Key), UsageFigures: g.UsageFigures,
		lead: func(gtx C) D { return D{Size: image.Pt(gtx.Dp(usageBotMarkW), 0)} }}
	if look != "" {
		row.lead = lookWidget(look, botPose{name: poseIdle, still: true}, usageBotMarkW)
	}
	return row
}

// usageRowLine is one line of the table: its mark, name, share, then its
// figures; one it has none of is a faint "—".
func usageRowLine(gtx C, th *ui.Theme, row usageRow, share int, cols []usageColumn) D {
	full := gtx.Constraints.Max.X
	gtx.Constraints = layout.Exact(image.Pt(full, gtx.Dp(ui.RowHeight)))
	cells := []layout.FlexChild{}
	if row.lead != nil {
		cells = append(cells, layout.Rigid(row.lead), ui.Gap(2))
	}
	cells = append(cells, layout.Flexed(1, th.Text(ui.TextSM, row.name).In(th.Soft()).Truncated().Layout))
	pct := th.Text(ui.TextXS, strconv.Itoa(share)+"%").Mono().In(th.Dim())
	pctW := max(gtx.Dp(usagePercentW), textWidth(gtx, pct))
	rest := full - pctW - gtx.Dp(ui.Space(3))
	for _, c := range cols {
		rest -= gtx.Dp(c.width) + gtx.Dp(ui.Space(3))
	}
	bar := min(max(rest-gtx.Dp(usageNameRoom), gtx.Dp(usageShareLeast)), gtx.Dp(usageShareMost))
	if rest-bar >= gtx.Dp(usageNameLeast) {
		cells = append(cells, ui.Gap(3), ui.FixedColumn(gtx.Metric.PxToDp(bar), func(gtx C) D { return th.GaugeBar(gtx, share, th.Foreground) }))
	}
	cells = append(cells, ui.Gap(3), ui.FixedColumn(gtx.Metric.PxToDp(pctW), ui.AlignEnd(pct.Layout)))
	for _, c := range cols {
		cells = append(cells, ui.Gap(3), ui.FixedColumn(c.width, c.cell(row)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
}

// figure is a cell's value, or a faint "—" with the row's reason on hover.
func (s *usageScreen) figure(th *ui.Theme, row usageRow, col string, has bool, value string, ink color.NRGBA) layout.Widget {
	if has {
		return ui.AlignEnd(th.Text(ui.TextXS, value).Mono().In(ink).Layout)
	}
	dash := th.Text(ui.TextXS, "—").Mono().In(th.Dim()).Layout
	if col == "" || row.missing == "" {
		return ui.AlignEnd(dash)
	}
	key := row.key + "/" + col
	if s.cellTips[key] == nil {
		s.cellTips[key] = &ui.Tooltip{}
	}
	pop := th.On(th.Popover)
	tip := th.TooltipCard(s.root, s.cellTips[key], func(gtx C) D {
		gtx.Constraints.Max.X = gtx.Dp(usageReasonW)
		return ui.Stack(0.5,
			pop.Text(ui.TextXS, row.missing).Weight(font.Medium).Wrapped().Layout,
			pop.Text(ui.TextXS, row.why).Muted().Wrapped().Layout,
		)(gtx)
	})
	return ui.AlignEnd(func(gtx C) D { return tip.Layout(gtx, dash) })
}
