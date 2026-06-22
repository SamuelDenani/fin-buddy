package insights

import (
	"fmt"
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

func TestComputeReturnsSlice(t *testing.T) {
	md := MonthData{
		Month:       "2026-06",
		Today:       "2026-06-15",
		DaysInMonth: 30,
		Income:      500000,
		Expense:     300000,
	}
	ins := Compute(md)
	// With minimal data, Compute must return a non-nil slice (may be empty).
	if ins == nil {
		t.Error("Compute returned nil, want non-nil slice")
	}
}

func TestDaysElapsedMalformed(t *testing.T) {
	// Malformed Today should return 0 defensively.
	got := daysElapsed("2026-06", "2026-06-XX", 30)
	if got != 0 {
		t.Errorf("malformed Today = %d, want 0", got)
	}
}

func TestPaceInsight(t *testing.T) {
	priorCats := []CatAmount{{Name: "Food", Amount: 80000}}

	cases := []struct {
		name     string
		md       MonthData
		wantKind string
		wantSev  Severity
		wantMsg  string
	}{
		{
			name: "bad: on track to exceed last month by 18%",
			md: MonthData{
				Month: "2026-06", Today: "2026-06-15", DaysInMonth: 30,
				Expense: 47000, Prior: priorCats,
			},
			wantKind: "pace",
			wantSev:  SevBad,
			wantMsg:  "On track for R$ 940,00 this month — 18% above last month. That's R$ 140,00 you didn't plan for.",
		},
		{
			name: "good: on track 20% below last month",
			md: MonthData{
				Month: "2026-06", Today: "2026-06-15", DaysInMonth: 30,
				Expense: 32000, Prior: priorCats,
			},
			wantKind: "pace",
			wantSev:  SevGood,
			wantMsg:  "On track for R$ 640,00 this month, 20% below last month. You're running lean.",
		},
		{
			name: "neutral: within 10% of last month",
			md: MonthData{
				Month: "2026-06", Today: "2026-06-15", DaysInMonth: 30,
				Expense: 40000, Prior: priorCats,
			},
			wantKind: "pace",
			wantSev:  SevNeutral,
			wantMsg:  "On track for R$ 800,00 this month, roughly the same as last month (R$ 800,00).",
		},
		{
			name: "no prior history",
			md: MonthData{
				Month: "2026-06", Today: "2026-06-15", DaysInMonth: 30,
				Expense: 47000, Prior: nil,
			},
			wantKind: "pace",
			wantSev:  SevNeutral,
			wantMsg:  "Spent R$ 470,00 so far this month (15 of 30 days).",
		},
		{
			name: "month not started",
			md: MonthData{
				Month: "2026-06", Today: "2026-06-01", DaysInMonth: 30,
				Expense: 0, Prior: priorCats,
			},
			wantKind: "pace",
			wantSev:  SevNeutral,
			wantMsg:  "Month just started — no spending recorded yet.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ins := Compute(tc.md)
			var got *Insight
			for i := range ins {
				if ins[i].Kind == "pace" {
					got = &ins[i]
					break
				}
			}
			if got == nil {
				t.Fatal("no pace insight returned")
			}
			if got.Severity != tc.wantSev {
				t.Errorf("severity = %d, want %d", got.Severity, tc.wantSev)
			}
			if got.Message != tc.wantMsg {
				t.Errorf("message:\n got  %q\nwant %q", got.Message, tc.wantMsg)
			}
		})
	}
}

