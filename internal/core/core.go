// Package core holds every action on the ledger, once. The CLI, the TUI and any
// door added later translate their input into a Call and show the Reply; rules
// and writes live only here.
package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/config"
	"github.com/SamuelDenani/fin-buddy/internal/dates"
	"github.com/SamuelDenani/fin-buddy/internal/store"
)

// Actor is who is asking. The door sets it from how it was reached; it is never
// part of a tool's input, where the caller could choose it.
type Actor string

const (
	Owner  Actor = "owner"
	Chat   Actor = "chat"
	System Actor = "system" // the server's own clock
)

// Tool is one action. Everything a door needs to offer it is here.
type Tool struct {
	Name        string
	Description string
	ReadOnly    bool
	Destructive bool // it removes something
	Audience    []Actor
	Input       any // zero value of the input struct, for doors that publish a schema
	run         func(*call, json.RawMessage) (string, any, error)
}

// Reply is what every door gets back: a line for a person and data for code.
type Reply struct {
	Summary string          `json:"summary"`
	Data    json.RawMessage `json:"data"`
}

// Caller runs a tool as one actor. Core.As returns the in-process one.
type Caller interface {
	Call(ctx context.Context, tool string, input json.RawMessage) (Reply, error)
}

type Core struct {
	store *store.Store
	now   func() time.Time
	tools map[string]Tool
}

// Open opens the default database. See New for now.
func Open(now func() time.Time) (*Core, error) {
	st, err := store.Open()
	if err != nil {
		return nil, err
	}
	return New(st, now), nil
}

// New builds the core over an open store. now also decides the time zone in
// which "today" is read.
func New(st *store.Store, now func() time.Time) *Core {
	c := &Core{store: st, now: now, tools: map[string]Tool{}}
	for _, t := range Tools() {
		c.tools[t.Name] = t
	}
	return c
}

func (c *Core) Close() error { return c.store.Close() }

func (c *Core) As(actor Actor) Caller { return door{c, actor} }

type door struct {
	core  *Core
	actor Actor
}

func (d door) Call(ctx context.Context, tool string, input json.RawMessage) (Reply, error) {
	return d.core.call(ctx, tool, input, d.actor, "")
}

// Once is Call for a door that may deliver the same request twice: with the
// same key, a write happens once and every repeat gets the first reply.
func (c *Core) Once(ctx context.Context, actor Actor, key, tool string, input json.RawMessage) (Reply, error) {
	return c.call(ctx, tool, input, actor, key)
}

const receiptLife = 30 * 24 * time.Hour

// call is the state of one Call while its tool runs.
type call struct {
	store    *store.Store
	now      time.Time
	actor    Actor
	tool     string
	readOnly bool
}

func (c *Core) call(ctx context.Context, name string, input json.RawMessage, actor Actor, key string) (Reply, error) {
	t, ok := c.tools[name]
	// A tool the actor may not use looks the same as one that does not exist.
	if !ok || !slices.Contains(t.Audience, actor) {
		return Reply{}, &Error{Unknown, fmt.Sprintf("unknown tool %q", name)}
	}
	if err := ctx.Err(); err != nil {
		return Reply{}, err
	}

	var reply Reply
	run := func(st *store.Store) error {
		in := &call{store: st, now: c.now(), actor: actor, tool: name, readOnly: t.ReadOnly}
		summary, data, err := t.run(in, input)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("encoding the reply of %s: %w", name, err)
		}
		reply = Reply{Summary: summary, Data: raw}
		return nil
	}
	var err error
	switch {
	case t.ReadOnly:
		err = run(c.store)
	case key == "":
		err = c.store.InTx(run)
	default:
		err = c.store.InTx(func(st *store.Store) error { return c.once(st, key, name, input, actor, &reply, run) })
	}
	if err != nil {
		return Reply{}, classify(err)
	}
	return reply, nil
}

