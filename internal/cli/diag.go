package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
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
			in := core.Diagnose{Month: month, From: from, To: to}
			return call(cmd, "diagnose", in, func(r core.Result[core.Diagnosis]) {
				d := r.Data
				fmt.Printf("%s\n\n", r.Summary)
				fmt.Println("Cashflow")
				renderTable([]string{"INCOME", "EXPENSE", "NET"},
					[][]string{{d.Income.String(), d.Expense.String(), (d.Income - d.Expense).String()}})

				if len(d.Categories) > 0 {
					fmt.Println("\nExpenses by category")
					rows := make([][]string, 0, len(d.Categories))
					for _, c := range d.Categories {
						rows = append(rows, []string{c.Category, c.Total.String(), share(c.Total, d.Expense)})
					}
					renderTable([]string{"CATEGORY", "TOTAL", "SHARE"}, rows)
				}
				if len(d.Budgets) > 0 {
					fmt.Println("\nBudget vs actual")
					renderBudgets(d.Budgets)
				}
			})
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