func TestMoversInsight(t *testing.T) {
	t.Run("bad increase + good decrease", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Categories: []CatAmount{
				{Name: "Food", Amount: 29000},
				{Name: "Transport", Amount: 7000},
			},
			Prior: []CatAmount{
				{Name: "Food", Amount: 20000},
				{Name: "Transport", Amount: 10000},
			},
		}
		ins := Compute(md)
		var movers []Insight
		for _, i := range ins {
			if i.Kind == "movers" {
				movers = append(movers, i)
			}
		}
		if len(movers) != 2 {
			t.Fatalf("want 2 movers insights, got %d", len(movers))
		}
		wantBad := "Food is up 45% from last month — from R$ 200,00 to R$ 290,00. That's the sharpest rise this month."
		if movers[0].Severity != SevBad || movers[0].Message != wantBad {
			t.Errorf("bad mover:\n got  sev=%d %q\nwant sev=%d %q", movers[0].Severity, movers[0].Message, SevBad, wantBad)
		}
		wantGood := "Transport dropped 30% from last month — from R$ 100,00 to R$ 70,00. The biggest improvement."
		if movers[1].Severity != SevGood || movers[1].Message != wantGood {
			t.Errorf("good mover:\n got  sev=%d %q\nwant sev=%d %q", movers[1].Severity, movers[1].Message, SevGood, wantGood)
		}
	})

	t.Run("no movers when no prior data", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Categories: []CatAmount{{Name: "Food", Amount: 29000}},
			Prior:      nil,
		}
		for _, i := range Compute(md) {
			if i.Kind == "movers" {
				t.Errorf("expected no movers insight, got %+v", i)
			}
		}
	})
}

func TestBurndownInsight(t *testing.T) {
	cases := []struct {
		name    string
		budgets []CatBudget
		elapsed int // days elapsed in a 30-day month
		wantSev Severity
		wantMsg string
	}{
		{
			name:    "over budget",
			budgets: []CatBudget{{Name: "Food", Budget: 25000, Actual: 28000}},
			elapsed: 20,
			wantSev: SevBad,
			wantMsg: "Food is over budget — 112% used with 10 days left. You've already spent R$ 30,00 past the limit.",
		},
		{
			name:    "burning fast (>=80% with >5 days left)",
			budgets: []CatBudget{{Name: "Food", Budget: 25000, Actual: 21000}},
			elapsed: 15,
			wantSev: SevBad,
			wantMsg: "Food has burned 84% of its budget and there are still 15 days to go. You have R$ 2,66/day left.",
		},
		{
			name:    "good (<50% used)",
			budgets: []CatBudget{{Name: "Food", Budget: 25000, Actual: 8000}},
			elapsed: 15,
			wantSev: SevGood,
			wantMsg: "Food is at 32% of budget with 15 days left. You have plenty of room.",
		},
		{
			name:    "neutral",
			budgets: []CatBudget{{Name: "Food", Budget: 25000, Actual: 16000}},
			elapsed: 15,
			wantSev: SevNeutral,
			wantMsg: "Food is at 64% of budget with 15 days left.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Construct a today string so daysElapsed returns tc.elapsed in a 30-day month.
			today := fmt.Sprintf("2026-06-%02d", tc.elapsed)
			md := MonthData{
				Month: "2026-06", Today: today, DaysInMonth: 30,
				Budgets: tc.budgets,
			}
			ins := Compute(md)
			var got *Insight
			for i := range ins {
				if ins[i].Kind == "burndown" {
					got = &ins[i]
					break
				}
			}
			if got == nil {
				t.Fatal("no burndown insight returned")
			}
			if got.Severity != tc.wantSev {
				t.Errorf("severity = %d, want %d", got.Severity, tc.wantSev)
			}
			if got.Message != tc.wantMsg {
				t.Errorf("message:\n got  %q\nwant %q", got.Message, tc.wantMsg)
			}
		})
	}

	t.Run("zero-budget first, valid second", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-15", DaysInMonth: 30,
			Budgets: []CatBudget{
				{Name: "Misc", Budget: 0, Actual: 0},
				{Name: "Food", Budget: 25000, Actual: 8000},
			},
		}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "burndown" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("no burndown insight returned")
		}
		if got.Severity != SevGood {
			t.Errorf("severity = %d, want %d", got.Severity, SevGood)
		}
		wantMsg := "Food is at 32% of budget with 15 days left. You have plenty of room."
		if got.Message != wantMsg {
			t.Errorf("message:\n got  %q\nwant %q", got.Message, wantMsg)
		}
	})

	t.Run("all budgets zero or negative", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-15", DaysInMonth: 30,
			Budgets: []CatBudget{
				{Name: "Misc", Budget: 0, Actual: 0},
				{Name: "Food", Budget: -100, Actual: 50},
			},
		}
		ins := Compute(md)
		for i := range ins {
			if ins[i].Kind == "burndown" {
				t.Fatalf("expected no burndown insight, got %+v", ins[i])
			}
		}
	})
}

