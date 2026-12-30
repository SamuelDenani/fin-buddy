package audit

import (
	"context"
	"fmt"
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

func buildTxTable(c core.Caller, md insights.MonthData, dayFilter string) (table.Model, error) {
	in := core.ListEntries{Month: md.Month}
	if dayFilter != "" {
		in.From = dayFilter
		in.To = dayFilter
		in.Month = ""
	}
	res, err := core.Do[[]core.Entry](context.Background(), c, "list_entries", in)
	if err != nil {
		return table.Model{}, fmt.Errorf("list transactions: %w", err)
	}

	cols := []table.Column{
		{Title: "DATE", Width: 11},
		{Title: "TYPE", Width: 8},
		{Title: "AMOUNT", Width: 14},
		{Title: "CATEGORY", Width: 14},
		{Title: "TITLE", Width: 24},
		{Title: "METHOD", Width: 12},
	}

	rows := make([]table.Row, 0, len(res.Data))
	for _, tx := range res.Data {
		amtStr := tx.Amount.String()
		if tx.Type == model.Expense {
			amtStr = "-" + amtStr
		}
		rows = append(rows, table.Row{
			tx.Date,
			string(tx.Type),
			amtStr,
			tx.Category,
			tx.Title,
			dash(tx.Method),
		})
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithHeight(20),
	)
	s := table.DefaultStyles()
	s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("240")).BorderBottom(true).Bold(true)
	s.Selected = s.Selected.Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57")).Bold(false)
	t.SetStyles(s)
	return t, nil
}

func renderTransactionsTabView(m Model) string {
	var b strings.Builder
	if m.txDayFilter != "" {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render(
			fmt.Sprintf("Filtered to %s (press 2 to clear filter)", m.txDayFilter)) + "\n")
	}
	if m.data == nil {
		b.WriteString("(loading...)")
		return b.String()
	}
	b.WriteString(m.txTable.View())
	return b.String()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
