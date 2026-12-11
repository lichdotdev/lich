package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	usageStatSize  = unit.Sp(24)
	usageBarsH     = unit.Dp(150)
	usageBarGap    = unit.Dp(4)
	usageRowH      = unit.Dp(36)
	usageShareW    = unit.Dp(140)
	usageSessionsW = unit.Dp(80)
	usageFigureW   = unit.Dp(90)
	usageTipW      = unit.Dp(180)
	usageReasonW   = unit.Dp(290)
)

// usageBarRest is how far toward the muted ink a day's bar at rest is mixed
// from the ground: gray enough to read, quieter than the hovered one.
const usageBarRest = 0.45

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
	parts := []layout.Widget{
		func(gtx C) D { return usageStats(gtx, th, r) },
		func(gtx C) D { return s.bars(gtx, th, days, r.Tokens) },
		func(gtx C) D { return usageAxis(gtx, th, from, to) },
		func(gtx C) D { return s.tabsList(gtx, th) },
		func(gtx C) D { return usageColumns(gtx, th) },
	}
	gaps := []float32{8, 2, 8, 3, 0}
	for _, row := range rows {
		parts = append(parts, func(gtx C) D { return s.row(gtx, th, row, r.Total.CostUSD, r.Tokens) })
		gaps = append(gaps, 0)
	}
	if len(rows) == 0 {
		parts = append(parts, func(gtx C) D {
			return layout.Inset{Left: ui.Space(1.5)}.Layout(gtx, th.Text(ui.TextSM, i18n.T("usage.bots.none")).Muted().Layout)
		})
		gaps = append(gaps, 0)
	}
	if other := r.Total.CostUSD - usageBotsCost(r.Bots); s.tabs.Selected == usageByBot && len(rows) > 0 && usageMoney(other) != usageMoney(0) {
		note := th.Text(ui.TextXS, i18n.T("usage.bots.rest", i18n.Args{"cost": usageMoney(other)})).Muted()
		parts = append(parts, func(gtx C) D {
			return layout.Inset{Top: ui.Space(2), Left: ui.Space(1.5)}.Layout(gtx, note.Layout)
		})
		gaps = append(gaps, 0)
	}
	list := th.ScrollArea(&s.list)
	list.AnchorStrategy = material.Overlay
	return list.Layout(gtx, len(parts), func(gtx C, i int) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Bottom: ui.Space(gaps[i])}.Layout(gtx, parts[i])
	})
}

// usageStats is the four totals, each with the line that says what it leaves
// out: a cost total missing unpriced sessions is a floor.
func usageStats(gtx C, th *ui.Theme, r api.UsageReport) D {
	costNote := ""
	if n := usageUnpriced(r.Providers); n > 0 {
		costNote = i18n.T("usage.stat.unpriced", i18n.Args{"count": n})
	}
	tokens, tokensNote := usageTokenText(r.Tokens, usageTokens(r.Total)), ""
	if n := len(usageUncounted(r.Providers)); r.Tokens && n > 0 {
		tokensNote = i18n.T("usage.stat.uncounted", i18n.Args{"count": n})
	}
	t := r.Total
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(usageStat(th, i18n.T("usage.stat.cost"), usageMoney(t.CostUSD), costNote)),
		ui.Gap(14),
		layout.Rigid(usageStat(th, i18n.T("usage.stat.tokens"), tokens, tokensNote)),
		ui.Gap(14),
		layout.Rigid(usageStat(th, i18n.T("usage.stat.sessions"), strconv.Itoa(t.Sessions), "")),
		ui.Gap(14),
		layout.Rigid(usageStat(th, i18n.T("usage.stat.handsOn"), usageHandsOn(t.HandsOnSeconds), "")),
	)
}

func usageStat(th *ui.Theme, label, value, note string) layout.Widget {
	lines := []layout.Widget{
		th.Text(ui.TextXS, label).Muted().Layout,
		th.Text(usageStatSize, value).Weight(font.SemiBold).Layout,
	}
	if note != "" {
		lines = append(lines, th.Text(ui.TextXS, note).Muted().Layout)
	}
	return ui.Stack(1, lines...)
}

