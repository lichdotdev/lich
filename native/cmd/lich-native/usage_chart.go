package main

import (
	"image"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// usagePlotH is the height the tallest bar of the chart can reach.
	usagePlotH = unit.Dp(228)
	// A bar's widest, thinner where a period has a bar a day.
	usageBarPairW = ui.Space(2.5)
	usageBarLoneW = unit.Dp(14)
	usageBarWideW = unit.Dp(22)
	usageYMin     = unit.Dp(30)
	usageTipW     = unit.Dp(180)
)

const (
	// usageGridSteps is how many steps the value axis is cut into.
	usageGridSteps = 3
	// usageAxisDates is the most dates under the chart.
	usageAxisDates = 5
	// usageFewBars is how few bars are wide enough apart to be drawn wider.
	usageFewBars = 13
)

// chart is the island of bars: its head, then the plot.
func (s *usageScreen) chart(read usageRead) usagePart {
	return func(gtx C, th *ui.Theme) D {
		key := s.memoKey(gtx, th, read, "")
		return s.chartMemo.Layout(gtx, key, func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			choices := usageMetrics(read.report)
			m := s.metricFor(read.report)
			buckets := read.buckets()
			title := "usage.perDay"
			if read.weeks != nil {
				title = "usage.perWeek"
			}
			head := 0
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					var legend layout.Widget
					if slices.ContainsFunc(buckets, func(b usageBucket) bool { return b.compared }) {
						legend = usageLegend(th, read.days())
					}
					d := s.chartHead(gtx, th, i18n.T(title, i18n.Args{"metric": m.label()}), legend, choices, m)
					head = d.Size.Y
					return d
				}),
				ui.VGap(4),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: ui.Space(4), Right: ui.Space(4), Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D {
						return s.plot(gtx, th, buckets, m, read.days(), head+gtx.Dp(ui.Space(4)))
					})
				}),
			)
		})
	}
}

// chartHead is the chart's title, legend and choice of what it counts. Short
// of room the legend goes first, then the choice takes a line of its own.
func (s *usageScreen) chartHead(gtx C, th *ui.Theme, title string, legend layout.Widget, choices []usageMetric, m usageMetric) D {
	triggers := make([]ui.TabsTrigger, len(choices))
	for i, c := range choices {
		triggers[i] = ui.TabsTrigger{Text: c.label()}
	}
	s.metricTabs.Selected = slices.Index(choices, m)
	toggle := func(gtx C) D {
		tabs := th.Tabs(&s.metricTabs, triggers...)
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
		d := tabs.Layout(gtx)
		if s.metricTabs.Changed() {
			s.metric = choices[s.metricTabs.Selected]
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
	return layout.Inset{Top: ui.Space(2), Left: ui.Space(4), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		name := th.Text(ui.TextSM, title).Weight(font.SemiBold).Truncated()
		tabs := th.Tabs(&s.metricTabs, triggers...)
		need := textWidth(gtx, name) + gtx.Dp(ui.Space(3)) + tabs.NaturalWidth(gtx)
		if need > gtx.Constraints.Max.X {
			return ui.Stack(2, usageTitle(th, title), toggle)(gtx)
		}
		line := []layout.FlexChild{layout.Rigid(name.Layout), ui.FlexSpace()}
		if legend != nil && need+drawnWidth(gtx, legend)+gtx.Dp(ui.Space(4)) <= gtx.Constraints.Max.X {
			line = append(line, layout.Rigid(legend), ui.Gap(4))
		}
		line = append(line, layout.Rigid(toggle))
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, line...)
	})
}

// drawnWidth is how wide w would stand, drawing nothing.
func drawnWidth(gtx C, w layout.Widget) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(unboundedHeight, gtx.Constraints.Max.Y)}
	macro := op.Record(gtx.Ops)
	d := w(gtx)
	macro.Stop()
	return d.Size.X
}

// usageLegend names the two bars.
func usageLegend(th *ui.Theme, days int) layout.Widget {
	entry := func(fill func(*ui.Theme) layout.Widget, text string) layout.Widget {
		return ui.Row(1.5, fill(th), th.Text(ui.TextXS, text).Muted().Layout)
	}
	square := func(before bool) func(*ui.Theme) layout.Widget {
		return func(th *ui.Theme) layout.Widget {
			return func(gtx C) D {
				c := th.Foreground
				if before {
					c = usageBeforeInk(th)
				}
				box := image.Pt(gtx.Dp(ui.Space(2)), gtx.Dp(ui.Space(2)))
				paint.FillShape(gtx.Ops, c, clip.UniformRRect(image.Rectangle{Max: box}, gtx.Dp(ui.RadiusSM)/2).Op(gtx.Ops))
				return D{Size: box}
			}
		}
	}
	return ui.Row(3,
		entry(square(false), i18n.T("usage.thisPeriod")),
		entry(square(true), i18n.T("usage.daysBefore", i18n.Args{"count": days})),
	)
}

