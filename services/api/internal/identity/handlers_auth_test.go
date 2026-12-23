package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const authDomain = "menuly.co.in"

// testPassword is a placeholder password of the fixture users.
const testPassword = "CHANGE_ME_test_password"

var (
	authRestA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	authRestB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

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

// authEnv is a test database and the API handler with the real route table.
type authEnv struct {
	t        *testing.T
	d        *dbtest.DB
	keys     identity.Keys
	sessions *identity.Sessions
	offset   time.Duration // added to the wall clock of the handlers
	logs     *lockedBuffer
	h        http.Handler
	roles    map[string]uuid.UUID
	hash     string
	routes   httpserver.Routes
}

// routesOf is the access rule table of an app's group.
func (e *authEnv) routesOf(app identity.App) map[string]authz.Rule {
	if app == identity.AppAdmin {
		return e.routes.Admin.Rules()
	}
	return e.routes.App.Rules()
}

func newAuthEnv(t *testing.T) *authEnv {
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
	hash, err := identity.HashPassword(context.Background(), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	e := &authEnv{t: t, d: d, logs: &lockedBuffer{}, roles: map[string]uuid.UUID{}, hash: hash,
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	e.sessions = &identity.Sessions{Now: func() time.Time { return time.Now().Add(e.offset) }}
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
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha'), ($2, 'bravo', 'Test bravo')`, authRestA, authRestB)
	logger := logging.New(e.logs, "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config:     config.Config{Env: config.EnvTest, Domain: authDomain},
		Pools:      d.Pools,
		Keys:       e.keys,
		Sessions:   e.sessions,
		Logger:     logger,
		AuthBucket: identity.NewBucket(1e6, 1e6),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.routes = routes
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
	return e
}

func (e *authEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *authEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// user inserts a user with the test password.
func (e *authEnv) user(email, kind, status string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status, password_hash) VALUES ($1, $2, 'Test User', $3, $4, $5)`,
		id, email, kind, status, e.hash)
	return id
}

func (e *authEnv) member(user, rest uuid.UUID, role, status string) {
	e.t.Helper()
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), rest, user, e.roles[role], role == "owner", status)
}

// enrolFactor gives the user an enrolled factor whose secret is the single
// byte '\x00'. It is for login-state tests only: such a secret cannot be
// decrypted, so a code check against it answers 500.
func (e *authEnv) enrolFactor(user uuid.UUID) {
	e.t.Helper()
	e.exec(`INSERT INTO totp_factors (user_id, secret_encrypted, enrolled_at) VALUES ($1, '\x00', now())`, user)
}

func host(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + authDomain
	}
	return "app." + authDomain
}

// cl is a browser of one app: its session cookie and CSRF token.
type cl struct {
	app        identity.App
	raw, csrf  string
	remoteAddr string
}

// send calls the API as c and checks the response against the contract.
func (e *authEnv) send(c *cl, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	req, rec := e.serve(c, method, path, body)
	openapitest.Check(e.t, req, rec)
	return rec
}

// serve calls the API as c; it is safe in a goroutine (no checks).
func (e *authEnv) serve(c *cl, method, path string, body any) (*http.Request, *httptest.ResponseRecorder) {
	var buf bytes.Buffer
	if body != nil {
		if s, ok := body.(string); ok {
			buf.WriteString(s)
		} else if err := json.NewEncoder(&buf).Encode(body); err != nil {
			panic(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Host = host(c.app)
	req.RemoteAddr = c.remoteAddr
	if req.RemoteAddr == "" {
		req.RemoteAddr = "192.0.2.10:40000"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile/15E148")
	if c.raw != "" {
		req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+host(c.app))
		csrf := c.csrf
		if c.raw == "" || path == "/api/auth/login" {
			csrf = "1"
		}
		req.Header.Set("X-Menuly-CSRF", csrf)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return req, rec
}

type loginOut struct {
	User struct {
		ID       uuid.UUID `json:"id"`
		Email    string    `json:"email"`
		UILocale string    `json:"ui_locale"`
	} `json:"user"`
	MFA       string `json:"mfa"`
	CSRFToken string `json:"csrf_token"`
}

// login posts the credentials as c; on 200 it keeps the new cookie and token.
func (e *authEnv) login(c *cl, email, password string, extra map[string]any) (*httptest.ResponseRecorder, loginOut) {
	e.t.Helper()
	body := map[string]any{"email": email, "password": password}
	for k, v := range extra {
		body[k] = v
	}
	rec := e.send(c, http.MethodPost, "/api/auth/login", body)
	var out loginOut
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			e.t.Fatal(err)
		}
		c.csrf = out.CSRFToken
		c.raw = cookieValue(e.t, rec, c.app)
	}
	return rec, out
}

func cookieValue(t *testing.T, rec *httptest.ResponseRecorder, app identity.App) string {
	t.Helper()
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == identity.CookieName(app) {
			return ck.Value
		}
	}
	t.Fatalf("no %s cookie set", identity.CookieName(app))
	return ""
}

func problemCode(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

func expect(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || (code != "" && problemCode(rec) != code) {
		t.Fatalf("%s: %d %q, want %d %q (body %s)", name, rec.Code, problemCode(rec), status, code, rec.Body.String())
	}
}

func TestLoginSetsRotatedCookie(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, out := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "first login", rec, http.StatusOK, "")
	if out.MFA != identity.MFANone || out.User.ID != u {
		t.Fatalf("login: %+v", out)
	}
	ck := rec.Result().Cookies()[0]
	if !ck.Secure || !ck.HttpOnly || ck.Path != "/" || ck.Domain != "" || ck.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie attributes: %+v", ck)
	}
	first := c.raw
	rec, out2 := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "second login", rec, http.StatusOK, "")
	if c.raw == first || out2.CSRFToken == out.CSRFToken {
		t.Fatal("the session cookie was reused")
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND token_hash = $2`, u, identity.HashToken(c.raw)); n != 1 {
		t.Fatalf("new session rows: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND device_class = 'mobile'`, u); n != 2 {
		t.Errorf("sessions with the device class: %d", n)
	}
}

func TestLoginFailuresLookAlike(t *testing.T) {
	e := newAuthEnv(t)
	e.user("owner@example.test", "restaurant", "active")
	e.user("disabled@example.test", "restaurant", "disabled")
	e.user("invited@example.test", "restaurant", "invited")
	e.user("staff@example.test", "internal", "active")
	var dummies int
	defer identity.CountDummyVerify(&dummies)()

	type answer struct {
		status int
		body   string
	}
	norm := func(rec *httptest.ResponseRecorder) answer {
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		delete(m, "request_id")
		b, _ := json.Marshal(m)
		return answer{rec.Code, string(b)}
	}
	cases := []struct {
		name, email string
		app         identity.App
		dummy       bool
	}{
		{"unknown email", "nobody@example.test", identity.AppRestaurant, true},
		{"wrong password", "owner@example.test", identity.AppRestaurant, false},
		{"disabled user", "disabled@example.test", identity.AppRestaurant, true},
		{"invited user", "invited@example.test", identity.AppRestaurant, true},
		{"restaurant user at admin", "owner@example.test", identity.AppAdmin, true},
		{"internal user at app", "staff@example.test", identity.AppRestaurant, true},
	}
	var first answer
	for i, c := range cases {
		password := testPassword
		if c.name == "wrong password" {
			password = "CHANGE_ME_wrong_password"
		}
		before := dummies
		rec, _ := e.login(&cl{app: c.app}, c.email, password, nil)
		got := norm(rec)
		if i == 0 {
			first = got
			expect(t, c.name, rec, http.StatusUnauthorized, "invalid_credentials")
		} else if got != first {
			t.Errorf("%s: %+v, want %+v", c.name, got, first)
		}
		if called := dummies > before; called != c.dummy {
			t.Errorf("%s: DummyVerify called = %v", c.name, called)
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: a cookie was set", c.name)
		}
	}
	for _, reason := range []string{"unknown_user", "bad_password", "disabled", "wrong_app"} {
		if !strings.Contains(e.logs.String(), `"reason":"`+reason+`"`) {
			t.Errorf("no auth.login_failed line with reason %s", reason)
		}
	}
}

func TestAccountThrottle(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	for i := range identity.MaxAccountFailures {
		rec, _ := e.login(c, "owner@example.test", "CHANGE_ME_wrong_password", nil)
		expect(t, fmt.Sprintf("failure %d", i+1), rec, http.StatusUnauthorized, "invalid_credentials")
	}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "6th attempt with the right password", rec, http.StatusTooManyRequests, "throttled")
	// Another IP is refused too: the limit is the account's.
	rec, _ = e.login(&cl{app: identity.AppRestaurant, remoteAddr: "198.51.100.7:1"}, "owner@example.test", testPassword, nil)
	expect(t, "from another IP", rec, http.StatusTooManyRequests, "throttled")

	e.offset = identity.ThrottleWindow + time.Second
	rec, _ = e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "after 15 minutes", rec, http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM auth_failures WHERE key = $1`, identity.UserKey(u)); n != 0 {
		t.Errorf("account failures after a completed login: %d", n)
	}
}

func TestAccountThrottleIgnoresEmailCase(t *testing.T) {
	e := newAuthEnv(t)
	for _, tc := range []struct{ name, stored string }{{"existing user", "owner@example.test"}, {"unknown email", ""}} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.stored != "" {
				e.user(tc.stored, "restaurant", "active")
			}
			c := &cl{app: identity.AppRestaurant, remoteAddr: "203.0.113." + fmt.Sprint(len(tc.name)) + ":1"}
			email := "owner@example.test"
			if tc.stored == "" {
				email = "ghost@example.test"
			}
			for i := range identity.MaxAccountFailures {
				variant := email + " "
				if i%2 == 0 {
					variant = strings.ToUpper(email[:1]) + email[1:6] + strings.ToUpper(email[6:7]) + email[7:]
				}
				rec, _ := e.login(c, variant, "CHANGE_ME_wrong_password", nil)
				expect(t, "failure", rec, http.StatusUnauthorized, "invalid_credentials")
			}
			rec, _ := e.login(c, email, testPassword, nil)
			expect(t, "6th", rec, http.StatusTooManyRequests, "throttled")
		})
	}
}

func TestIPThrottle(t *testing.T) {
	e := newAuthEnv(t)
	c := &cl{app: identity.AppRestaurant, remoteAddr: "192.0.2.99:1"}
	for i := range identity.MaxIPFailures {
		rec, _ := e.login(c, fmt.Sprintf("nobody%d@example.test", i), "CHANGE_ME_wrong_password", nil)
		expect(t, fmt.Sprintf("failure %d", i+1), rec, http.StatusUnauthorized, "invalid_credentials")
	}
	u := e.user("fresh@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	rec, _ := e.login(c, "fresh@example.test", testPassword, nil)
	expect(t, "31st email", rec, http.StatusTooManyRequests, "throttled")
	rec, _ = e.login(&cl{app: identity.AppRestaurant, remoteAddr: "192.0.2.100:1"}, "fresh@example.test", testPassword, nil)
	expect(t, "another IP", rec, http.StatusOK, "")
}

func TestLoginMFAStates(t *testing.T) {
	e := newAuthEnv(t)
	plain := e.user("plain@example.test", "restaurant", "active")
	e.member(plain, authRestA, "manager", "active")
	enrolled := e.user("enrolled@example.test", "restaurant", "active")
	e.member(enrolled, authRestA, "manager", "active")
	e.enrolFactor(enrolled)
	staff := e.user("staff@example.test", "internal", "active")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, staff, e.roles["support"])
	admin := e.user("admin@example.test", "internal", "active")
	e.enrolFactor(admin)
	for _, c := range []struct {
		email string
		app   identity.App
		want  string
	}{
		{"plain@example.test", identity.AppRestaurant, identity.MFANone},
		{"enrolled@example.test", identity.AppRestaurant, identity.MFARequired},
		{"staff@example.test", identity.AppAdmin, identity.MFAEnrolmentRequired},
		{"admin@example.test", identity.AppAdmin, identity.MFARequired},
	} {
		b := &cl{app: c.app}
		rec, _ := e.login(b, c.email, "CHANGE_ME_wrong_password", nil)
		expect(t, c.email+" wrong password", rec, http.StatusUnauthorized, "invalid_credentials")
		rec, out := e.login(b, c.email, testPassword, nil)
		expect(t, c.email, rec, http.StatusOK, "")
		if out.MFA != c.want {
			t.Errorf("%s: mfa %q, want %q", c.email, out.MFA, c.want)
		}
		if c.app == identity.AppAdmin {
			if ck := rec.Result().Cookies()[0]; ck.SameSite != http.SameSiteStrictMode {
				t.Errorf("%s: admin cookie SameSite %v", c.email, ck.SameSite)
			}
		}
		// The session endpoint of a session waiting for its factor holds only
		// the mfa state and the CSRF token.
		rec = e.send(b, http.MethodGet, "/api/auth/session", nil)
		expect(t, c.email+" session", rec, http.StatusOK, "")
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		if c.want != identity.MFANone {
			if len(m) != 2 || m["mfa"] != c.want || m["csrf_token"] != out.CSRFToken {
				t.Errorf("%s: pending session body %v", c.email, m)
			}
			expect(t, c.email+" password", e.send(b, http.MethodPost, "/api/auth/password",
				map[string]any{"current_password": testPassword, "new_password": testPassword + "_new"}), http.StatusUnauthorized, "mfa_required")
			if n := e.count(`SELECT count(*) FROM sessions WHERE token_hash = $1 AND mfa_verified_at IS NULL`, identity.HashToken(b.raw)); n != 1 {
				t.Errorf("%s: session not waiting for its factor", c.email)
			}
		}
		// A correct password alone never clears the failure count; a
		// completed login does.
		wantFailures := 1
		if c.want == identity.MFANone {
			wantFailures = 0
		}
		if n := e.count(`SELECT count(*) FROM auth_failures WHERE key = $1`, identity.UserKey(out.User.ID)); n != wantFailures {
			t.Errorf("%s: account failures %d, want %d", c.email, n, wantFailures)
		}
		if c.want == identity.MFANone && (m["mfa"] != identity.MFANone || m["user"] == nil) {
			t.Errorf("%s: session body %v", c.email, m)
		}
	}
	// Login events: a platform event for an internal user, a tenant event per
	// restaurant for a restaurant user.
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.login_succeeded' AND restaurant_id IS NULL AND actor_user_id = $1 AND actor_role = 'support' AND source_app = 'admin'`, staff); n != 1 {
		t.Errorf("internal login events: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.login_succeeded' AND restaurant_id = $1 AND actor_user_id = $2 AND actor_role = 'manager' AND device_class = 'mobile'`, authRestA, plain); n != 1 {
		t.Errorf("restaurant login events: %d", n)
	}
}

func TestLoginEventPerActiveMembership(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.member(u, authRestB, "staff", "removed")
	rec, _ := e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, map[string]any{"ui_locale": "kn"})
	expect(t, "login", rec, http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.login_succeeded' AND restaurant_id = $1`, authRestA); n != 1 {
		t.Errorf("events of A: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.login_succeeded' AND (restaurant_id = $1 OR restaurant_id IS NULL)`, authRestB); n != 0 {
		t.Errorf("events outside A: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = 'kn' AND last_login_at IS NOT NULL`, u); n != 1 {
		t.Error("ui_locale or last_login_at not stored at login")
	}
}

func TestLogoutRevokes(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	missing := &cl{app: c.app, raw: c.raw, csrf: "CHANGE_ME_wrong"}
	expect(t, "logout with a wrong CSRF token", e.send(missing, http.MethodPost, "/api/auth/logout", nil), http.StatusForbidden, "csrf")

	rec = e.send(c, http.MethodPost, "/api/auth/logout", nil)
	expect(t, "logout", rec, http.StatusNoContent, "")
	if ck := rec.Result().Cookies(); len(ck) != 1 || ck[0].MaxAge >= 0 || ck[0].Value != "" {
		t.Errorf("cookie not cleared: %v", ck)
	}
	expect(t, "session after logout", e.send(c, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND restaurant_id = $1
		AND payload->>'reason' = 'logout' AND actor_user_id = $2`, authRestA, u); n != 1 {
		t.Errorf("session_revoked events: %d", n)
	}
	expect(t, "logout without a session", e.send(&cl{app: c.app}, http.MethodPost, "/api/auth/logout", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestSessionEndpoint(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.member(u, authRestB, "staff", "removed")
	e.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, 'unknown.capability')`, e.roles["owner"])
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	rec = e.send(c, http.MethodGet, "/api/auth/session", nil)
	expect(t, "session", rec, http.StatusOK, "")
	var out struct {
		User struct {
			ID    uuid.UUID `json:"id"`
			Email string    `json:"email"`
			Kind  string    `json:"kind"`
		} `json:"user"`
		MFA         string `json:"mfa"`
		CSRFToken   string `json:"csrf_token"`
		Memberships []struct {
			RestaurantID uuid.UUID `json:"restaurant_id"`
			DisplayName  string    `json:"display_name"`
			Role         string    `json:"role"`
			Capabilities []string  `json:"capabilities"`
		} `json:"memberships"`
		InternalRoles []string `json:"internal_roles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.User.ID != u || out.User.Kind != "restaurant" || out.MFA != identity.MFANone || out.CSRFToken != c.csrf {
		t.Errorf("session: %+v", out)
	}
	if len(out.Memberships) != 1 || out.Memberships[0].RestaurantID != authRestA || out.Memberships[0].DisplayName != "Test alpha" ||
		out.Memberships[0].Role != "owner" {
		t.Fatalf("memberships (the removed one must be absent): %+v", out.Memberships)
	}
	caps := out.Memberships[0].Capabilities
	if !slices.Contains(caps, "members.manage") || slices.Contains(caps, "unknown.capability") {
		t.Errorf("capabilities: %v", caps)
	}
	if len(out.InternalRoles) != 0 {
		t.Errorf("internal roles of a restaurant user: %v", out.InternalRoles)
	}
	expect(t, "no session", e.send(&cl{app: c.app}, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	// The app session does not reach the admin host.
	expect(t, "app cookie at admin", e.send(&cl{app: identity.AppAdmin, raw: c.raw}, http.MethodGet, "/api/auth/session", nil),
		http.StatusUnauthorized, "unauthenticated")
}

// The dashboard offers "Set up two-step verification" to a restaurant user
// without a factor, so the session says whether one is enrolled (T6 Task 8).
func TestSessionReportsTOTPEnrolment(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	enrolled := func() bool {
		t.Helper()
		rec := e.send(c, http.MethodGet, "/api/auth/session", nil)
		expect(t, "session", rec, http.StatusOK, "")
		var out struct {
			TOTPEnrolled *bool `json:"totp_enrolled"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.TOTPEnrolled == nil {
			t.Fatalf("totp_enrolled missing from %s (%v)", rec.Body.String(), err)
		}
		return *out.TOTPEnrolled
	}
	if enrolled() {
		t.Error("totp_enrolled is true for a user without a factor")
	}
	e.enrolFactor(u)
	// The second factor is already verified in this session (as in the internal-user test above).
	e.exec(`UPDATE sessions SET mfa_verified_at = now() WHERE token_hash = $1`, identity.HashToken(c.raw))
	if !enrolled() {
		t.Error("totp_enrolled is false for a user with a factor")
	}
}

func TestSessionEndpointInternalUser(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("admin@example.test", "internal", "active")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2), ($1, $3)`, u, e.roles["support"], e.roles["photographer"])
	e.enrolFactor(u)
	c := &cl{app: identity.AppAdmin}
	rec, _ := e.login(c, "admin@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	// Complete the second factor directly (Task 9 builds the endpoint).
	e.exec(`UPDATE sessions SET mfa_verified_at = now() WHERE token_hash = $1`, identity.HashToken(c.raw))
	rec = e.send(c, http.MethodGet, "/api/auth/session", nil)
	expect(t, "session", rec, http.StatusOK, "")
	var out struct {
		Memberships          []any    `json:"memberships"`
		InternalRoles        []string `json:"internal_roles"`
		InternalCapabilities []string `json:"internal_capabilities"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out.InternalRoles, []string{"photographer", "support"}) || len(out.Memberships) != 0 {
		t.Errorf("session: %+v", out)
	}
	if !slices.IsSorted(out.InternalCapabilities) || !slices.Contains(out.InternalCapabilities, "restaurants.access_all") {
		t.Errorf("capabilities: %v", out.InternalCapabilities)
	}
	if len(slices.Compact(slices.Clone(out.InternalCapabilities))) != len(out.InternalCapabilities) {
		t.Errorf("duplicate capabilities: %v", out.InternalCapabilities)
	}
}

func TestUILocale(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	expect(t, "kn", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", map[string]any{"ui_locale": "kn"}), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = 'kn'`, u); n != 1 {
		t.Fatal("ui_locale not stored")
	}
	for name, body := range map[string]any{
		"fr":            map[string]any{"ui_locale": "fr"},
		"missing":       map[string]any{},
		"unknown field": map[string]any{"ui_locale": "en", "x": 1},
		"not json":      "{",
	} {
		expect(t, name, e.send(c, http.MethodPut, "/api/auth/me/ui-locale", body), http.StatusBadRequest, "invalid_request")
	}
	rec, _ = e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, map[string]any{"ui_locale": "fr"})
	expect(t, "login with fr", rec, http.StatusBadRequest, "invalid_request")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = 'kn'`, u); n != 1 {
		t.Error("ui_locale changed by a refused request")
	}
}

func TestUILocaleFourLanguages(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	stored := func(locale string) {
		t.Helper()
		if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = $2`, u, locale); n != 1 {
			t.Errorf("ui_locale %s not stored", locale)
		}
	}
	for _, locale := range []string{"hi", "ta"} {
		c := &cl{app: identity.AppRestaurant}
		rec, _ := e.login(c, "owner@example.test", testPassword, map[string]any{"ui_locale": locale})
		expect(t, "login "+locale, rec, http.StatusOK, "")
		stored(locale)
	}
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	for _, locale := range []string{"hi", "ta"} {
		expect(t, "set "+locale, e.send(c, http.MethodPut, "/api/auth/me/ui-locale", map[string]any{"ui_locale": locale}), http.StatusNoContent, "")
		stored(locale)
	}
}

