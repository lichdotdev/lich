package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// historyDay is the day the owed tokens of a conversation's history are kept
// under (usage_owed): spent before the ledger, on no day it can name, so their
// cost is never filed.
const historyDay = "history"

// conversationOf is the conversation a cost row belongs to: a Claude Code
// sub-agent's row adds a slash and its file to the id, a Codex model's a "#"
// and the model.
func conversationOf(transcriptID string) string {
	if i := strings.IndexAny(transcriptID, "/#"); i >= 0 {
		return transcriptID[:i]
	}
	return transcriptID
}

// historyMark says a conversation ran before the ledger and has not been
// counted through since: a transcript of it with no row starts at what its
// first count reads. stale says the readout was off at the update, so lich had
// stopped counting and a row from before it starts there too; with the readout
// on such a row was up to date, and what its first count adds is new.
type historyMark struct{ set, stale bool }

func historyMarkOf(db rowQuerier, conversation string) (historyMark, error) {
	m := historyMark{set: true}
	err := db.QueryRow(`SELECT stale FROM usage_untracked WHERE conversation = ?`, conversation).Scan(&m.stale)
	if errors.Is(err, sql.ErrNoRows) {
		return historyMark{}, nil
	}
	return m, err
}

// HistoryCounted takes a conversation's mark off once a count has been through
// all of it: a transcript that shows up later is new spend.
func (s *Service) HistoryCounted(conversation string) error {
	if _, err := s.db.Exec(`DELETE FROM usage_untracked WHERE conversation = ?`, conversation); err != nil {
		return fmt.Errorf("end the first count of %q: %w", conversation, err)
	}
	return nil
}

// RecountPriced ends a conversation's recount once a count has put a cost on
// all of it: its growth is new spend from then on, and only its provider's next
// report can still hold what was filed before.
func (s *Service) RecountPriced(sessionID, conversation string) error {
	if _, err := s.db.Exec(
		`UPDATE usage_recount SET closed = 1 WHERE session_id = ? AND conversation = ? AND closed = 0`,
		sessionID, conversation,
	); err != nil {
		return fmt.Errorf("end the recount of %q: %w", conversation, err)
	}
	return nil
}

// HistoryUnpriced reports whether a transcript's history was counted with no
// price. The save that prices it files no cost but what its owed tokens come to
// (fileSave), so its reader counts what is new without prices first.
func (s *Service) HistoryUnpriced(sessionID, transcriptID string) bool {
	var pending bool
	err := s.db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM usage_owed WHERE session_id = ? AND transcript_id = ? AND day = ?)`,
		sessionID, transcriptID, historyDay,
	).Scan(&pending)
	return err == nil && pending
}

// CountedBeforeTokens reports whether a conversation ran before the ledger and
// its rows do not hold all its tokens, so what a fork of it copies has to be
// read off its transcript (SaveForkHistoryOffset).
func (s *Service) CountedBeforeTokens(conversation string) (bool, error) {
	mark, err := historyMarkOf(s.db, conversation)
	marked := mark.set
	if err == nil && !marked {
		err = s.db.QueryRow(
			`SELECT EXISTS (SELECT 1 FROM session_costs WHERE transcript_id = ? AND tokens_untracked = 1)`, conversation,
		).Scan(&marked)
	}
	if err != nil {
		return false, fmt.Errorf("read the history mark of %q: %w", conversation, err)
	}
	return marked, nil
}

// coverRows keeps the tokens of each row a reported figure is about to replace,
// so the count that reads its transcript again after a restart files only what
// it gained (countedBefore). A conversation with no row of its own had none
// counted: the row the report writes shows its sub-agents'.
func coverRows(tx *sql.Tx, sessionID, conversation string) error {
	if _, err := tx.Exec(
		`INSERT OR REPLACE INTO usage_covered (session_id, transcript_id, input_tokens, output_tokens,
		     cache_read_tokens, cache_write_tokens, untracked)
		 SELECT session_id, transcript_id, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, tokens_untracked
		   FROM session_costs
		  WHERE session_id = ? AND reported = 0 AND (transcript_id = ? OR substr(transcript_id, 1, ?) = ?)`,
		sessionID, conversation, len(conversation)+1, conversation+"/",
	); err != nil {
		return fmt.Errorf("cover the cost rows of %q: %w", conversation, err)
	}
	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO usage_covered (session_id, transcript_id, untracked)
		 SELECT ?, ?, 0 WHERE NOT EXISTS (SELECT 1 FROM session_costs WHERE session_id = ? AND transcript_id = ?)`,
		sessionID, conversation, sessionID, conversation,
	); err != nil {
		return fmt.Errorf("cover the cost row of %q: %w", conversation, err)
	}
	return nil
}

