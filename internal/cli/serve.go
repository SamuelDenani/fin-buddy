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
	var addr, mcpAddr, zone, hosts string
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
			log := slog.New(slog.NewTextHandler(os.Stderr, nil))
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return fmt.Errorf("listening on %s: %w", addr, err)
			}
			doors := []server.Door{{Listener: ln, Handler: server.Handler(c, splitHosts(hosts), log)}}
			log.Info("serving", "address", ln.Addr().String(), "zone", loc.String())

			// Only the environment: a token in a flag shows up in the process list.
			if token := os.Getenv("FIN_MCP_TOKEN"); token != "" {
				chat, err := server.ChatHandler(c, token, log)
				if err != nil {
					// The ledger still serves its owner without the chat.
					log.Error("the chat door stays closed", "error", err)
				} else {
					ln, err := net.Listen("tcp", mcpAddr)
					if err != nil {
						return fmt.Errorf("listening on %s: %w", mcpAddr, err)
					}
					doors = append(doors, server.Door{Listener: ln, Handler: chat})
					log.Info("serving the chat", "address", ln.Addr().String())
				}
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return server.Serve(ctx, c, log, doors...)
		},
	}
	c.Flags().StringVar(&addr, "addr", envOr("FIN_ADDR", "127.0.0.1:8788"), "address to listen on [env FIN_ADDR]")
	c.Flags().StringVar(&mcpAddr, "mcp-addr", envOr("FIN_MCP_ADDR", "127.0.0.1:8789"), "address of the chat's MCP, open only when FIN_MCP_TOKEN is set [env FIN_MCP_ADDR]")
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
