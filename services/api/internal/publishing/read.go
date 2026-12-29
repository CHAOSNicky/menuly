package publishing

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var errNoVersion = apperr.New(apperr.NotFound, "not_found", "There is no such version of the menu.")

// ReadVersion reads version of rid's live menu: the dishes with their text,
// offers, details and photos, the categories, translations and branding that
// version holds, with today's prices, sold-out marks, hidden dishes, tax
// display and languages. It runs in a fixed number of queries, and every one
// names the restaurant: the worker's role passes by row-level security.
func ReadVersion(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32) (content.MenuForApproval, error) {
	q := store.New(tx)
	none := content.MenuForApproval{}
	brandingID, err := q.VersionBranding(ctx, store.VersionBrandingParams{RestaurantID: rid, VersionNo: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, errNoVersion
	}
	if err != nil {
		return none, fmt.Errorf("load version %d: %w", version, err)
	}
	rest, err := q.VersionRestaurant(ctx, rid)
	if err != nil {
		return none, fmt.Errorf("load the restaurant: %w", err)
	}
	// translation.Locales has no English, so English sorts first.
	languages := slices.Clone(rest.EnabledLocales)
	slices.SortFunc(languages, func(a, b string) int {
		return slices.Index(translation.Locales, a) - slices.Index(translation.Locales, b)
	})
	out := content.MenuForApproval{TaxDisplay: rest.TaxDisplay, UnavailableDefault: rest.UnavailableDefault, Languages: languages}

	texts, err := versionTexts(ctx, tx, q, rid, version, languages)
	if err != nil {
		return none, err
	}
	categories, err := q.VersionCategories(ctx, store.VersionCategoriesParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return none, fmt.Errorf("load the categories: %w", err)
	}
	rows, err := q.VersionDishes(ctx, store.VersionDishesParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return none, fmt.Errorf("load the dishes: %w", err)
	}
	items := make([]uuid.UUID, len(rows))
	revisionIDs := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		items[i], revisionIDs[i] = r.ItemID, r.RevisionID
	}
	revisions, err := content.RevisionsByID(ctx, tx, rid, revisionIDs)
	if err != nil {
		return none, err
	}
	entries, err := q.VersionPrices(ctx, store.VersionPricesParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return none, fmt.Errorf("load the prices: %w", err)
	}
	prices := map[uuid.UUID][]content.PriceEntry{}
	var labels []string
	for _, e := range entries {
		prices[e.ItemID] = append(prices[e.ItemID], content.PriceEntry{ID: e.ID, LabelCode: text(e.LabelCode),
			LabelCustom: text(e.LabelCustom), AmountPaise: e.AmountPaise})
		if e.LabelCustom.Valid && !slices.Contains(labels, e.LabelCustom.String) {
			labels = append(labels, e.LabelCustom.String)
		}
	}

	dishes := map[uuid.UUID][]content.MenuDish{}
	for _, r := range rows {
		revision, ok := revisions[r.RevisionID]
		if !ok {
			return none, fmt.Errorf("version %d names a revision that is not there: %s", version, r.RevisionID)
		}
		d := content.MenuDish{ID: r.ItemID, PriceMode: r.PriceMode, Availability: r.Availability, Visibility: r.Visibility,
			UnavailableDisplay: text(r.UnavailableDisplay), Prices: prices[r.ItemID], Revision: revision.ID,
			SHA256: revision.SHA256, Content: revision.Content, Confirmation: revision.Confirmation,
			Translations: texts[translation.Subject{Type: translation.SubjectItem, ID: r.ItemID}]}
		if r.PhotoVersionID.Valid {
			d.Photo = &content.MenuPhoto{ID: r.PhotoVersionID.UUID}
		}
		dishes[r.CategoryID] = append(dishes[r.CategoryID], d)
	}
	for _, c := range categories {
		out.Categories = append(out.Categories, content.MenuCategory{ID: c.CategoryID, Name: c.NameEn, Visibility: c.Visibility,
			Dishes:       dishes[c.CategoryID],
			Translations: texts[translation.Subject{Type: translation.SubjectCategory, ID: c.CategoryID}]})
	}
	slices.Sort(labels)
	for _, l := range labels {
		out.Labels = append(out.Labels, content.MenuLabel{Label: l,
			Translations: texts[translation.Subject{Type: translation.SubjectLabel, Label: l}]})
	}
	if brandingID.Valid {
		if out.Branding, err = branding.ByID(ctx, tx, rid, brandingID.UUID); err != nil {
			return none, err
		}
		out.BrandingTranslations = texts[translation.Subject{Type: translation.SubjectRestaurant, ID: rid}]
	}
	return out, nil
}

// versionTexts are the translations of the version in the languages the menu
// shows today, by subject. A price label is its own subject.
func versionTexts(ctx context.Context, tx pgx.Tx, q *store.Queries, rid uuid.UUID, version int32, languages []string) (
	map[translation.Subject][]content.MenuTranslation, error,
) {
	held, err := q.VersionTranslations(ctx, store.VersionTranslationsParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return nil, fmt.Errorf("load the translations of version %d: %w", version, err)
	}
	list, err := translation.ByID(ctx, tx, rid, held)
	if err != nil {
		return nil, err
	}
	out := map[translation.Subject][]content.MenuTranslation{}
	for _, t := range list {
		if !slices.Contains(languages, t.Locale) {
			continue
		}
		s := t.Subject
		if s.Type != translation.SubjectLabel {
			s.Label = ""
		}
		out[s] = append(out[s], content.MenuTranslation{ID: t.ID, Locale: t.Locale, Text: t.Text})
	}
	return out, nil
}

func text(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}
