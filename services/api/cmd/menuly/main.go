// Command menuly is the API service binary (doc 03 §5).
//
// Modes:
//
//	menuly serve               HTTP API (health endpoints and /internal/tls/allowed)
//	menuly healthcheck live    exit 0 if GET /health/live on this host returns 200
//	menuly healthcheck ready   exit 0 if GET /health/ready on this host returns 200
//	menuly event release-deployed --deployed-by <label>
//	                           record the release.deployed event
//	menuly admin invite-platform-owner --email <email> --name <name>
//	                           invite a Platform Owner (D-50, as app_platform)
//	menuly admin break-glass totp-reset --email <email> --issue <n> --reason <text>
//	                           reset a second factor through the break-glass procedure (D-50)
//	menuly seed e2e            seed test restaurants and users (local and test only)
//	menuly db roles            create or update the database roles (run as a superuser)
//	menuly worker              background jobs (River) and a health endpoint
//	menuly migrate up          apply pending database migrations, then River's, then sync the system roles (as app_migrator)
//	menuly migrate status      list migrations and their state
//	menuly version             print the release identifier
//
// `healthcheck` lets the instance scripts probe the local server
// without extra tools. The report mode arrives with the step that needs it.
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
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/sarvam"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/ordering"
	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/internal/publicmenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const usage = "usage: menuly <serve | worker | healthcheck live|ready | migrate up|status | db roles | event release-deployed | seed e2e | admin invite-platform-owner|break-glass totp-reset | version>"

// workerPoolSizes: the worker's pool (River's listener included). See serverPoolSizes.
var workerPoolSizes = db.Sizes{Platform: 6}

// workerSoftStop is how long running jobs may finish after SIGTERM, before
// their contexts are cancelled. It stays below the worker unit's
// TimeoutStopSec=120.
const workerSoftStop = 90 * time.Second

// shutdownTimeout is the API's graceful-shutdown deadline (doc 06 T4). It stays
// below the unit's TimeoutStopSec so a deploy restart is short.
const shutdownTimeout = 10 * time.Second

// serverPoolSizes are the API's pool sizes. PostgreSQL allows 40 connections
// (3 reserved, so 37 usable). The peak is the API (8 app_tenant + 6 app_public
// = 14), the worker (6 app_platform, River's listener included) and a deploy's
// migration (goose's lock connection and one for the statements = 2) at once:
// 14 + 6 + 2 = 22, which leaves 15. The API has no app_platform pool: it never
// uses BYPASSRLS.
var serverPoolSizes = db.Sizes{Tenant: 8, Public: 6}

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
		var ue usageError
		if errors.As(err, &ue) {
			os.Exit(64) // EX_USAGE
		}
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
	case args[0] == "worker" && len(args) == 1:
		return worker(ctx, cfg, logger)
	case args[0] == "healthcheck" && len(args) == 2 && (args[1] == "live" || args[1] == "ready"):
		return healthcheck(ctx, cfg, args[1])
	case args[0] == "migrate" && len(args) == 2:
		return migrate(ctx, cfg, logger, args[1])
	case args[0] == "admin":
		return admin(ctx, cfg, args[1:], os.Stdout)
	case args[0] == "event":
		return event(ctx, cfg, args[1:], os.Stdout)
	case args[0] == "seed":
		return seed(ctx, cfg, args[1:], os.Stdout)
	case args[0] == "db" && len(args) == 2 && args[1] == "roles":
		return dbRoles(ctx, cfg, logger)
	case args[0] == "version" && len(args) == 1:
		fmt.Println(buildinfo.Version)
		return nil
	default:
		return errors.New(usage)
	}
}

// apiRoutes builds serve's route table; a test replaces it.
var apiRoutes = httpserver.APIRoutes

