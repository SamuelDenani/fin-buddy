package installment

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func sum(ps []money.Money) money.Money {
	var s money.Money
	for _, p := range ps {
		s += p
	}
	return s
}

func TestSplitKnownCases(t *testing.T) {
	cases := []struct {
		total int64
		n     int
		want  []int64
	}{
		{10000, 3, []int64{3334, 3333, 3333}}, // R$ 100,00 / 3
		{10000, 4, []int64{2500, 2500, 2500, 2500}},
		{100, 3, []int64{34, 33, 33}},
		{5, 5, []int64{1, 1, 1, 1, 1}},
		{10000, 1, []int64{10000}},
		{7, 2, []int64{4, 3}},
	}
	for _, c := range cases {
		got := Split(money.Money(c.total), c.n)
		if len(got) != c.n {
			t.Errorf("Split(%d,%d) len = %d, want %d", c.total, c.n, len(got), c.n)
			continue
		}
		if int64(sum(got)) != c.total {
			t.Errorf("Split(%d,%d) sum = %d, want %d", c.total, c.n, sum(got), c.total)
		}
		for i := range got {
			if int64(got[i]) != c.want[i] {
				t.Errorf("Split(%d,%d)[%d] = %d, want %d", c.total, c.n, i, got[i], c.want[i])
			}
		}
	}
}

// The non-negotiable: parcels ALWAYS sum to the exact total, and differ by at
// most one cent (the remainder front-loaded).
func TestSplitSumInvariant(t *testing.T) {
	for total := int64(0); total <= 1000; total += 3 {
		for n := 1; n <= 13; n++ {
			got := Split(money.Money(total), n)
			if len(got) != n {
				t.Fatalf("Split(%d,%d) len %d", total, n, len(got))
			}
			if int64(sum(got)) != total {
				t.Fatalf("Split(%d,%d) sum %d != %d", total, n, sum(got), total)
			}
			for i := 1; i < n; i++ {
				if d := got[i-1] - got[i]; d < 0 || d > 1 {
					t.Fatalf("Split(%d,%d) parcels not within 1 cent: %v", total, n, got)
				}
			}
		}
	}
}

func TestRedistributeUnpaid(t *testing.T) {
	// Two parcels paid, one unpaid: the unpaid one absorbs the remainder.
	unpaid, err := RedistributeUnpaid(money.Money(10000), []money.Money{3334, 3333}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(unpaid) != 1 || unpaid[0] != 3333 {
		t.Errorf("got %v, want [3333]", unpaid)
	}

	// No paid parcels: behaves like a fresh split.
	unpaid, err = RedistributeUnpaid(money.Money(10000), nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if int64(sum(unpaid))+0 != 10000 || len(unpaid) != 3 {
		t.Errorf("got %v (sum %d), want 3 parcels summing 10000", unpaid, sum(unpaid))
	}

	// Paid exceeds total -> error.
	if _, err := RedistributeUnpaid(money.Money(100), []money.Money{200}, 1); err == nil {
		t.Error("expected error when paid exceeds total")
	}

	// No unpaid parcels left but money remains -> error.
	if _, err := RedistributeUnpaid(money.Money(100), []money.Money{50}, 0); err == nil {
		t.Error("expected error when remainder cannot be placed")
	}
}
