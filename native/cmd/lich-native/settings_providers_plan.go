package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// planBlock is PlanUsageSetting: what is left of the provider's subscription,
// the state of the provider above everything that configures it. It is a
// reading, not a setting, so it has no scope of its own. heading is the title
// it is drawn under, "settings.planUsageSetting.title" when "".
func (s *settingsScreen) planBlock(gtx C, th *ui.Theme, values scopedValues, plan backend.QuotaPlan, first bool, heading string) D {
	r := s.providerRow(gtx, settingEntry{titleKey: "settings.planUsageSetting.title"}, values)
	r.kind, r.overriddenIn = rowPlain, nil
	if heading != "" {
		r.title = heading
	}
	if plan.Status == "ok" {
		r.aside = plan.Plan
	}
	return r.layoutBlock(gtx, th, first, func(gtx C, th *ui.Theme) D { return planBody(gtx, th, plan) })
}

func planBody(gtx C, th *ui.Theme, plan backend.QuotaPlan) D {
	switch plan.Status {
	case "signed-out":
		return planSignedOutLine(gtx, th, loginCommands[plan.Provider])
	case "error":
		return th.Text(ui.TextXS, i18n.T("settings.planUsageSetting.readFailed")).Muted().Wrapped().Layout(gtx)
	}
	gauges := quotaGauges(rankedWindows(plan), gtx.Now)
	cols := planColumnsFor(gtx, th, plan, gauges)
	var lines []layout.Widget
	for _, g := range gauges {
		lines = append(lines, planRow(planLine(th, cols, g)))
	}
	if plan.Extra != nil {
		lines = append(lines, planRow(planExtraLine(th, cols, *plan.Extra)))
	}
	if resets := liveResets(plan.Resets, gtx.Now); len(resets) > 0 {
		lines = append(lines, planRow(resetsLine(th, cols, resets)))
	}
	if plan.ResetCredits > 0 {
		lines = append(lines, planRow(resetCreditsLine(th, cols, plan.ResetCredits)))
	}
	return ui.Stack(0, lines...)(gtx)
}

// planRow is one line of a plan's reading, planLineH tall. One that wraps
// grows downwards, its first line keeping the step of the others.
func planRow(line layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return layout.Inset{Top: planLinePad, Bottom: planLinePad}.Layout(gtx, line)
			}),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(0, gtx.Dp(planLineH))} }),
		)
	}
}

// A plan window's line: its name, the bar, the share and when it resets, each
// in a column of its own so the windows' bars start and end together.
var (
	planLabelW   = ui.Space(32)
	planReadingW = ui.Space(12)
	planWhenW    = ui.Space(32)
	planWhenGap  = ui.Space(4)
	planBarMinW  = ui.Space(16)
	planLineH    = ui.Space(6)
	// planLinePad is what a line of text leaves of planLineH on either side.
	planLinePad = ui.Space(1)
)

// planColumns are the widths, in pixels, of the name's and the reset's
// columns: each grows to its longest text, and the bar gives up the room.
type planColumns struct{ name, when int }

func planColumnsFor(gtx C, th *ui.Theme, plan backend.QuotaPlan, gauges []quotaGauge) planColumns {
	measure := gtx.Disabled()
	measure.Constraints = layout.Constraints{Max: image.Pt(unbounded, unbounded)}
	width := func(l ui.LabelStyle) int { return record(measure, l.Layout).size.X }
	name := func(text string) int { return width(planName(th, text)) + gtx.Dp(ui.Space(2)) }
	when := func(text string) int { return width(th.Text(ui.TextXS, text)) }
	cols := planColumns{name: gtx.Dp(planLabelW), when: gtx.Dp(planWhenW)}
	for _, g := range gauges {
		text, _ := planWhen(th, g)
		cols.name, cols.when = max(cols.name, name(g.Label)), max(cols.when, when(text))
	}
	if plan.Extra != nil {
		reading, _ := extraReading(*plan.Extra, i18n.Current())
		cols.name = max(cols.name, name(i18n.T("shell.planQuota.extraUsage")))
		cols.when = max(cols.when, when(reading))
	}
	if len(plan.Resets) > 0 {
		cols.name = max(cols.name, name(i18n.T("shell.planQuota.resets")))
	}
	if plan.ResetCredits > 0 {
		cols.when = max(cols.when, when(creditsValue(plan.ResetCredits)))
	}
	room := gtx.Constraints.Max.X - cols.name - gtx.Dp(planReadingW+planWhenGap+planBarMinW)
	cols.when = max(gtx.Dp(planWhenW), min(cols.when, room))
	return cols
}

func planName(th *ui.Theme, text string) ui.LabelStyle {
	return th.Text(ui.TextXS, text).Weight(font.Medium)
}

