package menuimport

import (
	"slices"
	"testing"
)

// sure is a printed text the provider is sure of, at a place on the page.
func sure(text string) Field {
	return Field{Text: text, Confidence: 1, Box: &[4]float64{0.1, 0.1, 0.5, 0.2}}
}

func en(text string) map[string]Field { return map[string]Field{"en": sure(text)} }

func dish(name, prices string) PageItem {
	it := PageItem{Names: en(name), Descriptions: map[string]Field{}}
	if prices != "" {
		it.Prices = sure(prices)
	}
	return it
}

func text(r draftRow, field, locale string) string {
	for _, t := range r.texts {
		if t.field == field && t.locale == locale {
			return t.text
		}
	}
	return ""
}

func TestHoursNotInCategoryName(t *testing.T) {
	for printed, want := range map[string]string{
		"Breakfast 07:00 AM - 11:00 AM":          "Breakfast",
		"Breakfast (7 AM to 11 AM)":              "Breakfast",
		"नाश्ता (सुबह 08:00 - दोपहर 11:30)":      "नाश्ता",
		"थाली और भोजन (दोपहर 12:00 - रात 11:00)": "थाली और भोजन",
		"Thali (Special)":       "Thali (Special)",
		"Snacks | 4.30pm–7pm":   "Snacks",
		"Meals [12:00 - 15:30]": "Meals",
		"Combo 2 - 3":           "Combo 2 - 3",
		"24 Hours":              "24 Hours",
	} {
		got := draftPage(PageResult{Categories: []PageCategory{{Names: en(printed), Items: []PageItem{dish("Idli", "40")}}}}, labels)
		if name := text(got[0].row, "name", "en"); name != want {
			t.Errorf("%q: %q, want %q", printed, name, want)
		}
	}
}

func TestExtraIsNotADish(t *testing.T) {
	burger := dish("Burger", "120")
	burger.Descriptions = en("With salad")
	got := draftPage(PageResult{Categories: []PageCategory{{Names: en("Burgers"), Items: []PageItem{
		burger, dish("Add Grilled Chicken +3.00", ""), dish("Extra cheese", "+30"), dish("Extra Spicy Wings", "200"),
	}}}}, labels)
	if len(got) != 1 || len(got[0].items) != 2 {
		t.Fatalf("%+v", got)
	}
	first := got[0].items[0]
	if d := text(first, "description", "en"); d != "With salad. Add Grilled Chicken +3.00. Extra cheese +30" {
		t.Errorf("description %q", d)
	}
	if !slices.Contains(first.flags, "price_unclear") || len(first.prices) != 1 {
		t.Errorf("flags %v, prices %v", first.flags, first.prices)
	}
	if name := text(got[0].items[1], "name", "en"); name != "Extra Spicy Wings" {
		t.Errorf("a dish that is not an extra became %q", name)
	}
}

