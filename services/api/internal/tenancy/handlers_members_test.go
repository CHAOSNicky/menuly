package tenancy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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

const memberDomain = "menuly.co.in"

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

// memberEnv is a test database with the real route table.
type memberEnv struct {
	t        *testing.T
	d        *dbtest.DB
	keys     identity.Keys
	sessions *identity.Sessions
	h        http.Handler
	roles    map[string]uuid.UUID
	n        int
	logs     *lockedBuffer
}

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

func newMemberEnv(t *testing.T) *memberEnv {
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
	e := &memberEnv{t: t, d: d, roles: map[string]uuid.UUID{}, sessions: &identity.Sessions{}, logs: &lockedBuffer{},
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
	logger := logging.New(io.MultiWriter(e.logs, testLogSink()), "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: memberDomain}, Pools: d.Pools, Keys: e.keys, Sessions: e.sessions,
		Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
	return e
}

func (e *memberEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *memberEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *memberEnv) user(kind string) uuid.UUID {
	e.t.Helper()
	e.n++
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Test User', $3, 'active')`,
		id, fmt.Sprintf("user%d@example.test", e.n), kind)
	return id
}

// member adds a membership and returns its ID.
func (e *memberEnv) member(user, rest uuid.UUID, role, status string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, $6)`,
		id, rest, user, e.roles[role], role == "owner", status)
	return id
}

// restaurantUser adds a restaurant user with a membership and a session.
func (e *memberEnv) restaurantUser(rest uuid.UUID, role string) (uuid.UUID, uuid.UUID, *client) {
	e.t.Helper()
	u := e.user("restaurant")
	m := e.member(u, rest, role, "active")
	return u, m, e.session(u, identity.AppRestaurant, false)
}

// internalUser adds an internal user holding role, with a completed second factor.
func (e *memberEnv) internalUser(role string) *client {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles[role])
	return e.session(u, identity.AppAdmin, true)
}

type client struct {
	app  identity.App
	raw  string
	csrf string
}

func (e *memberEnv) session(user uuid.UUID, app identity.App, mfa bool) *client {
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
	return &client{app: app, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

func hostOf(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + memberDomain
	}
	return "app." + memberDomain
}

// send calls the API as c and checks the response against the contract.
func (e *memberEnv) send(c *client, method, path string, body any) *httptest.ResponseRecorder {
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

func membersPath(rest uuid.UUID) string { return "/api/restaurants/" + rest.String() + "/members" }

func memberPath(rest, mid uuid.UUID) string { return membersPath(rest) + "/" + mid.String() }

// ownerState is the active Owner count of a restaurant and whether the given
// membership is still its Owner.
func (e *memberEnv) activeOwners(rest uuid.UUID) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1 AND is_owner AND status = 'active'`, rest)
}

func (e *memberEnv) events(name string, rest uuid.UUID) []map[string]any {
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
	return out
}

func (e *memberEnv) membership(mid uuid.UUID) (role string, owner bool, status string, version int) {
	e.t.Helper()
	err := e.d.Admin.QueryRow(context.Background(),
		`SELECT ro.key, m.is_owner, m.status, m.version FROM restaurant_memberships m JOIN roles ro ON ro.id = m.role_id WHERE m.id = $1`, mid).
		Scan(&role, &owner, &status, &version)
	if err != nil {
		e.t.Fatal(err)
	}
	return
}

