package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

// rules adds the category and method names, which the stored rule has as ids.
func (c *call) rules(stored ...model.Recurring) ([]Rule, error) {
	cats, err := c.store.ListCategories()
	if err != nil {
		return nil, err
	}
	methods, err := c.store.ListPaymentMethods(true)
	if err != nil {
		return nil, err
	}
	catName, methodName := map[int64]string{}, map[int64]string{}
	for _, cat := range cats {
		catName[cat.ID] = cat.Name
	}
	for _, m := range methods {
		methodName[m.ID] = m.Name
	}
	return mapped(stored, func(r model.Recurring) Rule {
		return Rule{
			ID: r.ID, Type: r.Type, Amount: r.Amount,
			Category: catName[r.CategoryID], Method: methodName[deref(r.MethodID)],
			Title: r.Title, Note: r.Note, Frequency: r.Frequency,
			DayOfMonth: r.DayOfMonth, DayOfWeek: r.DayOfWeek, MonthOfYear: r.MonthOfYear,
			StartDate: r.StartDate, EndDate: deref(r.EndDate), LastRun: deref(r.LastMaterialized), Active: r.Active,
		}
	}), nil
}

func (c *call) rule(id int64) (Rule, error) {
	stored, err := c.store.GetRecurring(id)
	if err != nil {
		return Rule{}, err
	}
	rules, err := c.rules(stored)
	if err != nil {
		return Rule{}, err
	}
	return rules[0], nil
}

func ruleTarget(id int64) string { return fmt.Sprintf("rule:%d", id) }

type AddRule struct {
	Type      model.TxType    `json:"type"`
	Amount    string          `json:"amount"` // decimal text
	Category  string          `json:"category"`
	Title     string          `json:"title"`
	Note      string          `json:"note,omitempty"`
	Method    *string         `json:"method,omitempty"`    // default from config, "" for none
	Frequency model.Frequency `json:"frequency,omitempty"` // default monthly
	Day       int             `json:"day"`                 // 1-31, or 0 (Sunday) to 6 when weekly
	Month     *int            `json:"month,omitempty"`     // yearly only, default the start's month
	Start     string          `json:"start,omitempty"`     // default today
	End       string          `json:"end,omitempty"`
}

type AddedRule struct {
	Rule    Rule `json:"rule"`
	Created int  `json:"entries_created"` // occurrences already due
}

func addRule(c *call, in AddRule) (string, any, error) {
	if err := parseType(in.Type); err != nil {
		return "", nil, err
	}
	amt, err := ParseAmount(in.Amount)
	if err != nil {
		return "", nil, err
	}
	start, err := c.dateOrToday(in.Start)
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
	r := model.Recurring{
		Type: in.Type, Amount: amt, CategoryID: cat.ID, Title: in.Title, Note: in.Note,
		Frequency: in.Frequency, StartDate: start, Active: true,
	}
	if err := schedule(&r, in); err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(in.End) != "" {
		end, err := ParseDate(in.End)
		if err != nil {
			return "", nil, err
		}
		r.EndDate = &end
	}
	m, err := c.method(in.Method)
	if err != nil {
		return "", nil, err
	}
	r.MethodID = methodID(m)

	id, err := c.store.CreateRecurring(r)
	if err != nil {
		return "", nil, err
	}
	// Only this rule: creating one must not run the others as a side effect.
	n, err := c.store.MaterializeRule(id, c.today())
	if err != nil {
		return "", nil, err
	}
	rule, err := c.rule(id)
	if err != nil {
		return "", nil, err
	}
	out := AddedRule{rule, n}
	if err := c.record(ruleTarget(id), nil, out); err != nil {
		return "", nil, err
	}
	summary := fmt.Sprintf("created recurring rule #%d (%s %s)", id, r.Frequency, amt)
	if n > 0 {
		return fmt.Sprintf("%s; materialized %d due now", summary, n), out, nil
	}
	return summary + " — occurrences appear via `fin sync`", out, nil
}

func schedule(r *model.Recurring, in AddRule) error {
	if r.Frequency == "" {
		r.Frequency = model.Monthly
	}
	day := in.Day
	switch r.Frequency {
	case model.Weekly:
		if day < 0 || day > 6 {
			return Invalid("weekly day must be 0 (Sun)..6 (Sat)")
		}
		r.DayOfWeek = &day
	case model.Monthly, model.Yearly:
		if !validDay(day) {
			return Invalid("%s day must be 1..31", r.Frequency)
		}
		r.DayOfMonth = &day
	default:
		return Invalid("frequency must be monthly, weekly, or yearly")
	}
	if r.Frequency != model.Yearly {
		return nil
	}
	if in.Month != nil {
		if *in.Month < 1 || *in.Month > 12 {
			return Invalid("month must be 1..12")
		}
		r.MonthOfYear = in.Month
		return nil
	}
	start, err := time.Parse(dates.Layout, r.StartDate)
	if err != nil {
		return err
	}
	month := int(start.Month())
	r.MonthOfYear = &month
	return nil
}

func validDay(d int) bool { return d >= 1 && d <= 31 }

// All widens a listing to what is paused or inactive.
type All struct {
	All bool `json:"all,omitempty"`
}

func listRules(c *call, in All) (string, any, error) {
	stored, err := c.store.ListRecurring(in.All)
	if err != nil {
		return "", nil, err
	}
	rules, err := c.rules(stored...)
	if err != nil {
		return "", nil, err
	}
	return count(len(rules), "recurring rule"), rules, nil
}

type SetRuleActive struct {
	ID     int64 `json:"id"`
	Active bool  `json:"active"`
}

func setRuleActive(c *call, in SetRuleActive) (string, any, error) {
	before, err := c.rule(in.ID)
	if err != nil {
		return "", nil, err
	}
	if err := c.store.SetRecurringActive(in.ID, in.Active); err != nil {
		return "", nil, err
	}
	after := before
	after.Active = in.Active
	if err := c.record(ruleTarget(in.ID), before, after); err != nil {
		return "", nil, err
	}
	state := "paused"
	if in.Active {
		state = "resumed"
	}
	return fmt.Sprintf("%s recurring rule #%d", state, in.ID), after, nil
}

func deleteRule(c *call, in ByID) (string, any, error) {
	before, err := c.rule(in.ID)
	if err != nil {
		return "", nil, err
	}
	if err := c.store.DeleteRecurring(in.ID); err != nil {
		return "", nil, err
	}
	if err := c.record(ruleTarget(in.ID), before, nil); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("deleted recurring rule #%d", in.ID), before, nil
}

type Ran struct {
	Created int `json:"entries_created"`
}

func runRules(c *call, _ None) (string, any, error) {
	stored, err := c.store.ListRecurring(false)
	if err != nil {
		return "", nil, err
	}
	rules, err := c.rules(stored...)
	if err != nil {
		return "", nil, err
	}
	total := 0
	for _, before := range rules {
		n, err := c.store.MaterializeRule(before.ID, c.today())
		if err != nil {
			return "", nil, err
		}
		if n == 0 {
			continue
		}
		total += n
		after := before
		after.LastRun = c.today()
		if err := c.record(ruleTarget(before.ID), before, AddedRule{after, n}); err != nil {
			return "", nil, err
		}
	}
	if total == 0 {
		return "up to date — nothing due", Ran{}, nil
	}
	return fmt.Sprintf("materialized %d transaction(s)", total), Ran{total}, nil
}

type Due struct {
	Count int `json:"count"`
}

func countDue(c *call, _ None) (string, any, error) {
	n, err := c.store.CountDue(c.today())
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%d recurring transaction(s) due", n), Due{n}, nil
}
