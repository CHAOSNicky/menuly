package content

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation || ae.Code != "validation" {
		t.Fatalf("error %v is not a validation error with code \"validation\"", err)
	}
	return ae.Fields
}

// base is valid content; a case changes one part of it.
func base() ItemContent {
	return ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", AllergenState: "not_provided"}
}

func TestValidateContent(t *testing.T) {
	ingredients := func(n int) []string {
		var s []string
		for i := range n {
			s = append(s, "item "+strings.Repeat("x", i+1))
		}
		return s
	}
	cases := []struct {
		name   string
		mutate func(c *ItemContent)
		want   map[string]string // nil = valid
	}{
		{name: "minimal", mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea"} }},
		{name: "all fields", mutate: func(c *ItemContent) {
			c.DescriptionEN, c.PortionEN, c.IngredientsEN = "Crisp rice crepe", "2 pieces", []string{"Rice", "Urad dal"}
			c.JainFriendly, c.AllergenState, c.AllergenCodes = true, "contains", []string{"milk"}
		}},
		{name: "name of 100 Kannada characters", mutate: func(c *ItemContent) { c.NameEN = strings.Repeat("ಅ", 100) }},
		{name: "30 ingredients", mutate: func(c *ItemContent) { c.IngredientsEN = ingredients(30) }},

		{name: "name empty", mutate: func(c *ItemContent) { c.NameEN = "" }, want: map[string]string{"name_en": "name_required"}},
		{name: "name blank", mutate: func(c *ItemContent) { c.NameEN = " \t " }, want: map[string]string{"name_en": "name_required"}},
		{name: "name of 101 characters", mutate: func(c *ItemContent) { c.NameEN = strings.Repeat("a", 101) }, want: map[string]string{"name_en": "too_long"}},
		{name: "description of 501 characters", mutate: func(c *ItemContent) { c.DescriptionEN = strings.Repeat("a", 501) }, want: map[string]string{"description_en": "too_long"}},
		{name: "portion of 81 characters", mutate: func(c *ItemContent) { c.PortionEN = strings.Repeat("a", 81) }, want: map[string]string{"portion_en": "too_long"}},
		{name: "31 ingredients", mutate: func(c *ItemContent) { c.IngredientsEN = ingredients(31) }, want: map[string]string{"ingredients_en": "too_long"}},
		{name: "empty ingredient", mutate: func(c *ItemContent) { c.IngredientsEN = []string{"Rice", "  "} }, want: map[string]string{"ingredients_en[1]": "ingredient_invalid"}},
		{name: "ingredient of 61 characters", mutate: func(c *ItemContent) { c.IngredientsEN = []string{strings.Repeat("a", 61)} }, want: map[string]string{"ingredients_en[0]": "ingredient_invalid"}},
		{name: "duplicate ingredient ignoring case", mutate: func(c *ItemContent) { c.IngredientsEN = []string{"Rice", "Dal", " rice"} }, want: map[string]string{"ingredients_en[2]": "ingredient_duplicate"}},
		{name: "line break in the name", mutate: func(c *ItemContent) { c.NameEN = "a\nb" }, want: map[string]string{"name_en": "control_character"}},
		{name: "line break in the description", mutate: func(c *ItemContent) { c.DescriptionEN = "a\nb" }, want: map[string]string{"description_en": "control_character"}},
		{name: "control character in an ingredient", mutate: func(c *ItemContent) { c.IngredientsEN = []string{"a\x00b"} }, want: map[string]string{"ingredients_en[0]": "control_character"}},
		{name: "invalid UTF-8 in the portion", mutate: func(c *ItemContent) { c.PortionEN = "a\xff" }, want: map[string]string{"portion_en": "control_character"}},

		{name: "dietary class unknown", mutate: func(c *ItemContent) { c.DietaryClass = "vegan" }, want: map[string]string{"dietary_class": "dietary_invalid"}},
		{name: "dietary class not set", mutate: func(c *ItemContent) { c.DietaryClass = "" }},
		{name: "non-veg", mutate: func(c *ItemContent) { c.DietaryClass = "non_veg" }},
		{name: "Jain-friendly needs veg", mutate: func(c *ItemContent) { c.DietaryClass, c.JainFriendly = "non_veg", true }, want: map[string]string{"jain_friendly": "dietary_conflict"}},
		{name: "Jain-friendly with no class", mutate: func(c *ItemContent) { c.DietaryClass, c.JainFriendly = "", true }, want: map[string]string{"jain_friendly": "dietary_conflict"}},
		{name: "Vegan needs veg", mutate: func(c *ItemContent) { c.DietaryClass, c.Vegan = "egg", true }, want: map[string]string{"vegan": "dietary_conflict"}},
		{name: "Vegan with veg", mutate: func(c *ItemContent) { c.Vegan = true }},
		{name: "Vegan with milk", mutate: func(c *ItemContent) {
			c.Vegan, c.AllergenState, c.AllergenCodes = true, "contains", []string{"milk"}
		}, want: map[string]string{"vegan": "vegan_conflict"}},
		{name: "Vegan with eggs", mutate: func(c *ItemContent) {
			c.Vegan, c.AllergenState, c.AllergenCodes = true, "contains", []string{"peanuts", "eggs"}
		}, want: map[string]string{"vegan": "vegan_conflict"}},
		{name: "Vegan with peanuts", mutate: func(c *ItemContent) {
			c.Vegan, c.AllergenState, c.AllergenCodes = true, "contains", []string{"peanuts"}
		}},
		{name: "several errors are all reported", mutate: func(c *ItemContent) { c.NameEN, c.DietaryClass = "", "x" }, want: map[string]string{"name_en": "name_required", "dietary_class": "dietary_invalid"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			c.mutate(&in)
			got, err := Validate(in)
			f := fields(t, err)
			if c.want == nil {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				if got.NameEN != strings.TrimSpace(in.NameEN) {
					t.Errorf("name %q not trimmed", got.NameEN)
				}
				return
			}
			if len(f) != len(c.want) {
				t.Fatalf("errors %v, want %v", f, c.want)
			}
			for k, v := range c.want {
				if f[k] != v {
					t.Errorf("errors %v, want %v", f, c.want)
				}
			}
		})
	}

	t.Run("text is trimmed, empty optional text stays empty, lists are never nil", func(t *testing.T) {
		got, err := Validate(ItemContent{NameEN: "  Tea  ", DescriptionEN: "  ", PortionEN: " 1 cup ", IngredientsEN: []string{" Milk ", "Tea"}})
		if err != nil {
			t.Fatal(err)
		}
		if got.NameEN != "Tea" || got.DescriptionEN != "" || got.PortionEN != "1 cup" || !slices.Equal(got.IngredientsEN, []string{"Milk", "Tea"}) {
			t.Errorf("not normalized: %+v", got)
		}
		if got.AllergenState != "not_provided" || got.AllergenCodes == nil || len(got.AllergenCodes) != 0 {
			t.Errorf("allergen defaults: state %q, codes %#v", got.AllergenState, got.AllergenCodes)
		}
		empty, _ := Validate(ItemContent{NameEN: "Tea"})
		if empty.IngredientsEN == nil {
			t.Error("ingredients are nil, want an empty list (the database holds '{}')")
		}
	})

	t.Run("the input is not modified", func(t *testing.T) {
		in := ItemContent{NameEN: " Tea ", IngredientsEN: []string{" a "}, AllergenState: "contains", AllergenCodes: []string{"milk", "eggs"}}
		if _, err := Validate(in); err != nil {
			t.Fatal(err)
		}
		if in.IngredientsEN[0] != " a " || in.AllergenCodes[0] != "milk" {
			t.Errorf("the caller's slices changed: %+v", in)
		}
	})
}

func TestValidateContentAllergens(t *testing.T) {
	cases := []struct {
		name, state string
		codes       []string
		want        string // error code on allergen_state or allergen_codes; "" = valid
		field       string
		sorted      []string
	}{
		{name: "contains with codes", state: "contains", codes: []string{"milk"}, sorted: []string{"milk"}},
		{name: "codes are sorted and de-duplicated", state: "contains", codes: []string{"tree_nuts", "milk", "tree_nuts", "eggs"}, sorted: []string{"eggs", "milk", "tree_nuts"}},
		{name: "all nine codes", state: "contains", codes: []string{"sulphites", "soybeans", "tree_nuts", "peanuts", "fish", "eggs", "milk", "crustaceans", "gluten_cereals"},
			sorted: []string{"crustaceans", "eggs", "fish", "gluten_cereals", "milk", "peanuts", "soybeans", "sulphites", "tree_nuts"}},
		{name: "none confirmed", state: "none_confirmed", sorted: []string{}},
		{name: "not provided", state: "not_provided", sorted: []string{}},
		{name: "state left empty is not provided", state: "", sorted: []string{}},

		{name: "contains without codes", state: "contains", want: "allergen_codes_required", field: "allergen_codes"},
		{name: "none confirmed with a code", state: "none_confirmed", codes: []string{"milk"}, want: "allergen_codes_not_allowed", field: "allergen_codes"},
		{name: "not provided with a code", state: "not_provided", codes: []string{"milk"}, want: "allergen_codes_not_allowed", field: "allergen_codes"},
		{name: "state unknown", state: "maybe", want: "allergen_state_invalid", field: "allergen_state"},
		{name: "code unknown", state: "contains", codes: []string{"milk", "lupin"}, want: "allergen_unknown", field: "allergen_codes[1]"},
		{name: "code in capitals", state: "contains", codes: []string{"Milk"}, want: "allergen_unknown", field: "allergen_codes[0]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			in.AllergenState, in.AllergenCodes = c.state, c.codes
			got, err := Validate(in)
			if c.want == "" {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				if !slices.Equal(got.AllergenCodes, c.sorted) || got.AllergenCodes == nil {
					t.Errorf("codes %#v, want %#v", got.AllergenCodes, c.sorted)
				}
				return
			}
			if f := fields(t, err); f[c.field] != c.want || len(f) != 1 {
				t.Fatalf("errors %v, want %s: %s", f, c.field, c.want)
			}
		})
	}
}

