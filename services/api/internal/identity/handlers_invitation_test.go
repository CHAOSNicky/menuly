package identity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

var inviteLinkRe = regexp.MustCompile(`https://app\.menuly\.co\.in/invite#token=([A-Za-z0-9_-]{43})`)

// ownerClient logs in a new Owner of the restaurant.
func (e *authEnv) ownerClient(rest uuid.UUID, email string) *cl {
	e.t.Helper()
	u := e.user(email, "restaurant", "active")
	e.member(u, rest, "owner", "active")
	c := &cl{app: identity.AppRestaurant}
	if rec, _ := e.login(c, email, testPassword, nil); rec.Code != http.StatusOK {
		e.t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}
	return c
}

type invitation struct {
	MembershipID uuid.UUID `json:"membership_id"`
	UserID       uuid.UUID `json:"user_id"`
	InvitationID uuid.UUID `json:"invitation_id"`
}

// invite invites email as role and returns the invitation and the token of
// the email the worker sent.
func (e *authEnv) invite(c *cl, rest uuid.UUID, email, role string) (invitation, string) {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, "/api/restaurants/"+rest.String()+"/members",
		map[string]any{"email": email, "full_name": "Invited Person", "role": role})
	expect(e.t, "invite", rec, http.StatusCreated, "")
	var inv invitation
	decodeBody(e.t, rec, &inv)
	var token string
	for _, m := range e.deliverMessages() {
		if l := inviteLinkRe.FindStringSubmatch(m.Text); l != nil {
			if m.To != email {
				e.t.Fatalf("invitation sent to %q, want %q", m.To, email)
			}
			// No language picked: the email is English.
			if strings.Contains(m.Text, "\n----\n") || strings.Count(m.Text, "#token=") != 1 {
				e.t.Errorf("invitation has a second-language part: %q", m.Text)
			}
			token = l[1]
		}
	}
	if token == "" {
		e.t.Fatal("no invitation link was sent")
	}
	return inv, token
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
}

func (e *authEnv) accept(body map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.send(&cl{app: identity.AppRestaurant}, http.MethodPost, "/api/auth/invitations/accept", body)
}

const invitedPassword = "CHANGE_ME_invited_password"

func TestInvitationAcceptActivates(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	inv, token := e.invite(owner, authRestA, "cook@example.test", "staff")

	// A new user has no password yet and cannot log in.
	if rec, _ := e.login(&cl{app: identity.AppRestaurant}, "cook@example.test", invitedPassword, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login before accepting: %d", rec.Code)
	}
	// The password is required, and a short one is refused; neither uses the token.
	expect(t, "no password", e.accept(map[string]any{"token": token}), http.StatusBadRequest, "invalid_request")
	expect(t, "short password", e.accept(map[string]any{"token": token, "password": "short"}), http.StatusUnprocessableEntity, "validation")

	rec := e.accept(map[string]any{"token": token, "password": invitedPassword, "full_name": "Test Cook"})
	expect(t, "accept", rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"existing_account":false`) {
		t.Errorf("body %s", rec.Body.String())
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'active' AND password_hash IS NOT NULL AND email_verified_at IS NOT NULL AND full_name = 'Test Cook'`, inv.UserID); n != 1 {
		t.Errorf("user not activated")
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE id = $1 AND status = 'active' AND NOT is_owner AND version = 2`, inv.MembershipID); n != 1 {
		t.Errorf("membership not active")
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND used_at IS NOT NULL`, inv.InvitationID); n != 1 {
		t.Errorf("token not used")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_accepted' AND restaurant_id = $1 AND actor_user_id = $2
		AND actor_role = 'staff' AND payload->>'invitation_id' = $3 AND (payload->>'seconds_since_invite')::int >= 0`,
		authRestA, inv.UserID, inv.InvitationID.String()); n != 1 {
		t.Errorf("user.invitation_accepted not recorded")
	}
	// The user then logs in and sees the restaurant.
	c := &cl{app: identity.AppRestaurant}
	rec, _ = e.login(c, "cook@example.test", invitedPassword, nil)
	expect(t, "login", rec, http.StatusOK, "")
	if rec = e.send(c, http.MethodGet, "/api/auth/session", nil); !strings.Contains(rec.Body.String(), authRestA.String()) {
		t.Errorf("session lists no membership of the restaurant: %s", rec.Body.String())
	}
	if strings.Contains(e.logs.String(), token) || strings.Contains(e.logs.String(), invitedPassword) {
		t.Error("a token or password reached the logs")
	}
}

func TestInvitationExpiresAfter7Days(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	_, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	_, late := e.invite(owner, authRestA, "late@example.test", "manager")

	e.offset = identity.InvitationLifetime - time.Hour
	expect(t, "within 7 days", e.accept(map[string]any{"token": late, "password": invitedPassword}), http.StatusOK, "")
	e.offset = identity.InvitationLifetime + time.Minute
	expect(t, "after 7 days", e.accept(map[string]any{"token": token, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'cook@example.test' AND status = 'invited'`); n != 1 {
		t.Errorf("the expired invitation activated the user")
	}
}

