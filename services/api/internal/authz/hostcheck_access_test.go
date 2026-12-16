package authz_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
)

// hostCheckRouter serves GET /internal/host-check behind the HostCheck rule.
func hostCheckRouter(t *testing.T) http.Handler {
	t.Helper()
	rs := authz.NewRoutes(nil).WithDomain("menuly.co.in")
	rs.Handle(http.MethodGet, "/internal/host-check", authz.Rule{Access: authz.HostCheck,
		Reason: "Caddy's forward_auth on restaurant hosts, called on the instance"}, ok200)
	r := chi.NewRouter()
	rs.Mount(r)
	return r
}

// The host check answers only a process on the instance (a loopback peer)
// that carries a restaurant host: Caddy's forward_auth sends the visitor's
// Host, so Loopback (which wants a loopback Host) cannot serve it.
func TestHostCheckAccess(t *testing.T) {
	h := hostCheckRouter(t)
	for _, c := range []struct {
		name, peer, host string
		want             int
	}{
		{"loopback peer, slug host", "127.0.0.1:50000", "cafe.menuly.co.in", http.StatusOK},
		{"loopback peer, slug host with a port", "127.0.0.1:50000", "cafe.menuly.co.in:8443", http.StatusOK},
		{"loopback peer, IPv6 loopback", "[::1]:50000", "cafe.menuly.co.in", http.StatusOK},
		{"loopback peer, upper case host", "127.0.0.1:50000", "CAFE.MENULY.CO.IN", http.StatusOK},
		{"public peer", "192.0.2.10:50000", "cafe.menuly.co.in", http.StatusNotFound},
		{"private peer", "10.0.0.5:50000", "cafe.menuly.co.in", http.StatusNotFound},
		{"unparsable peer", "garbage", "cafe.menuly.co.in", http.StatusNotFound},
		{"loopback Host", "127.0.0.1:50000", "127.0.0.1:8080", http.StatusNotFound},
		{"app host", "127.0.0.1:50000", "app.menuly.co.in", http.StatusNotFound},
		{"admin host", "127.0.0.1:50000", "admin.menuly.co.in", http.StatusNotFound},
		{"apex", "127.0.0.1:50000", "menuly.co.in", http.StatusNotFound},
		{"nested label", "127.0.0.1:50000", "a.b.menuly.co.in", http.StatusNotFound},
		{"another domain", "127.0.0.1:50000", "cafe.example.test", http.StatusNotFound},
		{"invalid slug", "127.0.0.1:50000", "-cafe.menuly.co.in", http.StatusNotFound},
		{"empty host", "127.0.0.1:50000", "", http.StatusNotFound},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/host-check", nil)
		req.RemoteAddr, req.Host = c.peer, c.host
		// A forwarded address never makes a public peer a loopback one.
		req.Header.Set("X-Forwarded-For", "127.0.0.1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
	}
}

func TestRoutesRefuseIncompleteHostCheckRules(t *testing.T) {
	for name, build := range map[string]func(){
		"without a reason": func() {
			authz.NewRoutes(nil).WithDomain("menuly.co.in").Handle("GET", "/internal/x", authz.Rule{Access: authz.HostCheck}, ok200)
		},
		"without a domain": func() {
			authz.NewRoutes(nil).Handle("GET", "/internal/x", authz.Rule{Access: authz.HostCheck, Reason: "x"}, ok200)
		},
		"with a capability": func() {
			authz.NewRoutes(nil).WithDomain("menuly.co.in").Handle("GET", "/internal/x",
				authz.Rule{Access: authz.HostCheck, Reason: "x", Capability: authz.DashboardView}, ok200)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("Handle accepted the rule")
				}
			}()
			build()
		})
	}
}

// The API mounts the host check with the HostCheck rule, so the completeness
// walk sees it and the loopback guard cannot replace it.
func TestHostCheckRouteIsMounted(t *testing.T) {
	r := httpserver.Router(discard, health.New(discard, time.Second), realRoutes(t))
	found := false
	_ = chi.Walk(r, func(method, route string, h http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodGet && route == "/internal/host-check" {
			found = authz.Declared(h)
		}
		return nil
	})
	if !found {
		t.Fatal("GET /internal/host-check is not mounted as a declared route")
	}
}
