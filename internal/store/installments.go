package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/installment"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// InstallmentSummary is a parent installment plus derived display fields.
type InstallmentSummary struct {
	model.Installment
	PaidCount    int
	CategoryName string
	MethodName   string
}

func childTitle(title string, parcelNo, n int) string {
	return fmt.Sprintf("%s (%d/%d)", title, parcelNo, n)
}

// CreateInstallment inserts the parent installment and its N child transactions
// atomically. Parcels are computed via installment.Split so they sum to total.
func (s *Store) CreateInstallment(inst model.Installment) (int64, error) {
	var id int64
	err := s.InTx(func(s *Store) error {
		var err error
		id, err = s.createInstallment(inst)
		return err
	})
	return id, err
}

func (s *Store) createInstallment(inst model.Installment) (int64, error) {
	if inst.NParcels < 1 {
		return 0, fmt.Errorf("parcels must be >= 1")
	}
	parcels := installment.Split(inst.Total, inst.NParcels)
	now := time.Now().Unix()

	res, err := s.q().Exec(
		`INSERT INTO installments(total, n_parcels, category_id, method_id, title, note, start_date, created_at)
		 VALUES(?,?,?,?,?,?,?,?)`,
		int64(inst.Total), inst.NParcels, inst.CategoryID, inst.MethodID, inst.Title, nullStr(&inst.Note), inst.StartDate, now)
	if err != nil {
		return 0, fmt.Errorf("creating installment: %w", err)
	}
	instID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	for i := 0; i < inst.NParcels; i++ {
		date, err := dates.AddMonths(inst.StartDate, i)
		if err != nil {
			return 0, fmt.Errorf("computing parcel date: %w", err)
		}
		parcelNo := i + 1
		if _, err := s.q().Exec(
			`INSERT INTO transactions(type, amount, category_id, method_id, title, note, date, installment_id, parcel_no, created_at)
			 VALUES('expense',?,?,?,?,?,?,?,?,?)`,
			int64(parcels[i]), inst.CategoryID, inst.MethodID, childTitle(inst.Title, parcelNo, inst.NParcels),
			nullStr(&inst.Note), date, instID, parcelNo, now); err != nil {
			return 0, fmt.Errorf("creating parcel %d: %w", parcelNo, err)
		}
	}
	return instID, nil
}

