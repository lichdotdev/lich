package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// skeletonParts are the islands while the first read is out: what is already
// known, titles and choices, and bars where the figures land.
func (s *usageScreen) skeletonParts() usageParts {
	total := func(m usageMetric, value, note string) usagePart {
		return func(gtx C, th *ui.Theme) D {
			under := usageNote(th, " ")
			if note != "" {
				under = usageSkeletonBar(th, th.Text(ui.Text2XS, note))
			}
			return usageCardInset.Layout(gtx, ui.Stack(1,
				th.Text(ui.TextXS, m.label()).Muted().Truncated().Layout,
				usageSkeletonBar(th, th.Text(usageStatSize, value).Weight(font.SemiBold)),
				under,
			))
		}
	}
	sample := i18n.Args{"count": usageSkeletonCount}
	return usageParts{
		totals: []usagePart{
			total(usageByCost, usageMoney(412.80), i18n.T("usage.stat.unpriced", sample)),
			total(usageByTokens, usageCount(44_300_000), i18n.T("usage.stat.uncounted", sample)),
			total(usageBySessions, "126", ""),
			total(usageByHandsOn, usageHandsOn(113_400), ""),
		},
		chart:    s.skeletonChart,
		provider: skeletonProviders,
		table:    s.skeletonTable,
	}
}

// usageNote is the line under a total saying what it leaves out.
func usageNote(th *ui.Theme, text string) layout.Widget {
	return th.Text(ui.Text2XS, text).In(th.Dim()).Layout
}

// usageSkeletonBar is a bar as wide as sample, in the line sample takes.
func usageSkeletonBar(th *ui.Theme, sample ui.LabelStyle) layout.Widget {
	return func(gtx C) D {
		w := gtx.Metric.PxToDp(textWidth(gtx, sample))
		bar := th.SkeletonText(sample.Size, w)
		bar.Like = sample
		return bar.Layout(gtx)
	}
}

func (s *usageScreen) skeletonChart(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min.Y = 0
	m := s.metric
	choices := []usageMetric{usageByCost, usageByTokens, usageBySessions, usageByHandsOn}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return s.chartHead(gtx, th, i18n.T("usage.perDay", i18n.Args{"metric": m.label()}), nil, choices, m)
		}),
		ui.VGap(4),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(4), Right: ui.Space(4), Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D {
				return s.skeletonBars(gtx, th)
			})
		}),
	)
}

// usageSkeletonHeights are the shares of the chart its bars take in turn.
var usageSkeletonHeights = []float32{0.35, 0.55, 0.7, 0.3, 0.45, 0.8, 0.6}

// skeletonBars is a bar per column of the period picked, as tall with the
// dates' room as the plot.
func (s *usageScreen) skeletonBars(gtx C, th *ui.Theme) D {
	n := s.period
	if n > usageDailyMost {
		n = (n + usageWeekDays - 1) / usageWeekDays
	}
	// The plot's rooms: half a value's line over it, a date's line under it.
	pad := usageLineHeight(gtx, th.Text(ui.Text2XS, "0").Mono()) / 2
	line := usageLineHeight(gtx, th.Text(ui.Text2XS, usageDate(usageEpoch)).Mono())
	h, full := gtx.Dp(usagePlotH), gtx.Constraints.Max.X
	for i := range n {
		x, next := i*full/n, (i+1)*full/n
		bar := max(min(gtx.Dp(usageBarWideW), (next-x)*2/3), 1)
		bh := int(float32(h) * usageSkeletonHeights[i%len(usageSkeletonHeights)])
		at := op.Offset(image.Pt(x+(next-x-bar)/2, pad+h-bh)).Push(gtx.Ops)
		cell := gtx
		cell.Constraints = layout.Exact(image.Pt(bar, bh))
		th.Skeleton(0, gtx.Metric.PxToDp(bh)).Layout(cell)
		at.Pop()
	}
	return D{Size: image.Pt(full, pad+h+gtx.Dp(ui.Space(2))+line)}
}

func skeletonProviders(gtx C, th *ui.Theme) D {
	return usageSection(gtx, th, i18n.T("usage.byProvider"), func(gtx C) D {
		row := func(gtx C) D { return th.SkeletonBar(ui.Space(24), ui.RowHeight, ui.Space(2.5)).Layout(gtx) }
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Center.Layout(gtx, th.SkeletonCircle(usageRingSize).Layout)
				})
			}),
			layout.Rigid(ui.Stack(0, row, row, row)),
		)
	})
}

// skeletonTable is the tabs, whose labels are known, and rows to the foot.
func (s *usageScreen) skeletonTable(gtx C, th *ui.Theme) D {
	height := gtx.Constraints.Min.Y
	gtx.Constraints.Min.Y = 0
	d := usageTableInset.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return s.tableHead(gtx, th, func(C) []usageColumn { return nil }) }),
			ui.VGap(1.5),
			layout.Rigid(func(gtx C) D {
				top := gtx.Dp(ui.RowHeight) + gtx.Dp(ui.Space(1.5)) + gtx.Dp(usageTableInset.Top) + gtx.Dp(usageTableInset.Bottom)
				gtx.Constraints.Max.Y = max(height-top, usageSkeletonLeast*gtx.Dp(ui.RowHeight))
				return ui.SkeletonFill{MaxRows: usageSkeletonRows}.Layout(gtx, func(gtx C, _ int) D {
					return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D { return usageSkeletonRow(gtx, th) })
				})
			}),
		)
	})
	d.Size.Y = max(d.Size.Y, height)
	return d
}

// usageSkeletonRows bounds the rows of a window of any height, and
// usageSkeletonLeast is how many stand in one too short to fill.
const (
	// usageSkeletonCount stands for the sessions and providers the notes name.
	usageSkeletonCount = 3
	usageSkeletonRows  = 64
	usageSkeletonLeast = 3
	unboundedHeight    = 1 << 20
)

// usageSkeletonRow is usageRowLine with a bar in every column.
func usageSkeletonRow(gtx C, th *ui.Theme) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)))
	line := func(w unit.Dp) layout.Widget { return th.SkeletonBar(w, ui.RowHeight, ui.Space(2.5)).Layout }
	cells := []layout.FlexChild{layout.Flexed(1, ui.Spanning(line(ui.Space(24))))}
	for range 3 {
		cells = append(cells, ui.Gap(3), ui.FixedColumn(usageFigureW, ui.AlignEnd(line(ui.Space(10)))))
	}
	return layout.Flex{}.Layout(gtx, cells...)
}
