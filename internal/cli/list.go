package cli

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func newListCmd() *cobra.Command {
	var from, to, month, category, card, typ string
	var limit int
	c := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls", "l"},
		Short:   "List transactions",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			in := core.ListEntries{
				From: from, To: to, Month: month, Type: model.TxType(typ),
				Category: category, Method: card, Limit: limit,
			}
			return call(cmd, "list_entries", in, func(r core.Result[[]core.Entry]) {
				rows := make([][]string, 0, len(r.Data))
				for _, e := range r.Data {
					rows = append(rows, []string{
						strconv.FormatInt(e.ID, 10), e.Date, string(e.Type), signedAmount(e).String(),
						e.Category, e.Title, dash(e.Method),
					})
				}
				renderTable([]string{"ID", "DATE", "TYPE", "AMOUNT", "CATEGORY", "TITLE", "METHOD"}, rows)
			})
		},
	}
	c.Flags().StringVarP(&from, "from", "f", "", "start date YYYY-MM-DD")
	c.Flags().StringVarP(&to, "to", "t", "", "end date YYYY-MM-DD")
	c.Flags().StringVarP(&month, "month", "m", "", "calendar month YYYY-MM")
	c.Flags().StringVarP(&category, "category", "c", "", "filter by category")
	c.Flags().StringVar(&card, "card", "", "filter by payment method [alias --cd]")
	c.Flags().StringVar(&typ, "type", "", "income|expense [alias --ty]")
	c.Flags().IntVarP(&limit, "limit", "l", 0, "max rows (0 = all)")
	aliasFlags(c, map[string]string{"cd": "card", "ty": "type"})
	return c
}

// signedAmount renders expenses as negative for at-a-glance reading.
func signedAmount(e core.Entry) money.Money {
	if e.Type == model.Expense {
		return -e.Amount
	}
	return e.Amount
}
