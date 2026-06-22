package audit

import (
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/store"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

type tab int

const (
	tabHeatmap tab = iota
	tabTransactions
	tabCategories
	tabBudgets
	tabInsights
	tabCount
)

type heatmapMetric int

const (
	metricCount heatmapMetric = iota
	metricSpend
)

// focusedDay holds the date string currently highlighted on the heatmap.
type focusedDay struct {
	date    string // YYYY-MM-DD; "" = none
	inMonth bool   // whether date is in the current month
}

// aiState tracks async AI fetch status.
type aiState int

const (
	aiIdle aiState = iota
	aiFetching
	aiDone
	aiError
)

// Model is the Bubble Tea model for fin audit. All fields are unexported;
// callers interact through Init/Update/View only.
type Model struct {
	st    *store.Store
	month string // YYYY-MM; the shared current-month state
	today string // YYYY-MM-DD
	opts  Options

	activeTab   tab
	heatMetric  heatmapMetric
	focusDay    focusedDay
	txDayFilter string // YYYY-MM-DD; non-empty when Transactions was entered from heatmap
	showHelp    bool

	// Loaded data (nil = not yet loaded for this month).
	data    *insights.MonthData
	dataErr error

	// Tab-specific render state.
	txTable     table.Model
	budgetTable table.Model

	// Insights tab.
	computed []insights.Insight
	aiStatus aiState
	aiResult map[string]string // keyed by month
	aiErr    string
	width    int
	height   int

	// Style tracking (using lipgloss for consistency).
	_ lipgloss.Style
}
