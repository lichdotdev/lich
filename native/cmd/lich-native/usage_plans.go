package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// usageGaugeW is the widest a plan's bar is drawn.
var usageGaugeW = unit.Dp(84)

// usagePlansPart is every logged-in account's plan as it reads now. There is no
// history of a plan to chart, so it is the reading alone.
func usagePlansPart(plans []usageAccount) usagePart {
	return func(gtx C, th *ui.Theme) D {
		labelW := usageLabelW(gtx, th, plans)
		blocks := make([]layout.Widget, len(plans))
		for i, p := range plans {
			blocks[i] = usagePlanBlock(th, p, labelW)
		}
		return usageSection(gtx, th, i18n.T("usage.plans"), ui.Stack(3, blocks...))
	}
}

// usageSection is an island's body under its title.
func usageSection(gtx C, th *ui.Theme, title string, body layout.Widget) D {
	gtx.Constraints.Min.Y = 0
	return layout.Inset{Top: ui.Space(2), Left: ui.Space(4), Right: ui.Space(4), Bottom: ui.Space(3)}.Layout(gtx,
		ui.Stack(1, usageTitle(th, title), body))
}

// usageTitle is an island's title, in the line its controls stand in.
func usageTitle(th *ui.Theme, title string) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)))
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return th.Text(ui.TextSM, title).Weight(font.SemiBold).Truncated().Layout(gtx)
		})
	}
}

// usageLabelW is the gauges' label column, the same on every account: the widest
// window name they list, between usageLabelMin and usageLabelMax.
func usageLabelW(gtx C, th *ui.Theme, plans []usageAccount) unit.Dp {
	w := gtx.Dp(usageLabelMin)
	for _, p := range plans {
		for _, g := range quotaGauges(p.plan, gtx.Now) {
			w = max(w, textWidth(gtx, th.Text(ui.TextXS, g.Label)))
		}
	}
	return min(gtx.Metric.PxToDp(w), usageLabelMax)
}

// usagePlanBlock is one account: its provider's mark, name and plan, then a gauge
// per window.
func usagePlanBlock(th *ui.Theme, p usageAccount, labelW unit.Dp) layout.Widget {
	head := func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.plan.Provider, ui.Space(3.5), markPixel) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, joinNonEmpty(" · ", p.plan.Name, p.profile)).Weight(font.Medium).Truncated().Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, p.plan.Plan).In(th.Dim()).Truncated().Layout),
		)
	}
	return func(gtx C) D {
		lines := []layout.Widget{head}
		for _, g := range quotaGauges(rankedWindows(p.plan), gtx.Now) {
			lines = append(lines, usageGaugeRow(th, g, labelW))
		}
		return ui.Stack(0, lines...)(gtx)
	}
}

// usageGaugeRow is a window on one line: its name, the bar and share in the
// tone of how full it is, and when it resets; a locked one in Destructive.
func usageGaugeRow(th *ui.Theme, g quotaGauge, labelW unit.Dp) layout.Widget {
	bar := contextBarColor(th, g.Percent)
	ink := bar
	if bar == th.Foreground {
		ink = th.Soft()
	}
	if g.Locked != "" {
		bar, ink = th.Destructive, th.Destructive
	}
	row := ui.GaugeRowStyle{
		// The reading holds "locked" as well as a share.
		LabelW: labelW, ReadingW: ui.Space(10), LeftW: ui.Space(12),
		Label: th.Text(ui.TextXS, g.Label).Muted().Truncated().Layout,
		Bar: ui.Spanning(func(gtx C) D {
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(usageGaugeW))
			return th.GaugeBar(gtx, g.Percent, bar)
		}),
		Reading: th.Text(ui.TextXS, g.Reading).Mono().In(ink).Layout,
		Left:    th.Text(ui.TextXS, g.Left).Mono().In(th.Dim()).Layout,
	}
	return func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(ui.Space(6))
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return row.Layout(gtx)
		})
	}
}
