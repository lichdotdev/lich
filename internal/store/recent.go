package store

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// parkedBesideLimit is how many conversations are read for the few a new chat
// offers, the ones its provider pruned left out after.
const parkedBesideLimit = 20

// ParkedBeside is the closed conversations of session id's own provider,
// profile and folder, the last closed first. A bot's and a channel seat's are
// theirs and stay out, as does one a bot or another agent opened. A fork names
// the session it came from too and stays: the row cannot tell the person's own
// from an agent's.
func (s *Service) ParkedBeside(sessionID string) ([]api.ChatRecentConversation, error) {
	var projectID, kind, profile, dir string
	err := s.db.QueryRow(`SELECT me.project_id, me.kind, me.profile, CASE me.path WHEN '' THEN p.path ELSE me.path END
		  FROM sessions me JOIN projects p ON p.id = me.project_id WHERE me.id = ?`, sessionID).
		Scan(&projectID, &kind, &profile, &dir)
	if errors.Is(err, sql.ErrNoRows) {
		return []api.ChatRecentConversation{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read session %q: %w", sessionID, err)
	}
	return s.parked(projectID, kind, profile, dir)
}

// ParkedFor is ParkedBeside for the session a project with none would open:
// kind in the project's own checkout, in the profile it would be born in. It
// answers that checkout too.
func (s *Service) ParkedFor(projectID, kind string) ([]api.ChatRecentConversation, string, error) {
	var dir string
	if err := s.db.QueryRow(`SELECT path FROM projects WHERE id = ?`, projectID).Scan(&dir); err != nil {
		return nil, "", fmt.Errorf("read project %q: %w", projectID, err)
	}
	found, err := s.parked(projectID, kind, s.bornProfile(kind, projectID), dir)
	return found, dir, err
}

func (s *Service) parked(projectID, kind, profile, dir string) ([]api.ChatRecentConversation, error) {
	rows, err := s.db.Query(`SELECT s.id, s.provider_session_id, s.label, s.closed_at
		  FROM sessions s JOIN projects p ON p.id = s.project_id
		 WHERE s.project_id = ? AND s.kind = ? AND s.profile = ?
		   AND CASE s.path WHEN '' THEN p.path ELSE s.path END = ?
		   AND s.is_open = 0 AND s.provider_session_id <> ''
		   AND (s.origin_session_id = '' OR s.forked = 1)
		   AND s.id NOT IN (SELECT session_id FROM bots)
		   AND s.id NOT IN (SELECT seat FROM channel_members)
		   AND s.id NOT IN (SELECT seat FROM routines)
		   AND `+newestOfItsConversation+`
		 ORDER BY s.closed_at DESC, s.rowid DESC
		 LIMIT ?`, projectID, kind, profile, dir, parkedBesideLimit)
	if err != nil {
		return nil, fmt.Errorf("query conversations of %q: %w", projectID, err)
	}
	defer rows.Close()
	found := []api.ChatRecentConversation{}
	for rows.Next() {
		var c api.ChatRecentConversation
		if err := rows.Scan(&c.SessionID, &c.Conversation, &c.Label, &c.ClosedAt); err != nil {
			return nil, fmt.Errorf("scan conversation: %w", err)
		}
		found = append(found, c)
	}
	return found, rows.Err()
}
