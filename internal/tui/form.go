package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/mattn/go-isatty"
)

type FieldKind int

const (
	Text FieldKind = iota
	Money
	Date
	Select
)

// Field describes one input and how to bind it. The same []Field that drives a
// command's flags drives the fallback form, so CLI and TUI converge on one
// struct.
type Field struct {
	Key      string  // flag name, used in the not-a-TTY error
	Label    string  // form prompt
	Required bool    // missing + required triggers the fallback
	Value    *string // seeded from the flag; the form writes back through it
	Kind     FieldKind
	Options  func() ([]huh.Option[string], error) // Select only
	Validate func(string) error
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func missingRequired(fields []Field) []Field {
	var miss []Field
	for _, f := range fields {
		if f.Required && strings.TrimSpace(deref(f.Value)) == "" {
			miss = append(miss, f)
		}
	}
	return miss
}

// EnsureComplete returns nil when every required field is set. Otherwise, when
// interactive it launches a Huh form seeded with the provided values; when not
// it returns an error naming the missing flags (never hangs).
func EnsureComplete(title string, interactive bool, fields []Field) error {
	if len(missingRequired(fields)) == 0 {
		return nil
	}
	if !interactive {
		var flags []string
		for _, f := range missingRequired(fields) {
			flags = append(flags, "--"+f.Key)
		}
		return fmt.Errorf("missing required flag(s): %s (no terminal available for interactive entry)",
			strings.Join(flags, " "))
	}
	if err := runForm(title, fields); err != nil {
		return err
	}
	// A field left blank in the form is still a hard error.
	if miss := missingRequired(fields); len(miss) > 0 {
		return fmt.Errorf("required field %q was left empty", miss[0].Label)
	}
	return nil
}

// IsInteractive reports whether an interactive terminal is available.
func IsInteractive() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
}

func runForm(title string, fields []Field) error {
	hfields := make([]huh.Field, 0, len(fields)+1)
	if title != "" {
		hfields = append(hfields, huh.NewNote().Title(title))
	}
	for i := range fields {
		f := fields[i]
		switch f.Kind {
		case Select:
			opts, err := f.Options()
			if err != nil {
				return fmt.Errorf("loading options for %s: %w", f.Key, err)
			}
			sel := huh.NewSelect[string]().Title(f.Label).Options(opts...).Value(f.Value)
			if f.Validate != nil {
				sel = sel.Validate(f.Validate)
			}
			hfields = append(hfields, sel)
		default:
			in := huh.NewInput().Title(f.Label).Value(f.Value)
			if f.Validate != nil {
				in = in.Validate(f.Validate)
			}
			hfields = append(hfields, in)
		}
	}
	return huh.NewForm(huh.NewGroup(hfields...)).Run()
}
