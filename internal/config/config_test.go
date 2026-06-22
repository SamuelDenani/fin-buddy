package config

import (
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/store"
)

func loadTestConfig(t *testing.T) *Config {
	t.Helper()
	st, err := store.OpenAt(filepath.Join(t.TempDir(), "fin.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	cfg, err := Load(st)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestNewConfigKeyDefaults(t *testing.T) {
	c := loadTestConfig(t)
	if got := c.BudgetAlertThreshold(); got != 80 {
		t.Errorf("BudgetAlertThreshold default = %d, want 80", got)
	}
	if got := c.AIModel(); got != "claude-haiku-4-5" {
		t.Errorf("AIModel default = %q, want claude-haiku-4-5", got)
	}
}

func TestBudgetAlertThresholdReadsStoredValueAndFallsBack(t *testing.T) {
	c := loadTestConfig(t)
	if err := c.Set(KeyBudgetAlertThreshold, "0"); err != nil {
		t.Fatal(err)
	}
	if got := c.BudgetAlertThreshold(); got != 0 {
		t.Errorf("after set 0, BudgetAlertThreshold = %d, want 0", got)
	}
	if err := c.Set(KeyBudgetAlertThreshold, "garbage"); err != nil {
		t.Fatal(err)
	}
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
	cfg := loadTestConfig(t)
	// default is false
	if cfg.AIEnabled() {
		t.Error("AIEnabled() = true before setting, want false")
	}
	if err := cfg.Set(KeyAIEnabled, "true"); err != nil {
		t.Fatal(err)
	}
	if !cfg.AIEnabled() {
		t.Error("AIEnabled() = false after set true, want true")
	}
}
