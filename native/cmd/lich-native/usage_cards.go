package main

import (
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icUsageUp   = icons.Lucide("arrow-up")
	icUsageDown = icons.Lucide("arrow-down")

	usageStatSize = unit.Sp(22)
	// A total's spark: the period in usageSparkBars bars.
	usageSparkBarW = ui.Space(1)
	usageSparkGap  = ui.Space(0.5)
	usageSparkH    = unit.Dp(30)
)

const usageSparkBars = 10

// usageTotal is one of the four totals: its figure, the change against the
// period before, what it leaves out, and the period in bars. under stands for
// the figure of a total that has none.
type usageTotal struct {
	label, value, note string
	under              usagePart
	changed            bool
	change             int
	spark              []float64
}

func (s *usageScreen) totals(read usageRead) []usagePart {
	r := read.report
	days := usageDays(r.Days, read.from, read.to)
	total := func(m usageMetric, note string) usageTotal {
		t := usageTotal{label: m.label(), value: m.format(m.of(r.Total)), note: note, spark: usageSpark(days, m)}
		t.change, t.changed = read.change(m)
		return t
	}
	cost := total(usageByCost, usageUnpricedNote(r))
	if !usageCostShown(r) {
		cost = usageTotal{label: usageByCost.label(), note: usageUnpricedNote(r), under: s.noCost(r.Readout)}
	}
	tokensNote := ""
	if n := len(usageUncounted(r.Providers)); n > 0 {
		tokensNote = i18n.T("usage.stat.uncounted", i18n.Args{"count": n})
	}
	all := []usageTotal{cost, total(usageByTokens, tokensNote), total(usageBySessions, ""), total(usageByHandsOn, "")}
	parts := make([]usagePart, len(all))
	for i, t := range all {
		parts[i] = t.layout
	}
	return parts
}

// noCost is what stands where the cost would: the way to count it, or with the
// readout on and nothing priced, a "—", since "$0.00" would read as free.
func (s *usageScreen) noCost(readout bool) usagePart {
	return func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min = image.Point{}
		if readout {
			return th.Text(usageStatSize, "—").Weight(font.SemiBold).Muted().Layout(gtx)
		}
		b := th.Button(&s.count, i18n.T("usage.costOff.count"))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
		return layout.Inset{Top: ui.Space(1)}.Layout(gtx, b.Layout)
	}
}

// usageUnpricedNote says how many sessions the cost leaves out, "" when none
// or while no cost is counted.
func usageUnpricedNote(r api.UsageReport) string {
	if n := usageUnpriced(r.Providers); r.Readout && n > 0 {
		return i18n.T("usage.stat.unpriced", i18n.Args{"count": n})
	}
	return ""
}

// usageSpark is m over the period in at most usageSparkBars equal stretches. A
// session of several days counts in each: it is a shape, with no figure on it.
func usageSpark(days []api.UsageGroup, m usageMetric) []float64 {
	n := min(len(days), usageSparkBars)
	out := make([]float64, n)
	for i := range out {
		for _, d := range days[i*len(days)/n : (i+1)*len(days)/n] {
			out[i] += m.of(d.UsageFigures)
		}
	}
	return out
}

// usageCardInset is a total's room inside its island.
var usageCardInset = layout.Inset{Top: ui.Space(3), Bottom: ui.Space(3), Left: ui.Space(4), Right: ui.Space(4)}

func (t usageTotal) layout(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min.Y = 0
	return usageCardInset.Layout(gtx, func(gtx C) D {
		label := th.Text(ui.TextXS, t.label).Muted().Truncated().Layout
		note := th.Text(ui.Text2XS, t.note).In(th.Dim()).Truncated()
		// A total with no note keeps its line, so the four stand level.
		if t.note == "" {
			note.Text = " "
		}
		figure := t.figure(th)
		text := ui.Stack(1, label, figure, note.Layout)
		sparkW := usageSparkBars*gtx.Dp(usageSparkBarW) + (usageSparkBars-1)*gtx.Dp(usageSparkGap)
		// The spark gives way before a figure or a note is cut.
		need := max(textWidth(gtx, note), textWidth(gtx, th.Text(usageStatSize, t.value).Weight(font.SemiBold))+gtx.Dp(usageChipRoom))
		if t.under != nil || gtx.Constraints.Max.X < need+gtx.Dp(ui.Space(3))+sparkW {
			return text(gtx)
		}
		return layout.Flex{Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, ui.Spanning(text)),
			ui.Gap(3),
			layout.Rigid(t.sparkBars(th)),
		)
	})
}

