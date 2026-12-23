package bots

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

// spend files tokens and dollars of session through the ledger, dated on the
// rig's day: the store dates by the machine's clock.
func (r *rig) spend(t *testing.T, session string, tokens int64, usd float64) {
	t.Helper()
	r.spendings++
	mark := "spend-" + strconv.Itoa(r.spendings)
	if err := r.db.SaveCostLedger(session, mark, store.Ledger{Tokens: store.Tokens{CacheRead: tokens}, CostUSD: usd, Model: mark}); err != nil {
		t.Fatal(err)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	// lich-dev.db under LICH_DEV.
	path, err := filepath.Glob(filepath.Join(dir, "lich", "lich*.db"))
	if err != nil || len(path) != 1 {
		t.Fatal(path, err)
	}
	raw, err := sql.Open("sqlite", path[0])
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`UPDATE usage_daily SET day = ? WHERE model = ?`, r.now.Format(time.DateOnly), mark); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) showCost(t *testing.T, on bool) {
	t.Helper()
	if _, err := r.db.SetSetting(t.Context(), api.SetSettingOptions{Key: "usage.cost", Value: strconv.FormatBool(on)}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) limitSpend(t *testing.T, id string, limit float64, unit string) {
	t.Helper()
	if _, err := r.SetSpendLimit(t.Context(), api.SetBotSpendLimitOptions{SessionID: id, Limit: limit, Unit: unit}); err != nil {
		t.Fatal(err)
	}
}

// listed is a bot as the window is told of it.
func (r *rig) listed(t *testing.T, id string) api.Bot {
	t.Helper()
	bots, err := r.List(t.Context(), api.None{})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bots {
		if b.SessionID == id {
			return b
		}
	}
	t.Fatalf("no bot %s", id)
	return api.Bot{}
}

// spendRig is a bot on kind with a half-hour routine.
func spendRig(t *testing.T, kind string) *rig {
	t.Helper()
	r := newRigOf(t, kind, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	return r
}

// Every provider's bot is held in what it records, below, at and above its
// limit, and one that records nothing is refused a limit.
func TestSpendLimitOnEveryProvider(t *testing.T) {
	covered := map[string]bool{}
	for _, tc := range []struct {
		kind string
		cost bool
		unit string
		// refused is what the error says where no limit can be set.
		refused string
	}{
		{providers.Claude, false, api.SpendTokens, ""},
		{providers.Codex, false, api.SpendTokens, ""},
		{providers.OMP, false, api.SpendTokens, ""},
		{providers.Antigravity, true, api.SpendUSD, ""},
		{providers.OpenCode, true, api.SpendUSD, ""},
		{providers.Crush, true, api.SpendUSD, ""},
		{providers.Antigravity, false, api.SpendUSD, "Antigravity records only its cost"},
		{providers.OpenCode, false, api.SpendUSD, "opencode records only its cost"},
		{providers.Crush, false, api.SpendUSD, "Crush records only its cost"},
		{providers.Cursor, true, api.SpendUSD, "Cursor CLI records no tokens and no cost"},
		{providers.Kiro, true, api.SpendTokens, "Kiro CLI records no tokens and no cost"},
	} {
		covered[tc.kind] = true
		for _, spent := range []struct {
			name   string
			units  int64
			paused bool
		}{{"below", 99, false}, {"at", 100, true}, {"above", 101, true}} {
			t.Run(tc.kind+"/"+strconv.FormatBool(tc.cost)+"/"+spent.name, func(t *testing.T) {
				r := spendRig(t, tc.kind)
				r.showCost(t, tc.cost)
				_, err := r.SetSpendLimit(t.Context(), api.SetBotSpendLimitOptions{SessionID: "atlas", Limit: 100, Unit: tc.unit})
				if tc.refused != "" {
					if err == nil || !strings.Contains(err.Error(), tc.refused) || r.listed(t, "atlas").Spend.Limit != 0 {
						t.Fatalf("err = %v, want %q and nothing saved", err, tc.refused)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if tc.unit == api.SpendTokens {
					r.spend(t, "atlas", spent.units, 0)
				} else {
					r.spend(t, "atlas", 0, float64(spent.units))
				}
				r.advance(30 * time.Minute)
				b := r.listed(t, "atlas")
				if want := (api.BotSpend{Unit: tc.unit, Used: float64(spent.units), Limit: 100, LimitUnit: tc.unit}); b.Spend != want {
					t.Errorf("spend = %+v, want %+v", b.Spend, want)
				}
				if !spent.paused {
					if b.PausedReason != "" || len(r.runs(t, "atlas")) != 1 {
						t.Errorf("bot = %+v, want its routine run", b)
					}
					return
				}
				if b.PausedReason != api.PausedSpend || b.PausedUntil != startOfDay(r.now).AddDate(0, 0, 1).Unix() || len(r.runs(t, "atlas")) != 0 {
					t.Errorf("bot = %+v, want it paused until midnight with no run", b)
				}
			})
		}
	}
	for _, p := range providers.Registry {
		if !covered[p.ID] {
			t.Errorf("%s is not in the table", p.ID)
		}
	}
}

func TestSpendLimitRefusesWhatItCannotHold(t *testing.T) {
	r := newRig(t, "atlas", "plain")
	r.bot(t, "atlas")
	for name, o := range map[string]api.SetBotSpendLimitOptions{
		"another unit":     {SessionID: "atlas", Limit: 5, Unit: api.SpendUSD},
		"no unit":          {SessionID: "atlas", Limit: 5},
		"below zero":       {SessionID: "atlas", Limit: -1, Unit: api.SpendTokens},
		"half a token":     {SessionID: "atlas", Limit: 1.5, Unit: api.SpendTokens},
		"a session no bot": {SessionID: "plain", Limit: 5, Unit: api.SpendTokens},
	} {
		if _, err := r.SetSpendLimit(t.Context(), o); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if s := r.listed(t, "atlas").Spend; s.Limit != 0 {
		t.Errorf("spend = %+v, want no limit saved", s)
	}
}

// A run in flight ends as itself, the next one does not start, and midnight
// starts a new day.
func TestSpendLimitLetsTheRunEndAndLiftsAtMidnight(t *testing.T) {
	r := spendRig(t, providers.Claude)
	r.limitSpend(t, "atlas", 100, api.SpendTokens)
	r.advance(30 * time.Minute)
	r.Observe("atlas", stateBusy)
	r.spend(t, "atlas", 150, 0)
	r.tick()
	if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunRunning {
		t.Fatalf("runs = %+v, want the one in flight going on", runs)
	}
	r.turn("atlas", "[[quiet]]", stateDone)
	r.advance(30 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunQuiet {
		t.Fatalf("runs = %+v, want the first ended and no second", runs)
	}
	r.now = startOfDay(r.now).AddDate(0, 0, 1).Add(-time.Second)
	r.tick()
	if len(r.runs(t, "atlas")) != 1 {
		t.Fatal("ran before midnight")
	}
	r.now = startOfDay(r.now).AddDate(0, 0, 1).Add(30 * time.Minute)
	r.tick()
	if runs := r.runs(t, "atlas"); len(runs) != 2 || r.listed(t, "atlas").Spend.Used != 0 {
		t.Fatalf("runs = %+v, want one more on a new day", runs)
	}
}

// The spend of a session the bot opened counts, and an unrelated one's does not.
func TestSpendLimitCountsTheSessionsTheBotOpened(t *testing.T) {
	r := newRig(t, "atlas", "plain")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	if err := r.sp.add(t.Context(), "atlas", "worker", "worker", "claude", 50); err != nil {
		t.Fatal(err)
	}
	r.limitSpend(t, "atlas", 100, api.SpendTokens)
	r.spend(t, "atlas", 40, 0)
	r.spend(t, "plain", 500, 0)
	r.spend(t, "worker", 59, 0)
	if used := r.listed(t, "atlas").Spend.Used; used != 99 {
		t.Fatalf("used = %v, want 99", used)
	}
	r.spend(t, "worker", 1, 0)
	r.advance(30 * time.Minute)
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedSpend {
		t.Fatalf("bot = %+v, want paused by its worker's spend", b)
	}
}

// Whichever limit is reached first pauses, by its own reason.
func TestTheFirstLimitReachedPauses(t *testing.T) {
	r := spendRig(t, providers.Claude)
	r.limitSpend(t, "atlas", 100, api.SpendTokens)
	if _, err := r.SetLimit(t.Context(), api.SetBotLimitOptions{SessionID: "atlas", DailyLimit: 1}); err != nil {
		t.Fatal(err)
	}
	r.advance(30 * time.Minute)
	r.spend(t, "atlas", 99, 0)
	r.turn("atlas", "[[quiet]]", stateDone)
	r.advance(30 * time.Minute)
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedLimit {
		t.Fatalf("bot = %+v, want paused by its runs", b)
	}
}

// Resume past the limit holds for the rest of the day and not the next; a
// limit set again holds at once.
func TestResumePastTheSpendLimit(t *testing.T) {
	r := spendRig(t, providers.Claude)
	r.limitSpend(t, "atlas", 100, api.SpendTokens)
	r.spend(t, "atlas", 150, 0)
	r.advance(30 * time.Minute)
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedSpend {
		t.Fatalf("bot = %+v, want paused", b)
	}
	if _, err := r.Resume(t.Context(), api.SessionIDOptions{ID: "atlas"}); err != nil {
		t.Fatal(err)
	}
	for want := 1; want <= 2; want++ {
		r.advance(30 * time.Minute)
		if b := r.listed(t, "atlas"); b.PausedUntil != 0 || b.Spend.Off != api.SpendOffResumed || len(r.runs(t, "atlas")) != want {
			t.Fatalf("bot = %+v, want run %d past the limit", b, want)
		}
		r.turn("atlas", "[[quiet]]", stateDone)
	}

	r.now = startOfDay(r.now).AddDate(0, 0, 1).Add(9 * time.Hour)
	r.spend(t, "atlas", 100, 0)
	r.tick()
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedSpend || b.Spend.Off != "" {
		t.Fatalf("next day = %+v, want the limit back", b)
	}

	if _, err := r.Resume(t.Context(), api.SessionIDOptions{ID: "atlas"}); err != nil {
		t.Fatal(err)
	}
	r.limitSpend(t, "atlas", 90, api.SpendTokens)
	r.advance(30 * time.Minute)
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedSpend {
		t.Fatalf("bot = %+v, want the new limit to hold", b)
	}
	r.limitSpend(t, "atlas", 0, "")
	if b := r.listed(t, "atlas"); b.PausedUntil != 0 || b.Spend.Limit != 0 {
		t.Fatalf("bot = %+v, want no limit and no pause", b)
	}
}

// The same limit set again after Resume, which Turn on does, holds at once: a
// bot past it is paused by the call itself, and one below it runs.
func TestTheSameSpendLimitSetAgainAfterResume(t *testing.T) {
	for name, tc := range map[string]struct {
		spent  int64
		reason string
		runs   int
	}{"past it": {150, api.PausedSpend, 0}, "below it": {40, "", 1}} {
		t.Run(name, func(t *testing.T) {
			r := spendRig(t, providers.Claude)
			r.limitSpend(t, "atlas", 100, api.SpendTokens)
			r.spend(t, "atlas", tc.spent, 0)
			if err := r.db.ResumeBotSpend("atlas", r.now.Format(time.DateOnly)); err != nil {
				t.Fatal(err)
			}
			if b := r.listed(t, "atlas"); b.Spend.Off != api.SpendOffResumed {
				t.Fatalf("spend = %+v, want it off", b.Spend)
			}
			r.limitSpend(t, "atlas", 100, api.SpendTokens)
			if b := r.listed(t, "atlas"); b.Spend.Off != "" || b.PausedReason != tc.reason || (b.PausedUntil > r.now.Unix()) != (tc.reason != "") {
				t.Fatalf("bot = %+v, want the limit on and paused %q at once", b, tc.reason)
			}
			r.advance(30 * time.Minute)
			if b := r.listed(t, "atlas"); b.PausedReason != tc.reason || len(r.runs(t, "atlas")) != tc.runs {
				t.Fatalf("bot = %+v, want paused %q after %d runs", b, tc.reason, tc.runs)
			}
		})
	}
}

// A limit already passed leaves a pause something else set as it is.
func TestASpendLimitAlreadyPassedKeepsAnotherPause(t *testing.T) {
	r := spendRig(t, providers.Claude)
	r.spend(t, "atlas", 150, 0)
	until := r.now.AddDate(1, 0, 0).Unix()
	if err := r.db.SetBotPause("atlas", until, api.PausedFailures); err != nil {
		t.Fatal(err)
	}
	r.limitSpend(t, "atlas", 100, api.SpendTokens)
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedFailures || b.PausedUntil != until {
		t.Fatalf("bot = %+v, want it still paused by its failures", b)
	}
}

// Resuming a bot paused for anything else leaves the limit it is past in force:
// the pause said nothing of it, so its next routine pauses it by its own reason.
func TestResumeFromAnotherPauseKeepsTheSpendLimit(t *testing.T) {
	for _, reason := range []string{api.PausedFailures, api.PausedLimit} {
		t.Run(reason, func(t *testing.T) {
			r := spendRig(t, providers.Claude)
			r.limitSpend(t, "atlas", 100, api.SpendTokens)
			r.spend(t, "atlas", 150, 0)
			if err := r.db.SetBotPause("atlas", r.now.Add(24*time.Hour).Unix(), reason); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Resume(t.Context(), api.SessionIDOptions{ID: "atlas"}); err != nil {
				t.Fatal(err)
			}
			if b := r.listed(t, "atlas"); b.PausedUntil != 0 || b.Spend.Off != "" {
				t.Fatalf("bot = %+v, want it resumed with its limit on", b)
			}
			r.advance(30 * time.Minute)
			if b := r.listed(t, "atlas"); b.PausedReason != api.PausedSpend || len(r.runs(t, "atlas")) != 0 {
				t.Fatalf("bot = %+v, want it paused by its spend with no run", b)
			}
		})
	}
}

// Resuming a bot its limit does not hold yet leaves the limit in force.
func TestResumeUnderTheSpendLimitKeepsIt(t *testing.T) {
	r := spendRig(t, providers.Claude)
	r.limitSpend(t, "atlas", 100, api.SpendTokens)
	if _, err := r.Resume(t.Context(), api.SessionIDOptions{ID: "atlas"}); err != nil {
		t.Fatal(err)
	}
	r.spend(t, "atlas", 100, 0)
	r.advance(30 * time.Minute)
	if b := r.listed(t, "atlas"); b.PausedReason != api.PausedSpend {
		t.Fatalf("bot = %+v, want paused", b)
	}
}

// A saved limit its sessions no longer record pauses nothing on the old number
// and says why it is off: the cost hidden, or the bot moved to another agent.
func TestASpendLimitNothingRecordsPausesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		kind, unit, off string
		lose            func(t *testing.T, r *rig) (bot string)
	}{
		"cost hidden": {providers.OpenCode, api.SpendUSD, api.SpendOffCostHidden, func(t *testing.T, r *rig) string {
			r.showCost(t, false)
			return "atlas"
		}},
		"moved to an agent of another unit": {providers.OpenCode, api.SpendUSD, api.SpendOffUnitChanged, func(t *testing.T, r *rig) string {
			return r.moveTo(t, providers.Codex)
		}},
		"moved to an agent that records nothing": {providers.OpenCode, api.SpendUSD, api.SpendOffNotRecorded, func(t *testing.T, r *rig) string {
			return r.moveTo(t, providers.Kiro)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r := spendRig(t, tc.kind)
			r.showCost(t, true)
			r.limitSpend(t, "atlas", 100, tc.unit)
			r.spend(t, "atlas", 0, 500)
			bot := tc.lose(t, r)
			r.advance(30 * time.Minute)
			b := r.listed(t, bot)
			if b.PausedUntil != 0 || len(r.runs(t, bot)) != 1 {
				t.Errorf("bot = %+v, want its routine run", b)
			}
			if b.Spend.Off != tc.off || b.Spend.Limit != 100 || b.Spend.LimitUnit != tc.unit || b.Spend.Used != 0 {
				t.Errorf("spend = %+v, want the saved limit, off for %q", b.Spend, tc.off)
			}
		})
	}
}

// moveTo moves atlas to another agent and returns its new session.
func (r *rig) moveTo(t *testing.T, kind string) string {
	t.Helper()
	if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "atlas", Kind: kind}); err != nil {
		t.Fatal(err)
	}
	bots, err := r.db.Bots()
	if err != nil || len(bots) != 1 {
		t.Fatal(bots, err)
	}
	return bots[0].SessionID
}

// The window hears of a bot's spend from the bots event, once a change.
func TestSpendReachesTheWindow(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	sent := func() int {
		r.f.mu.Lock()
		defer r.f.mu.Unlock()
		n := 0
		for _, e := range r.f.events {
			if e == api.BotsEvent.Name {
				n++
			}
		}
		return n
	}
	r.tick()
	before := sent()
	r.tick()
	if got := sent(); got != before {
		t.Fatalf("sent %d with nothing spent", got-before)
	}
	r.spend(t, "atlas", 10, 0)
	r.tick()
	if got := sent(); got != before+1 {
		t.Fatalf("sent %d after a spend, want 1", got-before)
	}
}
