package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lichdotdev/lich/api"
)

// Tokens is a transcript's running token counts as the cost ledger keeps them,
// the cache write summed across its lifetimes. Zero where a provider's reader
// takes no tokens (docs/ceilings.md, the daily usage ledger).
type Tokens struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

func (t Tokens) minus(o Tokens) Tokens {
	return Tokens{t.Input - o.Input, t.Output - o.Output, t.CacheRead - o.CacheRead, t.CacheWrite - o.CacheWrite}
}

// Plus adds two counts figure by figure.
func (t Tokens) Plus(o Tokens) Tokens {
	return Tokens{t.Input + o.Input, t.Output + o.Output, t.CacheRead + o.CacheRead, t.CacheWrite + o.CacheWrite}
}

// Ledger is one session_costs row: how far a transcript has been read, and the
// running cost and tokens of that stretch. Provider and Model are not stored on
// it: they name who spent what this save adds, for the daily ledger. Unpriced
// is a ledger read without prices, whose cost covers less than it read: saved,
// the row keeps the cost it had; read back, it says the row still owes that
// cost.
type Ledger struct {
	Offset      int64
	LastMessage string
	CostUSD     float64
	Tokens      Tokens
	Provider    string
	Model       string
	Unpriced    bool
	Reported    bool
	// Owed is what this save's reader priced of the transcript's owed tokens
	// (OwedTokens), filed on the days they were counted.
	Owed []Owed
	// Resumed is what a count that resumed an Untracked row found its stretch
	// to hold, which Tokens includes: nil where the row knew.
	Resumed *Tokens
	// untracked is a row counted before the ledger had tokens (ResetCostLedger).
	untracked bool
	// history is a row lich had not counted up to the ledger (historyMark).
	history bool
}

// Untracked reports whether the row was counted before the ledger had tokens,
// and so does not hold those of the stretch it covers.
func (l Ledger) Untracked() bool { return l.untracked }

// usageDelta is one write into usage_daily, on day or, empty, today.
type usageDelta struct {
	day      string
	provider string
	model    string
	cost     float64
	tokens   Tokens
	handsOn  int64
	// history says the cost is of turns from before the ledger.
	history bool
}

func (d usageDelta) empty() bool {
	return d.cost == 0 && d.tokens == (Tokens{}) && d.handsOn == 0
}

// floored is the delta with no figure below zero: usage_daily only ever grows.
// A figure that went down is a file replaced under the same name, or a cost
// priced below what was released for it; either way nothing is taken back.
func (d usageDelta) floored() usageDelta {
	d.cost = max(d.cost, 0)
	d.tokens = Tokens{max(d.tokens.Input, 0), max(d.tokens.Output, 0), max(d.tokens.CacheRead, 0), max(d.tokens.CacheWrite, 0)}
	return d
}

// shrank reports whether any figure of t is below the same figure of o.
func (t Tokens) shrank(o Tokens) bool {
	return t.Input < o.Input || t.Output < o.Output || t.CacheRead < o.CacheRead || t.CacheWrite < o.CacheWrite
}

// TokenLedger reports whether the daily usage ledger records tokens: the one
// place that decides it, apart from usage.cost, which decides the cost. Always:
// tokens are counted whether or not anybody pays per token, and with the
// readout off the scans read them without prices (docs/ceilings.md, the daily
// usage ledger).
func (s *Service) TokenLedger() bool { return true }

// usageGates is which parts of a delta the ledger files, read before the
// transaction that files it opens: the store holds a single connection.
type usageGates struct{ cost, tokens bool }

func (s *Service) usageGates() usageGates {
	return usageGates{cost: s.CostReadout(), tokens: s.TokenLedger()}
}

func (g usageGates) apply(d usageDelta) usageDelta {
	if !g.cost {
		d.cost = 0
	}
	if !g.tokens {
		d.tokens = Tokens{}
	}
	return d
}

