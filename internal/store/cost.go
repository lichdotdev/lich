package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// CostLedger returns how far a session's cost accounting has read into one of
// its provider transcripts: the byte offset counted up to, the message id the
// last counted line belonged to, and what that stretch cost in USD and tokens.
//
// A session accumulates one ledger per transcript it has run through — `/clear`
// starts a new conversation, and its transcript gets its own row while the old
// one keeps what it already counted. A pair nothing has been counted for yet
// reads as the zero Ledger, the correct starting point, so a missing row is
// not an error. Unpriced marks a row read without prices (SaveCostLedger), and
// Reported one holding a cost its provider reported (ReplaceConversationCost),
// which no transcript read can resume.
func (s *Service) CostLedger(sessionID, transcriptID string) (Ledger, error) {
	l, err := costLedger(s.db, sessionID, transcriptID)
	if err != nil {
		return Ledger{}, fmt.Errorf("read cost ledger for %q: %w", sessionID, err)
	}
	return l, nil
}

func costLedger(db rowQuerier, sessionID, transcriptID string) (Ledger, error) {
	var (
		l      Ledger
		priced bool
	)
	err := db.QueryRow(
		`SELECT byte_offset, last_message_id, cost_usd,
		        input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, priced,
		        reported, tokens_untracked
		   FROM session_costs WHERE session_id = ? AND transcript_id = ?`,
		sessionID, transcriptID,
	).Scan(&l.Offset, &l.LastMessage, &l.CostUSD,
		&l.Tokens.Input, &l.Tokens.Output, &l.Tokens.CacheRead, &l.Tokens.CacheWrite, &priced,
		&l.Reported, &l.untracked)
	if errors.Is(err, sql.ErrNoRows) {
		marked, err := isHistory(db, conversationOf(transcriptID))
		return Ledger{untracked: marked, history: marked}, err
	}
	l.Unpriced = !priced
	return l, err
}

// SaveCostLedger records the position and running totals of one transcript's
// accounting, resumed from where the row stood, stamped with the moment it was
// written, and files what it adds to the last save in the daily usage ledger
// under l's provider and model. A row that is the first of a conversation from
// before the ledger (HistoryCounted) starts at what it holds and files none of
// it, and one its provider had reported files only what was not filed already
// (recount).
// An unpriced l (read with the cost readout off) leaves the row the cost it
// had and marks it, so the cost of what it read is counted once the readout is
// on and the transcript is read again.
// The SELECT ... WHERE EXISTS writes nothing for a session whose row is already
// gone (closed while its last turn was still being counted) instead of letting
// the foreign key raise: that is a race, not a failure, and it is the same
// silent miss SetProviderSession takes.
func (s *Service) SaveCostLedger(sessionID, transcriptID string, l Ledger) error {
	return s.saveLedger(sessionID, transcriptID, l, resumedCount)
}

// ResetCostLedger is SaveCostLedger for a count taken from the top of the
// transcript: a whole running total (Codex, oh-my-pi, opencode, Crush), or a
// Claude Code transcript read again. On a row counted before the ledger had
// tokens, that first count is where the tokens start rather than what they add.
func (s *Service) ResetCostLedger(sessionID, transcriptID string, l Ledger) error {
	return s.saveLedger(sessionID, transcriptID, l, countFromTop)
}

// tokensSince says what a save's tokens are counted from, and whether the row
// still lacks the tokens counted before the ledger had any.
type tokensSince func(before, l Ledger) (from Tokens, untracked bool)

func resumedCount(before, _ Ledger) (Tokens, bool) { return before.Tokens, before.untracked }

// countFromTop starts a row over at the count it is handed when the row lacks
// the tokens counted before the ledger, or when the count came out below the
// row's: a file replaced under the same name, which starts the row anew rather
// than taking back what was filed.
func countFromTop(before, l Ledger) (Tokens, bool) {
	if before.untracked || l.Tokens.shrank(before.Tokens) {
		return l.Tokens, false
	}
	return before.Tokens, false
}

