package db_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

// seed inserts restaurants A and B through the platform role.
func seed(t *testing.T, d *dbtest.DB) {
	t.Helper()
	ctx := context.Background()
	for _, r := range []struct {
		id   uuid.UUID
		slug string
	}{{restA, "alpha"}, {restB, "bravo"}} {
		if _, err := d.Pools.Platform.Exec(ctx,
			`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, $3)`, r.id, r.slug, "Test "+r.slug); err != nil {
			t.Fatalf("seed %s: %v", r.slug, err)
		}
	}
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func wantState(t *testing.T, err error, code string) {
	t.Helper()
	if got := sqlState(err); got != code {
		t.Fatalf("SQLSTATE = %q (err %v), want %s", got, err, code)
	}
}

func ids(t *testing.T, rows pgx.Rows) []uuid.UUID {
	t.Helper()
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTenantSeesOnlyOwnRestaurant(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	err := db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM restaurants`)
		if err != nil {
			return err
		}
		got := ids(t, rows)
		if len(got) != 1 || got[0] != restA {
			t.Errorf("tenant A saw %v", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoTenantSettingReturnsNothing(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	err := db.InTx(ctx, d.Pools.Tenant, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM restaurants`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("saw %d rows without a restaurant setting", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTenantSettingDoesNotLeakAcrossTransactions(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	// One connection only: the second transaction reuses the first one's.
	pools, err := db.Open(ctx, d.Config, db.Sizes{Tenant: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer pools.Close()

	if err := db.InTenantTx(ctx, pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM restaurants`).Scan(&n); err != nil || n != 1 {
			t.Errorf("inside the tenant transaction: n = %d, err %v", n, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.InTx(ctx, pools.Tenant, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM restaurants`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("the next transaction saw %d rows: the setting leaked", n)
		}
		var setting *string
		if err := tx.QueryRow(ctx, `SELECT NULLIF(current_setting('app.restaurant_id', true), '')`).Scan(&setting); err != nil {
			return err
		}
		if setting != nil {
			t.Errorf("app.restaurant_id = %q after the tenant transaction", *setting)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTenantCannotWriteOtherRestaurantsEvents(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	insert := `INSERT INTO audit_logs (event_id, event_name, restaurant_id, actor_kind, source_app, app_version)
		VALUES ($1, 'test.event', $2, 'system', 'cli', 'dev')`

	err := db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, uuid.New(), restB)
		return err
	})
	wantState(t, err, "42501") // new row violates row-level security policy

	err = db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, uuid.New(), restA)
		return err
	})
	if err != nil {
		t.Fatalf("own restaurant's event: %v", err)
	}

	err = db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE restaurants SET status = 'active'`)
		return err
	})
	wantState(t, err, "42501") // no UPDATE grant on status (migration 00008 grants only slug, kind, assigned_to, updated_at, version)

	err = db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE restaurants SET display_name = 'Renamed'`)
		return err
	})
	wantState(t, err, "23514") // the display name changes only with approval (D-105 (b), migration 00046)

	// A tenant transaction may write a platform event (NULL restaurant, policy
	// platform_insert), never another restaurant's (TestTenantInsertsPlatformEvent).
	err = db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO audit_logs (event_id, event_name, actor_kind, source_app, app_version)
			VALUES ($1, 'test.event', 'system', 'cli', 'dev')`, uuid.New())
		return err
	})
	if err != nil {
		t.Fatalf("platform event: %v", err)
	}
}

func TestPublicRoleColumns(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()

	rows, err := d.Pools.Public.Query(ctx, `SELECT id FROM restaurants`)
	if err != nil {
		t.Fatalf("public id: %v", err)
	}
	if got := ids(t, rows); len(got) != 2 {
		t.Errorf("public saw %d restaurants, want 2", len(got))
	}
	var slug string
	if err := d.Pools.Public.QueryRow(ctx, `SELECT slug FROM restaurants WHERE id = $1`, restA).Scan(&slug); err != nil {
		t.Fatalf("public slug: %v", err)
	}
	_, err = d.Pools.Public.Exec(ctx, `SELECT kind FROM restaurants`)
	wantState(t, err, "42501")
	_, err = d.Pools.Public.Exec(ctx, `SELECT 1 FROM audit_logs`)
	wantState(t, err, "42501")
	_, err = d.Pools.Public.Exec(ctx, `SELECT restaurant_id, slug FROM restaurant_slug_history`)
	if err != nil {
		t.Errorf("public slug history: %v", err)
	}
	_, err = d.Pools.Public.Exec(ctx, `SELECT retired_at FROM restaurant_slug_history`)
	wantState(t, err, "42501")
}

func TestAuditLogAppendOnly(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO audit_logs (event_id, event_name, actor_kind, source_app, app_version)
		VALUES ($1, 'test.event', 'system', 'cli', 'dev')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	for name, pool := range map[string]db.Beginner{"platform": d.Pools.Platform, "tenant": d.Pools.Tenant} {
		for _, stmt := range []string{`UPDATE audit_logs SET event_name = 'x'`, `DELETE FROM audit_logs`} {
			err := db.InTenantTx(ctx, pool, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			if sqlState(err) != "42501" {
				t.Errorf("%s %q: SQLSTATE %q (err %v), want 42501", name, stmt, sqlState(err), err)
			}
		}
	}
}

func TestKindDefaultsToTest(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	var kind string
	if err := d.Pools.Platform.QueryRow(ctx, `SELECT kind FROM restaurants WHERE id = $1`, restA).Scan(&kind); err != nil || kind != "test" {
		t.Fatalf("kind = %q, err %v", kind, err)
	}
	_, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name, kind) VALUES ($1, 'live-one', 'x', 'live')`, uuid.New())
	wantState(t, err, "23514")
}