// golden is the content of the hash tests. Its canonical JSON and SHA-256 are
// written out here: a change to either is a change to the hash of every
// stored revision, which approvals reference (D-11), so T8 sees it.
func golden() ItemContent {
	return ItemContent{
		NameEN: "Masala Dosa", DescriptionEN: "Crisp rice crepe", IngredientsEN: []string{"Rice", "Urad dal"},
		DietaryClass: "veg", AllergenState: "contains", AllergenCodes: []string{"milk", "gluten_cereals"},
	}
}

const (
	goldenJSON = `{"allergen_codes":["gluten_cereals","milk"],"allergen_state":"contains","description_en":"Crisp rice crepe","dietary_class":"veg","ingredients_en":["Rice","Urad dal"],"jain_friendly":false,"name_en":"Masala Dosa","offer_valid_from":null,"offer_valid_to":null,"offers":[],"portion_en":null,"vegan":false}`
	goldenHash = "f63a9d0234e7e7505eea2a72e4be158e02f07966423faf665b93fcefc73d2d91"
)

func TestHashCanonical(t *testing.T) {
	hexOf := func(c ItemContent) string { h := Hash(c); return hex.EncodeToString(h[:]) }

	t.Run("golden", func(t *testing.T) {
		if got := string(canonicalJSON(golden())); got != goldenJSON {
			t.Errorf("canonical JSON\n got  %s\n want %s", got, goldenJSON)
		}
		if got := hexOf(golden()); got != goldenHash {
			t.Errorf("hash %s, want %s", got, goldenHash)
		}
	})

	t.Run("the order of the codes does not change the hash", func(t *testing.T) {
		a, b := golden(), golden()
		b.AllergenCodes = []string{"gluten_cereals", "milk"}
		if hexOf(a) != hexOf(b) {
			t.Error("code order changed the hash")
		}
		if golden().AllergenCodes[0] != "milk" {
			t.Error("Hash sorted the caller's slice")
		}
	})

	t.Run("absent optional text is null, not an empty string", func(t *testing.T) {
		a, b := golden(), golden()
		a.PortionEN = ""
		b.PortionEN = "1 piece"
		if hexOf(a) == hexOf(b) {
			t.Error("portion not in the hash")
		}
		if !strings.Contains(string(canonicalJSON(a)), `"portion_en":null`) {
			t.Error("empty portion is not null")
		}
	})

	t.Run("every content field is in the hash", func(t *testing.T) {
		for name, mutate := range map[string]func(c *ItemContent){
			"name":        func(c *ItemContent) { c.NameEN = "Plain Dosa" },
			"description": func(c *ItemContent) { c.DescriptionEN = "x" },
			"ingredients": func(c *ItemContent) { c.IngredientsEN = []string{"Urad dal", "Rice"} },
			"portion":     func(c *ItemContent) { c.PortionEN = "x" },
			"dietary":     func(c *ItemContent) { c.DietaryClass = "egg" },
			"jain":        func(c *ItemContent) { c.JainFriendly = true },
			"vegan":       func(c *ItemContent) { c.Vegan = true },
			"state":       func(c *ItemContent) { c.AllergenState, c.AllergenCodes = "none_confirmed", nil },
			"codes":       func(c *ItemContent) { c.AllergenCodes = []string{"milk"} },
		} {
			c := golden()
			mutate(&c)
			if hexOf(c) == goldenHash {
				t.Errorf("%s does not change the hash", name)
			}
		}
	})

	t.Run("text is escaped as JSON, not as HTML", func(t *testing.T) {
		c := golden()
		c.NameEN = `Fish & Chips <hot> "crisp"`
		if got := string(canonicalJSON(c)); !strings.Contains(got, `"name_en":"Fish & Chips <hot> \"crisp\""`) {
			t.Errorf("name in canonical JSON: %s", got)
		}
	})
}

