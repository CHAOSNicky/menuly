package publishing_test

// The public answer: only the allowed fields, and small enough (QR-4).

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

var update = flag.Bool("update", false, "write the golden files again")

// fixedID is a readable ID for golden files.
func fixedID(n int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("00000000-0000-7000-8000-%012d", n))
}

func ptr[T any](v T) *T { return &v }

// fullPreview fills every field of a preview, and the pictures it names.
func fullPreview() (content.Preview, map[uuid.UUID]publishing.Picture) {
	logo, cover, photo := fixedID(1), fixedID(2), fixedID(3)
	dosa, coffee := fixedID(10), fixedID(11)
	both := content.Words{"en": "Half", "kn": "ಅರ್ಧ"}
	return content.Preview{
		Template: "blossom", MainColour: "#2f5d3a", AccentColour: "#aa3300", Effects: true, Logo: &logo, Cover: &cover,
		GoogleRating: "4.6", GoogleReviews: 120,
		Name: content.Words{"en": "Idli House", "kn": "ಇಡ್ಲಿ ಮನೆ"}, Slogan: content.Words{"en": "Hot"}, Description: nil,
		Languages: []string{"en", "kn"}, Locality: ptr("Indiranagar"), City: ptr("Bengaluru"), TaxDisplay: "inclusive",
		Categories: []content.PreviewCategory{{ID: fixedID(20), Names: content.Words{"en": "Tiffin"}, Dishes: []content.PreviewDish{
			{
				ID: dosa, Names: content.Words{"en": "Masala Dosa"}, Descriptions: content.Words{"en": "Crisp"},
				Portions: content.Words{"en": "1 piece"}, Ingredients: []content.Words{{"en": "Rice"}}, Photo: &photo,
				Available: true, DietaryClass: ptr("veg"), JainFriendly: true, Vegan: false, AllergenState: "contains",
				AllergenCodes: []string{"milk"}, CookMinutes: ptr(int16(10)), SpiceLevel: ptr(int16(2)), ServesMin: ptr(int16(1)),
				ServesMax: ptr(int16(2)), CaloriesKcal: ptr(int32(350)), Highlight: ptr("bestseller"),
				PairsWith: []uuid.UUID{coffee, fixedID(99)}, // the second is not on the menu
				Prices:    []content.PreviewPrice{{ID: fixedID(30), Label: both, AmountPaise: 12000, OfferPaise: ptr(int64(9900))}},
			},
			{
				ID: coffee, Names: content.Words{"en": "Filter Coffee"}, Ingredients: []content.Words{}, Available: false,
				AllergenState: "not_provided", AllergenCodes: []string{}, Prices: []content.PreviewPrice{}, PairsWith: []uuid.UUID{},
			},
		}}},
		Words: map[string]map[string]content.Words{
			// Only the codes a dish of the menu has are public.
			"dietary":           {"veg": {"en": "Vegetarian"}, "egg": {"en": "Egg"}},
			"dietary_attribute": {"jain_friendly": {"en": "Jain-friendly"}, "vegan": {"en": "Vegan"}},
			"allergen":          {"milk": {"en": "Milk"}, "eggs": {"en": "Eggs"}},
			"price_label":       {"half": both},
		},
	}, map[uuid.UUID]publishing.Picture{
		logo:  {Name: strings.Repeat("a", 32), Widths: []int{96, 192}, Width: 192, Height: 192},
		cover: {Name: strings.Repeat("b", 32), Widths: []int{640, 1280}, Width: 1280, Height: 720},
		photo: {Name: strings.Repeat("c", 32), Widths: []int{320, 640}, Width: 640, Height: 480},
	}
}

// TestDocumentHoldsOnlyAllowedFields: the public answer is exactly what the
// golden file shows, and the schema refuses anything else at any depth.
func TestDocumentHoldsOnlyAllowedFields(t *testing.T) {
	p, pictures := fullPreview()
	doc, err := publishing.Build(p, pictures)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	const golden = "testdata/document.golden.json"
	if *update {
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("document:\n%s\nwant:\n%s", got, want)
	}
	if err := publishing.Validate(want); err != nil {
		t.Errorf("the golden document fails the schema: %v", err)
	}

	// Each path is an object of the document that takes one more field.
	paths := [][]any{{}, {"logo"}, {"name"}, {"price_labels"}, {"price_labels", "Half"}, {"words"}, {"words", "dietary"},
		{"words", "dietary", "veg"},
		{"categories", 0}, {"categories", 0, "names"}, {"categories", 0, "dishes", 0},
		{"categories", 0, "dishes", 0, "photo"}, {"categories", 0, "dishes", 0, "prices", 0}}
	for _, path := range paths {
		var tree any
		if err := json.Unmarshal(want, &tree); err != nil {
			t.Fatal(err)
		}
		node := tree
		for _, step := range path {
			switch s := step.(type) {
			case string:
				node = node.(map[string]any)[s]
			case int:
				node = node.([]any)[s]
			}
		}
		node.(map[string]any)["source_asset_id"] = "x"
		changed, err := json.Marshal(tree)
		if err != nil {
			t.Fatal(err)
		}
		// price_labels and words.<kind> are keyed by name, so only a value that is no
		// set of words fails there.
		if err := publishing.Validate(changed); err == nil {
			t.Errorf("a field added at %v passes the schema", path)
		}
	}
}

