package store

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// legacyStore opens a store whose session_costs row for s1 was written before
// the ledger counted tokens: a running cost and no tokens, as a database
// migrated to the ledger holds it.
func legacyStore(t *testing.T, kind string) *Service {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seen := time.Date(2026, 11, 3, 12, 0, 0, 0, time.Local).Unix()
	seedDB(t, path, `
DROP TABLE usage_daily; DROP TABLE usage_fork_pending; DROP TABLE usage_owed;
ALTER TABLE session_costs DROP COLUMN input_tokens; ALTER TABLE session_costs DROP COLUMN output_tokens;
ALTER TABLE session_costs DROP COLUMN cache_read_tokens; ALTER TABLE session_costs DROP COLUMN cache_write_tokens;
ALTER TABLE session_costs DROP COLUMN priced; ALTER TABLE session_costs DROP COLUMN tokens_untracked;
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, kind) VALUES ('s1', 'p1', 'one', '`+kind+`');
INSERT INTO session_costs (session_id, transcript_id, byte_offset, cost_usd, updated_at)
    VALUES ('s1', 'conv', 4096, 1.0, `+strconv.FormatInt(seen, 10)+`);
INSERT INTO settings (key, project_id, value) VALUES ('usage.cost', '', 'true');
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addUsageLedger)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

// TestTheFirstCountAfterTheMigrationFilesOnlyNewTokens: a row counted before
// the ledger had tokens holds none, so a reader that hands over the
// conversation's whole running total (Codex, oh-my-pi) would file every token
// the conversation ever spent on the first day after the migration. That
// first total is the starting point instead, and only what follows it is
// filed. Claude Code resumes from its offset, so what it hands over is new
// already and is filed as it comes.
func TestTheFirstCountAfterTheMigrationFilesOnlyNewTokens(t *testing.T) {
	for _, tc := range []struct {
		provider      string
		first, second Ledger
		wantTokens    int64
	}{
		{"codex",
			Ledger{CostUSD: 1.2, Tokens: Tokens{Input: 1000}},
			Ledger{CostUSD: 1.3, Tokens: Tokens{Input: 1100}}, 100},
		{"omp",
			Ledger{CostUSD: 1.2, Tokens: Tokens{Input: 5000}},
			Ledger{CostUSD: 1.3, Tokens: Tokens{Input: 5040}}, 40},
		{"claude",
			Ledger{Offset: 5000, CostUSD: 1.2, Tokens: Tokens{Input: 30}},
			Ledger{Offset: 6000, CostUSD: 1.3, Tokens: Tokens{Input: 50}}, 50},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			svc := legacyStore(t, tc.provider)
			onDay(t, "2026-12-05")
			save := svc.ResetCostLedger
			if tc.provider == "claude" {
				save = svc.SaveCostLedger
			}
			for _, l := range []Ledger{tc.first, tc.second} {
				l.Provider = tc.provider
				if err := save("s1", "conv", l); err != nil {
					t.Fatal(err)
				}
			}

			day := usageReport(t, svc, "2026-12-05", "2026-12-05").Total
			if day.InputTokens != tc.wantTokens || !nearly(day.CostUSD, 0.3) {
				t.Errorf("the day after the migration = %+v, want %d tokens and the 0.3 spent", day, tc.wantTokens)
			}
		})
	}
}

// TestAClaudeRereadAfterTheMigrationFilesNoBacklog is the same starting point
// for the one Claude Code count that starts from the top: a row read again
// (its cost reported, or read with the readout off) hands over the whole
// transcript's tokens, which a legacy row never counted.
func TestAClaudeRereadAfterTheMigrationFilesNoBacklog(t *testing.T) {
	svc := legacyStore(t, "claude")
	onDay(t, "2026-12-05")

	if err := svc.ResetCostLedger("s1", "conv", Ledger{Offset: 4096, CostUSD: 1.0, Tokens: Tokens{Input: 900}, Provider: "claude"}); err != nil {
		t.Fatal(err)
	}

	if day := usageReport(t, svc, "2026-12-05", "2026-12-05").Total; day.InputTokens != 0 {
		t.Errorf("the reread filed %d tokens, want none: they were spent before the ledger", day.InputTokens)
	}
}

// forkWorkspace is a parent that has spent 1 USD and 100 input tokens on its
// conversation, with hands-on time filed the day after, and a fork of it.
func forkWorkspace(t *testing.T) *Service {
	t.Helper()
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "parent", "claude")
	addSession(t, svc, "p1", "fork", "claude")
	onDay(t, "2026-12-01")
	if err := svc.SaveCostLedger("parent", "uuid-parent", Ledger{Offset: 10, CostUSD: 1, Tokens: Tokens{Input: 100}, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}
	onDay(t, "2026-12-02")
	if err := svc.AddHandsOn("parent", 60); err != nil {
		t.Fatal(err)
	}
	return svc
}

// TestAForkFilesNothingBeforeItSpends: the history a fork inherits is taken off
// what the fork's own count bills again, not filed as a negative the day it
// spawns. A fork that never counts a turn leaves the parent's spend whole.
func TestAForkFilesNothingBeforeItSpends(t *testing.T) {
	svc := forkWorkspace(t)

	if err := svc.SaveForkCostOffset("fork", "uuid-parent"); err != nil {
		t.Fatal(err)
	}

	report := usageReport(t, svc, "", "")
	if report.Total.CostUSD != 1 || report.Total.InputTokens != 100 {
		t.Errorf("total = %+v, want the parent's 1 USD and 100 tokens untouched", report.Total)
	}
	for _, d := range report.Days {
		if d.CostUSD < 0 || d.InputTokens < 0 {
			t.Errorf("day %s = %+v, want nothing negative", d.Key, d.UsageFigures)
		}
	}
}

// TestAForkOffsetIsTakenOnce is a spawn that runs twice for one fork (a
// respawn): the inherited history is still taken off once.
func TestAForkOffsetIsTakenOnce(t *testing.T) {
	svc := forkWorkspace(t)
	for range 2 {
		if err := svc.SaveForkCostOffset("fork", "uuid-parent"); err != nil {
			t.Fatal(err)
		}
	}
	// The fork's first count bills the copy (1 USD, 100 tokens) and 0.25 USD
	// and 30 tokens of its own.
	if err := svc.SaveCostLedger("fork", "uuid-fork", Ledger{Offset: 20, CostUSD: 1.25, Tokens: Tokens{Input: 130}, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}

	report := usageReport(t, svc, "", "")
	if !nearly(report.Total.CostUSD, 1.25) || report.Total.InputTokens != 130 {
		t.Errorf("total = %+v, want the parent's 1 and 100 plus the fork's own 0.25 and 30", report.Total)
	}
	if cost, _ := svc.SessionCost("fork"); !nearly(cost, 0.25) {
		t.Errorf("fork SessionCost = %v, want its own 0.25", cost)
	}
}

// TestAForkOffsetFilesUnderNoEmptyModel: the parent's hands-on row names no
// model, and the offset must not land on it.
func TestAForkOffsetFilesUnderNoEmptyModel(t *testing.T) {
	svc := forkWorkspace(t)
	if err := svc.SaveForkCostOffset("fork", "uuid-parent"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCostLedger("fork", "uuid-fork", Ledger{Offset: 20, CostUSD: 1.25, Tokens: Tokens{Input: 130}, Provider: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}

	for _, m := range usageReport(t, svc, "", "").Models {
		if m.Key == "" && (m.CostUSD != 0 || m.InputTokens != 0) {
			t.Errorf("model %q = %+v, want no spend under an empty model", m.Key, m.UsageFigures)
		}
	}
}

// TestAUsagePeriodMustBeOne refuses a period that ends before it starts and a
// day that is not one, rather than answering them with nothing spent.
func TestAUsagePeriodMustBeOne(t *testing.T) {
	svc := usageWorkspace(t)
	for _, opts := range []UsageReportOptions{
		{From: "2026-12-05", To: "2026-12-01"},
		{From: "yesterday"},
		{To: "2026-13-01"},
	} {
		if _, err := svc.UsageReport(t.Context(), opts); err == nil {
			t.Errorf("UsageReport(%+v) = nil error, want a refusal", opts)
		}
	}
	if _, err := svc.UsageReport(t.Context(), UsageReportOptions{From: "2026-12-01", To: "2026-12-01"}); err != nil {
		t.Errorf("a one-day period: %v", err)
	}
}

// TestCostCountedLaterLandsOnTheDayItsTokensDid: a save with the cost readout
// off files its tokens that day and owes the cost; once the readout is on, the
// cost lands on the day of the tokens it prices, not the day it was worked
// out. A cost lich prices itself (Claude Code, Codex) is priced by the reader
// (Ledger.Owed); one the provider reported (oh-my-pi, Antigravity) was known
// all along and is released as it was.
func TestCostCountedLaterLandsOnTheDayItsTokensDid(t *testing.T) {
	for _, tc := range []struct {
		provider string
		// off is the save with the readout off, on the one after it is on.
		off, on  Ledger
		reported bool
	}{
		{provider: "claude",
			off: Ledger{Offset: 100, Tokens: Tokens{Input: 100}, Model: "opus", Unpriced: true},
			on: Ledger{Offset: 100, CostUSD: 0.5, Tokens: Tokens{Input: 100}, Model: "opus",
				Owed: []Owed{{TranscriptID: "conv", Day: "2026-12-01", Model: "opus", CostUSD: 0.5}}}},
		{provider: "codex",
			off: Ledger{Tokens: Tokens{Input: 100}, Model: "gpt", Unpriced: true},
			on: Ledger{CostUSD: 0.5, Tokens: Tokens{Input: 100}, Model: "gpt",
				Owed: []Owed{{TranscriptID: "conv", Day: "2026-12-01", Model: "gpt", CostUSD: 0.5}}}},
		{provider: "omp",
			off: Ledger{CostUSD: 0.5, Tokens: Tokens{Input: 100}, Model: "rig"},
			on:  Ledger{CostUSD: 0.5, Tokens: Tokens{Input: 100}, Model: "rig"}},
		{provider: "antigravity", reported: true,
			off: Ledger{CostUSD: 0.5, Model: "gemini"},
			on:  Ledger{CostUSD: 0.5, Model: "gemini"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			svc := costWorkspace(t)
			addSession(t, svc, "p1", "s1", tc.provider)
			save := func(l Ledger) {
				l.Provider = tc.provider
				err := svc.ResetCostLedger("s1", "conv", l)
				if tc.reported {
					err = svc.ReplaceConversationCost("s1", "conv", l)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			onDay(t, "2026-12-01")
			save(tc.off)
			onDay(t, "2026-12-03")
			if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: costReadoutKey, Value: "true"}); err != nil {
				t.Fatal(err)
			}
			save(tc.on)

			days := usageReport(t, svc, "", "").Days
			if len(days) != 1 || days[0].Key != "2026-12-01" || !nearly(days[0].CostUSD, 0.5) {
				t.Errorf("days = %+v, want the 0.5 on 2026-12-01, the day of its tokens", days)
			}
		})
	}
}
