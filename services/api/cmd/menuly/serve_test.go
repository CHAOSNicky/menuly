package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

func TestShutdownTimeoutIs10s(t *testing.T) {
	if shutdownTimeout != 10*time.Second {
		t.Fatalf("shutdownTimeout = %v, want 10s (doc 06 T4)", shutdownTimeout)
	}
}

// startServer runs serveUntil on a loopback listener and returns its address,
// the cancel function and the channel that receives serveUntil's result.
func startServer(t *testing.T, handler http.Handler, h *health.Health, timeout time.Duration) (string, context.CancelFunc, <-chan error) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}
	done := make(chan error, 1)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	go func() { done <- serveUntil(ctx, srv, ln, h, timeout, logger) }()
	return ln.Addr().String(), cancel, done
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}

func testHandler(h *health.Health, delay time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", h.Ready)
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(delay):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	})
	return mux
}

func TestServeUntilStopsAtDeadline(t *testing.T) {
	h := health.New(slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second)
	addr, cancel, done := startServer(t, testHandler(h, 5*time.Second), h, 200*time.Millisecond)

	go func() {
		resp, err := get(context.Background(), "http://"+addr+"/slow")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	time.Sleep(100 * time.Millisecond) // let the request start
	start := time.Now()
	cancel()

	// Readiness reports draining while the request is still running.
	deadline := time.Now().Add(time.Second)
	for {
		rec := httptest.NewRecorder()
		h.Ready(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health/ready", nil))
		if rec.Code == http.StatusServiceUnavailable {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("readiness did not report draining after cancel")
		}
		time.Sleep(5 * time.Millisecond)
	}

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want context.DeadlineExceeded", err)
		}
		if time.Since(start) > time.Second {
			t.Fatalf("returned after %v, want < 1s", time.Since(start))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serveUntil did not return at the deadline")
	}
}

func TestServeUntilDrainsQuickRequests(t *testing.T) {
	h := health.New(slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second)
	addr, cancel, done := startServer(t, testHandler(h, 50*time.Millisecond), h, 5*time.Second)

	status := make(chan int, 1)
	go func() {
		resp, err := get(context.Background(), "http://"+addr+"/slow")
		if err != nil {
			status <- 0
			return
		}
		_ = resp.Body.Close()
		status <- resp.StatusCode
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()

	if code := <-status; code != http.StatusOK {
		t.Fatalf("in-flight request status = %d, want 200", code)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveUntil returned %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serveUntil did not return")
	}
}

// serve stops at startup when its route table cannot be built (the auth
// email queue, httpserver.APIRoutes), instead of serving without it.
func TestServeFailsWhenRoutesFail(t *testing.T) {
	routesErr := errors.New("auth email queue")
	orig := apiRoutes
	t.Cleanup(func() { apiRoutes = orig })
	apiRoutes = func(httpserver.Deps) (httpserver.Routes, error) { return httpserver.Routes{}, routesErr }
	cfg := config.Config{Env: config.EnvTest, Domain: "menuly.localhost", HTTPAddr: "127.0.0.1:0"}
	err := serve(t.Context(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if !errors.Is(err, routesErr) {
		t.Fatalf("serve returned %v, want %v", err, routesErr)
	}
}

// TestServeDoesNotOpenPlatformPool: the API connects as app_tenant and
// app_public only; app_platform (BYPASSRLS) belongs to the worker (doc 05 §2).
func TestServeDoesNotOpenPlatformPool(t *testing.T) {
	if serverPoolSizes.Platform != 0 {
		t.Fatalf("serverPoolSizes.Platform = %d, want 0", serverPoolSizes.Platform)
	}
	cfg := config.Config{DatabaseURL: "postgres://menuly@127.0.0.1:1/menuly?sslmode=disable"}
	pools, err := db.Open(context.Background(), cfg, serverPoolSizes)
	if err != nil {
		t.Fatal(err)
	}
	defer pools.Close()
	if pools.Tenant == nil || pools.Public == nil {
		t.Errorf("tenant pool %v, public pool %v: want both open", pools.Tenant, pools.Public)
	}
	if pools.Platform != nil {
		t.Error("serve opened the platform pool")
	}
}
