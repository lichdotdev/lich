package terminal

import (
	"maps"
	"testing"

	"github.com/lichdotdev/lich/internal/events"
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

// TestTheScanFollowsEitherGate is the terminal side of the split: tokens recorded
// with the cost readout off still scan and save, and nothing goes on screen.
// Both off, nothing is read at all.
func TestTheScanFollowsEitherGate(t *testing.T) {
	for _, tc := range []struct {
		name      string
		tokensOn  bool
		wantSaved bool
	}{
		{"tokens on, cost off", true, true},
		{"both off", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTranscript(t, "uuid-gate", costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n")
			stub := newCostStore("uuid-gate")
			stub.costOn, stub.tokensOn = false, tc.tokensOn
			svc := New(stub, nil, events.New())
			svc.prices = testRate
			src, _ := usageSourceFor("uuid-gate", "")

			cost, _, shown := svc.sessionCost("s1", src, "")

			if shown {
				t.Errorf("sessionCost = %v, want no number with the readout off", cost)
			}
			if _, saved := stub.ledgers["s1\x00uuid-gate"]; saved != tc.wantSaved {
				t.Errorf("saved = %v, want %v", saved, tc.wantSaved)
			}
		})
	}
}
