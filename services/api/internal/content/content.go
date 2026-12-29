// Package content owns the governed content of a menu item: the revisions
// that hold its name, description, ingredients, dietary class and allergens
// (D-10, doc 03 §5). This file holds the pure rules; T7 uses the draft state
// only, T8 adds submission and approval on the same rows.
package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// Limits of the content fields, in characters. The database holds the same
// limits for the first four as check constraints (migration 00009).
const (
	MaxNameChars        = 100
	MaxDescriptionChars = 500
	MaxPortionChars     = 80
	MaxIngredients      = 30
	MaxIngredientChars  = 60
)

// Limits of the details of a dish (D-191). The database holds the same
// (migration 00047).
const (
	MaxCookMinutes = 240
	MaxSpiceLevel  = 5
	MaxServes      = 50
	MaxCalories    = 5000
	MaxPairs       = 3
)

// The marks a dish may carry (D-191).
const (
	HighlightBestseller = "bestseller"
	HighlightTopPick    = "top_pick"
)

// Allergen states (D-16 [C]).
const (
	AllergenContains      = "contains"
	AllergenNoneConfirmed = "none_confirmed"
	AllergenNotProvided   = "not_provided"
)

// AllergenCodes are the FSSAI allergen groups (vocabulary allergen, D-16 [C]).
var AllergenCodes = []string{"gluten_cereals", "crustaceans", "milk", "eggs", "fish", "peanuts", "tree_nuts", "soybeans", "sulphites"}

// DietaryClasses are the dietary classes (vocabulary dietary, D-16 [C]).
var DietaryClasses = []string{"veg", "non_veg", "egg"}

// Offer is the offer price of one price entry of the item (D-20): display-only,
// keyed by the entry's ID so reordering the entries keeps it on its entry.
type Offer struct {
	PriceEntryID uuid.UUID
	AmountPaise  int64
}

// ItemContent is the governed content of one revision of an item. Empty
// optional text is absent. Jain-friendly and Vegan are the restaurant's own
// statements, confirmed at approval (D-16). The offers and their optional
// validity window are governed content too (D-20).
type ItemContent struct {
	NameEN, DescriptionEN, PortionEN string
	IngredientsEN                    []string
	DietaryClass                     string // "", or one of DietaryClasses
	JainFriendly, Vegan              bool
	AllergenState                    string // one of the three states; empty is not_provided
	AllergenCodes                    []string
	Offers                           []Offer
	OfferValidFrom, OfferValidTo     *time.Time
	// The details of D-191; 0 or "" is absent.
	CookMinutes, SpiceLevel int16
	ServesMin, ServesMax    int16
	CaloriesKcal            int32
	Highlight               string      // "", HighlightBestseller or HighlightTopPick
	PairsWith               []uuid.UUID // "Pairs well with": dishes of the menu, in order
}

// Validate checks content and returns it normalized: text trimmed, the
// allergen state defaulted, codes sorted and de-duplicated, lists never nil.
// On failure it returns a validation error with field names ("name_en",
// "ingredients_en[2]", "allergen_codes[0]") and the codes of the T7 plan.
func Validate(c ItemContent) (ItemContent, error) {
	errs := map[string]string{}
	out := ItemContent{DietaryClass: c.DietaryClass, JainFriendly: c.JainFriendly, Vegan: c.Vegan}

	out.NameEN = text(errs, "name_en", c.NameEN, MaxNameChars)
	if out.NameEN == "" && errs["name_en"] == "" {
		errs["name_en"] = "name_required"
	}
	out.DescriptionEN = text(errs, "description_en", c.DescriptionEN, MaxDescriptionChars)
	out.PortionEN = text(errs, "portion_en", c.PortionEN, MaxPortionChars)
	out.IngredientsEN = ingredients(errs, c.IngredientsEN)

	if c.DietaryClass != "" && !slices.Contains(DietaryClasses, c.DietaryClass) {
		errs["dietary_class"] = "dietary_invalid"
	}
	for field, on := range map[string]bool{"jain_friendly": c.JainFriendly, "vegan": c.Vegan} {
		if on && c.DietaryClass != "veg" {
			errs[field] = "dietary_conflict"
		}
	}

	out.AllergenState, out.AllergenCodes = allergens(errs, c.AllergenState, c.AllergenCodes)
	if c.Vegan && errs["vegan"] == "" && slices.ContainsFunc(out.AllergenCodes, func(code string) bool { return code == "milk" || code == "eggs" }) {
		errs["vegan"] = "vegan_conflict"
	}

	out.Offers, out.OfferValidFrom, out.OfferValidTo = offers(errs, c)
	details(errs, c, &out)

	if len(errs) != 0 {
		return ItemContent{}, apperr.Invalid("validation", errs)
	}
	return out, nil
}