func TestCommittedInsight(t *testing.T) {
	cases := []struct {
		name      string
		committed money.Money
		expense   money.Money
		wantSev   Severity
		wantMsg   string
	}{
		{
			name:      "bad: 75% committed",
			committed: 75000,
			expense:   100000,
			wantSev:   SevBad,
			wantMsg:   "75% of your spending this month is locked in — recurring bills and installments. Only R$ 250,00 was discretionary.",
		},
		{
			name:      "good: 20% committed",
			committed: 20000,
			expense:   100000,
			wantSev:   SevGood,
			wantMsg:   "Only 20% of spending is committed obligations. R$ 800,00 was fully discretionary this month.",
		},
		{
			name:      "neutral: 45% committed",
			committed: 45000,
			expense:   100000,
			wantSev:   SevNeutral,
			wantMsg:   "45% of spending this month is committed (recurring + installments), 55% discretionary.",
		},
		{
			name:      "no insight when expense is zero",
			committed: 0,
			expense:   0,
			wantSev:   -1, // sentinel: no insight expected
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md := MonthData{
				Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
				Expense:   tc.expense,
				Committed: tc.committed,
			}
			ins := Compute(md)
			var got *Insight
			for i := range ins {
				if ins[i].Kind == "committed" {
					got = &ins[i]
					break
				}
			}
			if tc.wantSev == -1 {
				if got != nil {
					t.Errorf("expected no committed insight, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("no committed insight returned")
			}
			if got.Severity != tc.wantSev {
				t.Errorf("severity = %d, want %d", got.Severity, tc.wantSev)
			}
			if got.Message != tc.wantMsg {
				t.Errorf("message:\n got  %q\nwant %q", got.Message, tc.wantMsg)
			}
		})
	}
}

func TestTopInsight(t *testing.T) {
	t.Run("three entries", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Top: []TxBrief{
				{Title: "Laptop", Amount: 120000, Date: "2026-06-03"},
				{Title: "Dentist", Amount: 35000, Date: "2026-06-10"},
				{Title: "Groceries", Amount: 28000, Date: "2026-06-18"},
			},
		}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "top" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("no top insight returned")
		}
		want := "Largest expenses: Laptop R$ 1.200,00 (2026-06-03), Dentist R$ 350,00 (2026-06-10), Groceries R$ 280,00 (2026-06-18)."
		if got.Message != want {
			t.Errorf("message:\n got  %q\nwant %q", got.Message, want)
		}
		if got.Severity != SevNeutral {
			t.Errorf("severity = %d, want SevNeutral", got.Severity)
		}
	})

	t.Run("no insight when empty", func(t *testing.T) {
		md := MonthData{Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30}
		for _, i := range Compute(md) {
			if i.Kind == "top" {
				t.Errorf("expected no top insight, got %+v", i)
			}
		}
	})
}

