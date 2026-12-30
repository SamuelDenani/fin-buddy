package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

const (
	planOneOff      = "one-off"
	planInstallment = "installment"
	planRecurring   = "recurring"
)

func newAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "add",
		Aliases: []string{"a"},
		Short:   "Add a transaction (one-off, installment, or recurring)",
	}
	cmd.AddCommand(addTxCmd(model.Expense), addTxCmd(model.Income))
	return cmd
}

// entry is the unified input for an add: the core fields plus whichever
// payment-plan fields apply. The CLI flags and the TUI form both fill it, so the
// two paths converge on one struct.
type entry struct {
	Amount     string
	Category   string
	Title      string
	Note       string
	Date       string
	Card       string // one-off / recurring payment method
	Plan       string
	CreditCard string // installment credit card
	Parcels    string
	Freq       string
	Day        string
	Month      string
	End        string
}

func addTxCmd(txType model.TxType) *cobra.Command {
	use := "expense"
	if txType == model.Income {
		use = "income"
	}
	allowInstallment := txType == model.Expense
	aliases := []string{"exp", "e"}
	if txType == model.Income {
		aliases = []string{"inc", "i"}
	}

	var e entry
	var recurringFlag bool
	c := &cobra.Command{
		Use:     use,
		Aliases: aliases,
		Short:   fmt.Sprintf("Add an %s (optionally installment or recurring)", use),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if e.Date == "" {
				e.Date = today()
			}
			if e.Card == "" {
				e.Card = app.Cfg.DefaultMethod()
			}
			if e.Freq == "" {
				e.Freq = string(model.Monthly)
			}

			// Infer the plan from flags. Any recurring sub-flag implies recurring.
			recFlags := recurringFlag || cmd.Flags().Changed("freq") ||
				cmd.Flags().Changed("day") || cmd.Flags().Changed("month") || cmd.Flags().Changed("end")
			instFlags := allowInstallment && cmd.Flags().Changed("parcels")
			if recFlags && instFlags {
				return core.Invalid("a transaction is either an installment or recurring, not both")
			}
			e.Plan = planOneOff
			switch {
			case instFlags:
				e.Plan = planInstallment
			case recFlags:
				e.Plan = planRecurring
			}

			if err := guardEntry(e, txType); err != nil {
				return err
			}

			if miss := missingFor(e); len(miss) > 0 {
				if !interactive() {
					return core.Invalid("missing required flag(s): %s (no terminal available for interactive entry)",
						strings.Join(miss, " "))
				}
				if err := runEntryForm(&e, txType); err != nil {
					return err
				}
			}
			return createFromEntry(cmd, e, txType)
		},
	}
	c.Flags().StringVarP(&e.Amount, "amount", "a", "", "amount (installment total when --parcels is set)")
	c.Flags().StringVarP(&e.Category, "category", "c", "", "category name")
	c.Flags().StringVarP(&e.Title, "title", "t", "", "short label")
	c.Flags().StringVarP(&e.Note, "note", "n", "", "optional note")
	c.Flags().StringVarP(&e.Date, "date", "d", "", "date YYYY-MM-DD (default today; installment/recurring start)")
	c.Flags().StringVar(&e.Card, "card", "", "payment method name (default from config) [alias --cd]")
	c.Flags().BoolVarP(&recurringFlag, "recurring", "r", false, "make this a recurring rule")
	c.Flags().StringVarP(&e.Freq, "freq", "f", "", "recurring frequency: monthly|weekly|yearly")
	c.Flags().StringVar(&e.Day, "day", "", "recurring day of month (1-31) or weekday (0-6) [alias --dy]")
	c.Flags().StringVarP(&e.Month, "month", "m", "", "recurring month of year (1-12, yearly only)")
	c.Flags().StringVarP(&e.End, "end", "e", "", "recurring end date YYYY-MM-DD (optional)")
	if allowInstallment {
		c.Flags().StringVarP(&e.Parcels, "parcels", "p", "", "number of installment parcels (credit card)")
	}
	aliasFlags(c, map[string]string{"cd": "card", "dy": "day"})
	return c
}

// guardEntry fails fast on conditions a form could not recover from.
func guardEntry(e entry, txType model.TxType) error {
	if e.Category == "" {
		cats, err := categoriesFor(txType)
		if err != nil {
			return err
		}
		if len(cats) == 0 {
			return core.Invalid("no %s categories yet — create one with `fin category add --kind %s`", txType, txType)
		}
	}
	if e.Plan == planInstallment {
		opts, err := creditOptions()
		if err != nil {
			return err
		}
		if len(opts) == 0 {
			return core.Invalid("no credit payment method — add one with `fin method add --kind credit`")
		}
	}
	return nil
}

