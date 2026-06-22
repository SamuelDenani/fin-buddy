# Phase 1 — Config + Budget Alert Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `budgetAlertThreshold` config and warn (honestly) on stderr when a one-off expense pushes its category past that percent of the monthly budget.

**Architecture:** Two new config keys with an accessor + a `set` validator; one new single-category store query (`CategoryBudgetActual`); a new pure `internal/insights` package owning the alert's tone copy (`BudgetAlert`); a wiring helper in `cli/add.go createOneOff` that fires only for expenses.

**Tech Stack:** Go, Cobra, `modernc.org/sqlite` (pure-Go), Charm Huh (existing). Tests use the in-package `newTestStore(t)` helper (temp SQLite via `OpenAt`).

## Global Constraints

- Integer cents everywhere (`money.Money` = `int64`). No float touches money.
- Errors wrapped with context (`fmt.Errorf("...: %w", err)`).
- No comments unless they explain a non-obvious WHY.
- Standard Go layout; run `gofmt` before each commit.
- AI default model string is exactly `claude-haiku-4-5` (config default for `ai.model`, used by a later phase).
- `budgetAlertThreshold` is an integer percent; `0` disables; valid range `0..1000`; default `80`.
- Tone is honest, not flattering — blunt when over, factual when approaching. No emoji, no cheer.

---

### Task 1: Config keys, accessors, and `set` validation

**Files:**
- Modify: `internal/config/config.go` (imports block lines 3-8; const block lines 12-18; `defaults` map lines 20-26; add accessors + `ValidateValue`)
- Modify: `internal/cli/config.go:51-67` (`configSetCmd` — call the validator)
- Test: `internal/config/config_test.go` (create)

**Interfaces:**
- Consumes: `store.OpenAt(path) (*store.Store, error)`, `config.Load(*store.Store) (*Config, error)`, `(*Config).Set(key, value string) error`.
- Produces:
  - `config.KeyBudgetAlertThreshold = "budgetAlertThreshold"`, `config.KeyAIModel = "ai.model"`
  - `(*config.Config).BudgetAlertThreshold() int` — parses the stored value; returns `80` on parse error (so a corrupt value never disables silently); returns the stored int otherwise (including `0`).
  - `(*config.Config).AIModel() string` — stored value, or `"claude-haiku-4-5"` when empty.
  - `config.ValidateValue(key, value string) error` — `nil` for keys without rules; range error for `budgetAlertThreshold`.

- [ ] **Step 1: Write the failing test**

Create `internal/config/config_test.go`:

```go
package config

import (
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func loadTestConfig(t *testing.T) *Config {
	t.Helper()
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	cfg, err := Load(st)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestNewConfigKeyDefaults(t *testing.T) {
	c := loadTestConfig(t)
	if got := c.BudgetAlertThreshold(); got != 80 {
		t.Errorf("BudgetAlertThreshold default = %d, want 80", got)
	}
	if got := c.AIModel(); got != "claude-haiku-4-5" {
		t.Errorf("AIModel default = %q, want claude-haiku-4-5", got)
	}
}

func TestBudgetAlertThresholdReadsStoredValue(t *testing.T) {
	c := loadTestConfig(t)
	if err := c.Set(KeyBudgetAlertThreshold, "0"); err != nil {
		t.Fatal(err)
	}
	if got := c.BudgetAlertThreshold(); got != 0 {
		t.Errorf("after set 0, BudgetAlertThreshold = %d, want 0", got)
	}
	if err := c.Set(KeyBudgetAlertThreshold, "garbage"); err != nil {
		t.Fatal(err)
	}
	if got := c.BudgetAlertThreshold(); got != 80 {
		t.Errorf("garbage value should fall back to 80, got %d", got)
	}
}

func TestValidateValue(t *testing.T) {
	for _, tc := range []struct {
		val     string
		wantErr bool
	}{
		{"0", false}, {"80", false}, {"1000", false},
		{"-1", true}, {"1001", true}, {"abc", true},
	} {
		err := ValidateValue(KeyBudgetAlertThreshold, tc.val)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateValue(threshold, %q) err=%v, wantErr=%v", tc.val, err, tc.wantErr)
		}
	}
	if err := ValidateValue(KeyCurrency, "anything"); err != nil {
		t.Errorf("ValidateValue on unconstrained key should be nil, got %v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/config/...`
Expected: FAIL — undefined `KeyBudgetAlertThreshold`, `BudgetAlertThreshold`, `AIModel`, `ValidateValue`.

- [ ] **Step 3: Add the keys, defaults, accessors, and validator**

In `internal/config/config.go`, update the import block to add `strconv` and `strings`:

```go
import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/SamuelDenani/fin-buddy/internal/store"
)
```

