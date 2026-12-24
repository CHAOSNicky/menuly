package ordering_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// table adds a table of rest with a fresh code, as the superuser.
func (e *env) table(rest uuid.UUID, label string) (uuid.UUID, string) {
	e.t.Helper()
	owner := e.restaurantUser(rest, roleOwnerOrManager(e, rest))
	made := e.createTables(owner, rest, label)[0]
	return uuid.MustParse(str(e.t, made, "id")), qrCodeOf(e.t, made)
}

// roleOwnerOrManager: a restaurant has one Owner, so later users are Managers.
func roleOwnerOrManager(e *env, rest uuid.UUID) string {
	if e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1 AND is_owner`, rest) == 0 {
		return "owner"
	}
	return "manager"
}

// diner sends a diner's request to the restaurant's host.
func (e *env) diner(slug, key, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	req := e.dinerRequest(slug, key, method, path, body)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	return rec
}

func TestDinerRouteShowsTheTable(t *testing.T) {
	e := newEnv(t)
	_, code := e.table(restA, "Table 4")
	rec := e.diner("alpha", "", http.MethodGet, "/api/public/tables/"+code, nil)
	expect(t, "table", rec, http.StatusOK, "")
	got := decode(t, rec)
	if got["restaurant_name"] != "Test alpha" || got["table_label"] != "Table 4" {
		t.Fatalf("%v", got)
	}
	expect(t, "unknown code", e.diner("alpha", "", http.MethodGet, "/api/public/tables/aaaaaaaaaaaa", nil),
		http.StatusNotFound, "not_found")
	// Another restaurant's table is 404 on this host.
	_, other := e.table(restB, "Table 4")
	expect(t, "foreign table", e.diner("alpha", "", http.MethodGet, "/api/public/tables/"+other, nil),
		http.StatusNotFound, "not_found")
	for _, host := range []string{"nothing", "app", "admin"} {
		req := e.dinerRequest(host, "", http.MethodGet, "/api/public/tables/"+code, nil)
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("host %s: %d", host, rec.Code)
		}
	}
}

func TestDinerRouteOnlyForTestRestaurants(t *testing.T) {
	e := newEnv(t)
	_, code := e.table(restA, "Table 4")
	for _, kind := range []string{"pilot", "demo", "internal"} {
		e.exec(`UPDATE restaurants SET kind = $2 WHERE id = $1`, restA, kind)
		expect(t, kind, e.diner("alpha", "", http.MethodGet, "/api/public/tables/"+code, nil), http.StatusNotFound, "not_found")
	}
}

func TestDinerRoutePausedRestaurant(t *testing.T) {
	e := newEnv(t)
	_, code := e.table(restA, "Table 4")
	for name, sql := range map[string]string{
		"paused":    `UPDATE restaurants SET status = 'paused' WHERE id = $1`,
		"read only": `UPDATE restaurants SET status = 'active', dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`,
	} {
		e.exec(sql, restA)
		expect(t, name, e.diner("alpha", "", http.MethodGet, "/api/public/tables/"+code, nil), http.StatusNotFound, "not_found")
	}
}

func TestDinerForeignOrigin403(t *testing.T) {
	e := newEnv(t)
	routes := authz.NewDinerRoutes(authz.DinerConfig{Public: e.d.Pools.Public, Tenant: e.d.Pools.Tenant, Domain: testDomain})
	routes.Handle(http.MethodPost, "/api/public/probe", authz.Rule{Access: authz.Diner, Reason: "a test"},
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	r := chi.NewRouter()
	authz.MountGroups(r, testDomain, map[httpx.Group]*authz.Routes{httpx.GroupRestaurantHost: routes})
	for origin, want := range map[string]int{
		"https://alpha." + testDomain: http.StatusNoContent,
		"":                            http.StatusForbidden,
		"https://bravo." + testDomain: http.StatusForbidden,
		"https://app." + testDomain:   http.StatusForbidden,
		"http://alpha." + testDomain:  http.StatusForbidden,
	} {
		req := e.dinerRequest("alpha", "", http.MethodPost, "/api/public/probe", nil)
		req.Header.Del("Origin")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("origin %q: %d %s, want %d", origin, rec.Code, rec.Body, want)
		}
	}
}

func TestDinerRoleReach(t *testing.T) {
	e := newEnv(t)
	e.table(restA, "Table 4")
	tableB, _ := e.table(restB, "Table 4")
	ctx := context.Background()
	err := db.InDinerTx(ctx, e.d.Pools.Tenant, restA, func(tx pgx.Tx) error {
		var who string
		if err := tx.QueryRow(ctx, `SELECT current_user`).Scan(&who); err != nil || who != "app_diner" {
			t.Fatalf("role %q %v", who, err)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM dining_tables`).Scan(&n); err != nil || n != 1 {
			t.Errorf("%d tables visible, want its own only (%v)", n, err)
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM dining_tables WHERE id = $1`, tableB).Scan(&n); err != nil || n != 0 {
			t.Errorf("another restaurant's table is visible")
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM restaurants`).Scan(&n); err != nil || n != 1 {
			t.Errorf("%d restaurants visible (%v)", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT 1 FROM users`, `SELECT 1 FROM restaurant_memberships`, `SELECT 1 FROM order_contacts`,
		`SELECT 1 FROM table_pin_tries`, `UPDATE ordering_settings SET ordering_on = true`,
		`DELETE FROM orders`, `UPDATE dining_tables SET label = 'x'`, `SELECT name_en FROM restaurants`,
		`SELECT 1 FROM sessions`, `SELECT 1 FROM audit_logs`,
	} {
		err := db.InDinerTx(ctx, e.d.Pools.Tenant, restA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, q)
			return err
		})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || (pg.Code != "42501" && pg.Code != "42703") {
			t.Errorf("%s: %v, want permission denied", q, err)
		}
	}
	// The role never leaks into the pool's next transaction.
	for range 8 {
		var who string
		if err := e.d.Pools.Tenant.QueryRow(ctx, `SELECT current_user`).Scan(&who); err != nil || who != "app_tenant" {
			t.Fatalf("after the transaction: %q %v", who, err)
		}
	}
	if err := db.InDinerTx(ctx, e.d.Pools.Tenant, uuid.Nil, func(pgx.Tx) error { return nil }); err == nil {
		t.Error("a diner transaction without a restaurant")
	}
}

func TestOrderFromNewSource(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO order_sources (code, kind, live, in_use) VALUES ('testapp', 'outside', true, true)`)
	insert := func(number string) error {
		_, err := e.d.Admin.Exec(context.Background(), `INSERT INTO orders (id, restaurant_id, source, outside_order_no, placed_at)
			VALUES ($1, $2, 'testapp', $3, now())`, uuid.New(), restA, number)
		return err
	}
	if err := insert("A-1"); err != nil {
		t.Fatalf("an order of a source added as a row: %v", err)
	}
	// TestOutsideNumberUniquePerSource: the number exists once per restaurant and source.
	if err := insert("A-1"); err == nil {
		t.Fatal("the same outside number twice")
	}
	if _, err := e.d.Admin.Exec(context.Background(), `INSERT INTO orders (id, restaurant_id, source, outside_order_no, placed_at)
		VALUES ($1, $2, 'testapp', 'A-1', now())`, uuid.New(), restB); err != nil {
		t.Fatalf("another restaurant's same number: %v", err)
	}
}