// usageDay is the day a delta is filed under: the local calendar day lich counted
// it on. A turn counted after a restart lands on the day of the restart, since
// the ledger only learns of a turn when it reads it.
func usageDay() string { return now().Format(time.DateOnly) }

// usageBotOf is the bot a session (aliased s) works for: the first bot, or
// bot's channel or routine seat, going up from the session itself through the
// ones that opened it. A bot another bot opened is its own. A chain that
// reaches a session gone has no bot, and neither has one that loops, which
// UNION ends by dropping the rows it already holds.
const usageBotOf = `(WITH RECURSIVE up(next, bot) AS (
	SELECT s.id, NULL
	UNION
	SELECT w.origin_session_id, COALESCE(
	       (SELECT b.session_id FROM bots b WHERE b.session_id = w.id),
	       (SELECT cm.session_id FROM channel_members cm JOIN bots b ON b.session_id = cm.session_id WHERE cm.seat = w.id),
	       (SELECT r.session_id FROM routines r JOIN bots b ON b.session_id = r.session_id WHERE r.seat = w.id))
	  FROM up JOIN sessions w ON w.id = up.next WHERE up.bot IS NULL)
	SELECT bot FROM up WHERE bot IS NOT NULL)`

// addUsage files a delta under the session's day, provider and model, with the
// project and bot it belongs to copied onto the row so it outlives the session.
// A session already gone writes nothing, the same race SaveCostLedger drops.
// A session that became a bot after its first count of the day has that day
// whole under the bot: the row is one.
func addUsage(tx *sql.Tx, sessionID string, d usageDelta) error {
	d = d.floored()
	if d.empty() {
		return nil
	}
	d, err := netForkStretch(tx, sessionID, d)
	if err != nil || d.empty() {
		return err
	}
	_, err = tx.Exec(
		`INSERT INTO usage_daily (day, session_id, provider, model, project_id, project_name, bot_id, bot_name,
		     cost_usd, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, hands_on_seconds)
		 SELECT ?, s.id, COALESCE(NULLIF(?, ''), s.kind), ?, s.project_id, p.name,
		        COALESCE(bot.id, ''), COALESCE(bot.label, ''), ?, ?, ?, ?, ?, ?
		   FROM sessions s JOIN projects p ON p.id = s.project_id
		   LEFT JOIN (SELECT id, label FROM sessions) bot ON bot.id = `+usageBotOf+`
		  WHERE s.id = ?
		 ON CONFLICT(day, session_id, provider, model) DO UPDATE SET
		     bot_name = CASE bot_id WHEN '' THEN excluded.bot_name ELSE bot_name END,
		     bot_id = CASE bot_id WHEN '' THEN excluded.bot_id ELSE bot_id END,
		     cost_usd = cost_usd + excluded.cost_usd,
		     input_tokens = input_tokens + excluded.input_tokens,
		     output_tokens = output_tokens + excluded.output_tokens,
		     cache_read_tokens = cache_read_tokens + excluded.cache_read_tokens,
		     cache_write_tokens = cache_write_tokens + excluded.cache_write_tokens,
		     hands_on_seconds = hands_on_seconds + excluded.hands_on_seconds`,
		cmp.Or(d.day, usageDay()), d.provider, d.model, d.cost,
		d.tokens.Input, d.tokens.Output, d.tokens.CacheRead, d.tokens.CacheWrite, d.handsOn,
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("add usage for %q: %w", sessionID, err)
	}
	return nil
}

