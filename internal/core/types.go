package core

import (
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// These are the shapes that leave the core. Money is always integer cents, and
// categories and payment methods go by name.

type Entry struct {
	ID            int64        `json:"id"`
	Type          model.TxType `json:"type"`
	Amount        money.Money  `json:"amount_cents"`
	Category      string       `json:"category"`
	Method        string       `json:"method,omitempty"`
	Title         string       `json:"title"`
	Note          string       `json:"note,omitempty"`
	Date          string       `json:"date"`
	InstallmentID *int64       `json:"installment_id,omitempty"`
	ParcelNo      *int         `json:"parcel_no,omitempty"`
	RuleID        *int64       `json:"rule_id,omitempty"`
	PaidAt        *int64       `json:"paid_at,omitempty"`
}

func entryOf(t model.Transaction) Entry {
	return Entry{
		ID: t.ID, Type: t.Type, Amount: t.Amount, Category: t.CategoryName, Method: t.MethodName,
		Title: t.Title, Note: t.Note, Date: t.Date,
		InstallmentID: t.InstallmentID, ParcelNo: t.ParcelNo, RuleID: t.RecurringID, PaidAt: t.PaidAt,
	}
}

func entriesOf(txs []model.Transaction) []Entry { return mapped(txs, entryOf) }

type Installment struct {
	ID        int64       `json:"id"`
	Title     string      `json:"title"`
	Total     money.Money `json:"total_cents"`
	Parcels   int         `json:"parcels"`
	Paid      int         `json:"paid"`
	Category  string      `json:"category"`
	Method    string      `json:"method"`
	Note      string      `json:"note,omitempty"`
	StartDate string      `json:"start_date"`
}

type Rule struct {
	ID          int64           `json:"id"`
	Type        model.TxType    `json:"type"`
	Amount      money.Money     `json:"amount_cents"`
	Category    string          `json:"category"`
	Method      string          `json:"method,omitempty"`
	Title       string          `json:"title"`
	Note        string          `json:"note,omitempty"`
	Frequency   model.Frequency `json:"frequency"`
	DayOfMonth  *int            `json:"day_of_month,omitempty"`
	DayOfWeek   *int            `json:"day_of_week,omitempty"`
	MonthOfYear *int            `json:"month_of_year,omitempty"`
	StartDate   string          `json:"start_date"`
	EndDate     string          `json:"end_date,omitempty"`
	LastRun     string          `json:"last_run,omitempty"`
	Active      bool            `json:"active"`
}

type Category struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Accepts reports whether entries of type t can go in the category.
func (c Category) Accepts(t model.TxType) bool {
	return c.Kind == "both" || c.Kind == string(t)
}

func categoryOf(c model.Category) Category { return Category{c.ID, c.Name, c.Kind} }

type Method struct {
	ID         int64            `json:"id"`
	Name       string           `json:"name"`
	Kind       model.MethodKind `json:"kind"`
	ClosingDay *int             `json:"closing_day,omitempty"`
	DueDay     *int             `json:"due_day,omitempty"`
	Active     bool             `json:"active"`
}

func methodOf(m model.PaymentMethod) Method {
	return Method{m.ID, m.Name, m.Kind, m.ClosingDay, m.DueDay, m.Active}
}

type Budget struct {
	Category string      `json:"category"`
	Month    string      `json:"month"`
	Amount   money.Money `json:"amount_cents"`
}

type BudgetStatus struct {
	Category string      `json:"category"`
	Budget   money.Money `json:"budget_cents"`
	Actual   money.Money `json:"actual_cents"`
}

type CategoryTotal struct {
	Category string      `json:"category"`
	Total    money.Money `json:"total_cents"`
}

type Invoice struct {
	Method  string      `json:"method"`
	From    string      `json:"from"`
	Closes  string      `json:"closes"`
	Due     string      `json:"due"`
	Total   money.Money `json:"total_cents"`
	Entries []Entry     `json:"entries,omitempty"`
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// mapped never returns nil, so an empty list is [] in JSON and not null.
func mapped[A, B any](in []A, f func(A) B) []B {
	out := make([]B, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}
