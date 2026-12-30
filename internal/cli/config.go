package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/config"
	"github.com/SamuelDenani/fin-buddy/internal/core"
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
			return call(cmd, "get_config", core.None{}, func(r core.Result[map[string]string]) {
				for _, kv := range config.New(r.Data).All() {
					fmt.Printf("%s = %s\n", kv[0], kv[1])
				}
			})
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
				return core.Invalid("unknown config key %q", args[0])
			}
			value := app.Cfg.Get(args[0])
			if app.JSON {
				return json.NewEncoder(os.Stdout).Encode(map[string]string{args[0]: value})
			}
			fmt.Println(value)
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
			return tell(cmd, "set_config", core.SetConfig{Key: args[0], Value: args[1]})
		},
	}
}
