package authz_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

var ok200 = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

// realRoutes is the route table the API serves, without a database (the
// handlers are only walked, never called).
func realRoutes(t *testing.T) httpserver.Routes {
	t.Helper()
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: "menuly.co.in"},
		Logger: discard,
	})
	if err != nil {
		t.Fatal(err)
	}
	routes.TLSAllowed = ok200
	routes.HostCheck = ok200
	return routes
}

// unruled walks a router and returns the routes whose handler was not
// declared through authz.Routes.
func unruled(t *testing.T, r chi.Routes) []string {
	t.Helper()
	var out []string
	err := chi.Walk(r, func(method, route string, h http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !authz.Declared(h) {
			out = append(out, method+" "+route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// TestEveryRouteHasARule is the completeness check of doc 13 §2.7: every
// mounted route carries an access rule.
func TestEveryRouteHasARule(t *testing.T) {
	r := httpserver.Router(discard, health.New(discard, time.Second), realRoutes(t))
	if bad := unruled(t, r); len(bad) > 0 {
		t.Fatalf("routes without an access rule: %v", bad)
	}
	n := 0
	_ = chi.Walk(r, func(string, string, http.Handler, ...func(http.Handler) http.Handler) error { n++; return nil })
	if n < 3 { // health live, ready and the TLS check at least
		t.Fatalf("walked %d routes; the walk does not see the router", n)
	}
}

// The check catches a route registered beside authz.Routes, also one that
// shares a declared pattern.
func TestEveryRouteHasARuleCatchesUndeclaredRoute(t *testing.T) {
	routes := realRoutes(t)
	routes.App.Handle(http.MethodGet, "/api/auth/probe", authz.Rule{Access: authz.Public, Reason: "test route"}, ok200)
	r := httpserver.Router(discard, health.New(discard, time.Second), routes)
	r.Get("/api/rogue", ok200)
	r.Post("/api/auth/probe", ok200)
	bad := unruled(t, r)
	for _, want := range []string{"GET /api/rogue", "POST /api/auth/probe"} {
		if !slices.Contains(bad, want) {
			t.Errorf("undeclared %s not reported; got %v", want, bad)
		}
	}
	if slices.Contains(bad, "GET /api/auth/probe") {
		t.Errorf("declared route reported: %v", bad)
	}
}

func TestRoutesRefuseIncompleteRules(t *testing.T) {
	m := authz.NewMiddleware(authz.Config{App: "restaurant", Domain: "menuly.co.in"})
	admin := authz.NewMiddleware(authz.Config{App: "admin", Domain: "menuly.co.in"})
	for _, c := range []struct {
		name    string
		m       *authz.Middleware
		method  string
		pattern string
		rule    authz.Rule
	}{
		{"public without reason", m, "POST", "/api/auth/x", authz.Rule{Access: authz.Public}},
		{"premfa without reason", m, "GET", "/api/auth/x", authz.Rule{Access: authz.PreMFA}},
		{"loopback without reason", nil, "GET", "/internal/x", authz.Rule{Access: authz.Loopback}},
		{"restaurant without capability", m, "GET", "/api/restaurants/{rid}", authz.Rule{Access: authz.Restaurant}},
		{"internal without capability", admin, "GET", "/api/admin/x", authz.Rule{Access: authz.Internal}},
		{"internal restaurant without capability", admin, "GET", "/api/admin/restaurants/{rid}", authz.Rule{Access: authz.InternalRestaurant}},
		{"no access type", m, "GET", "/api/x", authz.Rule{Reason: "x"}},
		{"capability on a public rule", m, "GET", "/api/auth/x", authz.Rule{Access: authz.Public, Reason: "x", Capability: authz.DashboardView}},
		{"unknown capability", m, "GET", "/api/restaurants/{rid}", authz.Rule{Access: authz.Restaurant, Capability: "made.up"}},
		{"internal capability on a restaurant rule", m, "GET", "/api/restaurants/{rid}", authz.Rule{Access: authz.Restaurant, Capability: authz.AuditView}},
		{"restaurant capability on an internal rule", admin, "GET", "/api/admin/x", authz.Rule{Access: authz.Internal, Capability: authz.DashboardView}},
		{"restaurant rule without {rid}", m, "GET", "/api/restaurants", authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView}},
		{"restaurant rule in the admin group", admin, "GET", "/api/restaurants/{rid}", authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView}},
		{"internal rule in the app group", m, "GET", "/api/admin/x", authz.Rule{Access: authz.Internal, Capability: authz.AuditView}},
		{"session without reason", m, "POST", "/api/auth/x", authz.Rule{Access: authz.Session}},
		{"session rule without a middleware", nil, "GET", "/api/x", authz.Rule{Access: authz.Session, Reason: "x"}},
		{"while read-only on a GET", m, "GET", "/api/restaurants/{rid}",
			authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView, WhileReadOnly: true}},
		{"while read-only on the team's route", admin, "POST", "/api/admin/restaurants/{rid}/x",
			authz.Rule{Access: authz.InternalRestaurant, Capability: authz.MenuPause, WhileReadOnly: true}},
		{"while read-only on a public rule", m, "POST", "/api/auth/x",
			authz.Rule{Access: authz.Public, Reason: "x", WhileReadOnly: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("Handle accepted %+v", c.rule)
				}
			}()
			authz.NewRoutes(c.m).Handle(c.method, c.pattern, c.rule, ok200)
		})
	}
}

