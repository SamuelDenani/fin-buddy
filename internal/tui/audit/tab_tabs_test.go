package audit

import (
	"strings"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// --- buildBudgetTable tests ---

func TestBuildBudgetTable_RowCount(t *testing.T) {
	md := insights.MonthData{
		Month: "2026-06",
		Budgets: []insights.CatBudget{
			{Name: "Food", Budget: money.Money(10000), Actual: money.Money(8000)},
			{Name: "Transport", Budget: money.Money(5000), Actual: money.Money(6000)},
		},
	}
	tbl := buildBudgetTable(md)
	if got := len(tbl.Rows()); got != 2 {
		t.Fatalf("row count = %d, want 2", got)
	}
}

func TestBuildBudgetTable_OverBudgetRow(t *testing.T) {
	md := insights.MonthData{
		Month: "2026-06",
		Budgets: []insights.CatBudget{
			{Name: "Food", Budget: money.Money(10000), Actual: money.Money(8000)},
			{Name: "Transport", Budget: money.Money(5000), Actual: money.Money(6000)},
		},
	}
	tbl := buildBudgetTable(md)
	rows := tbl.Rows()

	// Second row is Transport (over budget).
	transportRow := rows[1]
	// STATUS cell (index 4)
	if transportRow[4] != "OVER" {
		t.Errorf("over-budget STATUS = %q, want OVER", transportRow[4])
	}
	// REMAINING cell (index 3) must start with "-"
	if !strings.HasPrefix(transportRow[3], "-") {
		t.Errorf("over-budget REMAINING = %q, want prefix \"-\"", transportRow[3])
	}
}

func TestBuildBudgetTable_UnderBudgetRow(t *testing.T) {
	md := insights.MonthData{
		Month: "2026-06",
		Budgets: []insights.CatBudget{
			{Name: "Food", Budget: money.Money(10000), Actual: money.Money(8000)},
		},
	}
	tbl := buildBudgetTable(md)
	rows := tbl.Rows()
	// Food is at 80% — warn threshold.
	if rows[0][4] != "warn" {
		t.Errorf("80%% budget row STATUS = %q, want warn", rows[0][4])
	}
	if strings.HasPrefix(rows[0][3], "-") {
		t.Errorf("under-budget REMAINING = %q should not start with \"-\"", rows[0][3])
	}
}

func TestBuildBudgetTable_Empty(t *testing.T) {
	md := insights.MonthData{Month: "2026-06"}
	tbl := buildBudgetTable(md)
	if got := len(tbl.Rows()); got != 0 {
		t.Fatalf("empty budgets row count = %d, want 0", got)
	}
}

func TestBuildBudgetTable_ZeroBudgetNotOver(t *testing.T) {
	md := insights.MonthData{
		Month: "2026-06",
		Budgets: []insights.CatBudget{
			{Name: "Unset", Budget: money.Money(0), Actual: money.Money(0)},
		},
	}
	rows := buildBudgetTable(md).Rows()
	if rows[0][4] == "OVER" {
		t.Errorf("zero-budget zero-actual row STATUS = OVER, want non-OVER")
	}
}

// --- renderBudgetsTabView tests ---

func TestRenderBudgetsTabView_NilData(t *testing.T) {
	m := seedModel(nil_tb(t))
	m.data = nil
	if got := renderBudgetsTabView(m); got != "(loading...)" {
		t.Errorf("nil data: got %q, want (loading...)", got)
	}
}

func TestRenderBudgetsTabView_NoBudgets(t *testing.T) {
	m := seedModel(nil_tb(t))
	m.data = &insights.MonthData{Month: "2026-06"}
	got := renderBudgetsTabView(m)
	if !strings.Contains(got, "No budgets set") {
		t.Errorf("empty budgets: got %q, want a 'No budgets set' message", got)
	}
}

// --- renderCategoriesTabView tests ---

func TestRenderCategoriesTabView_NilData(t *testing.T) {
	m := seedModel(nil_tb(t))
	m.data = nil
	got := renderCategoriesTabView(m)
	if got != "(loading...)" {
		t.Errorf("nil data: got %q, want (loading...)", got)
	}
}

func TestRenderCategoriesTabView_AllZeroAmounts_NoPanic(t *testing.T) {
	m := seedModel(nil_tb(t))
	m.data = &insights.MonthData{
		Month: "2026-06",
		Categories: []insights.CatAmount{
			{Name: "Food", Amount: money.Money(0)},
			{Name: "Transport", Amount: money.Money(0)},
		},
	}
	// Must not panic; the maxTotal==0 guard returns the no-expenses message.
	got := renderCategoriesTabView(m)
	if got != "No expenses this month." {
		t.Errorf("all-zero categories: got %q, want %q", got, "No expenses this month.")
	}
}

func TestRenderCategoriesTabView_RealCategories(t *testing.T) {
	m := seedModel(nil_tb(t))
	m.data = &insights.MonthData{
		Month: "2026-06",
		Categories: []insights.CatAmount{
			{Name: "Groceries", Amount: money.Money(15000)},
			{Name: "Transport", Amount: money.Money(5000)},
		},
	}
	got := renderCategoriesTabView(m)
	if got == "" {
		t.Error("expected non-empty output")
	}
	if !strings.Contains(got, "Groceries") {
		t.Errorf("output does not contain category name Groceries: %q", got)
	}
}

// nil_tb returns a *testing.T that is usable only to call seedModel; it avoids
// repeating the store setup in every test that only needs a skeleton Model.
func nil_tb(t *testing.T) *testing.T {
	t.Helper()
	return t
}
