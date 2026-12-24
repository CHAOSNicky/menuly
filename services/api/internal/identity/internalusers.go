package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// MinPlatformOwners is the fewest active users who may hold the internal-users
// capability, the Platform Owners (D-50).
const MinPlatformOwners = 2

// Limits of the internal-user contract (openapi.yaml), in characters.
const (
	maxEmailChars          = 320
	maxBreakGlassReasonLen = 500
)

var (
	errOwnerMinimum    = apperr.New(apperr.Conflict, "platform_owner_minimum", "At least two active Platform Owners must remain.")
	errEmailUnavail    = apperr.New(apperr.Conflict, "email_unavailable", "This email cannot be invited as an internal user.")
	errAlreadyDisabled = apperr.New(apperr.Conflict, "already_disabled", "This user is disabled.")
	errOwnFactor       = apperr.New(apperr.Forbidden, "own_factor", "You cannot reset your own second factor.")
	errUserNotFound    = apperr.New(apperr.NotFound, "not_found", "No such user.")

	// errNoOwnerCapability is a wiring error: without the capability the D-50
	// minimum cannot be counted, so nothing that relies on it may run.
	errNoOwnerCapability = errors.New("identity: no platform-owner capability configured")
)

// InviteLockKey is the advisory lock key that serializes the first
// invitations of one email, from the trimmed, lower-cased address. Every
// invitation path (internal users here, members in tenancy) takes it before it
// looks the email up. Pass it to LockThrottleKey.
func InviteLockKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return "invite:" + hex.EncodeToString(sum[:])
}

var (
	// ErrInvalidEmail means the address is not a plain email address.
	ErrInvalidEmail = errors.New("identity: invalid email")
	// ErrInvalidName means the full name is empty or too long.
	ErrInvalidName = errors.New("identity: invalid full name")
	// ErrInvalidText means a break-glass reason is empty or too long.
	ErrInvalidText = errors.New("identity: invalid text")
)

// InternalUsers manages the Menuly team's accounts: invitations, roles,
// disabling and second-factor resets. The HTTP handlers run it on app_tenant;
// the `menuly admin` commands run the Tx methods on app_platform.
type InternalUsers struct {
	Pool             *pgxpool.Pool // app_tenant (the API)
	Sessions         *Sessions
	EnqueueAuthEmail EnqueueAuthEmail
	// Capability is the capability whose active holders are the Platform
	// Owners; at least MinPlatformOwners of them must remain (D-50). It is set
	// by the route table, which knows the capability registry.
	Capability string
}

func (s *InternalUsers) now() time.Time { return s.Sessions.now() }

// ValidateEmail returns the trimmed address, or ErrInvalidEmail.
func ValidateEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || utf8.RuneCountInString(s) > maxEmailChars || strings.ContainsAny(s, " <>") {
		return "", ErrInvalidEmail
	}
	return s, nil
}

func validName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxFullName {
		return "", ErrInvalidName
	}
	return s, nil
}

// validText returns the trimmed text, or ErrInvalidText.
func validText(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > max {
		return "", ErrInvalidText
	}
	return s, nil
}

// The verification methods of a Platform Owner's reset: how the person was
// verified out of band (D-50). A break-glass reset records MethodBreakGlass.
const (
	MethodVideoCall  = "video_call"
	MethodInPerson   = "in_person"
	MethodPhoneKnown = "phone_known_number"
	MethodBreakGlass = "break_glass"
)

// ErrInvalidMethod means the verification method is not one of the closed set.
var ErrInvalidMethod = errors.New("identity: invalid verification method")

// InternalUser is an internal user as the list shows it.
type InternalUser struct {
	ID           uuid.UUID
	Email        string
	FullName     string
	Status       string
	Roles        []string
	TOTPEnrolled bool
	LastLoginAt  *time.Time
	CreatedAt    time.Time
}

// List returns every internal user.
func (s *InternalUsers) List(ctx context.Context) ([]InternalUser, error) {
	rows, err := store.New(s.Pool).ListInternalUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list internal users: %w", err)
	}
	out := make([]InternalUser, 0, len(rows))
	for _, r := range rows {
		u := InternalUser{ID: r.ID, Email: r.Email, FullName: r.FullName, Status: r.Status, Roles: r.Roles,
			TOTPEnrolled: r.TotpEnrolled, CreatedAt: r.CreatedAt.Time}
		if r.LastLoginAt.Valid {
			t := r.LastLoginAt.Time
			u.LastLoginAt = &t
		}
		out = append(out, u)
	}
	return out, nil
}

// InviteInternalInput is an invitation of an internal user.
type InviteInternalInput struct {
	Email    string
	FullName string
	Role     string
	Locale   *string // the language of the email, nil when none was picked
}