// usageChipRoom is what a change chip takes beside its figure.
var usageChipRoom = ui.Space(16)

func (t usageTotal) figure(th *ui.Theme) layout.Widget {
	if t.under != nil {
		return func(gtx C) D { return t.under(gtx, th) }
	}
	value := th.Text(usageStatSize, t.value).Weight(font.SemiBold).Layout
	if !t.changed {
		return value
	}
	return func(gtx C) D {
		wrap := ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(1)}
		return wrap.Layout(gtx, ui.WrapItem(value), ui.WrapItem(usageChip(th, t.change)))
	}
}

// usageChip is a total's change: gray either way, since spending more is not an
// error.
func usageChip(th *ui.Theme, percent int) layout.Widget {
	icon, key := icUsageUp, "usage.up"
	switch {
	case percent < 0:
		icon, key = icUsageDown, "usage.down"
	case percent == 0:
		icon, key = nil, ""
	}
	size := int(math.Abs(float64(percent)))
	text := usageCount(int64(size)) + "%"
	fill := th.Raised()
	on := th.On(fill)
	body := func(gtx C) D {
		return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5), Top: ui.Space(0.5), Bottom: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
			var line []layout.FlexChild
			if icon != nil {
				line = append(line, layout.Rigid(func(gtx C) D { return icon.Layout(gtx, ui.Space(3), on.MutedForeground) }), ui.Gap(0.5))
			}
			line = append(line, layout.Rigid(on.Text(ui.Text2XS, text).Mono().Muted().Layout))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, line...)
		})
	}
	return func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusMD) },
			func(gtx C) D {
				d := body(gtx)
				if key != "" {
					defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
					semantic.DescriptionOp(i18n.T(key, i18n.Args{"percent": size})).Add(gtx.Ops)
				}
				return d
			},
		)
	}
}

func (t usageTotal) sparkBars(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		w, gap, h := gtx.Dp(usageSparkBarW), gtx.Dp(usageSparkGap), gtx.Dp(usageSparkH)
		top := 0.0
		for _, v := range t.spark {
			top = max(top, v)
		}
		x := (usageSparkBars - len(t.spark)) * (w + gap)
		for i, v := range t.spark {
			ink := usageBeforeInk(th)
			if i == len(t.spark)-1 {
				ink = th.Foreground
			}
			at := op.Offset(image.Pt(x+i*(w+gap), 0)).Push(gtx.Ops)
			usageBar(gtx, image.Pt(w, h), v, top, ink)
			at.Pop()
		}
		return D{Size: image.Pt(usageSparkBars*(w+gap)-gap, h)}
	}
}

// usageBeforeInk is the gray of what is not the point: the bars of the period
// before and of all but the last stretch of a spark.
func usageBeforeInk(th *ui.Theme) color.NRGBA {
	return th.Over(ui.Alpha(th.Foreground, usageBeforeAlpha))
}

const usageBeforeAlpha = 0.17

// usageBar fills a share of size's height from its foot, at least a hairline
// for anything spent.
func usageBar(gtx C, size image.Point, weight, top float64, c color.NRGBA) {
	if weight <= 0 || top <= 0 {
		return
	}
	bh := max(int(float64(size.Y)*weight/top), gtx.Dp(1))
	r := min(gtx.Dp(ui.RadiusSM)/2, bh/2)
	box := image.Rect(0, size.Y-bh, size.X, size.Y)
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(box, r).Op(gtx.Ops))
}