func TestRoutesRefuseDuplicateRoute(t *testing.T) {
	rs := authz.NewRoutes(nil)
	rs.Handle("GET", "/x", authz.Rule{Access: authz.Public, Reason: "x"}, ok200)
	defer func() {
		if recover() == nil {
			t.Error("a second GET /x was accepted")
		}
	}()
	rs.Handle("GET", "/x", authz.Rule{Access: authz.Public, Reason: "x"}, ok200)
}

func TestRulesAreKeyedByMethodAndPattern(t *testing.T) {
	m := authz.NewMiddleware(authz.Config{App: "restaurant", Domain: "menuly.co.in"})
	rs := authz.NewRoutes(m)
	rule := authz.Rule{Access: authz.Restaurant, Capability: authz.CatalogPriceUpdate}
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/items/{id}/prices", rule, ok200)
	got := rs.Rules()
	if len(got) != 1 || got["PUT /api/restaurants/{rid}/items/{id}/prices"] != rule {
		t.Fatalf("Rules() = %v", got)
	}
	got["x"] = rule // a copy: the table does not change
	if len(rs.Rules()) != 1 {
		t.Fatal("Rules() returned the internal map")
	}
	if s := fmt.Sprint(authz.InternalRestaurant); !strings.Contains(strings.ToLower(s), "internal") {
		t.Errorf("Access String = %q", s)
	}
}

// The rule of a public menu takes a GET with {slug} in the pattern, on the
// table of restaurant hosts only.
func TestPublicMenuRuleRefusals(t *testing.T) {
	rule := authz.Rule{Access: authz.PublicMenu, Reason: "a test"}
	for _, c := range []struct {
		name, method, pattern string
		routes                *authz.Routes
		rule                  authz.Rule
	}{
		{"an unsafe method", http.MethodPost, "/api/public/menus/{slug}", authz.NewDinerRoutes(authz.DinerConfig{}), rule},
		{"no slug in the pattern", http.MethodGet, "/api/public/menus", authz.NewDinerRoutes(authz.DinerConfig{}), rule},
		{"no reason", http.MethodGet, "/api/public/menus/{slug}", authz.NewDinerRoutes(authz.DinerConfig{}),
			authz.Rule{Access: authz.PublicMenu}},
		{"another table", http.MethodGet, "/api/public/menus/{slug}", authz.NewRoutes(nil), rule},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("declared")
				}
			}()
			c.routes.Handle(c.method, c.pattern, c.rule, ok200)
		})
	}
}
