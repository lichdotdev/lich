package store

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// A row of channel_deliveries is a pull request of a session opened from a
// channel: followed while merged_at is 0, delivered once it holds the merge.

// SetSessionsShut wires who hears that sessions with a followed pull request
// were closed or deleted.
func (s *Service) SetSessionsShut(fn func(ids []string)) { s.sessionsShut = fn }

// SetDeliveriesMoved wires who hears that the sessions or members deliveries
// name took new ids.
func (s *Service) SetDeliveriesMoved(fn func()) { s.deliveriesMoved = fn }

// TrackCheckoutDelivery follows d for every channel with an open session of a
// member's in the checkout at path.
func (s *Service) TrackCheckoutDelivery(path string, d api.ChannelDelivery) error {
	return s.trackDelivery(`CASE WHEN s.path <> '' THEN s.path ELSE p.path END = ?`, path, d)
}

// TrackSessionDelivery follows d for the channel sessionID was opened from.
func (s *Service) TrackSessionDelivery(sessionID string, d api.ChannelDelivery) error {
	return s.trackDelivery(`s.id = ?`, sessionID, d)
}

// trackDelivery writes one row per channel and pull request: a second session
// on the same one changes neither who the row names nor when it merged.
func (s *Service) trackDelivery(where, arg string, d api.ChannelDelivery) error {
	_, err := s.db.Exec(
		`INSERT INTO channel_deliveries
		   (channel_id, url, forge, number, title, base, here, member_id, member_label, session_id, session_title)
		 SELECT cm.channel_id, ?, ?, ?, ?, ?, ?, cm.session_id, COALESCE(m.label, ''), s.id, s.label
		   FROM sessions s
		   JOIN projects p ON p.id = s.project_id
		   JOIN channel_members cm ON cm.seat = s.origin_session_id
		   LEFT JOIN sessions m ON m.id = cm.session_id
		  WHERE s.is_open = 1 AND s.origin_session_id <> '' AND `+where+`
		    AND NOT EXISTS (SELECT 1 FROM session_pull_requests u
		                     WHERE u.session_id = s.id AND u.pr_url = ? AND u.linked = 0)
		 ON CONFLICT (channel_id, url) DO UPDATE SET
		     title = excluded.title, base = excluded.base,
		     session_title = CASE WHEN session_id = excluded.session_id THEN excluded.session_title ELSE session_title END`,
		d.URL, d.Forge, d.Number, d.Title, d.Base, d.Here, arg, d.URL,
	)
	if err != nil {
		return fmt.Errorf("track delivery %s: %w", d.URL, err)
	}
	return nil
}

// SettleDelivery records that url merged at mergedAt, and answers whether any
// channel was still following it.
func (s *Service) SettleDelivery(url string, mergedAt int64) (bool, error) {
	return s.changedDeliveries(`UPDATE channel_deliveries SET merged_at = ? WHERE url = ? AND merged_at = 0`, mergedAt, url)
}

// DropFollowedDelivery forgets url where it was never merged.
func (s *Service) DropFollowedDelivery(url string) error {
	_, err := s.changedDeliveries(`DELETE FROM channel_deliveries WHERE url = ? AND merged_at = 0`, url)
	return err
}

// UntrackDelivery forgets url as sessionID's, and answers whether it had it.
func (s *Service) UntrackDelivery(sessionID, url string) (bool, error) {
	return s.changedDeliveries(`DELETE FROM channel_deliveries WHERE session_id = ? AND url = ?`, sessionID, url)
}

func (s *Service) changedDeliveries(stmt string, args ...any) (bool, error) {
	res, err := s.db.Exec(stmt, args...)
	if err != nil {
		return false, fmt.Errorf("write channel deliveries: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// FollowedDeliveries is every pull request followed for a session that is no
// longer open, with the directory of its project: its URL to that directory.
// With ids, only those sessions'.
func (s *Service) FollowedDeliveries(ids ...string) (map[string]string, error) {
	query := `SELECT d.url, p.path FROM channel_deliveries d
		   JOIN channels c ON c.id = d.channel_id JOIN projects p ON p.id = c.project_id
		  WHERE d.merged_at = 0
		    AND NOT EXISTS (SELECT 1 FROM sessions s WHERE s.id = d.session_id AND s.is_open = 1)`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if len(ids) > 0 {
		query += ` AND d.session_id IN (?` + strings.Repeat(",?", len(ids)-1) + `)`
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query followed deliveries: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var url, dir string
		if err := rows.Scan(&url, &dir); err != nil {
			return nil, fmt.Errorf("scan followed delivery: %w", err)
		}
		out[url] = dir
	}
	return out, rows.Err()
}

// ChannelDeliveries is every merged pull request the channels keep, the newest
// merge first.
func (s *Service) ChannelDeliveries() ([]api.ChannelDelivery, error) {
	rows, err := s.db.Query(
		`SELECT d.channel_id, d.forge, d.number, d.title, d.url, d.base, d.here, d.member_id, d.member_label,
		        d.session_id, COALESCE(s.label, d.session_title), d.merged_at
		   FROM channel_deliveries d LEFT JOIN sessions s ON s.id = d.session_id
		  WHERE d.merged_at > 0 ORDER BY d.merged_at DESC, d.number DESC`)
	if err != nil {
		return nil, fmt.Errorf("query channel deliveries: %w", err)
	}
	defer rows.Close()
	out := []api.ChannelDelivery{}
	for rows.Next() {
		var d api.ChannelDelivery
		if err := rows.Scan(&d.ChannelID, &d.Forge, &d.Number, &d.Title, &d.URL, &d.Base, &d.Here,
			&d.MemberID, &d.MemberLabel, &d.SessionID, &d.SessionTitle, &d.MergedAt); err != nil {
			return nil, fmt.Errorf("scan channel delivery: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// followedSessions lists the sessions matched by where that have a pull request
// followed, read before a delete takes their rows. A failed read costs the
// read on close, never the close: the watch's next tick covers it.
func (s *Service) followedSessions(where string, args ...any) []string {
	if s.sessionsShut == nil {
		return nil
	}
	rows, err := s.db.Query(
		`SELECT DISTINCT session_id FROM channel_deliveries
		  WHERE merged_at = 0 AND session_id IN (SELECT id FROM sessions WHERE `+where+`)`, args...)
	if err != nil {
		slog.Warn("list followed sessions", "err", err)
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			slog.Warn("scan followed session", "err", err)
			return ids
		}
		ids = append(ids, id)
	}
	return ids
}

func (s *Service) tellSessionsShut(ids []string) {
	if len(ids) > 0 {
		s.sessionsShut(ids)
	}
}

// moveDeliveries gives the deliveries naming oldID its new one, and answers
// whether any did.
func moveDeliveries(tx *sql.Tx, oldID, newID string) (bool, error) {
	moved := false
	for _, stmt := range []string{
		`UPDATE channel_deliveries SET session_id = ? WHERE session_id = ?`,
		`UPDATE channel_deliveries SET member_id = ? WHERE member_id = ?`,
	} {
		res, err := tx.Exec(stmt, newID, oldID)
		if err != nil {
			return false, fmt.Errorf("move the deliveries of %q: %w", oldID, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, fmt.Errorf("move the deliveries of %q: %w", oldID, err)
		}
		moved = moved || n > 0
	}
	return moved, nil
}
