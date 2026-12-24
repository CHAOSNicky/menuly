package tenancy

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

// MemberHandlers serves the member endpoints of the restaurant dashboard and
// the ownership transfer of the admin dashboard. The access middleware has
// checked the session, the restaurant and the capability of each route; the
// handlers read the principal it left in the context.
type MemberHandlers struct {
	Members *Members
	Keys    identity.Keys // the lookup key of the email hash in log lines
}

type memberJSON struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Role      string    `json:"role"`
	IsOwner   bool      `json:"is_owner"`
	Status    string    `json:"status"`
	Version   int32     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	// CanApprove: the member may approve, or be named as having agreed (D-11, D-108).
	CanApprove bool `json:"can_approve"`
}

// List returns the active and invited members (GET /api/restaurants/{rid}/members).
func (h *MemberHandlers) List(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	ms, err := h.Members.List(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]memberJSON, 0, len(ms))
	for _, m := range ms {
		out = append(out, memberJSON(m))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"members": out})
}

// Invite invites a person (POST /api/restaurants/{rid}/members).
func (h *MemberHandlers) Invite(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Email    *string `json:"email"`
		FullName *string `json:"full_name"`
		Role     *string `json:"role"`
		UILocale *string `json:"ui_locale"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Email == nil || in.FullName == nil || in.Role == nil {
		httpx.BadRequest(w, r)
		return
	}
	inv, err := h.Members.Invite(r.Context(), p.RestaurantID, p.UserID, InviteInput{Email: *in.Email, FullName: *in.FullName, Role: *in.Role, Locale: in.UILocale})
	if invalidInput(err) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if inv.Suppressed {
		// Answered like a real invitation (doc 03 §12); only this line tells.
		audit.LogEvent(r.Context(), httpx.Logger(r), "user.invite_suppressed",
			slog.String("reason", "invite_suppressed"), slog.String("email_hash", identity.EmailHash(h.Keys, *in.Email)))
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"membership_id": inv.MembershipID, "user_id": inv.UserID, "invitation_id": inv.InvitationID,
		"expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// ChangeRole changes a member's role (PATCH /api/restaurants/{rid}/members/{mid}).
func (h *MemberHandlers) ChangeRole(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	mid, ok := memberID(w, r)
	if !ok {
		return
	}
	var in struct {
		Role    *string `json:"role"`
		Version *int32  `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Role == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	version, err := h.Members.ChangeRole(r.Context(), p.RestaurantID, p.UserID, mid, *in.Role, *in.Version)
	if invalidInput(err) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": mid, "role": *in.Role, "version": version})
}

// Remove removes a member (DELETE /api/restaurants/{rid}/members/{mid}).
func (h *MemberHandlers) Remove(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	mid, ok := memberID(w, r)
	if !ok {
		return
	}
	if err := h.Members.Remove(r.Context(), p.RestaurantID, p.UserID, mid, p.Kind == "internal" && p.Has(authz.RestaurantsMembersManage)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TransferOwnership moves the Owner role to another active member (POST
// /api/admin/restaurants/{rid}/ownership-transfer).
func (h *MemberHandlers) TransferOwnership(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		NewOwnerUserID *uuid.UUID `json:"new_owner_user_id"`
		Evidence       *string    `json:"evidence"`
		Version        *int32     `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.NewOwnerUserID == nil || in.Evidence == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	err := h.Members.TransferOwnership(r.Context(), p.RestaurantID, p.UserID,
		TransferInput{NewOwnerUserID: *in.NewOwnerUserID, Evidence: *in.Evidence, Version: *in.Version})
	if invalidInput(err) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"restaurant_id": p.RestaurantID, "owner_user_id": *in.NewOwnerUserID})
}

// invalidInput reports a request the service refused as malformed.
func invalidInput(err error) bool {
	return errors.Is(err, ErrInvalidRole) || errors.Is(err, identity.ErrInvalidEmail) ||
		errors.Is(err, ErrInvalidName) || errors.Is(err, ErrInvalidEvidence)
}

func principal(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// memberID parses {mid}; anything but a UUID is an unknown member.
func memberID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "mid"))
	if err != nil || id == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return uuid.Nil, false
	}
	return id, true
}

type counterAccessJSON struct {
	ID   uuid.UUID `json:"id"`
	IsOn bool      `json:"is_on"`
}

// CounterAccess is GET …/counter-access.
func (h *MemberHandlers) CounterAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	list, err := h.Members.CounterAccessList(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]counterAccessJSON, 0, len(list))
	for _, c := range list {
		out = append(out, counterAccessJSON(c))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"members": out})
}

// SetCounterAccess is PUT …/counter-access/{mid}.
func (h *MemberHandlers) SetCounterAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "mid"))
	if err != nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		IsOn *bool `json:"is_on"`
		From *bool `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.IsOn == nil || in.From == nil {
		httpx.BadRequest(w, r)
		return
	}
	state, err := h.Members.SetCounterAccess(r.Context(), p.RestaurantID, p.UserID, id, *in.From, *in.IsOn)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, counterAccessJSON(state))
}
