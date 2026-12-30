package cli

import (
	"context"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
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
			if app.JSON {
				return core.Invalid("fin audit is a screen and has no --json; use `fin diag --json`")
			}
			if !tui.IsInteractive() {
				return core.Invalid("fin audit requires an interactive terminal (stdout is not a TTY)")
			}

			if month == "" {
				month = currentMonth()
			} else {
				if err := validateMonth(month); err != nil {
					return err
				}
			}

			opts := audit.Options{
				AIEnabled: app.Cfg.AIEnabled(),
				AIFetch:   nil, // wired below only when AI is enabled and a key is present
			}
			if app.Cfg.AIEnabled() {
				if key, ok := os.LookupEnv("ANTHROPIC_API_KEY"); ok && strings.TrimSpace(key) != "" {
					if client, err := ai.NewClient(app.Cfg.AIModel()); err == nil {
						opts.AIFetch = buildAIFetch(client)
					}
				}
			}

			m := audit.New(app, month, today(), opts)

			_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
			return err
		},
	}
	c.Flags().StringVarP(&month, "month", "m", "", "month to view YYYY-MM (default: current month)")
	return c
}

// buildAIFetch wraps a Summarizer in the audit.AIFetch closure, bounding each
// call with a 30s timeout. Extracted so the gating/composition is testable with
// a fake Summarizer (no network).
func buildAIFetch(s ai.Summarizer) audit.AIFetch {
	return func(md insights.MonthData, ins []insights.Insight) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return s.Summarize(ctx, ai.BuildContext(md, ins))
	}
}
