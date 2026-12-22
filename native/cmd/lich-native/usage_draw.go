package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	usageStatSize = unit.Sp(22)
	usageBarsH    = unit.Dp(150)
	usageBarGap   = ui.Space(1)
	usageShareW   = unit.Dp(140)
	usageFigureW  = unit.Dp(90)
	// usageBotMarkW is a bot's look on its row.
	usageBotMarkW = ui.Space(5.5)
	usageTipW     = unit.Dp(180)
	usageReasonW  = unit.Dp(290)
	// usageBarRoom is the body's right padding, which the scroll bar takes so
	// it stands on the island's edge, clear of the figures.
	usageBarRoom = ui.Space(4)
)

// usage tabs, in the order the tabs list shows them.
const (
	usageByProvider = iota
	usageByProject
	usageByModel
	usageByBot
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

// report is the figures of a loaded report, scrolling as one column.
func (s *usageScreen) report(gtx C, th *ui.Theme, r api.UsageReport, in usageInput) D {
	from, to := usageRange(time.Now(), s.period)
	days := usageDays(r.Days, from, to)
	rows := s.rows(th, r, in)
	weigh, cols := usageWeight(r), s.columns(th, r)
	parts := []layout.Widget{
		func(gtx C) D { return s.stats(gtx, th, r) },
		func(gtx C) D { return s.bars(gtx, th, r, days) },
		func(gtx C) D { return usageAxis(gtx, th, from, to) },
		func(gtx C) D { return s.tabsList(gtx, th) },
		func(gtx C) D { return usageHeads(gtx, th, cols) },
	}
	gaps := []float32{7, 2, 6, 2, 0}
	for _, row := range rows {
		parts = append(parts, func(gtx C) D {
			return usageRowLine(gtx, th, row, usageShare(weigh(row.UsageFigures), weigh(r.Total)), cols)
		})
		gaps = append(gaps, 0)
	}
	if len(rows) == 0 {
		parts = append(parts, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
			return layout.W.Layout(gtx, th.Text(ui.TextSM, s.noRows()).Muted().Layout)
		})
		gaps = append(gaps, 0)
	}
	if rest := usageBotsRest(r); s.tabs.Selected == usageByBot && len(rows) > 0 && rest != "" {
		note := th.Text(ui.TextXS, rest).Muted()
		parts = append(parts, func(gtx C) D {
			return layout.Inset{Top: ui.Space(2)}.Layout(gtx, note.Layout)
		})
		gaps = append(gaps, 0)
	}
	if len(in.plans) > 0 {
		gaps[len(gaps)-1] = 6
		parts, gaps = append(parts, s.plansColumn(th, in.plans)), append(gaps, 0)
	}
	list, wide := th.ThinScrollArea(&s.list), gtx
	wide.Constraints.Max.X += gtx.Dp(usageBarRoom)
	d := list.Layout(wide, len(parts), func(gtx C, i int) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Right: usageBarRoom, Bottom: ui.Space(gaps[i])}.Layout(gtx, parts[i])
	})
	d.Size.X = gtx.Constraints.Max.X
	return d
}

// noRows is what a tab with no row says. Every session has a provider and a
// project, so only Model and Bot can be empty in a period with sessions.
func (s *usageScreen) noRows() string {
	if s.tabs.Selected == usageByModel {
		return i18n.T("usage.model.none")
	}
	return i18n.T("usage.bots.none")
}

// usageStatsWrap lays the totals, loaded or still read: a body too narrow for
// the four in a line breaks them into two.
var usageStatsWrap = ui.Wrap{GapX: ui.Space(14), GapY: ui.Space(4), ContentStart: true}

// stats is the four totals, each with the line that says what it leaves out.
func (s *usageScreen) stats(gtx C, th *ui.Theme, r api.UsageReport) D {
	cost := usageCostStat(th, r)
	switch {
	case !r.Readout:
		cost = usageNoCostStat(th, func(gtx C) D { return th.HoverLink(gtx, &s.count, i18n.T("usage.costOff.count")) })
	case !usageCostShown(r):
		cost = usageNoCostStat(th, usageNote(th, usageUnpricedNote(r)))
	}
	tokensNote := ""
	if n := len(usageUncounted(r.Providers)); n > 0 {
		tokensNote = i18n.T("usage.stat.uncounted", i18n.Args{"count": n})
	}
	t := r.Total
	return usageStatsWrap.Layout(gtx,
		ui.WrapItem(cost),
		ui.WrapItem(usageStat(th, i18n.T("usage.stat.tokens"), usageCount(usageTokens(t)), tokensNote)),
		ui.WrapItem(usageStat(th, i18n.T("usage.stat.sessions"), strconv.Itoa(t.Sessions), "")),
		ui.WrapItem(usageStat(th, i18n.T("usage.stat.handsOn"), usageHandsOn(t.HandsOnSeconds), "")),
	)
}

