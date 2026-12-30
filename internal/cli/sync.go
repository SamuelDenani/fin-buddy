package cli

import (
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
)

func newSyncCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "sync",
		Aliases: []string{"s"},
		Short:   "Materialize due recurring transactions (idempotent)",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return tell(cmd, "run_rules", core.None{})
		},
	}
}
