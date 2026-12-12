//go:build !windows

// Unix-tagged with the helpers it reuses (usage_history_test.go,
// usage_tokenonly_test.go). Nothing here is platform-specific.

package terminal

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

const unknownModel = "model-nobody-priced"

// holdOld gives s1 the conversation "old", which ran before the ledger.
func (r *ledgerRig) holdOld() {
	r.t.Helper()
	if err := r.rows.SetProviderSession("s1", "old"); err != nil {
		r.t.Fatal(err)
	}
}

// upgradeFiled is upgrade on a database whose ledger holds what the migration
// files of the rows from before it: their cost, and no tokens.
func (r *ledgerRig) upgradeFiled(cost float64, input int64) {
	r.t.Helper()
	r.upgrade()
	r.clearTokens()
	r.wantFiled("the update", input, cost)
}

// clearTokens takes off the rows and the ledger what this build counted in the
// place of one that counted no tokens.
func (r *ledgerRig) clearTokens() {
	r.t.Helper()
	execLedgerDB(r.t, `
UPDATE session_costs SET input_tokens = 0, output_tokens = 0, cache_read_tokens = 0, cache_write_tokens = 0;
UPDATE usage_daily SET input_tokens = 0, output_tokens = 0, cache_read_tokens = 0, cache_write_tokens = 0`)
}

func (r *ledgerRig) wantCost(when string, cost float64) {
	r.t.Helper()
	report, err := r.rows.UsageReport(r.t.Context(), api.UsageReportOptions{})
	if err != nil {
		r.t.Fatal(err)
	}
	if got := report.Total.CostUSD; !nearly(got, cost) {
		r.t.Errorf("%s: filed $%v, want $%v", when, got, cost)
	}
}

// growAgain adds the turn after oldConversation's next, as large as it.
func (r *ledgerRig) growAgain(tc oldConversation, src usageSource) {
	r.t.Helper()
	switch tc.kind {
	case providers.Claude:
		appendRollout(r.t, src.path, costLineJSON("m3", modelOpus, 10, 5, 0, 0)+"\n")
	case providers.Codex:
		appendRollout(r.t, src.path, codexTokenLineJSON(1020, 0, 0, 510)+"\n")
	case providers.OMP:
		appendRollout(r.t, src.path, ompAssistant("a3", "rig/one", 0.06)+"\n")
	case providers.OpenCode:
		setSessionCost(r.t, src.path, "session", 3.12)
	case providers.Crush:
		setSessionCost(r.t, src.path, "sessions", 3.12)
	case providers.Antigravity:
		r.report("old", 3.12)
	}
}

