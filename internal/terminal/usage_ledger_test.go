//go:build !windows

// Unix-tagged with the helpers it reuses (terminal_test.go, usage_cost_test.go),
// so the package still builds on Windows.

package terminal

import (
	"maps"
	"os"
	"testing"

	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/pricing"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

// TestEveryProviderFilesWhoSpentIt is the daily usage ledger's attribution,
// provider by provider: the ledger row each counted turn saves names the
// provider that spent it, the model its own reader names (or the context
// readout's, for a reported figure), and the tokens where the reader takes
// any. Kiro CLI and Cursor CLI report no dollars, so they save nothing.
func TestEveryProviderFilesWhoSpentIt(t *testing.T) {
	const contextModel = "context-model"
	tests := []struct {
		name string
		// plant writes the provider's records and returns its source.
		plant      func(t *testing.T, svc *Service) usageSource
		key        string
		wantModel  string
		wantTokens store.Tokens
		wantNone   bool
	}{
		{
			name: "Claude Code", key: "uuid-ledger",
			plant: func(t *testing.T, _ *Service) usageSource {
				writeTranscript(t, "uuid-ledger", costLineJSON("m1", modelOpus, 100, 20, 300, 40)+"\n")
				src, _ := usageSourceFor("uuid-ledger", "")
				return src
			},
			wantModel:  modelOpus,
			wantTokens: store.Tokens{Input: 100, Output: 20, CacheRead: 300, CacheWrite: 40},
		},
		{
			name: "Claude Code chat", key: "uuid-chat",
			plant: func(t *testing.T, svc *Service) usageSource {
				cost := 0.5
				svc.usageReports.set("s1", ChatUsage{Conversation: "uuid-chat", CostUSD: &cost})
				return usageSource{kind: providers.Claude, id: "uuid-chat"}
			},
			wantModel: contextModel,
		},
		{
			name: "Codex", key: "codex-ledger",
			plant: func(t *testing.T, _ *Service) usageSource {
				writeCodexTranscript(t, "codex-ledger",
					codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 600, 100, 50)+"\n")
				src, _ := usageSourceFor("codex-ledger", "")
				return src
			},
			wantModel:  "gpt-5.1-codex",
			wantTokens: store.Tokens{Input: 300, Output: 50, CacheRead: 600, CacheWrite: 100},
		},
		{
			name: "Antigravity", key: "agy-ledger",
			plant: func(t *testing.T, svc *Service) usageSource {
				cost := 0.25
				svc.usageReports.set("s1", ChatUsage{Conversation: "agy-ledger", CostUSD: &cost})
				return usageSource{kind: providers.Antigravity, id: "agy-ledger"}
			},
			wantModel: contextModel,
		},
		{
			name: "oh-my-pi", key: "omp-ledger",
			plant: func(t *testing.T, _ *Service) usageSource {
				writeOMPSession(t, "omp-ledger", ompAssistant("a1", "rig/one", 0.1), ompAssistant("a2", "rig/two", 0.2))
				src, _ := usageSourceFor("omp-ledger", "")
				return src
			},
			wantModel:  "rig/two",
			wantTokens: store.Tokens{Input: 2000, Output: 1000},
		},
		{
			name: "opencode", key: "ses_ledger",
			plant: func(t *testing.T, _ *Service) usageSource {
				writeOpenCodeDB(t, sessionRow{id: "ses_ledger", cost: 0.03})
				src, _ := usageSourceFor("ses_ledger", "")
				return src
			},
			wantModel: contextModel,
		},
		{
			name: "Crush", key: "crush-ledger",
			plant: func(t *testing.T, _ *Service) usageSource {
				cwd := writeCrushDB(t, sessionRow{id: "crush-ledger", cost: 0.05})
				src, _ := usageSourceFor("crush-ledger", cwd)
				return src
			},
			wantModel: contextModel,
		},
		{
			name: "Kiro CLI", key: "kiro-ledger", wantNone: true,
			plant: func(t *testing.T, _ *Service) usageSource {
				return usageSource{kind: providers.Kiro, id: "kiro-ledger"}
			},
		},
		{
			name: "Cursor CLI", key: "cursor-ledger", wantNone: true,
			plant: func(t *testing.T, _ *Service) usageSource {
				return usageSource{kind: providers.Cursor, id: "cursor-ledger"}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newCostStore(tc.key)
			svc := New(stub, nil, events.New())
			prices := fixedRates{}
			maps.Copy(prices, testRate)
			maps.Copy(prices, codexTestRate)
			svc.prices = prices
			src := tc.plant(t, svc)

			svc.sessionCost("s1", src, contextModel)

			got, saved := stub.ledgers["s1\x00"+tc.key]
			if tc.wantNone {
				if saved {
					t.Fatalf("ledger = %+v, want nothing saved", got)
				}
				return
			}
			if !saved {
				t.Fatalf("no ledger saved for %q: %+v", tc.key, stub.ledgers)
			}
			if got.provider != src.kind || got.model != tc.wantModel || got.tokens != tc.wantTokens {
				t.Errorf("ledger = provider %q model %q tokens %+v, want %q %q %+v",
					got.provider, got.model, got.tokens, src.kind, tc.wantModel, tc.wantTokens)
			}
		})
	}
}

