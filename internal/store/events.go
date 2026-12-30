package store

import (
	"database/sql"
	"fmt"
)

// Event is one change to the ledger: who made it, through which tool, and the
// target as JSON before and after. An empty side means the target did not exist.
type Event struct {
	ID     int64
	At     int64
	Actor  string
	Tool   string
	Target string // "entry:12"
	Before string
	After  string
}

func (s *Store) AppendEvent(e Event) error {
	_, err := s.q().Exec(
		`INSERT INTO events(at, actor, tool, target, before, after) VALUES(?,?,?,?,?,?)`,
		e.At, e.Actor, e.Tool, e.Target, nullStr(&e.Before), nullStr(&e.After))
	if err != nil {
		return fmt.Errorf("recording event: %w", err)
	}
	return nil
}

// ListEvents returns every event, oldest first.
func (s *Store) ListEvents() ([]Event, error) {
	rows, err := s.q().Query(`SELECT id, at, actor, tool, target, before, after FROM events ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("listing events: %w", err)
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var before, after sql.NullString
		if err := rows.Scan(&e.ID, &e.At, &e.Actor, &e.Tool, &e.Target, &before, &after); err != nil {
			return nil, err
		}
		e.Before, e.After = before.String, after.String
		out = append(out, e)
	}
	return out, rows.Err()
}