// plot is the value axis, a column of bars per bucket, the one under the
// pointer lit and naming its figures, and the dates. under is how far down
// its island the plot starts.
func (s *usageScreen) plot(gtx C, th *ui.Theme, buckets []usageBucket, m usageMetric, days, under int) D {
	n := len(buckets)
	for len(s.dayClicks) < n {
		s.dayClicks = append(s.dayClicks, ui.Clickable{})
		s.dayTips = append(s.dayTips, ui.Tooltip{})
	}
	top, compared := 0.0, false
	for _, b := range buckets {
		top = max(top, m.of(b.now))
		if b.compared {
			compared = true
			top = max(top, m.of(b.before))
		}
	}
	step := m.step(int64(math.Ceil(top / usageGridSteps)))
	top = float64(step * usageGridSteps)

	value := func(i int) ui.LabelStyle {
		return th.Text(ui.Text2XS, m.axis(step*int64(i), step)).Mono().In(th.Dim())
	}
	yW := gtx.Dp(usageYMin)
	for i := range usageGridSteps + 1 {
		yW = max(yW, textWidth(gtx, value(i)))
	}
	line := usageLineHeight(gtx, value(0))
	pad, h := line/2, gtx.Dp(usagePlotH)
	left := yW + gtx.Dp(ui.Space(3))
	w := max(gtx.Constraints.Max.X-left, 0)

	grid := th.Over(ui.Alpha(th.Foreground, usageGridAlpha))
	for i := range usageGridSteps + 1 {
		y := pad + h*(usageGridSteps-i)/usageGridSteps
		label := value(i)
		at := op.Offset(image.Pt(0, y-pad)).Push(gtx.Ops)
		cell := gtx
		cell.Constraints = layout.Constraints{Max: image.Pt(yW, line)}
		label.Layout(cell)
		at.Pop()
		paint.FillShape(gtx.Ops, grid, clip.Rect(image.Rect(left, y, left+w, y+max(gtx.Dp(1), 1))).Op())
	}

	for i, b := range buckets {
		// Each column starts where its share of the width does, so the rounding
		// spreads over them rather than leaving a strip at the right.
		x, next := i*w/n, (i+1)*w/n
		cell := gtx
		cell.Constraints = layout.Exact(image.Pt(next-x, h))
		tip := th.TooltipCard(s.root, &s.dayTips[i], usageBarTip(th, m, b, days)).AtStart()
		tip.Side = ui.SideLeft
		// The card stands at the plot's top beside its column, and never leaves
		// the island, or what of it is scrolled into view.
		column := gtx.Dp(ui.Space(4)) + left + x
		tip.Within = image.Rect(-column, max(s.above-under-pad, -under-pad), w+left+2*gtx.Dp(ui.Space(4))-column, unboundedHeight)
		hovered := s.dayClicks[i].Hovered()
		at := op.Offset(image.Pt(left+x, pad)).Push(gtx.Ops)
		tip.Layout(cell, func(gtx C) D {
			return s.dayClicks[i].Layout(gtx, func(gtx C) D {
				size := gtx.Constraints.Min
				if hovered {
					paint.FillShape(gtx.Ops, th.Raised(), clip.Rect{Max: size}.Op())
				}
				usageColumnBars(gtx, th, b, m, top, compared, n)
				return D{Size: size}
			})
		})
		at.Pop()
	}
	height := pad + h
	dates := op.Offset(image.Pt(left, height+gtx.Dp(ui.Space(2)))).Push(gtx.Ops)
	cell := gtx
	cell.Constraints = layout.Constraints{Max: image.Pt(w, line*2)}
	below := usageDates(cell, th, buckets)
	dates.Pop()
	return D{Size: image.Pt(gtx.Constraints.Max.X, height+gtx.Dp(ui.Space(2))+below)}
}

const usageGridAlpha = 0.05

// usageColumnBars draws a bucket's bars at the middle of its column: before in
// gray, then this period. With nothing to compare anywhere it is one bar.
func usageColumnBars(gtx C, th *ui.Theme, b usageBucket, m usageMetric, top float64, compared bool, n int) {
	size := gtx.Constraints.Min
	widest, bars := usageBarLoneW, 1
	if compared {
		widest, bars = usageBarPairW, 2
	}
	if n <= usageFewBars {
		widest = usageBarWideW
	}
	gap := 0
	if compared {
		gap = gtx.Dp(ui.Space(0.5))
	}
	bar := max(min(gtx.Dp(widest), (size.X*2/3-gap)/bars), 1)
	x := (size.X - bars*bar - gap) / 2
	if compared {
		if b.compared {
			at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			usageBar(gtx, image.Pt(bar, size.Y), m.of(b.before), top, usageBeforeInk(th))
			at.Pop()
		}
		x += bar + gap
	}
	at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	usageBar(gtx, image.Pt(bar, size.Y), m.of(b.now), top, th.Foreground)
	at.Pop()
}

