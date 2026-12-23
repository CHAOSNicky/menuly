package authz_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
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

// Test-only routes, one per access type, registered beside the real table so
// the suites run now and cover every later endpoint the same way.
const (
	probePublic       = "/api/auth/test-public"
	probePreMFA       = "/api/auth/test-premfa"
	probeSession      = "/api/auth/test-session"
	probeRestaurant   = "/api/restaurants/{rid}/test-probe"
	probeInternal     = "/api/admin/test-probe"
	probeInternalRest = "/api/admin/restaurants/{rid}/test-probe"
)

// env is a test database, the API handler with the real route table plus the
// probe routes, and fixture helpers.
type env struct {
	t        *testing.T
	d        *dbtest.DB
	keys     identity.Keys
	sessions *identity.Sessions
	logs     *syncBuffer
	routes   httpserver.Routes
	h        http.Handler
	roles    map[string]uuid.UUID
	n        int
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// principalJSON answers with the principal the middleware put in the context.
var principalJSON = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok {
		http.Error(w, "no principal", http.StatusInternalServerError)
		return
	}
	httpx.Logger(r).InfoContext(r.Context(), "probe")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(p)
})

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
	e := &env{t: t, d: d, logs: &syncBuffer{}, roles: map[string]uuid.UUID{},
		keys:     identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY"),
		sessions: &identity.Sessions{}}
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

	logger := logging.New(e.logs, "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config:   config.Config{Env: config.EnvTest, Domain: testDomain},
		Pools:    d.Pools,
		Keys:     e.keys,
		Sessions: e.sessions,
		Logger:   logger,
		// The suites send many /api/auth/* requests from one IP; the
		// per-IP limit has its own tests (identity).
		AuthBucket: identity.NewBucket(1e6, 1e6),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.routes = routes
	app, admin := e.routes.App, e.routes.Admin
	app.Handle(http.MethodPost, probePublic, authz.Rule{Access: authz.Public, Reason: "test probe"}, principalOrOK)
	app.Handle(http.MethodGet, probePreMFA, authz.Rule{Access: authz.PreMFA, Reason: "test probe"}, principalJSON)
	app.Handle(http.MethodGet, probeSession, authz.Rule{Access: authz.Session, Reason: "probe"}, principalJSON)
	app.Handle(http.MethodPost, probeSession, authz.Rule{Access: authz.Session, Reason: "probe"}, principalJSON)
	app.Handle(http.MethodGet, probeRestaurant, authz.Rule{Access: authz.Restaurant, Capability: authz.CatalogStructureManage}, principalJSON)
	app.Handle(http.MethodPost, probeRestaurant, authz.Rule{Access: authz.Restaurant, Capability: authz.CatalogPriceUpdate}, principalJSON)
	admin.Handle(http.MethodGet, probePreMFA, authz.Rule{Access: authz.PreMFA, Reason: "test probe"}, principalJSON)
	admin.Handle(http.MethodGet, probeSession, authz.Rule{Access: authz.Session, Reason: "probe"}, principalJSON)
	admin.Handle(http.MethodGet, probeInternal, authz.Rule{Access: authz.Internal, Capability: authz.AuditView}, principalJSON)
	admin.Handle(http.MethodPost, probeInternalRest, authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsPriceUpdate}, principalJSON)
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), e.routes)
	return e
}

var principalOrOK = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// user inserts an active user of the kind.
func (e *env) user(kind string) uuid.UUID {
	e.t.Helper()
	e.n++
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Test User', $3, 'active')`,
		id, fmt.Sprintf("user%d@example.test", e.n), kind)
	return id
}

func (e *env) member(user, rest uuid.UUID, role, status string) {
	e.t.Helper()
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), rest, user, e.roles[role], role == "owner", status)
}

func (e *env) internalRole(user uuid.UUID, role string) {
	e.t.Helper()
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, user, e.roles[role])
}

func (e *env) enrolFactor(user uuid.UUID) {
	e.t.Helper()
	e.exec(`INSERT INTO totp_factors (user_id, secret_encrypted, enrolled_at) VALUES ($1, '\x00', now())`, user)
}

type client struct {
	app  identity.App
	raw  string
	csrf string
}

