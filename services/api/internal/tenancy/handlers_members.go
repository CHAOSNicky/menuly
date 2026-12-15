package tenancy

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// maxMemberBody bounds the JSON body of a member request.
const maxMemberBody = 16 << 10

// MemberHandlers serves the member endpoints of the restaurant dashboard and
// the ownership transfer of the admin dashboard. The access middleware has
// checked the session, the restaurant and the capability of each route; the
// handlers read the principal it left in the context.
type MemberHandlers struct {
	Members *Members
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
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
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
	}
	if err := decode(w, r, &in); err != nil || in.Email == nil || in.FullName == nil || in.Role == nil {
		badRequest(w, r)
		return
	}
	inv, err := h.Members.Invite(r.Context(), p.RestaurantID, p.UserID, InviteInput{Email: *in.Email, FullName: *in.FullName, Role: *in.Role})
	if invalidInput(err) {
		badRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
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
	if err := decode(w, r, &in); err != nil || in.Role == nil || in.Version == nil {
		badRequest(w, r)
		return
	}
	err := h.Members.ChangeRole(r.Context(), p.RestaurantID, p.UserID, mid, *in.Role, *in.Version)
	if invalidInput(err) {
		badRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": mid, "role": *in.Role, "version": *in.Version + 1})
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
	if err := h.Members.Remove(r.Context(), p.RestaurantID, p.UserID, mid); err != nil {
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
	if err := decode(w, r, &in); err != nil || in.NewOwnerUserID == nil || in.Evidence == nil || in.Version == nil {
		badRequest(w, r)
		return
	}
	err := h.Members.TransferOwnership(r.Context(), p.RestaurantID, p.UserID,
		TransferInput{NewOwnerUserID: *in.NewOwnerUserID, Evidence: *in.Evidence, Version: *in.Version})
	if invalidInput(err) {
		badRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"restaurant_id": p.RestaurantID, "owner_user_id": *in.NewOwnerUserID})
}

// invalidInput reports a request the service refused as malformed.
func invalidInput(err error) bool {
	return errors.Is(err, ErrInvalidRole) || errors.Is(err, ErrInvalidEmail) ||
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

// decode reads one JSON object of at most maxMemberBody bytes into dst,
// refusing unknown fields and trailing data.
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMemberBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

func badRequest(w http.ResponseWriter, r *http.Request) {
	httpx.WriteStatus(w, r, http.StatusBadRequest, "invalid_request")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