func TestSlugRule(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	bad := []string{"ab", "-abc", "abc-", "ab--c", "Abc", "a_c", strings.Repeat("a", 41), ""}
	good := []string{"abc", "a-b-c", strings.Repeat("a", 40), "123"}
	for _, s := range bad {
		_, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, 'x')`, uuid.New(), s)
		if sqlState(err) != "23514" {
			t.Errorf("slug %q: SQLSTATE %q (err %v), want 23514", s, sqlState(err), err)
		}
	}
	for _, s := range good {
		if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, 'x')`, uuid.New(), s); err != nil {
			t.Errorf("slug %q rejected: %v", s, err)
		}
	}
}

func TestPlatformCoreMigrationDownAndUp(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	url, err := d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 1); err != nil {
		t.Fatalf("down: %v", err)
	}
	var reg *string
	if err := d.Admin.QueryRow(ctx, `SELECT to_regclass('public.audit_logs')::text`).Scan(&reg); err != nil || reg != nil {
		t.Fatalf("audit_logs after down: %v, %v", reg, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// Migrations run as app_migrator, which owns the tables; FORCE applies RLS to
// it, so every tenant table has a migrator_all policy. Without it a backfill
// in an expand migration (D-75) changes no row and a seed INSERT fails.
func TestMigratorCanBackfillTenantTables(t *testing.T) {
	d := dbtest.New(t)
	seed(t, d)
	ctx := context.Background()
	url, err := d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()

	tag, err := conn.Exec(ctx, `UPDATE restaurants SET display_name = display_name || ' (backfilled)'`)
	if err != nil || tag.RowsAffected() != 2 {
		t.Fatalf("UPDATE restaurants as app_migrator: %d rows, err %v; want 2 rows", tag.RowsAffected(), err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'old-alpha')`, restA); err != nil {
		t.Fatalf("INSERT restaurant_slug_history as app_migrator: %v", err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO audit_logs (event_id, event_name, restaurant_id, actor_kind, source_app, app_version)
		VALUES ($1, 'test.event', $2, 'system', 'cli', 'dev')`, uuid.New(), restA); err != nil {
		t.Fatalf("INSERT audit_logs as app_migrator: %v", err)
	}
	var n int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM restaurant_slug_history`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("SELECT restaurant_slug_history as app_migrator: %d rows, err %v; want 1", n, err)
	}
}
