package content

// The HTTP endpoints of the onboarding approval (D-143): the team sends,
// cancels and assigns it; an Owner or a Manager reads the menu, approves all of
// it or sends it back. No internal role decides it.

import (
	"context"
	"encoding/hex"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// maxOnboardingBody bounds an approval's ticked details and a send-back's
// comments for a whole menu.
const maxOnboardingBody = 256 << 10

type onboardingSentJSON struct {
	reviewSummaryJSON
	UncheckedTranslations int `json:"unchecked_translations"`
}

type menuTranslationJSON struct {
	ID            uuid.UUID        `json:"id"`
	TargetID      *uuid.UUID       `json:"target_id"`
	Locale        string           `json:"locale"`
	Text          translation.Text `json:"text"`
	ContentSHA256 string           `json:"content_sha256"`
}

type menuVersionJSON struct {
	RevisionID    uuid.UUID       `json:"revision_id"`
	TargetID      *uuid.UUID      `json:"target_id"`
	ContentSHA256 string          `json:"content_sha256"`
	Content       ItemContentJSON `json:"content"`
	DietaryState  string          `json:"dietary_state"`
}

type menuDishJSON struct {
	ID                 uuid.UUID             `json:"id"`
	PriceMode          string                `json:"price_mode"`
	Prices             []priceEntryJSON      `json:"prices"`
	Availability       string                `json:"availability"`
	UnavailableDisplay *string               `json:"unavailable_display"`
	Visibility         string                `json:"visibility"`
	Revision           menuVersionJSON       `json:"revision"`
	Translations       []menuTranslationJSON `json:"translations"`
	Photo              *menuPhotoJSON        `json:"photo"`
}

// menuPhotoJSON is a dish's photo: never its source (D-119) and no link; the
// picture is read at …/photo-versions/{id}/image.
type menuPhotoJSON struct {
	ID       uuid.UUID  `json:"id"`
	TargetID *uuid.UUID `json:"target_id"`
}

type menuCategoryJSON struct {
	ID           uuid.UUID             `json:"id"`
	Name         string                `json:"name"`
	Visibility   string                `json:"visibility"`
	Translations []menuTranslationJSON `json:"translations"`
	Dishes       []menuDishJSON        `json:"dishes"`
}

type menuLabelJSON struct {
	Label        string                `json:"label"`
	Translations []menuTranslationJSON `json:"translations"`
}

// menuBrandingJSON is the branding the approval covers; target_id is null when
// it is approved already.
type menuBrandingJSON struct {
	RevisionID    uuid.UUID  `json:"revision_id"`
	TargetID      *uuid.UUID `json:"target_id"`
	State         string     `json:"state"`
	ContentSHA256 string     `json:"content_sha256"`
	branding.ContentJSON
	Translations []menuTranslationJSON `json:"translations"`
}

type onboardingJSON struct {
	reviewSummaryJSON
	MenuSHA256         string             `json:"menu_sha256"`
	TaxDisplay         string             `json:"tax_display"`
	UnavailableDefault string             `json:"unavailable_default"`
	Languages          []string           `json:"languages"`
	Categories         []menuCategoryJSON `json:"categories"`
	Labels             []menuLabelJSON    `json:"labels"`
	Branding           *menuBrandingJSON  `json:"branding"`
}

func menuTranslationsJSON(list []MenuTranslation) []menuTranslationJSON {
	out := make([]menuTranslationJSON, len(list))
	for i, t := range list {
		t.Text.Ingredients = nonNil(t.Text.Ingredients)
		out[i] = menuTranslationJSON{t.ID, t.TargetID, t.Locale, t.Text, hex.EncodeToString(t.SHA256[:])}
	}
	return out
}

func menuJSON(m MenuForApproval, internal bool) onboardingJSON {
	hash := MenuHash(m)
	out := onboardingJSON{reviewSummaryJSON: summaryJSON(m.Request, internal), MenuSHA256: hex.EncodeToString(hash[:]),
		TaxDisplay: m.TaxDisplay, UnavailableDefault: m.UnavailableDefault, Languages: nonNil(m.Languages),
		Categories: make([]menuCategoryJSON, len(m.Categories)), Labels: make([]menuLabelJSON, len(m.Labels))}
	for i, c := range m.Categories {
		cat := menuCategoryJSON{ID: c.ID, Name: c.Name, Visibility: c.Visibility, Translations: menuTranslationsJSON(c.Translations),
			Dishes: make([]menuDishJSON, len(c.Dishes))}
		for j, d := range c.Dishes {
			prices := make([]priceEntryJSON, len(d.Prices))
			for k, p := range d.Prices {
				prices[k] = priceEntryJSON(p)
			}
			cat.Dishes[j] = menuDishJSON{ID: d.ID, PriceMode: d.PriceMode, Prices: prices, Availability: d.Availability,
				UnavailableDisplay: d.UnavailableDisplay, Visibility: d.Visibility, Translations: menuTranslationsJSON(d.Translations),
				Revision: menuVersionJSON{d.Revision, d.TargetID, hex.EncodeToString(d.SHA256[:]), ToItemContentJSON(d.Content),
					DietaryState(d.Content, d.Confirmation)}}
			if d.Photo != nil {
				cat.Dishes[j].Photo = &menuPhotoJSON{d.Photo.ID, d.Photo.TargetID}
			}
		}
		out.Categories[i] = cat
	}
	for i, l := range m.Labels {
		out.Labels[i] = menuLabelJSON{l.Label, menuTranslationsJSON(l.Translations)}
	}
	if b := m.Branding; b != nil {
		out.Branding = &menuBrandingJSON{RevisionID: b.ID, TargetID: m.BrandingTarget, State: b.State,
			ContentSHA256: hex.EncodeToString(b.SHA256[:]), ContentJSON: branding.ContentJSON(b.Content),
			Translations: menuTranslationsJSON(m.BrandingTranslations)}
	}
	return out
}

// SendOnboarding is POST …/onboarding-approvals (the team): the whole menu goes
// to the restaurant, and the Owner and every active Manager are emailed.
func (h *Handlers) SendOnboarding(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var in struct {
		AssignedTo optionalUUID `json:"assigned_to"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	q := request{rid: p.RestaurantID, p: p, internal: true, targetType: "review_request"}
	var out SentMenu
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = SendOnboarding(ctx, tx, q.rid, p.UserID, in.AssignedTo.Value, h.now())
		if err != nil || h.Notifier == nil {
			return err
		}
		return h.Notifier.OnboardingSent(ctx, tx, q.rid, out.Request.ID, out.Approvers)
	}) {
		httpx.WriteJSON(w, http.StatusCreated, onboardingSentJSON{summaryJSON(out.Request, true), out.Unchecked})
	}
}

// CancelOnboarding is POST …/onboarding-approvals/{id}/cancel (the team).
func (h *Handlers) CancelOnboarding(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	version, ok := versionBody(w, r)
	if !ok {
		return
	}
	if h.run(w, r, q, version, func(ctx context.Context, tx pgx.Tx) error {
		return CancelOnboarding(ctx, tx, q.rid, q.target, version, h.now())
	}) {
		noContent(w)
	}
}

// AssignOnboarding is PUT …/onboarding-approvals/{id}/assignee (the team).
func (h *Handlers) AssignOnboarding(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var in struct {
		AssignedTo optionalUUID `json:"assigned_to"`
		Version    *int32       `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil || !in.AssignedTo.Set {
		httpx.BadRequest(w, r)
		return
	}
	var out ReviewRequest
	if h.run(w, r, q, *in.Version, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = AssignOnboarding(ctx, tx, q.rid, q.target, *in.Version, in.AssignedTo.Value)
		return err
	}) {
		httpx.WriteJSON(w, http.StatusOK, summaryJSON(out, true))
	}
}

// CurrentOnboarding is GET …/onboarding-approvals/current: the menu that waits
// for approval, 404 when none does. The restaurant's first read is recorded.
func (h *Handlers) CurrentOnboarding(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	q := request{rid: p.RestaurantID, p: p, internal: p.Kind == "internal", targetType: "review_request"}
	var m *MenuForApproval
	if !h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if m, err = CurrentOnboarding(ctx, tx, q.rid); err != nil {
			return err
		}
		if m == nil {
			return errReviewNotFound
		}
		if q.internal {
			return nil
		}
		now := h.now()
		first, err := MarkViewed(ctx, tx, q.rid, m.Request.ID, now)
		if first {
			t := now.UTC()
			m.Request.FirstViewedAt = &t
		}
		return err
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, menuJSON(*m, q.internal))
}

