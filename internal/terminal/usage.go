package terminal

import (
	"log/slog"
	"path/filepath"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/pricing"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"

	"github.com/lichdotdev/lich/internal/events"
)

type usageEvent = api.SessionUsage

// emitUsage reads the context-window usage of the provider conversation running
// in session id and pushes it to the window. Called off the status hook on
// every non-idle state (see New), so it tracks the context as it grows through a
// turn, not only at the end. Silent on any miss — no provider id yet, no
// transcript, an unreadable or half-written file — so the readout keeps its last
// value instead of flickering.
func (s *Service) emitUsage(id string) {
	if src, ok := s.transcriptSource(id); ok {
		s.emitUsageFrom(id, src)
	}
}

// emitUsageFrom is emitUsage once the transcript behind it is known.
func (s *Service) emitUsageFrom(id string, src usageSource) {
	if event, ok := s.usageFrom(id, src); ok {
		events.Send(s.hub.Emit, api.SessionUsageEvent, event)
	}
}

// emitReadouts pushes both readouts a state report refreshes, off one
// resolution of the transcript they are read from: the context window and cost,
// then the agent's own task list. Called on the hook's own path (in a goroutine
// of its own, since a stalled emit must never hold the agent's next step up),
// and silent on every miss so a readout keeps its last value rather than
// flickering.
func (s *Service) emitReadouts(id string) {
	src, ok := s.transcriptSource(id)
	if !ok {
		return
	}
	s.emitUsageFrom(id, src)
	s.emitTodo(id, src)
}

// sessionUsage resolves the event emitUsage would push for session id, or
// ok=false for every miss the doc above lists. Split from the emit so the
// resolution is testable without a connected window — pollCwd's pattern.
func (s *Service) sessionUsage(id string) (usageEvent, bool) {
	src, ok := s.transcriptSource(id)
	if !ok {
		return usageEvent{}, false
	}
	return s.usageFrom(id, src)
}

// ContextTokens is how many tokens the conversation running in session id
// holds in its context, read the way the footer's context readout is. ok is
// false for every miss sessionUsage has and for a provider that records no
// window (contextUsageFor).
func (s *Service) ContextTokens(id string) (int, bool) {
	src, ok := s.transcriptSource(id)
	if !ok {
		return 0, false
	}
	u, ok, _ := contextUsageFor(src)
	return u.tokens, ok
}

// transcriptSource resolves the conversation a session is running: its recorded
// provider session, then the file that provider files it in. false for a
// session with no provider id yet and for a provider lich cannot read.
//
// Every readout taken off a transcript goes through here, so a report that
// feeds two of them resolves once rather than once each (see emitReadouts).
func (s *Service) transcriptSource(id string) (usageSource, bool) {
	providerSessionID, err := s.store.ProviderSession(id)
	if err != nil {
		slog.Warn("terminal: read provider session", "session", id, "err", err)
		return usageSource{}, false
	}
	if providerSessionID == "" {
		return usageSource{}, false
	}
	return usageSourceFor(providerSessionID, s.spawnOf(id).cwd)
}

// usageFrom is sessionUsage once the transcript behind it is known.
func (s *Service) usageFrom(id string, src usageSource) (usageEvent, bool) {
	u, ok, supported := contextUsageFor(src)
	if report, reported := s.usageReports.of(id, src.id); ok && reported {
		u = reportedContextUsage(u, report.Window)
	}
	// A provider whose window lich can read but has not read yet — a transcript
	// still being written, a conversation before its first assistant line — keeps
	// the readout's last value rather than repainting it at zero. A provider with
	// no window to read never had one to lose, so its cost goes out alone.
	if !ok && supported {
		return usageEvent{}, false
	}
	event := usageEvent{
		ID:      id,
		Percent: u.percent,
		Tokens:  u.tokens,
		Window:  u.window,
		Model:   u.model,
		Effort:  u.effort,
		Cache:   u.cache,
	}
	if !supported {
		event.Cache = lastTurnCache(src)
	}
	if src.kind == providers.Claude {
		paths := append([]string{src.path}, claudeSubagentPaths(src.id)...)
		event.CacheReadTotal = s.reread.total(id, paths)
	}
	cost, miss, priced := s.sessionCost(id, src, u.model)
	switch {
	case priced:
		event.CostUSD = &cost
	case miss.spoken():
		event.CostMiss = string(miss)
	case !supported:
		// Nothing to report at all: no window, and no cost either — the readout is
		// off, or the conversation has not been priced yet. Emitting the zeroes
		// would blank a figure the last turn earned.
		return usageEvent{}, false
	}
	return event, true
}

