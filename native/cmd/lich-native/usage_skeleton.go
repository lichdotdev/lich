package main

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// skeleton is the report while its first read is out: the totals, the chart,
// the tabs, whose labels are already known, and rows down to the bottom.
func (s *usageScreen) skeleton(gtx C, th *ui.Theme, in usageInput) D {
	stats := func(gtx C) D {
		cell := func(label, value, note string) ui.WrapChild {
			under := usageNote(th, " ")
			if note != "" {
				under = usageSkeletonBar(th, th.Text(ui.Text2XS, note))
			}
			return ui.WrapItem(ui.Stack(1,
				th.Text(ui.TextXS, i18n.T(label)).Muted().Layout,
				usageSkeletonBar(th, th.Text(usageStatSize, value).Weight(font.SemiBold)),
				under,
			))
		}
		sample := i18n.Args{"count": usageSkeletonCount}
		return usageStatsWrap.Layout(gtx,
			cell("usage.stat.cost", usageMoney(412.80), i18n.T("usage.stat.unpriced", sample)),
			cell("usage.stat.tokens", usageCount(44_300_000), i18n.T("usage.stat.uncounted", sample)),
			cell("usage.stat.sessions", "126", ""),
			cell("usage.stat.handsOn", usageHandsOn(113_400), ""),
		)
	}
	axis := func(gtx C) D {
		from, to := usageRange(time.Now(), s.period)
		date := func(day time.Time) layout.FlexChild {
			return layout.Rigid(usageSkeletonBar(th, th.Text(ui.Text2XS, usageDate(day)).Mono()))
		}
		return layout.Flex{}.Layout(gtx, date(from), ui.FlexSpace(), date(to))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(stats), ui.VGap(7),
		layout.Rigid(func(gtx C) D { return s.skeletonBars(gtx, th) }), ui.VGap(2),
		layout.Rigid(axis), ui.VGap(6),
		layout.Rigid(func(gtx C) D { return s.tabsList(gtx, th) }), ui.VGap(8),
		layout.Flexed(1, func(gtx C) D { return s.skeletonRows(gtx, th, in.plans) }),
	)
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

// skeletonRows fills what is left with rows, or, where the plans stack under the
// table, a few rows and the plans, which are read already.
func (s *usageScreen) skeletonRows(gtx C, th *ui.Theme, plans []usageAccount) D {
	row := func(gtx C, _ int) D { return usageSkeletonRow(gtx, th) }
	if len(plans) == 0 {
		return ui.SkeletonFill{MaxRows: usageSkeletonRows}.Layout(gtx, row)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return ui.SkeletonFill{MaxRows: usageSkeletonStacked}.Layout(gtx, row) }),
		ui.VGap(6),
		layout.Flexed(1, func(gtx C) D {
			// The plans run past the foot as they do in the list: cut, never
			// squeezed into what is left.
			size := gtx.Constraints.Max
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, unboundedHeight
			s.plansColumn(th, plans)(gtx)
			return D{Size: size}
		}),
	)
}

// usageSkeletonHeights are the shares of the chart its bars take in turn.
var usageSkeletonHeights = []float32{0.35, 0.55, 0.7, 0.3, 0.45, 0.8, 0.6}

// skeletonBars is a bar per day of the period picked.
func (s *usageScreen) skeletonBars(gtx C, th *ui.Theme) D {
	h, full := gtx.Dp(usageBarsH), gtx.Constraints.Max.X
	gap := min(gtx.Dp(usageBarGap), full/max(s.period, 1)/4)
	for i := range s.period {
		x, next := i*(full+gap)/s.period, (i+1)*(full+gap)/s.period
		bh := int(float32(h) * usageSkeletonHeights[i%len(usageSkeletonHeights)])
		cell := gtx
		cell.Constraints = layout.Exact(image.Pt(next-x-gap, bh))
		at := op.Offset(image.Pt(x, h-bh)).Push(gtx.Ops)
		th.Skeleton(0, gtx.Metric.PxToDp(bh)).Layout(cell)
		at.Pop()
	}
	return D{Size: image.Pt(full, h)}
}

// usageSkeletonRows bounds the rows of a window of any height, and
// usageSkeletonStacked is how many stand over the plans.
const (
	// usageSkeletonCount stands for the sessions and providers the notes name.
	usageSkeletonCount   = 3
	usageSkeletonRows    = 64
	usageSkeletonStacked = 3
	unboundedHeight      = 1 << 20
)

// usageSkeletonRow is usageRowLine with a bar in every column.
func usageSkeletonRow(gtx C, th *ui.Theme) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)))
	line := func(w unit.Dp) layout.Widget { return th.SkeletonBar(w, ui.RowHeight, ui.Space(2.5)).Layout }
	cells := []layout.FlexChild{
		layout.Rigid(th.SkeletonBar(ui.Space(3.5), ui.RowHeight, ui.Space(3.5)).Layout),
		ui.Gap(2),
		layout.Flexed(1, ui.Spanning(line(ui.Space(24)))),
		ui.Gap(2),
		ui.FixedColumn(usageShareW, line(usageShareW)),
	}
	for range 3 {
		cells = append(cells, ui.Gap(2), ui.FixedColumn(usageFigureW, ui.AlignEnd(line(ui.Space(10)))))
	}
	return layout.Flex{}.Layout(gtx, cells...)
}
