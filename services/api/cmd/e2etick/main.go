// Command e2etick runs the clock of the trial and the subscription
// (billing.trial_dates) once, as it would be at a given time, so that a browser
// journey need not wait for the hour of the reminders. It is for the throwaway
// database of the journeys only: no release builds it, and the menuly binary has
// no way to move the clock.
//
//	e2etick <time in RFC 3339>
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// e2eDatabase starts the name of the databases e2e/global-setup.ts makes.
const e2eDatabase = "menuly_e2e_"

var errRefused = errors.New("refused: only MENULY_ENV=test on a database of the browser journeys")

func main() {
	cfg, err := config.FromEnv()
	if err == nil {
		err = run(context.Background(), cfg, os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config, args []string) error {
	if cfg.Env != config.EnvTest || !strings.HasPrefix(database(cfg), e2eDatabase) {
		return errRefused
	}
	if len(args) != 1 {
		return errors.New("usage: e2etick <time in RFC 3339>")
	}
	now, err := time.Parse(time.RFC3339, args[0])
	if err != nil {
		return fmt.Errorf("read the time: %w", err)
	}
	pools, err := db.Open(ctx, cfg, db.Sizes{Platform: 2})
	if err != nil {
		return err
	}
	defer pools.Close()
	// The same work as the job, at another time.
	worker := &billing.TickWorker{Pool: pools.Platform, Logger: slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Now: func() time.Time { return now }}
	return worker.Work(ctx, nil)
}

// database is the database the clock would be run on, as pgx reads the URL: a
// parameter of it can name another database than its path does. "" when the URL
// cannot be read; its error may hold the password, so it is not passed on.
func database(cfg config.Config) string {
	u, err := cfg.DatabaseURLFor(config.RolePlatform)
	if err != nil {
		return ""
	}
	parsed, err := pgx.ParseConfig(u)
	if err != nil {
		return ""
	}
	return parsed.Database
}