// bars is a column per day, as tall as its share of the costliest day; the
// one under the pointer lights and names its day's figures.
func (s *usageScreen) bars(gtx C, th *ui.Theme, days []api.UsageGroup, recorded bool) D {
	n := len(days)
	for len(s.dayClicks) < n {
		s.dayClicks = append(s.dayClicks, ui.Clickable{})
		s.dayTips = append(s.dayTips, ui.Tooltip{})
	}
	top := 0.0
	for _, d := range days {
		top = max(top, d.CostUSD)
	}
	h, full := gtx.Dp(usageBarsH), gtx.Constraints.Max.X
	gap := min(gtx.Dp(usageBarGap), full/max(n, 1)/4)
	rest := ui.MixOKLab(th.Background, th.MutedForeground, usageBarRest)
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
		tip := th.TooltipCard(s.root, &s.dayTips[i], usageDayTip(th, d, recorded))
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		tip.Layout(cell, func(gtx C) D {
			return s.dayClicks[i].Layout(gtx, func(gtx C) D {
				usageBar(gtx, d.CostUSD, top, ink)
				return D{Size: gtx.Constraints.Min}
			})
		})
		at.Pop()
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

// usageBar fills a share of gtx's height from its foot, at least a hairline
// for a day that spent anything.
func usageBar(gtx C, cost, top float64, c color.NRGBA) {
	if cost <= 0 || top <= 0 {
		return
	}
	size := gtx.Constraints.Min
	bh := max(int(float64(size.Y)*cost/top), gtx.Dp(1))
	r := min(gtx.Dp(ui.RadiusSM)/2, bh/2)
	box := image.Rect(0, size.Y-bh, size.X, size.Y)
	paint.FillShape(gtx.Ops, c, clip.RRect{Rect: box, NE: r, NW: r}.Op(gtx.Ops))
}

// usageDayTip is a day's figures: its date, then cost, tokens and sessions.
func usageDayTip(th *ui.Theme, d api.UsageGroup, recorded bool) layout.Widget {
	day, _ := time.Parse(time.DateOnly, d.Key)
	return func(gtx C) D {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(usageTipW), gtx.Dp(usageTipW)
		return ui.Stack(1,
			th.Text(ui.TextXS, usageDate(day)).Weight(font.Medium).Layout,
			tipRow(th, contextRow{label: i18n.T("usage.stat.cost"), value: usageMoney(d.CostUSD)}),
			tipRow(th, contextRow{label: i18n.T("usage.stat.tokens"), value: usageTokenText(recorded, usageTokens(d.UsageFigures))}),
			tipRow(th, contextRow{label: i18n.T("usage.stat.sessions"), value: strconv.Itoa(d.Sessions)}),
		)(gtx)
	}
}

// usageAxis names the period's first and last days under the bars.
func usageAxis(gtx C, th *ui.Theme, from, to time.Time) D {
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, usageDate(from)).Muted().Layout),
		layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
		layout.Rigid(th.Text(ui.TextXS, usageDate(to)).Muted().Layout),
	)
}

func (s *usageScreen) tabsList(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min = image.Point{}
	tabs := th.Tabs(&s.tabs,
		ui.TabsTrigger{Text: i18n.T("usage.tab.provider")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.project")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.model")},
		ui.TabsTrigger{Text: i18n.T("usage.tab.bot")},
	)
	tabs.Variant = ui.TabsVariantLine
	return tabs.Layout(gtx)
}

// usageColumns heads the table's figures.
func usageColumns(gtx C, th *ui.Theme) D {
	head := func(key string) layout.Widget {
		return ui.AlignEnd(th.Text(ui.Text2XS, strings.ToUpper(i18n.T(key))).Weight(font.SemiBold).Muted().Layout)
	}
	return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
			ui.FixedColumn(usageSessionsW, head("usage.stat.sessions")),
			ui.Gap(2.5),
			ui.FixedColumn(usageFigureW, head("usage.stat.tokens")),
			ui.Gap(2.5),
			ui.FixedColumn(usageFigureW, head("usage.stat.cost")),
		)
	})
}

