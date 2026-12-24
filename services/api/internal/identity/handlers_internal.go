package identity

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// InternalHandlers serves the internal-user endpoints of the admin dashboard.
// The access middleware has checked the session and the capability of each
// route (internal.users.manage, auth.totp.reset) and left the session and the
// actor in the context.
type InternalHandlers struct {
	Users *InternalUsers
}

type internalUserJSON struct {
	ID           uuid.UUID  `json:"id"`
	Email        string     `json:"email"`
	FullName     string     `json:"full_name"`
	Status       string     `json:"status"`
	Roles        []string   `json:"roles"`
	TOTPEnrolled bool       `json:"totp_enrolled"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// actor returns the user of the request's session.
func actorID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	s, ok := SessionFrom(r.Context())
	if !ok {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return uuid.Nil, false
	}
	return s.UserID, true
}

// pathUserID parses {id}; anything but a UUID is an unknown user.
func pathUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return uuid.Nil, false
	}
	return id, true
}

// invalidInput reports an error of the request's own content.
func invalidInput(err error) bool {
	return errors.Is(err, ErrInvalidEmail) || errors.Is(err, ErrInvalidName) || errors.Is(err, ErrInvalidText) || errors.Is(err, ErrInvalidMethod)
}

// List returns the internal users (GET /api/admin/internal-users).
func (h *InternalHandlers) List(w http.ResponseWriter, r *http.Request) {
	us, err := h.Users.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]internalUserJSON, 0, len(us))
	for _, u := range us {
		out = append(out, internalUserJSON(u))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": out})
}

// Invite invites an internal user (POST /api/admin/internal-users).
func (h *InternalHandlers) Invite(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(w, r)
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
	inv, err := h.Users.Invite(r.Context(), actor, InviteInternalInput{Email: *in.Email, FullName: *in.FullName, Role: *in.Role, Locale: in.UILocale})
	if invalidInput(err) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"user_id": inv.UserID, "invitation_id": inv.InvitationID, "expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// SetRoles replaces an internal user's roles (PUT /api/admin/internal-users/{id}/roles).
func (h *InternalHandlers) SetRoles(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(w, r)
	if !ok {
		return
	}
	id, ok := pathUserID(w, r)
	if !ok {
		return
	}
	var in struct {
		Roles *[]string `json:"roles"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Roles == nil || len(*in.Roles) > 20 {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Users.SetRoles(r.Context(), actor, id, *in.Roles); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Disable disables an internal user (POST /api/admin/internal-users/{id}/disable).
func (h *InternalHandlers) Disable(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUserID(w, r)
	if !ok {
		return
	}
	if err := h.Users.Disable(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ResetTOTP removes a user's second factor (POST /api/admin/users/{id}/totp-reset).
func (h *InternalHandlers) ResetTOTP(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(w, r)
	if !ok {
		return
	}
	id, ok := pathUserID(w, r)
	if !ok {
		return
	}
	var in struct {
		VerificationMethod *string `json:"verification_method"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.VerificationMethod == nil {
		httpx.BadRequest(w, r)
		return
	}
	err := h.Users.ResetTOTP(r.Context(), actor, id, *in.VerificationMethod)
	if invalidInput(err) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