// details checks the details of c and puts them into out. One end of "serves"
// alone means exactly that many people.
func details(errs map[string]string, c ItemContent, out *ItemContent) {
	within := func(field string, n, limit int32) {
		if n < 0 || n > limit {
			errs[field] = "out_of_range"
		}
	}
	within("cook_minutes", int32(c.CookMinutes), MaxCookMinutes)
	within("spice_level", int32(c.SpiceLevel), MaxSpiceLevel)
	within("serves_min", int32(c.ServesMin), MaxServes)
	within("serves_max", int32(c.ServesMax), MaxServes)
	within("calories_kcal", c.CaloriesKcal, MaxCalories)
	out.CookMinutes, out.SpiceLevel, out.CaloriesKcal = c.CookMinutes, c.SpiceLevel, c.CaloriesKcal
	out.ServesMin, out.ServesMax = c.ServesMin, c.ServesMax
	if out.ServesMin == 0 {
		out.ServesMin = out.ServesMax
	}
	if out.ServesMax == 0 {
		out.ServesMax = out.ServesMin
	}
	if errs["serves_min"] == "" && errs["serves_max"] == "" && out.ServesMin > out.ServesMax {
		errs["serves_max"] = "serves_order"
	}
	switch c.Highlight {
	case "", HighlightBestseller, HighlightTopPick:
		out.Highlight = c.Highlight
	default:
		errs["highlight"] = "highlight_invalid"
	}
	out.PairsWith = []uuid.UUID{}
	if len(c.PairsWith) > MaxPairs {
		errs["pairs_with"] = "too_many"
		return
	}
	for i, id := range c.PairsWith {
		if slices.Contains(out.PairsWith, id) {
			errs[fmt.Sprintf("pairs_with[%d]", i)] = "duplicate"
			continue
		}
		out.PairsWith = append(out.PairsWith, id)
	}
}

// offers returns the offers of c sorted by price entry ID and the validity
// times in UTC to the second (copies; the caller's values are not touched), and
// records the date and duplicate errors. The amounts are checked against the
// item's price entries by ValidateOffers, which needs them.
func offers(errs map[string]string, c ItemContent) ([]Offer, *time.Time, *time.Time) {
	out := slices.Clone(c.Offers)
	if out == nil {
		out = []Offer{}
	}
	seen := map[uuid.UUID]bool{}
	for i, o := range out {
		if seen[o.PriceEntryID] {
			errs[fmt.Sprintf("offers[%d].price_entry_id", i)] = "offer_duplicate"
		}
		seen[o.PriceEntryID] = true
	}
	slices.SortStableFunc(out, func(a, b Offer) int { return bytes.Compare(a.PriceEntryID[:], b.PriceEntryID[:]) })

	from, to := offerTime(c.OfferValidFrom), offerTime(c.OfferValidTo)
	for field, t := range map[string]*time.Time{"offer_valid_from": from, "offer_valid_to": to} {
		switch {
		case t == nil:
		case len(out) == 0:
			errs[field] = "offer_dates_without_offer"
		case t.Year() < 1 || t.Year() > 9999: // RFC 3339 has four-digit years
			errs[field] = "offer_dates_invalid"
		}
	}
	if from != nil && to != nil && errs["offer_valid_from"] == "" && errs["offer_valid_to"] == "" && !to.After(*from) {
		errs["offer_valid_to"] = "offer_dates_invalid"
	}
	return out, from, to
}

// offerTime is a copy of t in UTC without fractions of a second, as the hash
// and the stored value hold it; nil stays nil.
func offerTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC().Truncate(time.Second)
	return &u
}

