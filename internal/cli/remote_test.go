package cli

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/server"
)

func TestCommandsWorkTheSameAgainstAServer(t *testing.T) {
	newLedger(t)
	c, err := core.Open(clock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	srv := httptest.NewServer(server.Handler(c, nil, slog.New(slog.NewTextHandler(io.Discard, nil))))

	here := os.Getenv("XDG_DATA_HOME")
	away := t.TempDir()
	t.Setenv("XDG_DATA_HOME", away)
	t.Setenv("FIN_SERVER", srv.URL)
	mustFin(t, "add", "expense", "-a", "32,50", "-c", "Food", "-t", "Lunch")
	sent := mustFin(t, "list")
	_, err = fin(t, "tx", "rm", "99")
	if got := ExitCode(err); got != exitNotFound {
		t.Errorf("missing entry: exit %d (%v)", got, err)
	}
	srv.Close()
	if _, err = fin(t, "list"); ExitCode(err) != exitOffline {
		t.Errorf("server off: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(away, "*")); len(left) != 0 {
		t.Errorf("a second ledger was created: %v", left)
	}

	t.Setenv("XDG_DATA_HOME", here)
	t.Setenv("FIN_SERVER", "")
	if local := mustFin(t, "list"); local != sent {
		t.Errorf("local list:\n%s\nthrough the server:\n%s", local, sent)
	}
}
