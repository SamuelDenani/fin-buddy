package core

import (
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

type BudgetReport struct {
	Month   string         `json:"month"`
	Budgets []BudgetStatus `json:"budgets"`
}

func budgetStatus(c *call, in OfMonth) (string, any, error) {
	month, err := c.monthOrCurrent(in.Month)
	if err != nil {
		return "", nil, err
	}
	budgets, err := c.budgets(month)
	if err != nil {
		return "", nil, err
	}
	if len(budgets) == 0 {
		return "no budgets set for " + month, BudgetReport{month, budgets}, nil
	}
	return "Budget status — " + month, BudgetReport{month, budgets}, nil
}

func (c *call) budgets(month string) ([]BudgetStatus, error) {
	rows, err := c.store.BudgetVsActual(month)
	if err != nil {
		return nil, err
	}
	return mapped(rows, func(b store.BudgetActual) BudgetStatus {
		return BudgetStatus{b.CategoryName, b.Budget, b.Actual}
	}), nil
}

// Diagnose covers a month, or a range when From and To are both set.
type Diagnose struct {
	Month string `json:"month,omitempty"` // default current
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
}

type Diagnosis struct {
	Period     string          `json:"period"`
	Income     money.Money     `json:"income_cents"`
	Expense    money.Money     `json:"expense_cents"`
	Categories []CategoryTotal `json:"expense_by_category"`
	Budgets    []BudgetStatus  `json:"budgets"` // months only
}

func diagnose(c *call, in Diagnose) (string, any, error) {
	d := Diagnosis{Budgets: []BudgetStatus{}}
	var from, to string
	if in.From != "" || in.To != "" {
		if in.From == "" || in.To == "" {
			return "", nil, Invalid("provide both --from and --to, or use --month")
		}
		var err error
		if from, err = ParseDate(in.From); err != nil {
			return "", nil, err
		}
		if to, err = ParseDate(in.To); err != nil {
			return "", nil, err
		}
		d.Period = from + " … " + to
	} else {
		month, err := c.monthOrCurrent(in.Month)
		if err != nil {
			return "", nil, err
		}
		// Dates compare as text, so "-31" closes any month.
		from, to = month+"-01", month+"-31"
		d.Period = month
		if d.Budgets, err = c.budgets(month); err != nil {
			return "", nil, err
		}
	}

	var err error
	if d.Income, d.Expense, err = c.store.Cashflow(from, to); err != nil {
		return "", nil, err
	}
	totals, err := c.store.CategoryTotals(from, to, model.Expense)
	if err != nil {
		return "", nil, err
	}
	d.Categories = mapped(totals, func(t store.CategoryTotal) CategoryTotal {
		return CategoryTotal{t.CategoryName, t.Total}
	})
	return "Diagnostics — " + d.Period, d, nil
}

// OpenInvoices covers every active card with closing and due days, or one card
// with its entries when Method is set.
type OpenInvoices struct {
	Method string `json:"method,omitempty"`
	All    bool   `json:"all,omitempty"` // include inactive cards
}

type Invoices struct {
	Invoices []Invoice   `json:"invoices"`
	Total    money.Money `json:"total_cents"`
}

func openInvoices(c *call, in OpenInvoices) (string, any, error) {
	if in.Method != "" {
		return cardInvoice(c, in.Method)
	}
	methods, err := c.store.ListPaymentMethods(in.All)
	if err != nil {
		return "", nil, err
	}
	var out Invoices
	for _, m := range methods {
		if m.Kind != model.KindCredit || m.ClosingDay == nil || m.DueDay == nil {
			continue
		}
		inv, err := c.invoice(m)
		if err != nil {
			return "", nil, err
		}
		out.Total += inv.Total
		out.Invoices = append(out.Invoices, inv)
	}
	if len(out.Invoices) == 0 {
		return "", nil, &Error{NotFound, "no credit cards with closing/due days set (set via `fin method edit <name> --closing N --due N`)"}
	}
	return fmt.Sprintf("total open across cards: %s", out.Total), out, nil
}

func cardInvoice(c *call, name string) (string, any, error) {
	m, err := c.store.GetPaymentMethodByName(name)
	if err != nil {
		return "", nil, err
	}
	if m.Kind != model.KindCredit {
		return "", nil, Invalid("payment method %q is not a credit card", name)
	}
	if m.ClosingDay == nil || m.DueDay == nil {
		return "", nil, refused("card %q has no closing/due days — set via `fin method edit %q --closing N --due N`", name, name)
	}
	inv, err := c.invoice(m)
	if err != nil {
		return "", nil, err
	}
	txs, err := c.store.ListTransactions(store.TxFilter{From: inv.From, To: inv.Closes, MethodID: &m.ID, Type: model.Expense})
	if err != nil {
		return "", nil, err
	}
	inv.Entries = entriesOf(txs)
	return fmt.Sprintf("Open invoice — %s (closes %s, due %s)", inv.Method, inv.Closes, inv.Due),
		Invoices{[]Invoice{inv}, inv.Total}, nil
}

func (c *call) invoice(m model.PaymentMethod) (Invoice, error) {
	from, closes, due, err := dates.InvoiceWindow(c.today(), *m.ClosingDay, *m.DueDay)
	if err != nil {
		return Invoice{}, err
	}
	total, err := c.store.MethodExpenseTotal(m.ID, from, closes)
	if err != nil {
		return Invoice{}, err
	}
	return Invoice{Method: m.Name, From: from, Closes: closes, Due: due, Total: total}, nil
}