// serve runs the HTTP API. It does not start when the route table cannot be
// built (httpserver.APIRoutes).
func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	// The API fills the built public menu page; without it no restaurant host
	// would have a first page.
	if cfg.Env == config.EnvProduction {
		if err := publicmenu.CheckDir(cfg.PublicMenuDir); err != nil {
			return err
		}
	}
	if err := cfg.RequireAPIKeys(); err != nil {
		return err
	}
	var (
		checks []health.Check
		pools  *db.Pools
	)
	switch {
	case cfg.DatabaseURL != "":
		var err error
		pools, err = db.Open(ctx, cfg, serverPoolSizes)
		if err != nil {
			return err
		}
		defer pools.Close()
		checks = append(checks, health.Check{Name: "database", Run: pools.Ping})
		checkStoredCapabilities(ctx, pools.Tenant, logger)
	case cfg.Env == config.EnvProduction:
		// Readiness must cover the database outside local development.
		return config.ErrMissingDatabaseURL
	default:
		logger.Warn("DATABASE_URL not set: readiness has no database check (local/test only)")
	}

	storage, err := objectStorage(ctx, cfg)
	if err != nil {
		return err
	}
	h := health.New(logger, readinessTimeout, checks...)
	routes, err := apiRoutes(httpserver.Deps{
		Config:   cfg,
		Pools:    pools,
		Keys:     identity.DeriveKeys(cfg.SessionKey, cfg.TOTPKey),
		Sessions: &identity.Sessions{},
		Logger:   logger,
		Storage:  storage,
	})
	if err != nil {
		return err
	}
	srv := httpserver.New(cfg.HTTPAddr, logger, h, routes)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	logger.Info("listening", "addr", ln.Addr().String())
	return serveUntil(ctx, srv, ln, h, shutdownTimeout, logger)
}

// objectStorage is the bucket uploads go to, or nil when none is configured
// (local development and tests only).
func objectStorage(ctx context.Context, cfg config.Config) (media.Storage, error) {
	if err := cfg.RequireStorage(); err != nil {
		return nil, err
	}
	if cfg.S3Bucket == "" {
		return nil, nil
	}
	return media.NewS3(ctx, media.S3Config{Bucket: cfg.S3Bucket, Region: cfg.AWSRegion, Endpoint: cfg.S3Endpoint,
		AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey})
}

// checkStoredCapabilities logs stored capabilities this release does not know
// (after a switch back to an older release, D-75). They grant nothing, and
// neither they nor an unreadable table stop the API from starting.
func checkStoredCapabilities(ctx context.Context, q authz.Querier, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()
	unknown, err := authz.CheckStored(ctx, q)
	if err != nil {
		logger.Warn("could not check stored capabilities", "error", err)
		return
	}
	authz.LogUnknown(logger, unknown)
}

// worker runs the background jobs on the app_platform pool, with a health
// endpoint on MENULY_HTTP_ADDR (the unit sets 127.0.0.1:8081).
func worker(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if err := cfg.RequireDatabase(); err != nil {
		return err
	}
	sender, err := mailSender(ctx, cfg)
	if err != nil {
		return err
	}
	storage, err := objectStorage(ctx, cfg)
	if err != nil {
		return err
	}
	pools, err := db.Open(ctx, cfg, workerPoolSizes)
	if err != nil {
		return err
	}
	defer pools.Close()

	h := health.New(logger, readinessTimeout, health.Check{Name: "database", Run: pools.Ping})
	srv := httpserver.New(cfg.HTTPAddr, logger, h, httpserver.Routes{})
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	logger.Info("worker listening", "addr", ln.Addr().String())

	workers := river.NewWorkers()
	jobs.Register(workers)
	river.AddWorker(workers, &publishing.RenderWorker{Pool: pools.Platform, Storage: storage, Dir: cfg.MediaDir, Logger: logger,
		Now: time.Now})
	// notify needs the sender and the domain, so it is added here.
	river.AddWorker(workers, &notify.AuthEmailWorker{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger})
	river.AddWorker(workers, &notify.ChangesRequestedEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger}})
	river.AddWorker(workers, &notify.TranslationChangesEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger}})
	river.AddWorker(workers, &notify.MenuApprovalEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger}})
	river.AddWorker(workers, &notify.MenuSentBackEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger}})
	river.AddWorker(workers, &notify.TeamChangesEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger}})
	river.AddWorker(workers, &notify.OwnerNoticeEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: pools.Platform, Sender: sender,
		Domain: cfg.Domain, OriginPort: cfg.OriginPort, Logger: logger}, Now: time.Now})
	river.AddWorker(workers, &billing.TickWorker{Pool: pools.Platform, Logger: logger, Now: time.Now})
	river.AddWorker(workers, &media.ValidateWorker{Pool: pools.Platform, Storage: storage, Logger: logger})
	queue, err := jobs.NewInsertClient(pools.Platform)
	if err != nil {
		return fmt.Errorf("menu reader queue: %w", err)
	}
	provider := sarvam.New(cfg.SarvamKey)
	if cfg.SarvamURL != "" {
		provider.BaseURL = cfg.SarvamURL
	}
	river.AddWorker(workers, &publishing.DueWorker{Pool: pools.Platform, Queue: queue, Storage: storage, Dir: cfg.MediaDir,
		Logger: logger, Now: time.Now})
	// Without a key the reader fails each page with provider_not_configured.
	river.AddWorker(workers, &menuimport.ReadWorker{Pool: pools.Platform, Storage: storage, Queue: queue, Logger: logger,
		Extractor: provider, Provider: "sarvam", Model: sarvam.ExtractModel})
	river.AddWorker(workers, &menuimport.TranslateWorker{Pool: pools.Platform, Queue: queue, Logger: logger,
		Translator: provider, Provider: "sarvam", Model: sarvam.TranslateModel})
	// The identity jobs run daily at 02:30 and 03:00 IST (doc 03 §9), the
	// ordering jobs every minute and daily at 03:30, publishing.due every
	// minute, every 15 minutes and daily at 03:45, billing.trial_dates every
	// 5 minutes.
	identity.RegisterJobs(workers, pools.Platform, logger)
	ordering.RegisterJobs(workers, pools.Platform, logger)
	err = runTogether(ctx,
		func(ctx context.Context) error { return serveUntil(ctx, srv, ln, h, shutdownTimeout, logger) },
		func(ctx context.Context) error {
			periodic := slices.Concat(identity.PeriodicJobs(), ordering.PeriodicJobs(), publishing.PeriodicJobs(),
				billing.PeriodicJobs())
			return jobs.Run(audit.WithSource(ctx, "worker"), pools.Platform, workers, logger, workerSoftStop, periodic...)
		},
	)
	logger.Info("stopped")
	return err
}

