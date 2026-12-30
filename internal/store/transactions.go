package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// TxFilter narrows a transaction listing. Zero-value fields are ignored.
type TxFilter struct {
	From       string // YYYY-MM-DD inclusive
	To         string // YYYY-MM-DD inclusive
	Month      string // YYYY-MM (shorthand for a calendar month)
	CategoryID *int64
	MethodID   *int64
	Type       model.TxType
	Limit      int
}

func (s *Store) CreateTransaction(t model.Transaction) (int64, error) {
	res, err := s.q().Exec(
		`INSERT INTO transactions(type, amount, category_id, method_id, title, note, date,
		   installment_id, parcel_no, paid_at, recurring_id, occurrence_date, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		string(t.Type), int64(t.Amount), t.CategoryID, nullInt64(t.MethodID), t.Title, t.Note, t.Date,
		nullInt64(t.InstallmentID), nullInt(t.ParcelNo), nullInt64(t.PaidAt),
		nullInt64(t.RecurringID), nullStr(t.OccurrenceDate), nowOrCreated(t.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("creating transaction: %w", err)
	}
	return res.LastInsertId()
}

const txSelect = `SELECT t.id, t.type, t.amount, t.category_id, t.method_id, t.title, t.note, t.date,
	t.installment_id, t.parcel_no, t.paid_at, t.recurring_id, t.occurrence_date, t.created_at,
	c.name, COALESCE(m.name, '')
	FROM transactions t
	JOIN categories c ON c.id = t.category_id
	LEFT JOIN payment_methods m ON m.id = t.method_id`

func scanTx(row interface{ Scan(...any) error }) (model.Transaction, error) {
	var t model.Transaction
	var typ string
	var amount int64
	var methodID, instID, paidAt, recID sql.NullInt64
	var parcelNo sql.NullInt64
	var note sql.NullString
	var occ sql.NullString
	if err := row.Scan(&t.ID, &typ, &amount, &t.CategoryID, &methodID, &t.Title, &note, &t.Date,
		&instID, &parcelNo, &paidAt, &recID, &occ, &t.CreatedAt, &t.CategoryName, &t.MethodName); err != nil {
		return t, err
	}
	t.Type = model.TxType(typ)
	t.Amount = money.Money(amount)
	t.MethodID = ptrInt64(methodID)
	t.InstallmentID = ptrInt64(instID)
	t.PaidAt = ptrInt64(paidAt)
	t.RecurringID = ptrInt64(recID)
	t.OccurrenceDate = ptrStr(occ)
	if note.Valid {
		t.Note = note.String
	}
	t.ParcelNo = intPtr(parcelNo)
	return t, nil
}

func (s *Store) ListTransactions(f TxFilter) ([]model.Transaction, error) {
	var where []string
	var args []any
	if f.Month != "" {
		where = append(where, "t.date LIKE ?")
		args = append(args, f.Month+"-%")
	}
	if f.From != "" {
		where = append(where, "t.date >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "t.date <= ?")
		args = append(args, f.To)
	}
	if f.CategoryID != nil {
		where = append(where, "t.category_id = ?")
		args = append(args, *f.CategoryID)
	}
	if f.MethodID != nil {
		where = append(where, "t.method_id = ?")
		args = append(args, *f.MethodID)
	}
	if f.Type != "" {
		where = append(where, "t.type = ?")
		args = append(args, string(f.Type))
	}

	q := txSelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY t.date DESC, t.id DESC"
	if f.Limit > 0 {
		q += " LIMIT ?"
		args = append(args, f.Limit)
	}

	rows, err := s.q().Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("listing transactions: %w", err)
	}
	defer rows.Close()
	var out []model.Transaction
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTransaction(id int64) (model.Transaction, error) {
	row := s.q().QueryRow(txSelect+" WHERE t.id = ?", id)
	t, err := scanTx(row)
	if errors.Is(err, sql.ErrNoRows) {
		return t, fmt.Errorf("transaction #%d: %w", id, ErrNotFound)
	}
	return t, err
}

// UpdateTransaction updates the user-editable fields of a plain transaction.
func (s *Store) UpdateTransaction(t model.Transaction) error {
	_, err := s.q().Exec(
		`UPDATE transactions SET type=?, amount=?, category_id=?, method_id=?, title=?, note=?, date=? WHERE id=?`,
		string(t.Type), int64(t.Amount), t.CategoryID, nullInt64(t.MethodID), t.Title, t.Note, t.Date, t.ID)
	if err != nil {
		return fmt.Errorf("updating transaction: %w", err)
	}
	return nil
}

// DeleteTransaction removes a transaction. A single installment parcel is
// refused: without it the remaining parcels would not sum to the total.
func (s *Store) DeleteTransaction(id int64) error {
	t, err := s.GetTransaction(id)
	if err != nil {
		return err
	}
	if t.InstallmentID != nil {
		return fmt.Errorf("transaction #%d is an installment parcel — delete the whole purchase with `fin installment rm %d`", id, *t.InstallmentID)
	}
	res, err := s.q().Exec(`DELETE FROM transactions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting transaction: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("transaction #%d: %w", id, ErrNotFound)
	}
	return nil
}
