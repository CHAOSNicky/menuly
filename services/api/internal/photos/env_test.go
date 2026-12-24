package photos_test

// A test database with two restaurants in onboarding and the real route table,
// as the catalog tests build it. They run against MENULY_TEST_DATABASE_URL and
// are skipped without it.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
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
	n        int
	logs     *lockedBuffer
	// ahead moves the clock of the sessions and the photo links.
	ahead time.Duration
}

func (e *env) now() time.Time { return time.Now().Add(e.ahead) }

// lockedBuffer collects the API's log lines.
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

func newEnv(t *testing.T) *env { return newEnvWith(t, func(*env) media.Storage { return nil }) }

// newEnvWith is newEnv with object storage, for the picture links.
func newEnvWith(t *testing.T, storage func(*env) media.Storage) *env {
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
	e := &env{t: t, d: d, logs: &lockedBuffer{},
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	e.sessions = &identity.Sessions{Now: e.now}
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha'), ($2, 'bravo', 'Test bravo')`, restA, restB)
	logger := logging.New(e.logs, "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: testDomain}, Pools: d.Pools, Keys: e.keys, Sessions: e.sessions,
		Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6), Storage: storage(e), Now: e.now,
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

func (e *env) count(sql string, args ...any) (n int) {
	e.t.Helper()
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

type client struct {
	user      uuid.UUID
	app       identity.App
	raw, csrf string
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

// member adds a restaurant user of rest holding role.
func (e *env) member(rest uuid.UUID, role string) *client {
	e.t.Helper()
	u := e.user("restaurant")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status)
		SELECT $1, $2, $3, id, key = 'owner', 'active' FROM roles WHERE key = $4`, uuid.New(), rest, u, role)
	return e.session(u, identity.AppRestaurant)
}

// memberWith adds a restaurant user whose only role holds exactly the
// capabilities.
func (e *env) memberWith(rest uuid.UUID, caps ...string) *client {
	e.t.Helper()
	e.n++
	role := uuid.New()
	e.exec(`INSERT INTO roles (id, key, scope, is_system, name) VALUES ($1, $2, 'restaurant', false, 'Test role')`,
		role, fmt.Sprintf("test_role_%d", e.n))
	for _, c := range caps {
		e.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, $2)`, role, c)
	}
	u := e.user("restaurant")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, false, 'active')`,
		uuid.New(), rest, u, role)
	return e.session(u, identity.AppRestaurant)
}

// team adds a member of the Menuly team holding role.
func (e *env) team(role string) *client {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) SELECT $1, id FROM roles WHERE key = $2`, u, role)
	return e.session(u, identity.AppAdmin)
}

// teamWithout adds a member of the Menuly team whose own role holds what role
// holds, without the capability.
func (e *env) teamWithout(role, capability string) *client {
	e.t.Helper()
	e.n++
	custom := uuid.New()
	e.exec(`INSERT INTO roles (id, key, scope, is_system, name) VALUES ($1, $2, 'internal', false, 'Test role')`,
		custom, fmt.Sprintf("test_role_%d", e.n))
	e.exec(`INSERT INTO role_capabilities (role_id, capability) SELECT $1, rc.capability FROM role_capabilities rc
		JOIN roles r ON r.id = rc.role_id WHERE r.key = $2 AND rc.capability <> $3`, custom, role, capability)
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, custom)
	return e.session(u, identity.AppAdmin)
}

func hostOf(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + testDomain
	}
	return "app." + testDomain
}

// call sends a request as c (nil: signed out, on the app host) without the
// contract check.
func (e *env) call(c *client, method, path string, body any) (*http.Request, *httptest.ResponseRecorder) {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	if c == nil {
		req.Host = "app." + testDomain
	} else {
		req.Host = hostOf(c.app)
		req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
		if c.request != "" {
			req.Header.Set("X-Menuly-Change-Request", c.request)
		}
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+req.Host)
		if c != nil {
			req.Header.Set("X-Menuly-CSRF", c.csrf)
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return req, rec
}

// send calls the API as c and checks the response against the contract.
func (e *env) send(c *client, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	req, rec := e.call(c, method, path, body)
	openapitest.Check(e.t, req, rec)
	return rec
}

// problem is the answer to a refused request.
type problem struct {
	Code   string            `json:"code"`
	Errors map[string]string `json:"errors"`
}

func problemOf(rec *httptest.ResponseRecorder) problem {
	var p problem
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p
}

func expect(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || (code != "" && problemOf(rec).Code != code) {
		t.Fatalf("%s: status %d, want %d %q (body %s)", name, rec.Code, status, code, rec.Body.String())
	}
}

// expectFields checks a refusal that names exactly the fields.
func expectFields(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, code string, fields map[string]string) {
	t.Helper()
	got := problemOf(rec)
	if rec.Code != status || got.Code != code || fmt.Sprint(got.Errors) != fmt.Sprint(fields) {
		t.Errorf("%s: %d %s, want %d %q naming %v", name, rec.Code, rec.Body.String(), status, code, fields)
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(io.LimitReader(bytes.NewReader(rec.Body.Bytes()), 1<<20)).Decode(&m); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", rec.Body.String(), err)
	}
	return m
}
