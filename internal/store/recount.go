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

func isHistory(db rowQuerier, conversation string) (bool, error) {
	var marked bool
	err := db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM usage_untracked WHERE conversation = ?)`, conversation,
	).Scan(&marked)
	return marked, err
}

// HistoryCounted ends a conversation's count: every row it had to give has been
// saved, so one that shows up later is new spend. priced says the count put a
// cost on all of it, after which its growth is new spend too, and only its
// provider's next report can still hold what was filed before (recount).
func (s *Service) HistoryCounted(sessionID, conversation string, priced bool) error {
	_, err := s.db.Exec(`DELETE FROM usage_untracked WHERE conversation = ?`, conversation)
	if err == nil && priced {
		_, err = s.db.Exec(
			`UPDATE usage_recount SET closed = 1 WHERE session_id = ? AND conversation = ? AND closed = 0`,
			sessionID, conversation,
		)
	}
	if err != nil {
		return fmt.Errorf("end the first count of %q: %w", conversation, err)
	}
	return nil
}

// HistoryUnpriced reports whether a conversation's history was counted with no
// price. The save that prices it files no cost but what its owed tokens come to
// (settleOwed), so its reader counts what is new without prices first.
func (s *Service) HistoryUnpriced(sessionID, conversation string) bool {
	var pending bool
	err := s.db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM usage_owed WHERE session_id = ? AND day = ?
		   AND (transcript_id = ? OR substr(transcript_id, 1, ?) IN (?, ?)))`,
		sessionID, historyDay, conversation, len(conversation)+1, conversation+"/", conversation+"#",
	).Scan(&pending)
	return err == nil && pending
}

// CountedBeforeTokens reports whether a conversation ran before the ledger and
// its rows do not hold all its tokens, so what a fork of it copies has to be
// read off its transcript (SaveForkHistoryOffset).
func (s *Service) CountedBeforeTokens(conversation string) (bool, error) {
	marked, err := isHistory(s.db, conversation)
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

// recount is what a conversation has filed beyond what its rows add up to. A
// figure its provider reported replaces the rows of its transcripts
// (ReplaceConversationCost); when lich restarts before the next report they are
// counted again, one by one, and this is what that count bills a second time.
// What is left once it ends is what the report holds and no transcript records,
// which the next report bills again.
type recount struct {
	cost float64
	// kept is the reported figure the conversation's row still shows after a
	// count with no prices, which that count has not billed.
	kept   float64
	tokens Tokens
	// closed is a recount that went through the whole conversation
	// (HistoryCounted): its transcripts' growth is new.
	closed bool
}

func readRecount(tx *sql.Tx, sessionID, conversation string) (recount, error) {
	var r recount
	err := tx.QueryRow(
		`SELECT cost_usd, kept_usd, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, closed
		   FROM usage_recount WHERE session_id = ? AND conversation = ?`, sessionID, conversation,
	).Scan(&r.cost, &r.kept, &r.tokens.Input, &r.tokens.Output, &r.tokens.CacheRead, &r.tokens.CacheWrite, &r.closed)
	if errors.Is(err, sql.ErrNoRows) {
		return recount{}, nil
	}
	if err != nil {
		return recount{}, fmt.Errorf("read the recount of %q: %w", conversation, err)
	}
	return r, nil
}

func (r recount) save(tx *sql.Tx, sessionID, conversation string) error {
	_, err := tx.Exec(
		`INSERT INTO usage_recount (session_id, conversation, cost_usd, kept_usd, input_tokens, output_tokens,
		     cache_read_tokens, cache_write_tokens, closed)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, conversation) DO UPDATE SET
		     cost_usd = excluded.cost_usd, kept_usd = excluded.kept_usd,
		     input_tokens = excluded.input_tokens, output_tokens = excluded.output_tokens,
		     cache_read_tokens = excluded.cache_read_tokens, cache_write_tokens = excluded.cache_write_tokens,
		     closed = excluded.closed`,
		sessionID, conversation, r.cost, r.kept,
		r.tokens.Input, r.tokens.Output, r.tokens.CacheRead, r.tokens.CacheWrite, r.closed,
	)
	if err != nil {
		return fmt.Errorf("save the recount of %q: %w", conversation, err)
	}
	return nil
}

// open starts a recount over a reported row: all it filed is billed again from
// nothing.
func (r *recount) open(reported Ledger) {
	r.cost += reported.CostUSD
	r.kept = reported.CostUSD
	r.tokens = r.tokens.Plus(reported.Tokens)
	r.closed = false
}

func (r *recount) takeCost(delta float64) float64 { return takeLeft(&r.cost, delta) }

func (r *recount) takeTokens(d Tokens) Tokens {
	return Tokens{
		takeLeft(&r.tokens.Input, d.Input), takeLeft(&r.tokens.Output, d.Output),
		takeLeft(&r.tokens.CacheRead, d.CacheRead), takeLeft(&r.tokens.CacheWrite, d.CacheWrite),
	}
}

// takeLeft takes what is left off a delta that grew, and returns the rest.
func takeLeft[N int64 | float64](left *N, delta N) N {
	if delta <= 0 {
		return delta
	}
	taken := min(*left, delta)
	*left -= taken
	return delta - taken
}
