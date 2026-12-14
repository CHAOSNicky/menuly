// Package httpserver builds the HTTP server for the API "serve" mode.
//
// The health endpoints and Caddy's on-demand TLS check exist so far. Authentication, CSRF, Host
// validation, rate limiting and the API routes arrive with T5 and later steps
// (doc 03 §6).
// The health paths are outside /api/*, so Caddy never routes public traffic
// to them; they are called on the instance (menuly-deploy, `menuly
// healthcheck`).
package httpserver

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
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
// leaves its route unmounted (the worker serves health only).
type Routes struct {
	// TLSAllowed is Caddy's on-demand TLS check. It is mounted on its own
	// route behind httpx.LoopbackOnly, not on all of /internal.
	TLSAllowed http.Handler
}

// Handler returns the root handler with baseline security headers applied.
func Handler(logger *slog.Logger, h *health.Health, routes Routes) http.Handler {
	r := httpx.NewRouter(logger)
	r.Get("/health/live", h.Live)
	r.Get("/health/ready", h.Ready)
	if routes.TLSAllowed != nil {
		r.Method(http.MethodGet, "/internal/tls/allowed", httpx.LoopbackOnly(routes.TLSAllowed))
	}
	return securityHeaders(r)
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
