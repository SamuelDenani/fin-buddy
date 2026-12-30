package store

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestMaterializeIsIdempotent(t *testing.T) {
	s := newTestStore(t)
	catID, _ := s.CreateCategory(model.Category{Name: "Salary", Kind: "income"})

	_, err := s.CreateRecurring(model.Recurring{
		Type: model.Income, Amount: money.Money(500000), CategoryID: catID,
		Title: "Salary", Frequency: model.Monthly, DayOfMonth: iptr(5),
		StartDate: "2026-01-01", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Rule is overdue at first run: Jan, Feb, Mar, Apr occurrences.
	n, err := materialize(s, "2026-04-10")
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("first materialize inserted %d, want 4", n)
	}

	txs, _ := s.ListTransactions(TxFilter{})
	if len(txs) != 4 {
		t.Fatalf("want 4 transactions, got %d", len(txs))
	}
	for _, tx := range txs {
		if tx.RecurringID == nil || tx.OccurrenceDate == nil {
			t.Errorf("recurring-generated tx missing recurring_id/occurrence_date: %+v", tx)
		}
	}

	// Run again same day: nothing new.
	n, err = materialize(s, "2026-04-10")
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("second materialize inserted %d, want 0 (idempotent)", n)
	}
	if got := count(t, s, TxFilter{}); got != 4 {
		t.Fatalf("after re-run want 4 transactions, got %d", got)
	}

	// A later run picks up only the newly-due occurrence.
	n, err = materialize(s, "2026-05-10")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("May materialize inserted %d, want 1", n)
	}

	due, err := s.CountDue("2026-05-10")
	if err != nil {
		t.Fatal(err)
	}
	if due != 0 {
		t.Errorf("CountDue after catch-up = %d, want 0", due)
	}
}

func iptr(n int) *int { return &n }

// A day-31 monthly rule must land on the last day of short months, not skip or
// roll into the next month, and must stay idempotent across runs.
func TestMaterializeDay31ClampsShortMonths(t *testing.T) {
	s := newTestStore(t)
	catID, _ := s.CreateCategory(model.Category{Name: "Rent"})

	if _, err := s.CreateRecurring(model.Recurring{
		Type: model.Expense, Amount: money.Money(120000), CategoryID: catID,
		Title: "Rent", Frequency: model.Monthly, DayOfMonth: iptr(31),
		StartDate: "2026-01-01", Active: true,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := materialize(s, "2026-04-30"); err != nil {
		t.Fatal(err)
	}
	txs, _ := s.ListTransactions(TxFilter{})
	got := make([]string, 0, len(txs))
	for i := len(txs) - 1; i >= 0; i-- { // ListTransactions is date desc; reverse to asc
		got = append(got, txs[i].Date)
	}
	want := []string{"2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	// Re-run: the clamped Feb-28 occurrence must not duplicate.
	n, err := materialize(s, "2026-04-30")
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("re-run inserted %d, want 0", n)
	}
}

func materialize(s *Store, today string) (int, error) {
	rules, err := s.ListRecurring(false)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, r := range rules {
		n, err := s.MaterializeRule(r.ID, today)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
