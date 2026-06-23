package audit

import (
	"fmt"
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/charmbracelet/lipgloss"
)

const barWidth = 40

func renderCategoriesTabView(m Model) string {
	if m.data == nil {
		return "(loading...)"
	}
	md := m.data
	if len(md.Categories) == 0 {
		return "No expenses this month."
	}

	var maxTotal money.Money
	for _, c := range md.Categories {
		if c.Amount > maxTotal {
			maxTotal = c.Amount
		}
	}

	if maxTotal == 0 {
		return "No expenses this month."
	}

	budgetMap := make(map[string]money.Money, len(md.Budgets))
	for _, b := range md.Budgets {
		budgetMap[b.Name] = b.Budget
	}

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("Spending by category") + "\n\n")

	for _, c := range md.Categories {
		filled := int(int64(c.Amount) * int64(barWidth) / int64(maxTotal))
		if filled < 1 && c.Amount > 0 {
			filled = 1
		}
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		barStyled := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Render(bar)

		pctStr := ""
		if bgt, ok := budgetMap[c.Name]; ok && bgt > 0 {
			pct := int(int64(c.Amount) * 100 / int64(bgt))
			pctStr = fmt.Sprintf("  %d%% of budget", pct)
			if c.Amount > bgt {
				pctStr = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render(pctStr)
			}
		}

		b.WriteString(fmt.Sprintf("%-16s %s  %s%s\n",
			c.Name, barStyled, c.Amount.String(), pctStr))
	}
	return b.String()
}
