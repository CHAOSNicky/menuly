package content

import (
	"time"

	"github.com/google/uuid"
)

// ItemContentJSON is the governed content of an item in a response: the menu read
// and the review requests share it.
type ItemContentJSON struct {
	NameEN        string      `json:"name_en"`
	DescriptionEN *string     `json:"description_en"`
	IngredientsEN []string    `json:"ingredients_en"`
	PortionEN     *string     `json:"portion_en"`
	DietaryClass  *string     `json:"dietary_class"`
	JainFriendly  bool        `json:"jain_friendly"`
	Vegan         bool        `json:"vegan"`
	AllergenState string      `json:"allergen_state"`
	AllergenCodes []string    `json:"allergen_codes"`
	Offers        []OfferJSON `json:"offers"`
	// OfferValidFrom and OfferValidTo are RFC 3339 in UTC with seconds, or null.
	OfferValidFrom *string `json:"offer_valid_from"`
	OfferValidTo   *string `json:"offer_valid_to"`
	// The details of D-191, null when absent. A pair the reader does not know
	// (a dish archived since) is skipped by the reader.
	CookMinutes  *int16      `json:"cook_minutes"`
	SpiceLevel   *int16      `json:"spice_level"`
	ServesMin    *int16      `json:"serves_min"`
	ServesMax    *int16      `json:"serves_max"`
	CaloriesKcal *int32      `json:"calories_kcal"`
	Highlight    *string     `json:"highlight"`
	PairsWith    []uuid.UUID `json:"pairs_with"`
}

// OfferJSON is the offer on one price entry in a response (D-20).
type OfferJSON struct {
	PriceEntryID uuid.UUID `json:"price_entry_id"`
	AmountPaise  int64     `json:"amount_paise"`
}

// ToItemContentJSON is the response form of c: absent text is null, lists are never null.
func ToItemContentJSON(c ItemContent) ItemContentJSON {
	offers := make([]OfferJSON, 0, len(c.Offers))
	for _, o := range c.Offers {
		offers = append(offers, OfferJSON(o))
	}
	return ItemContentJSON{NameEN: c.NameEN, DescriptionEN: orNil(c.DescriptionEN), IngredientsEN: nonNil(c.IngredientsEN), PortionEN: orNil(c.PortionEN),
		DietaryClass: orNil(c.DietaryClass), JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: c.AllergenState,
		AllergenCodes: nonNil(c.AllergenCodes), Offers: offers, OfferValidFrom: rfc3339(c.OfferValidFrom), OfferValidTo: rfc3339(c.OfferValidTo),
		CookMinutes: positive(c.CookMinutes), SpiceLevel: positive(c.SpiceLevel), ServesMin: positive(c.ServesMin),
		ServesMax: positive(c.ServesMax), CaloriesKcal: positive(c.CaloriesKcal), Highlight: orNil(c.Highlight), PairsWith: nonNil(c.PairsWith)}
}

func positive[T int16 | int32](n T) *T {
	if n == 0 {
		return nil
	}
	return &n
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// rfc3339 is t in UTC with seconds, nil for no time.
func rfc3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
