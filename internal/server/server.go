// Package server puts the core behind HTTP for the owner's own devices, and
// does what the clock asks for: recurring entries and a daily copy.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/core"
)

const maxBody = 64 << 10

// Handler serves the owner's API. Reaching it is the whole of its access
// control, so it belongs on a private network and never on a public address.
// hosts are the names it answers to besides loopback.
func Handler(c *core.Core, hosts []string, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if _, err := c.As(core.Owner).Call(r.Context(), "get_config", nil); err != nil {
			log.Error("health check", "error", err)
			http.Error(w, "the database does not answer", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("POST /v1/call/{tool}", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		tool := r.PathValue("tool")
		reply, err := call(c, w, r, tool)
		status := http.StatusOK
		if err != nil {
			status = writeFailure(w, err)
		} else {
			writeJSON(w, status, reply)
		}
		// Never the input or the reply: they are someone's finances.
		attrs := []any{"tool", tool, "status", status, "ms", time.Since(start).Milliseconds()}
		if status == http.StatusInternalServerError {
			attrs = append(attrs, "error", err)
		}
		log.Info("call", attrs...)
	})
	return guard(mux, hosts)
}

func call(c *core.Core, w http.ResponseWriter, r *http.Request, tool string) (core.Reply, error) {
	if ct, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(ct) != "application/json" {
		return core.Reply{}, core.Invalid("Content-Type must be application/json")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return core.Reply{}, core.Invalid("reading the request: %s", err)
	}
	return c.Once(r.Context(), core.Owner, r.Header.Get("Idempotency-Key"), tool, body)
}

// guard refuses what a page open in the owner's browser could send here: a
// request from another origin, or one that reached this address through a name
// the attacker controls (DNS rebinding).
func guard(next http.Handler, hosts []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !knownHost(r.Host, hosts) {
			writeJSON(w, http.StatusForbidden, core.Error{Code: core.Refused, Message: "this server does not answer to " + r.Host})
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				writeJSON(w, http.StatusForbidden, core.Error{Code: core.Refused, Message: "requests from other sites are refused"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func knownHost(hostport string, hosts []string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return host == "localhost" || slices.Contains(hosts, host)
}

func writeFailure(w http.ResponseWriter, err error) int {
	var e *core.Error
	if !errors.As(err, &e) {
		writeJSON(w, http.StatusInternalServerError, core.Error{Code: "failure", Message: "the server failed; its log says why"})
		return http.StatusInternalServerError
	}
	status := http.StatusBadRequest
	switch e.Code {
	case core.NotFound, core.Unknown:
		status = http.StatusNotFound
	case core.Refused:
		status = http.StatusConflict
	}
	writeJSON(w, status, e)
	return status
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// Door is one address and what answers there.
type Door struct {
	Listener net.Listener
	Handler  http.Handler
}

// Serve answers on every door until ctx ends, then lets running calls finish.
func Serve(ctx context.Context, c *core.Core, log *slog.Logger, doors ...Door) error {
	go func() {
		chores(ctx, c, log)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(untilNextHour(time.Now())):
				chores(ctx, c, log)
			}
		}
	}()
	failed := make(chan error, len(doors))
	servers := make([]*http.Server, len(doors))
	for i, d := range doors {
		servers[i] = &http.Server{Handler: d.Handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
		go func() { failed <- servers[i].Serve(d.Listener) }()
	}
	var err error
	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		err = errors.Join(err, s.Shutdown(stop))
	}
	return err
}

func untilNextHour(now time.Time) time.Duration {
	return now.Truncate(time.Hour).Add(time.Hour).Sub(now)
}

// chores are safe to repeat, so running every hour also covers the day the
// machine was off at midnight.
func chores(ctx context.Context, c *core.Core, log *slog.Logger) {
	if file, err := c.Backup(); err != nil {
		log.Error("daily copy", "error", err)
	} else if file != "" {
		log.Info("daily copy", "file", file)
	}
	ran, err := core.Do[core.Ran](ctx, c.As(core.System), "run_rules", core.None{})
	if err != nil {
		log.Error("recurring entries", "error", err)
	} else if ran.Data.Created > 0 {
		log.Info("recurring entries", "created", ran.Data.Created)
	}
}
