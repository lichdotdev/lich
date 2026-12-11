//go:build !windows

// Unix-tagged with the helpers it reuses (usage_tokenonly_test.go,
// usage_test.go). Nothing here is platform-specific.

package terminal

import (
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

// ledgerRig is the real store with sessions s1 and s2, and the service that
// counts into it.
type ledgerRig struct {
	t    *testing.T
	root string
	rows *store.Service
	svc  *Service
}

func newLedgerRig(t *testing.T, kind string, costOn bool) *ledgerRig {
	t.Helper()
	r := &ledgerRig{t: t, root: t.TempDir()}
	r.open()
	t.Cleanup(func() { _ = r.rows.Close() })
	r.setCost(costOn)
	if _, err := r.rows.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: r.root}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"s1", "s2"} {
		session := api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: kind, NextSeq: i + 2}
		if _, err := r.rows.AddSession(t.Context(), session); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// open starts lich on the rig's database, with nothing in memory.
func (r *ledgerRig) open() {
	r.t.Helper()
	r.rows = openUsageStore(r.t, r.root)
	r.svc = New(r.rows, nil, events.New())
	prices := fixedRates{}
	maps.Copy(prices, testRate)
	maps.Copy(prices, codexTestRate)
	r.svc.prices = prices
}

func (r *ledgerRig) restart() {
	r.t.Helper()
	_ = r.rows.Close()
	r.open()
}

// upgrade starts lich on the database as one from before the ledger left it.
func (r *ledgerRig) upgrade() {
	r.t.Helper()
	_ = r.rows.Close()
	markCountedBeforeTokens(r.t)
	r.open()
}

func (r *ledgerRig) setCost(on bool) {
	r.t.Helper()
	if _, err := r.rows.SetSetting(r.t.Context(), api.SetSettingOptions{Key: "usage.cost", Value: fmt.Sprint(on)}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *ledgerRig) report(conversation string, cost float64) {
	r.svc.usageReports.set("s1", ChatUsage{Conversation: conversation, CostUSD: &cost})
}

// wantFiled checks everything the daily ledger holds.
func (r *ledgerRig) wantFiled(when string, input int64, cost float64) {
	r.t.Helper()
	report, err := r.rows.UsageReport(r.t.Context(), api.UsageReportOptions{})
	if err != nil {
		r.t.Fatal(err)
	}
	if got := report.Total; got.InputTokens != input || !nearly(got.CostUSD, cost) {
		r.t.Errorf("%s: filed %d input tokens and $%v, want %d and $%v", when, got.InputTokens, got.CostUSD, input, cost)
	}
}

// oldConversation is a provider's conversation of one turn, and the turn that
// follows it: 10 input tokens where its reader takes any, at $0.06.
type oldConversation struct {
	kind string
	// plant writes the conversation and returns the checkout it ran in.
	plant func(t *testing.T) (cwd string)
	next  func(t *testing.T, r *ledgerRig, src usageSource)
	// wantNext is the input tokens next adds.
	wantNext int64
}

func setSessionCost(t *testing.T, path, table string, cost float64) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`UPDATE `+table+` SET cost = ?`, cost); err != nil {
		t.Fatal(err)
	}
}