func TestChangedFields(t *testing.T) {
	a := golden()
	cases := []struct {
		name   string
		mutate func(c *ItemContent)
		want   []string
	}{
		{name: "nothing", mutate: func(c *ItemContent) {}, want: nil},
		{name: "codes in another order", mutate: func(c *ItemContent) { c.AllergenCodes = []string{"gluten_cereals", "milk"} }, want: nil},
		{name: "name", mutate: func(c *ItemContent) { c.NameEN = "x" }, want: []string{"name_en"}},
		{name: "several, in field order", mutate: func(c *ItemContent) {
			c.Vegan, c.NameEN, c.AllergenCodes, c.PortionEN, c.DescriptionEN = true, "x", []string{"milk"}, "1", ""
		}, want: []string{"name_en", "description_en", "portion_en", "vegan", "allergen_codes"}},
		{name: "ingredients order", mutate: func(c *ItemContent) { c.IngredientsEN = []string{"Urad dal", "Rice"} }, want: []string{"ingredients_en"}},
		{name: "dietary and jain", mutate: func(c *ItemContent) { c.DietaryClass, c.JainFriendly = "", true }, want: []string{"dietary_class", "jain_friendly"}},
		{name: "allergen state", mutate: func(c *ItemContent) { c.AllergenState, c.AllergenCodes = "none_confirmed", nil }, want: []string{"allergen_state", "allergen_codes"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := golden()
			c.mutate(&b)
			if got := ChangedFields(a, b); !slices.Equal(got, c.want) {
				t.Errorf("ChangedFields = %v, want %v", got, c.want)
			}
		})
	}
}