// InternalInvitation is what an invitation created.
type InternalInvitation struct {
	UserID       uuid.UUID
	InvitationID uuid.UUID // the auth_tokens row
	ExpiresAt    time.Time
}

// Invite invites an internal user in one transaction on the API's pool.
func (s *InternalUsers) Invite(ctx context.Context, actor uuid.UUID, in InviteInternalInput) (InternalInvitation, error) {
	var inv InternalInvitation
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) (err error) {
		inv, err = s.InviteTx(ctx, tx, actor, in)
		return err
	})
	return inv, err
}

// InviteTx creates the invited internal user (or starts a new link for one who
// is still invited), assigns the role, writes the invitation token without its
// hash, enqueues the email job that mints it (7 days, D-100) and records
// user.invited, all in tx. An email that belongs to anyone else is a conflict.
// actor is the inviting user, or uuid.Nil for a command.
func (s *InternalUsers) InviteTx(ctx context.Context, tx pgx.Tx, actor uuid.UUID, in InviteInternalInput) (InternalInvitation, error) {
	email, err := ValidateEmail(in.Email)
	if err != nil {
		return InternalInvitation{}, err
	}
	name, err := validName(in.FullName)
	if err != nil {
		return InternalInvitation{}, err
	}
	locale, err := PickedLocale(in.Locale)
	if err != nil {
		return InternalInvitation{}, err
	}
	if s.EnqueueAuthEmail == nil {
		return InternalInvitation{}, errors.New("identity: no auth email queue")
	}
	q := store.New(tx)
	roles, err := q.InternalRolesByKey(ctx, []string{in.Role})
	if err != nil {
		return InternalInvitation{}, fmt.Errorf("load role: %w", err)
	}
	if len(roles) != 1 {
		return InternalInvitation{}, apperr.Invalid("validation", map[string]string{"role": "unknown_role"})
	}
	// Two first invitations of one email must not both find no user and both
	// insert one: serialize on the email until the transaction ends.
	if err := q.LockThrottleKey(ctx, InviteLockKey(email)); err != nil {
		return InternalInvitation{}, fmt.Errorf("lock invitation email: %w", err)
	}
	now := s.now()
	inv := InternalInvitation{InvitationID: ids.New(), ExpiresAt: now.Add(InvitationLifetime)}
	granter := uuid.NullUUID{UUID: actor, Valid: actor != uuid.Nil}

	u, err := q.UserByEmail(ctx, email)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		inv.UserID = ids.New()
		if err := q.InsertInvitedInternalUser(ctx, store.InsertInvitedInternalUserParams{ID: inv.UserID, Email: email, FullName: name, UiLocale: locale, Now: ts(now)}); err != nil {
			return InternalInvitation{}, fmt.Errorf("insert user: %w", err)
		}
	case err != nil:
		return InternalInvitation{}, fmt.Errorf("load user: %w", err)
	case u.Kind != "internal" || u.Status != "invited":
		return InternalInvitation{}, errEmailUnavail
	default:
		inv.UserID = u.ID
		if err := q.ReinviteInternalUser(ctx, store.ReinviteInternalUserParams{ID: u.ID, FullName: name, UiLocale: locale, Now: ts(now)}); err != nil {
			return InternalInvitation{}, fmt.Errorf("update user: %w", err)
		}
		if err := q.ExpireLiveTokens(ctx, store.ExpireLiveTokensParams{Now: ts(now), UserID: u.ID, Purpose: "invitation"}); err != nil {
			return InternalInvitation{}, fmt.Errorf("end earlier invitations: %w", err)
		}
	}
	if err := q.DeleteInternalRoleAssignments(ctx, inv.UserID); err != nil {
		return InternalInvitation{}, fmt.Errorf("clear roles: %w", err)
	}
	if err := q.InsertInternalRoleAssignment(ctx, store.InsertInternalRoleAssignmentParams{UserID: inv.UserID, RoleID: roles[0].ID, GrantedBy: granter, Now: ts(now)}); err != nil {
		return InternalInvitation{}, fmt.Errorf("assign role: %w", err)
	}
	if err := q.InsertAuthToken(ctx, store.InsertAuthTokenParams{ID: inv.InvitationID, UserID: inv.UserID, Purpose: "invitation",
		MembershipIds: []uuid.UUID{}, ExpiresAt: ts(inv.ExpiresAt), Now: ts(now)}); err != nil {
		return InternalInvitation{}, fmt.Errorf("insert invitation token: %w", err)
	}
	if err := s.EnqueueAuthEmail(ctx, tx, inv.InvitationID); err != nil {
		return InternalInvitation{}, err
	}
	if err := RecordInvitationEvent(ctx, tx, "internal", audit.Event{Name: "user.invited", TargetType: "user", TargetID: inv.UserID,
		Payload: map[string]any{"invited_role": in.Role, "expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339), "invitation_id": inv.InvitationID.String()}}); err != nil {
		return InternalInvitation{}, err
	}
	return inv, nil
}

// SetRoles replaces the roles of an internal user. It is refused when it would
// leave fewer than MinPlatformOwners active holders of the capability (D-50).
// Nothing changes, and nothing is recorded, when the roles are the same.
func (s *InternalUsers) SetRoles(ctx context.Context, actor, target uuid.UUID, keys []string) error {
	if s.Capability == "" {
		return errNoOwnerCapability
	}
	keys = slices.Clone(keys)
	slices.Sort(keys)
	keys = slices.Compact(keys)
	if len(keys) == 0 {
		return apperr.Invalid("validation", map[string]string{"roles": "required"})
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		roles, err := q.InternalRolesByKey(ctx, keys)
		if err != nil {
			return fmt.Errorf("load roles: %w", err)
		}
		if len(roles) != len(keys) {
			return apperr.Invalid("validation", map[string]string{"roles": "unknown_role"})
		}
		if err := q.LockInternalOwners(ctx); err != nil {
			return fmt.Errorf("lock platform owners: %w", err)
		}
		u, err := q.InternalUserForUpdate(ctx, target)
		if errors.Is(err, pgx.ErrNoRows) {
			return errUserNotFound
		}
		if err != nil {
			return fmt.Errorf("load user: %w", err)
		}
		if u.Status == "disabled" {
			return errAlreadyDisabled
		}
		from, err := q.InternalUserRoleKeys(ctx, target)
		if err != nil {
			return fmt.Errorf("load current roles: %w", err)
		}
		if slices.Equal(from, keys) {
			return nil
		}
		roleIDs := make([]uuid.UUID, len(roles))
		for i, r := range roles {
			roleIDs[i] = r.ID
		}
		keeps, err := q.RolesHoldCapability(ctx, store.RolesHoldCapabilityParams{RoleIds: roleIDs, Capability: s.Capability})
		if err != nil {
			return fmt.Errorf("check capability: %w", err)
		}
		if !keeps {
			if err := s.checkMinimum(ctx, q, target, u.Status); err != nil {
				return err
			}
		}
		now := s.now()
		if err := q.DeleteInternalRoleAssignments(ctx, target); err != nil {
			return fmt.Errorf("clear roles: %w", err)
		}
		for _, r := range roles {
			if err := q.InsertInternalRoleAssignment(ctx, store.InsertInternalRoleAssignmentParams{UserID: target, RoleID: r.ID,
				GrantedBy: uuid.NullUUID{UUID: actor, Valid: actor != uuid.Nil}, Now: ts(now)}); err != nil {
				return fmt.Errorf("assign role: %w", err)
			}
		}
		_, err = audit.Record(ctx, tx, audit.Event{Name: "user.internal_roles_changed", TargetType: "user", TargetID: target,
			Payload: map[string]any{"from": nonNil(from), "to": keys}})
		return err
	})
}