// usageAxisPicks is which of n columns, slot wide, get a date: up to
// usageAxisDates spread evenly, as many as fit labels labelW wide without
// meeting. The end ones are pulled inside the chart, hence the half.
func usageAxisPicks(n int, slot float64, labelW, gap int) []int {
	most := min(n, usageAxisDates)
	if n <= 7 {
		most = n
	}
	for k := most; k > 2; k-- {
		if float64((n-1)/(k-1))*slot < float64(labelW+labelW/2+gap) {
			continue
		}
		picks := make([]int, k)
		for i := range picks {
			picks[i] = i * (n - 1) / (k - 1)
		}
		return picks
	}
	if n < 2 {
		return []int{0}
	}
	return []int{0, n - 1}
}

// usageDates names the day under some columns, the last one's by its end.
func usageDates(gtx C, th *ui.Theme, buckets []usageBucket) int {
	n, w := len(buckets), gtx.Constraints.Max.X
	label := func(i int) ui.LabelStyle {
		day := buckets[i].from
		if i == n-1 {
			day = buckets[i].to
		}
		return th.Text(ui.Text2XS, usageDate(day)).Mono().In(th.Dim())
	}
	widest := 0
	for i := range buckets {
		widest = max(widest, textWidth(gtx, label(i)))
	}
	height := 0
	for _, i := range usageAxisPicks(n, float64(w)/float64(n), widest, gtx.Dp(ui.Space(2))) {
		width := textWidth(gtx, label(i))
		x := min(max((i*w/n+(i+1)*w/n-width)/2, 0), max(w-width, 0))
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cell := gtx
		cell.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		height = max(height, label(i).Layout(cell).Size.Y)
		at.Pop()
	}
	return height
}

// usageBarTip names a column's day or week, its figure, and the one before.
func usageBarTip(th *ui.Theme, m usageMetric, b usageBucket, days int) layout.Widget {
	lines := []layout.Widget{
		th.Text(ui.TextXS, usageSpanName(b.from, b.to)).Weight(font.Medium).Layout,
		tipRow(th, contextRow{label: m.label(), value: m.format(m.of(b.now))}),
	}
	if b.compared {
		was := usageSpanName(b.from.AddDate(0, 0, -days), b.to.AddDate(0, 0, -days))
		lines = append(lines, tipRow(th, contextRow{label: was, value: m.format(m.of(b.before))}))
	}
	return func(gtx C) D {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(usageTipW), gtx.Dp(usageTipW)
		return ui.Stack(1, lines...)(gtx)
	}
}

// usageSpanName is a day, "Dec 9", or a week, "Nov 21 to 27".
func usageSpanName(from, to time.Time) string {
	switch {
	case from.Equal(to):
		return usageDate(from)
	case from.Month() == to.Month():
		return i18n.T("usage.weekDays", i18n.Args{"month": shortMonth(from.Month()), "from": from.Day(), "to": to.Day()})
	}
	return i18n.T("usage.weekMonths", i18n.Args{"from": usageDate(from), "to": usageDate(to)})
}

// usageStep is the round number no smaller than x, whole: a power of ten
// times one of the steps below.
func usageStep(x int64) int64 {
	for p := int64(1); ; p *= 10 {
		for _, tenths := range []int64{10, 15, 20, 25, 30, 40, 50, 60, 80} {
			if step := tenths * p / 10; tenths*p%10 == 0 && step >= x {
				return step
			}
		}
	}
}

// usageTimeSteps are the steps under an hour, in the seconds a clock reads.
var usageTimeSteps = []int64{60, 300, 600, 900, 1200, 1800, 3600}

// step is the axis step no smaller than x, in m's own units.
func (m usageMetric) step(x int64) int64 {
	x = max(x, 1)
	if m != usageByHandsOn {
		return usageStep(x)
	}
	for _, s := range usageTimeSteps {
		if s >= x {
			return s
		}
	}
	return usageStep((x+3599)/3600) * 3600
}

const (
	// usageCompactCents is the figure from which the axis writes money compact.
	usageCompactCents = 10_000_00
)

// axis is a value of the axis whose step is step, written as short as it reads:
// "$30", "$0.25", "$20K", "3M", "2h".
func (m usageMetric) axis(v, step int64) string {
	l := i18n.Current()
	switch m {
	case usageByCost:
		switch {
		case v >= usageCompactCents:
			return strings.Replace(formatMoney(0, 0, "USD", l), "0", compactCount(int(v/100), l), 1)
		case step%100 == 0 || v == 0:
			return formatMoney(v/100, 0, "USD", l)
		}
		return formatMoney(v, 2, "USD", l)
	case usageByHandsOn:
		if v == 0 {
			return "0"
		}
		hours, minutes, _ := handsOnParts(v)
		if v%3600 == 0 {
			minutes = ""
		}
		return joinNonEmpty(" ", hours, minutes)
	}
	return usageCount(v)
}

// usageLineHeight is the height of l's line, drawing nothing.
func usageLineHeight(gtx C, l ui.LabelStyle) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(unboundedHeight, unboundedHeight)}
	macro := op.Record(gtx.Ops)
	d := l.Layout(gtx)
	macro.Stop()
	return d.Size.Y
}
