package cli

import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// aliasFlags registers extra long-name aliases for a command's flags. Used for
// multi-character contractions (e.g. --cd -> --card) where a single-letter
// shorthand already belongs to a higher-priority flag. The map is alias ->
// canonical flag name; canonical names normalize to themselves.
func aliasFlags(cmd *cobra.Command, aliases map[string]string) {
	cmd.Flags().SetNormalizeFunc(func(f *pflag.FlagSet, name string) pflag.NormalizedName {
		if canon, ok := aliases[name]; ok {
			return pflag.NormalizedName(canon)
		}
		return pflag.NormalizedName(name)
	})
}
