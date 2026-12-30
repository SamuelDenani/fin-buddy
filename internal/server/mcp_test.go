package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/model"
)

const testToken = "test-token-test-token-test-token-test"

type withToken struct{ token string }

func (t withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(r)
}

// chatSession connects a real MCP client to the chat's door.
func chatSession(t *testing.T, c *core.Core) *mcp.ClientSession {
	t.Helper()
	h, err := ChatHandler(c, testToken, quiet)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: withToken{testToken}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func ask(t *testing.T, s *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestTheChatSeesTheCoresListAndNoMore(t *testing.T) {
	s := chatSession(t, openCore(t, t.TempDir(), time.Now()))
	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, tool := range list.Tools {
		got = append(got, tool.Name)
	}
	for _, tool := range core.Tools() {
		if slices.Contains(tool.Audience, core.Chat) {
			want = append(want, tool.Name)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("tools = %v, want %v", got, want)
	}
	if _, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_entries"}); err == nil {
		t.Error("the chat listed entries")
	}
}

func TestTheChatRecordsAndTakesBackOnlyItsOwn(t *testing.T) {
	c := openCore(t, t.TempDir(), time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC))
	owner := c.As(core.Owner)
	do[any](t, owner, "add_category", core.AddCategory{Name: "Food"})
	do[any](t, owner, "add_category", core.AddCategory{Name: "Salary", Kind: "income"})
	do[any](t, owner, "set_budget", core.SetBudget{Category: "Food", Amount: "50"})
	do[any](t, owner, "add_entry", core.AddEntry{Type: model.Expense, Amount: "40", Category: "Food", Title: "Private"})
	s := chatSession(t, c)

	lunch := map[string]any{"type": "expense", "amount": "32.00", "category": "Food", "title": "Lunch"}
	text, failed := ask(t, s, "add_entry", lunch)
	if failed || !strings.Contains(text, "added expense #2: R$ 32,00") {
		t.Fatalf("add_entry: %s", text)
	}
	if strings.Contains(text, "alert") || strings.Contains(text, "budget") {
		t.Errorf("the reply tells what the category spent: %s", text)
	}
	if got := do[[]core.Entry](t, owner, "list_entries", core.ListEntries{}); len(got) != 2 || got[0].Title != "Lunch" {
		t.Errorf("the owner sees %+v", got)
	}

	if text, failed = ask(t, s, "add_entry", lunch); !failed || !strings.Contains(text, "repeat of entry #2") {
		t.Errorf("a repeat went through: %s", text)
	}
	lunch["repeat"] = true
	if text, failed = ask(t, s, "add_entry", lunch); failed {
		t.Errorf("a confirmed repeat was refused: %s", text)
	}

	// Someone else's entry and one that does not exist look the same.
	theirs, failed1 := ask(t, s, "delete_entry", map[string]any{"id": 1})
	missing, failed2 := ask(t, s, "delete_entry", map[string]any{"id": 99})
	if !failed1 || !failed2 || strings.Replace(theirs, "#1", "#99", 1) != missing {
		t.Errorf("theirs: %s\nmissing: %s", theirs, missing)
	}
	if text, failed = ask(t, s, "delete_entry", map[string]any{"id": 3}); failed {
		t.Errorf("the chat could not take back its own: %s", text)
	}
	title := "Lunch with Ana"
	do[any](t, owner, "edit_entry", core.EditEntry{ID: 2, Title: &title})
	if text, failed = ask(t, s, "delete_entry", map[string]any{"id": 2}); !failed {
		t.Errorf("the chat deleted what the owner had changed: %s", text)
	}

	text, _ = ask(t, s, "month_summary", nil)
	if !strings.Contains(text, "2026-05: income R$ 0,00, expenses R$ 72,00, -R$ 22,00 left of a R$ 50,00 budget") {
		t.Errorf("month_summary: %s", text)
	}
	if strings.Contains(text, "Food") || strings.Contains(text, "Private") {
		t.Errorf("month_summary shows more than totals: %s", text)
	}

	text, failed = ask(t, s, "add_entry", map[string]any{"type": "expense", "amount": "1", "category": "Bus", "title": "x"})
	if !failed || !strings.HasSuffix(text, "use one of: Food") {
		t.Errorf("unknown category: %s", text)
	}
	if text, failed = ask(t, s, "add_entry", map[string]any{"type": "expense", "amount": "1", "category": "Food", "title": "x", "actor": "owner"}); !failed {
		t.Errorf("the chat named its own actor: %s", text)
	}
}

func TestTheChatDoorOpensOnlyWithTheToken(t *testing.T) {
	c := openCore(t, t.TempDir(), time.Now())
	if _, err := ChatHandler(c, "short", quiet); err == nil {
		t.Error("a short token was accepted")
	}
	h, err := ChatHandler(c, testToken, quiet)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	good := "Bearer " + testToken
	for _, tc := range []struct {
		path, auth string
		want       int
	}{
		{"/mcp", "", 401},
		{"/mcp", testToken, 401},
		{"/mcp", "Bearer " + testToken + "x", 401},
		{"/mcp", good, 200},
		{"/", good, 404},
		{"/healthz", good, 404},
		{"/v1/call/list_entries", good, 404},
	} {
		header := map[string]string{"Accept": "application/json, text/event-stream"}
		if tc.auth != "" {
			header["Authorization"] = tc.auth
		}
		if got, body := post(t, srv.URL+tc.path, header, list); got != tc.want {
			t.Errorf("%s with %q: %d %s, want %d", tc.path, tc.auth, got, body, tc.want)
		}
	}
	// And the private door does not answer MCP.
	private := httptest.NewServer(Handler(c, nil, quiet))
	defer private.Close()
	if got, _ := post(t, private.URL+"/mcp", map[string]string{"Authorization": good}, list); got != 404 {
		t.Errorf("the private door answered /mcp with %d", got)
	}
}
