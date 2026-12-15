package identity_test

import (
	"encoding/base32"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

const (
	pathEnrolment = "/api/auth/totp/enrolment"
	pathConfirm   = "/api/auth/totp/enrolment/confirm"
	pathVerify    = "/api/auth/totp/verify"
)

// now is the handlers' clock.
func (e *authEnv) now() time.Time { return time.Now().Add(e.offset) }

// nextStep moves the handlers' clock one TOTP step on, so a new code is not
// a replay of the last one.
func (e *authEnv) nextStep() { e.offset += identity.TOTPPeriod }

// code is the current TOTP code of secret.
func (e *authEnv) code(secret []byte) string { return identity.TOTPCode(secret, e.now()) }

// wrongCode is a code that matches no step within the accepted skew.
func (e *authEnv) wrongCode(secret []byte) string {
	near := map[string]bool{}
	for d := -2; d <= 2; d++ {
		near[identity.TOTPCode(secret, e.now().Add(time.Duration(d)*identity.TOTPPeriod))] = true
	}
	for i := 0; ; i++ {
		c := fmt.Sprintf("%06d", i)
		if !near[c] {
			return c
		}
	}
}

type enrolmentOut struct {
	SecretBase32 string `json:"secret_base32"`
	OTPAuthURI   string `json:"otpauth_uri"`
	QRSVG        string `json:"qr_svg"`
}

// enrolmentBody is the enrolment request of c's app: a restaurant user
// re-enters the current password, an internal user sends no body.
func enrolmentBody(c *cl) any {
	if c.app == identity.AppRestaurant {
		return map[string]any{"current_password": testPassword}
	}
	return nil
}

// startEnrolment posts the enrolment request as c and returns the secret.
func (e *authEnv) startEnrolment(c *cl) ([]byte, enrolmentOut) {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, pathEnrolment, enrolmentBody(c))
	expect(e.t, "enrolment", rec, http.StatusOK, "")
	var out enrolmentOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(out.SecretBase32)
	if err != nil {
		e.t.Fatal(err)
	}
	return secret, out
}

// confirm posts the code as c; on 200 it keeps the rotated cookie and token
// and returns the recovery codes.
func (e *authEnv) confirm(c *cl, code string) (*httptest.ResponseRecorder, []string) {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, pathConfirm, map[string]any{"code": code})
	var out struct {
		RecoveryCodes []string `json:"recovery_codes"`
		CSRFToken     string   `json:"csrf_token"`
	}
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			e.t.Fatal(err)
		}
		c.raw, c.csrf = cookieValue(e.t, rec, c.app), out.CSRFToken
	}
	return rec, out.RecoveryCodes
}

// enrol logs in as email at c's app, enrols a factor and returns its secret
// and recovery codes; c holds the verified session.
func (e *authEnv) enrol(c *cl, email string) ([]byte, []string) {
	e.t.Helper()
	rec, _ := e.login(c, email, testPassword, nil)
	expect(e.t, "login", rec, http.StatusOK, "")
	secret, _ := e.startEnrolment(c)
	rec, codes := e.confirm(c, e.code(secret))
	expect(e.t, "confirm", rec, http.StatusOK, "")
	return secret, codes
}

