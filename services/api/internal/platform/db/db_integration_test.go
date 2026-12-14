package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

func TestEnsureRolesIsIdempotent(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if err := db.EnsureRoles(ctx, d.Admin, d.Name, d.Password); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := d.Connect(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = conn.Close(ctx) }()
			errs <- db.EnsureRoles(ctx, conn, d.Name, d.Password)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent run: %v", err)
		}
	}

	rows, err := d.Admin.Query(ctx, `SELECT rolname, rolbypassrls, rolcanlogin, rolsuper
		FROM pg_roles WHERE rolname LIKE 'app\_%' ORDER BY rolname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var name string
		var bypass, login, super bool
		if err := rows.Scan(&name, &bypass, &login, &super); err != nil {
			t.Fatal(err)
		}
		seen[name] = true
		if bypass != (name == "app_platform") {
			t.Errorf("%s: rolbypassrls = %v", name, bypass)
		}
		if login != (name != "app_readonly") {
			t.Errorf("%s: rolcanlogin = %v", name, login)
		}
		if super {
			t.Errorf("%s must not be a superuser", name)
		}
	}
	for _, n := range []string{"app_migrator", "app_tenant", "app_platform", "app_public", "app_readonly"} {
		if !seen[n] {
			t.Errorf("role %s missing", n)
		}
	}

	var owner string
	if err := d.Admin.QueryRow(ctx, `SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = $1`, d.Name).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != "app_migrator" {
		t.Errorf("database owner = %s, want app_migrator", owner)
	}
}

func TestRolesConnect(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	for want, pool := range map[string]interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}{"app_tenant": d.Pools.Tenant, "app_platform": d.Pools.Platform, "app_public": d.Pools.Public} {
		var got string
		if err := pool.QueryRow(ctx, "SELECT current_user").Scan(&got); err != nil {
			t.Fatalf("%s: %v", want, err)
		}
		if got != want {
			t.Errorf("current_user = %s, want %s", got, want)
		}
	}
}

func TestEnsureRolesTakesOverGooseTable(t *testing.T) {
	d := dbtest.NewUnmigrated(t)
	ctx := context.Background()

	// The state of a T2 database: goose's table created by the admin user.
	if err := db.EnsureRoles(ctx, d.Admin, d.Name, d.Password); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Admin.Exec(ctx, `CREATE TABLE goose_db_version (id serial PRIMARY KEY, version_id bigint NOT NULL, is_applied boolean NOT NULL, tstamp timestamp DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	var owner string
	q := `SELECT pg_get_userbyid(relowner) FROM pg_class WHERE relname = 'goose_db_version'`
	if err := d.Admin.QueryRow(ctx, q).Scan(&owner); err != nil || owner == "app_migrator" {
		t.Fatalf("precondition: owner %q, err %v", owner, err)
	}

	if err := db.EnsureRoles(ctx, d.Admin, d.Name, d.Password); err != nil {
		t.Fatal(err)
	}
	if err := d.Admin.QueryRow(ctx, q).Scan(&owner); err != nil || owner != "app_migrator" {
		t.Fatalf("owner after EnsureRoles = %q, err %v", owner, err)
	}
	if _, err := d.Admin.Exec(ctx, `DROP TABLE goose_db_version`); err != nil {
		t.Fatal(err)
	}
	d.Migrate(t, 0) // as app_migrator
}

func TestInTenantTxRejectsNil(t *testing.T) {
	d := dbtest.New(t)
	called := false
	err := db.InTenantTx(context.Background(), d.Pools.Tenant, db.TenantScope{}, func(pgx.Tx) error {
		called = true
		return nil
	})
	if err == nil || called {
		t.Fatalf("err = %v, called = %v", err, called)
	}
}

func TestInTenantTxSetsRestaurant(t *testing.T) {
	d := dbtest.New(t)
	id := uuid.MustParse("00000000-0000-7000-8000-00000000000a")
	var got string
	err := db.InTenantTx(context.Background(), d.Pools.Tenant, db.TenantScope{RestaurantID: id}, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT current_setting('app.restaurant_id')`).Scan(&got)
	})
	if err != nil || got != id.String() {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestInTxRollsBackOnError(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	sentinel := context.Canceled
	admin, err := pgxpool.New(ctx, d.URL) // the roles have no CREATE on public
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	err = db.InTx(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TABLE public.t_rollback (x int)`); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
	var reg *string
	if err := d.Admin.QueryRow(ctx, `SELECT to_regclass('public.t_rollback')::text`).Scan(&reg); err != nil || reg != nil {
		t.Fatalf("table survived the rollback: %v, %v", reg, err)
	}
}
