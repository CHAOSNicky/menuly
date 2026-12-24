package tenancy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// Field limits of the contract (openapi.yaml), in characters.
const (
	MaxFullNameLength = 120
	MaxEvidenceLength = 2000
)

// The role keys a member change may name. The Owner role is never one of
// them: only an ownership transfer makes an Owner (D-41). The keys are data
// handed to the database; no code decides by them (invariant 12).
var assignableRoles = []string{"manager", "staff"}

const (
	ownerRoleKey   = "owner"
	managerRoleKey = "manager"
)

var (
	// ErrInvalidRole means the role is not one an invitation or a change may name.
	ErrInvalidRole = errors.New("tenancy: role is not assignable")
	// ErrInvalidName means the name is empty or too long.
	ErrInvalidName = errors.New("tenancy: invalid full name")
	// ErrInvalidEvidence means the evidence of an ownership transfer is empty or too long.
	ErrInvalidEvidence = errors.New("tenancy: invalid evidence")
)

var (
	errOwnerProtected = apperr.New(apperr.Forbidden, "owner_protected", "The Owner can be changed only by Menuly, through an ownership transfer.")
	errMemberNotFound = apperr.New(apperr.NotFound, "not_found", "No such member.")
	errVersion        = apperr.New(apperr.Conflict, "version_conflict", "The member changed since it was read; reload and try again.")
	errAlreadyMember  = apperr.New(apperr.Conflict, "already_member", "This person is already a member of the restaurant.")
	errNotActive      = apperr.New(apperr.Conflict, "not_active_member", "The new Owner must be an active member of the restaurant.")
	errSameOwner      = apperr.New(apperr.Conflict, "already_owner", "This member is already the Owner.")
	errNoOwner        = apperr.New(apperr.Conflict, "no_active_owner", "The restaurant has no active Owner.")
	errOwnerExists    = apperr.New(apperr.Conflict, "owner_exists", "The restaurant has an active Owner already.")
)

// Members changes a restaurant's members (doc 04 §7 invariants 21, 22 and 25).
// Every method runs in one transaction as app_tenant with the restaurant's
// scope, takes the restaurant's member lock first, and records its event in
// that transaction. The Owner's membership is never changed or removed by
// ChangeRole or Remove, by anyone; only TransferOwnership moves it, and it
// leaves exactly one active Owner.
type Members struct {
	Pool *pgxpool.Pool // app_tenant
	// EnqueueAuthEmail enqueues the email of an invitation token.
	EnqueueAuthEmail identity.EnqueueAuthEmail
	Now              func() time.Time // nil: time.Now
}

func (m *Members) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// AssignableRole reports whether key is a role an invitation or a change may
// name (never the Owner role).
func AssignableRole(key string) bool { return slices.Contains(assignableRoles, key) }

// Member is a member as the list shows it.
type Member struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Email     string
	FullName  string
	Role      string
	IsOwner   bool
	Status    string // active | invited
	Version   int32
	CreatedAt time.Time
	// CanApprove: an active account with an active membership whose role holds
	// content.approve, who may approve or be named as having agreed (D-11, D-108).
	CanApprove bool
}

// List returns the active and invited members of the restaurant.
func (m *Members) List(ctx context.Context, rid, actor uuid.UUID) ([]Member, error) {
	var out []Member
	err := db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		rows, err := store.New(tx).ListMembers(ctx, store.ListMembersParams{RestaurantID: rid, ApproveCapability: string(authz.ContentApprove)})
		if err != nil {
			return fmt.Errorf("list members: %w", err)
		}
		for _, r := range rows {
			out = append(out, Member{ID: r.ID, UserID: r.UserID, Email: r.Email, FullName: r.FullName, Role: r.Role,
				IsOwner: r.IsOwner, Status: r.Status, Version: r.Version, CreatedAt: r.CreatedAt.Time, CanApprove: r.CanApprove})
		}
		return nil
	})
	return out, err
}

// InviteInput is a member invitation.
type InviteInput struct {
	Email    string
	FullName string
	Role     string
	Locale   *string // the language of the email, nil when none was picked
}

// Invitation is what Invite created.
type Invitation struct {
	MembershipID uuid.UUID
	UserID       uuid.UUID
	InvitationID uuid.UUID // the auth_tokens row
	ExpiresAt    time.Time
	// Suppressed is set when the email belongs to an internal or a disabled
	// user: nothing was written, and the IDs above are random. The caller
	// answers as for a real invitation and logs the suppression.
	Suppressed bool
}

