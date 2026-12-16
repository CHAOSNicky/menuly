package tenancy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

func ownerInvitationPath(rest uuid.UUID) string { return adminRestaurant(rest) + "/owner-invitation" }

func adminMembersPath(rest uuid.UUID) string { return adminRestaurant(rest) + "/members" }

func adminMemberPath(rest, mid uuid.UUID) string { return adminMembersPath(rest) + "/" + mid.String() }

type invitationBody struct {
	MembershipID uuid.UUID `json:"membership_id"`
	UserID       uuid.UUID `json:"user_id"`
	InvitationID uuid.UUID `json:"invitation_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func inviteOwner(t *testing.T, e *memberEnv, c *client, rest uuid.UUID, email string) invitationBody {
	t.Helper()
	rec := e.send(c, http.MethodPost, ownerInvitationPath(rest), map[string]any{"email": email, "full_name": "Test Owner"})
	expect(t, "invite owner "+email, rec, http.StatusCreated, "")
	var inv invitationBody
	if err := json.Unmarshal(rec.Body.Bytes(), &inv); err != nil {
		t.Fatal(err)
	}
	return inv
}

// acceptRaw posts an invitation token as the browser does at app.; it does
// not check the contract, so goroutines may call it.
func (e *memberEnv) acceptRaw(token string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(map[string]any{"token": token, "password": "CHANGE_ME_long_enough_pw"})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/invitations/accept", &buf)
	req.Host = hostOf(identity.AppRestaurant)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://"+hostOf(identity.AppRestaurant))
	req.Header.Set("X-Menuly-CSRF", "1")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *memberEnv) accept(token string) *httptest.ResponseRecorder {
	e.t.Helper()
	rec := e.acceptRaw(token)
	req := httptest.NewRequestWithContext(e.t.Context(), http.MethodPost, "/api/auth/invitations/accept", nil)
	req.Host = hostOf(identity.AppRestaurant)
	openapitest.Check(e.t, req, rec)
	return rec
}

// linkToken gives the invitation a token the test knows (the worker mints it
// in production) and returns it.
func (e *memberEnv) linkToken(invitation uuid.UUID) string {
	e.t.Helper()
	raw, hash := identity.NewToken()
	e.exec(`UPDATE auth_tokens SET token_hash = $1 WHERE id = $2`, hash, invitation)
	return raw
}

// invitedOwner inserts an invited Owner membership of a new user with a live
// token, bypassing the service (as a race or an older release could).
func (e *memberEnv) invitedOwner(rest uuid.UUID) (user, membership uuid.UUID, token string) {
	e.t.Helper()
	user, membership = uuid.New(), uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Invited Owner', 'restaurant', 'invited')`, user, user.String()+"@example.test")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, true, 'invited')`,
		membership, rest, user, e.roles["owner"])
	raw, hash := identity.NewToken()
	e.exec(`INSERT INTO auth_tokens (id, user_id, purpose, token_hash, membership_ids, expires_at) VALUES ($1, $2, 'invitation', $3, $4, now() + interval '7 days')`,
		uuid.New(), user, hash, []uuid.UUID{membership})
	return user, membership, raw
}

func (e *memberEnv) membershipState(mid uuid.UUID) (role string, owner bool, status string) {
	e.t.Helper()
	role, owner, status, _ = e.membership(mid)
	return
}

func TestInviteOwnerCreatesInvitedOwner(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")
	inv := inviteOwner(t, e, admin, restA, " New.Owner@Example.test ")

	if role, owner, status := e.membershipState(inv.MembershipID); role != "owner" || !owner || status != "invited" {
		t.Errorf("membership: role %q owner %v status %q, want an invited Owner", role, owner, status)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE id = $1 AND invited_by = $2 AND invited_name = 'Test Owner'`, inv.MembershipID, adminID); n != 1 {
		t.Error("invited_by or invited_name not set")
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND email = 'New.Owner@Example.test' AND status = 'invited' AND kind = 'restaurant'`, inv.UserID); n != 1 {
		t.Error("invited user missing")
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND purpose = 'invitation' AND token_hash IS NULL AND membership_ids = ARRAY[$2]::uuid[]`, inv.InvitationID, inv.MembershipID); n != 1 {
		t.Error("invitation token missing")
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email' AND args->>'token_id' = $1`, inv.InvitationID.String()); n != 1 {
		t.Errorf("email jobs: %d", n)
	}
	ev := e.eventRows("user.invited", restA)
	if len(ev) != 1 || ev[0].Payload["invited_role"] != "owner" || ev[0].Actor != "internal" || ev[0].Source != "admin" {
		t.Errorf("user.invited: %+v", ev)
	}
	// The member list shows the pending Owner first.
	rec := e.send(admin, http.MethodGet, adminMembersPath(restA), nil)
	expect(t, "members", rec, http.StatusOK, "")
	if ms, _ := decode(t, rec)["members"].([]any); len(ms) != 1 || ms[0].(map[string]any)["role"] != "owner" || ms[0].(map[string]any)["status"] != "invited" {
		t.Errorf("members %v", decode(t, rec)["members"])
	}

	// Who may invite an Owner: restaurants.create only.
	_, support := e.internalUserID("support")
	expect(t, "support", e.send(support, http.MethodPost, ownerInvitationPath(restA), map[string]any{"email": "x@example.test", "full_name": "X"}), http.StatusForbidden, "forbidden_capability")
	_, photo := e.internalUserID("photographer")
	expect(t, "photographer", e.send(photo, http.MethodPost, ownerInvitationPath(restA), map[string]any{"email": "x@example.test", "full_name": "X"}), http.StatusNotFound, "not_found")
	_, _, owner := e.restaurantUser(restB, "owner")
	expect(t, "restaurant user", e.send(owner, http.MethodPost, ownerInvitationPath(restB), map[string]any{"email": "x@example.test", "full_name": "X"}), http.StatusNotFound, "not_found")
	expect(t, "unknown restaurant", e.send(admin, http.MethodPost, ownerInvitationPath(uuid.New()), map[string]any{"email": "x@example.test", "full_name": "X"}), http.StatusNotFound, "not_found")
	for _, bad := range []map[string]any{
		{"email": "not an email", "full_name": "X"},
		{"email": "a@example.test", "full_name": "  "},
		{"email": "a@example.test"},
		{"email": "a@example.test", "full_name": "X", "role": "owner"},
	} {
		expect(t, "bad body", e.send(admin, http.MethodPost, ownerInvitationPath(restA), bad), http.StatusBadRequest, "invalid_request")
	}
}

