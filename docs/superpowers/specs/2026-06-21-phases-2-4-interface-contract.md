# Phases 2–4 — Interface Contract

Date: 2026-06-21
Status: Authoritative for the Phase 2/3/4 plans.

This pins the exact public Go types and signatures the three plans share, so the
plans can be written in parallel without drift. **Implementers must match these
signatures exactly.** Internals (per-insight thresholds, render details) are the
plans' job. Parent design: `2026-06-21-fin-audit-insights-design.md`.

## Layering (who imports whom)

```
money  ←  insights (pure: money, fmt, time, sort, strings only — NO store import)
money  ←  store    (DB rows; returns its own structs)
insights, store, config, bubbletea/...  ←  tui/audit (assembler + TUI; knows all)
insights  ←  ai (context types reuse insights structs)
ai, audit, config  ←  cli/audit.go (wires the AI hook into the TUI)
```

`insights` stays pure and store-independent: it takes plain data structs. The
**audit layer** (Phase 3) holds the assembler that calls `store` and fills
`insights.MonthData`. `ai` (Phase 4) is injected into the TUI via a callback so
`tui/audit` never imports `ai`.

Dependency chain for **execution**: Phase 2 → Phase 3 → Phase 4 (each needs the
prior). Within a phase, independent tasks may run in parallel.

---

## Phase 2 — `internal/insights` (extend) + `internal/store`

### insights — types (add to the existing package)

```go
type Severity int

const (
	SevNeutral Severity = iota
	SevGood
	SevBad
)

// Insight is one computed, tone-applied observation for display.
type Insight struct {
	Kind     string   // stable id (see kinds below)
	Severity Severity // drives tone copy AND render color
	Title    string
	Message  string   // honest tone already applied
}

// Plain input rows (the audit-layer assembler fills these from store results).
type CatAmount struct {
	Name   string
	Amount money.Money
}

type CatBudget struct {
	Name   string
	Budget money.Money
	Actual money.Money
}

type DayStat struct {
	Date  string      // YYYY-MM-DD
	Count int
	Total money.Money // expense total that day
}

type TxBrief struct {
	Title  string
	Amount money.Money
	Date   string // YYYY-MM-DD
}

// MonthData is the full deterministic-insight input for one month.
type MonthData struct {
	Month       string      // YYYY-MM
	Today       string      // YYYY-MM-DD; viewing a past month -> pass that month's last day
	DaysInMonth int
	Income      money.Money
	Expense     money.Money
	Categories  []CatAmount // this month, expense, desc by amount
	Prior       []CatAmount // prior month, expense (for MoM movers)
	Budgets     []CatBudget // budgets set for this month + their actuals
	Committed   money.Money // recurring+installment expense landing in this month
	Upcoming30  money.Money // committed expense due (Today, Today+30d]
	Days        []DayStat   // this month, per day (zero-days may be omitted)
	TrailingAvg []CatAmount // per-category mean monthly expense over the trailing 3 months
	Top         []TxBrief   // largest single expenses this month, desc (cap 5)
}
```

### insights — function

```go
// Compute returns the deterministic insight set for a month, in a stable
// display order. Pure. Existing BudgetAlert stays as-is.
func Compute(md MonthData) []Insight
```

**The 10 insight Kinds** (the Phase-2 plan defines each one's threshold, severity
rule, and honest good/bad/neutral copy):
`pace`, `movers`, `burndown`, `committed`, `top`, `anomaly`, `savings`,
`upcoming`, `dow`, `streak`. Tone rule (binding): bad → blunt/uncomfortable;
good → genuine warmth; neutral → factual. No emoji, no cheer.

### store — additions

```go
// DayStat mirrors insights.DayStat shape but is store-owned (no insights import
// in store). The audit assembler maps store.DayStat -> insights.DayStat.
type DayStat struct {
	Date  string
	Count int
	Total money.Money
}

// DailyActivity returns per-day expense count and total over [from,to]
// inclusive (YYYY-MM-DD), ordered by date ascending. Days with no expense are
// omitted.
func (s *Store) DailyActivity(from, to string) ([]DayStat, error)

// CommittedExpense sums expense transactions in [from,to] that are tied to an
// installment or a recurring rule (installment_id IS NOT NULL OR recurring_id
// IS NOT NULL). Used for both committed-this-month and upcoming-30d (call with
// the appropriate window).
func (s *Store) CommittedExpense(from, to string) (money.Money, error)
```

Everything else reuses existing store methods: `CategoryTotals(from,to,type)`,
`Cashflow(from,to)`, `BudgetVsActual(month)`, `ListTransactions(TxFilter)`.

---

## Phase 3 — `internal/tui/audit` + `internal/cli/audit.go`

### audit — assembler

```go
// BuildMonthData calls store and assembles the insights input for a month.
// today is normally the real today; when month is in the past, pass that
// month's last day so pace/burndown read as a completed month.
func BuildMonthData(st *store.Store, month, today string) (insights.MonthData, error)
```

