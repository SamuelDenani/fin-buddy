package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func newDiagCmd() *cobra.Command {
	var month, from, to string
	c := &cobra.Command{
		Use:     "diag",
		Aliases: []string{"report", "d"},
		Short:   "Local diagnostics: cashflow, category breakdown, budget vs actual",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rangeMode := from != "" || to != ""
			if rangeMode {
				if from == "" || to == "" {
					return fmt.Errorf("provide both --from and --to, or use --month")
				}
				if err := validateDate(from); err != nil {
					return err
				}
				if err := validateDate(to); err != nil {
					return err
				}
			}
			if month == "" {
				month = currentMonth()
			}
			if !rangeMode {
				if err := validateMonth(month); err != nil {
					return err
				}
				from, to = monthBounds(month)
			}

			period := month
			if rangeMode {
				period = from + " … " + to
			}

			income, expense, err := app.Store.Cashflow(from, to)
			if err != nil {
				return err
			}
			net := income - expense
			fmt.Printf("Diagnostics — %s\n\n", period)
			fmt.Println("Cashflow")
			renderTable([]string{"INCOME", "EXPENSE", "NET"},
				[][]string{{income.String(), expense.String(), net.String()}})

			cats, err := app.Store.CategoryTotals(from, to, model.Expense)
			if err != nil {
				return err
			}
			if len(cats) > 0 {
				fmt.Println("\nExpenses by category")
				rows := make([][]string, 0, len(cats))
				for _, ct := range cats {
					rows = append(rows, []string{ct.CategoryName, ct.Total.String(), share(ct.Total, expense)})
				}
				renderTable([]string{"CATEGORY", "TOTAL", "SHARE"}, rows)
			}

			if !rangeMode {
				bas, err := app.Store.BudgetVsActual(month)
				if err != nil {
					return err
				}
				if len(bas) > 0 {
					fmt.Println("\nBudget vs actual")
					rows := make([][]string, 0, len(bas))
					for _, ba := range bas {
						remaining := ba.Budget - ba.Actual
						status := "ok"
						if remaining < 0 {
							status = "OVER"
						}
						rows = append(rows, []string{ba.CategoryName, ba.Budget.String(), ba.Actual.String(), remaining.String(), status})
					}
					renderTable([]string{"CATEGORY", "BUDGET", "ACTUAL", "REMAINING", "STATUS"}, rows)
				}
			}
			return nil
		},
	}
	c.Flags().StringVarP(&month, "month", "m", "", "month YYYY-MM (default current)")
	c.Flags().StringVarP(&from, "from", "f", "", "start date YYYY-MM-DD")
	c.Flags().StringVarP(&to, "to", "t", "", "end date YYYY-MM-DD")
	return c
}

func share(part, whole money.Money) string {
	if whole == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", float64(part)/float64(whole)*100)
}
