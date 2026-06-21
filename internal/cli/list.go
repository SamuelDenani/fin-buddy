package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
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
			if month != "" {
				if err := validateMonth(month); err != nil {
					return err
				}
			}
			if from != "" {
				if err := validateDate(from); err != nil {
					return err
				}
			}
			if to != "" {
				if err := validateDate(to); err != nil {
					return err
				}
			}
			f := store.TxFilter{From: from, To: to, Month: month, Limit: limit}
			if typ != "" {
				if typ != "income" && typ != "expense" {
					return fmt.Errorf("type must be 'income' or 'expense'")
				}
				f.Type = model.TxType(typ)
			}
			if category != "" {
				cat, err := app.Store.GetCategoryByName(category)
				if err != nil {
					return err
				}
				f.CategoryID = &cat.ID
			}
			if card != "" {
				m, err := app.Store.GetPaymentMethodByName(card)
				if err != nil {
					return err
				}
				f.MethodID = &m.ID
			}

			txs, err := app.Store.ListTransactions(f)
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(txs))
			for _, t := range txs {
				rows = append(rows, []string{
					strconv.FormatInt(t.ID, 10),
					t.Date,
					string(t.Type),
					signedAmount(t).String(),
					t.CategoryName,
					t.Title,
					dash(t.MethodName),
				})
			}
			renderTable([]string{"ID", "DATE", "TYPE", "AMOUNT", "CATEGORY", "TITLE", "METHOD"}, rows)
			return nil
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
func signedAmount(t model.Transaction) money.Money {
	if t.Type == model.Expense {
		return -t.Amount
	}
	return t.Amount
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