func oldConversations() []oldConversation {
	return []oldConversation{
		{kind: providers.Claude, wantNext: 10,
			plant: func(t *testing.T) string {
				writeTranscript(t, "old", costLineJSON("m1", modelOpus, 1000, 500, 0, 0)+"\n")
				writeSubagentTranscript(t, "old", "agent-a", costLineJSON("a1", modelOpus, 300, 0, 0, 0)+"\n")
				return ""
			},
			next: func(t *testing.T, _ *ledgerRig, src usageSource) {
				appendRollout(t, src.path, costLineJSON("m2", modelOpus, 10, 5, 0, 0)+"\n")
			}},
		{kind: providers.Codex, wantNext: 10,
			plant: func(t *testing.T) string {
				writeCodexTranscript(t, "old", codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 500)+"\n")
				return ""
			},
			next: func(t *testing.T, _ *ledgerRig, src usageSource) {
				appendRollout(t, src.path, codexTokenLineJSON(1010, 0, 0, 505)+"\n")
			}},
		{kind: providers.OMP, wantNext: 1000,
			plant: func(t *testing.T) string {
				writeOMPSession(t, "old", ompAssistant("a1", "rig/one", 3))
				return ""
			},
			next: func(t *testing.T, _ *ledgerRig, src usageSource) {
				appendRollout(t, src.path, ompAssistant("a2", "rig/one", 0.06)+"\n")
			}},
		{kind: providers.OpenCode,
			plant: func(t *testing.T) string {
				writeOpenCodeDB(t, sessionRow{id: "old", cost: 3})
				return ""
			},
			next: func(t *testing.T, _ *ledgerRig, src usageSource) { setSessionCost(t, src.path, "session", 3.06) }},
		{kind: providers.Crush,
			plant: func(t *testing.T) string { return writeCrushDB(t, sessionRow{id: "old", cost: 3}) },
			next:  func(t *testing.T, _ *ledgerRig, src usageSource) { setSessionCost(t, src.path, "sessions", 3.06) }},
		{kind: providers.Antigravity,
			plant: func(t *testing.T) string { return "" },
			next:  func(_ *testing.T, r *ledgerRig, _ usageSource) { r.report("old", 3.06) }},
	}
}

// TestAConversationNeverCountedFilesOnlyWhatFollows: a conversation from before
// the ledger that lich never counted, the cost readout being off, has no row. Its
// first count reads its whole history and files none of it, tokens or cost; what
// comes after is filed, and turning the readout on prices that alone.
func TestAConversationNeverCountedFilesOnlyWhatFollows(t *testing.T) {
	for _, tc := range oldConversations() {
		for _, costOn := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s cost=%v", tc.kind, costOn), func(t *testing.T) {
				cwd := tc.plant(t)
				src := usageSource{kind: tc.kind, id: "old"}
				if tc.kind != providers.Antigravity {
					src, _ = usageSourceFor("old", cwd)
				}
				if src.kind != tc.kind {
					t.Fatalf("source = %+v, want %s", src, tc.kind)
				}
				r := newLedgerRig(t, tc.kind, costOn)
				if err := r.rows.SetProviderSession("s1", "old"); err != nil {
					t.Fatal(err)
				}
				r.upgrade()
				count := func() { r.svc.sessionCost("s1", src, "") }

				count() // Antigravity has reported nothing yet.
				if tc.kind == providers.Antigravity {
					r.report("old", 3)
				}
				count()
				r.wantFiled("the first count", 0, 0)

				tc.next(t, r, src)
				if !costOn {
					count()
					r.wantFiled("the next turn, without prices", tc.wantNext, 0)
					r.setCost(true)
				}
				count()
				r.wantFiled("the next turn, priced", tc.wantNext, 0.06)
				count()
				r.wantFiled("nothing new", tc.wantNext, 0.06)
			})
		}
	}
}

// TestTheTurnThatTurnsPricesOnIsFiled: what a conversation gained since its
// last count without prices is filed by the one that prices it, though its
// history is not.
func TestTheTurnThatTurnsPricesOnIsFiled(t *testing.T) {
	for _, tc := range oldConversations()[:2] {
		t.Run(tc.kind, func(t *testing.T) {
			tc.plant(t)
			src, _ := usageSourceFor("old", "")
			r := newLedgerRig(t, tc.kind, false)
			if err := r.rows.SetProviderSession("s1", "old"); err != nil {
				t.Fatal(err)
			}
			r.upgrade()
			r.svc.sessionCost("s1", src, "")
			tc.next(t, r, src)
			r.setCost(true)
			r.svc.sessionCost("s1", src, "")
			r.wantFiled("the turn and the price together", tc.wantNext, 0.06)
		})
	}
}

// TestASubAgentAfterTheFirstCountIsFiled: a sub-agent that starts once an old
// conversation has been counted is new spend, whole.
func TestASubAgentAfterTheFirstCountIsFiled(t *testing.T) {
	old := oldConversations()[0]
	old.plant(t)
	src, _ := usageSourceFor("old", "")
	r := newLedgerRig(t, providers.Claude, true)
	if err := r.rows.SetProviderSession("s1", "old"); err != nil {
		t.Fatal(err)
	}
	r.upgrade()
	r.svc.sessionCost("s1", src, "")
	writeSubagentTranscript(t, "old", "agent-b", costLineJSON("b1", modelOpus, 200, 0, 0, 0)+"\n")
	r.svc.sessionCost("s1", src, "")
	r.wantFiled("a new sub-agent", 200, 0.2)
}

