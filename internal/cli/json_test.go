package cli

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/core"
)

func finJSON[T any](t *testing.T, args ...string) T {
	t.Helper()
	var v T
	out := mustFin(t, append(args, "--json")...)
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("fin %v --json: %v\n%s", args, err, out)
	}
	return v
}

func TestJSON(t *testing.T) {
	newLedger(t)
	added := finJSON[core.Added](t, "add", "expense", "-a", "1.234,56", "-c", "Food", "-t", "Sofa", "-d", "2026-01-10")
	if added.Entry == nil || added.Entry.Amount != 123456 {
		t.Fatalf("added = %+v", added)
	}
	entries := finJSON[[]map[string]any](t, "list")
	if len(entries) != 1 || entries[0]["amount_cents"] != 123456.0 || entries[0]["category"] != "Food" {
		t.Errorf("list = %v", entries)
	}
	if got := finJSON[[]core.Entry](t, "list", "-m", "1999-01"); got == nil || len(got) != 0 {
		t.Errorf("an empty list should be [], got %v", got)
	}
	if got := finJSON[map[string]string](t, "config", "get", "currency"); got["currency"] != "BRL" {
		t.Errorf("config get = %v", got)
	}
}

func TestExitCodes(t *testing.T) {
	newLedger(t)
	mustFin(t, "add", "expense", "-a", "90", "-c", "Food", "-t", "Phone", "--card", "Card", "-p", "3", "-d", "2026-01-10")
	for _, tc := range []struct {
		want int
		args []string
	}{
		{0, []string{"list"}},
		{exitUsage, []string{"nope"}},
		{exitUsage, []string{"list", "--nope"}},
		{exitUsage, []string{"tx", "rm"}},
		{exitUsage, []string{"tx", "rm", "x"}},
		{exitUsage, []string{"add", "expense", "-a", "1"}},
		{exitUsage, []string{"budget", "set", "--json"}},
		{exitUsage, []string{"add", "expense", "-a", "0", "-c", "Food", "-t", "x"}},
		{exitUsage, []string{"audit", "--json"}},
		{exitNotFound, []string{"tx", "rm", "99"}},
		{exitNotFound, []string{"list", "-c", "Nope"}},
		{exitRefused, []string{"tx", "rm", "1"}},
		{exitRefused, []string{"category", "rm", "Food"}},
	} {
		_, err := fin(t, tc.args...)
		if got := ExitCode(err); got != tc.want {
			t.Errorf("fin %v: exit %d (%v), want %d", tc.args, got, err, tc.want)
		}
	}
	if got := ExitCode(errors.New("disk on fire")); got != exitFailure {
		t.Errorf("unexpected error: exit %d, want %d", got, exitFailure)
	}
}
