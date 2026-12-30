package core

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestBuildMonthData_EmptyDB(t *testing.T) {
	st := newTestStore(t)
	md, err := buildMonthData(st, "2026-01", "2026-01-15")
	if err != nil {
		t.Fatalf("BuildMonthData: %v", err)
	}
	if md.Month != "2026-01" {
		t.Errorf("Month = %q, want 2026-01", md.Month)
	}
	if md.DaysInMonth != 31 {
		t.Errorf("DaysInMonth = %d, want 31", md.DaysInMonth)
	}
	if md.Income != 0 || md.Expense != 0 {
		t.Errorf("Income=%v Expense=%v, want 0 0", md.Income, md.Expense)
	}
	if len(md.Categories) != 0 {
		t.Errorf("Categories len = %d, want 0", len(md.Categories))
	}
}

func TestBuildMonthData_Seeded(t *testing.T) {
	st := newTestStore(t)

	foodID, err := st.CreateCategory(model.Category{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}
	salID, err := st.CreateCategory(model.Category{Name: "Salary", Kind: "income"})
	if err != nil {
		t.Fatal(err)
	}

	// Two expenses on different days, one income.
	for _, tx := range []model.Transaction{
		{Type: model.Expense, Amount: money.Money(5000), CategoryID: foodID, Title: "lunch", Date: "2026-06-10"},
		{Type: model.Expense, Amount: money.Money(15000), CategoryID: foodID, Title: "dinner out", Date: "2026-06-15"},
		{Type: model.Income, Amount: money.Money(300000), CategoryID: salID, Title: "salary", Date: "2026-06-01"},
	} {
		if _, err := st.CreateTransaction(tx); err != nil {
			t.Fatal(err)
		}
	}

	md, err := buildMonthData(st, "2026-06", "2026-06-21")
	if err != nil {
		t.Fatalf("BuildMonthData: %v", err)
	}

	if md.Income != money.Money(300000) {
		t.Errorf("Income = %v, want 300000", md.Income)
	}
	if md.Expense != money.Money(20000) {
		t.Errorf("Expense = %v, want 20000", md.Expense)
	}
	if len(md.Categories) != 1 || md.Categories[0].Name != "Food" {
		t.Errorf("Categories = %v", md.Categories)
	}
	if md.Categories[0].Amount != money.Money(20000) {
		t.Errorf("Categories[0].Amount = %v, want 20000", md.Categories[0].Amount)
	}
	// Two distinct days in DayStat.
	if len(md.Days) != 2 {
		t.Errorf("Days len = %d, want 2", len(md.Days))
	}
	// Top is capped at 5, both expenses present (sorted by amount desc).
	if len(md.Top) != 2 {
		t.Errorf("Top len = %d, want 2", len(md.Top))
	}
	if md.Top[0].Amount != money.Money(15000) {
		t.Errorf("Top[0].Amount = %v, want 15000", md.Top[0].Amount)
	}
	// DaysInMonth for June.
	if md.DaysInMonth != 30 {
		t.Errorf("DaysInMonth = %d, want 30", md.DaysInMonth)
	}
}

func TestBuildMonthData_PastMonth_TodayIsLastDay(t *testing.T) {
	st := newTestStore(t)
	// When viewing a past month, callers pass today = last day of that month.
	// Check that DaysInMonth is correct for February in a non-leap year.
	md, err := buildMonthData(st, "2025-02", "2025-02-28")
	if err != nil {
		t.Fatalf("BuildMonthData: %v", err)
	}
	if md.DaysInMonth != 28 {
		t.Errorf("DaysInMonth for 2025-02 = %d, want 28", md.DaysInMonth)
	}
	if md.Today != "2025-02-28" {
		t.Errorf("Today = %q, want 2025-02-28", md.Today)
	}
}

func TestBuildMonthData_TrailingAvg(t *testing.T) {
	st := newTestStore(t)
	foodID, err := st.CreateCategory(model.Category{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}
	// Seed R$100 in Food each of the 3 prior months (March, April, May for a
	// June current month).
	for _, date := range []string{"2026-03-15", "2026-04-15", "2026-05-15"} {
		if _, err := st.CreateTransaction(model.Transaction{
			Type: model.Expense, Amount: money.Money(10000), CategoryID: foodID,
			Title: "test", Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	md, err := buildMonthData(st, "2026-06", "2026-06-21")
	if err != nil {
		t.Fatalf("BuildMonthData: %v", err)
	}
	// Mean = 10000 / 3 * 3 months = 10000 per month average.
	if len(md.TrailingAvg) != 1 || md.TrailingAvg[0].Name != "Food" {
		t.Errorf("TrailingAvg = %v", md.TrailingAvg)
	}
	if md.TrailingAvg[0].Amount != money.Money(10000) {
		t.Errorf("TrailingAvg[0].Amount = %v, want 10000", md.TrailingAvg[0].Amount)
	}
}

func TestBuildMonthData_TopSortedDescCapped(t *testing.T) {
	st := newTestStore(t)
	catID, err := st.CreateCategory(model.Category{Name: "Misc"})
	if err != nil {
		t.Fatal(err)
	}
	// Seed 7 expenses with varying amounts, all in June 2026.
	amounts := []money.Money{1000, 5000, 3000, 8000, 2000, 6000, 4000}
	for i, amt := range amounts {
		if _, err := st.CreateTransaction(model.Transaction{
			Type:       model.Expense,
			Amount:     amt,
			CategoryID: catID,
			Title:      fmt.Sprintf("tx%d", i),
			Date:       fmt.Sprintf("2026-06-%02d", i+1),
		}); err != nil {
			t.Fatal(err)
		}
	}
	md, err := buildMonthData(st, "2026-06", "2026-06-21")
	if err != nil {
		t.Fatalf("BuildMonthData: %v", err)
	}
	if len(md.Top) != 5 {
		t.Errorf("Top len = %d, want 5", len(md.Top))
	}
	// Verify descending order.
	for i := 1; i < len(md.Top); i++ {
		if md.Top[i].Amount > md.Top[i-1].Amount {
			t.Errorf("Top not sorted desc at index %d: %v > %v", i, md.Top[i].Amount, md.Top[i-1].Amount)
		}
	}
	// Largest should be 8000.
	if md.Top[0].Amount != money.Money(8000) {
		t.Errorf("Top[0].Amount = %v, want 8000", md.Top[0].Amount)
	}
}

func TestBuildMonthData_Upcoming30ExclusiveLowerBound(t *testing.T) {
	st := newTestStore(t)
	catID, err := st.CreateCategory(model.Category{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}
	methodID, err := st.CreatePaymentMethod(model.PaymentMethod{Name: "Card", Kind: model.KindCredit, Active: true})
	if err != nil {
		t.Fatal(err)
	}

	// Create an installment with 2 parcels.
	var instID int64
	err = st.DB.QueryRow(
		`INSERT INTO installments(total, n_parcels, category_id, method_id, title, start_date, created_at)
		 VALUES(?,?,?,?,?,?,?) RETURNING id`,
		20000, 2, catID, methodID, "Laptop", "2026-06-22", 1).Scan(&instID)
	if err != nil {
		t.Fatal(err)
	}

	// Create a recurring rule for later use.
	var recID int64
	err = st.DB.QueryRow(
		`INSERT INTO recurring(type, amount, category_id, title, frequency, start_date, created_at)
		 VALUES(?,?,?,?,?,?,?) RETURNING id`,
		"expense", 5000, catID, "Gym", "monthly", "2026-06-01", 1).Scan(&recID)
	if err != nil {
		t.Fatal(err)
	}

	// Insert committed transaction on today (2026-06-22) - should NOT be in Upcoming30.
	_, err = st.DB.Exec(
		`INSERT INTO transactions(type, amount, category_id, title, date, installment_id, created_at)
		 VALUES('expense',?,?,'Laptop payment 1',?,?,1)`,
		10000, catID, "2026-06-22", instID)
	if err != nil {
		t.Fatal(err)
	}

	// Insert committed transaction on today+10d (2026-07-02) - should be in Upcoming30.
	_, err = st.DB.Exec(
		`INSERT INTO transactions(type, amount, category_id, title, date, recurring_id, created_at)
		 VALUES('expense',?,?,'Gym payment',?,?,1)`,
		5000, catID, "2026-07-02", recID)
	if err != nil {
		t.Fatal(err)
	}

	today := "2026-06-22"
	md, err := buildMonthData(st, "2026-06", today)
	if err != nil {
		t.Fatalf("BuildMonthData: %v", err)
	}

	// Committed should include the today transaction (current month window).
	if md.Committed != money.Money(10000) {
		t.Errorf("Committed = %v, want 10000", md.Committed)
	}

	// Upcoming30 should include only the future transaction (today+10d), NOT today's committed.
	if md.Upcoming30 != money.Money(5000) {
		t.Errorf("Upcoming30 = %v, want 5000 (future only, not today's committed)", md.Upcoming30)
	}
}

func TestEffectiveToday(t *testing.T) {
	for _, c := range []struct{ month, today, want string }{
		{"2026-06", "2026-06-21", "2026-06-21"},
		{"2026-05", "2026-06-21", "2026-05-31"},
		{"2026-02", "2026-06-21", "2026-02-28"},
	} {
		if got := effectiveToday(c.month, c.today); got != c.want {
			t.Errorf("effectiveToday(%q, %q) = %q, want %q", c.month, c.today, got, c.want)
		}
	}
}