// session creates a session through Sessions.Create and, for mfa, completes
// the second factor through a verified Rotate.
func (e *env) session(user uuid.UUID, app identity.App, mfa bool) client {
	e.t.Helper()
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = e.sessions.Create(context.Background(), tx, user, app, "desktop")
		if err != nil || !mfa {
			return err
		}
		raw, s, err = e.sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return client{app: app, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

func hostOf(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + testDomain
	}
	return "app." + testDomain
}

func unsafe(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

var paramPattern = regexp.MustCompile(`\{[^}]+\}`)

// fill puts rid into {rid} and the nil UUID into every other parameter.
func fill(pattern string, rid uuid.UUID) string {
	return paramPattern.ReplaceAllStringFunc(pattern, func(p string) string {
		if p == "{rid}" {
			return rid.String()
		}
		return uuid.Nil.String()
	})
}

// send calls path as the client: its cookie and, on unsafe methods, the exact
// Origin and the CSRF header. mod changes the request last.
func (e *env) send(cl client, method, path string, mod func(*http.Request)) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, strings.NewReader("{}"))
	req.Host = hostOf(cl.app)
	req.RemoteAddr = "127.0.0.1:40000"
	req.Header.Set("Content-Type", "application/json")
	if cl.raw != "" {
		req.Header.Set("Cookie", identity.CookieName(cl.app)+"="+cl.raw)
	}
	if unsafe(method) {
		req.Header.Set("Origin", "https://"+hostOf(cl.app))
		csrf := cl.csrf
		if cl.raw == "" {
			csrf = "1"
		}
		req.Header.Set("X-Menuly-CSRF", csrf)
	}
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func code(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

func want(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, problem string) {
	t.Helper()
	if rec.Code != status || (problem != "" && code(rec) != problem) {
		t.Errorf("%s: status %d code %q, want %d %q (body %s)", name, rec.Code, code(rec), status, problem, rec.Body.String())
	}
}

func TestUnsafeMethodNeedsOriginHeaderAndToken(t *testing.T) {
	e := newEnv(t)
	u := e.user("restaurant")
	cl := e.session(u, identity.AppRestaurant, false)
	anon := client{app: identity.AppRestaurant}
	for _, c := range []struct {
		name string
		cl   client
		path string
		mod  func(*http.Request)
	}{
		{"missing Origin", cl, probeSession, func(r *http.Request) { r.Header.Del("Origin") }},
		{"null Origin", cl, probeSession, func(r *http.Request) { r.Header.Set("Origin", "null") }},
		{"restaurant host Origin", cl, probeSession, func(r *http.Request) { r.Header.Set("Origin", "https://abc.menuly.co.in") }},
		{"http Origin", cl, probeSession, func(r *http.Request) { r.Header.Set("Origin", "http://app.menuly.co.in") }},
		{"admin Origin", cl, probeSession, func(r *http.Request) { r.Header.Set("Origin", "https://admin.menuly.co.in") }},
		{"Origin with a path", cl, probeSession, func(r *http.Request) { r.Header.Set("Origin", "https://app.menuly.co.in/") }},
		{"missing header", cl, probeSession, func(r *http.Request) { r.Header.Del("X-Menuly-CSRF") }},
		{"wrong token", cl, probeSession, func(r *http.Request) { r.Header.Set("X-Menuly-CSRF", "AAAA") }},
		{"pre-session token as session token", cl, probeSession, func(r *http.Request) { r.Header.Set("X-Menuly-CSRF", "1") }},
		{"another session's token", cl, probeSession, func(r *http.Request) {
			r.Header.Set("X-Menuly-CSRF", e.session(u, identity.AppRestaurant, false).csrf)
		}},
		{"public: missing Origin", anon, probePublic, func(r *http.Request) { r.Header.Del("Origin") }},
		{"public: restaurant host Origin", anon, probePublic, func(r *http.Request) { r.Header.Set("Origin", "https://abc.menuly.co.in") }},
		{"public: missing header", anon, probePublic, func(r *http.Request) { r.Header.Del("X-Menuly-CSRF") }},
		{"public: header not 1", anon, probePublic, func(r *http.Request) { r.Header.Set("X-Menuly-CSRF", "0") }},
	} {
		want(t, c.name, e.send(c.cl, http.MethodPost, c.path, c.mod), http.StatusForbidden, "csrf")
	}
	want(t, "session: all correct", e.send(cl, http.MethodPost, probeSession, nil), http.StatusOK, "")
	want(t, "public: all correct", e.send(anon, http.MethodPost, probePublic, nil), http.StatusNoContent, "")
	want(t, "GET needs none", e.send(cl, http.MethodGet, probeSession, func(r *http.Request) {
		r.Header.Del("Origin")
		r.Header.Del("X-Menuly-CSRF")
	}), http.StatusOK, "")
}

func TestSessionRequired(t *testing.T) {
	e := newEnv(t)
	u := e.user("restaurant")
	cl := e.session(u, identity.AppRestaurant, false)
	want(t, "no cookie", e.send(client{app: identity.AppRestaurant}, http.MethodGet, probeSession, nil), http.StatusUnauthorized, "unauthenticated")
	want(t, "unknown token", e.send(client{app: identity.AppRestaurant, raw: "bogus"}, http.MethodGet, probeSession, nil), http.StatusUnauthorized, "unauthenticated")
	// A restaurant session's token under the admin cookie, on admin.
	want(t, "other app's session", e.send(client{app: identity.AppAdmin, raw: cl.raw}, http.MethodGet, probeSession, nil), http.StatusUnauthorized, "unauthenticated")
	want(t, "valid", e.send(cl, http.MethodGet, probeSession, nil), http.StatusOK, "")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, u)
	want(t, "disabled user", e.send(cl, http.MethodGet, probeSession, nil), http.StatusUnauthorized, "unauthenticated")
	// An internal user's session in the restaurant app is refused.
	i := e.user("internal")
	want(t, "internal user on app", e.send(e.session(i, identity.AppRestaurant, true), http.MethodGet, probeSession, nil), http.StatusUnauthorized, "unauthenticated")
}

func TestDuplicateCookieIsLogged(t *testing.T) {
	e := newEnv(t)
	cl := e.session(e.user("restaurant"), identity.AppRestaurant, false)
	tossed := "CHANGE_ME_TOSSED_VALUE"
	rec := e.send(cl, http.MethodGet, probeSession, func(r *http.Request) {
		r.Header.Add("Cookie", identity.CookieName(identity.AppRestaurant)+"="+tossed)
	})
	want(t, "duplicate", rec, http.StatusUnauthorized, "unauthenticated")
	logs := e.logs.String()
	found := false
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == "duplicate session cookie" {
			found = true
			if m["request_id"] == nil {
				t.Errorf("line not from the request logger: %s", line)
			}
		}
	}
	if !found {
		t.Fatalf("no duplicate cookie line in %s", logs)
	}
	if strings.Contains(logs, cl.raw) || strings.Contains(logs, tossed) {
		t.Fatalf("a cookie value was logged: %s", logs)
	}
}