func TestInvitationTokenWorksOnce(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	_, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	expect(t, "first", e.accept(map[string]any{"token": token, "password": invitedPassword}), http.StatusOK, "")
	expect(t, "second", e.accept(map[string]any{"token": token, "password": "CHANGE_ME_other_password"}), http.StatusBadRequest, "invalid_token")
	// The second use did not change the password.
	if rec, _ := e.login(&cl{app: identity.AppRestaurant}, "cook@example.test", invitedPassword, nil); rec.Code != http.StatusOK {
		t.Fatalf("login with the first password: %d", rec.Code)
	}

	// Ten uses at once: one wins.
	_, token2 := e.invite(owner, authRestA, "baker@example.test", "staff")
	var wg sync.WaitGroup
	codes := make(chan int, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := &cl{app: identity.AppRestaurant, remoteAddr: fmt.Sprintf("192.0.2.%d:40000", i+1)}
			_, rec := e.serve(c, http.MethodPost, "/api/auth/invitations/accept", map[string]any{"token": token2, "password": invitedPassword})
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	ok := 0
	for c := range codes {
		if c == http.StatusOK {
			ok++
		} else if c != http.StatusBadRequest {
			t.Errorf("status %d", c)
		}
	}
	if ok != 1 {
		t.Fatalf("%d concurrent uses succeeded, want 1", ok)
	}
}

func TestExistingUserAcceptsWithoutPassword(t *testing.T) {
	e := newAuthEnv(t)
	ownerB := e.ownerClient(authRestB, "owner-b@example.test")
	// An active user of restaurant A is invited to restaurant B.
	u := e.user("cook@example.test", "restaurant", "active")
	e.member(u, authRestA, "staff", "active")
	var before string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id = $1`, u).Scan(&before); err != nil {
		t.Fatal(err)
	}
	inv, token := e.invite(ownerB, authRestB, "cook@example.test", "manager")
	if inv.UserID != u {
		t.Fatalf("the invitation made a new user %s, want %s", inv.UserID, u)
	}
	rec := e.accept(map[string]any{"token": token, "password": "CHANGE_ME_ignored_password", "full_name": "Renamed"})
	expect(t, "accept", rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"existing_account":true`) {
		t.Errorf("body %s", rec.Body.String())
	}
	var after, name string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT password_hash, full_name FROM users WHERE id = $1`, u).Scan(&after, &name); err != nil {
		t.Fatal(err)
	}
	if after != before || name != "Test User" {
		t.Errorf("an invitation changed an existing account (password changed: %v, name %q)", after != before, name)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE user_id = $1 AND status = 'active'`, u); n != 2 {
		t.Errorf("active memberships: %d, want 2", n)
	}
	// The existing password still logs in.
	if rec, _ := e.login(&cl{app: identity.AppRestaurant}, "cook@example.test", testPassword, nil); rec.Code != http.StatusOK {
		t.Fatalf("login: %d", rec.Code)
	}
}