func (s *Service) saveLedger(sessionID, transcriptID string, l Ledger, since tokensSince) error {
	gates := s.usageGates()
	err := s.tx(func(tx *sql.Tx) error {
		before, err := costLedger(tx, sessionID, transcriptID)
		if err != nil {
			return err
		}
		conversation := conversationOf(transcriptID)
		filed, err := readRecount(tx, sessionID, conversation)
		if err != nil {
			return err
		}
		left := filed
		if before.Reported {
			if before, err = recountReported(tx, conversation, before, &left); err != nil {
				return err
			}
		}
		cost, spent := l.CostUSD, l.CostUSD-before.CostUSD
		if transcriptID == conversation {
			spent += left.kept
		}
		if l.Unpriced {
			cost, spent = before.CostUSD, 0
		} else if transcriptID == conversation {
			left.kept = 0
		}
		from, untracked := since(before, l)
		if err := upsertCounted(tx, sessionID, transcriptID, l, cost, untracked); err != nil {
			return err
		}
		d := usageDelta{
			provider: l.Provider, model: l.Model, cost: spent, tokens: l.Tokens.minus(from), history: before.history,
		}.floored()
		if !left.closed {
			d.tokens = left.takeTokens(d.tokens)
		}
		d, err = settleOwed(tx, sessionID, d, gates, l, `transcript_id = ?`, transcriptID)
		if err != nil {
			return err
		}
		if !left.closed {
			d.cost = left.takeCost(d.cost)
		}
		return fileSpend(tx, sessionID, conversation, gates.apply(d), filed, left)
	})
	if err != nil {
		return fmt.Errorf("save cost ledger for %q: %w", sessionID, err)
	}
	return nil
}

// upsertCounted writes a count over its transcript's row, showing cost.
func upsertCounted(tx *sql.Tx, sessionID, transcriptID string, l Ledger, cost float64, untracked bool) error {
	_, err := tx.Exec(
		`INSERT INTO session_costs
		     (session_id, transcript_id, byte_offset, last_message_id, cost_usd, updated_at,
		      input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, priced, tokens_untracked)
		 SELECT ?, ?, ?, ?, ?, CAST(strftime('%s', 'now') AS INTEGER), ?, ?, ?, ?, ?, ?
		 WHERE EXISTS (SELECT 1 FROM sessions WHERE id = ?)
		 ON CONFLICT(session_id, transcript_id) DO UPDATE SET
		     byte_offset = excluded.byte_offset,
		     last_message_id = excluded.last_message_id,
		     cost_usd = excluded.cost_usd,
		     updated_at = excluded.updated_at,
		     input_tokens = excluded.input_tokens,
		     output_tokens = excluded.output_tokens,
		     cache_read_tokens = excluded.cache_read_tokens,
		     cache_write_tokens = excluded.cache_write_tokens,
		     priced = excluded.priced,
		     tokens_untracked = excluded.tokens_untracked,
		     reported = 0`,
		sessionID, transcriptID, l.Offset, l.LastMessage, cost,
		l.Tokens.Input, l.Tokens.Output, l.Tokens.CacheRead, l.Tokens.CacheWrite, !l.Unpriced, untracked,
		sessionID,
	)
	return err
}

// recountReported opens a recount over a reported row and returns the row as
// the count finds it, with no tokens. One from before the ledger has its
// conversation marked again: the sub-agents' rows that report dropped come back
// without knowing their tokens are from before.
func recountReported(tx *sql.Tx, conversation string, reported Ledger, left *recount) (Ledger, error) {
	left.open(reported)
	reported.Tokens = Tokens{}
	if !reported.untracked {
		return reported, nil
	}
	_, err := tx.Exec(`INSERT OR IGNORE INTO usage_untracked VALUES (?)`, conversation)
	return reported, err
}

// fileSpend files a settled delta and what the save took off its
// conversation's recount, from before to left. What history cost is not filed:
// it is taken off the recount, which a reported figure filed it into, and
// dropped.
func fileSpend(tx *sql.Tx, sessionID, conversation string, d usageDelta, before, left recount) error {
	if d.history {
		d.cost = 0
	}
	if left != before {
		if err := left.save(tx, sessionID, conversation); err != nil {
			return err
		}
	}
	return addUsage(tx, sessionID, d)
}

