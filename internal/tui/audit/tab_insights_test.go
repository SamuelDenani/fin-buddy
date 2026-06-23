package audit

import (
	"strings"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	tea "github.com/charmbracelet/bubbletea"
)

func TestInsightsTabRender(t *testing.T) {
	m := seedModel(t)
	m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	m.computed = insights.Compute(*m.data)
	m.activeTab = tabInsights
	v := m.View()
	if !strings.Contains(v, "Insights") {
		t.Errorf("View() missing 'Insights' heading, got:\n%s", v)
	}
	if !strings.Contains(v, "AI take") {
		t.Errorf("View() missing 'AI take' section, got:\n%s", v)
	}
}

func TestInsightsTabAIHint_Disabled(t *testing.T) {
	m := seedModel(t) // opts.AIEnabled=false, AIFetch=nil
	m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	m.activeTab = tabInsights
	v := m.View()
	if !strings.Contains(v, "disabled") {
		t.Errorf("expected disabled hint in AI panel, got:\n%s", v)
	}
}

func TestInsightsTabAIPressA_NoFetch(t *testing.T) {
	m := seedModel(t) // AIFetch == nil
	m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
	m.activeTab = tabInsights
	m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	// No AIFetch wired — should remain idle, no state change.
	if m2.aiStatus != aiIdle {
		t.Errorf("aiStatus = %v, want aiIdle when AIFetch is nil", m2.aiStatus)
	}
}
