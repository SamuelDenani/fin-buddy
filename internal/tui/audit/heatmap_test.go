package audit

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestBucket(t *testing.T) {
	cases := []struct {
		value, max int64
		want       int
	}{
		{0, 100, 0},
		{0, 0, 0},
		{100, 100, 4},
		{50, 100, 2},
		{1, 100, 1},
		{25, 100, 1},
		{26, 100, 2},
	}
	for _, c := range cases {
		got := bucket(c.value, c.max)
		if got != c.want {
			t.Errorf("bucket(%d, %d) = %d, want %d", c.value, c.max, got, c.want)
		}
	}
}

func TestBucketMonotone(t *testing.T) {
	const max = int64(10000)
	prev := -1
	for v := int64(0); v <= max; v += 100 {
		b := bucket(v, max)
		if b < prev {
			t.Errorf("bucket not monotone: bucket(%d,%d)=%d < prev %d", v, max, b, prev)
		}
		prev = b
	}
}

func TestRenderHeatmap_NoData(t *testing.T) {
	md := &insights.MonthData{
		Month:       "2026-06",
		Today:       "2026-06-21",
		DaysInMonth: 30,
	}
	out := renderHeatmap(md, metricCount, focusedDay{}, "2026-06")
	if out == "" {
		t.Error("renderHeatmap returned empty string")
	}
}

func TestRenderHeatmap_WithData(t *testing.T) {
	md := &insights.MonthData{
		Month:       "2026-06",
		Today:       "2026-06-21",
		DaysInMonth: 30,
		Days: []insights.DayStat{
			{Date: "2026-06-10", Count: 3, Total: money.Money(15000)},
			{Date: "2026-06-15", Count: 1, Total: money.Money(5000)},
		},
	}
	countOut := renderHeatmap(md, metricCount, focusedDay{}, "2026-06")
	spendOut := renderHeatmap(md, metricSpend, focusedDay{}, "2026-06")
	if countOut == spendOut {
		t.Error("count and spend renders should differ when data present")
	}
}

func TestRenderHeatmap_NilData(t *testing.T) {
	out := renderHeatmap(nil, metricCount, focusedDay{}, "2026-06")
	if out != "(loading...)" {
		t.Errorf("nil data = %q, want loading indicator", out)
	}
}