func TestOneOpenVisitPerTable(t *testing.T) {
	e := newEnv(t)
	tableID, _ := e.table(restA, "Table 4")
	user := e.user("restaurant")
	open := func(state string) error {
		_, err := e.d.Admin.Exec(context.Background(), `INSERT INTO table_visits (id, restaurant_id, table_id, state, opened_by, opened_at, closed_at)
			VALUES ($1, $2, $3, $4, $5, now(), CASE WHEN $4 = 'closed' THEN now() END)`, uuid.New(), restA, tableID, state, user)
		return err
	}
	if err := open("open"); err != nil {
		t.Fatal(err)
	}
	if err := open("open"); err == nil {
		t.Fatal("a second open visit at the table")
	}
	if err := open("closed"); err != nil {
		t.Fatalf("a closed one beside it: %v", err)
	}
}

func TestMainPhoneIsConnected(t *testing.T) {
	e := newEnv(t)
	tableID, _ := e.table(restA, "Table 4")
	user := e.user("restaurant")
	visit, phone := uuid.New(), uuid.New()
	e.exec(`INSERT INTO table_visits (id, restaurant_id, table_id, opened_by, opened_at) VALUES ($1, $2, $3, $4, now())`,
		visit, restA, tableID, user)
	e.exec(`INSERT INTO visit_devices (id, restaurant_id, table_id, key_hash, state, waiting_since, created_at)
		VALUES ($1, $2, $3, sha256('a'), 'waiting_for_pin', now(), now())`, phone, restA, tableID)
	if _, err := e.d.Admin.Exec(context.Background(), `UPDATE table_visits SET main_phone_id = $2 WHERE id = $1`, visit, phone); err == nil {
		t.Fatal("a waiting phone as the main phone")
	}
	e.exec(`UPDATE visit_devices SET state = 'connected', visit_id = $2, connected_at = now() WHERE id = $1`, phone, visit)
	e.exec(`UPDATE table_visits SET main_phone_id = $2 WHERE id = $1`, visit, phone)
	if _, err := e.d.Admin.Exec(context.Background(), `UPDATE visit_devices SET state = 'removed' WHERE id = $1`, phone); err == nil {
		t.Fatal("the main phone removed while still named as main")
	}
}

func TestTableInUseCannotBeRemoved(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	made := e.createTables(owner, restA, "Table 4")[0]
	id := str(t, made, "id")
	e.exec(`INSERT INTO table_visits (id, restaurant_id, table_id, opened_by, opened_at) VALUES ($1, $2, $3, $4, now())`,
		uuid.New(), restA, id, owner.user)
	expect(t, "remove", e.send(owner, http.MethodDelete, appPath(restA, "/tables/"+id), nil), http.StatusConflict, "table_in_use")
}
