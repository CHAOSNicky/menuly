package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/photos"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// Handlers serves the catalog endpoints. Each exists twice: in the
// restaurant group under a restaurant capability and in the admin group under
// the matching restaurants.* capability (doc 03 §6.1); the handlers are the
// same. The access middleware has checked the session, the restaurant and
// the capability of each route; the handlers read the principal it left in
// the context.
type Handlers struct {
	Service *Service
}

// actor returns the restaurant of the route and the user of the request.
func actor(w http.ResponseWriter, r *http.Request) (uuid.UUID, Actor, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return uuid.Nil, Actor{}, false
	}
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return uuid.Nil, Actor{}, false
	}
	return p.RestaurantID, a, true
}

// pathID parses a UUID path parameter; anything else is an unknown row.
func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil || id == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return uuid.Nil, false
	}
	return id, true
}

type priceEntryJSON struct {
	ID          uuid.UUID `json:"id"`
	LabelCode   *string   `json:"label_code"`
	LabelCustom *string   `json:"label_custom"`
	AmountPaise int64     `json:"amount_paise"`
}

type itemJSON struct {
	ID                 uuid.UUID        `json:"id"`
	CategoryID         uuid.UUID        `json:"category_id"`
	PriceMode          string           `json:"price_mode"`
	Prices             []priceEntryJSON `json:"prices"`
	Availability       string           `json:"availability"`
	UnavailableDisplay *string          `json:"unavailable_display"`
	Visibility         string           `json:"visibility"`
	Version            int32            `json:"version"`
	Name               *string          `json:"name"`
	Draft              *draftJSON       `json:"draft"`
	Approved           *approvedJSON    `json:"approved"`
	Photo              *photoJSON       `json:"photo"`
}

// photoJSON is the photo a dish shows: never its source (D-119) and no link;
// the picture is read at …/photo-versions/{id}/image.
type photoJSON struct {
	ID      uuid.UUID `json:"id"`
	State   string    `json:"state"`
	Comment *string   `json:"comment"`
}

// draftJSON is an open revision of an item: the revision's ID, number, version
// and state, its content, the hash an approver names, who entered each field and
// the comment of the last return or changes-requested decision.
type draftJSON struct {
	RevisionID    uuid.UUID               `json:"revision_id"`
	RevisionNo    int32                   `json:"revision_no"`
	Version       int32                   `json:"version"`
	State         string                  `json:"state"`
	ReviewComment *string                 `json:"review_comment"`
	ContentSHA256 string                  `json:"content_sha256"`
	Content       content.ItemContentJSON `json:"content"`
	Provenance    map[string]string       `json:"provenance"`
	DietaryState  string                  `json:"dietary_state"`
}

// approvedJSON is the approved revision of an item.
type approvedJSON struct {
	RevisionID    uuid.UUID               `json:"revision_id"`
	RevisionNo    int32                   `json:"revision_no"`
	ContentSHA256 string                  `json:"content_sha256"`
	Content       content.ItemContentJSON `json:"content"`
	DietaryState  string                  `json:"dietary_state"`
}

func toDraftJSON(d content.Draft) draftJSON {
	return draftJSON{RevisionID: d.ID, RevisionNo: d.RevisionNo, Version: d.Version, State: d.State, ReviewComment: orNil(d.ReviewComment),
		ContentSHA256: fmt.Sprintf("%x", d.SHA256), Provenance: d.Provenance, Content: content.ToItemContentJSON(d.Content),
		DietaryState: content.DietaryState(d.Content, d.Confirmation)}
}

func toItemJSON(i MenuItem) itemJSON {
	prices := make([]priceEntryJSON, 0, len(i.Prices))
	for _, e := range i.Prices {
		prices = append(prices, priceEntryJSON{ID: *e.ID, LabelCode: orNil(e.LabelCode), LabelCustom: orNil(e.LabelCustom), AmountPaise: e.AmountPaise})
	}
	out := itemJSON{ID: i.ID, CategoryID: i.CategoryID, PriceMode: i.PriceMode, Prices: prices, Availability: i.Availability,
		UnavailableDisplay: i.UnavailableDisplay, Visibility: i.Visibility, Version: i.Version}
	out.Name = i.Name
	if i.Approved != nil {
		out.Approved = &approvedJSON{RevisionID: i.Approved.ID, RevisionNo: i.Approved.RevisionNo, Content: content.ToItemContentJSON(i.Approved.Content),
			ContentSHA256: fmt.Sprintf("%x", i.Approved.SHA256), DietaryState: content.DietaryState(i.Approved.Content, i.Approved.Confirmation)}
	}
	if i.Draft != nil {
		d := toDraftJSON(*i.Draft)
		out.Draft = &d
	}
	if i.Photo != nil {
		out.Photo = &photoJSON{ID: i.Photo.ID, State: i.Photo.State, Comment: i.Photo.Comment}
	}
	return out
}

