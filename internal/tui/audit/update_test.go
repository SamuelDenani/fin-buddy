package audit

import (
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
	tea "github.com/charmbracelet/bubbletea"
)

func seedModel(t *testing.T) Model {
	t.Helper()
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, "2026-06", "2026-06-21", Options{})
}

func update(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

func TestTabSwitching(t *testing.T) {
	m := seedModel(t)
	if m.activeTab != tabHeatmap {
		t.Fatalf("initial tab = %v, want tabHeatmap", m.activeTab)
	}

	m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	if m2.activeTab != tabTransactions {
		t.Errorf("after '2': tab = %v, want tabTransactions", m2.activeTab)
	}

	m3 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'5'}})
	if m3.activeTab != tabInsights {
		t.Errorf("after '5': tab = %v, want tabInsights", m3.activeTab)
	}
}

func TestTabCycle(t *testing.T) {
	m := seedModel(t)
	// Tab forward through all 5 tabs and back to Heatmap.
	for i := 0; i < int(tabCount); i++ {
		m = update(m, tea.KeyMsg{Type: tea.KeyTab})
	}
	if m.activeTab != tabHeatmap {
		t.Errorf("after full tab cycle: tab = %v, want tabHeatmap", m.activeTab)
	}
}

func TestMonthNavPrev(t *testing.T) {
	m := seedModel(t)
	m2 := update(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m2.month != "2026-05" {
		t.Errorf("after ←: month = %q, want 2026-05", m2.month)
	}
	if m2.data != nil {
		t.Error("data should be cleared on month change")
	}
}

func TestMonthNavNextCapped(t *testing.T) {
	m := seedModel(t) // today = 2026-06-21; month = 2026-06 (current)
	m2 := update(m, tea.KeyMsg{Type: tea.KeyRight})
	// Cannot go past today's month.
	if m2.month != "2026-06" {
		t.Errorf("after → on current month: month = %q, want 2026-06 (no advance past today)", m2.month)
	}
}

func TestMonthNavNextPastMonth(t *testing.T) {
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	m := New(st, "2026-04", "2026-06-21", Options{})
	m2 := update(m, tea.KeyMsg{Type: tea.KeyRight})
	if m2.month != "2026-05" {
		t.Errorf("after → on past month: month = %q, want 2026-05", m2.month)
	}
}

func TestMonthChangeResetsAIState(t *testing.T) {
	m := seedModel(t)
	m.aiStatus = aiDone
	m.aiErr = "stale error from prior month"
	m2 := update(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m2.aiStatus != aiIdle {
		t.Errorf("after month change: aiStatus = %v, want aiIdle", m2.aiStatus)
	}
	if m2.aiErr != "" {
		t.Errorf("after month change: aiErr = %q, want empty", m2.aiErr)
	}
}

func TestHeatmapMetricToggle(t *testing.T) {
	m := seedModel(t)
	if m.heatMetric != metricCount {
		t.Fatalf("initial metric = %v, want metricCount", m.heatMetric)
	}
	m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m2.heatMetric != metricSpend {
		t.Errorf("after 't' on heatmap: metric = %v, want metricSpend", m2.heatMetric)
	}
	// 't' on non-heatmap tab does nothing.
	m3 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}}) // switch to transactions
	m4 := update(m3, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m4.heatMetric != metricCount {
		t.Errorf("'t' on non-heatmap tab changed metric to %v", m4.heatMetric)
	}
}