func execLedgerDB(t *testing.T, statements string) {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "lich", "lich*.db"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("databases %v (%v), want one", paths, err)
	}
	db, err := sql.Open("sqlite", paths[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(statements); err != nil {
		t.Fatal(err)
	}
}

func plantBeside(t *testing.T, path, name, body string) string {
	t.Helper()
	planted := filepath.Join(filepath.Dir(path), name)
	if err := os.WriteFile(planted, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return planted
}

// unreadable runs fn with a directory in the file's place, which opens and
// fails to read for any user, root included.
func unreadable(t *testing.T, path string, fn func()) {
	t.Helper()
	swapped(t, path, func() error { return os.Mkdir(path, 0o755) }, fn)
}

// unlistable runs fn with a file in the place of the folder path is in.
func unlistable(t *testing.T, path string, fn func()) {
	t.Helper()
	dir := filepath.Dir(path)
	swapped(t, dir, func() error { return os.WriteFile(dir, nil, 0o600) }, fn)
}

func swapped(t *testing.T, path string, plant func() error, fn func()) {
	t.Helper()
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	if err := plant(); err != nil {
		t.Fatal(err)
	}
	fn()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".away", path); err != nil {
		t.Fatal(err)
	}
}

// TestASubAgentStartedAfterARestartIsFiled: a chat from before the ledger that
// reported, restarted and then ran a new sub-agent files that sub-agent whole,
// and none of what the report before the restart covered, its old sub-agents
// included.
func TestASubAgentStartedAfterARestartIsFiled(t *testing.T) {
	for _, tc := range []struct{ hasRow, costOn, atOnce bool }{
		{true, true, true}, {true, true, false}, {true, false, true}, {true, false, false},
		{false, true, true}, {false, true, false}, {false, false, true}, {false, false, false},
	} {
		// atOnce is the sub-agent that starts after the first restart, and
		// otherwise after two that found nothing new.
		t.Run(fmt.Sprintf("row=%v cost=%v atOnce=%v", tc.hasRow, tc.costOn, tc.atOnce), func(t *testing.T) {
			oldConversations()[0].plant(t) // $6 and a sub-agent's $0.30.
			src, _ := usageSourceFor("old", "")
			r := newLedgerRig(t, providers.Claude, true)
			r.holdOld()
			count := func() { r.svc.sessionCost("s1", src, modelOpus) }
			before := 0.0
			if tc.hasRow {
				before = 6.3
				r.report("old", before)
				count()
			}
			r.upgrade()
			r.report("old", 6.4)
			count()
			if tc.hasRow {
				before = 6.4
			}
			r.wantFiled("the report after the update", 0, before)

			for i := range map[bool]int{true: 0, false: 2}[tc.atOnce] {
				r.restart()
				r.setCost(tc.costOn)
				count()
				r.setCost(true)
				r.wantFiled(fmt.Sprintf("restart %d", i+1), 0, before)
				r.report("old", 6.4)
				count()
				r.wantFiled(fmt.Sprintf("restart %d, reported", i+1), 0, before)
			}
			r.restart()
			r.setCost(tc.costOn)
			writeSubagentTranscript(t, "old", "agent-new", costLineJSON("n1", modelOpus, 5000, 0, 0, 0)+"\n")
			count()
			r.setCost(true)
			r.report("old", 11.4)
			count()
			r.wantFiled("the new sub-agent", 5000, before+5)
		})
	}
}

// TestALostSubAgentSwallowsNoNewTurn: the tokens a report covered of a
// sub-agent whose file is gone are nobody else's, whether the recount has
// prices or not.
func TestALostSubAgentSwallowsNoNewTurn(t *testing.T) {
	for _, costOn := range []bool{true, false} {
		t.Run(fmt.Sprintf("cost=%v", costOn), func(t *testing.T) {
			writeTranscript(t, "conv", costLineJSON("m1", modelOpus, 100, 0, 0, 0)+"\n")
			writeSubagentTranscript(t, "conv", "agent-a", costLineJSON("a1", modelOpus, 900, 0, 0, 0)+"\n")
			src, _ := usageSourceFor("conv", "")
			lost := claudeSubagentPaths("conv")[0]
			r := newLedgerRig(t, providers.Claude, true)
			count := func() { r.svc.sessionCost("s1", src, modelOpus) }
			count()
			r.report("conv", 1)
			count()
			r.restart()
			r.setCost(costOn)
			if err := os.Remove(lost); err != nil {
				t.Fatal(err)
			}
			count()
			appendRollout(t, src.path, costLineJSON("m2", modelOpus, 50, 0, 0, 0)+"\n")
			count()
			if costOn {
				r.wantFiled("a new turn", 1050, 1.05)
				return
			}
			r.wantFiled("a new turn, without prices", 1050, 1)
			r.setCost(true)
			r.report("conv", 1.05)
			count()
			r.wantFiled("a new turn, reported", 1050, 1.05)
		})
	}
}

// readRows is the real store counting the billable responses the scans go
// through, as readCounter does for the stub.
type readRows struct {
	*store.Service
	read *int
}

func (c readRows) CountedElsewhere(sessionID, transcriptID, responseID string) (bool, error) {
	*c.read++
	return c.Service.CountedElsewhere(sessionID, transcriptID, responseID)
}

// TestAnUnpricedHistoryIsNotReadAgain: an old conversation whose history holds
// a turn nothing can price, its own or a sub-agent's, is read from where it
// stopped on each report.
func TestAnUnpricedHistoryIsNotReadAgain(t *testing.T) {
	priced := costLineJSON("p1", modelOpus, 100, 0, 0, 0) + "\n" + costLineJSON("p2", modelOpus, 100, 0, 0, 0) + "\n"
	unpriced := costLineJSON("u1", unknownModel, 50, 0, 0, 0) + "\n" + costLineJSON("u2", modelOpus, 50, 0, 0, 0) + "\n"
	for _, tc := range []struct{ name, main, sub string }{
		{"the conversation", unpriced, priced},
		{"a sub-agent", priced, unpriced},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTranscript(t, "old", tc.main)
			writeSubagentTranscript(t, "old", "agent-a", tc.sub)
			src, _ := usageSourceFor("old", "")
			r := newLedgerRig(t, providers.Claude, false)
			r.holdOld()
			r.upgrade()
			counter := readRows{r.rows, new(int)}
			svc := New(counter, nil, events.New())
			prices := fixedRates{modelOpus: testRate[modelOpus]}
			svc.prices = prices
			svc.sessionCost("s1", src, "")
			r.setCost(true)
			svc.sessionCost("s1", src, "")

			for i := range 3 {
				appendRollout(t, src.path, costLineJSON(fmt.Sprint("n", i), modelOpus, 10, 0, 0, 0)+"\n")
				*counter.read = 0
				svc.sessionCost("s1", src, "")
				if *counter.read != 1 {
					t.Errorf("report %d read %d turns, want the new one alone", i+1, *counter.read)
				}
			}

			r.wantFiled("unpriced", 30, map[bool]float64{true: 0, false: 0.03}[tc.main == unpriced])
			prices[unknownModel] = testRate[modelOpus]
			svc.sessionCost("s1", src, "")
			r.wantFiled("once priced", 30, 0.03)
		})
	}
}