// TestAForkOfAnOldConversationFilesOnlyItsOwnTurn: a conversation from before
// the ledger has a row with no tokens, or none, so what a fork of it copies is
// read off its transcript. The fork files its own turn, whether the parent was
// counted again first or not, with the cost readout on or off when it was made.
func TestAForkOfAnOldConversationFilesOnlyItsOwnTurn(t *testing.T) {
	claudeHistory := costLineJSON("m1", modelOpus, 1000, 500, 0, 0) + "\n"
	codexHistory := codexTurnContextJSON("gpt-5.1-codex") + "\n" + codexTokenLineJSON(1000, 0, 0, 500) + "\n"
	for _, tc := range []struct {
		kind, model, history, own, file string
		offset                          int64
		write                           func(t *testing.T, id, body string)
	}{
		{providers.Claude, modelOpus, claudeHistory, costLineJSON("m2", modelOpus, 10, 5, 0, 0) + "\n",
			"fork.jsonl", int64(len(claudeHistory)), writeTranscript},
		{providers.Codex, "gpt-5.1-codex", codexHistory, codexTokenLineJSON(1010, 0, 0, 505) + "\n",
			"rollout-now-fork.jsonl", 0, writeCodexTranscript},
	} {
		for _, counted := range []bool{true, false} {
			for _, recount := range []bool{true, false} {
				for _, costOn := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s row=%v recount=%v cost=%v", tc.kind, counted, recount, costOn), func(t *testing.T) {
						tc.write(t, "old", tc.history)
						parent, _ := usageSourceFor("old", "")
						r := newLedgerRig(t, tc.kind, true)
						if err := r.rows.SetProviderSession("s1", "old"); err != nil {
							t.Fatal(err)
						}
						before := 0.0
						if counted {
							before = 6
							row := store.Ledger{CostUSD: before, Provider: tc.kind, Offset: tc.offset, LastMessage: "m1"}
							if err := r.rows.SaveCostLedger("s1", "old", row); err != nil {
								t.Fatal(err)
							}
						}
						r.upgrade()
						r.setCost(costOn)
						if recount {
							r.svc.sessionCost("s1", parent, tc.model)
						}
						forked := filepath.Join(filepath.Dir(parent.path), tc.file)
						if err := os.WriteFile(forked, []byte(tc.history+tc.own), 0o600); err != nil {
							t.Fatal(err)
						}
						fork, _ := usageSourceFor("fork", "")

						r.svc.recordForkCost("s2", tc.kind, "old")
						r.svc.sessionCost("s2", fork, tc.model)
						r.setCost(true)
						r.svc.sessionCost("s2", fork, tc.model)

						r.wantFiled("the fork's turn", 10, before+0.06)
						if cost, _ := r.rows.SessionCost("s2"); !nearly(cost, 0.06) {
							t.Errorf("the fork shows $%v, want its own $0.06", cost)
						}
					})
				}
			}
		}
	}
}

// TestAnUnpricedConversationStillCountsItsSubAgents: a turn nothing can price
// withholds the conversation's cost, and its sub-agents' tokens are filed all
// the same. So is the next sub-agent's when it is one of them that has it.
func TestAnUnpricedConversationStillCountsItsSubAgents(t *testing.T) {
	priced := costLineJSON("p1", modelOpus, 100, 0, 0, 0) + "\n"
	unpriced := costLineJSON("u1", "model-nobody-priced", 50, 0, 0, 0) + "\n"
	for _, tc := range []struct{ name, main, first string }{
		{"the conversation", unpriced, priced},
		{"a sub-agent", priced, unpriced},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTranscript(t, "uuid-c", tc.main)
			writeSubagentTranscript(t, "uuid-c", "agent-a", tc.first)
			writeSubagentTranscript(t, "uuid-c", "agent-b", costLineJSON("b1", modelOpus, 900, 0, 0, 0)+"\n")
			src, _ := usageSourceFor("uuid-c", "")
			r := newLedgerRig(t, providers.Claude, true)
			if _, miss, ok := r.svc.sessionCost("s1", src, ""); ok || miss != costMissUnpriced {
				t.Errorf("miss = %q (shown %v), want the cost withheld as unpriced", miss, ok)
			}
			report, err := r.rows.UsageReport(t.Context(), api.UsageReportOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got := report.Total.InputTokens; got != 1050 {
				t.Errorf("filed %d input tokens, want all 1050", got)
			}
		})
	}
}

