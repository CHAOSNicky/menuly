package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

var (
	restC = uuid.MustParse("00000000-0000-7000-8000-0000000000c1")

	userA = uuid.MustParse("00000000-0000-7000-8000-0000000000a2")
	userB = uuid.MustParse("00000000-0000-7000-8000-0000000000b2")
	userI = uuid.MustParse("00000000-0000-7000-8000-0000000000e2") // internal user

	roleOwner   = uuid.MustParse("00000000-0000-7000-8000-0000000000f1")
	roleManager = uuid.MustParse("00000000-0000-7000-8000-0000000000f2")
	roleInt     = uuid.MustParse("00000000-0000-7000-8000-0000000000f3")
)

// identitySeed inserts restaurants A, B and C, users A, B and I, three roles
// and nothing else, through the platform role.
func identitySeed(t *testing.T, d *dbtest.DB) {
	t.Helper()
	seed(t, d)
	ctx := context.Background()
	adminExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pools.Platform.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'charlie', 'Test charlie')`, restC)
	for _, u := range []struct {
		id    uuid.UUID
		email string
		kind  string
	}{{userA, "a@example.test", "restaurant"}, {userB, "b@example.test", "restaurant"}, {userI, "i@example.test", "internal"}} {
		exec(`INSERT INTO users (id, email, full_name, kind) VALUES ($1, $2, 'Test User', $3)`, u.id, u.email, u.kind)
	}
	adminExec(`INSERT INTO roles (id, key, scope, name) VALUES ($1, 'owner', 'restaurant', 'Owner')`, roleOwner)
	adminExec(`INSERT INTO roles (id, key, scope, name) VALUES ($1, 'manager', 'restaurant', 'Manager')`, roleManager)
	adminExec(`INSERT INTO roles (id, key, scope, name) VALUES ($1, 'support', 'internal', 'Support')`, roleInt)
}

func addMembership(t *testing.T, d *dbtest.DB, rest, user, role uuid.UUID, owner bool, status string) error {
	t.Helper()
	_, err := d.Pools.Platform.Exec(context.Background(),
		`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), rest, user, role, owner, status)
	return err
}

// asUser runs fn as app_tenant with app.user_id (and app.internal_access when
// set) and no restaurant, the shape of a login or of the internal list pages.
func asUser(t *testing.T, d *dbtest.DB, user uuid.UUID, internalAccess string, fn func(tx pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	err := db.InTx(ctx, d.Pools.Tenant, func(tx pgx.Tx) error {
		if user != uuid.Nil {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, user.String()); err != nil {
				return err
			}
		}
		if internalAccess != "" {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.internal_access', $1, true)`, internalAccess); err != nil {
				return err
			}
		}
		fn(tx)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func queryIDs(t *testing.T, tx pgx.Tx, sql string) []uuid.UUID {
	t.Helper()
	rows, err := tx.Query(context.Background(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return ids(t, rows)
}

func sameSet(got []uuid.UUID, want ...uuid.UUID) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[uuid.UUID]int{}
	for _, g := range got {
		seen[g]++
	}
	for _, w := range want {
		seen[w]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestSelfReadSeesOnlyOwnMemberships(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	for _, m := range []struct {
		rest, user uuid.UUID
	}{{restA, userA}, {restB, userA}, {restB, userB}, {restC, userB}} {
		if err := addMembership(t, d, m.rest, m.user, roleManager, false, "active"); err != nil {
			t.Fatal(err)
		}
	}
	asUser(t, d, userA, "", func(tx pgx.Tx) {
		got := queryIDs(t, tx, `SELECT restaurant_id FROM restaurant_memberships`)
		if !sameSet(got, restA, restB) {
			t.Errorf("user A saw memberships of %v, want A and B", got)
		}
		users := queryIDs(t, tx, `SELECT user_id FROM restaurant_memberships`)
		for _, u := range users {
			if u != userA {
				t.Errorf("user A saw a membership of %v", u)
			}
		}
	})
}

func TestMemberReadSeesOnlyMemberRestaurants(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	for _, rest := range []uuid.UUID{restA, restB} {
		if err := addMembership(t, d, rest, userA, roleManager, false, "active"); err != nil {
			t.Fatal(err)
		}
	}
	if err := addMembership(t, d, restC, userB, roleManager, false, "active"); err != nil {
		t.Fatal(err)
	}
	asUser(t, d, userA, "", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); !sameSet(got, restA, restB) {
			t.Errorf("user A saw restaurants %v, want A and B", got)
		}
	})

	// A removed or still invited membership hides its restaurant.
	if _, err := d.Pools.Platform.Exec(context.Background(),
		`UPDATE restaurant_memberships SET status = 'removed' WHERE user_id = $1 AND restaurant_id = $2`, userA, restB); err != nil {
		t.Fatal(err)
	}
	asUser(t, d, userA, "", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); !sameSet(got, restA) {
			t.Errorf("after removal user A saw restaurants %v, want A only", got)
		}
	})
	// A still invited membership hides it too.
	if _, err := d.Pools.Platform.Exec(context.Background(),
		`UPDATE restaurant_memberships SET status = 'invited' WHERE user_id = $1 AND restaurant_id = $2`, userA, restB); err != nil {
		t.Fatal(err)
	}
	asUser(t, d, userA, "", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); !sameSet(got, restA) {
			t.Errorf("with an invited membership user A saw restaurants %v, want A only", got)
		}
	})
}

