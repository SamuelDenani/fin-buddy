package cli

import (
	"context"
	"fmt"

	"github.com/charmbracelet/huh"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

type options = []huh.Option[string]

// choices offers fixed values.
func choices(values ...string) func() (options, error) {
	return func() (options, error) { return huh.NewOptions(values...), nil }
}

// categoryOptions offers only the categories that take the given type, so an
// expense form never lists income-only ones and vice versa.
func categoryOptions(t model.TxType) func() (options, error) {
	return func() (options, error) {
		cats, err := categoriesFor(t)
		if err != nil {
			return nil, err
		}
		opts := make(options, 0, len(cats))
		for _, c := range cats {
			opts = append(opts, huh.NewOption(c.Name, c.Name))
		}
		return opts, nil
	}
}

func categoriesFor(t model.TxType) ([]core.Category, error) {
	res, err := core.Do[[]core.Category](context.Background(), app, "list_categories", core.ListCategories{Type: t})
	return res.Data, err
}

// methodOptions offers the active methods plus "none", whose value is empty.
func methodOptions() (options, error) {
	res, err := core.Do[[]core.Method](context.Background(), app, "list_methods", core.All{})
	if err != nil {
		return nil, err
	}
	opts := options{huh.NewOption("— none —", "")}
	for _, m := range res.Data {
		opts = append(opts, huh.NewOption(fmt.Sprintf("%s (%s)", m.Name, m.Kind), m.Name))
	}
	return opts, nil
}

// creditOptions offers only credit methods, which installments require.
func creditOptions() (options, error) {
	res, err := core.Do[[]core.Method](context.Background(), app, "list_methods", core.All{})
	if err != nil {
		return nil, err
	}
	var opts options
	for _, m := range res.Data {
		if m.Kind == model.KindCredit {
			opts = append(opts, huh.NewOption(m.Name, m.Name))
		}
	}
	return opts, nil
}
