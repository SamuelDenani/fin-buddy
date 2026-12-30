package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
	"github.com/SamuelDenani/fin-buddy/internal/remote"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// openCore opens the ledger under dir with a fixed clock.
func openCore(t *testing.T, dir string, now time.Time) *core.Core {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", dir)
	c, err := core.Open(func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func do[Out any](t *testing.T, c core.Caller, tool string, in any) Out {
	t.Helper()
	res, err := core.Do[Out](context.Background(), c, tool, in)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return res.Data
}

func saoPaulo(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

var lunch = core.AddEntry{Type: model.Expense, Amount: "32.50", Category: "Food", Title: "Lunch"}

func TestRemoteCallsReachTheServersLedger(t *testing.T) {
	// 23:30 in São Paulo is already the next day in UTC.
	late := time.Date(2026, 5, 20, 23, 30, 0, 0, saoPaulo(t))
	c := openCore(t, t.TempDir(), late)
	srv := httptest.NewServer(Handler(c, nil, quiet))
	defer srv.Close()
	client, err := remote.New(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}

	do[any](t, client, "add_category", core.AddCategory{Name: "Food"})
	added := do[core.Added](t, client, "add_entry", lunch)
	if added.Entry.Date != "2026-05-20" {
		t.Errorf("date = %s, want the day it is in São Paulo", added.Entry.Date)
	}
	if got := do[[]core.Entry](t, c.As(core.Owner), "list_entries", core.ListEntries{}); len(got) != 1 || got[0].Amount != 3250 {
		t.Errorf("the server's ledger has %+v", got)
	}

	for tool, want := range map[string]core.Code{"delete_entry": core.NotFound, "no_such_tool": core.Unknown} {
		_, err := core.Do[any](context.Background(), client, tool, core.ByID{ID: 9})
		if e, ok := err.(*core.Error); !ok || e.Code != want {
			t.Errorf("%s: %v, want code %s", tool, err, want)
		}
	}
}

func post(t *testing.T, url string, header map[string]string, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestTheSameKeyWritesOnce(t *testing.T) {
	c := openCore(t, t.TempDir(), time.Now())
	do[any](t, c.As(core.Owner), "add_category", core.AddCategory{Name: "Food"})
	srv := httptest.NewServer(Handler(c, nil, quiet))
	defer srv.Close()
	url := srv.URL + "/v1/call/add_entry"
	key := map[string]string{"Idempotency-Key": "k1"}
	body := `{"type":"expense","amount":"1","category":"Food","title":"x"}`

	_, first := post(t, url, key, body)
	status, second := post(t, url, key, body)
	if status != 200 || first != second {
		t.Errorf("the repeat got %d %s, want the first reply %s", status, second, first)
	}
	if status, _ := post(t, url, key, strings.Replace(body, `"1"`, `"2"`, 1)); status != http.StatusConflict {
		t.Errorf("the key was accepted for another entry: %d", status)
	}
	if got := do[[]core.Entry](t, c.As(core.Owner), "list_entries", core.ListEntries{}); len(got) != 1 {
		t.Errorf("%d entries, want 1", len(got))
	}
}

func TestOtherSitesAreRefused(t *testing.T) {
	c := openCore(t, t.TempDir(), time.Now())
	srv := httptest.NewServer(Handler(c, []string{"fin.example.com"}, quiet))
	defer srv.Close()
	url := srv.URL + "/v1/call/list_entries"
	for _, tc := range []struct {
		name   string
		header map[string]string
		want   int
	}{
		{"loopback", nil, 200},
		{"its own name", map[string]string{"Host": "fin.example.com"}, 200},
		{"its own page", map[string]string{"Host": "fin.example.com", "Origin": "https://fin.example.com"}, 200},
		{"rebound name", map[string]string{"Host": "evil.example"}, 403},
		{"another site", map[string]string{"Origin": "https://evil.example"}, 403},
		{"a form", map[string]string{"Content-Type": "text/plain"}, 400},
	} {
		if status, body := post(t, url, tc.header, "{}"); status != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.name, status, body, tc.want)
		}
	}
}

func TestChoresRecordRulesAndKeepACopyThatRestores(t *testing.T) {
	dir := t.TempDir()
	c := openCore(t, dir, time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC))
	owner := c.As(core.Owner)
	do[any](t, owner, "add_category", core.AddCategory{Name: "Food"})
	do[any](t, owner, "add_entry", lunch)
	do[any](t, owner, "add_rule", core.AddRule{Type: model.Expense, Amount: "10", Category: "Food", Title: "Sub", Day: 5})
	c.Close()

	c = openCore(t, dir, time.Date(2026, 6, 7, 0, 10, 0, 0, time.UTC))
	chores(context.Background(), c, quiet)
	chores(context.Background(), c, quiet)
	if got := do[[]core.Entry](t, c.As(core.Owner), "list_entries", core.ListEntries{Month: "2026-06"}); len(got) != 1 {
		t.Errorf("June has %d entries, want the one the rule owes", len(got))
	}

	// The copy came first, so it holds the ledger as it was: only the lunch.
	copies, _ := filepath.Glob(filepath.Join(dir, "fin", "backups", "*"))
	if len(copies) != 1 || filepath.Base(copies[0]) != "fin-2026-06-07.db" {
		t.Fatalf("copies = %v", copies)
	}
	restored := t.TempDir()
	b, err := os.ReadFile(copies[0])
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(restored, "fin"), 0o755)
	if err := os.WriteFile(filepath.Join(restored, "fin", "fin.db"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	r := openCore(t, restored, time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC))
	in := core.Diagnose{Month: "2026-05"}
	want, _ := json.Marshal(do[core.Diagnosis](t, c.As(core.Owner), "diagnose", in))
	got, _ := json.Marshal(do[core.Diagnosis](t, r.As(core.Owner), "diagnose", in))
	if string(got) != string(want) || !strings.Contains(string(got), "3250") {
		t.Errorf("restored totals %s, want %s", got, want)
	}
}

func TestServeStopsCleanly(t *testing.T) {
	c := openCore(t, t.TempDir(), time.Now())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, c, quiet, Door{ln, Handler(c, nil, quiet)}) }()
	res, err := http.Get("http://" + ln.Addr().String() + "/healthz")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("healthz: %v %v", res, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("still serving after being told to stop")
	}
}
