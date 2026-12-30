package tenancy

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// RestaurantHandlers serves the restaurant endpoints of the admin dashboard
// (the Menuly team) and the read and contact endpoints of the restaurant
// dashboard. The access middleware has checked the session, the restaurant
// and the capability of each route; the handlers read the principal it left
// in the context.
type RestaurantHandlers struct {
	Restaurants *Restaurants
	Members     *Members      // the Owner invitation
	Keys        identity.Keys // the lookup key of the email hash in log lines
	Domain      string        // MENULY_DOMAIN: a restaurant's address is https://{slug}.{domain}
}

func (h *RestaurantHandlers) publicURL(slug string) string { return "https://" + slug + "." + h.Domain }

// profileFieldsJSON is a restaurant's contact details in a request: a field
// that is missing or null is not set.
type profileFieldsJSON struct {
	Phone        *string `json:"phone"`
	WhatsApp     *string `json:"whatsapp"`
	Email        *string `json:"email"`
	AddressLine1 *string `json:"address_line1"`
	AddressLine2 *string `json:"address_line2"`
	Locality     *string `json:"locality"`
	City         *string `json:"city"`
	Pincode      *string `json:"pincode"`
	MapsURL      *string `json:"maps_url"`
}

func (p profileFieldsJSON) input() ProfileInput {
	return ProfileInput{Phone: str(p.Phone), WhatsApp: str(p.WhatsApp), Email: str(p.Email), AddressLine1: str(p.AddressLine1),
		AddressLine2: str(p.AddressLine2), Locality: str(p.Locality), City: str(p.City), Pincode: str(p.Pincode), MapsURL: str(p.MapsURL)}
}

// profileJSON is a profile in a response.
type profileJSON struct {
	Phone        *string `json:"phone"`
	WhatsApp     *string `json:"whatsapp"`
	Email        *string `json:"email"`
	AddressLine1 *string `json:"address_line1"`
	AddressLine2 *string `json:"address_line2"`
	Locality     *string `json:"locality"`
	City         string  `json:"city"`
	Pincode      *string `json:"pincode"`
	MapsURL      *string `json:"maps_url"`
	Version      int32   `json:"version"`
}

func toProfileJSON(p Profile) profileJSON { return profileJSON(p) }

type summaryJSON struct {
	ID              uuid.UUID  `json:"id"`
	DisplayName     string     `json:"display_name"`
	Slug            string     `json:"slug"`
	Kind            string     `json:"kind"`
	Status          string     `json:"status"`
	DashboardAccess string     `json:"dashboard_access"`
	AssignedTo      *uuid.UUID `json:"assigned_to"`
	CreatedAt       time.Time  `json:"created_at"`
}

func toSummaryJSON(s RestaurantSummary) summaryJSON { return summaryJSON(s) }

// internalPrincipal is the principal of a route without a restaurant.
func internalPrincipal(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// fail answers an error of the service: a request the handler cannot read is
// a 400, an application error its status, any other error a 500.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrInvalidFilter) {
		httpx.BadRequest(w, r)
		return
	}
	httpx.WriteError(w, r, err)
}

// Create makes a restaurant (POST /api/admin/restaurants). The route needs
// restaurants.create; setting a slug needs tenancy.slug.change as well (doc 04
// §6.1), which the handler checks.
func (h *RestaurantHandlers) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := internalPrincipal(w, r)
	if !ok {
		return
	}
	if !p.Has(authz.TenancySlugChange) {
		httpx.WriteStatus(w, r, http.StatusForbidden, "forbidden_capability")
		return
	}
	var in struct {
		DisplayName *string            `json:"display_name"`
		Slug        *string            `json:"slug"`
		Kind        *string            `json:"kind"`
		AssignedTo  *uuid.UUID         `json:"assigned_to"`
		Profile     *profileFieldsJSON `json:"profile"`
		Owner       *struct {
			Email    *string `json:"email"`
			FullName *string `json:"full_name"`
			UILocale *string `json:"ui_locale"`
		} `json:"owner"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.DisplayName == nil || in.Slug == nil ||
		(in.Owner != nil && (in.Owner.Email == nil || in.Owner.FullName == nil)) {
		httpx.BadRequest(w, r)
		return
	}
	ci := CreateInput{DisplayName: *in.DisplayName, Slug: *in.Slug, Kind: str(in.Kind), AssignedTo: in.AssignedTo}
	if in.Profile != nil {
		ci.Profile = in.Profile.input()
	}
	if in.Owner != nil {
		ci.Owner = &OwnerInput{Email: *in.Owner.Email, FullName: *in.Owner.FullName, Locale: in.Owner.UILocale}
	}
	c, err := h.Restaurants.Create(r.Context(), p.UserID, ci)
	if err != nil {
		fail(w, r, err)
		return
	}
	if c.OwnerSuppressed {
		h.logSuppressed(r, *in.Owner.Email)
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": c.ID, "slug": c.Slug, "version": c.Version})
}

// logSuppressed logs an invitation that was answered as a success and wrote
// nothing (doc 03 §12): only the hash of the address, never the address.
func (h *RestaurantHandlers) logSuppressed(r *http.Request, email string) {
	audit.LogEvent(r.Context(), httpx.Logger(r), "user.invite_suppressed",
		slog.String("reason", "invite_suppressed"), slog.String("email_hash", identity.EmailHash(h.Keys, email)))
}

// InviteOwner invites the restaurant's Owner (POST
// /api/admin/restaurants/{rid}/owner-invitation).
func (h *RestaurantHandlers) InviteOwner(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Email    *string `json:"email"`
		FullName *string `json:"full_name"`
		UILocale *string `json:"ui_locale"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Email == nil || in.FullName == nil {
		httpx.BadRequest(w, r)
		return
	}
	inv, err := h.Members.InviteOwner(r.Context(), p.RestaurantID, p.UserID, InviteInput{Email: *in.Email, FullName: *in.FullName, Locale: in.UILocale})
	if invalidInput(err) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if inv.Suppressed {
		h.logSuppressed(r, *in.Email)
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"membership_id": inv.MembershipID, "user_id": inv.UserID, "invitation_id": inv.InvitationID,
		"expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// List returns a page of restaurants (GET /api/admin/restaurants).
func (h *RestaurantHandlers) List(w http.ResponseWriter, r *http.Request) {
	p, ok := internalPrincipal(w, r)
	if !ok {
		return
	}
	qv := r.URL.Query()
	f := ListFilter{Kind: qv.Get("kind"), Assignee: qv.Get("assignee"), Q: qv.Get("q"), Cursor: qv.Get("cursor")}
	if f.Assignee == "me" {
		f.Assignee = p.UserID.String()
	}
	page, next, err := h.Restaurants.List(r.Context(), p.UserID, f)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]summaryJSON, 0, len(page))
	for _, s := range page {
		out = append(out, toSummaryJSON(s))
	}
	var cursor *string
	if next != "" {
		cursor = &next
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"restaurants": out, "next_cursor": cursor})
}