// A label stands once in the document; two that share their English and differ
// elsewhere keep their own words.
func TestBuildListsEachPriceLabelOnce(t *testing.T) {
	p, pictures := fullPreview()
	own := content.Words{"en": "Half", "kn": "ಅರೆ"}
	p.Categories[0].Dishes[1].Prices = []content.PreviewPrice{
		{ID: fixedID(31), Label: content.Words{"en": "Half", "kn": "ಅರ್ಧ"}, AmountPaise: 100},
		{ID: fixedID(32), Label: own, AmountPaise: 200},
		{ID: fixedID(33), Label: own, AmountPaise: 300},
		{ID: fixedID(34), AmountPaise: 400},
	}
	doc, err := publishing.Build(p, pictures)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.PriceLabels) != 2 || doc.PriceLabels["Half"]["kn"] != "ಅರ್ಧ" || doc.PriceLabels["Half (2)"]["kn"] != "ಅರೆ" {
		t.Errorf("labels %v", doc.PriceLabels)
	}
	var names []string
	for _, price := range doc.Categories[0].Dishes[1].Prices {
		name := ""
		if price.Label != nil {
			name = *price.Label
		}
		names = append(names, name)
	}
	if want := []string{"Half", "Half (2)", "Half (2)", ""}; !slices.Equal(names, want) {
		t.Errorf("prices name %q, want %q", names, want)
	}
}

func TestBuildFailsWithoutAPicture(t *testing.T) {
	for _, missing := range []int{1, 2, 3} {
		p, pictures := fullPreview()
		delete(pictures, fixedID(missing))
		if _, err := publishing.Build(p, pictures); err == nil {
			t.Errorf("picture %d missing and the document was built", missing)
		}
	}
}

func TestBuildRefusesAValueOutsideTheSchema(t *testing.T) {
	p, pictures := fullPreview()
	p.TaxDisplay = "bogus"
	if _, err := publishing.Build(p, pictures); err == nil {
		t.Error("built with an unknown tax display")
	}
}

