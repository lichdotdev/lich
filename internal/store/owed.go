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

// releaseOwed settles what the save's transcripts owed. A known cost is filed as
// it was kept, on the day it was counted. The unpriced ones come back in due at
// the price the reader put on them, oldest first, to be filed on theirs: the
// save's own cost delta holds them too. One the reader could not price stays in
// that delta, filed today. history says the save's own row was counted with
// history, and before is what that of all of them cost.
func releaseOwed(tx *sql.Tx, s ledgerSave) (due []usageDelta, history bool, before float64, err error) {
	rows, err := tx.Query(
		`SELECT transcript_id, day, provider, model, known, cost_usd FROM usage_owed
		  WHERE session_id = ? AND `+s.where+` ORDER BY day`, append([]any{s.sessionID}, s.args...)...,
	)
	if err != nil {
		return nil, false, 0, fmt.Errorf("read the owed usage of %q: %w", s.sessionID, err)
	}
	var known []usageDelta
	for rows.Next() {
		var (
			transcript string
			d          usageDelta
			isKnown    bool
		)
		if err := rows.Scan(&transcript, &d.day, &d.provider, &d.model, &isKnown, &d.cost); err != nil {
			_ = rows.Close()
			return nil, false, 0, fmt.Errorf("scan the owed usage of %q: %w", s.sessionID, err)
		}
		if !isKnown {
			d.cost = priceOf(s.ledger.Owed, transcript, d.day, d.model)
		}
		switch {
		case d.day == historyDay:
			history = history || transcript == s.transcriptID
			before += d.cost
		case isKnown:
			known = append(known, d)
		default:
			due = append(due, d)
		}
	}
	_ = rows.Close()
	for _, d := range known {
		if err := addUsage(tx, s.sessionID, d); err != nil {
			return nil, false, 0, err
		}
	}
	_, err = tx.Exec(`DELETE FROM usage_owed WHERE session_id = ? AND `+s.where, append([]any{s.sessionID}, s.args...)...)
	return due, history, before, err
}

func priceOf(priced []Owed, transcript, day, model string) float64 {
	for _, o := range priced {
		if o.TranscriptID == transcript && o.Day == day && o.Model == model {
			return o.CostUSD
		}
	}
	return 0
}

// ledgerSave is one save of a cost row, to be filed in the daily usage ledger.
type ledgerSave struct {
	sessionID string
	// transcriptID is the row's, which what the save owes is kept under.
	transcriptID string
	ledger       Ledger
	gates        usageGates
	delta        usageDelta
	// where and args match the transcripts whose owed usage the save settles.
	where string
	args  []any
	// recount is the conversation's, and take how the save's cost is squared
	// with it.
	recount recount
	take    func(*recount, float64) float64
}

// fileSave files what a save adds, squared with what its transcripts owe and
// what its conversation filed before. A save with no price owes its tokens; one
// counted with the readout off owes its cost; and a priced one with the readout
// on files what was owed on its own days and keeps the rest. History is not
// filed: with no price its tokens are owed under no day (historyDay), and the
// save that prices them drops what is left of its cost. What the conversation
// filed before is taken off today's part first, then off what was owed, oldest
// first: a reported figure may hold the cost of tokens read only later.
func fileSave(tx *sql.Tx, s ledgerSave) error {
	d := s.delta
	var (
		due []usageDelta
		// short is how much of what is due a report from before it lacks.
		short float64
	)
	if s.gates.cost && !s.ledger.Unpriced {
		var (
			history bool
			before  float64
			err     error
		)
		if due, history, before, err = releaseOwed(tx, s); err != nil {
			return err
		}
		for _, o := range due {
			d.cost -= o.cost
		}
		if history {
			d.history, short = true, max(before-d.cost, 0)
		}
	}
	d.cost = s.take(&s.recount, d.cost)
	for _, o := range due {
		o.cost = s.take(&s.recount, o.cost)
		if err := addUsage(tx, s.sessionID, o); err != nil {
			return err
		}
	}
	s.take(&s.recount, -short)
	if err := s.recount.save(tx, s.sessionID, conversationOf(s.transcriptID)); err != nil {
		return err
	}
	if d.history {
		d.cost = 0
	}
	d = d.floored()
	if err := s.owe(tx, d); err != nil {
		return err
	}
	return addUsage(tx, s.sessionID, s.gates.apply(d))
}

// owe keeps the part of a save's delta that cannot be filed yet.
func (s ledgerSave) owe(tx *sql.Tx, d usageDelta) error {
	owed := usageDelta{provider: d.provider, model: d.model}
	switch {
	case s.ledger.Unpriced && d.history:
		owed.day, owed.tokens = historyDay, s.ledger.Tokens
		if s.ledger.Resumed != nil {
			owed.tokens = owed.tokens.minus(*s.ledger.Resumed)
		}
	case s.ledger.Unpriced:
		owed.tokens = d.tokens
	case !s.gates.cost:
		owed.cost = d.cost
	default:
		return nil
	}
	return oweUsage(tx, s.sessionID, s.transcriptID, owed, !s.ledger.Unpriced)
}