type categoryJSON struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	SortOrder  int32     `json:"sort_order"`
	Visibility string    `json:"visibility"`
	Version    int32     `json:"version"`
}

// menuCategoryJSON is a category of the menu read, with its items.
type menuCategoryJSON struct {
	categoryJSON
	Items []itemJSON `json:"items"`
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Menu returns the restaurant's menu (GET …/menu).
func (h *Handlers) Menu(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	// The open drafts go to people who edit drafts: content.draft.edit in a restaurant,
	// restaurants.draft.edit in the team. Staff and Support get the live fields only.
	// Photos go to whoever may open the picture: content.draft.edit, or in the
	// team restaurants.access_all.
	p, _ := authz.PrincipalFrom(r.Context())
	m, err := h.Service.Menu(r.Context(), rid, a, p.Has(authz.ContentDraftEdit) || p.Has(authz.RestaurantsDraftEdit),
		p.Has(authz.ContentDraftEdit) || p.Has(authz.RestaurantsAccessAll))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	cats := make([]menuCategoryJSON, 0, len(m.Categories))
	for _, c := range m.Categories {
		out := menuCategoryJSON{categoryJSON: categoryJSON{ID: c.ID, Name: c.Name, SortOrder: c.SortOrder, Visibility: c.Visibility,
			Version: c.Version}, Items: make([]itemJSON, 0, len(c.Items))}
		for _, i := range c.Items {
			out.Items = append(out.Items, toItemJSON(i))
		}
		cats = append(cats, out)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"settings": map[string]any{"tax_display": m.Settings.TaxDisplay, "unavailable_default": m.Settings.UnavailableDefault,
			"search_indexable": m.Settings.SearchIndexable, "version": m.Settings.Version},
		"categories": cats,
		"onboarding": m.Onboarding,
		"live_state": m.LiveState,
	})
}

// CreateCategory adds a category (POST …/categories).
func (h *Handlers) CreateCategory(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	var in struct {
		Name *string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Name == nil {
		httpx.BadRequest(w, r)
		return
	}
	c, err := h.Service.CreateCategory(r.Context(), rid, a, *in.Name)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, categoryJSON(c))
}

