package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/money"
)

func today() string { return clock().Format("2006-01-02") }

func currentMonth() string { return clock().Format("2006-01") }

// call runs a tool, then prints its data with human, or as JSON under --json.
func call[Out any](cmd *cobra.Command, tool string, in any, human func(core.Result[Out])) error {
	res, err := core.Do[Out](cmd.Context(), app, tool, in)
	if err != nil {
		return err
	}
	if app.JSON {
		var buf bytes.Buffer
		if err := json.Indent(&buf, res.Raw, "", "  "); err != nil {
			return err
		}
		fmt.Println(buf.String())
		return nil
	}
	human(res)
	return nil
}

// tell runs a tool whose summary says all a person needs.
func tell(cmd *cobra.Command, tool string, in any) error {
	return call(cmd, tool, in, func(r core.Result[any]) { fmt.Println(r.Summary) })
}

// byID runs a tool on the record named by a command's only argument.
func byID(cmd *cobra.Command, tool, arg string) error {
	id, err := parseID(arg)
	if err != nil {
		return err
	}
	return tell(cmd, tool, core.ByID{ID: id})
}

func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, core.Invalid("invalid id %q", s)
	}
	return id, nil
}

// changed returns v when the flag was given, so the core can tell a field left
// alone from one emptied on purpose.
func changed[T any](cmd *cobra.Command, flag string, v T) *T {
	if !cmd.Flags().Changed(flag) {
		return nil
	}
	return &v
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

// decimal turns what a person typed into the decimal text the core takes. Cents
// mode is a habit of this keyboard: with it on, "500" means "5.00".
func decimal(s string) (string, error) {
	if !app.Cfg.InputCentsMode() {
		return s, nil
	}
	amt, err := money.ParseMoney(s, true)
	if err != nil {
		return "", core.Invalid("%s", err)
	}
	return fmt.Sprintf("%d.%02d", amt/100, amt%100), nil
}

func validateAmount(s string) error {
	text, err := decimal(s)
	if err != nil {
		return err
	}
	_, err = core.ParseAmount(text)
	return err
}

func validateMoney(s string) error {
	_, err := money.ParseMoney(s, app.Cfg.InputCentsMode())
	return err
}

func validateDate(s string) error {
	_, err := core.ParseDate(s)
	return err
}

func validateMonth(s string) error {
	_, err := core.ParseMonth(s)
	return err
}

func positiveIntValidator(label string) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 1 {
			return core.Invalid("%s must be a positive integer", label)
		}
		return nil
	}
}

func nonNegIntValidator(label string) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 0 {
			return core.Invalid("%s must be a non-negative integer", label)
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
			return core.Invalid("%s is required", label)
		}
		return nil
	}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func dayStr(p *int) string {
	if p == nil {
		return "-"
	}
	return strconv.Itoa(*p)
}

func activeStr(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
