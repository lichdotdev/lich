package store

import "fmt"

// A session's turn column says whether lich ended with a turn running there.
// The terminal service marks a turn open and over as it happens, and the next
// start reads what was left open as cut (CutOpenTurns): nothing written on the
// way out is trusted, so a crash and a quit read the same.

// MarkTurn records that a turn opened in a session, or that it ended. Opening
// one takes down the mark of a turn cut before it, and cut says it did.
func (s *Service) MarkTurn(sessionID string, open bool) (cut bool, err error) {
	if !open {
		_, err := s.setTurn(sessionID, "open", "")
		return false, err
	}
	if cut, err = s.setTurn(sessionID, "cut", ""); err != nil {
		return false, err
	}
	_, err = s.setTurn(sessionID, "", "open")
	return cut, err
}

// TakeCut takes down a session's cut mark and reports whether it was up: of
// two callers about to continue the same turn, one gets it.
func (s *Service) TakeCut(sessionID string) (bool, error) {
	return s.setTurn(sessionID, "cut", "")
}

// PutCut puts back the mark TakeCut took, unless a turn opened since, and
// reports whether it did.
func (s *Service) PutCut(sessionID string) (bool, error) {
	return s.setTurn(sessionID, "", "cut")
}

func (s *Service) setTurn(sessionID, from, to string) (bool, error) {
	res, err := s.db.Exec(`UPDATE sessions SET turn = ? WHERE id = ? AND turn = ?`, to, sessionID, from)
	if err != nil {
		return false, fmt.Errorf("mark the turn of session %q: %w", sessionID, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CutOpenTurns marks every turn the last run left open as cut. Called once,
// by the lich that holds the port: a second launch opens this database too,
// beside the lich whose turns are running.
//
// Only a session the person can continue is marked: open, an agent's, with a
// conversation on record, and not lean, which is a channel seat or a routine's
// session, hidden from the sidebar and woken by lich itself. None of them
// finished, so none is left unread.
func (s *Service) CutOpenTurns() error {
	if _, err := s.db.Exec(`
UPDATE sessions SET unread = 0, turn = CASE
    WHEN is_open = 1 AND kind != ? AND provider_session_id != '' AND lean = 0 THEN 'cut'
    ELSE '' END
 WHERE turn = 'open'`, kindShell); err != nil {
		return fmt.Errorf("mark the turns the last run cut: %w", err)
	}
	return nil
}
