package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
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
				cats, err := categoriesFor(model.Expense)
				if err != nil {
					return err
				}
				if len(cats) == 0 {
					return core.Invalid("no expense categories yet — create one with `fin category add`")
				}
			}
			categoryV, amountV := category, amount
			monthV := month
			if monthV == "" {
				monthV = currentMonth()
			}

			fields := []tui.Field{
				{Key: "category", Label: "Category", Required: true, Value: &categoryV, Kind: tui.Select, Options: categoryOptions(model.Expense)},
				{Key: "amount", Label: "Budget amount", Required: true, Value: &amountV, Kind: tui.Money, Validate: validateMoney},
				{Key: "month", Label: "Month (YYYY-MM)", Value: &monthV, Kind: tui.Text, Validate: validateMonth},
			}
			if err := complete("Set budget", fields); err != nil {
				return err
			}
			if month == "" && monthV == currentMonth() {
				monthV = "" // left for the core, whose clock decides
			}
			amt, err := decimal(amountV)
			if err != nil {
				return err
			}
			return tell(cmd, "set_budget", core.SetBudget{Category: categoryV, Amount: amt, Month: monthV})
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
			return call(cmd, "list_budgets", core.OfMonth{Month: month}, func(r core.Result[[]core.Budget]) {
				rows := make([][]string, 0, len(r.Data))
				for _, b := range r.Data {
					rows = append(rows, []string{b.Month, b.Category, b.Amount.String()})
				}
				renderTable([]string{"MONTH", "CATEGORY", "BUDGET"}, rows)
			})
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
			return call(cmd, "budget_status", core.OfMonth{Month: month}, func(r core.Result[core.BudgetReport]) {
				fmt.Println(r.Summary)
				if len(r.Data.Budgets) > 0 {
					renderBudgets(r.Data.Budgets)
				}
			})
		},
	}
	c.Flags().StringVarP(&month, "month", "m", "", "month YYYY-MM (default current)")
	return c
}

func renderBudgets(budgets []core.BudgetStatus) {
	rows := make([][]string, 0, len(budgets))
	for _, b := range budgets {
		status := "ok"
		if b.Remaining() < 0 {
			status = "OVER"
		}
		rows = append(rows, []string{b.Category, b.Budget.String(), b.Actual.String(), b.Remaining().String(), status})
	}
	renderTable([]string{"CATEGORY", "BUDGET", "ACTUAL", "REMAINING", "STATUS"}, rows)
}
