package content

import (
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	pairOne = uuid.MustParse("00000000-0000-7000-8000-0000000000d1")
	pairTwo = uuid.MustParse("00000000-0000-7000-8000-0000000000d2")
)

func withoutDetails() ItemContent {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return ItemContent{NameEN: "Masala Dosa", DescriptionEN: "Crisp & <golden>", PortionEN: "1 piece",
		IngredientsEN: []string{"Rice", "Urad dal"}, DietaryClass: "veg", JainFriendly: true, AllergenState: AllergenContains,
		AllergenCodes:  []string{"milk"},
		Offers:         []Offer{{PriceEntryID: uuid.MustParse("00000000-0000-7000-8000-0000000000e1"), AmountPaise: 6000}},
		OfferValidFrom: &from}
}

// The literal is the hash this content had before the details existed: a
// version approved then keeps its hash.
func TestHashOfOldContentUnchanged(t *testing.T) {
	const before = "44a662e69d8bc1ffbfb0c3a006bbf7bd44442a72bee446a23e7c8664e53a65c5"
	for name, c := range map[string]ItemContent{
		"no details": withoutDetails(),
		"an empty pair list": func() ItemContent {
			c := withoutDetails()
			c.PairsWith = []uuid.UUID{}
			return c
		}(),
	} {
		if h := Hash(c); hex.EncodeToString(h[:]) != before {
			t.Errorf("%s: hash %x, want %s", name, h, before)
		}
	}
}

func TestHashCoversEveryDetail(t *testing.T) {
	for field, set := range map[string]func(*ItemContent){
		"cook_minutes":  func(c *ItemContent) { c.CookMinutes = 20 },
		"spice_level":   func(c *ItemContent) { c.SpiceLevel = 3 },
		"serves_min":    func(c *ItemContent) { c.ServesMin = 1 },
		"serves_max":    func(c *ItemContent) { c.ServesMax = 2 },
		"calories_kcal": func(c *ItemContent) { c.CaloriesKcal = 350 },
		"highlight":     func(c *ItemContent) { c.Highlight = "top_pick" },
		"pairs_with":    func(c *ItemContent) { c.PairsWith = []uuid.UUID{pairOne} },
	} {
		c := withoutDetails()
		set(&c)
		if Hash(c) == Hash(withoutDetails()) {
			t.Errorf("%s is not hashed", field)
		}
		if got := ChangedFields(withoutDetails(), c); !slices.Equal(got, []string{field}) {
			t.Errorf("%s: changed fields %v", field, got)
		}
	}
	a, b := withoutDetails(), withoutDetails()
	a.PairsWith, b.PairsWith = []uuid.UUID{pairOne, pairTwo}, []uuid.UUID{pairTwo, pairOne}
	if Hash(a) == Hash(b) || !slices.Equal(ChangedFields(a, b), []string{"pairs_with"}) {
		t.Errorf("the order of the pairs is content: %v", ChangedFields(a, b))
	}
}

func TestValidateDetails(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(*ItemContent)
		want map[string]string
	}{
		"all at the limits": {func(c *ItemContent) {
			c.CookMinutes, c.SpiceLevel, c.ServesMin, c.ServesMax, c.CaloriesKcal = 240, 5, 1, 50, 5000
			c.Highlight, c.PairsWith = "bestseller", []uuid.UUID{pairOne, pairTwo}
		}, nil},
		"too high": {func(c *ItemContent) {
			c.CookMinutes, c.SpiceLevel, c.ServesMin, c.ServesMax, c.CaloriesKcal = 241, 6, 51, 51, 5001
		}, map[string]string{"cook_minutes": "out_of_range", "spice_level": "out_of_range", "serves_min": "out_of_range",
			"serves_max": "out_of_range", "calories_kcal": "out_of_range"}},
		"negative": {func(c *ItemContent) { c.CookMinutes, c.ServesMax = -1, -1 },
			map[string]string{"cook_minutes": "out_of_range", "serves_max": "out_of_range"}},
		"serves the wrong way round": {func(c *ItemContent) { c.ServesMin, c.ServesMax = 4, 2 },
			map[string]string{"serves_max": "serves_order"}},
		"another mark": {func(c *ItemContent) { c.Highlight = "new" }, map[string]string{"highlight": "highlight_invalid"}},
		"four pairs": {func(c *ItemContent) { c.PairsWith = []uuid.UUID{pairOne, pairTwo, uuid.New(), uuid.New()} },
			map[string]string{"pairs_with": "too_many"}},
		"a pair twice": {func(c *ItemContent) { c.PairsWith = []uuid.UUID{pairOne, pairOne} },
			map[string]string{"pairs_with[1]": "duplicate"}},
	} {
		c := ItemContent{NameEN: "Idli"}
		tc.set(&c)
		_, err := Validate(c)
		got := fields(t, err)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
			continue
		}
		for field, code := range tc.want {
			if got[field] != code {
				t.Errorf("%s: %v, want %v", name, got, tc.want)
				break
			}
		}
	}
	// One end of "serves" alone means exactly that many.
	for _, c := range []ItemContent{{NameEN: "Idli", ServesMin: 2}, {NameEN: "Idli", ServesMax: 2}} {
		got, err := Validate(c)
		if err != nil || got.ServesMin != 2 || got.ServesMax != 2 {
			t.Errorf("serves %d to %d (%v), want 2 to 2", got.ServesMin, got.ServesMax, err)
		}
	}
}

// Whatever numbers and mark arrive, accepted details are within their limits
// and validating them again changes nothing.
func FuzzValidateDetails(f *testing.F) {
	f.Add(int16(0), int16(0), int16(0), int16(0), int32(0), "")
	f.Add(int16(241), int16(6), int16(4), int16(2), int32(5001), "new")
	f.Add(int16(-1), int16(-32768), int16(2), int16(0), int32(-5000), "top_pick")
	f.Fuzz(func(t *testing.T, cook, spice, lo, hi int16, kcal int32, mark string) {
		got, err := Validate(ItemContent{NameEN: "Idli", CookMinutes: cook, SpiceLevel: spice, ServesMin: lo, ServesMax: hi,
			CaloriesKcal: kcal, Highlight: mark})
		if err != nil {
			return
		}
		if got.CookMinutes < 0 || got.CookMinutes > MaxCookMinutes || got.SpiceLevel < 0 || got.SpiceLevel > MaxSpiceLevel ||
			got.ServesMin < 0 || got.ServesMax > MaxServes || got.ServesMin > got.ServesMax || (got.ServesMin == 0) != (got.ServesMax == 0) ||
			got.CaloriesKcal < 0 || got.CaloriesKcal > MaxCalories ||
			(got.Highlight != "" && got.Highlight != HighlightBestseller && got.Highlight != HighlightTopPick) {
			t.Fatalf("accepted %+v", got)
		}
		again, err := Validate(got)
		if err != nil || Hash(again) != Hash(got) {
			t.Fatalf("not stable: %+v then %+v (%v)", got, again, err)
		}
	})
}
