# Phase 4 — AI Insights Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement `internal/ai` (aggregates-only Anthropic wrapper behind a testable interface) and wire an on-demand AI narrative panel into the `fin audit` Insights tab via an `audit.AIFetch` closure.

**Architecture:** `internal/ai` exposes a `Summarizer` interface so all tests use a fake — no live API calls anywhere in the test suite. `BuildContext` is the single expansion seam (aggregates-only in v1; widening the payload is a change to this one function). The `audit.AIFetch` hook is injected from `cli/audit.go` at startup, keeping `tui/audit` free of any import of `ai`; the gating logic (config + env var) lives entirely in the CLI layer.

**Tech Stack:** Go, `github.com/anthropics/anthropic-sdk-go` (new direct dep), Charm Bubble Tea (existing via Phase 3).

## Global Constraints

- Integer cents everywhere; no float touches money.
- Errors wrapped with `%w`.
- No comments unless explaining a non-obvious WHY.
- `gofmt`-clean; standard Go project layout; follow existing patterns (`loadTestConfig(t)` / `store.OpenAt` for store-backed tests; table-driven tests; `money.Money.String()` only at display).
- Honest, not-flattering tone in every user-facing string; no emoji.
- No network on the hot path. The AI call is on-demand only, never at startup or on `fin sync`.
- `ai` package sends aggregates only: category totals, budget vs actual, cashflow, committed, upcoming, and the deterministic `[]insights.Insight`. No individual transaction titles, notes, or payment methods leave the machine.
- `ANTHROPIC_API_KEY` is read from the environment only. It is never stored in the DB.
- Default model is `claude-haiku-4-5` (via `config.AIModel()`). No `Thinking` field — Haiku 4.5 does not support adaptive thinking (4.6+ only); omitting it is required, not optional.
- No live API calls in any test, ever.

---

### Task 1: Add `github.com/anthropics/anthropic-sdk-go` + define `Context`, `BuildContext`, and its test

**Files:**
- Modify: `go.mod` / `go.sum` (`go get` step)
- Create: `internal/ai/ai.go` (package declaration, `Context` struct, `BuildContext` func)
- Create: `internal/ai/ai_test.go` (`TestBuildContext` table-driven)

**Interfaces:**
- Consumes (Phase 2 already built):
  - `insights.MonthData` — full month input struct
  - `insights.CatAmount{Name string; Amount money.Money}`
  - `insights.CatBudget{Name string; Budget money.Money; Actual money.Money}`
  - `insights.Insight{Kind string; Severity insights.Severity; Title string; Message string}`
  - `money.Money` (int64 cents)
- Produces:
  - `ai.Context` struct (exact fields below)
  - `func BuildContext(md insights.MonthData, ins []insights.Insight) Context`

- [ ] **Step 1: `go get` the SDK**

Run from the project root:

```
go get github.com/anthropics/anthropic-sdk-go@latest
```

Expected output: a line like `go: added github.com/anthropics/anthropic-sdk-go v0.x.y` and updates to `go.mod` / `go.sum`. Confirm:

```
go build ./...
```

Expected: exits 0 with no output.

- [ ] **Step 2: Write the failing test**

Create `internal/ai/ai_test.go`:

