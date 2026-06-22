package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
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
			centsMode := app.Cfg.InputCentsMode()

			// Infer the plan from flags. Any recurring sub-flag implies recurring.
			recFlags := recurringFlag || cmd.Flags().Changed("freq") ||
				cmd.Flags().Changed("day") || cmd.Flags().Changed("month") || cmd.Flags().Changed("end")
			instFlags := allowInstallment && cmd.Flags().Changed("parcels")
			if recFlags && instFlags {
				return fmt.Errorf("a transaction is either an installment or recurring, not both")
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
				if !tui.IsInteractive() {
					return fmt.Errorf("missing required flag(s): %s (no terminal available for interactive entry)",
						strings.Join(miss, " "))
				}
				if err := runEntryForm(&e, txType, centsMode); err != nil {
					return err
				}
			}
			return createFromEntry(e, txType, centsMode)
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
		cats, err := categoriesForType(app.Store, txType)
		if err != nil {
			return err
		}
		if len(cats) == 0 {
			kind := "expense"
			if txType == model.Income {
				kind = "income"
			}
			return fmt.Errorf("no %s categories yet — create one with `fin category add --kind %s`", kind, kind)
		}
	}
	if e.Plan == planInstallment {
		ok, err := hasCreditMethod(app.Store)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("no credit payment method — add one with `fin method add --kind credit`")
		}
		if txType != model.Expense {
			return fmt.Errorf("installments apply to expenses only")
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
func runEntryForm(e *entry, txType model.TxType, centsMode bool) error {
	allowInstallment := txType == model.Expense
	catOpts, err := categoryOptionsFor(txType)(app.Store)
	if err != nil {
		return err
	}
	methodOpts, err := methodOptionsWithNone(app.Store)
	if err != nil {
		return err
	}
	creditOpts, err := creditMethodOptions(app.Store)
	if err != nil {
		return err
	}
	fOpts, err := freqOptions(app.Store)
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
		huh.NewInput().Title("Amount").Value(&e.Amount).Validate(moneyValidator(centsMode)),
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
		huh.NewSelect[string]().Title("Frequency").Options(fOpts...).Value(&e.Freq),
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

func createFromEntry(e entry, txType model.TxType, centsMode bool) error {
	amt, err := money.ParseMoney(e.Amount, centsMode)
	if err != nil {
		return err
	}
	if err := validateDate(e.Date); err != nil {
		return err
	}
	cat, err := app.Store.GetCategoryByName(e.Category)
	if err != nil {
		return err
	}
	if !categoryMatchesType(cat.Kind, txType) {
		return fmt.Errorf("category %q is %s-only — not valid for an %s", e.Category, cat.Kind, txType)
	}

	switch e.Plan {
	case planInstallment:
		return createInstallmentEntry(e, txType, amt, cat.ID)
	case planRecurring:
		return createRecurringEntry(e, txType, amt, cat.ID)
	default:
		return createOneOff(e, txType, amt, cat.ID)
	}
}

func createOneOff(e entry, txType model.TxType, amt money.Money, categoryID int64) error {
	tx := model.Transaction{
		Type: txType, Amount: amt, CategoryID: categoryID,
		Title: e.Title, Note: e.Note, Date: e.Date,
	}
	if e.Card != "" {
		m, err := app.Store.GetPaymentMethodByName(e.Card)
		if err != nil {
			return err
		}
		tx.MethodID = &m.ID
	}
	id, err := app.Store.CreateTransaction(tx)
	if err != nil {
		return err
	}
	use := "expense"
	if txType == model.Income {
		use = "income"
	}
	fmt.Printf("added %s #%d: %s — %s [%s]\n", use, id, amt.String(), e.Title, e.Category)
	if txType == model.Expense {
		maybeBudgetAlert(e.Category, categoryID, e.Date)
	}
	return nil
}

func createInstallmentEntry(e entry, txType model.TxType, amt money.Money, categoryID int64) error {
	if txType != model.Expense {
		return fmt.Errorf("installments apply to expenses only")
	}
	n, err := strconv.Atoi(strings.TrimSpace(e.Parcels))
	if err != nil || n < 1 {
		return fmt.Errorf("parcels must be a positive integer")
	}
	cardName := e.CreditCard
	if cardName == "" {
		cardName = e.Card
	}
	if cardName == "" {
		return fmt.Errorf("installments require a credit card (--card)")
	}
	m, err := app.Store.GetPaymentMethodByName(cardName)
	if err != nil {
		return err
	}
	if m.Kind != model.KindCredit {
		return fmt.Errorf("payment method %q is not a credit card", cardName)
	}
	id, err := app.Store.CreateInstallment(model.Installment{
		Total: amt, NParcels: n, CategoryID: categoryID, MethodID: m.ID,
		Title: e.Title, Note: e.Note, StartDate: e.Date,
	})
	if err != nil {
		return err
	}
	fmt.Printf("created installment #%d: %s in %dx on %s (first parcel %s)\n", id, amt.String(), n, cardName, e.Date)
	return nil
}

func createRecurringEntry(e entry, txType model.TxType, amt money.Money, categoryID int64) error {
	r := model.Recurring{
		Type: txType, Amount: amt, CategoryID: categoryID,
		Title: e.Title, Note: e.Note, Frequency: model.Frequency(strings.TrimSpace(e.Freq)),
		StartDate: e.Date, Active: true,
	}
	dayN, err := strconv.Atoi(strings.TrimSpace(e.Day))
	if err != nil {
		return fmt.Errorf("day must be an integer")
	}
	switch r.Frequency {
	case model.Monthly:
		if dayN < 1 || dayN > 31 {
			return fmt.Errorf("monthly day must be 1..31")
		}
		r.DayOfMonth = &dayN
	case model.Weekly:
		if dayN < 0 || dayN > 6 {
			return fmt.Errorf("weekly day must be 0 (Sun)..6 (Sat)")
		}
		r.DayOfWeek = &dayN
	case model.Yearly:
		if dayN < 1 || dayN > 31 {
			return fmt.Errorf("yearly day must be 1..31")
		}
		r.DayOfMonth = &dayN
		moy, err := yearlyMonth(e.Month, e.Date)
		if err != nil {
			return err
		}
		r.MonthOfYear = &moy
	default:
		return fmt.Errorf("frequency must be monthly, weekly, or yearly")
	}
	if strings.TrimSpace(e.End) != "" {
		if err := validateDate(e.End); err != nil {
			return err
		}
		end := e.End
		r.EndDate = &end
	}
	if e.Card != "" {
		m, err := app.Store.GetPaymentMethodByName(e.Card)
		if err != nil {
			return err
		}
		r.MethodID = &m.ID
	}

	id, err := app.Store.CreateRecurring(r)
	if err != nil {
		return err
	}
	// Surface this rule's already-due occurrences right away (idempotent).
	// Scoped to the new rule so other rules aren't materialized as a side effect.
	n, err := app.Store.MaterializeRule(id, today())
	if err != nil {
		return err
	}
	if n > 0 {
		fmt.Printf("created recurring rule #%d (%s %s); materialized %d due now\n", id, r.Frequency, amt.String(), n)
	} else {
		fmt.Printf("created recurring rule #%d (%s %s) — occurrences appear via `fin sync`\n", id, r.Frequency, amt.String())
	}
	return nil
}

// maybeBudgetAlert prints an honest stderr warning when this expense leaves its
// category at or past the configured budget threshold for the month.
func maybeBudgetAlert(category string, categoryID int64, date string) {
	th := app.Cfg.BudgetAlertThreshold()
	if th <= 0 || len(date) < 7 {
		return
	}
	month := date[:7]
	budget, actual, ok, err := app.Store.CategoryBudgetActual(categoryID, month)
	if err != nil || !ok {
		return
	}
	if msg := insights.BudgetAlert(category, month, budget, actual, th); msg != nil {
		fmt.Fprintln(os.Stderr, "• "+*msg)
	}
}
