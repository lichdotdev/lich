package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	// usageBlockGap is the room between two blocks of the usage panel, more
	// than the one inside a block so each reads as a unit.
	usageBlockGap = 3
	usageLineGap  = 1.5
)

// windowRank orders the windows a tooltip lists: the session's, the weekly
// one, then the rest in the order the provider sent them (a model's own cap).
func windowRank(w backend.QuotaWindow) int {
	switch w.Kind {
	case api.QuotaWindowSession:
		return 0
	case api.QuotaWindowWeekly:
		return 1
	}
	return 2
}

// usageBlocks are the plan's blocks: a bar per window, then the extra spend,
// the limit resets and the reset credits when the account has them. use is the
// panel's way to spend a reset, nil where nothing can be spent (a tooltip).
func usageBlocks(th *ui.Theme, plan backend.QuotaPlan, now time.Time, use *resetUse) []layout.Widget {
	plan = rankedWindows(plan)
	var blocks []layout.Widget
	for _, g := range quotaGauges(plan, now) {
		blocks = append(blocks, windowBlock(th, g))
	}
	if plan.Extra != nil {
		blocks = append(blocks, extraBlock(th, *plan.Extra, i18n.Current()))
	}
	if resets := liveResets(plan.Resets, now); len(resets) > 0 {
		blocks = append(blocks, resetsBlock(th, resets, use))
	}
	if plan.ResetCredits > 0 {
		blocks = append(blocks, tipRow(th, contextRow{
			label: i18n.T("shell.planQuota.resetCredits"),
			value: i18n.T("shell.planQuota.resetCreditsAvailable", i18n.Args{"count": plan.ResetCredits}),
		}))
	}
	return blocks
}

// rankedWindows is plan with its windows in windowRank's order.
func rankedWindows(plan backend.QuotaPlan) backend.QuotaPlan {
	plan.Windows = slices.SortedStableFunc(slices.Values(plan.Windows), func(a, b backend.QuotaWindow) int {
		return cmp.Compare(windowRank(a), windowRank(b))
	})
	return plan
}

// usageStack lays the blocks out at the width of the context tooltip, whose
// bar they share.
func usageStack(blocks []layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min.X = min(gtx.Dp(contextTipWide), gtx.Constraints.Max.X)
		return ui.Stack(usageBlockGap, blocks...)(gtx)
	}
}

// windowBlock is one window: its name with the share spent at the right, the
// bar, the provider's lock reason when it gave one, when it resets
// and, when the pace so far empties it first, when it runs out.
func windowBlock(th *ui.Theme, g quotaGauge) layout.Widget {
	bar := contextBarColor(th, g.Percent)
	if g.Locked != "" {
		bar = th.Destructive
	}
	parts := []layout.Widget{
		tipHead(th, g.Label, g.Reading),
		func(gtx C) D { return th.GaugeBar(gtx, g.Percent, bar) },
	}
	if g.Locked != "" {
		parts = append(parts, para(th.Text(ui.TextXS, g.Locked).In(th.Destructive)).Layout)
	}
	if g.Left != "" {
		parts = append(parts, para(th.Text(ui.TextXS, i18n.T("shell.planQuota.resetsIn", i18n.Args{"time": g.Left})).Muted()).Layout)
	}
	if g.RunsOut != "" {
		parts = append(parts, para(th.Text(ui.TextXS, i18n.T("shell.planQuota.runsOut", i18n.Args{"time": g.RunsOut})).In(toneColor(th, toneWait))).Layout)
	}
	return ui.Stack(usageLineGap, parts...)
}

// extraBlock is the spend past the plan: what is spent against the monthly cap
// at the right of its name, and a bar only when there is a cap to fill.
func extraBlock(th *ui.Theme, e backend.QuotaExtra, l i18n.Locale) layout.Widget {
	reading, percent := extraReading(e, l)
	parts := []layout.Widget{tipHead(th, i18n.T("shell.planQuota.extraUsage"), reading)}
	if percent >= 0 {
		parts = append(parts, func(gtx C) D { return th.GaugeBar(gtx, percent, contextBarColor(th, percent)) })
	}
	return ui.Stack(usageLineGap, parts...)
}