// menuWords are words of real menus, so that the text compresses as a menu's
// does.
var menuWords = map[string][]string{
	"en": strings.Fields(`masala dosa idli vada sambar chutney paneer butter naan roti rice biryani curry crisp soft fried
		steamed spiced served with fresh coconut onion tomato potato lentil crepe cake sweet tangy rich creamy ghee roast
		plain special mini combo meals thali soup salad fry gravy tikka kebab chicken mutton fish egg prawn mushroom cauliflower
		spinach peas corn cheese garlic ginger pepper chilli mint coriander cumin mustard tamarind jaggery cardamom saffron
		almond cashew raisin yoghurt milk lassi coffee tea juice lime mango banana payasam halwa kheer ladoo jamun house style
		village country tandoor wheat flour semolina vermicelli noodles fried pickle papad`),
	"kn": strings.Fields(`ಮಸಾಲೆ ದೋಸೆ ಇಡ್ಲಿ ವಡೆ ಸಾಂಬಾರ್ ಚಟ್ನಿ ಪನೀರ್ ಬೆಣ್ಣೆ ನಾನ್ ರೊಟ್ಟಿ ಅನ್ನ ಬಿರಿಯಾನಿ ಸಾರು ಗರಿಗರಿ ಮೃದು ಕರಿದ ಹಬೆಯಲ್ಲಿ ಬೇಯಿಸಿದ
		ಖಾರದ ಜೊತೆ ಬಡಿಸಲಾಗುತ್ತದೆ ತಾಜಾ ತೆಂಗಿನಕಾಯಿ ಈರುಳ್ಳಿ ಟೊಮೆಟೊ ಆಲೂಗಡ್ಡೆ ಬೇಳೆ ಸಿಹಿ ಹುಳಿ ತುಪ್ಪ ಹುರಿದ ಸಾದಾ ವಿಶೇಷ ಸಣ್ಣ ಊಟ
		ಸೂಪ್ ಪಲ್ಯ ಕೋಳಿ ಮೀನು ಮೊಟ್ಟೆ ಅಣಬೆ ಹೂಕೋಸು ಪಾಲಕ್ ಬಟಾಣಿ ಜೋಳ ಚೀಸ್ ಬೆಳ್ಳುಳ್ಳಿ ಶುಂಠಿ ಮೆಣಸು ಪುದೀನ ಕೊತ್ತಂಬರಿ ಜೀರಿಗೆ
		ಸಾಸಿವೆ ಹುಣಸೆ ಬೆಲ್ಲ ಏಲಕ್ಕಿ ಬಾದಾಮಿ ಗೋಡಂಬಿ ದ್ರಾಕ್ಷಿ ಮೊಸರು ಹಾಲು ಕಾಫಿ ಚಹಾ ನಿಂಬೆ ಮಾವು ಬಾಳೆ ಪಾಯಸ ಹಲ್ವಾ ಗೋಧಿ ರವೆ
		ಶಾವಿಗೆ ಉಪ್ಪಿನಕಾಯಿ ಹಪ್ಪಳ ಮನೆ ಶೈಲಿಯ ಹಳ್ಳಿ`),
	"hi": strings.Fields(`मसाला डोसा इडली वड़ा सांभर चटनी पनीर मक्खन नान रोटी चावल बिरयानी करी कुरकुरा नरम तला भाप में पका
		मसालेदार के साथ परोसा जाता है ताज़ा नारियल प्याज़ टमाटर आलू दाल मीठा खट्टा घी भुना सादा खास छोटा भोजन थाली सूप सलाद
		ग्रेवी टिक्का कबाब चिकन मटन मछली अंडा झींगा मशरूम गोभी पालक मटर मकई चीज़ लहसुन अदरक काली मिर्च पुदीना धनिया जीरा
		सरसों इमली गुड़ इलायची केसर बादाम काजू किशमिश दही दूध लस्सी कॉफ़ी चाय नींबू आम केला खीर हलवा लड्डू गेहूं सूजी
		सेवई अचार पापड़ घर शैली गांव तंदूरी`),
	"ta": strings.Fields(`மசாலா தோசை இட்லி வடை சாம்பார் சட்னி பனீர் வெண்ணெய் நான் ரொட்டி சாதம் பிரியாணி குழம்பு மொறுமொறு மென்மையான பொரித்த
		ஆவியில் வேகவைத்த காரமான உடன் பரிமாறப்படும் புதிய தேங்காய் வெங்காயம் தக்காளி உருளைக்கிழங்கு பருப்பு இனிப்பு புளிப்பு நெய்
		வறுத்த சாதா சிறப்பு சிறிய சாப்பாடு சூப் பொரியல் கோழி மீன் முட்டை காளான் காலிஃபிளவர் கீரை பட்டாணி சோளம் சீஸ் பூண்டு இஞ்சி
		மிளகு புதினா கொத்தமல்லி சீரகம் கடுகு புளி வெல்லம் ஏலக்காய் பாதாம் முந்திரி திராட்சை தயிர் பால் காபி தேநீர் எலுமிச்சை
		மாம்பழம் வாழை பாயசம் அல்வா கோதுமை ரவை சேமியா ஊறுகாய் அப்பளம் வீட்டு பாணி கிராமத்து`),
}

// words makes a text of n words of the language.
func words(r *rand.Rand, locale string, n int) string {
	out := make([]string, n)
	for i := range out {
		out[i] = menuWords[locale][r.IntN(len(menuWords[locale]))]
	}
	return strings.Join(out, " ")
}