// TestAForkMadeWithoutPricesOwesItsWholeHistory: the parent's row stopped at $1
// when the readout went off, and the conversation went on before the update. A
// fork made with the readout still off copies all of it, so that is what it
// nets once there are prices, on the footer and in the ledger.
func TestAForkMadeWithoutPricesOwesItsWholeHistory(t *testing.T) {
	claudeStart := costLineJSON("m1", modelOpus, 1000, 0, 0, 0) + "\n"
	codexStart := codexTurnContextJSON("gpt-5.1-codex") + "\n" + codexTokenLineJSON(1000, 0, 0, 0) + "\n"
	for _, tc := range []struct {
		kind, model, start, rest, own, file string
		write                               func(t *testing.T, id, body string)
	}{
		{providers.Claude, modelOpus, claudeStart, costLineJSON("m2", modelOpus, 5000, 0, 0, 0) + "\n",
			costLineJSON("f1", modelOpus, 10, 0, 0, 0) + "\n", "fork.jsonl", writeTranscript},
		{providers.Codex, "gpt-5.1-codex", codexStart, codexTokenLineJSON(6000, 0, 0, 0) + "\n",
			codexTokenLineJSON(6010, 0, 0, 0) + "\n", "rollout-now-fork.jsonl", writeCodexTranscript},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			tc.write(t, "old", tc.start)
			parent, _ := usageSourceFor("old", "")
			r := newLedgerRig(t, tc.kind, true)
			r.holdOld()
			r.svc.sessionCost("s1", parent, tc.model)
			r.setCost(false)
			appendRollout(t, parent.path, tc.rest)
			r.upgradeFiled(1, 0)

			r.svc.recordForkCost("s2", tc.kind, "old")
			forked := plantBeside(t, parent.path, tc.file, tc.start+tc.rest+tc.own)
			fork := usageSource{kind: tc.kind, path: forked, id: "fork"}
			r.svc.sessionCost("s2", fork, tc.model)
			r.setCost(true)
			cost, _, shown := r.svc.sessionCost("s2", fork, tc.model)

			if !shown || !nearly(cost, 0.01) {
				t.Errorf("the footer shows $%v (shown %v), want the fork's own $0.01", cost, shown)
			}
			r.wantFiled("the fork's turn", 10, 1.01)
		})
	}
}