// rows is the tab's breakdown, the costliest first.
func (s *usageScreen) rows(th *ui.Theme, r api.UsageReport, in usageInput) []usageRow {
	var rows []usageRow
	switch s.tabs.Selected {
	case usageByProvider:
		for _, g := range r.Providers {
			rows = append(rows, usageProviderRow(th, g, in.name(g.Key), r.Tokens))
		}
	case usageByProject:
		for _, g := range r.Projects {
			rows = append(rows, usageRow{key: g.Key, name: cmp.Or(g.Name, g.Key), UsageFigures: g.UsageFigures})
		}
	case usageByModel:
		for _, g := range r.Models {
			// Hands-on time is filed with no model: a nameless row with
			// nothing else is that time alone, which this tab is not about.
			if g.Key == "" && g.CostUSD == 0 && usageTokens(g.UsageFigures) == 0 {
				continue
			}
			rows = append(rows, usageRow{key: g.Key, name: cmp.Or(g.Key, i18n.T("usage.model.unnamed")), UsageFigures: g.UsageFigures})
		}
	case usageByBot:
		for _, g := range r.Bots {
			rows = append(rows, usageBotRow(g, in.look(g.Key)))
		}
	}
	slices.SortStableFunc(rows, func(a, b usageRow) int {
		return cmp.Or(cmp.Compare(b.CostUSD, a.CostUSD), cmp.Compare(b.Sessions, a.Sessions))
	})
	return rows
}

// usageProviderRow is a provider's line. A provider that filed no dollars, or
// dollars and no tokens, says which and why on the "—".
func usageProviderRow(th *ui.Theme, g api.UsageGroup, name string, recorded bool) usageRow {
	row := usageRow{key: g.Key, name: name, UsageFigures: g.UsageFigures,
		lead: func(gtx C) D { return providerGlyph(gtx, th, g.Key, ui.Space(3.5), markPixel) }}
	switch {
	case g.Key == shellKind:
		row.name = i18n.T("usage.provider.shell")
	case g.CostUSD == 0 && usageTokens(g.UsageFigures) > 0:
		row.missing, row.why = i18n.T("usage.missing.unpriced", i18n.Args{"provider": name}), i18n.T("usage.missing.unpricedWhy")
	case g.Key == kiroKind:
		row.missing, row.why = i18n.T("usage.missing.nothing", i18n.Args{"provider": name}), i18n.T("usage.missing.credits")
	case g.CostUSD == 0:
		row.missing, row.why = i18n.T("usage.missing.nothing", i18n.Args{"provider": name}), i18n.T("usage.missing.handsOnOnly")
	case recorded && usageTokens(g.UsageFigures) == 0:
		row.missing, row.why = i18n.T("usage.missing.tokens", i18n.Args{"provider": name}), i18n.T("usage.missing.reportedCost")
	}
	return row
}

// usageBotRow is a bot's line, drawn as its look still; a bot deleted since
// has no look left and stands bare.
func usageBotRow(g api.UsageGroup, look string) usageRow {
	row := usageRow{key: g.Key, name: cmp.Or(g.Name, g.Key), UsageFigures: g.UsageFigures}
	if look != "" {
		row.lead = lookWidget(look, botPose{name: poseIdle, still: true}, ui.Space(5.5))
	}
	return row
}

// row is one line of the table: its mark, name, share of the cost, then its
// sessions, tokens and cost; a figure it has none of is a muted "—".
func (s *usageScreen) row(gtx C, th *ui.Theme, row usageRow, total float64, recorded bool) D {
	tokens := row
	if !recorded {
		tokens.missing = ""
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(usageRowH)))
	cells := []layout.FlexChild{}
	if row.lead != nil {
		cells = append(cells, layout.Rigid(row.lead), ui.Gap(2.5))
	}
	cells = append(cells,
		layout.Flexed(1, th.Text(ui.TextSM, row.name).Truncated().Layout),
		ui.Gap(2.5),
		ui.FixedColumn(usageShareW, func(gtx C) D { return th.GaugeBar(gtx, usageShare(row.CostUSD, total), th.MutedForeground) }),
		ui.Gap(2.5),
		ui.FixedColumn(usageSessionsW, ui.AlignEnd(th.Text(ui.TextSM, strconv.Itoa(row.Sessions)).Mono().Muted().Layout)),
		ui.Gap(2.5),
		ui.FixedColumn(usageFigureW, s.figure(th, tokens, "tokens", recorded && usageTokens(row.UsageFigures) > 0, usageCount(usageTokens(row.UsageFigures)))),
		ui.Gap(2.5),
		ui.FixedColumn(usageFigureW, s.figure(th, row, "cost", row.CostUSD > 0, usageMoney(row.CostUSD))),
	)
	return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
	})
}

// figure is a cell's value, or a muted "—" with the row's reason on hover.
func (s *usageScreen) figure(th *ui.Theme, row usageRow, col string, has bool, value string) layout.Widget {
	if has {
		return ui.AlignEnd(th.Text(ui.TextSM, value).Mono().Layout)
	}
	dash := th.Text(ui.TextSM, "—").Mono().Muted().Layout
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
