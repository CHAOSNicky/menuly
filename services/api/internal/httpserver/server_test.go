package httpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func serve(t *testing.T, h *health.Health, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler(discard, h, Routes{}).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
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
	srv := New("127.0.0.1:0", discard, health.New(discard, time.Second), Routes{})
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
			Handler(discard, c.h, Routes{}).ServeHTTP(rec, req)
			if rec.Code != c.status {
				t.Fatalf("status = %d, want %d", rec.Code, c.status)
			}
			openapitest.Check(t, req, rec)
		})
	}
}

type fakeStore struct{ called int }

func (f *fakeStore) SlugKnown(context.Context, string) (bool, error) { f.called++; return true, nil }

var _ = (*fakeStore)(nil)

// The ask endpoint answers only requests whose Host is a loopback address,
// so a Caddyfile that proxies it by mistake exposes nothing (T4 Review Focus 2).
func TestTLSAllowedRequiresLoopbackHost(t *testing.T) {
	store := &fakeStore{}
	h := Handler(discard, health.New(discard, time.Second),
		Routes{TLSAllowed: tenancy.NewTLSAllowed("menuly.co.in", store, discard)})
	for i, c := range []struct {
		host   string
		status int
		called int
	}{
		{"cafe.menuly.co.in", http.StatusNotFound, 0},
		{"menuly.co.in", http.StatusNotFound, 0},
		{"localhost", http.StatusNotFound, 0},
		{"127.0.0.1.evil.example", http.StatusNotFound, 0},
		{"127.0.0.1:8080", http.StatusOK, 1},
		{"127.0.0.1", http.StatusOK, 2},
		{"[::1]:8080", http.StatusOK, 3},
	} {
		// A different slug each time, so the handler's cache never answers.
		domain := fmt.Sprintf("cafe%d.menuly.co.in", i)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/tls/allowed?domain="+domain, nil)
		req.Host = c.host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status || store.called != c.called {
			t.Errorf("Host %q: status %d (want %d), store calls %d (want %d)", c.host, rec.Code, c.status, store.called, c.called)
		}
	}
}

// Both 404s of the ask route, the loopback guard's and the handler's, are the
// same problem response as an unknown path, and match the contract.
func TestTLSAllowedNotFoundIsAProblem(t *testing.T) {
	h := Handler(discard, health.New(discard, time.Second),
		Routes{TLSAllowed: tenancy.NewTLSAllowed("menuly.co.in", &fakeStore{}, discard)})
	for name, c := range map[string]struct{ host, domain string }{
		"public Host":    {"cafe.menuly.co.in", "cafe.menuly.co.in"},
		"invalid domain": {"127.0.0.1:8080", "menuly.co.in"},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/tls/allowed?domain="+c.domain, nil)
		req.Host = c.host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: status %d, content type %q; want 404 application/problem+json", name, rec.Code, rec.Header().Get("Content-Type"))
		}
		openapitest.Check(t, req, rec)
	}
}
