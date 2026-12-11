package terminal

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/pricing"
)

// A rollout line can be much larger than a normal event. Reading 64 KiB at a
// time keeps allocations bounded without turning a long transcript into many
// tiny reads; lines spanning blocks are carried into the next iteration.
const codexScanBlockBytes int64 = 64 * 1024

// codexTokenUsage is one info block's token counters: total_token_usage is
// the running total for the whole conversation, unlike a Claude transcript's
// per-turn counters, and last_token_usage the latest turn's. Both cache counters
// are subsets of Input (codexCache) and reasoning_output_tokens a subset of
// Output, so only the four fields a rate needs are kept.
type codexTokenUsage struct {
	Input      int `json:"input_tokens"`
	Cached     int `json:"cached_input_tokens"`
	CacheWrite int `json:"cache_write_input_tokens"`
	Output     int `json:"output_tokens"`
}

type codexRolloutEntry struct {
	Type    string `json:"type"`
	Payload struct {
		Type   string `json:"type"`
		Model  string `json:"model"`
		Effort string `json:"effort"`
		Info   *struct {
			Last *struct {
				codexTokenUsage
				Total int `json:"total_tokens"`
			} `json:"last_token_usage"`
			Total  *codexTokenUsage `json:"total_token_usage"`
			Window int              `json:"model_context_window"`
		} `json:"info"`
	} `json:"payload"`
}

// scanCodexContextUsage reads the latest active context size, model and effort
// from a Codex rollout. The rollout carries the effective window selected for
// that session, including a model_context_window override. The reverse scan
// stops at the current turn's turn_context, so an old conversation costs no more
// to read than a new one.
func scanCodexContextUsage(path string) (contextUsage, bool) {
	var usage contextUsage
	haveTokens := false
	if !codexReverseScan(path, func(line []byte) bool {
		return consumeCodexUsageLine(line, &usage, &haveTokens)
	}) {
		return contextUsage{}, false
	}
	return usage, true
}

// codexReverseScan walks path from the end in codexScanBlockBytes chunks,
// calling consume on each complete line, latest first, until consume reports
// it found what it needs. false covers both an unreadable file and reaching
// the start with consume never satisfied — the same "nothing to report" a
// caller treats either way.
func codexReverseScan(path string, consume func(line []byte) (done bool)) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false
	}
	var suffix []byte
	for end := info.Size(); end > 0; {
		start := max(int64(0), end-codexScanBlockBytes)
		chunk := make([]byte, end-start)
		if _, err := f.ReadAt(chunk, start); err != nil && err != io.EOF {
			return false
		}
		lines := bytes.Split(append(chunk, suffix...), []byte("\n"))
		first := 0
		if start > 0 {
			first = 1
		}
		for i := len(lines) - 1; i >= first; i-- {
			if consume(lines[i]) {
				return true
			}
		}
		suffix = append(suffix[:0], lines[0]...)
		end = start
	}
	return false
}

func consumeCodexUsageLine(line []byte, usage *contextUsage, haveTokens *bool) bool {
	var entry codexRolloutEntry
	if json.Unmarshal(line, &entry) != nil {
		return false
	}
	if !*haveTokens {
		if entry.Type != "event_msg" || entry.Payload.Type != "token_count" ||
			entry.Payload.Info == nil || entry.Payload.Info.Last == nil ||
			entry.Payload.Info.Last.Total < 0 || entry.Payload.Info.Window <= 0 {
			return false
		}
		usage.tokens = entry.Payload.Info.Last.Total
		usage.window = entry.Payload.Info.Window
		usage.percent = min(usage.tokens*100/usage.window, 100)
		usage.cache = codexCache(entry.Payload.Info.Last.codexTokenUsage)
		*haveTokens = true
		return false
	}
	if entry.Type != "turn_context" || entry.Payload.Model == "" {
		return false
	}
	usage.model = entry.Payload.Model
	usage.effort = entry.Payload.Effort
	return true
}

// codexCache splits a turn's input three ways. Codex fills cached_input_tokens
// and cache_write_input_tokens from the Responses API's input_tokens_details,
// so both are part of input_tokens and the uncached share is what is left
// (codex-rs/codex-api/src/sse/responses.rs, parses_cache_write_token_usage).
func codexCache(t codexTokenUsage) *api.SessionCache {
	return &api.SessionCache{Read: t.Cached, Write: t.CacheWrite, Uncached: max(t.Input-t.Cached-t.CacheWrite, 0)}
}

// codexTranscriptCost prices a Codex rollout's running total in USD, beside the
// tokens and the model it was priced from, reading the rollout whole. Unlike a
// Claude transcript's per-turn deltas, total_token_usage is already the
// conversation's cumulative cost, so the last token line is the whole answer.
// ok is false when the rollout carries no cost line yet, when rates cannot
// price the model that ran it, and when more than one model did (see
// codexCostScan.mixed) — the last two name themselves through costMiss,
// because they are standing, not a turn away from healing.
func codexTranscriptCost(path string, rates rateSource) (costLedger, costMiss, bool) {
	var scan codexCostScan
	scan.read(path)
	return scan.price(rates)
}

