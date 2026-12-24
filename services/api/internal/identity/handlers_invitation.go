package identity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// maxFullName is the longest full name in characters (users.full_name).
const maxFullName = 120

// errOwnerExists answers the accept of an Owner invitation when the
// restaurant has an active Owner (409 owner_exists); the membership stays
// invited.
var errOwnerExists = apperr.New(apperr.Conflict, "owner_exists", "The restaurant has an active Owner already.")

// AcceptInvitation activates the memberships of an invitation (POST
// /api/auth/invitations/accept). The invitee opens the emailed link, whose
// fragment holds the token, and the page posts it here. A new user chooses a
// password and may correct their name; a user who already has an account
// keeps it, and a password in the request is ignored. The token works once,
// within 7 days (D-100), and its memberships must still be invited (a removed
// member's link is dead). An internal invitation is accepted at admin. only,
// a restaurant invitation at app. only; an internal user then logs in and
// enrols the mandatory second factor (D-09). The user then logs in.
//
// The attempt is reserved before the token is checked and released only when
// the token was right.
func (h *AuthHandlers) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Token    *string `json:"token"`
		Password *string `json:"password"`
		FullName *string `json:"full_name"`
		UILocale *string `json:"ui_locale"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Token == nil ||
		tooLong(*in.Token, maxTokenInput) || (in.Password != nil && tooLong(*in.Password, maxPasswordInput)) ||
		(in.FullName != nil && (strings.TrimSpace(*in.FullName) == "" || tooLong(*in.FullName, maxFullName))) ||
		(in.UILocale != nil && !ValidLocale(*in.UILocale)) {
		httpx.BadRequest(w, r)
		return
	}
	// Validation errors come first and never count as failed attempts.
	if in.Password != nil {
		if err := ValidatePassword(*in.Password); err != nil {
			httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"password": "length"}))
			return
		}
	}
	now := h.Sessions.now()
	// Only a wrong token counts, against the per-IP limit (D-100).
	ipKey, err := h.clientIPKey(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	att, err := h.Throttle.ReserveIP(ctx, h.Pool, ipKey, now)
	if err != nil {
		if errors.Is(err, ErrThrottled) {
			httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
			return
		}
		httpx.WriteError(w, r, err)
		return
	}

	tokenHash := HashToken(*in.Token)
	t, err := store.New(h.Pool).InvitationToken(ctx, store.InvitationTokenParams{TokenHash: tokenHash, Now: ts(now)})
	switch {
	case errors.Is(err, pgx.ErrNoRows), err == nil && (t.Kind != h.userKind() || t.Status == "disabled"):
		h.invalidInvitation(w, r)
		return
	case err != nil:
		httpx.WriteError(w, r, fmt.Errorf("load invitation: %w", err))
		return
	}
	// A user without a password chooses one; an existing account keeps its own.
	existing := t.Status == "active"
	var newHash string
	if !existing {
		if in.Password == nil {
			// The token was right: this is a validation error, not a failure.
			if err := att.Release(ctx, h.Pool); err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			httpx.BadRequest(w, r)
			return
		}
		if newHash, err = hashPassword(ctx, *in.Password); err != nil {
			h.hashFailed(w, r, att, err, "hash password")
			return
		}
	}

	// Lock order (R7): a removal or a re-invitation of a membership takes the
	// restaurant's member lock, then reads or changes its rows and the token.
	// Accept takes the same locks first, one per restaurant of the token in
	// restaurant_id order (so two accepts never wait on each other in a
	// circle), and only then locks and uses the token row and reads the
	// memberships again. The first read, without a lock, only finds the
	// restaurants to lock.
	var restaurants []uuid.UUID
	if t.Kind != "internal" {
		if restaurants, err = h.tokenRestaurants(ctx, t); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: t.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, rid := range restaurants {
			if err := q.LockRestaurantMembers(ctx, rid); err != nil {
				return fmt.Errorf("lock members: %w", err)
			}
		}
		// Of two uses of one token, only one updates the row.
		n, err := q.UseInvitationToken(ctx, store.UseInvitationTokenParams{Now: ts(now), ID: t.ID})
		if err != nil {
			return fmt.Errorf("use invitation token: %w", err)
		}
		if n != 1 {
			return errInvalidToken
		}
		// An internal user's invitation carries the roles given at the invitation
		// (D-09); a restaurant user's carries invited memberships.
		var ms []store.InvitedMembershipsRow
		var roles []store.InternalRolesRow
		if t.Kind == "internal" {
			if roles, err = q.InternalRoles(ctx, t.UserID); err != nil {
				return fmt.Errorf("load internal roles: %w", err)
			}
			if len(roles) == 0 {
				return errInvalidToken // the roles were removed
			}
		} else {
			if ms, err = q.InvitedMemberships(ctx, store.InvitedMembershipsParams{Ids: t.MembershipIds, UserID: t.UserID}); err != nil {
				return fmt.Errorf("load invited memberships: %w", err)
			}
			if len(ms) == 0 {
				return errInvalidToken // every membership was removed or is already active
			}
		}
		if !existing {
			var name pgtype.Text
			if in.FullName != nil {
				name = textOf(strings.TrimSpace(*in.FullName))
			}
			n, err := q.ActivateInvitedUser(ctx, store.ActivateInvitedUserParams{PasswordHash: textOf(newHash), FullName: name, Now: ts(now), ID: t.UserID})
			if err != nil {
				return fmt.Errorf("activate user: %w", err)
			}
			if n != 1 {
				// Another accept (of another invitation of this user) set the
				// password first: answer as for an existing account, and the
				// password of this request is not set.
				existing = true
			}
		}
		// The language of the browser becomes that of a new account only; an
		// account that exists keeps its own.
		if !existing && in.UILocale != nil {
			if err := q.SetUILocale(ctx, store.SetUILocaleParams{UiLocale: *in.UILocale, Now: ts(now), ID: t.UserID}); err != nil {
				return fmt.Errorf("set ui locale: %w", err)
			}
		}
		actor := audit.Actor{Kind: t.Kind, UserID: t.UserID, DeviceClass: DeviceClass(r.UserAgent())}
		since := int64(now.Sub(t.CreatedAt.Time).Seconds())
		if len(roles) > 0 {
			actor.Role = roles[0].Key
			actx := audit.WithSource(audit.WithActor(ctx, actor), string(h.App))
			if err := RecordInvitationEvent(actx, tx, t.Kind, audit.Event{Name: "user.invitation_accepted", TargetType: "user", TargetID: t.UserID,
				Payload: map[string]any{"invitation_id": t.ID.String(), "seconds_since_invite": max(since, 0)}}); err != nil {
				return err
			}
		}
		for _, m := range ms {
			// Each membership is changed, and its event recorded, in its own
			// restaurant's scope.
			if err := setRestaurant(ctx, tx, m.RestaurantID.String()); err != nil {
				return err
			}
			if m.IsOwner {
				// An Owner invitation never makes a second Owner: another
				// became active since (a transfer, an earlier accept). The
				// membership stays invited and the token unused.
				has, err := q.RestaurantHasActiveOwner(ctx, m.RestaurantID)
				if err != nil {
					return fmt.Errorf("check active owner: %w", err)
				}
				if has {
					return errOwnerExists
				}
			}
			n, err := q.ActivateMembership(ctx, store.ActivateMembershipParams{Now: ts(now), ID: m.ID, RestaurantID: m.RestaurantID, UserID: t.UserID})
			if err != nil {
				return fmt.Errorf("activate membership: %w", err)
			}
			if n != 1 {
				return errInvalidToken // no longer invited: removed or re-invited meanwhile
			}
			actor.Role = m.Role
			actx := audit.WithSource(audit.WithActor(ctx, actor), string(h.App))
			if err := RecordInvitationEvent(actx, tx, t.Kind, audit.Event{Name: "user.invitation_accepted", RestaurantID: m.RestaurantID,
				TargetType: "user", TargetID: t.UserID,
				Payload: map[string]any{"invitation_id": t.ID.String(), "seconds_since_invite": max(since, 0)}}); err != nil {
				return err
			}
		}
		if err := setRestaurant(ctx, tx, ""); err != nil {
			return err
		}
		return att.Release(ctx, tx)
	})
	if errors.Is(err, errInvalidToken) {
		h.invalidInvitation(w, r)
		return
	}
	if errors.Is(err, errOwnerExists) {
		// The token was right: the refusal is not a failed attempt.
		if relErr := att.Release(ctx, h.Pool); relErr != nil {
			httpx.WriteError(w, r, relErr)
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.authLogger(r).InfoContext(ctx, "invitation accepted", "user_id", t.UserID.String(), "auth_id", t.ID.String())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"existing_account": existing})
}

// tokenRestaurants returns the distinct restaurants of the token's invited
// memberships, in restaurant_id order, read without a lock (the memberships
// are read again under the locks).
func (h *AuthHandlers) tokenRestaurants(ctx context.Context, t store.InvitationTokenRow) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: t.UserID}, func(tx pgx.Tx) error {
		ms, err := store.New(tx).InvitedMemberships(ctx, store.InvitedMembershipsParams{Ids: t.MembershipIds, UserID: t.UserID})
		if err != nil {
			return fmt.Errorf("load invited memberships: %w", err)
		}
		for _, m := range ms {
			out = append(out, m.RestaurantID)
		}
		return nil
	})
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(out), err
}

func (h *AuthHandlers) invalidInvitation(w http.ResponseWriter, r *http.Request) {
	h.authLogger(r).InfoContext(r.Context(), "invitation refused: invalid token")
	httpx.WriteStatus(w, r, http.StatusBadRequest, "invalid_token")
}
