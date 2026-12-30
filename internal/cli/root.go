package cli

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/config"
	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/remote"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
)

// App holds the shared runtime dependencies, wired up once per invocation.
type App struct {
	core.Caller
	Cfg   *config.Config
	JSON  bool
	close func() error
}

var app *App

// started is set once cobra has accepted the command line.
var started bool

// clock is replaced in tests.
var clock = time.Now

// newRoot builds the root command. Subcommands reach the core through app,
// which the root's persistent pre-run fills in, so every command sees an
// identical environment.
func newRoot() *cobra.Command {
	app, started = nil, false
	var asJSON bool
	root := &cobra.Command{
		Use:           "fin",
		Short:         "Personal finance manager for the terminal",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			started = true
			if cmd.Name() == "serve" {
				return nil
			}
			caller, closer, err := connect()
			if err != nil {
				return err
			}
			app = &App{Caller: caller, JSON: asJSON, close: closer}
			values, err := core.Do[map[string]string](cmd.Context(), app, "get_config", core.None{})
			if err != nil {
				return err
			}
			app.Cfg = config.New(values.Data)
			// Launch-time hint only: never write on the hot path. `sync` does
			// the actual work, so skip the hint there.
			if cmd.Name() != "sync" {
				if due, err := core.Do[core.Due](cmd.Context(), app, "count_due", core.None{}); err == nil && due.Data.Count > 0 {
					fmt.Fprintf(os.Stderr, "• %d recurring transaction(s) due — run `fin sync`\n", due.Data.Count)
				}
			}
			return nil
		},
	}
	root.PersistentFlags().BoolVar(&asJSON, "json", false, "print the result as JSON, with amounts in cents")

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
		newServeCmd(),
	)
	return root
}

// connect returns the core behind FIN_SERVER, or the one over the local
// database when it is unset. There is no falling back from one to the other: a
// second ledger born while offline would be worse than an error.
func connect() (core.Caller, func() error, error) {
	if address := os.Getenv("FIN_SERVER"); address != "" {
		c, err := remote.New(address)
		return c, func() error { return nil }, err
	}
	c, err := core.Open(clock)
	if err != nil {
		return nil, nil, err
	}
	return c.As(core.Owner), c.Close, nil
}

// run executes one command line. Cobra skips its post-run hook when a command
// fails, so the database is closed here.
func run(args []string) error {
	root := newRoot()
	root.SetArgs(args)
	defer func() {
		if app != nil {
			app.close()
		}
	}()
	err := root.Execute()
	if err != nil && !started {
		// Cobra checks the command, flags and arguments before the pre-run.
		return usageError{err}
	}
	return err
}

// Execute runs the CLI.
func Execute() error { return run(os.Args[1:]) }

type usageError struct{ error }

func (e usageError) Unwrap() error { return e.error }

// Exit codes are part of what scripts and agents rely on.
const (
	exitFailure  = 1 // anything unexpected
	exitUsage    = 2 // the command line or a value in it is wrong
	exitNotFound = 3 // the name or id does not exist
	exitRefused  = 4 // a rule of the ledger forbids it
	exitOffline  = 5 // the server did not answer
)

// ExitCode maps an error from Execute to the process exit code.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var usage usageError
	if errors.As(err, &usage) {
		return exitUsage
	}
	var lost *remote.UnreachableError
	if errors.As(err, &lost) {
		return exitOffline
	}
	var e *core.Error
	if errors.As(err, &e) {
		switch e.Code {
		case core.BadInput, core.Unknown:
			return exitUsage
		case core.NotFound:
			return exitNotFound
		case core.Refused:
			return exitRefused
		}
	}
	return exitFailure
}

// interactive reports whether a form may open. Whoever asked for JSON is a
// program and gets the missing flags as an error instead.
func interactive() bool { return !app.JSON && tui.IsInteractive() }

// complete asks for the required fields that are still empty.
func complete(title string, fields []tui.Field) error {
	ask := interactive()
	err := tui.EnsureComplete(title, ask, fields)
	if err != nil && !ask {
		return core.Invalid("%s", err)
	}
	return err
}
