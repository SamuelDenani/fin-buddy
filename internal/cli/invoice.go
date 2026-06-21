package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func newInvoiceCmd() *cobra.Command {
	var cardName string
	var all bool
	c := &cobra.Command{
		Use:     "invoice",
		Aliases: []string{"bill", "inv"},
		Short:   "Preview open credit-card invoices using closing/due days",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Validate a named card up front so a typo or non-credit card gives a
			// precise error instead of "no cards with closing/due set".
			if cardName != "" {
				m, err := app.Store.GetPaymentMethodByName(cardName)
				if err != nil {
					return err
				}
				if m.Kind != model.KindCredit {
					return fmt.Errorf("payment method %q is not a credit card", cardName)
				}
				if m.ClosingDay == nil || m.DueDay == nil {
					return fmt.Errorf("card %q has no closing/due days — set via `fin method edit %q --closing N --due N`", cardName, cardName)
				}
				return showCardInvoice(m)
			}

			methods, err := app.Store.ListPaymentMethods(all)
			if err != nil {
				return err
			}
			var rows [][]string
			var grand money.Money
			t := today()
			for _, m := range methods {
				if m.Kind != model.KindCredit || m.ClosingDay == nil || m.DueDay == nil {
					continue
				}
				start, closeDate, due, err := dates.InvoiceWindow(t, *m.ClosingDay, *m.DueDay)
				if err != nil {
					return err
				}
				total, err := app.Store.MethodExpenseTotal(m.ID, start, closeDate)
				if err != nil {
					return err
				}
				grand += total
				rows = append(rows, []string{m.Name, start + " → " + closeDate, due, total.String()})
			}
			if len(rows) == 0 {
				return fmt.Errorf("no credit cards with closing/due days set (set via `fin method edit <name> --closing N --due N`)")
			}
			renderTable([]string{"CARD", "OPEN CYCLE", "DUE", "OPEN TOTAL"}, rows)
			fmt.Printf("total open across cards: %s\n", grand.String())
			return nil
		},
	}
	c.Flags().StringVar(&cardName, "card", "", "show line items for one card [alias --cd]")
	c.Flags().BoolVarP(&all, "all", "a", false, "include inactive cards")
	aliasFlags(c, map[string]string{"cd": "card"})
	return c
}

func showCardInvoice(m model.PaymentMethod) error {
	start, closeDate, due, err := dates.InvoiceWindow(today(), *m.ClosingDay, *m.DueDay)
	if err != nil {
		return err
	}
	total, err := app.Store.MethodExpenseTotal(m.ID, start, closeDate)
	if err != nil {
		return err
	}
	txs, err := app.Store.ListTransactions(store.TxFilter{From: start, To: closeDate, MethodID: &m.ID, Type: model.Expense})
	if err != nil {
		return err
	}
	items := make([][]string, 0, len(txs))
	for _, tx := range txs {
		items = append(items, []string{strconv.FormatInt(tx.ID, 10), tx.Date, tx.Amount.String(), tx.CategoryName, tx.Title})
	}
	fmt.Printf("Open invoice — %s (closes %s, due %s)\n", m.Name, closeDate, due)
	renderTable([]string{"ID", "DATE", "AMOUNT", "CATEGORY", "TITLE"}, items)
	fmt.Printf("total: %s\n", total.String())
	return nil
}
