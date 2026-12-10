// Package health implements the liveness and readiness endpoints.
//
//	GET /health/live   the process is running and serving HTTP. No dependency
//	                   checks, so a database outage never causes restarts.
//	GET /health/ready  the process can serve requests: every critical
//	                   dependency check passes and the process is not shutting
//	                   down. Used to gate traffic to a new instance or release.
//
// Responses never include error details; failures are logged instead.
package health

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Check is one critical dependency check.
type Check struct {
	Name string
	Run  func(ctx context.Context) error
}

// Result values reported per check.
const (
	StatusOK          = "ok"
	StatusUnavailable = "unavailable"
)

// Health serves the liveness and readiness endpoints.
type Health struct {
	checks   []Check
	timeout  time.Duration
	logger   *slog.Logger
	draining atomic.Bool
}

// New returns a Health with the given readiness checks. Each check run is
// bounded by timeout.
func New(logger *slog.Logger, timeout time.Duration, checks ...Check) *Health {
	return &Health{checks: checks, timeout: timeout, logger: logger}
}

// StartDraining makes readiness fail from now on (called on shutdown).
func (h *Health) StartDraining() { h.draining.Store(true) }

type response struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

// Live handles GET /health/live.
func (h *Health) Live(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, response{Status: "alive"})
}

// Ready handles GET /health/ready.
func (h *Health) Ready(w http.ResponseWriter, r *http.Request) {
	if h.draining.Load() {
		write(w, http.StatusServiceUnavailable, response{Status: "draining"})
		return
	}
	results, ok := h.run(r.Context())
	if !ok {
		write(w, http.StatusServiceUnavailable, response{Status: "not_ready", Checks: results})
		return
	}
	write(w, http.StatusOK, response{Status: "ready", Checks: results})
}

// run executes all checks concurrently and reports whether all passed.
func (h *Health) run(parent context.Context) (map[string]string, bool) {
	ctx, cancel := context.WithTimeout(parent, h.timeout)
	defer cancel()

	results := make(map[string]string, len(h.checks))
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		all = true
	)
	for _, c := range h.checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status := StatusOK
			if err := c.Run(ctx); err != nil {
				status = StatusUnavailable
				h.logger.Warn("readiness check failed", "check", c.Name, "error", err.Error())
			}
			mu.Lock()
			defer mu.Unlock()
			results[c.Name] = status
			if status != StatusOK {
				all = false
			}
		}()
	}
	wg.Wait()
	return results, all
}

func write(w http.ResponseWriter, code int, body response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