// usageSource is where one conversation's records live: which provider wrote
// them and the one file that holds them — a transcript for Claude Code, Codex,
// oh-my-pi, Antigravity and Kiro CLI, a database for opencode and Crush.
type usageSource struct {
	kind string
	path string
	// id is the provider's own conversation id, which is what keys the ledger
	// rows and, for the two database providers, the row to read.
	id string
}

// usageSourceFor finds the store holding a conversation, from the id alone.
// Every provider files under a globally unique conversation id, so the store
// that has it is the store that ran it — which is why this asks the disk rather
// than the session's kind: a provider CLI started by hand inside a shell session
// reports an id lich never spawned a kind for, and its footer reads the same as
// any other.
//
// cwd is the session's spawn directory, needed by Crush alone: it keeps one
// database per checkout rather than one per machine, so without a directory
// there is no database to ask.
func usageSourceFor(providerSessionID, cwd string) (usageSource, bool) {
	if path, ok := claudeTranscriptPath(providerSessionID); ok {
		return usageSource{kind: providers.Claude, path: path, id: providerSessionID}, true
	}
	if path, ok := codexTranscriptPath(providerSessionID); ok {
		return usageSource{kind: providers.Codex, path: path, id: providerSessionID}, true
	}
	if path, ok := ompTranscriptPath(providerSessionID); ok {
		return usageSource{kind: providers.OMP, path: path, id: providerSessionID}, true
	}
	if path, ok := antigravityTranscriptPath(providerSessionID); ok {
		return usageSource{kind: providers.Antigravity, path: path, id: providerSessionID}, true
	}
	if _, path, ok := opencodeOwner(providerSessionID); ok {
		return usageSource{kind: providers.OpenCode, path: path, id: providerSessionID}, true
	}
	if path, ok := crushSessionDB(cwd); ok &&
		sessionRowExists(path, crushSessionTable, providerSessionID) {
		return usageSource{kind: providers.Crush, path: path, id: providerSessionID}, true
	}
	if path, ok := kiroSessionPath(providerSessionID); ok {
		return usageSource{kind: providers.Kiro, path: path, id: providerSessionID}, true
	}
	return usageSource{}, false
}

// contextUsageFor reads how much of the model's context window a conversation
// occupies. supported is whether this provider records a window at all: Claude
// Code, Codex, Antigravity and Kiro CLI do, and for the rest a miss is the
// standing state rather than a read that has not landed yet (docs/ceilings.md).
// Cursor CLI never reaches here.
//
// Kiro is the odd one of the four: it records the percentage and the window but
// no token count, so its arm derives the tokens rather than reading them
// (usage_kiro.go).
func contextUsageFor(src usageSource) (usage contextUsage, ok, supported bool) {
	switch src.kind {
	case providers.Claude:
		u, ok := claudeContextUsage(src.path)
		return u, ok, true
	case providers.Codex:
		u, ok := scanCodexContextUsage(src.path)
		return u, ok, true
	case providers.Antigravity:
		u, ok := antigravityContextUsage(src.path)
		return u, ok, true
	case providers.Kiro:
		u, ok := kiroContextUsage(src.path)
		return u, ok, true
	}
	return contextUsage{}, false, false
}

