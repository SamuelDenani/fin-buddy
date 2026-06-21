package recurring

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

func iptr(n int) *int       { return &n }
func sptr(s string) *string { return &s }

func eq(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: got %v, want %v", name, got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s: got %v, want %v", name, got, want)
			return
		}
	}
}

func TestMonthlyOccurrences(t *testing.T) {
	r := model.Recurring{Frequency: model.Monthly, DayOfMonth: iptr(10), StartDate: "2026-01-01"}
	got, err := Occurrences(r, "2026-01-01", "2026-04-15")
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "monthly", got, []string{"2026-01-10", "2026-02-10", "2026-03-10", "2026-04-10"})
}

func TestMonthlyClampsShortMonths(t *testing.T) {
	r := model.Recurring{Frequency: model.Monthly, DayOfMonth: iptr(31), StartDate: "2026-01-01"}
	got, _ := Occurrences(r, "2026-01-01", "2026-03-31")
	eq(t, "monthly31", got, []string{"2026-01-31", "2026-02-28", "2026-03-31"})
}

func TestMonthlySkipsBeforeFrom(t *testing.T) {
	r := model.Recurring{Frequency: model.Monthly, DayOfMonth: iptr(15), StartDate: "2026-01-01"}
	got, _ := Occurrences(r, "2026-06-20", "2026-08-31")
	eq(t, "skip", got, []string{"2026-07-15", "2026-08-15"})
}

func TestMonthlyRespectsEndDate(t *testing.T) {
	r := model.Recurring{Frequency: model.Monthly, DayOfMonth: iptr(10), StartDate: "2026-01-01", EndDate: sptr("2026-03-31")}
	got, _ := Occurrences(r, "2026-01-01", "2026-12-31")
	eq(t, "enddate", got, []string{"2026-01-10", "2026-02-10", "2026-03-10"})
}

func TestYearlyOccurrences(t *testing.T) {
	r := model.Recurring{Frequency: model.Yearly, MonthOfYear: iptr(3), DayOfMonth: iptr(10), StartDate: "2025-01-01"}
	got, _ := Occurrences(r, "2025-01-01", "2027-06-01")
	eq(t, "yearly", got, []string{"2025-03-10", "2026-03-10", "2027-03-10"})
}

func TestWeeklyOccurrencesProperties(t *testing.T) {
	const dow = 1 // Monday
	from, through := "2026-06-01", "2026-06-30"
	r := model.Recurring{Frequency: model.Weekly, DayOfWeek: iptr(dow), StartDate: from}
	got, err := Occurrences(r, from, through)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("expected some weekly occurrences")
	}
	// Independently find the first matching weekday.
	first := from
	for {
		w, _ := dates.Weekday(first)
		if w == dow {
			break
		}
		first, _ = dates.AddDays(first, 1)
	}
	if got[0] != first {
		t.Errorf("first occurrence = %s, want %s", got[0], first)
	}
	for i, d := range got {
		if w, _ := dates.Weekday(d); w != dow {
			t.Errorf("occurrence %s is weekday %d, want %d", d, w, dow)
		}
		if i > 0 {
			prev, _ := dates.AddDays(got[i-1], 7)
			if prev != d {
				t.Errorf("occurrence %d not 7 days after previous: %s -> %s", i, got[i-1], d)
			}
		}
		if d > through {
			t.Errorf("occurrence %s past through %s", d, through)
		}
	}
}

func TestEmptyWhenFromAfterThrough(t *testing.T) {
	r := model.Recurring{Frequency: model.Monthly, DayOfMonth: iptr(10), StartDate: "2026-01-01"}
	got, _ := Occurrences(r, "2026-05-01", "2026-04-01")
	if len(got) != 0 {
		t.Errorf("expected empty, got %v", got)
	}
}
