# Design: `fin audit`, budget alerts, AI insights

Date: 2026-06-21
Status: Approved (pre-implementation)

## Goal

Make the user's financial history *click* — coming from spreadsheets, they want to
see what they've already entered, compare across time at a glance, and be made to
*think about their money*. Three deliverables:

1. **`fin audit`** — a full-screen terminal UI (Bubble Tea) to browse a month's
   history across five tabs, anchored by a GitHub-style daily activity heatmap.
2. **Budget alerts** — a new config `budgetAlertThreshold` that warns when a newly
   registered expense pushes a category past its monthly budget threshold.
3. **AI insights** — an opt-in, on-demand Anthropic call from the Insights tab that
   layers an honest narrative on top of locally-computed insights.

A hard rule across all three: **the voice is honest, not flattering.** Bad signals
get a blunt, slightly uncomfortable line; good signals get genuine warmth; neutral
signals are factual. No corporate cheer, no hedging.

## Non-negotiables (inherited from project spec)

- Integer cents everywhere. No float touches money.
- No network on the hot path. The AI call is on-demand only, never at startup.
- CLI and TUI produce identical results. `fin audit` is **read-only**, so there is
  no write path to diverge.
- Fast startup. The TUI loads data lazily per tab / per month.

---

## Architecture

### New packages and their boundaries

#### `internal/insights` — pure computation + tone
No I/O. Takes plain data structs (assembled from the store), returns computed
results. This is the single home for the honest-tone copy, so the CLI budget alert
and the TUI Insights tab speak the same voice.

```go
type Severity int // SevGood, SevBad, SevNeutral

type Insight struct {
    Kind     string   // "pace", "movers", "burn_down", ...
    Severity Severity // drives tone copy AND render color
    Title    string
    Message  string   // tone already applied
}

// Compute returns the deterministic insight set for a month, in display order.
func Compute(in MonthData) []Insight

// BudgetAlert formats the CLI alert line (nil when not past threshold).
func BudgetAlert(category string, month string, budget, actual money.Money, thresholdPct int) *string
```

`MonthData` is a plain struct the store layer fills: current-month category totals,
budgets, cashflow, prior-month totals (for MoM), committed totals (recurring +
installment), upcoming-30d totals, per-day stats, and trailing-3-month category
averages (for anomalies). `insights` does no DB work — it is fully unit-testable
with table-driven tests and integer cents.

#### `internal/ai` — Anthropic wrapper
Wraps `github.com/anthropics/anthropic-sdk-go`. Two responsibilities behind an
interface so tests use a fake (no live calls in tests):

```go
type Summarizer interface {
    Summarize(ctx context.Context, c Context) (string, error)
}

// ContextBuilder is the expansion seam. v1 builds aggregates-only; widening to
// transaction titles or full transactions is a change to this one function.
func BuildContext(md insights.MonthData, ins []insights.Insight) Context
```

- Model: default `claude-haiku-4-5`, overridable via config `ai.model`.
- Auth: `ANTHROPIC_API_KEY` from the environment only. **Never stored in the DB.**
- Request: small output cap (~1–2k tokens), non-streaming (output is short).
  Honest-tone rule injected via the system prompt. No thinking config on the default
  `claude-haiku-4-5` (Haiku 4.5 does not support adaptive thinking / effort — those
  are 4.6+); if `ai.model` is overridden to a 4.6+ model, adaptive thinking may be
  enabled there.
- Privacy (v1): **aggregates only** — category totals, budget vs actual, cashflow,
  MoM movers, committed-vs-discretionary, upcoming totals. No individual
  transactions, titles, notes, or payment methods leave the machine.

#### `internal/tui/audit` — the Bubble Tea program
First full interactive TUI in the project (existing TUI is Huh forms only). Standard
Elm architecture: `Model` / `Update` / `View`. Promotes `bubbletea`, `bubbles`,
`lipgloss` from indirect to direct dependencies. Charts are hand-rendered with
lipgloss (heatmap grid + category bars); `asciigraph` is **not** added in this phase.

