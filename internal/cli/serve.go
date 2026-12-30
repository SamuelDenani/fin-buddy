package cli

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the container has no zone files

	"github.com/spf13/cobra"

	"github.com/SamuelDenani/fin-buddy/internal/core"
	"github.com/SamuelDenani/fin-buddy/internal/server"
)

func newServeCmd() *cobra.Command {
	var addr, zone, hosts string
	c := &cobra.Command{
		Use:   "serve",
		Short: "Serve the local ledger to your other devices",
		Long: "Serves the local database over HTTP, records recurring entries as they come due and\n" +
			"copies the database once a day. Anyone who can reach it can read and change\n" +
			"everything: keep it on a private network. Other machines use it by setting\n" +
			"FIN_SERVER to its address.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			loc, err := time.LoadLocation(zone)
			if err != nil {
				return core.Invalid("unknown time zone %q", zone)
			}
			c, err := core.Open(func() time.Time { return clock().In(loc) })
			if err != nil {
				return err
			}
			defer c.Close()
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return fmt.Errorf("listening on %s: %w", addr, err)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			log := slog.New(slog.NewTextHandler(os.Stderr, nil))
			log.Info("serving", "address", ln.Addr().String(), "zone", loc.String())
			return server.Serve(ctx, ln, c, splitHosts(hosts), log)
		},
	}
	c.Flags().StringVar(&addr, "addr", envOr("FIN_ADDR", "127.0.0.1:8788"), "address to listen on [env FIN_ADDR]")
	c.Flags().StringVar(&zone, "tz", envOr("FIN_TZ", "Local"), "time zone that decides which day it is [env FIN_TZ]")
	c.Flags().StringVar(&hosts, "hosts", os.Getenv("FIN_HOSTS"), "comma-separated names it answers to besides localhost [env FIN_HOSTS]")
	return c
}

func splitHosts(s string) []string {
	var out []string
	for _, h := range strings.Split(s, ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			out = append(out, h)
		}
	}
	return out
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
