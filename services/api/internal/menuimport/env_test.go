package menuimport_test

// A test database and a test bucket behind the real route table, as the media
// tests build it (internal/media/env_test.go). Skipped without
// MENULY_TEST_DATABASE_URL and MENULY_TEST_S3_ENDPOINT.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/media"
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
	now      func() time.Time // the API's clock; nil: time.Now
}

// newEnv adds two restaurants to a migrated database and serves the API with
// the storage.
func newEnv(t *testing.T, d *dbtest.DB, storage media.Storage) *env {
	t.Helper()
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
	e := &env{t: t, d: d, roles: map[string]uuid.UUID{}, sessions: &identity.Sessions{},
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
	logger := logging.New(io.Discard, "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: testDomain}, Pools: d.Pools, Keys: e.keys, Sessions: e.sessions,
		Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6), Storage: storage,
		Now: func() time.Time {
			if e.now != nil {
				return e.now()
			}
			return time.Now()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
	return e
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

type client struct {
	user uuid.UUID
	app  identity.App
	raw  string
	csrf string
	// request is the restaurant's recorded request that the calls name.
	request string
}

// user adds an active user of kind.
func (e *env) user(kind string) uuid.UUID {
	e.t.Helper()
	e.n++
	u := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Test User', $3, 'active')`,
		u, fmt.Sprintf("user%d@example.test", e.n), kind)
	return u
}

// internalUser adds an internal user holding role, with a complete session.
func (e *env) internalUser(role string) *client {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles[role])
	return e.session(u, identity.AppAdmin)
}

// restaurantUser adds a restaurant user holding role at rest, with a session.
func (e *env) restaurantUser(rest uuid.UUID, role string) *client {
	e.t.Helper()
	u := e.user("restaurant")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, 'active')`,
		uuid.New(), rest, u, e.roles[role], role == "owner")
	return e.session(u, identity.AppRestaurant)
}

func (e *env) session(u uuid.UUID, app identity.App) *client {
	e.t.Helper()
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = e.sessions.Create(context.Background(), tx, u, app, "desktop")
		if err != nil {
			return err
		}
		raw, s, err = e.sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &client{user: u, app: app, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

// send calls the API of c's dashboard as c and checks the response against the contract.
func (e *env) send(c *client, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	req, rec := e.call(c, method, path, body)
	openapitest.Check(e.t, req, rec)
	return rec
}

// do is send without the contract check.
func (e *env) do(c *client, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	_, rec := e.call(c, method, path, body)
	return rec
}

func (e *env) call(c *client, method, path string, body any) (*http.Request, *httptest.ResponseRecorder) {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	host := "app." + testDomain
	if c.app == identity.AppAdmin {
		host = "admin." + testDomain
	}
	req.Host = host
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+host)
		req.Header.Set("X-Menuly-CSRF", c.csrf)
		if c.request != "" {
			req.Header.Set("X-Menuly-Change-Request", c.request)
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return req, rec
}

func expect(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, problem string) {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != status || (problem != "" && p.Code != problem) {
		t.Fatalf("%s: status %d code %q, want %d %q (body %s)", name, rec.Code, p.Code, status, problem, rec.Body.String())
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

// clock sets the API's clock.
func (e *env) clock(now func() time.Time) { e.now = now }

func unmarshal(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
}