// Invite invites a person to the restaurant in an assignable role: it creates
// the user when the email is new, an invited membership, an invitation token
// without its hash, and the email job that mints the link (7 days, D-100).
// An invitation to a person who is already invited or was removed starts a
// new link and ends the earlier one. An active member is a conflict. An email
// that belongs to an internal or a disabled user answers as a successful
// invitation (fresh random IDs, the usual expiry) but writes, enqueues and
// records nothing, so the response does not tell a Manager which emails are
// Menuly's team or disabled accounts; Suppressed is set. The outcome is not
// fully hidden (accepted, F1): the member list never shows the invitee and
// the returned membership ID answers 404 on the member endpoints. The member list shows
// the name the inviter typed (invited_name) until the invitation is accepted.
func (m *Members) Invite(ctx context.Context, rid, actor uuid.UUID, in InviteInput) (Invitation, error) {
	if !AssignableRole(in.Role) {
		return Invitation{}, ErrInvalidRole
	}
	return m.invite(ctx, rid, actor, in, false)
}

// InviteOwner invites a person as the restaurant's Owner (D-41, D-101): an
// invited membership with the Owner role and the Owner flag, a token and the
// email job, as Invite does for a Manager or Staff, with the same answer for
// an email that belongs to an internal or a disabled user. An active Owner is
// a conflict (owner_exists), checked before anything else and whoever the
// email belongs to, so the answer says nothing about the address. A pending
// Owner invitation of another person is replaced (its membership is removed
// and its link ended); one of the same person starts a new link and ends the
// earlier one. An active member of the restaurant is a conflict
// (already_member): ownership moves only by transfer. in.Role is ignored.
// The caller (an internal user holding restaurants.create, checked by the
// route) is the actor.
func (m *Members) InviteOwner(ctx context.Context, rid, actor uuid.UUID, in InviteInput) (Invitation, error) {
	in.Role = ownerRoleKey
	return m.invite(ctx, rid, actor, in, true)
}

// invite opens the transaction of one invitation.
func (m *Members) invite(ctx context.Context, rid, actor uuid.UUID, in InviteInput, owner bool) (Invitation, error) {
	email, name, err := validateInvitee(in)
	if err != nil {
		return Invitation{}, err
	}
	locale, err := identity.PickedLocale(in.Locale)
	if err != nil {
		return Invitation{}, err
	}
	if m.EnqueueAuthEmail == nil {
		return Invitation{}, errors.New("tenancy: no auth email queue")
	}
	var inv Invitation
	err = db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) (err error) {
		inv, err = m.inviteIn(ctx, tx, rid, actor, email, name, in.Role, locale, owner)
		return err
	})
	if err != nil {
		return Invitation{}, err
	}
	return finishInvitation(inv), nil
}

// validateInvitee checks and cleans the invitee's email and name.
func validateInvitee(in InviteInput) (email, name string, err error) {
	email, err = identity.ValidateEmail(in.Email)
	if err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(in.FullName)
	if name == "" || utf8.RuneCountInString(name) > MaxFullNameLength {
		return "", "", ErrInvalidName
	}
	return email, name, nil
}

// finishInvitation gives a suppressed invitation fresh random IDs, so it
// looks like a real one.
func finishInvitation(inv Invitation) Invitation {
	if inv.Suppressed {
		inv.MembershipID, inv.UserID, inv.InvitationID = ids.New(), ids.New(), ids.New()
	}
	return inv
}

