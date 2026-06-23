package ai_test

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/ai"
)

func TestNewClientRequiresAPIKey(t *testing.T) {
	for _, key := range []string{"", "   "} {
		t.Run("key="+key, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", key)
			if _, err := ai.NewClient("claude-haiku-4-5"); err == nil {
				t.Fatalf("expected error for key %q, got nil", key)
			}
		})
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