// seededWords is the vocabulary as the migrations seed it, every language
// reviewed (D-114): what PreviewOf hands to Build at most.
func seededWords(t *testing.T) map[string]map[string]content.Words {
	t.Helper()
	d := dbtest.New(t)
	rows, err := d.Admin.Query(context.Background(), `SELECT t.kind, t.code, l.locale, l.label
		FROM vocab_terms t JOIN vocab_labels l ON l.kind = t.kind AND l.code = t.code
		WHERE t.kind IN ('dietary', 'dietary_attribute', 'allergen', 'price_label') AND t.active
		ORDER BY t.kind, t.code, l.locale`)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]content.Words{}
	var kind, code, locale, label string
	if _, err := pgx.ForEachRow(rows, []any{&kind, &code, &locale, &label}, func() error {
		if out[kind] == nil {
			out[kind] = map[string]content.Words{}
		}
		if out[kind][code] == nil {
			out[kind][code] = content.Words{}
		}
		out[kind][code][locale] = label
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(out["allergen"]) == 0 || len(out["price_label"]) == 0 {
		t.Fatalf("no seeded vocabulary: %v", out)
	}
	return out
}

// text makes a text of about n characters of the language.
func text(r *rand.Rand, locale string, n int) string {
	out := words(r, locale, 1)
	for {
		next := out + " " + words(r, locale, 1)
		if utf8.RuneCountInString(next) > n {
			return out
		}
		out = next
	}
}

// bigPreview is a menu of n dishes in four languages: branding with everything,
// each dish with a photo, a description, four ingredients and two prices; a
// tenth of the descriptions near the limit of each language (500 characters of
// English, 750 of a translation), the others of 14 words.
func bigPreview(n int, vocabulary map[string]map[string]content.Words) (content.Preview, map[uuid.UUID]publishing.Picture) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: the same test menu every run, not a secret
	id := func() uuid.UUID {
		var u uuid.UUID
		binary.LittleEndian.PutUint64(u[:8], r.Uint64())
		binary.LittleEndian.PutUint64(u[8:], r.Uint64())
		return u
	}
	locales := []string{"en", "kn", "hi", "ta"}
	each := func(f func(locale string) string) content.Words {
		w := content.Words{}
		for _, l := range locales {
			w[l] = f(l)
		}
		return w
	}
	some := func(n int) content.Words { return each(func(l string) string { return words(r, l, n) }) }
	pictures := map[uuid.UUID]publishing.Picture{}
	picture := func(widths ...int) *uuid.UUID {
		asset := id()
		widest := widths[len(widths)-1]
		pictures[asset] = publishing.Picture{Name: strings.ReplaceAll(id().String(), "-", ""), Widths: widths,
			Width: widest, Height: widest * 3 / 4}
		return &asset
	}
	p := content.Preview{Template: "ember", MainColour: "#2f5d3a", AccentColour: "#aa3300", Effects: true,
		Logo: picture(96, 192, 384), Cover: picture(640, 1280), GoogleRating: "4.6", GoogleReviews: 1200,
		Name: some(3), Slogan: each(func(l string) string { return text(r, l, 58) }),
		Description: each(func(l string) string { return text(r, l, 580) }), Languages: locales,
		Locality: ptr("Indiranagar"), City: ptr("Bengaluru"), TaxDisplay: "inclusive", Words: vocabulary}
	allergens := slices.Sorted(maps.Keys(vocabulary["allergen"]))
	diets := []string{"veg", "veg", "veg", "non_veg", "egg"}
	var previous uuid.UUID
	for i := range n {
		if i%20 == 0 {
			p.Categories = append(p.Categories, content.PreviewCategory{ID: id(), Names: some(2)})
		}
		description := some(14)
		if i%10 == 0 {
			description = each(func(l string) string {
				if l == "en" {
					return text(r, l, content.MaxDescriptionChars-10)
				}
				return text(r, l, 740)
			})
		}
		d := content.PreviewDish{ID: id(), Names: some(3), Descriptions: description, Portions: some(2),
			Ingredients: []content.Words{some(1), some(1), some(1), some(1)}, Photo: picture(320, 640, 1280), Available: true,
			DietaryClass: ptr(diets[i%len(diets)]), JainFriendly: i%7 == 0, Vegan: i%11 == 0, AllergenState: "contains",
			AllergenCodes: []string{allergens[i%len(allergens)]}, CookMinutes: ptr(int16(15)), SpiceLevel: ptr(int16(2)),
			PairsWith: []uuid.UUID{},
			Prices: []content.PreviewPrice{{ID: id(), Label: vocabulary["price_label"]["half"], AmountPaise: 9000 + int64(i)*100},
				{ID: id(), Label: vocabulary["price_label"]["full"], AmountPaise: 16000 + int64(i)*100}},
		}
		if i > 0 {
			d.PairsWith = []uuid.UUID{previous}
		}
		previous = d.ID
		c := &p.Categories[len(p.Categories)-1]
		c.Dishes = append(c.Dishes, d)
	}
	return p, pictures
}

// packed is the size of the document as a diner receives it: compact JSON at
// gzip level 6.
func packed(t *testing.T, doc publishing.Document) (raw, gzipped int) {
	t.Helper()
	encoded, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	z, err := gzip.NewWriterLevel(&out, 6)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := z.Write(encoded); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return len(encoded), out.Len()
}