// sessionCost is what session id has cost across every conversation it has run,
// or ok=false for "no number to show", with the costMiss saying which kind of
// absence it is. That covers the flag being off (nothing is even read then), a
// transcript that cannot be reached, and a model no price table knows — see
// scanTranscriptCost for why an unpriced line stops the count instead of being
// skipped.
//
// Routed by provider the way contextUsageFor is, and each rung reaches its total
// differently:
//
//   - A Claude transcript is more than one file — what its sub-agents spent is
//     billed to the same account and written to transcripts of their own, so each
//     is counted into the same session, and one of them falling short withholds
//     the whole number, for the same reason a single unpriced line does. Only
//     this one resumes from an offset; the rest are read whole every turn.
//   - A Codex rollout reports its own running token total, which lich prices
//     from the shipped table.
//   - oh-my-pi, opencode and Crush price their own turns as they write them, and
//     the figure they recorded is the one lich shows: they bill models no table
//     here knows, and re-pricing what a provider already billed would put a
//     second, disagreeing number on screen. Whose arithmetic each is, and what
//     it leaves out, is in the reader beside each call.
//
// The accounting is persisted per transcript, so it survives both a `/clear`
// (a new conversation under the same session, counted into its own row) and a
// restart of lich itself.
//
// A nil price table gates every rung, the three that never consult one
// included: it is the readout's kill switch (see Service.prices), not a rate
// lookup, and half a readout is not a state worth having.
//
// The scan runs when the ledger records either cost or tokens
// (store.TokenLedger), and the number goes on screen only with the readout on.
// With the readout off nothing is priced: the scans count tokens alone and the
// price table is never asked, so no refresh is ever fetched, and the store keeps
// the cost it had (store.SaveCostLedger) until the readout is on again.
//
// model is the one the context readout names, which the daily usage ledger
// files a stretch under when its own reader names none.
func (s *Service) sessionCost(id string, src usageSource, model string) (float64, costMiss, bool) {
	costOn := s.store.CostReadout()
	if s.prices == nil || !costOn && !s.store.TokenLedger() {
		return 0, costMissNone, false
	}
	var rates rateSource
	if costOn {
		rates = s.prices
	}
	cost, miss, ok := s.countSession(id, src, model, rates)
	if !costOn {
		return 0, costMissNone, false
	}
	return cost, miss, ok
}

// countSession counts the session's conversation and, once the count went
// through all of it, says so (store.HistoryCounted). A history counted without
// prices has what is new counted without them too before it is priced
// (store.HistoryUnpriced).
func (s *Service) countSession(id string, src usageSource, model string, rates rateSource) (float64, costMiss, bool) {
	if rates != nil && providers.CostSourceOf(src.kind) == providers.CostSourcePriced && s.store.HistoryUnpriced(id, src.id) {
		s.countConversation(id, src, model, nil)
	}
	s.priceForkHistory(id, model, rates)
	cost, miss, ok := s.countConversation(id, src, model, rates)
	if miss != costMissUnread && s.countable(id, src) {
		if err := s.store.HistoryCounted(id, src.id, ok && rates != nil); err != nil {
			slog.Warn("terminal: end usage count", "session", id, "err", err)
		}
	}
	return cost, miss, ok
}

// countable is whether the conversation had anything to count now: Antigravity
// has only what its chat reported since lich started.
func (s *Service) countable(id string, src usageSource) bool {
	if src.kind != providers.Antigravity {
		return true
	}
	report, ok := s.usageReports.of(id, src.id)
	return ok && report.CostUSD != nil
}

// countConversation folds what the session's conversation has spent into the
// ledger, rung by rung as sessionCost describes, and reads its total back. A
// nil rates prices nothing, and a chat's reported cost is left for the readout:
// the transcript is scanned for its tokens instead.
func (s *Service) countConversation(id string, src usageSource, model string, rates rateSource) (float64, costMiss, bool) {
	switch src.kind {
	case providers.Claude:
		if miss, ok := s.countClaude(id, src, model, rates); !ok {
			return 0, miss, false
		}
	case providers.Antigravity:
		if done, ok := s.replaceReported(id, src, model, rates); done {
			if !ok {
				return 0, costMissUnread, false
			}
			break
		}
		saved, err := s.store.SessionCost(id)
		if err != nil {
			slog.Warn("terminal: read session cost", "session", id, "err", err)
			return 0, costMissUnread, false
		}
		if saved == 0 {
			return 0, costMissNone, false
		}
		return saved, costMissNone, true
	case providers.OMP:
		if miss, ok := s.countOMP(id, src, model); !ok {
			return 0, miss, false
		}
	case providers.Codex:
		if miss, ok := s.countCodex(id, src, rates); !ok {
			return 0, miss, false
		}
	case providers.OpenCode, providers.Crush:
		cost, ok := sessionDBCost(src.path, queriesFor(src).cost, src.id)
		if !ok {
			return 0, costMissUnread, false
		}
		if miss, ok := s.saveWholeCost(id, src.id, src.kind, costLedger{cost: cost, model: model}, nil); !ok {
			return 0, miss, false
		}
	default:
		return 0, costMissNone, false
	}
	total, err := s.store.SessionCost(id)
	if err != nil {
		slog.Warn("terminal: read session cost", "session", id, "err", err)
		return 0, costMissUnread, false
	}
	return total, costMissNone, true
}

