package insights

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// Severity drives both tone copy selection and render color in the TUI.
type Severity int

const (
	SevNeutral Severity = iota
	SevGood
	SevBad
)

// Insight is one computed, tone-applied observation for display.
type Insight struct {
	Kind     string
	Severity Severity
	Title    string
	Message  string
}

// CatAmount is a per-category amount row (input to Compute).
type CatAmount struct {
	Name   string
	Amount money.Money
}

// CatBudget is a budget-vs-actual row for one category (input to Compute).
type CatBudget struct {
	Name   string
	Budget money.Money
	Actual money.Money
}

// DayStat is a per-day expense summary (input to Compute; mirrors store.DayStat
// without importing store).
type DayStat struct {
	Date  string // YYYY-MM-DD
	Count int
	Total money.Money
}

// TxBrief is a lightweight transaction row for the top-spends insight.
type TxBrief struct {
	Title  string
	Amount money.Money
	Date   string // YYYY-MM-DD
}

// MonthData is the full deterministic-insight input for one month.
type MonthData struct {
	Month       string // YYYY-MM
	Today       string // YYYY-MM-DD
	DaysInMonth int
	Income      money.Money
	Expense     money.Money
	Categories  []CatAmount // this month, expense, desc by amount
	Prior       []CatAmount // prior month, expense (for MoM movers)
	Budgets     []CatBudget
	Committed   money.Money
	Upcoming30  money.Money
	Days        []DayStat   // zero-days omitted
	TrailingAvg []CatAmount // trailing 3-month per-category mean
	Top         []TxBrief   // largest single expenses, desc, cap 5
}

// Compute returns the deterministic insight set for a month, in a stable
// display order. Pure. Existing BudgetAlert stays as-is.
func Compute(md MonthData) []Insight {
	out := make([]Insight, 0)
	out = appendPace(out, md)
	out = appendMovers(out, md)
	out = appendBurndown(out, md)
	out = appendCommitted(out, md)
	out = appendTop(out, md)
	out = appendAnomaly(out, md)
	out = appendSavings(out, md)
	out = appendUpcoming(out, md)
	out = appendDOW(out, md)
	out = appendStreak(out, md)
	return out
}

// BudgetAlert returns an honest alert line when actual spend has reached
// thresholdPct of budget for a category in a month, or nil otherwise. A
// non-positive budget or threshold disables the alert.
func BudgetAlert(category, month string, budget, actual money.Money, thresholdPct int) *string {
	if thresholdPct <= 0 || budget <= 0 {
		return nil
	}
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

// dayName returns the abbreviated weekday name for a YYYY-MM-DD date.
func dayName(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.Format("Monday")
}

// daysElapsed returns how many days of the month have passed as of today,
// capped to daysInMonth. Returns 0 if today is before the month.
func daysElapsed(month, today string, daysInMonth int) int {
	if len(today) < 10 || len(month) < 7 {
		return 0
	}
	if today[:7] < month {
		return 0
	}
	if today[:7] > month {
		return daysInMonth
	}
	day := 0
	fmt.Sscanf(today[8:], "%d", &day)
	if day > daysInMonth {
		day = daysInMonth
	}
	return day
}

// catMap converts a []CatAmount slice to a name->amount map.
func catMap(cats []CatAmount) map[string]money.Money {
	m := make(map[string]money.Money, len(cats))
	for _, c := range cats {
		m[c.Name] = c.Amount
	}
	return m
}

// ---- stub functions replaced task-by-task ----

func appendPace(out []Insight, md MonthData) []Insight      { return out }
func appendMovers(out []Insight, md MonthData) []Insight    { return out }
func appendBurndown(out []Insight, md MonthData) []Insight  { return out }
func appendCommitted(out []Insight, md MonthData) []Insight { return out }
func appendTop(out []Insight, md MonthData) []Insight       { return out }
func appendAnomaly(out []Insight, md MonthData) []Insight   { return out }
func appendSavings(out []Insight, md MonthData) []Insight   { return out }
func appendUpcoming(out []Insight, md MonthData) []Insight  { return out }
func appendDOW(out []Insight, md MonthData) []Insight       { return out }
func appendStreak(out []Insight, md MonthData) []Insight    { return out }

// Ensure sort and strings are used (will be used in later tasks; reference here
// avoids import churn).
var _ = sort.Slice
var _ = strings.Contains
