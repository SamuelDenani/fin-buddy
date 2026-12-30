package store

import "fmt"

func (s *Store) ConfigValues() (map[string]string, error) {
	rows, err := s.q().Query("SELECT key, value FROM config")
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scanning config: %w", err)
		}
		values[k] = v
	}
	return values, rows.Err()
}

func (s *Store) SetConfigValue(key, value string) error {
	_, err := s.q().Exec(
		"INSERT INTO config(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
		key, value)
	if err != nil {
		return fmt.Errorf("setting config %q: %w", key, err)
	}
	return nil
}
