package billing_test

// Migration 00060 (doc 05 §3.10): who may write a restaurant's standing, what
// each role sees, the rows of restaurants that were live before it, and the
// lock that lets table orders through.

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

var errUndo = errors.New("rollback")

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

const denied = "42501"

// try runs one statement in a transaction of run and rolls it back.
func try(run func(func(pgx.Tx) error) error, statement string, args ...any) string {
	err := run(func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), statement, args...); err != nil {
			return err
		}
		return errUndo
	})
	switch {
	case errors.Is(err, errUndo):
		return ""
	case sqlState(err) != "":
		return sqlState(err)
	}
	return err.Error()
}

// as runs fn as the API does for a user at a restaurant.
func (e *env) as(rid, user uuid.UUID) func(func(pgx.Tx) error) error {
	return func(fn func(pgx.Tx) error) error {
		return db.InRestaurantTx(context.Background(), e.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: user}, fn)
	}
}

const setStanding = `SELECT set_restaurant_standing($1, 'active', 'full', NULL, NULL, NULL, NULL, 'trialing', now(),
	NULL, NULL, NULL, NULL, now())`

func TestStandingFunctionRefuses(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	disabled := e.team("menuly_admin")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabled)
	for _, c := range []struct {
		name       string
		scope, rid uuid.UUID
		user       uuid.UUID
		want       string
	}{
		{"an Owner", restA, restA, e.owner, denied},
		{"Support", restA, restA, e.support, denied},
		{"a Photographer", restA, restA, e.photograph, denied},
		{"a disabled team member", restA, restA, disabled, denied},
		{"nobody", restA, restA, uuid.Nil, denied},
		{"another restaurant", restB, restA, e.admin, denied},
		{"the Menuly Admin", restA, restA, e.admin, ""},
		{"the Platform Owner", restA, restA, e.platform, ""},
	} {
		if got := try(e.as(c.scope, c.user), setStanding, c.rid); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// No other role may call it.
	for name, pool := range map[string]db.Beginner{"app_platform": e.d.Pools.Platform, "app_public": e.d.Pools.Public} {
		run := func(fn func(pgx.Tx) error) error { return db.InTx(context.Background(), pool, fn) }
		if got := try(run, setStanding, restA); got != denied {
			t.Errorf("%s: %q, want %q", name, got, denied)
		}
	}
	diner := func(fn func(pgx.Tx) error) error {
		return db.InDinerTx(context.Background(), e.d.Pools.Tenant, restA, fn)
	}
	if got := try(diner, setStanding, restA); got != denied {
		t.Errorf("app_diner: %q, want %q", got, denied)
	}
}

