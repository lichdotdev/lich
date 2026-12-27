package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

var (
	flagUsage       = flag.String("usage", "", "open the Usage screen at start, for -shot: live (the backend's report), sample (months of made-up spend), partial (the record starts inside the period before), norecord (no record before), solo (one provider), cost-off, unpriced (the cost on, nothing priced), empty, error or loading")
	flagUsageTab    = flag.Int("usage-tab", 0, "the table's tab -usage opens on (0 Project, 1 Model, 2 Bot, 3 Provider)")
	flagUsageDays   = flag.Int("usage-days", usageDefaultPeriod, "the period -usage opens on, in days")
	flagUsageMetric = flag.Int("usage-metric", 0, "what -usage's chart counts (0 Cost, 1 Tokens, 2 Sessions, 3 Hands-on)")
)

// usageShot opens the screen as -usage asks, a sample standing in for the
// backend's report and the plans.
func (u *window) usageShot() error {
	pinPlans := func() {
		u.model.quota.pin("", []backend.QuotaPlan{shotUsagePlan(claudeKind), shotUsagePlan(codexKind)})
	}
	switch *flagUsage {
	case "":
		return nil
	case "live":
	case "empty", "error", "loading":
		read := usageRead{loaded: *flagUsage != "loading"}
		if *flagUsage == "error" {
			read.err = errors.New("the usage ledger is locked by another lich")
		}
		u.usageView.pinned, u.usageView.read = true, read
		pinPlans()
	case "sample", "partial", "norecord", "solo", "cost-off", "unpriced":
		u.usageView.fetch = usageSampleFetch(*flagUsage, time.Now())
		pinPlans()
	default:
		return fmt.Errorf("-usage: no state %q", *flagUsage)
	}
	u.usageView.period = *flagUsageDays
	u.usageView.tabs.Selected = *flagUsageTab
	u.usageView.metric = usageMetric(*flagUsageMetric)
	u.toggleUsage()
	return nil
}

// usageSampleRecords is how many days back each sample's record starts.
var usageSampleRecords = map[string]int{"partial": 44, "norecord": 29}

// usageSampleHistory is the record of a sample that has all of it.
const usageSampleHistory = 400

// usageSampleFetch answers a period as the backend would, from a made-up
// record ending on today whose last 30 days are usageSample's.
func usageSampleFetch(state string, today time.Time) func(context.Context, api.UsageReportOptions) (api.UsageReport, error) {
	_, last := usageRange(today, 1)
	record, ok := usageSampleRecords[state]
	if !ok {
		record = usageSampleHistory
	}
	month := usageSample().Days
	day := func(back int) api.UsageGroup {
		g := month[len(month)-1-back%len(month)]
		if back >= len(month) {
			g = month[(back*7+back/len(month))%len(month)]
			g.CostUSD *= 0.85
			g.CacheReadTokens = g.CacheReadTokens * 9 / 10
		}
		g.Key = last.AddDate(0, 0, -back).Format(time.DateOnly)
		g.HandsOnSeconds = int64(g.Sessions) * 900
		return g
	}
	return func(_ context.Context, opts api.UsageReportOptions) (api.UsageReport, error) {
		from, to := last.AddDate(0, 0, -record).Format(time.DateOnly), last.Format(time.DateOnly)
		from, to = max(from, opts.From), min(to, cmp.Or(opts.To, to))
		var days []api.UsageGroup
		spent := 0.0
		for back := record; back >= 0; back-- {
			if g := day(back); g.Key >= from && g.Key <= to {
				days = append(days, g)
				spent += g.CostUSD
			}
		}
		whole := 0.0
		for back := range month {
			whole += day(back).CostUSD
		}
		r := usageSampleScaled(spent / whole)
		r.Days = days
		return usageSampleState(state, r), nil
	}
}

// usageSampleScaled is usageSample's breakdowns at share of a month.
func usageSampleScaled(share float64) api.UsageReport {
	r := usageSample()
	scale := func(f *api.UsageFigures) {
		n := func(v int64) int64 { return int64(math.Round(float64(v) * share)) }
		f.CostUSD *= share
		f.InputTokens, f.OutputTokens, f.CacheReadTokens = n(f.InputTokens), n(f.OutputTokens), n(f.CacheReadTokens)
		f.Sessions, f.HandsOnSeconds = int(n(int64(f.Sessions))), n(f.HandsOnSeconds)
	}
	scale(&r.Total)
	for _, groups := range [][]api.UsageGroup{r.Providers, r.Projects, r.Models, r.Bots} {
		for i := range groups {
			scale(&groups[i].UsageFigures)
		}
	}
	return r
}

