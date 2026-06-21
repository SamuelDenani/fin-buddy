package cli

import (
	"fmt"
	"strconv"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func freqOptions(*store.Store) ([]huh.Option[string], error) {
	return []huh.Option[string]{
		huh.NewOption("monthly", "monthly"),
		huh.NewOption("weekly", "weekly"),
		huh.NewOption("yearly", "yearly"),
	}, nil
}

// newRecurringCmd manages existing rules. Recurring rules are CREATED via
// `fin add expense --recurring` / `fin add income --recurring` (or the form).
func newRecurringCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "recurring",
		Aliases: []string{"rec"},
		Short:   "Manage recurring rules (create via `fin add ... --recurring`)",
	}
	cmd.AddCommand(recurringLsCmd(), recurringPauseCmd(), recurringResumeCmd(), recurringRmCmd())
	return cmd
}

// yearlyMonth resolves the month-of-year for a yearly rule, defaulting to the
// start date's month when not supplied.
func yearlyMonth(month, start string) (int, error) {
	if month != "" {
		m, err := strconv.Atoi(month)
		if err != nil || m < 1 || m > 12 {
			return 0, fmt.Errorf("month must be 1..12")
		}
		return m, nil
	}
	t, err := time.Parse(dates.Layout, start)
	if err != nil {
		return 0, err
	}
	return int(t.Month()), nil
}

func recurringLsCmd() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:   "ls",
		Short: "List recurring rules",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rules, err := app.Store.ListRecurring(all)
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(rules))
			for _, r := range rules {
				rows = append(rows, []string{
					strconv.FormatInt(r.ID, 10), string(r.Type), r.Amount.String(),
					r.Title, string(r.Frequency), scheduleDesc(r),
					dash(strDeref(r.LastMaterialized)), activeStr(r.Active),
				})
			}
			renderTable([]string{"ID", "TYPE", "AMOUNT", "TITLE", "FREQ", "WHEN", "LAST", "ACTIVE"}, rows)
			return nil
		},
	}
	c.Flags().BoolVarP(&all, "all", "a", false, "include paused rules")
	return c
}

func scheduleDesc(r model.Recurring) string {
	switch r.Frequency {
	case model.Monthly:
		return fmt.Sprintf("day %d", deref0(r.DayOfMonth))
	case model.Weekly:
		return fmt.Sprintf("weekday %d", deref0(r.DayOfWeek))
	case model.Yearly:
		return fmt.Sprintf("%02d-%02d", deref0(r.MonthOfYear), deref0(r.DayOfMonth))
	}
	return ""
}

func recurringPauseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pause <id>",
		Short: "Pause a recurring rule",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return setRecurringActive(args[0], false) },
	}
}

func recurringResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <id>",
		Short: "Resume a paused recurring rule",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return setRecurringActive(args[0], true) },
	}
}

func setRecurringActive(idStr string, active bool) error {
	id, err := parseID(idStr)
	if err != nil {
		return err
	}
	if err := app.Store.SetRecurringActive(id, active); err != nil {
		return err
	}
	state := "paused"
	if active {
		state = "resumed"
	}
	fmt.Printf("%s recurring rule #%d\n", state, id)
	return nil
}

func recurringRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete a recurring rule (keeps already-generated transactions)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			if err := app.Store.DeleteRecurring(id); err != nil {
				return err
			}
			fmt.Printf("deleted recurring rule #%d\n", id)
			return nil
		},
	}
}

func deref0(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func strDeref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
