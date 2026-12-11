package store

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// onDay pins the clock the daily ledger dates its rows by.
func onDay(t *testing.T, day string) {
	t.Helper()
	at, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	previous := now
	now = func() time.Time { return at.Add(12 * time.Hour) }
	t.Cleanup(func() { now = previous })
}

// usageWorkspace is costWorkspace with the cost readout on, which is what has
// the ledger record cost and tokens at all.
func usageWorkspace(t *testing.T) *Service {
	t.Helper()
	svc := costWorkspace(t)
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: costReadoutKey, Value: "true"}); err != nil {
		t.Fatal(err)
	}
	return svc
}

func usageReport(t *testing.T, svc *Service, from, to string) UsageReport {
	t.Helper()
	report, err := svc.UsageReport(t.Context(), UsageReportOptions{From: from, To: to})
	if err != nil {
		t.Fatalf("UsageReport: %v", err)
	}
	return report
}

func addSession(t *testing.T, svc *Service, projectID, id, kind string) {
	t.Helper()
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: projectID, SessionID: id, Label: id, Kind: kind, NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
}

// TestTheLedgerFilesEachSaveUnderItsDay is the point of the ledger: a running
// total saved on two days is sliced by the day each part was counted, with the
// tokens beside the money.
func TestTheLedgerFilesEachSaveUnderItsDay(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	onDay(t, "2026-12-01")
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 10, CostUSD: 1, Tokens: Tokens{Input: 100, Output: 10}, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}
	onDay(t, "2026-12-02")
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 20, CostUSD: 1.5, Tokens: Tokens{Input: 150, Output: 30, CacheRead: 5, CacheWrite: 2}, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}

	report := usageReport(t, svc, "", "")
	if len(report.Days) != 2 {
		t.Fatalf("days = %+v, want two", report.Days)
	}
	if d := report.Days[1]; d.Key != "2026-12-02" || d.CostUSD != 0.5 || d.InputTokens != 50 || d.OutputTokens != 20 || d.CacheReadTokens != 5 || d.CacheWriteTokens != 2 {
		t.Errorf("second day = %+v, want the difference between the saves", d)
	}
	if report.Total.CostUSD != 1.5 || report.Total.Sessions != 1 {
		t.Errorf("total = %+v, want 1.5 over one session", report.Total)
	}
	if got := usageReport(t, svc, "2026-12-02", "2026-12-02"); got.Total.CostUSD != 0.5 {
		t.Errorf("one day's total = %+v, want 0.5", got.Total)
	}
	if got := usageReport(t, svc, "", "2026-12-01"); got.Total.CostUSD != 1 {
		t.Errorf("total up to the first day = %+v, want 1", got.Total)
	}
	if m := report.Models; len(m) != 1 || m[0].Key != "opus" || report.Providers[0].Key != "claude" {
		t.Errorf("models %+v providers %+v, want opus on claude", m, report.Providers)
	}
	if p := report.Projects; len(p) != 1 || p[0].Key != "p1" || p[0].Name != "alpha" {
		t.Errorf("projects = %+v, want alpha", p)
	}
}

