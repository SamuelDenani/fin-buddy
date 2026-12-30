package remote

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestALostAnswerIsAskedAgainWithTheSameKey(t *testing.T) {
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if len(keys) == 1 {
			panic(http.ErrAbortHandler) // the connection drops after the write
		}
		w.Write([]byte(`{"summary":"ok","data":null}`))
	}))
	defer srv.Close()
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := c.Call(context.Background(), "add_entry", []byte("{}"))
	if err != nil || reply.Summary != "ok" {
		t.Fatalf("%+v, %v", reply, err)
	}
	if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] {
		t.Errorf("keys = %q, want the same one twice", keys)
	}
}

func TestSaysWhetherAnythingMayHaveBeenSaved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	c, _ := New(srv.URL)
	_, err := c.Call(context.Background(), "add_entry", nil)
	var lost *UnreachableError
	if !errors.As(err, &lost) || !lost.Unsure || strings.Contains(err.Error(), "nothing was saved") {
		t.Errorf("answers lost twice: %v", err)
	}
	srv.Close()
	_, err = c.Call(context.Background(), "add_entry", nil)
	if !errors.As(err, &lost) || lost.Unsure || !strings.Contains(err.Error(), "nothing was saved") {
		t.Errorf("server off: %v", err)
	}
}

func TestAddress(t *testing.T) {
	for _, bad := range []string{"fin.example.com", "ftp://x", "https://", " "} {
		if _, err := New(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