#### `internal/cli/audit.go` — the command
`fin audit [--month YYYY-MM]`. Defaults to the current month. TTY-guarded: when
stdout is not a TTY it returns an error (a viewer has no fallback form). Registered
in `root.go` alongside the existing commands.

### Store additions (`internal/store`)

- `DailyActivity(from, to string) ([]DayStat, error)` where
  `DayStat{Date string; Count int; Total money.Money}` — drives the heatmap. Counts
  and sums **expenses** grouped by `date` over the range.
- `CategoryBudgetActual(categoryID int64, month string) (budget, actual money.Money, ok bool, err error)`
  — single-category lookup for the budget alert (`BudgetVsActual` returns all
  categories; the alert needs just one). `ok=false` when no budget is set.
- Small new queries for insight aggregates: prior-month category totals (MoM),
  committed totals (sum of recurring + installment obligations), upcoming-30d totals.
  Reuse existing `CategoryTotals`, `Cashflow`, `BudgetVsActual` for the rest.
- A `MonthData` assembler that calls the above and returns the `insights.MonthData`
  struct. Lives in the `audit` layer (not `store`), so `store` keeps returning
  primitives and `insights` stays pure — the assembler is the only place that knows
  both.

### Config additions (`internal/config`)

Add two keys to `defaults`:

```go
KeyBudgetAlertThreshold = "budgetAlertThreshold" // default "80"
KeyAIModel              = "ai.model"             // default "claude-haiku-4-5"
```

Accessors: `BudgetAlertThreshold() int` (parse, fall back to 80 on garbage),
`AIModel() string`. `cli/config.go set` gains validation: `budgetAlertThreshold`
must parse as an integer in `0..1000` (0 disables; >100 is allowed for
"alert only once well over").

---

## Feature detail

### `fin audit` TUI

Five tabs, **one shared current-month state** the whole UI tracks.

```
[1] Heatmap   [2] Transactions   [3] Categories   [4] Budgets   [5] Insights
```

**Global keys**
- `1`–`5`, `Tab` / `Shift-Tab` — switch tab.
- `←` / `→` — previous / next month (moves the shared month; every tab re-reads).
- `q` / `esc` — quit. `?` — toggle help overlay.

**Tab 1 — Heatmap.** Trailing-12-month GitHub-style grid (weekday rows, week
columns), current month's cells highlighted. `t` toggles the metric between
**transaction count per day** and **total spend per day**. Intensity buckets (5
levels) with a legend. `enter` on the focused day jumps to the Transactions tab
filtered to that day.

**Tab 2 — Transactions.** `bubbles/table` of the current month's transactions
(date, type, signed amount, category, title, method). Scrollable.

**Tab 3 — Categories.** Per-category spend bars for the month; when a budget exists,
show percent-of-budget used.

**Tab 4 — Budgets.** Budget-vs-actual table for the month (category, budget, actual,
remaining, status) — the `budget status` view, in the TUI.

**Tab 5 — Insights.** The 10 deterministic insights, each colored by severity:

1. **Pace & projection** — days elapsed, spent so far, projected month-end vs last month.
2. **Month-over-month movers** — biggest category swings vs prior month.
3. **Budget burn-down** — per category: % used, days left, daily allowance remaining.
4. **Committed vs discretionary** — share of spend locked by recurring + installments.
5. **Top transactions** — largest single spends this month.
6. **Anomaly flags** — categories far above their trailing 3-month average.
7. **Cashflow / savings rate** — net + % of income kept.
8. **Upcoming commitments** — installment parcels + recurring due in the next 30 days.
9. **Day-of-week patterns** — where spend concentrates across the week.
10. **No-spend streaks** — longest / current run of zero-expense days.

`a` fetches the AI take for the current month: an async `tea.Cmd` calls
`ai.Summarizer.Summarize`, the result message updates the model, and it is cached
in-memory per month so re-viewing does not re-bill. Gated on `ai.enabled=true` and
`ANTHROPIC_API_KEY` present; otherwise the panel shows how to enable it. The AI panel
renders below the local insights.