func TestHeadingAndTaxNoteAreNotDishes(t *testing.T) {
	got := draftPage(PageResult{Categories: []PageCategory{
		{Names: en("Test Cafe - taste of home")},
		{Names: en("Drinks"), Items: []PageItem{dish("Tea", "20"), dish("GST 5% extra", ""), dish("All taxes included", "")}},
	}}, labels)
	if len(got) != 1 || len(got[0].items) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestDraftFlags(t *testing.T) {
	kannada := PageItem{Names: map[string]Field{"kn": sure("ದೋಸೆ")}, Descriptions: map[string]Field{}, Prices: sure("40")}
	unplaced := PageItem{Names: en("Vada"), Descriptions: map[string]Field{}}
	got := draftPage(PageResult{Categories: []PageCategory{
		{Names: map[string]Field{}, Items: []PageItem{kannada}},
		{Names: map[string]Field{"en": {Text: "Tiffin", Confidence: 0.99}}, Items: []PageItem{unplaced}},
		{Names: en("Sweets"), Items: []PageItem{dish("Laddu", "Half 1 / Full 2")}},
	}}, labels)
	if !got[0].continues || !got[0].row.has("category_unsure") {
		t.Errorf("a first section without a name: %+v", got[0])
	}
	if !got[1].row.has("category_unsure") || got[1].continues {
		t.Error("a heading with no place on the page is not marked")
	}
	if got[2].row.has("category_unsure") {
		t.Error("a clear heading is marked")
	}
	k := got[0].items[0]
	if !k.has("indic_text") || !k.has("no_english") || k.has("price_missing") {
		t.Errorf("Kannada only: %v", k.flags)
	}
	if v := got[1].items[0]; !v.has("price_missing") || v.priceMode != "listed" {
		t.Errorf("no price: %v %q", v.flags, v.priceMode)
	}
	if l := got[2].items[0]; !l.has("several_prices") || l.prices[0].LabelCode != "half" {
		t.Errorf("two prices: %v %v", l.flags, l.prices)
	}
}

func TestCustomPriceLabelIsAText(t *testing.T) {
	got := draftPage(PageResult{Categories: []PageCategory{{Names: en("Roti"),
		Items: []PageItem{dish("Tandoori Roti (Plain / Butter)", "₹30 / ₹35")}}}}, labels)
	it := got[0].items[0]
	var custom []string
	for _, x := range it.texts {
		if x.field == "price_label" {
			custom = append(custom, x.text)
			if x.locale != "en" || x.position != len(custom)-1 {
				t.Errorf("label %+v", x)
			}
		}
	}
	if !slices.Equal(custom, []string{"Plain", "Butter"}) {
		t.Errorf("labels %v", custom)
	}
}

// A short note printed with a name stays in the name, in every language; only
// longer text that describes the dish is a description (founder, 2026-12-23).
func TestBracketNoteStaysInName(t *testing.T) {
	roti := PageItem{
		Names:        map[string]Field{"kn": sure("ರೊಟ್ಟಿ")},
		Descriptions: map[string]Field{"kn": sure("(ಸಾದಾ / ಬೆಣ್ಣೆ)")},
		Prices:       sure("₹15 / ₹20"),
	}
	idli := dish("Idli", "30")
	idli.Descriptions = en("(2 pieces)")
	soup := dish("Soup", "60")
	soup.Descriptions = en("(Creamy roasted tomato soup with fresh basil and croutons)")
	salad := dish("Salad (Half)", "90")
	salad.Descriptions = en("Romaine lettuce, parmesan")

	got := draftPage(PageResult{Categories: []PageCategory{{Names: en("Food"),
		Items: []PageItem{roti, idli, soup, salad}}}}, labels)[0].items

	for i, want := range []struct{ locale, name, description string }{
		{"kn", "ರೊಟ್ಟಿ (ಸಾದಾ / ಬೆಣ್ಣೆ)", ""},
		{"en", "Idli (2 pieces)", ""},
		{"en", "Soup", "(Creamy roasted tomato soup with fresh basil and croutons)"},
		{"en", "Salad (Half)", "Romaine lettuce, parmesan"},
	} {
		name, description := text(got[i], "name", want.locale), text(got[i], "description", want.locale)
		if name != want.name || description != want.description {
			t.Errorf("%d: %q, %q; want %q, %q", i, name, description, want.name, want.description)
		}
	}
	if got[0].has(flagPriceUnclear) || len(got[0].prices) != 2 {
		t.Errorf("the note's words should label the prices: %+v %v", got[0].prices, got[0].flags)
	}
}

// An add-on read together with the price is no price of the dish.
func TestExtraInsidePriceIsKeptInDescription(t *testing.T) {
	salad := dish("Caesar Salad", "₹190 (Add Grilled Chicken ..... +₹60)")
	salad.Descriptions = en("Romaine lettuce, parmesan")
	got := draftPage(PageResult{Categories: []PageCategory{{Names: en("Salads"), Items: []PageItem{salad}}}}, labels)[0].items[0]

	if len(got.prices) != 1 || got.prices[0].AmountPaise != 19000 || got.pricePrinted != "₹190" {
		t.Errorf("prices %+v, printed %q", got.prices, got.pricePrinted)
	}
	want := "Romaine lettuce, parmesan. Add Grilled Chicken ..... +₹60"
	if d := text(got, "description", "en"); d != want || !got.has(flagPriceUnclear) {
		t.Errorf("%q %v, want %q and a mark", d, got.flags, want)
	}
}