// extraReading is extra usage's money and its share of the limit, -1 with no
// limit to take a share of.
func extraReading(e backend.QuotaExtra, l i18n.Locale) (string, int) {
	used := formatMoney(e.Used, e.Decimals, e.Currency, l)
	if e.Limit == nil {
		return i18n.T("shell.planQuota.extraNoLimit", i18n.Args{"used": used}), -1
	}
	reading := i18n.T("shell.planQuota.extraOf", i18n.Args{"used": used, "limit": formatMoney(*e.Limit, e.Decimals, e.Currency, l)})
	if *e.Limit <= 0 {
		return reading, -1
	}
	return reading, int(min((e.Used*100+*e.Limit/2) / *e.Limit, 100))
}

// liveResets are the grants with resets left that have not lapsed at now. The
// backend leaves out what had lapsed when it read, and a reading is up to five
// minutes old.
func liveResets(resets []backend.QuotaReset, now time.Time) []backend.QuotaReset {
	return slices.DeleteFunc(slices.Clone(resets), func(r backend.QuotaReset) bool {
		ends, err := time.Parse(time.RFC3339, r.EndsAt)
		return r.Left <= 0 || err != nil || !ends.After(now)
	})
}

// resetsBlock is the limit resets the account can spend: how many are left over
// all grants at the right of the title, then a line per grant, each with its Use
// where there is a way to spend (use) and the grant can be spent.
func resetsBlock(th *ui.Theme, resets []backend.QuotaReset, use *resetUse) layout.Widget {
	total := 0
	for _, r := range resets {
		total += r.Left
	}
	parts := []layout.Widget{tipHead(th, i18n.T("shell.planQuota.resets"), i18n.T("shell.planQuota.resetsLeft", i18n.Args{"count": total}))}
	for _, r := range resets {
		parts = append(parts, resetRow(th, r, use))
	}
	return ui.Stack(usageLineGap, parts...)
}

// resetName is the grant's name in the interface language: lich's own for a
// grant that clears the whole week, the provider's verbatim for the rest.
func resetName(r backend.QuotaReset) string {
	if r.Kind == api.QuotaResetFull {
		return i18n.T("shell.planQuota.resetFull")
	}
	return r.Label
}

// resetRow is a grant: its name at the left, "×2 until Dec 10" at the right. A
// grant that cannot be spent now is muted whole.
func resetRow(th *ui.Theme, r backend.QuotaReset, use *resetUse) layout.Widget {
	text := func(s string) ui.LabelStyle {
		if r.Held {
			return th.Text(ui.TextXS, s).Muted()
		}
		return th.Text(ui.TextXS, s)
	}
	until, _ := time.Parse(time.RFC3339, r.EndsAt)
	spendable := use != nil && !r.Held && r.ID != ""
	return func(gtx C) D {
		if spendable && use.pending == r.ID {
			return use.confirmation(th, r)(gtx)
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(text(resetName(r)).Layout),
			layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
			layout.Rigid(text(fmt.Sprintf("×%d", r.Left)).Layout),
			layout.Rigid(th.Text(ui.TextXS, " "+shortUntil(until)).Muted().Layout),
		}
		if spendable {
			children = append(children, ui.Gap(2), layout.Rigid(use.button(gtx, th, r.ID)))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

// shortUntil is "until Dec 10" for the day t falls on in the machine's own
// time zone, with the month spelled in the interface language.
func shortUntil(t time.Time) string {
	t = t.In(time.Local)
	return i18n.T("shell.planQuota.resetUntil", i18n.Args{"month": shortMonth(t.Month()), "day": t.Day()})
}

// shortMonth is m's short name in the interface language.
func shortMonth(m time.Month) string {
	return strings.Split(i18n.T("shell.planQuota.shortMonths"), ",")[int(m)-1]
}
