package store

import "fmt"

// ChannelWait is a member waiting in a channel on On, "" the person, since its
// post Post. Since is unix seconds.
type ChannelWait struct {
	ChannelID, Member, On, Left string
	Post, Since, Root           int64
	Chased                      int
	// Text is the post's, read off its message and never written here.
	Text string
}

// ChannelWaits is every wait kept.
func (s *Service) ChannelWaits() ([]ChannelWait, error) {
	rows, err := s.db.Query(`SELECT w.channel_id, w.member, w.waiting_on, w.left_name, w.post_id, w.since, w.root, w.chased, COALESCE(m.text, '')
		FROM channel_waits w LEFT JOIN channel_messages m ON m.id = w.post_id`)
	if err != nil {
		return nil, fmt.Errorf("read channel waits: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []ChannelWait
	for rows.Next() {
		var w ChannelWait
		if err := rows.Scan(&w.ChannelID, &w.Member, &w.On, &w.Left, &w.Post, &w.Since, &w.Root, &w.Chased, &w.Text); err != nil {
			return nil, fmt.Errorf("read channel waits: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// SetChannelWait writes w over the member's wait in the channel.
func (s *Service) SetChannelWait(w ChannelWait) error {
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO channel_waits (channel_id, member, waiting_on, left_name, post_id, since, root, chased)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, w.ChannelID, w.Member, w.On, w.Left, w.Post, w.Since, w.Root, w.Chased); err != nil {
		return fmt.Errorf("write a channel wait: %w", err)
	}
	return nil
}

// DropChannelWait ends member's wait in channelID, if it has one.
func (s *Service) DropChannelWait(channelID, member string) error {
	if _, err := s.db.Exec(`DELETE FROM channel_waits WHERE channel_id = ? AND member = ?`, channelID, member); err != nil {
		return fmt.Errorf("drop a channel wait: %w", err)
	}
	return nil
}