func TestClosedAccessUserCannotLogIn(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.exec(`UPDATE restaurants SET dashboard_access = 'none', dashboard_access_reason = 'trial_ended' WHERE id = $1`, authRestA)
	rec, _ := e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, nil)
	expect(t, "closed", rec, http.StatusForbidden, "restaurant_access_closed")
	if rec.Header().Get("Set-Cookie") != "" || e.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, u) != 0 {
		t.Error("a session was created")
	}
	if !strings.Contains(e.logs.String(), `"reason":"access_closed"`) {
		t.Error("no auth.login_failed line with reason access_closed")
	}
	// read_only still logs in; one open restaurant is enough.
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, authRestA)
	rec, _ = e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, nil)
	expect(t, "read_only", rec, http.StatusOK, "")
}

func TestClosedAccessEndsExistingSession(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.member(u, authRestB, "staff", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	e.exec(`UPDATE restaurants SET dashboard_access = 'none', dashboard_access_reason = 'churned', status = 'churned', churned_at = now(), churn_reason = 'test' WHERE id = $1`, authRestA)
	expect(t, "one restaurant closed", e.send(c, http.MethodGet, "/api/auth/session", nil), http.StatusOK, "")
	e.exec(`UPDATE restaurants SET dashboard_access = 'none', dashboard_access_reason = 'paid_lapse' WHERE id = $1`, authRestB)
	rec = e.send(c, http.MethodGet, "/api/auth/session", nil)
	expect(t, "every restaurant closed", rec, http.StatusForbidden, "restaurant_access_closed")
	// The closed answer carries the session's CSRF token, so the page can log out.
	var closed struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &closed); err != nil || closed.CSRFToken != c.csrf {
		t.Fatalf("closed answer csrf_token = %q, want the session token", closed.CSRFToken)
	}
	expect(t, "logout from the closed screen", e.send(c, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent, "")
}

func TestPasswordChangeRevokesOtherSessions(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c, other := &cl{app: identity.AppRestaurant}, &cl{app: identity.AppRestaurant}
	for _, b := range []*cl{c, other} {
		rec, _ := e.login(b, "owner@example.test", testPassword, nil)
		expect(t, "login", rec, http.StatusOK, "")
	}
	newPassword := testPassword + "_new"
	rec := e.send(c, http.MethodPost, "/api/auth/password", map[string]any{"current_password": "CHANGE_ME_wrong_password", "new_password": newPassword})
	expect(t, "wrong current password", rec, http.StatusUnauthorized, "invalid_credentials")
	if n := e.count(`SELECT coalesce(sum(count), 0) FROM auth_failures WHERE key = $1`, identity.UserKey(u)); n != 1 {
		t.Fatalf("account failures after a wrong current password: %d", n)
	}
	expect(t, "too short", e.send(c, http.MethodPost, "/api/auth/password", map[string]any{"current_password": testPassword, "new_password": "short"}),
		http.StatusUnprocessableEntity, "validation")
	expect(t, "missing field", e.send(c, http.MethodPost, "/api/auth/password", map[string]any{"current_password": testPassword}),
		http.StatusBadRequest, "invalid_request")

	rec = e.send(c, http.MethodPost, "/api/auth/password", map[string]any{"current_password": testPassword, "new_password": newPassword})
	expect(t, "change", rec, http.StatusNoContent, "")
	expect(t, "this session", e.send(c, http.MethodGet, "/api/auth/session", nil), http.StatusOK, "")
	expect(t, "other session", e.send(other, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	rec, _ = e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, nil)
	expect(t, "old password", rec, http.StatusUnauthorized, "invalid_credentials")
	rec, _ = e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", newPassword, nil)
	expect(t, "new password", rec, http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.password_changed' AND restaurant_id = $1 AND actor_user_id = $2`, authRestA, u); n != 1 {
		t.Errorf("password_changed events: %d", n)
	}

	// Failed current passwords reach the account limit.
	for range identity.MaxAccountFailures {
		e.send(c, http.MethodPost, "/api/auth/password", map[string]any{"current_password": "CHANGE_ME_wrong_password", "new_password": newPassword})
	}
	expect(t, "throttled", e.send(c, http.MethodPost, "/api/auth/password", map[string]any{"current_password": newPassword, "new_password": newPassword + "x"}),
		http.StatusTooManyRequests, "throttled")
}

func TestLoginLogsHaveNoSecrets(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant, remoteAddr: "192.0.2.77:1"}
	rec, _ := e.login(c, "owner@example.test", "CHANGE_ME_wrong_password", nil)
	expect(t, "failure", rec, http.StatusUnauthorized, "invalid_credentials")
	rec, _ = e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	logs := e.logs.String()
	for name, secret := range map[string]string{
		"password": testPassword, "wrong password": "CHANGE_ME_wrong_password", "email": "owner@example.test",
		"cookie": c.raw, "csrf token": c.csrf,
	} {
		if strings.Contains(strings.ToLower(logs), strings.ToLower(secret)) {
			t.Errorf("the logs contain the %s", name)
		}
	}
	if strings.Count(logs, `"client_ip":"192.0.2.77"`) < 2 {
		t.Errorf("client_ip missing from the auth log lines: %s", logs)
	}
	if !strings.Contains(logs, `"email_hash":"`+identity.EmailHash(e.keys, "owner@example.test")+`"`) {
		t.Error("auth.login_failed has no email_hash")
	}
}

// Concurrent wrong passwords for one account get at most the limit of
// password checks; the rest are refused, and then so is the right password.
func TestAccountThrottleHoldsUnderConcurrency(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	const n = 10
	type result struct {
		req *http.Request
		rec *httptest.ResponseRecorder
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := &cl{app: identity.AppRestaurant, remoteAddr: fmt.Sprintf("198.51.100.%d:1", i+1)}
			req, rec := e.serve(c, http.MethodPost, "/api/auth/login", map[string]any{"email": "owner@example.test", "password": "CHANGE_ME_wrong_password"})
			results[i] = result{req, rec}
		}()
	}
	wg.Wait()
	checked := 0
	for _, r := range results {
		openapitest.Check(t, r.req, r.rec)
		switch r.rec.Code {
		case http.StatusUnauthorized:
			checked++
		case http.StatusTooManyRequests:
		default:
			t.Errorf("unexpected %d %s", r.rec.Code, r.rec.Body.String())
		}
	}
	if checked > identity.MaxAccountFailures {
		t.Fatalf("%d password checks, at most %d allowed", checked, identity.MaxAccountFailures)
	}
	rec, _ := e.login(&cl{app: identity.AppRestaurant, remoteAddr: "198.51.100.99:1"}, "owner@example.test", testPassword, nil)
	expect(t, "right password after the burst", rec, http.StatusTooManyRequests, "throttled")
}

