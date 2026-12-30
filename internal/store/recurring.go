package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/recurring"
)

func (s *Store) CreateRecurring(r model.Recurring) (int64, error) {
	res, err := s.q().Exec(
		`INSERT INTO recurring(type, amount, category_id, method_id, title, note, frequency,
		   day_of_month, day_of_week, month_of_year, start_date, end_date, active, last_materialized, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		string(r.Type), int64(r.Amount), r.CategoryID, nullInt64(r.MethodID), r.Title, nullStr(&r.Note),
		string(r.Frequency), nullInt(r.DayOfMonth), nullInt(r.DayOfWeek), nullInt(r.MonthOfYear),
		r.StartDate, nullStr(r.EndDate), boolToInt(r.Active), nullStr(r.LastMaterialized), time.Now().Unix())
	if err != nil {
		return 0, fmt.Errorf("creating recurring rule: %w", err)
	}
	return res.LastInsertId()
}

func scanRecurring(row interface{ Scan(...any) error }) (model.Recurring, error) {
	var r model.Recurring
	var typ, freq string
	var amount int64
	var methodID, dom, dow, moy sql.NullInt64
	var note, endDate, lastMat sql.NullString
	var active int
	if err := row.Scan(&r.ID, &typ, &amount, &r.CategoryID, &methodID, &r.Title, &note, &freq,
		&dom, &dow, &moy, &r.StartDate, &endDate, &active, &lastMat, &r.CreatedAt); err != nil {
		return r, err
	}
	r.Type = model.TxType(typ)
	r.Amount = money.Money(amount)
	r.MethodID = ptrInt64(methodID)
	r.Frequency = model.Frequency(freq)
	r.DayOfMonth = intPtr(dom)
	r.DayOfWeek = intPtr(dow)
	r.MonthOfYear = intPtr(moy)
	r.Active = active != 0
	if note.Valid {
		r.Note = note.String
	}
	r.EndDate = ptrStr(endDate)
	r.LastMaterialized = ptrStr(lastMat)
	return r, nil
}

const recurringSelect = `SELECT id, type, amount, category_id, method_id, title, note, frequency,
	day_of_month, day_of_week, month_of_year, start_date, end_date, active, last_materialized, created_at
	FROM recurring`

func (s *Store) ListRecurring(includeInactive bool) ([]model.Recurring, error) {
	q := recurringSelect
	if !includeInactive {
		q += " WHERE active = 1"
	}
	q += " ORDER BY id"
	rows, err := s.q().Query(q)
	if err != nil {
		return nil, fmt.Errorf("listing recurring rules: %w", err)
	}
	defer rows.Close()
	var out []model.Recurring
	for rows.Next() {
		r, err := scanRecurring(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRecurring(id int64) (model.Recurring, error) {
	row := s.q().QueryRow(recurringSelect+" WHERE id = ?", id)
	r, err := scanRecurring(row)
	if errors.Is(err, sql.ErrNoRows) {
		return r, fmt.Errorf("recurring rule #%d: %w", id, ErrNotFound)
	}
	return r, err
}

func (s *Store) SetRecurringActive(id int64, active bool) error {
	res, err := s.q().Exec(`UPDATE recurring SET active = ? WHERE id = ?`, boolToInt(active), id)
	if err != nil {
		return fmt.Errorf("updating recurring rule: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("recurring rule #%d: %w", id, ErrNotFound)
	}
	return nil
}

// DeleteRecurring removes a rule and keeps the transactions it generated, which
// are detached from it first because they reference the rule.
func (s *Store) DeleteRecurring(id int64) error {
	return s.InTx(func(s *Store) error { return s.deleteRecurring(id) })
}

func (s *Store) deleteRecurring(id int64) error {
	if _, err := s.q().Exec(`UPDATE transactions SET recurring_id = NULL WHERE recurring_id = ?`, id); err != nil {
		return fmt.Errorf("detaching transactions from recurring rule: %w", err)
	}
	res, err := s.q().Exec(`DELETE FROM recurring WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting recurring rule: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("recurring rule #%d: %w", id, ErrNotFound)
	}
	return nil
}

// windowStart returns the first date to consider for a rule: the day after the
// last materialized date, or the rule's start date on first run.
func windowStart(r model.Recurring) (string, error) {
	if r.LastMaterialized != nil {
		return dates.AddDays(*r.LastMaterialized, 1)
	}
	return r.StartDate, nil
}

// Materialize generates every due transaction for active rules up to and
// including today, then advances each rule's watermark. The UNIQUE constraint
// on (recurring_id, occurrence_date) makes this idempotent: running twice never
// double-inserts. Returns the number of transactions actually inserted.
func (s *Store) Materialize(today string) (int, error) {
	rules, err := s.ListRecurring(false)
	if err != nil {
		return 0, err
	}
	inserted := 0
	for _, r := range rules {
		n, err := s.materializeRule(r, today)
		inserted += n
		if err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

// MaterializeRule materializes due occurrences for a single active rule. Used
// right after creating a rule so only that rule's due rows appear, not others'.
func (s *Store) MaterializeRule(id int64, today string) (int, error) {
	r, err := s.GetRecurring(id)
	if err != nil {
		return 0, err
	}
	if !r.Active {
		return 0, nil
	}
	return s.materializeRule(r, today)
}

func (s *Store) materializeRule(r model.Recurring, today string) (int, error) {
	from, err := windowStart(r)
	if err != nil {
		return 0, err
	}
	occs, err := recurring.Occurrences(r, from, today)
	if err != nil {
		return 0, err
	}
	inserted := 0
	for _, occ := range occs {
		res, err := s.q().Exec(
			`INSERT INTO transactions(type, amount, category_id, method_id, title, note, date, recurring_id, occurrence_date, created_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(recurring_id, occurrence_date) DO NOTHING`,
			string(r.Type), int64(r.Amount), r.CategoryID, nullInt64(r.MethodID), r.Title, nullStr(&r.Note),
			occ, r.ID, occ, time.Now().Unix())
		if err != nil {
			return inserted, fmt.Errorf("materializing rule #%d on %s: %w", r.ID, occ, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			inserted++
		}
	}
	if _, err := s.q().Exec(`UPDATE recurring SET last_materialized = ? WHERE id = ?`, today, r.ID); err != nil {
		return inserted, fmt.Errorf("advancing watermark for rule #%d: %w", r.ID, err)
	}
	return inserted, nil
}

// CountDue reports how many transactions would be materialized as of today,
// without writing anything. Used for the launch-time hint.
func (s *Store) CountDue(today string) (int, error) {
	rules, err := s.ListRecurring(false)
	if err != nil {
		return 0, err
	}
	due := 0
	for _, r := range rules {
		from, err := windowStart(r)
		if err != nil {
			return 0, err
		}
		occs, err := recurring.Occurrences(r, from, today)
		if err != nil {
			return 0, err
		}
		due += len(occs)
	}
	return due, nil
}
