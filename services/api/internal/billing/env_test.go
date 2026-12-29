package billing_test

// A test database with the real route table, a clock of its own and two
// restaurants: alpha (a test restaurant) and bravo (a pilot one). They run
// against MENULY_TEST_DATABASE_URL and are skipped without it.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const testDomain = "menuly.localhost"

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
	// firstPublished is when the restaurants of the tests went live.
	firstPublished = at(1, 1, 12, 0)
	trialEnd       = at(1, 31, 12, 0)
)

type env struct {
	t      *testing.T
	d      *dbtest.DB
	keys   identity.Keys
	h      http.Handler
	routes httpserver.Routes
	clock  time.Time
	// The people: alpha's Owner, a Manager and Staff, bravo's Owner, and the team.
	owner, manager, staff, other         uuid.UUID
	admin, platform, support, photograph uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	ctx := context.Background()
	tx, err := d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, d: d, clock: firstPublished,
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	e.exec(`INSERT INTO restaurants (id, slug, display_name, kind) VALUES ($1, 'alpha', 'Test alpha', 'test'),
		($2, 'bravo', 'Test bravo', 'pilot')`, restA, restB)
	for _, rid := range []uuid.UUID{restA, restB} {
		e.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, uuid.New(), rid)
	}
	e.owner, e.manager, e.staff, e.other = e.member(restA, "owner"), e.member(restA, "manager"),
		e.member(restA, "staff"), e.member(restB, "owner")
	e.admin, e.platform = e.team("menuly_admin"), e.team("platform_owner")
	e.support, e.photograph = e.team("support"), e.team("photographer")

	logger := slog.New(slog.DiscardHandler)
	e.routes, err = httpserver.APIRoutes(httpserver.Deps{Config: config.Config{Env: config.EnvTest, Domain: testDomain},
		Pools: d.Pools, Keys: e.keys, Sessions: &identity.Sessions{}, Logger: logger,
		AuthBucket: identity.NewBucket(1e6, 1e6), PublicBucket: identity.NewBucket(1e6, 1e6), Now: e.now})
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), e.routes)
	return e
}

func (e *env) now() time.Time { return e.clock }

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) (n int) {
	e.t.Helper()
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// text is the one value of the query as text, "" for NULL.
func (e *env) text(sql string, args ...any) string {
	e.t.Helper()
	var s *string
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	if s == nil {
		return ""
	}
	return *s
}

// standing is the stored status, dashboard access and subscription state.
func (e *env) standing(rid uuid.UUID) string {
	e.t.Helper()
	return e.text(`SELECT r.status || ' ' || r.dashboard_access || ' ' || coalesce(r.dashboard_access_reason, '-') || ' ' ||
		coalesce(s.state, '-') FROM restaurants r LEFT JOIN subscriptions s ON s.restaurant_id = r.id WHERE r.id = $1`, rid)
}

func (e *env) wantStanding(rid uuid.UUID, want string) {
	e.t.Helper()
	if got := e.standing(rid); got != want {
		e.t.Errorf("standing %q, want %q", got, want)
	}
}

// events returns the payloads of the restaurant's audit events called name,
// oldest first, as JSON text.
func (e *env) events(rid uuid.UUID, name string) []string {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT payload::text FROM audit_logs WHERE restaurant_id = $1 AND event_name = $2 ORDER BY occurred_at, event_id`, rid, name)
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) user(kind string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Asha', $3, 'active')`,
		id, fmt.Sprintf("%s@example.test", id), kind)
	return id
}

// join makes user a member of rid in role.
func (e *env) join(rid, user uuid.UUID, role string) {
	e.t.Helper()
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status)
		SELECT $1, $2, $3, id, key = 'owner', 'active' FROM roles WHERE key = $4`, uuid.New(), rid, user, role)
}

func (e *env) member(rid uuid.UUID, role string) uuid.UUID {
	e.t.Helper()
	u := e.user("restaurant")
	e.join(rid, u, role)
	return u
}

func (e *env) team(role string) uuid.UUID {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) SELECT $1, id FROM roles WHERE key = $2`, u, role)
	return u
}

