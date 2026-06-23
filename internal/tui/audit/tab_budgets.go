package audit

import (
	"fmt"
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

func buildBudgetTable(md insights.MonthData) table.Model {
	cols := []table.Column{
		{Title: "CATEGORY", Width: 16},
		{Title: "BUDGET", Width: 14},
		{Title: "ACTUAL", Width: 14},
		{Title: "REMAINING", Width: 14},
		{Title: "STATUS", Width: 10},
	}

	rows := make([]table.Row, 0, len(md.Budgets))
	for _, b := range md.Budgets {
		var status string
		var remStr string

		if b.Budget > 0 && b.Actual >= b.Budget {
			overage := b.Actual - b.Budget
			remStr = "-" + overage.String()
			status = "OVER"
		} else {
			remaining := b.Budget - b.Actual
			remStr = remaining.String()
			if b.Budget > 0 && int64(b.Actual)*100/int64(b.Budget) >= 80 {
				status = "warn"
			} else {
				status = "ok"
			}
		}

		rows = append(rows, table.Row{
			b.Name,
			b.Budget.String(),
			b.Actual.String(),
			remStr,
			status,
		})
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithRows(rows),
		table.WithFocused(false),
		table.WithHeight(20),
	)
	s := table.DefaultStyles()
	s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("240")).BorderBottom(true).Bold(true)
	t.SetStyles(s)
	return t
}

func renderBudgetsTabView(m Model) string {
	if m.data == nil {
		return "(loading...)"
	}
	if len(m.data.Budgets) == 0 {
		return "No budgets set for this month. Use `fin budget set` to configure them."
	}
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(
		fmt.Sprintf("Budget vs actual — %s", m.month)) + "\n\n")
	b.WriteString(m.budgetTable.View())
	return b.String()
}
