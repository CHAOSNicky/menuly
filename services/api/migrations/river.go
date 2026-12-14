package migrations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// RiverSchema is the PostgreSQL schema that holds River's tables. It is kept
// apart from the application's tables in schema public.
const RiverSchema = "river"

// riverAccess gives the application roles access to River's tables and makes
// jobs enqueued in a tenant transaction tenant-scoped. It is idempotent.
//
//   - app_platform (the worker) has full DML; it has BYPASSRLS.
//   - app_tenant enqueues jobs in its own transaction, so it may SELECT,
//     INSERT and UPDATE river_job. Row-level security limits it to jobs whose
//     args carry its restaurant_id: it can neither read nor change another
//     restaurant's jobs, and a job without restaurant_id cannot be enqueued.
//   - app_migrator owns the tables; FORCE applies the policies to it, so it
//     has its own policy (a River upgrade may rewrite rows).
//   - Default privileges cover tables a later River version adds.
const riverAccess = `
GRANT USAGE ON SCHEMA river TO app_tenant, app_platform;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA river TO app_platform;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA river TO app_platform;
GRANT SELECT, INSERT, UPDATE ON river.river_job TO app_tenant;
GRANT USAGE ON SEQUENCE river.river_job_id_seq TO app_tenant;
ALTER DEFAULT PRIVILEGES IN SCHEMA river GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO app_platform;
ALTER DEFAULT PRIVILEGES IN SCHEMA river GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO app_platform;

ALTER TABLE river.river_job ENABLE ROW LEVEL SECURITY;
ALTER TABLE river.river_job FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON river.river_job;
CREATE POLICY tenant_isolation ON river.river_job TO app_tenant
  USING ((args->>'restaurant_id')::uuid = app_current_restaurant())
  WITH CHECK ((args->>'restaurant_id')::uuid = app_current_restaurant());
DROP POLICY IF EXISTS migrator_all ON river.river_job;
CREATE POLICY migrator_all ON river.river_job TO app_migrator USING (true) WITH CHECK (true);
`

// RiverUp creates schema river, applies River's migrations and the access
// rules above. pool must connect as app_migrator. Run it after the goose
// migrations (the policy uses app_current_restaurant()): `menuly migrate up`
// does.
func RiverUp(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+RiverSchema); err != nil {
		return fmt.Errorf("create schema %s: %w", RiverSchema, err)
	}
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Schema: RiverSchema})
	if err != nil {
		return fmt.Errorf("river migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river migrate: %w", err)
	}
	if _, err := pool.Exec(ctx, riverAccess); err != nil {
		return fmt.Errorf("river access rules: %w", err)
	}
	return nil
}
