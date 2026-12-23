package main

import (
	"math"
	"slices"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
)

// usagePeriods are the spans the period picker offers, in days ending today;
// usageDefaultPeriod is the one the screen opens on.
var usagePeriods = []int{7, 30, 90}

const usageDefaultPeriod = 30

// shellKind is the session kind of a plain terminal, which spends no plan.
const shellKind = "shell"

// usageCostOnlyKinds report a cost of their own and no tokens
// (docs/ceilings.md, the daily usage ledger).
var usageCostOnlyKinds = []string{antigravityKind, opencodeKind, "crush"}

// usageRange is the first and last of the n local days ending on today, as
// UsageReportOptions names them. They are calendar dates, kept in UTC: a
// local midnight a zone skips (Santiago's in September) would otherwise move
// the walk off midnight and lose or repeat a day.
func usageRange(today time.Time, n int) (from, to time.Time) {
	y, m, d := today.Date()
	to = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return to.AddDate(0, 0, 1-n), to
}

// usageDays is one entry per day from from to to, the report's figures where
// it has them and zero on a day nothing was counted, so the bars keep the
// calendar's spacing.
func usageDays(days []api.UsageGroup, from, to time.Time) []api.UsageGroup {
	var out []api.UsageGroup
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		key := day.Format(time.DateOnly)
		g := api.UsageGroup{Key: key}
		if i := slices.IndexFunc(days, func(d api.UsageGroup) bool { return d.Key == key }); i >= 0 {
			g = days[i]
		}
		out = append(out, g)
	}
	return out
}

// usageTokens is every token a slice of the ledger counted, cache included.
func usageTokens(f api.UsageFigures) int64 {
	return f.InputTokens + f.OutputTokens + f.CacheReadTokens + f.CacheWriteTokens
}

// usageUnpriced is how many sessions the cost total leaves out: those of the
// providers that filed no dollars in the period (Kiro CLI, Cursor CLI, a
// terminal), which makes the total a floor, as `lich cost` says.
func usageUnpriced(providers []api.UsageGroup) int {
	n := 0
	for _, p := range providers {
		if p.CostUSD == 0 {
			n += p.Sessions
		}
	}
	return n
}

// usageUncounted is the providers whose tokens the total leaves out: they filed
// none in the period. A terminal spends none to leave out.
func usageUncounted(providers []api.UsageGroup) []string {
	var out []string
	for _, p := range providers {
		if p.Key != shellKind && usageTokens(p.UsageFigures) == 0 {
			out = append(out, p.Key)
		}
	}
	return out
}

// usageCostShown is whether the report has a cost to show: the readout is on and
// something was priced. A "$0.00" would claim an unpriced period was free.
func usageCostShown(r api.UsageReport) bool { return r.Readout && r.Total.CostUSD > 0 }

// usageWeight is the figure the bars, the shares and the order follow: the
// cost, or the tokens while there is none to show.
func usageWeight(r api.UsageReport) func(api.UsageFigures) float64 {
	if usageCostShown(r) {
		return func(f api.UsageFigures) float64 { return f.CostUSD }
	}
	return func(f api.UsageFigures) float64 { return float64(usageTokens(f)) }
}

// usageBotsRest says what the sessions of no bot spent, "" when nothing.
func usageBotsRest(r api.UsageReport) string {
	weigh := usageWeight(r)
	rest := weigh(r.Total)
	for _, b := range r.Bots {
		rest -= weigh(b.UsageFigures)
	}
	shown := usageCostShown(r)
	switch {
	case shown && usageMoney(rest) != usageMoney(0):
		return i18n.T("usage.bots.rest", i18n.Args{"cost": usageMoney(rest)})
	case !shown && rest > 0:
		return i18n.T("usage.bots.restTokens", i18n.Args{"tokens": usageCount(int64(rest))})
	}
	return ""
}

// usageShare is a row's weight as a whole percent of the total's, at least one
// for any weight at all: the row's bar draws nothing for zero.
func usageShare(weight, total float64) int {
	if total <= 0 || weight <= 0 {
		return 0
	}
	return max(int(math.Round(weight/total*100)), 1)
}

// usageMoney is a dollar figure in the interface language's way of writing
// one.
func usageMoney(usd float64) string {
	return formatMoney(int64(math.Round(usd*100)), 2, "USD", i18n.Current())
}

// usageCount is a token count at a glance: "48.2M".
func usageCount(n int64) string { return compactCount(int(n), i18n.Current()) }

// usageHandsOn is hands-on time as hours and minutes, "31h 20m".
func usageHandsOn(seconds int64) string {
	hours, minutes, ok := handsOnParts(seconds)
	if !ok {
		return "0m"
	}
	return joinNonEmpty(" ", hours, minutes)
}

// usageDate is a day as the axis and the tooltip name it, "Dec 9", with the
// month in the interface language.
func usageDate(day time.Time) string {
	return i18n.T("usage.date", i18n.Args{"month": shortMonth(day.Month()), "day": day.Day()})
}
