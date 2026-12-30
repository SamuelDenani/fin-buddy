package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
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
			in := core.OpenInvoices{Method: cardName, All: all}
			return call(cmd, "open_invoices", in, func(r core.Result[core.Invoices]) {
				if cardName != "" {
					renderInvoice(r.Summary, r.Data.Invoices[0])
					return
				}
				rows := make([][]string, 0, len(r.Data.Invoices))
				for _, inv := range r.Data.Invoices {
					rows = append(rows, []string{inv.Method, inv.From + " → " + inv.Closes, inv.Due, inv.Total.String()})
				}
				renderTable([]string{"CARD", "OPEN CYCLE", "DUE", "OPEN TOTAL"}, rows)
				fmt.Println(r.Summary)
			})
		},
	}
	c.Flags().StringVar(&cardName, "card", "", "show line items for one card [alias --cd]")
	c.Flags().BoolVarP(&all, "all", "a", false, "include inactive cards")
	aliasFlags(c, map[string]string{"cd": "card"})
	return c
}

func renderInvoice(title string, inv core.Invoice) {
	rows := make([][]string, 0, len(inv.Entries))
	for _, e := range inv.Entries {
		rows = append(rows, []string{strconv.FormatInt(e.ID, 10), e.Date, e.Amount.String(), e.Category, e.Title})
	}
	fmt.Println(title)
	renderTable([]string{"ID", "DATE", "AMOUNT", "CATEGORY", "TITLE"}, rows)
	fmt.Printf("total: %s\n", inv.Total)
}