// pricesNobodyAsks fails the test on any price lookup: with the readout off the
// table is never asked, which is what keeps a refresh from being fetched.
type pricesNobodyAsks struct{ t *testing.T }

func (p pricesNobodyAsks) Rate(model string) (pricing.Rate, bool) {
	p.t.Errorf("Rate(%q) asked with the cost readout off", model)
	return pricing.Rate{}, false
}

// TestTokensAreReadWithoutPrices is the readout off: Claude Code and Codex, the
// two providers lich prices itself, still hand their tokens to the ledger, and
// the price table is never asked.
func TestTokensAreReadWithoutPrices(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		plant     func(t *testing.T)
		want      store.Tokens
	}{
		{"Claude Code", "uuid-off", func(t *testing.T) {
			writeTranscript(t, "uuid-off", costLineJSON("m1", "model-nobody-priced", 100, 20, 0, 0)+"\n")
		}, store.Tokens{Input: 100, Output: 20}},
		{"Codex", "codex-off", func(t *testing.T) {
			writeCodexTranscript(t, "codex-off",
				codexTurnContextJSON("model-nobody-priced")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
		}, store.Tokens{Input: 1000, Output: 10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.plant(t)
			stub := newCostStore(tc.key)
			stub.costOn = false
			svc := New(stub, nil, events.New())
			svc.prices = pricesNobodyAsks{t}
			src, _ := usageSourceFor(tc.key, "")

			if cost, _, shown := svc.sessionCost("s1", src, ""); shown {
				t.Errorf("sessionCost = %v, want no number with the readout off", cost)
			}
			got := stub.ledgers["s1\x00"+tc.key]
			if got.tokens != tc.want || !got.unpriced {
				t.Errorf("ledger = %+v, want tokens %+v on an unpriced row", got, tc.want)
			}
		})
	}
}

