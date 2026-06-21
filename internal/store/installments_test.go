package store

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func sumChildren(ts []model.Transaction) money.Money {
	var s money.Money
	for _, t := range ts {
		s += t.Amount
	}
	return s
}

func TestInstallmentLifecycle(t *testing.T) {
	s := newTestStore(t)
	catID, _ := s.CreateCategory(model.Category{Name: "Electronics"})
	methID, _ := s.CreatePaymentMethod(model.PaymentMethod{Name: "Card", Kind: model.KindCredit, Active: true})

	instID, err := s.CreateInstallment(model.Installment{
		Total: money.Money(10000), NParcels: 3, CategoryID: catID, MethodID: methID,
		Title: "Phone", StartDate: "2026-06-21",
	})
	if err != nil {
		t.Fatal(err)
	}

	kids, err := s.InstallmentChildren(instID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kids) != 3 {
		t.Fatalf("want 3 parcels, got %d", len(kids))
	}
	if got := sumChildren(kids); got != 10000 {
		t.Errorf("parcels sum %s, want R$ 100,00", got)
	}
	wantDates := []string{"2026-06-21", "2026-07-21", "2026-08-21"}
	for i, k := range kids {
		if k.Date != wantDates[i] {
			t.Errorf("parcel %d date = %s, want %s", i+1, k.Date, wantDates[i])
		}
		if k.PaidAt != nil {
			t.Errorf("parcel %d should start unpaid", i+1)
		}
	}

	// Pay the first parcel.
	pn, amt, err := s.PayNextParcel(instID)
	if err != nil {
		t.Fatal(err)
	}
	if pn != 1 || amt != 3334 {
		t.Errorf("paid parcel %d for %s, want parcel 1 for R$ 33,34", pn, amt)
	}

	// Grow to 4 parcels: paid parcel preserved, remainder redistributed.
	if err := s.EditInstallment(instID, money.Money(10000), 4); err != nil {
		t.Fatal(err)
	}
	kids, _ = s.InstallmentChildren(instID)
	if len(kids) != 4 {
		t.Fatalf("after edit want 4 parcels, got %d", len(kids))
	}
	if got := sumChildren(kids); got != 10000 {
		t.Errorf("after edit parcels sum %s, want R$ 100,00", got)
	}
	if kids[0].PaidAt == nil || kids[0].Amount != 3334 {
		t.Errorf("paid parcel must be preserved at 3334, got %+v", kids[0])
	}

	// Cannot shrink below the paid count.
	if err := s.EditInstallment(instID, money.Money(10000), 0); err == nil {
		t.Error("expected error reducing below paid parcel count")
	}
}