// RenameCategory renames a category (PATCH …/categories/{cid}).
func (h *Handlers) RenameCategory(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	cid, ok := pathID(w, r, "cid")
	if !ok {
		return
	}
	var in struct {
		Name    *string `json:"name"`
		Version *int32  `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Name == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	version, err := h.Service.RenameCategory(r.Context(), rid, cid, a, *in.Name, *in.Version)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": version})
}

// SetCategoryVisibility hides or shows a category (PUT …/categories/{cid}/visibility).
func (h *Handlers) SetCategoryVisibility(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	cid, ok := pathID(w, r, "cid")
	if !ok {
		return
	}
	var in struct {
		Visibility *string `json:"visibility"`
		Version    *int32  `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Visibility == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	version, err := h.Service.SetCategoryVisibility(r.Context(), rid, cid, a, *in.Visibility, *in.Version)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": version})
}

// ReorderCategories sets the order of the categories (PUT …/categories/order).
func (h *Handlers) ReorderCategories(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	var in struct {
		IDs *[]uuid.UUID `json:"ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.IDs == nil {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Service.ReorderCategories(r.Context(), rid, a, *in.IDs); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ArchiveCategory archives an empty category (POST …/categories/{cid}/archive).
func (h *Handlers) ArchiveCategory(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	cid, ok := pathID(w, r, "cid")
	if !ok {
		return
	}
	var in struct {
		Version *int32 `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Service.ArchiveCategory(r.Context(), rid, cid, a, *in.Version); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// contentRequest is the governed content of an item in a request. A missing
// text is empty; the service reports what is required.
type contentRequest struct {
	NameEN        *string  `json:"name_en"`
	DescriptionEN *string  `json:"description_en"`
	IngredientsEN []string `json:"ingredients_en"`
	PortionEN     *string  `json:"portion_en"`
	DietaryClass  *string  `json:"dietary_class"`
	JainFriendly  bool     `json:"jain_friendly"`
	Vegan         bool     `json:"vegan"`
	AllergenState *string  `json:"allergen_state"`
	AllergenCodes []string `json:"allergen_codes"`
	Offers        []struct {
		PriceEntryID uuid.UUID `json:"price_entry_id"`
		AmountPaise  int64     `json:"amount_paise"`
	} `json:"offers"`
	OfferValidFrom *time.Time `json:"offer_valid_from"`
	OfferValidTo   *time.Time `json:"offer_valid_to"`
	// The details of D-191; null or missing is absent.
	CookMinutes  *int16      `json:"cook_minutes"`
	SpiceLevel   *int16      `json:"spice_level"`
	ServesMin    *int16      `json:"serves_min"`
	ServesMax    *int16      `json:"serves_max"`
	CaloriesKcal *int32      `json:"calories_kcal"`
	Highlight    *string     `json:"highlight"`
	PairsWith    []uuid.UUID `json:"pairs_with"`
}

// sentNumber is the number sent. A 0 that was sent is kept out of range, so
// that it is refused and not read as absent.
func sentNumber[T int16 | int32](n *T) T {
	switch {
	case n == nil:
		return 0
	case *n == 0:
		return -1
	}
	return *n
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (c contentRequest) content() content.ItemContent {
	var offers []content.Offer
	for _, o := range c.Offers {
		offers = append(offers, content.Offer{PriceEntryID: o.PriceEntryID, AmountPaise: o.AmountPaise})
	}
	return content.ItemContent{NameEN: str(c.NameEN), DescriptionEN: str(c.DescriptionEN), PortionEN: str(c.PortionEN), IngredientsEN: c.IngredientsEN,
		DietaryClass: str(c.DietaryClass), JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: str(c.AllergenState), AllergenCodes: c.AllergenCodes,
		Offers: offers, OfferValidFrom: c.OfferValidFrom, OfferValidTo: c.OfferValidTo,
		CookMinutes: sentNumber(c.CookMinutes), SpiceLevel: sentNumber(c.SpiceLevel), ServesMin: sentNumber(c.ServesMin),
		ServesMax: sentNumber(c.ServesMax), CaloriesKcal: sentNumber(c.CaloriesKcal), Highlight: str(c.Highlight), PairsWith: c.PairsWith}
}

// CreateItem adds an item with its prices and first version (POST …/items).
// The route holds catalog.item.create (restaurants.draft.edit for the team); a
// restaurant user also needs content.draft.edit and content.approve, because
// the item's content is governed and saving it approves it.
func (h *Handlers) CreateItem(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	p, _ := authz.PrincipalFrom(r.Context())
	if !a.Internal && (!p.Has(authz.ContentDraftEdit) || !p.Has(authz.ContentApprove)) {
		httpx.WriteStatus(w, r, http.StatusForbidden, "forbidden_capability")
		return
	}
	var in struct {
		CategoryID *uuid.UUID `json:"category_id"`
		PriceMode  *string    `json:"price_mode"`
		Prices     []struct {
			LabelCode   *string `json:"label_code"`
			LabelCustom *string `json:"label_custom"`
			AmountPaise int64   `json:"amount_paise"`
		} `json:"prices"`
		Content          *contentRequest   `json:"content"`
		DietaryConfirmed bool              `json:"dietary_confirmed"`
		Photo            *photos.DishPhoto `json:"photo"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.CategoryID == nil || in.PriceMode == nil || in.Content == nil || !in.Photo.Says() {
		httpx.BadRequest(w, r)
		return
	}
	photo, ok := dishPhoto(w, r, p, in.Photo)
	if !ok {
		return
	}
	prices := make([]PriceEntry, 0, len(in.Prices))
	for _, p := range in.Prices {
		prices = append(prices, PriceEntry{LabelCode: str(p.LabelCode), LabelCustom: str(p.LabelCustom), AmountPaise: p.AmountPaise})
	}
	item, err := h.Service.CreateItem(r.Context(), rid, a, ItemInput{CategoryID: *in.CategoryID, PriceMode: *in.PriceMode, Prices: prices,
		Content: in.Content.content(), Confirmation: confirmation(p, a, in.DietaryConfirmed), Photo: photo})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toItemJSON(item))
}

// dishPhoto is the photo of a dish's Save, nil without one. Sending one needs
// every photo capability (photos.MayAdd), beside those of the text.
func dishPhoto(w http.ResponseWriter, r *http.Request, p authz.Principal, in *photos.DishPhoto) (*DishPhoto, bool) {
	if in == nil {
		return nil, true
	}
	if !photos.MayAdd(p) {
		httpx.WriteStatus(w, r, http.StatusForbidden, "forbidden_capability")
		return nil, false
	}
	return &DishPhoto{Terms: in.Content(), Change: in.Change()}, true
}

// confirmation is what the request says about the diet details.
func confirmation(p authz.Principal, a Actor, ticked bool) Confirmation {
	need := authz.ContentDietaryAttributesSet
	if a.Internal {
		need = authz.RestaurantsDietaryAttributesSet
	}
	return Confirmation{Confirm: ticked, MayConfirm: p.Has(need)}
}

// SaveDraft is the one Save of an item's governed content
// (POST …/items/{iid}/revisions). The route holds content.draft.edit
// (restaurants.draft.edit for the team); a restaurant user also needs
// content.approve, because their Save is approved at once.
func (h *Handlers) SaveDraft(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	iid, ok := pathID(w, r, "iid")
	if !ok {
		return
	}
	p, _ := authz.PrincipalFrom(r.Context())
	if !a.Internal && !p.Has(authz.ContentApprove) {
		httpx.WriteStatus(w, r, http.StatusForbidden, "forbidden_capability")
		return
	}
	var in struct {
		DraftID          *uuid.UUID        `json:"draft_id"`
		Version          *int32            `json:"version"`
		ApprovedID       *uuid.UUID        `json:"approved_id"`
		Content          *contentRequest   `json:"content"`
		DietaryConfirmed bool              `json:"dietary_confirmed"`
		Photo            *photos.DishPhoto `json:"photo"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Content == nil || (in.DraftID != nil && in.Version == nil) || !in.Photo.Says() {
		httpx.BadRequest(w, r)
		return
	}
	photo, ok := dishPhoto(w, r, p, in.Photo)
	if !ok {
		return
	}
	var version int32
	if in.Version != nil {
		version = *in.Version
	}
	d, err := h.Service.SaveItem(r.Context(), rid, iid, a, DraftInput{DraftID: in.DraftID, Version: version, ApprovedID: in.ApprovedID, Content: in.Content.content(),
		Confirmation: confirmation(p, a, in.DietaryConfirmed), Photo: photo})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDraftJSON(d))
}

// MoveItem moves an item to another category (PATCH …/items/{iid}).
func (h *Handlers) MoveItem(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	iid, ok := pathID(w, r, "iid")
	if !ok {
		return
	}
	var in struct {
		CategoryID *uuid.UUID `json:"category_id"`
		Version    *int32     `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.CategoryID == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	version, err := h.Service.MoveItem(r.Context(), rid, iid, a, *in.CategoryID, *in.Version)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": version})
}

// ReorderItems sets the order of a category's items (PUT …/categories/{cid}/items/order).
func (h *Handlers) ReorderItems(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	cid, ok := pathID(w, r, "cid")
	if !ok {
		return
	}
	var in struct {
		IDs *[]uuid.UUID `json:"ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.IDs == nil {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Service.ReorderItems(r.Context(), rid, cid, a, *in.IDs); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ArchiveItem archives an item (POST …/items/{iid}/archive).
func (h *Handlers) ArchiveItem(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	iid, ok := pathID(w, r, "iid")
	if !ok {
		return
	}
	var in struct {
		Version *int32 `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Service.ArchiveItem(r.Context(), rid, iid, a, *in.Version); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// UpdatePrices replaces an item's price mode and entries (PUT …/items/{iid}/prices).
func (h *Handlers) UpdatePrices(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	iid, ok := pathID(w, r, "iid")
	if !ok {
		return
	}
	var in struct {
		PriceMode *string `json:"price_mode"`
		Prices    *[]struct {
			ID          *uuid.UUID `json:"id"`
			LabelCode   *string    `json:"label_code"`
			LabelCustom *string    `json:"label_custom"`
			AmountPaise int64      `json:"amount_paise"`
		} `json:"prices"`
		Version *int32 `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.PriceMode == nil || in.Prices == nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	entries := make([]PriceEntry, 0, len(*in.Prices))
	for _, p := range *in.Prices {
		entries = append(entries, PriceEntry{ID: p.ID, LabelCode: str(p.LabelCode), LabelCustom: str(p.LabelCustom), AmountPaise: p.AmountPaise})
	}
	item, err := h.Service.UpdatePrices(r.Context(), rid, iid, a, *in.PriceMode, entries, *in.Version)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := toItemJSON(item)
	offersOff, offersGone := []uuid.UUID{}, []uuid.UUID{}
	if item.OffersOff {
		offersOff = append(offersOff, iid)
	}
	if item.OffersGone {
		offersGone = append(offersGone, iid)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": out.Version, "price_mode": out.PriceMode,
		"prices": out.Prices, "offers_off": offersOff, "offers_gone": offersGone})
}

// versionRequest decodes a body of one string field and a version; field is
// the JSON name of the string.
func versionRequest(w http.ResponseWriter, r *http.Request, field string) (value *string, version int32, ok bool) {
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &raw); err != nil || len(raw) != 2 {
		httpx.BadRequest(w, r)
		return nil, 0, false
	}
	v, hasValue := raw[field]
	ver, hasVersion := raw["version"]
	if !hasValue || !hasVersion || json.Unmarshal(ver, &version) != nil || json.Unmarshal(v, &value) != nil {
		httpx.BadRequest(w, r)
		return nil, 0, false
	}
	return value, version, true
}

// SetSearchIndexing is PUT …/menu-settings/search-indexing.
func (h *Handlers) SetSearchIndexing() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid, a, ok := actor(w, r)
		if !ok {
			return
		}
		var body struct {
			SearchIndexable *bool  `json:"search_indexable"`
			Version         *int32 `json:"version"`
		}
		if err := httpx.DecodeJSON(w, r, &body); err != nil || body.SearchIndexable == nil || body.Version == nil {
			httpx.BadRequest(w, r)
			return
		}
		v, err := h.Service.SetSearchIndexing(r.Context(), rid, a, *body.SearchIndexable, *body.Version)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": v})
	}
}

// setItemField serves the item routes that set one string field with a version.
func (h *Handlers) setItemField(field string, set func(ctx context.Context, rid, iid uuid.UUID, a Actor, value string, version int32) (int32, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid, a, ok := actor(w, r)
		if !ok {
			return
		}
		iid, ok := pathID(w, r, "iid")
		if !ok {
			return
		}
		value, version, ok := versionRequest(w, r, field)
		if !ok || value == nil {
			httpx.BadRequest(w, r)
			return
		}
		v, err := set(r.Context(), rid, iid, a, *value, version)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": v})
	}
}

// SetAvailability is PATCH …/items/{iid}/availability.
func (h *Handlers) SetAvailability() http.HandlerFunc {
	return h.setItemField("availability", h.Service.SetAvailability)
}

// SetItemVisibility is PUT …/items/{iid}/visibility.
func (h *Handlers) SetItemVisibility() http.HandlerFunc {
	return h.setItemField("visibility", h.Service.SetItemVisibility)
}

// SetUnavailableDisplay is PUT …/items/{iid}/unavailable-display; the rule
// may be null, which follows the restaurant's default.
func (h *Handlers) SetUnavailableDisplay(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	iid, ok := pathID(w, r, "iid")
	if !ok {
		return
	}
	rule, version, ok := versionRequest(w, r, "unavailable_display")
	if !ok {
		return
	}
	v, err := h.Service.SetUnavailableDisplay(r.Context(), rid, iid, a, rule, version)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": v})
}

// setSetting serves the two restaurant-wide menu settings.
func (h *Handlers) setSetting(field string, set func(ctx context.Context, rid uuid.UUID, a Actor, value string, version int32) (int32, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid, a, ok := actor(w, r)
		if !ok {
			return
		}
		value, version, ok := versionRequest(w, r, field)
		if !ok || value == nil {
			httpx.BadRequest(w, r)
			return
		}
		v, err := set(r.Context(), rid, a, *value, version)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"version": v})
	}
}

// SetTaxDisplay is PUT …/menu-settings/tax-display.
func (h *Handlers) SetTaxDisplay() http.HandlerFunc {
	return h.setSetting("tax_display", h.Service.SetTaxDisplay)
}

// SetUnavailableDefault is PUT …/menu-settings/unavailable-default.
func (h *Handlers) SetUnavailableDefault() http.HandlerFunc {
	return h.setSetting("unavailable_default", h.Service.SetUnavailableDefault)
}