// TestTurningTheReadoutOnPricesWhatWasRead is the other half: a transcript read
// with the readout off is read again from the top once it is on, so the cost of
// turns that already have tokens is counted, and the tokens stay what they were.
func TestTurningTheReadoutOnPricesWhatWasRead(t *testing.T) {
	writeTranscript(t, "uuid-later",
		costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n"+costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
	off := newCostStore("uuid-later")
	off.costOn = false
	svc := New(off, nil, events.New())
	svc.prices = testRate
	src, _ := usageSourceFor("uuid-later", "")
	svc.sessionCost("s1", src, "")
	read := off.ledgers["s1\x00uuid-later"]

	on := off
	on.costOn = true
	svc = New(on, nil, events.New())
	svc.prices = testRate
	cost, _, shown := svc.sessionCost("s1", src, "")

	want := 150*0.001 + 30*0.01
	if !shown || !nearly(cost, want) {
		t.Fatalf("sessionCost = %v (shown %v), want %v", cost, shown, want)
	}
	got := on.ledgers["s1\x00uuid-later"]
	if got.unpriced || got.tokens != read.tokens || got.offset != read.offset {
		t.Errorf("ledger = %+v, want the same read priced: %+v", got, read)
	}
}

// TestARepriceThatStopsShortWaits keeps a reprice that meets a model nothing can
// price from saving less than was read: the tokens already filed would be taken
// back.
func TestARepriceThatStopsShortWaits(t *testing.T) {
	writeTranscript(t, "uuid-short",
		costLineJSON("m1", "model-nobody-priced", 100, 20, 0, 0)+"\n"+costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
	off := newCostStore("uuid-short")
	off.costOn = false
	svc := New(off, nil, events.New())
	svc.prices = testRate
	src, _ := usageSourceFor("uuid-short", "")
	svc.sessionCost("s1", src, "")
	read := off.ledgers["s1\x00uuid-short"]

	on := off
	on.costOn = true
	svc = New(on, nil, events.New())
	svc.prices = testRate
	_, miss, shown := svc.sessionCost("s1", src, "")

	if shown || miss != costMissUnpriced {
		t.Errorf("miss = %q (shown %v), want the unpriced model named", miss, shown)
	}
	if got := on.ledgers["s1\x00uuid-short"]; got != read {
		t.Errorf("ledger = %+v, want it left as read: %+v", got, read)
	}
}

// TestARestartCountsAReportedConversationOnce: a chat's reported cost replaces
// its transcript's count and keeps the tokens that count had. A lich restarted
// before the chat reports again has no report in memory and reads the
// transcript: from the top, in place of the reported row, never on top of it.
func TestARestartCountsAReportedConversationOnce(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		kind      string
		plant     func(t *testing.T) usageSource
	}{
		{"Claude Code", "uuid-restart", providers.Claude, func(t *testing.T) usageSource {
			writeTranscript(t, "uuid-restart",
				costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n"+costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
			src, _ := usageSourceFor("uuid-restart", "")
			return src
		}},
		{"Antigravity", "agy-restart", providers.Antigravity, func(t *testing.T) usageSource {
			return usageSource{kind: providers.Antigravity, id: "agy-restart"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.plant(t)
			stub := newCostStore(tc.key)
			svc := New(stub, nil, events.New())
			svc.prices = testRate
			svc.sessionCost("s1", src, "")
			counted := stub.ledgers["s1\x00"+tc.key].tokens
			cost := 0.9
			svc.usageReports.set("s1", ChatUsage{Conversation: tc.key, CostUSD: &cost})
			svc.sessionCost("s1", src, "")

			restarted := New(stub, nil, events.New())
			restarted.prices = testRate
			restarted.sessionCost("s1", src, "")

			if got := stub.ledgers["s1\x00"+tc.key].tokens; got != counted {
				t.Errorf("tokens after the restart = %+v, want the %+v counted once", got, counted)
			}
		})
	}
}

// TestAWholeTotalIsSavedAsACountFromTheTop is what lets the store start a row
// counted before the ledger had tokens from the first total it is handed
// (store.ResetCostLedger): every reader that hands over a conversation's whole
// running total says so, and Claude Code says so only when its count started
// at the top, never when it resumed.
func TestAWholeTotalIsSavedAsACountFromTheTop(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		plant     func(t *testing.T) string
		wantReset bool
		// then changes the file between a first count and the one checked.
		then func(t *testing.T, path string)
	}{
		{"Claude Code resuming", "uuid-resume", func(t *testing.T) string {
			writeTranscript(t, "uuid-resume", costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n")
			return ""
		}, false, func(t *testing.T, path string) {
			appendRollout(t, path, costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
		}},
		{"Claude Code shortened", "uuid-short", func(t *testing.T) string {
			writeTranscript(t, "uuid-short", costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n"+
				costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
			return ""
		}, true, func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte(costLineJSON("m3", modelOpus, 7, 1, 0, 0)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"Codex", "codex-whole", func(t *testing.T) string {
			writeCodexTranscript(t, "codex-whole",
				codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
			return ""
		}, true, nil},
		{"oh-my-pi", "omp-whole", func(t *testing.T) string {
			writeOMPSession(t, "omp-whole", ompAssistant("a1", "rig/one", 0.1))
			return ""
		}, true, nil},
		{"opencode", "ses_whole", func(t *testing.T) string {
			writeOpenCodeDB(t, sessionRow{id: "ses_whole", cost: 0.03})
			return ""
		}, true, nil},
		{"Crush", "crush-whole", func(t *testing.T) string {
			return writeCrushDB(t, sessionRow{id: "crush-whole", cost: 0.05})
		}, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := tc.plant(t)
			stub := newCostStore(tc.key)
			stub.resets = map[string]bool{}
			svc := New(stub, nil, events.New())
			prices := fixedRates{}
			maps.Copy(prices, testRate)
			maps.Copy(prices, codexTestRate)
			svc.prices = prices
			src, _ := usageSourceFor(tc.key, cwd)
			svc.sessionCost("s1", src, "")
			if tc.then != nil {
				// The first count of a new transcript starts at the top; the one
				// that matters here is the next.
				clear(stub.resets)
				tc.then(t, src.path)
				svc.sessionCost("s1", src, "")
			}

			if got := stub.resets["s1\x00"+tc.key]; got != tc.wantReset {
				t.Errorf("saved as a count from the top = %v, want %v", got, tc.wantReset)
			}
		})
	}
}

// TestATurnWithNoPriceStillCountsItsTokens: a turn nothing can price (a model no
// table knows, an oh-my-pi turn written without a cost) withholds the session's
// cost, and its tokens and those of every turn after it are still filed.
func TestATurnWithNoPriceStillCountsItsTokens(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		plant     func(t *testing.T)
		want      store.Tokens
	}{
		{"Claude Code", "uuid-noprice", func(t *testing.T) {
			writeTranscript(t, "uuid-noprice",
				costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n"+
					costLineJSON("m2", "model-nobody-priced", 50, 10, 0, 0)+"\n"+
					costLineJSON("m3", modelOpus, 7, 3, 0, 0)+"\n")
		}, store.Tokens{Input: 157, Output: 33}},
		{"Codex", "codex-noprice", func(t *testing.T) {
			writeCodexTranscript(t, "codex-noprice",
				codexTurnContextJSON("model-nobody-priced")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
		}, store.Tokens{Input: 1000, Output: 10}},
		{"oh-my-pi", "omp-noprice", func(t *testing.T) {
			writeOMPSession(t, "omp-noprice",
				ompAssistant("a1", "rig/one", 0.1),
				`{"type":"message","id":"a2","message":{"role":"assistant","model":"rig/one","usage":{"input":30,"output":5}}}`,
				ompAssistant("a3", "rig/one", 0.2))
		}, store.Tokens{Input: 2030, Output: 1005}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.plant(t)
			stub := newCostStore(tc.key)
			svc := New(stub, nil, events.New())
			prices := fixedRates{}
			maps.Copy(prices, testRate)
			maps.Copy(prices, codexTestRate)
			svc.prices = prices
			src, _ := usageSourceFor(tc.key, "")

			_, miss, shown := svc.sessionCost("s1", src, "")

			if shown || miss != costMissUnpriced {
				t.Errorf("miss = %q (shown %v), want the cost withheld as unpriced", miss, shown)
			}
			if got := stub.ledgers["s1\x00"+tc.key].tokens; got != tc.want {
				t.Errorf("tokens = %+v, want every turn's %+v", got, tc.want)
			}
		})
	}
}

// TestACodexModelSwitchFilesEachModelItsShare: a rollout's running total spans
// every model the conversation ran, and each rise in it belongs to the model of
// the turn that billed it. After a `/model` the count goes on, under the new
// model, priced at its own rate.
func TestACodexModelSwitchFilesEachModelItsShare(t *testing.T) {
	writeCodexTranscript(t, "codex-switch",
		codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n"+
			codexTurnContextJSON("gpt-5.1-codex-mini")+"\n"+codexTokenLineJSON(1600, 0, 0, 30)+"\n")
	stub := newCostStore("codex-switch")
	svc := New(stub, nil, events.New())
	svc.prices = fixedRates{
		"gpt-5.1-codex":      codexTestRate["gpt-5.1-codex"],
		"gpt-5.1-codex-mini": {Input: 0.0001, Output: 0.001},
	}
	src, _ := usageSourceFor("codex-switch", "")

	cost, miss, shown := svc.sessionCost("s1", src, "")

	want := 1000*0.001 + 10*0.01 + 600*0.0001 + 20*0.001
	if !shown || !nearly(cost, want) {
		t.Errorf("sessionCost = %v (shown %v, miss %q), want %v", cost, shown, miss, want)
	}
	byModel := map[string]store.Tokens{}
	for _, l := range stub.ledgers {
		byModel[l.model] = l.tokens
	}
	if byModel["gpt-5.1-codex"] != (store.Tokens{Input: 1000, Output: 10}) ||
		byModel["gpt-5.1-codex-mini"] != (store.Tokens{Input: 600, Output: 20}) {
		t.Errorf("tokens by model = %+v, want 1000/10 before the switch and 600/20 after", byModel)
	}
}

// TestTheReaderPricesWhatWasOwedForItsDay is the reader's half of filing a
// later cost on the day of its tokens: once prices are on, what a transcript's
// unpriced saves counted (store.OwedTokens) is priced at its own model's rate
// and handed back with the next save, for the store to file on its own day.
func TestTheReaderPricesWhatWasOwedForItsDay(t *testing.T) {
	owedTokens := store.Tokens{Input: 150, Output: 30}
	for _, tc := range []struct {
		name, key, row, model string
		plant                 func(t *testing.T, svc *Service)
		unpricedRow           bool
	}{
		{name: "Claude Code", key: "uuid-owed", row: "uuid-owed", model: modelOpus, unpricedRow: true,
			plant: func(t *testing.T, _ *Service) {
				writeTranscript(t, "uuid-owed", costLineJSON("m1", modelOpus, 150, 30, 0, 0)+"\n")
			}},
		{name: "Claude Code chat", key: "uuid-owedchat", row: "uuid-owedchat", model: modelOpus,
			plant: func(t *testing.T, svc *Service) {
				writeTranscript(t, "uuid-owedchat", costLineJSON("m1", modelOpus, 150, 30, 0, 0)+"\n")
				cost := 0.45
				svc.usageReports.set("s1", ChatUsage{Conversation: "uuid-owedchat", CostUSD: &cost})
			}},
		{name: "Codex", key: "codex-owed", row: "codex-owed", model: "gpt-5.1-codex",
			plant: func(t *testing.T, _ *Service) {
				writeCodexTranscript(t, "codex-owed",
					codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(150, 0, 0, 30)+"\n")
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newCostStore(tc.key)
			stub.owed = map[string][]store.Owed{"s1\x00" + tc.row: {
				{TranscriptID: tc.row, Day: "2026-12-01", Model: tc.model, Tokens: owedTokens},
			}}
			stub.priced = map[string][]store.Owed{}
			if tc.unpricedRow {
				stub.ledgers["s1\x00"+tc.row] = stubLedger{offset: 1, tokens: owedTokens, unpriced: true}
			}
			svc := New(stub, nil, events.New())
			prices := fixedRates{}
			maps.Copy(prices, testRate)
			maps.Copy(prices, codexTestRate)
			svc.prices = prices
			tc.plant(t, svc)
			src, _ := usageSourceFor(tc.key, "")

			svc.sessionCost("s1", src, modelOpus)

			rate := prices[tc.model]
			want := rate.Input*150 + rate.Output*30
			got := stub.priced["s1\x00"+tc.row]
			if len(got) != 1 || got[0].Day != "2026-12-01" || !nearly(got[0].CostUSD, want) {
				t.Errorf("handed back %+v, want the 2026-12-01 tokens priced at %v", got, want)
			}
		})
	}
}

// readCounter counts the billable responses the transcript scans go through:
// each one is asked about before it is billed.
type readCounter struct {
	stubBins
	read *int
}

func (c readCounter) CountedElsewhere(sessionID, transcriptID, responseID string) (bool, error) {
	*c.read++
	return c.stubBins.CountedElsewhere(sessionID, transcriptID, responseID)
}

// TestATurnWithNoPriceIsNotReadAgainUntilItHasOne: a transcript holding a turn
// nothing can price, a sub-agent's included, goes on from where its count
// stopped on every report, its tokens counted once each, and is read again from
// the top once, when that turn can be priced.
func TestATurnWithNoPriceIsNotReadAgainUntilItHasOne(t *testing.T) {
	const unknown = "model-nobody-priced"
	turns := costLineJSON("m1", modelOpus, 100, 20, 0, 0) + "\n" +
		costLineJSON("m2", unknown, 50, 10, 0, 0) + "\n" +
		costLineJSON("m3", modelOpus, 7, 3, 0, 0) + "\n"
	for _, tc := range []struct {
		name, key, row string
		plant          func(t *testing.T) string
	}{
		{"the conversation", "uuid-loop", "uuid-loop", func(t *testing.T) string {
			writeTranscript(t, "uuid-loop", turns)
			src, _ := usageSourceFor("uuid-loop", "")
			return src.path
		}},
		{"a sub-agent", "uuid-subloop", "uuid-subloop/agent-a.jsonl", func(t *testing.T) string {
			writeTranscript(t, "uuid-subloop", "")
			writeSubagentTranscript(t, "uuid-subloop", "agent-a", turns)
			return claudeSubagentPaths("uuid-subloop")[0]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.plant(t)
			stub := readCounter{newCostStore(tc.key), new(int)}
			svc := New(stub, nil, events.New())
			prices := fixedRates{modelOpus: testRate[modelOpus]}
			svc.prices = prices
			src, _ := usageSourceFor(tc.key, "")
			count := func() (cost float64, miss costMiss, read int) {
				*stub.read = 0
				cost, miss, _ = svc.sessionCost("s1", src, "")
				return cost, miss, *stub.read
			}
			wantTokens := func(when string, want store.Tokens) {
				t.Helper()
				if got := stub.ledgers["s1\x00"+tc.row].tokens; got != want {
					t.Errorf("%s: tokens = %+v, want %+v", when, got, want)
				}
			}

			if _, miss, read := count(); read != 3 || miss != costMissUnpriced {
				t.Fatalf("the first report read %d turns (miss %q), want 3, unpriced", read, miss)
			}
			for range 3 {
				if _, miss, read := count(); read != 0 || miss != costMissUnpriced {
					t.Errorf("a report with nothing new read %d turns (miss %q), want none, still unpriced", read, miss)
				}
			}
			appendRollout(t, path, costLineJSON("m4", modelOpus, 1000, 100, 0, 0)+"\n")
			if _, miss, read := count(); read != 1 || miss != costMissUnpriced {
				t.Errorf("a report after one new turn read %d (miss %q), want that one, still unpriced", read, miss)
			}
			grown := store.Tokens{Input: 1157, Output: 133}
			wantTokens("grown", grown)

			prices[unknown] = testRate[modelOpus]
			want := 1157*0.001 + 133*0.01
			if cost, miss, read := count(); read != 4 || miss != costMissNone || !nearly(cost, want) {
				t.Errorf("once priced: $%v from %d turns (miss %q), want $%v from all 4", cost, read, miss, want)
			}
			wantTokens("priced", grown)
			if _, _, read := count(); read != 0 {
				t.Errorf("a report after that read %d turns, want none", read)
			}
		})
	}
}

// TestAShortenedTranscriptForgetsTheTurnWithNoPrice: the file that held the
// turn nothing could price is gone, so the one in its place is priced whole,
// whether the readout was on or off when it was replaced.
func TestAShortenedTranscriptForgetsTheTurnWithNoPrice(t *testing.T) {
	for _, costOn := range []bool{true, false} {
		writeTranscript(t, "uuid-cut", costLineJSON("m1", "model-nobody-priced", 100, 20, 0, 0)+"\n"+
			costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
		src, _ := usageSourceFor("uuid-cut", "")
		stub := newCostStore("uuid-cut")
		svc := New(&stub, nil, events.New())
		svc.prices = testRate
		svc.sessionCost("s1", src, "")

		if err := os.WriteFile(src.path, []byte(costLineJSON("m3", modelOpus, 7, 1, 0, 0)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		stub.costOn = costOn
		svc.sessionCost("s1", src, "")
		stub.costOn = true
		cost, miss, _ := svc.sessionCost("s1", src, "")

		if want := 7*0.001 + 1*0.01; miss != costMissNone || !nearly(cost, want) {
			t.Errorf("replaced with the readout on=%v: $%v (miss %q), want $%v", costOn, cost, miss, want)
		}
	}
}