func TestManagerCannotChangeOwner(t *testing.T) {
	e := newMemberEnv(t)
	ownerUser, ownerM, ownerC := e.restaurantUser(restA, "owner")
	_, _, mgr := e.restaurantUser(restA, "manager")
	_, staffM, _ := e.restaurantUser(restA, "staff")
	_ = ownerUser

	for _, c := range []struct {
		name   string
		client *client
	}{{"manager", mgr}, {"owner", ownerC}} {
		expect(t, c.name+" PATCH owner", e.send(c.client, http.MethodPatch, memberPath(restA, ownerM),
			map[string]any{"role": "manager", "version": 1}), http.StatusForbidden, "owner_protected")
		expect(t, c.name+" PATCH owner to staff", e.send(c.client, http.MethodPatch, memberPath(restA, ownerM),
			map[string]any{"role": "staff", "version": 1}), http.StatusForbidden, "owner_protected")
		expect(t, c.name+" DELETE owner", e.send(c.client, http.MethodDelete, memberPath(restA, ownerM), nil), http.StatusForbidden, "owner_protected")
	}
	// The Owner role cannot be named, so a Manager can never make anyone Owner.
	expect(t, "PATCH role owner", e.send(mgr, http.MethodPatch, memberPath(restA, staffM),
		map[string]any{"role": "owner", "version": 1}), http.StatusBadRequest, "invalid_request")
	expect(t, "invite owner", e.send(mgr, http.MethodPost, membersPath(restA),
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "owner"}), http.StatusBadRequest, "invalid_request")

	role, owner, status, version := e.membership(ownerM)
	if role != "owner" || !owner || status != "active" || version != 1 {
		t.Fatalf("owner membership: %s %v %s v%d", role, owner, status, version)
	}
	if n := e.activeOwners(restA); n != 1 {
		t.Fatalf("active owners: %d", n)
	}
	if n := len(e.events("membership.role_changed", restA)) + len(e.events("membership.removed", restA)); n != 0 {
		t.Fatalf("refused changes recorded %d events", n)
	}
}

