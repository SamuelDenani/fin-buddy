package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

func newTxCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "tx",
		Aliases: []string{"t"},
		Short:   "Edit or delete individual transactions",
	}
	cmd.AddCommand(txEditCmd(), txRmCmd())
	return cmd
}

func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid id %q", s)
	}
	return id, nil
}

func txEditCmd() *cobra.Command {
	var amount, category, title, note, date, card string
	c := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit a transaction's fields",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			t, err := app.Store.GetTransaction(id)
			if err != nil {
				return err
			}
			if t.InstallmentID != nil {
				return fmt.Errorf("transaction #%d is an installment parcel — edit it via `fin installment`", id)
			}
			if cmd.Flags().Changed("amount") {
				amt, err := parseAmount(amount, app.Cfg.InputCentsMode())
				if err != nil {
					return err
				}
				t.Amount = amt
			}
			if cmd.Flags().Changed("category") {
				cat, err := app.Store.GetCategoryByName(category)
				if err != nil {
					return err
				}
				if err := requireCategoryFor(cat, t.Type); err != nil {
					return err
				}
				t.CategoryID = cat.ID
			}
			if cmd.Flags().Changed("title") {
				t.Title = title
			}
			if cmd.Flags().Changed("note") {
				t.Note = note
			}
			if cmd.Flags().Changed("date") {
				if err := validateDate(date); err != nil {
					return err
				}
				t.Date = date
			}
			if cmd.Flags().Changed("card") {
				if card == "" {
					t.MethodID = nil
				} else {
					m, err := app.Store.GetPaymentMethodByName(card)
					if err != nil {
						return err
					}
					t.MethodID = &m.ID
				}
			}
			if err := app.Store.UpdateTransaction(t); err != nil {
				return err
			}
			fmt.Printf("updated transaction #%d\n", id)
			return nil
		},
	}
	c.Flags().StringVarP(&amount, "amount", "a", "", "amount")
	c.Flags().StringVarP(&category, "category", "c", "", "category name")
	c.Flags().StringVarP(&title, "title", "t", "", "title")
	c.Flags().StringVarP(&note, "note", "n", "", "note")
	c.Flags().StringVarP(&date, "date", "d", "", "date YYYY-MM-DD")
	c.Flags().StringVar(&card, "card", "", "payment method name (empty to clear) [alias --cd]")
	aliasFlags(c, map[string]string{"cd": "card"})
	return c
}

func txRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete a transaction",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			if err := app.Store.DeleteTransaction(id); err != nil {
				return err
			}
			fmt.Printf("deleted transaction #%d\n", id)
			return nil
		},
	}
}
