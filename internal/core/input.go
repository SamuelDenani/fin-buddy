package core

import (
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// The checks below are exported so that a form can refuse a value while the
// person is still typing it. The core runs them again on every call.

// ParseAmount reads the amount of an entry from decimal text. Zero is refused:
// it is a real budget but never a real expense.
func ParseAmount(s string) (money.Money, error) {
	amt, err := parseMoney(s)
	if err != nil {
		return 0, err
	}
	if amt == 0 {
		return 0, Invalid("amount must be greater than zero")
	}
	return amt, nil
}

func parseMoney(s string) (money.Money, error) {
	amt, err := money.ParseMoney(s, false)
	if err != nil {
		return 0, Invalid("%s", err)
	}
	return amt, nil
}

// ParseDate returns the date without surrounding space.
func ParseDate(s string) (string, error) {
	d := strings.TrimSpace(s)
	if _, err := time.Parse(dates.Layout, d); err != nil {
		return "", Invalid("date must be YYYY-MM-DD: %q", s)
	}
	return d, nil
}

// ParseMonth returns the month without surrounding space.
func ParseMonth(s string) (string, error) {
	m := strings.TrimSpace(s)
	if _, err := time.Parse("2006-01", m); err != nil {
		return "", Invalid("month must be YYYY-MM: %q", s)
	}
	return m, nil
}

func (c *call) dateOrToday(s string) (string, error) {
	if s == "" {
		return c.today(), nil
	}
	return ParseDate(s)
}

func (c *call) monthOrCurrent(s string) (string, error) {
	if s == "" {
		return c.today()[:7], nil
	}
	return ParseMonth(s)
}

func parseType(s model.TxType) error {
	if s != model.Income && s != model.Expense {
		return Invalid("type must be 'income' or 'expense'")
	}
	return nil
}

// categoryFor resolves a category by name and checks it takes entries of type t.
func (c *call) categoryFor(name string, t model.TxType) (model.Category, error) {
	cat, err := c.store.GetCategoryByName(name)
	if err != nil {
		return cat, c.noSuchCategory(err, t)
	}
	if !categoryOf(cat).Accepts(t) {
		return cat, refused("category %q is %s-only — not valid for an %s", cat.Name, cat.Kind, t)
	}
	return cat, nil
}

// method resolves a payment method by name. A nil name means the configured
// default, an empty one means none.
func (c *call) method(name *string) (*model.PaymentMethod, error) {
	n := deref(name)
	if name == nil {
		cfg, err := c.config()
		if err != nil {
			return nil, err
		}
		n = cfg.DefaultMethod()
	}
	if n == "" {
		return nil, nil
	}
	m, err := c.store.GetPaymentMethodByName(n)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func methodID(m *model.PaymentMethod) *int64 {
	if m == nil {
		return nil
	}
	return &m.ID
}