// verify posts a TOTP code (or a recovery code) as c; on 200 it keeps the
// rotated cookie and token.
func (e *authEnv) verify(c *cl, body map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, pathVerify, body)
	if rec.Code == http.StatusOK {
		var out struct {
			CSRFToken string `json:"csrf_token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			e.t.Fatal(err)
		}
		c.raw, c.csrf = cookieValue(e.t, rec, c.app), out.CSRFToken
	}
	return rec
}

func (e *authEnv) internalUser(email, role string) uuid.UUID {
	e.t.Helper()
	u := e.user(email, "internal", "active")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles[role])
	return u
}

func (e *authEnv) mfaState(c *cl) string {
	e.t.Helper()
	rec := e.send(c, http.MethodGet, "/api/auth/session", nil)
	expect(e.t, "session", rec, http.StatusOK, "")
	var out struct {
		MFA string `json:"mfa"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	return out.MFA
}

var putLocale = map[string]any{"ui_locale": "kn"}

// D-09; PRD E1 AC: an internal user without a factor reaches nothing but the
// enrolment until it is confirmed.
func TestInternalLoginForcesEnrolment(t *testing.T) {
	e := newAuthEnv(t)
	u := e.internalUser("staff@example.test", "support")
	c := &cl{app: identity.AppAdmin}
	rec, out := e.login(c, "staff@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	if out.MFA != identity.MFAEnrolmentRequired {
		t.Fatalf("mfa: %q", out.MFA)
	}
	expect(t, "locale before enrolment", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusUnauthorized, "mfa_required")
	expect(t, "verify without a factor", e.send(c, http.MethodPost, pathVerify, map[string]any{"code": "123456"}), http.StatusConflict, "factor_not_enrolled")

	secret, enr := e.startEnrolment(c)
	if len(secret) != identity.TOTPSecretSize || !strings.HasPrefix(enr.OTPAuthURI, "otpauth://totp/Menuly:staff@example.test?") ||
		!strings.Contains(enr.OTPAuthURI, "secret="+enr.SecretBase32) || !strings.HasPrefix(enr.QRSVG, "<svg ") {
		t.Fatalf("enrolment: %+v", enr)
	}
	expect(t, "locale while pending", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusUnauthorized, "mfa_required")
	if e.mfaState(c) != identity.MFAEnrolmentRequired {
		t.Fatal("a pending factor counts as enrolled")
	}
	other := &cl{app: identity.AppAdmin, remoteAddr: "192.0.2.77:1"}
	e.login(other, "staff@example.test", testPassword, nil)

	rec, codes := e.confirm(c, e.code(secret))
	expect(t, "confirm", rec, http.StatusOK, "")
	if len(codes) != identity.RecoveryCodeCount {
		t.Fatalf("recovery codes: %d", len(codes))
	}
	if e.mfaState(c) != identity.MFANone {
		t.Fatal("the session is not verified after the enrolment")
	}
	expect(t, "locale after enrolment", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusNoContent, "")
	expect(t, "the other session is revoked", e.send(other, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_enrolled' AND restaurant_id IS NULL AND actor_user_id = $1
		AND payload = '{"user_kind":"internal","role":"support"}'`, u); n != 1 {
		t.Errorf("auth.totp_enrolled events: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND last_login_at IS NOT NULL`, u); n != 1 {
		t.Error("the login completed by the enrolment set no last_login_at")
	}

	// A wrong code does not confirm; a replaced pending factor needs its own code.
	e2 := newAuthEnv(t)
	e2.internalUser("staff@example.test", "support")
	c2 := &cl{app: identity.AppAdmin}
	e2.login(c2, "staff@example.test", testPassword, nil)
	first, _ := e2.startEnrolment(c2)
	expect(t, "wrong code", e2.send(c2, http.MethodPost, pathConfirm, map[string]any{"code": e2.wrongCode(first)}), http.StatusUnauthorized, "invalid_code")
	second, _ := e2.startEnrolment(c2)
	if e2.code(first) != e2.code(second) {
		expect(t, "the replaced secret", e2.send(c2, http.MethodPost, pathConfirm, map[string]any{"code": e2.code(first)}), http.StatusUnauthorized, "invalid_code")
	}
	rec, _ = e2.confirm(c2, e2.code(second))
	expect(t, "confirm the second secret", rec, http.StatusOK, "")
}

// D-36, invariant 22: once enrolled, a restaurant user needs a code at every
// login.
func TestEnrolledRestaurantUserNeedsCodeAtEveryLogin(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.member(u, authRestB, "manager", "active")
	c := &cl{app: identity.AppRestaurant}
	secret, _ := e.enrol(c, "owner@example.test")
	for _, rest := range []struct {
		id   uuid.UUID
		role string
	}{{authRestA, "owner"}, {authRestB, "manager"}} {
		if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_enrolled' AND restaurant_id = $1 AND actor_role = $2
			AND payload = jsonb_build_object('user_kind', 'restaurant', 'role', $2::text)`, rest.id, rest.role); n != 1 {
			t.Errorf("auth.totp_enrolled in %s: %d", rest.role, n)
		}
	}
	for i := range 2 {
		e.nextStep()
		c = &cl{app: identity.AppRestaurant}
		rec, out := e.login(c, "owner@example.test", testPassword, nil)
		expect(t, "login", rec, http.StatusOK, "")
		if out.MFA != identity.MFARequired {
			t.Fatalf("login %d: mfa %q", i, out.MFA)
		}
		expect(t, "locale before the code", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusUnauthorized, "mfa_required")
		expect(t, "verify", e.verify(c, map[string]any{"code": e.code(secret)}), http.StatusOK, "")
		expect(t, "locale after the code", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusNoContent, "")
		expect(t, "verify again", e.send(c, http.MethodPost, pathVerify, map[string]any{"code": e.code(secret)}), http.StatusConflict, "mfa_verified")
	}
}

func TestNotEnrolledRestaurantUserLogsInWithPassword(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, out := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	if out.MFA != identity.MFANone {
		t.Fatalf("mfa: %q", out.MFA)
	}
	expect(t, "locale", e.send(c, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusNoContent, "")
	expect(t, "verify without a factor", e.send(c, http.MethodPost, pathVerify, map[string]any{"code": "123456"}), http.StatusConflict, "factor_not_enrolled")
	expect(t, "confirm without an enrolment", e.send(c, http.MethodPost, pathConfirm, map[string]any{"code": "123456"}), http.StatusConflict, "enrolment_not_started")
}

// A password alone never replaces a factor: the enrolment is refused once one
// is enrolled, in both apps, also with a verified session.
func TestEnrolmentRefusedWhenFactorEnrolled(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	admin := &cl{app: identity.AppAdmin}
	secret, _ := e.enrol(admin, "staff@example.test")
	expect(t, "admin, verified", e.send(admin, http.MethodPost, pathEnrolment, nil), http.StatusConflict, "factor_enrolled")
	pre := &cl{app: identity.AppAdmin}
	e.login(pre, "staff@example.test", testPassword, nil)
	expect(t, "admin, waiting for the code", e.send(pre, http.MethodPost, pathEnrolment, nil), http.StatusConflict, "factor_enrolled")
	expect(t, "admin, confirm", e.send(pre, http.MethodPost, pathConfirm, map[string]any{"code": "123456"}), http.StatusConflict, "factor_enrolled")

	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	app := &cl{app: identity.AppRestaurant}
	e.enrol(app, "owner@example.test")
	expect(t, "app, verified", e.send(app, http.MethodPost, pathEnrolment, enrolmentBody(app)), http.StatusConflict, "factor_enrolled")
	pre = &cl{app: identity.AppRestaurant}
	e.login(pre, "owner@example.test", testPassword, nil)
	expect(t, "app, waiting for the code", e.send(pre, http.MethodPost, pathEnrolment, enrolmentBody(pre)), http.StatusUnauthorized, "mfa_required")

	var stored []byte
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT secret_encrypted FROM totp_factors f JOIN users u ON u.id = f.user_id WHERE u.email = 'staff@example.test'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if got, err := identity.DecryptSecret(e.keys, stored); err != nil || string(got) != string(secret) {
		t.Fatal("the enrolled secret was replaced")
	}
}

// Founder decision 2026-12-15: a restaurant user re-enters the current
// password to start an enrolment. A wrong one is the login's 401 and counts
// towards the account's limit; a right one releases its attempt.
func TestRestaurantEnrolmentNeedsCurrentPassword(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	rec, _ := e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	failures := func() int {
		return e.count(`SELECT count(*) FROM auth_failures WHERE key = $1`, identity.UserKey(u))
	}
	for name, body := range map[string]any{
		"no body":          nil,
		"empty object":     map[string]any{},
		"long password":    map[string]any{"current_password": strings.Repeat("p", 1025)},
		"unknown field":    map[string]any{"current_password": testPassword, "x": 1},
		"not a string":     map[string]any{"current_password": 1},
		"trailing data":    `{"current_password":"x"} {}`,
		"password is null": map[string]any{"current_password": nil},
	} {
		expect(t, name, e.send(c, http.MethodPost, pathEnrolment, body), http.StatusBadRequest, "invalid_request")
	}
	if n := failures(); n != 0 {
		t.Fatalf("a refused request counted: %d", n)
	}
	expect(t, "wrong password", e.send(c, http.MethodPost, pathEnrolment, map[string]any{"current_password": "not-the-password"}), http.StatusUnauthorized, "invalid_credentials")
	if n := failures(); n != 1 {
		t.Fatalf("a wrong password is not counted: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, u); n != 0 {
		t.Fatal("a wrong password started an enrolment")
	}
	secret, _ := e.startEnrolment(c)
	if n := failures(); n != 1 {
		t.Fatalf("a right password changed the count: %d", n)
	}
	rec, _ = e.confirm(c, e.code(secret))
	expect(t, "confirm", rec, http.StatusOK, "")
}

// Five wrong passwords at the enrolment lock the account: the right password
// is then refused at the enrolment and at the login.
func TestRestaurantEnrolmentPasswordThrottle(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	e.login(c, "owner@example.test", testPassword, nil)
	for i := range identity.MaxAccountFailures {
		expect(t, fmt.Sprintf("wrong password %d", i+1), e.send(c, http.MethodPost, pathEnrolment, map[string]any{"current_password": "not-the-password"}),
			http.StatusUnauthorized, "invalid_credentials")
	}
	expect(t, "right password once locked", e.send(c, http.MethodPost, pathEnrolment, enrolmentBody(c)), http.StatusTooManyRequests, "throttled")
	rec, _ := e.login(&cl{app: identity.AppRestaurant, remoteAddr: "198.51.100.5:1"}, "owner@example.test", testPassword, nil)
	expect(t, "login once locked", rec, http.StatusTooManyRequests, "throttled")
}

// An internal user enrols right after the password, with no body.
func TestAdminEnrolmentNeedsNoPassword(t *testing.T) {
	e := newAuthEnv(t)
	u := e.internalUser("staff@example.test", "support")
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	expect(t, "enrolment without a body", e.send(c, http.MethodPost, pathEnrolment, nil), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM auth_failures WHERE key = $1`, identity.UserKey(u)); n != 0 {
		t.Fatalf("the admin enrolment counted an attempt: %d", n)
	}
}

// The second factor issues a new session; the pre-MFA cookie stops working.
func TestVerifyRotatesSession(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	secret, _ := e.enrol(&cl{app: identity.AppAdmin}, "staff@example.test")
	e.nextStep()
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	old := *c
	expect(t, "verify", e.verify(c, map[string]any{"code": e.code(secret)}), http.StatusOK, "")
	if c.raw == old.raw || c.csrf == old.csrf {
		t.Fatal("verify kept the session token")
	}
	expect(t, "old cookie", e.send(&old, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	if e.mfaState(c) != identity.MFANone {
		t.Fatal("the new session is not verified")
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE token_hash = $1 AND mfa_verified_at IS NOT NULL`, identity.HashToken(c.raw)); n != 1 {
		t.Fatal("mfa_verified_at not set")
	}
	expect(t, "old csrf on the new session", e.send(&cl{app: c.app, raw: c.raw, csrf: old.csrf}, http.MethodPut, "/api/auth/me/ui-locale", putLocale), http.StatusForbidden, "csrf")
}

// End to end over the real route table: a session waiting for its second
// factor gets mfa_required on every route but the TOTP and session ones.
func TestPreMFASessionReachesOnlyTOTPEndpoints(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "platform_owner")
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.enrol(&cl{app: identity.AppRestaurant}, "owner@example.test")
	// An internal user with an enrolled factor (state required), next to the
	// one who still has to enrol (enrolment_required).
	e.enrolFactor(e.internalUser("enrolled@example.test", "support"))
	reachable := map[string]bool{
		"POST /api/auth/login": true, "POST /api/auth/logout": true, "GET /api/auth/session": true,
		"POST " + pathVerify: true, "POST " + pathEnrolment: true, "POST " + pathConfirm: true,
		// Public: the reset and invitation endpoints need no session (Tasks 10, 12).
		"POST /api/auth/password-reset": true, "POST /api/auth/password-reset/complete": true,
		"POST /api/auth/invitations/accept": true,
	}
	for _, tc := range []struct {
		app   identity.App
		email string
	}{{identity.AppAdmin, "staff@example.test"}, {identity.AppAdmin, "enrolled@example.test"},
		{identity.AppRestaurant, "owner@example.test"}} {
		rules := e.routesOf(tc.app)
		n := 0
		for key := range rules {
			method, pattern, _ := strings.Cut(key, " ")
			if reachable[key] {
				continue
			}
			c := &cl{app: tc.app}
			e.login(c, tc.email, testPassword, nil)
			path := strings.ReplaceAll(pattern, "{rid}", authRestA.String())
			expect(t, string(tc.app)+" "+key, e.send(c, method, path, map[string]any{}), http.StatusUnauthorized, "mfa_required")
			n++
		}
		if n == 0 {
			t.Errorf("%s: no protected route", tc.app)
		}
	}
	// The restaurant user with a factor reaches the enrolment only once
	// verified (then it is refused as enrolled); verify is open to it.
	c := &cl{app: identity.AppRestaurant}
	e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "app enrolment", e.send(c, http.MethodPost, pathEnrolment, enrolmentBody(c)), http.StatusUnauthorized, "mfa_required")
	expect(t, "app confirm", e.send(c, http.MethodPost, pathConfirm, map[string]any{"code": "123456"}), http.StatusUnauthorized, "mfa_required")
	expect(t, "app verify", e.send(c, http.MethodPost, pathVerify, map[string]any{"code": "12345x"}), http.StatusUnauthorized, "invalid_code")
}

// parallel serves the requests at once and checks each against the contract.
func (e *authEnv) parallel(reqs []func() (*http.Request, *httptest.ResponseRecorder)) []*httptest.ResponseRecorder {
	e.t.Helper()
	type result struct {
		req *http.Request
		rec *httptest.ResponseRecorder
	}
	results := make([]result, len(reqs))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, f := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req, rec := f()
			results[i] = result{req, rec}
		}()
	}
	close(start)
	wg.Wait()
	out := make([]*httptest.ResponseRecorder, len(results))
	for i, r := range results {
		openapitest.Check(e.t, r.req, r.rec)
		out[i] = r.rec
	}
	return out
}

func statuses(recs []*httptest.ResponseRecorder) map[int]int {
	m := map[int]int{}
	for _, r := range recs {
		m[r.Code]++
	}
	return m
}

// Two sessions use the same code at once: the step is claimed once.
func TestTOTPCodeWorksOnceConcurrently(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	secret, _ := e.enrol(&cl{app: identity.AppAdmin}, "staff@example.test")
	e.nextStep()
	a := &cl{app: identity.AppAdmin, remoteAddr: "192.0.2.21:1"}
	b := &cl{app: identity.AppAdmin, remoteAddr: "192.0.2.22:1"}
	e.login(a, "staff@example.test", testPassword, nil)
	e.login(b, "staff@example.test", testPassword, nil)
	code := e.code(secret)
	body := map[string]any{"code": code}
	recs := e.parallel([]func() (*http.Request, *httptest.ResponseRecorder){
		func() (*http.Request, *httptest.ResponseRecorder) {
			return e.serve(a, http.MethodPost, pathVerify, body)
		},
		func() (*http.Request, *httptest.ResponseRecorder) {
			return e.serve(b, http.MethodPost, pathVerify, body)
		},
	})
	if s := statuses(recs); s[http.StatusOK] != 1 || s[http.StatusUnauthorized] != 1 {
		t.Fatalf("statuses: %v", s)
	}
	for _, r := range recs {
		if r.Code == http.StatusUnauthorized && problemCode(r) != "invalid_code" {
			t.Fatalf("loser: %s", r.Body.String())
		}
	}
	// The same code later, in the same step, is a replay.
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	expect(t, "replay", e.send(c, http.MethodPost, pathVerify, body), http.StatusUnauthorized, "invalid_code")
}

func TestRecoveryCodeWorksOnceConcurrently(t *testing.T) {
	e := newAuthEnv(t)
	u := e.internalUser("staff@example.test", "support")
	_, codes := e.enrol(&cl{app: identity.AppAdmin}, "staff@example.test")
	a := &cl{app: identity.AppAdmin, remoteAddr: "192.0.2.21:1"}
	b := &cl{app: identity.AppAdmin, remoteAddr: "192.0.2.22:1"}
	e.login(a, "staff@example.test", testPassword, nil)
	e.login(b, "staff@example.test", testPassword, nil)
	// As typed: upper case, without hyphens.
	body := map[string]any{"recovery_code": strings.ToUpper(strings.ReplaceAll(codes[3], "-", ""))}
	recs := e.parallel([]func() (*http.Request, *httptest.ResponseRecorder){
		func() (*http.Request, *httptest.ResponseRecorder) {
			return e.serve(a, http.MethodPost, pathVerify, body)
		},
		func() (*http.Request, *httptest.ResponseRecorder) {
			return e.serve(b, http.MethodPost, pathVerify, body)
		},
	})
	if s := statuses(recs); s[http.StatusOK] != 1 || s[http.StatusUnauthorized] != 1 {
		t.Fatalf("statuses: %v", s)
	}
	if n := e.count(`SELECT count(*) FROM recovery_codes WHERE user_id = $1 AND used_at IS NOT NULL`, u); n != 1 {
		t.Fatalf("used codes: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.recovery_code_used' AND restaurant_id IS NULL
		AND actor_user_id = $1 AND payload = '{"remaining_codes": 9}'`, u); n != 1 {
		t.Fatalf("auth.recovery_code_used events: %d", n)
	}
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	expect(t, "used again", e.send(c, http.MethodPost, pathVerify, body), http.StatusUnauthorized, "invalid_code")
	expect(t, "another code", e.verify(c, map[string]any{"recovery_code": codes[4]}), http.StatusOK, "")
}

// A correct password never resets the second-factor failure count.
func TestPasswordSuccessDoesNotResetTOTPFailures(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	secret, _ := e.enrol(&cl{app: identity.AppAdmin}, "staff@example.test")
	e.nextStep()
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	for i := range identity.MaxAccountFailures - 1 {
		expect(t, fmt.Sprintf("wrong code %d", i+1), e.send(c, http.MethodPost, pathVerify, map[string]any{"code": e.wrongCode(secret)}), http.StatusUnauthorized, "invalid_code")
	}
	c = &cl{app: identity.AppAdmin}
	rec, _ := e.login(c, "staff@example.test", testPassword, nil)
	expect(t, "password login", rec, http.StatusOK, "")
	expect(t, "5th wrong code", e.send(c, http.MethodPost, pathVerify, map[string]any{"code": e.wrongCode(secret)}), http.StatusUnauthorized, "invalid_code")
	expect(t, "right code once locked", e.send(c, http.MethodPost, pathVerify, map[string]any{"code": e.code(secret)}), http.StatusTooManyRequests, "throttled")
	rec, _ = e.login(&cl{app: identity.AppAdmin}, "staff@example.test", testPassword, nil)
	expect(t, "password once locked", rec, http.StatusTooManyRequests, "throttled")
	if !strings.Contains(e.logs.String(), `"event":"auth.totp_failed"`) {
		t.Error("no auth.totp_failed log line")
	}
}

// Failed TOTP and recovery codes, mixed, lock the account for the password too.
func TestTOTPFailuresThrottle(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	secret, _ := e.enrol(&cl{app: identity.AppRestaurant}, "owner@example.test")
	e.nextStep()
	c := &cl{app: identity.AppRestaurant}
	e.login(c, "owner@example.test", testPassword, nil)
	for i := range identity.MaxAccountFailures {
		body := map[string]any{"code": e.wrongCode(secret)}
		if i%2 == 1 {
			body = map[string]any{"recovery_code": "aaaa-bbbb-cccc"}
		}
		expect(t, fmt.Sprintf("failure %d", i+1), e.send(c, http.MethodPost, pathVerify, body), http.StatusUnauthorized, "invalid_code")
	}
	rec, _ := e.login(&cl{app: identity.AppRestaurant, remoteAddr: "198.51.100.5:1"}, "owner@example.test", testPassword, nil)
	expect(t, "password", rec, http.StatusTooManyRequests, "throttled")
	for _, reason := range []string{"bad_code", "bad_recovery_code"} {
		if !strings.Contains(e.logs.String(), `"reason":"`+reason+`"`) {
			t.Errorf("no auth.totp_failed line with reason %s", reason)
		}
	}

	// After the lock, a completed login clears the account's failures.
	e.offset += identity.ThrottleWindow + time.Second
	c = &cl{app: identity.AppRestaurant}
	e.login(c, "owner@example.test", testPassword, nil)
	expect(t, "verify after the lock", e.verify(c, map[string]any{"code": e.code(secret)}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM auth_failures WHERE key = $1 OR key = $2`, identity.UserKey(u), "lock:"+identity.UserKey(u)); n != 0 {
		t.Errorf("account failures after a completed login: %d", n)
	}
}

// Recovery codes are returned by the confirmation only and stored as
// Argon2id hashes.
func TestRecoveryCodesShownOnce(t *testing.T) {
	e := newAuthEnv(t)
	u := e.internalUser("staff@example.test", "support")
	c := &cl{app: identity.AppAdmin}
	secret, codes := e.enrol(c, "staff@example.test")
	seen := map[string]bool{}
	for _, code := range codes {
		if len(code) != 14 || code[4] != '-' || code[9] != '-' || seen[code] {
			t.Fatalf("recovery code %q", code)
		}
		seen[code] = true
	}
	var bodies []string
	bodies = append(bodies, e.send(c, http.MethodGet, "/api/auth/session", nil).Body.String())
	bodies = append(bodies, e.send(c, http.MethodPost, pathEnrolment, nil).Body.String())
	e.nextStep()
	c2 := &cl{app: identity.AppAdmin}
	_, out := e.login(c2, "staff@example.test", testPassword, nil)
	bodies = append(bodies, fmt.Sprint(out))
	bodies = append(bodies, e.send(c2, http.MethodGet, "/api/auth/session", nil).Body.String())
	bodies = append(bodies, e.verify(c2, map[string]any{"code": e.code(secret)}).Body.String())
	bodies = append(bodies, e.send(c2, http.MethodGet, "/api/auth/session", nil).Body.String())
	for _, b := range append(bodies, e.logs.String()) {
		for _, code := range codes {
			if strings.Contains(b, code) || strings.Contains(b, strings.ReplaceAll(code, "-", "")) {
				t.Fatalf("a recovery code appears again: %s", b)
			}
		}
	}
	rows, err := e.d.Admin.Query(t.Context(), `SELECT code_hash FROM recovery_codes WHERE user_id = $1`, u)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(h, "$argon2id$") {
			t.Fatalf("stored code %q", h)
		}
		n++
	}
	if n != identity.RecoveryCodeCount {
		t.Fatalf("stored codes: %d", n)
	}
}

// Nothing secret reaches the logs: no TOTP secret, code or recovery code.
func TestTOTPLogsHaveNoSecrets(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	secret, enr := e.startEnrolment(c)
	code := e.code(secret)
	wrong := e.wrongCode(secret)
	e.send(c, http.MethodPost, pathConfirm, map[string]any{"code": wrong})
	e.confirm(c, code)
	logs := e.logs.String()
	for _, s := range []string{enr.SecretBase32, code, wrong, c.raw, c.csrf} {
		if strings.Contains(logs, s) {
			t.Fatalf("logs hold %q", s)
		}
	}
}

func TestTOTPRequestsAreBounded(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	c := &cl{app: identity.AppAdmin}
	e.login(c, "staff@example.test", testPassword, nil)
	for name, body := range map[string]any{
		"both":              map[string]any{"code": "123456", "recovery_code": "aaaa-bbbb-cccc"},
		"neither":           map[string]any{},
		"long code":         map[string]any{"code": strings.Repeat("1", 17)},
		"long recovery":     map[string]any{"recovery_code": strings.Repeat("a", 65)},
		"unknown field":     map[string]any{"code": "123456", "x": 1},
		"code not a string": map[string]any{"code": 123456},
	} {
		expect(t, "verify "+name, e.send(c, http.MethodPost, pathVerify, body), http.StatusBadRequest, "invalid_request")
	}
	expect(t, "confirm without code", e.send(c, http.MethodPost, pathConfirm, map[string]any{}), http.StatusBadRequest, "invalid_request")
}

// A stored secret that cannot be decrypted is a server error, not a failed
// code: no attempt is counted.
func TestUndecryptableSecretCountsNoAttempt(t *testing.T) {
	e := newAuthEnv(t)
	u := e.internalUser("staff@example.test", "support")
	e.enrolFactor(u)
	c := &cl{app: identity.AppAdmin}
	rec, out := e.login(c, "staff@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	if out.MFA != identity.MFARequired {
		t.Fatalf("mfa = %q", out.MFA)
	}
	// 500 is not in the contract, so the response is not checked against it.
	_, rec = e.serve(c, http.MethodPost, pathVerify, map[string]any{"code": "123456"})
	expect(t, "verify", rec, http.StatusInternalServerError, "")
	if n := e.count(`SELECT count(*) FROM auth_failures`); n != 0 {
		t.Fatalf("auth_failures rows after a decryption failure on verify: %d", n)
	}

	// The same on the confirmation of a pending factor.
	p := e.internalUser("pending@example.test", "support")
	e.exec(`INSERT INTO totp_factors (user_id, secret_encrypted) VALUES ($1, '\x00')`, p)
	pc := &cl{app: identity.AppAdmin}
	rec, _ = e.login(pc, "pending@example.test", testPassword, nil)
	expect(t, "login pending", rec, http.StatusOK, "")
	_, rec = e.serve(pc, http.MethodPost, pathConfirm, map[string]any{"code": "123456"})
	expect(t, "confirm", rec, http.StatusInternalServerError, "")
	if n := e.count(`SELECT count(*) FROM auth_failures`); n != 0 {
		t.Fatalf("auth_failures rows after a decryption failure on confirm: %d", n)
	}
}

// The log line of a verified second factor names the factor used.
func TestVerifyLogsTheFactor(t *testing.T) {
	e := newAuthEnv(t)
	e.internalUser("staff@example.test", "support")
	secret, codes := e.enrol(&cl{app: identity.AppAdmin}, "staff@example.test")
	e.nextStep()
	a := &cl{app: identity.AppAdmin}
	e.login(a, "staff@example.test", testPassword, nil)
	expect(t, "totp", e.verify(a, map[string]any{"code": e.code(secret)}), http.StatusOK, "")
	b := &cl{app: identity.AppAdmin}
	e.login(b, "staff@example.test", testPassword, nil)
	expect(t, "recovery", e.verify(b, map[string]any{"recovery_code": codes[0]}), http.StatusOK, "")
	logs := e.logs.String()
	for _, want := range []string{`"msg":"second factor verified"`, `"factor":"totp"`, `"factor":"recovery_code"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs lack %s", want)
		}
	}
	if strings.Contains(logs, `"recovery_code":`) {
		t.Error("the old boolean recovery_code key is still logged")
	}
}