// ApproveOnboarding is POST …/onboarding-approvals/{id}/approve: an Owner or a
// Manager approves the whole menu they saw, which puts it live.
func (h *Handlers) ApproveOnboarding(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var in struct {
		MenuSHA256 *string `json:"menu_sha256"`
		Dietary    []struct {
			RevisionID *uuid.UUID `json:"revision_id"`
			SHA256     *string    `json:"content_sha256"`
		} `json:"dietary"`
		PhotosConfirmed bool `json:"photos_confirmed"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &in, maxOnboardingBody); err != nil || in.MenuSHA256 == nil || in.Dietary == nil {
		httpx.BadRequest(w, r)
		return
	}
	menu, ok := ParseSHA256(*in.MenuSHA256)
	if !ok {
		httpx.BadRequest(w, r)
		return
	}
	dietary := make([]Seen, len(in.Dietary))
	for i, d := range in.Dietary {
		if d.RevisionID == nil || d.SHA256 == nil {
			httpx.BadRequest(w, r)
			return
		}
		sha, ok := ParseSHA256(*d.SHA256)
		if !ok {
			httpx.BadRequest(w, r)
			return
		}
		dietary[i] = Seen{Revision: *d.RevisionID, SHA256: sha}
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		return ApproveOnboarding(ctx, tx, q.rid, q.target, q.p.UserID, menu, dietary, in.PhotosConfirmed, h.Live, h.now())
	}) {
		noContent(w)
	}
}

// RequestOnboardingChanges is POST …/onboarding-approvals/{id}/request-changes:
// an Owner or a Manager sends the menu back with comments. Those who wrote what
// was sent back are emailed.
func (h *Handlers) RequestOnboardingChanges(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var in struct {
		Comments *[]struct {
			TargetID *uuid.UUID `json:"target_id"`
			Comment  *string    `json:"comment"`
		} `json:"comments"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &in, maxOnboardingBody); err != nil || in.Comments == nil {
		httpx.BadRequest(w, r)
		return
	}
	comments := make([]TargetComment, len(*in.Comments))
	for i, c := range *in.Comments {
		if c.TargetID == nil || c.Comment == nil {
			httpx.BadRequest(w, r)
			return
		}
		comments[i] = TargetComment{*c.TargetID, *c.Comment}
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		now := h.now()
		users, err := RequestOnboardingChanges(ctx, tx, q.rid, q.target, q.p.UserID, comments, now)
		if err != nil || h.Notifier == nil || len(users) == 0 {
			return err
		}
		return h.Notifier.MenuSentBack(ctx, tx, q.rid, q.target, now, users)
	}) {
		noContent(w)
	}
}