// holdForkStretch records the history a fork inherits, for netForkStretch to
// take off the fork's own counts as they come. A history whose cost is not
// known (costKnown false) nets tokens only until PriceForkHistory prices it.
func holdForkStretch(tx *sql.Tx, sessionID string, inherited Ledger, costKnown bool) error {
	t := inherited.Tokens
	cost := inherited.CostUSD
	if !costKnown {
		cost = 0
	}
	_, err := tx.Exec(
		`INSERT INTO usage_fork_pending (session_id, cost_usd, input_tokens, output_tokens,
		     cache_read_tokens, cache_write_tokens, cost_known, history_input_tokens,
		     history_output_tokens, history_cache_read_tokens, history_cache_write_tokens)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sessionID, cost, t.Input, t.Output, t.CacheRead, t.CacheWrite, costKnown,
		t.Input, t.Output, t.CacheRead, t.CacheWrite,
	)
	return err
}

// netForkStretch takes what is left of a fork's inherited history off a delta
// of its own, figure by figure, and keeps the rest for the next one. Only
// growth is netted: the copy is billed as the fork's count grows.
func netForkStretch(tx *sql.Tx, sessionID string, d usageDelta) (usageDelta, error) {
	var (
		cost      float64
		left      Tokens
		costKnown bool
	)
	err := tx.QueryRow(
		`SELECT cost_usd, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_known
		   FROM usage_fork_pending WHERE session_id = ?`, sessionID,
	).Scan(&cost, &left.Input, &left.Output, &left.CacheRead, &left.CacheWrite, &costKnown)
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil
	}
	if err != nil {
		return d, fmt.Errorf("read the fork stretch of %q: %w", sessionID, err)
	}
	if costKnown && d.cost > 0 {
		taken := min(cost, d.cost)
		cost -= taken
		d.cost -= taken
	}
	for _, f := range []struct{ left, delta *int64 }{
		{&left.Input, &d.tokens.Input}, {&left.Output, &d.tokens.Output},
		{&left.CacheRead, &d.tokens.CacheRead}, {&left.CacheWrite, &d.tokens.CacheWrite},
	} {
		if *f.delta > 0 {
			taken := min(*f.left, *f.delta)
			*f.left -= taken
			*f.delta -= taken
		}
	}
	_, err = tx.Exec(
		`UPDATE usage_fork_pending SET cost_usd = ?, input_tokens = ?, output_tokens = ?,
		     cache_read_tokens = ?, cache_write_tokens = ? WHERE session_id = ?`,
		cost, left.Input, left.Output, left.CacheRead, left.CacheWrite, sessionID,
	)
	return d, err
}

// ForkHistoryTokens is the history a fork inherited while its parent's cost
// was not known (a parent counted with the cost readout off), for the reader
// to price once it can; ok is false when there is none to price.
func (s *Service) ForkHistoryTokens(sessionID string) (t Tokens, ok bool, err error) {
	err = s.db.QueryRow(
		`SELECT history_input_tokens, history_output_tokens, history_cache_read_tokens, history_cache_write_tokens
		   FROM usage_fork_pending WHERE session_id = ? AND cost_known = 0`, sessionID,
	).Scan(&t.Input, &t.Output, &t.CacheRead, &t.CacheWrite)
	if errors.Is(err, sql.ErrNoRows) {
		return Tokens{}, false, nil
	}
	if err != nil {
		return Tokens{}, false, fmt.Errorf("read the fork history of %q: %w", sessionID, err)
	}
	return t, true, nil
}

// PriceForkHistory puts the reader's price on a fork's inherited history: it
// is what the fork's counts net from then on, and the fork's offset.
func (s *Service) PriceForkHistory(sessionID string, cost float64) error {
	err := s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			`UPDATE usage_fork_pending SET cost_usd = ?, cost_known = 1 WHERE session_id = ? AND cost_known = 0`,
			cost, sessionID,
		)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		_, err = tx.Exec(`UPDATE sessions SET fork_cost_offset = ? WHERE id = ?`, cost, sessionID)
		return err
	})
	if err != nil {
		return fmt.Errorf("price the fork history of %q: %w", sessionID, err)
	}
	return nil
}

type UsageReportOptions = api.UsageReportOptions

type UsageReport = api.UsageReport

// UsageReport sums the daily ledger over a period, whole and by provider,
// project, model, bot and day. Unlike CostTotals it slices money by the day it
// was counted, and it still holds the sessions lich deleted. Every breakdown is
// read in one transaction, so they all add up to the same total.
func (s *Service) UsageReport(_ context.Context, opts UsageReportOptions) (UsageReport, error) {
	if err := checkUsagePeriod(opts); err != nil {
		return UsageReport{}, err
	}
	// Read before the transaction opens: the store holds a single connection.
	report := UsageReport{Readout: s.CostReadout()}
	err := s.tx(func(tx *sql.Tx) error {
		total, err := usageGroups(tx, `''`, `''`, `1 = 1`, opts)
		if err != nil {
			return err
		}
		if len(total) == 1 {
			report.Total = total[0].UsageFigures
		}
		for _, g := range []struct {
			into      *[]api.UsageGroup
			key, name string
			keep      string
		}{
			{&report.Providers, `provider`, `''`, `1 = 1`},
			{&report.Projects, `project_id`, `COALESCE((SELECT name FROM projects WHERE id = project_id), MAX(project_name))`, `1 = 1`},
			{&report.Models, `model`, `''`, `1 = 1`},
			{&report.Bots, `bot_id`, `COALESCE((SELECT label FROM sessions WHERE id = bot_id), MAX(bot_name))`, `bot_id <> ''`},
			{&report.Days, `day`, `''`, `1 = 1`},
		} {
			if *g.into, err = usageGroups(tx, g.key, g.name, g.keep, opts); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return UsageReport{}, err
	}
	return report, nil
}

// checkUsagePeriod refuses a day that is not one and a period that ends before
// it starts, which would read as a period with nothing spent in it.
func checkUsagePeriod(opts UsageReportOptions) error {
	for _, day := range []string{opts.From, opts.To} {
		if _, err := time.Parse(time.DateOnly, day); day != "" && err != nil {
			return fmt.Errorf("%q is not a day: write it as YYYY-MM-DD", day)
		}
	}
	if opts.From != "" && opts.To != "" && opts.To < opts.From {
		return fmt.Errorf("the period ends (%s) before it starts (%s)", opts.To, opts.From)
	}
	return nil
}

// usageFilter is the WHERE of one report: keep and only the filters that are
// set. A filter that also matches when its value is empty keeps SQLite off
// the index by day, and every report reads the whole ledger.
func usageFilter(keep string, opts UsageReportOptions) (string, []any) {
	where, args := keep, []any{}
	for _, f := range []struct{ cond, value string }{
		{`day >= ?`, opts.From}, {`day <= ?`, opts.To}, {`project_id = ?`, opts.Project},
	} {
		if f.value != "" {
			where += ` AND ` + f.cond
			args = append(args, f.value)
		}
	}
	return where, args
}

// usageGroups reads the ledger grouped by one column. The column, name and
// keep expressions are the constants UsageReport passes, never caller input.
func usageGroups(tx *sql.Tx, key, name, keep string, opts UsageReportOptions) ([]api.UsageGroup, error) {
	where, args := usageFilter(keep, opts)
	rows, err := tx.Query(
		`SELECT `+key+`, `+name+`, COALESCE(SUM(cost_usd), 0),
		        COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
		        COALESCE(SUM(cache_read_tokens), 0), COALESCE(SUM(cache_write_tokens), 0),
		        COUNT(DISTINCT session_id), COALESCE(SUM(hands_on_seconds), 0)
		   FROM usage_daily
		  WHERE `+where+`
		  GROUP BY `+key+`
		  ORDER BY `+key,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("read usage report: %w", err)
	}
	defer func() { _ = rows.Close() }()
	groups := []api.UsageGroup{}
	for rows.Next() {
		var g api.UsageGroup
		f := &g.UsageFigures
		if err := rows.Scan(&g.Key, &g.Name, &f.CostUSD, &f.InputTokens, &f.OutputTokens,
			&f.CacheReadTokens, &f.CacheWriteTokens, &f.Sessions, &f.HandsOnSeconds); err != nil {
			return nil, fmt.Errorf("scan usage report: %w", err)
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}
