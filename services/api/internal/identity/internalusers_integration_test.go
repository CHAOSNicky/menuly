package identity_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// internalUsers is the service of the API's route table, with the owner
// capability named or not.
func (e *authEnv) internalUsers(capability string) *identity.InternalUsers {
	return &identity.InternalUsers{
		Pool: e.d.Pools.Tenant, Sessions: e.sessions, Capability: capability,
		EnqueueAuthEmail: func(context.Context, pgx.Tx, uuid.UUID) error { return nil },
	}
}

const ownerCapability = "internal.users.manage"

func TestMinimumRefusesWithoutOwnerCapability(t *testing.T) {
	e := newAuthEnv(t)
	actor := e.internalUser("owner1@example.test", "platform_owner")
	other := e.internalUser("owner2@example.test", "platform_owner")
	ctx := context.Background()
	svc := e.internalUsers("") // an unset capability must never mean "no minimum"

	if err := svc.SetRoles(ctx, actor, other, []string{"support"}); err == nil {
		t.Error("SetRoles passed with no owner capability")
	}
	if err := svc.Disable(ctx, other); err == nil {
		t.Error("Disable passed with no owner capability")
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'active'`, other); n != 1 {
		t.Error("the refused disable changed the user")
	}
	if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN roles r ON r.id = a.role_id WHERE a.user_id = $1 AND r.key = 'platform_owner'`, other); n != 1 {
		t.Error("the refused role change changed the roles")
	}
}

func TestResetTOTPRecordsSessionRevokedInTheUsersScope(t *testing.T) {
	e := newAuthEnv(t)
	actor := e.internalUser("owner1@example.test", "platform_owner")
	ctx := audit.WithActor(audit.WithSource(context.Background(), "admin"),
		audit.Actor{Kind: "internal", UserID: actor, Role: "platform_owner"})
	svc := e.internalUsers(ownerCapability)

	// A restaurant user in two restaurants: one tenant event each, no platform one.
	cook := e.user("cook@example.test", "restaurant", "active")
	e.member(cook, authRestA, "manager", "active")
	e.member(cook, authRestB, "staff", "active")
	e.sessionFor(cook, identity.AppRestaurant)
	if err := svc.ResetTOTP(ctx, actor, cook, identity.MethodVideoCall); err != nil {
		t.Fatal(err)
	}
	for _, rest := range []uuid.UUID{authRestA, authRestB} {
		if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND restaurant_id = $1 AND target_id = $2
			AND payload = '{"reason":"totp_reset"}'`, rest, cook); n != 1 {
			t.Errorf("restaurant %s: %d auth.session_revoked events, want 1", rest, n)
		}
		// The Platform Owner acted: the event keeps their role, never the
		// target's role in that restaurant.
		if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND restaurant_id = $1
			AND actor_user_id = $2 AND actor_kind = 'internal' AND actor_role = 'platform_owner'`, rest, actor); n != 1 {
			t.Errorf("restaurant %s: the event does not name the Platform Owner as the actor", rest)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND restaurant_id IS NULL AND target_id = $1`, cook); n != 0 {
		t.Errorf("%d platform auth.session_revoked events for a restaurant user", n)
	}
	// The reset itself is a Menuly-team action: one platform event (doc 09 §4.4).
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_reset' AND restaurant_id IS NULL AND target_id = $1`, cook); n != 1 {
		t.Errorf("%d platform auth.totp_reset events, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_reset' AND restaurant_id IS NOT NULL`); n != 0 {
		t.Errorf("%d tenant auth.totp_reset events", n)
	}

	// An internal user: a platform event.
	staff := e.internalUser("support@example.test", "support")
	e.sessionFor(staff, identity.AppAdmin)
	if err := svc.ResetTOTP(ctx, actor, staff, identity.MethodInPerson); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND restaurant_id IS NULL AND target_id = $1`, staff); n != 1 {
		t.Errorf("%d platform auth.session_revoked events for an internal user, want 1", n)
	}
}

func TestSessionRevokedIsRecordedOnlyWhenASessionWasRevoked(t *testing.T) {
	e := newAuthEnv(t)
	actor := e.internalUser("owner1@example.test", "platform_owner")
	e.internalUser("owner2@example.test", "platform_owner")
	e.internalUser("owner3@example.test", "platform_owner")
	ctx := audit.WithSource(context.Background(), "admin")
	svc := e.internalUsers(ownerCapability)
	revoked := func(target uuid.UUID) int {
		return e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.session_revoked' AND target_id = $1`, target)
	}

	// No live session: nothing was revoked, nothing is recorded.
	quiet := e.internalUser("quiet@example.test", "support")
	if err := svc.ResetTOTP(ctx, actor, quiet, identity.MethodVideoCall); err != nil {
		t.Fatal(err)
	}
	if n := revoked(quiet); n != 0 {
		t.Errorf("reset without a session recorded %d auth.session_revoked", n)
	}
	gone := e.internalUser("gone@example.test", "support")
	if err := svc.Disable(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if n := revoked(gone); n != 0 {
		t.Errorf("disable without a session recorded %d auth.session_revoked", n)
	}

	// With a live session: one event each.
	busy := e.internalUser("busy@example.test", "support")
	e.sessionFor(busy, identity.AppAdmin)
	if err := svc.ResetTOTP(ctx, actor, busy, identity.MethodVideoCall); err != nil {
		t.Fatal(err)
	}
	if n := revoked(busy); n != 1 {
		t.Errorf("reset with a session recorded %d, want 1", n)
	}
	busy2 := e.internalUser("busy2@example.test", "support")
	e.sessionFor(busy2, identity.AppAdmin)
	if err := svc.Disable(ctx, busy2); err != nil {
		t.Fatal(err)
	}
	if n := revoked(busy2); n != 1 {
		t.Errorf("disable with a session recorded %d, want 1", n)
	}
}

// sessionFor gives the user a live session of the app.
func (e *authEnv) sessionFor(user uuid.UUID, app identity.App) {
	e.t.Helper()
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) error {
		_, _, err := e.sessions.Create(context.Background(), tx, user, app, "desktop")
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

// Two first invitations of one new email at once: neither fails with a
// server error, and the person gets one user and one role.
func TestConcurrentFirstInvitationsOfOneEmail(t *testing.T) {
	for round := range 5 {
		e := newAuthEnv(t)
		_, oc := e.staffMember("owner@example.test", "platform_owner")
		email := fmt.Sprintf("new%d@example.test", round)
		body := map[string]any{"email": email, "full_name": "New Person", "role": "support"}
		var reqs []func() (*http.Request, *httptest.ResponseRecorder)
		for range 4 {
			reqs = append(reqs, func() (*http.Request, *httptest.ResponseRecorder) {
				return e.serve(oc, http.MethodPost, internalUsersPath, body)
			})
		}
		for i, rec := range e.parallel(reqs) {
			if rec.Code != http.StatusCreated && rec.Code != http.StatusConflict {
				t.Fatalf("round %d request %d: status %d: %s", round, i, rec.Code, rec.Body.String())
			}
		}
		if n := e.count(`SELECT count(*) FROM users WHERE email = $1`, email); n != 1 {
			t.Errorf("round %d: %d users", round, n)
		}
		if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN users u ON u.id = a.user_id WHERE u.email = $1`, email); n != 1 {
			t.Errorf("round %d: %d role assignments", round, n)
		}
	}
}
