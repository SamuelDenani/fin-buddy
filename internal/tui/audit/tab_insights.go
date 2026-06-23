package audit

import (
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/charmbracelet/lipgloss"
)

var (
	sevBadStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	sevGoodStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	sevNeutralStyle = lipgloss.NewStyle()
	titleStyle      = lipgloss.NewStyle().Bold(true)
	dimStyle        = lipgloss.NewStyle().Faint(true)
	separator       = strings.Repeat("─", 60)
)

func insightStyle(sev insights.Severity) lipgloss.Style {
	switch sev {
	case insights.SevBad:
		return sevBadStyle
	case insights.SevGood:
		return sevGoodStyle
	default:
		return sevNeutralStyle
	}
}

func renderInsightsTabView(m Model) string {
	var b strings.Builder

	b.WriteString(lipgloss.NewStyle().Bold(true).Render("Insights — "+m.month) + "\n\n")

	if m.data == nil {
		b.WriteString("(loading...)")
		return b.String()
	}

	if len(m.computed) == 0 {
		b.WriteString("No data to compute insights from.")
	} else {
		for _, ins := range m.computed {
			sty := insightStyle(ins.Severity)
			b.WriteString(titleStyle.Render(ins.Title) + "\n")
			b.WriteString(sty.Render(ins.Message) + "\n\n")
		}
	}

	b.WriteString(separator + "\n")
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("AI take") + "\n\n")

	switch {
	case m.opts.AIFetch == nil && !m.opts.AIEnabled:
		b.WriteString(dimStyle.Render(
			"AI insights are disabled. Set `fin config set ai.enabled true` and export ANTHROPIC_API_KEY to enable."))

	case m.opts.AIEnabled && m.opts.AIFetch == nil:
		b.WriteString(dimStyle.Render(
			"AI is enabled but the Phase 4 client is not yet wired."))

	case m.opts.AIFetch != nil && m.aiStatus == aiIdle:
		b.WriteString(dimStyle.Render("Press `a` to fetch AI take for this month."))

	case m.aiStatus == aiFetching:
		b.WriteString("Fetching AI take...")

	case m.aiStatus == aiDone:
		if text, ok := m.aiResult[m.month]; ok {
			b.WriteString(text)
		} else {
			b.WriteString(dimStyle.Render("(no result cached)"))
		}

	case m.aiStatus == aiError:
		b.WriteString(sevBadStyle.Render("AI error: " + m.aiErr))
	}

	return b.String()
}
