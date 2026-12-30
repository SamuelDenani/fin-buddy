package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/SamuelDenani/fin-buddy/internal/core"
)

const minToken = 32

// ChatHandler serves MCP at /mcp to whoever has the token, and nothing else.
// Unlike Handler it is made to face the internet: who comes through here is the
// chat, and the core decides what the chat may do.
func ChatHandler(c *core.Core, token string, log *slog.Logger) (http.Handler, error) {
	if len(token) < minToken {
		return nil, fmt.Errorf("the token is shorter than %d characters", minToken)
	}
	srv, err := chatServer(c.As(core.Chat), log)
	if err != nil {
		return nil, err
	}
	door := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})

	want := sha256.Sum256([]byte("Bearer " + token))
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		door.ServeHTTP(w, r)
	})
	return mux, nil
}

// chatServer registers the core's own list, so there is no second one to keep.
func chatServer(chat core.Caller, log *slog.Logger) (*mcp.Server, error) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "fin", Version: "1"}, &mcp.ServerOptions{
		Instructions: "Records the person's expenses and income. Amounts in replies are integer cents of BRL. " +
			"Use only categories and payment methods that exist, and ask when none fits.",
	})
	for _, t := range core.Tools() {
		if !slices.Contains(t.Audience, core.Chat) {
			continue
		}
		schema, err := jsonschema.ForType(reflect.TypeOf(t.Input), nil)
		if err != nil {
			return nil, fmt.Errorf("schema of %s: %w", t.Name, err)
		}
		no := false
		srv.AddTool(&mcp.Tool{
			Name: t.Name, Description: t.Description, InputSchema: schema,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: t.ReadOnly, DestructiveHint: &t.Destructive, OpenWorldHint: &no},
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			reply, err := chat.Call(ctx, t.Name, req.Params.Arguments)
			var known *core.Error
			switch {
			case errors.As(err, &known):
				log.Info("chat", "tool", t.Name, "refused", known.Code)
				return textResult(known.Message, true), nil
			case err != nil:
				log.Error("chat", "tool", t.Name, "error", err)
				return textResult("the server failed; nothing was saved", true), nil
			}
			log.Info("chat", "tool", t.Name)
			return textResult(reply.Summary+"\n"+string(reply.Data), false), nil
		})
	}
	return srv, nil
}

func textResult(text string, failed bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: failed, Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