// TestARestartBillsAChatsSubAgentsOnce: a chat's reported cost takes the place
// of its transcripts' rows, and a restarted lich counts them again until the
// chat reports. Whatever the report holds, a sub-agent's spend or what no
// transcript records, is filed once however many times that happens.
func TestARestartBillsAChatsSubAgentsOnce(t *testing.T) {
	const unpricedTurn = "model-nobody-priced"
	for _, tc := range []struct {
		name string
		// reported is what the chat says it cost; the transcripts come to $1.
		reported float64
		// model is the conversation's own turn's.
		model string
		// costOff turns the readout off for each restart's first count.
		costOff bool
	}{
		{name: "as the transcripts say", reported: 1, model: modelOpus},
		{name: "more than the transcripts record", reported: 1.2, model: modelOpus},
		{name: "a turn nothing can price", reported: 1.2, model: unpricedTurn},
		{name: "the readout off and on again", reported: 1.2, model: modelOpus, costOff: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTranscript(t, "conv", costLineJSON("m1", tc.model, 100, 0, 0, 0)+"\n")
			writeSubagentTranscript(t, "conv", "agent-one", costLineJSON("m2", modelOpus, 900, 0, 0, 0)+"\n")
			src, _ := usageSourceFor("conv", "")
			r := newLedgerRig(t, providers.Claude, true)
			count := func() { r.svc.sessionCost("s1", src, tc.model) }
			count()
			r.report("conv", tc.reported)
			count()
			r.wantFiled("the first report", 1000, tc.reported)

			for i := range 3 {
				r.restart()
				if tc.costOff {
					r.setCost(false)
					count()
					r.setCost(true)
				}
				count()
				r.wantFiled(fmt.Sprintf("restart %d, before the report", i+1), 1000, tc.reported)
				r.report("conv", tc.reported)
				count()
				r.wantFiled(fmt.Sprintf("restart %d, reported", i+1), 1000, tc.reported)
			}

			// A turn after a restart is new spend, counted before the report or
			// by it.
			r.restart()
			count()
			appendRollout(t, src.path, costLineJSON("m3", modelOpus, 50, 0, 0, 0)+"\n")
			count()
			if tc.model != unpricedTurn {
				r.wantFiled("a new turn, before the report", 1050, tc.reported+0.05)
			}
			r.report("conv", tc.reported+0.05)
			count()
			r.wantFiled("a new turn, reported", 1050, tc.reported+0.05)
		})
	}
}

// TestARestartAfterAnOldChatsReportFilesNoHistory: a chat from before the ledger
// counted by a report first has a row with no tokens, and the restart that
// reads its transcripts, its sub-agents' included, files none of them.
func TestARestartAfterAnOldChatsReportFilesNoHistory(t *testing.T) {
	oldConversations()[0].plant(t)
	src, _ := usageSourceFor("old", "")
	r := newLedgerRig(t, providers.Claude, true)
	if err := r.rows.SetProviderSession("s1", "old"); err != nil {
		t.Fatal(err)
	}
	r.upgrade()
	for range 3 {
		r.report("old", 6.3)
		r.svc.sessionCost("s1", src, modelOpus)
		r.wantFiled("reported", 0, 0)
		r.restart()
		r.svc.sessionCost("s1", src, modelOpus)
		r.wantFiled("restarted", 0, 0)
	}
	r.report("old", 6.36)
	r.svc.sessionCost("s1", src, modelOpus)
	r.wantFiled("a new turn", 0, 0.06)
}
