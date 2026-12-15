package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

// usageError is a mistake in the command line. main exits with status 64
// (EX_USAGE) for it, so the deploy script can tell it from a failure.
type usageError string

func (e usageError) Error() string { return string(e) }

const eventUsage = "usage: menuly event release-deployed --deployed-by deploy-workflow|instance-rebuild"

// deployedByLabels are the sources of a deploy (T4 design note 4).
var deployedByLabels = []string{"deploy-workflow", "instance-rebuild"}

// devSHA stands in for the release identifier of a local build.
const devSHA = "0000000000000000000000000000000000000000"

// event runs `menuly event <name> ...`.
func event(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "release-deployed" {
		return usageError(eventUsage)
	}
	return releaseDeployed(ctx, cfg, args[1:], out)
}

// releaseDeployed records the release.deployed event (doc 09 §4.10, F4) for
// the running release and prints "release.deployed <event_id> <git_sha>". The
// deploy script runs it after the new release is ready.
func releaseDeployed(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("release-deployed", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	deployedBy := fs.String("deployed-by", "", "deploy-workflow or instance-rebuild")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || !slices.Contains(deployedByLabels, *deployedBy) {
		return usageError(eventUsage)
	}
	if err := cfg.RequireDatabase(); err != nil {
		return err
	}

	sha := buildinfo.Version
	if sha == "dev" && cfg.Env != config.EnvProduction {
		sha = devSHA
	}

	pools, err := db.Open(ctx, cfg, db.Sizes{Tenant: 2})
	if err != nil {
		return err
	}
	defer pools.Close()

	sqlDB := stdlib.OpenDBFromPool(pools.Tenant)
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return err
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read the migration version: %w", err)
	}

	// The platform event has no restaurant: app_tenant may insert it under the
	// platform_insert policy, so the command needs no BYPASSRLS role.
	ctx = audit.WithSource(ctx, "cli")
	var id fmt.Stringer
	err = db.InTx(ctx, pools.Tenant, func(tx pgx.Tx) error {
		eventID, err := audit.Record(ctx, tx, audit.Event{
			Name: "release.deployed",
			Payload: map[string]any{
				"git_sha":           sha,
				"environment":       cfg.Env,
				"migration_version": version,
				"deployed_by":       *deployedBy,
			},
		})
		id = eventID
		return err
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "release.deployed %s %s\n", id, sha)
	return err
}