### Budget alerts

- After an expense is written in `cli/add.go createOneOff`, call a helper that looks
  up `CategoryBudgetActual(categoryID, month)`. If a budget exists and the new
  running total ≥ `budgetAlertThreshold` %, print `insights.BudgetAlert(...)` to
  **stderr** (so it never pollutes machine-readable stdout).
- Two tones:
  - approaching — `You've used 84% of the Food budget for June — R$ 64 left`
  - over — `Over the Food budget for June — 118% used, R$ 90 past`
- Fires **every time** an expense lands in an already-past-threshold category (no
  crossing-state tracked — the nagging is intentional).
- **One-off expenses only** for v1. Installments (future-dated parcels) and
  recurring/sync are bulk/scheduled, not the interactive "I just spent this" moment;
  deferred.

### AI insights (recap)

On-demand from the Insights tab (`a`). Aggregates-only payload via `BuildContext`
(expansion seam). Default model `claude-haiku-4-5`. Honest tone in the system prompt.
Result is anomalies + one concrete suggestion in the user's voice, rendered under the
deterministic insights.

---

## Tone specification

Single source: `internal/insights`. Each insight carries a `Severity`; the message
template is chosen by severity:

- **Bad** — direct and a little uncomfortable. State the number and the consequence.
  ("You're on track to blow past last month by 18%. That's R$ 940 you didn't plan.")
- **Good** — genuine, specific warmth. ("Saved 32% this month. That's real — keep it.")
- **Neutral** — plain fact, no spin.

No emoji-driven faux-cheer, no "Great job!" filler, no hedging ("you might want to
consider..."). The AI system prompt restates this rule verbatim.

---

## Testing strategy

- **`insights`** — table-driven unit tests. Pure functions, integer cents,
  deterministic. Cover severity thresholds and both tone branches per insight, plus
  `BudgetAlert` (no budget, under, approaching, over).
- **`store`** — query tests against a temp SQLite DB (existing pattern in
  `store/*_test.go`). Cover `DailyActivity` (empty days, multiple per day) and
  `CategoryBudgetActual` (no budget, exact threshold, over).
- **`ai`** — `Summarizer` interface with a fake; assert `BuildContext` emits
  aggregates only (no titles/notes/methods). No live API calls.
- **`tui/audit`** — `Update` tests feeding key messages (tab switch, month nav,
  metric toggle, AI trigger) and asserting model-state transitions; a `View` smoke
  test on a seeded model.
- **`config`** — threshold parsing + `set` validation (garbage, negative, in-range,
  >100).

---

## Dependencies

- Promote to direct: `github.com/charmbracelet/bubbletea`,
  `github.com/charmbracelet/bubbles`, `github.com/charmbracelet/lipgloss`.
- Add: `github.com/anthropics/anthropic-sdk-go`.
- Not added: `asciigraph` (heatmap + bars are hand-rendered).

---

## Implementation phasing

Each phase is independently shippable and testable.

1. **Config + budget alert** — add `budgetAlertThreshold` / `ai.model` keys +
   validation; `CategoryBudgetActual`; `insights.BudgetAlert`; hook into
   `createOneOff`. Smallest, no TUI.
2. **Store queries + `insights` package** — `DailyActivity`, MoM/committed/upcoming
   aggregates, `MonthData` assembler, `insights.Compute`, full unit tests.
3. **`fin audit` TUI** — Bubble Tea program, 5 tabs, heatmap, tables, bars, month
   nav, help. Wires Phase-2 data in.
4. **AI panel** — `internal/ai`, context builder, async `tea.Cmd`, in-memory cache,
   gating, render under local insights.

## Out of scope (explicitly deferred)

- Budget alerts on installment / recurring / sync paths.
- AI payloads beyond aggregates (titles, full transactions) — the seam exists; the
  policy does not change yet.
- Editing/writing from `fin audit` (read-only viewer).
- `asciigraph` / richer chart types.