func TestInviteOwnerRefusedWithActiveOwner(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("platform_owner")
	e.restaurantUser(restA, "owner")
	users, tokens, jobs := e.count(`SELECT count(*) FROM users`), e.count(`SELECT count(*) FROM auth_tokens`), e.count(`SELECT count(*) FROM river.river_job`)
	expect(t, "active owner", e.send(admin, http.MethodPost, ownerInvitationPath(restA), map[string]any{"email": "second@example.test", "full_name": "Second"}),
		http.StatusConflict, "owner_exists")
	if e.count(`SELECT count(*) FROM users`) != users || e.count(`SELECT count(*) FROM auth_tokens`) != tokens || e.count(`SELECT count(*) FROM river.river_job`) != jobs {
		t.Error("a refused Owner invitation wrote rows")
	}
	// The same answer for an internal email: it reveals nothing about the address.
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES (gen_random_uuid(), 'team@example.test', 'Team', 'internal', 'active')`)
	expect(t, "active owner, team email", e.send(admin, http.MethodPost, ownerInvitationPath(restA), map[string]any{"email": "team@example.test", "full_name": "Team"}),
		http.StatusConflict, "owner_exists")
}

// A new invitation to the same person ends the earlier link; one to another
// person replaces the pending Owner invitation. At most one stays pending.
func TestInviteOwnerAgainReplacesToken(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	first := inviteOwner(t, e, admin, restA, "owner@example.test")
	firstToken := e.linkToken(first.InvitationID)

	second := inviteOwner(t, e, admin, restA, "OWNER@example.test")
	if second.MembershipID != first.MembershipID || second.InvitationID == first.InvitationID {
		t.Errorf("same person: membership %s then %s, invitation %s then %s", first.MembershipID, second.MembershipID, first.InvitationID, second.InvitationID)
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND expired_at IS NOT NULL AND expires_at <= now()`, first.InvitationID); n != 1 {
		t.Error("the earlier token was not ended with expired_at")
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE purpose = 'invitation' AND user_id = $1 AND expires_at > now()`, first.UserID); n != 1 {
		t.Errorf("live links: %d, want 1", n)
	}
	expect(t, "old link", e.accept(firstToken), http.StatusBadRequest, "invalid_token")

	// Another person: the pending Owner invitation of the first is replaced.
	third := inviteOwner(t, e, admin, restA, "other@example.test")
	if third.MembershipID == first.MembershipID {
		t.Error("another person reused the membership")
	}
	if _, owner, status := e.membershipState(first.MembershipID); owner || status != "removed" {
		t.Errorf("replaced membership: owner %v status %q, want removed and no Owner flag", owner, status)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1 AND is_owner AND status = 'invited'`, restA); n != 1 {
		t.Errorf("pending Owner invitations: %d, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE purpose = 'invitation' AND user_id = $1 AND expires_at > now()`, first.UserID); n != 0 {
		t.Error("the replaced person's link still works")
	}
	// The replacement removed a membership: membership.removed records it.
	if ev := e.eventRows("membership.removed", restA); len(ev) != 1 || ev[0].Actor != "internal" || ev[0].Source != "admin" ||
		ev[0].Target != first.MembershipID || ev[0].Payload["membership_id"] != first.MembershipID.String() {
		t.Errorf("membership.removed after a replaced Owner invitation: %+v", ev)
	}
	// Cut short, not lapsed: the expiry job records nothing for any of them.
	if _, err := identity.ExpireInvitations(context.Background(), e.d.Pools.Platform, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_expired' AND payload->>'invitation_id' = ANY($1)`,
		[]string{first.InvitationID.String(), second.InvitationID.String()}); n != 0 {
		t.Errorf("%d user.invitation_expired events for cut-short Owner invitations, want 0", n)
	}
	// The person invited first can be invited again later (after a removal).
	e.exec(`UPDATE restaurant_memberships SET status = 'removed', is_owner = false WHERE id = $1`, third.MembershipID)
	again := inviteOwner(t, e, admin, restA, "owner@example.test")
	if again.MembershipID != first.MembershipID {
		t.Error("a removed person was not re-invited on their membership")
	}
	if _, owner, status := e.membershipState(again.MembershipID); !owner || status != "invited" {
		t.Errorf("re-invited: owner %v status %q", owner, status)
	}
}

