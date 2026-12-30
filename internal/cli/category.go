package cli

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
)

func newCategoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "category",
		Aliases: []string{"cat", "c"},
		Short:   "Manage categories",
	}
	cmd.AddCommand(categoryAddCmd(), categoryLsCmd(), categoryRmCmd())
	return cmd
}

func categoryAddCmd() *cobra.Command {
	var name, kind string
	c := &cobra.Command{
		Use:   "add",
		Short: "Add a category",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fields := []tui.Field{
				{Key: "name", Label: "Category name", Required: true, Value: &name, Kind: tui.Text, Validate: nonEmpty("name")},
				{Key: "kind", Label: "Kind", Value: &kind, Kind: tui.Select, Options: choices("expense", "income", "both")},
			}
			if err := complete("New category", fields); err != nil {
				return err
			}
			return tell(cmd, "add_category", core.AddCategory{Name: name, Kind: kind})
		},
	}
	c.Flags().StringVarP(&name, "name", "n", "", "category name")
	c.Flags().StringVarP(&kind, "kind", "k", "", "expense|income|both")
	return c
}

func categoryLsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List categories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return call(cmd, "list_categories", core.ListCategories{}, func(r core.Result[[]core.Category]) {
				rows := make([][]string, 0, len(r.Data))
				for _, c := range r.Data {
					rows = append(rows, []string{strconv.FormatInt(c.ID, 10), c.Name, c.Kind})
				}
				renderTable([]string{"ID", "NAME", "KIND"}, rows)
			})
		},
	}
}

func categoryRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <name>",
		Short: "Delete a category",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return tell(cmd, "delete_category", core.ByName{Name: args[0]})
		},
	}
}
