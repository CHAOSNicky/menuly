// Command menuly is the API service binary (doc 03 §5).
//
// Modes available in the T2 skeleton:
//
//	menuly serve               HTTP API (health endpoints only)
//	menuly healthcheck live    exit 0 if GET /health/live on this host returns 200
//	menuly healthcheck ready   exit 0 if GET /health/ready on this host returns 200
//	menuly migrate up          apply pending database migrations
//	menuly migrate status      list migrations and their state
//	menuly version             print the release identifier
//
// `healthcheck` lets the instance scripts probe the local server
// without extra tools. The worker, seed, report and admin modes arrive
// with the steps that need them.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const usage = "usage: menuly <serve | healthcheck live|ready | migrate up|status | version>"

// shutdownTimeout is the API's graceful-shutdown deadline (doc 06 T4). It stays
// below the unit's TimeoutStopSec so a deploy restart is short.
const shutdownTimeout = 10 * time.Second

// readinessTimeout bounds all readiness checks of one /health/ready request.
const readinessTimeout = 2 * time.Second

func main() {
	cfg, err := config.FromEnv()
	if err != nil {
		// The configured logger needs the environment name, so a configuration
		// error goes to a minimal logger.
		minimal := logging.New(os.Stdout, "unknown", buildinfo.Version)
		minimal.Error("exit", "error", err.Error())
		os.Exit(1)
	}
	logger := logging.New(os.Stdout, cfg.Env, buildinfo.Version)

	if err := run(os.Args[1:], cfg, logger); err != nil {
		logger.Error("exit", "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string, cfg config.Config, logger *slog.Logger) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case args[0] == "serve" && len(args) == 1:
		return serve(ctx, cfg, logger)
	case args[0] == "healthcheck" && len(args) == 2 && (args[1] == "live" || args[1] == "ready"):
		return healthcheck(ctx, cfg, args[1])
	case args[0] == "migrate" && len(args) == 2:
		return migrate(ctx, cfg, logger, args[1])
	case args[0] == "version" && len(args) == 1:
		fmt.Println(buildinfo.Version)
		return nil
	default:
		return errors.New(usage)
	}
}

func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	var checks []health.Check
	switch {
	case cfg.DatabaseURL != "":
		db, err := sql.Open("pgx", cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		db.SetMaxOpenConns(10)
		db.SetConnMaxIdleTime(5 * time.Minute)
		checks = append(checks, health.Check{Name: "database", Run: db.PingContext})
	case cfg.Env == config.EnvProduction:
		// Readiness must cover the database outside local development.
		return config.ErrMissingDatabaseURL
	default:
		logger.Warn("DATABASE_URL not set: readiness has no database check (local/test only)")
	}

	h := health.New(logger, readinessTimeout, checks...)
	srv := httpserver.New(cfg.HTTPAddr, logger, h)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	logger.Info("listening", "addr", ln.Addr().String(), "env", cfg.Env)
	return serveUntil(ctx, srv, ln, h, shutdownTimeout, logger)
}

// serveUntil serves on ln until ctx is cancelled. Then readiness reports
// "draining" and in-flight requests get timeout to finish. If they do not,
// the remaining connections are closed and the deadline error is returned.
func serveUntil(ctx context.Context, srv *http.Server, ln net.Listener, h *health.Health, timeout time.Duration, logger *slog.Logger) error {
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	h.StartDraining()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Info("stopped")
	return nil
}

// healthcheck probes the local server's health endpoint. It only ever
// connects to the loopback interface: only the port is taken from
// MENULY_HTTP_ADDR, so the probe cannot be pointed at another host.
func healthcheck(ctx context.Context, cfg config.Config, kind string) error {
	host, portText, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("MENULY_HTTP_ADDR: %w", err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return fmt.Errorf("MENULY_HTTP_ADDR: invalid port %q", portText)
	}
	if ip := net.ParseIP(host); host != "" && (ip == nil || (!ip.IsLoopback() && !ip.IsUnspecified())) {
		return fmt.Errorf("MENULY_HTTP_ADDR host %q is not loopback or unspecified; healthcheck probes loopback only", host)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/health/%s", port, kind)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	//nolint:gosec // G704: loopback-only URL built from a validated port and a fixed path.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	//nolint:gosec // G704: see above.
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: status %d", url, resp.StatusCode)
	}
	return nil
}

func migrate(ctx context.Context, cfg config.Config, logger *slog.Logger, action string) error {
	if err := cfg.RequireDatabase(); err != nil {
		return err
	}
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return err
	}
	switch action {
	case "up":
		results, err := provider.Up(ctx)
		for _, r := range results {
			logger.Info("migration applied", "version", r.Source.Version, "path", r.Source.Path, "duration_ms", r.Duration.Milliseconds())
		}
		return err
	case "status":
		statuses, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range statuses {
			fmt.Printf("%d\t%s\t%s\n", s.Source.Version, s.State, s.Source.Path)
		}
		return nil
	default:
		return errors.New(usage)
	}
}
