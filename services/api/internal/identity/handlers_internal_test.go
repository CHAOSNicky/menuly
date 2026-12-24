package identity_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

var adminInviteLinkRe = regexp.MustCompile(`https://admin\.menuly\.co\.in/invite#token=([A-Za-z0-9_-]{43})`)

const internalUsersPath = "/api/admin/internal-users"

// adminSession gives an internal user a session with the second factor
// completed, as the access middleware sees it.
func (e *authEnv) adminSession(user uuid.UUID) *cl {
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
	return &cl{app: identity.AppAdmin, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

// staffMember adds an active internal user holding role, with a complete session.
func (e *authEnv) staffMember(email, role string) (uuid.UUID, *cl) {
	e.t.Helper()
	u := e.internalUser(email, role)
	return u, e.adminSession(u)
}

func (e *authEnv) userPath(id uuid.UUID, suffix string) string {
	return "/api/admin/internal-users/" + id.String() + suffix
}

func (e *authEnv) platformEvents(name string) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM audit_logs WHERE event_name = $1 AND restaurant_id IS NULL AND source_app = 'admin'`, name)
}

func TestOnlyPlatformOwnerManagesInternalUsers(t *testing.T) {
	e := newAuthEnv(t)
	_, owner := e.staffMember("owner@example.test", "platform_owner")
	admin := e.internalUser("admin@example.test", "menuly_admin")
	adminC := e.adminSession(admin)
	target := e.internalUser("target@example.test", "support")

	calls := []struct {
		name, method, path string
		body               any
	}{
		{"list", http.MethodGet, internalUsersPath, nil},
		{"invite", http.MethodPost, internalUsersPath, map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "support"}},
		{"roles", http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{"photographer"}}},
		{"disable", http.MethodPost, e.userPath(target, "/disable"), map[string]any{}},
		{"totp reset", http.MethodPost, "/api/admin/users/" + target.String() + "/totp-reset", map[string]any{"verification_method": "video_call"}},
	}
	for _, c := range calls {
		expect(t, c.name+" as Menuly Admin", e.send(adminC, c.method, c.path, c.body), http.StatusForbidden, "forbidden_capability")
		// A restaurant dashboard session never reaches the admin routes.
		if rec := e.send(&cl{app: identity.AppRestaurant}, c.method, c.path, c.body); rec.Code != http.StatusNotFound {
			t.Errorf("%s on app.: %d", c.name, rec.Code)
		}
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'new@example.test'`); n != 0 {
		t.Error("a Menuly Admin invited a user")
	}
	rec := e.send(owner, http.MethodGet, internalUsersPath, nil)
	expect(t, "list as Platform Owner", rec, http.StatusOK, "")
	for _, want := range []string{"owner@example.test", "admin@example.test", "target@example.test", `"roles":["support"]`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("list lacks %s: %s", want, rec.Body.String())
		}
	}
}

// An internal invitation carries the language the inviter picked (D-139):
// stored on the new account, changed by inviting again before it is accepted.
func TestInternalInvitationLanguage(t *testing.T) {
	e := newAuthEnv(t)
	_, owner := e.staffMember("owner@example.test", "platform_owner")
	invite := func(email, locale string, status int, code string) {
		t.Helper()
		in := map[string]any{"email": email, "full_name": "New Person", "role": "support"}
		if locale != "" {
			in["ui_locale"] = locale
		}
		expect(t, email+" "+locale, e.send(owner, http.MethodPost, internalUsersPath, in), status, code)
	}
	for _, c := range []struct{ locale, want string }{{"hi", "hi"}, {"ta", "ta"}, {"", "ta"}} {
		invite("new@example.test", c.locale, http.StatusCreated, "")
		if n := e.count(`SELECT count(*) FROM users WHERE email = 'new@example.test' AND ui_locale = $1`, c.want); n != 1 {
			t.Errorf("after inviting with %q the language is not %s", c.locale, c.want)
		}
	}
	invite("plain@example.test", "", http.StatusCreated, "")
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'plain@example.test' AND ui_locale = 'en'`); n != 1 {
		t.Error("an account without a picked language is not English")
	}
	invite("other@example.test", "fr", http.StatusUnprocessableEntity, "validation")
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'other@example.test'`); n != 0 {
		t.Error("a refused invitation created a user")
	}
}

