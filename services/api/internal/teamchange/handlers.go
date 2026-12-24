package teamchange

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// Handlers serves the change requests of the admin dashboard. The access
// middleware has checked the restaurant and the capability.
type Handlers struct {
	Requests *Requests
}

type requestJSON struct {
	ID            uuid.UUID `json:"id"`
	AskedBy       string    `json:"asked_by"`
	AskedVia      string    `json:"asked_via"`
	AskedAt       string    `json:"asked_at"`
	Note          string    `json:"note"`
	HasScreenshot bool      `json:"has_screenshot"`
	RecordedAt    string    `json:"recorded_at"`
	ExpiresAt     string    `json:"expires_at"`
}

func toJSON(r Request) requestJSON {
	at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	return requestJSON{ID: r.ID, AskedBy: r.AskedBy, AskedVia: r.AskedVia, AskedAt: at(r.AskedAt), Note: r.Note,
		HasScreenshot: r.HasScreenshot, RecordedAt: at(r.RecordedAt), ExpiresAt: at(r.RecordedAt.Add(RequestLifetime))}
}

func principal(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// Record stores the restaurant's request (POST .../change-requests).
func (h *Handlers) Record(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		AskedBy  *string    `json:"asked_by"`
		AskedVia *string    `json:"asked_via"`
		AskedAt  *time.Time `json:"asked_at"`
		Note     string     `json:"note"`
		// Screenshot and Note: at least one of them.
		Screenshot *uuid.UUID `json:"screenshot_asset_id"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.AskedBy == nil || in.AskedVia == nil || in.AskedAt == nil {
		httpx.BadRequest(w, r)
		return
	}
	req, err := h.Requests.Record(r.Context(), p.RestaurantID, p.UserID,
		RequestInput{AskedBy: *in.AskedBy, AskedVia: *in.AskedVia, AskedAt: *in.AskedAt, Note: in.Note, Screenshot: in.Screenshot})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toJSON(req))
}

// Current lists the caller's requests of the last 24 hours.
func (h *Handlers) Current(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	list, err := h.Requests.Current(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]requestJSON, 0, len(list))
	for _, x := range list {
		out = append(out, toJSON(x))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"change_requests": out})
}

// Screenshot redirects to the screenshot of a request
// (GET .../change-requests/{id}/screenshot/image).
func (h *Handlers) Screenshot(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, errNoScreenshot)
		return
	}
	link, err := h.Requests.Screenshot(r.Context(), p.RestaurantID, p.UserID, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Location", link)
	w.WriteHeader(http.StatusFound)
}

// ActorOf is p as the maker of a change. A team member's changes name the
// restaurant's recorded request in RequestHeader, which the restaurant's own
// routes ignore; a name that is not one is ErrRequestInvalid.
func ActorOf(r *http.Request, p authz.Principal) (Actor, error) {
	a := Actor{UserID: p.UserID, Internal: p.Kind == "internal", HoldsDraft: p.Has(authz.RestaurantsDraftEdit)}
	if h := r.Header.Get(RequestHeader); a.Internal && h != "" && r.Method != http.MethodGet {
		id, err := uuid.Parse(h)
		if err != nil {
			return Actor{}, ErrRequestInvalid
		}
		a.Request = &id
	}
	return a, nil
}