// ReplaceConversationCost records l.CostUSD as the whole of what one
// conversation has cost, for a provider that reported the figure itself: its
// row is written with no offset to resume from, and the rows of its sub-agents'
// transcripts (keyed by the conversation id, a slash and the file) are dropped,
// since the reported figure already counts them. The row keeps the tokens those
// rows had counted, since a report carries none. It is marked reported, which
// puts the session on that rung in CostTotals. Like SaveCostLedger it writes
// nothing for a session whose row is already gone, and files the change in cost
// in the daily usage ledger.
func (s *Service) ReplaceConversationCost(sessionID, conversationID string, l Ledger) error {
	gates := s.usageGates()
	err := s.tx(func(tx *sql.Tx) error {
		before, err := conversationLedger(tx, sessionID, conversationID)
		if err != nil {
			return err
		}
		filed, err := readRecount(tx, sessionID, conversationID)
		if err != nil {
			return err
		}
		left := filed
		left.kept = 0
		if _, err := tx.Exec(
			`DELETE FROM session_costs WHERE session_id = ? AND substr(transcript_id, 1, ?) = ?`,
			sessionID, len(conversationID)+1, conversationID+"/",
		); err != nil {
			return fmt.Errorf("drop sub-agent cost rows: %w", err)
		}
		if err := upsertReported(tx, sessionID, conversationID, l.CostUSD, before); err != nil {
			return err
		}
		d := usageDelta{provider: l.Provider, model: l.Model, cost: l.CostUSD - (before.CostUSD - filed.kept), history: before.history}.floored()
		d, err = settleOwed(tx, sessionID, d, gates, l,
			`(transcript_id = ? OR substr(transcript_id, 1, ?) = ?)`,
			conversationID, len(conversationID)+1, conversationID+"/")
		if err != nil {
			return err
		}
		d.cost = left.takeCost(d.cost)
		return fileSpend(tx, sessionID, conversationID, gates.apply(d), filed, left)
	})
	if err != nil {
		return fmt.Errorf("replace conversation cost for %q: %w", sessionID, err)
	}
	return nil
}

// upsertReported writes the conversation's reported cost over its row, carrying
// the tokens its scans had counted (before).
func upsertReported(tx *sql.Tx, sessionID, conversationID string, cost float64, before Ledger) error {
	_, err := tx.Exec(
		`INSERT INTO session_costs
		     (session_id, transcript_id, byte_offset, last_message_id, cost_usd, updated_at, reported,
		      input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, tokens_untracked)
		 SELECT ?, ?, 0, '', ?, CAST(strftime('%s', 'now') AS INTEGER), 1, ?, ?, ?, ?, ?
		 WHERE EXISTS (SELECT 1 FROM sessions WHERE id = ?)
		 ON CONFLICT(session_id, transcript_id) DO UPDATE SET
		     byte_offset = 0,
		     last_message_id = '',
		     cost_usd = excluded.cost_usd,
		     reported = 1,
		     input_tokens = excluded.input_tokens,
		     output_tokens = excluded.output_tokens,
		     cache_read_tokens = excluded.cache_read_tokens,
		     cache_write_tokens = excluded.cache_write_tokens,
		     tokens_untracked = excluded.tokens_untracked,
		     priced = 1,
		     updated_at = CASE WHEN session_costs.cost_usd = excluded.cost_usd
		                       THEN session_costs.updated_at ELSE excluded.updated_at END`,
		sessionID, conversationID, cost,
		before.Tokens.Input, before.Tokens.Output, before.Tokens.CacheRead, before.Tokens.CacheWrite,
		before.untracked, sessionID,
	)
	return err
}

