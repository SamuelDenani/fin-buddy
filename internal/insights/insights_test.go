package insights

import (
	"strings"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestBudgetAlert(t *testing.T) {
	// budget R$100,00
	const budget = money.Money(10000)

	if got := BudgetAlert("Food", "2026-06", budget, 5000, 80); got != nil {
		t.Errorf("below threshold should be nil, got %q", *got)
	}
	if got := BudgetAlert("Food", "2026-06", 0, 5000, 80); got != nil {
		t.Errorf("zero budget should be nil, got %q", *got)
	}
	if got := BudgetAlert("Food", "2026-06", budget, 11800, 0); got != nil {
		t.Errorf("zero threshold disables the guard, even with actual >= budget, got %q", *got)
	}

	approaching := BudgetAlert("Food", "2026-06", budget, 8400, 80)
	if approaching == nil {
		t.Fatal("expected an approaching alert")
	}
	if want := "You've used 84% of the Food budget for June — R$ 16,00 left"; *approaching != want {
		t.Errorf("approaching = %q, want %q", *approaching, want)
	}

	over := BudgetAlert("Food", "2026-06", budget, 11800, 80)
	if over == nil {
		t.Fatal("expected an over alert")
	}
	if want := "Over the Food budget for June — 118% used, R$ 18,00 past"; *over != want {
		t.Errorf("over = %q, want %q", *over, want)
	}

	if got := BudgetAlert("Food", "bad-month", money.Money(10000), 11800, 80); got == nil || !strings.Contains(*got, "bad-month") {
		t.Errorf("unparseable month should fall back to raw string, got %v", got)
	}
}