func TestRestaurantAccess(t *testing.T) {
	e := newEnv(t)
	restC := uuid.MustParse("00000000-0000-7000-8000-0000000000c1")
	restD := uuid.MustParse("00000000-0000-7000-8000-0000000000d1")
	e.exec(`INSERT INTO restaurants (id, slug, display_name, dashboard_access, dashboard_access_reason) VALUES
		($1, 'charlie', 'Test charlie', 'none', 'trial_ended'), ($2, 'delta', 'Test delta', 'read_only', 'paid_lapse')`, restC, restD)
	owner := e.user("restaurant")
	e.member(owner, restA, "owner", "active")
	e.member(owner, restC, "owner", "active")
	e.member(owner, restD, "owner", "active")
	staff := e.user("restaurant")
	e.member(staff, restA, "staff", "active")
	removed := e.user("restaurant")
	e.member(removed, restA, "manager", "removed")
	invited := e.user("restaurant")
	e.member(invited, restA, "manager", "invited")
	nobody := e.user("restaurant")

	get := func(u uuid.UUID, rid string) *httptest.ResponseRecorder {
		return e.send(e.session(u, identity.AppRestaurant, false), http.MethodGet, strings.Replace(probeRestaurant, "{rid}", rid, 1), nil)
	}
	want(t, "no membership", get(nobody, restA.String()), http.StatusNotFound, "not_found")
	want(t, "another restaurant's ID", get(owner, restB.String()), http.StatusNotFound, "not_found")
	want(t, "unknown restaurant", get(owner, uuid.New().String()), http.StatusNotFound, "not_found")
	want(t, "not a UUID", get(owner, "alpha"), http.StatusNotFound, "not_found")
	want(t, "removed membership", get(removed, restA.String()), http.StatusNotFound, "not_found")
	want(t, "invited membership", get(invited, restA.String()), http.StatusNotFound, "not_found")
	want(t, "closed dashboard access", get(owner, restC.String()), http.StatusForbidden, "restaurant_access_closed")
	want(t, "member without the capability", get(staff, restA.String()), http.StatusForbidden, "forbidden_capability")
	want(t, "read-only access passes the middleware", get(owner, restD.String()), http.StatusOK, "")
	post := func(u uuid.UUID, rid string) *httptest.ResponseRecorder {
		return e.send(e.session(u, identity.AppRestaurant, false), http.MethodPost, strings.Replace(probeRestaurant, "{rid}", rid, 1), nil)
	}
	// A read-only restaurant refuses every unsafe method (D-04), after the
	// 404 check and before the capability check.
	want(t, "unsafe method on a read-only restaurant", post(owner, restD.String()), http.StatusForbidden, "restaurant_read_only")
	want(t, "unsafe method on a full restaurant", post(owner, restA.String()), http.StatusOK, "")
	want(t, "unsafe method on a closed restaurant", post(owner, restC.String()), http.StatusForbidden, "restaurant_access_closed")
	want(t, "unsafe method without membership", post(nobody, restD.String()), http.StatusNotFound, "not_found")

	rec := get(owner, restA.String())
	want(t, "owner", rec, http.StatusOK, "")
	var p authz.Principal
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.UserID != owner || p.RestaurantID != restA || p.Kind != "restaurant" || p.App != identity.AppRestaurant ||
		!slices.Equal(p.RoleKeys, []string{"owner"}) || !p.Has(authz.CatalogStructureManage) || p.SessionID == uuid.Nil {
		t.Errorf("principal = %+v", p)
	}
}

