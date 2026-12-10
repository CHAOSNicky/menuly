// Package httpserver builds the HTTP server for the API "serve" mode.
//
// T2 skeleton: only the health endpoints exist. Authentication, CSRF, Host
// validation, rate limiting and the API routes arrive in T4–T5 (doc 03 §6).
// The health paths are outside /api/*, so CloudFront never routes public
// traffic to them; they are called on the instance (container health check,
// boot-time readiness gate).
package httpserver

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/health"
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
func New(addr string, logger *slog.Logger, h *health.Health) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           Handler(h),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}

// Handler returns the root handler with baseline security headers applied.
func Handler(h *health.Health) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", h.Live)
	mux.HandleFunc("GET /health/ready", h.Ready)
	return securityHeaders(mux)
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
