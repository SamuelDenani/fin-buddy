package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/config"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

// App holds the shared runtime dependencies, wired up once per invocation.
type App struct {
	Store *store.Store
	Cfg   *config.Config
}

var app *App

// newRoot builds the root command. Subcommands attach the store/config via the
// root's persistent pre-run, so every command sees an identical environment.
func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "fin",
		Short:         "Personal finance manager for the terminal",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open()
			if err != nil {
				return err
			}
			cfg, err := config.Load(st)
			if err != nil {
				st.Close()
				return err
			}
			app = &App{Store: st, Cfg: cfg}
			// Launch-time hint only: never write on the hot path. `sync` does
			// the actual work, so skip the hint there.
			if cmd.Name() != "sync" {
				if due, err := st.CountDue(today()); err == nil && due > 0 {
					fmt.Fprintf(os.Stderr, "• %d recurring transaction(s) due — run `fin sync`\n", due)
				}
			}
			return nil
		},
		PersistentPostRunE: func(cmd *cobra.Command, args []string) error {
			if app != nil && app.Store != nil {
				return app.Store.Close()
			}
			return nil
		},
	}

	root.AddCommand(
		newConfigCmd(),
		newMethodCmd(),
		newCategoryCmd(),
		newAddCmd(),
		newListCmd(),
		newTxCmd(),
		newInstallmentCmd(),
		newRecurringCmd(),
		newSyncCmd(),
		newBudgetCmd(),
		newDiagCmd(),
		newInvoiceCmd(),
		newAuditCmd(),
	)
	return root
}

// Execute runs the CLI.
func Execute() error {
	return newRoot().Execute()
}