// countClaude files a Claude Code conversation: the cost its chat reported,
// or its transcript and its sub-agents' counted.
func (s *Service) countClaude(id string, src usageSource, model string, rates rateSource) (costMiss, bool) {
	if rates == nil {
		// A reported cost is left for the readout: the transcript is read for
		// its tokens instead.
		return s.countClaudeTranscripts(id, src, rates)
	}
	if done, ok := s.replaceReported(id, src, model, rates); done {
		if !ok {
			return costMissUnread, false
		}
		return costMissNone, true
	}
	return s.countClaudeTranscripts(id, src, rates)
}

// countClaudeTranscripts counts a Claude Code conversation's transcript and its
// sub-agents'. One with a turn nothing can price withholds the cost and not the
// tokens of the rest. One that could not be read stops the count: the
// sub-agents' rows are settled against what the conversation's filed
// (store.ResetCostLedger), so they wait for it.
func (s *Service) countClaudeTranscripts(id string, src usageSource, rates rateSource) (costMiss, bool) {
	missed := costMissNone
	count := func(transcriptID, path string) (read bool) {
		miss, ok := s.countTranscript(id, transcriptID, path, rates)
		if !ok {
			missed = miss
		}
		return ok || miss == costMissUnpriced
	}
	if !count(src.id, src.path) {
		return missed, false
	}
	for _, sub := range claudeSubagentPaths(src.id) {
		if !count(src.id+"/"+filepath.Base(sub), sub) {
			return missed, false
		}
	}
	return missed, missed == costMissNone
}

// replaceReported files the cost a chat reported for the conversation in place
// of its transcript's count. done is false when there is no such report. What
// the conversation's transcripts owe is priced with rates and filed on its own
// days (store.Owed); a nil rates prices none of it.
func (s *Service) replaceReported(id string, src usageSource, model string, rates rateSource) (done, ok bool) {
	report, reported := s.usageReports.of(id, src.id)
	if !reported || report.CostUSD == nil {
		return false, false
	}
	transcripts := []string{src.id}
	for _, sub := range claudeSubagentPaths(src.id) {
		transcripts = append(transcripts, src.id+"/"+filepath.Base(sub))
	}
	spend := store.Ledger{
		CostUSD: *report.CostUSD, Provider: src.kind, Model: model,
		Owed: s.pricedOwed(id, rates, transcripts...),
	}
	if err := s.store.ReplaceConversationCost(id, src.id, spend); err != nil {
		slog.Warn("terminal: save reported cost", "session", id, "err", err)
		return true, false
	}
	return true, true
}

// pricedOwed prices what the transcripts of session id owe from saves that had
// no price (store.OwedTokens), for the next priced save to file on the days
// they were counted. One rates cannot price is left out, and its cost lands on
// the day it is priced. A nil rates prices nothing.
func (s *Service) pricedOwed(id string, rates rateSource, transcripts ...string) []store.Owed {
	if rates == nil {
		return nil
	}
	var priced []store.Owed
	for _, transcript := range transcripts {
		owed, err := s.store.OwedTokens(id, transcript)
		if err != nil {
			slog.Warn("terminal: read owed usage", "session", id, "err", err)
			continue
		}
		for _, o := range owed {
			t := o.Tokens
			tokens := pricing.Tokens{Input: int(t.Input), Output: int(t.Output), CacheRead: int(t.CacheRead), CacheWrite: int(t.CacheWrite)}
			if cost, miss := priceLine(rates, costLine{model: o.Model, tokens: tokens}); miss == costMissNone {
				o.CostUSD = cost
				priced = append(priced, o)
			}
		}
	}
	return priced
}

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

