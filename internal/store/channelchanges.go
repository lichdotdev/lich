package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// ChannelChange is one file of a worked line's turn as it is kept: what the
// thread carries of it, and the diffs read only when its row is opened.
type ChannelChange struct {
	api.ChannelChange
	api.ChannelDiff
}

// AddWorked appends the worked line m with the files its turn changed, and
// returns its id.
func (s *Service) AddWorked(m api.ChannelMessage, changes []ChannelChange) (int64, error) {
	var id int64
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		if id, err = insertMessage(tx, m); err != nil {
			return err
		}
		for i, c := range changes {
			if _, err := tx.Exec(`INSERT INTO channel_changes (message_id, position, path, added, removed, diffs, unplaced, cut)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, i, c.Path, c.Added, c.Removed, jsonList(c.Diffs), c.Unplaced, c.Cut); err != nil {
				return fmt.Errorf("add a channel change: %w", err)
			}
		}
		return nil
	})
	return id, err
}

// addChanges puts on each worked line of msgs the files its turn changed.
func (s *Service) addChanges(msgs []api.ChannelMessage) error {
	at := map[int64]int{}
	ids := []int64{}
	for i, m := range msgs {
		if m.Kind == api.MessageWorked {
			at[m.ID] = i
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	list, _ := json.Marshal(ids) // a []int64 always marshals
	rows, err := s.db.Query(`SELECT message_id, path, added, removed FROM channel_changes
		WHERE message_id IN (SELECT value FROM json_each(?)) ORDER BY message_id, position`, string(list))
	if err != nil {
		return fmt.Errorf("query channel changes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c api.ChannelChange
		if err := rows.Scan(&id, &c.Path, &c.Added, &c.Removed); err != nil {
			return fmt.Errorf("scan a channel change: %w", err)
		}
		msgs[at[id]].Changes = append(msgs[at[id]].Changes, c)
	}
	return rows.Err()
}

// ChannelDiff is the diffs kept of one file of a worked line of channel o.ID.
func (s *Service) ChannelDiff(o api.ChannelDiffOptions) (api.ChannelDiff, error) {
	var d api.ChannelDiff
	var diffs string
	err := s.db.QueryRow(`SELECT c.diffs, c.unplaced, c.cut FROM channel_changes c
		JOIN channel_messages m ON m.id = c.message_id
		WHERE m.channel_id = ? AND c.message_id = ? AND c.path = ?`, o.ID, o.MessageID, o.Path).Scan(&diffs, &d.Unplaced, &d.Cut)
	if errors.Is(err, sql.ErrNoRows) {
		return d, fmt.Errorf("no changes to %q in that message", o.Path)
	}
	if err != nil {
		return d, fmt.Errorf("read a channel change: %w", err)
	}
	if err := json.Unmarshal([]byte(diffs), &d.Diffs); err != nil {
		return d, fmt.Errorf("read a channel change's diffs: %w", err)
	}
	return d, nil
}