// Disable disables an internal user and revokes every session of the user. It
// is refused when it would leave fewer than MinPlatformOwners active holders
// of the capability (D-50).
func (s *InternalUsers) Disable(ctx context.Context, target uuid.UUID) error {
	if s.Capability == "" {
		return errNoOwnerCapability
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockInternalOwners(ctx); err != nil {
			return fmt.Errorf("lock platform owners: %w", err)
		}
		u, err := q.InternalUserForUpdate(ctx, target)
		if errors.Is(err, pgx.ErrNoRows) {
			return errUserNotFound
		}
		if err != nil {
			return fmt.Errorf("load user: %w", err)
		}
		if u.Status == "disabled" {
			return errAlreadyDisabled
		}
		if err := s.checkMinimum(ctx, q, target, u.Status); err != nil {
			return err
		}
		if err := q.DisableUser(ctx, store.DisableUserParams{Now: ts(s.now()), ID: target}); err != nil {
			return fmt.Errorf("disable user: %w", err)
		}
		if err := q.ExpireLiveTokens(ctx, store.ExpireLiveTokensParams{Now: ts(s.now()), UserID: target, Purpose: "invitation"}); err != nil {
			return fmt.Errorf("end invitations: %w", err)
		}
		revoked, err := s.Sessions.RevokeAllForUser(ctx, tx, target, uuid.Nil)
		if err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		if _, err := audit.Record(ctx, tx, audit.Event{Name: "user.disabled", TargetType: "user", TargetID: target}); err != nil {
			return err
		}
		if revoked == 0 {
			return nil
		}
		return recordScoped(ctx, tx, scope{internal: true}, audit.Event{Name: "auth.session_revoked", TargetType: "user", TargetID: target,
			Payload: map[string]any{"reason": "user_disabled"}}, nil)
	})
}