// The handlers enforce the contract's field lengths.
func TestCredentialLengthsAreBounded(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	long := strings.Repeat("x", 1025)
	for name, body := range map[string]map[string]any{
		"email over 320":     {"email": strings.Repeat("a", 309) + "@example.test", "password": testPassword},
		"password over 1024": {"email": "owner@example.test", "password": long},
	} {
		expect(t, name, e.send(&cl{app: identity.AppRestaurant}, http.MethodPost, "/api/auth/login", body), http.StatusBadRequest, "invalid_request")
	}
	if n := e.count(`SELECT count(*) FROM auth_failures`); n != 0 {
		t.Errorf("%d failure rows from refused logins", n)
	}
	// 320 characters (multi-byte) are accepted as a value.
	rec, _ := e.login(&cl{app: identity.AppRestaurant}, strings.Repeat("é", 307)+"@example.test", testPassword, nil)
	expect(t, "email of 320 characters", rec, http.StatusUnauthorized, "invalid_credentials")
	c := &cl{app: identity.AppRestaurant}
	rec, _ = e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	before := e.count(`SELECT coalesce(sum(count), 0) FROM auth_failures`)
	expect(t, "current_password over 1024", e.send(c, http.MethodPost, "/api/auth/password",
		map[string]any{"current_password": long, "new_password": testPassword + "_new"}), http.StatusBadRequest, "invalid_request")
	if n := e.count(`SELECT coalesce(sum(count), 0) FROM auth_failures`); n != before {
		t.Errorf("a refused password change counted: %d, before %d", n, before)
	}
}