// planWhen is what stands in a window's reset column. A lock or a pace that
// empties the window first takes the reset's place, in their tones.
func planWhen(th *ui.Theme, g quotaGauge) (string, color.NRGBA) {
	switch {
	case g.Locked != "":
		return g.Locked, th.Destructive
	case g.RunsOut != "":
		return i18n.T("shell.planQuota.runsOut", i18n.Args{"time": g.RunsOut}), toneColor(th, toneWait)
	case g.Left != "":
		return i18n.T("shell.planQuota.resetsIn", i18n.Args{"time": g.Left}), th.MutedForeground
	}
	return "", th.MutedForeground
}

// planLine is one window on a line.
func planLine(th *ui.Theme, cols planColumns, g quotaGauge) layout.Widget {
	bar := contextBarColor(th, g.Percent)
	if g.Locked != "" {
		bar = th.Destructive
	}
	when, tone := planWhen(th, g)
	return planCells(cols, planName(th, g.Label).Wrapped().Layout,
		func(gtx C) D { return th.GaugeBar(gtx, g.Percent, bar) },
		th.Text(ui.TextXS, g.Reading).Mono().Layout,
		th.Text(ui.TextXS, when).In(tone).Wrapped().Layout)
}

// planExtraLine is extra usage in the windows' columns: the money where they
// say when they reset, and no share.
func planExtraLine(th *ui.Theme, cols planColumns, e backend.QuotaExtra) layout.Widget {
	reading, percent := extraReading(e, i18n.Current())
	bar := func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 0)} }
	if percent >= 0 {
		bar = func(gtx C) D { return th.GaugeBar(gtx, percent, contextBarColor(th, percent)) }
	}
	return planCells(cols, planName(th, i18n.T("shell.planQuota.extraUsage")).Wrapped().Layout, bar,
		func(C) D { return D{} }, th.Text(ui.TextXS, reading).Muted().Wrapped().Layout)
}

func planCells(cols planColumns, name, bar, share, when layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(planColumn(cols.name, layout.W, name)),
			layout.Flexed(1, bar),
			layout.Rigid(planColumn(gtx.Dp(planReadingW), layout.E, share)),
			layout.Rigid(layout.Spacer{Width: planWhenGap}.Layout),
			layout.Rigid(planColumn(cols.when, layout.W, when)),
		)
	}
}

// planColumn holds content in a column w pixels wide. Text too long for it
// wraps.
func planColumn(w int, side layout.Direction, content layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return side.Layout(gtx, content)
	}
}

func creditsValue(credits int) string {
	return i18n.T("shell.planQuota.resetCreditsAvailable", i18n.Args{"count": credits})
}

// resetCreditsLine is how many reset credits are left, in the column the
// windows' reset times are in.
func resetCreditsLine(th *ui.Theme, cols planColumns, credits int) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, planName(th, i18n.T("shell.planQuota.resetCredits")).Layout),
			layout.Rigid(planColumn(cols.when, layout.W, th.Text(ui.TextXS, creditsValue(credits)).Muted().Wrapped().Layout)),
		)
	}
}

// resetsLine is the grants on one line, from the bars' column: how many are
// left, then each with its count and when it ends.
func resetsLine(th *ui.Theme, cols planColumns, resets []backend.QuotaReset) layout.Widget {
	total := 0
	parts := make([]string, 0, len(resets)+1)
	for _, r := range resets {
		total += r.Left
	}
	parts = append(parts, i18n.T("shell.planQuota.resetsLeft", i18n.Args{"count": total}))
	for _, r := range resets {
		until, _ := time.Parse(time.RFC3339, r.EndsAt)
		parts = append(parts, fmt.Sprintf("%s ×%d %s", resetName(r), r.Left, shortUntil(until)))
	}
	return func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(planColumn(cols.name, layout.W, planName(th, i18n.T("shell.planQuota.resets")).Layout)),
			layout.Flexed(1, th.Text(ui.TextXS, strings.Join(parts, profileAccountSplit)).Muted().Wrapped().Layout),
		)
	}
}

// commandSlot stands in for the command while the sentence is split around
// it, so the command can be drawn in mono between its two halves.
const commandSlot = "\x00"

// planSignedOutLine says how the login is redone, the command in mono: lich
// reads the credentials that command writes and never refreshes them itself.
func planSignedOutLine(gtx C, th *ui.Theme, command string) D {
	if command == "" {
		return th.Text(ui.TextXS, i18n.T("settings.planUsageSetting.signedOut")).Muted().Layout(gtx)
	}
	lead, tail, _ := strings.Cut(i18n.T("settings.planUsageSetting.signedOutRun", i18n.Args{"command": commandSlot}), commandSlot)
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, lead).Muted().Layout),
		layout.Rigid(th.Text(ui.TextXS, command).Mono().Layout),
		layout.Rigid(th.Text(ui.TextXS, tail).Muted().Layout),
	)
}