// TestTheLedgerOutlivesTheSession is what the ledger has no foreign key for: a
// session deleted with its worktree, forgotten from the history or taken with
// its project keeps its spend, under the project name it had.
func TestTheLedgerOutlivesTheSession(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove func(t *testing.T, svc *Service)
	}{
		{"deleted", func(t *testing.T, svc *Service) {
			if err := svc.DeleteSession("p1", "s1", ""); err != nil {
				t.Fatal(err)
			}
		}},
		{"forgotten", func(t *testing.T, svc *Service) {
			_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1"})
			if _, err := svc.ForgetSession(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"purged with its worktree", func(t *testing.T, svc *Service) {
			if _, err := svc.db.Exec(`UPDATE sessions SET path = '/wt/a' WHERE id = 's1'`); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1", Path: "/wt/a"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"its project deleted", func(t *testing.T, svc *Service) {
			if err := svc.DeleteProject("p1"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := usageWorkspace(t)
			addSession(t, svc, "p1", "s1", "codex")
			if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{CostUSD: 2, Provider: "codex"}); err != nil {
				t.Fatal(err)
			}
			if err := svc.AddHandsOn("s1", 90); err != nil {
				t.Fatal(err)
			}

			tc.remove(t, svc)

			report := usageReport(t, svc, "", "")
			if report.Total.CostUSD != 2 || report.Total.HandsOnSeconds != 90 || report.Total.Sessions != 1 {
				t.Errorf("total = %+v, want the session's spend and time kept", report.Total)
			}
			if p := report.Projects; len(p) != 1 || p[0].Name != "alpha" {
				t.Errorf("projects = %+v, want alpha kept by name", p)
			}
		})
	}
}

// TestAReportedFigureFilesOnlyWhatItChanges keeps the reported rung from
// billing the scan twice: a report replacing a scanned conversation and its
// sub-agents files the difference, and the tokens the scan counted stay.
func TestAReportedFigureFilesOnlyWhatItChanges(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	_ = svc.SaveCostLedger("s1", "uuid-a", Ledger{CostUSD: 0.5, Tokens: Tokens{Input: 10}, Provider: "claude", Model: "opus"})
	_ = svc.SaveCostLedger("s1", "uuid-a/agent-1.jsonl", Ledger{CostUSD: 0.2, Tokens: Tokens{Input: 5}, Provider: "claude", Model: "haiku"})

	if err := svc.ReplaceConversationCost("s1", "uuid-a", Ledger{CostUSD: 0.9, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReplaceConversationCost("s1", "uuid-a", Ledger{CostUSD: 0.9, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}

	report := usageReport(t, svc, "", "")
	if !nearly(report.Total.CostUSD, 0.9) || report.Total.InputTokens != 15 {
		t.Errorf("total = %+v, want 0.9 and the 15 scanned tokens", report.Total)
	}
	ledger, _ := svc.CostLedger("s1", "uuid-a")
	if ledger.Tokens.Input != 15 {
		t.Errorf("reported row tokens = %+v, want the replaced rows' 15", ledger.Tokens)
	}
}

func nearly(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

// TestAForkNetsOutTheHistoryItCopies is the fork offset in the ledger: the copy
// the fork's first count bills again is taken back off, tokens included.
func TestAForkNetsOutTheHistoryItCopies(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "parent", "claude")
	addSession(t, svc, "p1", "fork", "claude")
	_ = svc.SaveCostLedger("parent", "uuid-parent", Ledger{CostUSD: 1, Tokens: Tokens{Input: 100}, Provider: "claude", Model: "opus"})

	if err := svc.SaveForkCostOffset("fork", "uuid-parent"); err != nil {
		t.Fatal(err)
	}
	_ = svc.SaveCostLedger("fork", "uuid-fork", Ledger{CostUSD: 1.25, Tokens: Tokens{Input: 130}, Provider: "claude", Model: "opus"})

	report := usageReport(t, svc, "", "")
	if !nearly(report.Total.CostUSD, 1.25) || report.Total.InputTokens != 130 {
		t.Errorf("total = %+v, want the parent's 1 and the fork's own 0.25", report.Total)
	}
	if m := report.Models; len(m) != 1 || m[0].Key != "opus" {
		t.Errorf("models = %+v, want the offset under the parent's model", m)
	}
}

// TestAResumeKeepsOneSession is the re-key a resume performs: the spend moves to
// the new id rather than counting the conversation as two sessions.
func TestAResumeKeepsOneSession(t *testing.T) {
	svc := usageWorkspace(t)
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wt1", Label: "wt", Kind: "claude", Path: "/wt/a", NextSeq: 2})
	_ = svc.SaveCostLedger("wt1", "uuid-a", Ledger{CostUSD: 1, Provider: "claude"})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wt1"})

	if _, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/wt/a", NewSessionID: "wt2"}); err != nil {
		t.Fatal(err)
	}
	_ = svc.SaveCostLedger("wt2", "uuid-a", Ledger{CostUSD: 1.5, Provider: "claude"})

	report := usageReport(t, svc, "", "")
	if report.Total.Sessions != 1 || !nearly(report.Total.CostUSD, 1.5) {
		t.Errorf("total = %+v, want 1.5 over one session", report.Total)
	}
}

// TestABotIsBilledForItsSeats is the bot breakdown: the bot's own session, a
// session it opened, and its channel and routine seats.
func TestABotIsBilledForItsSeats(t *testing.T) {
	svc := usageWorkspace(t)
	for _, id := range []string{"atlas", "child", "seat", "triage", "plain"} {
		addSession(t, svc, "p1", id, "claude")
	}
	if _, err := svc.db.Exec(`
INSERT INTO bots (session_id, role, daily_limit) VALUES ('atlas', 'reviewer', 10);
UPDATE sessions SET origin_session_id = 'atlas' WHERE id = 'child';
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
INSERT INTO channel_members (channel_id, session_id, seat) VALUES ('c1', 'atlas', 'seat');
INSERT INTO routines (id, session_id, name, prompt, anchor, seat) VALUES ('r1', 'atlas', 'triage', 'look', 0, 'triage');`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"atlas", "child", "seat", "triage", "plain"} {
		if err := svc.SaveCostLedger(id, "uuid-"+id, Ledger{CostUSD: 1, Provider: "claude"}); err != nil {
			t.Fatal(err)
		}
	}

	bots := usageReport(t, svc, "", "").Bots
	if len(bots) != 1 || bots[0].Key != "atlas" || bots[0].Name != "atlas" || bots[0].CostUSD != 4 || bots[0].Sessions != 4 {
		t.Errorf("bots = %+v, want atlas billed for its four sessions", bots)
	}
}

// TestTheMigrationFilesWhatWasSpentBefore dates the spend lich kept before the
// ledger existed by the last counted turn, as CostTotals did, net of a fork's
// offset, and hands-on time by the day its session closed.
func TestTheMigrationFilesWhatWasSpentBefore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seen := time.Date(2026, 11, 3, 12, 0, 0, 0, time.Local).Unix()
	closed := time.Date(2026, 11, 4, 12, 0, 0, 0, time.Local).Unix()
	seedDB(t, path, `
DROP TABLE usage_daily; DROP TABLE usage_fork_pending; DROP TABLE usage_owed;
ALTER TABLE session_costs DROP COLUMN input_tokens; ALTER TABLE session_costs DROP COLUMN output_tokens;
ALTER TABLE session_costs DROP COLUMN cache_read_tokens; ALTER TABLE session_costs DROP COLUMN cache_write_tokens; ALTER TABLE session_costs DROP COLUMN priced; ALTER TABLE session_costs DROP COLUMN tokens_untracked;
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, kind, fork_cost_offset, is_open, closed_at)
    VALUES ('s1', 'p1', 'one', 'codex', 0.5, 0, `+strconv.FormatInt(closed, 10)+`);
INSERT INTO session_costs (session_id, transcript_id, cost_usd, updated_at)
    VALUES ('s1', 'a', 1.5, `+strconv.FormatInt(seen, 10)+`), ('s1', 'b', 0.25, 0);
INSERT INTO session_hands_on (session_id, seconds) VALUES ('s1', 60);
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addUsageLedger)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	report := usageReport(t, svc, "", "")
	if len(report.Days) != 2 {
		t.Fatalf("days = %+v, want the spend's day and the close's", report.Days)
	}
	if d := report.Days[0]; d.Key != "2026-11-03" || !nearly(d.CostUSD, 1.25) {
		t.Errorf("spend day = %+v, want 1.25 on 2026-11-03", d)
	}
	if d := report.Days[1]; d.Key != "2026-11-04" || d.HandsOnSeconds != 60 {
		t.Errorf("close day = %+v, want 60s on 2026-11-04", d)
	}
	if p := report.Providers; len(p) != 1 || p[0].Key != "codex" {
		t.Errorf("providers = %+v, want codex", p)
	}
}

// TestTheReadoutOffRecordsNoCost is the cost gate alone: with usage.cost off,
// a save files its tokens and no cost, and hands-on time is filed as always.
func TestTheReadoutOffRecordsNoCost(t *testing.T) {
	svc := costWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	_ = svc.SaveCostLedger("s1", "uuid-a", Ledger{CostUSD: 1, Tokens: Tokens{Input: 10}, Provider: "claude"})
	_ = svc.AddHandsOn("s1", 30)

	report := usageReport(t, svc, "", "")
	if report.Readout || !report.Tokens {
		t.Errorf("readout %v tokens %v, want the readout off and tokens on", report.Readout, report.Tokens)
	}
	if report.Total.CostUSD != 0 || report.Total.InputTokens != 10 || report.Total.HandsOnSeconds != 30 {
		t.Errorf("total = %+v, want the tokens and hands-on time, no cost", report.Total)
	}
}

// TestEachGateDropsOnlyItsOwnPart keeps the cost write and the token write
// apart, so either can follow a decision of its own.
func TestEachGateDropsOnlyItsOwnPart(t *testing.T) {
	delta := usageDelta{cost: 1, tokens: Tokens{Input: 10}, handsOn: 5}
	for _, tc := range []struct {
		gates usageGates
		want  usageDelta
	}{
		{usageGates{cost: true, tokens: true}, delta},
		{usageGates{cost: true}, usageDelta{cost: 1, handsOn: 5}},
		{usageGates{tokens: true}, usageDelta{tokens: Tokens{Input: 10}, handsOn: 5}},
		{usageGates{}, usageDelta{handsOn: 5}},
	} {
		if got := tc.gates.apply(delta); got != tc.want {
			t.Errorf("%+v.apply = %+v, want %+v", tc.gates, got, tc.want)
		}
	}
}

// TestAnUnpricedReadOwesItsCost is a transcript read with the readout off: its
// tokens are filed on the day they were read and the row keeps the cost it
// had, so the priced read that follows files the whole cost on its own day
// and no token twice.
func TestAnUnpricedReadOwesItsCost(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	onDay(t, "2026-12-01")
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 50, CostUSD: 7, Tokens: Tokens{Input: 100}, Provider: "claude", Unpriced: true}); err != nil {
		t.Fatal(err)
	}
	if read, _ := svc.CostLedger("s1", "uuid-a"); !read.Unpriced || read.CostUSD != 0 {
		t.Fatalf("row = %+v, want it unpriced with no cost", read)
	}
	onDay(t, "2026-12-02")
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 50, CostUSD: 1, Tokens: Tokens{Input: 100}, Provider: "claude"}); err != nil {
		t.Fatal(err)
	}

	if read, _ := svc.CostLedger("s1", "uuid-a"); read.Unpriced || read.CostUSD != 1 {
		t.Errorf("row = %+v, want it priced at 1", read)
	}
	days := usageReport(t, svc, "", "").Days
	if len(days) != 2 || days[0].InputTokens != 100 || days[0].CostUSD != 0 || days[1].InputTokens != 0 || days[1].CostUSD != 1 {
		t.Errorf("days = %+v, want the tokens on the first and the cost on the second", days)
	}
}

// TestAReportNarrowsToOneProject is the dashboard's project picker: every
// breakdown, the days included, counts only the project it names.
func TestAReportNarrowsToOneProject(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	addSession(t, svc, "p2", "s2", "codex")
	onDay(t, "2026-12-01")
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 10, CostUSD: 1, Provider: "claude"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCostLedger("s2", "uuid-b", Ledger{Offset: 10, CostUSD: 2, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}

	report, err := svc.UsageReport(t.Context(), UsageReportOptions{Project: "p2"})
	if err != nil {
		t.Fatalf("UsageReport: %v", err)
	}
	if report.Total.CostUSD != 2 || report.Total.Sessions != 1 {
		t.Errorf("total = %+v, want p2's 2 over one session", report.Total)
	}
	if p := report.Providers; len(p) != 1 || p[0].Key != "codex" {
		t.Errorf("providers = %+v, want codex alone", p)
	}
	if d := report.Days; len(d) != 1 || d[0].CostUSD != 2 {
		t.Errorf("days = %+v, want one day of 2", d)
	}
}