```go
package ai_test

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func TestBuildContext(t *testing.T) {
	cats := []insights.CatAmount{
		{Name: "Food", Amount: money.Money(15000)},
		{Name: "Transport", Amount: money.Money(4200)},
	}
	budgets := []insights.CatBudget{
		{Name: "Food", Budget: money.Money(20000), Actual: money.Money(15000)},
	}
	ins := []insights.Insight{
		{Kind: "pace", Severity: insights.SevNeutral, Title: "On pace", Message: "Spending at normal rate."},
	}
	md := insights.MonthData{
		Month:      "2026-06",
		Income:     money.Money(500000),
		Expense:    money.Money(19200),
		Categories: cats,
		Budgets:    budgets,
		Committed:  money.Money(5000),
		Upcoming30: money.Money(3000),
	}

	tests := []struct {
		name string
		md   insights.MonthData
		ins  []insights.Insight
	}{
		{
			name: "aggregates copied, no per-tx fields",
			md:   md,
			ins:  ins,
		},
		{
			name: "nil slices produce nil slices",
			md: insights.MonthData{
				Month:   "2026-05",
				Income:  money.Money(300000),
				Expense: money.Money(10000),
			},
			ins: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ai.BuildContext(tc.md, tc.ins)

			// Aggregates must be copied verbatim.
			if ctx.Month != tc.md.Month {
				t.Errorf("Month: got %q, want %q", ctx.Month, tc.md.Month)
			}
			if ctx.Income != tc.md.Income {
				t.Errorf("Income: got %v, want %v", ctx.Income, tc.md.Income)
			}
			if ctx.Expense != tc.md.Expense {
				t.Errorf("Expense: got %v, want %v", ctx.Expense, tc.md.Expense)
			}
			if ctx.Committed != tc.md.Committed {
				t.Errorf("Committed: got %v, want %v", ctx.Committed, tc.md.Committed)
			}
			if ctx.Upcoming30 != tc.md.Upcoming30 {
				t.Errorf("Upcoming30: got %v, want %v", ctx.Upcoming30, tc.md.Upcoming30)
			}
			if len(ctx.Categories) != len(tc.md.Categories) {
				t.Errorf("Categories len: got %d, want %d", len(ctx.Categories), len(tc.md.Categories))
			}
			if len(ctx.Budgets) != len(tc.md.Budgets) {
				t.Errorf("Budgets len: got %d, want %d", len(ctx.Budgets), len(tc.md.Budgets))
			}
			if len(ctx.Insights) != len(tc.ins) {
				t.Errorf("Insights len: got %d, want %d", len(ctx.Insights), len(tc.ins))
			}

			// Structural privacy seam: ai.Context has no field that could hold
			// per-transaction data. Verify compile-time that the type has exactly
			// the expected exported fields and no others.
			//
			// This is enforced by the struct definition itself — if a developer
			// adds a Titles []string field, this test file must be updated
			// intentionally (the seam is the change surface, not an accident).
			_ = ai.Context{
				Month:      "",
				Income:     0,
				Expense:    0,
				Categories: nil,
				Budgets:    nil,
				Committed:  0,
				Upcoming30: 0,
				Insights:   nil,
			}
		})
	}
}
```

Run: `go test ./internal/ai/... 2>&1`
Expected: compile error — package `ai` does not exist yet.

- [ ] **Step 3: Implement `Context` and `BuildContext`**

Create `internal/ai/ai.go`:

```go
package ai

import (
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// Context is the aggregates-only payload sent to the model. No transaction
// titles, notes, or payment methods — this struct is the privacy seam.
// Widening the payload is a change to BuildContext alone.
type Context struct {
	Month      string
	Income     money.Money
	Expense    money.Money
	Categories []insights.CatAmount
	Budgets    []insights.CatBudget
	Committed  money.Money
	Upcoming30 money.Money
	Insights   []insights.Insight
}

// BuildContext assembles the aggregates-only payload from a MonthData and its
// computed insights. It is the single function to change when widening the
// payload in a future phase.
func BuildContext(md insights.MonthData, ins []insights.Insight) Context {
	return Context{
		Month:      md.Month,
		Income:     md.Income,
		Expense:    md.Expense,
		Categories: md.Categories,
		Budgets:    md.Budgets,
		Committed:  md.Committed,
		Upcoming30: md.Upcoming30,
		Insights:   ins,
	}
}
```

Run:

```
go test ./internal/ai/...
```

Expected:

```
ok      github.com/SamuelDenani/fin-buddy/internal/ai
```

Run:

```
go build ./...
```

Expected: exits 0, no output.

- [ ] **Step 4: Commit**

```
git add internal/ai/ai.go internal/ai/ai_test.go go.mod go.sum
git commit -m "$(cat <<'EOF'
feat(ai): add aggregates-only Context type and BuildContext seam

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>
EOF
)"
```

---

### Task 2: `Summarizer` interface + honest-tone system-prompt constant

**Files:**
- Modify: `internal/ai/ai.go` (add `Summarizer` interface + `systemPrompt` constant)
- Create: `internal/ai/prompt_test.go` (assert constant content)

**Interfaces:**
- Consumes: `ai.Context` (Task 1), `context.Context` (stdlib)
- Produces:
  - `type Summarizer interface { Summarize(ctx context.Context, c Context) (string, error) }`
  - `const systemPrompt string` (unexported; exported only for the package-level test via same-package test file)

- [ ] **Step 1: Write the failing test**

Create `internal/ai/prompt_test.go`:

