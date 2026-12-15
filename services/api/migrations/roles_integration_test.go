package migrations_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

func migratorPool(t *testing.T, d *dbtest.DB) *pgxpool.Pool {
	t.Helper()
	url, err := d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func syncRoles(t *testing.T, pool *pgxpool.Pool) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

// snapshot lists "key|scope|system|name|id|cap,cap" per role, sorted.
func snapshot(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	rows, err := d.Admin.Query(context.Background(), `
SELECT r.key || '|' || r.scope || '|' || r.is_system || '|' || r.name || '|' || r.id || '|' ||
       coalesce((SELECT string_agg(capability, ',' ORDER BY capability)
                 FROM role_capabilities c WHERE c.role_id = r.id), '')
FROM roles r ORDER BY r.key`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSyncSystemRolesIsIdempotent(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	pool := migratorPool(t, d)

	if err := syncRoles(t, pool); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, d)
	if len(first) != len(authz.SystemRoles) {
		t.Fatalf("%d roles stored, want %d", len(first), len(authz.SystemRoles))
	}
	for _, r := range authz.SystemRoles {
		var n int
		if err := d.Admin.QueryRow(ctx, `SELECT count(*) FROM role_capabilities c JOIN roles r ON r.id = c.role_id WHERE r.key = $1`, r.Key).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != len(r.Capabilities) {
			t.Errorf("%s: %d capabilities stored, want %d", r.Key, n, len(r.Capabilities))
		}
	}

	if err := syncRoles(t, pool); err != nil {
		t.Fatal(err)
	}
	if second := snapshot(t, d); !slices.Equal(first, second) {
		t.Fatalf("second run changed rows:\nfirst  %v\nsecond %v", first, second)
	}
}

func TestSyncSystemRolesRepairsAndKeepsIDs(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	pool := migratorPool(t, d)
	if err := syncRoles(t, pool); err != nil {
		t.Fatal(err)
	}
	want := snapshot(t, d)

	// A capability that code no longer lists disappears; a missing one returns;
	// a drifted name and scope are restored; the id stays.
	for _, q := range []string{
		`INSERT INTO role_capabilities (role_id, capability) SELECT id, 'old.removed.cap' FROM roles WHERE key = 'staff'`,
		`DELETE FROM role_capabilities WHERE capability = 'members.manage' AND role_id = (SELECT id FROM roles WHERE key = 'manager')`,
		`UPDATE roles SET name = 'Drifted', scope = 'restaurant' WHERE key = 'support'`,
	} {
		if _, err := d.Admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := syncRoles(t, pool); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, d); !slices.Equal(got, want) {
		t.Fatalf("sync did not restore the system roles:\nwant %v\ngot  %v", want, got)
	}
}

func TestSyncSystemRolesLeavesCustomRolesAlone(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	pool := migratorPool(t, d)
	if _, err := d.Admin.Exec(ctx, `
INSERT INTO roles (id, key, scope, is_system, name) VALUES ('00000000-0000-7000-8000-0000000000c1', 'custom_cashier', 'restaurant', false, 'Cashier');
INSERT INTO role_capabilities (role_id, capability) VALUES ('00000000-0000-7000-8000-0000000000c1', 'catalog.price.update'), ('00000000-0000-7000-8000-0000000000c1', 'legacy.thing.do')`); err != nil {
		t.Fatal(err)
	}
	custom := func() string {
		for _, line := range snapshot(t, d) {
			if strings.HasPrefix(line, "custom_cashier|") {
				return line
			}
		}
		t.Fatal("custom role missing")
		return ""
	}
	before := custom()
	for range 2 {
		if err := syncRoles(t, pool); err != nil {
			t.Fatal(err)
		}
	}
	if after := custom(); after != before {
		t.Fatalf("custom role changed:\nbefore %s\nafter  %s", before, after)
	}
}

func TestSyncSystemRolesRefusesCustomRoleWithSystemKey(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	pool := migratorPool(t, d)
	if _, err := d.Admin.Exec(ctx, `INSERT INTO roles (id, key, scope, is_system, name) VALUES ('00000000-0000-7000-8000-0000000000c2', 'staff', 'restaurant', false, 'My staff')`); err != nil {
		t.Fatal(err)
	}
	err := syncRoles(t, pool)
	if err == nil || !strings.Contains(err.Error(), `"staff"`) {
		t.Fatalf("err = %v, want a refusal naming the key", err)
	}
	var name string
	if err := d.Admin.QueryRow(ctx, `SELECT name FROM roles WHERE key = 'staff'`).Scan(&name); err != nil || name != "My staff" {
		t.Fatalf("custom role touched: name=%q err=%v", name, err)
	}
}

// app_tenant (the API) reads the stored capabilities at startup.
func TestCheckStoredAgainstTheDatabase(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	if err := syncRoles(t, migratorPool(t, d)); err != nil {
		t.Fatal(err)
	}
	unknown, err := authz.CheckStored(ctx, d.Pools.Tenant)
	if err != nil || len(unknown) != 0 {
		t.Fatalf("unknown=%v err=%v", unknown, err)
	}
	if _, err := d.Admin.Exec(ctx, `INSERT INTO role_capabilities (role_id, capability) SELECT id, 'future.thing.do' FROM roles WHERE key = 'owner'`); err != nil {
		t.Fatal(err)
	}
	unknown, err = authz.CheckStored(ctx, d.Pools.Tenant)
	if err != nil || !slices.Equal(unknown, []string{"future.thing.do"}) {
		t.Fatalf("unknown=%v err=%v", unknown, err)
	}
}
