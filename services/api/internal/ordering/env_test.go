package ordering_test

// A test database with the real route table, as the catalog tests build it
// (internal/catalog/env_test.go), for the HTTP tests of the ordering endpoints. They run against MENULY_TEST_DATABASE_URL and are
// skipped without it.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const testDomain = "menuly.co.in"

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

type env struct {
	t        *testing.T
	d        *dbtest.DB
	keys     identity.Keys
	sessions *identity.Sessions
	h        http.Handler
	roles    map[string]uuid.UUID
	n        int
	logs     *lockedBuffer
	sink     io.Writer
	// skew moves the API's clock ahead of the wall clock.
	skew atomic.Int64
}

func (e *env) now() time.Time { return time.Now().Add(time.Duration(e.skew.Load())) }

// advance moves the API's clock forward.
func (e *env) advance(d time.Duration) { e.skew.Add(int64(d)) }

// lockedBuffer collects the API's log lines of concurrent requests.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// newEnv migrates a database, syncs the system roles and adds two restaurants.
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
	e := &env{t: t, d: d, roles: map[string]uuid.UUID{}, sessions: &identity.Sessions{}, logs: &lockedBuffer{},
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	rows, err := d.Admin.Query(ctx, `SELECT key, id FROM roles`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		var id uuid.UUID
		if err := rows.Scan(&k, &id); err != nil {
			t.Fatal(err)
		}
		e.roles[k] = id
	}
	rows.Close()
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha'), ($2, 'bravo', 'Test bravo')`, restA, restB)
	sink := io.Discard
	if os.Getenv("MENULY_TEST_LOGS") != "" {
		sink = os.Stderr
	}
	e.sink = io.MultiWriter(e.logs, sink)
	e.restart(identity.NewBucket(1e6, 1e6))
	return e
}

// restart builds the API with the given limit on diners' requests.
func (e *env) restart(public *identity.Bucket) {
	t, d := e.t, e.d
	logger := logging.New(e.sink, "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: testDomain}, Pools: d.Pools, Keys: e.keys, Sessions: e.sessions,
		Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6), Now: e.now,
		PublicBucket: public,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *env) user(kind string) uuid.UUID {
	e.t.Helper()
	e.n++
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Test User', $3, 'active')`,
		id, fmt.Sprintf("user%d@example.test", e.n), kind)
	return id
}

// restaurantUser adds a restaurant user holding role at rest, with a session.
func (e *env) restaurantUser(rest uuid.UUID, role string) *client {
	e.t.Helper()
	u := e.user("restaurant")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, 'active')`,
		uuid.New(), rest, u, e.roles[role], role == "owner")
	return e.session(u, identity.AppRestaurant)
}

// internalUser adds an internal user holding role, with a complete session.
func (e *env) internalUser(role string) *client {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles[role])
	return e.session(u, identity.AppAdmin)
}

type client struct {
	user uuid.UUID
	app  identity.App
	raw  string
	csrf string
	// request is sent as the change request of a team member (D-144).
	request string
}

func (e *env) session(user uuid.UUID, app identity.App) *client {
	e.t.Helper()
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = e.sessions.Create(context.Background(), tx, user, app, "desktop")
		if err != nil {
			return err
		}
		raw, s, err = e.sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &client{user: user, app: app, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

func hostOf(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + testDomain
	}
	return "app." + testDomain
}

// send calls the API as c and checks the response against the contract.
func (e *env) send(c *client, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Host = hostOf(c.app)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+hostOf(c.app))
		req.Header.Set("X-Menuly-CSRF", c.csrf)
	}
	if c.request != "" {
		req.Header.Set("X-Menuly-Change-Request", c.request)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	return rec
}

func code(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

func expect(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, problem string) {
	t.Helper()
	if rec.Code != status || (problem != "" && code(rec) != problem) {
		t.Fatalf("%s: status %d code %q, want %d %q (body %s)", name, rec.Code, code(rec), status, problem, rec.Body.String())
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", rec.Body.String(), err)
	}
	return m
}

// events returns the payloads of the restaurant's audit events called name,
// oldest first.
func (e *env) events(name string, rest uuid.UUID) []map[string]any {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT payload FROM audit_logs WHERE event_name = $1 AND restaurant_id = $2 ORDER BY occurred_at, event_id`, name, rest)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var p map[string]any
		if err := rows.Scan(&p); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// Paths of the catalog endpoints in the restaurant and admin groups.
func appPath(rest uuid.UUID, tail string) string { return "/api/restaurants/" + rest.String() + tail }

func adminPath(rest uuid.UUID, tail string) string {
	return "/api/admin/restaurants/" + rest.String() + tail
}

// dinerRequest is a request of a diner's phone to the restaurant's host; key is
// the phone's key, empty for none.
func (e *env) dinerRequest(slug, key, method, path string, body any) *http.Request {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Host = slug + "." + testDomain
	req.RemoteAddr = "192.0.2.20:40000"
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+slug+"."+testDomain)
	}
	return req
}