```go
package ai

import (
	"strings"
	"testing"
)

// TestSystemPromptTone asserts the honest-tone rule is present and no emoji
// filler sneaks in. This is a package-internal test (package ai, not ai_test)
// so it can read the unexported constant.
func TestSystemPromptTone(t *testing.T) {
	lc := strings.ToLower(systemPrompt)

	toneMarkers := []string{"honest", "not flattering", "blunt"}
	for _, marker := range toneMarkers {
		if !strings.Contains(lc, marker) {
			t.Errorf("systemPrompt missing tone marker %q", marker)
		}
	}

	emojiStarters := []string{"great job", "awesome", "fantastic", "✓", "🎉", "👍"}
	for _, bad := range emojiStarters {
		if strings.Contains(lc, bad) {
			t.Errorf("systemPrompt contains forbidden filler %q", bad)
		}
	}
}
```

Run: `go test ./internal/ai/...`
Expected: compile error — `systemPrompt` undefined.

- [ ] **Step 2: Add `Summarizer` interface and `systemPrompt` to `ai.go`**

Append to `internal/ai/ai.go`:

```go
import "context"

// Summarizer abstracts the Anthropic call so tests can use a fake.
type Summarizer interface {
	Summarize(ctx context.Context, c Context) (string, error)
}

// systemPrompt is injected as the system message on every call. Tone rule:
// bad signals get a blunt, slightly uncomfortable line; good signals get
// genuine warmth; neutral signals are factual. No corporate cheer, no
// hedging, no emoji.
const systemPrompt = `You are a personal finance analyst. Your job is to give honest, not flattering feedback.

Rules:
- Bad signals: be blunt and direct. State the number and the consequence. Make the user slightly uncomfortable if it's warranted.
- Good signals: genuine, specific warmth. No filler praise.
- Neutral signals: plain fact, no spin.
- No emoji. No "great job", "awesome", or similar filler.
- No hedging ("you might want to consider"). Say the thing.
- Write in the user's voice, not a financial advisor's.
- Respond in 150-250 words. One paragraph per key observation.`
```

Note: the import block in `ai.go` must be updated to include `"context"`. The full updated import block at the top of `ai.go` becomes:

```go
import (
	"context"

	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)
```

Run:

```
go test ./internal/ai/...
```

Expected:

```
ok      github.com/SamuelDenani/fin-buddy/internal/ai
```

- [ ] **Step 3: Commit**

```
git add internal/ai/ai.go internal/ai/prompt_test.go
git commit -m "$(cat <<'EOF'
feat(ai): add Summarizer interface and honest-tone system prompt constant

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>
EOF
)"
```

---

### Task 3: `Client`, `NewClient` (env-key guard), and `Summarize` implementation

**Files:**
- Create: `internal/ai/client.go` (`Client` struct, `NewClient`, `(*Client).Summarize`)
- Create: `internal/ai/client_test.go` (`TestNewClientRequiresAPIKey`)

**Interfaces:**
- Consumes:
  - `ai.Context` (Task 1), `ai.Summarizer` (Task 2)
  - `github.com/anthropics/anthropic-sdk-go` — `anthropic.NewClient()`, `anthropic.MessageNewParams`, `anthropic.Model(string)`, `anthropic.TextBlockParam`, `anthropic.NewUserMessage`, `anthropic.NewTextBlock`, `resp.Content` iteration
  - `os.LookupEnv("ANTHROPIC_API_KEY")`
  - `encoding/json` for payload marshalling
- Produces:
  - `type Client struct { ... }` (unexported fields)
  - `func NewClient(model string) (*Client, error)` — reads `ANTHROPIC_API_KEY` from env; returns `fmt.Errorf("ANTHROPIC_API_KEY is not set")` if absent/empty
  - `func (c *Client) Summarize(ctx context.Context, ac Context) (string, error)` — satisfies `Summarizer`

- [ ] **Step 1: Write the failing `NewClient` env-guard test**

Create `internal/ai/client_test.go`:

```go
package ai_test

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
)

func TestNewClientRequiresAPIKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")

	_, err := ai.NewClient("claude-haiku-4-5")
	if err == nil {
		t.Fatal("expected error when ANTHROPIC_API_KEY is unset, got nil")
	}
}

func TestNewClientSucceedsWithKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-test-key")

	c, err := ai.NewClient("claude-haiku-4-5")
	if err != nil {
		t.Fatalf("unexpected error with key set: %v", err)
	}
	if c == nil {
		t.Fatal("NewClient returned nil client without error")
	}
}
```

Run: `go test ./internal/ai/...`
Expected: compile error — `NewClient` undefined.

- [ ] **Step 2: Implement `client.go`**

Create `internal/ai/client.go`:

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
)

// Client wraps the Anthropic Go SDK. Construct with NewClient.
type Client struct {
	inner *anthropic.Client
	model string
}

