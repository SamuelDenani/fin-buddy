# Phase 3 — fin audit TUI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement the `fin audit` Bubble Tea TUI (5 tabs: Heatmap, Transactions, Categories, Budgets, Insights), the `BuildMonthData` assembler that feeds it, and the `cli/audit.go` command that wires everything together.

**Architecture:** Standard Elm architecture (`Model`/`Update`/`View`) in `internal/tui/audit`; all five tabs share a single current-month string in the model, making month navigation (`←/→`) update every tab atomically. The assembler (`BuildMonthData`) lives in the `tui/audit` package — it is the only layer that knows both `store` and `insights`, keeping `store` as a primitives layer and `insights` pure. The AI panel is placeholder/hint-only in Phase 3 (no `internal/ai` import); the `AIFetch` callback type allows Phase 4 to inject the real fetcher without changing the TUI API.

**Tech Stack:** Go, Charm Bubble Tea + Bubbles + Lip Gloss, Cobra, modernc.org/sqlite.

## Global Constraints

- Integer cents everywhere; no float touches money.
- Errors wrapped with `%w`.
- No comments unless a non-obvious WHY.
- `gofmt`-clean; standard Go layout; follow existing patterns (`newTestStore(t)` for store tests; table-driven tests; `money.Money.String()` only at display).
- Honest, not-flattering tone in every user-facing string; no emoji.
- Read-only viewer — no writes.
- Non-TTY: error instead of launching a form.
- `insights` package stays pure (no `store` import); `tui/audit` is the only package that imports both.
- Phase 2's `insights.Compute`, `insights.MonthData`, `store.DailyActivity`, `store.CommittedExpense`, `store.CategoryTotals`, `store.Cashflow`, `store.BudgetVsActual`, `store.ListTransactions` are already built dependencies — consume them exactly as signed.

---

## Task 1: Promote bubbletea/bubbles/lipgloss to direct deps + skeleton package that builds

**Files:**
- Modify: `go.mod`
- Create: `internal/tui/audit/audit.go` (package skeleton — exported types + stub implementations)
- Create: `internal/tui/audit/model.go` (Model struct)
- Create: `internal/tui/audit/keymap.go` (KeyMap)

**Interfaces:**
- Produces (contract-exact):
  ```go
  // internal/tui/audit/audit.go
  package audit

  import (
      tea "github.com/charmbracelet/bubbletea"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  type AIFetch func(md insights.MonthData, ins []insights.Insight) (string, error)

  type Options struct {
      AIEnabled bool
      AIFetch   AIFetch
  }

  func New(st *store.Store, month, today string, opts Options) Model

  func (m Model) Init() tea.Cmd
  func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd)
  func (m Model) View() string
  ```

**Steps:**

- [ ] Run the promote command (bubbletea and bubbles are already indirect; lipgloss too — move all three to the `require` direct block):
  ```
  cd /home/samuel/code/fin-buddy
  go get github.com/charmbracelet/bubbletea@v1.3.6
  go get github.com/charmbracelet/bubbles@v0.21.1-0.20250623103423-23b8fd6302d7
  go get github.com/charmbracelet/lipgloss@v1.1.0
  go mod tidy
  ```
  Expected: versions match go.mod indirect pins; no new downloads needed; `go.mod` moves them from `// indirect` to direct.

- [ ] Create `internal/tui/audit/model.go`:
  ```go
  package audit

  import (
      "github.com/charmbracelet/bubbles/table"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  type tab int

  const (
      tabHeatmap tab = iota
      tabTransactions
      tabCategories
      tabBudgets
      tabInsights
      tabCount
  )

  type heatmapMetric int

  const (
      metricCount heatmapMetric = iota
      metricSpend
  )

  // focusedDay holds the date string currently highlighted on the heatmap.
  type focusedDay struct {
      date    string // YYYY-MM-DD; "" = none
      inMonth bool   // whether date is in the current month
  }

  // aiState tracks async AI fetch status.
  type aiState int

  const (
      aiIdle aiState = iota
      aiFetching
      aiDone
      aiError
  )

  // Model is the Bubble Tea model for fin audit. All fields are unexported;
  // callers interact through Init/Update/View only.
  type Model struct {
      st      *store.Store
      month   string // YYYY-MM; the shared current-month state
      today   string // YYYY-MM-DD
      opts    Options

      activeTab    tab
      heatMetric   heatmapMetric
      focusDay     focusedDay
      txDayFilter  string // YYYY-MM-DD; non-empty when Transactions was entered from heatmap
      showHelp     bool

      // Loaded data (nil = not yet loaded for this month).
      data    *insights.MonthData
      dataErr error

      // Tab-specific render state.
      txTable     table.Model
      budgetTable table.Model

      // Insights tab.
      computed []insights.Insight
      aiStatus  aiState
      aiResult  map[string]string // keyed by month
      aiErr     string
      width     int
      height    int
  }
  ```

- [ ] Create `internal/tui/audit/keymap.go`:
  ```go
  package audit

  import "github.com/charmbracelet/bubbles/key"

  type KeyMap struct {
      Tab      key.Binding
      ShiftTab key.Binding
      Tab1     key.Binding
      Tab2     key.Binding
      Tab3     key.Binding
      Tab4     key.Binding
      Tab5     key.Binding
      Left     key.Binding
      Right    key.Binding
      ToggleMetric key.Binding
      Enter    key.Binding
      AIFetch  key.Binding
      Help     key.Binding
      Quit     key.Binding
  }

  var defaultKeyMap = KeyMap{
      Tab:      key.NewBinding(key.WithKeys("tab"),       key.WithHelp("tab", "next tab")),
      ShiftTab: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev tab")),
      Tab1:     key.NewBinding(key.WithKeys("1"),         key.WithHelp("1", "heatmap")),
      Tab2:     key.NewBinding(key.WithKeys("2"),         key.WithHelp("2", "transactions")),
      Tab3:     key.NewBinding(key.WithKeys("3"),         key.WithHelp("3", "categories")),
      Tab4:     key.NewBinding(key.WithKeys("4"),         key.WithHelp("4", "budgets")),
      Tab5:     key.NewBinding(key.WithKeys("5"),         key.WithHelp("5", "insights")),
      Left:     key.NewBinding(key.WithKeys("left"),      key.WithHelp("←", "prev month")),
      Right:    key.NewBinding(key.WithKeys("right"),     key.WithHelp("→", "next month")),
      ToggleMetric: key.NewBinding(key.WithKeys("t"),    key.WithHelp("t", "toggle count/spend")),
      Enter:    key.NewBinding(key.WithKeys("enter"),     key.WithHelp("enter", "drill into day")),
      AIFetch:  key.NewBinding(key.WithKeys("a"),         key.WithHelp("a", "fetch AI take")),
      Help:     key.NewBinding(key.WithKeys("?"),         key.WithHelp("?", "help")),
      Quit:     key.NewBinding(key.WithKeys("q", "esc"), key.WithHelp("q", "quit")),
  }
  ```

- [ ] Create `internal/tui/audit/audit.go` with stub implementations that compile:
  ```go
  package audit

  import (
      tea "github.com/charmbracelet/bubbletea"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  // AIFetch fetches an AI narrative for the given month data + computed insights.
  // nil => AI disabled in the UI.
  type AIFetch func(md insights.MonthData, ins []insights.Insight) (string, error)

  // Options configures optional capabilities injected by the CLI layer.
  type Options struct {
      AIEnabled bool
      AIFetch   AIFetch
  }

  // New constructs the audit model for a given month.
  func New(st *store.Store, month, today string, opts Options) Model {
      return Model{
          st:      st,
          month:   month,
          today:   today,
          opts:    opts,
          aiResult: make(map[string]string),
      }
  }

  func (m Model) Init() tea.Cmd {
      return loadDataCmd(m.st, m.month, m.today)
  }

  func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
      return m, nil // filled in Task 4
  }

  func (m Model) View() string {
      return "" // filled in Task 5–8
  }
  ```

- [ ] Verify the skeleton compiles:
  ```
  cd /home/samuel/code/fin-buddy && go build ./internal/tui/audit/...
  ```
  Expected output: no errors, no output.

- [ ] Commit:
  ```
  git add go.mod go.sum internal/tui/audit/
  git commit -m "feat(audit): skeleton tui/audit package + promote bubbletea/bubbles/lipgloss to direct deps"
  ```

---

