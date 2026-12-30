package cli

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/store"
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

// categoryMatchesType reports whether a category's kind is usable for a given
// transaction type. "both" categories work for either.
func categoryMatchesType(kind string, txType model.TxType) bool {
	switch kind {
	case "both":
		return true
	case "income":
		return txType == model.Income
	default: // "expense"
		return txType == model.Expense
	}
}

func requireCategoryFor(c model.Category, txType model.TxType) error {
	if !categoryMatchesType(c.Kind, txType) {
		return fmt.Errorf("category %q is %s-only — not valid for an %s", c.Name, c.Kind, txType)
	}
	return nil
}

func categoriesForType(st *store.Store, txType model.TxType) ([]model.Category, error) {
	cats, err := st.ListCategories()
	if err != nil {
		return nil, err
	}
	out := make([]model.Category, 0, len(cats))
	for _, c := range cats {
		if categoryMatchesType(c.Kind, txType) {
			out = append(out, c)
		}
	}
	return out, nil
}

// categoryOptionsFor returns a Select option provider limited to categories
// valid for the given transaction type, so expense entry never lists income-only
// categories and vice versa.
func categoryOptionsFor(txType model.TxType) func(*store.Store) ([]huh.Option[string], error) {
	return func(st *store.Store) ([]huh.Option[string], error) {
		cats, err := categoriesForType(st, txType)
		if err != nil {
			return nil, err
		}
		opts := make([]huh.Option[string], 0, len(cats))
		for _, c := range cats {
			opts = append(opts, huh.NewOption(c.Name, c.Name))
		}
		return opts, nil
	}
}

func categoryKindOptions(*store.Store) ([]huh.Option[string], error) {
	return []huh.Option[string]{
		huh.NewOption("expense", "expense"),
		huh.NewOption("income", "income"),
		huh.NewOption("both", "both"),
	}, nil
}

func categoryAddCmd() *cobra.Command {
	var name, kind string
	c := &cobra.Command{
		Use:   "add",
		Short: "Add a category",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			nameV, kindV := name, kind
			fields := []tui.Field{
				{Key: "name", Label: "Category name", Required: true, Value: &nameV, Kind: tui.Text, Validate: nonEmpty("name")},
				{Key: "kind", Label: "Kind", Value: &kindV, Kind: tui.Select, Options: categoryKindOptions},
			}
			if err := tui.EnsureComplete("New category", app.Store, fields); err != nil {
				return err
			}
			if kindV == "" {
				kindV = "expense"
			}
			id, err := app.Store.CreateCategory(model.Category{Name: nameV, Kind: kindV})
			if err != nil {
				return err
			}
			fmt.Printf("created category %q (#%d)\n", nameV, id)
			return nil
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
			cats, err := app.Store.ListCategories()
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(cats))
			for _, c := range cats {
				rows = append(rows, []string{strconv.FormatInt(c.ID, 10), c.Name, c.Kind})
			}
			renderTable([]string{"ID", "NAME", "KIND"}, rows)
			return nil
		},
	}
}

func categoryRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <name>",
		Short: "Delete a category",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.Store.DeleteCategory(args[0]); err != nil {
				return err
			}
			fmt.Printf("deleted category %q\n", args[0])
			return nil
		},
	}
}
