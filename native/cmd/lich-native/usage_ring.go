package main

import (
	"cmp"
	"hash/maphash"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	usageRingSize  = unit.Dp(132)
	usageRingWidth = unit.Dp(13)
	// The list's figure and percent columns grow for a wider value.
	usageRingValueW = ui.Space(18)
	usagePercentW   = ui.Space(8)
	usageRingGap    = unit.Dp(2)
	// usageRingLeast is the shortest arc a slice of anything is drawn with.
	usageRingLeast = unit.Dp(3)
)

// usageSlice is one provider of the ring and of the list under it.
type usageSlice struct {
	usageRow
	value float64
}

// usageSlices are the providers that have any of m, the most first, and how
// many have none read to show: those are named as such, never drawn as zero.
func usageSlices(th *ui.Theme, r api.UsageReport, m usageMetric, name func(string) string) (out []usageSlice, uncounted int) {
	for _, g := range r.Providers {
		switch v := m.of(g.UsageFigures); {
		case v > 0:
			out = append(out, usageSlice{usageProviderLine(th, g, name(g.Key)), v})
		case g.Key != shellKind && (m == usageByCost || m == usageByTokens):
			uncounted++
		}
	}
	slices.SortStableFunc(out, func(a, b usageSlice) int { return cmp.Compare(b.value, a.value) })
	return out, uncounted
}

// usageShares is each weight's whole percent of total, or of the weights' sum
// where that is more, as sessions counted under several of them are. By largest
// remainder: any weight at all gets at least 1, and they never pass 100.
func usageShares(weights []float64, total float64) []int {
	sum := usageSum(weights)
	out, rest := make([]int, len(weights)), make([]float64, len(weights))
	if total <= 0 {
		return out
	}
	total = max(total, sum)
	used := 0
	for i, w := range weights {
		if w <= 0 {
			continue
		}
		exact := w / total * 100
		out[i] = max(int(exact), 1)
		rest[i] = exact - float64(out[i])
		used += out[i]
	}
	for target := int(math.Round(sum / total * 100)); used < target; used++ {
		i := largest(rest)
		out[i]++
		rest[i]--
	}
	for ; used > 100; used-- {
		out[largest(out)]--
	}
	return out
}

func largest[T int | float64](of []T) int {
	at := 0
	for i, v := range of {
		if v > of[at] {
			at = i
		}
	}
	return at
}

func usageSum(weights []float64) float64 {
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	return sum
}

// usageSweeps is each weight's share of the turn, none under least: what that
// takes comes off the others.
func usageSweeps(weights []float64, least float64) []float64 {
	sum := usageSum(weights)
	out := make([]float64, len(weights))
	taken, big := 0.0, 0.0
	for i, w := range weights {
		out[i] = w / sum
		if out[i] < least {
			out[i] = least
			taken += least
		} else {
			big += out[i]
		}
	}
	for i := range out {
		if out[i] > least && big > 0 {
			out[i] *= (1 - taken) / big
		}
	}
	return out
}

// usageInk is a provider's mark color, or the gray of a mark with none.
func usageInk(th *ui.Theme, kind string) color.NRGBA {
	if c, ok := markColors[kind]; ok {
		return c
	}
	return th.Soft()
}

// byProvider is the ring and its list.
func (s *usageScreen) byProvider(read usageRead, name func(string) string) usagePart {
	return func(gtx C, th *ui.Theme) D {
		var names strings.Builder
		for _, g := range read.report.Providers {
			names.WriteString(name(g.Key) + "\n")
		}
		return s.ringMemo.Layout(gtx, s.memoKey(gtx, th, read, names.String()), func(gtx C) D {
			m := s.metricFor(read.report)
			parts, uncounted := usageSlices(th, read.report, m, name)
			return usageSection(gtx, th, i18n.T("usage.byProvider"), func(gtx C) D {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Center.Layout(gtx, usageRing(th, parts, m, m.of(read.report.Total)))
						})
					}),
					layout.Rigid(usageSliceList(th, parts, m)),
				}
				if uncounted > 0 {
					note := th.Text(ui.Text2XS, i18n.T("usage.stat.uncounted", i18n.Args{"count": uncounted})).In(th.Dim()).Wrapped()
					children = append(children, ui.VGap(1), layout.Rigid(note.Layout))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	}
}

