package audit

import (
	"fmt"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/charmbracelet/lipgloss"
)

const bucketCount = 5

var heatCells = [bucketCount]string{"·", "░", "▒", "▓", "█"}

var heatColors = [bucketCount]lipgloss.Color{
	lipgloss.Color("240"),
	lipgloss.Color("22"),
	lipgloss.Color("28"),
	lipgloss.Color("34"),
	lipgloss.Color("46"),
}

// bucket maps a value into [0, bucketCount-1]; value 0 or max 0 yields 0.
// The (value-1) term makes value==max land on bucketCount-1 and the lowest
// non-zero value land on 1, so the scale is not skewed toward the top bucket.
func bucket(value, max int64) int {
	if max == 0 || value == 0 {
		return 0
	}
	b := int((value-1)*int64(bucketCount-1)/max) + 1
	if b >= bucketCount {
		b = bucketCount - 1
	}
	return b
}

// renderHeatmap renders the trailing-12-month activity grid for currentMonth.
func renderHeatmap(md *insights.MonthData, metric heatmapMetric, focus focusedDay, currentMonth string) string {
	if md == nil {
		return "(loading...)"
	}

	dayMap := make(map[string]insights.DayStat, len(md.Days))
	for _, d := range md.Days {
		dayMap[d.Date] = d
	}

	refT, err := time.Parse("2006-01", currentMonth)
	if err != nil {
		return "(invalid month)"
	}
	gridStart := time.Date(refT.Year(), refT.Month()-11, 1, 0, 0, 0, 0, time.UTC)
	for gridStart.Weekday() != time.Monday {
		gridStart = gridStart.AddDate(0, 0, -1)
	}
	gridEnd := time.Date(refT.Year(), refT.Month()+1, 0, 0, 0, 0, 0, time.UTC)

	valueOf := func(ds insights.DayStat) int64 {
		if metric == metricCount {
			return int64(ds.Count)
		}
		return int64(ds.Total)
	}

	var maxVal int64
	for d := gridStart; !d.After(gridEnd); d = d.AddDate(0, 0, 1) {
		if v := valueOf(dayMap[d.Format("2006-01-02")]); v > maxVal {
			maxVal = v
		}
	}

	type cell struct {
		date    string
		bkt     int
		inCur   bool
		isFocus bool
	}
	var cols [][]cell
	cur := gridStart
	for !cur.After(gridEnd) {
		// row 0 = Monday .. row 6 = Sunday; gridStart is a Monday.
		col := make([]cell, 7)
		for row := 0; row < 7; row++ {
			if cur.After(gridEnd) {
				continue
			}
			date := cur.Format("2006-01-02")
			col[row] = cell{
				date:    date,
				bkt:     bucket(valueOf(dayMap[date]), maxVal),
				inCur:   cur.Format("2006-01") == currentMonth,
				isFocus: date == focus.date,
			}
			cur = cur.AddDate(0, 0, 1)
		}
		cols = append(cols, col)
	}

	dayLabels := []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}
	var rows [7]strings.Builder
	for ci, col := range cols {
		for ri, c := range col {
			if ci == 0 {
				rows[ri].WriteString(dayLabels[ri] + " ")
			}
			if c.date == "" {
				rows[ri].WriteString("  ")
				continue
			}
			style := lipgloss.NewStyle().Foreground(heatColors[c.bkt])
			if c.inCur {
				style = style.Bold(true)
			}
			if c.isFocus {
				style = style.Reverse(true)
			}
			rows[ri].WriteString(style.Render(heatCells[c.bkt]) + " ")
		}
	}

	var b strings.Builder
	b.WriteString(renderMonthLabels(gridStart, gridEnd, len(cols)) + "\n")
	for i := 0; i < 7; i++ {
		b.WriteString(rows[i].String() + "\n")
	}

	metricLabel := "count"
	if metric == metricSpend {
		metricLabel = "spend"
	}
	b.WriteString("\n  ")
	for i, ch := range heatCells {
		b.WriteString(lipgloss.NewStyle().Foreground(heatColors[i]).Render(ch) + " ")
	}
	b.WriteString(fmt.Sprintf("  metric: %s  (t to toggle)", metricLabel))
	if focus.date != "" {
		b.WriteString(fmt.Sprintf("  focused: %s", focus.date))
		if focus.inMonth {
			ds := dayMap[focus.date]
			if metric == metricCount {
				b.WriteString(fmt.Sprintf(" (%d txns)", ds.Count))
			} else {
				b.WriteString(fmt.Sprintf(" (%s)", ds.Total.String()))
			}
		}
	}
	return b.String()
}

// renderMonthLabels builds a label row aligned to the grid: a 3-char prefix to
// match the weekday gutter, then 2 chars per week column (matching each cell's
// "X " width). A month's abbreviated name is written at the column where that
// month first appears, overflowing right into the following blank slots.
func renderMonthLabels(gridStart, gridEnd time.Time, nCols int) string {
	width := 3 + nCols*2
	buf := make([]byte, width)
	for i := range buf {
		buf[i] = ' '
	}
	cur := gridStart
	prevLabel := ""
	nextFree := 0 // leftmost column a label may start at, to avoid overlap
	for i := 0; i < nCols; i++ {
		label := cur.Format("Jan")
		if label != prevLabel {
			prevLabel = label
			off := 3 + i*2
			// The rewind to Monday can place a stray leading week in the prior
			// month one column before the first full month; skip a label that
			// would overwrite the previous one (first write wins).
			if off >= nextFree {
				for j := 0; j < len(label) && off+j < width; j++ {
					buf[off+j] = label[j]
				}
				nextFree = off + len(label) + 1
			}
		}
		cur = cur.AddDate(0, 0, 7)
		if cur.After(gridEnd) {
			break
		}
	}
	return string(buf)
}
