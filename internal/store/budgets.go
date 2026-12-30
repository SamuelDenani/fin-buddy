package store

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

type BudgetRow struct {
	model.Budget
	CategoryName string
}

// SetBudget upserts the budget for a category in a given month.
func (s *Store) SetBudget(categoryID int64, amount money.Money, month string) error {
	_, err := s.q().Exec(
		`INSERT INTO budgets(category_id, amount, month) VALUES(?,?,?)
		 ON CONFLICT(category_id, month) DO UPDATE SET amount = excluded.amount`,
		categoryID, int64(amount), month)
	if err != nil {
		return fmt.Errorf("setting budget: %w", err)
	}
	return nil
}

func (s *Store) ListBudgets(month string) ([]BudgetRow, error) {
	q := `SELECT b.id, b.category_id, b.amount, b.month, c.name
	      FROM budgets b JOIN categories c ON c.id = b.category_id`
	var args []any
	if month != "" {
		q += ` WHERE b.month = ?`
		args = append(args, month)
	}
	q += ` ORDER BY b.month DESC, c.name`
	rows, err := s.q().Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("listing budgets: %w", err)
	}
	defer rows.Close()
	var out []BudgetRow
	for rows.Next() {
		var r BudgetRow
		var amount int64
		if err := rows.Scan(&r.ID, &r.CategoryID, &amount, &r.Month, &r.CategoryName); err != nil {
			return nil, err
		}
		r.Amount = money.Money(amount)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBudget(categoryID int64, month string) error {
	res, err := s.q().Exec(`DELETE FROM budgets WHERE category_id = ? AND month = ?`, categoryID, month)
	if err != nil {
		return fmt.Errorf("deleting budget: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("no budget for that category/month: %w", ErrNotFound)
	}
	return nil
}

// CategoryBudgetActual returns the budget and actual expense spend for one
// category in a month (YYYY-MM). ok is false when no budget is set.
func (s *Store) CategoryBudgetActual(categoryID int64, month string) (budget, actual money.Money, ok bool, err error) {
	var b, a int64
	row := s.q().QueryRow(
		`SELECT b.amount,
		   COALESCE((SELECT SUM(t.amount) FROM transactions t
		             WHERE t.category_id = b.category_id AND t.type = 'expense'
		               AND t.date LIKE ? || '-%'), 0)
		 FROM budgets b WHERE b.category_id = ? AND b.month = ?`,
		month, categoryID, month)
	// The subquery's t.category_id = b.category_id correlates to the single budget
	// row pinned by the outer WHERE b.category_id = ? AND b.month = ?
	switch err = row.Scan(&b, &a); {
	case errors.Is(err, sql.ErrNoRows):
		return 0, 0, false, nil
	case err != nil:
		return 0, 0, false, fmt.Errorf("category budget actual: %w", err)
	}
	return money.Money(b), money.Money(a), true, nil
}
