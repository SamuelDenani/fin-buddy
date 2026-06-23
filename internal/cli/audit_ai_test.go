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
	called    bool
	returnErr bool
}

func (f *fakeSummarizer) Summarize(_ context.Context, _ ai.Context) (string, error) {
	f.called = true
	if f.returnErr {
		return "", errors.New("fake error")
	}
	return "You spent more on food than last month. That is worth examining.", nil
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

	if _, err := fetch(insights.MonthData{Month: "2026-06"}, nil); err == nil {
		t.Fatal("expected error from Summarize, got nil")
	}
}