func TestOwnerInvitationOfAnActiveMemberIsAConflict(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	u, _, _ := e.restaurantUser(restA, "manager")
	var email string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, u).Scan(&email); err != nil {
		t.Fatal(err)
	}
	expect(t, "manager as Owner", e.send(admin, http.MethodPost, ownerInvitationPath(restA), map[string]any{"email": email, "full_name": "Manager"}),
		http.StatusConflict, "already_member")
}

func TestOwnerInvitationAcceptWithActiveOwnerRefused(t *testing.T) {
	e := newMemberEnv(t)
	_, membership, token := e.invitedOwner(restA)
	// Another Owner became active after the invitation went out.
	_, ownerM, _ := e.restaurantUser(restA, "owner")

	rec := e.accept(token)
	expect(t, "accept", rec, http.StatusConflict, "owner_exists")
	if _, owner, status := e.membershipState(membership); !owner || status != "invited" {
		t.Errorf("membership after a refused accept: owner %v status %q, want an invited Owner", owner, status)
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE purpose = 'invitation' AND used_at IS NOT NULL`); n != 0 {
		t.Error("the token was used by a refused accept")
	}
	if n := e.count(`SELECT count(*) FROM users WHERE status = 'invited' AND password_hash IS NOT NULL`); n != 0 {
		t.Error("a refused accept set a password")
	}
	if e.activeOwners(restA) != 1 {
		t.Errorf("%d active Owners", e.activeOwners(restA))
	}
	// A right token that is refused does not count as a failed attempt: 40
	// refusals from one address are not throttled.
	for i := 0; i < 40; i++ {
		if rec := e.acceptRaw(token); rec.Code != http.StatusConflict {
			t.Fatalf("refusal %d: status %d %s", i, rec.Code, rec.Body.String())
		}
	}
	// Once the Owner is gone the same link works.
	e.exec(`UPDATE restaurant_memberships SET status = 'removed', is_owner = false WHERE id = $1`, ownerM)
	expect(t, "accept after the Owner left", e.accept(token), http.StatusOK, "")
	if _, owner, status := e.membershipState(membership); !owner || status != "active" {
		t.Errorf("membership after accept: owner %v status %q", owner, status)
	}
	if e.activeOwners(restA) != 1 {
		t.Errorf("%d active Owners after accept", e.activeOwners(restA))
	}
}

// A pending Owner invitation left behind once another Owner became active can
// be ended by the team (restaurants.members.manage), never by the Owner or a
// Manager: the Owner changes only through Menuly.
func TestTeamEndsPendingOwnerInvitation(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	_, pending, token := e.invitedOwner(restA)
	_, ownerM, owner := e.restaurantUser(restA, "owner")
	_, _, manager := e.restaurantUser(restA, "manager")

	expect(t, "owner ends it", e.send(owner, http.MethodDelete, memberPath(restA, pending), nil), http.StatusForbidden, "owner_protected")
	expect(t, "manager ends it", e.send(manager, http.MethodDelete, memberPath(restA, pending), nil), http.StatusForbidden, "owner_protected")
	expect(t, "team ends it", e.send(admin, http.MethodDelete, adminMemberPath(restA, pending), nil), http.StatusNoContent, "")

	if _, isOwner, status := e.membershipState(pending); isOwner || status != "removed" {
		t.Errorf("ended Owner invitation: owner %v status %q, want removed and no Owner flag", isOwner, status)
	}
	expect(t, "old link", e.accept(token), http.StatusBadRequest, "invalid_token")
	if ev := e.eventRows("membership.removed", restA); len(ev) != 1 || ev[0].Actor != "internal" || ev[0].Target != pending {
		t.Errorf("membership.removed: %+v", ev)
	}
	// The active Owner stays protected from the team too.
	expect(t, "team removes the active Owner", e.send(admin, http.MethodDelete, adminMemberPath(restA, ownerM), nil), http.StatusForbidden, "owner_protected")
	if e.activeOwners(restA) != 1 {
		t.Errorf("%d active Owners", e.activeOwners(restA))
	}
}

func TestConcurrentOwnerAcceptsOneOwner(t *testing.T) {
	e := newMemberEnv(t)
	const n = 6
	tokens := make([]string, n)
	memberships := make([]uuid.UUID, n)
	for i := range tokens {
		_, memberships[i], tokens[i] = e.invitedOwner(restA)
	}
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- e.acceptRaw(tokens[i]).Code
		}()
	}
	wg.Wait()
	close(codes)
	ok, conflict := 0, 0
	for c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if ok != 1 || conflict != n-1 {
		t.Errorf("%d accepted and %d refused, want 1 and %d", ok, conflict, n-1)
	}
	if got := e.activeOwners(restA); got != 1 {
		t.Errorf("%d active Owners", got)
	}
	invited := 0
	for _, m := range memberships {
		if _, _, status := e.membershipState(m); status == "invited" {
			invited++
		}
	}
	if invited != n-1 {
		t.Errorf("%d memberships still invited, want %d", invited, n-1)
	}
}

func TestTeamManagesMembers(t *testing.T) {
	for _, role := range []string{"menuly_admin", "platform_owner"} {
		t.Run(role, func(t *testing.T) {
			e := newMemberEnv(t)
			adminID, admin := e.internalUserID(role)
			_, ownerM, owner := e.restaurantUser(restA, "owner")
			_ = owner

			rec := e.send(admin, http.MethodPost, adminMembersPath(restA), map[string]any{"email": "cook@example.test", "full_name": "Test Cook", "role": "staff"})
			expect(t, "invite staff", rec, http.StatusCreated, "")
			var inv invitationBody
			if err := json.Unmarshal(rec.Body.Bytes(), &inv); err != nil {
				t.Fatal(err)
			}
			expect(t, "invite manager", e.send(admin, http.MethodPost, adminMembersPath(restA), map[string]any{"email": "boss@example.test", "full_name": "Test Boss", "role": "manager"}),
				http.StatusCreated, "")
			if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE id = $1 AND invited_by = $2 AND status = 'invited'`, inv.MembershipID, adminID); n != 1 {
				t.Error("invited_by is not the team member")
			}
			if ev := e.eventRows("user.invited", restA); len(ev) != 2 || ev[0].Actor != "internal" || ev[0].Source != "admin" {
				t.Errorf("user.invited: %+v", ev)
			}
			expect(t, "invite owner role", e.send(admin, http.MethodPost, adminMembersPath(restA), map[string]any{"email": "x@example.test", "full_name": "X", "role": "owner"}),
				http.StatusBadRequest, "invalid_request")

			rec = e.send(admin, http.MethodGet, adminMembersPath(restA), nil)
			expect(t, "list", rec, http.StatusOK, "")
			if ms, _ := decode(t, rec)["members"].([]any); len(ms) != 3 {
				t.Errorf("members %v", decode(t, rec)["members"])
			}

			// A change and a removal of a Manager or Staff; never the Owner.
			_, staffM, _ := e.restaurantUser(restA, "staff")
			expect(t, "change role", e.send(admin, http.MethodPatch, adminMemberPath(restA, staffM), map[string]any{"role": "manager", "version": 1}), http.StatusOK, "")
			if ev := e.eventRows("membership.role_changed", restA); len(ev) != 1 || ev[0].Actor != "internal" || ev[0].Source != "admin" ||
				ev[0].Payload["from"] != "staff" || ev[0].Payload["to"] != "manager" {
				t.Errorf("membership.role_changed: %+v", ev)
			}
			expect(t, "stale version", e.send(admin, http.MethodPatch, adminMemberPath(restA, staffM), map[string]any{"role": "staff", "version": 1}), http.StatusConflict, "version_conflict")
			expect(t, "remove", e.send(admin, http.MethodDelete, adminMemberPath(restA, staffM), nil), http.StatusNoContent, "")
			if ev := e.eventRows("membership.removed", restA); len(ev) != 1 || ev[0].Actor != "internal" {
				t.Errorf("membership.removed: %+v", ev)
			}
			expect(t, "change the Owner", e.send(admin, http.MethodPatch, adminMemberPath(restA, ownerM), map[string]any{"role": "manager", "version": 1}), http.StatusForbidden, "owner_protected")
			expect(t, "remove the Owner", e.send(admin, http.MethodDelete, adminMemberPath(restA, ownerM), nil), http.StatusForbidden, "owner_protected")
			if e.activeOwners(restA) != 1 {
				t.Error("the Owner changed")
			}
			// Another restaurant's member is not found through this restaurant.
			_, otherM, _ := e.restaurantUser(restB, "staff")
			expect(t, "member of another restaurant", e.send(admin, http.MethodDelete, adminMemberPath(restA, otherM), nil), http.StatusNotFound, "not_found")
		})
	}
}