// inheritUltracode carries the parent's ultracode onto a fork before it spawns
// (store.InheritUltracode). A failure is logged and dropped for recordForkCost's
// reason: the fork still starts, without ultracode.
func (s *Service) inheritUltracode(id, forkedFrom string) {
	if err := s.store.InheritUltracode(id, forkedFrom); err != nil {
		slog.Warn("terminal: inherit ultracode", "session", id, "err", err)
	}
}

// inheritSubagent carries a worker's subagent mark onto its fork before it
// spawns (store.InheritSubagent). A failure is logged and dropped for
// recordForkCost's reason: the fork still starts, and may open cards.
func (s *Service) inheritSubagent(id, forkedFrom string) {
	if err := s.store.InheritSubagent(id, forkedFrom); err != nil {
		slog.Warn("terminal: inherit subagent mark", "session", id, "err", err)
	}
}

// countCodex files a Codex rollout's running total, read from where the
// session's last read of it stopped, one row per model that billed part of it:
// the first model on the conversation's own row, as it always was, and each
// model a `/model` switched to on a row of its own (codexModelRow).
func (s *Service) countCodex(id string, src usageSource, rates rateSource) (costMiss, bool) {
	spends, miss, ok := s.codexScans.cost(id, src.path, rates)
	if !ok {
		return miss, false
	}
	for i, spend := range spends {
		row := codexModelRow(src.id, i, spend.model)
		spend.unpriced = spend.unpriced || rates == nil
		if saved, ok := s.saveWholeCost(id, row, src.kind, spend, s.pricedOwed(id, rates, row)); !ok {
			return saved, false
		}
	}
	return miss, miss == costMissNone
}

// codexModelRow keys the ledger row of the i-th model a rollout ran. "#" and
// not "/": a slash names a Claude Code sub-agent's row (ReplaceConversationCost).
func codexModelRow(conversation string, i int, model string) string {
	if i == 0 {
		return conversation
	}
	return conversation + "#" + model
}

// saveWholeCost files what one conversation has cost so far, for every provider
// that reports a running total rather than per-turn deltas. Unlike
// countTranscript there is no offset to resume from: each call prices the
// conversation whole and overwrites the stored row, so a re-read costs a scan
// and never a double count.
func (s *Service) saveWholeCost(id, transcriptID, kind string, spend costLedger, owed []store.Owed) (costMiss, bool) {
	ledger := store.Ledger{
		CostUSD: spend.cost, Tokens: spend.tokens, Provider: kind, Model: spend.model,
		Unpriced: spend.unpriced, Owed: owed,
	}
	if err := s.store.ResetCostLedger(id, transcriptID, ledger); err != nil {
		slog.Warn("terminal: save cost ledger", "session", id, "err", err)
		return costMissUnread, false
	}
	return costMissNone, true
}

// countOMP prices an oh-my-pi conversation whole, as saveWholeCost files the
// rest, less the turns another of the session's transcripts already billed.
func (s *Service) countOMP(id string, src usageSource, model string) (costMiss, bool) {
	billed := s.billedIn(id, src.id)
	spend, miss, ok := ompTranscriptCost(src.path, billed)
	if !ok {
		return miss, false
	}
	if miss, ok := s.saveBilled(id, src.id, billed); !ok {
		return miss, false
	}
	if spend.model == "" {
		spend.model = model
	}
	if saved, ok := s.saveWholeCost(id, src.id, src.kind, spend, nil); !ok {
		return saved, false
	}
	return miss, miss == costMissNone
}

// billedIn is what one transcript's scan asks of the responses session id has
// billed (billedResponses).
func (s *Service) billedIn(id, transcriptID string) *billedResponses {
	return &billedResponses{elsewhere: func(responseID string) (bool, error) {
		return s.store.CountedElsewhere(id, transcriptID, responseID)
	}}
}

