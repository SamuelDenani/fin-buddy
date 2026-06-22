package audit

import "github.com/SamuelDenani/fin-buddy/internal/insights"

// dataLoadedMsg is the Bubble Tea message returned when BuildMonthData
// completes. month is included so stale responses for a previous month
// navigation can be discarded.
type dataLoadedMsg struct {
	data  insights.MonthData
	err   error
	month string
}

// aiResultMsg carries the AI narrative back from the async tea.Cmd.
type aiResultMsg struct {
	text  string
	err   error
	month string
}
