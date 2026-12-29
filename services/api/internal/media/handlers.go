package media

import (
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// Handlers serves the upload endpoints of the two dashboards. The access
// middleware has checked the session, the restaurant and the capability.
// Purposes that need another capability have their own paths, served by For;
// without it the handlers take and find nothing.
type Handlers struct {
	Service  *Service
	purposes []string
}

// For returns the handlers of the upload paths of the purposes.
func (h *Handlers) For(purposes ...string) *Handlers {
	return &Handlers{Service: h.Service, purposes: purposes}
}

type assetJSON struct {
	AssetID         uuid.UUID `json:"asset_id"`
	State           string    `json:"state"`
	RejectionReason *string   `json:"rejection_reason"`
	PageCount       *int      `json:"page_count"`
}

func toAssetJSON(a Asset) assetJSON {
	out := assetJSON{AssetID: a.ID, State: a.State}
	if a.RejectionReason != "" {
		out.RejectionReason = &a.RejectionReason
	}
	if a.PageCount > 0 {
		out.PageCount = &a.PageCount
	}
	return out
}

// principal returns the restaurant of the route and the user of the request.
func principal(w http.ResponseWriter, r *http.Request) (rid, user uuid.UUID, ok bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return uuid.Nil, uuid.Nil, false
	}
	return p.RestaurantID, p.UserID, true
}

// assetID parses {aid}; anything else is an unknown upload.
func assetID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "aid"))
	if err != nil || id == uuid.Nil {
		httpx.WriteError(w, r, errUploadNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// Request signs an upload (POST …/uploads). The body's purpose is one of the
// path's.
func (h *Handlers) Request(w http.ResponseWriter, r *http.Request) {
	rid, user, ok := principal(w, r)
	if !ok {
		return
	}
	var body struct {
		Purpose     string `json:"purpose"`
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		ByteSize    int64  `json:"byte_size"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	in := NewUpload(body)
	if !slices.Contains(h.purposes, in.Purpose) {
		in.Purpose = "" // refused as unknown: the others need other capabilities
	}
	id, up, err := h.Service.Request(r.Context(), rid, user, in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, struct {
		AssetID uuid.UUID         `json:"asset_id"`
		URL     string            `json:"url"`
		Fields  map[string]string `json:"fields"`
	}{id, up.URL, up.Fields})
}

// Complete says the file is uploaded (POST …/uploads/{aid}/complete).
func (h *Handlers) Complete(w http.ResponseWriter, r *http.Request) {
	rid, user, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := assetID(w, r)
	if !ok {
		return
	}
	a, err := h.Service.Complete(r.Context(), rid, user, id, h.purposes...)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, toAssetJSON(a))
}

// Get returns the state of an upload (GET …/uploads/{aid}).
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	rid, user, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := assetID(w, r)
	if !ok {
		return
	}
	a, err := h.Service.Get(r.Context(), rid, user, id, h.purposes...)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAssetJSON(a))
}