// The function never takes a restaurant back to onboarding, and moves the end
// of a trial only at a test restaurant (D-04).
func TestStandingFunctionValues(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	const call = `SELECT set_restaurant_standing($1, $2, 'full', NULL, NULL, NULL, NULL, 'trialing', $3, NULL, NULL, NULL,
		NULL, now())`
	moved := trialEnd.Add(24 * time.Hour)
	for _, c := range []struct {
		name   string
		rid    uuid.UUID
		status string
		ends   time.Time
		want   string
	}{
		{"onboarding", restA, "onboarding", trialEnd, denied},
		{"a test restaurant's trial end", restA, "active", moved, ""},
		{"a pilot restaurant's trial end", restB, "active", moved, denied},
		{"a pilot restaurant's trial end, unchanged", restB, "active", trialEnd, ""},
	} {
		if got := try(e.as(c.rid, e.admin), call, c.rid, c.status, c.ends); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Two restaurants of one member close at the same moment: neither closing sees
// the other restaurant open for good, so the sessions end.
func TestTwoClosingsEndTheSessions(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	e.join(restB, e.manager, "manager")
	member := e.login(e.manager)
	e.clock = trialEnd.Add(31 * 24 * time.Hour)
	ctx := context.Background()
	done := make(chan error, 1)
	e.platformTx(func(tx pgx.Tx) error {
		if _, _, err := billing.Settle(ctx, tx, restA, e.clock); err != nil {
			return err
		}
		go func() {
			done <- db.InTx(ctx, e.d.Pools.Platform, func(tx pgx.Tx) error {
				_, _, err := billing.Settle(ctx, tx, restB, e.clock)
				return err
			})
		}()
		// Commit once the other closing waits for this one, or ended.
		deadline := time.Now().Add(10 * time.Second)
		for len(done) == 0 && e.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
			AND wait_event_type = 'Lock'`) == 0 {
			if time.Now().After(deadline) {
				t.Error("the other closing neither waited nor ended")
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return nil
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	e.wantStanding(restA, "paused none recovery_ended trial_ended")
	e.wantStanding(restB, "paused none recovery_ended trial_ended")
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, member.user); n != 0 {
		t.Errorf("%d sessions of a member without an open restaurant are live", n)
	}
}

func TestSubscriptionGrants(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	e.exec(`INSERT INTO owner_notices (id, restaurant_id, kind, due_on, event_on) VALUES ($1, $2, 'trial_7', '2026-01-24', '2026-01-31')`,
		uuid.New(), restB)
	admin := e.as(restA, e.admin)
	for statement, want := range map[string]string{
		`UPDATE subscriptions SET paid_until = '2030-01-01'`: denied,
		`INSERT INTO subscriptions (restaurant_id, state, trial_starts_at, trial_ends_at) VALUES (gen_random_uuid(), 'active', now(), now())`: denied,
		`DELETE FROM subscriptions`:                        denied,
		`UPDATE restaurants SET menuly_paused_at = NULL`:   denied,
		`UPDATE restaurants SET status = 'active'`:         denied,
		`UPDATE restaurants SET dashboard_access = 'full'`: denied,
		`UPDATE owner_notices SET emailed_at = now()`:      denied,
		`INSERT INTO owner_notices (id, restaurant_id, kind, due_on, event_on) VALUES (gen_random_uuid(), '` +
			restA.String() + `', 'menuly_paused', now(), now())`: "",
		`INSERT INTO owner_notices (id, restaurant_id, kind, due_on, event_on) VALUES (gen_random_uuid(), '` +
			restB.String() + `', 'menuly_paused', now(), now())`: denied,
	} {
		if got := try(admin, statement); got != want {
			t.Errorf("app_tenant: %s: %q, want %q", statement, got, want)
		}
	}
	// A restaurant sees its own rows only.
	if err := admin(func(tx pgx.Tx) error {
		var subscriptions, notices int
		if err := tx.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM subscriptions), (SELECT count(*) FROM owner_notices)`).
			Scan(&subscriptions, &notices); err != nil {
			return err
		}
		if subscriptions != 1 || notices != 0 {
			t.Errorf("app_tenant sees %d subscriptions and %d notices", subscriptions, notices)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	public := func(fn func(pgx.Tx) error) error { return db.InTx(context.Background(), e.d.Pools.Public, fn) }
	diner := func(fn func(pgx.Tx) error) error {
		return db.InDinerTx(context.Background(), e.d.Pools.Tenant, restA, fn)
	}
	for _, c := range []struct {
		name, statement string
		run             func(func(pgx.Tx) error) error
	}{
		{"app_public", `SELECT 1 FROM subscriptions`, public},
		{"app_public", `SELECT menuly_paused_at FROM restaurants`, public},
		{"app_public", `SELECT end_closed_restaurant_sessions(gen_random_uuid(), now())`, public},
		{"app_diner", `SELECT 1 FROM subscriptions`, diner},
		{"app_diner", `SELECT 1 FROM owner_notices`, diner},
		{"app_diner", `SELECT menuly_paused_at FROM restaurants`, diner},
		{"app_diner", `SELECT end_closed_restaurant_sessions(gen_random_uuid(), now())`, diner},
	} {
		if got := try(c.run, c.statement); got != denied {
			t.Errorf("%s: %s: %q, want %q", c.name, c.statement, got, denied)
		}
	}
	// Closing sessions does nothing while the restaurant is open.
	owner := e.login(e.owner)
	if err := admin(func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(context.Background(), `SELECT end_closed_restaurant_sessions($1, now())`, restA).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("%d sessions of an open restaurant ended", n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.expect(owner, http.MethodGet, app(restA, "/subscription"), nil, http.StatusOK, "")
}

// A table order's foreign keys read the restaurant row, so settling must not
// hold them up.
func TestSettleLetsOrdersThrough(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	f := e.floor(restA)
	staff := e.login(e.staff)
	e.platformTx(func(tx pgx.Tx) error {
		if _, _, err := billing.Settle(context.Background(), tx, restA, e.clock); err != nil {
			return err
		}
		done := make(chan answer, 1)
		req := e.request(staff, http.MethodPost, app(restA, "/orders"), f.order(true, 1))
		go func() { done <- e.run(req) }()
		select {
		case got := <-done:
			if got.status != http.StatusCreated {
				t.Errorf("order: %d %v", got.status, got.body)
			}
		case <-time.After(10 * time.Second):
			t.Error("the order waited for the settling")
		}
		return nil
	})
}

// Two members of the team act at once: neither fact is lost.
func TestTwoTeamActionsAtOnce(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	ctx := context.Background()
	first, second := e.login(e.admin), e.login(e.platform)
	holder, err := e.d.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close(ctx) }()
	if _, err := holder.Exec(ctx, `BEGIN; SELECT 1 FROM restaurants WHERE id = '`+restA.String()+`' FOR NO KEY UPDATE`); err != nil {
		t.Fatal(err)
	}
	requests := []*http.Request{
		e.request(first, http.MethodPost, adm(restA, "/menu-pause"), map[string]any{"reason": "Unpaid setup"}),
		e.request(second, http.MethodPut, adm(restA, "/subscription"), map[string]any{"paid_until": "2026-05-31", "from": nil}),
	}
	var wg sync.WaitGroup
	for _, req := range requests {
		wg.Go(func() {
			if got := e.run(req); got.status != http.StatusNoContent {
				t.Errorf("%s: %d %v", req.URL.Path, got.status, got.body)
			}
		})
	}
	// Both wait for the row.
	deadline := time.Now().Add(10 * time.Second)
	for e.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("the two actions did not wait for the restaurant")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := holder.Exec(ctx, `COMMIT`); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM restaurants r JOIN subscriptions s ON s.restaurant_id = r.id
		WHERE r.id = $1 AND r.menuly_paused_at IS NOT NULL AND s.paid_until = '2026-05-31' AND r.status = 'paused'`,
		restA); n != 1 {
		t.Error("a fact was lost")
	}
}

// Restaurants that were live before the migration get their row, counted from
// their first publication; it rolls back and applies again. The release before
// inserts restaurants without the new column.
func TestSubscriptionsMigration(t *testing.T) {
	d := dbtest.NewUnmigrated(t)
	ctx := context.Background()
	if err := db.EnsureRoles(ctx, d.Admin, d.Name, d.Password); err != nil {
		t.Fatal(err)
	}
	d.Migrate(t, 59)
	long, lately, never := uuid.New(), uuid.New(), uuid.New()
	for i, rid := range []uuid.UUID{long, lately, never} {
		if _, err := d.Admin.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, 'Test')`,
			rid, []string{"alpha", "bravo", "charlie"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	for rid, age := range map[uuid.UUID]string{long: "40 days", lately: "1 day"} {
		if _, err := d.Admin.Exec(ctx, `INSERT INTO public_menus (restaurant_id, first_published_at) VALUES ($1, now() - $2::interval)`,
			rid, age); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Admin.Exec(ctx, `INSERT INTO public_menus (restaurant_id) VALUES ($1)`, never); err != nil {
		t.Fatal(err)
	}
	d.Migrate(t, 60)
	for rid, want := range map[uuid.UUID]string{long: "trial_ended", lately: "trialing", never: ""} {
		var got string
		err := d.Admin.QueryRow(ctx, `SELECT s.state FROM subscriptions s JOIN public_menus m ON m.restaurant_id = s.restaurant_id
			WHERE s.restaurant_id = $1 AND s.trial_starts_at = m.first_published_at
			AND s.trial_ends_at = m.first_published_at + interval '720 hours' AND s.pauses_at = s.trial_ends_at`, rid).Scan(&got)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: state %q, want %q", rid, got, want)
		}
	}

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
	if _, err := provider.DownTo(ctx, 59); err != nil {
		t.Fatalf("down: %v", err)
	}
	var left int
	if err := d.Admin.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM pg_tables WHERE tablename IN ('subscriptions', 'owner_notices'))
		+ (SELECT count(*) FROM information_schema.columns WHERE table_name = 'restaurants' AND column_name = 'menuly_paused_at')
		+ (SELECT count(*) FROM pg_proc WHERE proname IN ('set_restaurant_standing', 'end_closed_restaurant_sessions'))`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d objects of the migration after down", left)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