func TestCannotLeaveFewerThanTwoPlatformOwners(t *testing.T) {
	e := newAuthEnv(t)
	_, p1 := e.staffMember("owner1@example.test", "platform_owner")
	p2 := e.internalUser("owner2@example.test", "platform_owner")

	expect(t, "demote with two", e.send(p1, http.MethodPut, e.userPath(p2, "/roles"), map[string]any{"roles": []string{"menuly_admin"}}),
		http.StatusConflict, "platform_owner_minimum")
	expect(t, "disable with two", e.send(p1, http.MethodPost, e.userPath(p2, "/disable"), map[string]any{}),
		http.StatusConflict, "platform_owner_minimum")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'active'`, p2); n != 1 {
		t.Fatal("the refused disable changed the user")
	}
	// Keeping the role while adding another is not a demotion.
	expect(t, "add a role", e.send(p1, http.MethodPut, e.userPath(p2, "/roles"), map[string]any{"roles": []string{"platform_owner", "support"}}),
		http.StatusNoContent, "")

	// An invited Platform Owner does not count: only active ones do.
	p3 := e.user("owner3@example.test", "internal", "invited")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, p3, e.roles["platform_owner"])
	expect(t, "demote with two active and one invited", e.send(p1, http.MethodPut, e.userPath(p2, "/roles"), map[string]any{"roles": []string{"support"}}),
		http.StatusConflict, "platform_owner_minimum")

	// With three active, one may go.
	e.exec(`UPDATE users SET status = 'active' WHERE id = $1`, p3)
	expect(t, "demote with three", e.send(p1, http.MethodPut, e.userPath(p2, "/roles"), map[string]any{"roles": []string{"support"}}),
		http.StatusNoContent, "")
	// Back to two: the next one is refused again.
	expect(t, "disable with two again", e.send(p1, http.MethodPost, e.userPath(p3, "/disable"), map[string]any{}),
		http.StatusConflict, "platform_owner_minimum")
}

// D-50: parallel demotions and disables never leave fewer than two active
// Platform Owners.
func TestPlatformOwnerMinimumHoldsUnderConcurrency(t *testing.T) {
	e := newAuthEnv(t)
	_, p1 := e.staffMember("owner1@example.test", "platform_owner")
	var targets []uuid.UUID
	for i := 2; i <= 6; i++ {
		targets = append(targets, e.internalUser(fmt.Sprintf("owner%d@example.test", i), "platform_owner"))
	}
	var wg sync.WaitGroup
	codes := make([]int, len(targets))
	reqs := make([]*http.Request, len(targets))
	recs := make([]*httptest.ResponseRecorder, len(targets))
	for i, id := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				reqs[i], recs[i] = e.serve(p1, http.MethodPut, e.userPath(id, "/roles"), map[string]any{"roles": []string{"support"}})
			} else {
				reqs[i], recs[i] = e.serve(p1, http.MethodPost, e.userPath(id, "/disable"), map[string]any{})
			}
		}()
	}
	wg.Wait()
	for i := range recs {
		openapitest.Check(t, reqs[i], recs[i]) // the contract covers the refusals too
		codes[i] = recs[i].Code
	}
	// Six active Platform Owners: exactly four may go.
	ok, refused := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusNoContent:
			ok++
		case http.StatusConflict:
			refused++
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if left := e.count(`SELECT count(DISTINCT u.id) FROM users u JOIN internal_role_assignments a ON a.user_id = u.id
		JOIN roles r ON r.id = a.role_id JOIN role_capabilities c ON c.role_id = r.id
		WHERE u.status = 'active' AND c.capability = 'internal.users.manage'`); left != 2 {
		t.Fatalf("%d active Platform Owners left (ok %d, refused %d), want 2", left, ok, refused)
	}
	if ok != 4 || refused != 1 {
		// Five targets, four removals fit: the fifth is refused.
		t.Errorf("ok %d refused %d, want 4 and 1", ok, refused)
	}
}

func TestRoleChangeAndDisableRecordEvents(t *testing.T) {
	e := newAuthEnv(t)
	owner, oc := e.staffMember("owner@example.test", "platform_owner")
	target := e.internalUser("target@example.test", "support")
	tc1, tc2 := e.adminSession(target), e.adminSession(target)

	expect(t, "unknown role", e.send(oc, http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{"nonesuch"}}),
		http.StatusUnprocessableEntity, "validation")
	expect(t, "restaurant role", e.send(oc, http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{"owner"}}),
		http.StatusUnprocessableEntity, "validation")
	expect(t, "no role", e.send(oc, http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{}}),
		http.StatusUnprocessableEntity, "validation")
	expect(t, "unknown user", e.send(oc, http.MethodPut, e.userPath(uuid.New(), "/roles"), map[string]any{"roles": []string{"support"}}),
		http.StatusNotFound, "not_found")

	expect(t, "change roles", e.send(oc, http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{"photographer", "support"}}),
		http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.internal_roles_changed' AND restaurant_id IS NULL
		AND source_app = 'admin' AND actor_user_id = $1 AND actor_role = 'platform_owner' AND target_id = $2
		AND payload = '{"from":["support"],"to":["photographer","support"]}'`, owner, target); n != 1 {
		t.Errorf("user.internal_roles_changed recorded %d times", n)
	}
	// The same roles again change nothing and record nothing.
	expect(t, "same roles", e.send(oc, http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{"support", "photographer"}}),
		http.StatusNoContent, "")
	if n := e.platformEvents("user.internal_roles_changed"); n != 1 {
		t.Errorf("a no-op change recorded an event: %d", n)
	}

	expect(t, "disable", e.send(oc, http.MethodPost, e.userPath(target, "/disable"), map[string]any{}), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'disabled'`, target); n != 1 {
		t.Error("user not disabled")
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, target); n != 0 {
		t.Errorf("%d live sessions of a disabled user", n)
	}
	for _, c := range []*cl{tc1, tc2} {
		expect(t, "revoked session", e.send(c, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.disabled' AND restaurant_id IS NULL AND source_app = 'admin'
		AND actor_user_id = $1 AND target_id = $2 AND payload = '{}'`, owner, target); n != 1 {
		t.Errorf("user.disabled recorded %d times", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND restaurant_id IS NULL
		AND target_id = $1 AND payload = '{"reason":"user_disabled"}'`, target); n != 1 {
		t.Errorf("auth.session_revoked recorded %d times", n)
	}
	if rec, _ := e.login(&cl{app: identity.AppAdmin}, "target@example.test", testPassword, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("a disabled user logged in: %d", rec.Code)
	}
	expect(t, "disable again", e.send(oc, http.MethodPost, e.userPath(target, "/disable"), map[string]any{}), http.StatusConflict, "already_disabled")
	expect(t, "roles of a disabled user", e.send(oc, http.MethodPut, e.userPath(target, "/roles"), map[string]any{"roles": []string{"support"}}),
		http.StatusConflict, "already_disabled")
	// A restaurant user is not an internal user.
	r := e.user("cook@example.test", "restaurant", "active")
	expect(t, "disable a restaurant user", e.send(oc, http.MethodPost, e.userPath(r, "/disable"), map[string]any{}), http.StatusNotFound, "not_found")
}

func TestTOTPResetRevokesSessionsAndForcesEnrolment(t *testing.T) {
	e := newAuthEnv(t)
	owner, oc := e.staffMember("owner@example.test", "platform_owner")
	target := e.internalUser("target@example.test", "support")
	e.enrolFactor(target)
	e.exec(`INSERT INTO recovery_codes (id, user_id, code_hash) VALUES ($1, $2, 'x'), ($3, $2, 'y')`, uuid.New(), target, uuid.New())
	tc := e.adminSession(target)
	if e.mfaState(tc) != identity.MFANone {
		t.Fatal("fixture session is not complete")
	}

	path := "/api/admin/users/" + target.String() + "/totp-reset"
	expect(t, "reset", e.send(oc, http.MethodPost, path, map[string]any{"verification_method": "in_person"}), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, target) + e.count(`SELECT count(*) FROM recovery_codes WHERE user_id = $1`, target); n != 0 {
		t.Errorf("%d factor or recovery code rows left", n)
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, target); n != 0 {
		t.Errorf("%d live sessions after the reset", n)
	}
	expect(t, "old session", e.send(tc, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	// The next login is held until a new factor is enrolled.
	nc := &cl{app: identity.AppAdmin}
	rec, out := e.login(nc, "target@example.test", testPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	if out.MFA != identity.MFAEnrolmentRequired {
		t.Errorf("mfa after the reset = %q", out.MFA)
	}
	// The Platform Owner's own session is untouched.
	if e.mfaState(oc) != identity.MFANone {
		t.Error("the Platform Owner's session was revoked")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_reset' AND restaurant_id IS NULL AND source_app = 'admin'
		AND actor_user_id = $1 AND target_id = $2
		AND payload = jsonb_build_object('reset_by', $1::text, 'verification_method', 'in_person')`, owner, target); n != 1 {
		t.Errorf("auth.totp_reset recorded %d times", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND target_id = $1
		AND payload = '{"reason":"totp_reset"}'`, target); n != 1 {
		t.Errorf("auth.session_revoked recorded %d times", n)
	}

	// A restaurant user's optional factor is reset the same way (D-36).
	cook := e.user("cook@example.test", "restaurant", "active")
	e.enrolFactor(cook)
	expect(t, "reset a restaurant user", e.send(oc, http.MethodPost, "/api/admin/users/"+cook.String()+"/totp-reset",
		map[string]any{"verification_method": "phone_known_number"}), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, cook); n != 0 {
		t.Error("a restaurant user's factor was kept")
	}
	expect(t, "unknown user", e.send(oc, http.MethodPost, "/api/admin/users/"+uuid.NewString()+"/totp-reset",
		map[string]any{"verification_method": "phone_known_number"}), http.StatusNotFound, "not_found")
}

func TestCannotResetOwnFactor(t *testing.T) {
	e := newAuthEnv(t)
	owner, oc := e.staffMember("owner@example.test", "platform_owner")
	e.enrolFactor(owner)
	expect(t, "own reset", e.send(oc, http.MethodPost, "/api/admin/users/"+owner.String()+"/totp-reset",
		map[string]any{"verification_method": "video_call"}), http.StatusForbidden, "own_factor")
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, owner); n != 1 {
		t.Error("the refused reset removed the factor")
	}
	if n := e.platformEvents("auth.totp_reset"); n != 0 {
		t.Error("a refused reset recorded an event")
	}
}

func TestTOTPResetNeedsVerificationMethod(t *testing.T) {
	e := newAuthEnv(t)
	_, oc := e.staffMember("owner@example.test", "platform_owner")
	target := e.internalUser("target@example.test", "support")
	e.enrolFactor(target)
	path := "/api/admin/users/" + target.String() + "/totp-reset"
	for name, body := range map[string]any{
		"missing": map[string]any{}, "blank": map[string]any{"verification_method": ""},
		"free text":   map[string]any{"verification_method": "video call with photo ID"},
		"break glass": map[string]any{"verification_method": "break_glass"},
		"wrong case":  map[string]any{"verification_method": "Video_Call"},
	} {
		expect(t, name, e.send(oc, http.MethodPost, path, body), http.StatusBadRequest, "invalid_request")
	}
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, target); n != 1 {
		t.Error("a refused reset removed the factor")
	}
	// Each method of the closed set is accepted and recorded as sent.
	for _, m := range []string{"video_call", "in_person", "phone_known_number"} {
		u := e.internalUser(m+"@example.test", "support")
		e.enrolFactor(u)
		expect(t, m, e.send(oc, http.MethodPost, "/api/admin/users/"+u.String()+"/totp-reset", map[string]any{"verification_method": m}), http.StatusNoContent, "")
		if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_reset' AND target_id = $1 AND payload->>'verification_method' = $2`, u, m); n != 1 {
			t.Errorf("auth.totp_reset for %s recorded %d times", m, n)
		}
	}
}