// TestAnUnreadableFirstCountKeepsTheMark: a first count that could not read the
// conversation has not been through it, so the one that does still files none
// of its history.
func TestAnUnreadableFirstCountKeepsTheMark(t *testing.T) {
	for _, tc := range oldConversations() {
		t.Run(tc.kind, func(t *testing.T) {
			src := usageSource{kind: tc.kind, id: "old"}
			cwd := tc.plant(t)
			if tc.kind != providers.Antigravity {
				src, _ = usageSourceFor("old", cwd)
			}
			r := newLedgerRig(t, tc.kind, true)
			r.holdOld()
			r.upgrade()

			if tc.kind == providers.Antigravity {
				r.svc.sessionCost("s1", src, "") // Nothing reported yet.
				r.report("old", 3)
			} else {
				unreadable(t, src.path, func() { r.svc.sessionCost("s1", src, "") })
			}
			r.svc.sessionCost("s1", src, "")
			r.wantFiled("the first count that read it", 0, 0)
			tc.next(t, r, src)
			r.svc.sessionCost("s1", src, "")
			r.wantFiled("the next turn", tc.wantNext, 0.06)
		})
	}
	for _, name := range []string{"a sub-agent's transcript", "the sub-agents' folder"} {
		t.Run(name, func(t *testing.T) {
			oldConversations()[0].plant(t)
			src, _ := usageSourceFor("old", "")
			path := claudeSubagentPaths("old")[0]
			r := newLedgerRig(t, providers.Claude, true)
			r.holdOld()
			r.upgrade()
			count := func() { r.svc.sessionCost("s1", src, "") }
			if name == "the sub-agents' folder" {
				unlistable(t, path, count)
			} else {
				unreadable(t, path, count)
			}
			count()
			r.wantFiled("the first count that read it", 0, 0)
		})
	}
}

// TestAReportBelowTheScanIsFiledOnce: a chat that reports less than its
// transcripts come to has filed the larger figure already, and a restart that
// scans them again files nothing.
func TestAReportBelowTheScanIsFiledOnce(t *testing.T) {
	writeTranscript(t, "conv", costLineJSON("m1", modelOpus, 1000, 0, 0, 0)+"\n")
	src, _ := usageSourceFor("conv", "")
	r := newLedgerRig(t, providers.Claude, true)
	count := func() { r.svc.sessionCost("s1", src, modelOpus) }
	count()
	for i := range 4 {
		r.report("conv", 0.9)
		count()
		r.wantFiled(fmt.Sprintf("restarted %d times, reported", i), 1000, 1)
		r.restart()
		count()
		r.wantFiled(fmt.Sprintf("restarted %d times", i+1), 1000, 1)
	}
	r.report("conv", 1.1)
	count()
	r.wantFiled("a report above the scan", 1000, 1.1)
}