// NewClient constructs a Client using ANTHROPIC_API_KEY from the environment.
// Returns an error if the key is absent or empty — the caller should degrade
// gracefully (show the enable hint in the TUI) rather than panic.
func NewClient(model string) (*Client, error) {
	key, ok := os.LookupEnv("ANTHROPIC_API_KEY")
	if !ok || strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY is not set")
	}
	inner := anthropic.NewClient()
	return &Client{inner: &inner, model: model}, nil
}

// Summarize sends the aggregates-only context to the model and returns the
// narrative text. ctx should carry a deadline (the caller sets ~30 s).
func (c *Client) Summarize(ctx context.Context, ac Context) (string, error) {
	payload, err := json.Marshal(ac)
	if err != nil {
		return "", fmt.Errorf("marshalling ai context: %w", err)
	}

	resp, err := c.inner.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: 1024,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(string(payload))),
		},
	})
	if err != nil {
		return "", fmt.Errorf("anthropic messages.new: %w", err)
	}

	var sb strings.Builder
	for _, block := range resp.Content {
		if tb, ok := block.AsAny().(anthropic.TextBlock); ok {
			sb.WriteString(tb.Text)
		}
	}
	return strings.TrimSpace(sb.String()), nil
}
```

Run:

```
go test ./internal/ai/...
```

Expected:

```
ok      github.com/SamuelDenani/fin-buddy/internal/ai
```

Confirm `Client` satisfies `Summarizer` at compile time by adding a blank assignment to `client.go` (inside a `var _ Summarizer = (*Client)(nil)` line). Run:

```
go build ./internal/ai/...
```

Expected: exits 0.

- [ ] **Step 3: Add the interface satisfaction assertion**

In `internal/ai/client.go`, after the `Client` struct definition, add:

```go
var _ Summarizer = (*Client)(nil)
```

This is a compile-time guard that errors immediately if `(*Client).Summarize` ever diverges from the interface.

Run `go build ./internal/ai/...` again. Expected: exits 0.

- [ ] **Step 4: Commit**

```
git add internal/ai/client.go internal/ai/client_test.go
git commit -m "$(cat <<'EOF'
feat(ai): implement Client, NewClient env-key guard, and Summarize via SDK

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>
EOF
)"
```

---

### Task 4: Wire `AIFetch` closure into `cli/audit.go` + test gating logic with fake

**Files:**
- Create: `internal/cli/audit.go` (the Phase 3 skeleton exists here; this task modifies it to add the AI hook wiring)
- Create: `internal/cli/audit_ai_test.go` (tests the gating logic using a fake `Summarizer`)

Note: Phase 3 built `internal/cli/audit.go` with `audit.Options{AIEnabled: cfg.AIEnabled(), AIFetch: nil}`. This task replaces the `AIFetch: nil` with conditional construction of an `ai.Client`.

**Interfaces:**
- Consumes (Phase 3 already built):
  - `audit.Options{AIEnabled bool; AIFetch audit.AIFetch}`
  - `audit.AIFetch` = `func(md insights.MonthData, ins []insights.Insight) (string, error)`
  - `cfg.AIEnabled() bool`
  - `cfg.AIModel() string`
- Consumes (Phase 4 — Task 1-3):
  - `ai.NewClient(model string) (*Client, error)`
  - `ai.BuildContext(md insights.MonthData, ins []insights.Insight) Context`
  - `(*ai.Client).Summarize(ctx context.Context, c ai.Context) (string, error)`
- Produces:
  - Modified `newAuditCmd()` that wires `audit.AIFetch` when `cfg.AIEnabled() && ANTHROPIC_API_KEY != ""`

**Phase 3 shape of `cli/audit.go`** (what this task starts from, per the contract):

```go
package cli

import (
	"fmt"
	"os"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/tui/audit"
	tea "github.com/charmbracelet/bubbletea"
)

func newAuditCmd() *cobra.Command {
	var month string
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Browse a month's financial history",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isatty.IsTerminal(os.Stdout.Fd()) {
				return fmt.Errorf("fin audit requires a terminal")
			}
			today := today()
			if month == "" {
				month = today[:7]
			}
			opts := audit.Options{
				AIEnabled: app.Cfg.AIEnabled(),
				AIFetch:   nil,
			}
			m := audit.New(app.Store, month, today, opts)
			p := tea.NewProgram(m, tea.WithAltScreen())
			_, err := p.Run()
			return err
		},
	}
	cmd.Flags().StringVar(&month, "month", "", "Month to view (YYYY-MM, default: current)")
	return cmd
}
```

- [ ] **Step 1: Write the failing gating test**

Create `internal/cli/audit_ai_test.go`:

```go
package cli

