package ai

import (
	"context"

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
	// The "top" insight bakes per-transaction titles and dates into its Message;
	// drop it so no per-transaction free text crosses the seam. Other insight
	// kinds only reference category names, which are already in the payload.
	var safe []insights.Insight
	for _, in := range ins {
		if in.Kind == "top" {
			continue
		}
		safe = append(safe, in)
	}
	return Context{
		Month:      md.Month,
		Income:     md.Income,
		Expense:    md.Expense,
		Categories: md.Categories,
		Budgets:    md.Budgets,
		Committed:  md.Committed,
		Upcoming30: md.Upcoming30,
		Insights:   safe,
	}
}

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
- Bad signals: be blunt and direct. State the number and the consequence. Make the user slightly uncomfortable if it is warranted.
- Good signals: genuine, specific warmth. No filler praise.
- Neutral signals: plain fact, no spin.
- No emoji and no congratulatory filler or exclamations.
- No hedging ("you might want to consider"). Say the thing.
- Write in the user's voice, not a financial advisor's.
- Respond in 150-250 words. One paragraph per key observation.`
