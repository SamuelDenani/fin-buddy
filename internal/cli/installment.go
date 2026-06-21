package cli

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

// creditMethodOptions lists only credit methods — installments require credit.
func creditMethodOptions(st *store.Store) ([]huh.Option[string], error) {
	ms, err := st.ListPaymentMethods(false)
	if err != nil {
		return nil, err
	}
	var opts []huh.Option[string]
	for _, m := range ms {
		if m.Kind == model.KindCredit {
			opts = append(opts, huh.NewOption(m.Name, m.Name))
		}
	}
	return opts, nil
}

func hasCreditMethod(st *store.Store) (bool, error) {
	opts, err := creditMethodOptions(st)
	return len(opts) > 0, err
}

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
			items, err := app.Store.ListInstallments()
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{
					strconv.FormatInt(it.ID, 10),
					it.Title,
					it.Total.String(),
					fmt.Sprintf("%d/%d", it.PaidCount, it.NParcels),
					it.CategoryName,
					it.MethodName,
				})
			}
			renderTable([]string{"ID", "TITLE", "TOTAL", "PAID", "CATEGORY", "CARD"}, rows)
			return nil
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
			kids, err := app.Store.InstallmentChildren(id)
			if err != nil {
				return err
			}
			rows := make([][]string, 0, len(kids))
			for _, k := range kids {
				status := "unpaid"
				if k.PaidAt != nil {
					status = "paid"
				}
				pn := 0
				if k.ParcelNo != nil {
					pn = *k.ParcelNo
				}
				rows = append(rows, []string{strconv.Itoa(pn), k.Date, k.Amount.String(), status})
			}
			renderTable([]string{"PARCEL", "DATE", "AMOUNT", "STATUS"}, rows)
			return nil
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
			pn, amt, err := app.Store.PayNextParcel(id)
			if err != nil {
				return err
			}
			fmt.Printf("paid parcel %d (%s) of installment #%d\n", pn, amt.String(), id)
			return nil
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
			inst, err := app.Store.GetInstallment(id)
			if err != nil {
				return err
			}
			newTotal := inst.Total
			newN := inst.NParcels
			if cmd.Flags().Changed("total") {
				newTotal, err = money.ParseMoney(total, app.Cfg.InputCentsMode())
				if err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("parcels") {
				newN, err = strconv.Atoi(parcels)
				if err != nil || newN < 1 {
					return fmt.Errorf("parcels must be a positive integer")
				}
			}
			if err := app.Store.EditInstallment(id, newTotal, newN); err != nil {
				return err
			}
			fmt.Printf("updated installment #%d: %s in %dx\n", id, newTotal.String(), newN)
			return nil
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
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			if err := app.Store.DeleteInstallment(id); err != nil {
				return err
			}
			fmt.Printf("deleted installment #%d\n", id)
			return nil
		},
	}
}