// ValidateOffers checks the offers of c against the item's price entries
// (entry ID to its current amount in paise) and its price mode: an offer
// belongs to an entry of the item, is above zero and below the entry's price,
// and an item with its price on request has none (D-20, doc 04 invariant 19).
// Field names are "offers[i].amount_paise" and "offers[i].price_entry_id", i
// the index in c.Offers.
func ValidateOffers(c ItemContent, entries map[uuid.UUID]int64, priceMode string) error {
	errs := map[string]string{}
	if len(c.Offers) > 0 && priceMode == "on_request" {
		errs["offers"] = "offers_not_allowed"
	} else {
		for i, o := range c.Offers {
			amount, field := fmt.Sprintf("offers[%d].amount_paise", i), fmt.Sprintf("offers[%d].price_entry_id", i)
			price, known := entries[o.PriceEntryID]
			if !known {
				errs[field] = "offer_entry_unknown"
			}
			switch {
			case o.AmountPaise <= 0:
				errs[amount] = "offer_amount_invalid"
			case known && o.AmountPaise >= price:
				errs[amount] = "offer_not_below_price"
			}
		}
	}
	if len(errs) != 0 {
		return apperr.Invalid("validation", errs)
	}
	return nil
}

// ValidateOffersAsSent is ValidateOffers for a request: sent holds the offers in
// the order the client sent them and c is the validated content (Validate sorts
// the offers by entry ID). ValidateOffers numbers its errors by the sorted
// position, and offer_duplicate by the client's order, so this maps every
// "offers[i]" back to the row the client sent, by the entry ID.
func ValidateOffersAsSent(sent []Offer, c ItemContent, entries map[uuid.UUID]int64, priceMode string) error {
	err := ValidateOffers(c, entries, priceMode)
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		return err
	}
	clientIndex := make(map[uuid.UUID]int, len(sent))
	for i, o := range sent {
		clientIndex[o.PriceEntryID] = i
	}
	fields := make(map[string]string, len(ae.Fields))
	for field, code := range ae.Fields {
		var i int
		var rest string
		if n, _ := fmt.Sscanf(field, "offers[%d]", &i); n == 1 && i >= 0 && i < len(c.Offers) {
			rest = field[strings.Index(field, "]")+1:]
			if j, ok := clientIndex[c.Offers[i].PriceEntryID]; ok {
				field = fmt.Sprintf("offers[%d]%s", j, rest)
			}
		}
		fields[field] = code
	}
	return apperr.Invalid("validation", fields)
}

// allergenState reads the empty state as not_provided, as Validate does.
func allergenState(s string) string {
	if s == "" {
		return AllergenNotProvided
	}
	return s
}

// DietaryChanged reports whether c sets or changes dietary or allergen data
// compared with the item's approved revision, or, with none, with empty content
// (no class, Jain-friendly and Vegan off, allergens not provided, no codes):
// the fields that never go through an external approval (D-12, D-16, D-101).
func DietaryChanged(approved *ItemContent, c ItemContent) bool {
	a := ItemContent{AllergenState: AllergenNotProvided}
	if approved != nil {
		a = *approved
	}
	return a.DietaryClass != c.DietaryClass || a.JainFriendly != c.JainFriendly || a.Vegan != c.Vegan ||
		allergenState(a.AllergenState) != allergenState(c.AllergenState) ||
		!slices.Equal(slices.Sorted(slices.Values(a.AllergenCodes)), slices.Sorted(slices.Values(c.AllergenCodes)))
}

// text trims s and records control_character or too_long under field.
func text(errs map[string]string, field, s string, max int) string {
	s = strings.TrimSpace(s)
	switch {
	case !plaintext.Valid(s, math.MaxInt):
		errs[field] = "control_character"
	case utf8.RuneCountInString(s) > max:
		errs[field] = "too_long"
	}
	return s
}

