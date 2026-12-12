package terminal

import (
	"log/slog"

	"github.com/lichdotdev/lich/internal/pricing"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

// priceForkHistory prices the history a fork inherited from a parent counted
// with the cost readout off (store.ForkHistoryTokens), at the session's model,
// before the fork's first priced count nets it. Left for the next count when
// the model has no price: until then the fork's cost is not netted.
func (s *Service) priceForkHistory(id, model string, rates rateSource) {
	if rates == nil {
		return
	}
	t, ok, err := s.store.ForkHistoryTokens(id)
	if err != nil {
		slog.Warn("terminal: read fork history", "session", id, "err", err)
		return
	}
	if !ok {
		return
	}
	tokens := pricing.Tokens{Input: int(t.Input), Output: int(t.Output), CacheRead: int(t.CacheRead), CacheWrite: int(t.CacheWrite)}
	cost, miss := priceLine(rates, costLine{model: model, tokens: tokens})
	if miss != costMissNone {
		return
	}
	if err := s.store.PriceForkHistory(id, cost); err != nil {
		slog.Warn("terminal: price fork history", "session", id, "err", err)
	}
}

// recordForkCost snapshots what the conversation being branched had already
// cost, so the copy is not billed a second time for the history it inherits.
// Called once, from the spawn that forks (Start): the offset is what was true at
// the fork, and a stretch the ledger has already counted is never re-priced, so
// it does not move again afterwards.
//
// Only the rung lich prices itself is offset, and that is the whole of the
// difference between the providers that fork. Claude Code's copy is a
// transcript of its own carrying every assistant line of the parent's, and a
// forked Codex rollout copies the parent's token_count records and carries its
// running total forward — so lich's own scan counts that stretch twice (measured
// on 2.1.263 and 0.153.4). opencode and Antigravity report their own figures
// instead (`CostSourceReported`), so their forks start unoffset.
//
// A failure is logged and dropped rather than failing the spawn: the user is
// waiting on a session, and a readout that is too high is not worth losing it.
func (s *Service) recordForkCost(id, kind, forkedFrom string) {
	if providers.CostSourceOf(kind) != providers.CostSourcePriced {
		return
	}
	old, err := s.store.CountedBeforeTokens(forkedFrom)
	if err != nil {
		slog.Warn("terminal: read fork history", "session", id, "err", err)
	}
	var read store.Ledger
	if old {
		read, old = s.readHistory(kind, forkedFrom)
	}
	if old {
		err = s.store.SaveForkHistoryOffset(id, forkedFrom, read)
	} else {
		err = s.store.SaveForkCostOffset(id, forkedFrom)
	}
	if err != nil {
		slog.Warn("terminal: save fork cost offset", "session", id, "err", err)
	}
}

// readHistory counts a conversation's transcript from the top without filing
// it: what a fork of it copies. A Claude Code fork copies none of the
// sub-agents' transcripts. ok is false when there is no transcript to read.
func (s *Service) readHistory(kind, conversation string) (store.Ledger, bool) {
	var rates rateSource
	if s.prices != nil && s.store.CostReadout() {
		rates = s.prices
	}
	var spends []costLedger
	switch kind {
	case providers.Claude:
		path, ok := claudeTranscriptPath(conversation)
		if !ok {
			return store.Ledger{}, false
		}
		billed := &billedResponses{elsewhere: func(string) (bool, error) { return false, nil }}
		spend, miss, _ := scanTranscriptCost(path, costLedger{}, rates, billed)
		if miss == costMissUnread {
			return store.Ledger{}, false
		}
		spends = []costLedger{spend}
	case providers.Codex:
		path, ok := codexTranscriptPath(conversation)
		if !ok {
			return store.Ledger{}, false
		}
		spends, _, _ = codexTranscriptCost(path, rates)
	}
	read := store.Ledger{Unpriced: rates == nil}
	for _, spend := range spends {
		read.CostUSD += spend.cost
		read.Unpriced = read.Unpriced || spend.unpriced
		read.Tokens = read.Tokens.Plus(spend.tokens)
	}
	return read, len(spends) > 0
}