// price is what the scan has read so far, priced. A file that could not be
// read leaves no token line, which is the same absent answer as none written.
// A nil rates prices nothing and hands the tokens over alone.
func (c *codexCostScan) price(rates rateSource) (costLedger, costMiss, bool) {
	if c.mixed {
		return costLedger{}, costMissMixed, false
	}
	if !c.haveTokens || c.model == "" {
		return costLedger{}, costMissNone, false
	}
	spend := costLedger{tokens: ledgerTokens(c.tokens), model: c.model}
	if rates == nil {
		return spend, costMissNone, true
	}
	rate, ok := rates.Rate(c.model)
	if !ok {
		return costLedger{}, costMissUnpriced, false
	}
	cost, priced := rate.Cost(c.tokens)
	if !priced {
		return costLedger{}, costMissUnpriced, false
	}
	spend.cost = cost
	return spend, costMissNone, true
}

// codexScans keeps each session's rollout scans between reports, so a report
// reads only what its rollout gained since the last one. In memory: a restart
// of lich reads each rollout once from the start, and counts nothing twice by
// it, since what the scan hands over is the running total and the store files
// it against the total it kept (store.ResetCostLedger).
type codexScans struct {
	mu   sync.Mutex
	byID map[string]map[string]*codexCostScan
}

// cost is codexTranscriptCost resumed from where session id's last read of
// path stopped.
func (c *codexScans) cost(id, path string, rates rateSource) (costLedger, costMiss, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[string]map[string]*codexCostScan{}
	}
	if c.byID[id] == nil {
		c.byID[id] = map[string]*codexCostScan{}
	}
	scan := c.byID[id][path]
	if scan == nil {
		scan = &codexCostScan{}
		c.byID[id][path] = scan
	}
	scan.read(path)
	return scan.price(rates)
}

func (c *codexScans) forget(id string) {
	c.mu.Lock()
	delete(c.byID, id)
	c.mu.Unlock()
}

// codexCostScan is what pricing a rollout takes from it, read front to back
// and resumable: the conversation's last cumulative token total, the model that
// produced it, and how far the file has been read.
type codexCostScan struct {
	offset     int64
	tokens     pricing.Tokens
	haveTokens bool
	model      string
	// pending is the models of the turn_context lines read since the last token
	// line: a turn that has billed nothing yet names no model the total was
	// priced at, so they count only once a token line follows them.
	pending []string
	// mixed marks a conversation that changed model part-way through (`/model`).
	// total_token_usage is one running total over both of them and the rollout
	// does not split it, so pricing it at either rate bills some of the tokens
	// wrong. The money rule the Claude scan follows for a line it cannot price
	// (usage_cost.go) applies to a total nothing can attribute: the number stays
	// absent rather than becoming a guess.
	mixed bool
}

// read folds in the complete lines appended since the last read. A trailing
// line with no newline is left for the next read, and a file shorter than what
// was read is not the file that was read: the scan starts over.
func (c *codexCostScan) read(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	if info.Size() < c.offset {
		*c = codexCostScan{}
	}
	if _, err := f.Seek(c.offset, io.SeekStart); err != nil {
		return
	}
	r := bufio.NewReaderSize(f, int(codexScanBlockBytes))
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		c.offset += int64(len(line))
		c.consume(line)
	}
}

// consume folds one rollout line in. Every line of the conversation passes
// through here, so the two records that matter are picked out by a byte scan
// rather than by unmarshalling each of them.
func (c *codexCostScan) consume(line []byte) {
	if !bytes.Contains(line, []byte(`"token_count"`)) &&
		!bytes.Contains(line, []byte(`"turn_context"`)) {
		return
	}
	var entry codexRolloutEntry
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	if entry.Type == "turn_context" && entry.Payload.Model != "" {
		c.pending = append(c.pending, entry.Payload.Model)
		return
	}
	if entry.Type != "event_msg" || entry.Payload.Type != "token_count" ||
		entry.Payload.Info == nil || entry.Payload.Info.Total == nil {
		return
	}
	for _, model := range c.pending {
		if c.model == "" {
			c.model = model
		}
		c.mixed = c.mixed || model != c.model
	}
	c.pending = c.pending[:0]
	split := codexCache(*entry.Payload.Info.Total)
	c.tokens = pricing.Tokens{
		Input:      split.Uncached,
		CacheRead:  split.Read,
		CacheWrite: split.Write,
		Output:     entry.Payload.Info.Total.Output,
	}
	c.haveTokens = true
}
