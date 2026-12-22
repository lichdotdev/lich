package main

import (
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

var (
	flagUsage    = flag.String("usage", "", "open the Usage screen at start, for -shot: live (the backend's report), sample (a month of made-up spend), cost-off, unpriced (the cost on, nothing priced), empty, error or loading")
	flagUsageTab = flag.Int("usage-tab", 0, "the table's tab -usage opens on (0 Provider, 1 Project, 2 Model, 3 Bot)")
)

// usageShot opens the screen as -usage asks, a sample pinned against the
// backend's own report and plans.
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
	case "sample", "cost-off", "unpriced":
		report := usageSample()
		if *flagUsage == "unpriced" {
			report = usageUnpricedSample()
		}
		report.Readout = *flagUsage != "cost-off"
		u.usageView.pinned, u.usageView.read = true, usageRead{report: report, loaded: true}
		pinPlans()
	default:
		return fmt.Errorf("-usage: no state %q", *flagUsage)
	}
	u.usageView.tabs.Selected = *flagUsageTab
	u.toggleUsage()
	return nil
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
	r.Total.CostUSD = 0
	for _, groups := range [][]api.UsageGroup{r.Providers, r.Projects, r.Models, r.Bots, r.Days} {
		for i := range groups {
			groups[i].CostUSD = 0
		}
	}
	return r
}