// inviteIn is the invitation inside the caller's transaction, which runs as
// app_tenant scoped to the restaurant and the actor. Creating a restaurant
// with its Owner uses it, so a failing email queue rolls the creation back.
func (m *Members) inviteIn(ctx context.Context, tx pgx.Tx, rid, actor uuid.UUID, email, name, role string, locale pgtype.Text, owner bool) (Invitation, error) {
	now := m.now()
	inv := Invitation{InvitationID: ids.New(), ExpiresAt: now.Add(identity.InvitationLifetime)}
	q := store.New(tx)
	if err := q.LockRestaurantMembers(ctx, rid); err != nil {
		return Invitation{}, fmt.Errorf("lock members: %w", err)
	}
	if owner {
		if _, err := q.CurrentOwner(ctx, rid); err == nil {
			return Invitation{}, errOwnerExists
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return Invitation{}, fmt.Errorf("load owner: %w", err)
		}
	}
	roleID, err := q.RestaurantRoleID(ctx, role)
	if err != nil {
		return Invitation{}, fmt.Errorf("load role: %w", err)
	}
	actx := audit.WithActor(ctx, actorOf(ctx, actor))
	// Two first invitations of one email (two restaurants, or a restaurant
	// and the internal-user invitation) must not both find no user and
	// both insert one: serialize on the email until the transaction ends.
	// Order: the restaurant's member lock, then the email lock.
	if err := q.LockInviteEmail(ctx, identity.InviteLockKey(email)); err != nil {
		return Invitation{}, fmt.Errorf("lock invitation email: %w", err)
	}
	u, err := q.UserByEmail(ctx, email)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		inv.UserID = ids.New()
		if err := q.InsertInvitedUser(ctx, store.InsertInvitedUserParams{ID: inv.UserID, Email: email, FullName: name, UiLocale: locale, Now: ts(now)}); err != nil {
			return Invitation{}, fmt.Errorf("insert user: %w", err)
		}
	case err != nil:
		return Invitation{}, fmt.Errorf("load user: %w", err)
	case u.Kind != "restaurant" || u.Status == "disabled":
		inv.Suppressed = true
		return inv, nil
	default:
		inv.UserID = u.ID
		if locale.Valid {
			if err := q.SetInvitedUserLocale(ctx, store.SetInvitedUserLocaleParams{UiLocale: locale.String, Now: ts(now), ID: u.ID, RestaurantID: rid}); err != nil {
				return Invitation{}, fmt.Errorf("set invitation language: %w", err)
			}
		}
	}
	invitedBy := uuid.NullUUID{UUID: actor, Valid: actor != uuid.Nil}
	invitedName := pgtype.Text{String: name, Valid: true}
	if owner {
		// Replace a pending Owner invitation of another person: after the
		// suppression check above, so a suppressed invitation writes nothing.
		pending, err := q.PendingOwnerInvitations(ctx, rid)
		if err != nil {
			return Invitation{}, fmt.Errorf("load pending owner invitations: %w", err)
		}
		for _, p := range pending {
			if p.UserID == inv.UserID {
				continue
			}
			if _, err := q.RemovePendingOwner(ctx, store.RemovePendingOwnerParams{Now: ts(now), ID: p.ID, RestaurantID: rid}); err != nil {
				return Invitation{}, fmt.Errorf("replace pending owner invitation: %w", err)
			}
			if err := q.ExpireMembershipInvitations(ctx, store.ExpireMembershipInvitationsParams{Now: ts(now), MembershipID: p.ID}); err != nil {
				return Invitation{}, fmt.Errorf("end earlier invitations: %w", err)
			}
			if err := recordRemoved(ctx, tx, rid, actor, p.ID); err != nil {
				return Invitation{}, err
			}
		}
	}

	ms, err := q.MemberByUser(ctx, store.MemberByUserParams{RestaurantID: rid, UserID: inv.UserID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		inv.MembershipID = ids.New()
		if owner {
			err = q.InsertInvitedOwnerMembership(ctx, store.InsertInvitedOwnerMembershipParams{ID: inv.MembershipID, RestaurantID: rid,
				UserID: inv.UserID, RoleID: roleID, InvitedBy: invitedBy, InvitedName: invitedName, Now: ts(now)})
		} else {
			err = q.InsertInvitedMembership(ctx, store.InsertInvitedMembershipParams{ID: inv.MembershipID, RestaurantID: rid,
				UserID: inv.UserID, RoleID: roleID, InvitedBy: invitedBy, InvitedName: invitedName, Now: ts(now)})
		}
		if err != nil {
			return Invitation{}, fmt.Errorf("insert membership: %w", err)
		}
	case err != nil:
		return Invitation{}, fmt.Errorf("load membership: %w", err)
	case ms.Status == "active":
		return Invitation{}, errAlreadyMember
	case ms.IsOwner && !owner:
		return Invitation{}, errAlreadyMember // a pending Owner is never changed to a Manager here
	default:
		inv.MembershipID = ms.ID
		var n int64
		if owner {
			n, err = q.ReinviteOwnerMembership(ctx, store.ReinviteOwnerMembershipParams{ID: ms.ID, RestaurantID: rid, RoleID: roleID,
				InvitedBy: invitedBy, InvitedName: invitedName, Now: ts(now)})
		} else {
			n, err = q.ReinviteMembership(ctx, store.ReinviteMembershipParams{ID: ms.ID, RestaurantID: rid, RoleID: roleID,
				InvitedBy: invitedBy, InvitedName: invitedName, Now: ts(now)})
		}
		if err != nil {
			return Invitation{}, fmt.Errorf("reinvite membership: %w", err)
		}
		if n != 1 {
			return Invitation{}, errAlreadyMember
		}
	}
	if err := q.ExpireMembershipInvitations(ctx, store.ExpireMembershipInvitationsParams{Now: ts(now), MembershipID: inv.MembershipID}); err != nil {
		return Invitation{}, fmt.Errorf("end earlier invitations: %w", err)
	}
	if err := q.InsertInvitationToken(ctx, store.InsertInvitationTokenParams{ID: inv.InvitationID, UserID: inv.UserID,
		MembershipIds: []uuid.UUID{inv.MembershipID}, ExpiresAt: ts(inv.ExpiresAt), Now: ts(now)}); err != nil {
		return Invitation{}, fmt.Errorf("insert invitation token: %w", err)
	}
	if err := m.EnqueueAuthEmail(ctx, tx, inv.InvitationID); err != nil {
		return Invitation{}, err
	}
	err = identity.RecordInvitationEvent(actx, tx, "restaurant", audit.Event{Name: "user.invited", RestaurantID: rid, TargetType: "user", TargetID: inv.UserID,
		Payload: map[string]any{"invited_role": role, "expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339), "invitation_id": inv.InvitationID.String()}})
	return inv, err
}

// ChangeRole gives a member who is not the Owner another assignable role and
// returns the member's version afterwards. A stale version is a conflict.
// A change to the member's current role succeeds without a change: no event,
// no version bump, and the current version is returned.
func (m *Members) ChangeRole(ctx context.Context, rid, actor, membershipID uuid.UUID, role string, version int32) (int32, error) {
	if !AssignableRole(role) {
		return 0, ErrInvalidRole
	}
	now := m.now()
	newVersion := version
	err := db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockRestaurantMembers(ctx, rid); err != nil {
			return fmt.Errorf("lock members: %w", err)
		}
		cur, err := m.target(ctx, q, rid, membershipID)
		if err != nil {
			return err
		}
		if cur.Role == role {
			if cur.Version != version {
				return errVersion
			}
			return nil
		}
		roleID, err := q.RestaurantRoleID(ctx, role)
		if err != nil {
			return fmt.Errorf("load role: %w", err)
		}
		n, err := q.SetMemberRole(ctx, store.SetMemberRoleParams{RoleID: roleID, Now: ts(now), ID: membershipID, RestaurantID: rid, Version: version})
		if err != nil {
			return fmt.Errorf("set role: %w", err)
		}
		if n != 1 {
			return errVersion
		}
		newVersion = version + 1
		_, err = audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{Name: "membership.role_changed", RestaurantID: rid,
			TargetType: "membership", TargetID: membershipID, Payload: map[string]any{"from": cur.Role, "to": role}})
		return err
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// Remove ends a member's membership who is not the Owner. The user's
// sessions for this restaurant end at their next request, which checks the
// membership; a pending invitation link stops working.
// The Owner's membership is never removed here. The one exception is a
// pending Owner invitation, which the team (team is true: an internal user on
// the admin route, holding restaurants.members.manage) may end, for example
// one left behind once another Owner became active; it loses its Owner flag.
func (m *Members) Remove(ctx context.Context, rid, actor, membershipID uuid.UUID, team bool) error {
	now := m.now()
	return db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockRestaurantMembers(ctx, rid); err != nil {
			return fmt.Errorf("lock members: %w", err)
		}
		var n int64
		cur, err := q.MemberByID(ctx, store.MemberByIDParams{ID: membershipID, RestaurantID: rid})
		if team && err == nil && cur.IsOwner && cur.Status == "invited" {
			n, err = q.RemovePendingOwner(ctx, store.RemovePendingOwnerParams{Now: ts(now), ID: membershipID, RestaurantID: rid})
			if err != nil {
				return fmt.Errorf("end pending owner invitation: %w", err)
			}
		} else {
			if _, err := m.target(ctx, q, rid, membershipID); err != nil {
				return err
			}
			n, err = q.RemoveMember(ctx, store.RemoveMemberParams{Now: ts(now), ID: membershipID, RestaurantID: rid})
			if err != nil {
				return fmt.Errorf("remove member: %w", err)
			}
		}
		if n != 1 {
			return errMemberNotFound
		}
		if err := q.ExpireMembershipInvitations(ctx, store.ExpireMembershipInvitationsParams{Now: ts(now), MembershipID: membershipID}); err != nil {
			return fmt.Errorf("end invitations: %w", err)
		}
		return recordRemoved(ctx, tx, rid, actor, membershipID)
	})
}

// recordRemoved records membership.removed in the transaction of the removal.
func recordRemoved(ctx context.Context, tx pgx.Tx, rid, actor, membershipID uuid.UUID) error {
	_, err := audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{Name: "membership.removed", RestaurantID: rid,
		TargetType: "membership", TargetID: membershipID, Payload: map[string]any{"membership_id": membershipID.String()}})
	return err
}

