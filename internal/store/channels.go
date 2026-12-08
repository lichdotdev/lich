package store

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// Channels returns every channel of an open project, with its members and
// what the person and each member have not read.
func (s *Service) Channels() ([]api.Channel, error) {
	rows, err := s.db.Query(
		`SELECT c.id, c.project_id, c.name, c.topic, c.first_member,
		        (SELECT COUNT(*) FROM channel_messages m WHERE m.channel_id = c.id AND m.id > c.person_read AND m.author != ''),
		        COALESCE((SELECT MAX(at) FROM channel_messages m WHERE m.channel_id = c.id), 0)
		   FROM channels c JOIN projects p ON p.id = c.project_id
		  WHERE p.is_open = 1 ORDER BY c.name`)
	if err != nil {
		return nil, fmt.Errorf("query channels: %w", err)
	}
	var out []api.Channel
	for rows.Next() {
		var c api.Channel
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Name, &c.Topic, &c.First, &c.Unread, &c.LastAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan channel: %w", err)
		}
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Members are read after the channels are drained: the store holds one
	// connection, and a query inside the loop would wait on the loop's own.
	for i := range out {
		if out[i].Members, err = s.channelMembers(out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) channelMembers(channelID string) ([]api.ChannelMember, error) {
	rows, err := s.db.Query(
		`SELECT cm.session_id, COALESCE(s.label, ''),
		        (SELECT COUNT(*) FROM channel_messages m WHERE m.channel_id = cm.channel_id AND m.id > cm.read_id AND m.author != cm.session_id)
		   FROM channel_members cm LEFT JOIN sessions s ON s.id = cm.session_id
		  WHERE cm.channel_id = ? ORDER BY s.label`, channelID)
	if err != nil {
		return nil, fmt.Errorf("query channel members: %w", err)
	}
	defer rows.Close()
	var out []api.ChannelMember
	for rows.Next() {
		var m api.ChannelMember
		if err := rows.Scan(&m.SessionID, &m.Label, &m.Unread); err != nil {
			return nil, fmt.Errorf("scan channel member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveChannel writes a channel and sets its members to exactly members,
// keeping what a member that stays has read.
func (s *Service) SaveChannel(c api.SaveChannelOptions) error {
	return s.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			`INSERT INTO channels (id, project_id, name, topic, first_member) VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT (id) DO UPDATE SET name = excluded.name, topic = excluded.topic, first_member = excluded.first_member`,
			c.ID, c.ProjectID, c.Name, c.Topic, c.First)
		if err != nil {
			return fmt.Errorf("save channel %q: %w", c.Name, err)
		}
		if _, err := tx.Exec(`DELETE FROM channel_members WHERE channel_id = ? AND session_id NOT IN (SELECT value FROM json_each(?))`,
			c.ID, jsonList(c.Members)); err != nil {
			return fmt.Errorf("drop channel members: %w", err)
		}
		for _, id := range c.Members {
			// A new member starts at the end of the thread: what was said before
			// it joined is there to read, not news to be woken for.
			if _, err := tx.Exec(
				`INSERT INTO channel_members (channel_id, session_id, read_id)
				 VALUES (?, ?, COALESCE((SELECT MAX(id) FROM channel_messages WHERE channel_id = ?), 0))
				 ON CONFLICT DO NOTHING`, c.ID, id, c.ID); err != nil {
				return fmt.Errorf("add channel member: %w", err)
			}
		}
		return nil
	})
}

// DeleteChannel removes a channel and its thread.
func (s *Service) DeleteChannel(id string) error {
	if _, err := s.db.Exec(`DELETE FROM channels WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete channel: %w", err)
	}
	return nil
}

// AddMessage appends m to its channel and returns its id. The person writes
// from the open channel, so their line marks it read; an agent can post
// without having read, and its unread count leaves its own lines out.
func (s *Service) AddMessage(m api.ChannelMessage) (int64, error) {
	var id int64
	err := s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			`INSERT INTO channel_messages (channel_id, author, author_label, at, kind, text, recipient)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`, m.ChannelID, m.Author, m.AuthorLabel, m.At, m.Kind, m.Text, m.To)
		if err != nil {
			return fmt.Errorf("add channel message: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if m.Author != "" {
			return nil
		}
		_, err = tx.Exec(`UPDATE channels SET person_read = ? WHERE id = ?`, id, m.ChannelID)
		return err
	})
	return id, err
}

const messageColumns = `id, channel_id, author, author_label, at, kind, text, recipient`

func (s *Service) queryMessages(query string, args ...any) ([]api.ChannelMessage, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query channel messages: %w", err)
	}
	defer rows.Close()
	var out []api.ChannelMessage
	for rows.Next() {
		var m api.ChannelMessage
		if err := rows.Scan(&m.ID, &m.ChannelID, &m.Author, &m.AuthorLabel, &m.At, &m.Kind, &m.Text, &m.To); err != nil {
			return nil, fmt.Errorf("scan channel message: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Messages is a page of a channel, oldest first: the limit messages before
// id before, or the newest when before is 0.
func (s *Service) Messages(channelID string, before int64, limit int) ([]api.ChannelMessage, error) {
	if before == 0 {
		before = 1<<63 - 1
	}
	out, err := s.queryMessages(`SELECT `+messageColumns+` FROM channel_messages
		WHERE channel_id = ? AND id < ? ORDER BY id DESC LIMIT ?`, channelID, before, limit)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, err
}

// TakeUnread returns what a member has not read, at most limit of the newest,
// and marks the whole thread read for it.
func (s *Service) TakeUnread(channelID, sessionID string, limit int) ([]api.ChannelMessage, error) {
	out, err := s.queryMessages(`SELECT `+messageColumns+` FROM channel_messages
		WHERE channel_id = ? AND id > (SELECT read_id FROM channel_members WHERE channel_id = ? AND session_id = ?)
		ORDER BY id DESC LIMIT ?`, channelID, channelID, sessionID, limit)
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	_, err = s.db.Exec(`UPDATE channel_members SET read_id = COALESCE((SELECT MAX(id) FROM channel_messages WHERE channel_id = ?), 0)
		WHERE channel_id = ? AND session_id = ?`, channelID, channelID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("mark channel read: %w", err)
	}
	return out, nil
}

// MarkPersonRead marks a whole channel read for the person.
func (s *Service) MarkPersonRead(channelID string) error {
	_, err := s.db.Exec(`UPDATE channels SET person_read = COALESCE((SELECT MAX(id) FROM channel_messages WHERE channel_id = ?), 0)
		WHERE id = ?`, channelID, channelID)
	if err != nil {
		return fmt.Errorf("mark channel read: %w", err)
	}
	return nil
}

// jsonList is ids as a JSON array, for json_each: one bound parameter for a
// list of any length.
func jsonList(ids []string) string {
	if ids == nil {
		ids = []string{}
	}
	raw, _ := json.Marshal(ids) // a []string always marshals
	return string(raw)
}
