package store

import (
	"fmt"
	"time"

	"github.com/lichdotdev/lich/api"
)

// Servers returns every remote server in the order they were added.
func (s *Service) Servers() ([]api.ServerConfig, error) {
	rows, err := s.db.Query(`SELECT id, name, destination, seen_at, seen_version, reconnect FROM servers ORDER BY position, rowid`)
	if err != nil {
		return nil, fmt.Errorf("query servers: %w", err)
	}
	defer rows.Close()
	var out []api.ServerConfig
	for rows.Next() {
		var c api.ServerConfig
		var seenAt int64
		if err := rows.Scan(&c.ID, &c.Name, &c.Destination, &seenAt, &c.Seen.Version, &c.Reconnect); err != nil {
			return nil, fmt.Errorf("scan server: %w", err)
		}
		if seenAt != 0 {
			c.Seen.At = time.UnixMilli(seenAt)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveServer writes c's name and destination, inserting it after the last server when its id is new.
func (s *Service) SaveServer(c api.ServerConfig) error {
	_, err := s.db.Exec(
		`INSERT INTO servers (id, name, destination, position)
		 VALUES (?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM servers))
		 ON CONFLICT (id) DO UPDATE SET name = excluded.name, destination = excluded.destination`,
		c.ID, c.Name, c.Destination,
	)
	if err != nil {
		return fmt.Errorf("save server %q: %w", c.Name, err)
	}
	return nil
}

// DeleteServer removes server id. One that is already gone is not an error.
func (s *Service) DeleteServer(id string) error {
	if _, err := s.db.Exec(`DELETE FROM servers WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete server: %w", err)
	}
	return nil
}

// ServerConnected records server id as reached, as seen says, and to connect
// again when lich starts.
func (s *Service) ServerConnected(id string, seen api.ServerSeen) error {
	if _, err := s.db.Exec(`UPDATE servers SET seen_at = ?, seen_version = ?, reconnect = 1 WHERE id = ?`,
		seen.At.UnixMilli(), seen.Version, id); err != nil {
		return fmt.Errorf("record server connected: %w", err)
	}
	return nil
}

// ServerLeft records server id as disconnected on purpose: lich leaves it
// disconnected when it starts.
func (s *Service) ServerLeft(id string) error {
	if _, err := s.db.Exec(`UPDATE servers SET reconnect = 0 WHERE id = ?`, id); err != nil {
		return fmt.Errorf("record server disconnected: %w", err)
	}
	return nil
}