func TestAnomalyInsight(t *testing.T) {
	t.Run("anomaly detected", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Categories:  []CatAmount{{Name: "Food", Amount: 45000}},
			TrailingAvg: []CatAmount{{Name: "Food", Amount: 20000}},
		}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "anomaly" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("no anomaly insight returned")
		}
		want := "Food is 125% above its 3-month average this month (R$ 450,00 vs avg R$ 200,00). That's unusual — check what drove it."
		if got.Message != want {
			t.Errorf("message:\n got  %q\nwant %q", got.Message, want)
		}
		if got.Severity != SevBad {
			t.Errorf("severity = %d, want SevBad", got.Severity)
		}
	})

	t.Run("no anomaly when within 50%", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Categories:  []CatAmount{{Name: "Food", Amount: 25000}},
			TrailingAvg: []CatAmount{{Name: "Food", Amount: 20000}},
		}
		for _, i := range Compute(md) {
			if i.Kind == "anomaly" {
				t.Errorf("expected no anomaly, got %+v", i)
			}
		}
	})

	t.Run("no anomaly when no trailing average history", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Categories:  []CatAmount{{Name: "Food", Amount: 100000}},
			TrailingAvg: nil,
		}
		for _, i := range Compute(md) {
			if i.Kind == "anomaly" {
				t.Errorf("expected no anomaly, got %+v", i)
			}
		}
	})

	t.Run("worst anomaly among multiple", func(t *testing.T) {
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Categories: []CatAmount{
				{Name: "Food", Amount: 45000},
				{Name: "Transport", Amount: 32000},
			},
			TrailingAvg: []CatAmount{
				{Name: "Food", Amount: 20000},
				{Name: "Transport", Amount: 20000},
			},
		}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "anomaly" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("no anomaly insight returned")
		}
		want := "Food is 125% above its 3-month average this month (R$ 450,00 vs avg R$ 200,00). That's unusual — check what drove it."
		if got.Message != want {
			t.Errorf("message:\n got  %q\nwant %q", got.Message, want)
		}
	})
}

func TestSavingsInsight(t *testing.T) {
	cases := []struct {
		name    string
		income  money.Money
		expense money.Money
		wantSev Severity
		wantMsg string
	}{
		{
			name:    "net negative",
			income:  300000,
			expense: 350000,
			wantSev: SevBad,
			wantMsg: "You spent R$ 500,00 more than you earned this month. That's not sustainable.",
		},
		{
			name:    "saving less than 10%",
			income:  300000,
			expense: 285000,
			wantSev: SevBad,
			wantMsg: "Saved 5% of income this month — R$ 150,00 out of R$ 3.000,00. That's a thin margin.",
		},
		{
			name:    "good savings",
			income:  300000,
			expense: 210000,
			wantSev: SevGood,
			wantMsg: "Saved 30% of income this month — R$ 900,00 kept out of R$ 3.000,00. That's real — keep it.",
		},
		{
			name:    "neutral savings",
			income:  300000,
			expense: 255000,
			wantSev: SevNeutral,
			wantMsg: "Saved 15% of income this month — R$ 450,00 out of R$ 3.000,00.",
		},
		{
			name:    "no income",
			income:  0,
			expense: 50000,
			wantSev: SevNeutral,
			wantMsg: "No income recorded this month.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md := MonthData{
				Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
				Income:  tc.income,
				Expense: tc.expense,
			}
			ins := Compute(md)
			var got *Insight
			for i := range ins {
				if ins[i].Kind == "savings" {
					got = &ins[i]
					break
				}
			}
			if got == nil {
				t.Fatal("no savings insight returned")
			}
			if got.Severity != tc.wantSev {
				t.Errorf("severity = %d, want %d", got.Severity, tc.wantSev)
			}
			if got.Message != tc.wantMsg {
				t.Errorf("message:\n got  %q\nwant %q", got.Message, tc.wantMsg)
			}
		})
	}
}

