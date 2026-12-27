package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// StoredRoutine is a routine with the two instants its schedule is computed
// from: Anchor, where an interval's grid starts, and LastDue, the last
// occurrence already handled (run or skipped), 0 for none.
type StoredRoutine struct {
	api.Routine
	Anchor  int64
	LastDue int64
	// Seen is what an event routine saw on its last look (review_requested:
	// and the looks before, internal/bots seenKept); Looked is false
	// until it first looked.
	Seen   []string
	Looked bool
}

// moveBotRows carries everything a bot and its channels hold from a session's
// old id to the one a resume gives it, and reports whether it held anything.
func moveBotRows(tx *sql.Tx, oldID, newID string) (bool, error) {
	moved := false
	for _, stmt := range []string{
		`UPDATE bots SET session_id = ? WHERE session_id = ?`,
		`UPDATE routines SET session_id = ? WHERE session_id = ?`,
		`UPDATE routine_runs SET session_id = ? WHERE session_id = ?`,
		`UPDATE channel_members SET session_id = ? WHERE session_id = ?`,
		`UPDATE channel_members SET seat = ? WHERE seat = ?`,
		`UPDATE channel_waits SET member = ? WHERE member = ?`,
		`UPDATE channel_waits SET waiting_on = ? WHERE waiting_on = ?`,
		`UPDATE channel_messages SET author = ? WHERE author = ?`,
		`UPDATE sessions SET git_bot = ? WHERE git_bot = ?`,
	} {
		res, err := tx.Exec(stmt, newID, oldID)
		if err != nil {
			return false, fmt.Errorf("move the bot rows of %q: %w", oldID, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, fmt.Errorf("move the bot rows of %q: %w", oldID, err)
		}
		moved = moved || n > 0
	}
	// Out of the loop: a session that is a bot no more still has days of spend,
	// and moving them is no bot moving.
	if _, err := tx.Exec(`UPDATE usage_daily SET bot_id = ? WHERE bot_id = ?`, newID, oldID); err != nil {
		return false, fmt.Errorf("move the bot usage of %q: %w", oldID, err)
	}
	return moved, nil
}

// BotSession is whether session id works for a bot: it is one, a channel seat
// or routine session of one, or descends from any of those by origin, at any
// depth. git_bot keeps the chain past a session in the middle that was deleted;
// the walk covers what was opened before its opener became a bot.
func (s *Service) BotSession(id string) (bool, error) {
	var works bool
	err := s.db.QueryRow(
		`WITH RECURSIVE up(id) AS (
		   SELECT ?
		   UNION SELECT s.origin_session_id FROM sessions s JOIN up ON s.id = up.id WHERE s.origin_session_id != ''
		 )
		 SELECT EXISTS (
		   SELECT 1 FROM up LEFT JOIN sessions me ON me.id = up.id
		    WHERE up.id IN (SELECT session_id FROM bots)
		       OR me.git_bot IN (SELECT session_id FROM bots)
		       OR up.id IN (SELECT seat FROM channel_members WHERE seat != '')
		       OR up.id IN (SELECT seat FROM routines WHERE seat != ''))`, id).Scan(&works)
	if err != nil {
		return false, fmt.Errorf("read whether %q works for a bot: %w", id, err)
	}
	return works, nil
}

// Bots returns every bot, its session open or closed, without routines.
func (s *Service) Bots() ([]api.Bot, error) {
	rows, err := s.db.Query(
		`SELECT b.session_id, s.label, s.project_id, b.role, b.daily_limit, b.paused_until, b.paused_reason, b.failures, b.look, b.home, b.former, b.git_off, b.active_at
		   FROM bots b JOIN sessions s ON s.id = b.session_id ORDER BY s.label, s.rowid`)
	if err != nil {
		return nil, fmt.Errorf("query bots: %w", err)
	}
	defer rows.Close()
	var out []api.Bot
	for rows.Next() {
		var b api.Bot
		var off string
		if err := rows.Scan(&b.SessionID, &b.Label, &b.ProjectID, &b.Role, &b.DailyLimit, &b.PausedUntil, &b.PausedReason, &b.Failures, &b.Look, &b.Home, &b.Former, &off, &b.LastAt); err != nil {
			return nil, fmt.Errorf("scan bot: %w", err)
		}
		if b.Git, err = gitOf(off); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Bot is the bot session id is, and false for a session that is no bot.
func (s *Service) Bot(sessionID string) (api.Bot, bool, error) {
	b := api.Bot{SessionID: sessionID}
	var off string
	err := s.db.QueryRow(
		`SELECT role, daily_limit, paused_until, paused_reason, failures, look, home, former, git_off, active_at FROM bots WHERE session_id = ?`, sessionID,
	).Scan(&b.Role, &b.DailyLimit, &b.PausedUntil, &b.PausedReason, &b.Failures, &b.Look, &b.Home, &b.Former, &off, &b.LastAt)
	if errors.Is(err, sql.ErrNoRows) {
		return api.Bot{}, false, nil
	}
	if err != nil {
		return api.Bot{}, false, fmt.Errorf("read bot: %w", err)
	}
	if b.Git, err = gitOf(off); err != nil {
		return api.Bot{}, false, err
	}
	return b, true, nil
}

// SetBotRole makes a session a bot, or renames its role, and reports whether
// it was a bot already. An empty role ends it being one: its routines go.
func (s *Service) SetBotRole(sessionID, role string, dailyLimit int) (bool, error) {
	_, was, err := s.Bot(sessionID)
	if err != nil {
		return false, err
	}
	if role == "" {
		return was, s.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(`DELETE FROM routines WHERE session_id = ?`, sessionID); err != nil {
				return fmt.Errorf("drop routines: %w", err)
			}
			_, err := tx.Exec(`DELETE FROM bots WHERE session_id = ?`, sessionID)
			return err
		})
	}
	off, err := s.inheritedGitOff(sessionID)
	if err != nil {
		return was, err
	}
	_, err = s.db.Exec(
		`INSERT INTO bots (session_id, role, daily_limit, git_off, active_at) VALUES (?, ?, ?, ?, unixepoch())
		 ON CONFLICT (session_id) DO UPDATE SET role = excluded.role`,
		sessionID, role, dailyLimit, off)
	if err != nil {
		return was, fmt.Errorf("save bot role: %w", err)
	}
	return was, nil
}

// TouchBot records activity on the bot session id works as: itself, one of its
// channel seats or one of its routine sessions. It reports whether there is one.
func (s *Service) TouchBot(sessionID string) (bool, error) {
	res, err := s.db.Exec(
		`UPDATE bots SET active_at = unixepoch() WHERE session_id IN (
		   SELECT ?1
		   UNION SELECT session_id FROM channel_members WHERE seat = ?1
		   UNION SELECT session_id FROM routines WHERE seat = ?1)`, sessionID)
	if err != nil {
		return false, fmt.Errorf("record the activity of %q: %w", sessionID, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SetBotPause pauses a bot's routines until a unix second, or resumes them
// with until 0; a resume also forgets the failures that paused them.
func (s *Service) SetBotPause(sessionID string, until int64, reason string) error {
	stmt := `UPDATE bots SET paused_until = ?, paused_reason = ? WHERE session_id = ?`
	if until == 0 {
		stmt = `UPDATE bots SET paused_until = ?, paused_reason = ?, failures = 0 WHERE session_id = ?`
	}
	if _, err := s.db.Exec(stmt, until, reason, sessionID); err != nil {
		return fmt.Errorf("pause bot: %w", err)
	}
	return nil
}

// SetBotFailures records how many routine runs in a row failed.
func (s *Service) SetBotFailures(sessionID string, n int) error {
	if _, err := s.db.Exec(`UPDATE bots SET failures = ? WHERE session_id = ?`, n, sessionID); err != nil {
		return fmt.Errorf("count bot failures: %w", err)
	}
	return nil
}

// SetBotLook sets the character a bot is drawn as.
func (s *Service) SetBotLook(sessionID, look string) error {
	if _, err := s.db.Exec(`UPDATE bots SET look = ? WHERE session_id = ?`, look, sessionID); err != nil {
		return fmt.Errorf("set bot look: %w", err)
	}
	return nil
}

// SetBotHome names a bot's home directory under its project's bots root.
func (s *Service) SetBotHome(sessionID, home string) error {
	if _, err := s.db.Exec(`UPDATE bots SET home = ? WHERE session_id = ?`, home, sessionID); err != nil {
		return fmt.Errorf("set bot home: %w", err)
	}
	return nil
}

// BotHomes are the home directories the bots of project projectID hold.
func (s *Service) BotHomes(projectID string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT b.home FROM bots b JOIN sessions s ON s.id = b.session_id WHERE s.project_id = ? AND b.home != ''`, projectID)
	if err != nil {
		return nil, fmt.Errorf("query bot homes: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, fmt.Errorf("scan bot home: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SetBotLimit sets how many routine runs a bot starts per day.
func (s *Service) SetBotLimit(sessionID string, limit int) error {
	if _, err := s.db.Exec(`UPDATE bots SET daily_limit = ? WHERE session_id = ?`, limit, sessionID); err != nil {
		return fmt.Errorf("set bot limit: %w", err)
	}
	return nil
}

const routineColumns = `id, session_id, name, every_min, clock, days, active_from, active_to, prompt, check_cmd, by, anchor, last_due,
	event, filter_base, filter_label, filter_drafts, seen, model, effort, seat, off, filter_writers, filter_failed`

func scanRoutine(row interface{ Scan(...any) error }) (StoredRoutine, error) {
	var r StoredRoutine
	var days int
	var seen string
	err := row.Scan(&r.ID, &r.SessionID, &r.Name, &r.Every, &r.Clock, &days, &r.ActiveFrom, &r.ActiveTo,
		&r.Prompt, &r.Check, &r.By, &r.Anchor, &r.LastDue,
		&r.Event, &r.Filter.Base, &r.Filter.Label, &r.Filter.Drafts, &seen, &r.Model, &r.Effort, &r.Seat, &r.Off,
		&r.Filter.Writers, &r.Filter.Failed)
	r.Days = daysOf(days)
	if err == nil && seen != "" {
		r.Looked = true
		if jerr := json.Unmarshal([]byte(seen), &r.Seen); jerr != nil {
			return r, fmt.Errorf("read what routine %q saw: %w", r.Name, jerr)
		}
	}
	return r, err
}

// Routines returns every routine of an open bot session.
func (s *Service) Routines() ([]StoredRoutine, error) {
	rows, err := s.db.Query(`SELECT ` + routineColumns + ` FROM routines
		WHERE session_id IN (SELECT id FROM sessions WHERE is_open = 1) ORDER BY rowid`)
	if err != nil {
		return nil, fmt.Errorf("query routines: %w", err)
	}
	defer rows.Close()
	var out []StoredRoutine
	for rows.Next() {
		r, err := scanRoutine(rows)
		if err != nil {
			return nil, fmt.Errorf("scan routine: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Routine is routine id, and false when there is none.
func (s *Service) Routine(id string) (StoredRoutine, bool, error) {
	r, err := scanRoutine(s.db.QueryRow(`SELECT `+routineColumns+` FROM routines WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return StoredRoutine{}, false, nil
	}
	if err != nil {
		return StoredRoutine{}, false, fmt.Errorf("read routine: %w", err)
	}
	return r, true, nil
}

// SaveRoutine writes r. An edit keeps the routine's grid and what it already
// handled: the schedule it moves to starts from where the old one was.
func (s *Service) SaveRoutine(r StoredRoutine) error {
	_, err := s.db.Exec(
		`INSERT INTO routines (`+routineColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, '', 0, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET name = excluded.name, every_min = excluded.every_min,
		     clock = excluded.clock, days = excluded.days, active_from = excluded.active_from,
		     active_to = excluded.active_to, prompt = excluded.prompt, check_cmd = excluded.check_cmd,
		     filter_base = excluded.filter_base, filter_label = excluded.filter_label,
		     filter_drafts = excluded.filter_drafts, filter_writers = excluded.filter_writers,
		     filter_failed = excluded.filter_failed, model = excluded.model, effort = excluded.effort,
		     seat = CASE WHEN routines.model = excluded.model AND routines.effort = excluded.effort THEN routines.seat ELSE '' END,
		     seen = CASE WHEN routines.event = excluded.event THEN routines.seen ELSE '' END,
		     event = excluded.event`,
		r.ID, r.SessionID, r.Name, r.Every, r.Clock, daysMask(r.Days), r.ActiveFrom, r.ActiveTo,
		r.Prompt, r.Check, r.By, r.Anchor, r.LastDue,
		r.Event, r.Filter.Base, r.Filter.Label, r.Filter.Drafts, r.Model, r.Effort, r.Filter.Writers, r.Filter.Failed)
	if err != nil {
		return fmt.Errorf("save routine %q: %w", r.Name, err)
	}
	return nil
}

// DeleteRoutine removes routine id; one already gone is not an error.
func (s *Service) DeleteRoutine(id string) error {
	if _, err := s.db.Exec(`DELETE FROM routines WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete routine: %w", err)
	}
	return nil
}

// SetRoutineSeen records the keys an event routine remembers.
func (s *Service) SetRoutineSeen(id string, keys []string) error {
	if keys == nil {
		keys = []string{}
	}
	raw, err := json.Marshal(keys)
	if err != nil {
		return fmt.Errorf("record what routine saw: %w", err)
	}
	if _, err := s.db.Exec(`UPDATE routines SET seen = ? WHERE id = ?`, string(raw), id); err != nil {
		return fmt.Errorf("record what routine saw: %w", err)
	}
	return nil
}

// SwitchRoutine turns routine id off, or on again from now: what came due while
// it was off counts as handled, and an event routine learns anew what is there.
func (s *Service) SwitchRoutine(id string, on bool, now int64) error {
	stmt, args := `UPDATE routines SET off = 1 WHERE id = ?`, []any{id}
	if on {
		stmt, args = `UPDATE routines SET off = 0, last_due = ?, seen = '' WHERE id = ?`, []any{now, id}
	}
	if _, err := s.db.Exec(stmt, args...); err != nil {
		return fmt.Errorf("switch routine: %w", err)
	}
	return nil
}

// SetRoutineDue records the last occurrence of routine id that was handled.
func (s *Service) SetRoutineDue(id string, due int64) error {
	if _, err := s.db.Exec(`UPDATE routines SET last_due = ? WHERE id = ?`, due, id); err != nil {
		return fmt.Errorf("record routine due: %w", err)
	}
	return nil
}

// SetRoutineSeat records the session a routine with a model or effort of its
// own runs in.
func (s *Service) SetRoutineSeat(id, seat string) error {
	if _, err := s.db.Exec(`UPDATE routines SET seat = ? WHERE id = ?`, seat, id); err != nil {
		return fmt.Errorf("record routine seat: %w", err)
	}
	return nil
}

// RoutineSeatOf is the bot whose routine runs in session seat, if one does.
func (s *Service) RoutineSeatOf(seat string) (bot string, ok bool, err error) {
	if seat == "" {
		return "", false, nil
	}
	err = s.db.QueryRow(`SELECT session_id FROM routines WHERE seat = ? LIMIT 1`, seat).Scan(&bot)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read routine seat: %w", err)
	}
	return bot, true, nil
}

// MoveBot carries a bot from session from to session to, which it runs in from
// now on: its role, routines, history and channels, as a resume does
// (moveBotRows), and from becomes its Former. The seats it held belong to the
// old session's provider, so they are forgotten; so are its routines' model
// and effort when keepModels is false, since they name the old provider's.
func (s *Service) MoveBot(from, to string, keepModels bool) error {
	var movedDeliveries bool
	err := s.tx(func(tx *sql.Tx) error {
		var moveErr error
		if movedDeliveries, moveErr = moveDeliveries(tx, from, to); moveErr != nil {
			return moveErr
		}
		if _, err := moveBotRows(tx, from, to); err != nil {
			return err
		}
		routines := `UPDATE routines SET seat = '' WHERE session_id = ?`
		if !keepModels {
			routines = `UPDATE routines SET seat = '', model = '', effort = '' WHERE session_id = ?`
		}
		for _, step := range []struct {
			stmt string
			args []any
		}{
			{`UPDATE bots SET former = ? WHERE session_id = ?`, []any{from, to}},
			{`UPDATE channel_members SET seat = '' WHERE session_id = ?`, []any{to}},
			{routines, []any{to}},
		} {
			if _, err := tx.Exec(step.stmt, step.args...); err != nil {
				return fmt.Errorf("move bot to %q: %w", to, err)
			}
		}
		return nil
	})
	if err == nil && movedDeliveries && s.deliveriesMoved != nil {
		s.deliveriesMoved()
	}
	if err == nil && s.botMoved != nil {
		s.botMoved(from, to)
	}
	return err
}

// StartRun records a run and returns its id.
func (s *Service) StartRun(r api.RoutineRun) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO routine_runs (routine_id, routine_name, session_id, started, ended, outcome, summary, chat, model, effort)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.RoutineID, r.RoutineName, r.SessionID, r.Started, r.Ended, r.Outcome, r.Summary, r.Chat, r.Model, r.Effort)
	if err != nil {
		return 0, fmt.Errorf("record routine run: %w", err)
	}
	return res.LastInsertId()
}

