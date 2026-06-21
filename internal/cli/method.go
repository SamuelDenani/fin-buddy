package cli

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/store"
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

// methodOptionsWithNone lists active methods plus a "none" choice; the option
// value is the method name (empty for none) for resolution after the form.
func methodOptionsWithNone(st *store.Store) ([]huh.Option[string], error) {
	ms, err := st.ListPaymentMethods(false)
	if err != nil {
		return nil, err
	}
	opts := []huh.Option[string]{huh.NewOption("— none —", "")}
	for _, m := range ms {
		opts = append(opts, huh.NewOption(fmt.Sprintf("%s (%s)", m.Name, m.Kind), m.Name))
	}
	return opts, nil
}

func methodKindOptions(*store.Store) ([]huh.Option[string], error) {
	return []huh.Option[string]{
		huh.NewOption("cash", "cash"),
		huh.NewOption("debit", "debit"),
		huh.NewOption("pix", "pix"),
		huh.NewOption("credit", "credit"),
	}, nil
}

func validDay(d int) bool { return d >= 1 && d <= 31 }

func methodAddCmd() *cobra.Command {
	var name, kind string
	var closing, due int
	c := &cobra.Command{
		Use:   "add",
		Short: "Add a payment method",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			nameV, kindV := name, kind
			fields := []tui.Field{
				{Key: "name", Label: "Name (e.g. Nubank Credit)", Required: true, Value: &nameV, Kind: tui.Text, Validate: nonEmpty("name")},
				{Key: "kind", Label: "Kind", Required: true, Value: &kindV, Kind: tui.Select, Options: methodKindOptions},
			}
			if err := tui.EnsureComplete("New payment method", app.Store, fields); err != nil {
				return err
			}

			m := model.PaymentMethod{Name: nameV, Kind: model.MethodKind(kindV), Active: true}
			if cmd.Flags().Changed("closing") {
				if !validDay(closing) {
					return fmt.Errorf("closing day must be 1..31")
				}
				m.ClosingDay = &closing
			}
			if cmd.Flags().Changed("due") {
				if !validDay(due) {
					return fmt.Errorf("due day must be 1..31")
				}
				m.DueDay = &due
			}
			if (m.ClosingDay != nil || m.DueDay != nil) && m.Kind != model.KindCredit {
				return fmt.Errorf("closing/due days only apply to credit methods")
			}
			id, err := app.Store.CreatePaymentMethod(m)
			if err != nil {
				return err
			}
			fmt.Printf("created payment method %q (#%d)\n", nameV, id)
			return nil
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
			ms, err := app.Store.ListPaymentMethods(all)
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(ms))
			for _, m := range ms {
				rows = append(rows, []string{
					strconv.FormatInt(m.ID, 10), m.Name, string(m.Kind),
					dayStr(m.ClosingDay), dayStr(m.DueDay), activeStr(m.Active),
				})
			}
			renderTable([]string{"ID", "NAME", "KIND", "CLOSE", "DUE", "ACTIVE"}, rows)
			return nil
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
			m, err := app.Store.GetPaymentMethodByName(args[0])
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("name") {
				m.Name = name
			}
			if cmd.Flags().Changed("kind") {
				m.Kind = model.MethodKind(kind)
			}
			if cmd.Flags().Changed("closing") {
				if !validDay(closing) {
					return fmt.Errorf("closing day must be 1..31")
				}
				m.ClosingDay = &closing
			}
			if cmd.Flags().Changed("due") {
				if !validDay(due) {
					return fmt.Errorf("due day must be 1..31")
				}
				m.DueDay = &due
			}
			if cmd.Flags().Changed("active") {
				m.Active = active
			}
			if err := app.Store.UpdatePaymentMethod(m); err != nil {
				return err
			}
			fmt.Printf("updated payment method %q\n", m.Name)
			return nil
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
			if err := app.Store.DeletePaymentMethod(args[0]); err != nil {
				return err
			}
			fmt.Printf("deleted payment method %q\n", args[0])
			return nil
		},
	}
}

func dayStr(p *int) string {
	if p == nil {
		return "-"
	}
	return strconv.Itoa(*p)
}

func activeStr(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
