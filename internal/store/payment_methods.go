package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/model"
)

// ErrNotFound is returned when a lookup matches no row.
var ErrNotFound = errors.New("not found")

func nullInt(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}

func intPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func (s *Store) CreatePaymentMethod(m model.PaymentMethod) (int64, error) {
	res, err := s.q().Exec(
		`INSERT INTO payment_methods(name, kind, closing_day, due_day, active, created_at)
		 VALUES(?, ?, ?, ?, ?, ?)`,
		m.Name, string(m.Kind), nullInt(m.ClosingDay), nullInt(m.DueDay), boolToInt(m.Active), time.Now().Unix())
	if err != nil {
		return 0, fmt.Errorf("creating payment method: %w", err)
	}
	return res.LastInsertId()
}

func scanPaymentMethod(row interface{ Scan(...any) error }) (model.PaymentMethod, error) {
	var m model.PaymentMethod
	var kind string
	var closing, due sql.NullInt64
	var active int
	if err := row.Scan(&m.ID, &m.Name, &kind, &closing, &due, &active, &m.CreatedAt); err != nil {
		return m, err
	}
	m.Kind = model.MethodKind(kind)
	m.ClosingDay = intPtr(closing)
	m.DueDay = intPtr(due)
	m.Active = active != 0
	return m, nil
}

func (s *Store) ListPaymentMethods(includeInactive bool) ([]model.PaymentMethod, error) {
	q := `SELECT id, name, kind, closing_day, due_day, active, created_at FROM payment_methods`
	if !includeInactive {
		q += ` WHERE active = 1`
	}
	q += ` ORDER BY name`
	rows, err := s.q().Query(q)
	if err != nil {
		return nil, fmt.Errorf("listing payment methods: %w", err)
	}
	defer rows.Close()
	var out []model.PaymentMethod
	for rows.Next() {
		m, err := scanPaymentMethod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetPaymentMethodByName(name string) (model.PaymentMethod, error) {
	row := s.q().QueryRow(
		`SELECT id, name, kind, closing_day, due_day, active, created_at
		 FROM payment_methods WHERE name = ?`, name)
	m, err := scanPaymentMethod(row)
	if errors.Is(err, sql.ErrNoRows) {
		return m, fmt.Errorf("payment method %q: %w", name, ErrNotFound)
	}
	return m, err
}

func (s *Store) UpdatePaymentMethod(m model.PaymentMethod) error {
	_, err := s.q().Exec(
		`UPDATE payment_methods SET name=?, kind=?, closing_day=?, due_day=?, active=? WHERE id=?`,
		m.Name, string(m.Kind), nullInt(m.ClosingDay), nullInt(m.DueDay), boolToInt(m.Active), m.ID)
	if err != nil {
		return fmt.Errorf("updating payment method: %w", err)
	}
	return nil
}

func (s *Store) DeletePaymentMethod(name string) error {
	res, err := s.q().Exec(`DELETE FROM payment_methods WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("deleting payment method: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("payment method %q: %w", name, ErrNotFound)
	}
	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