func TestInternalRestaurantAccess(t *testing.T) {
	e := newEnv(t)
	support := e.user("internal")
	e.internalRole(support, "support")
	photographer := e.user("internal")
	e.internalRole(photographer, "photographer")
	path := strings.Replace(probeInternalRest, "{rid}", restA.String(), 1)
	post := func(u uuid.UUID) *httptest.ResponseRecorder {
		return e.send(e.session(u, identity.AppAdmin, true), http.MethodPost, path, nil)
	}
	want(t, "all_restaurants", post(support), http.StatusOK, "")
	want(t, "photographer", post(photographer), http.StatusNotFound, "not_found")
	want(t, "unknown restaurant", e.send(e.session(support, identity.AppAdmin, true), http.MethodPost,
		strings.Replace(probeInternalRest, "{rid}", uuid.New().String(), 1), nil), http.StatusNotFound, "not_found")

	e.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	want(t, "assigned_restaurants without an assignment", post(support), http.StatusNotFound, "not_found")
	e.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, support, restA)
	want(t, "assigned_restaurants with an assignment", post(support), http.StatusOK, "")
	e.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, photographer, restA)
	want(t, "photographer with an assignment", post(photographer), http.StatusNotFound, "not_found")

	// A restaurant membership never opens an internal route.
	e.exec(`UPDATE platform_settings SET internal_access_mode = 'all_restaurants'`)
	e.member(photographer, restA, "owner", "active")
	want(t, "photographer with a membership", post(photographer), http.StatusNotFound, "not_found")
}

