package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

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

func recurringLsCmd() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:   "ls",
		Short: "List recurring rules",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return call(cmd, "list_rules", core.All{All: all}, func(r core.Result[[]core.Rule]) {
				rows := make([][]string, 0, len(r.Data))
				for _, rule := range r.Data {
					rows = append(rows, []string{
						strconv.FormatInt(rule.ID, 10), string(rule.Type), rule.Amount.String(),
						rule.Title, string(rule.Frequency), scheduleDesc(rule),
						dash(rule.LastRun), activeStr(rule.Active),
					})
				}
				renderTable([]string{"ID", "TYPE", "AMOUNT", "TITLE", "FREQ", "WHEN", "LAST", "ACTIVE"}, rows)
			})
		},
	}
	c.Flags().BoolVarP(&all, "all", "a", false, "include paused rules")
	return c
}

func scheduleDesc(r core.Rule) string {
	switch r.Frequency {
	case model.Monthly:
		return fmt.Sprintf("day %d", deref(r.DayOfMonth))
	case model.Weekly:
		return fmt.Sprintf("weekday %d", deref(r.DayOfWeek))
	case model.Yearly:
		return fmt.Sprintf("%02d-%02d", deref(r.MonthOfYear), deref(r.DayOfMonth))
	}
	return ""
}

func recurringPauseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pause <id>",
		Short: "Pause a recurring rule",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return setRuleActive(cmd, args[0], false) },
	}
}

func recurringResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <id>",
		Short: "Resume a paused recurring rule",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return setRuleActive(cmd, args[0], true) },
	}
}

func setRuleActive(cmd *cobra.Command, arg string, active bool) error {
	id, err := parseID(arg)
	if err != nil {
		return err
	}
	return tell(cmd, "set_rule_active", core.SetRuleActive{ID: id, Active: active})
}

func recurringRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete a recurring rule (keeps already-generated transactions)",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return byID(cmd, "delete_rule", args[0]) },
	}
}