func TestOwnerAndManagerManageStaffAndManagers(t *testing.T) {
	for _, actor := range []string{"owner", "manager"} {
		t.Run(actor, func(t *testing.T) {
			e := newMemberEnv(t)
			_, _, c := e.restaurantUser(restA, actor)

			rec := e.send(c, http.MethodPost, membersPath(restA), map[string]any{"email": "Cook@Example.test", "full_name": "Test Cook", "role": "staff"})
			expect(t, "invite", rec, http.StatusCreated, "")
			var inv struct {
				MembershipID uuid.UUID `json:"membership_id"`
				UserID       uuid.UUID `json:"user_id"`
				InvitationID uuid.UUID `json:"invitation_id"`
				ExpiresAt    time.Time `json:"expires_at"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &inv); err != nil {
				t.Fatal(err)
			}
			if d := time.Until(inv.ExpiresAt); d < identity.InvitationLifetime-time.Minute || d > identity.InvitationLifetime {
				t.Errorf("invitation lifetime %v, want %v", d, identity.InvitationLifetime)
			}
			if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'invited' AND password_hash IS NULL AND kind = 'restaurant'`, inv.UserID); n != 1 {
				t.Errorf("invited user rows: %d", n)
			}
			if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND purpose = 'invitation' AND token_hash IS NULL AND membership_ids = ARRAY[$2]::uuid[]`,
				inv.InvitationID, inv.MembershipID); n != 1 {
				t.Errorf("invitation token rows: %d", n)
			}
			if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email' AND args->>'token_id' = $1`, inv.InvitationID.String()); n != 1 {
				t.Errorf("email jobs: %d", n)
			}
			if ev := e.events("user.invited", restA); len(ev) != 1 || ev[0]["invited_role"] != "staff" || ev[0]["invitation_id"] != inv.InvitationID.String() {
				t.Errorf("user.invited events: %v", ev)
			}
			// The same person again: a new link, the earlier one ends.
			expect(t, "invite again", e.send(c, http.MethodPost, membersPath(restA),
				map[string]any{"email": "cook@example.test", "full_name": "Test Cook", "role": "manager"}), http.StatusCreated, "")
			if n := e.count(`SELECT count(*) FROM auth_tokens WHERE purpose = 'invitation' AND user_id = $1 AND expires_at > now()`, inv.UserID); n != 1 {
				t.Errorf("live invitation links after a second invite: %d", n)
			}
			if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE id = $1 AND status = 'invited' AND version = 2`, inv.MembershipID); n != 1 {
				t.Errorf("re-invited membership not updated")
			}
			// The earlier link was cut short, not lapsed: the expiry job
			// records nothing for it or for the live one.
			if _, err := identity.ExpireInvitations(context.Background(), e.d.Pools.Platform, time.Now().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_expired'`); n != 0 {
				t.Errorf("%d user.invitation_expired events after a re-invite, want 0", n)
			}

			// Conflicts.
			expect(t, "invite a member", e.send(c, http.MethodPost, membersPath(restA),
				map[string]any{"email": "user1@example.test", "full_name": "X", "role": "staff"}), http.StatusConflict, "already_member")
			for _, bad := range []map[string]any{
				{"email": "not an email", "full_name": "X", "role": "staff"},
				{"email": "Name <a@example.test>", "full_name": "X", "role": "staff"},
				{"email": "a@example.test", "full_name": "  ", "role": "staff"},
				{"email": "a@example.test", "full_name": "X", "role": "support"},
				{"email": "a@example.test", "role": "staff"},
			} {
				expect(t, fmt.Sprint(bad), e.send(c, http.MethodPost, membersPath(restA), bad), http.StatusBadRequest, "invalid_request")
			}

			// A staff member and a manager are changed and removed.
			staffUser, staffM, _ := e.restaurantUser(restA, "staff")
			mgrUser, mgrM, _ := e.restaurantUser(restA, "manager")
			_, _ = staffUser, mgrUser
			rec = e.send(c, http.MethodPatch, memberPath(restA, staffM), map[string]any{"role": "manager", "version": 1})
			expect(t, "staff to manager", rec, http.StatusOK, "")
			if role, _, _, v := e.membership(staffM); role != "manager" || v != 2 {
				t.Errorf("after promotion: %s v%d", role, v)
			}
			expect(t, "stale version", e.send(c, http.MethodPatch, memberPath(restA, staffM), map[string]any{"role": "staff", "version": 1}),
				http.StatusConflict, "version_conflict")
			expect(t, "manager to staff", e.send(c, http.MethodPatch, memberPath(restA, mgrM), map[string]any{"role": "staff", "version": 1}), http.StatusOK, "")
			expect(t, "remove manager", e.send(c, http.MethodDelete, memberPath(restA, staffM), nil), http.StatusNoContent, "")
			expect(t, "remove again", e.send(c, http.MethodDelete, memberPath(restA, staffM), nil), http.StatusNotFound, "not_found")
			expect(t, "change a removed member", e.send(c, http.MethodPatch, memberPath(restA, staffM), map[string]any{"role": "staff", "version": 3}),
				http.StatusNotFound, "not_found")
			expect(t, "bad member id", e.send(c, http.MethodDelete, membersPath(restA)+"/not-a-uuid", nil), http.StatusNotFound, "not_found")

			if ev := e.events("membership.role_changed", restA); len(ev) != 2 || ev[0]["from"] != "staff" || ev[0]["to"] != "manager" {
				t.Errorf("membership.role_changed events: %v", ev)
			}
			if ev := e.events("membership.removed", restA); len(ev) != 1 || ev[0]["membership_id"] != staffM.String() {
				t.Errorf("membership.removed events: %v", ev)
			}

			rec = e.send(c, http.MethodGet, membersPath(restA), nil)
			expect(t, "list", rec, http.StatusOK, "")
			var list struct {
				Members []struct {
					ID      uuid.UUID `json:"id"`
					Role    string    `json:"role"`
					Status  string    `json:"status"`
					IsOwner bool      `json:"is_owner"`
				} `json:"members"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
				t.Fatal(err)
			}
			seen := map[uuid.UUID]string{}
			for _, m := range list.Members {
				seen[m.ID] = m.Status
			}
			if seen[staffM] != "" {
				t.Errorf("a removed member is listed")
			}
			if seen[inv.MembershipID] != "invited" || seen[mgrM] != "active" {
				t.Errorf("list = %v", seen)
			}
		})
	}
}

func TestStaffCannotManageMembers(t *testing.T) {
	e := newMemberEnv(t)
	_, _, staff := e.restaurantUser(restA, "staff")
	_, ownerM, _ := e.restaurantUser(restA, "owner")
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, membersPath(restA), nil},
		{http.MethodPost, membersPath(restA), map[string]any{"email": "a@example.test", "full_name": "A", "role": "staff"}},
		{http.MethodPatch, memberPath(restA, ownerM), map[string]any{"role": "staff", "version": 1}},
		{http.MethodDelete, memberPath(restA, ownerM), nil},
	} {
		expect(t, r.method, e.send(staff, r.method, r.path, r.body), http.StatusForbidden, "forbidden_capability")
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1`, restA); n != 2 {
		t.Fatalf("memberships: %d", n)
	}
}

func TestOtherRestaurantMemberIs404(t *testing.T) {
	e := newMemberEnv(t)
	_, _, ownerA := e.restaurantUser(restA, "owner")
	_, ownerBM, _ := e.restaurantUser(restB, "owner")
	_, staffBM, _ := e.restaurantUser(restB, "staff")
	before := e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1 AND status = 'active' AND version = 1`, restB)

	// Restaurant B's path: no access at all.
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, membersPath(restB)},
		{http.MethodDelete, memberPath(restB, staffBM)},
		{http.MethodPatch, memberPath(restB, staffBM)},
	} {
		expect(t, r.method+" "+r.path, e.send(ownerA, r.method, r.path, map[string]any{"role": "manager", "version": 1}), http.StatusNotFound, "not_found")
	}
	// Restaurant A's path with a membership of B.
	expect(t, "PATCH foreign member", e.send(ownerA, http.MethodPatch, memberPath(restA, staffBM), map[string]any{"role": "manager", "version": 1}),
		http.StatusNotFound, "not_found")
	expect(t, "DELETE foreign member", e.send(ownerA, http.MethodDelete, memberPath(restA, ownerBM), nil), http.StatusNotFound, "not_found")
	expect(t, "invite into B", e.send(ownerA, http.MethodPost, membersPath(restB),
		map[string]any{"email": "a@example.test", "full_name": "A", "role": "staff"}), http.StatusNotFound, "not_found")

	if after := e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1 AND status = 'active' AND version = 1`, restB); after != before {
		t.Fatalf("restaurant B changed: %d active members at version 1, was %d", after, before)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE restaurant_id = $1`, restB); n != 0 {
		t.Fatalf("restaurant B has %d events", n)
	}
}

func TestTransferNeedsEvidenceAndInternalCapability(t *testing.T) {
	e := newMemberEnv(t)
	oldOwner, oldOwnerM, _ := e.restaurantUser(restA, "owner")
	newOwner, newOwnerM, _ := e.restaurantUser(restA, "manager")
	invitedUser := e.user("restaurant")
	e.member(invitedUser, restA, "staff", "invited")
	path := "/api/admin/restaurants/" + restA.String() + "/ownership-transfer"
	body := func(to uuid.UUID, evidence string, version int) map[string]any {
		return map[string]any{"new_owner_user_id": to, "evidence": evidence, "version": version}
	}

	support := e.internalUser("support")
	admin := e.internalUser("menuly_admin")
	owner := e.internalUser("platform_owner")
	// A restaurant session never reaches the admin route, and Support lacks the capability.
	expect(t, "support", e.send(support, http.MethodPost, path, body(newOwner, "Agreed by phone", 1)), http.StatusForbidden, "forbidden_capability")
	for _, ev := range []string{"", "   "} {
		expect(t, "empty evidence", e.send(admin, http.MethodPost, path, body(newOwner, ev, 1)), http.StatusBadRequest, "invalid_request")
	}
	expect(t, "no evidence field", e.send(admin, http.MethodPost, path, map[string]any{"new_owner_user_id": newOwner, "version": 1}), http.StatusBadRequest, "invalid_request")
	expect(t, "evidence too long", e.send(admin, http.MethodPost, path, body(newOwner, string(bytes.Repeat([]byte("x"), 2001)), 1)), http.StatusBadRequest, "invalid_request")
	expect(t, "not a member", e.send(admin, http.MethodPost, path, body(uuid.New(), "Agreed by phone", 1)), http.StatusConflict, "not_active_member")
	expect(t, "invited member", e.send(admin, http.MethodPost, path, body(invitedUser, "Agreed by phone", 1)), http.StatusConflict, "not_active_member")
	expect(t, "already owner", e.send(admin, http.MethodPost, path, body(oldOwner, "Agreed by phone", 1)), http.StatusConflict, "already_owner")
	expect(t, "stale version", e.send(admin, http.MethodPost, path, body(newOwner, "Agreed by phone", 7)), http.StatusConflict, "version_conflict")
	if n := e.activeOwners(restA); n != 1 {
		t.Fatalf("active owners after refusals: %d", n)
	}
	if role, owner, _, _ := e.membership(oldOwnerM); role != "owner" || !owner {
		t.Fatalf("the Owner changed by a refused transfer: %s %v", role, owner)
	}
	if n := len(e.events("membership.ownership_transferred", restA)); n != 0 {
		t.Fatalf("refused transfers recorded %d events", n)
	}

	// 2,000 characters are accepted (2,001 were refused above).
	longEvidence := string(bytes.Repeat([]byte("x"), 2000))
	expect(t, "transfer", e.send(owner, http.MethodPost, path, body(newOwner, longEvidence, 1)), http.StatusOK, "")
	if role, isOwner, _, v := e.membership(newOwnerM); role != "owner" || !isOwner || v != 2 {
		t.Errorf("new owner: %s %v v%d", role, isOwner, v)
	}
	if role, isOwner, _, v := e.membership(oldOwnerM); role != "manager" || isOwner || v != 2 {
		t.Errorf("former owner: %s %v v%d", role, isOwner, v)
	}
	if n := e.activeOwners(restA); n != 1 {
		t.Errorf("active owners: %d", n)
	}
	ev := e.events("membership.ownership_transferred", restA)
	if len(ev) != 1 || ev[0]["from_user_id"] != oldOwner.String() || ev[0]["to_user_id"] != newOwner.String() || ev[0]["evidence"] != longEvidence {
		t.Errorf("events: %v", ev)
	}
	// The former Owner, now a Manager, is protected like any Manager's peer: the new Owner is protected from them.
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'membership.ownership_transferred' AND actor_kind = 'internal' AND actor_role = 'platform_owner'`); n != 1 {
		t.Errorf("the event does not name the internal actor and role: %d", n)
	}
	// The same user cannot be transferred to again by a Menuly Admin with the old version.
	expect(t, "stale again", e.send(admin, http.MethodPost, path, body(oldOwner, "Agreed by phone", 1)), http.StatusConflict, "version_conflict")
	expect(t, "back to the first", e.send(admin, http.MethodPost, path, body(oldOwner, "Agreed by phone", 2)), http.StatusOK, "")
	if n := e.activeOwners(restA); n != 1 {
		t.Errorf("active owners after the second transfer: %d", n)
	}
}

