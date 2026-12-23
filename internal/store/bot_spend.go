package store

import (
	"database/sql"
	"fmt"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// addBotSpendLimit is version 36: what a bot may spend a day (SetBotSpendLimit),
// 0 for no limit, the unit it was set in, and the day its person let it run
// past it (ResumeBotSpend).
func addBotSpendLimit(tx *sql.Tx) error {
	for _, column := range []string{
		`spend_limit REAL NOT NULL DEFAULT 0`,
		`spend_unit TEXT NOT NULL DEFAULT ''`,
		`spend_resumed TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := tx.Exec(`ALTER TABLE bots ADD COLUMN ` + column); err != nil && !migrationApplied(err) {
			return err
		}
	}
	return nil
}

// spendUnit is what the daily usage ledger records of a session of provider
// kind, which is what a bot's daily limit is set in: the one place that decides
// it (docs/ceilings.md, the daily usage ledger). With no unit, off says why.
func spendUnit(kind string, chat, costOn bool) (unit, off string) {
	switch kind {
	case providers.Codex, providers.OMP:
		return api.SpendTokens, ""
	case providers.Claude:
		// A chat's reported cost takes the place of its transcript's count.
		if chat && costOn {
			return api.SpendUSD, ""
		}
		return api.SpendTokens, ""
	case providers.Antigravity, providers.OpenCode, providers.Crush:
		if costOn {
			return api.SpendUSD, ""
		}
		return "", api.SpendOffCostHidden
	}
	return "", api.SpendOffNotRecorded
}

// BotSpends is every bot's daily spend limit and what the ledger holds for it
// on day (time.DateOnly), by session id. Tokens are summed as the Usage screen
// sums them, cache included.
func (s *Service) BotSpends(day string) (map[string]api.BotSpend, error) {
	// Read before the query opens: the store holds a single connection.
	costOn := s.CostReadout()
	rows, err := s.db.Query(
		`SELECT b.session_id, s.kind, s.view, b.spend_limit, b.spend_unit, b.spend_resumed = ?1,
		        COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_read_tokens + u.cache_write_tokens), 0),
		        COALESCE(SUM(u.cost_usd), 0)
		   FROM bots b JOIN sessions s ON s.id = b.session_id
		   LEFT JOIN usage_daily u ON u.bot_id = b.session_id AND u.day = ?1
		  GROUP BY b.session_id`, day)
	if err != nil {
		return nil, fmt.Errorf("query bot spend: %w", err)
	}
	defer rows.Close()
	spends := map[string]api.BotSpend{}
	for rows.Next() {
		var (
			id, kind, view string
			resumed        bool
			tokens, usd    float64
			b              api.BotSpend
		)
		if err := rows.Scan(&id, &kind, &view, &b.Limit, &b.LimitUnit, &resumed, &tokens, &usd); err != nil {
			return nil, fmt.Errorf("scan bot spend: %w", err)
		}
		b.Unit, b.Off = spendUnit(kind, view == api.ViewChat, costOn)
		switch b.Unit {
		case api.SpendTokens:
			b.Used = tokens
		case api.SpendUSD:
			b.Used = usd
		}
		switch {
		case b.Off != "" || b.Limit == 0:
		case b.LimitUnit != b.Unit:
			b.Off = api.SpendOffUnitChanged
		case resumed:
			b.Off = api.SpendOffResumed
		}
		spends[id] = b
	}
	return spends, rows.Err()
}

// SetBotSpendLimit sets what a bot may spend a day, 0 for no limit, and lifts
// the pause the limit before it set: the next routine is held to the new one.
func (s *Service) SetBotSpendLimit(sessionID string, limit float64, unit string) error {
	_, err := s.db.Exec(
		`UPDATE bots SET spend_limit = ?1, spend_unit = ?2, spend_resumed = '',
		     paused_until = CASE paused_reason WHEN ?3 THEN 0 ELSE paused_until END,
		     paused_reason = CASE paused_reason WHEN ?3 THEN '' ELSE paused_reason END
		  WHERE session_id = ?4`, limit, unit, api.PausedSpend, sessionID)
	if err != nil {
		return fmt.Errorf("set bot spend limit: %w", err)
	}
	return nil
}

// ResumeBotSpend lets a bot run past its spend limit for the rest of day.
func (s *Service) ResumeBotSpend(sessionID, day string) error {
	if _, err := s.db.Exec(`UPDATE bots SET spend_resumed = ? WHERE session_id = ?`, day, sessionID); err != nil {
		return fmt.Errorf("resume bot past its spend limit: %w", err)
	}
	return nil
}