func TestUpcomingInsight(t *testing.T) {
	cases := []struct {
		name       string
		upcoming30 money.Money
		expense    money.Money
		wantSev    Severity
		wantMsg    string
	}{
		{
			name:       "bad: upcoming > 50% of month spend",
			upcoming30: 60000,
			expense:    100000,
			wantSev:    SevBad,
			wantMsg:    "R$ 600,00 in recurring bills and installments lands in the next 30 days — that's 60% of this month's total spending. Make sure it's covered.",
		},
		{
			name:       "good: nothing upcoming",
			upcoming30: 0,
			expense:    100000,
			wantSev:    SevGood,
			wantMsg:    "Nothing committed in the next 30 days. Clean slate.",
		},
		{
			name:       "neutral",
			upcoming30: 30000,
			expense:    100000,
			wantSev:    SevNeutral,
			wantMsg:    "R$ 300,00 in recurring and installment obligations due in the next 30 days.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md := MonthData{
				Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
				Expense:    tc.expense,
				Upcoming30: tc.upcoming30,
			}
			ins := Compute(md)
			var got *Insight
			for i := range ins {
				if ins[i].Kind == "upcoming" {
					got = &ins[i]
					break
				}
			}
			if got == nil {
				t.Fatal("no upcoming insight returned")
			}
			if got.Severity != tc.wantSev {
				t.Errorf("severity = %d, want %d", got.Severity, tc.wantSev)
			}
			if got.Message != tc.wantMsg {
				t.Errorf("message:\n got  %q\nwant %q", got.Message, tc.wantMsg)
			}
		})
	}
}

func TestDOWInsight(t *testing.T) {
	t.Run("bad: Friday dominates", func(t *testing.T) {
		// 2026-06-05 is a Friday; 2026-06-12 is also a Friday.
		// 2026-06-03 is a Wednesday.
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Expense: 100000,
			Days: []DayStat{
				{Date: "2026-06-03", Count: 1, Total: 26000}, // Wednesday
				{Date: "2026-06-05", Count: 2, Total: 24000}, // Friday
				{Date: "2026-06-12", Count: 2, Total: 24000}, // Friday
				{Date: "2026-06-10", Count: 1, Total: 26000}, // Wednesday
			},
		}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "dow" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("no dow insight returned")
		}
		// Friday total = 48000, Wednesday total = 52000 -> Wednesday is peak at 52%
		want := "52% of spending this month landed on Wednesdays (R$ 520,00). That's a clear pattern."
		if got.Message != want {
			t.Errorf("message:\n got  %q\nwant %q", got.Message, want)
		}
		if got.Severity != SevBad {
			t.Errorf("severity = %d, want SevBad", got.Severity)
		}
	})

	t.Run("neutral: modest peak", func(t *testing.T) {
		// Peak weekday at exactly 40% of total expense (threshold boundary)
		// Total Expense = 100000, so peak = 40000
		// 2026-06-01 is a Monday, so use Mondays: 2026-06-01, 2026-06-08, 2026-06-15, 2026-06-22, 2026-06-29
		// Monday total = 40000 (peak), rest = 60000
		md := MonthData{
			Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30,
			Expense: 100000,
			Days: []DayStat{
				{Date: "2026-06-01", Count: 1, Total: 10000}, // Monday
				{Date: "2026-06-08", Count: 1, Total: 10000}, // Monday
				{Date: "2026-06-15", Count: 1, Total: 10000}, // Monday
				{Date: "2026-06-22", Count: 1, Total: 10000}, // Monday
				{Date: "2026-06-03", Count: 1, Total: 15000}, // Wednesday
				{Date: "2026-06-05", Count: 1, Total: 15000}, // Friday
				{Date: "2026-06-07", Count: 1, Total: 15000}, // Sunday
				{Date: "2026-06-10", Count: 1, Total: 5000},  // Wednesday
			},
		}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "dow" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("no dow insight returned")
		}
		// Monday total = 40000 = 40% of Expense -> pct = 40, triggers SevNeutral (pct <= 40)
		want := "Mondays are your highest-spend day this month — R$ 400,00 across the month."
		if got.Message != want {
			t.Errorf("message:\n got  %q\nwant %q", got.Message, want)
		}
		if got.Severity != SevNeutral {
			t.Errorf("severity = %d, want SevNeutral", got.Severity)
		}
	})

	t.Run("no insight when no days", func(t *testing.T) {
		md := MonthData{Month: "2026-06", Today: "2026-06-30", DaysInMonth: 30}
		ins := Compute(md)
		var got *Insight
		for i := range ins {
			if ins[i].Kind == "dow" {
				got = &ins[i]
				break
			}
		}
		if got == nil {
			t.Fatal("expected a dow insight even with no days (not enough data)")
		}
		if got.Message != "Not enough daily data to identify spending patterns." {
			t.Errorf("message: %q", got.Message)
		}
	})
}

