package store

import (
	"cmp"
	"database/sql"
	"fmt"
)

// Owed is cost a save could not file on the day it counted the tokens behind
// it, kept in usage_owed until it can: read with the cost readout off, or
// unpriced by a line nothing could price. OwedTokens hands the unpriced ones
// to the reader, which prices them and hands them back on the next priced save
// (Ledger.Owed) to be filed on their own day.
type Owed struct {
	TranscriptID string
	Day          string
	Model        string
	Tokens       Tokens
	CostUSD      float64
}

// OwedTokens is what one transcript's unpriced saves counted, by day and
// model, for its reader to price.
func (s *Service) OwedTokens(sessionID, transcriptID string) ([]Owed, error) {
	rows, err := s.db.Query(
		`SELECT day, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens
		   FROM usage_owed WHERE session_id = ? AND transcript_id = ? AND known = 0`,
		sessionID, transcriptID,
	)
	if err != nil {
		return nil, fmt.Errorf("read the owed usage of %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()
	var owed []Owed
	for rows.Next() {
		o := Owed{TranscriptID: transcriptID}
		if err := rows.Scan(&o.Day, &o.Model, &o.Tokens.Input, &o.Tokens.Output,
			&o.Tokens.CacheRead, &o.Tokens.CacheWrite); err != nil {
			return nil, fmt.Errorf("scan the owed usage of %q: %w", sessionID, err)
		}
		owed = append(owed, o)
	}
	return owed, rows.Err()
}

// oweUsage keeps a delta that is not being filed: its tokens with no price on
// them yet (known false), or a cost known but held while the readout is off.
func oweUsage(tx *sql.Tx, sessionID, transcriptID string, d usageDelta, known bool) error {
	if d.cost == 0 && d.tokens == (Tokens{}) {
		return nil
	}
	_, err := tx.Exec(
		`INSERT INTO usage_owed (session_id, transcript_id, day, provider, model, known, cost_usd,
		     input_tokens, output_tokens, cache_read_tokens, cache_write_tokens)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, transcript_id, day, provider, model, known) DO UPDATE SET
		     cost_usd = cost_usd + excluded.cost_usd,
		     input_tokens = input_tokens + excluded.input_tokens,
		     output_tokens = output_tokens + excluded.output_tokens,
		     cache_read_tokens = cache_read_tokens + excluded.cache_read_tokens,
		     cache_write_tokens = cache_write_tokens + excluded.cache_write_tokens`,
		sessionID, transcriptID, cmp.Or(d.day, usageDay()), d.provider, d.model, known, d.cost,
		d.tokens.Input, d.tokens.Output, d.tokens.CacheRead, d.tokens.CacheWrite,
	)
	if err != nil {
		return fmt.Errorf("owe usage for %q: %w", sessionID, err)
	}
	return nil
}

// releaseOwed files what the transcripts matching where owed on the days it was
// counted: a known cost as it was kept, an unpriced one at the price the reader
// put on it (priced). It returns what the unpriced ones came to, which the
// save's own cost delta already holds and must not file a second time. An
// unpriced one the reader could not price stays in that delta, filed today.
// history says the tokens of a conversation's history were among them, whose
// cost is in that delta as well and is not filed.
func releaseOwed(tx *sql.Tx, sessionID, where string, args []any, priced []Owed) (released float64, history bool, err error) {
	rows, err := tx.Query(
		`SELECT transcript_id, day, provider, model, known, cost_usd FROM usage_owed
		  WHERE session_id = ? AND `+where, append([]any{sessionID}, args...)...,
	)
	if err != nil {
		return 0, false, fmt.Errorf("read the owed usage of %q: %w", sessionID, err)
	}
	var due []usageDelta
	for rows.Next() {
		var (
			transcript string
			d          usageDelta
			known      bool
		)
		if err := rows.Scan(&transcript, &d.day, &d.provider, &d.model, &known, &d.cost); err != nil {
			_ = rows.Close()
			return 0, false, fmt.Errorf("scan the owed usage of %q: %w", sessionID, err)
		}
		if d.day == historyDay {
			history = true
			continue
		}
		if !known {
			d.cost = priceOf(priced, transcript, d.day, d.model)
			released += d.cost
		}
		due = append(due, d)
	}
	_ = rows.Close()
	for _, d := range due {
		if err := addUsage(tx, sessionID, d); err != nil {
			return 0, false, err
		}
	}
	_, err = tx.Exec(`DELETE FROM usage_owed WHERE session_id = ? AND `+where, append([]any{sessionID}, args...)...)
	return released, history, err
}

func priceOf(priced []Owed, transcript, day, model string) float64 {
	for _, o := range priced {
		if o.TranscriptID == transcript && o.Day == day && o.Model == model {
			return o.CostUSD
		}
	}
	return 0
}

// settleOwed squares a save's delta with what its transcripts owe. A delta
// with no price owes its tokens; one counted with the readout off owes its
// cost; and a priced one with the readout on files what was owed on its own
// days and keeps the rest. History with no price owes its tokens under no day
// (historyDay), and the save that prices it comes back marked. The first transcript arg is the save's own.
func settleOwed(
	tx *sql.Tx, sessionID string, d usageDelta, gates usageGates, l Ledger, where string, args ...any,
) (usageDelta, error) {
	transcript, _ := args[0].(string)
	switch {
	case l.Unpriced && d.history:
		return d, oweUsage(tx, sessionID, transcript, usageDelta{day: historyDay, provider: d.provider, model: d.model, tokens: l.Tokens}, false)
	case l.Unpriced:
		return d, oweUsage(tx, sessionID, transcript, usageDelta{provider: d.provider, model: d.model, tokens: d.tokens}, false)
	case !gates.cost && d.history:
		return d, nil
	case !gates.cost:
		return d, oweUsage(tx, sessionID, transcript, usageDelta{provider: d.provider, model: d.model, cost: d.cost}, true)
	}
	released, history, err := releaseOwed(tx, sessionID, where, args, l.Owed)
	d.cost -= released
	d.history = d.history || history
	return d, err
}