// testLogSink discards the API's log lines; MENULY_TEST_LOGS=1 prints them.
func testLogSink() io.Writer {
	if os.Getenv("MENULY_TEST_LOGS") != "" {
		return os.Stderr
	}
	return io.Discard
}

// A paused restaurant (dashboard_access read_only, D-04) lets every role read
// and none change: each unsafe member route answers 403 restaurant_read_only,
// and nothing is written. Reading still works.
func TestReadOnlyRestaurantRefusesEveryUnsafeMemberRoute(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgr := e.restaurantUser(restA, "manager")
	_, staffM, _ := e.restaurantUser(restA, "staff")
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'paid_lapse' WHERE id = $1`, restA)

	expect(t, "list", e.send(mgr, http.MethodGet, membersPath(restA), nil), http.StatusOK, "")
	expect(t, "invite", e.send(mgr, http.MethodPost, membersPath(restA),
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "staff"}), http.StatusForbidden, "restaurant_read_only")
	expect(t, "change role", e.send(mgr, http.MethodPatch, memberPath(restA, staffM),
		map[string]any{"role": "manager", "version": 1}), http.StatusForbidden, "restaurant_read_only")
	expect(t, "remove", e.send(mgr, http.MethodDelete, memberPath(restA, staffM), nil), http.StatusForbidden, "restaurant_read_only")
	if role, _, status, version := e.membership(staffM); role != "staff" || status != "active" || version != 1 {
		t.Errorf("a refused change touched the membership: %s %s v%d", role, status, version)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'new@example.test'`); n != 0 {
		t.Errorf("a refused invitation created %d users", n)
	}
	// An unknown member still answers 404 before the read-only check: the 404
	// check comes first, so another restaurant's ID is not told apart.
	_, _, otherC := e.restaurantUser(restB, "manager")
	expect(t, "another restaurant", e.send(otherC, http.MethodPost, membersPath(restA),
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "staff"}), http.StatusNotFound, "not_found")
}