// TestWhatARowMissedBeforeTheUpdateIsNotToday: with the readout off before the
// update lich counted nothing, so a row it already had stopped part way. The
// first count after the update catches up and files none of it; what comes
// after is filed. With the readout on the row was up to date, and what that
// count finds is new.
func TestWhatARowMissedBeforeTheUpdateIsNotToday(t *testing.T) {
	for _, tc := range oldConversations() {
		for _, costOn := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s readout=%v", tc.kind, costOn), func(t *testing.T) {
				cwd := tc.plant(t)
				src := usageSource{kind: tc.kind, id: "old"}
				if tc.kind != providers.Antigravity {
					src, _ = usageSourceFor("old", cwd)
				}
				r := newLedgerRig(t, tc.kind, true)
				r.holdOld()
				if tc.kind == providers.Antigravity {
					r.report("old", 3)
				}
				r.svc.sessionCost("s1", src, "")
				counted, _ := r.rows.SessionCost("s1")
				r.setCost(costOn)
				tc.next(t, r, src)
				r.upgradeFiled(counted, 0)
				if tc.kind == providers.Antigravity {
					r.report("old", 3.06)
				}

				r.svc.sessionCost("s1", src, "")
				if costOn {
					r.wantCost("the readout on before the update", counted+0.06)
					return
				}
				r.wantFiled("the first count", 0, counted)
				r.growAgain(tc, src)
				r.svc.sessionCost("s1", src, "")
				r.setCost(true)
				r.svc.sessionCost("s1", src, "")
				r.wantFiled("a turn after the update", tc.wantNext, counted+0.06)
			})
		}
	}
}

// TestAReportBeforeTheFirstScanHidesNoLaterTurn: a report may be what an old
// conversation is first counted by. Its history is told apart then, so the turns
// that follow are filed once a restart has them scanned.
func TestAReportBeforeTheFirstScanHidesNoLaterTurn(t *testing.T) {
	oldConversations()[0].plant(t)
	src, _ := usageSourceFor("old", "")
	r := newLedgerRig(t, providers.Claude, true)
	r.holdOld()
	r.upgrade()
	count := func() { r.svc.sessionCost("s1", src, modelOpus) }
	r.report("old", 6.3)
	count()
	appendRollout(t, src.path, costLineJSON("m2", modelOpus, 10, 0, 0, 0)+"\n")
	r.report("old", 6.31)
	count()
	r.restart()
	count()
	r.wantFiled("the turn after the report", 10, 0.01)
}

// TestARereadOfAnOldRowLosesNoTurn: a row from before the ledger holds no
// tokens for the stretch it covers. Reading its transcript again from the top,
// to price what was counted without prices, files the turn nobody counted yet.
func TestARereadOfAnOldRowLosesNoTurn(t *testing.T) {
	oldConversations()[0].plant(t)
	src, _ := usageSourceFor("old", "")
	r := newLedgerRig(t, providers.Claude, true)
	r.holdOld()
	count := func() { r.svc.sessionCost("s1", src, modelOpus) }
	turn := func(id string) { appendRollout(t, src.path, costLineJSON(id, modelOpus, 10, 0, 0, 0)+"\n") }
	count()
	r.upgradeFiled(6.3, 0)
	count()
	r.setCost(false)
	turn("m2")
	count()
	turn("m3")
	r.setCost(true)
	count()
	r.wantFiled("both turns", 20, 6.32)
}

// TestCostAReportCoveredIsNotOwedAgain: a chat's turn is in its report before
// its transcript is read. Read first without prices, its tokens are filed, and
// the cost they are owed is not, being the report's already.
func TestCostAReportCoveredIsNotOwedAgain(t *testing.T) {
	writeTranscript(t, "conv", costLineJSON("m1", modelOpus, 100, 0, 0, 0)+"\n")
	src, _ := usageSourceFor("conv", "")
	r := newLedgerRig(t, providers.Claude, true)
	count := func() { r.svc.sessionCost("s1", src, modelOpus) }
	count()
	appendRollout(t, src.path, costLineJSON("m2", modelOpus, 50, 0, 0, 0)+"\n")
	r.report("conv", 0.15)
	count()
	r.wantFiled("the report", 100, 0.15)

	r.restart()
	r.setCost(false)
	count()
	r.setCost(true)
	count()
	r.wantFiled("scanned, then priced", 150, 0.15)
	r.report("conv", 0.15)
	count()
	r.wantFiled("reported again", 150, 0.15)
}
