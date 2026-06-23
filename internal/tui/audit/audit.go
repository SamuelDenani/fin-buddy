package audit

import (
	"fmt"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/store"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// AIFetch fetches an AI narrative for the given month data + computed insights.
// nil => AI disabled in the UI.
type AIFetch func(md insights.MonthData, ins []insights.Insight) (string, error)

// Options configures optional capabilities injected by the CLI layer.
type Options struct {
	AIEnabled bool
	AIFetch   AIFetch
}

// New constructs the audit model for a given month.
func New(st *store.Store, month, today string, opts Options) Model {
	return Model{
		st:         st,
		month:      month,
		today:      today,
		opts:       opts,
		heatMetric: metricCount,
		aiResult:   make(map[string]string),
	}
}

func (m Model) Init() tea.Cmd {
	return loadDataCmd(m.st, m.month, effectiveToday(m.month, m.today))
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case dataLoadedMsg:
		if msg.month != m.month {
			return m, nil
		}
		if msg.err != nil {
			m.dataErr = msg.err
			return m, nil
		}
		md := msg.data
		m.data = &md
		m.computed = insights.Compute(md)
		m.refreshTxTable()
		m.budgetTable = buildBudgetTable(md)
		return m, nil

	case aiResultMsg:
		if msg.month != m.month {
			return m, nil
		}
		m.aiStatus = aiDone
		if msg.err != nil {
			m.aiStatus = aiError
			m.aiErr = msg.err.Error()
			return m, nil
		}
		m.aiResult[msg.month] = msg.text
		return m, nil

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, defaultKeyMap.Quit):
			return m, tea.Quit

		case key.Matches(msg, defaultKeyMap.Help):
			m.showHelp = !m.showHelp
			return m, nil

		case key.Matches(msg, defaultKeyMap.Tab1):
			m.activeTab = tabHeatmap
			return m, nil
		case key.Matches(msg, defaultKeyMap.Tab2):
			m.activeTab = tabTransactions
			m.txDayFilter = ""
			m.refreshTxTable()
			return m, nil
		case key.Matches(msg, defaultKeyMap.Tab3):
			m.activeTab = tabCategories
			return m, nil
		case key.Matches(msg, defaultKeyMap.Tab4):
			m.activeTab = tabBudgets
			return m, nil
		case key.Matches(msg, defaultKeyMap.Tab5):
			m.activeTab = tabInsights
			return m, nil

		case key.Matches(msg, defaultKeyMap.Tab):
			m.activeTab = (m.activeTab + 1) % tabCount
			return m, nil
		case key.Matches(msg, defaultKeyMap.ShiftTab):
			m.activeTab = (m.activeTab + tabCount - 1) % tabCount
			return m, nil

		case key.Matches(msg, defaultKeyMap.Left):
			m.month = prevMonth(m.month)
			m.resetForMonthChange()
			return m, loadDataCmd(m.st, m.month, effectiveToday(m.month, m.today))

		case key.Matches(msg, defaultKeyMap.Right):
			next := nextMonth(m.month)
			if next <= m.today[:7] {
				m.month = next
				m.resetForMonthChange()
				return m, loadDataCmd(m.st, m.month, effectiveToday(m.month, m.today))
			}
			return m, nil

		case key.Matches(msg, defaultKeyMap.ToggleMetric):
			if m.activeTab == tabHeatmap {
				if m.heatMetric == metricCount {
					m.heatMetric = metricSpend
				} else {
					m.heatMetric = metricCount
				}
			}
			return m, nil

		case key.Matches(msg, defaultKeyMap.Enter):
			if m.activeTab == tabHeatmap && m.focusDay.date != "" && m.focusDay.inMonth {
				m.txDayFilter = m.focusDay.date
				m.refreshTxTable()
				m.activeTab = tabTransactions
			}
			return m, nil

		case key.Matches(msg, defaultKeyMap.AIFetch):
			if m.activeTab == tabInsights {
				if m.opts.AIFetch == nil {
					return m, nil
				}
				if _, cached := m.aiResult[m.month]; cached {
					return m, nil
				}
				if m.aiStatus == aiFetching {
					return m, nil
				}
				if m.data == nil {
					return m, nil
				}
				m.aiStatus = aiFetching
				return m, fetchAICmd(m.opts.AIFetch, *m.data, m.computed, m.month)
			}
			return m, nil
		}
	}
	return m, nil
}