// publish makes rid a restaurant with a live menu since e.clock: a version, the
// public menu pointing at a document, and what the first render starts.
func (e *env) publish(rid uuid.UUID) {
	e.t.Helper()
	doc, err := os.ReadFile("../publishing/testdata/document.golden.json")
	if err != nil {
		e.t.Fatal(err)
	}
	snapshot := uuid.New()
	e.exec(`INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes) VALUES ($1, 1, 'first', $2, '{}')`,
		rid, e.owner)
	e.exec(`INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
		VALUES ($1, $2, 1, 'publish', 1, $3, decode(repeat('ab', 32), 'hex'))`, snapshot, rid, string(doc))
	e.exec(`INSERT INTO public_menus (restaurant_id, snapshot_id, version_no, first_published_at) VALUES ($1, $2, 1, $3)`,
		rid, snapshot, e.clock)
	e.platformTx(func(tx pgx.Tx) error { return billing.Start(context.Background(), tx, rid, e.clock) })
}

// platformTx runs fn as the worker does.
func (e *env) platformTx(fn func(pgx.Tx) error) {
	e.t.Helper()
	if err := db.InTx(context.Background(), e.d.Pools.Platform, fn); err != nil {
		e.t.Fatal(err)
	}
}

// tick works out the standing of rid at e.clock, as the worker does.
func (e *env) tick(rid uuid.UUID) (before, after billing.Standing) {
	e.t.Helper()
	e.platformTx(func(tx pgx.Tx) (err error) {
		before, after, err = billing.Settle(context.Background(), tx, rid, e.clock)
		return err
	})
	return before, after
}

type client struct {
	user      uuid.UUID
	app       identity.App
	raw, csrf string
	request   string // the recorded request that the team's change names
}

