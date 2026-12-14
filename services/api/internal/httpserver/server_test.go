package httpserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func serve(t *testing.T, h *health.Health, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler(discard, h).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	return rec
}

func TestHealthRoutes(t *testing.T) {
	failing := health.New(discard, time.Second, health.Check{
		Name: "database",
		Run:  func(context.Context) error { return errors.New("down") },
	})
	cases := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/health/live", http.StatusOK},
		{http.MethodGet, "/health/ready", http.StatusServiceUnavailable},
		{http.MethodPost, "/health/live", http.StatusMethodNotAllowed},
		{http.MethodGet, "/healthz", http.StatusNotFound},
		{http.MethodGet, "/api/anything", http.StatusNotFound},
	}
	for _, c := range cases {
		if got := serve(t, failing, c.method, c.path).Code; got != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, got, c.want)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := serve(t, health.New(discard, time.Second), http.MethodGet, "/health/ready")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
		"Content-Type":           "application/json",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestServerTimeoutsSet(t *testing.T) {
	srv := New("127.0.0.1:0", discard, health.New(discard, time.Second))
	if srv.ReadHeaderTimeout == 0 || srv.ReadTimeout == 0 || srv.WriteTimeout == 0 || srv.IdleTimeout == 0 {
		t.Fatal("all server timeouts must be set")
	}
}

// TestHealthResponsesMatchContract validates real responses against
// openapi/openapi.yaml (design note 3).
func TestHealthResponsesMatchContract(t *testing.T) {
	failing := health.New(discard, time.Second, health.Check{
		Name: "database",
		Run:  func(context.Context) error { return errors.New("down") },
	})
	cases := []struct {
		name   string
		h      *health.Health
		path   string
		status int
	}{
		{"live", health.New(discard, time.Second), "/health/live", http.StatusOK},
		{"ready", health.New(discard, time.Second), "/health/ready", http.StatusOK},
		{"not ready", failing, "/health/ready", http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, c.path, nil)
			rec := httptest.NewRecorder()
			Handler(discard, c.h).ServeHTTP(rec, req)
			if rec.Code != c.status {
				t.Fatalf("status = %d, want %d", rec.Code, c.status)
			}
			openapitest.Check(t, req, rec)
		})
	}
}