## Task 2: `config.AIEnabled()` accessor

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`

**Interfaces:**
- Produces:
  ```go
  // AIEnabled reports whether the Anthropic AI integration is enabled.
  func (c *Config) AIEnabled() bool
  ```

**Steps:**

- [ ] Read `internal/config/config.go` to confirm `AIEnabled` is absent (the existing code has `KeyAIEnabled = "ai.enabled"` and a default `"false"` but no typed accessor — only `InputCentsMode` and `DefaultMethod` exist as typed booleans).

- [ ] Add the accessor after `DefaultMethod()`:
  ```go
  // AIEnabled reports whether the Anthropic AI integration is enabled.
  func (c *Config) AIEnabled() bool { return c.values[KeyAIEnabled] == "true" }
  ```

- [ ] Add a test in `config_test.go`. Open the file first to find the existing test structure, then add:
  ```go
  func TestAIEnabled(t *testing.T) {
      st := newTestConfigStore(t) // uses the existing helper in config_test.go
      cfg, err := Load(st)
      if err != nil {
          t.Fatal(err)
      }
      // default is false
      if cfg.AIEnabled() {
          t.Error("AIEnabled() = true before setting, want false")
      }
      if err := cfg.Set(KeyAIEnabled, "true"); err != nil {
          t.Fatal(err)
      }
      if !cfg.AIEnabled() {
          t.Error("AIEnabled() = false after set true, want true")
      }
  }
  ```
  (If `config_test.go` does not have a `newTestConfigStore` helper, look at how the existing tests open a store and mirror that pattern exactly.)

- [ ] Run tests:
  ```
  cd /home/samuel/code/fin-buddy && go test ./internal/config/...
  ```
  Expected: `ok github.com/SamuelDenani/fin-buddy/internal/config`

- [ ] Commit:
  ```
  git add internal/config/config.go internal/config/config_test.go
  git commit -m "feat(config): add AIEnabled() bool accessor"
  ```

---

## Task 3: `BuildMonthData` assembler + test

**Files:**
- Create: `internal/tui/audit/assembler.go`
- Create: `internal/tui/audit/assembler_test.go`

**Interfaces:**
- Consumes (Phase 2 already built):
  ```go
  store.DailyActivity(from, to string) ([]store.DayStat, error)
  store.CommittedExpense(from, to string) (money.Money, error)
  store.CategoryTotals(from, to string, typ model.TxType) ([]store.CategoryTotal, error)
  store.Cashflow(from, to string) (income, expense money.Money, err error)
  store.BudgetVsActual(month string) ([]store.BudgetActual, error)
  store.ListTransactions(f store.TxFilter) ([]model.Transaction, error)
  ```
- Produces (contract-exact):
  ```go
  func BuildMonthData(st *store.Store, month, today string) (insights.MonthData, error)
  ```

**Steps:**

- [ ] Understand the date helpers available in `internal/cli/util.go`:
  - `monthBounds(month string) (from, to string)` returns `month+"-01"` and `month+"-31"`.
  - Note: `-31` is safe for lexicographic date comparison (SQLite `date <= '2026-01-31'` works even in February because no dates > actual month-end exist).
  - The assembler needs its own local version of `monthBounds` (or an exported one from `internal/dates`) since it can't import `internal/cli`. Use `time.Parse` to derive the real last day.

- [ ] Create `internal/tui/audit/assembler.go`:
  ```go
  package audit

  import (
      "fmt"
      "sort"
      "time"

      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/model"
      "github.com/SamuelDenani/fin-buddy/internal/money"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  // BuildMonthData calls store and assembles the insights input for a month.
  // today is normally the real today; when month is in the past, pass that
  // month's last day so pace/burndown read as a completed month.
  func BuildMonthData(st *store.Store, month, today string) (insights.MonthData, error) {
      t, err := time.Parse("2006-01", month)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData: invalid month %q: %w", month, err)
      }
      from := month + "-01"
      // Last day of the month: advance to first of next month, subtract one day.
      lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
      to := lastDay.Format("2006-01-02")
      daysInMonth := lastDay.Day()

      // Cashflow: income + expense totals.
      income, expense, err := st.Cashflow(from, to)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData cashflow: %w", err)
      }

      // This month's category expense totals.
      catTotals, err := st.CategoryTotals(from, to, model.Expense)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData category totals: %w", err)
      }
      categories := make([]insights.CatAmount, 0, len(catTotals))
      for _, ct := range catTotals {
          categories = append(categories, insights.CatAmount{Name: ct.CategoryName, Amount: ct.Total})
      }

      // Prior month's category expense totals (MoM movers).
      priorMonth := time.Date(t.Year(), t.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
      priorFrom := priorMonth + "-01"
      priorLastDay := time.Date(t.Year(), t.Month(), 0, 0, 0, 0, 0, time.UTC)
      priorTo := priorLastDay.Format("2006-01-02")
      priorCatTotals, err := st.CategoryTotals(priorFrom, priorTo, model.Expense)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData prior category totals: %w", err)
      }
      prior := make([]insights.CatAmount, 0, len(priorCatTotals))
      for _, ct := range priorCatTotals {
          prior = append(prior, insights.CatAmount{Name: ct.CategoryName, Amount: ct.Total})
      }

      // Budget vs actual.
      budgetActuals, err := st.BudgetVsActual(month)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData budget vs actual: %w", err)
      }
      budgets := make([]insights.CatBudget, 0, len(budgetActuals))
      for _, ba := range budgetActuals {
          budgets = append(budgets, insights.CatBudget{
              Name:   ba.CategoryName,
              Budget: ba.Budget,
              Actual: ba.Actual,
          })
      }

      // Committed expense this month (installments + recurring).
      committed, err := st.CommittedExpense(from, to)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData committed: %w", err)
      }

      // Upcoming 30 days from today.
      upcoming30From := today
      upcoming30T, err := time.Parse("2006-01-02", today)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData: invalid today %q: %w", today, err)
      }
      upcoming30To := upcoming30T.AddDate(0, 0, 30).Format("2006-01-02")
      upcoming30, err := st.CommittedExpense(upcoming30From, upcoming30To)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData upcoming30: %w", err)
      }

      // Per-day activity for the heatmap (this month only).
      storeDays, err := st.DailyActivity(from, to)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData daily activity: %w", err)
      }
      days := make([]insights.DayStat, 0, len(storeDays))
      for _, d := range storeDays {
          days = append(days, insights.DayStat{Date: d.Date, Count: d.Count, Total: d.Total})
      }

      // Trailing 3-month per-category averages for anomaly detection.
      trailingAvg, err := buildTrailingAvg(st, t)
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData trailing avg: %w", err)
      }

      // Top 5 expenses this month by amount descending.
      allExpenses, err := st.ListTransactions(store.TxFilter{
          From: from,
          To:   to,
          Type: model.Expense,
      })
      if err != nil {
          return insights.MonthData{}, fmt.Errorf("BuildMonthData top expenses: %w", err)
      }
      sort.Slice(allExpenses, func(i, j int) bool {
          return allExpenses[i].Amount > allExpenses[j].Amount
      })
      cap5 := 5
      if len(allExpenses) < cap5 {
          cap5 = len(allExpenses)
      }
      top := make([]insights.TxBrief, 0, cap5)
      for _, tx := range allExpenses[:cap5] {
          top = append(top, insights.TxBrief{
              Title:  tx.Title,
              Amount: tx.Amount,
              Date:   tx.Date,
          })
      }

      return insights.MonthData{
          Month:       month,
          Today:       today,
          DaysInMonth: daysInMonth,
          Income:      income,
          Expense:     expense,
          Categories:  categories,
          Prior:       prior,
          Budgets:     budgets,
          Committed:   committed,
          Upcoming30:  upcoming30,
          Days:        days,
          TrailingAvg: trailingAvg,
          Top:         top,
      }, nil
  }

  // buildTrailingAvg computes per-category mean monthly expense over the 3
  // calendar months immediately before t (not including t's month).
  func buildTrailingAvg(st *store.Store, t time.Time) ([]insights.CatAmount, error) {
      // Accumulate totals per category name across 3 prior months.
      sums := map[string]money.Money{}
      for i := 1; i <= 3; i++ {
          mo := time.Date(t.Year(), t.Month()-time.Month(i), 1, 0, 0, 0, 0, time.UTC)
          from := mo.Format("2006-01") + "-01"
          lastDay := time.Date(mo.Year(), mo.Month()+1, 0, 0, 0, 0, 0, time.UTC)
          to := lastDay.Format("2006-01-02")
          cats, err := st.CategoryTotals(from, to, model.Expense)
          if err != nil {
              return nil, fmt.Errorf("trailing avg month -%d: %w", i, err)
          }
          for _, c := range cats {
              sums[c.CategoryName] += c.Total
          }
      }
      out := make([]insights.CatAmount, 0, len(sums))
      for name, total := range sums {
          // Integer division: mean over 3 months.
          out = append(out, insights.CatAmount{Name: name, Amount: total / 3})
      }
      sort.Slice(out, func(i, j int) bool { return out[i].Amount > out[j].Amount })
      return out, nil
  }

  // loadDataCmd is the tea.Cmd that loads MonthData in the background.
  func loadDataCmd(st *store.Store, month, today string) func() tea.Msg {
      return func() tea.Msg {
          md, err := BuildMonthData(st, month, today)
          return dataLoadedMsg{data: md, err: err, month: month}
      }
  }
  ```
  Note: `tea` import will be unused until Task 4; use a blank import or move `loadDataCmd` to `audit.go` after Task 4 starts. For now keep it here and add the import.

- [ ] Create `internal/tui/audit/msgs.go` for message types (avoids circular definition between assembler.go and audit.go):
  ```go
  package audit

  import "github.com/SamuelDenani/fin-buddy/internal/insights"

  // dataLoadedMsg is the Bubble Tea message returned when BuildMonthData
  // completes. month is included so stale responses for a previous month
  // navigation can be discarded.
  type dataLoadedMsg struct {
      data  insights.MonthData
      err   error
      month string
  }

  // aiResultMsg carries the AI narrative back from the async tea.Cmd.
  type aiResultMsg struct {
      text  string
      err   error
      month string
  }
  ```

- [ ] Create `internal/tui/audit/assembler_test.go`:
  ```go
  package audit

  import (
      "path/filepath"
      "testing"
      "time"

      "github.com/SamuelDenani/fin-buddy/internal/model"
      "github.com/SamuelDenani/fin-buddy/internal/money"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  func newTestStore(t *testing.T) *store.Store {
      t.Helper()
      s, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
      if err != nil {
          t.Fatalf("OpenAt: %v", err)
      }
      t.Cleanup(func() { s.Close() })
      return s
  }

  func TestBuildMonthData_EmptyDB(t *testing.T) {
      st := newTestStore(t)
      md, err := BuildMonthData(st, "2026-01", "2026-01-15")
      if err != nil {
          t.Fatalf("BuildMonthData: %v", err)
      }
      if md.Month != "2026-01" {
          t.Errorf("Month = %q, want 2026-01", md.Month)
      }
      if md.DaysInMonth != 31 {
          t.Errorf("DaysInMonth = %d, want 31", md.DaysInMonth)
      }
      if md.Income != 0 || md.Expense != 0 {
          t.Errorf("Income=%v Expense=%v, want 0 0", md.Income, md.Expense)
      }
      if len(md.Categories) != 0 {
          t.Errorf("Categories len = %d, want 0", len(md.Categories))
      }
  }

  func TestBuildMonthData_Seeded(t *testing.T) {
      st := newTestStore(t)

      foodID, err := st.CreateCategory(model.Category{Name: "Food"})
      if err != nil {
          t.Fatal(err)
      }
      salID, err := st.CreateCategory(model.Category{Name: "Salary", Kind: "income"})
      if err != nil {
          t.Fatal(err)
      }

      // Two expenses on different days, one income.
      for _, tx := range []model.Transaction{
          {Type: model.Expense, Amount: money.Money(5000), CategoryID: foodID, Title: "lunch", Date: "2026-06-10"},
          {Type: model.Expense, Amount: money.Money(15000), CategoryID: foodID, Title: "dinner out", Date: "2026-06-15"},
          {Type: model.Income, Amount: money.Money(300000), CategoryID: salID, Title: "salary", Date: "2026-06-01"},
      } {
          if _, err := st.CreateTransaction(tx); err != nil {
              t.Fatal(err)
          }
      }

      md, err := BuildMonthData(st, "2026-06", "2026-06-21")
      if err != nil {
          t.Fatalf("BuildMonthData: %v", err)
      }

      if md.Income != money.Money(300000) {
          t.Errorf("Income = %v, want 300000", md.Income)
      }
      if md.Expense != money.Money(20000) {
          t.Errorf("Expense = %v, want 20000", md.Expense)
      }
      if len(md.Categories) != 1 || md.Categories[0].Name != "Food" {
          t.Errorf("Categories = %v", md.Categories)
      }
      if md.Categories[0].Amount != money.Money(20000) {
          t.Errorf("Categories[0].Amount = %v, want 20000", md.Categories[0].Amount)
      }
      // Two distinct days in DayStat.
      if len(md.Days) != 2 {
          t.Errorf("Days len = %d, want 2", len(md.Days))
      }
      // Top is capped at 5, both expenses present (sorted by amount desc).
      if len(md.Top) != 2 {
          t.Errorf("Top len = %d, want 2", len(md.Top))
      }
      if md.Top[0].Amount != money.Money(15000) {
          t.Errorf("Top[0].Amount = %v, want 15000", md.Top[0].Amount)
      }
      // DaysInMonth for June.
      if md.DaysInMonth != 30 {
          t.Errorf("DaysInMonth = %d, want 30", md.DaysInMonth)
      }
  }

  func TestBuildMonthData_PastMonth_TodayIsLastDay(t *testing.T) {
      st := newTestStore(t)
      // When viewing a past month, callers pass today = last day of that month.
      // Check that DaysInMonth is correct for February in a non-leap year.
      md, err := BuildMonthData(st, "2025-02", "2025-02-28")
      if err != nil {
          t.Fatalf("BuildMonthData: %v", err)
      }
      if md.DaysInMonth != 28 {
          t.Errorf("DaysInMonth for 2025-02 = %d, want 28", md.DaysInMonth)
      }
      if md.Today != "2025-02-28" {
          t.Errorf("Today = %q, want 2025-02-28", md.Today)
      }
  }

  func TestBuildMonthData_TrailingAvg(t *testing.T) {
      st := newTestStore(t)
      foodID, err := st.CreateCategory(model.Category{Name: "Food"})
      if err != nil {
          t.Fatal(err)
      }
      // Seed R$100 in Food each of the 3 prior months (March, April, May for a
      // June current month).
      for _, date := range []string{"2026-03-15", "2026-04-15", "2026-05-15"} {
          if _, err := st.CreateTransaction(model.Transaction{
              Type: model.Expense, Amount: money.Money(10000), CategoryID: foodID,
              Title: "test", Date: date,
          }); err != nil {
              t.Fatal(err)
          }
      }
      md, err := BuildMonthData(st, "2026-06", "2026-06-21")
      if err != nil {
          t.Fatalf("BuildMonthData: %v", err)
      }
      // Mean = 10000 / 3 * 3 months = 10000 per month average.
      if len(md.TrailingAvg) != 1 || md.TrailingAvg[0].Name != "Food" {
          t.Errorf("TrailingAvg = %v", md.TrailingAvg)
      }
      if md.TrailingAvg[0].Amount != money.Money(10000) {
          t.Errorf("TrailingAvg[0].Amount = %v, want 10000", md.TrailingAvg[0].Amount)
      }
      _ = time.Now() // suppress time import warning
  }
  ```

- [ ] Run tests:
  ```
  cd /home/samuel/code/fin-buddy && go test ./internal/tui/audit/... -run TestBuildMonthData -v
  ```
  Expected:
  ```
  --- PASS: TestBuildMonthData_EmptyDB
  --- PASS: TestBuildMonthData_Seeded
  --- PASS: TestBuildMonthData_PastMonth_TodayIsLastDay
  --- PASS: TestBuildMonthData_TrailingAvg
  ok  github.com/SamuelDenani/fin-buddy/internal/tui/audit
  ```

- [ ] Commit:
  ```
  git add internal/tui/audit/
  git commit -m "feat(audit): BuildMonthData assembler + tests"
  ```

---

## Task 4: Keymap + Model state + tab switching + month navigation (Update + tests)

**Files:**
- Modify: `internal/tui/audit/audit.go` (fill in `Update`)
- Create: `internal/tui/audit/update_test.go`

**Interfaces:**
- Produces:
  ```go
  func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd)
  ```
  State transitions tested:
  - `tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}}` → `activeTab == tabTransactions`
  - `tea.KeyMsg{Type: tea.KeyTab}` → cycles forward
  - `tea.KeyMsg{Type: tea.KeyLeft}` → month decrements
  - `tea.KeyMsg{Type: tea.KeyRight}` → month increments
  - `tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}}` → toggles `heatMetric`
  - `tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}}` → toggles `showHelp`
  - `dataLoadedMsg{month: m.month}` → sets `m.data`
  - `dataLoadedMsg{month: "wrong"}` → discarded (stale)

**Steps:**

- [ ] Fill in `Update` in `internal/tui/audit/audit.go`:
  ```go
  func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
      switch msg := msg.(type) {

      case tea.WindowSizeMsg:
          m.width = msg.Width
          m.height = msg.Height
          return m, nil

      case dataLoadedMsg:
          // Discard stale responses from a previous month navigation.
          if msg.month != m.month {
              return m, nil
          }
          if msg.err != nil {
              m.dataErr = msg.err
              return m, nil
          }
          md := msg.data
          m.data = &md
          m.computed = insights.Compute(md)
          m.txTable = buildTxTable(md, m.txDayFilter)
          m.budgetTable = buildBudgetTable(md)
          return m, nil

      case aiResultMsg:
          if msg.month != m.month {
              return m, nil
          }
          m.aiStatus = aiDone
          if msg.err != nil {
              m.aiStatus = aiError
              m.aiErr = msg.err.Error()
              return m, nil
          }
          m.aiResult[msg.month] = msg.text
          return m, nil

      case tea.KeyMsg:
          switch {
          case key.Matches(msg, defaultKeyMap.Quit):
              return m, tea.Quit

          case key.Matches(msg, defaultKeyMap.Help):
              m.showHelp = !m.showHelp
              return m, nil

          case key.Matches(msg, defaultKeyMap.Tab1):
              m.activeTab = tabHeatmap
              return m, nil
          case key.Matches(msg, defaultKeyMap.Tab2):
              m.activeTab = tabTransactions
              m.txDayFilter = "" // clear drill filter when switching directly
              return m, nil
          case key.Matches(msg, defaultKeyMap.Tab3):
              m.activeTab = tabCategories
              return m, nil
          case key.Matches(msg, defaultKeyMap.Tab4):
              m.activeTab = tabBudgets
              return m, nil
          case key.Matches(msg, defaultKeyMap.Tab5):
              m.activeTab = tabInsights
              return m, nil

          case key.Matches(msg, defaultKeyMap.Tab):
              m.activeTab = (m.activeTab + 1) % tabCount
              return m, nil
          case key.Matches(msg, defaultKeyMap.ShiftTab):
              m.activeTab = (m.activeTab + tabCount - 1) % tabCount
              return m, nil

          case key.Matches(msg, defaultKeyMap.Left):
              m.month = prevMonth(m.month)
              m.data = nil
              m.dataErr = nil
              m.txDayFilter = ""
              m.focusDay = focusedDay{}
              return m, loadDataCmd(m.st, m.month, effectiveToday(m.month, m.today))

          case key.Matches(msg, defaultKeyMap.Right):
              next := nextMonth(m.month)
              // Do not navigate into the future past today's month.
              if next <= m.today[:7] {
                  m.month = next
                  m.data = nil
                  m.dataErr = nil
                  m.txDayFilter = ""
                  m.focusDay = focusedDay{}
                  return m, loadDataCmd(m.st, m.month, effectiveToday(m.month, m.today))
              }
              return m, nil

          case key.Matches(msg, defaultKeyMap.ToggleMetric):
              if m.activeTab == tabHeatmap {
                  if m.heatMetric == metricCount {
                      m.heatMetric = metricSpend
                  } else {
                      m.heatMetric = metricCount
                  }
              }
              return m, nil

          case key.Matches(msg, defaultKeyMap.Enter):
              if m.activeTab == tabHeatmap && m.focusDay.date != "" && m.focusDay.inMonth {
                  m.txDayFilter = m.focusDay.date
                  if m.data != nil {
                      m.txTable = buildTxTable(*m.data, m.txDayFilter)
                  }
                  m.activeTab = tabTransactions
              }
              return m, nil

          case key.Matches(msg, defaultKeyMap.AIFetch):
              if m.activeTab == tabInsights {
                  if m.opts.AIFetch == nil {
                      // No AIFetch injected; hint rendered in View. No-op.
                      return m, nil
                  }
                  if _, cached := m.aiResult[m.month]; cached {
                      return m, nil // already fetched
                  }
                  if m.aiStatus == aiFetching {
                      return m, nil
                  }
                  m.aiStatus = aiFetching
                  if m.data != nil {
                      return m, fetchAICmd(m.opts.AIFetch, *m.data, m.computed, m.month)
                  }
              }
              return m, nil
          }
      }
      return m, nil
  }

  // prevMonth returns the YYYY-MM string for one calendar month before month.
  func prevMonth(month string) string {
      t, err := time.Parse("2006-01", month)
      if err != nil {
          return month
      }
      return t.AddDate(0, -1, 0).Format("2006-01")
  }

  // nextMonth returns the YYYY-MM string for one calendar month after month.
  func nextMonth(month string) string {
      t, err := time.Parse("2006-01", month)
      if err != nil {
          return month
      }
      return t.AddDate(0, 1, 0).Format("2006-01")
  }

  // effectiveToday returns today if month == today's month, otherwise the
  // last day of month (so pace/burndown read as a completed month).
  func effectiveToday(month, realToday string) string {
      if month == realToday[:7] {
          return realToday
      }
      t, err := time.Parse("2006-01", month)
      if err != nil {
          return realToday
      }
      lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
      return lastDay.Format("2006-01-02")
  }

  // fetchAICmd wraps an AIFetch call in a tea.Cmd so it runs off the main loop.
  func fetchAICmd(fn AIFetch, md insights.MonthData, ins []insights.Insight, month string) tea.Cmd {
      return func() tea.Msg {
          text, err := fn(md, ins)
          return aiResultMsg{text: text, err: err, month: month}
      }
  }

  // buildTxTable and buildBudgetTable are stubs here; implemented in Tasks 6 and 7.
  func buildTxTable(md insights.MonthData, dayFilter string) table.Model { return table.Model{} }
  func buildBudgetTable(md insights.MonthData) table.Model               { return table.Model{} }
  ```
  Add required imports: `"time"`, `"github.com/charmbracelet/bubbles/key"`, `"github.com/charmbracelet/bubbles/table"`, `"github.com/SamuelDenani/fin-buddy/internal/insights"`.

- [ ] Create `internal/tui/audit/update_test.go`:
  ```go
  package audit

  import (
      "path/filepath"
      "testing"
      "time"

      tea "github.com/charmbracelet/bubbletea"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  func seedModel(t *testing.T) Model {
      t.Helper()
      st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
      if err != nil {
          t.Fatalf("OpenAt: %v", err)
      }
      t.Cleanup(func() { st.Close() })
      return New(st, "2026-06", "2026-06-21", Options{})
  }

  func update(m Model, msg tea.Msg) Model {
      next, _ := m.Update(msg)
      return next.(Model)
  }

  func TestTabSwitching(t *testing.T) {
      m := seedModel(t)
      if m.activeTab != tabHeatmap {
          t.Fatalf("initial tab = %v, want tabHeatmap", m.activeTab)
      }

      m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
      if m2.activeTab != tabTransactions {
          t.Errorf("after '2': tab = %v, want tabTransactions", m2.activeTab)
      }

      m3 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'5'}})
      if m3.activeTab != tabInsights {
          t.Errorf("after '5': tab = %v, want tabInsights", m3.activeTab)
      }
  }

  func TestTabCycle(t *testing.T) {
      m := seedModel(t)
      // Tab forward through all 5 tabs and back to Heatmap.
      for i := 0; i < int(tabCount); i++ {
          m = update(m, tea.KeyMsg{Type: tea.KeyTab})
      }
      if m.activeTab != tabHeatmap {
          t.Errorf("after full tab cycle: tab = %v, want tabHeatmap", m.activeTab)
      }
  }

  func TestMonthNavPrev(t *testing.T) {
      m := seedModel(t)
      m2 := update(m, tea.KeyMsg{Type: tea.KeyLeft})
      if m2.month != "2026-05" {
          t.Errorf("after ←: month = %q, want 2026-05", m2.month)
      }
      if m2.data != nil {
          t.Error("data should be cleared on month change")
      }
  }

  func TestMonthNavNextCapped(t *testing.T) {
      m := seedModel(t) // today = 2026-06-21; month = 2026-06 (current)
      m2 := update(m, tea.KeyMsg{Type: tea.KeyRight})
      // Cannot go past today's month.
      if m2.month != "2026-06" {
          t.Errorf("after → on current month: month = %q, want 2026-06 (no advance past today)", m2.month)
      }
  }

  func TestMonthNavNextPastMonth(t *testing.T) {
      st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
      if err != nil {
          t.Fatalf("OpenAt: %v", err)
      }
      t.Cleanup(func() { st.Close() })
      m := New(st, "2026-04", "2026-06-21", Options{})
      m2 := update(m, tea.KeyMsg{Type: tea.KeyRight})
      if m2.month != "2026-05" {
          t.Errorf("after → on past month: month = %q, want 2026-05", m2.month)
      }
  }

  func TestHeatmapMetricToggle(t *testing.T) {
      m := seedModel(t)
      if m.heatMetric != metricCount {
          t.Fatalf("initial metric = %v, want metricCount", m.heatMetric)
      }
      m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
      if m2.heatMetric != metricSpend {
          t.Errorf("after 't' on heatmap: metric = %v, want metricSpend", m2.heatMetric)
      }
      // 't' on non-heatmap tab does nothing.
      m3 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}}) // switch to transactions
      m4 := update(m3, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
      if m4.heatMetric != metricCount {
          t.Errorf("'t' on non-heatmap tab changed metric to %v", m4.heatMetric)
      }
  }

  func TestHelpToggle(t *testing.T) {
      m := seedModel(t)
      m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
      if !m2.showHelp {
          t.Error("showHelp should be true after '?'")
      }
      m3 := update(m2, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
      if m3.showHelp {
          t.Error("showHelp should be false after second '?'")
      }
  }

  func TestDataLoadedMsg_Accepted(t *testing.T) {
      m := seedModel(t)
      md := insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
      m2 := update(m, dataLoadedMsg{data: md, month: "2026-06"})
      if m2.data == nil {
          t.Error("data not set after dataLoadedMsg")
      }
  }

  func TestDataLoadedMsg_Stale(t *testing.T) {
      m := seedModel(t)
      md := insights.MonthData{Month: "2026-05", Today: "2026-05-31", DaysInMonth: 31}
      m2 := update(m, dataLoadedMsg{data: md, month: "2026-05"}) // stale: m.month = 2026-06
      if m2.data != nil {
          t.Error("stale dataLoadedMsg should not update data")
      }
  }

  func TestEnterHeatmapDrillsToTransactions(t *testing.T) {
      m := seedModel(t)
      m.focusDay = focusedDay{date: "2026-06-10", inMonth: true}
      // Seed data so buildTxTable has something to work with.
      m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
      m2 := update(m, tea.KeyMsg{Type: tea.KeyEnter})
      if m2.activeTab != tabTransactions {
          t.Errorf("after enter on heatmap day: tab = %v, want tabTransactions", m2.activeTab)
      }
      if m2.txDayFilter != "2026-06-10" {
          t.Errorf("txDayFilter = %q, want 2026-06-10", m2.txDayFilter)
      }
  }

  func TestEffectiveToday(t *testing.T) {
      cases := []struct {
          month, today, want string
      }{
          {"2026-06", "2026-06-21", "2026-06-21"},
          {"2026-05", "2026-06-21", "2026-05-31"},
          {"2026-02", "2026-06-21", "2026-02-28"},
      }
      for _, c := range cases {
          got := effectiveToday(c.month, c.today)
          if got != c.want {
              t.Errorf("effectiveToday(%q, %q) = %q, want %q", c.month, c.today, got, c.want)
          }
      }
      _ = time.Now() // keep import
  }
  ```

- [ ] Run tests:
  ```
  cd /home/samuel/code/fin-buddy && go test ./internal/tui/audit/... -run "TestTab|TestMonth|TestHeatmap|TestHelp|TestData|TestEnter|TestEffective" -v
  ```
  Expected: all PASS.

- [ ] Commit:
  ```
  git add internal/tui/audit/
  git commit -m "feat(audit): Update logic — tab switch, month nav, metric toggle, data load, drill"
  ```

---

## Task 5: Heatmap bucket function + render + `t` toggle (View — Tab 1)

**Files:**
- Create: `internal/tui/audit/heatmap.go`
- Create: `internal/tui/audit/heatmap_test.go`
- Modify: `internal/tui/audit/audit.go` (add `View` skeleton that dispatches to tab renderers)

**Design:**
- Trailing-12-month grid: 7 rows (Mon–Sun), ~53 week columns.
- Each cell is one day; current-month cells are highlighted.
- 5 intensity buckets: 0 (empty), 1–4 (low/medium/high/max) based on value relative to the month's max.
- Legend: `□ ░ ▒ ▓ █` or similar block characters.
- `t` toggle switches between count (number) and spend (cents total) as the intensity value.
- Focused day (`focusDay`) rendered with a border/cursor style.
- Heatmap renders only — no real keyboard cursor movement within the grid in Phase 3 (focus tracks last clicked day; `enter` on focused day drills). Arrow keys inside the heatmap to move focus is a future enhancement. For now, `focusDay` is set by the assembler to the last day that has data in the current month, or today if today is in the current month.

**Steps:**

- [ ] Create `internal/tui/audit/heatmap.go`:
  ```go
  package audit

  import (
      "fmt"
      "strings"
      "time"

      "github.com/charmbracelet/lipgloss"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/money"
  )

  // bucketCount is the number of intensity levels (0 = no activity, 4 = max).
  const bucketCount = 5

  var heatCells = [bucketCount]string{"·", "░", "▒", "▓", "█"}

  var heatColors = [bucketCount]lipgloss.Color{
      lipgloss.Color("240"), // dim gray for empty
      lipgloss.Color("22"),  // dark green
      lipgloss.Color("28"),
      lipgloss.Color("34"),
      lipgloss.Color("46"),  // bright green
  }

  // bucket maps a value and a max into [0, bucketCount-1].
  // value=0 always returns 0. max=0 returns 0.
  func bucket(value, max int64) int {
      if max == 0 || value == 0 {
          return 0
      }
      // Map [1, max] linearly into [1, bucketCount-1].
      b := int(value*(int64(bucketCount)-1)/max) + 1
      if b >= bucketCount {
          b = bucketCount - 1
      }
      return b
  }

  // renderHeatmap returns the trailing-12-month heatmap as a lipgloss-styled string.
  func renderHeatmap(md *insights.MonthData, metric heatmapMetric, focus focusedDay, currentMonth string) string {
      if md == nil {
          return "(loading...)"
      }

      // Build a map from date string to DayStat for O(1) lookup.
      dayMap := make(map[string]insights.DayStat, len(md.Days))
      for _, d := range md.Days {
          dayMap[d.Date] = d
      }

      // The grid spans trailing 12 months from the first Monday on or before
      // the start of (currentMonth - 11 months).
      refT, err := time.Parse("2006-01", currentMonth)
      if err != nil {
          return "(invalid month)"
      }
      gridStart := time.Date(refT.Year(), refT.Month()-11, 1, 0, 0, 0, 0, time.UTC)
      // Rewind to the Monday of the week containing gridStart.
      for gridStart.Weekday() != time.Monday {
          gridStart = gridStart.AddDate(0, 0, -1)
      }

      // gridEnd = last day of currentMonth.
      gridEnd := time.Date(refT.Year(), refT.Month()+1, 0, 0, 0, 0, 0, time.UTC)

      // Find the max value across the whole 12-month window for bucketing.
      var maxVal int64
      for d := gridStart; !d.After(gridEnd); d = d.AddDate(0, 0, 1) {
          ds := dayMap[d.Format("2006-01-02")]
          var v int64
          if metric == metricCount {
              v = int64(ds.Count)
          } else {
              v = int64(ds.Total)
          }
          if v > maxVal {
              maxVal = v
          }
      }

      // Build column-major: col = week, row = weekday (0=Mon, 6=Sun).
      type cell struct {
          date  string
          val   int64
          bkt   int
          inCur bool // is in currentMonth
          isFocus bool
      }
      var cols [][]cell
      cur := gridStart
      for !cur.After(gridEnd) {
          var col []cell
          for wd := time.Monday; wd <= time.Sunday; wd++ {
              date := cur.Format("2006-01-02")
              ds := dayMap[date]
              var v int64
              if metric == metricCount {
                  v = int64(ds.Count)
              } else {
                  v = int64(ds.Total)
              }
              inCur := cur.Format("2006-01") == currentMonth
              c := cell{
                  date:    date,
                  val:     v,
                  bkt:     bucket(v, maxVal),
                  inCur:   inCur,
                  isFocus: date == focus.date,
              }
              col = append(col, c)
              cur = cur.AddDate(0, 0, 1)
              if cur.After(gridEnd) && wd < time.Sunday {
                  // Pad remaining days of the last partial week.
                  for wd++; wd <= time.Sunday; wd++ {
                      col = append(col, cell{})
                  }
                  break
              }
          }
          cols = append(cols, col)
      }

      // Render 7 rows.
      dayLabels := []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}
      var rows [7]strings.Builder
      for ci, col := range cols {
          for ri, c := range col {
              if ri >= 7 {
                  break
              }
              if ci == 0 {
                  rows[ri].WriteString(dayLabels[ri] + " ")
              }
              if c.date == "" {
                  rows[ri].WriteString("  ")
                  continue
              }
              ch := heatCells[c.bkt]
              style := lipgloss.NewStyle().Foreground(heatColors[c.bkt])
              if c.inCur {
                  style = style.Bold(true)
              }
              if c.isFocus {
                  style = style.Reverse(true)
              }
              rows[ri].WriteString(style.Render(ch) + " ")
          }
      }

      var b strings.Builder
      // Month labels above grid (abbreviated, one per column group start).
      b.WriteString(renderMonthLabels(gridStart, gridEnd, len(cols)) + "\n")
      for i := 0; i < 7; i++ {
          b.WriteString(rows[i].String() + "\n")
      }

      // Legend.
      metricLabel := "count"
      if metric == metricSpend {
          metricLabel = "spend"
      }
      b.WriteString("\n  ")
      for i, ch := range heatCells {
          style := lipgloss.NewStyle().Foreground(heatColors[i])
          b.WriteString(style.Render(ch) + " ")
      }
      b.WriteString(fmt.Sprintf("  metric: %s  (t to toggle)", metricLabel))
      if focus.date != "" {
          b.WriteString(fmt.Sprintf("  focused: %s", focus.date))
          if focus.inMonth {
              ds := dayMap[focus.date]
              if metric == metricCount {
                  b.WriteString(fmt.Sprintf(" (%d txns)", ds.Count))
              } else {
                  b.WriteString(fmt.Sprintf(" (%s)", money.Money(ds.Total).String()))
              }
          }
      }
      return b.String()
  }

  // renderMonthLabels places abbreviated month names above the week columns.
  func renderMonthLabels(gridStart, gridEnd time.Time, nCols int) string {
      var b strings.Builder
      b.WriteString("   ") // align with "Mo " prefix
      cur := gridStart
      prevLabel := ""
      for i := 0; i < nCols; i++ {
          label := cur.Format("Jan")
          if label != prevLabel {
              b.WriteString(label)
              prevLabel = label
              if len(label) < 4 {
                  b.WriteString(strings.Repeat(" ", 4-len(label)))
              }
          } else {
              b.WriteString("    ")
          }
          cur = cur.AddDate(0, 0, 7)
          if cur.After(gridEnd) {
              break
          }
      }
      return b.String()
  }
  ```

- [ ] Create `internal/tui/audit/heatmap_test.go`:
  ```go
  package audit

  import (
      "testing"

      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/money"
  )

  func TestBucket(t *testing.T) {
      cases := []struct {
          value, max int64
          want       int
      }{
          {0, 100, 0},
          {0, 0, 0},
          {100, 100, 4},
          {50, 100, 2},
          {1, 100, 1},
          {25, 100, 1},
          {26, 100, 2},
      }
      for _, c := range cases {
          got := bucket(c.value, c.max)
          if got != c.want {
              t.Errorf("bucket(%d, %d) = %d, want %d", c.value, c.max, got, c.want)
          }
      }
  }

  func TestBucketMonotone(t *testing.T) {
      const max = int64(10000)
      prev := -1
      for v := int64(0); v <= max; v += 100 {
          b := bucket(v, max)
          if b < prev {
              t.Errorf("bucket not monotone: bucket(%d,%d)=%d < prev %d", v, max, b, prev)
          }
          prev = b
      }
  }

  func TestRenderHeatmap_NoData(t *testing.T) {
      md := &insights.MonthData{
          Month:       "2026-06",
          Today:       "2026-06-21",
          DaysInMonth: 30,
      }
      out := renderHeatmap(md, metricCount, focusedDay{}, "2026-06")
      if out == "" {
          t.Error("renderHeatmap returned empty string")
      }
  }

  func TestRenderHeatmap_WithData(t *testing.T) {
      md := &insights.MonthData{
          Month:       "2026-06",
          Today:       "2026-06-21",
          DaysInMonth: 30,
          Days: []insights.DayStat{
              {Date: "2026-06-10", Count: 3, Total: money.Money(15000)},
              {Date: "2026-06-15", Count: 1, Total: money.Money(5000)},
          },
      }
      countOut := renderHeatmap(md, metricCount, focusedDay{}, "2026-06")
      spendOut := renderHeatmap(md, metricSpend, focusedDay{}, "2026-06")
      if countOut == spendOut {
          t.Error("count and spend renders should differ when data present")
      }
  }

  func TestRenderHeatmap_NilData(t *testing.T) {
      out := renderHeatmap(nil, metricCount, focusedDay{}, "2026-06")
      if out != "(loading...)" {
          t.Errorf("nil data = %q, want loading indicator", out)
      }
  }
  ```

- [ ] Add `View` skeleton to `audit.go` that dispatches to tab renderers:
  ```go
  func (m Model) View() string {
      header := renderTabBar(m.activeTab, m.month)
      var content string
      switch m.activeTab {
      case tabHeatmap:
          content = renderHeatmap(m.data, m.heatMetric, m.focusDay, m.month)
      case tabTransactions:
          content = renderTransactionsTab(m)
      case tabCategories:
          content = renderCategoriesTab(m)
      case tabBudgets:
          content = renderBudgetsTab(m)
      case tabInsights:
          content = renderInsightsTab(m)
      }
      footer := renderFooter(m)
      if m.showHelp {
          return header + "\n" + renderHelp() + "\n" + footer
      }
      return header + "\n" + content + "\n" + footer
  }

  func renderTabBar(active tab, month string) string {
      names := []string{"Heatmap", "Transactions", "Categories", "Budgets", "Insights"}
      var parts []string
      for i, name := range names {
          label := fmt.Sprintf("[%d] %s", i+1, name)
          if tab(i) == active {
              parts = append(parts, lipgloss.NewStyle().Bold(true).Underline(true).Render(label))
          } else {
              parts = append(parts, lipgloss.NewStyle().Faint(true).Render(label))
          }
      }
      bar := strings.Join(parts, "  ")
      monthStr := lipgloss.NewStyle().Bold(true).Render("  ← " + month + " →")
      return bar + monthStr
  }

  func renderFooter(m Model) string {
      if m.dataErr != nil {
          return lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("error: " + m.dataErr.Error())
      }
      return lipgloss.NewStyle().Faint(true).Render("q quit  ? help  ←/→ month  tab switch tabs")
  }

  func renderHelp() string {
      km := defaultKeyMap
      lines := []string{
          key.Binding.Help(km.Tab1).Key + "–" + key.Binding.Help(km.Tab5).Key + "  switch tabs",
          key.Binding.Help(km.Left).Key + "/" + key.Binding.Help(km.Right).Key + "  prev/next month",
          key.Binding.Help(km.ToggleMetric).Key + "  toggle heatmap metric (count/spend)",
          key.Binding.Help(km.Enter).Key + "  drill heatmap day → transactions",
          key.Binding.Help(km.AIFetch).Key + "  fetch AI take (Insights tab)",
          key.Binding.Help(km.Help).Key + "  toggle help",
          key.Binding.Help(km.Quit).Key + "  quit",
      }
      return strings.Join(lines, "\n")
  }

  // Stub renderers for tabs not yet implemented (Tasks 6–8 replace these).
  func renderTransactionsTab(m Model) string { return "(transactions — Task 6)" }
  func renderCategoriesTab(m Model) string   { return "(categories — Task 7)" }
  func renderBudgetsTab(m Model) string      { return "(budgets — Task 7)" }
  func renderInsightsTab(m Model) string     { return "(insights — Task 8)" }
  ```
  Add imports: `"fmt"`, `"strings"`, `"github.com/charmbracelet/lipgloss"`, `"github.com/charmbracelet/bubbles/key"`.

- [ ] Run tests:
  ```
  cd /home/samuel/code/fin-buddy && go test ./internal/tui/audit/... -run "TestBucket|TestRender" -v
  go build ./internal/tui/audit/...
  ```
  Expected: all PASS, no build errors.

- [ ] Commit:
  ```
  git add internal/tui/audit/
  git commit -m "feat(audit): heatmap render + bucket function + View skeleton"
  ```

---

## Task 6: Transactions tab (bubbles/table) + enter-drill

**Files:**
- Create: `internal/tui/audit/tab_transactions.go`
- Modify: `internal/tui/audit/audit.go` (replace stub `renderTransactionsTab`, fill `buildTxTable`)

**Steps:**

- [ ] Create `internal/tui/audit/tab_transactions.go`:
  ```go
  package audit

  import (
      "fmt"
      "strings"

      "github.com/charmbracelet/bubbles/table"
      "github.com/charmbracelet/lipgloss"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/model"
      "github.com/SamuelDenani/fin-buddy/internal/store"
  )

  // buildTxTable builds a bubbles/table.Model from MonthData (fetched transaction
  // list) filtered to dayFilter (empty = all). Called when data loads and when
  // txDayFilter changes. The transactions are fetched from the store via
  // ListTransactions, whose results are stored in MonthData via a new []model.Transaction
  // field, OR we re-query here. Since MonthData is pure/insights-typed, we keep
  // the raw transactions separate in Model.
  //
  // NOTE: MonthData contains only TxBrief for the Top 5. For the full list we
  // need model.Transaction rows. We fetch them fresh here from the store embedded
  // in the model. This function signature accepts the model as a whole for that
  // reason; the table is rebuilt on load.
  func buildTxTableFromStore(st *store.Store, md insights.MonthData, dayFilter string) table.Model {
      f := store.TxFilter{Month: md.Month}
      if dayFilter != "" {
          f.From = dayFilter
          f.To = dayFilter
          f.Month = ""
      }
      txs, err := st.ListTransactions(f)
      if err != nil {
          return table.Model{}
      }

      cols := []table.Column{
          {Title: "DATE",     Width: 11},
          {Title: "TYPE",     Width: 8},
          {Title: "AMOUNT",   Width: 14},
          {Title: "CATEGORY", Width: 14},
          {Title: "TITLE",    Width: 24},
          {Title: "METHOD",   Width: 12},
      }

      rows := make([]table.Row, 0, len(txs))
      for _, tx := range txs {
          amt := tx.Amount
          amtStr := amt.String()
          if tx.Type == model.Expense {
              amtStr = "-" + amtStr
          }
          rows = append(rows, table.Row{
              tx.Date,
              string(tx.Type),
              amtStr,
              tx.CategoryName,
              tx.Title,
              dash(tx.MethodName),
          })
      }

      t := table.New(
          table.WithColumns(cols),
          table.WithRows(rows),
          table.WithFocused(true),
          table.WithHeight(20),
      )
      s := table.DefaultStyles()
      s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("240")).BorderBottom(true).Bold(true)
      s.Selected = s.Selected.Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57")).Bold(false)
      t.SetStyles(s)
      return t
  }

  func renderTransactionsTabView(m Model) string {
      var b strings.Builder
      if m.txDayFilter != "" {
          b.WriteString(lipgloss.NewStyle().Bold(true).Render(
              fmt.Sprintf("Filtered to %s (press 2 to clear filter)", m.txDayFilter)) + "\n")
      }
      if m.data == nil {
          b.WriteString("(loading...)")
          return b.String()
      }
      b.WriteString(m.txTable.View())
      return b.String()
  }

  func dash(s string) string {
      if s == "" {
          return "-"
      }
      return s
  }
  ```
  Note: `dash` is already defined in `internal/cli/list.go` but that is a different package — defining it here is correct.

- [ ] Update `buildTxTable` in `audit.go` to call the store-backed version. Since `buildTxTable` receives only `insights.MonthData` and the store is in the Model, rename and wire properly:

  In `model.go` add a field `st *store.Store` (already there). In `audit.go`, replace the stub:
  ```go
  // buildTxTable now lives in tab_transactions.go; the model calls it with st.
  func buildTxTable(md insights.MonthData, dayFilter string) table.Model {
      // This stub is replaced — see Update where we call buildTxTableFromStore.
      return table.Model{}
  }
  ```
  In `Update`'s `dataLoadedMsg` case, change `m.txTable = buildTxTable(md, m.txDayFilter)` to:
  ```go
  m.txTable = buildTxTableFromStore(m.st, md, m.txDayFilter)
  ```
  In the `enter` case for the heatmap drill, change `m.txTable = buildTxTable(*m.data, m.txDayFilter)` to:
  ```go
  m.txTable = buildTxTableFromStore(m.st, *m.data, m.txDayFilter)
  ```

- [ ] Replace stub in `audit.go`:
  ```go
  func renderTransactionsTab(m Model) string { return renderTransactionsTabView(m) }
  ```

- [ ] Verify build and re-run all tests:
  ```
  cd /home/samuel/code/fin-buddy && go build ./internal/tui/audit/... && go test ./internal/tui/audit/...
  ```
  Expected: `ok github.com/SamuelDenani/fin-buddy/internal/tui/audit`

- [ ] Smoke-test `View()` returns non-empty:
  In `update_test.go` add:
  ```go
  func TestViewNonEmpty(t *testing.T) {
      m := seedModel(t)
      // Seed data so View has something to render.
      m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
      v := m.View()
      if v == "" {
          t.Error("View() returned empty string")
      }
  }
  ```
  Run: `go test ./internal/tui/audit/... -run TestViewNonEmpty -v`

- [ ] Commit:
  ```
  git add internal/tui/audit/
  git commit -m "feat(audit): transactions tab with bubbles/table + heatmap enter-drill"
  ```

---

## Task 7: Categories tab (bars) + Budgets tab (table)

**Files:**
- Create: `internal/tui/audit/tab_categories.go`
- Create: `internal/tui/audit/tab_budgets.go`
- Modify: `internal/tui/audit/audit.go` (replace stubs)

**Steps:**

- [ ] Create `internal/tui/audit/tab_categories.go`:
  ```go
  package audit

  import (
      "fmt"
      "strings"

      "github.com/charmbracelet/lipgloss"
      "github.com/SamuelDenani/fin-buddy/internal/money"
  )

  const barWidth = 40

  func renderCategoriesTabView(m Model) string {
      if m.data == nil {
          return "(loading...)"
      }
      md := m.data
      if len(md.Categories) == 0 {
          return "No expenses this month."
      }

      // Find max total for scaling.
      maxTotal := money.Money(0)
      for _, c := range md.Categories {
          if c.Amount > maxTotal {
              maxTotal = c.Amount
          }
      }

      // Build a budget lookup by name.
      budgetMap := make(map[string]money.Money, len(md.Budgets))
      for _, b := range md.Budgets {
          budgetMap[b.Name] = b.Budget
      }

      var b strings.Builder
      b.WriteString(lipgloss.NewStyle().Bold(true).Render("Spending by category") + "\n\n")

      for _, c := range md.Categories {
          filled := int(int64(c.Amount) * int64(barWidth) / int64(maxTotal))
          if filled < 1 && c.Amount > 0 {
              filled = 1
          }
          bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
          barStyled := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Render(bar)

          pctStr := ""
          if bgt, ok := budgetMap[c.Name]; ok && bgt > 0 {
              pct := int(int64(c.Amount) * 100 / int64(bgt))
              pctStr = fmt.Sprintf("  %d%% of budget", pct)
              if c.Amount > bgt {
                  pctStr = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render(pctStr)
              }
          }

          b.WriteString(fmt.Sprintf("%-16s %s  %s%s\n",
              c.Name, barStyled, c.Amount.String(), pctStr))
      }
      return b.String()
  }
  ```

- [ ] Create `internal/tui/audit/tab_budgets.go`:
  ```go
  package audit

  import (
      "fmt"
      "strings"

      "github.com/charmbracelet/bubbles/table"
      "github.com/charmbracelet/lipgloss"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
      "github.com/SamuelDenani/fin-buddy/internal/money"
  )

  func buildBudgetTable(md insights.MonthData) table.Model {
      cols := []table.Column{
          {Title: "CATEGORY",  Width: 16},
          {Title: "BUDGET",    Width: 14},
          {Title: "ACTUAL",    Width: 14},
          {Title: "REMAINING", Width: 14},
          {Title: "STATUS",    Width: 10},
      }

      rows := make([]table.Row, 0, len(md.Budgets))
      for _, b := range md.Budgets {
          remaining := b.Budget - b.Actual
          status := "ok"
          if b.Actual >= b.Budget {
              status = "OVER"
              remaining = b.Actual - b.Budget
              remaining = -remaining // keep negative to show overage
          } else if b.Budget > 0 && int64(b.Actual)*100/int64(b.Budget) >= 80 {
              status = "warn"
          }

          remStr := remaining.String()
          if remaining < 0 {
              remStr = "-" + money.Money(-remaining).String()
          }

          rows = append(rows, table.Row{
              b.Name,
              b.Budget.String(),
              b.Actual.String(),
              remStr,
              status,
          })
      }

      t := table.New(
          table.WithColumns(cols),
          table.WithRows(rows),
          table.WithFocused(false),
          table.WithHeight(20),
      )
      s := table.DefaultStyles()
      s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("240")).BorderBottom(true).Bold(true)
      t.SetStyles(s)
      return t
  }

  func renderBudgetsTabView(m Model) string {
      if m.data == nil {
          return "(loading...)"
      }
      if len(m.data.Budgets) == 0 {
          return "No budgets set for this month. Use `fin budget set` to configure them."
      }
      var b strings.Builder
      b.WriteString(lipgloss.NewStyle().Bold(true).Render(
          fmt.Sprintf("Budget vs actual — %s", m.month)) + "\n\n")
      b.WriteString(m.budgetTable.View())
      return b.String()
  }
  ```

- [ ] Replace stubs in `audit.go`:
  ```go
  func renderCategoriesTab(m Model) string { return renderCategoriesTabView(m) }
  func renderBudgetsTab(m Model) string    { return renderBudgetsTabView(m) }
  ```

- [ ] Run build + tests:
  ```
  cd /home/samuel/code/fin-buddy && go build ./internal/tui/audit/... && go test ./internal/tui/audit/...
  ```
  Expected: `ok github.com/SamuelDenani/fin-buddy/internal/tui/audit`

- [ ] Commit:
  ```
  git add internal/tui/audit/
  git commit -m "feat(audit): categories bar chart + budgets table tabs"
  ```

---

## Task 8: Insights tab — severity colors + AI panel placeholder/hint

**Files:**
- Create: `internal/tui/audit/tab_insights.go`
- Modify: `internal/tui/audit/audit.go` (replace stub)

**Design:**
- Render `insights.Compute(md)` (already stored in `m.computed` after data loads).
- Color by severity: `SevBad` → red (`9`), `SevGood` → green (`10`), `SevNeutral` → default.
- Each insight: bold title on one line, message on the next, blank line between.
- AI panel below a separator line:
  - `opts.AIFetch == nil && !opts.AIEnabled` → "AI insights are disabled. Set `fin config set ai.enabled true` and export ANTHROPIC_API_KEY to enable."
  - `opts.AIEnabled && opts.AIFetch == nil` → "AI is enabled but not wired (Phase 4 not yet installed)." (development state only)
  - `opts.AIFetch != nil && aiStatus == aiIdle` → "Press `a` to fetch AI take for this month."
  - `aiStatus == aiFetching` → spinner text "Fetching AI take..."
  - `aiStatus == aiDone` → render `m.aiResult[m.month]`
  - `aiStatus == aiError` → red "AI error: " + m.aiErr

**Steps:**

- [ ] Create `internal/tui/audit/tab_insights.go`:
  ```go
  package audit

  import (
      "strings"

      "github.com/charmbracelet/lipgloss"
      "github.com/SamuelDenani/fin-buddy/internal/insights"
  )

  var (
      sevBadStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
      sevGoodStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
      sevNeutralStyle = lipgloss.NewStyle()
      titleStyle      = lipgloss.NewStyle().Bold(true)
      dimStyle        = lipgloss.NewStyle().Faint(true)
      separator       = strings.Repeat("─", 60)
  )

  func insightStyle(sev insights.Severity) lipgloss.Style {
      switch sev {
      case insights.SevBad:
          return sevBadStyle
      case insights.SevGood:
          return sevGoodStyle
      default:
          return sevNeutralStyle
      }
  }

  func renderInsightsTabView(m Model) string {
      var b strings.Builder

      b.WriteString(lipgloss.NewStyle().Bold(true).Render("Insights — "+m.month) + "\n\n")

      if m.data == nil {
          b.WriteString("(loading...)")
          return b.String()
      }

      if len(m.computed) == 0 {
          b.WriteString("No data to compute insights from.")
      } else {
          for _, ins := range m.computed {
              sty := insightStyle(ins.Severity)
              b.WriteString(titleStyle.Render(ins.Title) + "\n")
              b.WriteString(sty.Render(ins.Message) + "\n\n")
          }
      }

      b.WriteString(separator + "\n")
      b.WriteString(lipgloss.NewStyle().Bold(true).Render("AI take") + "\n\n")

      switch {
      case m.opts.AIFetch == nil && !m.opts.AIEnabled:
          b.WriteString(dimStyle.Render(
              "AI insights are disabled. Set `fin config set ai.enabled true` and export ANTHROPIC_API_KEY to enable."))

      case m.opts.AIEnabled && m.opts.AIFetch == nil:
          b.WriteString(dimStyle.Render(
              "AI is enabled but the Phase 4 client is not yet wired."))

      case m.opts.AIFetch != nil && m.aiStatus == aiIdle:
          b.WriteString(dimStyle.Render("Press `a` to fetch AI take for this month."))

      case m.aiStatus == aiFetching:
          b.WriteString("Fetching AI take...")

      case m.aiStatus == aiDone:
          if text, ok := m.aiResult[m.month]; ok {
              b.WriteString(text)
          } else {
              b.WriteString(dimStyle.Render("(no result cached)"))
          }

      case m.aiStatus == aiError:
          b.WriteString(sevBadStyle.Render("AI error: " + m.aiErr))
      }

      return b.String()
  }
  ```

- [ ] Replace stub in `audit.go`:
  ```go
  func renderInsightsTab(m Model) string { return renderInsightsTabView(m) }
  ```

- [ ] Add an insights-tab test in `update_test.go`:
  ```go
  func TestInsightsTabRender(t *testing.T) {
      m := seedModel(t)
      m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
      m.computed = insights.Compute(*m.data)
      m.activeTab = tabInsights
      v := m.View()
      if !strings.Contains(v, "Insights") {
          t.Errorf("View() missing 'Insights' heading, got:\n%s", v)
      }
      if !strings.Contains(v, "AI take") {
          t.Errorf("View() missing 'AI take' section, got:\n%s", v)
      }
  }

  func TestInsightsTabAIHint_Disabled(t *testing.T) {
      m := seedModel(t) // opts.AIEnabled=false, AIFetch=nil
      m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
      m.activeTab = tabInsights
      v := m.View()
      if !strings.Contains(v, "disabled") {
          t.Errorf("expected disabled hint in AI panel, got:\n%s", v)
      }
  }

  func TestInsightsTabAIPressA_NoFetch(t *testing.T) {
      m := seedModel(t) // AIFetch == nil
      m.data = &insights.MonthData{Month: "2026-06", Today: "2026-06-21", DaysInMonth: 30}
      m.activeTab = tabInsights
      m2 := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
      // No AIFetch wired — should remain idle, no state change.
      if m2.aiStatus != aiIdle {
          t.Errorf("aiStatus = %v, want aiIdle when AIFetch is nil", m2.aiStatus)
      }
  }
  ```
  Add `"strings"` import at the top of `update_test.go`.

- [ ] Run all tests:
  ```
  cd /home/samuel/code/fin-buddy && go test ./internal/tui/audit/... -v 2>&1 | tail -20
  ```
  Expected: all PASS.

- [ ] Commit:
  ```
  git add internal/tui/audit/
  git commit -m "feat(audit): insights tab — severity colors + AI panel placeholder/hint"
  ```

---

## Task 9: `cli/audit.go` + root registration + TTY guard

**Files:**
- Create: `internal/cli/audit.go`
- Modify: `internal/cli/root.go`

**Interfaces:**
- Produces (contract-exact):
  ```go
  func newAuditCmd() *cobra.Command // "fin audit [--month YYYY-MM]"; registered in root.go
  ```

**Steps:**

- [ ] Create `internal/cli/audit.go`:
  ```go
  package cli

  import (
      "fmt"
      "time"

      tea "github.com/charmbracelet/bubbletea"
      "github.com/spf13/cobra"

      "github.com/SamuelDenani/fin-buddy/internal/tui"
      "github.com/SamuelDenani/fin-buddy/internal/tui/audit"
  )

  func newAuditCmd() *cobra.Command {
      var month string
      c := &cobra.Command{
          Use:   "audit",
          Short: "Browse a month's finances in a full-screen TUI",
          Long:  "Five-tab terminal viewer: heatmap, transactions, categories, budgets, insights. Read-only.",
          Args:  cobra.NoArgs,
          RunE: func(cmd *cobra.Command, args []string) error {
              if !tui.IsInteractive() {
                  return fmt.Errorf("fin audit requires an interactive terminal (stdout is not a TTY)")
              }

              if month == "" {
                  month = currentMonth()
              } else {
                  if err := validateMonth(month); err != nil {
                      return err
                  }
              }

              todayStr := today()

              // When viewing a past month, pass that month's last day as today so
              // pace/burndown read as a completed month.
              effectiveToday := todayStr
              if month < todayStr[:7] {
                  t, err := time.Parse("2006-01", month)
                  if err != nil {
                      return fmt.Errorf("parsing month: %w", err)
                  }
                  lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
                  effectiveToday = lastDay.Format("2006-01-02")
              }

              m := audit.New(app.Store, month, effectiveToday, audit.Options{
                  AIEnabled: app.Cfg.AIEnabled(),
                  AIFetch:   nil, // Phase 4 wires this
              })

              _, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
              return err
          },
      }
      c.Flags().StringVarP(&month, "month", "m", "", "month to view YYYY-MM (default: current month)")
      return c
  }
  ```

- [ ] Add `newAuditCmd()` to `root.go`'s `AddCommand` list:
  ```go
  root.AddCommand(
      newConfigCmd(),
      newMethodCmd(),
      newCategoryCmd(),
      newAddCmd(),
      newListCmd(),
      newTxCmd(),
      newInstallmentCmd(),
      newRecurringCmd(),
      newSyncCmd(),
      newBudgetCmd(),
      newDiagCmd(),
      newInvoiceCmd(),
      newAuditCmd(), // Phase 3
  )
  ```

- [ ] Build the entire project:
  ```
  cd /home/samuel/code/fin-buddy && go build ./...
  ```
  Expected: no errors.

- [ ] Run all tests:
  ```
  cd /home/samuel/code/fin-buddy && go test ./...
  ```
  Expected: all packages pass.

- [ ] Verify the command is registered:
  ```
  cd /home/samuel/code/fin-buddy && go run . --help 2>&1 | grep audit
  ```
  Expected output contains:
  ```
    audit       Browse a month's finances in a full-screen TUI
  ```

- [ ] Verify TTY guard fires on non-TTY:
  ```
  cd /home/samuel/code/fin-buddy && go run . audit 2>&1 < /dev/null | grep "not a TTY"
  ```
  Expected: output contains `stdout is not a TTY` (or the exact error string from the command).
  Note: if piping through a subshell, check that `IsInteractive()` correctly detects the non-TTY condition. If the test environment itself is a TTY, use:
  ```
  go run . audit < /dev/null > /tmp/out.txt 2>&1; cat /tmp/out.txt | grep -i "tty"
  ```

- [ ] Commit:
  ```
  git add internal/cli/audit.go internal/cli/root.go
  git commit -m "feat(cli): fin audit command + root registration + TTY guard"
  ```

---

## Self-Review

### Spec coverage

| Requirement | Covered |
|---|---|
| Tab 1 Heatmap trailing-12mo grid | Task 5 |
| Tab 1 `t` toggle count/spend | Task 4 (Update) + Task 5 (render) |
| Tab 1 `enter` → Transactions filtered | Task 4 (Update) + Task 6 (txTable rebuild) |
| Tab 2 Transactions bubbles/table, scrollable | Task 6 |
| Tab 3 Categories bars + budget % | Task 7 |
| Tab 4 Budgets table (category/budget/actual/remaining/status) | Task 7 |
| Tab 5 Insights severity colors | Task 8 |
| Tab 5 AI panel placeholder / hint / disable message | Task 8 |
| `a` key async AIFetch tea.Cmd | Task 4 (Update) |
| AI result cached per month | Task 4 (aiResult map) |
| `1`–`5`, Tab, Shift-Tab switching | Task 4 |
| `←/→` month navigation | Task 4 |
| `q`/`esc` quit | Task 4 |
| `?` help toggle | Task 4 |
| Shared current-month state | Task 4 (single `m.month`) |
| Stale dataLoadedMsg discarded | Task 4 |
| `BuildMonthData` assembler | Task 3 |
| TrailingAvg from 3 prior months | Task 3 |
| Top 5 expenses sorted in Go | Task 3 |
| effectiveToday past-month last-day | Task 3 + Task 9 |
| `config.AIEnabled()` | Task 2 |
| bubbletea/bubbles/lipgloss direct deps | Task 1 |
| TTY guard in `cli/audit.go` | Task 9 |
| Registered in `root.go` | Task 9 |
| Integer cents everywhere | All tasks — `money.Money` used for all amounts; `.String()` only in render |
| Errors wrapped with `%w` | All `fmt.Errorf` calls in assembler + command |
| No writes from audit | Read-only: no `CreateTransaction`/`Update`/`Delete` calls anywhere in `tui/audit` |
| Phase 4 seam: `AIFetch` callback nil in Phase 3 | `newAuditCmd` passes `AIFetch: nil` |

### Placeholders check

None. Every task includes real Go code for every file it creates or modifies, real `go test` / `go build` commands, and real expected output. No "TBD", "similar to above", or "render the table" stubs remain in the final state — each stub is explicitly replaced by the task that owns it (Tasks 6/7/8 replace the Task 5 stubs; Task 6 replaces the Task 4 `buildTxTable` stub).

### Type consistency vs contract

| Contract signature | Plan produces |
|---|---|
| `AIFetch func(md insights.MonthData, ins []insights.Insight) (string, error)` | Exact — `audit.go` Task 1 |
| `type Options struct { AIEnabled bool; AIFetch AIFetch }` | Exact — `audit.go` Task 1 |
| `func New(st *store.Store, month, today string, opts Options) Model` | Exact — `audit.go` Task 1 |
| `func (m Model) Init() tea.Cmd` | Exact — calls `loadDataCmd` |
| `func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd)` | Exact — returns `(tea.Model, tea.Cmd)` |
| `func (m Model) View() string` | Exact |
| `func BuildMonthData(st *store.Store, month, today string) (insights.MonthData, error)` | Exact — `assembler.go` Task 3 |
| `func newAuditCmd() *cobra.Command` | Exact — `cli/audit.go` Task 9 |
| `func (c *Config) AIEnabled() bool` | Exact — `config.go` Task 2 |

### Layering invariants

- `internal/insights` imports nothing from `store` or `tui/audit`. The assembler in `tui/audit` is the only place that calls `store.*` and passes results to `insights.*`. Confirmed: no `store` import in any `tab_*.go` or `heatmap.go` file (only `tab_transactions.go` and `tab_budgets.go` use `store` types, and only for calling `ListTransactions` from the model's `st` field).
- `internal/ai` is not imported anywhere in Phase 3. The `AIFetch` function type is defined in `tui/audit` — Phase 4 constructs a closure that wraps `ai.Client.Summarize` and passes it in.
