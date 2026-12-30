package content

// The preview of the menu in its design (D-184, doc 02 E3): what a send or a
// Save would show, read as the onboarding approval reads it, with only what a
// diner may see. It names no photo's source (D-119).

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Words is a text by language; English is always there, another language only
// with a translation of it.
type Words map[string]string

// Preview is the restaurant's menu as its design draws it.
type Preview struct {
	Template     string     `json:"template"`
	MainColour   string     `json:"main_colour"` // "": the design's own
	AccentColour string     `json:"accent_colour"`
	Effects      bool       `json:"effects"`
	Logo         *uuid.UUID `json:"logo"`
	Cover        *uuid.UUID `json:"cover"`
	// GoogleRating is "" without one; a diner sees it with the word "Google".
	GoogleRating  string            `json:"google_rating"`
	GoogleReviews int32             `json:"google_reviews"`
	Name          Words             `json:"name"`
	Slogan        Words             `json:"slogan"`      // nil: none
	Description   Words             `json:"description"` // nil: none
	Languages     []string          `json:"languages"`
	Locality      *string           `json:"locality"`
	City          *string           `json:"city"`
	TaxDisplay    string            `json:"tax_display"`
	Categories    []PreviewCategory `json:"categories"`
	// Words are the approved words of the diet and allergen details, by kind
	// and code.
	Words map[string]map[string]Words `json:"words"`
}

// PreviewCategory is a category with at least one dish to show.
type PreviewCategory struct {
	ID     uuid.UUID     `json:"id"`
	Names  Words         `json:"names"`
	Dishes []PreviewDish `json:"dishes"`
}

// PreviewDish is one dish. Its diet and allergen details are those a diner may
// see (D-117).
type PreviewDish struct {
	ID            uuid.UUID      `json:"id"`
	Names         Words          `json:"names"`
	Descriptions  Words          `json:"descriptions"` // nil: none
	Portions      Words          `json:"portions"`     // nil: none
	Ingredients   []Words        `json:"ingredients"`
	Photo         *uuid.UUID     `json:"photo"`
	Available     bool           `json:"available"`
	DietaryClass  *string        `json:"dietary_class"`
	JainFriendly  bool           `json:"jain_friendly"`
	Vegan         bool           `json:"vegan"`
	AllergenState string         `json:"allergen_state"`
	AllergenCodes []string       `json:"allergen_codes"`
	Prices        []PreviewPrice `json:"prices"` // empty: price on request
	CookMinutes   *int16         `json:"cook_minutes"`
	SpiceLevel    *int16         `json:"spice_level"`
	ServesMin     *int16         `json:"serves_min"`
	ServesMax     *int16         `json:"serves_max"`
	CaloriesKcal  *int32         `json:"calories_kcal"`
	Highlight     *string        `json:"highlight"`
	PairsWith     []uuid.UUID    `json:"pairs_with"`
}

// PreviewPrice is one price; OfferPaise is set while an offer runs.
type PreviewPrice struct {
	ID          uuid.UUID `json:"id"`
	Label       Words     `json:"label"` // nil: the dish has one price
	AmountPaise int64     `json:"amount_paise"`
	OfferPaise  *int64    `json:"offer_paise"`
}

