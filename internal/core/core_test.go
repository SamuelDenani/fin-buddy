package core

import (
	"context"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newTestCore(t *testing.T) *Core {
	t.Helper()
	return New(newTestStore(t), func() time.Time { return time.Date(2026, 5, 20, 23, 30, 0, 0, time.UTC) })
}

func ptr[T any](v T) *T { return &v }

func codeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// writes calls every tool that changes the ledger, each once, in an order in
// which all of them succeed.
var writes = []struct {
	tool   string
	input  any
	target string
}{
	{"add_category", AddCategory{Name: "Food"}, "category:Food"},
	{"add_category", AddCategory{Name: "Spare"}, "category:Spare"},
	{"delete_category", ByName{Name: "Spare"}, "category:Spare"},
	{"add_method", AddMethod{Name: "Card", Kind: "credit", ClosingDay: ptr(14), DueDay: ptr(21)}, "method:1"},
	{"add_method", AddMethod{Name: "Pix", Kind: "pix"}, "method:2"},
	{"edit_method", EditMethod{Name: "Card", ClosingDay: ptr(10)}, "method:1"},
	{"delete_method", ByName{Name: "Pix"}, "method:2"},
	{"set_budget", SetBudget{Category: "Food", Amount: "100"}, "budget:Food:2026-05"},
	{"set_config", SetConfig{Key: "default_method", Value: "Card"}, "config:default_method"},
	{"add_entry", AddEntry{Type: "expense", Amount: "32.50", Category: "Food", Title: "Lunch"}, "entry:1"},
	{"edit_entry", EditEntry{ID: 1, Amount: ptr("30")}, "entry:1"},
	{"delete_entry", ByID{ID: 1}, "entry:1"},
	{"add_entry", AddEntry{Type: "expense", Amount: "100", Category: "Food", Title: "Phone", Parcels: ptr(3)}, "installment:1"},
	{"pay_parcel", OfInstallment{InstallmentID: 1}, "installment:1"},
	{"edit_installment", EditInstallment{ID: 1, Parcels: ptr(4)}, "installment:1"},
	{"delete_installment", ByID{ID: 1}, "installment:1"},
	{"add_rule", AddRule{Type: "expense", Amount: "9.99", Category: "Food", Title: "Sub", Day: 11, Start: "2026-05-01"}, "rule:1"},
	{"set_rule_active", SetRuleActive{ID: 1, Active: true}, "rule:1"},
	{"run_rules", None{}, "rule:1"},
	{"delete_rule", ByID{ID: 1}, "rule:1"},
}

func TestEveryWriteRecordsWhoDidWhat(t *testing.T) {
	c := newTestCore(t)
	owner := c.As(Owner)
	covered := map[string]bool{}
	for _, w := range writes {
		if w.tool == "run_rules" {
			c.now = func() time.Time { return time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC) }
		}
		covered[w.tool] = true
		before, err := c.store.ListEvents()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Do[any](context.Background(), owner, w.tool, w.input); err != nil {
			t.Fatalf("%s: %v", w.tool, err)
		}
		events, err := c.store.ListEvents()
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != len(before)+1 {
			t.Fatalf("%s recorded %d events, want 1", w.tool, len(events)-len(before))
		}
		e := events[len(events)-1]
		if e.Actor != "owner" || e.Tool != w.tool || e.Target != w.target || e.At != c.now().Unix() {
			t.Errorf("%s: event = %+v, want target %s by the owner", w.tool, e, w.target)
		}
		if e.Before == "" && e.After == "" {
			t.Errorf("%s: the event does not say what changed", w.tool)
		}
	}
	for _, tool := range Tools() {
		if !tool.ReadOnly && !covered[tool.Name] {
			t.Errorf("%s changes the ledger and is missing from this test", tool.Name)
		}
	}
}

func TestReadOnlyToolsCannotRecordAChange(t *testing.T) {
	c := &call{tool: "list_entries", readOnly: true}
	if err := c.record("entry:1", nil, 1); err == nil {
		t.Error("a read-only tool recorded a change")
	}
}

