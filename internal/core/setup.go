package core

import (
	"fmt"
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/config"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

type ListCategories struct {
	Type model.TxType `json:"type,omitempty"` // only those that accept it
}

func listCategories(c *call, in ListCategories) (string, any, error) {
	stored, err := c.store.ListCategories()
	if err != nil {
		return "", nil, err
	}
	out := make([]Category, 0, len(stored))
	for _, s := range stored {
		if cat := categoryOf(s); in.Type == "" || cat.Accepts(in.Type) {
			out = append(out, cat)
		}
	}
	return fmt.Sprintf("%d categories", len(out)), out, nil
}

type AddCategory struct {
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"` // expense (default), income or both
}

func addCategory(c *call, in AddCategory) (string, any, error) {
	if strings.TrimSpace(in.Name) == "" {
		return "", nil, Invalid("name is required")
	}
	id, err := c.store.CreateCategory(model.Category{Name: in.Name, Kind: in.Kind})
	if err != nil {
		return "", nil, err
	}
	stored, err := c.store.GetCategoryByName(in.Name)
	if err != nil {
		return "", nil, err
	}
	cat := categoryOf(stored)
	if err := c.record("category:"+cat.Name, nil, cat); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("created category %q (#%d)", in.Name, id), cat, nil
}

type ByName struct {
	Name string `json:"name"`
}

func deleteCategory(c *call, in ByName) (string, any, error) {
	stored, err := c.store.GetCategoryByName(in.Name)
	if err != nil {
		return "", nil, err
	}
	if err := c.store.DeleteCategory(in.Name); err != nil {
		return "", nil, err
	}
	cat := categoryOf(stored)
	if err := c.record("category:"+cat.Name, cat, nil); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("deleted category %q", in.Name), cat, nil
}

func listMethods(c *call, in All) (string, any, error) {
	stored, err := c.store.ListPaymentMethods(in.All)
	if err != nil {
		return "", nil, err
	}
	return count(len(stored), "payment method"), mapped(stored, methodOf), nil
}

type AddMethod struct {
	Name       string           `json:"name"`
	Kind       model.MethodKind `json:"kind"`                  // cash, debit, pix or credit
	ClosingDay *int             `json:"closing_day,omitempty"` // credit only
	DueDay     *int             `json:"due_day,omitempty"`     // credit only
}

func addMethod(c *call, in AddMethod) (string, any, error) {
	if strings.TrimSpace(in.Name) == "" {
		return "", nil, Invalid("name is required")
	}
	if err := checkCardDays(in.ClosingDay, in.DueDay); err != nil {
		return "", nil, err
	}
	if (in.ClosingDay != nil || in.DueDay != nil) && in.Kind != model.KindCredit {
		return "", nil, Invalid("closing/due days only apply to credit methods")
	}
	m := model.PaymentMethod{Name: in.Name, Kind: in.Kind, ClosingDay: in.ClosingDay, DueDay: in.DueDay, Active: true}
	id, err := c.store.CreatePaymentMethod(m)
	if err != nil {
		return "", nil, err
	}
	m.ID = id
	out := methodOf(m)
	if err := c.record(methodTarget(id), nil, out); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("created payment method %q (#%d)", in.Name, id), out, nil
}

func checkCardDays(closing, due *int) error {
	if closing != nil && !validDay(*closing) {
		return Invalid("closing day must be 1..31")
	}
	if due != nil && !validDay(*due) {
		return Invalid("due day must be 1..31")
	}
	return nil
}

func methodTarget(id int64) string { return fmt.Sprintf("method:%d", id) }

// EditMethod changes only the fields that are present.
type EditMethod struct {
	Name       string            `json:"name"`
	NewName    *string           `json:"new_name,omitempty"`
	Kind       *model.MethodKind `json:"kind,omitempty"`
	ClosingDay *int              `json:"closing_day,omitempty"`
	DueDay     *int              `json:"due_day,omitempty"`
	Active     *bool             `json:"active,omitempty"`
}

func editMethod(c *call, in EditMethod) (string, any, error) {
	m, err := c.store.GetPaymentMethodByName(in.Name)
	if err != nil {
		return "", nil, err
	}
	if err := checkCardDays(in.ClosingDay, in.DueDay); err != nil {
		return "", nil, err
	}
	before := methodOf(m)
	if in.NewName != nil {
		m.Name = *in.NewName
	}
	if in.Kind != nil {
		m.Kind = *in.Kind
	}
	if in.ClosingDay != nil {
		m.ClosingDay = in.ClosingDay
	}
	if in.DueDay != nil {
		m.DueDay = in.DueDay
	}
	if in.Active != nil {
		m.Active = *in.Active
	}
	if err := c.store.UpdatePaymentMethod(m); err != nil {
		return "", nil, err
	}
	after := methodOf(m)
	if err := c.record(methodTarget(m.ID), before, after); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("updated payment method %q", m.Name), after, nil
}

func deleteMethod(c *call, in ByName) (string, any, error) {
	m, err := c.store.GetPaymentMethodByName(in.Name)
	if err != nil {
		return "", nil, err
	}
	if err := c.store.DeletePaymentMethod(in.Name); err != nil {
		return "", nil, err
	}
	before := methodOf(m)
	if err := c.record(methodTarget(m.ID), before, nil); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("deleted payment method %q", in.Name), before, nil
}

type SetBudget struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`          // decimal text; zero means "spend nothing"
	Month    string `json:"month,omitempty"` // default current
}

func setBudget(c *call, in SetBudget) (string, any, error) {
	month, err := c.monthOrCurrent(in.Month)
	if err != nil {
		return "", nil, err
	}
	amt, err := parseMoney(in.Amount)
	if err != nil {
		return "", nil, err
	}
	cat, err := c.store.GetCategoryByName(in.Category)
	if err != nil {
		return "", nil, err
	}
	var before any
	old, _, exists, err := c.store.CategoryBudgetActual(cat.ID, month)
	if err != nil {
		return "", nil, err
	}
	if exists {
		before = Budget{cat.Name, month, old}
	}
	if err := c.store.SetBudget(cat.ID, amt, month); err != nil {
		return "", nil, err
	}
	after := Budget{cat.Name, month, amt}
	if err := c.record("budget:"+cat.Name+":"+month, before, after); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("budget for %s in %s set to %s", cat.Name, month, amt), after, nil
}

type OfMonth struct {
	Month string `json:"month,omitempty" jsonschema:"YYYY-MM; leave out for the current month"`
}

func listBudgets(c *call, in OfMonth) (string, any, error) {
	month := in.Month
	if month != "" {
		var err error
		if month, err = ParseMonth(month); err != nil {
			return "", nil, err
		}
	}
	rows, err := c.store.ListBudgets(month)
	if err != nil {
		return "", nil, err
	}
	return count(len(rows), "budget"), mapped(rows, func(b store.BudgetRow) Budget {
		return Budget{b.CategoryName, b.Month, b.Amount}
	}), nil
}

func getConfig(c *call, _ None) (string, any, error) {
	cfg, err := c.config()
	if err != nil {
		return "", nil, err
	}
	values := cfg.Values()
	return count(len(values), "setting"), values, nil
}

type SetConfig struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func setConfig(c *call, in SetConfig) (string, any, error) {
	if !config.IsKnownKey(in.Key) {
		return "", nil, Invalid("unknown config key %q (known: %s)", in.Key, strings.Join(config.KnownKeys(), ", "))
	}
	if err := config.ValidateValue(in.Key, in.Value); err != nil {
		return "", nil, Invalid("%s", err)
	}
	cfg, err := c.config()
	if err != nil {
		return "", nil, err
	}
	if err := c.store.SetConfigValue(in.Key, in.Value); err != nil {
		return "", nil, err
	}
	if err := c.record("config:"+in.Key, cfg.Get(in.Key), in.Value); err != nil {
		return "", nil, err
	}
	return in.Key + " = " + in.Value, map[string]string{in.Key: in.Value}, nil
}

// Remaining is what is left of the budget, negative once it is past.
func (b BudgetStatus) Remaining() money.Money { return b.Budget - b.Actual }