// checkMinimum refuses the removal of target's hold on the capability when
// target is an active holder and fewer than MinPlatformOwners other active
// holders would remain. The caller holds the platform-owners lock, so two
// removals never both see the old count.
func (s *InternalUsers) checkMinimum(ctx context.Context, q *store.Queries, target uuid.UUID, status string) error {
	if s.Capability == "" {
		return errNoOwnerCapability
	}
	if status != "active" {
		return nil // an invited user is not counted
	}
	holds, err := q.UserHoldsCapability(ctx, store.UserHoldsCapabilityParams{UserID: target, Capability: s.Capability})
	if err != nil {
		return fmt.Errorf("check holder: %w", err)
	}
	if !holds {
		return nil
	}
	n, err := q.CountActiveCapabilityHolders(ctx, s.Capability)
	if err != nil {
		return fmt.Errorf("count platform owners: %w", err)
	}
	if n-1 < MinPlatformOwners {
		return errOwnerMinimum
	}
	return nil
}

// ResetTOTP removes a user's second factor on behalf of a Platform Owner after
// an out-of-band identity check; verificationMethod says how the person was
// verified. A user cannot reset their own factor.
func (s *InternalUsers) ResetTOTP(ctx context.Context, actor, target uuid.UUID, verificationMethod string) error {
	if !slices.Contains([]string{MethodVideoCall, MethodInPerson, MethodPhoneKnown}, verificationMethod) {
		return ErrInvalidMethod
	}
	if actor == target {
		return errOwnFactor
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		return s.ResetTOTPTx(ctx, tx, target, actor.String(), verificationMethod)
	})
}

// ResetTOTPTx deletes the user's factor and recovery codes, revokes every
// session of the user and records auth.totp_reset (a platform event; resetBy
// is a user ID, or "break_glass") and, when a session was revoked,
// auth.session_revoked, all in tx. auth.session_revoked is scoped like a
// login: one tenant event per active membership of a restaurant user, a
// platform event for an internal user (doc 09 §4.4). The next login enrols a
// new factor.
func (s *InternalUsers) ResetTOTPTx(ctx context.Context, tx pgx.Tx, target uuid.UUID, resetBy, method string) error {
	q := store.New(tx)
	u, err := q.UserForUpdate(ctx, target)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound
	}
	if err != nil {
		return fmt.Errorf("load user: %w", err)
	}
	if err := q.DeleteTOTPFactor(ctx, target); err != nil {
		return fmt.Errorf("delete factor: %w", err)
	}
	if err := q.DeleteRecoveryCodes(ctx, target); err != nil {
		return fmt.Errorf("delete recovery codes: %w", err)
	}
	revoked, err := s.Sessions.RevokeAllForUser(ctx, tx, target, uuid.Nil)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	if _, err := audit.Record(ctx, tx, audit.Event{Name: "auth.totp_reset", TargetType: "user", TargetID: target,
		Payload: map[string]any{"reset_by": resetBy, "verification_method": method}}); err != nil {
		return err
	}
	if revoked == 0 {
		return nil
	}
	sc := scope{internal: u.Kind == "internal"}
	if !sc.internal {
		// The memberships are read through self_read, keyed on app.user_id.
		if err := setUser(ctx, tx, target.String()); err != nil {
			return err
		}
		if sc.memberships, err = q.ActiveMemberships(ctx, target); err != nil {
			return fmt.Errorf("load memberships: %w", err)
		}
		if err := setUser(ctx, tx, ""); err != nil {
			return err
		}
	}
	return recordScoped(ctx, tx, sc, audit.Event{Name: "auth.session_revoked", TargetType: "user", TargetID: target,
		Payload: map[string]any{"reason": "totp_reset"}}, nil)
}

// setUser sets app.user_id for the rest of the transaction.
func setUser(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, id); err != nil {
		return fmt.Errorf("set app.user_id: %w", err)
	}
	return nil
}

// UserIDByEmail returns the ID of the user with the email, or pgx.ErrNoRows.
func UserIDByEmail(ctx context.Context, tx pgx.Tx, email string) (uuid.UUID, error) {
	u, err := store.New(tx).UserByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		return uuid.Nil, err
	}
	return u.ID, nil
}

// RecordBreakGlass records auth.break_glass_used in tx; target is the user the
// procedure acts on. operator is the issue label issue-<n>, never a name.
func RecordBreakGlass(ctx context.Context, tx pgx.Tx, target uuid.UUID, operator, reason string) error {
	reason, err := validText(reason, maxBreakGlassReasonLen)
	if err != nil {
		return err
	}
	_, err = audit.Record(ctx, tx, audit.Event{Name: "auth.break_glass_used", TargetType: "user", TargetID: target, Payload: map[string]any{"operator": operator, "reason": reason}})
	return err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
