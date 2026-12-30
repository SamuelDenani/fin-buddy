package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
)

func newInstallmentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "installment",
		Aliases: []string{"inst", "i"},
		Short:   "Manage installment purchases",
	}
	cmd.AddCommand(installmentLsCmd(), installmentShowCmd(), installmentPayCmd(), installmentEditCmd(), installmentRmCmd())
	return cmd
}

func installmentLsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List installment purchases",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return call(cmd, "list_installments", core.None{}, func(r core.Result[[]core.Installment]) {
				rows := make([][]string, 0, len(r.Data))
				for _, it := range r.Data {
					rows = append(rows, []string{
						strconv.FormatInt(it.ID, 10), it.Title, it.Total.String(),
						fmt.Sprintf("%d/%d", it.Paid, it.Parcels), it.Category, it.Method,
					})
				}
				renderTable([]string{"ID", "TITLE", "TOTAL", "PAID", "CATEGORY", "CARD"}, rows)
			})
		},
	}
}

func installmentShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "Show an installment's parcels",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			return call(cmd, "list_parcels", core.OfInstallment{InstallmentID: id}, func(r core.Result[[]core.Entry]) {
				rows := make([][]string, 0, len(r.Data))
				for _, p := range r.Data {
					status := "unpaid"
					if p.PaidAt != nil {
						status = "paid"
					}
					rows = append(rows, []string{strconv.Itoa(deref(p.ParcelNo)), p.Date, p.Amount.String(), status})
				}
				renderTable([]string{"PARCEL", "DATE", "AMOUNT", "STATUS"}, rows)
			})
		},
	}
}

func installmentPayCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pay <id>",
		Short: "Mark the next unpaid parcel as paid",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			return tell(cmd, "pay_parcel", core.OfInstallment{InstallmentID: id})
		},
	}
}

func installmentEditCmd() *cobra.Command {
	var total, parcels string
	c := &cobra.Command{
		Use:   "edit <id>",
		Short: "Change total and/or parcel count (redistributes unpaid parcels)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			in := core.EditInstallment{ID: id}
			if cmd.Flags().Changed("total") {
				amt, err := decimal(total)
				if err != nil {
					return err
				}
				in.Total = &amt
			}
			if cmd.Flags().Changed("parcels") {
				n, err := strconv.Atoi(parcels)
				if err != nil {
					return core.Invalid("parcels must be a positive integer")
				}
				in.Parcels = &n
			}
			return tell(cmd, "edit_installment", in)
		},
	}
	c.Flags().StringVarP(&total, "total", "t", "", "new total amount")
	c.Flags().StringVarP(&parcels, "parcels", "p", "", "new parcel count")
	return c
}

func installmentRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete an installment and all its parcels",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return byID(cmd, "delete_installment", args[0]) },
	}
}