// A busy server (every Argon2id slot taken for the whole wait) answers 503
// busy with Retry-After and never counts the attempt as a failed login.
func TestBusyServerAnswers503AndCountsNoFailure(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	if rec, _ := e.login(c, "owner@example.test", testPassword, nil); rec.Code != http.StatusOK {
		t.Fatalf("login: %d", rec.Code)
	}
	defer identity.SetArgonLimit(1, 10*time.Millisecond)()
	release := identity.HoldArgon()
	busy := func(name string, rec *httptest.ResponseRecorder) {
		t.Helper()
		expect(t, name, rec, http.StatusServiceUnavailable, "busy")
		if got := rec.Header().Get("Retry-After"); got != "5" {
			t.Errorf("%s: Retry-After = %q", name, got)
		}
	}
	// More tries than the account limit: none may count.
	for i := 0; i < identity.MaxAccountFailures+1; i++ {
		rec, _ := e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, nil)
		busy("login", rec)
		rec, _ = e.login(&cl{app: identity.AppRestaurant}, "nobody@example.test", testPassword, nil)
		busy("login unknown email", rec)
	}
	busy("password change", e.send(c, http.MethodPost, "/api/auth/password",
		map[string]any{"current_password": testPassword, "new_password": resetTo}))
	busy("totp enrolment", e.send(c, http.MethodPost, pathEnrolment, enrolmentBody(c)))
	release()
	if n := e.count(`SELECT count(*) FROM auth_failures`); n != 0 {
		t.Fatalf("auth_failures rows after busy answers: %d", n)
	}
	expect(t, "login after", func() *httptest.ResponseRecorder {
		rec, _ := e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, nil)
		return rec
	}(), http.StatusOK, "")
}