// saveBilled records the responses a scan billed. Called before the ledger is
// saved: a ledger that then fails to save rescans those responses as this
// transcript's own, while one saved without them would let a later copy bill
// them again.
func (s *Service) saveBilled(id, transcriptID string, billed *billedResponses) (costMiss, bool) {
	if err := s.store.SaveCostResponses(id, transcriptID, billed.ids); err != nil {
		slog.Warn("terminal: save billed responses", "session", id, "err", err)
		return costMissUnread, false
	}
	return costMissNone, true
}

// countTranscript folds one transcript into the session's ledger, resuming from
// where the last turn stopped and saving how far this one got. false is "this
// file has no total to contribute yet" — it could not be read, its accounting
// could not be stored, or the scan stopped at a line it cannot price — and the
// costMiss beside it is which of those, for the footer to say the last one.
//
// transcriptID is what the ledger row is keyed by, which is the provider's
// conversation id for the conversation itself and that id plus the file name for
// each sub-agent beside it: one row per file, so a re-read resumes per file.
func (s *Service) countTranscript(id, transcriptID, path string, rates rateSource) (costMiss, bool) {
	saved, err := s.store.CostLedger(id, transcriptID)
	if err != nil {
		slog.Warn("terminal: read cost ledger", "session", id, "err", err)
		return costMissUnread, false
	}
	from := costLedger{offset: saved.Offset, lastMessage: saved.LastMessage, cost: saved.CostUSD, tokens: saved.Tokens}
	if saved.Unpriced {
		from.unpriced, from.blocked = rates != nil, s.blocked.of(id, transcriptID)
	}
	// A row holding a reported cost (a chat that has not reported since lich
	// started) or an unpriced one that can be priced now is read again from the
	// top in its place: resuming it would count its tokens a second time, or
	// leave its cost unpriced.
	reread := saved.Reported || from.unpriced && !stillBlocked(rates, from.blocked)
	if reread {
		from = costLedger{}
	}
	billed := s.billedIn(id, transcriptID)
	ledger, miss, ok := scanTranscriptCost(path, from, rates, billed)
	if !ok {
		return miss, false
	}
	if reread && miss == costMissUnread {
		// Stopped short: saving it would take back tokens the ledger has filed,
		// so the row waits for a read that gets to the end.
		return miss, false
	}
	if miss, ok := s.saveBilled(id, transcriptID, billed); !ok {
		return miss, false
	}
	if ledger != from {
		ledger.unpriced = ledger.unpriced || rates == nil
		var owed []store.Owed
		if saved.Unpriced {
			owed = s.pricedOwed(id, rates, transcriptID)
		}
		// A scan that ends short of where the row stood started over on a
		// shortened file (scanTranscriptCost): saved as resumed, a row from
		// before the ledger would file that history again as new spend.
		fromTop := from.offset == 0 || ledger.offset < from.offset
		if miss, ok := s.saveTranscriptCount(id, transcriptID, ledger, fromTop, owed); !ok {
			return miss, false
		}
		s.blocked.set(id, transcriptID, ledger.blocked)
	}
	return miss, miss == costMissNone
}

// stillBlocked reports whether the line that left a count unpriced still has no
// price. A count with no such line on record was read with the readout off, or
// before lich started, and only a read from the top says what it holds.
func stillBlocked(rates rateSource, blocked costLine) bool {
	if blocked == (costLine{}) {
		return false
	}
	_, miss := priceLine(rates, blocked)
	return miss != costMissNone
}

// saveTranscriptCount files a Claude Code transcript's count, as a count from
// the top when it started at the top (store.ResetCostLedger).
func (s *Service) saveTranscriptCount(
	id, transcriptID string, ledger costLedger, fromTop bool, owed []store.Owed,
) (costMiss, bool) {
	save := s.store.SaveCostLedger
	if fromTop {
		save = s.store.ResetCostLedger
	}
	if err := save(id, transcriptID, store.Ledger{
		Offset: ledger.offset, LastMessage: ledger.lastMessage, CostUSD: ledger.cost,
		Tokens: ledger.tokens, Provider: providers.Claude, Model: ledger.model, Unpriced: ledger.unpriced, Owed: owed,
	}); err != nil {
		slog.Warn("terminal: save cost ledger", "session", id, "err", err)
		return costMissUnread, false
	}
	return costMissNone, true
}
