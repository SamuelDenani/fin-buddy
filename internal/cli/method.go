package cli

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
)

func newMethodCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "method",
		Aliases: []string{"m", "methods"},
		Short:   "Manage payment methods (cash, debit, pix, credit cards)",
	}
	cmd.AddCommand(methodAddCmd(), methodLsCmd(), methodEditCmd(), methodRmCmd())
	return cmd
}

func methodAddCmd() *cobra.Command {
	var name, kind string
	var closing, due int
	c := &cobra.Command{
		Use:   "add",
		Short: "Add a payment method",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fields := []tui.Field{
				{Key: "name", Label: "Name (e.g. Nubank Credit)", Required: true, Value: &name, Kind: tui.Text, Validate: nonEmpty("name")},
				{Key: "kind", Label: "Kind", Required: true, Value: &kind, Kind: tui.Select, Options: choices("cash", "debit", "pix", "credit")},
			}
			if err := complete("New payment method", fields); err != nil {
				return err
			}
			return tell(cmd, "add_method", core.AddMethod{
				Name: name, Kind: model.MethodKind(kind),
				ClosingDay: changed(cmd, "closing", closing), DueDay: changed(cmd, "due", due),
			})
		},
	}
	c.Flags().StringVarP(&name, "name", "n", "", "method name")
	c.Flags().StringVarP(&kind, "kind", "k", "", "cash|debit|pix|credit")
	c.Flags().IntVarP(&closing, "closing", "c", 0, "credit closing day (1-31)")
	c.Flags().IntVarP(&due, "due", "d", 0, "credit due day (1-31)")
	return c
}

func methodLsCmd() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:   "ls",
		Short: "List payment methods",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return call(cmd, "list_methods", core.All{All: all}, func(r core.Result[[]core.Method]) {
				rows := make([][]string, 0, len(r.Data))
				for _, m := range r.Data {
					rows = append(rows, []string{
						strconv.FormatInt(m.ID, 10), m.Name, string(m.Kind),
						dayStr(m.ClosingDay), dayStr(m.DueDay), activeStr(m.Active),
					})
				}
				renderTable([]string{"ID", "NAME", "KIND", "CLOSE", "DUE", "ACTIVE"}, rows)
			})
		},
	}
	c.Flags().BoolVarP(&all, "all", "a", false, "include inactive methods")
	return c
}

func methodEditCmd() *cobra.Command {
	var name, kind string
	var closing, due int
	var active bool
	c := &cobra.Command{
		Use:   "edit <name>",
		Short: "Edit a payment method",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return tell(cmd, "edit_method", core.EditMethod{
				Name: args[0], NewName: changed(cmd, "name", name), Kind: changed(cmd, "kind", model.MethodKind(kind)),
				ClosingDay: changed(cmd, "closing", closing), DueDay: changed(cmd, "due", due),
				Active: changed(cmd, "active", active),
			})
		},
	}
	c.Flags().StringVarP(&name, "name", "n", "", "rename")
	c.Flags().StringVarP(&kind, "kind", "k", "", "cash|debit|pix|credit")
	c.Flags().IntVarP(&closing, "closing", "c", 0, "credit closing day (1-31)")
	c.Flags().IntVarP(&due, "due", "d", 0, "credit due day (1-31)")
	c.Flags().BoolVarP(&active, "active", "a", true, "active flag")
	return c
}

func methodRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <name>",
		Short: "Delete a payment method",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return tell(cmd, "delete_method", core.ByName{Name: args[0]})
		},
	}
}
