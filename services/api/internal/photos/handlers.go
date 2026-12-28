package photos

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// pictureCache lets a browser reuse the redirect while its link still works.
const pictureCache = "private, max-age=600"

// widths are the values of ?w= of a picture.
var widths = map[string]int{"320": 320, "640": 640, "1280": 1280}

// MayAdd reports whether p may put a photo on a dish or remove it: the
// restaurant's upload, approval and rights capabilities together, or the team's
// upload and rights record (D-22, D-183).
func MayAdd(p authz.Principal) bool {
	if p.Kind == "internal" {
		return p.Has(authz.RestaurantsPhotosUpload) && p.Has(authz.RestaurantsPhotosRightsRecord)
	}
	return p.Has(authz.PhotosSuppliedUpload) && p.Has(authz.PhotosApprove) && p.Has(authz.PhotosRightsConfirm)
}

// Terms is what a request body says about its photos.
type Terms struct {
	Source    string          `json:"source"`
	Confirmed bool            `json:"confirmed"`
	Checklist map[string]bool `json:"checklist"`
}

// Content is t as content.SetPhotos takes it.
func (t Terms) Content() content.PhotoTerms {
	return content.PhotoTerms{Source: t.Source, Confirmed: t.Confirmed, Checklist: t.Checklist}
}

// Handlers serves the photo endpoints of the two dashboards. The access
// middleware has checked the session, the restaurant and the capability of the
// route.
type Handlers struct {
	Service *Service
}

func principal(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// Save is the Photos page's one Save (POST …/photos). Every photo names its
// file: a photo is removed only in the dish's own Save.
func (h *Handlers) Save(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	if !MayAdd(p) {
		httpx.WriteStatus(w, r, http.StatusForbidden, "forbidden_capability")
		return
	}
	var in struct {
		Terms
		Photos *[]struct {
			Item     uuid.UUID  `json:"item_id"`
			Replaces *uuid.UUID `json:"replaces"`
			Asset    *uuid.UUID `json:"asset_id"`
		} `json:"photos"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Photos == nil {
		httpx.BadRequest(w, r)
		return
	}
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	changes := make([]content.PhotoChange, len(*in.Photos))
	missing := map[string]string{}
	for i, c := range *in.Photos {
		if c.Asset == nil {
			missing[fmt.Sprintf("photos[%d].asset_id", i)] = "required"
		}
		changes[i] = content.PhotoChange{Item: c.Item, Replaces: c.Replaces, Asset: c.Asset}
	}
	if len(missing) != 0 {
		httpx.WriteError(w, r, apperr.Invalid("validation", missing))
		return
	}
	if err := h.Service.Save(r.Context(), p.RestaurantID, a, in.Content(), changes); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Image redirects to a picture of a photo version
// (GET …/photo-versions/{pid}/image?w=).
func (h *Handlers) Image(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, r, errNoPhoto)
		return
	}
	width, ok := widths[r.URL.Query().Get("w")]
	if !ok {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"w": "invalid"}))
		return
	}
	link, err := h.Service.Picture(r.Context(), p.RestaurantID, p.UserID, id, width)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", pictureCache)
	w.Header().Set("Location", link)
	w.WriteHeader(http.StatusFound)
}

// optionalID tells a field that says null from one that is absent.
type optionalID struct {
	present bool
	id      *uuid.UUID
}

// UnmarshalJSON implements json.Unmarshaler; it is called for null too.
func (o *optionalID) UnmarshalJSON(b []byte) error {
	o.present = true
	return json.Unmarshal(b, &o.id)
}

// DishPhoto is the `photo` of a dish's Save: the new photo, or with asset_id
// null its removal.
type DishPhoto struct {
	Terms
	Replaces *uuid.UUID `json:"replaces"`
	Asset    optionalID `json:"asset_id"`
	Original *uuid.UUID `json:"original_asset_id"`
}

// Says reports whether the body named a file or null: a photo that says
// neither is not a removal.
func (d *DishPhoto) Says() bool { return d == nil || d.Asset.present }

// Change returns the change of the dish's photo; the dish is the caller's to
// name.
func (d *DishPhoto) Change() content.PhotoChange {
	return content.PhotoChange{Replaces: d.Replaces, Asset: d.Asset.id, Original: d.Original}
}
