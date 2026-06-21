package recurring

import (
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

// Occurrences returns the scheduled dates (YYYY-MM-DD) for a rule that fall
// within [fromInclusive, throughInclusive], also bounded by the rule's own
// start_date and end_date. Dates use lexicographic comparison, which matches
// chronological order for the YYYY-MM-DD layout.
func Occurrences(r model.Recurring, fromInclusive, throughInclusive string) ([]string, error) {
	effFrom := maxDate(fromInclusive, r.StartDate)
	effThrough := throughInclusive
	if r.EndDate != nil && *r.EndDate < effThrough {
		effThrough = *r.EndDate
	}
	if effFrom > effThrough {
		return nil, nil
	}

	ft, err := time.Parse(dates.Layout, effFrom)
	if err != nil {
		return nil, fmt.Errorf("parsing from date: %w", err)
	}
	tt, err := time.Parse(dates.Layout, effThrough)
	if err != nil {
		return nil, fmt.Errorf("parsing through date: %w", err)
	}

	switch r.Frequency {
	case model.Monthly:
		if r.DayOfMonth == nil {
			return nil, fmt.Errorf("monthly rule missing day_of_month")
		}
		return monthly(ft, tt, *r.DayOfMonth, effFrom, effThrough), nil
	case model.Yearly:
		if r.MonthOfYear == nil || r.DayOfMonth == nil {
			return nil, fmt.Errorf("yearly rule missing month_of_year/day_of_month")
		}
		return yearly(ft, tt, time.Month(*r.MonthOfYear), *r.DayOfMonth, effFrom, effThrough), nil
	case model.Weekly:
		if r.DayOfWeek == nil {
			return nil, fmt.Errorf("weekly rule missing day_of_week")
		}
		return weekly(effFrom, effThrough, *r.DayOfWeek)
	default:
		return nil, fmt.Errorf("unknown frequency %q", r.Frequency)
	}
}

func monthly(ft, tt time.Time, dom int, effFrom, effThrough string) []string {
	var out []string
	y, m := ft.Year(), ft.Month()
	endIdx := tt.Year()*12 + int(tt.Month())
	for y*12+int(m) <= endIdx {
		d := dates.ClampedDate(y, m, dom)
		if d >= effFrom && d <= effThrough {
			out = append(out, d)
		}
		m++
		if m > 12 {
			m = 1
			y++
		}
	}
	return out
}

func yearly(ft, tt time.Time, moy time.Month, dom int, effFrom, effThrough string) []string {
	var out []string
	for y := ft.Year(); y <= tt.Year(); y++ {
		d := dates.ClampedDate(y, moy, dom)
		if d >= effFrom && d <= effThrough {
			out = append(out, d)
		}
	}
	return out
}

func weekly(effFrom, effThrough string, dow int) ([]string, error) {
	w, err := dates.Weekday(effFrom)
	if err != nil {
		return nil, err
	}
	delta := (dow - w + 7) % 7
	cur, err := dates.AddDays(effFrom, delta)
	if err != nil {
		return nil, err
	}
	var out []string
	for cur <= effThrough {
		out = append(out, cur)
		cur, err = dates.AddDays(cur, 7)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func maxDate(a, b string) string {
	if a > b {
		return a
	}
	return b
}
