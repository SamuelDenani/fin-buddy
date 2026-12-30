package cli

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// TestSessionOutput replays a long session and compares everything it prints,
// errors included. The golden file was recorded before the commands moved to
// internal/core, so it is what proves the move changed nothing a person sees.
func TestSessionOutput(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("FIN_SERVER", "")
	clock = func() time.Time { return time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { clock = time.Now })

	script, err := os.ReadFile(filepath.Join("testdata", "session.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(string(script)), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			got.WriteString(line + "\n")
			continue
		}
		got.WriteString("$ fin " + line + "\n" + transcript(t, strings.Split(line, "|")))
	}

	golden := filepath.Join("testdata", "session.golden")
	if *update {
		if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
	command := ""
	for i := range wantLines {
		if strings.HasPrefix(wantLines[i], "$ ") {
			command = wantLines[i]
		}
		if i >= len(gotLines) || gotLines[i] != wantLines[i] {
			g := "(end)"
			if i < len(gotLines) {
				g = gotLines[i]
			}
			t.Fatalf("line %d, after %q:\n got %q\nwant %q", i+1, command, g, wantLines[i])
		}
	}
	if len(gotLines) != len(wantLines) {
		t.Fatalf("%d extra lines", len(gotLines)-len(wantLines))
	}
}

// transcript runs one command and returns stdout and stderr in the order they
// were written, plus the error main would print.
func transcript(t *testing.T, args []string) string {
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
	stderr := os.Stderr
	os.Stderr = w
	stdout, runErr := fin(t, args...)
	os.Stderr = stderr
	w.Close()
	text := <-out + stdout
	if runErr != nil {
		text += "error: " + runErr.Error() + "\n"
	}
	return text
}
