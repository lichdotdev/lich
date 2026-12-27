package store

import (
	"database/sql"
	"strings"
	"testing"
)

// Each of from, to and project narrows the report, alone or with the others.
func TestAReportCombinesItsFilters(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	addSession(t, svc, "p2", "s2", "codex")
	// p1 spends 1, 2 and 4 over the three days, p2 8, 16 and 32: no two sets of
	// rows add up alike.
	for i, day := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
		onDay(t, day)
		for session, unit := range map[string]float64{"s1": 1, "s2": 8} {
			total := unit * float64(int(1)<<(i+1)-1)
			if err := svc.SaveCostLedger(session, "uuid-"+session, Ledger{Offset: int64(i + 1), CostUSD: total}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tt := range []struct {
		from, to, project string
		cost              float64
	}{
		{"", "", "", 63},
		{"2026-12-02", "", "", 54},
		{"", "2026-12-02", "", 27},
		{"", "", "p1", 7},
		{"2026-12-02", "2026-12-02", "", 18},
		{"2026-12-02", "", "p1", 6},
		{"", "2026-12-02", "p1", 3},
		{"2026-12-02", "2026-12-02", "p1", 2},
	} {
		opts := UsageReportOptions{From: tt.from, To: tt.to, Project: tt.project}
		report, err := svc.UsageReport(t.Context(), opts)
		if err != nil {
			t.Fatalf("%+v: %v", opts, err)
		}
		days := 0.0
		for _, d := range report.Days {
			days += d.CostUSD
		}
		if report.Total.CostUSD != tt.cost || days != tt.cost {
			t.Errorf("%+v: total %v, days %v, want %v", opts, report.Total.CostUSD, days, tt.cost)
		}
	}
}

// A dated report reads its days off the index, not the whole ledger.
func TestADatedReportUsesTheDayIndex(t *testing.T) {
	svc := newTestStore(t)
	where, args := usageFilter(`1 = 1`, UsageReportOptions{From: "2026-12-01", To: "2026-12-07"})
	var plan []string
	if err := svc.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`EXPLAIN QUERY PLAN SELECT provider, SUM(cost_usd), COUNT(DISTINCT session_id)
			FROM usage_daily WHERE `+where+` GROUP BY provider`, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				return err
			}
			plan = append(plan, detail)
		}
		return rows.Err()
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan, "; "); !strings.Contains(got, "SEARCH usage_daily USING INDEX") || !strings.Contains(got, "day>") {
		t.Errorf("plan = %q, want a search of the days", got)
	}
}
