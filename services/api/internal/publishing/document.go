package publishing

// The public answer: what diners receive (PB-1, PB-9, PB-10). It is built field
// by field from types of its own, so a field added to the preview never reaches
// them by itself, and checked against document.schema.json before it is stored.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/chaosnicky/menuly/services/api/internal/content"
)

// SchemaVersion is the version of document.schema.json that a snapshot was
// checked against.
const SchemaVersion = 1

// stateLive is the state of a document that shows a menu.
const stateLive = "live"

//go:embed document.schema.json
var documentSchema []byte

var schema = mustCompile(documentSchema)

var (
	errSchema  = errors.New("the public answer does not match its schema")
	errPicture = errors.New("a picture of the public answer has no public files")
)

// Words is a text by language; English is always there.
type Words map[string]string

// Picture is a public picture: the files {Name}-{width}.webp and .jpg under
// /media/, for each of Widths. Width and Height are those of the widest.
type Picture struct {
	Name   string `json:"name"`
	Widths []int  `json:"widths"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Document is the public answer of a live menu.
type Document struct {
	State         string     `json:"state"`
	Template      string     `json:"template"`
	MainColour    string     `json:"main_colour"` // "": the design's own
	AccentColour  string     `json:"accent_colour"`
	Effects       bool       `json:"effects"`
	Logo          *Picture   `json:"logo"`
	Cover         *Picture   `json:"cover"`
	GoogleRating  string     `json:"google_rating"`
	GoogleReviews int32      `json:"google_reviews"`
	Name          Words      `json:"name"`
	Slogan        Words      `json:"slogan"`      // null: none
	Description   Words      `json:"description"` // null: none
	Languages     []string   `json:"languages"`
	Locality      *string    `json:"locality"`
	City          *string    `json:"city"`
	TaxDisplay    string     `json:"tax_display"`
	Categories    []Category `json:"categories"`
	// PriceLabels holds each label of the prices once, by the name the prices
	// give it: its English, numbered when two labels share that.
	PriceLabels map[string]Words `json:"price_labels"`
	Words       Vocabulary       `json:"words"`
}

// Vocabulary holds the approved words of the diet and allergen details that
// dishes of the document have, by code.
type Vocabulary struct {
	Dietary          map[string]Words `json:"dietary"`
	DietaryAttribute map[string]Words `json:"dietary_attribute"`
	Allergen         map[string]Words `json:"allergen"`
}

// Category is a category with its dishes.
type Category struct {
	ID     uuid.UUID `json:"id"`
	Names  Words     `json:"names"`
	Dishes []Dish    `json:"dishes"`
}

// Dish is one dish as a diner sees it.
type Dish struct {
	ID            uuid.UUID   `json:"id"`
	Names         Words       `json:"names"`
	Descriptions  Words       `json:"descriptions"` // null: none
	Portions      Words       `json:"portions"`     // null: none
	Ingredients   []Words     `json:"ingredients"`
	Photo         *Picture    `json:"photo"`
	Available     bool        `json:"available"`
	DietaryClass  *string     `json:"dietary_class"`
	JainFriendly  bool        `json:"jain_friendly"`
	Vegan         bool        `json:"vegan"`
	AllergenState string      `json:"allergen_state"`
	AllergenCodes []string    `json:"allergen_codes"`
	Prices        []Price     `json:"prices"` // empty: price on request
	CookMinutes   *int16      `json:"cook_minutes"`
	SpiceLevel    *int16      `json:"spice_level"`
	ServesMin     *int16      `json:"serves_min"`
	ServesMax     *int16      `json:"serves_max"`
	CaloriesKcal  *int32      `json:"calories_kcal"`
	Highlight     *string     `json:"highlight"`
	PairsWith     []uuid.UUID `json:"pairs_with"` // dishes of this document only
}

// Price is one price; OfferPaise is set while an offer runs.
type Price struct {
	ID          uuid.UUID `json:"id"`
	Label       *string   `json:"label"` // a key of price_labels; null: the dish has one price
	AmountPaise int64     `json:"amount_paise"`
	OfferPaise  *int64    `json:"offer_paise"`
}

// Language is the language d answers a diner who asks for locale in: that one
// when the menu shows it, else English.
func (d Document) Language(locale string) string {
	if slices.Contains(d.Languages, locale) {
		return locale
	}
	return "en"
}

// In is d as a diner who reads locale receives it: every text in English and in
// that language, so that the answer stays small (QR-4). A language the menu does
// not show gives English only. Languages stays complete, so that the others can
// be offered. d, which holds every language, is not changed.
func (d Document) In(locale string) Document {
	locale = d.Language(locale)
	only := func(w Words) Words {
		if w == nil {
			return nil
		}
		out := Words{"en": w["en"]}
		if text, ok := w[locale]; ok {
			out[locale] = text
		}
		return out
	}
	each := func(m map[string]Words) map[string]Words {
		out := make(map[string]Words, len(m))
		for name, w := range m {
			out[name] = only(w)
		}
		return out
	}
	out := d
	out.Languages = slices.Clone(d.Languages)
	out.Name, out.Slogan, out.Description = only(d.Name), only(d.Slogan), only(d.Description)
	out.PriceLabels = each(d.PriceLabels)
	out.Words = Vocabulary{Dietary: each(d.Words.Dietary), DietaryAttribute: each(d.Words.DietaryAttribute),
		Allergen: each(d.Words.Allergen)}
	out.Categories = slices.Clone(d.Categories)
	for i := range out.Categories {
		c := &out.Categories[i]
		c.Names, c.Dishes = only(c.Names), slices.Clone(c.Dishes)
		for j := range c.Dishes {
			dish := &c.Dishes[j]
			dish.Names, dish.Descriptions, dish.Portions = only(dish.Names), only(dish.Descriptions), only(dish.Portions)
			dish.Ingredients = slices.Clone(dish.Ingredients)
			for k, w := range dish.Ingredients {
				dish.Ingredients[k] = only(w)
			}
		}
	}
	return out
}

// Build makes the public answer of p. pictures holds the public files of every
// picture p names, by the ID p names it with; without one of them nothing is
// built.
func Build(p content.Preview, pictures map[uuid.UUID]Picture) (Document, error) {
	doc, _, err := encode(p, pictures)
	return doc, err
}

// encode is Build with the encoded answer that the schema checked: those bytes
// are stored and hashed.
func encode(p content.Preview, pictures map[uuid.UUID]Picture) (Document, []byte, error) {
	b := builder{pictures: pictures, shown: map[uuid.UUID]bool{}, labels: map[string]Words{},
		diets: map[string]bool{}, attributes: map[string]bool{}, allergens: map[string]bool{}}
	for _, c := range p.Categories {
		for _, d := range c.Dishes {
			b.shown[d.ID] = true
		}
	}
	doc := Document{
		State: stateLive, Template: p.Template, MainColour: p.MainColour, AccentColour: p.AccentColour, Effects: p.Effects,
		Logo: b.picture(p.Logo), Cover: b.picture(p.Cover), GoogleRating: p.GoogleRating, GoogleReviews: p.GoogleReviews,
		Name: Words(p.Name), Slogan: Words(p.Slogan), Description: Words(p.Description), Languages: list(p.Languages),
		Locality: p.Locality, City: p.City, TaxDisplay: p.TaxDisplay, Categories: []Category{},
	}
	for _, c := range p.Categories {
		category := Category{ID: c.ID, Names: Words(c.Names), Dishes: []Dish{}}
		for _, d := range c.Dishes {
			category.Dishes = append(category.Dishes, b.dish(d))
		}
		doc.Categories = append(doc.Categories, category)
	}
	doc.PriceLabels = b.labels
	doc.Words = Vocabulary{Dietary: vocabulary(p.Words["dietary"], b.diets),
		DietaryAttribute: vocabulary(p.Words["dietary_attribute"], b.attributes),
		Allergen:         vocabulary(p.Words["allergen"], b.allergens)}
	if b.err != nil {
		return Document{}, nil, b.err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return Document{}, nil, fmt.Errorf("encode the public answer: %w", err)
	}
	if err := validate(raw); err != nil {
		return Document{}, nil, err
	}
	return doc, raw, nil
}

// builder gathers what the dishes of the document name, and keeps the first
// picture that is missing.
type builder struct {
	pictures map[uuid.UUID]Picture
	shown    map[uuid.UUID]bool // the dishes of the document
	labels   map[string]Words
	// The vocabulary codes the dishes have.
	diets, attributes, allergens map[string]bool
	err                          error
}

// label puts the words of a price label among the labels of the document and
// returns the name the price gives it; nil for a price without one.
func (b *builder) label(words content.Words) *string {
	if words == nil {
		return nil
	}
	name := words["en"]
	// A label of the vocabulary and one of the restaurant's own may share their
	// English and differ in another language.
	for n := 2; ; n++ {
		have, taken := b.labels[name]
		if !taken {
			b.labels[name] = Words(words)
			return &name
		}
		if maps.Equal(have, Words(words)) {
			return &name
		}
		name = fmt.Sprintf("%s (%d)", words["en"], n)
	}
}

func (b *builder) picture(id *uuid.UUID) *Picture {
	if id == nil {
		return nil
	}
	p, ok := b.pictures[*id]
	if !ok {
		b.err = fmt.Errorf("%w: %s", errPicture, *id)
		return nil
	}
	return &p
}

func (b *builder) dish(d content.PreviewDish) Dish {
	out := Dish{
		ID: d.ID, Names: Words(d.Names), Descriptions: Words(d.Descriptions), Portions: Words(d.Portions),
		Ingredients: []Words{}, Photo: b.picture(d.Photo), Available: d.Available, DietaryClass: d.DietaryClass,
		JainFriendly: d.JainFriendly, Vegan: d.Vegan, AllergenState: d.AllergenState, AllergenCodes: list(d.AllergenCodes),
		Prices: []Price{}, CookMinutes: d.CookMinutes, SpiceLevel: d.SpiceLevel, ServesMin: d.ServesMin, ServesMax: d.ServesMax,
		CaloriesKcal: d.CaloriesKcal, Highlight: d.Highlight, PairsWith: []uuid.UUID{},
	}
	for _, i := range d.Ingredients {
		out.Ingredients = append(out.Ingredients, Words(i))
	}
	for _, p := range d.Prices {
		out.Prices = append(out.Prices, Price{ID: p.ID, Label: b.label(p.Label), AmountPaise: p.AmountPaise, OfferPaise: p.OfferPaise})
	}
	if d.DietaryClass != nil {
		b.diets[*d.DietaryClass] = true
	}
	if d.JainFriendly {
		b.attributes["jain_friendly"] = true
	}
	if d.Vegan {
		b.attributes["vegan"] = true
	}
	for _, code := range d.AllergenCodes {
		b.allergens[code] = true
	}
	// A pair that is hidden, sold out and not shown, or gone is not named.
	for _, id := range d.PairsWith {
		if b.shown[id] {
			out.PairsWith = append(out.PairsWith, id)
		}
	}
	return out
}

// vocabulary is the words of the codes in use.
func vocabulary(words map[string]content.Words, used map[string]bool) map[string]Words {
	out := map[string]Words{}
	for code, w := range words {
		if used[code] {
			out[code] = Words(w)
		}
	}
	return out
}

// list is s, empty and not null.
func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return slices.Clone(s)
}

// validate checks an encoded public answer against the schema.
func validate(raw []byte) error {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: %w", errSchema, err)
	}
	if err := schema.Validate(value); err != nil {
		return fmt.Errorf("%w: %w", errSchema, err)
	}
	return nil
}

// mustCompile compiles the embedded schema; a schema that does not compile
// stops every test and the start of the program.
func mustCompile(raw []byte) *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		panic("publishing: document schema: " + err.Error())
	}
	const url = "menuly://publishing/document.schema.json"
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	if err := c.AddResource(url, doc); err != nil {
		panic("publishing: document schema: " + err.Error())
	}
	out, err := c.Compile(url)
	if err != nil {
		panic("publishing: document schema: " + err.Error())
	}
	return out
}
