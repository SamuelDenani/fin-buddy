package store

import (
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestTransactionsCreateListFilter(t *testing.T) {
	s := newTestStore(t)

	foodID, err := s.CreateCategory(model.Category{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}
	salID, err := s.CreateCategory(model.Category{Name: "Salary", Kind: "income"})
	if err != nil {
		t.Fatal(err)
	}
	cashID, err := s.CreatePaymentMethod(model.PaymentMethod{Name: "Cash", Kind: model.KindCash, Active: true})
	if err != nil {
		t.Fatal(err)
	}

	mk := func(typ model.TxType, amt int64, catID int64, date, title string) {
		_, err := s.CreateTransaction(model.Transaction{
			Type: typ, Amount: money.Money(amt), CategoryID: catID, MethodID: &cashID, Title: title, Date: date,
		})
		if err != nil {
			t.Fatalf("CreateTransaction: %v", err)
		}
	}
	mk(model.Expense, 3250, foodID, "2026-06-21", "Takeout")
	mk(model.Income, 500000, salID, "2026-06-01", "Salary")
	mk(model.Expense, 1000, foodID, "2026-05-15", "May snack")

	all, err := s.ListTransactions(TxFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("want 3 transactions, got %d", len(all))
	}
	// Ordered by date desc: newest first.
	if all[0].Date != "2026-06-21" || all[0].CategoryName != "Food" || all[0].MethodName != "Cash" {
		t.Errorf("unexpected first row: %+v", all[0])
	}

	if got := count(t, s, TxFilter{Month: "2026-06"}); got != 2 {
		t.Errorf("month filter: want 2, got %d", got)
	}
	if got := count(t, s, TxFilter{Type: model.Expense}); got != 2 {
		t.Errorf("type filter: want 2, got %d", got)
	}
	if got := count(t, s, TxFilter{CategoryID: &salID}); got != 1 {
		t.Errorf("category filter: want 1, got %d", got)
	}
	if got := count(t, s, TxFilter{From: "2026-06-01", To: "2026-06-30"}); got != 2 {
		t.Errorf("range filter: want 2, got %d", got)
	}
}

func count(t *testing.T, s *Store, f TxFilter) int {
	t.Helper()
	txs, err := s.ListTransactions(f)
	if err != nil {
		t.Fatal(err)
	}
	return len(txs)
}
