package core

import (
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func installmentOf(s store.InstallmentSummary) Installment {
	return Installment{
		ID: s.ID, Title: s.Title, Total: s.Total, Parcels: s.NParcels, Paid: s.PaidCount,
		Category: s.CategoryName, Method: s.MethodName, Note: s.Note, StartDate: s.StartDate,
	}
}

func (c *call) installment(id int64) (Installment, error) {
	if _, err := c.store.GetInstallment(id); err != nil {
		return Installment{}, err
	}
	all, err := c.store.ListInstallments()
	if err != nil {
		return Installment{}, err
	}
	for _, s := range all {
		if s.ID == id {
			return installmentOf(s), nil
		}
	}
	return Installment{}, fmt.Errorf("installment #%d has no category or method", id)
}

func installmentTarget(id int64) string { return fmt.Sprintf("installment:%d", id) }

type None struct{}

func listInstallments(c *call, _ None) (string, any, error) {
	all, err := c.store.ListInstallments()
	if err != nil {
		return "", nil, err
	}
	return count(len(all), "installment"), mapped(all, installmentOf), nil
}

type OfInstallment struct {
	InstallmentID int64 `json:"installment_id"`
}

func listParcels(c *call, in OfInstallment) (string, any, error) {
	txs, err := c.store.InstallmentChildren(in.InstallmentID)
	if err != nil {
		return "", nil, err
	}
	return count(len(txs), "parcel"), entriesOf(txs), nil
}

type PaidParcel struct {
	InstallmentID int64       `json:"installment_id"`
	ParcelNo      int         `json:"parcel_no"`
	Amount        money.Money `json:"amount_cents"`
}

func payParcel(c *call, in OfInstallment) (string, any, error) {
	no, amt, err := c.store.PayNextParcel(in.InstallmentID)
	if err != nil {
		return "", nil, err
	}
	paid := PaidParcel{in.InstallmentID, no, amt}
	if err := c.record(installmentTarget(in.InstallmentID), nil, paid); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("paid parcel %d (%s) of installment #%d", no, amt, in.InstallmentID), paid, nil
}

type EditInstallment struct {
	ID      int64   `json:"id"`
	Total   *string `json:"total,omitempty"` // decimal text
	Parcels *int    `json:"parcels,omitempty"`
}

func editInstallment(c *call, in EditInstallment) (string, any, error) {
	before, err := c.installment(in.ID)
	if err != nil {
		return "", nil, err
	}
	total, parcels := before.Total, before.Parcels
	if in.Total != nil {
		if total, err = ParseAmount(*in.Total); err != nil {
			return "", nil, err
		}
	}
	if in.Parcels != nil {
		if parcels = *in.Parcels; parcels < 1 {
			return "", nil, Invalid("parcels must be a positive integer")
		}
	}
	if err := c.store.EditInstallment(in.ID, total, parcels); err != nil {
		return "", nil, err
	}
	after, err := c.installment(in.ID)
	if err != nil {
		return "", nil, err
	}
	if err := c.record(installmentTarget(in.ID), before, after); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("updated installment #%d: %s in %dx", in.ID, total, parcels), after, nil
}

// removedInstallment is what an event needs to bring the purchase back.
type removedInstallment struct {
	Installment
	Entries []Entry `json:"entries"`
}

func deleteInstallment(c *call, in ByID) (string, any, error) {
	if err := c.takeBack(installmentTarget(in.ID)); err != nil {
		return "", nil, err
	}
	inst, err := c.installment(in.ID)
	if err != nil {
		return "", nil, err
	}
	txs, err := c.store.InstallmentChildren(in.ID)
	if err != nil {
		return "", nil, err
	}
	if err := c.store.DeleteInstallment(in.ID); err != nil {
		return "", nil, err
	}
	if err := c.record(installmentTarget(in.ID), removedInstallment{inst, entriesOf(txs)}, nil); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("deleted installment #%d", in.ID), inst, nil
}