func TestSupportCannotManageMembers(t *testing.T) {
	e := newMemberEnv(t)
	_, support := e.internalUserID("support")
	_, photo := e.internalUserID("photographer")
	_, staffM, _ := e.restaurantUser(restA, "staff")
	for name, c := range map[string]struct {
		cl   *client
		want int
		code string
	}{"support": {support, http.StatusForbidden, "forbidden_capability"}, "photographer": {photo, http.StatusNotFound, "not_found"}} {
		expect(t, name+" list", e.send(c.cl, http.MethodGet, adminMembersPath(restA), nil), c.want, c.code)
		expect(t, name+" invite", e.send(c.cl, http.MethodPost, adminMembersPath(restA), map[string]any{"email": "x@example.test", "full_name": "X", "role": "staff"}), c.want, c.code)
		expect(t, name+" change", e.send(c.cl, http.MethodPatch, adminMemberPath(restA, staffM), map[string]any{"role": "manager", "version": 1}), c.want, c.code)
		expect(t, name+" remove", e.send(c.cl, http.MethodDelete, adminMemberPath(restA, staffM), nil), c.want, c.code)
	}
	if role, _, status := e.membershipState(staffM); role != "staff" || status != "active" {
		t.Errorf("a refused change touched the member: %s %s", role, status)
	}
}

