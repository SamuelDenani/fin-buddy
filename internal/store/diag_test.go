package store

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestDiagAggregations(t *testing.T) {
	s := newTestStore(t)
	food, _ := s.CreateCategory(model.Category{Name: "Food"})
	transport, _ := s.CreateCategory(model.Category{Name: "Transport"})
	salary, _ := s.CreateCategory(model.Category{Name: "Salary", Kind: "income"})

	mk := func(typ model.TxType, amt int64, cat int64, date string) {
		if _, err := s.CreateTransaction(model.Transaction{
			Type: typ, Amount: money.Money(amt), CategoryID: cat, Title: "x", Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk(model.Expense, 20000, food, "2026-06-02")
	mk(model.Expense, 8000, food, "2026-06-10")
	mk(model.Expense, 5000, transport, "2026-06-15")
	mk(model.Income, 500000, salary, "2026-06-01")
	mk(model.Expense, 9999, food, "2026-05-20") // outside June

	from, to := "2026-06-01", "2026-06-31"

	cats, err := s.CategoryTotals(from, to, model.Expense)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[0].CategoryName != "Food" || cats[0].Total != 28000 {
		t.Errorf("category totals wrong: %+v", cats)
	}

	income, expense, err := s.Cashflow(from, to)
	if err != nil {
		t.Fatal(err)
	}
	if income != 500000 || expense != 33000 {
		t.Errorf("cashflow income=%s expense=%s, want R$5000,00 / R$330,00", income, expense)
	}

	if err := s.SetBudget(food, money.Money(25000), "2026-06"); err != nil {
		t.Fatal(err)
	}
	// Upsert path: re-setting overwrites, not duplicates.
	if err := s.SetBudget(food, money.Money(25000), "2026-06"); err != nil {
		t.Fatal(err)
	}
	bas, err := s.BudgetVsActual("2026-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(bas) != 1 || bas[0].Budget != 25000 || bas[0].Actual != 28000 {
		t.Errorf("budget vs actual wrong: %+v", bas)
	}
}

func TestDailyActivity(t *testing.T) {
	s := newTestStore(t)
	food, _ := s.CreateCategory(model.Category{Name: "Food"})
	salary, _ := s.CreateCategory(model.Category{Name: "Salary", Kind: "income"})

	mk := func(typ model.TxType, amt int64, cat int64, date string) {
		if _, err := s.CreateTransaction(model.Transaction{
			Type: typ, Amount: money.Money(amt), CategoryID: cat, Title: "x", Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Two expenses on the same day, one income (should be excluded), one expense outside range.
	mk(model.Expense, 3000, food, "2026-06-05")
	mk(model.Expense, 1500, food, "2026-06-05")
	mk(model.Income, 500000, salary, "2026-06-05") // income: must not appear
	mk(model.Expense, 8000, food, "2026-06-15")
	mk(model.Expense, 999, food, "2026-07-01") // outside range: must not appear

	got, err := s.DailyActivity("2026-06-01", "2026-06-30")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 days, got %d: %+v", len(got), got)
	}
	// Ordered by date ascending.
	if got[0].Date != "2026-06-05" || got[0].Count != 2 || got[0].Total != 4500 {
		t.Errorf("day 0: %+v", got[0])
	}
	if got[1].Date != "2026-06-15" || got[1].Count != 1 || got[1].Total != 8000 {
		t.Errorf("day 1: %+v", got[1])
	}

	// Empty range returns nil, not an error.
	empty, err := s.DailyActivity("2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Errorf("want empty slice, got %+v", empty)
	}
}

func TestCommittedExpense(t *testing.T) {
	s := newTestStore(t)
	food, _ := s.CreateCategory(model.Category{Name: "Food"})
	mID, _ := s.CreatePaymentMethod(model.PaymentMethod{Name: "Card", Kind: model.KindCredit, Active: true})

	// Create an installment parent.
	var instID int64
	err := s.DB.QueryRow(
		`INSERT INTO installments(total, n_parcels, category_id, method_id, title, start_date, created_at)
		 VALUES(?,?,?,?,?,?,?) RETURNING id`,
		60000, 3, food, mID, "Laptop", "2026-06-01", 1).Scan(&instID)
	if err != nil {
		t.Fatal(err)
	}
	// Create a recurring rule.
	var recID int64
	err = s.DB.QueryRow(
		`INSERT INTO recurring(type, amount, category_id, title, frequency, start_date, created_at)
		 VALUES(?,?,?,?,?,?,?) RETURNING id`,
		"expense", 15000, food, "Gym", "monthly", "2026-01-01", 1).Scan(&recID)
	if err != nil {
		t.Fatal(err)
	}

	mk := func(amt int64, date string, instID, recID *int64) {
		_, err := s.DB.Exec(
			`INSERT INTO transactions(type, amount, category_id, title, date, installment_id, recurring_id, created_at)
			 VALUES('expense',?,?,'x',?,?,?,1)`,
			amt, food, date, instID, recID)
		if err != nil {
			t.Fatal(err)
		}
	}
	mk(20000, "2026-06-05", &instID, nil)    // installment parcel
	mk(15000, "2026-06-15", nil, &recID)     // recurring
	mk(5000, "2026-06-20", nil, nil)          // plain expense (discretionary)
	mk(20000, "2026-07-05", &instID, nil)    // next month: outside range

	got, err := s.CommittedExpense("2026-06-01", "2026-06-30")
	if err != nil {
		t.Fatal(err)
	}
	if got != 35000 {
		t.Errorf("want 35000 cents (R$350,00), got %d (%s)", int64(got), got)
	}

	// Empty range returns 0, not an error.
	zero, err := s.CommittedExpense("2025-01-01", "2025-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if zero != 0 {
		t.Errorf("want 0, got %d", int64(zero))
	}
}
