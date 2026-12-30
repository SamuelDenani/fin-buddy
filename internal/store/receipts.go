package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// Receipt is the reply a write gave, kept under the key its caller chose.
type Receipt struct {
	Key     string
	At      int64
	Request string // what was asked, to tell a repeat from a reused key
	Reply   string
}

// GetReceipt reports false when the key was never used.
func (s *Store) GetReceipt(key string) (Receipt, bool, error) {
	r := Receipt{Key: key}
	err := s.q().QueryRow(`SELECT at, request, reply FROM receipts WHERE key = ?`, key).Scan(&r.At, &r.Request, &r.Reply)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, fmt.Errorf("reading receipt: %w", err)
	}
	return r, true, nil
}

// SaveReceipt also drops those older than keepSince.
func (s *Store) SaveReceipt(r Receipt, keepSince int64) error {
	if _, err := s.q().Exec(`DELETE FROM receipts WHERE at < ?`, keepSince); err != nil {
		return fmt.Errorf("dropping old receipts: %w", err)
	}
	if _, err := s.q().Exec(`INSERT INTO receipts(key, at, request, reply) VALUES(?,?,?,?)`,
		r.Key, r.At, r.Request, r.Reply); err != nil {
		return fmt.Errorf("saving receipt: %w", err)
	}
	return nil
}
