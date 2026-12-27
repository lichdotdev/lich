package main

import (
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func TestUsageRangeEndsOnTodayAndCountsIt(t *testing.T) {
	from, to := usageRange(time.Date(2026, 12, 11, 15, 4, 0, 0, time.Local), 30)
	if got := from.Format(time.DateOnly); got != "2026-11-12" {
		t.Errorf("from = %s, want 2026-11-12", got)
	}
	if got := to.Format(time.DateOnly); got != "2026-12-11" {
		t.Errorf("to = %s, want 2026-12-11", got)
	}
}

func TestUsageDaysFillTheCalendar(t *testing.T) {
	from, to := usageRange(time.Date(2026, 3, 2, 9, 0, 0, 0, time.Local), 4)
	days := usageDays([]api.UsageGroup{{Key: "2026-02-28", CostUSD: 2}}, from, to)
	var keys []string
	for _, d := range days {
		keys = append(keys, d.Key)
	}
	if want := []string{"2026-02-27", "2026-02-28", "2026-03-01", "2026-03-02"}; !slices.Equal(keys, want) {
		t.Fatalf("days = %v, want %v", keys, want)
	}
	if days[1].CostUSD != 2 || days[0].CostUSD != 0 {
		t.Errorf("days = %+v, want the report's figure on its own day and zero elsewhere", days)
	}
}

// TestUsageGapsNameWhatTheTotalsLeaveOut is the floor rule: the sessions of a
// provider that filed no dollars are unpriced, and a provider with no tokens
// is named under the tokens, a terminal never.
func TestUsageGapsNameWhatTheTotalsLeaveOut(t *testing.T) {
	providers := []api.UsageGroup{
		{Key: "claude", CostUSD: 3, InputTokens: 10, Sessions: 4},
		{Key: "opencode", CostUSD: 1, Sessions: 2},
		{Key: "kiro", Sessions: 5},
		{Key: shellKind, Sessions: 1, HandsOnSeconds: 60},
	}
	if got := usageUnpriced(providers); got != 6 {
		t.Errorf("unpriced = %d, want Kiro's 5 and the terminal's 1", got)
	}
	if got := usageUncounted(providers); !slices.Equal(got, []string{"opencode", "kiro"}) {
		t.Errorf("uncounted = %v, want opencode and kiro", got)
	}
}

func TestUsageShareOfNothingIsZero(t *testing.T) {
	if got := usageShares([]float64{1}, 0)[0]; got != 0 {
		t.Errorf("share of a zero total = %d, want 0", got)
	}
	if got := usageShares([]float64{1}, 4)[0]; got != 25 {
		t.Errorf("share = %d, want 25", got)
	}
}

// TestUsageTokensOfNothingAreZero: the ledger always records tokens, so a count
// of zero is one.
func TestUsageTokensOfNothingAreZero(t *testing.T) {
	if got := usageCount(0); got != "0" {
		t.Errorf("recorded zero = %q, want 0", got)
	}
}

// TestUsageDaysCrossAMidnightClockChange is a zone that moves its clock at
// midnight: Santiago skips 00:00 on 2026-09-06, which must neither shift the
// days after it nor drop today.
func TestUsageDaysCrossAMidnightClockChange(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skipf("no tz data: %v", err)
	}
	from, to := usageRange(time.Date(2026, 10, 1, 15, 0, 0, 0, santiago), 90)
	days := usageDays(nil, from, to)
	if len(days) != 90 {
		t.Fatalf("got %d days, want 90", len(days))
	}
	if last := days[len(days)-1].Key; last != "2026-10-01" {
		t.Errorf("last day = %s, want today, 2026-10-01", last)
	}
	seen := map[string]bool{}
	for _, d := range days {
		if seen[d.Key] {
			t.Errorf("day %s twice", d.Key)
		}
		seen[d.Key] = true
	}
}

// A share too small to round to one percent still gets its dot.
func TestUsageShareAboveZeroIsNeverZero(t *testing.T) {
	if got := usageShares([]float64{1}, 1000)[0]; got != 1 {
		t.Errorf("share of 1 in 1000 = %d, want 1", got)
	}
	if got := usageShares([]float64{0}, 1000)[0]; got != 0 {
		t.Errorf("share of nothing = %d, want 0", got)
	}
}
