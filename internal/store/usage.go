package store

import (
	"context"
	"database/sql"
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
}

// usageDelta is one write into usage_daily.
type usageDelta struct {
	provider string
	model    string
	cost     float64
	tokens   Tokens
	handsOn  int64
}

func (d usageDelta) empty() bool {
	return d.cost == 0 && d.tokens == (Tokens{}) && d.handsOn == 0
}

// TokenLedger reports whether the daily usage ledger records tokens: the one
// place that decides it, apart from usage.cost, which decides the cost. It
// follows usage.cost while recording tokens with the readout off is undecided;
// answering otherwise also needs a scan that prices nothing (docs/ceilings.md,
// the daily usage ledger).
func (s *Service) TokenLedger() bool { return s.CostReadout() }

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

// usageBotOf is the bot a session (aliased s) works for: the bot itself, a
// session it opened, or one of its channel or routine seats.
const usageBotOf = `(SELECT b.session_id FROM bots b WHERE b.session_id IN (s.id, s.origin_session_id,
	(SELECT cm.session_id FROM channel_members cm WHERE cm.seat = s.id),
	(SELECT r.session_id FROM routines r WHERE r.seat = s.id)) LIMIT 1)`

// addUsage files a delta under the session's day, provider and model, with the
// project and bot it belongs to copied onto the row so it outlives the session.
// A session already gone writes nothing, the same race SaveCostLedger drops.
func addUsage(tx *sql.Tx, sessionID string, d usageDelta) error {
	if d.empty() {
		return nil
	}
	_, err := tx.Exec(
		`INSERT INTO usage_daily (day, session_id, provider, model, project_id, project_name, bot_id, bot_name,
		     cost_usd, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, hands_on_seconds)
		 SELECT ?, s.id, COALESCE(NULLIF(?, ''), s.kind), ?, s.project_id, p.name,
		        COALESCE(bot.id, ''), COALESCE(bot.label, ''), ?, ?, ?, ?, ?, ?
		   FROM sessions s JOIN projects p ON p.id = s.project_id
		   LEFT JOIN (SELECT id, label FROM sessions) bot ON bot.id = `+usageBotOf+`
		  WHERE s.id = ?
		 ON CONFLICT(day, session_id, provider, model) DO UPDATE SET
		     cost_usd = cost_usd + excluded.cost_usd,
		     input_tokens = input_tokens + excluded.input_tokens,
		     output_tokens = output_tokens + excluded.output_tokens,
		     cache_read_tokens = cache_read_tokens + excluded.cache_read_tokens,
		     cache_write_tokens = cache_write_tokens + excluded.cache_write_tokens,
		     hands_on_seconds = hands_on_seconds + excluded.hands_on_seconds`,
		usageDay(), d.provider, d.model, d.cost,
		d.tokens.Input, d.tokens.Output, d.tokens.CacheRead, d.tokens.CacheWrite, d.handsOn,
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("add usage for %q: %w", sessionID, err)
	}
	return nil
}

type UsageReportOptions = api.UsageReportOptions

type UsageReport = api.UsageReport

// UsageReport sums the daily ledger over a period, whole and by provider,
// project, model, bot and day. Unlike CostTotals it slices money by the day it
// was counted, and it still holds the sessions lich deleted.
func (s *Service) UsageReport(_ context.Context, opts UsageReportOptions) (UsageReport, error) {
	report := UsageReport{Readout: s.CostReadout(), Tokens: s.TokenLedger()}
	total, err := s.usageGroups(`''`, `''`, `1 = 1`, opts)
	if err != nil {
		return UsageReport{}, err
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
		if *g.into, err = s.usageGroups(g.key, g.name, g.keep, opts); err != nil {
			return UsageReport{}, err
		}
	}
	return report, nil
}

// usageGroups reads the ledger grouped by one column. The column and name
// expressions are the constants UsageReport passes, never caller input.
func (s *Service) usageGroups(key, name, keep string, opts UsageReportOptions) ([]api.UsageGroup, error) {
	rows, err := s.db.Query(
		`SELECT `+key+`, `+name+`, COALESCE(SUM(cost_usd), 0),
		        COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
		        COALESCE(SUM(cache_read_tokens), 0), COALESCE(SUM(cache_write_tokens), 0),
		        COUNT(DISTINCT session_id), COALESCE(SUM(hands_on_seconds), 0)
		   FROM usage_daily
		  WHERE (? = '' OR day >= ?) AND (? = '' OR day <= ?) AND `+keep+`
		  GROUP BY `+key+`
		  ORDER BY `+key,
		opts.From, opts.From, opts.To, opts.To,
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
