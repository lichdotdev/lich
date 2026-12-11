package terminal

import (
	"maps"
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
	}{
		{"Claude Code resuming", "uuid-resume", func(t *testing.T) string {
			writeTranscript(t, "uuid-resume", costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n")
			return ""
		}, false},
		{"Codex", "codex-whole", func(t *testing.T) string {
			writeCodexTranscript(t, "codex-whole",
				codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
			return ""
		}, true},
		{"oh-my-pi", "omp-whole", func(t *testing.T) string {
			writeOMPSession(t, "omp-whole", ompAssistant("a1", "rig/one", 0.1))
			return ""
		}, true},
		{"opencode", "ses_whole", func(t *testing.T) string {
			writeOpenCodeDB(t, sessionRow{id: "ses_whole", cost: 0.03})
			return ""
		}, true},
		{"Crush", "crush-whole", func(t *testing.T) string {
			return writeCrushDB(t, sessionRow{id: "crush-whole", cost: 0.05})
		}, true},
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
			if tc.key == "uuid-resume" {
				// The first count of a new transcript starts at the top; the one
				// that matters here is the next, resumed.
				clear(stub.resets)
				appendRollout(t, src.path, costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
				svc.sessionCost("s1", src, "")
			}

			if got := stub.resets["s1\x00"+tc.key]; got != tc.wantReset {
				t.Errorf("saved as a count from the top = %v, want %v", got, tc.wantReset)
			}
		})
	}
}