func TestInviteInternalUserAcceptsAtAdmin(t *testing.T) {
	e := newAuthEnv(t)
	owner, oc := e.staffMember("owner@example.test", "platform_owner")

	expect(t, "unknown role", e.send(oc, http.MethodPost, internalUsersPath,
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "nonesuch"}), http.StatusUnprocessableEntity, "validation")
	expect(t, "restaurant role", e.send(oc, http.MethodPost, internalUsersPath,
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "owner"}), http.StatusUnprocessableEntity, "validation")
	expect(t, "bad email", e.send(oc, http.MethodPost, internalUsersPath,
		map[string]any{"email": "not an email", "full_name": "New Person", "role": "support"}), http.StatusBadRequest, "invalid_request")

	rec := e.send(oc, http.MethodPost, internalUsersPath,
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "support"})
	expect(t, "invite", rec, http.StatusCreated, "")
	var inv invitation
	decodeBody(t, rec, &inv)
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND kind = 'internal' AND status = 'invited' AND password_hash IS NULL`, inv.UserID); n != 1 {
		t.Fatal("the invited user was not created")
	}
	if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN roles r ON r.id = a.role_id
		WHERE a.user_id = $1 AND r.key = 'support' AND a.granted_by = $2`, inv.UserID, owner); n != 1 {
		t.Error("the role was not assigned")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invited' AND restaurant_id IS NULL AND source_app = 'admin'
		AND actor_user_id = $1 AND target_id = $2 AND payload->>'invited_role' = 'support' AND payload->>'invitation_id' = $3`,
		owner, inv.UserID, inv.InvitationID.String()); n != 1 {
		t.Error("user.invited not recorded")
	}

	// The email is in the account's language (English here), with the link at admin.
	var token string
	for _, m := range e.deliverMessages() {
		if l := adminInviteLinkRe.FindStringSubmatch(m.Text); l != nil {
			if m.To != "new@example.test" || strings.Contains(m.Text, "\n----\n") {
				t.Errorf("invitation to %q, second-language part %v", m.To, strings.Contains(m.Text, "\n----\n"))
			}
			token = l[1]
		}
	}
	if token == "" {
		t.Fatal("no invitation link was sent")
	}

	// A restaurant dashboard cannot accept an internal invitation.
	expect(t, "accept at app.", e.accept(map[string]any{"token": token, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	ac := &cl{app: identity.AppAdmin}
	expect(t, "no password", e.send(ac, http.MethodPost, "/api/auth/invitations/accept", map[string]any{"token": token}), http.StatusBadRequest, "invalid_request")
	expect(t, "accept at admin", e.send(ac, http.MethodPost, "/api/auth/invitations/accept",
		map[string]any{"token": token, "password": invitedPassword, "full_name": "Test Person"}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'active' AND password_hash IS NOT NULL AND full_name = 'Test Person'`, inv.UserID); n != 1 {
		t.Error("the user was not activated")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_accepted' AND restaurant_id IS NULL AND source_app = 'admin'
		AND actor_user_id = $1 AND actor_role = 'support'`, inv.UserID); n != 1 {
		t.Error("user.invitation_accepted not recorded")
	}
	expect(t, "token used twice", e.send(ac, http.MethodPost, "/api/auth/invitations/accept",
		map[string]any{"token": token, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")

	// The password leads to the mandatory enrolment (D-09).
	nc := &cl{app: identity.AppAdmin}
	lrec, out := e.login(nc, "new@example.test", invitedPassword, nil)
	expect(t, "login", lrec, http.StatusOK, "")
	if out.MFA != identity.MFAEnrolmentRequired {
		t.Errorf("mfa = %q, want enrolment_required", out.MFA)
	}
	if strings.Contains(e.logs.String(), token) || strings.Contains(e.logs.String(), invitedPassword) || strings.Contains(e.logs.String(), "new@example.test") {
		t.Error("a token, password or email reached the logs")
	}

	// An email already in use is refused; an invited one gets a new link.
	expect(t, "active email", e.send(oc, http.MethodPost, internalUsersPath,
		map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "support"}), http.StatusConflict, "email_unavailable")
	e.user("cook@example.test", "restaurant", "active")
	expect(t, "restaurant user's email", e.send(oc, http.MethodPost, internalUsersPath,
		map[string]any{"email": "cook@example.test", "full_name": "Cook", "role": "support"}), http.StatusConflict, "email_unavailable")
}

func TestRestaurantInvitationNeedsTheRestaurantDashboard(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	_, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	ac := &cl{app: identity.AppAdmin}
	expect(t, "accept at admin", e.send(ac, http.MethodPost, "/api/auth/invitations/accept",
		map[string]any{"token": token, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	expect(t, "accept at app.", e.accept(map[string]any{"token": token, "password": invitedPassword}), http.StatusOK, "")
}

func TestReinviteInvitedInternalUserStartsNewLink(t *testing.T) {
	e := newAuthEnv(t)
	_, oc := e.staffMember("owner@example.test", "platform_owner")
	body := map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "support"}
	expect(t, "first", e.send(oc, http.MethodPost, internalUsersPath, body), http.StatusCreated, "")
	first := e.deliverMessages()
	expect(t, "second", e.send(oc, http.MethodPost, internalUsersPath, body), http.StatusCreated, "")
	second := e.deliverMessages()
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("messages %d and %d", len(first), len(second))
	}
	old := adminInviteLinkRe.FindStringSubmatch(first[0].Text)[1]
	fresh := adminInviteLinkRe.FindStringSubmatch(second[0].Text)[1]
	ac := &cl{app: identity.AppAdmin}
	expect(t, "old link", e.send(ac, http.MethodPost, "/api/auth/invitations/accept", map[string]any{"token": old, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	expect(t, "new link", e.send(ac, http.MethodPost, "/api/auth/invitations/accept", map[string]any{"token": fresh, "password": invitedPassword}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN users u ON u.id = a.user_id WHERE u.email = 'new@example.test'`); n != 1 {
		t.Errorf("%d role assignments", n)
	}
}