// usageRing is the providers' shares of their sum around the period's total.
func usageRing(th *ui.Theme, parts []usageSlice, m usageMetric, total float64) layout.Widget {
	return func(gtx C) D {
		size := gtx.Dp(usageRingSize)
		width := float32(gtx.Dp(usageRingWidth))
		center := f32.Pt(float32(size)/2, float32(size)/2)
		radius := (float32(size)-width)/2 - float32(gtx.Dp(ui.Space(1)))
		if len(parts) == 0 {
			usageArc(gtx, center, radius, width, 0, 2*math.Pi, th.Over(th.Border))
		}
		weights := make([]float64, len(parts))
		for i, s := range parts {
			weights[i] = s.value
		}
		gap := 0.0
		if len(parts) > 1 {
			gap = float64(gtx.Dp(usageRingGap)) / float64(radius)
		}
		least := (gap + float64(gtx.Dp(usageRingLeast))/float64(radius)) / (2 * math.Pi)
		turn := -math.Pi / 2
		for i, share := range usageSweeps(weights, least) {
			sweep := share * 2 * math.Pi
			usageArc(gtx, center, radius, width, turn+gap/2, sweep-gap, usageInk(th, parts[i].key))
			turn += sweep
		}
		box := gtx
		box.Constraints = layout.Exact(image.Pt(size, size))
		layout.Center.Layout(box, func(gtx C) D {
			gtx.Constraints.Max.X = int(2*radius - width)
			label := th.Text(ui.Text2XS, m.label()).In(th.Dim()).Centered()
			label.MaxLines = 2
			value := th.Text(ui.TextSM, m.format(total)).Weight(font.SemiBold).Truncated()
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(label.Layout), layout.Rigid(value.Layout))
		})
		return D{Size: image.Pt(size, size)}
	}
}

// usageArc fills the slice of a ring from start through sweep, both ends cut
// square: a stroke's are round and would close the gap between two slices.
func usageArc(gtx C, center f32.Point, radius, width float32, start, sweep float64, c color.NRGBA) {
	at := func(r float32, angle float64) f32.Point {
		return center.Add(f32.Pt(r*float32(math.Cos(angle)), r*float32(math.Sin(angle))))
	}
	outer, inner := radius+width/2, radius-width/2
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(at(outer, start))
	p.ArcTo(center, center, float32(sweep))
	p.LineTo(at(inner, start+sweep))
	p.ArcTo(center, center, float32(-sweep))
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

// usageSliceList is a line per slice: mark, name, figure and share.
func usageSliceList(th *ui.Theme, parts []usageSlice, m usageMetric) layout.Widget {
	return func(gtx C) D {
		weights := make([]float64, len(parts))
		for i, s := range parts {
			weights[i] = s.value
		}
		shares := usageShares(weights, usageSum(weights))
		cell := func(i int) (value, share ui.LabelStyle) {
			return th.Text(ui.TextXS, m.format(parts[i].value)).Mono().Muted(),
				th.Text(ui.TextXS, strconv.Itoa(shares[i])+"%").Mono()
		}
		valueW, shareW := gtx.Dp(usageRingValueW), gtx.Dp(usagePercentW)
		for i := range parts {
			value, share := cell(i)
			valueW, shareW = max(valueW, textWidth(gtx, value)), max(shareW, textWidth(gtx, share))
		}
		lines := make([]layout.Widget, len(parts))
		for i, sl := range parts {
			value, share := cell(i)
			lines[i] = func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)))
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(sl.lead),
					ui.Gap(2),
					layout.Flexed(1, th.Text(ui.TextSM, sl.name).In(th.Soft()).Truncated().Layout),
					ui.Gap(2),
					ui.FixedColumn(gtx.Metric.PxToDp(valueW), ui.AlignEnd(value.Layout)),
					ui.Gap(2),
					ui.FixedColumn(gtx.Metric.PxToDp(shareW), ui.AlignEnd(share.Layout)),
				)
			}
		}
		return ui.Stack(0, lines...)(gtx)
	}
}

var usageMemoSeed = maphash.MakeSeed()

// memoKey is what the chart and the ring draw from besides input: they are
// laid out again when any of it changes, and not on a frame of something else.
func (s *usageScreen) memoKey(gtx C, th *ui.Theme, read usageRead, names string) ui.MemoKey {
	version := maphash.Comparable(usageMemoSeed, struct {
		seq           int
		report        api.UsageFigures
		before        api.UsageFigures
		names         string
		from, to      time.Time
		compared      bool
		metric        usageMetric
		locale        i18n.Locale
		sans, mono    font.Typeface
		scale         unit.Metric
		readout, live bool
	}{read.seq, read.report.Total, read.before.Total, names, read.from, read.to, read.compared,
		s.metric, i18n.Current(), th.Sans, th.Mono, gtx.Metric, read.report.Readout, gtx.Source.Enabled()})
	return ui.MemoKey{Constraints: gtx.Constraints, Theme: th.Generation(), Version: version}
}
