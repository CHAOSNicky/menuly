package content

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"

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
	f.Add("Masala Dosa", "Crisp", "2 pieces", "Rice", "veg", true, false, "contains", "milk", "eggs")
	f.Add("", "", "", "", "x", true, true, "maybe", "lupin", "")
	f.Add(strings.Repeat("ಅ", 101), strings.Repeat("a", 501), "a\nb", "a\xff", "egg", false, true, "contains", "eggs", "eggs")
	f.Add(" Tea ", "", "", " Tea", "", false, false, "none_confirmed", "milk", "")
	f.Fuzz(func(t *testing.T, name, desc, portion, ingredient, class string, jain, vegan bool, state, code1, code2 string) {
		in := ItemContent{NameEN: name, DescriptionEN: desc, PortionEN: portion, IngredientsEN: []string{ingredient, strings.ToUpper(ingredient)},
			DietaryClass: class, JainFriendly: jain, Vegan: vegan, AllergenState: state, AllergenCodes: []string{code1, code2}}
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
		// Validating what passed changes nothing, and the hash is stable.
		again, err := Validate(got)
		if err != nil || len(ChangedFields(got, again)) != 0 || Hash(got) != Hash(again) {
			t.Errorf("revalidating changed the content: %v", err)
		}
	})
}
