package dates

import "time"

// Layout is the canonical calendar-date layout used throughout the app.
const Layout = "2006-01-02"

// AddMonths adds k calendar months to a YYYY-MM-DD date, clamping the day to the
// last day of the target month (Jan 31 + 1 month -> Feb 28/29).
func AddMonths(date string, k int) (string, error) {
	t, err := time.Parse(Layout, date)
	if err != nil {
		return "", err
	}
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(k), 1, 0, 0, 0, 0, time.UTC)
	if last := LastDayOfMonth(first.Year(), first.Month()); d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC).Format(Layout), nil
}

// LastDayOfMonth returns the number of days in the given month.
func LastDayOfMonth(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// ClampedDate builds a YYYY-MM-DD date, clamping day to the month's last day.
func ClampedDate(y int, m time.Month, day int) string {
	if last := LastDayOfMonth(y, m); day > last {
		day = last
	}
	return time.Date(y, m, day, 0, 0, 0, 0, time.UTC).Format(Layout)
}

// AddDays adds k days to a YYYY-MM-DD date.
func AddDays(date string, k int) (string, error) {
	t, err := time.Parse(Layout, date)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, 0, k).Format(Layout), nil
}

// InvoiceWindow computes the currently-open credit-card invoice cycle for a card
// with the given closing/due days, as of `today`. Returns the cycle's inclusive
// date window [start, close] and the payment due date. Days are clamped to month
// length (closing day 31 -> Feb 28/29). A purchase on the closing day belongs to
// that closing invoice; due lands the same month if dueDay >= closingDay, else
// the next month.
func InvoiceWindow(today string, closingDay, dueDay int) (start, close, due string, err error) {
	t, err := time.Parse(Layout, today)
	if err != nil {
		return "", "", "", err
	}
	cy, cm, d := t.Year(), t.Month(), t.Day()
	if d > closingDay {
		nm := time.Date(cy, cm+1, 1, 0, 0, 0, 0, time.UTC)
		cy, cm = nm.Year(), nm.Month()
	}
	close = ClampedDate(cy, cm, closingDay)

	pm := time.Date(cy, cm-1, 1, 0, 0, 0, 0, time.UTC)
	prevClose := ClampedDate(pm.Year(), pm.Month(), closingDay)
	start, err = AddDays(prevClose, 1)
	if err != nil {
		return "", "", "", err
	}

	dy, dmo := cy, cm
	if dueDay < closingDay {
		nm := time.Date(cy, cm+1, 1, 0, 0, 0, 0, time.UTC)
		dy, dmo = nm.Year(), nm.Month()
	}
	due = ClampedDate(dy, dmo, dueDay)
	return start, close, due, nil
}

// Weekday returns the day-of-week (0=Sunday..6=Saturday) for a date.
func Weekday(date string) (int, error) {
	t, err := time.Parse(Layout, date)
	if err != nil {
		return 0, err
	}
	return int(t.Weekday()), nil
}
