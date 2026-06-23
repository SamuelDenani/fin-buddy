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

	emojiStarters := []string{"great job", "awesome", "fantastic"}
	for _, bad := range emojiStarters {
		if strings.Contains(lc, bad) {
			t.Errorf("systemPrompt contains forbidden filler %q", bad)
		}
	}

	// No emoji or exclamation cheer anywhere in the prompt. The rune-range check
	// catches any pictographic character, not just a hand-picked few.
	if strings.Contains(systemPrompt, "!") {
		t.Error("systemPrompt contains an exclamation mark")
	}
	for _, r := range systemPrompt {
		if r >= 0x2600 {
			t.Errorf("systemPrompt contains a pictographic/emoji rune %q", r)
		}
	}
}