Add to the const block (after `KeyAIEnabled`):

```go
	KeyBudgetAlertThreshold = "budgetAlertThreshold"
	KeyAIModel              = "ai.model"
```

Add to the `defaults` map (after `KeyAIEnabled: "false",`):

```go
	KeyBudgetAlertThreshold: "80",
	KeyAIModel:              "claude-haiku-4-5",
```

Append these functions to the file:

```go
// BudgetAlertThreshold is the percent-of-budget at which a new expense triggers
// an alert. 0 disables. A corrupt stored value falls back to 80 rather than
// silently disabling alerts.
func (c *Config) BudgetAlertThreshold() int {
	n, err := strconv.Atoi(strings.TrimSpace(c.values[KeyBudgetAlertThreshold]))
	if err != nil {
		return 80
	}
	return n
}

// AIModel returns the configured Anthropic model id, defaulting to Haiku.
func (c *Config) AIModel() string {
	if v := strings.TrimSpace(c.values[KeyAIModel]); v != "" {
		return v
	}
	return "claude-haiku-4-5"
}

// ValidateValue checks a value before it is written for keys that carry rules.
// Keys without rules return nil.
func ValidateValue(key, value string) error {
	switch key {
	case KeyBudgetAlertThreshold:
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 || n > 1000 {
			return fmt.Errorf("budgetAlertThreshold must be an integer 0..1000 (0 disables)")
		}
	}
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/config/...`
Expected: PASS.

- [ ] **Step 5: Wire validation into `config set`**

In `internal/cli/config.go`, inside `configSetCmd`'s `RunE`, after the `IsKnownKey` check and before `app.Cfg.Set(...)`, add the validation call. The block becomes:

```go
			if !config.IsKnownKey(args[0]) {
				return fmt.Errorf("unknown config key %q (known: %s)", args[0], strings.Join(config.KnownKeys(), ", "))
			}
			if err := config.ValidateValue(args[0], args[1]); err != nil {
				return err
			}
			if err := app.Cfg.Set(args[0], args[1]); err != nil {
				return err
			}
```

- [ ] **Step 6: Verify build and full suite**

