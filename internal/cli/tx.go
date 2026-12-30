package cli

import (
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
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
			in := core.EditEntry{
				ID: id, Category: changed(cmd, "category", category), Title: changed(cmd, "title", title),
				Note: changed(cmd, "note", note), Date: changed(cmd, "date", date), Method: changed(cmd, "card", card),
			}
			if cmd.Flags().Changed("amount") {
				amt, err := decimal(amount)
				if err != nil {
					return err
				}
				in.Amount = &amt
			}
			return tell(cmd, "edit_entry", in)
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
		RunE:  func(cmd *cobra.Command, args []string) error { return byID(cmd, "delete_entry", args[0]) },
	}
}
