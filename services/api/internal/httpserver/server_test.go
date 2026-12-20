package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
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

// groupRoutes is a route table with one public route per dashboard group and
// a restaurant route; no database is needed, since a request outside its
// group never reaches the access middleware.
func groupRoutes() Routes {
	cfg := authz.Config{Domain: "menuly.co.in"}
	cfg.App = identity.AppRestaurant
	app := authz.NewRoutes(authz.NewMiddleware(cfg))
	cfg.App = identity.AppAdmin
	admin := authz.NewRoutes(authz.NewMiddleware(cfg))
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	app.Handle(http.MethodGet, "/api/auth/ping", authz.Rule{Access: authz.Public, Reason: "test"}, ok)
	app.Handle(http.MethodGet, "/api/restaurants/{rid}", authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView}, ok)
	admin.Handle(http.MethodGet, "/api/auth/ping", authz.Rule{Access: authz.Public, Reason: "test"}, ok)
	admin.Handle(http.MethodGet, "/api/admin/ping", authz.Rule{Access: authz.Public, Reason: "test"}, ok)
	admin.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/ping", authz.Rule{Access: authz.InternalRestaurant, Capability: authz.AuditView}, ok)
	return Routes{Domain: "menuly.co.in", App: app, Admin: admin}
}

func serveHost(t *testing.T, method, host, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	req.Host = host
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	Handler(discard, health.New(discard, time.Second), groupRoutes()).ServeHTTP(rec, req)
	return rec
}

func TestRouteOutsideGroupIs404(t *testing.T) {
	rid := "00000000-0000-7000-8000-0000000000a1"
	for _, c := range []struct {
		method, host, path string
		want               int
	}{
		{http.MethodGet, "app.menuly.co.in", "/api/auth/ping", http.StatusNoContent},
		{http.MethodGet, "admin.menuly.co.in", "/api/auth/ping", http.StatusNoContent},
		{http.MethodGet, "admin.menuly.co.in", "/api/admin/ping", http.StatusNoContent},
		{http.MethodGet, "app.menuly.co.in", "/api/admin/ping", http.StatusNotFound},
		{http.MethodPost, "app.menuly.co.in", "/api/admin/restaurants/" + rid + "/ping", http.StatusNotFound},
		{http.MethodDelete, "app.menuly.co.in", "/api/admin/restaurants/" + rid + "/ping", http.StatusNotFound},
		{http.MethodGet, "admin.menuly.co.in", "/api/restaurants/" + rid, http.StatusNotFound},
		{http.MethodPost, "app.menuly.co.in", "/api/auth/ping", http.StatusMethodNotAllowed},
		{http.MethodGet, "evil.example", "/api/auth/ping", http.StatusNotFound},
		{http.MethodGet, "app.menuly.co.in", "/api/unknown", http.StatusNotFound},
	} {
		rec := serveHost(t, c.method, c.host, c.path, nil)
		if rec.Code != c.want {
			t.Errorf("%s %s%s = %d, want %d", c.method, c.host, c.path, rec.Code, c.want)
		}
		if c.want >= 400 && rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s %s%s: content type %q", c.method, c.host, c.path, rec.Header().Get("Content-Type"))
		}
	}
}

func TestAdminAPIFromRestaurantHostOrApexIs404(t *testing.T) {
	for _, host := range []string{"abc.menuly.co.in", "menuly.co.in", "127.0.0.1:8080", "admin.menuly.co.in.evil.com"} {
		for _, path := range []string{"/api/admin/ping", "/api/auth/ping", "/api/admin/restaurants/00000000-0000-7000-8000-0000000000a1/ping"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				rec := serveHost(t, method, host, path, map[string]string{"X-Forwarded-Host": "admin.menuly.co.in"})
				if rec.Code != http.StatusNotFound || code(t, rec) != "not_found" {
					t.Errorf("%s %s%s = %d %q, want 404 not_found", method, host, path, rec.Code, code(t, rec))
				}
			}
		}
	}
}

func TestNoCORSHeaders(t *testing.T) {
	for _, origin := range []string{"https://abc.menuly.co.in", "https://menuly.co.in", "null", "https://evil.example", "https://app.menuly.co.in"} {
		for _, method := range []string{http.MethodOptions, http.MethodGet} {
			for _, host := range []string{"app.menuly.co.in", "admin.menuly.co.in"} {
				rec := serveHost(t, method, host, "/api/auth/ping", map[string]string{
					"Origin": origin, "Access-Control-Request-Method": "POST",
				})
				for name := range rec.Header() {
					if strings.HasPrefix(strings.ToLower(name), "access-control-") {
						t.Errorf("%s %s with Origin %s: header %s", method, host, origin, name)
					}
				}
			}
		}
	}
}

func code(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

// Without the auth email queue the reset endpoint would answer 500 for a
// known email and 202 for an unknown one, revealing which accounts exist, so
// the route table is not built at all.
func TestAPIRoutesFailsWithoutAuthEmailQueue(t *testing.T) {
	queueErr := errors.New("river client refused")
	orig := newAuthEmailQueue
	t.Cleanup(func() { newAuthEmailQueue = orig })
	newAuthEmailQueue = func(*pgxpool.Pool) (identity.EnqueueAuthEmail, error) { return nil, queueErr }
	_, err := APIRoutes(Deps{
		Config: config.Config{Env: config.EnvTest, Domain: "menuly.co.in"},
		Pools:  &db.Pools{Tenant: &pgxpool.Pool{}},
		Logger: discard,
	})
	if !errors.Is(err, queueErr) {
		t.Fatalf("APIRoutes returned %v, want %v", err, queueErr)
	}
}

// A review email queue that cannot be built stops the route table too: the
// review and decision routes would otherwise commit without emailing anyone.
func TestAPIRoutesFailsWithoutReviewQueue(t *testing.T) {
	queueErr := errors.New("river client refused")
	origAuth, origReview := newAuthEmailQueue, newReviewQueue
	t.Cleanup(func() { newAuthEmailQueue, newReviewQueue = origAuth, origReview })
	newAuthEmailQueue = func(*pgxpool.Pool) (identity.EnqueueAuthEmail, error) { return nil, nil }
	newReviewQueue = func(*pgxpool.Pool) (content.Notifier, error) { return nil, queueErr }
	_, err := APIRoutes(Deps{
		Config: config.Config{Env: config.EnvTest, Domain: "menuly.co.in"},
		Pools:  &db.Pools{Tenant: &pgxpool.Pool{}},
		Logger: discard,
	})
	if !errors.Is(err, queueErr) {
		t.Fatalf("APIRoutes returned %v, want %v", err, queueErr)
	}
}
