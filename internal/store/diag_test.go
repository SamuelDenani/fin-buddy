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