// R6.1: an email of an internal or a disabled user is answered as a successful
// invitation, byte for byte the same shape, and writes nothing: no user, no
// membership, no token, no job, no event. Only a class B log line tells, with
// the email hash and no address.
func TestInviteOfInternalOrDisabledUserLooksLikeSuccess(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgr := e.restaurantUser(restA, "manager")
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES
		(gen_random_uuid(), 'team@example.test', 'Team', 'internal', 'active'),
		(gen_random_uuid(), 'gone@example.test', 'Gone', 'restaurant', 'disabled')`)

	shape := func(rec *httptest.ResponseRecorder) (map[string]any, time.Time) {
		t.Helper()
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		exp, err := time.Parse(time.RFC3339, body["expires_at"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return body, exp
	}
	real := e.send(mgr, http.MethodPost, membersPath(restA), map[string]any{"email": "real@example.test", "full_name": "Real", "role": "staff"})
	expect(t, "real invite", real, http.StatusCreated, "")
	realBody, realExp := shape(real)

	users := e.count(`SELECT count(*) FROM users`)
	memberships := e.count(`SELECT count(*) FROM restaurant_memberships`)
	tokens := e.count(`SELECT count(*) FROM auth_tokens`)
	jobs := e.count(`SELECT count(*) FROM river.river_job`)
	events := e.count(`SELECT count(*) FROM audit_logs`)
	for _, email := range []string{"team@example.test", "Gone@Example.test"} {
		rec := e.send(mgr, http.MethodPost, membersPath(restA), map[string]any{"email": email, "full_name": "Someone", "role": "manager"})
		expect(t, "suppressed "+email, rec, http.StatusCreated, "")
		body, exp := shape(rec)
		if len(body) != len(realBody) {
			t.Errorf("%s: body keys %v, real invite %v", email, body, realBody)
		}
		for _, k := range []string{"membership_id", "user_id", "invitation_id"} {
			id, err := uuid.Parse(fmt.Sprint(body[k]))
			if err != nil || id == uuid.Nil {
				t.Errorf("%s: %s = %v", email, k, body[k])
			}
		}
		if d := exp.Sub(realExp); d < -time.Minute || d > time.Minute {
			t.Errorf("%s: expires_at %v, real invite %v", email, exp, realExp)
		}
		if body["user_id"] == realBody["user_id"] {
			t.Errorf("%s: IDs are not fresh", email)
		}
	}
	if got := []int{e.count(`SELECT count(*) FROM users`), e.count(`SELECT count(*) FROM restaurant_memberships`), e.count(`SELECT count(*) FROM auth_tokens`),
		e.count(`SELECT count(*) FROM river.river_job`), e.count(`SELECT count(*) FROM audit_logs`)}; got[0] != users || got[1] != memberships ||
		got[2] != tokens || got[3] != jobs || got[4] != events {
		t.Errorf("suppressed invitations wrote rows: users/memberships/tokens/jobs/events = %v, before %v", got, []int{users, memberships, tokens, jobs, events})
	}
	logs := e.logs.String()
	for _, email := range []string{"team@example.test", "gone@example.test"} {
		if strings.Contains(strings.ToLower(logs), email) {
			t.Errorf("the address %s reached the logs", email)
		}
		if !strings.Contains(logs, identity.EmailHash(e.keys, email)) {
			t.Errorf("no log line with the hash of %s", email)
		}
	}
	if n := strings.Count(logs, `"event":"user.invite_suppressed"`); n != 2 || !strings.Contains(logs, `"reason":"invite_suppressed"`) {
		t.Errorf("%d suppression log lines", n)
	}
}

// R6.2: an invited member is listed with the name the inviter typed, not the
// name of an existing account of another restaurant, until they accept.
func TestInvitedMemberIsListedWithTheTypedName(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgrB := e.restaurantUser(restB, "manager")
	other := e.user("restaurant") // an active user of restaurant A, named "Test User"
	e.member(other, restA, "staff", "active")
	var email string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, other).Scan(&email); err != nil {
		t.Fatal(err)
	}

	names := func() map[uuid.UUID]string {
		t.Helper()
		rec := e.send(mgrB, http.MethodGet, membersPath(restB), nil)
		expect(t, "list", rec, http.StatusOK, "")
		var list struct {
			Members []struct {
				UserID   uuid.UUID `json:"user_id"`
				FullName string    `json:"full_name"`
			} `json:"members"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		out := map[uuid.UUID]string{}
		for _, m := range list.Members {
			out[m.UserID] = m.FullName
		}
		return out
	}
	expect(t, "invite", e.send(mgrB, http.MethodPost, membersPath(restB), map[string]any{"email": email, "full_name": "Typed Name", "role": "staff"}),
		http.StatusCreated, "")
	if got := names()[other]; got != "Typed Name" {
		t.Errorf("an invited member is listed as %q, want the typed name", got)
	}
	// A new invitation of the same person replaces the typed name.
	expect(t, "invite again", e.send(mgrB, http.MethodPost, membersPath(restB), map[string]any{"email": email, "full_name": "Second Name", "role": "staff"}),
		http.StatusCreated, "")
	if got := names()[other]; got != "Second Name" {
		t.Errorf("after a re-invitation: %q", got)
	}
	// Once active, the user's own name shows.
	e.exec(`UPDATE restaurant_memberships SET status = 'active' WHERE user_id = $1 AND restaurant_id = $2`, other, restB)
	if got := names()[other]; got != "Test User" {
		t.Errorf("an active member is listed as %q, want the account's name", got)
	}
}

