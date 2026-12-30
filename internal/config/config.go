package config

import (
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
)

// Keys for app config (static preferences). Recurring rules are a separate
// concern stored in their own table — do not conflate.
const (
	KeyCurrency             = "currency"
	KeyInputCents           = "inputCurrencyCents"
	KeyDefaultMeth          = "default_method"
	KeyFiscalStart          = "fiscal_start"
	KeyAIEnabled            = "ai.enabled"
	KeyBudgetAlertThreshold = "budgetAlertThreshold"
	KeyAIModel              = "ai.model"
)

var defaults = map[string]string{
	KeyCurrency:             "BRL",
	KeyInputCents:           "false",
	KeyDefaultMeth:          "",
	KeyFiscalStart:          "1",
	KeyAIEnabled:            "false",
	KeyBudgetAlertThreshold: "80",
	KeyAIModel:              "claude-haiku-4-5",
}

// Config is a read-only view of the config table over the defaults.
type Config struct {
	values map[string]string
}

// New builds a Config from the stored values; missing keys take their default.
func New(stored map[string]string) *Config {
	c := &Config{values: maps.Clone(defaults)}
	maps.Copy(c.values, stored)
	return c
}

// Values returns every key with its effective value.
func (c *Config) Values() map[string]string { return maps.Clone(c.values) }

func (c *Config) Get(key string) string { return c.values[key] }

func (c *Config) Has(key string) bool {
	_, ok := c.values[key]
	return ok
}

// All returns the config as sorted key/value pairs for display.
func (c *Config) All() [][2]string {
	keys := make([]string, 0, len(c.values))
	for k := range c.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([][2]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, [2]string{k, c.values[k]})
	}
	return out
}

// InputCentsMode reports whether amount inputs are interpreted as bare cents.
func (c *Config) InputCentsMode() bool { return c.values[KeyInputCents] == "true" }

// DefaultMethod returns the configured default payment method name, or "".
func (c *Config) DefaultMethod() string { return c.values[KeyDefaultMeth] }

// AIEnabled reports whether the Anthropic AI integration is enabled.
func (c *Config) AIEnabled() bool { return c.values[KeyAIEnabled] == "true" }

// IsKnownKey reports whether key is a recognized config key.
func IsKnownKey(key string) bool {
	_, ok := defaults[key]
	return ok
}

// KnownKeys returns the recognized config keys, sorted.
func KnownKeys() []string {
	keys := make([]string, 0, len(defaults))
	for k := range defaults {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// BudgetAlertThreshold is the percent-of-budget at which a new expense triggers
// an alert. 0 disables. A corrupt stored value falls back to 80 rather than
// silently disabling alerts.
func (c *Config) BudgetAlertThreshold() int {
	n, err := strconv.Atoi(strings.TrimSpace(c.values[KeyBudgetAlertThreshold]))
	if err != nil {
		return 80
	}
	return n
}

// AIModel returns the configured Anthropic model id, defaulting to Haiku.
func (c *Config) AIModel() string {
	if v := strings.TrimSpace(c.values[KeyAIModel]); v != "" {
		return v
	}
	return "claude-haiku-4-5"
}

// ValidateValue checks a value before it is written for keys that carry rules.
// Keys without rules return nil.
func ValidateValue(key, value string) error {
	switch key {
	case KeyBudgetAlertThreshold:
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 || n > 1000 {
			return fmt.Errorf("budgetAlertThreshold must be an integer 0..1000 (0 disables)")
		}
	}
	return nil
}