func TestVocabularies(t *testing.T) {
	if want := []string{"veg", "non_veg", "egg"}; !slices.Equal(DietaryClasses, want) {
		t.Errorf("DietaryClasses = %v, want %v", DietaryClasses, want)
	}
	want := []string{"gluten_cereals", "crustaceans", "milk", "eggs", "fish", "peanuts", "tree_nuts", "soybeans", "sulphites"}
	if !slices.Equal(AllergenCodes, want) {
		t.Errorf("AllergenCodes = %v, want %v", AllergenCodes, want)
	}
}

func FuzzValidateContent(f *testing.F) {
	f.Add("Masala Dosa", "Crisp", "2 pieces", "Rice", "veg", true, false, "contains", "milk", "eggs", []byte{1}, []byte{2}, int64(100), int64(0), int64(0))
	f.Add("", "", "", "", "x", true, true, "maybe", "lupin", "", []byte{}, []byte{}, int64(-1), int64(1), int64(0))
	f.Add(strings.Repeat("ಅ", 101), strings.Repeat("a", 501), "a\nb", "a\xff", "egg", false, true, "contains", "eggs", "eggs", []byte{1}, []byte{1}, int64(0), int64(1e9), int64(1e9))
	f.Add(" Tea ", "", "", " Tea", "", false, false, "none_confirmed", "milk", "", []byte{9, 9}, []byte{3}, int64(5), int64(1e9), int64(1e9+1))
	f.Add("Tea", "", "", "", "", false, false, "", "", "", []byte{2}, []byte{1}, int64(7), int64(-62135596800), int64(253402300799))
	f.Fuzz(func(t *testing.T, name, desc, portion, ingredient, class string, jain, vegan bool, state, code1, code2 string, entry1, entry2 []byte, amount, fromUnix, toUnix int64) {
		in := ItemContent{NameEN: name, DescriptionEN: desc, PortionEN: portion, IngredientsEN: []string{ingredient, strings.ToUpper(ingredient)},
			DietaryClass: class, JainFriendly: jain, Vegan: vegan, AllergenState: state, AllergenCodes: []string{code1, code2}}
		var e1, e2 uuid.UUID
		copy(e1[:], entry1)
		copy(e2[:], entry2)
		in.Offers = []Offer{{e1, amount}, {e2, amount / 2}}
		if fromUnix != 0 {
			in.OfferValidFrom = ptr(time.Unix(fromUnix, amount).In(time.FixedZone("x", 19800)))
		}
		if toUnix != 0 {
			in.OfferValidTo = ptr(time.Unix(toUnix, 0))
		}
		got, err := Validate(in)
		if err != nil {
			return
		}
		// What passes fits the database and its rules.
		if n := len([]rune(got.NameEN)); n < 1 || n > 100 || len([]rune(got.DescriptionEN)) > 500 || len([]rune(got.PortionEN)) > 80 {
			t.Errorf("limits passed: name %d, description %d, portion %d", n, len([]rune(got.DescriptionEN)), len([]rune(got.PortionEN)))
		}
		for _, s := range append([]string{got.NameEN, got.DescriptionEN, got.PortionEN}, got.IngredientsEN...) {
			if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || (r >= 0x7f && r < 0xa0) }) {
				t.Errorf("control character passed in %q", s)
			}
		}
		if (got.AllergenState == "contains") != (len(got.AllergenCodes) > 0) {
			t.Errorf("state %q with codes %v passed", got.AllergenState, got.AllergenCodes)
		}
		if (got.JainFriendly || got.Vegan) && got.DietaryClass != "veg" {
			t.Errorf("Jain-friendly or Vegan with class %q passed", got.DietaryClass)
		}
		if got.Vegan && (slices.Contains(got.AllergenCodes, "milk") || slices.Contains(got.AllergenCodes, "eggs")) {
			t.Errorf("Vegan with %v passed", got.AllergenCodes)
		}
		// Offers are sorted, unique, UTC to the second, and dates need an offer.
		for i, o := range got.Offers {
			if i > 0 && got.Offers[i-1].PriceEntryID.String() >= o.PriceEntryID.String() {
				t.Errorf("offers not sorted and unique: %v", got.Offers)
			}
		}
		for _, d := range []*time.Time{got.OfferValidFrom, got.OfferValidTo} {
			if d != nil && (d.Location() != time.UTC || d.Nanosecond() != 0 || len(got.Offers) == 0) {
				t.Errorf("date %v passed with %d offers", d, len(got.Offers))
			}
		}
		if got.OfferValidFrom != nil && got.OfferValidTo != nil && !got.OfferValidTo.After(*got.OfferValidFrom) {
			t.Errorf("window %v to %v passed", got.OfferValidFrom, got.OfferValidTo)
		}
		// Validating what passed changes nothing, and the hash is stable.
		again, err := Validate(got)
		if err != nil || len(ChangedFields(got, again)) != 0 || Hash(got) != Hash(again) {
			t.Errorf("revalidating changed the content: %v", err)
		}
	})
}