// conversationLedger sums a conversation's rows, its sub-agents' included.
func conversationLedger(tx *sql.Tx, sessionID, conversationID string) (Ledger, error) {
	var (
		l    Ledger
		rows int
	)
	err := tx.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(cost_usd), 0), COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
		        COALESCE(SUM(cache_read_tokens), 0), COALESCE(SUM(cache_write_tokens), 0),
		        COALESCE(MAX(tokens_untracked), 0)
		   FROM session_costs
		  WHERE session_id = ? AND (transcript_id = ? OR substr(transcript_id, 1, ?) = ?)`,
		sessionID, conversationID, len(conversationID)+1, conversationID+"/",
	).Scan(&rows, &l.CostUSD, &l.Tokens.Input, &l.Tokens.Output, &l.Tokens.CacheRead, &l.Tokens.CacheWrite, &l.untracked)
	if err != nil || rows > 0 {
		return l, err
	}
	l.history, err = isHistory(tx, conversationID)
	l.untracked = l.history
	return l, err
}

// CountedElsewhere reports whether a provider response was already billed into
// a session by one of its transcripts other than transcriptID. A response its
// own transcript billed is not elsewhere: a ledger rebuilt from zero counts its
// own responses again.
func (s *Service) CountedElsewhere(sessionID, transcriptID, responseID string) (bool, error) {
	var counted bool
	err := s.db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM session_cost_responses
		                 WHERE session_id = ? AND response_id = ? AND transcript_id <> ?)`,
		sessionID, responseID, transcriptID,
	).Scan(&counted)
	if err != nil {
		return false, fmt.Errorf("read billed response for %q: %w", sessionID, err)
	}
	return counted, nil
}

