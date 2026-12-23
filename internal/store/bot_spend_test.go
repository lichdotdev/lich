package store

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// What each provider records decides what its bot is limited in, in a terminal
// and in a chat, with the cost shown and hidden. Written out, not read back
// from spendUnit: they are what the usage ledger was measured to hold
// (docs/ceilings.md). Crush has no chat.
func TestWhatEachProvidersBotIsLimitedIn(t *testing.T) {
	const tokens, usd, hidden, none = api.SpendTokens, api.SpendUSD, api.SpendOffCostHidden, api.SpendOffNotRecorded
	type answer struct{ unit, off string }
	covered := map[string]bool{}
	for _, tc := range []struct {
		kind                                           string
		terminal, chat, terminalWithCost, chatWithCost answer
	}{
		{providers.Claude, answer{tokens, ""}, answer{tokens, ""}, answer{tokens, ""}, answer{usd, ""}},
		{providers.Codex, answer{tokens, ""}, answer{tokens, ""}, answer{tokens, ""}, answer{tokens, ""}},
		{providers.OMP, answer{tokens, ""}, answer{tokens, ""}, answer{tokens, ""}, answer{tokens, ""}},
		{providers.Antigravity, answer{"", hidden}, answer{"", hidden}, answer{usd, ""}, answer{usd, ""}},
		{providers.OpenCode, answer{"", hidden}, answer{"", hidden}, answer{usd, ""}, answer{usd, ""}},
		{providers.Crush, answer{"", hidden}, answer{"", hidden}, answer{usd, ""}, answer{usd, ""}},
		{providers.Cursor, answer{"", none}, answer{"", none}, answer{"", none}, answer{"", none}},
		{providers.Kiro, answer{"", none}, answer{"", none}, answer{"", none}, answer{"", none}},
	} {
		covered[tc.kind] = true
		for _, c := range []struct {
			chat, cost bool
			want       answer
		}{{false, false, tc.terminal}, {true, false, tc.chat}, {false, true, tc.terminalWithCost}, {true, true, tc.chatWithCost}} {
			if unit, off := spendUnit(tc.kind, c.chat, c.cost); (answer{unit, off}) != c.want {
				t.Errorf("%s (chat %v, cost %v) = %q %q, want %+v", tc.kind, c.chat, c.cost, unit, off, c.want)
			}
		}
	}
	for _, p := range providers.Registry {
		if !covered[p.ID] {
			t.Errorf("%s is not in the table", p.ID)
		}
	}
}

// A bot's spend is the Usage screen's figure for it that day: its own session,
// one it opened and its seats, cache included, and no other day's.
func TestABotsSpendIsWhatTheUsageScreenShows(t *testing.T) {
	svc := usageWorkspace(t)
	for _, id := range []string{"atlas", "child", "seat", "plain"} {
		addSession(t, svc, "p1", id, "claude")
	}
	if _, err := svc.db.Exec(`
INSERT INTO bots (session_id, role, daily_limit) VALUES ('atlas', 'reviewer', 10);
UPDATE sessions SET origin_session_id = 'atlas' WHERE id = 'child';
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
INSERT INTO channel_members (channel_id, session_id, seat) VALUES ('c1', 'atlas', 'seat');`); err != nil {
		t.Fatal(err)
	}
	for i, day := range []string{"2026-12-01", "2026-12-02"} {
		onDay(t, day)
		n := int64(i + 1)
		for _, id := range []string{"atlas", "child", "seat", "plain"} {
			if err := svc.SaveCostLedger(id, "uuid-"+id, Ledger{Offset: n, Tokens: Tokens{Input: n, Output: 10 * n, CacheRead: 100 * n, CacheWrite: 1000 * n}, Provider: "claude"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	spends, err := svc.BotSpends("2026-12-02")
	if err != nil || len(spends) != 1 {
		t.Fatal(spends, err)
	}
	f := usageReport(t, svc, "2026-12-02", "2026-12-02").Bots[0].UsageFigures
	if want := float64(f.InputTokens + f.OutputTokens + f.CacheReadTokens + f.CacheWriteTokens); spends["atlas"].Used != want || want != 3333 {
		t.Errorf("spend = %+v, want the report's %v (3333)", spends["atlas"], want)
	}
}

// A limit set in a unit the bot's sessions no longer record says so, and an
// older pause of its own is lifted by the next one set.
func TestABotSpendLimitSaysWhyItDoesNotHold(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "atlas", "opencode")
	if _, err := svc.SetBotRole("atlas", "role", 48); err != nil {
		t.Fatal(err)
	}
	off := func(want string) {
		t.Helper()
		spends, err := svc.BotSpends(usageDay())
		if err != nil || spends["atlas"].Off != want {
			t.Fatalf("spend = %+v %v, want off %q", spends["atlas"], err, want)
		}
	}
	off("")
	if err := svc.SetBotSpendLimit("atlas", 5, api.SpendUSD); err != nil {
		t.Fatal(err)
	}
	off("")
	if err := svc.ResumeBotSpend("atlas", usageDay()); err != nil {
		t.Fatal(err)
	}
	off(api.SpendOffResumed)
	if err := svc.SetBotPause("atlas", 99, api.PausedSpend); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBotSpendLimit("atlas", 6, api.SpendUSD); err != nil {
		t.Fatal(err)
	}
	off("")
	if b, _, _ := svc.Bot("atlas"); b.PausedUntil != 0 || b.PausedReason != "" {
		t.Errorf("bot = %+v, want the old limit's pause lifted", b)
	}
	if err := svc.SetBotPause("atlas", 99, api.PausedFailures); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBotSpendLimit("atlas", 2_000_000, api.SpendTokens); err != nil {
		t.Fatal(err)
	}
	off(api.SpendOffUnitChanged)
	if b, _, _ := svc.Bot("atlas"); b.PausedUntil != 99 || b.PausedReason != api.PausedFailures {
		t.Errorf("bot = %+v, want the failures' pause kept", b)
	}
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: costReadoutKey, Value: "false"}); err != nil {
		t.Fatal(err)
	}
	off(api.SpendOffCostHidden)
}

// A bot of an older lich has no spend limit and keeps everything else.
func TestAnOlderBotHasNoSpendLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
ALTER TABLE bots DROP COLUMN spend_limit; ALTER TABLE bots DROP COLUMN spend_unit; ALTER TABLE bots DROP COLUMN spend_resumed;
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, kind) VALUES ('atlas', 'p1', 'atlas', 'claude');
INSERT INTO bots (session_id, role, daily_limit, paused_until, paused_reason, failures) VALUES ('atlas', 'Lead', 7, 99, 'limit', 2);
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addBotSpendLimit)))
	if svc, err = open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	b, ok, err := svc.Bot("atlas")
	if err != nil || !ok || b.DailyLimit != 7 || b.PausedUntil != 99 || b.PausedReason != api.PausedLimit || b.Failures != 2 {
		t.Errorf("bot = %+v %v %v, want it as it was", b, ok, err)
	}
	spends, err := svc.BotSpends(usageDay())
	if want := (api.BotSpend{Unit: api.SpendTokens}); err != nil || spends["atlas"] != want {
		t.Errorf("spend = %+v %v, want %+v", spends["atlas"], err, want)
	}
}