Run: `gofmt -w internal/config/config.go internal/cli/config.go internal/config/config_test.go && go build ./... && go test ./...`
Expected: build OK, all tests PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go internal/cli/config.go
git commit -m "feat(config): add budgetAlertThreshold and ai.model keys with validation"
```

---

### Task 2: `store.CategoryBudgetActual`

**Files:**
- Modify: `internal/store/budgets.go` (imports + new method)
- Test: `internal/store/budgets_test.go` (create)

**Interfaces:**
- Consumes: existing schema (`budgets`, `transactions`), `money.Money`.
- Produces: `(*store.Store).CategoryBudgetActual(categoryID int64, month string) (budget, actual money.Money, ok bool, err error)` — `ok=false` (and zero values) when no budget row exists for that category/month; `actual` sums expense transactions in that month for the category.

- [ ] **Step 1: Write the failing test**

Create `internal/store/budgets_test.go`:

```go
package store

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestCategoryBudgetActual(t *testing.T) {
	s := newTestStore(t)
	food, _ := s.CreateCategory(model.Category{Name: "Food"})

	mk := func(amt int64, date string) {
		if _, err := s.CreateTransaction(model.Transaction{
			Type: model.Expense, Amount: money.Money(amt), CategoryID: food, Title: "x", Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk(20000, "2026-06-02")
	mk(8000, "2026-06-10")
	mk(9999, "2026-05-20") // other month, excluded

	if err := s.SetBudget(food, money.Money(25000), "2026-06"); err != nil {
		t.Fatal(err)
	}

	budget, actual, ok, err := s.CategoryBudgetActual(food, "2026-06")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || budget != 25000 || actual != 28000 {
		t.Errorf("got budget=%s actual=%s ok=%v, want R$250,00 / R$280,00 / true", budget, actual, ok)
	}

	_, _, ok, err = s.CategoryBudgetActual(food, "2026-07")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("expected ok=false for month with no budget")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/store/ -run TestCategoryBudgetActual`
Expected: FAIL — `CategoryBudgetActual` undefined.

- [ ] **Step 3: Implement the method**

In `internal/store/budgets.go`, update the import block to:

```go
import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)
```

Append:

```go
// CategoryBudgetActual returns the budget and actual expense spend for one
// category in a month (YYYY-MM). ok is false when no budget is set.
func (s *Store) CategoryBudgetActual(categoryID int64, month string) (budget, actual money.Money, ok bool, err error) {
	var b, a int64
	row := s.DB.QueryRow(
		`SELECT b.amount,
		   COALESCE((SELECT SUM(t.amount) FROM transactions t
		             WHERE t.category_id = b.category_id AND t.type = 'expense'
		               AND t.date LIKE ? || '-%'), 0)
		 FROM budgets b WHERE b.category_id = ? AND b.month = ?`,
		month, categoryID, month)
	switch err = row.Scan(&b, &a); {
	case errors.Is(err, sql.ErrNoRows):
		return 0, 0, false, nil
	case err != nil:
		return 0, 0, false, fmt.Errorf("category budget actual: %w", err)
	}
	return money.Money(b), money.Money(a), true, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/store/ -run TestCategoryBudgetActual`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
gofmt -w internal/store/budgets.go internal/store/budgets_test.go
git add internal/store/budgets.go internal/store/budgets_test.go
git commit -m "feat(store): add CategoryBudgetActual single-category lookup"
```

---

### Task 3: `internal/insights` package — `BudgetAlert`

**Files:**
- Create: `internal/insights/insights.go`
- Test: `internal/insights/insights_test.go`

**Interfaces:**
- Consumes: `money.Money`.
- Produces: `insights.BudgetAlert(category, month string, budget, actual money.Money, thresholdPct int) *string` — returns `nil` when `thresholdPct <= 0`, `budget <= 0`, or `actual` is below the threshold percent; otherwise a formatted, honest line. `month` is `YYYY-MM`, rendered as the English month name.

- [ ] **Step 1: Write the failing test**

Create `internal/insights/insights_test.go`:

```go
package insights

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestBudgetAlert(t *testing.T) {
	// budget R$100,00
	const budget = money.Money(10000)

	if got := BudgetAlert("Food", "2026-06", budget, 5000, 80); got != nil {
		t.Errorf("below threshold should be nil, got %q", *got)
	}
	if got := BudgetAlert("Food", "2026-06", 0, 5000, 80); got != nil {
		t.Errorf("zero budget should be nil, got %q", *got)
	}
	if got := BudgetAlert("Food", "2026-06", budget, 9999, 0); got != nil {
		t.Errorf("zero threshold disables, got %q", *got)
	}

	approaching := BudgetAlert("Food", "2026-06", budget, 8400, 80)
	if approaching == nil {
		t.Fatal("expected an approaching alert")
	}
	if want := "You've used 84% of the Food budget for June — R$ 16,00 left"; *approaching != want {
		t.Errorf("approaching = %q, want %q", *approaching, want)
	}

	over := BudgetAlert("Food", "2026-06", budget, 11800, 80)
	if over == nil {
		t.Fatal("expected an over alert")
	}
	if want := "Over the Food budget for June — 118% used, R$ 18,00 past"; *over != want {
		t.Errorf("over = %q, want %q", *over, want)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/insights/...`
Expected: FAIL — package/symbol `BudgetAlert` not found.

- [ ] **Step 3: Implement the package**

Create `internal/insights/insights.go`:

```go
package insights

import (
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// BudgetAlert returns an honest alert line when actual spend has reached
// thresholdPct of budget for a category in a month, or nil otherwise. A
// non-positive budget or threshold disables the alert.
func BudgetAlert(category, month string, budget, actual money.Money, thresholdPct int) *string {
	if thresholdPct <= 0 || budget <= 0 {
		return nil
	}
	pct := int(int64(actual) * 100 / int64(budget))
	if pct < thresholdPct {
		return nil
	}
	m := monthName(month)
	var s string
	if actual <= budget {
		s = fmt.Sprintf("You've used %d%% of the %s budget for %s — %s left",
			pct, category, m, (budget - actual).String())
	} else {
		s = fmt.Sprintf("Over the %s budget for %s — %d%% used, %s past",
			category, m, pct, (actual - budget).String())
	}
	return &s
}

func monthName(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("January")
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/insights/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
gofmt -w internal/insights/insights.go internal/insights/insights_test.go
git add internal/insights/insights.go internal/insights/insights_test.go
git commit -m "feat(insights): add BudgetAlert with honest approaching/over copy"
```

---

### Task 4: Fire the alert on one-off expense creation

**Files:**
- Modify: `internal/cli/add.go` (imports; `createOneOff` at lines 282-304)

**Interfaces:**
- Consumes: `config.(*Config).BudgetAlertThreshold()`, `store.(*Store).CategoryBudgetActual(...)`, `insights.BudgetAlert(...)`. Uses the existing `app` global (`app.Cfg`, `app.Store`).
- Produces: no exported API; an internal `maybeBudgetAlert(category string, categoryID int64, date string)` helper and a call to it from `createOneOff` for expenses only.

This task is glue over already-unit-tested pieces (Tasks 1-3) and the `app` global, so it is verified by build + a manual integration smoke rather than a new unit test.

- [ ] **Step 1: Add imports**

In `internal/cli/add.go`, the import block currently is:

```go
import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
)
```

Change it to add `os` and the `insights` package:

```go
import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/config"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/money"
	"github.com/SamuelDenani/fin-buddy/internal/tui"
)
```

(`config` is imported because the helper reads `app.Cfg.BudgetAlertThreshold()`; if `add.go` already imports `config` indirectly it is not — add it only if `go build` reports it missing. It is not currently imported, so include it.)

- [ ] **Step 2: Call the alert from `createOneOff`**

In `createOneOff`, the tail currently is:

```go
	use := "expense"
	if txType == model.Income {
		use = "income"
	}
	fmt.Printf("added %s #%d: %s — %s [%s]\n", use, id, amt.String(), e.Title, e.Category)
	return nil
}
```

Insert the alert call before `return nil` (it only fires for expenses):

```go
	use := "expense"
	if txType == model.Income {
		use = "income"
	}
	fmt.Printf("added %s #%d: %s — %s [%s]\n", use, id, amt.String(), e.Title, e.Category)
	if txType == model.Expense {
		maybeBudgetAlert(e.Category, categoryID, e.Date)
	}
	return nil
}
```

- [ ] **Step 3: Add the helper**

Append to `internal/cli/add.go`:

```go
// maybeBudgetAlert prints an honest stderr warning when this expense leaves its
// category at or past the configured budget threshold for the month.
func maybeBudgetAlert(category string, categoryID int64, date string) {
	th := app.Cfg.BudgetAlertThreshold()
	if th <= 0 || len(date) < 7 {
		return
	}
	month := date[:7]
	budget, actual, ok, err := app.Store.CategoryBudgetActual(categoryID, month)
	if err != nil || !ok {
		return
	}
	if msg := insights.BudgetAlert(category, month, budget, actual, th); msg != nil {
		fmt.Fprintln(os.Stderr, "• "+*msg)
	}
}
```

The `config` import is unused if no symbol references it — `maybeBudgetAlert` calls `app.Cfg.BudgetAlertThreshold()`, which does not name the `config` package directly. Remove the `config` import added in Step 1 if `go build` reports it unused.

- [ ] **Step 4: Verify build and full suite**

Run: `gofmt -w internal/cli/add.go && go build ./... && go test ./...`
Expected: build OK (fix the `config` import per Step 3's note if the compiler flags it), all tests PASS.

- [ ] **Step 5: Manual integration smoke**

Run against a throwaway DB so your real data is untouched:

```bash
export XDG_DATA_HOME="$(mktemp -d)"
go run ./cmd/fin category add --name Food --kind expense
go run ./cmd/fin budget set --category Food --amount 100 --month "$(date +%Y-%m)"
go run ./cmd/fin add expense --amount 90 --category Food --title Groceries
```

Expected: the last command prints the normal `added expense #...` line on stdout, and an alert on stderr:
`• You've used 90% of the Food budget for <Month> — R$ 10,00 left`

Then push it over:

```bash
go run ./cmd/fin add expense --amount 30 --category Food --title Takeout
```

Expected stderr: `• Over the Food budget for <Month> — 120% used, R$ 20,00 past`

Confirm disabling works:

```bash
go run ./cmd/fin config set budgetAlertThreshold 0
go run ./cmd/fin add expense --amount 10 --category Food --title Snack
```

Expected: no alert line on stderr. Then clean up: `rm -rf "$XDG_DATA_HOME"; unset XDG_DATA_HOME`.

- [ ] **Step 6: Commit**

```bash
git add internal/cli/add.go
git commit -m "feat(cli): warn on stderr when an expense passes its budget threshold"
```

---

## Self-Review

- **Spec coverage:** Config keys (`budgetAlertThreshold`, `ai.model`) + validation → Task 1. `CategoryBudgetActual` → Task 2. `insights.BudgetAlert` + tone → Task 3. One-off expense hook, stderr, fire-every-time, expense-only → Task 4. AI/TUI/insights-Compute are later phases, intentionally absent.
- **Placeholders:** none — every step has full code or exact commands.
- **Type consistency:** `BudgetAlert(category, month string, budget, actual money.Money, thresholdPct int) *string` and `CategoryBudgetActual(...) (budget, actual money.Money, ok bool, err error)` are used identically in their defining task and in the Task 4 caller. Config key constant names match across Tasks 1 and 4.

## Notes for later phases (not part of this plan)

- Phase 2 adds `insights.MonthData` + `insights.Compute(MonthData) []Insight` and `store.DailyActivity`; the `insights` package created here will grow.
- Phases 3 (TUI) and 4 (AI) get their own plans once Phase 2's interfaces are concrete.
