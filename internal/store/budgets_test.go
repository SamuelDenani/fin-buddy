package store

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestCategoryBudgetActual(t *testing.T) {
	s := newTestStore(t)
	food, _ := s.CreateCategory(model.Category{Name: "Food"})

	mk := func(amt int64, date string) {
		if _, err := s.CreateTransaction(model.Transaction{
			Type: model.Expense, Amount: money.Money(amt), CategoryID: food, Title: "x", Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk(20000, "2026-06-02")
	mk(8000, "2026-06-10")
	mk(9999, "2026-05-20") // other month, excluded

	if err := s.SetBudget(food, money.Money(25000), "2026-06"); err != nil {
		t.Fatal(err)
	}

	budget, actual, ok, err := s.CategoryBudgetActual(food, "2026-06")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || budget != 25000 || actual != 28000 {
		t.Errorf("got budget=%s actual=%s ok=%v, want R$250,00 / R$280,00 / true", budget, actual, ok)
	}

	_, _, ok, err = s.CategoryBudgetActual(food, "2026-07")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("expected ok=false for month with no budget")
	}
}