// ids are fixed so the sort order of offers is known: id1 < id2 < id3.
var (
	id1 = uuid.MustParse("00000000-0000-4000-8000-000000000001")
	id2 = uuid.MustParse("00000000-0000-4000-8000-000000000002")
	id3 = uuid.MustParse("00000000-0000-4000-8000-000000000003")
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func TestHashOfferLessUnchanged(t *testing.T) {
	// The T7 golden hex: an offer-less revision keeps its hash (design note 12).
	// Offer-less content writes the same keys as T7: "offers":[] and the two
	// validity times as null.
	h := Hash(golden())
	if got := hex.EncodeToString(h[:]); got != goldenHash {
		t.Fatalf("hash %s, want %s", got, goldenHash)
	}
	c := golden()
	c.Offers = []Offer{}
	if got := string(canonicalJSON(c)); got != goldenJSON {
		t.Errorf("an empty offer list changes the canonical JSON: %s", got)
	}
}

func TestHashOffers(t *testing.T) {
	hexOf := func(c ItemContent) string { h := Hash(c); return hex.EncodeToString(h[:]) }
	withOffers := func(offers []Offer, from, to *time.Time) ItemContent {
		c := golden()
		c.Offers, c.OfferValidFrom, c.OfferValidTo = offers, from, to
		return c
	}
	a := withOffers([]Offer{{id1, 9900}, {id2, 12900}}, nil, nil)

	t.Run("canonical JSON", func(t *testing.T) {
		c := withOffers([]Offer{{id2, 12900}, {id1, 9900}}, at("2026-12-20T05:30:00+05:30"), at("2026-12-31T23:59:59Z"))
		want := `"offer_valid_from":"2026-12-20T00:00:00Z","offer_valid_to":"2026-12-31T23:59:59Z","offers":[{"amount_paise":9900,"price_entry_id":"00000000-0000-4000-8000-000000000001"},{"amount_paise":12900,"price_entry_id":"00000000-0000-4000-8000-000000000002"}]`
		if got := string(canonicalJSON(c)); !strings.Contains(got, want) {
			t.Errorf("canonical JSON %s\n want it to contain %s", got, want)
		}
	})
	t.Run("offers change the hash", func(t *testing.T) {
		if hexOf(a) == goldenHash {
			t.Error("offers are not in the hash")
		}
	})
	t.Run("offer order does not change the hash", func(t *testing.T) {
		b := withOffers([]Offer{{id2, 12900}, {id1, 9900}}, nil, nil)
		if hexOf(a) != hexOf(b) {
			t.Error("offer order changed the hash")
		}
		if b.Offers[0].PriceEntryID != id2 {
			t.Error("Hash sorted the caller's slice")
		}
	})
	t.Run("the time zone does not change the hash", func(t *testing.T) {
		x := withOffers(a.Offers, at("2026-12-20T00:00:00Z"), nil)
		y := withOffers(a.Offers, at("2026-12-20T05:30:00+05:30"), nil)
		if hexOf(x) != hexOf(y) {
			t.Error("the same instant in two zones hashes differently")
		}
	})
	t.Run("amount, entry and dates change the hash", func(t *testing.T) {
		for name, c := range map[string]ItemContent{
			"amount": withOffers([]Offer{{id1, 9901}, {id2, 12900}}, nil, nil),
			"entry":  withOffers([]Offer{{id1, 9900}, {id3, 12900}}, nil, nil),
			"fewer":  withOffers([]Offer{{id1, 9900}}, nil, nil),
			"from":   withOffers(a.Offers, at("2026-12-20T00:00:00Z"), nil),
			"to":     withOffers(a.Offers, nil, at("2026-12-20T00:00:00Z")),
		} {
			if hexOf(c) == hexOf(a) {
				t.Errorf("%s does not change the hash", name)
			}
		}
		x := withOffers(a.Offers, at("2026-12-20T00:00:00Z"), nil)
		y := withOffers(a.Offers, at("2026-12-20T00:00:01Z"), nil)
		if hexOf(x) == hexOf(y) {
			t.Error("a second does not change the hash")
		}
	})
}

func TestValidateOfferDates(t *testing.T) {
	cases := []struct {
		name     string
		offers   []Offer
		from, to *time.Time
		want     map[string]string // nil = valid
	}{
		{name: "offer without dates", offers: []Offer{{id1, 100}}},
		{name: "both dates", offers: []Offer{{id1, 100}}, from: at("2026-12-20T00:00:00Z"), to: at("2026-12-21T00:00:00Z")},
		{name: "only from", offers: []Offer{{id1, 100}}, from: at("2026-12-20T00:00:00Z")},
		{name: "only to", offers: []Offer{{id1, 100}}, to: at("2026-12-20T00:00:00Z")},
		{name: "to equals from", offers: []Offer{{id1, 100}}, from: at("2026-12-20T00:00:00Z"), to: at("2026-12-20T00:00:00Z"), want: map[string]string{"offer_valid_to": "offer_dates_invalid"}},
		{name: "to before from", offers: []Offer{{id1, 100}}, from: at("2026-12-21T00:00:00Z"), to: at("2026-12-20T00:00:00Z"), want: map[string]string{"offer_valid_to": "offer_dates_invalid"}},
		{name: "to is from within the same second", offers: []Offer{{id1, 100}}, from: at("2026-12-20T00:00:00Z"), to: ptr(at("2026-12-20T00:00:00Z").Add(900 * time.Millisecond)), want: map[string]string{"offer_valid_to": "offer_dates_invalid"}},
		{name: "dates without an offer", from: at("2026-12-20T00:00:00Z"), to: at("2026-12-21T00:00:00Z"), want: map[string]string{"offer_valid_from": "offer_dates_without_offer", "offer_valid_to": "offer_dates_without_offer"}},
		{name: "from without an offer", from: at("2026-12-20T00:00:00Z"), want: map[string]string{"offer_valid_from": "offer_dates_without_offer"}},
		{name: "year beyond RFC 3339", offers: []Offer{{id1, 100}}, to: ptr(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)), want: map[string]string{"offer_valid_to": "offer_dates_invalid"}},
		{name: "year before RFC 3339", offers: []Offer{{id1, 100}}, from: ptr(time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)), want: map[string]string{"offer_valid_from": "offer_dates_invalid"}},
		{name: "duplicate entry", offers: []Offer{{id2, 100}, {id1, 100}, {id2, 50}}, want: map[string]string{"offers[2].price_entry_id": "offer_duplicate"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			in.Offers, in.OfferValidFrom, in.OfferValidTo = c.offers, c.from, c.to
			_, err := Validate(in)
			f := fields(t, err)
			if len(f) != len(c.want) {
				t.Fatalf("errors %v, want %v", f, c.want)
			}
			for k, v := range c.want {
				if f[k] != v {
					t.Errorf("errors %v, want %v", f, c.want)
				}
			}
		})
	}

	t.Run("offers are sorted and times are UTC to the second", func(t *testing.T) {
		in := base()
		from := at("2026-12-20T05:30:00.987+05:30")
		in.Offers, in.OfferValidFrom = []Offer{{id3, 3}, {id1, 1}, {id2, 2}}, from
		got, err := Validate(in)
		if err != nil {
			t.Fatal(err)
		}
		if got.Offers[0].PriceEntryID != id1 || got.Offers[1].PriceEntryID != id2 || got.Offers[2].PriceEntryID != id3 {
			t.Errorf("offers not sorted: %v", got.Offers)
		}
		if got.OfferValidFrom == nil || got.OfferValidFrom.Location() != time.UTC || got.OfferValidFrom.Nanosecond() != 0 || got.OfferValidFrom.Format(time.RFC3339) != "2026-12-20T00:00:00Z" {
			t.Errorf("from = %v", got.OfferValidFrom)
		}
		if in.Offers[0].PriceEntryID != id3 || in.OfferValidFrom != from || from.Nanosecond() == 0 {
			t.Error("the input was modified")
		}
		if got.OfferValidTo != nil {
			t.Error("an absent date became set")
		}
	})
	t.Run("offers are never nil", func(t *testing.T) {
		got, err := Validate(base())
		if err != nil || got.Offers == nil || len(got.Offers) != 0 {
			t.Errorf("offers %#v, err %v", got.Offers, err)
		}
	})
}

