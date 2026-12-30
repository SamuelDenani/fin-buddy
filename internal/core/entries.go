package core

import (
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

type AddEntry struct {
	Type     model.TxType `json:"type" jsonschema:"expense or income"`
	Amount   string       `json:"amount" jsonschema:"decimal text in reais, such as 32.50; the total of the purchase when it is in parcels"`
	Category string       `json:"category" jsonschema:"exact name of an existing category, from list_categories"`
	Title    string       `json:"title" jsonschema:"a few words, such as Lunch"`
	Note     string       `json:"note,omitempty"`
	Date     string       `json:"date,omitempty" jsonschema:"YYYY-MM-DD; leave out for today"`
	Method   *string      `json:"method,omitempty" jsonschema:"exact name of a payment method, from list_methods; leave out for the default, empty for none"`
	Parcels  *int         `json:"parcels,omitempty" jsonschema:"number of monthly parcels on a credit card; leave out when paid in one go"`
	Repeat   bool         `json:"repeat,omitempty" jsonschema:"true only after the person confirmed that an equal entry just recorded is not this one"`
}

// Added holds either the entry or, for a purchase in parcels, the installment.
type Added struct {
	Entry       *Entry       `json:"entry,omitempty"`
	Installment *Installment `json:"installment,omitempty"`
	Alert       string       `json:"alert,omitempty"` // the category is near or past its budget
}

func addEntry(c *call, in AddEntry) (string, any, error) {
	if err := parseType(in.Type); err != nil {
		return "", nil, err
	}
	amt, err := ParseAmount(in.Amount)
	if err != nil {
		return "", nil, err
	}
	date, err := c.dateOrToday(in.Date)
	if err != nil {
		return "", nil, err
	}
	cat, err := c.categoryFor(in.Category, in.Type)
	if err != nil {
		return "", nil, err
	}
	if in.Title == "" {
		return "", nil, Invalid("title is required")
	}
	if err := c.looksRepeated(in, amt); err != nil {
		return "", nil, err
	}
	if in.Parcels != nil {
		return addInstallment(c, in, amt, date, cat)
	}

	m, err := c.method(in.Method)
	if err != nil {
		return "", nil, err
	}
	id, err := c.store.CreateTransaction(model.Transaction{
		Type: in.Type, Amount: amt, CategoryID: cat.ID, MethodID: methodID(m),
		Title: in.Title, Note: in.Note, Date: date, CreatedAt: c.now.Unix(),
	})
	if err != nil {
		return "", nil, err
	}
	tx, err := c.store.GetTransaction(id)
	if err != nil {
		return "", nil, err
	}
	entry := entryOf(tx)
	if err := c.record(entryTarget(id), nil, entry); err != nil {
		return "", nil, err
	}
	out := Added{Entry: &entry}
	// The alert tells how much a category spent, which is not the chat's to know.
	if in.Type == model.Expense && c.actor != Chat {
		if out.Alert, err = c.budgetAlert(cat, date[:7]); err != nil {
			return "", nil, err
		}
	}
	return fmt.Sprintf("added %s #%d: %s — %s [%s]", in.Type, id, amt, in.Title, cat.Name), out, nil
}

func addInstallment(c *call, in AddEntry, total money.Money, start string, cat model.Category) (string, any, error) {
	if in.Type != model.Expense {
		return "", nil, Invalid("installments apply to expenses only")
	}
	if *in.Parcels < 1 {
		return "", nil, Invalid("parcels must be a positive integer")
	}
	m, err := c.method(in.Method)
	if err != nil {
		return "", nil, err
	}
	if m == nil {
		return "", nil, Invalid("installments require a credit card")
	}
	if m.Kind != model.KindCredit {
		return "", nil, Invalid("payment method %q is not a credit card", m.Name)
	}
	id, err := c.store.CreateInstallment(model.Installment{
		Total: total, NParcels: *in.Parcels, CategoryID: cat.ID, MethodID: m.ID,
		Title: in.Title, Note: in.Note, StartDate: start,
	})
	if err != nil {
		return "", nil, err
	}
	inst, err := c.installment(id)
	if err != nil {
		return "", nil, err
	}
	if err := c.record(installmentTarget(id), nil, inst); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("created installment #%d: %s in %dx on %s (first parcel %s)", id, total, *in.Parcels, m.Name, start),
		Added{Installment: &inst}, nil
}

// budgetAlert returns a warning when the category is at or past the configured
// share of its budget for the month, and "" otherwise.
func (c *call) budgetAlert(cat model.Category, month string) (string, error) {
	cfg, err := c.config()
	if err != nil {
		return "", err
	}
	threshold := cfg.BudgetAlertThreshold()
	if threshold <= 0 {
		return "", nil
	}
	budget, actual, ok, err := c.store.CategoryBudgetActual(cat.ID, month)
	if err != nil || !ok {
		return "", err
	}
	return deref(insights.BudgetAlert(cat.Name, month, budget, actual, threshold)), nil
}

// EditEntry changes only the fields that are present.
type EditEntry struct {
	ID       int64   `json:"id"`
	Amount   *string `json:"amount,omitempty"`
	Category *string `json:"category,omitempty"`
	Title    *string `json:"title,omitempty"`
	Note     *string `json:"note,omitempty"`
	Date     *string `json:"date,omitempty"`
	Method   *string `json:"method,omitempty"` // "" clears it
}

func editEntry(c *call, in EditEntry) (string, any, error) {
	t, err := c.store.GetTransaction(in.ID)
	if err != nil {
		return "", nil, err
	}
	if t.InstallmentID != nil {
		return "", nil, refused("transaction #%d is an installment parcel — edit it via `fin installment`", in.ID)
	}
	before := entryOf(t)
	if in.Amount != nil {
		if t.Amount, err = ParseAmount(*in.Amount); err != nil {
			return "", nil, err
		}
	}
	if in.Category != nil {
		cat, err := c.categoryFor(*in.Category, t.Type)
		if err != nil {
			return "", nil, err
		}
		t.CategoryID = cat.ID
	}
	if in.Title != nil {
		t.Title = *in.Title
	}
	if in.Note != nil {
		t.Note = *in.Note
	}
	if in.Date != nil {
		if t.Date, err = ParseDate(*in.Date); err != nil {
			return "", nil, err
		}
	}
	if in.Method != nil {
		m, err := c.method(in.Method)
		if err != nil {
			return "", nil, err
		}
		t.MethodID = methodID(m)
	}
	if err := c.store.UpdateTransaction(t); err != nil {
		return "", nil, err
	}
	if t, err = c.store.GetTransaction(in.ID); err != nil {
		return "", nil, err
	}
	after := entryOf(t)
	if err := c.record(entryTarget(in.ID), before, after); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("updated transaction #%d", in.ID), after, nil
}

// ByID names one record.
type ByID struct {
	ID int64 `json:"id"`
}

func deleteEntry(c *call, in ByID) (string, any, error) {
	if err := c.takeBack(entryTarget(in.ID)); err != nil {
		return "", nil, err
	}
	t, err := c.store.GetTransaction(in.ID)
	if err != nil {
		return "", nil, err
	}
	if err := c.store.DeleteTransaction(in.ID); err != nil {
		return "", nil, err
	}
	before := entryOf(t)
	if err := c.record(entryTarget(in.ID), before, nil); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("deleted transaction #%d", in.ID), before, nil
}

type ListEntries struct {
	From     string       `json:"from,omitempty"`
	To       string       `json:"to,omitempty"`
	Month    string       `json:"month,omitempty"`
	Type     model.TxType `json:"type,omitempty"`
	Category string       `json:"category,omitempty"`
	Method   string       `json:"method,omitempty"`
	Limit    int          `json:"limit,omitempty"` // 0 for all
}

func listEntries(c *call, in ListEntries) (string, any, error) {
	f := store.TxFilter{Type: in.Type, Limit: in.Limit}
	var err error
	if in.Month != "" {
		if f.Month, err = ParseMonth(in.Month); err != nil {
			return "", nil, err
		}
	}
	if in.From != "" {
		if f.From, err = ParseDate(in.From); err != nil {
			return "", nil, err
		}
	}
	if in.To != "" {
		if f.To, err = ParseDate(in.To); err != nil {
			return "", nil, err
		}
	}
	if in.Type != "" {
		if err := parseType(in.Type); err != nil {
			return "", nil, err
		}
	}
	if in.Category != "" {
		cat, err := c.store.GetCategoryByName(in.Category)
		if err != nil {
			return "", nil, err
		}
		f.CategoryID = &cat.ID
	}
	if in.Method != "" {
		m, err := c.store.GetPaymentMethodByName(in.Method)
		if err != nil {
			return "", nil, err
		}
		f.MethodID = &m.ID
	}
	txs, err := c.store.ListTransactions(f)
	if err != nil {
		return "", nil, err
	}
	return count(len(txs), "transaction"), entriesOf(txs), nil
}

func entryTarget(id int64) string { return fmt.Sprintf("entry:%d", id) }

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