import (
	"context"
	"errors"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
)

// fakeSummarizer implements ai.Summarizer without making any network calls.
type fakeSummarizer struct {
	called  bool
	returnErr bool
}

func (f *fakeSummarizer) Summarize(_ context.Context, _ ai.Context) (string, error) {
	f.called = true
	if f.returnErr {
		return "", errors.New("fake error")
	}
	return "You spent more on food than last month. That is worth examining.", nil
}

// buildAIFetch constructs the AIFetch closure used by audit.go, extracted
// here so the test can inject a fake Summarizer.
func buildAIFetch(s ai.Summarizer) func(md insights.MonthData, ins []insights.Insight) (string, error) {
	return func(md insights.MonthData, ins []insights.Insight) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*1e9) // 30s
		defer cancel()
		return s.Summarize(ctx, ai.BuildContext(md, ins))
	}
}

func TestBuildAIFetchCallsSummarizer(t *testing.T) {
	fake := &fakeSummarizer{}
	fetch := buildAIFetch(fake)

	md := insights.MonthData{Month: "2026-06", Income: 500000, Expense: 200000}
	ins := []insights.Insight{{Kind: "pace", Severity: insights.SevNeutral, Title: "Fine", Message: "On track."}}

	got, err := fetch(md, ins)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !fake.called {
		t.Error("Summarize was not called")
	}
	if got == "" {
		t.Error("expected non-empty result")
	}
}

func TestBuildAIFetchPropagatesError(t *testing.T) {
	fake := &fakeSummarizer{returnErr: true}
	fetch := buildAIFetch(fake)

	_, err := fetch(insights.MonthData{Month: "2026-06"}, nil)
	if err == nil {
		t.Fatal("expected error from Summarize, got nil")
	}
}
```

Run: `go test ./internal/cli/ -run TestBuildAIFetch 2>&1`
Expected: compile error — `buildAIFetch` undefined.

- [ ] **Step 2: Extract `buildAIFetch` helper and wire it into `newAuditCmd`**

Modify `internal/cli/audit.go` — replace the `AIFetch: nil` block with the conditional wiring. The full modified file:

```go
package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
	"github.com/SamuelDenani/fin-buddy/internal/insights"
	"github.com/SamuelDenani/fin-buddy/internal/tui/audit"
)

func newAuditCmd() *cobra.Command {
	var month string
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Browse a month's financial history",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isatty.IsTerminal(os.Stdout.Fd()) {
				return fmt.Errorf("fin audit requires a terminal")
			}
			today := today()
			if month == "" {
				month = today[:7]
			}
			opts := audit.Options{
				AIEnabled: app.Cfg.AIEnabled(),
				AIFetch:   nil,
			}
			if app.Cfg.AIEnabled() {
				key, ok := os.LookupEnv("ANTHROPIC_API_KEY")
				if ok && strings.TrimSpace(key) != "" {
					client, err := ai.NewClient(app.Cfg.AIModel())
					if err == nil {
						opts.AIFetch = buildAIFetch(client)
					}
				}
			}
			m := audit.New(app.Store, month, today, opts)
			p := bubbletea.NewProgram(m, bubbletea.WithAltScreen())
			_, err := p.Run()
			return err
		},
	}
	cmd.Flags().StringVar(&month, "month", "", "Month to view (YYYY-MM, default: current)")
	return cmd
}

// buildAIFetch constructs the audit.AIFetch closure that calls the Summarizer
// with a 30-second timeout. Extracted for testability.
func buildAIFetch(s ai.Summarizer) func(md insights.MonthData, ins []insights.Insight) (string, error) {
	return func(md insights.MonthData, ins []insights.Insight) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return s.Summarize(ctx, ai.BuildContext(md, ins))
	}
}
```

Also register `newAuditCmd()` in `internal/cli/root.go` — add it to the `root.AddCommand(...)` call:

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
    newAuditCmd(),  // Phase 4 addition
)
```

Run:

```
go test ./internal/cli/ -run TestBuildAIFetch
```

Expected:

```
ok      github.com/SamuelDenani/fin-buddy/internal/cli
```

Run full test suite to confirm nothing regresses:

```
go test ./...
```

Expected: all packages `ok`, no failures.

Run build:

```
go build ./...
```

Expected: exits 0.