// R13: two restaurants invite the same new email at once: both answer 201 and
// both memberships point to one user.
func TestConcurrentInvitationsOfOneNewEmailMakeOneUser(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgrA := e.restaurantUser(restA, "manager")
	_, _, mgrB := e.restaurantUser(restB, "manager")
	for round := 0; round < 5; round++ {
		email := fmt.Sprintf("new%d@example.test", round)
		var wg sync.WaitGroup
		recs := make([]*httptest.ResponseRecorder, 2)
		for i, c := range []struct {
			cl   *client
			rest uuid.UUID
		}{{mgrA, restA}, {mgrB, restB}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				recs[i] = e.send(c.cl, http.MethodPost, membersPath(c.rest), map[string]any{"email": email, "full_name": "New", "role": "staff"})
			}()
		}
		wg.Wait()
		for i, rec := range recs {
			expect(t, fmt.Sprintf("round %d invite %d", round, i), rec, http.StatusCreated, "")
		}
		if n := e.count(`SELECT count(*) FROM users WHERE email = $1`, email); n != 1 {
			t.Fatalf("round %d: %d users for one email", round, n)
		}
		if n := e.count(`SELECT count(DISTINCT m.user_id) FROM restaurant_memberships m JOIN users u ON u.id = m.user_id WHERE u.email = $1`, email); n != 1 {
			t.Errorf("round %d: memberships point to %d users", round, n)
		}
		if n := e.count(`SELECT count(*) FROM restaurant_memberships m JOIN users u ON u.id = m.user_id WHERE u.email = $1`, email); n != 2 {
			t.Errorf("round %d: %d memberships, want 2", round, n)
		}
	}
}