// mailSender is the worker's email transport: SMTP (Mailpit) outside
// production, SES through the instance role in production.
func mailSender(ctx context.Context, cfg config.Config) (notify.Sender, error) {
	if cfg.MailTransport == config.MailSES {
		return notify.NewSES(ctx, cfg.AWSRegion, cfg.MailFrom)
	}
	if cfg.SMTPAddr == "" {
		return nil, errors.New("SMTP_HOST is not set (MENULY_MAIL_TRANSPORT=smtp)")
	}
	return notify.NewSMTP(cfg.SMTPAddr, cfg.MailFrom)
}

// runTogether runs a and b until ctx is cancelled. When either ends, for any
// reason, the other is stopped too, so the worker never stays up half-working
// (a health endpoint answering 200 while River has failed). It returns both
// results joined.
func runTogether(ctx context.Context, a, b func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errc := make(chan error, 2)
	go func() { errc <- a(ctx) }()
	go func() { errc <- b(ctx) }()
	first := <-errc
	cancel()
	second := <-errc
	return errors.Join(first, second)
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
	url, err := cfg.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		return err
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return errors.New("database URL is invalid")
	}
	defer func() { _ = sqlDB.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return err
	}
	switch action {
	case "up":
		results, err := provider.Up(ctx)
		for _, r := range results {
			logger.Info("migration applied", "version", r.Source.Version, "path", r.Source.Path, "duration_ms", r.Duration.Milliseconds())
		}
		if err != nil {
			return err
		}
		// River's access rules use app_current_restaurant(), so they follow goose.
		pool, err := pgxpool.New(ctx, url)
		if err != nil {
			return errors.New("database URL is invalid")
		}
		defer pool.Close()
		if err := migrations.RiverUp(ctx, pool); err != nil {
			return err
		}
		logger.Info("river migrations applied", "schema", migrations.RiverSchema)
		// The system roles follow goose (the tables) and River; one transaction.
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("sync system roles: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("sync system roles: %w", err)
		}
		logger.Info("system roles synced", "roles", len(authz.SystemRoles))
		return nil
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

// dbRoles creates or updates the database roles. DATABASE_URL must name a
// superuser: locally and in CI the compose or service user, on the instance
// the postgres operating-system user. A password in the URL becomes the
// password of the login roles; without one (production) peer authentication
// is used and no password is set (D-95).
func dbRoles(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if err := cfg.RequireDatabase(); err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("connect to DATABASE_URL failed: " + redactedConnectError(err))
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	cc := conn.Config()
	if err := db.EnsureRoles(ctx, conn, cc.Database, cc.Password); err != nil {
		return err
	}
	logger.Info("database roles ensured", "database", cc.Database)
	return nil
}

// redactedConnectError keeps the error's text without a URL password (the
// logger scrubs it too; this keeps the returned error itself safe).
func redactedConnectError(err error) string {
	var connErr *pgconn.ConnectError
	if errors.As(err, &connErr) {
		return connErr.Unwrap().Error()
	}
	return err.Error()
}
