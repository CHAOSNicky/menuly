package content_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/content"
)

func dietaryDish() content.ItemContent {
	return content.ItemContent{NameEN: "Masala Dosa", IngredientsEN: []string{"rice"}, DietaryClass: "veg", JainFriendly: true,
		AllergenState: content.AllergenContains, AllergenCodes: []string{"milk"}}
}

func plainDish() content.ItemContent {
	return content.ItemContent{NameEN: "Masala Dosa", AllergenState: content.AllergenNotProvided}
}

func TestDietaryState(t *testing.T) {
	conf := &content.Confirmation{By: uuid.New(), At: time.Now(), Via: content.ViaApp}
	noAllergens := plainDish()
	noAllergens.AllergenState = content.AllergenNoneConfirmed
	for name, c := range map[string]struct {
		content content.ItemContent
		conf    *content.Confirmation
		want    string
	}{
		"no details":            {plainDish(), nil, content.DietaryNone},
		"no details, confirmed": {plainDish(), conf, content.DietaryNone},
		"details":               {dietaryDish(), nil, content.DietaryNeeded},
		"details, confirmed":    {dietaryDish(), conf, content.DietaryConfirmed},
		"contains no allergens": {noAllergens, nil, content.DietaryNeeded},
	} {
		if got := content.DietaryState(c.content, c.conf); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestPublicDietaryHidesUnconfirmed(t *testing.T) {
	noAllergens := dietaryDish()
	noAllergens.AllergenState, noAllergens.AllergenCodes = content.AllergenNoneConfirmed, nil
	for name, c := range map[string]content.ItemContent{"contains": dietaryDish(), "contains no allergens": noAllergens} {
		got := content.PublicDietary(c, nil)
		if got.DietaryClass != "" || got.JainFriendly || got.Vegan || got.AllergenState != content.AllergenNotProvided || len(got.AllergenCodes) != 0 {
			t.Errorf("%s: unconfirmed details are public: %+v", name, got)
		}
		if got.NameEN != c.NameEN || !reflect.DeepEqual(got.IngredientsEN, c.IngredientsEN) {
			t.Errorf("%s: the other fields changed: %+v", name, got)
		}
		confirmed := content.PublicDietary(c, &content.Confirmation{By: uuid.New(), At: time.Now(), Via: content.ViaApp})
		if !reflect.DeepEqual(confirmed, c) {
			t.Errorf("%s: confirmed details are hidden: %+v", name, confirmed)
		}
	}
}

// A confirmation is for the exact version confirmed: a new version keeps it
// only when nothing but the offer changed.
func TestCarry(t *testing.T) {
	conf := &content.Confirmation{By: uuid.New(), At: time.Now(), Via: content.ViaApp}
	prior := dietaryDish()
	offer := dietaryDish()
	offer.Offers = []content.Offer{{PriceEntryID: uuid.New(), AmountPaise: 100}}
	now := time.Now()
	offer.OfferValidFrom = &now
	name, description, ingredients, portion, allergens := dietaryDish(), dietaryDish(), dietaryDish(), dietaryDish(), dietaryDish()
	name.NameEN = "Onion Dosa"
	description.DescriptionEN = "Crisp."
	ingredients.IngredientsEN = []string{"rice", "peanuts"}
	portion.PortionEN = "2 pieces"
	allergens.AllergenCodes = []string{"milk", "peanuts"}

	if content.Carry(&prior, conf, offer) != conf {
		t.Error("an offer change dropped the confirmation")
	}
	if content.Carry(&prior, conf, prior) != conf {
		t.Error("an unchanged version dropped the confirmation")
	}
	for what, next := range map[string]content.ItemContent{"name": name, "description": description, "ingredients": ingredients,
		"portion": portion, "allergens": allergens} {
		if content.Carry(&prior, conf, next) != nil {
			t.Errorf("a change of the %s kept the confirmation", what)
		}
	}
	if content.Carry(nil, conf, prior) != nil {
		t.Error("a first version was confirmed")
	}
}
