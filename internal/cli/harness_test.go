package cli

import (
	"io"
	"os"
	"testing"
)

// fin runs one command line the way main does, against the database under the
// test's own XDG_DATA_HOME, and returns what it printed to stdout.
func fin(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		out <- string(b)
	}()

	stdout := os.Stdout
	os.Stdout = w
	root := newRoot()
	root.SetArgs(args)
	runErr := root.Execute()
	os.Stdout = stdout
	w.Close()

	// Cobra skips the post-run hook when a command fails, so the store may
	// still be open. Closing it twice is harmless.
	if app != nil && app.Store != nil {
		app.Store.Close()
	}
	return <-out, runErr
}

func mustFin(t *testing.T, args ...string) string {
	t.Helper()
	out, err := fin(t, args...)
	if err != nil {
		t.Fatalf("fin %v: %v", args, err)
	}
	return out
}

// newLedger gives the test an empty database with one credit card, one expense
// category and one income category.
func newLedger(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	mustFin(t, "method", "add", "-n", "Card", "-k", "credit")
	mustFin(t, "category", "add", "-n", "Food")
	mustFin(t, "category", "add", "-n", "Salary", "--kind", "income")
}