func missingFor(e entry) []string {
	var miss []string
	if strings.TrimSpace(e.Amount) == "" {
		miss = append(miss, "--amount")
	}
	if strings.TrimSpace(e.Category) == "" {
		miss = append(miss, "--category")
	}
	if strings.TrimSpace(e.Title) == "" {
		miss = append(miss, "--title")
	}
	switch e.Plan {
	case planInstallment:
		if strings.TrimSpace(e.Parcels) == "" {
			miss = append(miss, "--parcels")
		}
		if strings.TrimSpace(e.Card) == "" && strings.TrimSpace(e.CreditCard) == "" {
			miss = append(miss, "--card")
		}
	case planRecurring:
		if strings.TrimSpace(e.Freq) == "" {
			miss = append(miss, "--freq")
		}
		if strings.TrimSpace(e.Day) == "" {
			miss = append(miss, "--day")
		}
	}
	return miss
}

// runEntryForm shows the core fields plus a payment-plan selector; the
// installment and recurring field groups reveal themselves based on the choice.
func runEntryForm(e *entry, txType model.TxType) error {
	allowInstallment := txType == model.Expense
	catOpts, err := categoryOptions(txType)()
	if err != nil {
		return err
	}
	methodOpts, err := methodOptions()
	if err != nil {
		return err
	}
	creditOpts, err := creditOptions()
	if err != nil {
		return err
	}

	planOpts := []huh.Option[string]{huh.NewOption("One-off", planOneOff)}
	if allowInstallment && len(creditOpts) > 0 {
		planOpts = append(planOpts, huh.NewOption("Installments (credit)", planInstallment))
	}
	planOpts = append(planOpts, huh.NewOption("Recurring", planRecurring))
	if e.Plan == "" {
		e.Plan = planOneOff
	}

	main := huh.NewGroup(
		huh.NewInput().Title("Amount").Value(&e.Amount).Validate(validateAmount),
		huh.NewSelect[string]().Title("Category").Options(catOpts...).Value(&e.Category),
		huh.NewInput().Title("Title").Value(&e.Title).Validate(nonEmpty("title")),
		huh.NewSelect[string]().Title("Payment plan").Options(planOpts...).Value(&e.Plan),
	)
	cardGroup := huh.NewGroup(
		huh.NewSelect[string]().Title("Payment method").Options(methodOpts...).Value(&e.Card),
	).WithHideFunc(func() bool { return e.Plan == planInstallment })
	instGroup := huh.NewGroup(
		huh.NewSelect[string]().Title("Credit card").Options(creditOpts...).Value(&e.CreditCard),
		huh.NewInput().Title("Number of parcels").Value(&e.Parcels).Validate(func(s string) error {
			if e.Plan != planInstallment {
				return nil
			}
			return positiveIntValidator("parcels")(s)
		}),
	).WithHideFunc(func() bool { return e.Plan != planInstallment })
	recGroup := huh.NewGroup(
		huh.NewSelect[string]().Title("Frequency").Options(huh.NewOptions("monthly", "weekly", "yearly")...).Value(&e.Freq),
		huh.NewInput().Title("Day (1-31; or 0-6 for weekly)").Value(&e.Day).Validate(func(s string) error {
			if e.Plan != planRecurring {
				return nil
			}
			return nonNegIntValidator("day")(s)
		}),
		huh.NewInput().Title("End date YYYY-MM-DD (optional)").Value(&e.End).Validate(optional(validateDate)),
	).WithHideFunc(func() bool { return e.Plan != planRecurring })
	extra := huh.NewGroup(
		huh.NewInput().Title("Note (optional)").Value(&e.Note),
		huh.NewInput().Title("Date").Value(&e.Date).Validate(validateDate),
	)

	return huh.NewForm(main, cardGroup, instGroup, recGroup, extra).Run()
}

func createFromEntry(cmd *cobra.Command, e entry, txType model.TxType) error {
	amount, err := decimal(e.Amount)
	if err != nil {
		return err
	}
	if e.Plan == planRecurring {
		return createRule(cmd, e, txType, amount)
	}

	in := core.AddEntry{
		Type: txType, Amount: amount, Category: e.Category,
		Title: e.Title, Note: e.Note, Date: e.Date, Method: &e.Card,
	}
	if e.Plan == planInstallment {
		n, err := strconv.Atoi(strings.TrimSpace(e.Parcels))
		if err != nil {
			return core.Invalid("parcels must be a positive integer")
		}
		in.Parcels = &n
		if e.CreditCard != "" {
			in.Method = &e.CreditCard
		}
	}
	return call(cmd, "add_entry", in, func(r core.Result[core.Added]) {
		fmt.Println(r.Summary)
		if r.Data.Alert != "" {
			fmt.Fprintln(os.Stderr, "• "+r.Data.Alert)
		}
	})
}

func createRule(cmd *cobra.Command, e entry, txType model.TxType, amount string) error {
	day, err := strconv.Atoi(strings.TrimSpace(e.Day))
	if err != nil {
		return core.Invalid("day must be an integer")
	}
	in := core.AddRule{
		Type: txType, Amount: amount, Category: e.Category, Title: e.Title, Note: e.Note, Method: &e.Card,
		Frequency: model.Frequency(strings.TrimSpace(e.Freq)), Day: day, Start: e.Date, End: e.End,
	}
	if e.Month != "" {
		month, err := strconv.Atoi(e.Month)
		if err != nil {
			return core.Invalid("month must be 1..12")
		}
		in.Month = &month
	}
	return tell(cmd, "add_rule", in)
}