// Get returns a restaurant with its slug history and contacts (GET
// /api/admin/restaurants/{rid}).
func (h *RestaurantHandlers) Get(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	d, err := h.Restaurants.Get(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		fail(w, r, err)
		return
	}
	type retired struct {
		Slug      string    `json:"slug"`
		RetiredAt time.Time `json:"retired_at"`
	}
	hist := make([]retired, 0, len(d.SlugHistory))
	for _, s := range d.SlugHistory {
		hist = append(hist, retired(s))
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		summaryJSON
		AssigneeName *string     `json:"assignee_name"`
		Version      int32       `json:"version"`
		PublicURL    string      `json:"public_url"`
		SlugHistory  []retired   `json:"slug_history"`
		Profile      profileJSON `json:"profile"`
	}{toSummaryJSON(d.RestaurantSummary), d.AssigneeName, d.Version, h.publicURL(d.Slug), hist, toProfileJSON(d.Profile)})
}

// UpdateDetails changes the kind or the assignee (PATCH
// /api/admin/restaurants/{rid}).
func (h *RestaurantHandlers) UpdateDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Kind        *string         `json:"kind"`
		AssignedTo  json.RawMessage `json:"assigned_to"`
		DisplayName *string         `json:"display_name"`
		Version     *int32          `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	di := DetailsInput{Kind: in.Kind, DisplayName: in.DisplayName, Version: *in.Version}
	if in.AssignedTo != nil {
		di.AssignedTo.Set = true
		if string(in.AssignedTo) != "null" {
			var id uuid.UUID
			if err := json.Unmarshal(in.AssignedTo, &id); err != nil {
				httpx.BadRequest(w, r)
				return
			}
			di.AssignedTo.ID = &id
		}
	}
	version, err := h.Restaurants.UpdateDetails(r.Context(), p.RestaurantID, p.UserID, di)
	if err != nil {
		fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": p.RestaurantID, "version": version})
}

// ChangeSlug gives the restaurant a new slug (POST
// /api/admin/restaurants/{rid}/slug).
func (h *RestaurantHandlers) ChangeSlug(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Slug    *string `json:"slug"`
		Version *int32  `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Slug == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	version, err := h.Restaurants.ChangeSlug(r.Context(), p.RestaurantID, p.UserID, *in.Slug, *in.Version)
	if err != nil {
		fail(w, r, err)
		return
	}
	// The service stored the clean slug; read it back so the answer says it.
	clean, _ := ValidateSlug(*in.Slug)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slug": clean, "version": version})
}

// Assignees lists the team members a restaurant can be assigned to (GET
// /api/admin/assignees).
func (h *RestaurantHandlers) Assignees(w http.ResponseWriter, r *http.Request) {
	p, ok := internalPrincipal(w, r)
	if !ok {
		return
	}
	as, err := h.Restaurants.Assignees(r.Context(), p.UserID)
	if err != nil {
		fail(w, r, err)
		return
	}
	type assignee struct {
		ID       uuid.UUID `json:"id"`
		FullName string    `json:"full_name"`
	}
	out := make([]assignee, 0, len(as))
	for _, a := range as {
		out = append(out, assignee(a))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"assignees": out})
}

// Profile returns the contact details (GET /api/restaurants/{rid}/profile and
// GET /api/admin/restaurants/{rid}/profile).
func (h *RestaurantHandlers) Profile(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	prof, err := h.Restaurants.Profile(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toProfileJSON(prof))
}

// UpdateProfile replaces the contact details (PUT /api/restaurants/{rid}/profile
// and PUT /api/admin/restaurants/{rid}/profile).
func (h *RestaurantHandlers) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		fail(w, r, err)
		return
	}
	var in struct {
		profileFieldsJSON
		Version *int32 `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	version, err := h.Restaurants.UpdateProfile(r.Context(), p.RestaurantID, a, in.input(), *in.Version)
	if err != nil {
		fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": version})
}

// Restaurant returns the restaurant the user has open (GET
// /api/restaurants/{rid}).
func (h *RestaurantHandlers) Restaurant(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	s, err := h.Restaurants.Summary(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": s.ID, "display_name": s.DisplayName, "slug": s.Slug, "status": s.Status,
		"dashboard_access": s.DashboardAccess, "public_url": h.publicURL(s.Slug)})
}
