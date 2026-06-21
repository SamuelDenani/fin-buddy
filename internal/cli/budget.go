package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
)

func newBudgetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "budget",
		Aliases: []string{"bud", "b"},
		Short:   "Manage per-category monthly budgets",
	}
	cmd.AddCommand(budgetSetCmd(), budgetLsCmd(), budgetStatusCmd())
	return cmd
}

func budgetSetCmd() *cobra.Command {
	var category, amount, month string
	c := &cobra.Command{
		Use:   "set",
		Short: "Set a category's budget for a month",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if category == "" {
				cats, err := categoriesForType(app.Store, model.Expense)
				if err != nil {
					return err
				}
				if len(cats) == 0 {
					return fmt.Errorf("no expense categories yet — create one with `fin category add`")
				}
			}
			categoryV, amountV := category, amount
			monthV := month
			if monthV == "" {
				monthV = currentMonth()
			}
			centsMode := app.Cfg.InputCentsMode()

			fields := []tui.Field{
				{Key: "category", Label: "Category", Required: true, Value: &categoryV, Kind: tui.Select, Options: categoryOptionsFor(model.Expense)},
				{Key: "amount", Label: "Budget amount", Required: true, Value: &amountV, Kind: tui.Money, Validate: moneyValidator(centsMode)},
				{Key: "month", Label: "Month (YYYY-MM)", Value: &monthV, Kind: tui.Text, Validate: validateMonth},
			}
			if err := tui.EnsureComplete("Set budget", app.Store, fields); err != nil {
				return err
			}
			if err := validateMonth(monthV); err != nil {
				return err
			}
			amt, err := money.ParseMoney(amountV, centsMode)
			if err != nil {
				return err
			}
			cat, err := app.Store.GetCategoryByName(categoryV)
			if err != nil {
				return err
			}
			if err := app.Store.SetBudget(cat.ID, amt, monthV); err != nil {
				return err
			}
			fmt.Printf("budget for %s in %s set to %s\n", categoryV, monthV, amt.String())
			return nil
		},
	}
	c.Flags().StringVarP(&category, "category", "c", "", "category name")
	c.Flags().StringVarP(&amount, "amount", "a", "", "budget amount")
	c.Flags().StringVarP(&month, "month", "m", "", "month YYYY-MM (default current)")
	return c
}

func budgetLsCmd() *cobra.Command {
	var month string
	c := &cobra.Command{
		Use:   "ls",
		Short: "List budgets",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if month != "" {
				if err := validateMonth(month); err != nil {
					return err
				}
			}
			budgets, err := app.Store.ListBudgets(month)
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(budgets))
			for _, b := range budgets {
				rows = append(rows, []string{b.Month, b.CategoryName, b.Amount.String()})
			}
			renderTable([]string{"MONTH", "CATEGORY", "BUDGET"}, rows)
			return nil
		},
	}
	c.Flags().StringVarP(&month, "month", "m", "", "filter by month YYYY-MM")
	return c
}

func budgetStatusCmd() *cobra.Command {
	var month string
	c := &cobra.Command{
		Use:   "status",
		Short: "Compare budgets to actual spend for a month",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if month == "" {
				month = currentMonth()
			}
			if err := validateMonth(month); err != nil {
				return err
			}
			bas, err := app.Store.BudgetVsActual(month)
			if err != nil {
				return err
			}
			if len(bas) == 0 {
				fmt.Printf("no budgets set for %s\n", month)
				return nil
			}
			rows := make([][]string, 0, len(bas))
			for _, ba := range bas {
				remaining := ba.Budget - ba.Actual
				status := "ok"
				if remaining < 0 {
					status = "OVER"
				}
				rows = append(rows, []string{
					ba.CategoryName, ba.Budget.String(), ba.Actual.String(), remaining.String(), status,
				})
			}
			fmt.Printf("Budget status — %s\n", month)
			renderTable([]string{"CATEGORY", "BUDGET", "ACTUAL", "REMAINING", "STATUS"}, rows)
			return nil
		},
	}
	c.Flags().StringVarP(&month, "month", "m", "", "month YYYY-MM (default current)")
	return c
}