// resetForMonthChange clears all month-scoped state before a reload so no stale
// data from the prior month is rendered or acted on while the new month loads.
func (m *Model) resetForMonthChange() {
	m.data = nil
	m.dataErr = nil
	m.txDayFilter = ""
	m.focusDay = focusedDay{}
	m.aiStatus = aiIdle
	m.aiErr = ""
}

// refreshTxTable rebuilds the transactions table for the current month and day
// filter. A store failure is surfaced through dataErr instead of silently
// leaving an empty table that looks like a month with no transactions.
func (m *Model) refreshTxTable() {
	if m.data == nil {
		return
	}
	t, err := buildTxTableFromStore(m.st, *m.data, m.txDayFilter)
	if err != nil {
		m.dataErr = err
		return
	}
	m.txTable = t
}

func (m Model) View() string {
	header := renderTabBar(m.activeTab, m.month)
	var content string
	switch m.activeTab {
	case tabHeatmap:
		content = renderHeatmap(m.data, m.heatMetric, m.focusDay, m.month)
	case tabTransactions:
		content = renderTransactionsTab(m)
	case tabCategories:
		content = renderCategoriesTab(m)
	case tabBudgets:
		content = renderBudgetsTab(m)
	case tabInsights:
		content = renderInsightsTab(m)
	}
	footer := renderFooter(m)
	if m.showHelp {
		return header + "\n" + renderHelp() + "\n" + footer
	}
	return header + "\n" + content + "\n" + footer
}

func renderTabBar(active tab, month string) string {
	names := []string{"Heatmap", "Transactions", "Categories", "Budgets", "Insights"}
	var parts []string
	for i, name := range names {
		label := fmt.Sprintf("[%d] %s", i+1, name)
		if tab(i) == active {
			parts = append(parts, lipgloss.NewStyle().Bold(true).Underline(true).Render(label))
		} else {
			parts = append(parts, lipgloss.NewStyle().Faint(true).Render(label))
		}
	}
	bar := strings.Join(parts, "  ")
	monthStr := lipgloss.NewStyle().Bold(true).Render("  ← " + month + " →")
	return bar + monthStr
}

func renderFooter(m Model) string {
	if m.dataErr != nil {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("error: " + m.dataErr.Error())
	}
	return lipgloss.NewStyle().Faint(true).Render("q quit  ? help  ←/→ month  tab switch tabs")
}

func renderHelp() string {
	km := defaultKeyMap
	lines := []string{
		km.Tab1.Help().Key + "–" + km.Tab5.Help().Key + "  switch tabs",
		km.Left.Help().Key + "/" + km.Right.Help().Key + "  prev/next month",
		km.ToggleMetric.Help().Key + "  toggle heatmap metric (count/spend)",
		km.Enter.Help().Key + "  drill heatmap day → transactions",
		km.AIFetch.Help().Key + "  fetch AI take (Insights tab)",
		km.Help.Help().Key + "  toggle help",
		km.Quit.Help().Key + "  quit",
	}
	return strings.Join(lines, "\n")
}

func renderTransactionsTab(m Model) string { return renderTransactionsTabView(m) }
func renderCategoriesTab(m Model) string   { return renderCategoriesTabView(m) }
func renderBudgetsTab(m Model) string      { return renderBudgetsTabView(m) }
func renderInsightsTab(m Model) string     { return renderInsightsTabView(m) }

func prevMonth(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.AddDate(0, -1, 0).Format("2006-01")
}

func nextMonth(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

func effectiveToday(month, realToday string) string {
	if len(realToday) < 7 {
		return realToday
	}
	if month == realToday[:7] {
		return realToday
	}
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return realToday
	}
	lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	return lastDay.Format("2006-01-02")
}

func fetchAICmd(fn AIFetch, md insights.MonthData, ins []insights.Insight, month string) tea.Cmd {
	return func() tea.Msg {
		text, err := fn(md, ins)
		return aiResultMsg{text: text, err: err, month: month}
	}
}