func ingredients(errs map[string]string, in []string) []string {
	out := make([]string, 0, len(in))
	if len(in) > MaxIngredients {
		errs["ingredients_en"] = "too_long"
		return out
	}
	seen := map[string]bool{}
	for i, s := range in {
		field := fmt.Sprintf("ingredients_en[%d]", i)
		s = text(errs, field, s, math.MaxInt) // the length is ingredient_invalid, below
		out = append(out, s)
		switch {
		case errs[field] != "":
		case s == "" || utf8.RuneCountInString(s) > MaxIngredientChars:
			errs[field] = "ingredient_invalid"
		case seen[strings.ToLower(s)]:
			errs[field] = "ingredient_duplicate"
		}
		seen[strings.ToLower(s)] = true
	}
	return out
}

// allergens checks the state and codes of D-16: codes exist exactly when the
// state is "contains" (the table check holds the same rule).
func allergens(errs map[string]string, state string, codes []string) (string, []string) {
	if state == "" {
		state = AllergenNotProvided
	}
	out := []string{}
	switch state {
	case AllergenContains:
		for i, code := range codes {
			if !slices.Contains(AllergenCodes, code) {
				errs[fmt.Sprintf("allergen_codes[%d]", i)] = "allergen_unknown"
				continue
			}
			out = append(out, code)
		}
		if len(codes) == 0 {
			errs["allergen_codes"] = "allergen_codes_required"
		}
	case AllergenNoneConfirmed, AllergenNotProvided:
		if len(codes) != 0 {
			errs["allergen_codes"] = "allergen_codes_not_allowed"
		}
	default:
		errs["allergen_state"] = "allergen_state_invalid"
	}
	slices.Sort(out)
	return state, slices.Compact(out)
}

// canonical is the content as it is hashed. Its fields are declared in
// alphabetical order of their JSON names, so encoding/json writes the keys
// sorted. The offer keys were written since T7 as "offers":[] and two nulls, so
// the hash of a revision without offers does not change (design note 12).
//
// The details of D-191 are left out when absent, so the hash of content saved
// before they existed does not change.
type canonical struct {
	AllergenCodes  []string         `json:"allergen_codes"`
	AllergenState  string           `json:"allergen_state"`
	CaloriesKcal   int32            `json:"calories_kcal,omitempty"`
	CookMinutes    int16            `json:"cook_minutes,omitempty"`
	DescriptionEN  *string          `json:"description_en"`
	DietaryClass   *string          `json:"dietary_class"`
	Highlight      string           `json:"highlight,omitempty"`
	IngredientsEN  []string         `json:"ingredients_en"`
	JainFriendly   bool             `json:"jain_friendly"`
	NameEN         string           `json:"name_en"`
	OfferValidFrom *string          `json:"offer_valid_from"`
	OfferValidTo   *string          `json:"offer_valid_to"`
	Offers         []canonicalOffer `json:"offers"`
	PairsWith      []string         `json:"pairs_with,omitempty"`
	PortionEN      *string          `json:"portion_en"`
	ServesMax      int16            `json:"serves_max,omitempty"`
	ServesMin      int16            `json:"serves_min,omitempty"`
	SpiceLevel     int16            `json:"spice_level,omitempty"`
	Vegan          bool             `json:"vegan"`
}

// canonicalOffer is an offer as it is hashed: the amount in paise and the
// entry's ID in lower-case hyphenated form.
type canonicalOffer struct {
	AmountPaise  int64  `json:"amount_paise"`
	PriceEntryID string `json:"price_entry_id"`
}

