package dates

import "testing"

func TestAddMonthsClamp(t *testing.T) {
	cases := []struct {
		in   string
		k    int
		want string
	}{
		{"2026-06-21", 1, "2026-07-21"},
		{"2026-12-15", 1, "2027-01-15"},
		{"2026-01-31", 1, "2026-02-28"}, // clamp to short month
		{"2024-01-31", 1, "2024-02-29"}, // leap year
		{"2026-01-31", 13, "2027-02-28"},
		{"2026-03-31", 1, "2026-04-30"},
		{"2026-06-21", 0, "2026-06-21"},
	}
	for _, c := range cases {
		got, err := AddMonths(c.in, c.k)
		if err != nil {
			t.Errorf("AddMonths(%q,%d) error: %v", c.in, c.k, err)
			continue
		}
		if got != c.want {
			t.Errorf("AddMonths(%q,%d) = %q, want %q", c.in, c.k, got, c.want)
		}
	}

	if _, err := AddMonths("nonsense", 1); err == nil {
		t.Error("expected error on malformed date")
	}
}

func TestInvoiceWindow(t *testing.T) {
	cases := []struct {
		today             string
		c, d              int
		start, close, due string
	}{
		// Nubank-style: today past closing day -> open cycle closes next month.
		{"2026-06-21", 14, 21, "2026-06-15", "2026-07-14", "2026-07-21"},
		// Inter-style: close day 1, due day 7.
		{"2026-06-21", 1, 7, "2026-06-02", "2026-07-01", "2026-07-07"},
		// Today before closing day -> open cycle closes this month.
		{"2026-06-10", 14, 21, "2026-05-15", "2026-06-14", "2026-06-21"},
		// Closing day 31 clamps; due day < closing -> due next month.
		{"2026-03-15", 31, 10, "2026-03-01", "2026-03-31", "2026-04-10"},
	}
	for _, c := range cases {
		start, close, due, err := InvoiceWindow(c.today, c.c, c.d)
		if err != nil {
			t.Errorf("InvoiceWindow(%s,%d,%d) err: %v", c.today, c.c, c.d, err)
			continue
		}
		if start != c.start || close != c.close || due != c.due {
			t.Errorf("InvoiceWindow(%s,%d,%d) = [%s..%s] due %s; want [%s..%s] due %s",
				c.today, c.c, c.d, start, close, due, c.start, c.close, c.due)
		}
	}
}