// EndRun writes how run id ended.
func (s *Service) EndRun(id, ended int64, outcome, summary string) error {
	_, err := s.db.Exec(`UPDATE routine_runs SET ended = ?, outcome = ?, summary = ? WHERE id = ?`,
		ended, outcome, summary, id)
	if err != nil {
		return fmt.Errorf("end routine run: %w", err)
	}
	return nil
}

// StopOpenRuns ends as stopped every run the last lich left in flight. Called
// once, by the lich that holds the port, as CutOpenTurns is. When a run was cut
// is not on record, so it ends where it started and shows no length.
func (s *Service) StopOpenRuns() error {
	if _, err := s.db.Exec(`UPDATE routine_runs SET ended = started, outcome = ? WHERE outcome = ?`,
		api.RunStopped, api.RunRunning); err != nil {
		return fmt.Errorf("stop the runs the last lich left in flight: %w", err)
	}
	return nil
}

// Runs is a bot's history, newest first.
func (s *Service) Runs(sessionID string, limit int) ([]api.RoutineRun, error) {
	rows, err := s.db.Query(
		`SELECT id, routine_id, routine_name, session_id, started, ended, outcome, summary, chat, model, effort
		   FROM routine_runs WHERE session_id = ? ORDER BY id DESC LIMIT ?`, sessionID, limit)
	if err != nil {
		return nil, fmt.Errorf("query routine runs: %w", err)
	}
	defer rows.Close()
	var out []api.RoutineRun
	for rows.Next() {
		var r api.RoutineRun
		if err := rows.Scan(&r.ID, &r.RoutineID, &r.RoutineName, &r.SessionID, &r.Started, &r.Ended, &r.Outcome, &r.Summary, &r.Chat, &r.Model, &r.Effort); err != nil {
			return nil, fmt.Errorf("scan routine run: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RunsSince counts the runs a bot started at or after a unix second, skipped
// ones left out: a skip spends nothing.
func (s *Service) RunsSince(sessionID string, since int64) (int, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM routine_runs WHERE session_id = ? AND started >= ? AND outcome != ?`,
		sessionID, since, api.RunSkipped).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count routine runs: %w", err)
	}
	return n, nil
}

// PruneRuns drops a bot's runs older than a unix second and past the newest keep.
func (s *Service) PruneRuns(sessionID string, before int64, keep int) error {
	_, err := s.db.Exec(
		`DELETE FROM routine_runs WHERE session_id = ? AND (started < ? OR id NOT IN
		   (SELECT id FROM routine_runs WHERE session_id = ? ORDER BY id DESC LIMIT ?))`,
		sessionID, before, sessionID, keep)
	if err != nil {
		return fmt.Errorf("prune routine runs: %w", err)
	}
	return nil
}

func daysMask(days []int) int {
	mask := 0
	for _, d := range days {
		if d >= 0 && d < 7 {
			mask |= 1 << d
		}
	}
	return mask
}

func daysOf(mask int) []int {
	var days []int
	for d := range 7 {
		if mask&(1<<d) != 0 {
			days = append(days, d)
		}
	}
	return days
}

// BotRole is a session's role, "" for a session that is no bot.
func (s *Service) BotRole(sessionID string) string {
	var role string
	_ = s.db.QueryRow(`SELECT role FROM bots WHERE session_id = ?`, sessionID).Scan(&role) // no row is no role
	return role
}

// BotShare is what a session gets from the bot BotFor finds: the library
// servers it switched on, and the id its environment variables are kept under
// ("" for none), both handed only to a session that serves it.
type BotShare struct {
	api.Bot
	Serves bool
	MCP    []string
	EnvID  string
}

// OpenSeatFor has session id serve bot until opened is called: the start of a
// channel seat, a routine session or a bot's new session, whose agent reads
// what it gets before the bot records it. In memory, so that none outlives the
// call that opens the session, a crash included.
func (s *Service) OpenSeatFor(id, bot string) (opened func()) {
	s.births.Store(id, bot)
	return func() { s.births.Delete(id) }
}

// BotFor is the bot whose files key a session shares, in one read: itself, a
// channel seat or routine session of it, or a chat it left for another
// runtime, all of which write its home; false for none. The session serves the
// bot when it is the bot, a seat or routine session recorded as one, or one
// being opened as one (OpenSeatFor). Having been opened from the bot is not
// enough: a bot that moved was, and stays so when either session is a bot no
// more or again. Of two bots sharing the files, the one it serves comes first.
func (s *Service) BotFor(sessionID string) (bot BotShare, ok bool, err error) {
	var mcp, envID string
	born, _ := s.births.Load(sessionID)
	opener, _ := born.(string)
	err = s.db.QueryRow(
		`SELECT b.session_id, b.role, b.daily_limit, b.paused_until, b.paused_reason, b.failures, b.look, b.home, b.former, b.mcp, b.env_id,
		        b.session_id IN (?1, ?2)
		        OR EXISTS (SELECT 1 FROM channel_members m WHERE m.session_id = b.session_id AND m.seat = ?1)
		        OR EXISTS (SELECT 1 FROM routines r WHERE r.session_id = b.session_id AND r.seat = ?1) AS serves
		   FROM bots b JOIN sessions s ON s.id = b.session_id JOIN sessions me ON me.id = ?1
		  WHERE s.is_open = 1 AND (b.session_id = ?1 OR
		        CASE s.files_id WHEN '' THEN s.id ELSE s.files_id END = CASE me.files_id WHEN '' THEN me.id ELSE me.files_id END)
		  ORDER BY b.session_id = ?1 DESC, serves DESC LIMIT 1`, sessionID, opener,
	).Scan(&bot.SessionID, &bot.Role, &bot.DailyLimit, &bot.PausedUntil, &bot.PausedReason, &bot.Failures, &bot.Look, &bot.Home, &bot.Former, &mcp, &envID, &bot.Serves)
	if errors.Is(err, sql.ErrNoRows) {
		return BotShare{}, false, nil
	}
	if err != nil {
		return BotShare{}, false, fmt.Errorf("read the bot of %q: %w", sessionID, err)
	}
	if !bot.Serves {
		return bot, true, nil
	}
	bot.EnvID = envID
	if mcp != "" {
		if err := json.Unmarshal([]byte(mcp), &bot.MCP); err != nil {
			return BotShare{}, false, fmt.Errorf("read bot mcp: %w", err)
		}
	}
	return bot, true, nil
}

// BotEnvID is the id bot sessionID's environment variables are kept under, ""
// for a bot that never had one; false for a session that is no bot.
func (s *Service) BotEnvID(sessionID string) (id string, ok bool, err error) {
	err = s.db.QueryRow(`SELECT env_id FROM bots WHERE session_id = ?`, sessionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read a bot's env id: %w", err)
	}
	return id, true, nil
}

// EnsureBotEnvID is BotEnvID, with fresh made the bot's when it has none. The id
// is on the bot's row, so it follows the bot to another session and goes with it.
func (s *Service) EnsureBotEnvID(sessionID, fresh string) (id string, ok bool, err error) {
	if _, err := s.db.Exec(`UPDATE bots SET env_id = ? WHERE session_id = ? AND env_id = ''`, fresh, sessionID); err != nil {
		return "", false, fmt.Errorf("name a bot's env: %w", err)
	}
	return s.BotEnvID(sessionID)
}

// BotEnvIDs is every id a bot's environment variables are kept under.
func (s *Service) BotEnvIDs() ([]string, error) {
	rows, err := s.db.Query(`SELECT env_id FROM bots WHERE env_id != ''`)
	if err != nil {
		return nil, fmt.Errorf("query the bots' env ids: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan a bot's env id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// BotMCP are the library's MCP servers bot sessionID switched on for itself,
// nil for a session that is no bot.
func (s *Service) BotMCP(sessionID string) ([]string, error) {
	var raw string
	err := s.db.QueryRow(`SELECT mcp FROM bots WHERE session_id = ?`, sessionID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && raw == "") {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read bot mcp: %w", err)
	}
	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		return nil, fmt.Errorf("read bot mcp: %w", err)
	}
	return names, nil
}

// SetBotMCP replaces the library's MCP servers bot sessionID switched on.
func (s *Service) SetBotMCP(sessionID string, names []string) error {
	raw, err := json.Marshal(names)
	if err != nil {
		return fmt.Errorf("encode bot mcp: %w", err)
	}
	if _, err := s.db.Exec(`UPDATE bots SET mcp = ? WHERE session_id = ?`, string(raw), sessionID); err != nil {
		return fmt.Errorf("set bot mcp: %w", err)
	}
	return nil
}
