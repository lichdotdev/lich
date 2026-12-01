package store

import (
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// Servers returns every remote server in the order they were added.
func (s *Service) Servers() ([]api.ServerConfig, error) {
	rows, err := s.db.Query(`SELECT id, name, destination FROM servers ORDER BY position, rowid`)
	if err != nil {
		return nil, fmt.Errorf("query servers: %w", err)
	}
	defer rows.Close()
	var out []api.ServerConfig
	for rows.Next() {
		var c api.ServerConfig
		if err := rows.Scan(&c.ID, &c.Name, &c.Destination); err != nil {
			return nil, fmt.Errorf("scan server: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveServer writes c, inserting it after the last server when its id is new.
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
