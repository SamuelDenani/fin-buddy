package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/config"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "config",
		Aliases: []string{"cfg", "conf"},
		Short:   "App configuration (static preferences)",
	}
	cmd.AddCommand(configLsCmd(), configGetCmd(), configSetCmd())
	return cmd
}

func configLsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List all config keys",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, kv := range app.Cfg.All() {
				fmt.Printf("%s = %s\n", kv[0], kv[1])
			}
			return nil
		},
	}
}

func configGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Get a config value",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !app.Cfg.Has(args[0]) {
				return fmt.Errorf("unknown config key %q", args[0])
			}
			fmt.Println(app.Cfg.Get(args[0]))
			return nil
		},
	}
}

func configSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a config value",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !config.IsKnownKey(args[0]) {
				return fmt.Errorf("unknown config key %q (known: %s)", args[0], strings.Join(config.KnownKeys(), ", "))
			}
			if err := config.ValidateValue(args[0], args[1]); err != nil {
				return err
			}
			if err := app.Cfg.Set(args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("%s = %s\n", args[0], args[1])
			return nil
		},
	}
}
