package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

const dateLayout = "2006-01-02"

// clock is replaced in tests.
var clock = time.Now

func today() string { return clock().Format(dateLayout) }

func currentMonth() string { return clock().Format("2006-01") }

// monthBounds returns inclusive YYYY-MM-DD string bounds for a month. The upper
// bound "-31" is safe for lexicographic comparison of zero-padded dates.
func monthBounds(month string) (from, to string) { return month + "-01", month + "-31" }

func validateDate(s string) error {
	if _, err := time.Parse(dateLayout, strings.TrimSpace(s)); err != nil {
		return fmt.Errorf("date must be YYYY-MM-DD: %q", s)
	}
	return nil
}

func validateMonth(s string) error {
	if _, err := time.Parse("2006-01", strings.TrimSpace(s)); err != nil {
		return fmt.Errorf("month must be YYYY-MM: %q", s)
	}
	return nil
}

// renderTable prints an aligned text table to stdout.
func renderTable(headers []string, rows [][]string) {
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, r := range rows {
		fmt.Fprintln(w, strings.Join(r, "\t"))
	}
	w.Flush()
}

// moneyValidator returns a Huh-compatible validator using the active cents mode.
func moneyValidator(centsMode bool) func(string) error {
	return func(s string) error {
		_, err := money.ParseMoney(s, centsMode)
		return err
	}
}

// parseAmount parses the amount of a transaction, which unlike a budget cannot
// be zero.
func parseAmount(s string, centsMode bool) (money.Money, error) {
	amt, err := money.ParseMoney(s, centsMode)
	if err != nil {
		return 0, err
	}
	if amt == 0 {
		return 0, fmt.Errorf("amount must be greater than zero")
	}
	return amt, nil
}

func amountValidator(centsMode bool) func(string) error {
	return func(s string) error {
		_, err := parseAmount(s, centsMode)
		return err
	}
}

func positiveIntValidator(label string) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 1 {
			return fmt.Errorf("%s must be a positive integer", label)
		}
		return nil
	}
}

func nonNegIntValidator(label string) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 0 {
			return fmt.Errorf("%s must be a non-negative integer", label)
		}
		return nil
	}
}

// optional wraps a validator so an empty value passes (used for fields that are
// only required when a particular payment plan is chosen).
func optional(v func(string) error) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		return v(s)
	}
}

func nonEmpty(label string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("%s is required", label)
		}
		return nil
	}
}