// countedBefore is the row a count of one transcript goes on from. Where a
// reported figure took its place, that is what it had counted until then
// (coverRows), which the count takes back.
func countedBefore(tx *sql.Tx, sessionID, transcriptID string) (Ledger, error) {
	l, err := costLedger(tx, sessionID, transcriptID)
	if err != nil {
		return l, err
	}
	var covered Ledger
	err = tx.QueryRow(
		`DELETE FROM usage_covered WHERE session_id = ? AND transcript_id = ?
		 RETURNING input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, untracked`,
		sessionID, transcriptID,
	).Scan(&covered.Tokens.Input, &covered.Tokens.Output, &covered.Tokens.CacheRead, &covered.Tokens.CacheWrite, &covered.untracked)
	if errors.Is(err, sql.ErrNoRows) {
		return l, nil
	}
	if err != nil {
		return l, fmt.Errorf("read the covered usage of %q: %w", transcriptID, err)
	}
	l.Tokens, l.untracked, l.history = covered.Tokens, covered.untracked, false
	return l, nil
}

// recount is the cost a conversation has filed beyond what its rows add up to. A
// figure its provider reported replaces the rows of its transcripts
// (ReplaceConversationCost); when lich restarts before the next report they are
// counted again, one by one, and this is what that count bills a second time.
// What is left once it ends is what the report holds and no transcript records,
// which the next report bills again.
type recount struct {
	cost float64
	// kept is the reported figure the conversation's row still shows after a
	// count with no prices, which that count has not billed.
	kept float64
	// closed is a recount that put a cost on the whole conversation
	// (RecountPriced): its transcripts' growth is new.
	closed bool
}

func readRecount(tx *sql.Tx, sessionID, conversation string) (recount, error) {
	var r recount
	err := tx.QueryRow(
		`SELECT cost_usd, kept_usd, closed FROM usage_recount WHERE session_id = ? AND conversation = ?`,
		sessionID, conversation,
	).Scan(&r.cost, &r.kept, &r.closed)
	if errors.Is(err, sql.ErrNoRows) {
		return recount{}, nil
	}
	if err != nil {
		return recount{}, fmt.Errorf("read the recount of %q: %w", conversation, err)
	}
	return r, nil
}

// save keeps the recount, or drops one that holds nothing.
func (r recount) save(tx *sql.Tx, sessionID, conversation string) error {
	var err error
	if r.cost == 0 && r.kept == 0 {
		_, err = tx.Exec(`DELETE FROM usage_recount WHERE session_id = ? AND conversation = ?`, sessionID, conversation)
	} else {
		_, err = tx.Exec(
			`INSERT OR REPLACE INTO usage_recount (session_id, conversation, cost_usd, kept_usd, closed) VALUES (?, ?, ?, ?, ?)`,
			sessionID, conversation, r.cost, r.kept, r.closed,
		)
	}
	if err != nil {
		return fmt.Errorf("save the recount of %q: %w", conversation, err)
	}
	return nil
}

// billed is how much of the cost a transcript's row shows its counts have
// billed. A reported row has billed none of it: all it filed goes to the
// recount. A count with no prices leaves the row showing that figure, and the
// first one with them finds it still there.
func (r *recount) billed(transcriptID string, row Ledger, unpriced bool) float64 {
	if transcriptID != conversationOf(transcriptID) {
		return row.CostUSD
	}
	if row.Reported {
		r.cost += row.CostUSD
		r.kept = row.CostUSD
		r.closed = false
	}
	if unpriced {
		return row.CostUSD
	}
	return r.unkeep(row.CostUSD)
}

// unkeep takes the figure no count has billed off a cost that shows it, for
// the save that replaces it.
func (r *recount) unkeep(cost float64) float64 {
	cost -= r.kept
	r.kept = 0
	return cost
}

// scanned is what a transcript's count adds that was not filed before.
func (r *recount) scanned(cost float64) float64 {
	if r.closed {
		return cost
	}
	return r.reported(max(cost, 0))
}

// reported is what a reported figure adds that was not filed before. One below
// what was filed leaves the difference, which the next recount bills again.
func (r *recount) reported(cost float64) float64 {
	taken := min(r.cost, cost)
	r.cost -= taken
	return cost - taken
}
