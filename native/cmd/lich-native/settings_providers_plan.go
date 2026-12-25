package main

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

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
	var lines []layout.Widget
	for _, g := range quotaGauges(rankedWindows(plan), gtx.Now) {
		lines = append(lines, planRow(planLine(th, g)))
	}
	if plan.Extra != nil {
		lines = append(lines, planRow(extraBlock(th, *plan.Extra, i18n.Current())))
	}
	if resets := liveResets(plan.Resets, gtx.Now); len(resets) > 0 {
		lines = append(lines, planRow(resetsLine(th, resets)))
	}
	if plan.ResetCredits > 0 {
		lines = append(lines, planRow(resetCreditsLine(th, plan.ResetCredits)))
	}
	return ui.Stack(0, lines...)(gtx)
}

// planRow is one line of a plan's reading, at least planLineH tall.
func planRow(line layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, line),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(0, gtx.Dp(planLineH))} }),
		)
	}
}

// resetCreditsLine is how many reset credits are left, in the column the
// windows' reset times are in.
func resetCreditsLine(th *ui.Theme, credits int) layout.Widget {
	value := th.Text(ui.TextXS, i18n.T("shell.planQuota.resetCreditsAvailable", i18n.Args{"count": credits})).Muted().Wrapped().Layout
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("shell.planQuota.resetCredits")).Weight(font.Medium).Layout),
			layout.Rigid(planColumn(planWhenW, layout.W, value)),
		)
	}
}

// A plan window's line: its name, the bar, the share and when it resets, each
// in a column of its own so the windows' bars start and end together.
var (
	planLabelW   = ui.Space(32)
	planReadingW = ui.Space(12)
	planWhenW    = ui.Space(32)
	planLineH    = ui.Space(6)
)

// planLine is one window on a line. A lock or a pace that empties the window
// first takes the reset's place, in their tones.
func planLine(th *ui.Theme, g quotaGauge) layout.Widget {
	bar := contextBarColor(th, g.Percent)
	when, tone := "", th.MutedForeground
	switch {
	case g.Locked != "":
		bar, when, tone = th.Destructive, g.Locked, th.Destructive
	case g.RunsOut != "":
		when, tone = i18n.T("shell.planQuota.runsOut", i18n.Args{"time": g.RunsOut}), toneColor(th, toneWait)
	case g.Left != "":
		when = i18n.T("shell.planQuota.resetsIn", i18n.Args{"time": g.Left})
	}
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(planColumn(planLabelW, layout.W, th.Text(ui.TextXS, g.Label).Weight(font.Medium).Wrapped().Layout)),
			layout.Flexed(1, func(gtx C) D { return th.SegmentedBar(gtx, g.Percent, contextSegments, bar) }),
			layout.Rigid(planColumn(planReadingW, layout.E, th.Text(ui.TextXS, g.Reading).Mono().Layout)),
			ui.Gap(4),
			layout.Rigid(planColumn(planWhenW, layout.W, th.Text(ui.TextXS, when).In(tone).Wrapped().Layout)),
		)
	}
}

// planColumn holds content in a column w wide. Text too long for it wraps.
func planColumn(w unit.Dp, side layout.Direction, content layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
		return side.Layout(gtx, content)
	}
}

// resetsLine is the grants on one line: how many are left, then each with
// its count and when it ends.
func resetsLine(th *ui.Theme, resets []backend.QuotaReset) layout.Widget {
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
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, i18n.T("shell.planQuota.resets")).Weight(font.Medium).Layout),
			ui.Gap(2),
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