// A tenant transaction with both app.restaurant_id (A) and app.user_id set
// reads A's members plus the user's own memberships (self_read), but writes
// only to A: the tenant_isolation policy has no other restaurant's rows in
// reach. Later queries must therefore filter on restaurant_id, because the
// SELECT also returns the user's own row of another restaurant.
func TestTenantScopeWithUserSeesOwnRowsButWritesOnlyItsRestaurant(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	for _, m := range []struct {
		rest, user uuid.UUID
	}{{restA, userA}, {restA, userB}, {restB, userA}, {restB, userB}} {
		if err := addMembership(t, d, m.rest, m.user, roleManager, false, "active"); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	scoped := func(fn func(tx pgx.Tx)) {
		t.Helper()
		if err := db.InTx(ctx, d.Pools.Tenant, func(tx pgx.Tx) error {
			for k, v := range map[string]string{"app.restaurant_id": restA.String(), "app.user_id": userA.String()} {
				if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, k, v); err != nil {
					return err
				}
			}
			fn(tx)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	scoped(func(tx pgx.Tx) {
		// A's two members, and the user's own row of B; not B's other member.
		rows, err := tx.Query(ctx, `SELECT restaurant_id, user_id FROM restaurant_memberships`)
		if err != nil {
			t.Fatal(err)
		}
		type pair struct{ rest, user uuid.UUID }
		got := map[pair]bool{}
		for rows.Next() {
			var p pair
			if err := rows.Scan(&p.rest, &p.user); err != nil {
				t.Fatal(err)
			}
			got[p] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		want := map[pair]bool{{restA, userA}: true, {restA, userB}: true, {restB, userA}: true}
		if len(got) != len(want) {
			t.Errorf("SELECT returned %v, want A's members and the user's own B row", got)
		}
		for p := range want {
			if !got[p] {
				t.Errorf("SELECT lacks %v", p)
			}
		}
	})
	scoped(func(tx pgx.Tx) {
		tag, err := tx.Exec(ctx, `UPDATE restaurant_memberships SET version = version + 1 WHERE user_id = $1 AND restaurant_id = $2`, userA, restB)
		if err != nil {
			t.Fatal(err)
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("UPDATE of the user's own membership in B touched %d rows, want 0", tag.RowsAffected())
		}
	})
	err := db.InTx(ctx, d.Pools.Tenant, func(tx pgx.Tx) error {
		for k, v := range map[string]string{"app.restaurant_id": restA.String(), "app.user_id": userA.String()} {
			if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, k, v); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, status) VALUES ($1, $2, $3, $4, 'active')`,
			uuid.New(), restB, userI, roleManager)
		return err
	})
	if sqlState(err) != "42501" {
		t.Errorf("INSERT for restaurant B: SQLSTATE %q (err %v), want 42501", sqlState(err), err)
	}
}

func TestInternalReadFollowsAccessMode(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	if _, err := d.Admin.Exec(context.Background(),
		`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, userI, restB); err != nil {
		t.Fatal(err)
	}
	asUser(t, d, userI, "all_restaurants", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); !sameSet(got, restA, restB, restC) {
			t.Errorf("all_restaurants saw %v, want all three", got)
		}
	})
	asUser(t, d, userI, "assigned_restaurants", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); !sameSet(got, restB) {
			t.Errorf("assigned_restaurants saw %v, want B only", got)
		}
		if got := queryIDs(t, tx, `SELECT restaurant_id FROM internal_restaurant_assignments`); !sameSet(got, restB) {
			t.Errorf("own assignments = %v, want B", got)
		}
	})
	asUser(t, d, userI, "", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); len(got) != 0 {
			t.Errorf("no access mode saw %v, want none", got)
		}
	})
	asUser(t, d, userI, "something_else", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); len(got) != 0 {
			t.Errorf("unknown access mode saw %v, want none", got)
		}
	})
	// Another internal user's assignments are not readable through self_read.
	asUser(t, d, userA, "assigned_restaurants", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT restaurant_id FROM internal_restaurant_assignments`); len(got) != 0 {
			t.Errorf("user A saw assignments %v", got)
		}
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); len(got) != 0 {
			t.Errorf("an unassigned user saw restaurants %v", got)
		}
	})
}

func TestTenantInsertsPlatformEvent(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	ctx := context.Background()
	const platformEvent = `INSERT INTO audit_logs (event_id, event_name, actor_kind, source_app, app_version)
		VALUES ($1, 'test.event', 'system', 'cli', 'dev')`
	if err := db.InTx(ctx, d.Pools.Tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, platformEvent, uuid.New())
		return err
	}); err != nil {
		t.Fatalf("platform event without a restaurant: %v", err)
	}
	if err := db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, platformEvent, uuid.New())
		return err
	}); err != nil {
		t.Fatalf("platform event inside a tenant transaction: %v", err)
	}
	err := db.InTx(ctx, d.Pools.Tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO audit_logs (event_id, event_name, restaurant_id, actor_kind, source_app, app_version)
			VALUES ($1, 'test.event', $2, 'system', 'cli', 'dev')`, uuid.New(), restB)
		return err
	})
	wantState(t, err, "42501")
	// A platform event is write-only for the tenant role: it is not readable.
	if err := db.InTenantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT 1 FROM audit_logs`)
		return err
	}); sqlState(err) != "42501" {
		t.Errorf("SELECT on audit_logs: SQLSTATE %q (err %v), want 42501", sqlState(err), err)
	}
}

func TestOneActiveOwnerPerRestaurant(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	if err := addMembership(t, d, restA, userA, roleOwner, true, "active"); err != nil {
		t.Fatal(err)
	}
	wantState(t, addMembership(t, d, restA, userB, roleOwner, true, "active"), "23505")
	// An owner in another restaurant is fine.
	if err := addMembership(t, d, restB, userB, roleOwner, true, "active"); err != nil {
		t.Fatalf("owner of another restaurant: %v", err)
	}
	// A removed owner row does not count.
	if _, err := d.Pools.Platform.Exec(context.Background(),
		`UPDATE restaurant_memberships SET status = 'removed' WHERE restaurant_id = $1 AND user_id = $2`, restA, userA); err != nil {
		t.Fatal(err)
	}
	if err := addMembership(t, d, restA, userB, roleOwner, true, "active"); err != nil {
		t.Fatalf("new owner after the old one was removed: %v", err)
	}
}

func TestMembershipRoleMustBeRestaurantScope(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	err := addMembership(t, d, restA, userA, roleInt, false, "active")
	if err == nil {
		t.Fatal("a membership with an internal role was accepted")
	}
	if got := sqlState(err); got != "23514" {
		t.Fatalf("SQLSTATE = %q (err %v), want 23514", got, err)
	}
	if err := addMembership(t, d, restA, userA, roleManager, false, "active"); err != nil {
		t.Fatal(err)
	}
	_, err = d.Pools.Platform.Exec(context.Background(),
		`UPDATE restaurant_memberships SET role_id = $1 WHERE user_id = $2`, roleInt, userA)
	wantState(t, err, "23514")
}

func TestNoUserSettingSeesNothing(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	if err := addMembership(t, d, restA, userA, roleManager, false, "active"); err != nil {
		t.Fatal(err)
	}
	asUser(t, d, uuid.Nil, "", func(tx pgx.Tx) {
		if got := queryIDs(t, tx, `SELECT user_id FROM restaurant_memberships`); len(got) != 0 {
			t.Errorf("saw memberships %v without app.user_id", got)
		}
		if got := queryIDs(t, tx, `SELECT id FROM restaurants`); len(got) != 0 {
			t.Errorf("saw restaurants %v without app.user_id", got)
		}
	})
}

func TestPlatformSettingsSingleRow(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	var mode string
	var n int
	if err := d.Pools.Tenant.QueryRow(ctx, `SELECT count(*), min(internal_access_mode) FROM platform_settings`).Scan(&n, &mode); err != nil {
		t.Fatal(err)
	}
	if n != 1 || mode != "all_restaurants" {
		t.Fatalf("platform_settings = %d rows, mode %q; want 1 row, all_restaurants", n, mode)
	}
	_, err := d.Admin.Exec(ctx, `INSERT INTO platform_settings (id) VALUES (false)`)
	wantState(t, err, "23514")
	_, err = d.Admin.Exec(ctx, `INSERT INTO platform_settings DEFAULT VALUES`)
	wantState(t, err, "23505")
}

func TestIdentityGrants(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	ctx := context.Background()
	for _, stmt := range []string{
		`DELETE FROM users`,
		`DELETE FROM sessions`,
		`DELETE FROM auth_tokens`,
		`DELETE FROM restaurant_memberships`,
		`UPDATE roles SET name = 'x'`,
		`INSERT INTO role_capabilities (role_id, capability) VALUES ('` + roleOwner.String() + `', 'x.y')`,
		`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`,
		`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ('` + userI.String() + `', '` + restA.String() + `')`,
	} {
		_, err := d.Pools.Tenant.Exec(ctx, stmt)
		if sqlState(err) != "42501" {
			t.Errorf("app_tenant %q: SQLSTATE %q (err %v), want 42501", stmt, sqlState(err), err)
		}
	}
	// The purge jobs of the worker and the admin commands.
	for _, stmt := range []string{`DELETE FROM sessions`, `DELETE FROM auth_tokens`, `DELETE FROM auth_failures`} {
		if _, err := d.Pools.Platform.Exec(ctx, stmt); err != nil {
			t.Errorf("app_platform %q: %v", stmt, err)
		}
	}
	// The API's own writes.
	for _, stmt := range []string{
		`INSERT INTO users (id, email, full_name, kind) VALUES (gen_random_uuid(), 'new@example.test', 'New', 'restaurant')`,
		`INSERT INTO auth_failures (key, window_start, count) VALUES ('ip:test', now(), 1)`,
		`DELETE FROM auth_failures`,
		`DELETE FROM recovery_codes`,
		`DELETE FROM totp_factors`,
	} {
		if _, err := d.Pools.Tenant.Exec(ctx, stmt); err != nil {
			t.Errorf("app_tenant %q: %v", stmt, err)
		}
	}
}

func TestReadonlySeesNoCredentialTables(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	conn, err := d.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, table := range []string{"sessions", "auth_tokens", "totp_factors", "recovery_codes"} {
		var ok bool
		if err := conn.QueryRow(ctx, `SELECT has_table_privilege('app_readonly', $1, 'SELECT')`, table).Scan(&ok); err != nil || ok {
			t.Errorf("app_readonly can SELECT %s (err %v)", table, err)
		}
	}
	for _, table := range []string{"auth_failures", "roles", "role_capabilities", "internal_role_assignments",
		"platform_settings", "restaurant_memberships", "internal_restaurant_assignments"} {
		var ok bool
		if err := conn.QueryRow(ctx, `SELECT has_table_privilege('app_readonly', $1, 'SELECT')`, table).Scan(&ok); err != nil || !ok {
			t.Errorf("app_readonly cannot SELECT %s (err %v)", table, err)
		}
	}
}

func TestDashboardAccessColumns(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	ctx := context.Background()
	var access string
	var reason *string
	if err := d.Pools.Platform.QueryRow(ctx, `SELECT dashboard_access, dashboard_access_reason FROM restaurants WHERE id = $1`, restA).Scan(&access, &reason); err != nil {
		t.Fatal(err)
	}
	if access != "full" || reason != nil {
		t.Fatalf("defaults = %q, %v; want full, NULL", access, reason)
	}
	for name, stmt := range map[string]string{
		"read_only without a reason":    `UPDATE restaurants SET dashboard_access = 'read_only' WHERE slug = 'alpha'`,
		"full with a reason":            `UPDATE restaurants SET dashboard_access_reason = 'paid_lapse' WHERE slug = 'alpha'`,
		"churned without churn details": `UPDATE restaurants SET status = 'churned', dashboard_access = 'none', dashboard_access_reason = 'churned' WHERE slug = 'alpha'`,
		"churned with dashboard access": `UPDATE restaurants SET status = 'churned', churned_at = now(), churn_reason = 'closed' WHERE slug = 'alpha'`,
	} {
		_, err := d.Pools.Platform.Exec(ctx, stmt)
		if sqlState(err) != "23514" {
			t.Errorf("%s: SQLSTATE %q (err %v), want 23514", name, sqlState(err), err)
		}
	}
	if _, err := d.Pools.Platform.Exec(ctx, `UPDATE restaurants SET status = 'churned', dashboard_access = 'none',
		dashboard_access_reason = 'churned', churned_at = now(), churn_reason = 'closed' WHERE slug = 'alpha'`); err != nil {
		t.Errorf("a complete churn: %v", err)
	}
}

func TestReadonlyCannotReadPasswordHash(t *testing.T) {
	d := dbtest.New(t)
	identitySeed(t, d)
	ctx := context.Background()
	conn, err := d.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()

	// app_readonly is NOLOGIN: act as it from the superuser connection.
	readonly := func(sql string) error {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SET LOCAL ROLE app_readonly`); err != nil {
			t.Fatal(err)
		}
		rows, err := tx.Query(ctx, sql)
		if err == nil {
			rows.Close()
			err = rows.Err()
		}
		return err
	}

	err = readonly(`SELECT password_hash FROM users`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("SELECT password_hash: want permission denied (42501), got %v", err)
	}
	if err := readonly(`SELECT * FROM users`); err == nil {
		t.Error("SELECT * FROM users succeeded, want permission denied")
	}
	for _, col := range []string{"id", "email", "email_verified_at", "full_name", "phone", "kind", "status", "ui_locale",
		"last_login_at", "created_at", "updated_at"} {
		if err := readonly(`SELECT ` + col + ` FROM users`); err != nil {
			t.Errorf("SELECT %s: %v", col, err)
		}
	}
}