// usageCostStat is the cost total: missing unpriced sessions, it is a floor.
func usageCostStat(th *ui.Theme, r api.UsageReport) layout.Widget {
	return usageStat(th, i18n.T("usage.stat.cost"), usageMoney(r.Total.CostUSD), usageUnpricedNote(r))
}

// usageUnpricedNote says how many sessions the cost leaves out, "" when none.
func usageUnpricedNote(r api.UsageReport) string {
	if n := usageUnpriced(r.Providers); n > 0 {
		return i18n.T("usage.stat.unpriced", i18n.Args{"count": n})
	}
	return ""
}

// usageNote is the line under a total saying what it leaves out.
func usageNote(th *ui.Theme, text string) layout.Widget {
	return th.Text(ui.Text2XS, text).In(th.Dim()).Layout
}

// usageNoCostStat stands in for the cost total while there is none to show,
// with under where a total's note goes.
func usageNoCostStat(th *ui.Theme, under layout.Widget) layout.Widget {
	return ui.Stack(1,
		th.Text(ui.TextXS, i18n.T("usage.stat.cost")).Muted().Layout,
		th.Text(usageStatSize, "—").Weight(font.SemiBold).Muted().Layout,
		under,
	)
}

func usageStat(th *ui.Theme, label, value, note string) layout.Widget {
	lines := []layout.Widget{
		th.Text(ui.TextXS, label).Muted().Layout,
		th.Text(usageStatSize, value).Weight(font.SemiBold).Layout,
	}
	// A total with no note keeps its line, so Wrap, which centres, leaves the
	// labels of a line level.
	lines = append(lines, usageNote(th, cmp.Or(note, " ")))
	return ui.Stack(1, lines...)
}

// bars is a column per day, as tall as its share of the heaviest day; the
// one under the pointer lights and names its day's figures.
func (s *usageScreen) bars(gtx C, th *ui.Theme, r api.UsageReport, days []api.UsageGroup) D {
	n := len(days)
	for len(s.dayClicks) < n {
		s.dayClicks = append(s.dayClicks, ui.Clickable{})
		s.dayTips = append(s.dayTips, ui.Tooltip{})
	}
	weigh, top := usageWeight(r), 0.0
	for _, d := range days {
		top = max(top, weigh(d.UsageFigures))
	}
	h, full := gtx.Dp(usageBarsH), gtx.Constraints.Max.X
	gap := min(gtx.Dp(usageBarGap), full/max(n, 1)/4)
	// A day at rest is the gauges' track.
	rest := th.Over(th.Border)
	for i, d := range days {
		// Each bar starts where its share of the width does, so the rounding
		// spreads over the bars rather than leaving a strip at the right.
		x, next := i*(full+gap)/n, (i+1)*(full+gap)/n
		cell := gtx
		cell.Constraints = layout.Exact(image.Pt(next-x-gap, h))
		ink := rest
		if s.dayClicks[i].Hovered() {
			ink = th.Foreground
		}
		tip := th.TooltipCard(s.root, &s.dayTips[i], usageDayTip(th, r, d))
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		tip.Layout(cell, func(gtx C) D {
			return s.dayClicks[i].Layout(gtx, func(gtx C) D {
				usageBar(gtx, weigh(d.UsageFigures), top, ink)
				return D{Size: gtx.Constraints.Min}
			})
		})
		at.Pop()
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

// usageBar fills a share of gtx's height from its foot, at least a hairline
// for a day that spent anything.
func usageBar(gtx C, weight, top float64, c color.NRGBA) {
	if weight <= 0 || top <= 0 {
		return
	}
	size := gtx.Constraints.Min
	bh := max(int(float64(size.Y)*weight/top), gtx.Dp(1))
	r := min(gtx.Dp(ui.RadiusSM)/2, bh/2)
	box := image.Rect(0, size.Y-bh, size.X, size.Y)
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(box, r).Op(gtx.Ops))
}

// usageDayTip is a day's figures: its date, then cost while there
// is one to show, tokens and sessions.
func usageDayTip(th *ui.Theme, r api.UsageReport, d api.UsageGroup) layout.Widget {
	day, _ := time.Parse(time.DateOnly, d.Key)
	lines := []layout.Widget{th.Text(ui.TextXS, usageDate(day)).Weight(font.Medium).Layout}
	if usageCostShown(r) {
		lines = append(lines, tipRow(th, contextRow{label: i18n.T("usage.stat.cost"), value: usageMoney(d.CostUSD)}))
	}
	lines = append(lines,
		tipRow(th, contextRow{label: i18n.T("usage.stat.tokens"), value: usageCount(usageTokens(d.UsageFigures))}),
		tipRow(th, contextRow{label: i18n.T("usage.stat.sessions"), value: strconv.Itoa(d.Sessions)}),
	)
	return func(gtx C) D {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(usageTipW), gtx.Dp(usageTipW)
		return ui.Stack(1, lines...)(gtx)
	}
}

// usageAxis names the period's first and last days under the bars.
func usageAxis(gtx C, th *ui.Theme, from, to time.Time) D {
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(th.Text(ui.Text2XS, usageDate(from)).Mono().In(th.Dim()).Layout),
		ui.FlexSpace(),
		layout.Rigid(th.Text(ui.Text2XS, usageDate(to)).Mono().In(th.Dim()).Layout),
	)
}

