package menuimport

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// Handlers serves the menu upload of the two dashboards. The access
// middleware has checked the session, the restaurant and the capability.
type Handlers struct {
	Service *Service
}

// principal returns the restaurant of the route and who is asking: the side
// comes from the account, never from the request.
func principal(w http.ResponseWriter, r *http.Request) (rid uuid.UUID, who Who, ok bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return uuid.Nil, Who{}, false
	}
	who = Who{User: p.UserID, Side: SideRestaurant}
	if p.Kind == "internal" {
		who.Side = SideTeam
	}
	return p.RestaurantID, who, true
}

// importID parses {mid}; anything else is an unknown import.
func importID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "mid"))
	if err != nil || id == uuid.Nil {
		httpx.WriteError(w, r, errImportNotFound)
		return uuid.Nil, false
	}
	return id, true
}

func answer(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, status, v)
}

// Start starts an import of checked uploads (POST …/menu-imports).
func (h *Handlers) Start(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	var body struct {
		AssetIDs []uuid.UUID `json:"asset_ids"`
		Locales  []string    `json:"locales"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	id, err := h.Service.Start(r.Context(), rid, who, body.AssetIDs, body.Locales)
	answer(w, r, http.StatusCreated, State{ID: id, State: stateUploaded}, err)
}

// Estimate counts what reading uploads would use
// (GET …/menu-imports/estimate?asset_ids=a,b).
func (h *Handlers) Estimate(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	var assets []uuid.UUID
	for _, v := range r.URL.Query()["asset_ids"] {
		for _, s := range strings.Split(v, ",") {
			id, err := uuid.Parse(s)
			if err != nil {
				httpx.BadRequest(w, r)
				return
			}
			assets = append(assets, id)
		}
	}
	e, err := h.Service.Estimate(r.Context(), rid, who, assets)
	answer(w, r, http.StatusOK, e, err)
}

// List lists the latest imports (GET …/menu-imports).
func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	list, err := h.Service.List(r.Context(), rid, who)
	answer(w, r, http.StatusOK, struct {
		Imports []Summary `json:"imports"`
	}{list}, err)
}

// Get returns one import with its rows (GET …/menu-imports/{mid}).
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	d, err := h.Service.Get(r.Context(), rid, who, id)
	answer(w, r, http.StatusOK, d, err)
}

// Retry reads the failed pages again (POST …/menu-imports/{mid}/retry).
func (h *Handlers) Retry(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	s, err := h.Service.Retry(r.Context(), rid, who, id)
	answer(w, r, http.StatusOK, s, err)
}

// Discard closes an import (POST …/menu-imports/{mid}/discard).
func (h *Handlers) Discard(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	s, err := h.Service.Discard(r.Context(), rid, who, id)
	answer(w, r, http.StatusOK, s, err)
}

// actor is the restaurant, the person and the import of a request that adds to
// the menu.
func actor(w http.ResponseWriter, r *http.Request) (p authz.Principal, a teamchange.Actor, id uuid.UUID, ok bool) {
	p, ok = authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return p, a, uuid.Nil, false
	}
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return p, a, uuid.Nil, false
	}
	id, ok = importID(w, r)
	return p, a, id, ok
}

// Apply adds the accepted rows to the menu (POST …/menu-imports/{mid}/apply).
// After onboarding the team's request names the restaurant's recorded request;
// the restaurant's names what it saw and holds its tick.
func (h *Handlers) Apply(w http.ResponseWriter, r *http.Request) {
	p, a, id, ok := actor(w, r)
	if !ok {
		return
	}
	var in ApplyInput
	if !a.Internal {
		var body struct {
			SeenSHA256       *string `json:"seen_sha256"`
			DietaryConfirmed bool    `json:"dietary_confirmed"`
		}
		if err := httpx.DecodeJSON(w, r, &body); err != nil {
			httpx.BadRequest(w, r)
			return
		}
		if body.SeenSHA256 != nil {
			seen, ok := content.ParseSHA256(*body.SeenSHA256)
			if !ok {
				httpx.BadRequest(w, r)
				return
			}
			in.Seen = &seen
		}
		in.DietaryConfirmed, in.MayConfirm = body.DietaryConfirmed, p.Has(authz.ContentDietaryAttributesSet)
	}
	out, err := h.Service.Apply(r.Context(), p.RestaurantID, a, id, in)
	answer(w, r, http.StatusOK, out, err)
}

// Preview shows the menu as diners will see it after adding
// (GET …/menu-imports/{mid}/preview).
func (h *Handlers) Preview(w http.ResponseWriter, r *http.Request) {
	p, a, id, ok := actor(w, r)
	if !ok {
		return
	}
	out, err := h.Service.Preview(r.Context(), p.RestaurantID, a, id)
	answer(w, r, http.StatusOK, out, err)
}

// rowID parses {row}; anything else is an unknown row.
func rowID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "row"))
	if err != nil || id == uuid.Nil {
		httpx.WriteError(w, r, errRowNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// EditRow changes, accepts or rejects a row
// (PATCH …/menu-imports/{mid}/rows/{row}).
func (h *Handlers) EditRow(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	row, ok := rowID(w, r)
	if !ok {
		return
	}
	var body RowEdit
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	out, err := h.Service.EditRow(r.Context(), rid, who, id, row, body)
	answer(w, r, http.StatusOK, out, err)
}

// AddRow adds a row the reader missed (POST …/menu-imports/{mid}/rows).
func (h *Handlers) AddRow(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	var body NewRow
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	out, err := h.Service.AddRow(r.Context(), rid, who, id, body)
	answer(w, r, http.StatusCreated, out, err)
}

// TranslationEstimate counts what translating would send
// (GET …/menu-imports/{mid}/translation-estimate).
func (h *Handlers) TranslationEstimate(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	out, err := h.Service.TranslationEstimate(r.Context(), rid, who, id)
	answer(w, r, http.StatusOK, out, err)
}

// Translate has the accepted rows translated
// (POST …/menu-imports/{mid}/translate).
func (h *Handlers) Translate(w http.ResponseWriter, r *http.Request) {
	rid, who, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := importID(w, r)
	if !ok {
		return
	}
	out, err := h.Service.Translate(r.Context(), rid, who, id)
	answer(w, r, http.StatusAccepted, out, err)
}