func ptr[T any](v T) *T { return &v }

func TestValidateOffers(t *testing.T) {
	entries := map[uuid.UUID]int64{id1: 12000, id2: 15000}
	cases := []struct {
		name   string
		mode   string
		offers []Offer
		want   map[string]string // nil = valid
	}{
		{name: "no offers", mode: "single"},
		{name: "one offer below the price", mode: "single", offers: []Offer{{id1, 9900}}},
		{name: "an offer on each entry", mode: "multiple", offers: []Offer{{id1, 1}, {id2, 14999}}},
		{name: "one paisa below", mode: "single", offers: []Offer{{id1, 11999}}},
		{name: "equal to the price", mode: "single", offers: []Offer{{id1, 12000}}, want: map[string]string{"offers[0].amount_paise": "offer_not_below_price"}},
		{name: "above the price", mode: "single", offers: []Offer{{id1, 12001}}, want: map[string]string{"offers[0].amount_paise": "offer_not_below_price"}},
		{name: "zero", mode: "single", offers: []Offer{{id1, 0}}, want: map[string]string{"offers[0].amount_paise": "offer_amount_invalid"}},
		{name: "negative", mode: "single", offers: []Offer{{id1, -5}}, want: map[string]string{"offers[0].amount_paise": "offer_amount_invalid"}},
		{name: "entry of another item", mode: "single", offers: []Offer{{id3, 100}}, want: map[string]string{"offers[0].price_entry_id": "offer_entry_unknown"}},
		{name: "entry is the nil UUID", mode: "single", offers: []Offer{{uuid.Nil, 100}}, want: map[string]string{"offers[0].price_entry_id": "offer_entry_unknown"}},
		{name: "several errors, by index", mode: "multiple", offers: []Offer{{id1, 100}, {id3, 100}, {id2, 15000}},
			want: map[string]string{"offers[1].price_entry_id": "offer_entry_unknown", "offers[2].amount_paise": "offer_not_below_price"}},
		{name: "price on request", mode: "on_request", offers: []Offer{{id1, 100}}, want: map[string]string{"offers": "offers_not_allowed"}},
		{name: "price on request without offers", mode: "on_request"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			in.Offers = c.offers
			err := ValidateOffers(in, entries, c.mode)
			f := fields(t, err)
			if len(f) != len(c.want) {
				t.Fatalf("errors %v, want %v", f, c.want)
			}
			for k, v := range c.want {
				if f[k] != v {
					t.Errorf("errors %v, want %v", f, c.want)
				}
			}
		})
	}

	t.Run("reordered entries keep each offer on its entry", func(t *testing.T) {
		// The entries swap positions and amounts in the item; the offers are
		// keyed on IDs, so the check follows the entry, not the position.
		in := base()
		in.Offers = []Offer{{id1, 11000}, {id2, 14000}}
		swapped := map[uuid.UUID]int64{id2: 15000, id1: 12000}
		if err := ValidateOffers(in, swapped, "multiple"); err != nil {
			t.Fatalf("unexpected error %v", err)
		}
		// An amount that was below the other entry's price is checked against its own.
		in.Offers = []Offer{{id1, 13000}}
		if f := fields(t, ValidateOffers(in, swapped, "multiple")); f["offers[0].amount_paise"] != "offer_not_below_price" {
			t.Errorf("errors %v", f)
		}
	})
}

