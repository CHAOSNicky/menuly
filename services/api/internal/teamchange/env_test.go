package teamchange_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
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
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const domain = "menuly.co.in"

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

// env is a test database with two restaurants in onboarding and the real route
// table.
type env struct {
	t        *testing.T
	d        *dbtest.DB
	keys     identity.Keys
	sessions *identity.Sessions
	h        http.Handler
	n        int
}

func newEnv(t *testing.T) *env { return newEnvWith(t, nil) }

// newEnvWith is newEnv with object storage, for the screenshot links.
func newEnvWith(t *testing.T, storage media.Storage) *env {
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
	e := &env{t: t, d: d, sessions: &identity.Sessions{},
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha'), ($2, 'bravo', 'Test bravo')`, restA, restB)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: domain}, Pools: d.Pools, Keys: e.keys, Sessions: e.sessions,
		Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6), Storage: storage,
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

// internal adds an internal user holding role.
func (e *env) internal(role string) uuid.UUID {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) SELECT $1, id FROM roles WHERE key = $2`, u, role)
	return u
}

type client struct{ raw, csrf string }

// login opens an admin session with a completed second factor.
func (e *env) login(user uuid.UUID) *client {
	e.t.Helper()
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = e.sessions.Create(context.Background(), tx, user, identity.AppAdmin, "desktop")
		if err != nil {
			return err
		}
		raw, s, err = e.sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &client{raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

// send calls the admin API as c and checks the response against the contract.
func (e *env) send(c *client, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Host = "admin." + domain
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(identity.AppAdmin)+"="+c.raw)
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://admin."+domain)
		req.Header.Set("X-Menuly-CSRF", c.csrf)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	return rec
}

// in runs fn as the API does: app_tenant, scoped to the restaurant.
func (e *env) in(rid, user uuid.UUID, fn func(tx pgx.Tx) error) error {
	e.t.Helper()
	return db.InRestaurantTx(context.Background(), e.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: user}, fn)
}

// endOnboarding marks the restaurant's menu as approved.
func (e *env) endOnboarding(rid uuid.UUID) {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`, rid, e.user("restaurant"))
}

// openApproval puts an onboarding approval of the restaurant in the given state.
func (e *env) openApproval(rid uuid.UUID, state string) {
	e.t.Helper()
	e.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, kind) VALUES ($1, $2, 'Menu', $3, $4, 'onboarding')`,
		uuid.New(), rid, state, e.internal("menuly_admin"))
}

// recorded adds a change request of user, recorded at the given time.
func (e *env) recorded(rid, user uuid.UUID, at time.Time) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
VALUES ($1, $2, 'The Owner', 'phone', $3, 'Asked on the phone', $4, $3)`, id, rid, at, user)
	return id
}
