package insights

import (
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// BudgetAlert returns an honest alert line when actual spend has reached
// thresholdPct of budget for a category in a month, or nil otherwise. A
// non-positive budget or threshold disables the alert.
func BudgetAlert(category, month string, budget, actual money.Money, thresholdPct int) *string {
	if thresholdPct <= 0 || budget <= 0 {
		return nil
	}
	// pct floors via integer division: the alert fires once floored spend% reaches
	// the threshold, matching the spec's "reached thresholdPct" trigger.
	pct := int(int64(actual) * 100 / int64(budget))
	if pct < thresholdPct {
		return nil
	}
	m := monthName(month)
	var s string
	if actual <= budget {
		s = fmt.Sprintf("You've used %d%% of the %s budget for %s — %s left",
			pct, category, m, (budget - actual).String())
	} else {
		s = fmt.Sprintf("Over the %s budget for %s — %d%% used, %s past",
			category, m, pct, (actual - budget).String())
	}
	return &s
}

func monthName(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("January")
}