func (s *usageScreen) tabsList(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min = image.Point{}
	return th.Tabs(&s.tabs,
		ui.TabsTrigger{Text: i18n.T("usage.tab.provider")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.project")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.model")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.bot")},
	).Layout(gtx)
}

// usageColumn is one figure the table gives every row.
type usageColumn struct {
	head  string
	width unit.Dp
	cell  func(usageRow) layout.Widget
}

// columns is the table's figures: sessions, tokens, and cost while there
// is one to show.
func (s *usageScreen) columns(th *ui.Theme, r api.UsageReport) []usageColumn {
	cols := []usageColumn{
		{i18n.T("usage.stat.sessions"), usageFigureW, func(row usageRow) layout.Widget {
			return ui.AlignEnd(th.Text(ui.TextXS, strconv.Itoa(row.Sessions)).Mono().In(th.Soft()).Layout)
		}},
		{i18n.T("usage.stat.tokens"), usageFigureW, func(row usageRow) layout.Widget {
			n := usageTokens(row.UsageFigures)
			return s.figure(th, row, "tokens", n > 0, usageCount(n))
		}},
	}
	if usageCostShown(r) {
		cols = append(cols, usageColumn{i18n.T("usage.stat.cost"), usageFigureW, func(row usageRow) layout.Widget {
			return s.figure(th, row, "cost", row.CostUSD > 0, usageMoney(row.CostUSD))
		}})
	}
	return cols
}

// usageHeads heads the table's figures.
func usageHeads(gtx C, th *ui.Theme, cols []usageColumn) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(6))))
	cells := []layout.FlexChild{ui.FlexSpace()}
	for _, c := range cols {
		cells = append(cells, ui.Gap(2), ui.FixedColumn(c.width, ui.AlignEnd(th.SectionHeading(c.head).Layout)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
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
	weigh := usageWeight(r)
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

// usageRowLine is one line of the table: its mark, name, share in percent, then
// its figures; one it has none of is a faint "—".
func usageRowLine(gtx C, th *ui.Theme, row usageRow, share int, cols []usageColumn) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)))
	cells := []layout.FlexChild{}
	if row.lead != nil {
		cells = append(cells, layout.Rigid(row.lead), ui.Gap(2))
	}
	cells = append(cells,
		layout.Flexed(1, th.Text(ui.TextSM, row.name).Truncated().Layout),
		ui.Gap(2),
		ui.FixedColumn(usageShareW, func(gtx C) D { return th.GaugeBar(gtx, share, th.Foreground) }),
	)
	for _, c := range cols {
		cells = append(cells, ui.Gap(2), ui.FixedColumn(c.width, c.cell(row)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
}

// figure is a cell's value, or a faint "—" with the row's reason on hover.
func (s *usageScreen) figure(th *ui.Theme, row usageRow, col string, has bool, value string) layout.Widget {
	if has {
		return ui.AlignEnd(th.Text(ui.TextXS, value).Mono().In(th.Soft()).Layout)
	}
	dash := th.Text(ui.TextXS, "—").Mono().In(th.Faint()).Layout
	if row.missing == "" {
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