// TestDocumentSize: QR-4, a menu of 300 dishes at most 120 KB gzip and of 150
// at most 60 KB, in each language a diner can receive it in. The stored
// document holds all of them and no diner receives it.
func TestDocumentSize(t *testing.T) {
	vocabulary := seededWords(t)
	for _, c := range []struct{ dishes, limit int }{{150, 60 * 1024}, {300, 120 * 1024}} {
		p, pictures := bigPreview(c.dishes, vocabulary)
		doc, err := publishing.Build(p, pictures)
		if err != nil {
			t.Fatal(err)
		}
		raw, gzipped := packed(t, doc)
		t.Logf("%d dishes, stored: %d bytes, %d gzip", c.dishes, raw, gzipped)
		for _, locale := range doc.Languages {
			raw, gzipped := packed(t, doc.In(locale))
			t.Logf("%d dishes, %s: %d bytes, %d gzip", c.dishes, locale, raw, gzipped)
			if gzipped > c.limit {
				t.Errorf("%d dishes in %s are %d bytes gzip, want at most %d", c.dishes, locale, gzipped, c.limit)
			}
		}
	}
}

// scripts are the letters of the languages besides English.
var scripts = map[string]*unicode.RangeTable{"kn": unicode.Kannada, "hi": unicode.Devanagari, "ta": unicode.Tamil}

// wordsIn walks an encoded document, fails on any word of a language other than
// English and locale, and counts the texts in locale. The list of the menu's
// languages is not text.
func wordsIn(t *testing.T, at string, v any, locale string) (n int) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for key, value := range x {
			if key == "languages" {
				continue
			}
			if _, language := scripts[key]; language {
				if key != locale {
					t.Errorf("in %q: a text of %q at %s", locale, key, at)
					continue
				}
				n++
			}
			n += wordsIn(t, at+"."+key, value, locale)
		}
	case []any:
		for i, value := range x {
			n += wordsIn(t, fmt.Sprintf("%s[%d]", at, i), value, locale)
		}
	case string:
		for language, letters := range scripts {
			if language != locale && strings.IndexFunc(x, func(r rune) bool { return unicode.Is(letters, r) }) >= 0 {
				t.Errorf("in %q: letters of %q at %s", locale, language, at)
			}
		}
	}
	return n
}

func encoded(t *testing.T, doc publishing.Document) (raw []byte, tree any) {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	return raw, tree
}

func TestDocumentInOneLanguage(t *testing.T) {
	// Every text of this menu is in all four languages.
	p, pictures := bigPreview(12, seededWords(t))
	doc, err := publishing.Build(p, pictures)
	if err != nil {
		t.Fatal(err)
	}
	before, tree := encoded(t, doc)
	// The same walk counts the texts of each language in the whole document.
	all := map[string]int{}
	var count func(v any)
	count = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for key, value := range x {
				if _, language := scripts[key]; language {
					all[key]++
				}
				count(value)
			}
		case []any:
			for _, value := range x {
				count(value)
			}
		}
	}
	count(tree)

	for _, locale := range []string{"kn", "hi", "ta", "en", "fr", ""} {
		one := doc.In(locale)
		raw, tree := encoded(t, one)
		if got := wordsIn(t, "$", tree, locale); got != all[locale] {
			t.Errorf("in %q: %d texts of it, want %d", locale, got, all[locale])
		}
		if err := publishing.Validate(raw); err != nil {
			t.Errorf("in %q: %v", locale, err)
		}
		if !slices.Equal(one.Languages, []string{"en", "kn", "hi", "ta"}) {
			t.Errorf("in %q: languages %v", locale, one.Languages)
		}
		// Changing the copy leaves the original alone.
		one.Languages[0], one.Name["en"] = "x", "x"
		one.Categories[0].Names["en"], one.PriceLabels["Half"]["en"] = "x", "x"
		dish := &one.Categories[0].Dishes[0]
		dish.Names["en"], dish.Ingredients[0]["en"] = "x", "x"
		for _, w := range one.Words.Allergen {
			w["en"] = "x"
		}
		if after, _ := encoded(t, doc); !bytes.Equal(after, before) {
			t.Fatalf("in %q: the original changed", locale)
		}
	}

	// A language the menu does not show gives English only.
	doc.Languages = []string{"en", "kn"}
	_, tree = encoded(t, doc.In("hi"))
	wordsIn(t, "$", tree, "en")
}

// A diner reads the language asked for when the menu shows it, else English.
func TestDocumentLanguage(t *testing.T) {
	t.Parallel()
	d := publishing.Document{Languages: []string{"en", "kn"}}
	for asked, want := range map[string]string{"kn": "kn", "en": "en", "hi": "en", "fr": "en", "": "en"} {
		if got := d.Language(asked); got != want {
			t.Errorf("%q: %q, want %q", asked, got, want)
		}
	}
}