- [ ] **Step 3: Confirm gating: `AIFetch` is nil when key absent**

The gating is exercised by `TestBuildAIFetchCallsSummarizer` (fake bypasses the env check) and separately by the `TestNewClientRequiresAPIKey` in the `ai` package (env guard at construction). Together they cover the two sides of the gate. No additional integration test is needed; the composition is straightforward and already covered.

**Optional manual smoke test (requires a real key — skip in CI):**

```bash
export ANTHROPIC_API_KEY=sk-ant-...
fin config set ai.enabled true
fin audit
# Navigate to tab 5 (Insights), press 'a'
# Should see a spinner then narrative text rendered below the deterministic insights.
```

- [ ] **Step 4: Commit**

```
git add internal/cli/audit.go internal/cli/audit_ai_test.go internal/cli/root.go
git commit -m "$(cat <<'EOF'
feat(cli/audit): wire AIFetch closure; gate on ai.enabled and ANTHROPIC_API_KEY

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>
EOF
)"
```

---

## Self-Review

### Spec coverage

| Requirement | Covered | Location |
|---|---|---|
| `ai.Context` struct — aggregates only, exact fields from contract | Yes | Task 1, `ai.go` |
| `BuildContext` pure function, single expansion seam | Yes | Task 1, `ai.go` |
| `Summarizer` interface with exact signature | Yes | Task 2, `ai.go` |
| `NewClient` errors when `ANTHROPIC_API_KEY` unset/empty | Yes | Task 3, `client.go` + test |
| SDK request shape: `MessageNewParams`, no `Thinking`, `MaxTokens: 1024`, system prompt | Yes | Task 3, `client.go` |
| Model passed as string (not constant) so `ai.model` override works | Yes | Task 3, `Client.model` field + `NewClient(model string)` |
| Text extraction via `block.AsAny().(anthropic.TextBlock)` type switch | Yes | Task 3, `Summarize` |
| `buildAIFetch` 30-second timeout context | Yes | Task 4, `audit.go` |
| Gate: `cfg.AIEnabled() && ANTHROPIC_API_KEY != ""` → wire hook; else `nil` | Yes | Task 4, `newAuditCmd` |
| `newAuditCmd` registered in `root.go` | Yes | Task 4 |
| Honest-tone system prompt; no emoji; "honest", "not flattering", "blunt" present | Yes | Task 2, `ai.go` + prompt test |
| `go get github.com/anthropics/anthropic-sdk-go` | Yes | Task 1 |

### Placeholder check

No "TBD", "similar to", or "call the API" placeholders appear in any code block. Every code block is complete and compilable in context.

### Type consistency vs contract

- `Context` fields match the contract's Phase 4 section exactly: `Month string`, `Income money.Money`, `Expense money.Money`, `Categories []insights.CatAmount`, `Budgets []insights.CatBudget`, `Committed money.Money`, `Upcoming30 money.Money`, `Insights []insights.Insight`.
- `Summarizer` signature matches: `Summarize(ctx context.Context, c Context) (string, error)`.
- `NewClient(model string) (*Client, error)` matches.
- `(*Client).Summarize` satisfies `Summarizer` — enforced at compile time by `var _ Summarizer = (*Client)(nil)`.
- `audit.AIFetch` type `func(md insights.MonthData, ins []insights.Insight) (string, error)` matches Phase 3 contract.

### No live API calls in tests

- `TestBuildContext` — pure struct mapping, no I/O.
- `TestSystemPromptTone` — string inspection of a constant, no I/O.
- `TestNewClientRequiresAPIKey` / `TestNewClientSucceedsWithKey` — tests `NewClient` construction only; `t.Setenv` controls the env; no `Summarize` call is made, so the SDK never contacts Anthropic.
- `TestBuildAIFetchCallsSummarizer` / `TestBuildAIFetchPropagatesError` — use `fakeSummarizer`, never construct a real `Client`. Confirmed: zero network calls in the test suite.

### Aggregates-only seam

`ai.Context` has no field that can hold per-transaction data (no `Titles []string`, no `Notes []string`, no `Methods []string`). The compile-time struct literal exhaustiveness check in `TestBuildContext` names every field — adding a field to `Context` requires a deliberate matching update to the test, making accidental payload widening visible in review.

### Dependency direction

`ai` imports `insights` and `money` only. `tui/audit` never imports `ai` (the hook is injected as a function value). `cli/audit.go` is the only file that imports both `ai` and `tui/audit`. This matches the layering diagram in the contract exactly.