// A restaurant user reaches neither the admin member routes nor the Owner
// invitation; the team's reach follows its access mode (D-08).
func TestAdminMemberRoutesFollowAccessMode(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	_, _, owner := e.restaurantUser(restA, "owner")
	expect(t, "restaurant user lists", e.send(owner, http.MethodGet, adminMembersPath(restA), nil), http.StatusNotFound, "not_found")
	e.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	expect(t, "unassigned list", e.send(admin, http.MethodGet, adminMembersPath(restA), nil), http.StatusNotFound, "not_found")
	expect(t, "unassigned owner invitation", e.send(admin, http.MethodPost, ownerInvitationPath(restB), map[string]any{"email": "x@example.test", "full_name": "X"}), http.StatusNotFound, "not_found")
}

func TestTeamInviteToTeamEmailSuppressed(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	pending := inviteOwner(t, e, admin, restB, "pending@example.test")
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES
		(gen_random_uuid(), 'team@example.test', 'Team', 'internal', 'active'),
		(gen_random_uuid(), 'gone@example.test', 'Gone', 'restaurant', 'disabled')`)
	real := e.send(admin, http.MethodPost, adminMembersPath(restA), map[string]any{"email": "real@example.test", "full_name": "Real", "role": "staff"})
	expect(t, "real invite", real, http.StatusCreated, "")
	realBody := decode(t, real)

	counts := func() []int {
		return []int{e.count(`SELECT count(*) FROM users`), e.count(`SELECT count(*) FROM restaurant_memberships`), e.count(`SELECT count(*) FROM auth_tokens`),
			e.count(`SELECT count(*) FROM river.river_job`), e.count(`SELECT count(*) FROM audit_logs`)}
	}
	before := counts()
	lines := 0
	for _, email := range []string{"team@example.test", "Gone@Example.test"} {
		for name, call := range map[string]func() *httptest.ResponseRecorder{
			"member invitation": func() *httptest.ResponseRecorder {
				return e.send(admin, http.MethodPost, adminMembersPath(restA), map[string]any{"email": email, "full_name": "Someone", "role": "manager"})
			},
			// Restaurant B has a pending Owner invitation; a suppressed one must not replace it.
			"owner invitation": func() *httptest.ResponseRecorder {
				return e.send(admin, http.MethodPost, ownerInvitationPath(restB), map[string]any{"email": email, "full_name": "Someone"})
			},
		} {
			rec := call()
			expect(t, name+" "+email, rec, http.StatusCreated, "")
			if body := decode(t, rec); len(body) != len(realBody) || body["user_id"] == realBody["user_id"] {
				t.Errorf("%s %s: body %v differs in shape from a real invitation %v", name, email, body, realBody)
			}
			lines++
		}
	}
	if got := counts(); !equalInts(got, before) {
		t.Errorf("suppressed invitations wrote rows: %v, before %v", got, before)
	}
	if _, owner, status := e.membershipState(pending.MembershipID); !owner || status != "invited" {
		t.Errorf("the pending Owner invitation of B changed: owner %v status %q", owner, status)
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND expires_at > now() AND expired_at IS NULL`, pending.InvitationID); n != 1 {
		t.Error("the pending Owner invitation's token was ended by a suppressed invitation")
	}
	logs := e.logs.String()
	if n := strings.Count(logs, `"event":"user.invite_suppressed"`); n != lines {
		t.Errorf("%d suppression log lines, want %d", n, lines)
	}
	for _, email := range []string{"team@example.test", "gone@example.test"} {
		if strings.Contains(strings.ToLower(logs), email) {
			t.Errorf("the address %s reached the logs", email)
		}
		if !strings.Contains(logs, identity.EmailHash(e.keys, email)) {
			t.Errorf("no log line with the hash of %s", email)
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCreateWithOwnerInOneTransaction(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")

	rec := e.send(admin, http.MethodPost, adminRestaurants, map[string]any{
		"display_name": "Owned Cafe", "slug": "owned-cafe", "owner": map[string]any{"email": "boss@example.test", "full_name": "Test Boss"}})
	expect(t, "create with owner", rec, http.StatusCreated, "")
	rid := idOf(t, decode(t, rec))
	var role string
	var owner bool
	var status string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT ro.key, m.is_owner, m.status FROM restaurant_memberships m JOIN roles ro ON ro.id = m.role_id WHERE m.restaurant_id = $1`, rid).
		Scan(&role, &owner, &status); err != nil || role != "owner" || !owner || status != "invited" {
		t.Errorf("owner membership: %q %v %q (%v)", role, owner, status, err)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != 1 {
		t.Errorf("email jobs: %d", n)
	}
	if len(e.eventRows("restaurant.created", rid)) != 1 || len(e.eventRows("user.invited", rid)) != 1 {
		t.Error("restaurant.created and user.invited are not both recorded")
	}
	_ = adminID

	// A bad Owner email is a field error and creates nothing.
	rec = e.send(admin, http.MethodPost, adminRestaurants, map[string]any{
		"display_name": "Bad Cafe", "slug": "bad-cafe", "owner": map[string]any{"email": "nope", "full_name": "Boss"}})
	expect(t, "bad owner email", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["owner_email"] != "invalid" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	rec = e.send(admin, http.MethodPost, adminRestaurants, map[string]any{
		"display_name": "Bad Cafe", "slug": "bad-cafe", "owner": map[string]any{"email": "boss2@example.test", "full_name": " "}})
	expect(t, "bad owner name", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["owner_full_name"] != "invalid" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	if n := e.count(`SELECT count(*) FROM restaurants WHERE slug = 'bad-cafe'`); n != 0 {
		t.Error("a refused create left a restaurant")
	}

	// A team email as the Owner: the restaurant is created, nothing is invited, the suppression is logged.
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES (gen_random_uuid(), 'team@example.test', 'Team', 'internal', 'active')`)
	jobs := e.count(`SELECT count(*) FROM river.river_job`)
	rec = e.send(admin, http.MethodPost, adminRestaurants, map[string]any{
		"display_name": "Team Cafe", "slug": "team-cafe", "owner": map[string]any{"email": "team@example.test", "full_name": "Team"}})
	expect(t, "create with a team email", rec, http.StatusCreated, "")
	teamRest := idOf(t, decode(t, rec))
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE restaurant_id = $1`, teamRest); n != 0 {
		t.Errorf("%d memberships for a suppressed Owner", n)
	}
	if e.count(`SELECT count(*) FROM river.river_job`) != jobs {
		t.Error("a suppressed Owner invitation queued an email")
	}
	if !strings.Contains(e.logs.String(), `"event":"user.invite_suppressed"`) || strings.Contains(e.logs.String(), "team@example.test") {
		t.Error("the suppression was not logged without the address")
	}
}

// A failing email enqueue rolls back the whole creation: no restaurant, no
// profile, no user, no event.
func TestCreateWithOwnerRollsBackWhenTheEmailCannotBeQueued(t *testing.T) {
	e := newMemberEnv(t)
	adminID, _ := e.internalUserID("menuly_admin")
	failing := func(context.Context, pgx.Tx, uuid.UUID) error { return errors.New("queue is down") }
	members := &tenancy.Members{Pool: e.d.Pools.Tenant, EnqueueAuthEmail: failing}
	restaurants := &tenancy.Restaurants{Pool: e.d.Pools.Tenant, Members: members}
	ctx := audit.WithActor(audit.WithSource(context.Background(), "admin"), audit.Actor{Kind: "internal", UserID: adminID})

	before := []int{e.count(`SELECT count(*) FROM restaurants`), e.count(`SELECT count(*) FROM restaurant_profiles`),
		e.count(`SELECT count(*) FROM users`), e.count(`SELECT count(*) FROM audit_logs`)}
	_, err := restaurants.Create(ctx, adminID, tenancy.CreateInput{DisplayName: "Rolled Back", Slug: "rolled-back",
		Owner: &tenancy.OwnerInput{Email: "boss@example.test", FullName: "Boss"}})
	if err == nil {
		t.Fatal("Create succeeded with a failing email queue")
	}
	after := []int{e.count(`SELECT count(*) FROM restaurants`), e.count(`SELECT count(*) FROM restaurant_profiles`),
		e.count(`SELECT count(*) FROM users`), e.count(`SELECT count(*) FROM audit_logs`)}
	if !equalInts(before, after) {
		t.Errorf("a failed create left rows: before %v, after %v", before, after)
	}
	// Without an email queue the Owner invitation cannot be made at all.
	_, err = (&tenancy.Restaurants{Pool: e.d.Pools.Tenant, Members: &tenancy.Members{Pool: e.d.Pools.Tenant}}).Create(ctx, adminID,
		tenancy.CreateInput{DisplayName: "No Queue", Slug: "no-queue", Owner: &tenancy.OwnerInput{Email: "boss@example.test", FullName: "Boss"}})
	if err == nil || e.count(`SELECT count(*) FROM restaurants WHERE slug = 'no-queue'`) != 0 {
		t.Errorf("Create without an email queue: %v", err)
	}
}
