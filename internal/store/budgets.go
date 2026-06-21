package store

import (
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
	_, err := s.DB.Exec(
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
	rows, err := s.DB.Query(q, args...)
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
	res, err := s.DB.Exec(`DELETE FROM budgets WHERE category_id = ? AND month = ?`, categoryID, month)
	if err != nil {
		return fmt.Errorf("deleting budget: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("no budget for that category/month: %w", ErrNotFound)
	}
	return nil
}