func TestInternalCapability(t *testing.T) {
	e := newEnv(t)
	support := e.user("internal")
	e.internalRole(support, "support")
	photographer := e.user("internal")
	e.internalRole(photographer, "photographer")
	none := e.user("internal")
	want(t, "holder", e.send(e.session(support, identity.AppAdmin, true), http.MethodGet, probeInternal, nil), http.StatusOK, "")
	want(t, "lacks", e.send(e.session(photographer, identity.AppAdmin, true), http.MethodGet, probeInternal, nil), http.StatusForbidden, "forbidden_capability")
	want(t, "no role", e.send(e.session(none, identity.AppAdmin, true), http.MethodGet, probeInternal, nil), http.StatusForbidden, "forbidden_capability")
	// A capability stored in the database that this release does not know
	// grants nothing; neither does a known one held only by a restaurant role.
	e.exec(`DELETE FROM role_capabilities WHERE role_id = $1 AND capability = 'audit.view'`, e.roles["support"])
	e.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, 'audit.view.everything')`, e.roles["support"])
	want(t, "unknown stored capability", e.send(e.session(support, identity.AppAdmin, true), http.MethodGet, probeInternal, nil), http.StatusForbidden, "forbidden_capability")
}

// The middleware part of the TOTP rule: a session waiting for its second
// factor reaches PreMFA routes only.
func TestPreMFASessionReachesOnlyTOTPEndpoints(t *testing.T) {
	e := newEnv(t)
	internal := e.user("internal")
	e.internalRole(internal, "platform_owner")
	enrolled := e.user("restaurant")
	e.member(enrolled, restA, "owner", "active")
	e.enrolFactor(enrolled)
	plain := e.user("restaurant")
	e.member(plain, restA, "manager", "active")

	for _, c := range []struct {
		name   string
		user   uuid.UUID
		app    identity.App
		routes *authz.Routes
	}{
		{"internal user", internal, identity.AppAdmin, e.routes.Admin},
		{"restaurant user with a factor", enrolled, identity.AppRestaurant, e.routes.App},
	} {
		n := 0
		for key, rule := range c.routes.Rules() {
			method, pattern, _ := strings.Cut(key, " ")
			// A fresh session per route: logout ends the one it is given.
			rec := e.send(e.session(c.user, c.app, false), method, fill(pattern, restA), nil)
			switch rule.Access {
			case authz.PreMFA:
				if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
					t.Errorf("%s: %s refused: %d %s", c.name, key, rec.Code, code(rec))
				}
			case authz.Public, authz.Loopback:
			default:
				n++
				want(t, c.name+": "+key, rec, http.StatusUnauthorized, "mfa_required")
			}
		}
		if n == 0 {
			t.Errorf("%s: no protected route checked", c.name)
		}
	}
	// Once verified, the same users pass; a restaurant user without a factor
	// needs no second factor.
	want(t, "internal verified", e.send(e.session(internal, identity.AppAdmin, true), http.MethodGet, probeSession, nil), http.StatusOK, "")
	want(t, "restaurant verified", e.send(e.session(enrolled, identity.AppRestaurant, true), http.MethodGet, probeSession, nil), http.StatusOK, "")
	want(t, "restaurant without a factor", e.send(e.session(plain, identity.AppRestaurant, false), http.MethodGet,
		fill(probeRestaurant, restA), nil), http.StatusOK, "")
}

// roleClient returns a session for a fixture user holding the system role:
// a restaurant role as an active member of restaurant A, an internal role with
// a completed second factor.
func (e *env) roleClient(r authz.SystemRole) client {
	e.t.Helper()
	if r.Scope == authz.ScopeRestaurant {
		u := e.user("restaurant")
		e.member(u, restA, r.Key, "active")
		return e.session(u, identity.AppRestaurant, false)
	}
	u := e.user("internal")
	e.internalRole(u, r.Key)
	return e.session(u, identity.AppAdmin, true)
}

// TestPermissionSuite: for every capability rule of the route table and every
// system role of the matching scope, the answer is a forbidden_capability
// problem exactly when the role lacks the capability. Routes on a restaurant
// that an internal role cannot reach at all (no restaurants.access_all) answer
// 404 first.
func TestPermissionSuite(t *testing.T) {
	e := newEnv(t)
	clients := map[string]client{}
	for _, r := range authz.SystemRoles {
		clients[r.Key] = e.roleClient(r)
	}
	checked := map[authz.Access]int{}
	for _, table := range []*authz.Routes{e.routes.App, e.routes.Admin} {
		for key, rule := range table.Rules() {
			scope := authz.ScopeInternal
			switch rule.Access {
			case authz.Restaurant:
				scope = authz.ScopeRestaurant
			case authz.Internal, authz.InternalRestaurant:
			default:
				continue
			}
			method, pattern, _ := strings.Cut(key, " ")
			for _, r := range authz.SystemRoles {
				if r.Scope != scope {
					continue
				}
				checked[rule.Access]++
				rec := e.send(clients[r.Key], method, fill(pattern, restA), nil)
				holds := slices.Contains(r.Capabilities, rule.Capability)
				reaches := rule.Access != authz.InternalRestaurant || slices.Contains(r.Capabilities, authz.RestaurantsAccessAll)
				name := fmt.Sprintf("%s as %s", key, r.Key)
				switch {
				case !reaches:
					want(t, name, rec, http.StatusNotFound, "not_found")
				case !holds:
					want(t, name, rec, http.StatusForbidden, "forbidden_capability")
				default:
					c := code(rec)
					if c == "forbidden_capability" || rec.Code == http.StatusUnauthorized || c == "csrf" || c == "mfa_required" ||
						rec.Code >= http.StatusInternalServerError ||
						(rec.Code == http.StatusNotFound && strings.Contains(pattern, "/test-probe")) {
						t.Errorf("%s: refused with %d %q although the role holds %s", name, rec.Code, c, rule.Capability)
					}
				}
			}
		}
	}
	for _, a := range []authz.Access{authz.Restaurant, authz.Internal, authz.InternalRestaurant} {
		if checked[a] == 0 {
			t.Errorf("no %v rule checked", a)
		}
	}
}

// snapshot is every row that belongs to restaurant B, as text. A new table
// with a restaurant_id belongs here, so the isolation suite sees a change to it.
func (e *env) snapshot() string {
	e.t.Helper()
	var s string
	err := e.d.Admin.QueryRow(context.Background(), `SELECT concat_ws('|',
		(SELECT row_to_json(r)::text FROM restaurants r WHERE id = $1),
		(SELECT coalesce(json_agg(m ORDER BY id), '[]')::text FROM restaurant_memberships m WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(a ORDER BY id), '[]')::text FROM audit_logs a WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(t ORDER BY id), '[]')::text FROM auth_tokens t
		   WHERE t.membership_ids && (SELECT coalesce(array_agg(id), '{}') FROM restaurant_memberships WHERE restaurant_id = $1)),
		(SELECT coalesce(json_agg(u ORDER BY id), '[]')::text FROM users u
		   WHERE u.id IN (SELECT user_id FROM restaurant_memberships WHERE restaurant_id = $1)),
		(SELECT coalesce(json_agg(h), '[]')::text FROM restaurant_slug_history h WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(i ORDER BY user_id), '[]')::text FROM internal_restaurant_assignments i WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(m ORDER BY id), '[]')::text FROM menus m WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(c ORDER BY id), '[]')::text FROM menu_categories c WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(i ORDER BY id), '[]')::text FROM menu_items i WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(p ORDER BY id), '[]')::text FROM menu_item_price_entries p WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(r ORDER BY id), '[]')::text FROM menu_item_revisions r WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(o ORDER BY revision_id, price_entry_id), '[]')::text FROM menu_item_revision_offers o WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(q ORDER BY id), '[]')::text FROM review_requests q WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(g ORDER BY id), '[]')::text FROM review_targets g WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(p ORDER BY id), '[]')::text FROM approvals p WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(l ORDER BY locale), '[]')::text FROM restaurant_language_approvers l WHERE restaurant_id = $1),
		(SELECT coalesce(json_agg(t ORDER BY id), '[]')::text FROM translations t WHERE restaurant_id = $1))`, restB).Scan(&s)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

// TestIsolationSuite: for every rule on a restaurant, a user with full access
// to restaurant A only, calling with restaurant B's ID, gets 404, and no row of
// B changes.
func TestIsolationSuite(t *testing.T) {
	e := newEnv(t)
	owner := e.user("restaurant")
	e.member(owner, restA, "owner", "active")
	other := e.user("restaurant")
	e.member(other, restB, "owner", "active")
	admin := e.user("internal")
	e.internalRole(admin, "platform_owner")
	e.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	e.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, admin, restA)
	clients := map[authz.Access]client{
		authz.Restaurant:         e.session(owner, identity.AppRestaurant, false),
		authz.InternalRestaurant: e.session(admin, identity.AppAdmin, true),
	}
	before := e.snapshot()
	checked := map[authz.Access]int{}
	for _, table := range []*authz.Routes{e.routes.App, e.routes.Admin} {
		for key, rule := range table.Rules() {
			cl, ok := clients[rule.Access]
			if !ok {
				continue
			}
			method, pattern, _ := strings.Cut(key, " ")
			checked[rule.Access]++
			// The same user reaches restaurant A, so the 404 is the isolation.
			if rec := e.send(cl, method, fill(pattern, restA), nil); rec.Code == http.StatusNotFound && code(rec) == "not_found" && strings.Contains(pattern, "test-probe") {
				t.Errorf("%s: restaurant A not reached", key)
			}
			want(t, key, e.send(cl, method, fill(pattern, restB), nil), http.StatusNotFound, "not_found")
		}
	}
	if after := e.snapshot(); after != before {
		t.Errorf("restaurant B changed:\nbefore %s\nafter  %s", before, after)
	}
	for _, a := range []authz.Access{authz.Restaurant, authz.InternalRestaurant} {
		if checked[a] == 0 {
			t.Errorf("no %v rule checked", a)
		}
	}
}

// The principal carries the user and restaurant into the log context.
func TestPrincipalInLogContext(t *testing.T) {
	e := newEnv(t)
	owner := e.user("restaurant")
	e.member(owner, restA, "manager", "active")
	rec := e.send(e.session(owner, identity.AppRestaurant, false), http.MethodPost, fill(probeRestaurant, restA), nil)
	want(t, "manager", rec, http.StatusOK, "")
	found := false
	for _, line := range strings.Split(strings.TrimSpace(e.logs.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == "probe" && m["user_id"] == owner.String() && m["restaurant_id"] == restA.String() {
			found = true
		}
	}
	if !found {
		t.Errorf("no handler log line with user_id and restaurant_id: %s", e.logs.String())
	}
}

// The audit actor in the context carries the session's device class, kind,
// user and role (doc 09: device_class on every user-caused event).
func TestActorCarriesSessionDeviceClass(t *testing.T) {
	e := newEnv(t)
	const pattern = "/api/restaurants/{rid}/test-actor"
	e.routes.App.Handle(http.MethodGet, pattern, authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView},
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a, _ := audit.ActorFrom(r.Context())
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(a)
		}))
	logger := logging.New(e.logs, "test", "v1")
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), e.routes)
	u := e.user("restaurant")
	e.member(u, restA, "staff", "active")
	var raw string
	if err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, _, err = e.sessions.Create(context.Background(), tx, u, identity.AppRestaurant, "mobile")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	rec := e.send(client{app: identity.AppRestaurant, raw: raw}, http.MethodGet, fill(pattern, restA), nil)
	want(t, "actor", rec, http.StatusOK, "")
	var a audit.Actor
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if a.DeviceClass != "mobile" || a.Kind != "restaurant" || a.UserID != u || a.Role != "staff" {
		t.Errorf("actor = %+v", a)
	}
}

// accessEvents counts internal.restaurant_accessed events of a restaurant.
func (e *env) accessEvents(rid uuid.UUID) int {
	e.t.Helper()
	var n int
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_logs WHERE event_name = 'internal.restaurant_accessed' AND restaurant_id = $1`, rid).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// An internal user's first access to a restaurant in a session records one
// event, in the restaurant's audit log; later requests of the session, a
// repeat after a refusal, and restaurant users record none.
func TestInternalAccessRecordedOncePerSession(t *testing.T) {
	e := newEnv(t)
	support := e.user("internal")
	e.internalRole(support, "support")
	photographer := e.user("internal")
	e.internalRole(photographer, "photographer")
	member := e.user("restaurant")
	e.member(member, restA, "owner", "active")
	post := func(cl client, rid uuid.UUID) *httptest.ResponseRecorder {
		return e.send(cl, http.MethodPost, strings.Replace(probeInternalRest, "{rid}", rid.String(), 1), nil)
	}

	s1 := e.session(support, identity.AppAdmin, true)
	for range 3 {
		want(t, "first session", post(s1, restA), http.StatusOK, "")
	}
	if got := e.accessEvents(restA); got != 1 {
		t.Errorf("one session, three requests: %d events, want 1", got)
	}
	want(t, "other restaurant", post(s1, restB), http.StatusOK, "")
	if e.accessEvents(restA) != 1 || e.accessEvents(restB) != 1 {
		t.Errorf("per restaurant: A %d, B %d, want 1 and 1", e.accessEvents(restA), e.accessEvents(restB))
	}
	want(t, "second session", post(e.session(support, identity.AppAdmin, true), restA), http.StatusOK, "")
	if got := e.accessEvents(restA); got != 2 {
		t.Errorf("two sessions: %d events, want 2", got)
	}

	// No access, no event: an unknown restaurant, a user without access_all.
	want(t, "unknown restaurant", post(s1, uuid.New()), http.StatusNotFound, "not_found")
	want(t, "photographer", post(e.session(photographer, identity.AppAdmin, true), restA), http.StatusNotFound, "not_found")
	// A restaurant user's own dashboard records nothing.
	want(t, "member", e.send(e.session(member, identity.AppRestaurant, false), http.MethodGet, fill(probeRestaurant, restA), nil), http.StatusOK, "")
	var total int
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE event_name = 'internal.restaurant_accessed'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Errorf("%d events in all, want 3", total)
	}

	var actorKind, role, source string
	var actor, target uuid.UUID
	var payload string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT actor_kind, actor_role, source_app, actor_user_id, target_id, payload::text
		FROM audit_logs WHERE event_name = 'internal.restaurant_accessed' AND restaurant_id = $1 ORDER BY occurred_at LIMIT 1`, restB).
		Scan(&actorKind, &role, &source, &actor, &target, &payload); err != nil {
		t.Fatal(err)
	}
	if actorKind != "internal" || role != "support" || source != "admin" || actor != support || target != restB || payload != "{}" {
		t.Errorf("event actor %s/%s source %s user %s target %s payload %s", actorKind, role, source, actor, target, payload)
	}
}

// A capability refusal records nothing: the user reached no data.
func TestInternalAccessNotRecordedWhenCapabilityRefused(t *testing.T) {
	e := newEnv(t)
	support := e.user("internal")
	e.internalRole(support, "support")
	e.exec(`DELETE FROM role_capabilities WHERE role_id = $1 AND capability = $2`, e.roles["support"], string(authz.RestaurantsPriceUpdate))
	rec := e.send(e.session(support, identity.AppAdmin, true), http.MethodPost, strings.Replace(probeInternalRest, "{rid}", restA.String(), 1), nil)
	want(t, "no capability", rec, http.StatusForbidden, "forbidden_capability")
	if got := e.accessEvents(restA); got != 0 {
		t.Errorf("%d events, want 0", got)
	}
}

// The event is part of the access: when it cannot be written the request
// fails and a later request records it. It is never lost silently.
func TestInternalAccessEventFailureBlocksTheRequest(t *testing.T) {
	e := newEnv(t)
	support := e.user("internal")
	e.internalRole(support, "support")
	e.exec(`CREATE FUNCTION fail_access_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'blocked'; END $$`)
	e.exec(`CREATE TRIGGER fail_access_event BEFORE INSERT ON audit_logs FOR EACH ROW
		WHEN (NEW.event_name = 'internal.restaurant_accessed') EXECUTE FUNCTION fail_access_event()`)
	cl := e.session(support, identity.AppAdmin, true)
	path := strings.Replace(probeInternalRest, "{rid}", restA.String(), 1)
	want(t, "event cannot be written", e.send(cl, http.MethodPost, path, nil), http.StatusInternalServerError, "")
	if got := e.accessEvents(restA); got != 0 {
		t.Fatalf("%d events, want 0", got)
	}
	e.exec(`DROP TRIGGER fail_access_event ON audit_logs`)
	want(t, "after the fault", e.send(cl, http.MethodPost, path, nil), http.StatusOK, "")
	want(t, "again", e.send(cl, http.MethodPost, path, nil), http.StatusOK, "")
	if got := e.accessEvents(restA); got != 1 {
		t.Errorf("%d events, want 1", got)
	}
}

// Many first requests of one session at once record one event.
func TestInternalAccessConcurrentFirstRequestsRecordOnce(t *testing.T) {
	e := newEnv(t)
	support := e.user("internal")
	e.internalRole(support, "support")
	cl := e.session(support, identity.AppAdmin, true)
	path := strings.Replace(probeInternalRest, "{rid}", restA.String(), 1)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := e.send(cl, http.MethodPost, path, nil); rec.Code != http.StatusOK {
				t.Errorf("status %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	if got := e.accessEvents(restA); got != 1 {
		t.Errorf("%d events, want 1", got)
	}
}

// The capabilities of the approval flow that ended with D-116 and D-143 are
// gone: after the roles are synced no role stores one of them.
func TestNoRetiredCapabilityIsStored(t *testing.T) {
	e := newEnv(t)
	retired := []string{"restaurants.content.approve", "restaurants.translation.approve", "restaurants.branding.approve",
		"restaurants.photos.approve", "restaurants.own_edit.approve", "content.external_approval.record",
		"translation.approve_menuly", "photos.source.view"}
	var got []string
	err := e.d.Admin.QueryRow(context.Background(), `SELECT coalesce(array_agg(DISTINCT capability ORDER BY capability), '{}')
FROM role_capabilities WHERE capability = ANY($1)`, retired).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("retired capabilities still stored: %v", got)
	}
}