// expireNow runs the expiry job a minute from now and returns how many
// user.invitation_expired events exist for the token ids.
func (e *authEnv) expireNow(ids ...uuid.UUID) int {
	e.t.Helper()
	if _, err := identity.ExpireInvitations(context.Background(), e.d.Pools.Platform, time.Now().Add(time.Minute)); err != nil {
		e.t.Fatal(err)
	}
	return e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_expired' AND payload->>'invitation_id' = ANY($1)`, uuidStrings(ids))
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

// An invitation cut short by a re-invite or by disabling the user never
// lapsed: the expiry job records nothing for it. A token that lapses on its
// own is recorded once.
func TestCutShortInternalInvitationsAreNotRecordedAsExpired(t *testing.T) {
	e := newAuthEnv(t)
	_, oc := e.staffMember("owner@example.test", "platform_owner")
	body := map[string]any{"email": "new@example.test", "full_name": "New Person", "role": "support"}
	expect(t, "first", e.send(oc, http.MethodPost, internalUsersPath, body), http.StatusCreated, "")
	expect(t, "second", e.send(oc, http.MethodPost, internalUsersPath, body), http.StatusCreated, "")
	var tokens []uuid.UUID
	rows, err := e.d.Admin.Query(context.Background(), `SELECT t.id FROM auth_tokens t JOIN users u ON u.id = t.user_id WHERE u.email = 'new@example.test' ORDER BY t.created_at`)
	if err != nil {
		t.Fatal(err)
	}
	if tokens, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil || len(tokens) != 2 {
		t.Fatalf("tokens %v, %v", tokens, err)
	}
	if n := e.expireNow(tokens[0], tokens[1]); n != 0 {
		t.Errorf("re-invite: %d events for live or replaced tokens, want 0", n)
	}
	var target uuid.UUID
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT id FROM users WHERE email = 'new@example.test'`).Scan(&target); err != nil {
		t.Fatal(err)
	}
	expect(t, "disable", e.send(oc, http.MethodPost, e.userPath(target, "/disable"), map[string]any{}), http.StatusNoContent, "")
	if n := e.expireNow(tokens[1]); n != 0 {
		t.Errorf("disable: %d events, want 0", n)
	}
	// A token that lapses on its own is recorded exactly once.
	lapsed := uuid.New()
	e.exec(`INSERT INTO auth_tokens (id, user_id, purpose, expires_at) VALUES ($1, $2, 'invitation', now() - interval '1 hour')`, lapsed, target)
	if n := e.expireNow(lapsed); n != 1 {
		t.Errorf("lapsed token: %d events, want 1", n)
	}
	if n := e.expireNow(lapsed); n != 1 {
		t.Errorf("lapsed token after a second run: %d events, want 1", n)
	}
}