func TestAFailedWriteLeavesNothingBehind(t *testing.T) {
	c := newTestCore(t)
	owner := c.As(Owner)
	ctx := context.Background()
	for _, w := range writes[:2] {
		if _, err := Do[any](ctx, owner, w.tool, w.input); err != nil {
			t.Fatal(err)
		}
	}
	// The event is the last thing a write does, so failing there must undo
	// everything that came before it.
	if _, err := c.store.DB.Exec(`DROP TABLE events`); err != nil {
		t.Fatal(err)
	}
	if _, err := Do[any](ctx, owner, "add_entry", AddEntry{Type: "expense", Amount: "1", Category: "Food", Title: "x"}); err == nil {
		t.Fatal("a write succeeded without its event")
	}
	entries, err := Do[[]Entry](ctx, owner, "list_entries", ListEntries{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Data) != 0 {
		t.Errorf("the entry stayed: %+v", entries.Data)
	}
}

func TestToolsTheActorMayNotUseLookUnknown(t *testing.T) {
	c := newTestCore(t)
	chat := c.As(Chat)
	_, missing := chat.Call(context.Background(), "no_such_tool", nil)
	if codeOf(missing) != Unknown {
		t.Fatalf("unknown tool: %v", missing)
	}
	var reachable []string
	for _, tool := range Tools() {
		if slices.Contains(tool.Audience, Chat) {
			reachable = append(reachable, tool.Name)
			continue
		}
		_, err := chat.Call(context.Background(), tool.Name, nil)
		if codeOf(err) != Unknown {
			t.Errorf("the chat reached %s: %v", tool.Name, err)
			continue
		}
		if want := strings.ReplaceAll(missing.Error(), "no_such_tool", tool.Name); err.Error() != want {
			t.Errorf("%s: %q tells the chat the tool exists, want %q", tool.Name, err, want)
		}
	}
	// Widening this list shows more of someone's finances to a public address.
	want := []string{"add_entry", "delete_entry", "delete_installment", "list_categories", "list_methods", "month_summary"}
	slices.Sort(reachable)
	if !slices.Equal(reachable, want) {
		t.Errorf("the chat reaches %v, want %v", reachable, want)
	}
}

func TestInputIsChecked(t *testing.T) {
	c := newTestCore(t)
	owner := c.As(Owner)
	if _, err := Do[any](context.Background(), owner, "add_category", AddCategory{Name: "Food"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool, input string
		want        Code
	}{
		{"add_entry", `{"type":"expense","amount":"1","category":"Food","title":"x","actor":"owner"}`, BadInput},
		{"add_entry", `{"type":"expense","amount":32.5,"category":"Food","title":"x"}`, BadInput},
		{"add_entry", `{"type":"expense","amount":"0","category":"Food","title":"x"}`, BadInput},
		{"add_entry", `{"type":"transfer","amount":"1","category":"Food","title":"x"}`, BadInput},
		{"add_entry", `{"type":"expense","amount":"1","category":"Food"}`, BadInput},
		{"add_entry", `{"type":"expense","amount":"1","category":"Nope","title":"x"}`, NotFound},
		{"add_entry", `{"type":"income","amount":"1","category":"Food","title":"x"}`, Refused},
		{"add_category", `{"name":"Food"}`, Refused},
		{"add_category", `{} {}`, BadInput},
		{"delete_entry", `{"id":9}`, NotFound},
	} {
		if _, err := owner.Call(context.Background(), tc.tool, json.RawMessage(tc.input)); codeOf(err) != tc.want {
			t.Errorf("%s %s: got %q (%v), want %q", tc.tool, tc.input, codeOf(err), err, tc.want)
		}
	}
}

func TestDefaults(t *testing.T) {
	c := newTestCore(t)
	owner := c.As(Owner)
	ctx := context.Background()
	for _, w := range []struct {
		tool  string
		input any
	}{
		{"add_category", AddCategory{Name: "Food"}},
		{"add_method", AddMethod{Name: "Pix", Kind: "pix"}},
		{"set_config", SetConfig{Key: "default_method", Value: "Pix"}},
	} {
		if _, err := Do[any](ctx, owner, w.tool, w.input); err != nil {
			t.Fatal(err)
		}
	}
	in := AddEntry{Type: "expense", Amount: "1", Category: "Food", Title: "x"}
	got, err := Do[Added](ctx, owner, "add_entry", in)
	if err != nil {
		t.Fatal(err)
	}
	if e := got.Data.Entry; e.Method != "Pix" || e.Date != "2026-05-20" {
		t.Errorf("method %q on %q, want the default method, today", e.Method, e.Date)
	}
	in.Method = ptr("")
	if got, err = Do[Added](ctx, owner, "add_entry", in); err != nil {
		t.Fatal(err)
	}
	if got.Data.Entry.Method != "" {
		t.Errorf("method %q, want none when asked for none", got.Data.Entry.Method)
	}
}

// TestOnlyTheCoreReachesTheStore is what keeps the rules in one place: a door
// that cannot import the store cannot write around them.
func TestOnlyTheCoreReachesTheStore(t *testing.T) {
	const storePath = "github.com/SamuelDenani/fin-buddy/internal/store"
	allowed := []string{"internal/core", "internal/store"}
	root := filepath.Join("..", "..")
	seen := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		dir, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		if slices.Contains(allowed, filepath.ToSlash(dir)) {
			return nil
		}
		seen++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == storePath || p == "database/sql" {
				t.Errorf("%s imports %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen == 0 {
		t.Fatal("found no files to check")
	}
}
