package cli

import (
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
)

func TestCategoryMatchesType(t *testing.T) {
	cases := []struct {
		kind string
		typ  model.TxType
		want bool
	}{
		{"expense", model.Expense, true},
		{"expense", model.Income, false},
		{"income", model.Income, true},
		{"income", model.Expense, false},
		{"both", model.Expense, true},
		{"both", model.Income, true},
	}
	for _, c := range cases {
		if got := categoryMatchesType(c.kind, c.typ); got != c.want {
			t.Errorf("categoryMatchesType(%q, %s) = %v, want %v", c.kind, c.typ, got, c.want)
		}
	}
}