// target loads the membership a role change or a removal acts on: it must
// belong to the restaurant and not be removed, and it must not be the Owner's.
func (m *Members) target(ctx context.Context, q *store.Queries, rid, membershipID uuid.UUID) (store.MemberByIDRow, error) {
	cur, err := q.MemberByID(ctx, store.MemberByIDParams{ID: membershipID, RestaurantID: rid})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur.Status == "removed") {
		return store.MemberByIDRow{}, errMemberNotFound
	}
	if err != nil {
		return store.MemberByIDRow{}, fmt.Errorf("load membership: %w", err)
	}
	if cur.IsOwner {
		return store.MemberByIDRow{}, errOwnerProtected
	}
	return cur, nil
}

// TransferInput is an ownership transfer.
type TransferInput struct {
	NewOwnerUserID uuid.UUID
	Evidence       string
	// Version is the current Owner's membership version, as the member list
	// shows it; a stale one is a conflict.
	Version int32
}

// TransferOwnership makes an active member the Owner and the former Owner a
// Manager, in one transaction, with the evidence in the event (D-41, D-101).
// A restaurant without an active Owner is a conflict (no_active_owner), and
// the new Owner must be an active member whose user is active and a
// restaurant user (not_active_member).
// The caller (an internal user holding members.ownership_transfer) is the
// actor.
func (m *Members) TransferOwnership(ctx context.Context, rid, actor uuid.UUID, in TransferInput) error {
	evidence := strings.TrimSpace(in.Evidence)
	if evidence == "" || utf8.RuneCountInString(evidence) > MaxEvidenceLength {
		return ErrInvalidEvidence
	}
	now := m.now()
	return db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockRestaurantMembers(ctx, rid); err != nil {
			return fmt.Errorf("lock members: %w", err)
		}
		owner, err := q.CurrentOwner(ctx, rid)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoOwner
		}
		if err != nil {
			return fmt.Errorf("load owner: %w", err)
		}
		if owner.UserID == in.NewOwnerUserID {
			return errSameOwner
		}
		next, err := q.MemberByUser(ctx, store.MemberByUserParams{RestaurantID: rid, UserID: in.NewOwnerUserID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && next.Status != "active") {
			return errNotActive
		}
		if err != nil {
			return fmt.Errorf("load new owner: %w", err)
		}
		ownerRole, err := q.RestaurantRoleID(ctx, ownerRoleKey)
		if err != nil {
			return fmt.Errorf("load owner role: %w", err)
		}
		managerRole, err := q.RestaurantRoleID(ctx, managerRoleKey)
		if err != nil {
			return fmt.Errorf("load manager role: %w", err)
		}
		// The former Owner first: the unique index allows one active Owner.
		n, err := q.DemoteOwner(ctx, store.DemoteOwnerParams{RoleID: managerRole, Now: ts(now), ID: owner.ID, RestaurantID: rid, Version: in.Version})
		if err != nil {
			return fmt.Errorf("demote owner: %w", err)
		}
		if n != 1 {
			return errVersion
		}
		n, err = q.PromoteToOwner(ctx, store.PromoteToOwnerParams{RoleID: ownerRole, Now: ts(now), RestaurantID: rid, UserID: in.NewOwnerUserID})
		if err != nil {
			return fmt.Errorf("promote owner: %w", err)
		}
		if n != 1 {
			return errNotActive
		}
		_, err = audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{Name: "membership.ownership_transferred", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid,
			Payload: map[string]any{"from_user_id": owner.UserID.String(), "to_user_id": in.NewOwnerUserID.String(), "evidence": evidence}})
		return err
	})
}

// actorOf keeps the actor the access middleware put in ctx (with the role
// that granted the route); a call without one acts as the user.
func actorOf(ctx context.Context, user uuid.UUID) audit.Actor {
	if a, ok := audit.ActorFrom(ctx); ok {
		return a
	}
	return audit.Actor{Kind: "restaurant", UserID: user}
}
