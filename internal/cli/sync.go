package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newSyncCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "sync",
		Aliases: []string{"s"},
		Short:   "Materialize due recurring transactions (idempotent)",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := app.Store.Materialize(today())
			if err != nil {
				return err
			}
			if n == 0 {
				fmt.Println("up to date — nothing due")
			} else {
				fmt.Printf("materialized %d transaction(s)\n", n)
			}
			return nil
		},
	}
}