// once runs a write unless its key has a receipt. The receipt is saved in the
// write's own transaction, so there is never one without the other.
func (c *Core) once(st *store.Store, key, tool string, input json.RawMessage, actor Actor, reply *Reply, run func(*store.Store) error) error {
	request := fmt.Sprintf("%s %s %x", actor, tool, sha256.Sum256(input))
	old, found, err := st.GetReceipt(key)
	if err != nil {
		return err
	}
	if found {
		if old.Request != request {
			return refused("this idempotency key was already used for something else")
		}
		return json.Unmarshal([]byte(old.Reply), reply)
	}
	if err := run(st); err != nil {
		return err
	}
	raw, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	now := c.now()
	return st.SaveReceipt(store.Receipt{Key: key, At: now.Unix(), Request: request, Reply: string(raw)}, now.Add(-receiptLife).Unix())
}

func (c *call) today() string { return c.now.Format(dates.Layout) }

func (c *call) config() (*config.Config, error) {
	values, err := c.store.ConfigValues()
	if err != nil {
		return nil, err
	}
	return config.New(values), nil
}

// record writes down a change, in the transaction that makes it. A nil side
// means the target did not exist.
func (c *call) record(target string, before, after any) error {
	if c.readOnly {
		return fmt.Errorf("%s is read-only and tried to change %s", c.tool, target)
	}
	e := store.Event{At: c.now.Unix(), Actor: string(c.actor), Tool: c.tool, Target: target}
	for _, side := range []struct {
		value any
		dst   *string
	}{{before, &e.Before}, {after, &e.After}} {
		if side.value == nil {
			continue
		}
		b, err := json.Marshal(side.value)
		if err != nil {
			return fmt.Errorf("encoding event: %w", err)
		}
		*side.dst = string(b)
	}
	return c.store.AppendEvent(e)
}

// define ties a tool's name to its input type. Unknown fields are refused, so a
// misspelled one is an error and not a silent default.
func define[In any](t Tool, run func(*call, In) (string, any, error)) Tool {
	var zero In
	t.Input = zero
	if t.Audience == nil {
		t.Audience = []Actor{Owner}
	}
	t.run = func(c *call, raw json.RawMessage) (string, any, error) {
		var in In
		if len(raw) > 0 {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				return "", nil, Invalid("%s: bad input: %s", t.Name, err)
			}
			if dec.More() {
				return "", nil, Invalid("%s: bad input: more than one value", t.Name)
			}
		}
		return run(c, in)
	}
	return t
}

// Result is a Reply with its data decoded.
type Result[Out any] struct {
	Summary string
	Data    Out
	Raw     json.RawMessage
}

// Do calls a tool from Go code. It goes through JSON even in process, so the
// same code works when the Caller is on the other side of a network.
func Do[Out any](ctx context.Context, c Caller, tool string, input any) (Result[Out], error) {
	var res Result[Out]
	raw, err := json.Marshal(input)
	if err != nil {
		return res, fmt.Errorf("encoding the input of %s: %w", tool, err)
	}
	reply, err := c.Call(ctx, tool, raw)
	if err != nil {
		return res, err
	}
	res.Summary, res.Raw = reply.Summary, reply.Data
	if err := json.Unmarshal(reply.Data, &res.Data); err != nil {
		return res, fmt.Errorf("decoding the reply of %s: %w", tool, err)
	}
	return res, nil
}

// Code says what kind of failure an Error is, for doors to translate.
type Code string

const (
	BadInput Code = "invalid"   // fix the input and try again
	NotFound Code = "not_found" // the name or id does not exist
	Refused  Code = "refused"   // valid, but a rule of the ledger forbids it
	Unknown  Code = "unknown_tool"
)

type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func Invalid(format string, a ...any) error {
	return &Error{BadInput, fmt.Sprintf(format, a...)}
}

func refused(format string, a ...any) error {
	return &Error{Refused, fmt.Sprintf(format, a...)}
}

func classify(err error) error {
	var e *Error
	switch {
	case errors.As(err, &e):
		return e
	case errors.Is(err, store.ErrNotFound):
		return &Error{NotFound, err.Error()}
	case errors.Is(err, store.ErrRefused), store.IsConstraint(err):
		return &Error{Refused, err.Error()}
	}
	return err
}
