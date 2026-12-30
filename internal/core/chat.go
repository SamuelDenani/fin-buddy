package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

// What sets the chat apart from the owner: it records, takes back what it
// recorded and reads the month's totals. It never sees another entry, nor
// learns that one exists.

// takeBack lets the owner delete anything and the chat only what nobody but
// the chat has touched.
func (c *call) takeBack(target string) error {
	if c.actor != Chat {
		return nil
	}
	events, err := c.store.ListEvents()
	if err != nil {
		return err
	}
	mine := false
	for _, e := range events {
		if e.Target != target {
			continue
		}
		if e.Actor != string(Chat) {
			mine = false
			break
		}
		mine = true
	}
	if !mine {
		return refused("%s was not recorded from this chat, or was changed since; only the owner can delete it", strings.Replace(target, ":", " #", 1))
	}
	return nil
}

const repeatWindow = 2 * time.Minute

// looksRepeated refuses an entry equal to one the chat has just recorded: a
// model that did not see its answer tries again. The person can insist.
func (c *call) looksRepeated(in AddEntry, amt money.Money) error {
	if c.actor != Chat || in.Repeat {
		return nil
	}
	events, err := c.store.ListEvents()
	if err != nil {
		return err
	}
	for i := len(events) - 1; i >= 0 && events[i].At >= c.now.Add(-repeatWindow).Unix(); i-- {
		if events[i].Actor != string(Chat) || events[i].Tool != c.tool {
			continue
		}
		var made struct {
			ID     int64       `json:"id"`
			Title  string      `json:"title"`
			Amount money.Money `json:"amount_cents"`
			Total  money.Money `json:"total_cents"`
		}
		if err := json.Unmarshal([]byte(events[i].After), &made); err != nil {
			return fmt.Errorf("reading event %d: %w", events[i].ID, err)
		}
		if !strings.EqualFold(made.Title, in.Title) || made.Amount+made.Total != amt {
			continue
		}
		if there, err := c.stillThere(events[i].Target, made.ID); err != nil {
			return err
		} else if there {
			return refused("this looks like a repeat of %s, recorded moments ago; ask the person, and set repeat to true if they do want another", strings.Replace(events[i].Target, ":", " #", 1))
		}
	}
	return nil
}

func (c *call) stillThere(target string, id int64) (bool, error) {
	var err error
	if target == installmentTarget(id) {
		_, err = c.store.GetInstallment(id)
	} else {
		_, err = c.store.GetTransaction(id)
	}
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// MonthSummary is the month in totals only, with nothing per category or entry.
type MonthSummary struct {
	Month   string      `json:"month"`
	Income  money.Money `json:"income_cents"`
	Expense money.Money `json:"expense_cents"`
	Budget  money.Money `json:"budget_cents"` // of every category that has one
	Left    money.Money `json:"budget_left_cents"`
}

func monthSummary(c *call, in OfMonth) (string, any, error) {
	month, err := c.monthOrCurrent(in.Month)
	if err != nil {
		return "", nil, err
	}
	s := MonthSummary{Month: month}
	if s.Income, s.Expense, err = c.store.Cashflow(month+"-01", month+"-31"); err != nil {
		return "", nil, err
	}
	budgets, err := c.budgets(month)
	if err != nil {
		return "", nil, err
	}
	for _, b := range budgets {
		s.Budget += b.Budget
		s.Left += b.Remaining()
	}
	text := fmt.Sprintf("%s: income %s, expenses %s", month, s.Income, s.Expense)
	if len(budgets) > 0 {
		text += fmt.Sprintf(", %s left of a %s budget", s.Left, s.Budget)
	}
	return text, s, nil
}

// noSuchCategory tells the chat which categories exist, since it cannot create
// one and would otherwise guess again.
func (c *call) noSuchCategory(err error, t model.TxType) error {
	if c.actor != Chat || !errors.Is(err, store.ErrNotFound) {
		return err
	}
	all, listErr := c.store.ListCategories()
	if listErr != nil {
		return listErr
	}
	var names []string
	for _, s := range all {
		if cat := categoryOf(s); cat.Accepts(t) {
			names = append(names, cat.Name)
		}
	}
	return &Error{NotFound, fmt.Sprintf("%s; use one of: %s", err, strings.Join(names, ", "))}
}
