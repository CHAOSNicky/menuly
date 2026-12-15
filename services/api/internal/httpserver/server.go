// Package httpserver builds the HTTP server for the API "serve" mode.
//
// Every route is declared through authz.Routes with its access rule. The
// Host header picks the route group of /api (httpx.GroupOf); the access
// middleware checks the session, second factor, CSRF, tenant and capability
// (doc 03 §6).
// The health paths are outside /api/*, so Caddy never routes public traffic
// to them; they are called on the instance (menuly-deploy, `menuly
// healthcheck`).
package httpserver

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	tenancystore "github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// Timeouts protect the server against slow clients (slowloris) and stuck handlers.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 64 << 10
)

// New returns an *http.Server listening on addr.
func New(addr string, logger *slog.Logger, h *health.Health, routes Routes) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           Handler(logger, h, routes),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}

// Routes are the handlers a mode adds to the health endpoints. A nil handler
// or table leaves its routes unmounted (the worker serves health only).
type Routes struct {
	// TLSAllowed is Caddy's on-demand TLS check, a Loopback route.
	TLSAllowed http.Handler
	// Domain is MENULY_DOMAIN; the Host header picks the group by it.
	Domain string
	// App and Admin are the /api route tables of app.<domain> and
	// admin.<domain>, each with its access rules (doc 03 §4 item 3d).
	App, Admin *authz.Routes
}

// Deps are what the API's routes need.
type Deps struct {
	Config   config.Config
	Pools    *db.Pools // nil: the tables are built for walking only
	Keys     identity.Keys
	Sessions *identity.Sessions
	Logger   *slog.Logger
}

// APIRoutes returns the API's route table: the TLS check and every /api route
// of each group with its access rule. Endpoints are declared here, so the
// completeness, permission and isolation suites see each one.
func APIRoutes(d Deps) Routes {
	cfg := authz.Config{Keys: d.Keys, Sessions: d.Sessions, Domain: d.Config.Domain, OriginPort: d.Config.OriginPort}
	if d.Pools != nil {
		cfg.Pool = d.Pools.Tenant
	}
	routes := Routes{Domain: d.Config.Domain}
	cfg.App = identity.AppRestaurant
	routes.App = authz.NewRoutes(authz.NewMiddleware(cfg))
	cfg.App = identity.AppAdmin
	routes.Admin = authz.NewRoutes(authz.NewMiddleware(cfg))
	if d.Pools != nil && d.Pools.Public != nil {
		routes.TLSAllowed = tenancy.NewTLSAllowed(d.Config.Domain, tenancystore.New(d.Pools.Public), d.Logger)
	}
	return routes
}

// Handler returns the root handler with baseline security headers applied.
func Handler(logger *slog.Logger, h *health.Health, routes Routes) http.Handler {
	return securityHeaders(Router(logger, h, routes))
}

// Router returns the router: the host-independent routes (health, the TLS
// check) and the /api tables of each group, every one declared with an access
// rule. A path outside the request's group is a 404.
func Router(logger *slog.Logger, h *health.Health, routes Routes) chi.Router {
	r := httpx.NewRouter(logger)
	ops := authz.NewRoutes(nil)
	ops.Handle(http.MethodGet, "/health/live", authz.Rule{Access: authz.Public,
		Reason: "liveness probe; outside /api, so Caddy never proxies it"}, http.HandlerFunc(h.Live))
	ops.Handle(http.MethodGet, "/health/ready", authz.Rule{Access: authz.Public,
		Reason: "readiness probe; outside /api, so Caddy never proxies it"}, http.HandlerFunc(h.Ready))
	if routes.TLSAllowed != nil {
		ops.Handle(http.MethodGet, "/internal/tls/allowed", authz.Rule{Access: authz.Loopback,
			Reason: "Caddy's on-demand TLS check, called on the instance"}, routes.TLSAllowed)
	}
	ops.Mount(r)
	authz.MountGroups(r, routes.Domain, map[httpx.Group]*authz.Routes{
		httpx.GroupApp:   routes.App,
		httpx.GroupAdmin: routes.Admin,
	})
	return r
}

// securityHeaders sets headers that apply to every API response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