func TestStreakInsight(t *testing.T) {
	// Helper: build Days from a list of dates that had spending.
	mkDays := func(dates ...string) []DayStat {
		var ds []DayStat
		for _, d := range dates {
			ds = append(ds, DayStat{Date: d, Count: 1, Total: 5000})
		}
		return ds
	}

	cases := []struct {
		name    string
		today   string
		days    []DayStat // dates with spending
		wantSev Severity
		wantMsg string
	}{
		{
			name:  "longest>=7 and currently active",
			today: "2026-06-20",
			// spent on 1,2,3 then 14,15; days 4-13 = 10 no-spend, current streak = days 16-20 = 5
			days:    mkDays("2026-06-01", "2026-06-02", "2026-06-03", "2026-06-14", "2026-06-15"),
			wantSev: SevGood,
			wantMsg: "Your longest no-spend streak this month is 10 days, and you're currently on day 5. Keep it going.",
		},
		{
			name:  "longest>=7 streak ended",
			today: "2026-06-20",
			// spent on 1,2,3 then 12,13,14; longest = 8 (days 4-11); current = 0 (spent on 14,15)
			days:    mkDays("2026-06-01", "2026-06-02", "2026-06-03", "2026-06-12", "2026-06-13", "2026-06-14", "2026-06-15", "2026-06-20"),
			wantSev: SevGood,
			wantMsg: "Your longest no-spend streak this month was 8 days. Strong.",
		},
		{
			name:  "current>=3 streak, longest<7",
			today: "2026-06-06",
			// spent on 1,2,3 then nothing on 4,5,6 -> current=3, longest=3
			days:    mkDays("2026-06-01", "2026-06-02", "2026-06-03"),
			wantSev: SevGood,
			wantMsg: "3 no-spend days in a row so far. Good discipline.",
		},
		{
			name:  "neutral short streak",
			today: "2026-06-10",
			// spent on 1,2,3,4,5,6,7,10 -> longest no-spend = 2 (8,9)
			days:    mkDays("2026-06-01", "2026-06-02", "2026-06-03", "2026-06-04", "2026-06-05", "2026-06-06", "2026-06-07", "2026-06-10"),
			wantSev: SevNeutral,
			wantMsg: "Longest no-spend run this month: 2 days.",
		},
		{
			name:  "all days have spending",
			today: "2026-06-05",
			// spent on all days 1-5 -> longestStreak = 0
			days:    mkDays("2026-06-01", "2026-06-02", "2026-06-03", "2026-06-04", "2026-06-05"),
			wantSev: SevNeutral,
			wantMsg: "No no-spend days recorded this month.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md := MonthData{
				Month: "2026-06", Today: tc.today, DaysInMonth: 30,
				Days: tc.days,
			}
			ins := Compute(md)
			var got *Insight
			for i := range ins {
				if ins[i].Kind == "streak" {
					got = &ins[i]
					break
				}
			}
			if got == nil {
				t.Fatal("no streak insight returned")
			}
			if got.Severity != tc.wantSev {
				t.Errorf("severity = %d, want %d", got.Severity, tc.wantSev)
			}
			if got.Message != tc.wantMsg {
				t.Errorf("message:\n got  %q\nwant %q", got.Message, tc.wantMsg)
			}
		})
	}
}