// SaveCostResponses records the provider responses one transcript's scan
// billed. A response already on record keeps the transcript that billed it
// first. Like SaveCostLedger it writes nothing for a session whose row is
// already gone.
func (s *Service) SaveCostResponses(sessionID, transcriptID string, responseIDs []string) error {
	if len(responseIDs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("save billed responses for %q: %w", sessionID, err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, responseID := range responseIDs {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO session_cost_responses (session_id, response_id, transcript_id)
			 SELECT ?, ?, ? WHERE EXISTS (SELECT 1 FROM sessions WHERE id = ?)`,
			sessionID, responseID, transcriptID, sessionID,
		); err != nil {
			return fmt.Errorf("save billed responses for %q: %w", sessionID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save billed responses for %q: %w", sessionID, err)
	}
	return nil
}

// costRow is one session_costs row, carried across the delete/reinsert a
// parked session's resume performs (see ReopenWorktreeSession).
type costRow struct {
	transcriptID string
	offset       int64
	lastMessage  string
	cost         float64
	// When the row was last counted. Carried rather than re-stamped: a resume
	// moves old spend onto a new session id, and re-dating it would move that
	// money into today's window.
	updatedAt int64
	reported  bool
	tokens    Tokens
	priced    bool
	untracked bool
}

// costLedgers reads every ledger a session holds.
func costLedgers(tx *sql.Tx, sessionID string) ([]costRow, error) {
	rows, err := tx.Query(
		`SELECT transcript_id, byte_offset, last_message_id, cost_usd, updated_at, reported,
		        input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, priced, tokens_untracked
		   FROM session_costs WHERE session_id = ?`, sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("read cost ledgers for %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()

	var ledgers []costRow
	for rows.Next() {
		var row costRow
		if err := rows.Scan(
			&row.transcriptID, &row.offset, &row.lastMessage, &row.cost, &row.updatedAt, &row.reported,
			&row.tokens.Input, &row.tokens.Output, &row.tokens.CacheRead, &row.tokens.CacheWrite, &row.priced, &row.untracked,
		); err != nil {
			return nil, fmt.Errorf("scan cost ledger for %q: %w", sessionID, err)
		}
		ledgers = append(ledgers, row)
	}
	return ledgers, rows.Err()
}

// restoreCostLedgers re-keys ledgers onto a session id.
func restoreCostLedgers(tx *sql.Tx, sessionID string, ledgers []costRow) error {
	for _, row := range ledgers {
		if _, err := tx.Exec(
			`INSERT INTO session_costs
			     (session_id, transcript_id, byte_offset, last_message_id, cost_usd, updated_at, reported,
			      input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, priced, tokens_untracked)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sessionID, row.transcriptID, row.offset, row.lastMessage, row.cost, row.updatedAt, row.reported,
			row.tokens.Input, row.tokens.Output, row.tokens.CacheRead, row.tokens.CacheWrite, row.priced, row.untracked,
		); err != nil {
			return fmt.Errorf("restore cost ledger for %q: %w", sessionID, err)
		}
	}
	return nil
}

// billedResponse is one session_cost_responses row, carried across a resume
// with the ledgers it backs.
type billedResponse struct {
	responseID   string
	transcriptID string
}

// costResponses reads every response a session has billed.
func costResponses(tx *sql.Tx, sessionID string) ([]billedResponse, error) {
	rows, err := tx.Query(
		`SELECT response_id, transcript_id FROM session_cost_responses WHERE session_id = ?`, sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("read billed responses for %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()

	var billed []billedResponse
	for rows.Next() {
		var row billedResponse
		if err := rows.Scan(&row.responseID, &row.transcriptID); err != nil {
			return nil, fmt.Errorf("scan billed response for %q: %w", sessionID, err)
		}
		billed = append(billed, row)
	}
	return billed, rows.Err()
}

// restoreCostResponses re-keys billed responses onto a session id.
func restoreCostResponses(tx *sql.Tx, sessionID string, billed []billedResponse) error {
	for _, row := range billed {
		if _, err := tx.Exec(
			`INSERT INTO session_cost_responses (session_id, response_id, transcript_id) VALUES (?, ?, ?)`,
			sessionID, row.responseID, row.transcriptID,
		); err != nil {
			return fmt.Errorf("restore billed response for %q: %w", sessionID, err)
		}
	}
	return nil
}

// SaveForkCostOffset records, on a session just forked from the conversation
// forkedFrom, what lich had counted that conversation to cost at this moment —
// which is the stretch the fork's own transcript carries a copy of and the
// ledger is about to count a second time. SessionCost and CostTotals take it
// back off, so the pair adds up to what was actually spent.
//
// The offset is a snapshot in dollars, not in tokens, because the ledger it is
// read out of is one: a counted stretch is never re-priced (scanTranscriptCost
// resumes past it), so the parent's own figure does not move when a price
// refresh lands either, and a token offset re-priced later would drift away from
// the number the parent still shows.
//
// It is the raw ledger row rather than the parent's readout, which is what makes
// a fork of a fork right: the parent's row holds the gross cost of its own
// transcript, history included, and that whole stretch is what the copy repeats.
// A conversation lich has counted nothing for offsets nothing.
//
// The daily usage ledger takes the same stretch, tokens included, off what the
// fork's own counts file (usage_fork_pending), so the copy its first count
// bills again nets out there, and a fork that never counts files nothing.
//
// A Codex conversation keeps a row per model past its first, keyed by its id,
// a "#" and the model (terminal.codexModelRow), and they are inherited too.
//
// A parent counted with the cost readout off holds no cost for its history
// (an unpriced row keeps a stale one), so its tokens are held for the reader to
// price (ForkHistoryTokens) and the fork's cost is not netted until it does.
//
// It is taken once per fork: a spawn that runs again for the same session (a
// respawn) finds its stretch already recorded and changes nothing, so the
// offset stays what was true at the fork.
func (s *Service) SaveForkCostOffset(sessionID, forkedFrom string) error {
	return s.saveForkOffset(sessionID, forkedFrom, nil)
}

// SaveForkHistoryOffset is SaveForkCostOffset for a conversation that ran
// before the ledger (CountedBeforeTokens), whose rows do not hold what the fork
// copies: read is its transcript counted from the top. Its cost is the larger
// of the two: a row may lack a model the read priced, and the read what only a
// reported figure holds.
func (s *Service) SaveForkHistoryOffset(sessionID, forkedFrom string, read Ledger) error {
	return s.saveForkOffset(sessionID, forkedFrom, &read)
}

func (s *Service) saveForkOffset(sessionID, forkedFrom string, read *Ledger) error {
	err := s.tx(func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRow(
			`SELECT EXISTS (SELECT 1 FROM usage_fork_pending WHERE session_id = ?)`, sessionID,
		).Scan(&taken); err != nil || taken {
			return err
		}
		var (
			inherited Ledger
			costKnown bool
			rows      int
		)
		if err := tx.QueryRow(
			`SELECT COALESCE(SUM(cost_usd), 0), COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
			        COALESCE(SUM(cache_read_tokens), 0), COALESCE(SUM(cache_write_tokens), 0),
			        COALESCE(MIN(priced), 1), COUNT(*)
			   FROM session_costs
			  WHERE transcript_id = ? OR substr(transcript_id, 1, ?) = ?`,
			forkedFrom, len(forkedFrom)+1, forkedFrom+"#",
		).Scan(&inherited.CostUSD, &inherited.Tokens.Input, &inherited.Tokens.Output,
			&inherited.Tokens.CacheRead, &inherited.Tokens.CacheWrite, &costKnown, &rows); err != nil {
			return err
		}
		if read != nil {
			inherited.Tokens = read.Tokens
			if read.Unpriced {
				costKnown = costKnown && rows > 0
			} else {
				inherited.CostUSD, costKnown = max(inherited.CostUSD, read.CostUSD), true
			}
		}
		if _, err := tx.Exec(
			`UPDATE sessions SET fork_cost_offset = ? WHERE id = ?`, inherited.CostUSD, sessionID,
		); err != nil {
			return err
		}
		return holdForkStretch(tx, sessionID, inherited, costKnown)
	})
	if err != nil {
		return fmt.Errorf("save fork cost offset for %q: %w", sessionID, err)
	}
	return nil
}

// SessionCost is what a session has cost so far: the sum of every transcript it
// has run through, less what a fork inherited from the conversation it was
// branched from (SaveForkCostOffset). Zero for a session that has counted
// nothing yet — whether that zero is worth showing is the caller's call, since
// an unpriced model must read as "no number", never as free.
//
// The subtraction is floored at zero: a fork whose ledger has not caught up with
// its inherited history yet would otherwise report money back.
func (s *Service) SessionCost(sessionID string) (float64, error) {
	var cost, offset sql.NullFloat64
	err := s.db.QueryRow(
		`SELECT (SELECT SUM(cost_usd) FROM session_costs WHERE session_id = ?),
		        (SELECT fork_cost_offset FROM sessions WHERE id = ?)`,
		sessionID, sessionID,
	).Scan(&cost, &offset)
	if err != nil {
		return 0, fmt.Errorf("read session cost for %q: %w", sessionID, err)
	}
	return max(0, cost.Float64-offset.Float64), nil
}

// CostSourceMixed labels a total whose money came off both rungs — some of it
// priced here, some of it reported by the provider that spent it. It is a fact
// of the sum rather than of any provider, which is why it is not one of
// providers.CostSource's answers.
const CostSourceMixed = "mixed"

type CostTotal = api.CostTotal

type CostReport = api.CostReport

// projectRow accumulates one project's groups while the query is walked. The
// two tallies are session counts per rung, kept out of CostTotal because the
// report publishes them summed once rather than per row.
type projectRow struct {
	CostTotal
	priced   int
	reported int
}

// count folds one (project, kind, reported) group in. Only counted sessions
// land on a rung: an unpriced one carries no money to attribute to anybody's
// arithmetic. A session holding a figure its provider reported is on the
// reported rung whatever its kind's rung is (ReplaceConversationCost).
func (r *projectRow) count(kind string, reported bool, sessions, unpriced int, cost float64) {
	r.Sessions += sessions
	r.Unpriced += unpriced
	r.CostUSD += cost
	source := providers.CostSourceOf(kind)
	if reported {
		source = providers.CostSourceReported
	}
	switch source {
	case providers.CostSourcePriced:
		r.priced += sessions - unpriced
	case providers.CostSourceReported:
		r.reported += sessions - unpriced
	}
}

// costSource labels a unit's money by the rungs that reached it. See CostTotal
// for what each answer means, empty included.
func costSource(priced, reported int) string {
	switch {
	case priced > 0 && reported > 0:
		return CostSourceMixed
	case priced > 0:
		return string(providers.CostSourcePriced)
	case reported > 0:
		return string(providers.CostSourceReported)
	}
	return string(providers.CostSourceNone)
}

type CostTotalsOptions = api.CostTotalsOptions

// CostTotals sums the ledger by project. project narrows it to one by name,
// case-insensitively; provider to one session kind; either empty means all of
// them. since, in unix seconds, keeps only the sessions active on or after it,
// and 0 keeps every session lich still remembers.
//
// A session's activity is its last counted turn, because that is the only date
// the ledger carries — the row is a running total with no per-turn history
// behind it. So a window selects *sessions active in it*, counted whole, rather
// than slicing each session's money by day: a session that ran through the
// boundary brings all of its cost with it. A session with nothing counted is
// dated by when it was parked, or by now while it is open, so an unpriced
// session that is still running is unpriced in every window ending today.
//
// Only sessions lich still holds a row for are in reach at all: a deleted
// session took its ledger with it (ON DELETE CASCADE) and is in no total,
// neither counted nor excluded.
func (s *Service) CostTotals(_ context.Context, opts CostTotalsOptions) (CostReport, error) {
	project, provider, since := opts.Project, opts.Provider, opts.Since
	// Read before the rows are open: the store holds a single connection, and a
	// second query while one is being walked waits on a connection its own
	// caller is holding.
	report := CostReport{Projects: []CostTotal{}, Readout: s.CostReadout()}
	rows, err := s.costRows(project, provider, since)
	if err != nil {
		return CostReport{}, err
	}
	for _, row := range rows {
		row.Source = costSource(row.priced, row.reported)
		report.Projects = append(report.Projects, row.CostTotal)
		report.Sessions += row.Sessions
		report.Unpriced += row.Unpriced
		report.CostUSD += row.CostUSD
		report.Priced += row.priced
		report.Reported += row.reported
	}
	report.Source = costSource(report.Priced, report.Reported)
	// The expensive project reads first. A stable sort over rows the query
	// ordered by name keeps the name as the tiebreak between equal spends.
	sort.SliceStable(report.Projects, func(i, j int) bool {
		return report.Projects[i].CostUSD > report.Projects[j].CostUSD
	})
	// A name that matched nothing is refused rather than answered with a zero:
	// this is money, and a typo that reads as "that project cost nothing" is
	// worse than no answer at all.
	if project != "" && len(report.Projects) == 0 {
		return CostReport{}, fmt.Errorf("no sessions in a project named %q", project)
	}
	return report, nil
}

// costRows reads the ledger grouped by project, session kind and whether the
// session holds a reported figure, folded into one row per project. Whose
// arithmetic a session's dollars are is a fact of the provider that spent them
// (providers.CostSourceOf), except for a session whose ledger carries a figure
// its provider reported itself, which the ledger marks (ReplaceConversationCost).
//
// A forked session's money is netted the same way the live readout nets it
// (SessionCost), per session and floored at zero — MAX over a NULL cost is NULL,
// so a session with nothing counted stays uncounted rather than becoming a zero
// the sum would swallow.
func (s *Service) costRows(project, provider string, since int64) ([]*projectRow, error) {
	rows, err := s.db.Query(
		`SELECT p.name,
		        s.kind,
		        COALESCE(c.reported, 0),
		        COUNT(*),
		        SUM(CASE WHEN c.cost IS NULL THEN 1 ELSE 0 END),
		        COALESCE(SUM(MAX(c.cost - s.fork_cost_offset, 0)), 0)
		   FROM sessions s
		   JOIN projects p ON p.id = s.project_id
		   LEFT JOIN (SELECT session_id, SUM(cost_usd) AS cost, MAX(updated_at) AS seen,
		                     MAX(reported) AS reported
		                FROM session_costs GROUP BY session_id) c ON c.session_id = s.id
		  WHERE (? = '' OR LOWER(p.name) = LOWER(?))
		    AND (? = '' OR s.kind = ?)
		    AND (? = 0 OR COALESCE(
		                    NULLIF(c.seen, 0),
		                    CASE WHEN s.is_open = 1
		                         THEN CAST(strftime('%s', 'now') AS INTEGER)
		                         ELSE s.closed_at END) >= ?)
		  GROUP BY p.id, p.name, s.kind, COALESCE(c.reported, 0)
		  ORDER BY p.name`,
		project, project, provider, provider, since, since,
	)
	if err != nil {
		return nil, fmt.Errorf("read cost totals: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var order []*projectRow
	byName := map[string]*projectRow{}
	for rows.Next() {
		var (
			name, kind         string
			reported           bool
			sessions, unpriced int
			cost               float64
		)
		if err := rows.Scan(&name, &kind, &reported, &sessions, &unpriced, &cost); err != nil {
			return nil, fmt.Errorf("scan cost total: %w", err)
		}
		row := byName[name]
		if row == nil {
			row = &projectRow{Project: name}
			byName[name] = row
			order = append(order, row)
		}
		row.count(kind, reported, sessions, unpriced, cost)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cost totals: %w", err)
	}
	return order, nil
}
