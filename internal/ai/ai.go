package ai

import (
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// Context is the aggregates-only payload sent to the model. No transaction
// titles, notes, or payment methods — this struct is the privacy seam.
// Widening the payload is a change to BuildContext alone.
type Context struct {
	Month      string
	Income     money.Money
	Expense    money.Money
	Categories []insights.CatAmount
	Budgets    []insights.CatBudget
	Committed  money.Money
	Upcoming30 money.Money
	Insights   []insights.Insight
}

// BuildContext assembles the aggregates-only payload from a MonthData and its
// computed insights. It is the single function to change when widening the
// payload in a future phase.
func BuildContext(md insights.MonthData, ins []insights.Insight) Context {
	return Context{
		Month:      md.Month,
		Income:     md.Income,
		Expense:    md.Expense,
		Categories: md.Categories,
		Budgets:    md.Budgets,
		Committed:  md.Committed,
		Upcoming30: md.Upcoming30,
		Insights:   ins,
	}
}
