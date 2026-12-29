package branding

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// pictureCache lets a browser reuse the redirect while its link still works.
const pictureCache = "private, max-age=600"

// widths are the values of ?width= of a picture.
var widths = map[string]int{"96": 96, "192": 192, "384": 384, "640": 640, "1280": 1280}

// Handlers serves the branding endpoints of the two dashboards. The access
// middleware has checked the session, the restaurant and the capability of the
// route.
type Handlers struct {
	Service *Service
}

// ContentJSON is the content of a version as the API shows it; its fields are
// those of Content, in the same order.
type ContentJSON struct {
	DisplayName   string     `json:"display_name"`
	Slogan        string     `json:"slogan"`
	Description   string     `json:"description"`
	Template      string     `json:"template"`
	MainColour    string     `json:"main_colour"`
	AccentColour  string     `json:"accent_colour"`
	Effects       bool       `json:"effects"`
	Logo          *uuid.UUID `json:"logo"`
	Cover         *uuid.UUID `json:"cover"`
	GoogleRating  string     `json:"google_rating"`
	GoogleReviews int32      `json:"google_reviews"`
}

type versionJSON struct {
	ID         uuid.UUID `json:"id"`
	RevisionNo int32     `json:"revision_no"`
	State      string    `json:"state"`
	Comment    *string   `json:"comment"`
	ContentJSON
}

func toVersionJSON(r Revision) versionJSON {
	return versionJSON{ID: r.ID, RevisionNo: r.No, State: r.State, Comment: r.Comment, ContentJSON: ContentJSON(r.Content)}
}

type templateJSON struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func principal(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// Get returns the branding page (GET …/branding).
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	page, err := h.Service.Read(r.Context(), p.RestaurantID, p.UserID, p.Kind == "internal")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := struct {
		Templates   []templateJSON `json:"templates"`
		DisplayName string         `json:"display_name"`
		Onboarding  string         `json:"onboarding"`
		Ticked      []uuid.UUID    `json:"ticked_pictures"`
		Version     *versionJSON   `json:"version"`
	}{Templates: []templateJSON{}, Ticked: append([]uuid.UUID{}, page.Ticked...), DisplayName: page.DisplayName, Onboarding: page.Onboarding}
	for _, t := range page.Templates {
		out.Templates = append(out.Templates, templateJSON(t))
	}
	if page.Shown != nil {
		v := toVersionJSON(*page.Shown)
		out.Version = &v
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Put saves the whole branding (PUT …/branding). A restaurant's save is its
// approval too, so it needs branding.approve besides the route's capability, and
// for a new logo or cover what approving a photo needs.
func (h *Handlers) Put(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	if p.Kind != "internal" && !p.Has(authz.BrandingApprove) {
		httpx.WriteStatus(w, r, http.StatusForbidden, "forbidden_capability")
		return
	}
	var in struct {
		ContentJSON
		Replaces  *uuid.UUID `json:"replaces"`
		Confirmed bool       `json:"confirmed"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	saved, err := h.Service.Save(r.Context(), p.RestaurantID, a,
		SaveInput{Content: Content(in.ContentJSON), Replaces: in.Replaces, Confirmed: in.Confirmed,
			MayApprovePictures: p.Has(authz.PhotosApprove) && p.Has(authz.PhotosRightsConfirm)})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toVersionJSON(saved))
}

// Picture redirects to a logo or cover
// (GET …/branding/pictures/{aid}/image?width=).
func (h *Handlers) Picture(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "aid"))
	if err != nil {
		httpx.WriteError(w, r, errNoPicture)
		return
	}
	width, ok := widths[r.URL.Query().Get("width")]
	if !ok {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"width": "invalid"}))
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
