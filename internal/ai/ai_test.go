package ai_test

import (
	"strings"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestBuildContext(t *testing.T) {
	cats := []insights.CatAmount{
		{Name: "Food", Amount: money.Money(15000)},
		{Name: "Transport", Amount: money.Money(4200)},
	}
	budgets := []insights.CatBudget{
		{Name: "Food", Budget: money.Money(20000), Actual: money.Money(15000)},
	}
	ins := []insights.Insight{
		{Kind: "pace", Severity: insights.SevNeutral, Title: "On pace", Message: "Spending at normal rate."},
	}
	md := insights.MonthData{
		Month:      "2026-06",
		Income:     money.Money(500000),
		Expense:    money.Money(19200),
		Categories: cats,
		Budgets:    budgets,
		Committed:  money.Money(5000),
		Upcoming30: money.Money(3000),
	}

	tests := []struct {
		name string
		md   insights.MonthData
		ins  []insights.Insight
	}{
		{
			name: "aggregates copied, no per-tx fields",
			md:   md,
			ins:  ins,
		},
		{
			name: "nil slices produce nil slices",
			md: insights.MonthData{
				Month:   "2026-05",
				Income:  money.Money(300000),
				Expense: money.Money(10000),
			},
			ins: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ai.BuildContext(tc.md, tc.ins)

			if ctx.Month != tc.md.Month {
				t.Errorf("Month: got %q, want %q", ctx.Month, tc.md.Month)
			}
			if ctx.Income != tc.md.Income {
				t.Errorf("Income: got %v, want %v", ctx.Income, tc.md.Income)
			}
			if ctx.Expense != tc.md.Expense {
				t.Errorf("Expense: got %v, want %v", ctx.Expense, tc.md.Expense)
			}
			if ctx.Committed != tc.md.Committed {
				t.Errorf("Committed: got %v, want %v", ctx.Committed, tc.md.Committed)
			}
			if ctx.Upcoming30 != tc.md.Upcoming30 {
				t.Errorf("Upcoming30: got %v, want %v", ctx.Upcoming30, tc.md.Upcoming30)
			}
			if len(ctx.Categories) != len(tc.md.Categories) {
				t.Errorf("Categories len: got %d, want %d", len(ctx.Categories), len(tc.md.Categories))
			}
			if len(ctx.Budgets) != len(tc.md.Budgets) {
				t.Errorf("Budgets len: got %d, want %d", len(ctx.Budgets), len(tc.md.Budgets))
			}
			if len(ctx.Insights) != len(tc.ins) {
				t.Errorf("Insights len: got %d, want %d", len(ctx.Insights), len(tc.ins))
			}
		})
	}

	// Structural privacy seam: ai.Context has only aggregate fields and no place
	// for per-transaction data. This compile-time use of every field makes adding
	// a per-tx field (e.g. Titles []string) require an intentional edit here — the
	// seam is the change surface, not an accident.
	_ = ai.Context{
		Month:      "",
		Income:     0,
		Expense:    0,
		Categories: nil,
		Budgets:    nil,
		Committed:  0,
		Upcoming30: 0,
		Insights:   nil,
	}
}

// TestBuildContextDropsTopInsight pins the privacy seam: the "top" insight
// embeds per-transaction titles/dates in its Message, so BuildContext must omit
// it while keeping other kinds.
func TestBuildContextDropsTopInsight(t *testing.T) {
	ins := []insights.Insight{
		{Kind: "pace", Severity: insights.SevNeutral, Title: "On pace", Message: "Normal."},
		{Kind: "top", Severity: insights.SevNeutral, Title: "Top expenses", Message: "Largest expenses: Therapy R$ 200,00 (2026-06-03)."},
	}
	ctx := ai.BuildContext(insights.MonthData{Month: "2026-06"}, ins)

	if len(ctx.Insights) != 1 {
		t.Fatalf("Insights len: got %d, want 1 (top dropped)", len(ctx.Insights))
	}
	for _, in := range ctx.Insights {
		if in.Kind == "top" {
			t.Errorf("top insight leaked into Context: %q", in.Message)
		}
		if strings.Contains(in.Message, "Therapy") {
			t.Errorf("per-transaction title leaked into Context: %q", in.Message)
		}
	}
}
