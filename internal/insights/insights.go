package insights

import (
	"fmt"
	"strconv"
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
	Name   string      `json:"name"`
	Amount money.Money `json:"amount_cents"`
}

// CatBudget is a budget-vs-actual row for one category (input to Compute).
type CatBudget struct {
	Name   string      `json:"name"`
	Budget money.Money `json:"budget_cents"`
	Actual money.Money `json:"actual_cents"`
}

// DayStat is a per-day expense summary (input to Compute; mirrors store.DayStat
// without importing store).
type DayStat struct {
	Date  string      `json:"date"` // YYYY-MM-DD
	Count int         `json:"count"`
	Total money.Money `json:"total_cents"`
}

// TxBrief is a lightweight transaction row for the top-spends insight.
type TxBrief struct {
	Title  string      `json:"title"`
	Amount money.Money `json:"amount_cents"`
	Date   string      `json:"date"` // YYYY-MM-DD
}

// MonthData is the full deterministic-insight input for one month.
type MonthData struct {
	Month       string      `json:"month"` // YYYY-MM
	Today       string      `json:"today"` // YYYY-MM-DD
	DaysInMonth int         `json:"days_in_month"`
	Income      money.Money `json:"income_cents"`
	Expense     money.Money `json:"expense_cents"`
	Categories  []CatAmount `json:"categories"` // this month, expense, desc by amount
	Prior       []CatAmount `json:"prior"`      // prior month, expense (for MoM movers)
	Budgets     []CatBudget `json:"budgets"`
	Committed   money.Money `json:"committed_cents"`
	Upcoming30  money.Money `json:"upcoming_30_days_cents"`
	Days        []DayStat   `json:"days"`         // zero-days omitted
	TrailingAvg []CatAmount `json:"trailing_avg"` // trailing 3-month per-category mean
	Top         []TxBrief   `json:"top"`          // largest single expenses, desc, cap 5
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

// dayName returns the weekday name for a YYYY-MM-DD date.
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
	day, err := strconv.Atoi(today[8:10])
	if err != nil {
		return 0
	}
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

func appendPace(out []Insight, md MonthData) []Insight {
	elapsed := daysElapsed(md.Month, md.Today, md.DaysInMonth)

	if elapsed == 0 || md.Expense == 0 {
		return append(out, Insight{
			Kind:     "pace",
			Severity: SevNeutral,
			Title:    "Spending pace",
			Message:  "Month just started — no spending recorded yet.",
		})
	}

	var priorTotal money.Money
	for _, c := range md.Prior {
		priorTotal += c.Amount
	}

	// projected = expense / elapsed * daysInMonth  (integer arithmetic)
	projected := money.Money(int64(md.Expense) * int64(md.DaysInMonth) / int64(elapsed))

	if priorTotal == 0 {
		return append(out, Insight{
			Kind:     "pace",
			Severity: SevNeutral,
			Title:    "Spending pace",
			Message:  fmt.Sprintf("Spent %s so far this month (%d of %d days).", md.Expense, elapsed, md.DaysInMonth),
		})
	}

	// pct change: positive = more than last month; round to nearest
	diff := int64(projected) - int64(priorTotal)
	prior := int64(priorTotal)
	// Round by taking sign into account: add half divisor for positive, subtract for negative
	var pctChange int
	if diff >= 0 {
		pctChange = int((diff*100 + prior/2) / prior)
	} else {
		pctChange = int((diff*100 - prior/2) / prior)
	}
	absPct := pctChange
	if absPct < 0 {
		absPct = -absPct
	}

	var sev Severity
	var msg string
	switch {
	case pctChange > 10:
		sev = SevBad
		over := projected - priorTotal
		msg = fmt.Sprintf("On track for %s this month — %d%% above last month. That's %s you didn't plan for.",
			projected, pctChange, over)
	case pctChange < -10:
		sev = SevGood
		msg = fmt.Sprintf("On track for %s this month, %d%% below last month. You're running lean.",
			projected, absPct)
	default:
		sev = SevNeutral
		msg = fmt.Sprintf("On track for %s this month, roughly the same as last month (%s).",
			projected, priorTotal)
	}

	return append(out, Insight{
		Kind:     "pace",
		Severity: sev,
		Title:    "Spending pace",
		Message:  msg,
	})
}
func appendMovers(out []Insight, md MonthData) []Insight {
	priorM := catMap(md.Prior)
	type swing struct {
		name    string
		current money.Money
		prior   money.Money
		pct     int // positive = increase
	}
	var swings []swing
	for _, c := range md.Categories {
		p, ok := priorM[c.Name]
		if !ok || p == 0 {
			continue
		}
		pct := int((int64(c.Amount) - int64(p)) * 100 / int64(p))
		swings = append(swings, swing{c.Name, c.Amount, p, pct})
	}
	if len(swings) < 2 {
		return out
	}

	// Find biggest increase and biggest decrease.
	biggestInc := swings[0]
	biggestDec := swings[0]
	for _, sw := range swings[1:] {
		if sw.pct > biggestInc.pct {
			biggestInc = sw
		}
		if sw.pct < biggestDec.pct {
			biggestDec = sw
		}
	}

	// Emit increase insight.
	if biggestInc.pct > 0 {
		absPct := biggestInc.pct
		var sev Severity
		var msg string
		if absPct > 20 {
			sev = SevBad
			msg = fmt.Sprintf("%s is up %d%% from last month — from %s to %s. That's the sharpest rise this month.",
				biggestInc.name, absPct, biggestInc.prior, biggestInc.current)
		} else {
			sev = SevNeutral
			msg = fmt.Sprintf("%s is up %d%% from last month — from %s to %s.",
				biggestInc.name, absPct, biggestInc.prior, biggestInc.current)
		}
		out = append(out, Insight{Kind: "movers", Severity: sev, Title: "Month-over-month movers", Message: msg})
	}

	// Emit decrease insight only when it is a different category and > 20% drop.
	if biggestDec.name != biggestInc.name && biggestDec.pct < -20 {
		absPct := -biggestDec.pct
		msg := fmt.Sprintf("%s dropped %d%% from last month — from %s to %s. The biggest improvement.",
			biggestDec.name, absPct, biggestDec.prior, biggestDec.current)
		out = append(out, Insight{Kind: "movers", Severity: SevGood, Title: "Month-over-month movers", Message: msg})
	}

	return out
}
func appendBurndown(out []Insight, md MonthData) []Insight {
	if len(md.Budgets) == 0 {
		return out
	}
	elapsed := daysElapsed(md.Month, md.Today, md.DaysInMonth)
	daysLeft := md.DaysInMonth - elapsed

	var worst CatBudget
	var worstPct int
	var found bool
	for _, b := range md.Budgets {
		if b.Budget <= 0 {
			continue
		}
		pct := int(int64(b.Actual) * 100 / int64(b.Budget))
		if !found || pct > worstPct {
			worst = b
			worstPct = pct
			found = true
		}
	}
	if !found {
		return out
	}

	var sev Severity
	var msg string

	switch {
	case worstPct >= 100:
		sev = SevBad
		over := worst.Actual - worst.Budget
		msg = fmt.Sprintf("%s is over budget — %d%% used with %d days left. You've already spent %s past the limit.",
			worst.Name, worstPct, daysLeft, over)
	case worstPct >= 80 && daysLeft > 5:
		sev = SevBad
		remaining := worst.Budget - worst.Actual
		var dailyLeft money.Money
		if daysLeft > 0 {
			dailyLeft = money.Money(int64(remaining) / int64(daysLeft))
		}
		msg = fmt.Sprintf("%s has burned %d%% of its budget and there are still %d days to go. You have %s/day left.",
			worst.Name, worstPct, daysLeft, dailyLeft)
	case worstPct < 50 && daysLeft > 0:
		sev = SevGood
		msg = fmt.Sprintf("%s is at %d%% of budget with %d days left. You have plenty of room.",
			worst.Name, worstPct, daysLeft)
	default:
		sev = SevNeutral
		msg = fmt.Sprintf("%s is at %d%% of budget with %d days left.",
			worst.Name, worstPct, daysLeft)
	}

	return append(out, Insight{Kind: "burndown", Severity: sev, Title: "Budget burn rate", Message: msg})
}
func appendCommitted(out []Insight, md MonthData) []Insight {
	if md.Expense == 0 {
		return out
	}
	committedPct := int(int64(md.Committed) * 100 / int64(md.Expense))
	discretionary := md.Expense - md.Committed
	discPct := 100 - committedPct

	var sev Severity
	var msg string
	switch {
	case committedPct > 70:
		sev = SevBad
		msg = fmt.Sprintf("%d%% of your spending this month is locked in — recurring bills and installments. Only %s was discretionary.",
			committedPct, discretionary)
	case committedPct < 30:
		sev = SevGood
		msg = fmt.Sprintf("Only %d%% of spending is committed obligations. %s was fully discretionary this month.",
			committedPct, discretionary)
	default:
		sev = SevNeutral
		msg = fmt.Sprintf("%d%% of spending this month is committed (recurring + installments), %d%% discretionary.",
			committedPct, discPct)
	}

	return append(out, Insight{Kind: "committed", Severity: sev, Title: "Committed vs discretionary", Message: msg})
}
func appendTop(out []Insight, md MonthData) []Insight {
	if len(md.Top) == 0 {
		return out
	}
	var parts []string
	for _, tx := range md.Top {
		parts = append(parts, fmt.Sprintf("%s %s (%s)", tx.Title, tx.Amount, tx.Date))
	}
	msg := "Largest expenses: " + strings.Join(parts, ", ") + "."
	return append(out, Insight{Kind: "top", Severity: SevNeutral, Title: "Top expenses", Message: msg})
}
func appendAnomaly(out []Insight, md MonthData) []Insight {
	avgM := catMap(md.TrailingAvg)
	type flag struct {
		name    string
		current money.Money
		avg     money.Money
		excess  int // percent above avg
	}
	var worst flag
	for _, c := range md.Categories {
		avg, ok := avgM[c.Name]
		if !ok || avg == 0 {
			continue
		}
		// excess pct = (current - avg) * 100 / avg
		excess := int((int64(c.Amount) - int64(avg)) * 100 / int64(avg))
		if excess > 50 && excess > worst.excess {
			worst = flag{c.Name, c.Amount, avg, excess}
		}
	}
	if worst.name == "" {
		return out
	}
	msg := fmt.Sprintf("%s is %d%% above its 3-month average this month (%s vs avg %s). That's unusual — check what drove it.",
		worst.name, worst.excess, worst.current, worst.avg)
	return append(out, Insight{Kind: "anomaly", Severity: SevBad, Title: "Anomaly flag", Message: msg})
}
func appendSavings(out []Insight, md MonthData) []Insight {
	if md.Income == 0 {
		return append(out, Insight{
			Kind:     "savings",
			Severity: SevNeutral,
			Title:    "Cashflow",
			Message:  "No income recorded this month.",
		})
	}
	net := md.Income - md.Expense
	savingsPct := int(int64(net) * 100 / int64(md.Income))

	var sev Severity
	var msg string
	switch {
	case net < 0:
		sev = SevBad
		over := md.Expense - md.Income
		msg = fmt.Sprintf("You spent %s more than you earned this month. That's not sustainable.", over)
	case savingsPct < 10:
		sev = SevBad
		saved := net
		msg = fmt.Sprintf("Saved %d%% of income this month — %s out of %s. That's a thin margin.",
			savingsPct, saved, md.Income)
	case savingsPct >= 20:
		sev = SevGood
		saved := net
		msg = fmt.Sprintf("Saved %d%% of income this month — %s kept out of %s. That's real — keep it.",
			savingsPct, saved, md.Income)
	default:
		sev = SevNeutral
		saved := net
		msg = fmt.Sprintf("Saved %d%% of income this month — %s out of %s.",
			savingsPct, saved, md.Income)
	}

	return append(out, Insight{Kind: "savings", Severity: sev, Title: "Cashflow", Message: msg})
}
func appendUpcoming(out []Insight, md MonthData) []Insight {
	if md.Upcoming30 == 0 {
		return append(out, Insight{
			Kind:     "upcoming",
			Severity: SevGood,
			Title:    "Upcoming commitments",
			Message:  "Nothing committed in the next 30 days. Clean slate.",
		})
	}

	var sev Severity
	var msg string
	if md.Expense > 0 && int64(md.Upcoming30)*100/int64(md.Expense) > 50 {
		pct := int(int64(md.Upcoming30) * 100 / int64(md.Expense))
		sev = SevBad
		msg = fmt.Sprintf("%s in recurring bills and installments lands in the next 30 days — that's %d%% of this month's total spending. Make sure it's covered.",
			md.Upcoming30, pct)
	} else {
		sev = SevNeutral
		msg = fmt.Sprintf("%s in recurring and installment obligations due in the next 30 days.", md.Upcoming30)
	}

	return append(out, Insight{Kind: "upcoming", Severity: sev, Title: "Upcoming commitments", Message: msg})
}
func appendDOW(out []Insight, md MonthData) []Insight {
	if len(md.Days) == 0 {
		return append(out, Insight{
			Kind:     "dow",
			Severity: SevNeutral,
			Title:    "Day-of-week patterns",
			Message:  "Not enough daily data to identify spending patterns.",
		})
	}

	// Sum totals by weekday name.
	dowTotal := make(map[string]money.Money)
	for _, d := range md.Days {
		dn := dayName(d.Date)
		dowTotal[dn] += d.Total
	}

	// Find peak weekday.
	var peakDay string
	var peakTotal money.Money
	for day, total := range dowTotal {
		if total > peakTotal || (total == peakTotal && day < peakDay) {
			peakDay = day
			peakTotal = total
		}
	}

	if peakTotal == 0 || md.Expense == 0 {
		return append(out, Insight{
			Kind:     "dow",
			Severity: SevNeutral,
			Title:    "Day-of-week patterns",
			Message:  "Not enough daily data to identify spending patterns.",
		})
	}

	pct := int(int64(peakTotal) * 100 / int64(md.Expense))
	var sev Severity
	var msg string
	if pct > 40 {
		sev = SevBad
		msg = fmt.Sprintf("%d%% of spending this month landed on %ss (%s). That's a clear pattern.",
			pct, peakDay, peakTotal)
	} else {
		sev = SevNeutral
		msg = fmt.Sprintf("%ss are your highest-spend day this month — %s across the month.",
			peakDay, peakTotal)
	}

	return append(out, Insight{Kind: "dow", Severity: sev, Title: "Day-of-week patterns", Message: msg})
}
func appendStreak(out []Insight, md MonthData) []Insight {
	elapsed := daysElapsed(md.Month, md.Today, md.DaysInMonth)
	if elapsed == 0 {
		return append(out, Insight{
			Kind:     "streak",
			Severity: SevNeutral,
			Title:    "No-spend streaks",
			Message:  "No spending recorded yet this month.",
		})
	}

	// Build set of days with spending.
	spendDays := make(map[string]bool, len(md.Days))
	for _, d := range md.Days {
		spendDays[d.Date] = true
	}

	// Walk days 1..elapsed to find longest streak.
	longestStreak := 0
	currentRun := 0
	prefix := md.Month + "-"
	for day := 1; day <= elapsed; day++ {
		date := fmt.Sprintf("%s%02d", prefix, day)
		if spendDays[date] {
			if currentRun > longestStreak {
				longestStreak = currentRun
			}
			currentRun = 0
		} else {
			currentRun++
		}
	}
	// Handle final streak that extends to elapsed.
	if currentRun > longestStreak {
		longestStreak = currentRun
	}

	// Current streak: consecutive no-spend days ending on today.
	currentStreak := 0
	for day := elapsed; day >= 1; day-- {
		date := fmt.Sprintf("%s%02d", prefix, day)
		if spendDays[date] {
			break
		}
		currentStreak++
	}

	var sev Severity
	var msg string
	switch {
	case longestStreak >= 7 && currentStreak >= 3:
		sev = SevGood
		msg = fmt.Sprintf("Your longest no-spend streak this month is %d days, and you're currently on day %d. Keep it going.",
			longestStreak, currentStreak)
	case longestStreak >= 7:
		sev = SevGood
		msg = fmt.Sprintf("Your longest no-spend streak this month was %d days. Strong.", longestStreak)
	case currentStreak >= 3:
		sev = SevGood
		msg = fmt.Sprintf("%d no-spend days in a row so far. Good discipline.", currentStreak)
	default:
		sev = SevNeutral
		if longestStreak == 0 {
			msg = "No no-spend days recorded this month."
		} else {
			msg = fmt.Sprintf("Longest no-spend run this month: %d days.", longestStreak)
		}
	}

	return append(out, Insight{Kind: "streak", Severity: sev, Title: "No-spend streaks", Message: msg})
}
