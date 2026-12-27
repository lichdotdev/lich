package store

import (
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
	rows, err := s.db.Query(`SELECT s.provider_session_id, s.label, s.closed_at
		  FROM sessions me
		  JOIN projects p ON p.id = me.project_id
		  JOIN sessions s ON s.project_id = me.project_id AND s.kind = me.kind AND s.profile = me.profile
		   AND CASE s.path WHEN '' THEN p.path ELSE s.path END = CASE me.path WHEN '' THEN p.path ELSE me.path END
		 WHERE me.id = ? AND s.is_open = 0 AND s.provider_session_id <> ''
		   AND (s.origin_session_id = '' OR s.forked = 1)
		   AND s.id NOT IN (SELECT session_id FROM bots)
		   AND s.id NOT IN (SELECT seat FROM channel_members)
		   AND s.id NOT IN (SELECT seat FROM routines)
		   AND `+newestOfItsConversation+`
		 ORDER BY s.closed_at DESC, s.rowid DESC
		 LIMIT ?`, sessionID, parkedBesideLimit)
	if err != nil {
		return nil, fmt.Errorf("query conversations beside %q: %w", sessionID, err)
	}
	defer rows.Close()
	found := []api.ChatRecentConversation{}
	for rows.Next() {
		var c api.ChatRecentConversation
		if err := rows.Scan(&c.Conversation, &c.Label, &c.ClosedAt); err != nil {
			return nil, fmt.Errorf("scan conversation: %w", err)
		}
		found = append(found, c)
	}
	return found, rows.Err()
}