func TestInvitationOfRemovedMemberIsDead(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	inv, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	expect(t, "remove", e.send(owner, http.MethodDelete, "/api/restaurants/"+authRestA.String()+"/members/"+inv.MembershipID.String(), nil),
		http.StatusNoContent, "")
	expect(t, "accept", e.accept(map[string]any{"token": token, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'invited'`, inv.UserID); n != 1 {
		t.Errorf("a withdrawn invitation activated the user")
	}
}

func TestInvitationLinkFromNewInviteReplacesOld(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	_, first := e.invite(owner, authRestA, "cook@example.test", "staff")
	_, second := e.invite(owner, authRestA, "cook@example.test", "manager")
	expect(t, "old link", e.accept(map[string]any{"token": first, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	expect(t, "new link", e.accept(map[string]any{"token": second, "password": invitedPassword}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM restaurant_memberships m JOIN roles ro ON ro.id = m.role_id
		JOIN users u ON u.id = m.user_id WHERE u.email = 'cook@example.test' AND ro.key = 'manager' AND m.status = 'active'`); n != 1 {
		t.Errorf("the new role did not apply")
	}
}

func TestInvitationAcceptThrottlesBadTokens(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	_, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	// Validation errors never count, however many there are.
	for i := 0; i < identity.MaxIPFailures+5; i++ {
		expect(t, "short password", e.accept(map[string]any{"token": token, "password": "short"}), http.StatusUnprocessableEntity, "validation")
	}
	// A new user's missing password, with the right token, is not a failure.
	for i := 0; i < identity.MaxIPFailures+5; i++ {
		expect(t, "no password", e.accept(map[string]any{"token": token}), http.StatusBadRequest, "invalid_request")
	}
	// Wrong tokens count towards the per-IP limit only: more than the
	// per-account figure of 5 are still checked.
	bad := strings.Repeat("A", 43)
	for i := 0; i < identity.MaxIPFailures; i++ {
		expect(t, "bad token", e.accept(map[string]any{"token": bad, "password": invitedPassword}), http.StatusBadRequest, "invalid_token")
	}
	// The client is locked: even the right token is refused, unchecked.
	expect(t, "locked", e.accept(map[string]any{"token": token, "password": invitedPassword}), http.StatusTooManyRequests, "throttled")
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'cook@example.test' AND status = 'invited'`); n != 1 {
		t.Errorf("a throttled request activated the user")
	}
}

func TestInvitationAcceptStoresUILocale(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	inv, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	expect(t, "bad locale", e.accept(map[string]any{"token": token, "password": invitedPassword, "ui_locale": "fr"}), http.StatusBadRequest, "invalid_request")
	expect(t, "accept", e.accept(map[string]any{"token": token, "password": invitedPassword, "ui_locale": "kn"}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = 'kn'`, inv.UserID); n != 1 {
		t.Errorf("ui_locale not stored")
	}
}

func TestInvitationAcceptStoresHindiAndTamil(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	for email, locale := range map[string]string{"cook@example.test": "hi", "waiter@example.test": "ta"} {
		inv, token := e.invite(owner, authRestA, email, "staff")
		expect(t, "accept "+locale, e.accept(map[string]any{"token": token, "password": invitedPassword, "ui_locale": locale}), http.StatusOK, "")
		if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = $2`, inv.UserID, locale); n != 1 {
			t.Errorf("ui_locale %s not stored", locale)
		}
	}
}

// An account that exists keeps its own language: the browser that opens the
// invitation may be set to another one.
func TestAcceptKeepsTheLanguageOfAnExistingAccount(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	u := e.user("cook@example.test", "restaurant", "active")
	e.exec(`UPDATE users SET ui_locale = 'ta' WHERE id = $1`, u)
	_, token := e.invite(owner, authRestA, "cook@example.test", "staff")
	expect(t, "accept", e.accept(map[string]any{"token": token, "ui_locale": "en"}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND ui_locale = 'ta'`, u); n != 1 {
		t.Error("the language of an existing account changed")
	}
}

func TestInvitationAcceptRefusesBadBodies(t *testing.T) {
	e := newAuthEnv(t)
	for name, body := range map[string]any{
		"no token":       map[string]any{"password": invitedPassword},
		"unknown field":  map[string]any{"token": "x", "role": "owner"},
		"long token":     map[string]any{"token": strings.Repeat("a", 257)},
		"blank name":     map[string]any{"token": "x", "full_name": "  "},
		"not an object":  `[]`,
		"password array": map[string]any{"token": "x", "password": []string{"a"}},
	} {
		expect(t, name, e.accept2(body), http.StatusBadRequest, "invalid_request")
	}
}

func (e *authEnv) accept2(body any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.send(&cl{app: identity.AppRestaurant}, http.MethodPost, "/api/auth/invitations/accept", body)
}

// R7: an accept takes the restaurant's member lock before it reads the
// memberships, so a removal that holds the lock first wins: the accept then
// finds the membership no longer invited and answers invalid_token (not 500),
// and the user stays invited.
func TestAcceptWaitsForTheMemberLockAndFindsTheRemoval(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.ownerClient(authRestA, "owner@example.test")
	inv, token := e.invite(owner, authRestA, "cook@example.test", "staff")

	ctx := context.Background()
	tx, err := e.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The lock of tenancy.Members.Remove, held while the membership changes.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('members:' || $1::text, 0))`, authRestA); err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		c := &cl{app: identity.AppRestaurant, remoteAddr: "192.0.2.77:40000"}
		_, rec := e.serve(c, http.MethodPost, "/api/auth/invitations/accept", map[string]any{"token": token, "password": invitedPassword})
		done <- rec
	}()
	// Wait until the accept waits for the lock (it is the only waiter).
	for i := 0; i < 100; i++ {
		if e.count(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := tx.Exec(ctx, `UPDATE restaurant_memberships SET status = 'removed' WHERE id = $1`, inv.MembershipID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expect(t, "accept after the removal", <-done, http.StatusBadRequest, "invalid_token")
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'invited'`, inv.UserID); n != 1 {
		t.Errorf("an accept that lost to a removal activated the user")
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND used_at IS NULL`, inv.InvitationID); n != 1 {
		t.Errorf("an accept that lost to a removal used the token")
	}
}

// R8: two invitations of one new user (two restaurants) accepted at once:
// exactly one sets the password; the other reports existing_account.
func TestConcurrentAcceptsOfOneNewUserSetOnePassword(t *testing.T) {
	e := newAuthEnv(t)
	ownerA := e.ownerClient(authRestA, "owner-a@example.test")
	ownerB := e.ownerClient(authRestB, "owner-b@example.test")
	for round := 0; round < 4; round++ {
		email := fmt.Sprintf("cook%d@example.test", round)
		invA, tokenA := e.invite(ownerA, authRestA, email, "staff")
		invB, tokenB := e.invite(ownerB, authRestB, email, "manager")
		if invA.UserID != invB.UserID {
			t.Fatalf("two users for one email: %s, %s", invA.UserID, invB.UserID)
		}
		passwords := []string{"CHANGE_ME_first_password_" + email, "CHANGE_ME_second_password_" + email}
		var wg sync.WaitGroup
		recs := make([]*httptest.ResponseRecorder, 2)
		for i, tok := range []string{tokenA, tokenB} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c := &cl{app: identity.AppRestaurant, remoteAddr: fmt.Sprintf("192.0.2.%d:40000", 100+round*2+i)}
				_, recs[i] = e.serve(c, http.MethodPost, "/api/auth/invitations/accept", map[string]any{"token": tok, "password": passwords[i]})
			}()
		}
		wg.Wait()
		fresh := 0
		for i, rec := range recs {
			expect(t, fmt.Sprintf("round %d accept %d", round, i), rec, http.StatusOK, "")
			if strings.Contains(rec.Body.String(), `"existing_account":false`) {
				fresh++
			}
		}
		if fresh != 1 {
			t.Fatalf("round %d: %d accepts reported a new account, want 1 (%s, %s)", round, fresh, recs[0].Body.String(), recs[1].Body.String())
		}
		ok := 0
		for i, p := range passwords {
			if rec, _ := e.login(&cl{app: identity.AppRestaurant, remoteAddr: fmt.Sprintf("192.0.2.%d:40000", 200+round*2+i)}, email, p, nil); rec.Code == http.StatusOK {
				ok++
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d of the two passwords log in, want 1", round, ok)
		}
		if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE user_id = $1 AND status = 'active'`, invA.UserID); n != 2 {
			t.Errorf("round %d: active memberships %d, want 2", round, n)
		}
	}
}
