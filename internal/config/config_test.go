package config

import "testing"

func TestNewConfigKeyDefaults(t *testing.T) {
	c := New(nil)
	if got := c.BudgetAlertThreshold(); got != 80 {
		t.Errorf("BudgetAlertThreshold default = %d, want 80", got)
	}
	if got := c.AIModel(); got != "claude-haiku-4-5" {
		t.Errorf("AIModel default = %q, want claude-haiku-4-5", got)
	}
}

func TestBudgetAlertThresholdReadsStoredValueAndFallsBack(t *testing.T) {
	c := New(map[string]string{KeyBudgetAlertThreshold: "0"})
	if got := c.BudgetAlertThreshold(); got != 0 {
		t.Errorf("after set 0, BudgetAlertThreshold = %d, want 0", got)
	}
	c = New(map[string]string{KeyBudgetAlertThreshold: "garbage"})
	if got := c.BudgetAlertThreshold(); got != 80 {
		t.Errorf("garbage value should fall back to 80, got %d", got)
	}
}

func TestValidateValue(t *testing.T) {
	for _, tc := range []struct {
		name    string
		val     string
		wantErr bool
	}{
		{"zero", "0", false},
		{"max", "1000", false},
		{"negative", "-1", true},
		{"too-high", "1001", true},
		{"non-integer", "abc", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateValue(KeyBudgetAlertThreshold, tc.val)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateValue(threshold, %q) err=%v, wantErr=%v", tc.val, err, tc.wantErr)
			}
		})
	}
	t.Run("unconstrained-key", func(t *testing.T) {
		if err := ValidateValue(KeyCurrency, "anything"); err != nil {
			t.Errorf("ValidateValue on unconstrained key should be nil, got %v", err)
		}
	})
}

func TestAIEnabled(t *testing.T) {
	cfg := New(nil)
	// default is false
	if cfg.AIEnabled() {
		t.Error("AIEnabled() = true before setting, want false")
	}
	cfg = New(map[string]string{KeyAIEnabled: "true"})
	if !cfg.AIEnabled() {
		t.Error("AIEnabled() = false after set true, want true")
	}
}
