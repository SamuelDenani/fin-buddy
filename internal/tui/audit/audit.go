package audit

import (
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/store"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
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
	return loadDataCmd(m.st, m.month, m.today)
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
		m.txTable = buildTxTable(md, m.txDayFilter)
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
			m.data = nil
			m.dataErr = nil
			m.txDayFilter = ""
			m.focusDay = focusedDay{}
			return m, loadDataCmd(m.st, m.month, effectiveToday(m.month, m.today))

		case key.Matches(msg, defaultKeyMap.Right):
			next := nextMonth(m.month)
			if next <= m.today[:7] {
				m.month = next
				m.data = nil
				m.dataErr = nil
				m.txDayFilter = ""
				m.focusDay = focusedDay{}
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
				if m.data != nil {
					m.txTable = buildTxTable(*m.data, m.txDayFilter)
				}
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

func (m Model) View() string {
	return "" // filled in Task 5–8
}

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

func buildTxTable(md insights.MonthData, dayFilter string) table.Model { return table.Model{} }
func buildBudgetTable(md insights.MonthData) table.Model               { return table.Model{} }
