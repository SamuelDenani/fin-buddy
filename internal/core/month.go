package core

import (
	"fmt"
	"sort"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func monthData(c *call, in OfMonth) (string, any, error) {
	month, err := c.monthOrCurrent(in.Month)
	if err != nil {
		return "", nil, err
	}
	md, err := buildMonthData(c.store, month, effectiveToday(month, c.today()))
	if err != nil {
		return "", nil, err
	}
	return "Month data — " + month, md, nil
}

// effectiveToday is today inside the current month and the month's last day in
// any other.
func effectiveToday(month, today string) string {
	if month == today[:7] {
		return today
	}
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return today
	}
	return dates.ClampedDate(t.Year(), t.Month(), 31)
}

// buildMonthData calls store and assembles the insights input for a month.
// today is normally the real today; when month is in the past, pass that
// month's last day so pace/burndown read as a completed month.
func buildMonthData(st *store.Store, month, today string) (insights.MonthData, error) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData: invalid month %q: %w", month, err)
	}
	from := month + "-01"
	// Last day of the month: advance to first of next month, subtract one day.
	lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	to := lastDay.Format("2006-01-02")
	daysInMonth := lastDay.Day()

	// Cashflow: income + expense totals.
	income, expense, err := st.Cashflow(from, to)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData cashflow: %w", err)
	}

	// This month's category expense totals.
	catTotals, err := st.CategoryTotals(from, to, model.Expense)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData category totals: %w", err)
	}
	categories := make([]insights.CatAmount, 0, len(catTotals))
	for _, ct := range catTotals {
		categories = append(categories, insights.CatAmount{Name: ct.CategoryName, Amount: ct.Total})
	}

	// Prior month's category expense totals (MoM movers).
	priorMonth := time.Date(t.Year(), t.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	priorFrom := priorMonth + "-01"
	priorLastDay := time.Date(t.Year(), t.Month(), 0, 0, 0, 0, 0, time.UTC)
	priorTo := priorLastDay.Format("2006-01-02")
	priorCatTotals, err := st.CategoryTotals(priorFrom, priorTo, model.Expense)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData prior category totals: %w", err)
	}
	prior := make([]insights.CatAmount, 0, len(priorCatTotals))
	for _, ct := range priorCatTotals {
		prior = append(prior, insights.CatAmount{Name: ct.CategoryName, Amount: ct.Total})
	}

	// Budget vs actual.
	budgetActuals, err := st.BudgetVsActual(month)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData budget vs actual: %w", err)
	}
	budgets := make([]insights.CatBudget, 0, len(budgetActuals))
	for _, ba := range budgetActuals {
		budgets = append(budgets, insights.CatBudget{
			Name:   ba.CategoryName,
			Budget: ba.Budget,
			Actual: ba.Actual,
		})
	}

	// Committed expense this month (installments + recurring).
	committed, err := st.CommittedExpense(from, to)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData committed: %w", err)
	}

	// Upcoming 30 days from today (exclusive lower bound).
	upcoming30T, err := time.Parse("2006-01-02", today)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData: invalid today %q: %w", today, err)
	}
	upcoming30From := upcoming30T.AddDate(0, 0, 1).Format("2006-01-02")
	upcoming30To := upcoming30T.AddDate(0, 0, 30).Format("2006-01-02")
	upcoming30, err := st.CommittedExpense(upcoming30From, upcoming30To)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData upcoming30: %w", err)
	}

	// Per-day activity for the heatmap (this month only).
	storeDays, err := st.DailyActivity(from, to)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData daily activity: %w", err)
	}
	days := make([]insights.DayStat, 0, len(storeDays))
	for _, d := range storeDays {
		days = append(days, insights.DayStat{Date: d.Date, Count: d.Count, Total: d.Total})
	}

	// Trailing 3-month per-category averages for anomaly detection.
	trailingAvg, err := buildTrailingAvg(st, t)
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData trailing avg: %w", err)
	}

	// Top 5 expenses this month by amount descending.
	allExpenses, err := st.ListTransactions(store.TxFilter{
		From: from,
		To:   to,
		Type: model.Expense,
	})
	if err != nil {
		return insights.MonthData{}, fmt.Errorf("buildMonthData top expenses: %w", err)
	}
	sort.Slice(allExpenses, func(i, j int) bool {
		return allExpenses[i].Amount > allExpenses[j].Amount
	})
	cap5 := 5
	if len(allExpenses) < cap5 {
		cap5 = len(allExpenses)
	}
	top := make([]insights.TxBrief, 0, cap5)
	for _, tx := range allExpenses[:cap5] {
		top = append(top, insights.TxBrief{
			Title:  tx.Title,
			Amount: tx.Amount,
			Date:   tx.Date,
		})
	}

	return insights.MonthData{
		Month:       month,
		Today:       today,
		DaysInMonth: daysInMonth,
		Income:      income,
		Expense:     expense,
		Categories:  categories,
		Prior:       prior,
		Budgets:     budgets,
		Committed:   committed,
		Upcoming30:  upcoming30,
		Days:        days,
		TrailingAvg: trailingAvg,
		Top:         top,
	}, nil
}

// buildTrailingAvg computes per-category mean monthly expense over the 3
// calendar months immediately before t (not including t's month).
func buildTrailingAvg(st *store.Store, t time.Time) ([]insights.CatAmount, error) {
	// Accumulate totals per category name across 3 prior months.
	sums := map[string]money.Money{}
	for i := 1; i <= 3; i++ {
		mo := time.Date(t.Year(), t.Month()-time.Month(i), 1, 0, 0, 0, 0, time.UTC)
		from := mo.Format("2006-01") + "-01"
		lastDay := time.Date(mo.Year(), mo.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		to := lastDay.Format("2006-01-02")
		cats, err := st.CategoryTotals(from, to, model.Expense)
		if err != nil {
			return nil, fmt.Errorf("trailing avg month -%d: %w", i, err)
		}
		for _, c := range cats {
			sums[c.CategoryName] += c.Total
		}
	}
	out := make([]insights.CatAmount, 0, len(sums))
	for name, total := range sums {
		// Integer division: mean over 3 months.
		out = append(out, insights.CatAmount{Name: name, Amount: total / 3})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Amount > out[j].Amount })
	return out, nil
}
