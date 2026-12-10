// Command menuly is the API service binary (doc 03 §5).
//
// Modes available in the T2 skeleton:
//
//	menuly serve           HTTP API (health endpoint only)
//	menuly migrate up      apply pending database migrations
//	menuly migrate status  list migrations and their state
//	menuly version         print the release identifier
//
// The worker, seed, report and admin modes arrive with the steps that need them.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const usage = "usage: menuly <serve | migrate up | migrate status | version>"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("release", buildinfo.Version)

	if err := run(os.Args[1:], logger); err != nil {
		logger.Error("exit", "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string, logger *slog.Logger) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case args[0] == "serve" && len(args) == 1:
		return serve(ctx, cfg, logger)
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
	srv := httpserver.New(cfg.HTTPAddr, logger)
	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Info("stopped")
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
