package store

import (
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// CategoryTotal is a per-category sum for a period.
type CategoryTotal struct {
	CategoryID   int64
	CategoryName string
	Total        money.Money
}

// CategoryTotals sums transactions of a given type per category within
// [from, to] (inclusive YYYY-MM-DD), largest first.
func (s *Store) CategoryTotals(from, to string, typ model.TxType) ([]CategoryTotal, error) {
	rows, err := s.q().Query(
		`SELECT c.id, c.name, COALESCE(SUM(t.amount), 0) AS total
		 FROM transactions t JOIN categories c ON c.id = t.category_id
		 WHERE t.type = ? AND t.date >= ? AND t.date <= ?
		 GROUP BY c.id, c.name
		 ORDER BY total DESC`, string(typ), from, to)
	if err != nil {
		return nil, fmt.Errorf("category totals: %w", err)
	}
	defer rows.Close()
	var out []CategoryTotal
	for rows.Next() {
		var ct CategoryTotal
		var total int64
		if err := rows.Scan(&ct.CategoryID, &ct.CategoryName, &total); err != nil {
			return nil, fmt.Errorf("category totals scan: %w", err)
		}
		ct.Total = money.Money(total)
		out = append(out, ct)
	}
	return out, rows.Err()
}

// Cashflow returns total income and expense within [from, to].
func (s *Store) Cashflow(from, to string) (income, expense money.Money, err error) {
	rows, err := s.q().Query(
		`SELECT type, COALESCE(SUM(amount), 0) FROM transactions
		 WHERE date >= ? AND date <= ? GROUP BY type`, from, to)
	if err != nil {
		return 0, 0, fmt.Errorf("cashflow: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var typ string
		var sum int64
		if err := rows.Scan(&typ, &sum); err != nil {
			return 0, 0, fmt.Errorf("cashflow scan: %w", err)
		}
		switch model.TxType(typ) {
		case model.Income:
			income = money.Money(sum)
		case model.Expense:
			expense = money.Money(sum)
		}
	}
	return income, expense, rows.Err()
}

// MethodExpenseTotal sums expense transactions charged to a payment method
// within [from, to] (inclusive). Used for credit-card invoice totals.
func (s *Store) MethodExpenseTotal(methodID int64, from, to string) (money.Money, error) {
	var sum int64
	err := s.q().QueryRow(
		`SELECT COALESCE(SUM(amount), 0) FROM transactions
		 WHERE method_id = ? AND type = 'expense' AND date >= ? AND date <= ?`,
		methodID, from, to).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("method expense total: %w", err)
	}
	return money.Money(sum), nil
}

// BudgetActual pairs a category's budget with actual spend for a month.
type BudgetActual struct {
	CategoryName string
	Budget       money.Money
	Actual       money.Money
}

// BudgetVsActual compares each category's budget to its actual expense for the
// given month (YYYY-MM).
func (s *Store) BudgetVsActual(month string) ([]BudgetActual, error) {
	rows, err := s.q().Query(
		`SELECT c.name, b.amount,
		   COALESCE((SELECT SUM(t.amount) FROM transactions t
		             WHERE t.category_id = b.category_id AND t.type = 'expense'
		               AND t.date LIKE ? || '-%'), 0) AS actual
		 FROM budgets b JOIN categories c ON c.id = b.category_id
		 WHERE b.month = ?
		 ORDER BY c.name`, month, month)
	if err != nil {
		return nil, fmt.Errorf("budget vs actual: %w", err)
	}
	defer rows.Close()
	var out []BudgetActual
	for rows.Next() {
		var ba BudgetActual
		var budget, actual int64
		if err := rows.Scan(&ba.CategoryName, &budget, &actual); err != nil {
			return nil, fmt.Errorf("budget vs actual scan: %w", err)
		}
		ba.Budget = money.Money(budget)
		ba.Actual = money.Money(actual)
		out = append(out, ba)
	}
	return out, rows.Err()
}

// DayStat is a per-day expense summary returned by DailyActivity.
type DayStat struct {
	Date  string
	Count int
	Total money.Money
}

// DailyActivity returns per-day expense count and total over [from, to]
// inclusive (YYYY-MM-DD), ordered by date ascending. Days with no expense are
// omitted.
func (s *Store) DailyActivity(from, to string) ([]DayStat, error) {
	rows, err := s.q().Query(
		`SELECT date, COUNT(*), COALESCE(SUM(amount), 0)
		 FROM transactions
		 WHERE type = 'expense' AND date >= ? AND date <= ?
		 GROUP BY date
		 ORDER BY date ASC`, from, to)
	if err != nil {
		return nil, fmt.Errorf("daily activity: %w", err)
	}
	defer rows.Close()
	var out []DayStat
	for rows.Next() {
		var ds DayStat
		var total int64
		if err := rows.Scan(&ds.Date, &ds.Count, &total); err != nil {
			return nil, fmt.Errorf("daily activity scan: %w", err)
		}
		ds.Total = money.Money(total)
		out = append(out, ds)
	}
	return out, rows.Err()
}

// CommittedExpense sums expense transactions in [from, to] that are tied to an
// installment or a recurring rule (installment_id IS NOT NULL OR recurring_id
// IS NOT NULL). Used for both committed-this-month and upcoming-30d (call with
// the appropriate window).
func (s *Store) CommittedExpense(from, to string) (money.Money, error) {
	var sum int64
	err := s.q().QueryRow(
		`SELECT COALESCE(SUM(amount), 0)
		 FROM transactions
		 WHERE type = 'expense'
		   AND date >= ? AND date <= ?
		   AND (installment_id IS NOT NULL OR recurring_id IS NOT NULL)`,
		from, to).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("committed expense: %w", err)
	}
	return money.Money(sum), nil
}