// The reset completion, the invitation and the recovery code are 503 busy too.
func TestBusyServerOnResetInvitationAndRecoveryCode(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	_, inviteToken := e.invite(owner, authRestA, "cook@example.test", "staff")
	resetTok := e.resetToken(identity.AppRestaurant, "owner@example.test")
	e.internalUser("staff@example.test", "support")
	_, codes := e.enrol(&cl{app: identity.AppAdmin}, "staff@example.test")
	adm := &cl{app: identity.AppAdmin}
	e.login(adm, "staff@example.test", testPassword, nil)

	defer identity.SetArgonLimit(1, 10*time.Millisecond)()
	release := identity.HoldArgon()
	expect(t, "reset", e.completeReset(identity.AppRestaurant, resetTok, resetTo), http.StatusServiceUnavailable, "busy")
	expect(t, "invitation", e.accept(map[string]any{"token": inviteToken, "password": invitedPassword}), http.StatusServiceUnavailable, "busy")
	expect(t, "recovery code", e.send(adm, http.MethodPost, pathVerify, map[string]any{"recovery_code": codes[0]}), http.StatusServiceUnavailable, "busy")
	release()
	if n := e.count(`SELECT count(*) FROM auth_failures`); n != 0 {
		t.Fatalf("auth_failures rows after busy answers: %d", n)
	}
	// Nothing was used: the same token, invitation and code work now.
	expect(t, "reset after", e.completeReset(identity.AppRestaurant, resetTok, resetTo), http.StatusNoContent, "")
	expect(t, "invitation after", e.accept(map[string]any{"token": inviteToken, "password": invitedPassword}), http.StatusOK, "")
	expect(t, "recovery code after", e.verify(adm, map[string]any{"recovery_code": codes[0]}), http.StatusOK, "")
}
