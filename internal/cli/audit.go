package cli

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/tui"
	"github.com/SamuelDenani/fin-buddy/internal/tui/audit"
)

func newAuditCmd() *cobra.Command {
	var month string
	c := &cobra.Command{
		Use:   "audit",
		Short: "Browse a month's finances in a full-screen TUI",
		Long:  "Five-tab terminal viewer: heatmap, transactions, categories, budgets, insights. Read-only.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !tui.IsInteractive() {
				return fmt.Errorf("fin audit requires an interactive terminal (stdout is not a TTY)")
			}

			if month == "" {
				month = currentMonth()
			} else {
				if err := validateMonth(month); err != nil {
					return err
				}
			}

			m := audit.New(app.Store, month, today(), audit.Options{
				AIEnabled: app.Cfg.AIEnabled(),
				AIFetch:   nil, // Phase 4 wires this
			})

			_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
			return err
		},
	}
	c.Flags().StringVarP(&month, "month", "m", "", "month to view YYYY-MM (default: current month)")
	return c
}