func (s *Store) ListInstallments() ([]InstallmentSummary, error) {
	rows, err := s.q().Query(
		`SELECT i.id, i.total, i.n_parcels, i.category_id, i.method_id, i.title, COALESCE(i.note,''), i.start_date, i.created_at,
		        c.name, m.name,
		        (SELECT COUNT(*) FROM transactions t WHERE t.installment_id = i.id AND t.paid_at IS NOT NULL)
		 FROM installments i
		 JOIN categories c ON c.id = i.category_id
		 JOIN payment_methods m ON m.id = i.method_id
		 ORDER BY i.created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("listing installments: %w", err)
	}
	defer rows.Close()
	var out []InstallmentSummary
	for rows.Next() {
		var r InstallmentSummary
		var total int64
		if err := rows.Scan(&r.ID, &total, &r.NParcels, &r.CategoryID, &r.MethodID, &r.Title, &r.Note,
			&r.StartDate, &r.CreatedAt, &r.CategoryName, &r.MethodName, &r.PaidCount); err != nil {
			return nil, err
		}
		r.Total = money.Money(total)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetInstallment(id int64) (model.Installment, error) {
	var inst model.Installment
	var total int64
	var note sql.NullString
	err := s.q().QueryRow(
		`SELECT id, total, n_parcels, category_id, method_id, title, note, start_date, created_at
		 FROM installments WHERE id = ?`, id).
		Scan(&inst.ID, &total, &inst.NParcels, &inst.CategoryID, &inst.MethodID, &inst.Title, &note, &inst.StartDate, &inst.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return inst, fmt.Errorf("installment #%d: %w", id, ErrNotFound)
	}
	if err != nil {
		return inst, err
	}
	inst.Total = money.Money(total)
	if note.Valid {
		inst.Note = note.String
	}
	return inst, nil
}

func (s *Store) InstallmentChildren(id int64) ([]model.Transaction, error) {
	rows, err := s.q().Query(txSelect+" WHERE t.installment_id = ? ORDER BY t.parcel_no", id)
	if err != nil {
		return nil, fmt.Errorf("listing installment children: %w", err)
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

// PayNextParcel marks the earliest unpaid parcel as paid, keeping the paid
// parcels as a contiguous prefix (which keeps EditInstallment correct).
func (s *Store) PayNextParcel(instID int64) (int, money.Money, error) {
	if _, err := s.GetInstallment(instID); err != nil {
		return 0, 0, err
	}
	var txID int64
	var parcelNo int
	var amt int64
	err := s.q().QueryRow(
		`SELECT id, parcel_no, amount FROM transactions
		 WHERE installment_id = ? AND paid_at IS NULL ORDER BY parcel_no LIMIT 1`, instID).
		Scan(&txID, &parcelNo, &amt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, refuse("installment #%d: all parcels already paid", instID)
	}
	if err != nil {
		return 0, 0, err
	}
	if _, err := s.q().Exec(`UPDATE transactions SET paid_at = ? WHERE id = ?`, time.Now().Unix(), txID); err != nil {
		return 0, 0, fmt.Errorf("marking parcel paid: %w", err)
	}
	return parcelNo, money.Money(amt), nil
}

// EditInstallment changes total and/or parcel count, preserving paid parcels and
// redistributing the remainder across the unpaid ones.
func (s *Store) EditInstallment(id int64, newTotal money.Money, newN int) error {
	return s.InTx(func(s *Store) error { return s.editInstallment(id, newTotal, newN) })
}

func (s *Store) editInstallment(id int64, newTotal money.Money, newN int) error {
	inst, err := s.GetInstallment(id)
	if err != nil {
		return err
	}
	children, err := s.InstallmentChildren(id)
	if err != nil {
		return err
	}
	var paidAmounts []money.Money
	for _, ch := range children {
		if ch.PaidAt != nil {
			paidAmounts = append(paidAmounts, ch.Amount)
		}
	}
	paidCount := len(paidAmounts)
	if newN < paidCount {
		return refuse("cannot reduce to %d parcels: %d already paid", newN, paidCount)
	}
	unpaidCount := newN - paidCount
	newUnpaid, err := installment.RedistributeUnpaid(newTotal, paidAmounts, unpaidCount)
	if err != nil {
		return refuse("%s", err)
	}

	if _, err := s.q().Exec(`DELETE FROM transactions WHERE installment_id = ? AND paid_at IS NULL`, id); err != nil {
		return fmt.Errorf("clearing unpaid parcels: %w", err)
	}
	// Re-title the preserved paid parcels with the new denominator.
	for _, ch := range children {
		if ch.PaidAt != nil && ch.ParcelNo != nil {
			if _, err := s.q().Exec(`UPDATE transactions SET title = ? WHERE id = ?`,
				childTitle(inst.Title, *ch.ParcelNo, newN), ch.ID); err != nil {
				return fmt.Errorf("re-titling paid parcel: %w", err)
			}
		}
	}
	now := time.Now().Unix()
	for j := 0; j < unpaidCount; j++ {
		parcelNo := paidCount + 1 + j
		date, err := dates.AddMonths(inst.StartDate, parcelNo-1)
		if err != nil {
			return err
		}
		if _, err := s.q().Exec(
			`INSERT INTO transactions(type, amount, category_id, method_id, title, note, date, installment_id, parcel_no, created_at)
			 VALUES('expense',?,?,?,?,?,?,?,?,?)`,
			int64(newUnpaid[j]), inst.CategoryID, inst.MethodID, childTitle(inst.Title, parcelNo, newN),
			nullStr(&inst.Note), date, id, parcelNo, now); err != nil {
			return fmt.Errorf("recreating parcel %d: %w", parcelNo, err)
		}
	}
	if _, err := s.q().Exec(`UPDATE installments SET total = ?, n_parcels = ? WHERE id = ?`, int64(newTotal), newN, id); err != nil {
		return fmt.Errorf("updating installment: %w", err)
	}
	return nil
}

func (s *Store) DeleteInstallment(id int64) error {
	return s.InTx(func(s *Store) error { return s.deleteInstallment(id) })
}

func (s *Store) deleteInstallment(id int64) error {
	if _, err := s.q().Exec(`DELETE FROM transactions WHERE installment_id = ?`, id); err != nil {
		return fmt.Errorf("deleting parcels: %w", err)
	}
	res, err := s.q().Exec(`DELETE FROM installments WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting installment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("installment #%d: %w", id, ErrNotFound)
	}
	return nil
}
