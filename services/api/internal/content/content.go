// Package content owns the governed content of a menu item: the revisions
// that hold its name, description, ingredients, dietary class and allergens
// (D-10, doc 03 §5). This file holds the pure rules; T7 uses the draft state
// only, T8 adds submission and approval on the same rows.
package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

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

// ItemContent is the governed content of one revision of an item. Empty
// optional text is absent. Jain-friendly and Vegan are the restaurant's own
// statements, confirmed at approval (D-16).
type ItemContent struct {
	NameEN, DescriptionEN, PortionEN string
	IngredientsEN                    []string
	DietaryClass                     string // "", or one of DietaryClasses
	JainFriendly, Vegan              bool
	AllergenState                    string // one of the three states; empty is not_provided
	AllergenCodes                    []string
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

	if len(errs) != 0 {
		return ItemContent{}, apperr.Invalid("validation", errs)
	}
	return out, nil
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
// sorted. Offers are in the form now, empty, so T8 does not change the hash of
// a revision without offers (T7 plan, content hash).
type canonical struct {
	AllergenCodes  []string   `json:"allergen_codes"`
	AllergenState  string     `json:"allergen_state"`
	DescriptionEN  *string    `json:"description_en"`
	DietaryClass   *string    `json:"dietary_class"`
	IngredientsEN  []string   `json:"ingredients_en"`
	JainFriendly   bool       `json:"jain_friendly"`
	NameEN         string     `json:"name_en"`
	OfferValidFrom *string    `json:"offer_valid_from"`
	OfferValidTo   *string    `json:"offer_valid_to"`
	Offers         []struct{} `json:"offers"`
	PortionEN      *string    `json:"portion_en"`
	Vegan          bool       `json:"vegan"`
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
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(canonical{
		AllergenCodes: codes, AllergenState: c.AllergenState, DescriptionEN: nullable(c.DescriptionEN),
		DietaryClass: nullable(c.DietaryClass), IngredientsEN: ing, JainFriendly: c.JainFriendly, NameEN: c.NameEN,
		Offers: []struct{}{}, PortionEN: nullable(c.PortionEN), Vegan: c.Vegan,
	}) // a struct of strings, booleans and slices always encodes
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// Hash is the SHA-256 of the canonical JSON of c (D-11): the value approvals
// reference. The order of the allergen codes does not change it.
func Hash(c ItemContent) [32]byte { return sha256.Sum256(canonicalJSON(c)) }

// ChangedFields names the fields in which a and b differ, in the order of the
// form: name_en, description_en, ingredients_en, portion_en, dietary_class,
// jain_friendly, vegan, allergen_state, allergen_codes. The order of the
// allergen codes does not count.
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
	} {
		if !f.same {
			out = append(out, f.name)
		}
	}
	return out
}
