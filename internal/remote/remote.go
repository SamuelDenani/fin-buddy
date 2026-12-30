// Package remote is a core.Caller whose core runs in a server elsewhere.
package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/core"
)

// UnreachableError means the server gave no answer.
type UnreachableError struct {
	Server string
	// Unsure is set when the request left and no answer came back, so a change
	// may or may not have been made.
	Unsure bool
	Err    error
}

func (e *UnreachableError) Error() string {
	if e.Unsure {
		return fmt.Sprintf("%s stopped answering; check with `fin list` before trying again (%s)", e.Server, e.Err)
	}
	return fmt.Sprintf("cannot reach %s, nothing was saved (%s)", e.Server, e.Err)
}

func (e *UnreachableError) Unwrap() error { return e.Err }

type Client struct {
	base string
	http *http.Client
}

// New takes the server's address, such as https://fin.example.com.
func New(address string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(address), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, core.Invalid("FIN_SERVER must be an address like https://fin.example.com, got %q", address)
	}
	return &Client{base: u.String(), http: &http.Client{Timeout: 10 * time.Second}}, nil
}

// Call sends the request with a fresh key and, when the answer gets lost, once
// more with the same key, which the server answers without repeating the write.
func (c *Client) Call(ctx context.Context, tool string, input json.RawMessage) (core.Reply, error) {
	key := rand.Text()
	reply, err := c.send(ctx, key, tool, input)
	var lost *UnreachableError
	if errors.As(err, &lost) && lost.Unsure && ctx.Err() == nil {
		return c.retry(ctx, key, tool, input)
	}
	return reply, err
}

func (c *Client) retry(ctx context.Context, key, tool string, input json.RawMessage) (core.Reply, error) {
	reply, err := c.send(ctx, key, tool, input)
	var lost *UnreachableError
	if errors.As(err, &lost) {
		// The first attempt may have been saved even if this one never left.
		lost.Unsure = true
	}
	return reply, err
}

func (c *Client) send(ctx context.Context, key, tool string, input json.RawMessage) (core.Reply, error) {
	var reply core.Reply
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/call/"+url.PathEscape(tool), bytes.NewReader(input))
	if err != nil {
		return reply, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	res, err := c.http.Do(req)
	if err != nil {
		var dial *net.OpError
		neverLeft := errors.As(err, &dial) && dial.Op == "dial"
		return reply, &UnreachableError{Server: c.base, Unsure: !neverLeft, Err: errors.Unwrap(err)}
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return reply, &UnreachableError{Server: c.base, Unsure: true, Err: err}
	}
	if res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &reply); err != nil {
			return reply, fmt.Errorf("%s did not answer like a fin server: %w", c.base, err)
		}
		return reply, nil
	}
	var failure core.Error
	if json.Unmarshal(body, &failure) != nil || failure.Message == "" {
		return reply, fmt.Errorf("%s answered %s", c.base, res.Status)
	}
	return reply, &failure
}
