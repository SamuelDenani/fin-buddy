package tui

import (
	"strings"
	"testing"
)

func ptr(s string) *string { return &s }

func TestEnsureCompleteAllPresent(t *testing.T) {
	fields := []Field{
		{Key: "amount", Required: true, Value: ptr("50")},
		{Key: "category", Required: true, Value: ptr("Food")},
		{Key: "note", Required: false, Value: ptr("")},
	}
	if err := EnsureComplete("", nil, fields); err != nil {
		t.Fatalf("expected nil when all required present, got %v", err)
	}
}

func TestEnsureCompleteMissingNonTTYErrors(t *testing.T) {
	// In `go test` stdin/stdout are not a TTY, so the helper must error with the
	// missing flag names instead of trying to launch a form.
	fields := []Field{
		{Key: "amount", Required: true, Value: ptr("50")},
		{Key: "category", Required: true, Value: ptr("")},
		{Key: "title", Required: true, Value: ptr("  ")},
	}
	err := EnsureComplete("", nil, fields)
	if err == nil {
		t.Fatal("expected error for missing required fields, got nil")
	}
	for _, want := range []string{"--category", "--title"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err.Error(), want)
		}
	}
	if strings.Contains(err.Error(), "--amount") {
		t.Errorf("error should not list satisfied field --amount: %q", err.Error())
	}
}
