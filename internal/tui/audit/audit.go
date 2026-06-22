package audit

import (
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/store"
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
		st:       st,
		month:    month,
		today:    today,
		opts:     opts,
		aiResult: make(map[string]string),
	}
}

func (m Model) Init() tea.Cmd {
	return loadDataCmd(m.st, m.month, m.today)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, nil // filled in Task 4
}

func (m Model) View() string {
	return "" // filled in Task 5–8
}

// loadDataCmd is a placeholder command that loads data for the month.
func loadDataCmd(st *store.Store, month, today string) tea.Cmd {
	return func() tea.Msg {
		return nil
	}
}