### audit — Bubble Tea model

```go
// AIFetch fetches an AI narrative for the given month data + computed insights.
// Returns the text or an error. nil AIFetch => AI disabled in the UI.
type AIFetch func(md insights.MonthData, ins []insights.Insight) (string, error)

type Options struct {
	AIEnabled bool    // config ai.enabled — controls hint vs. active panel
	AIFetch   AIFetch // nil unless Phase 4 wired it
}

func New(st *store.Store, month, today string, opts Options) Model

func (m Model) Init() tea.Cmd
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd)
func (m Model) View() string
```

Tabs (shared current-month state): `1` Heatmap, `2` Transactions, `3`
Categories, `4` Budgets, `5` Insights. Keys: `1`–`5`, `Tab`/`Shift-Tab` switch;
`←/→` change month; `t` toggle heatmap count↔spend; `enter` on a heatmap day →
Transactions filtered to it; `a` (Insights tab) fetch AI; `q`/`esc` quit; `?`
help. Heatmap = trailing-12mo grid, hand-rendered with lipgloss; tables via
`bubbles/table`; category bars hand-rendered. Insights tab renders
`insights.Compute(...)` colored by `Severity`; the AI panel renders below.

### cli — command

```go
func newAuditCmd() *cobra.Command // "fin audit [--month YYYY-MM]"; registered in root.go
```

TTY-guarded: not a TTY → error (no fallback form). In Phase 3, `newAuditCmd`
constructs `audit.New(..., audit.Options{AIEnabled: cfg.AIEnabled(), AIFetch: nil})`.
Promote `bubbletea`, `bubbles`, `lipgloss` to direct deps.

(Note: `config` exposes `ai.enabled` via an `AIEnabled() bool` accessor — Phase 3
adds it if absent, mirroring the existing `InputCentsMode()` pattern.)

---

## Phase 4 — `internal/ai` + wire into the TUI

### ai — types and client

```go
// Context is the aggregates-only payload sent to the model (the expansion seam:
// widening to titles/full transactions is a change to BuildContext alone).
type Context struct {
	Month      string
	Income     money.Money
	Expense    money.Money
	Categories []insights.CatAmount
	Budgets    []insights.CatBudget
	Committed  money.Money
	Upcoming30 money.Money
	Insights   []insights.Insight // deterministic insights, for grounding
}

// BuildContext assembles the aggregates-only payload. No transaction titles,
// notes, or payment methods.
func BuildContext(md insights.MonthData, ins []insights.Insight) Context

type Summarizer interface {
	Summarize(ctx context.Context, c Context) (string, error)
}

// Client wraps the Anthropic Go SDK.
func NewClient(model string) (*Client, error) // key from ANTHROPIC_API_KEY; error if unset
func (c *Client) Summarize(ctx context.Context, c Context) (string, error)
```

### Anthropic Go SDK facts (authoritative — from the claude-api skill)

- Module: `github.com/anthropics/anthropic-sdk-go` (`go get` it).
- Client: `anthropic.NewClient()` reads `ANTHROPIC_API_KEY`; `NewClient` here
  must error if the env var is empty.
- Default model: config `ai.model`, default `claude-haiku-4-5`. Constant
  `anthropic.ModelClaudeHaiku4_5_20251001` exists, but pass the **config string**
  to `MessageNewParams.Model` (so `ai.model` override works).
- Request shape:
  ```go
  resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
      Model:     anthropic.Model(modelString),
      MaxTokens: 1024,
      System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
      Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(payloadJSON))},
  })
  ```
- **No `Thinking` field on Haiku 4.5** (adaptive thinking is 4.6+; would error).
  Omit it. Non-streaming is fine (output ~1k tokens).
- Read text: iterate `resp.Content`, type-switch `block.AsAny().(anthropic.TextBlock)`, collect `.Text`.
- System prompt carries the honest-tone rule verbatim.
- Tests: use the `Summarizer` interface with a fake; **no live API calls in tests**.

### Wiring

`cli/audit.go` (modified in Phase 4): when `cfg.AIEnabled()` and
`ANTHROPIC_API_KEY` is set, construct `ai.NewClient(cfg.AIModel())` and pass an
`audit.AIFetch` closure into `audit.Options` that calls `BuildContext` then
`Summarize`. Otherwise pass `AIFetch: nil` (UI shows the enable hint). The TUI
fetches via an async `tea.Cmd`, caches the result per month in the model, and
renders it under the deterministic insights.

---

## Cross-phase invariants

- Integer cents everywhere; no float touches money.
- Errors wrapped with `%w`.
- No comments unless a non-obvious WHY.
- `gofmt`-clean; standard Go layout; follow existing patterns (`newTestStore(t)`
  for store tests; table-driven tests; `money.Money.String()` only at display).
- Honest, not-flattering tone in every user-facing string; no emoji.
