package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// Client wraps the Anthropic Go SDK. Construct with NewClient.
type Client struct {
	inner anthropic.Client
	model string
}

var _ Summarizer = (*Client)(nil)

// NewClient constructs a Client using ANTHROPIC_API_KEY from the environment.
// Returns an error if the key is absent or empty — the caller should degrade
// gracefully (show the enable hint in the TUI) rather than panic.
func NewClient(model string) (*Client, error) {
	key, ok := os.LookupEnv("ANTHROPIC_API_KEY")
	if !ok || strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY is not set")
	}
	return &Client{inner: anthropic.NewClient(option.WithAPIKey(key)), model: model}, nil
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
