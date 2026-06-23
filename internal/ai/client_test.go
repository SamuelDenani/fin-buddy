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