// canonicalTime is t as RFC 3339 in UTC with seconds, or nil.
func canonicalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Truncate(time.Second).Format(time.RFC3339)
	return &s
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// canonicalJSON is the canonical JSON of c: keys sorted, no insignificant
// whitespace, absent optional text as null, allergen codes sorted, HTML
// characters not escaped.
func canonicalJSON(c ItemContent) []byte {
	codes := slices.Sorted(slices.Values(c.AllergenCodes))
	if codes == nil {
		codes = []string{}
	}
	ing := c.IngredientsEN
	if ing == nil {
		ing = []string{}
	}
	offers := make([]canonicalOffer, 0, len(c.Offers))
	for _, o := range slices.SortedStableFunc(slices.Values(c.Offers), func(a, b Offer) int { return bytes.Compare(a.PriceEntryID[:], b.PriceEntryID[:]) }) {
		offers = append(offers, canonicalOffer{AmountPaise: o.AmountPaise, PriceEntryID: o.PriceEntryID.String()})
	}
	var pairs []string
	for _, id := range c.PairsWith {
		pairs = append(pairs, id.String())
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(canonical{
		AllergenCodes: codes, AllergenState: c.AllergenState, DescriptionEN: nullable(c.DescriptionEN),
		DietaryClass: nullable(c.DietaryClass), IngredientsEN: ing, JainFriendly: c.JainFriendly, NameEN: c.NameEN,
		OfferValidFrom: canonicalTime(c.OfferValidFrom), OfferValidTo: canonicalTime(c.OfferValidTo), Offers: offers,
		PortionEN: nullable(c.PortionEN), Vegan: c.Vegan,
		CaloriesKcal: c.CaloriesKcal, CookMinutes: c.CookMinutes, Highlight: c.Highlight, PairsWith: pairs,
		ServesMax: c.ServesMax, ServesMin: c.ServesMin, SpiceLevel: c.SpiceLevel,
	}) // a struct of strings, numbers, booleans and slices always encodes
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// Hash is the SHA-256 of the canonical JSON of c (D-11): the value approvals
// reference. The order of the allergen codes does not change it.
func Hash(c ItemContent) [32]byte { return sha256.Sum256(canonicalJSON(c)) }

// ChangedFields names the fields in which a and b differ, in the order of the
// form: name_en, description_en, ingredients_en, portion_en, dietary_class,
// jain_friendly, vegan, allergen_state, allergen_codes, offers,
// offer_valid_from, offer_valid_to, cook_minutes, spice_level, serves_min,
// serves_max, calories_kcal, highlight, pairs_with. The order of the allergen
// codes and of the offers does not count, nor does the time zone of a validity
// time; the order of the pairs does.
func ChangedFields(a, b ItemContent) []string {
	var out []string
	for _, f := range []struct {
		name string
		same bool
	}{
		{"name_en", a.NameEN == b.NameEN},
		{"description_en", a.DescriptionEN == b.DescriptionEN},
		{"ingredients_en", slices.Equal(a.IngredientsEN, b.IngredientsEN)},
		{"portion_en", a.PortionEN == b.PortionEN},
		{"dietary_class", a.DietaryClass == b.DietaryClass},
		{"jain_friendly", a.JainFriendly == b.JainFriendly},
		{"vegan", a.Vegan == b.Vegan},
		{"allergen_state", a.AllergenState == b.AllergenState},
		{"allergen_codes", slices.Equal(slices.Sorted(slices.Values(a.AllergenCodes)), slices.Sorted(slices.Values(b.AllergenCodes)))},
		{"offers", sameOffers(a.Offers, b.Offers)},
		{"offer_valid_from", slices.Equal(canonicalTimes(a.OfferValidFrom), canonicalTimes(b.OfferValidFrom))},
		{"offer_valid_to", slices.Equal(canonicalTimes(a.OfferValidTo), canonicalTimes(b.OfferValidTo))},
		{"cook_minutes", a.CookMinutes == b.CookMinutes},
		{"spice_level", a.SpiceLevel == b.SpiceLevel},
		{"serves_min", a.ServesMin == b.ServesMin},
		{"serves_max", a.ServesMax == b.ServesMax},
		{"calories_kcal", a.CaloriesKcal == b.CaloriesKcal},
		{"highlight", a.Highlight == b.Highlight},
		{"pairs_with", slices.Equal(a.PairsWith, b.PairsWith)},
	} {
		if !f.same {
			out = append(out, f.name)
		}
	}
	return out
}

func sameOffers(a, b []Offer) bool {
	cmp := func(x, y Offer) int { return bytes.Compare(x.PriceEntryID[:], y.PriceEntryID[:]) }
	return slices.Equal(slices.SortedStableFunc(slices.Values(a), cmp), slices.SortedStableFunc(slices.Values(b), cmp))
}

// canonicalTimes is the hashed form of t as a slice, so two times compare with
// slices.Equal: empty for nil.
func canonicalTimes(t *time.Time) []string {
	if s := canonicalTime(t); s != nil {
		return []string{*s}
	}
	return nil
}
