package health

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func call(t *testing.T, handler http.HandlerFunc) (int, response) {
	t.Helper()
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	var body response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return rec.Code, body
}

func TestLiveIgnoresDependencies(t *testing.T) {
	h := New(discard, time.Second, Check{Name: "database", Run: func(context.Context) error { return errors.New("down") }})
	code, body := call(t, h.Live)
	if code != http.StatusOK || body.Status != "alive" {
		t.Fatalf("got %d %+v", code, body)
	}
}

func TestReadyWhenAllChecksPass(t *testing.T) {
	h := New(discard, time.Second, Check{Name: "database", Run: func(context.Context) error { return nil }})
	code, body := call(t, h.Ready)
	if code != http.StatusOK || body.Status != "ready" || body.Checks["database"] != StatusOK {
		t.Fatalf("got %d %+v", code, body)
	}
}

func TestNotReadyWhenACheckFails(t *testing.T) {
	h := New(discard, time.Second,
		Check{Name: "database", Run: func(context.Context) error { return errors.New("connection refused: secret detail") }},
		Check{Name: "other", Run: func(context.Context) error { return nil }},
	)
	code, body := call(t, h.Ready)
	if code != http.StatusServiceUnavailable || body.Status != "not_ready" {
		t.Fatalf("got %d %+v", code, body)
	}
	if body.Checks["database"] != StatusUnavailable || body.Checks["other"] != StatusOK {
		t.Fatalf("checks = %v", body.Checks)
	}
}

func TestErrorDetailsNotExposed(t *testing.T) {
	h := New(discard, time.Second, Check{Name: "database", Run: func(context.Context) error { return errors.New("password=hunter2") }})
	rec := httptest.NewRecorder()
	h.Ready(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if got := rec.Body.String(); strings.Contains(got, "hunter2") {
		t.Fatalf("error detail leaked: %s", got)
	}
}

func TestCheckTimeout(t *testing.T) {
	h := New(discard, 50*time.Millisecond, Check{Name: "database", Run: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}})
	start := time.Now()
	code, _ := call(t, h.Ready)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", code)
	}
	if time.Since(start) > time.Second {
		t.Fatal("readiness did not respect its timeout")
	}
}

func TestDrainingIsNotReady(t *testing.T) {
	h := New(discard, time.Second)
	h.StartDraining()
	code, body := call(t, h.Ready)
	if code != http.StatusServiceUnavailable || body.Status != "draining" {
		t.Fatalf("got %d %+v", code, body)
	}
	if code, _ := call(t, h.Live); code != http.StatusOK {
		t.Fatal("liveness must stay OK while draining")
	}
}