// login starts a session of user. Sessions run on the wall clock, as the access
// middleware does; e.clock is the clock of the trial and the subscription.
func (e *env) login(user uuid.UUID) *client {
	e.t.Helper()
	app := identity.AppRestaurant
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND kind = 'internal'`, user) == 1 {
		app = identity.AppAdmin
	}
	sessions := &identity.Sessions{}
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		if raw, s, err = sessions.Create(context.Background(), tx, user, app, "desktop"); err != nil {
			return err
		}
		raw, s, err = sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &client{user: user, app: app, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

func host(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + testDomain
	}
	return "app." + testDomain
}

func (e *env) request(c *client, method, path string, body any) *http.Request {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Host = host(c.app)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	req.Header.Set("Origin", "https://"+host(c.app))
	req.Header.Set("X-Menuly-CSRF", c.csrf)
	if c.request != "" {
		req.Header.Set("X-Menuly-Change-Request", c.request)
	}
	return req
}

type answer struct {
	status int
	body   map[string]any
}

func (a answer) code() string { s, _ := a.body["code"].(string); return s }

// run sends a request without the contract check; it may be called from
// another goroutine.
func (e *env) run(req *http.Request) answer {
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	out := answer{status: rec.Code, body: map[string]any{}}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

// send calls the API as c and holds the answer against the contract.
func (e *env) send(c *client, method, path string, body any) answer {
	e.t.Helper()
	req := e.request(c, method, path, body)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	out := answer{status: rec.Code, body: map[string]any{}}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

// expect sends and fails on another status or problem code.
func (e *env) expect(c *client, method, path string, body any, status int, problem string) map[string]any {
	e.t.Helper()
	got := e.send(c, method, path, body)
	if got.status != status || (problem != "" && got.code() != problem) {
		e.t.Fatalf("%s %s: %d %v, want %d %s", method, path, got.status, got.body, status, problem)
	}
	return got.body
}

// visitor is a request of a diner or a reader of the menu on the restaurant's
// host.
func (e *env) visitor(slug, method, path string) answer {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, nil)
	req.Host = slug + "." + testDomain
	req.RemoteAddr = "192.0.2.20:40000"
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+slug+"."+testDomain)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	out := answer{status: rec.Code, body: map[string]any{}}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func app(rid uuid.UUID, tail string) string { return "/api/restaurants/" + rid.String() + tail }
func adm(rid uuid.UUID, tail string) string { return "/api/admin/restaurants/" + rid.String() + tail }

// pay records through the API that rid is paid until the day.
func (e *env) pay(rid uuid.UUID, until string) {
	e.t.Helper()
	admin := e.login(e.admin)
	from := e.expect(admin, http.MethodGet, adm(rid, "/subscription"), nil, http.StatusOK, "")["paid_until"]
	e.expect(admin, http.MethodPut, adm(rid, "/subscription"), map[string]any{"paid_until": until, "from": from},
		http.StatusNoContent, "")
}

func (e *env) pause(rid uuid.UUID) {
	e.t.Helper()
	e.expect(e.login(e.admin), http.MethodPost, adm(rid, "/menu-pause"), map[string]any{"reason": "Unpaid setup"},
		http.StatusNoContent, "")
}

func (e *env) resume(rid uuid.UUID) {
	e.t.Helper()
	e.expect(e.login(e.admin), http.MethodPost, adm(rid, "/menu-resume"), nil, http.StatusNoContent, "")
}

func (e *env) churn(rid uuid.UUID) {
	e.t.Helper()
	e.expect(e.login(e.admin), http.MethodPost, adm(rid, "/churn"), map[string]any{"reason": "Closed for good"},
		http.StatusNoContent, "")
}

// floor is a restaurant that takes orders: one dish and one table.
type floor struct {
	dish, entry, table uuid.UUID
	code               string
}

func (e *env) floor(rid uuid.UUID) floor {
	e.t.Helper()
	f := floor{dish: uuid.New(), entry: uuid.New(), table: uuid.New(), code: "abcdefgh2345"}
	category, rev := uuid.New(), uuid.New()
	e.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order)
		SELECT $1, $2, id, 'Mains', 0 FROM menus WHERE restaurant_id = $2`, category, rid)
	// A dish has its price in the same transaction.
	ctx := context.Background()
	tx, err := e.d.Admin.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order) VALUES ($1, $2, $3, 0)`,
			[]any{f.dish, rid, category}},
		{`INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, amount_paise, sort_order)
			VALUES ($1, $2, $3, 9000, 0)`, []any{f.entry, rid, f.dish}},
		{`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, state, created_by)
			VALUES ($1, $2, $3, 1, 'Masala Dosa', decode(repeat('ab', 32), 'hex'), 'approved', $4)`,
			[]any{rev, rid, f.dish, e.owner}},
		{`UPDATE menu_items SET approved_revision_id = $2 WHERE id = $1`, []any{f.dish, rev}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			e.t.Fatalf("%s: %v", q.sql, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`INSERT INTO dining_tables (id, restaurant_id, label, qr_code) VALUES ($1, $2, 'Table 4', $3)`, f.table, rid, f.code)
	e.exec(`INSERT INTO ordering_settings (restaurant_id, ordering_on, order_route) VALUES ($1, true, 'kitchen')
		ON CONFLICT (restaurant_id) DO UPDATE SET ordering_on = true, order_route = 'kitchen'`, rid)
	return f
}

// order is an order staff enter: at the table, or for a takeaway customer.
func (f floor) order(atTable bool, quantity int) map[string]any {
	body := map[string]any{"client_order_id": uuid.New(), "source": "counter", "customer_name": "Asha",
		"lines": []map[string]any{{"item_id": f.dish, "price_entry_id": f.entry, "quantity": quantity, "takeaway": false}}}
	if atTable {
		body["source"], body["table_id"] = "table", f.table
		delete(body, "customer_name")
	}
	return body
}

// serve is send without the contract check, for bodies it does not know.
func (e *env) serve(c *client, method, path string, body any) answer {
	e.t.Helper()
	return e.run(e.request(c, method, path, body))
}
