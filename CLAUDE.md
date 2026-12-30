# Personal Finance CLI — Project Spec

## What this is

A personal finance manager that lives in the terminal. CLI-first with a TUI
fallback: if a command is missing required args, spawn a TUI form pre-filled
with whatever args were passed. Built for speed, predictability, and staying
in the terminal.

## Stack

- **Go** (latest stable)
- **Cobra** — CLI commands/args
- **Charm Bubble Tea** — TUI runtime (Elm architecture)
- **Charm Huh** — TUI forms (the CLI→TUI fallback layer)
- **Charm Lip Gloss** — styling
- **Charm Bubbles** — prebuilt components (table, spinner, viewport)
- **modernc.org/sqlite** — pure-Go SQLite, no CGo
- **asciigraph** — terminal charts (evaluate alternatives later)

## Core principle: integer money

All money is `int64` cents. Never float, anywhere.
- Parse `"50.00"` / `"50,00"` → `5000` at input boundary only.
- App internals see integers only.
- SQLite column type `INTEGER`.
- Format back to string only at display boundary.

```go
type Money int64

func ParseMoney(s string, centsMode bool) (Money, error) // "50,00" -> 5000
func (m Money) String() string                           // 5000 -> "R$ 50,00"
```

`centsMode` comes from config `inputCurrencyCents`: when true a bare integer is
read as cents (`5` → R$ 0,05, `500` → R$ 5,00); input with a separator (`5,00`)
is always parsed as a decimal amount.

## One core, thin doors

Every action is a tool in `internal/core` (`tools.go` is the list). The CLI and
the TUI translate input into a `Call` and show the `Reply`; they hold no rule
and cannot import `internal/store`, which a test enforces.

- A write runs in one transaction with its event (`events` table: who, which
  tool, before, after). If either fails, neither stays.
- The door sets the actor. It is never part of a tool's input.
- Amounts enter the core as decimal text (`"32.50"`). `inputCurrencyCents` is a
  keyboard habit and stays in the CLI.
- Categories and payment methods go by name, never by id.
- `internal/server` serves the core over HTTP and `internal/remote` is a Caller
  that uses it. A repeated write with the same `Idempotency-Key` happens once.
- The chat comes in through `internal/server/mcp.go`, built from the core's list.
  What it may do is each tool's `Audience`, and a test holds the exact list. It
  sees totals, never entries or per-category numbers it did not record.
- `internal/cli/testdata/session.golden` records what a long session prints.
  Update it (`go test ./internal/cli -run Session -update`) only when the
  output is meant to change, and read the diff.

## CLI → TUI fallback pattern

```
fin add expense --amount 50 --category food --title "lunch"
-> all required args present: write directly, no TUI

fin add expense --amount 50
-> missing fields: spawn Huh form with amount=50 pre-filled
```

Required fields per command drive the fallback. For `add expense`/`add income`
they are `amount`, `category`, `title`; `date` defaults to today and `card`
(payment method) defaults from config. When stdout is not a TTY, missing
required fields produce an error listing the flags instead of launching a form.

Each command defines its required fields. A shared helper checks which are
missing and launches a Huh form seeded with provided values. Form completion
produces the same struct a fully-specified CLI call would.

## Features

### Transactions
- Types: income, expense (NO transfer — this is a tracker, not a bank)
- Fields: amount, type, category, title, note?, date, payment method, tags
- `title` is the short label ("Takeout food"); `note` is a rarely-used long
  observation. Amount is positive; `type` gives direction.

### Installments
- **Created through the expense flow**, not a separate command:
  `fin add expense --parcels N` (credit card), or pick "Installments" in the
  `fin add expense` form. Managed afterwards with `fin installment ls/show/pay/edit/rm`.
- Stored as parent record + N child transactions (credit payment only)
- Remainder distribution: `base = total/n`, `rem = total%n`,
  first `rem` parcels get `base+1`. Sum of parcels MUST equal total.
- Projected across future months; per-child `paid_at`. Editing total/n
  redistributes across UNPAID parcels only.

### Payment methods (was "accounts")
- Records HOW a spend was paid: `name` + `kind` (cash | debit | pix | credit).
  No manual balance tracking in v1 — balances are derived if ever needed.
- Credit methods carry `closing_day` / `due_day` (stored now for later
  diagnostics; no fatura projection yet).
- `kind == credit` is what unlocks installments.
- Future: Nubank sync (unofficial API, Go client — separate phase).

### Categories & tags
- Categories for budgeting/grouping (required on every transaction)
- Tags for flexible cross-cutting filters (e.g. "travel"). Schema exists now;
  the tag CLI is deferred.

### Budgets
- Per category, per month
- Diagnostics compare actual vs budget

### Settings (two separate concerns — do NOT conflate)

**1. App config** — static key/value preferences
- `currency`, `inputCurrencyCents`, `default_method`, `fiscal_start`,
  `ai.enabled`
- cached in memory on startup

**2. Recurring rules** — scheduled transaction generators

Created through the add flow (`fin add expense --recurring` /
`fin add income --recurring`, or the "Recurring" choice in the form), then
managed with `fin recurring ls/pause/resume/rm`.

```
recurring: id, type, amount, category_id, method_id?, title, note?,
           frequency (weekly|monthly|yearly),
           day_of_month?, day_of_week?, month_of_year?,
           start_date, end_date?, active, last_materialized
```

- Materialize due transactions on `fin sync`; at launch only print a hint
  ("N due") without writing, to keep startup fast.
- Idempotent: `UNIQUE(recurring_id, occurrence_date)` makes double-insert
  structurally impossible. This is the source of predictable behavior.
- Overdue rules generate every missed occurrence (a true catch-up ledger).

### Charts
- Spending over time
- Category breakdown
- Cashflow (income vs expense)

### AI diagnostics
- Send a period's transactions as context to Anthropic API
- Ask for insights, anomalies, budget suggestions
- Toggleable via config; off by default

## Data model

Authoritative schema lives in `internal/store/migrations/`. Summary:

```
payment_methods   id, name, kind, closing_day?, due_day?, active, created_at
categories        id, name, kind, created_at
tags              id, name
transactions      id, type, amount, category_id, method_id?, title, note?,
                  date, installment_id?, parcel_no?, paid_at?,
                  recurring_id?, occurrence_date?, created_at
                  UNIQUE(recurring_id, occurrence_date)   -- idempotency net
transaction_tags  transaction_id, tag_id   (join)
installments      id, total, n_parcels, category_id, method_id, title, note?,
                  start_date, created_at
recurring         (see Settings above)
budgets           id, category_id, amount, month   UNIQUE(category_id, month)
config            key, value
events            id, at, actor, tool, target, before?, after?
receipts          key, at, request, reply   -- first reply per Idempotency-Key
```

Indexes: `transactions(date)`, `transactions(category_id)`,
`transactions(method_id)`, `transactions(installment_id)`.

## Non-negotiables

- Integer cents everywhere. No floats touching money.
- Recurring materialization is idempotent.
- Installment parcels always sum to exact total.
- Fast startup, no network on the hot path (AI/Nubank are opt-in).
- CLI and TUI paths produce identical results.

## Code style

- No comments unless explaining non-obvious WHY.
- Standard Go project layout.
- Errors wrapped with context.