func usageSampleState(state string, r api.UsageReport) api.UsageReport {
	if len(r.Days) == 0 {
		return api.UsageReport{Readout: state != "cost-off"}
	}
	switch state {
	case "solo":
		r.Providers = []api.UsageGroup{{Key: claudeKind, UsageFigures: r.Total}}
	case "unpriced":
		usageUnprice(&r)
	}
	r.Readout = state != "cost-off"
	return r
}

// usageSample is a month of spend with each kind of gap a provider leaves:
// opencode and Crush file dollars and no tokens, Kiro CLI neither.
func usageSample() api.UsageReport {
	fig := func(cost float64, tokens int64, sessions int) api.UsageFigures {
		return api.UsageFigures{CostUSD: cost, InputTokens: tokens / 10, OutputTokens: tokens / 20,
			CacheReadTokens: tokens - tokens/10 - tokens/20, Sessions: sessions, HandsOnSeconds: int64(sessions) * 900}
	}
	r := api.UsageReport{
		Providers: []api.UsageGroup{
			{Key: "claude", UsageFigures: fig(298.40, 31_400_000, 64)},
			{Key: "codex", UsageFigures: fig(96.10, 12_900_000, 38)},
			{Key: "opencode", UsageFigures: fig(14.70, 0, 12)},
			{Key: "kiro", UsageFigures: fig(0, 0, 7)},
			{Key: "crush", UsageFigures: fig(3.60, 0, 5)},
		},
		Projects: []api.UsageGroup{
			{Key: "p1", Name: "lich", UsageFigures: fig(331.20, 36_100_000, 88)},
			{Key: "p2", Name: "lich-plugin", UsageFigures: fig(81.60, 8_200_000, 31)},
		},
		Models: []api.UsageGroup{
			{Key: "claude-opus-5-5", UsageFigures: fig(251.90, 24_600_000, 41)},
			{Key: "gpt-5.5-codex", UsageFigures: fig(96.10, 12_900_000, 38)},
			{Key: "claude-sonnet-5-5", UsageFigures: fig(46.50, 6_800_000, 23)},
			{Key: "", UsageFigures: fig(18.30, 0, 24)},
		},
		Bots: []api.UsageGroup{
			{Key: "b1", Name: "Forge", UsageFigures: fig(81.20, 9_800_000, 14)},
			{Key: "b2", Name: "Atlas", UsageFigures: fig(52.30, 6_200_000, 9)},
			{Key: "b3", Name: "Mira", UsageFigures: fig(27.80, 3_400_000, 6)},
		},
	}
	heights := []float64{47, 71, 87, 36, 16, 12, 59, 83, 103, 75, 95, 24, 8, 67, 91, 111, 79, 99, 32, 12, 75, 107, 122, 87, 114, 28, 16, 95, 150, 83}
	from, _ := usageRange(time.Now(), len(heights))
	for i, h := range heights {
		day := from.AddDate(0, 0, i).Format(time.DateOnly)
		r.Days = append(r.Days, api.UsageGroup{Key: day, UsageFigures: fig(h/4, int64(h)*30_000, int(h/12)+1)})
	}
	for _, p := range r.Providers {
		r.Total.CostUSD += p.CostUSD
		r.Total.InputTokens += p.InputTokens
		r.Total.OutputTokens += p.OutputTokens
		r.Total.CacheReadTokens += p.CacheReadTokens
		r.Total.Sessions += p.Sessions
		r.Total.HandsOnSeconds += p.HandsOnSeconds
	}
	return r
}

// usageUnpricedSample is usageSample with no session priced.
func usageUnpricedSample() api.UsageReport {
	r := usageSample()
	usageUnprice(&r)
	return r
}

func usageUnprice(r *api.UsageReport) {
	r.Total.CostUSD = 0
	for _, groups := range [][]api.UsageGroup{r.Providers, r.Projects, r.Models, r.Bots, r.Days} {
		for i := range groups {
			groups[i].CostUSD = 0
		}
	}
}