func TestDietaryChanged(t *testing.T) {
	approved := func(mutate func(c *ItemContent)) *ItemContent {
		c := golden()
		if mutate != nil {
			mutate(&c)
		}
		return &c
	}
	cases := []struct {
		name     string
		approved *ItemContent
		mutate   func(c *ItemContent)
		want     bool
	}{
		{name: "no approved revision, only Jain-friendly", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea", DietaryClass: "veg", JainFriendly: true} }, want: true},
		{name: "no approved revision, only vegan", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea", Vegan: true} }, want: true},
		{name: "no approved revision, only a class", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea", DietaryClass: "veg"} }, want: true},
		{name: "no approved revision, only allergen codes", approved: nil, mutate: func(c *ItemContent) {
			*c = ItemContent{NameEN: "Tea", AllergenState: "contains", AllergenCodes: []string{"milk"}}
		}, want: true},
		{name: "no approved revision, none confirmed", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea", AllergenState: "none_confirmed"} }, want: true},
		{name: "no approved revision, empty dietary data", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea"} }, want: false},
		{name: "no approved revision, not_provided spelled out", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea", AllergenState: "not_provided"} }, want: false},
		{name: "no approved revision, offers and prices only", approved: nil, mutate: func(c *ItemContent) { *c = ItemContent{NameEN: "Tea", Offers: []Offer{{id1, 5}}} }, want: false},
		{name: "same content", approved: approved(nil), mutate: func(c *ItemContent) {}, want: false},
		{name: "codes reordered", approved: approved(nil), mutate: func(c *ItemContent) { c.AllergenCodes = []string{"gluten_cereals", "milk"} }, want: false},
		{name: "name change only", approved: approved(nil), mutate: func(c *ItemContent) { c.NameEN = "Plain Dosa" }, want: false},
		{name: "description, portion, ingredients only", approved: approved(nil), mutate: func(c *ItemContent) {
			c.DescriptionEN, c.PortionEN, c.IngredientsEN = "x", "y", []string{"z"}
		}, want: false},
		{name: "offer only", approved: approved(nil), mutate: func(c *ItemContent) { c.Offers, c.OfferValidFrom = []Offer{{id1, 5}}, at("2026-12-20T00:00:00Z") }, want: false},
		{name: "contains to none confirmed", approved: approved(nil), mutate: func(c *ItemContent) { c.AllergenState, c.AllergenCodes = "none_confirmed", nil }, want: true},
		{name: "contains to not provided", approved: approved(nil), mutate: func(c *ItemContent) { c.AllergenState, c.AllergenCodes = "not_provided", nil }, want: true},
		{name: "one code added", approved: approved(nil), mutate: func(c *ItemContent) { c.AllergenCodes = []string{"milk", "gluten_cereals", "eggs"} }, want: true},
		{name: "one code swapped", approved: approved(nil), mutate: func(c *ItemContent) { c.AllergenCodes = []string{"milk", "eggs"} }, want: true},
		{name: "class changed", approved: approved(nil), mutate: func(c *ItemContent) { c.DietaryClass = "non_veg" }, want: true},
		{name: "class cleared", approved: approved(nil), mutate: func(c *ItemContent) { c.DietaryClass = "" }, want: true},
		{name: "Jain-friendly set", approved: approved(nil), mutate: func(c *ItemContent) { c.JainFriendly = true }, want: true},
		{name: "vegan set", approved: approved(nil), mutate: func(c *ItemContent) { c.Vegan = true }, want: true},
		{name: "Jain-friendly cleared", approved: approved(func(c *ItemContent) { c.JainFriendly = true }), mutate: func(c *ItemContent) { c.JainFriendly = false }, want: true},
		{name: "empty state equals not provided", approved: approved(func(c *ItemContent) { c.AllergenState, c.AllergenCodes = "not_provided", nil }), mutate: func(c *ItemContent) { c.AllergenState, c.AllergenCodes = "", nil }, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := golden()
			c.mutate(&in)
			if got := DietaryChanged(c.approved, in); got != c.want {
				t.Errorf("DietaryChanged = %v, want %v", got, c.want)
			}
		})
	}
}

func TestChangedFieldsOffers(t *testing.T) {
	a := golden()
	a.Offers = []Offer{{id1, 100}, {id2, 200}}
	cases := []struct {
		name   string
		mutate func(c *ItemContent)
		want   []string
	}{
		{name: "same offers in another order", mutate: func(c *ItemContent) { c.Offers = []Offer{{id2, 200}, {id1, 100}} }, want: nil},
		{name: "amount", mutate: func(c *ItemContent) { c.Offers = []Offer{{id1, 101}, {id2, 200}} }, want: []string{"offers"}},
		{name: "offer removed", mutate: func(c *ItemContent) { c.Offers = []Offer{{id1, 100}} }, want: []string{"offers"}},
		{name: "from set", mutate: func(c *ItemContent) { c.OfferValidFrom = at("2026-12-20T00:00:00Z") }, want: []string{"offer_valid_from"}},
		{name: "to set", mutate: func(c *ItemContent) { c.OfferValidTo = at("2026-12-20T00:00:00Z") }, want: []string{"offer_valid_to"}},
		{name: "after allergen codes, in field order", mutate: func(c *ItemContent) {
			c.AllergenCodes, c.Offers, c.OfferValidFrom, c.OfferValidTo = []string{"milk"}, nil, at("2026-12-20T00:00:00Z"), at("2026-12-21T00:00:00Z")
		}, want: []string{"allergen_codes", "offers", "offer_valid_from", "offer_valid_to"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := a
			b.Offers = slices.Clone(a.Offers)
			c.mutate(&b)
			if got := ChangedFields(a, b); !slices.Equal(got, c.want) {
				t.Errorf("ChangedFields = %v, want %v", got, c.want)
			}
		})
	}
	t.Run("the same instant in two zones is no change", func(t *testing.T) {
		x, y := a, a
		x.OfferValidFrom, y.OfferValidFrom = at("2026-12-20T00:00:00Z"), at("2026-12-20T05:30:00+05:30")
		if got := ChangedFields(x, y); got != nil {
			t.Errorf("ChangedFields = %v", got)
		}
	})
}

// TestValidateOffersAsSent: every offer error names the row the client sent,
// whatever the order of the entry IDs (Task 2 parked item, Task 3 ruling 1).
func TestValidateOffersAsSent(t *testing.T) {
	entries := map[uuid.UUID]int64{id1: 12000, id2: 15000}
	cases := []struct {
		name string
		sent []Offer
		want map[string]string
	}{
		{name: "in entry order", sent: []Offer{{id1, 12000}, {id2, 100}}, want: map[string]string{"offers[0].amount_paise": "offer_not_below_price"}},
		{name: "out of entry order", sent: []Offer{{id2, 100}, {id1, 12000}}, want: map[string]string{"offers[1].amount_paise": "offer_not_below_price"}},
		{name: "unknown entry sent first", sent: []Offer{{id3, 100}, {id2, 15000}, {id1, 100}},
			want: map[string]string{"offers[0].price_entry_id": "offer_entry_unknown", "offers[1].amount_paise": "offer_not_below_price"}},
		{name: "valid, out of order", sent: []Offer{{id2, 100}, {id1, 100}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			in.Offers = slices.Clone(c.sent)
			validated, err := Validate(in)
			if err != nil {
				t.Fatal(err)
			}
			got := fields(t, ValidateOffersAsSent(c.sent, validated, entries, "multiple"))
			if len(got) != len(c.want) {
				t.Fatalf("errors %v, want %v", got, c.want)
			}
			for f, code := range c.want {
				if got[f] != code {
					t.Errorf("errors %v, want %v", got, c.want)
				}
			}
		})
	}
	// ValidateOffers alone numbers by the sorted position: the mapping is needed.
	in := base()
	in.Offers = []Offer{{id2, 100}, {id1, 12000}}
	validated, _ := Validate(in)
	if got := fields(t, ValidateOffers(validated, entries, "multiple")); got["offers[0].amount_paise"] != "offer_not_below_price" {
		t.Errorf("ValidateOffers numbers %v by the sorted position", got)
	}
	if err := ValidateOffersAsSent(nil, validated, entries, "on_request"); fields(t, err)["offers"] != "offers_not_allowed" {
		t.Errorf("price on request: %v", err)
	}
}

// TestPrefixedKeepsPlainErrors: an error of ValidateEvidence that is not a
// validation error is returned as it is, never read as "no field errors".
func TestPrefixedKeepsPlainErrors(t *testing.T) {
	errs := map[string]string{}
	plain := errors.New("a plain error")
	if err := prefixed(plain, errs); !errors.Is(err, plain) || len(errs) != 0 {
		t.Errorf("plain error: got %v, fields %v", err, errs)
	}
	if err := prefixed(apperr.Invalid("validation", map[string]string{"note": "note_invalid"}), errs); err != nil || errs["evidence.note"] != "note_invalid" {
		t.Errorf("validation error: got %v, fields %v", err, errs)
	}
	if err := prefixed(nil, errs); err != nil {
		t.Errorf("nil: %v", err)
	}
}