func TestHelpToggle(t *testing.T) {
	m := seedModel(t)
	m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if !m2.showHelp {
		t.Error("showHelp should be true after '?'")
	}
	m3 := update(m2, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if m3.showHelp {
		t.Error("showHelp should be false after second '?'")
	}
}

func TestDataLoadedMsg_Accepted(t *testing.T) {
	m := seedModel(t)
	md := insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	m2 := update(m, dataLoadedMsg{data: md, month: "2026-06"})
	if m2.data == nil {
		t.Error("data not set after dataLoadedMsg")
	}
}

func TestDataLoadedMsg_Stale(t *testing.T) {
	m := seedModel(t)
	md := insights.MonthData{Month: "2026-05", Today: "2026-05-31", DaysInMonth: 31}
	m2 := update(m, dataLoadedMsg{data: md, month: "2026-05"}) // stale: m.month = 2026-06
	if m2.data != nil {
		t.Error("stale dataLoadedMsg should not update data")
	}
}

func TestEnterHeatmapDrillsToTransactions(t *testing.T) {
	m := seedModel(t)
	m.focusDay = focusedDay{date: "2026-06-10", inMonth: true}
	// Seed data so buildTxTable has something to work with.
	m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	m2 := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m2.activeTab != tabTransactions {
		t.Errorf("after enter on heatmap day: tab = %v, want tabTransactions", m2.activeTab)
	}
	if m2.txDayFilter != "2026-06-10" {
		t.Errorf("txDayFilter = %q, want 2026-06-10", m2.txDayFilter)
	}
}

func TestTransactionsTab_DrillThenClearRebuildsTable(t *testing.T) {
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	catID, err := st.CreateCategory(model.Category{Name: "Food", Kind: "expense"})
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	for _, d := range []string{"2026-06-10", "2026-06-15"} {
		if _, err := st.CreateTransaction(model.Transaction{
			Type: model.Expense, Amount: money.Money(5000), CategoryID: catID,
			Title: "lunch", Date: d,
		}); err != nil {
			t.Fatalf("CreateTransaction %s: %v", d, err)
		}
	}

	m := New(st, "2026-06", "2026-06-21", Options{})
	m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	m.focusDay = focusedDay{date: "2026-06-10", inMonth: true}

	// Drill into a single day: table scopes to that day's one transaction.
	m = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if got := len(m.txTable.Rows()); got != 1 {
		t.Fatalf("after drill: table rows = %d, want 1", got)
	}

	// Pressing '2' clears the filter and must rebuild the table to the full month.
	m = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	if m.txDayFilter != "" {
		t.Errorf("after '2': txDayFilter = %q, want empty", m.txDayFilter)
	}
	if got := len(m.txTable.Rows()); got != 2 {
		t.Errorf("after clearing filter: table rows = %d, want 2 (stale-table regression)", got)
	}
}

func TestEffectiveToday(t *testing.T) {
	cases := []struct {
		month, today, want string
	}{
		{"2026-06", "2026-06-21", "2026-06-21"},
		{"2026-05", "2026-06-21", "2026-05-31"},
		{"2026-02", "2026-06-21", "2026-02-28"},
		{"2026-06", "", ""}, // malformed realToday: no panic, returned as-is
		{"2026-06", "x", "x"},
	}
	for _, c := range cases {
		got := effectiveToday(c.month, c.today)
		if got != c.want {
			t.Errorf("effectiveToday(%q, %q) = %q, want %q", c.month, c.today, got, c.want)
		}
	}
}

func TestViewNonEmpty(t *testing.T) {
	m := seedModel(t)
	m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	v := m.View()
	if v == "" {
		t.Error("View() returned empty string")
	}
}

func TestAIKeyBeforeDataLoaded(t *testing.T) {
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	// Create model on Insights tab with data not yet loaded (m.data == nil).
	m := New(st, "2026-06", "2026-06-21", Options{
		AIFetch: func(md insights.MonthData, ins []insights.Insight) (string, error) {
			return "test", nil
		},
	})
	m.activeTab = tabInsights
	m.data = nil // explicitly ensure data is not loaded

	// Send 'a' key (AIFetch).
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	nextModel := next.(Model)

	// Assert: aiStatus should NOT be aiFetching; it should remain idle (zero).
	if nextModel.aiStatus != aiIdle {
		t.Errorf("after 'a' with data==nil: aiStatus = %v, want aiIdle", nextModel.aiStatus)
	}

	// Assert: no command issued.
	if cmd != nil {
		t.Errorf("after 'a' with data==nil: cmd = %v, want nil", cmd)
	}
}

// TestInitPreserveRealToday verifies that New() stores real today (not the
// past-month's last day) in m.today, so forward nav from a past month still works.
func TestInitPreserveRealToday(t *testing.T) {
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	m := New(st, "2026-03", "2026-06-21", Options{})

	if m.today != "2026-06-21" {
		t.Errorf("m.today = %q, want 2026-06-21 (real today must not be clamped to past month)", m.today)
	}
}

// TestInitPastMonthForwardNav verifies that Right nav from a past month advances
// correctly — a regression that would occur if the CLI passed the past month's
// last day as today (permanently blocking the nav cap check next <= m.today[:7]).
func TestInitPastMonthForwardNav(t *testing.T) {
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	m := New(st, "2026-03", "2026-06-21", Options{})

	m2 := update(m, tea.KeyMsg{Type: tea.KeyRight})
	if m2.month != "2026-04" {
		t.Errorf("after → from past month 2026-03: month = %q, want 2026-04", m2.month)
	}
}