// MenuPreview reads the preview of the restaurant's menu at now, in a fixed
// number of queries.
func MenuPreview(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (Preview, error) {
	q := store.New(tx)
	rest, err := q.OnboardingRestaurant(ctx, rid)
	if err != nil {
		return Preview{}, fmt.Errorf("load restaurant: %w", err)
	}
	read, err := readMenu(ctx, tx, rid, rest, nil)
	if err != nil {
		return Preview{}, err
	}
	return PreviewOf(ctx, tx, rid, read.menu, now)
}

// PreviewOf draws m, a menu as it was read: the one being worked on, or one
// version of the live menu. It reads the words, the name of a restaurant
// without branding and the place.
func PreviewOf(ctx context.Context, tx pgx.Tx, rid uuid.UUID, m MenuForApproval, now time.Time) (Preview, error) {
	q := store.New(tx)
	vocabulary, err := q.PreviewWords(ctx)
	if err != nil {
		return Preview{}, fmt.Errorf("load the words: %w", err)
	}
	out := Preview{Template: branding.TemplateEmber, Effects: true, Languages: nonNil(m.Languages), TaxDisplay: m.TaxDisplay,
		Categories: []PreviewCategory{}, Words: map[string]map[string]Words{}}

	shown := func(locale string) bool { return locale == "en" || slices.Contains(m.Languages, locale) }
	words := map[string]Words{} // by kind/code, all kinds
	for _, w := range vocabulary {
		if !shown(w.Locale) {
			continue
		}
		key := w.Kind + "/" + w.Code
		if words[key] == nil {
			words[key] = Words{}
			if out.Words[w.Kind] == nil {
				out.Words[w.Kind] = map[string]Words{}
			}
			out.Words[w.Kind][w.Code] = words[key]
		}
		words[key][w.Locale] = w.Label
	}
	labels := map[string][]MenuTranslation{}
	for _, l := range m.Labels {
		labels[l.Label] = l.Translations
	}

	if err := out.look(ctx, q, rid, m); err != nil {
		return Preview{}, err
	}
	profile, err := q.PreviewPlace(ctx, rid)
	if err != nil {
		return Preview{}, fmt.Errorf("load the address: %w", err)
	}
	if len(profile) > 0 {
		out.Locality, out.City = textPtr(profile[0].Locality), orNil(profile[0].City)
	}

	for _, c := range m.Categories {
		if c.Visibility != "visible" {
			continue
		}
		category := PreviewCategory{ID: c.ID, Names: wordsOf(c.Name, c.Translations, nameOf), Dishes: []PreviewDish{}}
		for _, d := range c.Dishes {
			if drawn(d, m.UnavailableDefault) {
				category.Dishes = append(category.Dishes, previewDish(d, d.Availability == "available", words, labels, now))
			}
		}
		if len(category.Dishes) > 0 {
			out.Categories = append(out.Categories, category)
		}
	}
	return out, nil
}

// drawn says whether the preview of a category that shows draws d: not a hidden
// dish, nor a sold-out one that is set to hide.
func drawn(d MenuDish, unavailableDefault string) bool {
	display := unavailableDefault
	if d.UnavailableDisplay != nil {
		display = *d.UnavailableDisplay
	}
	return d.Visibility == "visible" && (d.Availability == "available" || display != "hide")
}

// NothingToShow says whether the preview of m has no category, so that a diner
// would see an empty page: every dish is hidden, in a hidden category, or sold
// out and set to hide. Such a menu is not sent, approved or published.
func NothingToShow(m MenuForApproval) bool {
	return !slices.ContainsFunc(m.Categories, func(c MenuCategory) bool {
		return c.Visibility == "visible" &&
			slices.ContainsFunc(c.Dishes, func(d MenuDish) bool { return drawn(d, m.UnavailableDefault) })
	})
}

// look puts the branding of m, or the defaults, into p.
func (p *Preview) look(ctx context.Context, q *store.Queries, rid uuid.UUID, m MenuForApproval) error {
	b := m.Branding
	if b == nil {
		name, err := q.PreviewName(ctx, rid)
		if err != nil {
			return fmt.Errorf("load the name: %w", err)
		}
		p.Name = Words{"en": name}
		return nil
	}
	p.Template, p.MainColour, p.AccentColour, p.Effects = b.Template, b.MainColour, b.AccentColour, b.Effects
	p.Logo, p.Cover, p.GoogleRating, p.GoogleReviews = b.Logo, b.Cover, b.GoogleRating, b.GoogleReviews
	p.Name = wordsOf(b.DisplayName, m.BrandingTranslations, nameOf)
	p.Description = wordsOf(b.Description, m.BrandingTranslations, descriptionOf)
	p.Slogan = wordsOf(b.Slogan, m.BrandingTranslations, portionOf)
	return nil
}

func nameOf(t translation.Text) string        { return t.Name }
func descriptionOf(t translation.Text) string { return t.Description }
func portionOf(t translation.Text) string     { return t.Portion }

// wordsOf is english with the translations of one of its fields; nil when
// english is empty.
func wordsOf(english string, list []MenuTranslation, field func(translation.Text) string) Words {
	if english == "" {
		return nil
	}
	out := Words{"en": english}
	for _, t := range list {
		if s := field(t.Text); s != "" {
			out[t.Locale] = s
		}
	}
	return out
}

func previewDish(d MenuDish, available bool, words map[string]Words, labels map[string][]MenuTranslation, now time.Time) PreviewDish {
	c := PublicDietary(d.Content, d.Confirmation)
	out := PreviewDish{ID: d.ID, Names: wordsOf(c.NameEN, d.Translations, nameOf),
		Descriptions: wordsOf(c.DescriptionEN, d.Translations, descriptionOf), Portions: wordsOf(c.PortionEN, d.Translations, portionOf),
		Ingredients: make([]Words, len(c.IngredientsEN)), Available: available, DietaryClass: orNil(c.DietaryClass),
		JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: allergenState(c.AllergenState), AllergenCodes: nonNil(c.AllergenCodes),
		Prices: []PreviewPrice{}, CookMinutes: positive(c.CookMinutes), SpiceLevel: positive(c.SpiceLevel),
		ServesMin: positive(c.ServesMin), ServesMax: positive(c.ServesMax), CaloriesKcal: positive(c.CaloriesKcal),
		Highlight: orNil(c.Highlight), PairsWith: nonNil(c.PairsWith)}
	for i, english := range c.IngredientsEN {
		out.Ingredients[i] = wordsOf(english, d.Translations, func(t translation.Text) string {
			if i < len(t.Ingredients) {
				return t.Ingredients[i]
			}
			return ""
		})
	}
	if d.Photo != nil {
		out.Photo = &d.Photo.ID
	}
	offering := (c.OfferValidFrom == nil || !now.Before(*c.OfferValidFrom)) && (c.OfferValidTo == nil || now.Before(*c.OfferValidTo))
	for _, p := range d.Prices {
		price := PreviewPrice{ID: p.ID, AmountPaise: p.AmountPaise}
		switch {
		case p.LabelCode != nil:
			price.Label = words["price_label/"+*p.LabelCode]
		case p.LabelCustom != nil:
			price.Label = wordsOf(*p.LabelCustom, labels[*p.LabelCustom], nameOf)
		}
		for _, o := range c.Offers {
			// An offer that is no longer below the price is none (D-20).
			if offering && o.PriceEntryID == p.ID && o.AmountPaise < p.AmountPaise {
				price.OfferPaise = &o.AmountPaise
			}
		}
		out.Prices = append(out.Prices, price)
	}
	return out
}

// Preview is GET …/branding/preview.
func (h *Handlers) Preview(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var out Preview
	err := db.InRestaurantTx(r.Context(), h.Pool, db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID}, func(tx pgx.Tx) error {
		var err error
		out, err = MenuPreview(r.Context(), tx, p.RestaurantID, h.now())
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