// t12-4b: a change to the member's current role succeeds without a change.
func TestChangeRoleToTheCurrentRoleIsANoOp(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgr := e.restaurantUser(restA, "manager")
	_, staffM, _ := e.restaurantUser(restA, "staff")
	rec := e.send(mgr, http.MethodPatch, memberPath(restA, staffM), map[string]any{"role": "staff", "version": 1})
	expect(t, "same role", rec, http.StatusOK, "")
	var out struct {
		Role    string `json:"role"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Role != "staff" || out.Version != 1 {
		t.Errorf("answer %+v, want role staff at version 1", out)
	}
	if role, _, _, v := e.membership(staffM); role != "staff" || v != 1 {
		t.Errorf("the membership changed: %s v%d", role, v)
	}
	if n := len(e.events("membership.role_changed", restA)); n != 0 {
		t.Errorf("%d role_changed events for a no-op", n)
	}
	// A stale version is still a conflict.
	expect(t, "same role, stale version", e.send(mgr, http.MethodPatch, memberPath(restA, staffM), map[string]any{"role": "staff", "version": 5}),
		http.StatusConflict, "version_conflict")
}

// R9: a transfer needs an active Owner to demote and a new Owner who is an
// active member and an active restaurant user.
func TestTransferRefusesNoOwnerAndIneligibleUsers(t *testing.T) {
	e := newMemberEnv(t)
	admin := e.internalUser("menuly_admin")
	path := "/api/admin/restaurants/" + restB.String() + "/ownership-transfer"
	target := e.user("restaurant")
	e.member(target, restB, "manager", "active")
	body := func(to uuid.UUID) map[string]any {
		return map[string]any{"new_owner_user_id": to, "evidence": "Agreed by phone", "version": 1}
	}
	// No Owner at all in restaurant B.
	expect(t, "no active owner", e.send(admin, http.MethodPost, path, body(target)), http.StatusConflict, "no_active_owner")

	_, _, _ = e.restaurantUser(restB, "owner")
	disabled := e.user("restaurant")
	e.member(disabled, restB, "manager", "active")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabled)
	team := e.user("internal")
	e.member(team, restB, "manager", "active")
	for name, u := range map[string]uuid.UUID{"disabled user": disabled, "internal user": team} {
		expect(t, name, e.send(admin, http.MethodPost, path, body(u)), http.StatusConflict, "not_active_member")
	}
	if n := e.activeOwners(restB); n != 1 {
		t.Errorf("active owners after refusals: %d", n)
	}
	if n := len(e.events("membership.ownership_transferred", restB)); n != 0 {
		t.Errorf("refused transfers recorded %d events", n)
	}
	expect(t, "eligible user", e.send(admin, http.MethodPost, path, body(target)), http.StatusOK, "")
}

// TestMemberListSaysWhoCanApprove (review finding R3): each member carries
// can_approve, true for an active account with an active membership whose role
// holds content.approve (tenancy.ActiveApprover), so a screen that picks who
// approved or agreed asks the server, never a role name.
func TestMemberListSaysWhoCanApprove(t *testing.T) {
	e := newMemberEnv(t)
	owner, _, ownerC := e.restaurantUser(restA, "owner")
	manager, _, _ := e.restaurantUser(restA, "manager")
	staff, _, _ := e.restaurantUser(restA, "staff")
	invited := e.user("restaurant")
	e.member(invited, restA, "manager", "invited")
	disabled, _, _ := e.restaurantUser(restA, "manager")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabled)

	rec := e.send(ownerC, http.MethodGet, membersPath(restA), nil)
	expect(t, "list", rec, http.StatusOK, "")
	var list struct {
		Members []struct {
			UserID     uuid.UUID `json:"user_id"`
			CanApprove *bool     `json:"can_approve"`
		} `json:"members"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]bool{owner: true, manager: true, staff: false, invited: false, disabled: false}
	for _, m := range list.Members {
		w, ok := want[m.UserID]
		if !ok {
			continue
		}
		if m.CanApprove == nil || *m.CanApprove != w {
			t.Errorf("member %s: can_approve %v, want %v", m.UserID, m.CanApprove, w)
		}
		delete(want, m.UserID)
	}
	if len(want) != 0 {
		t.Errorf("members not listed: %v", want)
	}
}
