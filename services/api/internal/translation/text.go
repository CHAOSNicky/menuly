// Package translation owns the Kannada, Hindi and Tamil text of a menu: which
// languages a restaurant approves itself, the translations of items, category
// names and custom price labels, and the fixed public words (D-17, D-18, D-51,
// D-64, D-111 to D-114). Approval never publishes (D-13).
package translation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// Locales are the translation locales (D-53). English is the source and never
// one of them (D-17).
var Locales = []string{"kn", "hi", "ta"}

// The subject types of a translation.
const (
	SubjectItem     = "item"
	SubjectCategory = "category_name"
	SubjectLabel    = "price_label_custom"
	// SubjectRestaurant is the restaurant itself: its name, its description
	// and, in the portion field, its slogan. Its ID is the restaurant's.
	SubjectRestaurant = "restaurant"
)

// The states of a translation.
const (
	StateDraft            = "draft"
	StateChecked          = "checked"
	StateAwaitingApproval = "awaiting_approval"
	StateChangesRequested = "changes_requested"
	StateApproved         = "approved"
	StateOutdated         = "outdated"
	StateSuperseded       = "superseded"
	StateDiscarded        = "discarded"
)

// transitions are the allowed changes of state; migration 00014 enforces the
// same list.
var transitions = map[string][]string{
	StateDraft:            {StateChecked, StateApproved, StateDiscarded},
	StateChecked:          {StateDraft, StateApproved, StateAwaitingApproval, StateDiscarded},
	StateAwaitingApproval: {StateApproved, StateChangesRequested, StateChecked, StateDraft},
	StateChangesRequested: {StateDiscarded},
	StateApproved:         {StateOutdated, StateSuperseded},
	StateOutdated:         {StateSuperseded},
}

// CanTransition reports whether a translation may change from one state to
// another.
func CanTransition(from, to string) bool { return slices.Contains(transitions[from], to) }

// Text is the words of a subject, in English or in a translation. A category
// name and a price label have a name only. Ingredients keep their positions
// beside the English ones: a blank entry is one that is not translated yet.
type Text struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Portion     string   `json:"portion"`
	Ingredients []string `json:"ingredients"`
}

// The limits of translated text in characters: one and a half times the English
// ones, since Indic text counts combining signs.
const (
	maxItemName     = 150
	maxCategoryName = 120
	maxLabelName    = 45
	maxDescription  = 750
	maxPortion      = 120
	maxIngredient   = 90

	maxRestaurantName        = 180
	maxRestaurantDescription = 900
	maxRestaurantSlogan      = 90
)

func maxName(subjectType string) int {
	switch subjectType {
	case SubjectItem:
		return maxItemName
	case SubjectCategory:
		return maxCategoryName
	case SubjectRestaurant:
		return maxRestaurantName
	default:
		return maxLabelName
	}
}

// longTexts are the limits of the description and of the portion, which for a
// restaurant is its slogan.
func longTexts(subjectType string) (description, portion int) {
	if subjectType == SubjectRestaurant {
		return maxRestaurantDescription, maxRestaurantSlogan
	}
	return maxDescription, maxPortion
}

// scripts are the writing systems of the locales.
var scripts = map[string]*unicode.RangeTable{"kn": unicode.Kannada, "hi": unicode.Devanagari, "ta": unicode.Tamil}

// inScript reports whether every letter and mark of s belongs to the locale's
// script, to Latin (brand names) or to the characters shared by all scripts.
func inScript(locale, s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return (unicode.IsLetter(r) || unicode.IsMark(r)) &&
			!unicode.In(r, scripts[locale], unicode.Latin, unicode.Common, unicode.Inherited)
	})
}

// textError is the code of what is wrong with one trimmed text of at most max
// characters, or "".
func textError(locale, s string, max int) string {
	switch {
	case utf8.RuneCountInString(s) > max:
		return "text_too_long"
	case !plaintext.Valid(s, max):
		return "text_invalid"
	case !inScript(locale, s):
		return "wrong_script"
	}
	return ""
}

func invalid(fields map[string]string) error {
	if len(fields) == 0 {
		return nil
	}
	return apperr.Invalid("validation", fields)
}

// Validate trims t, the translation into locale of src, and checks what can be
// saved: lengths, plain text (the joiners of Indic scripts pass), the script and
// that no field is filled that the English does not have. It does not require a
// field to be filled (Complete does).
func Validate(locale, subjectType string, src, t Text) (Text, error) {
	out := Text{Name: strings.TrimSpace(t.Name), Description: strings.TrimSpace(t.Description), Portion: strings.TrimSpace(t.Portion), Ingredients: []string{}}
	for _, s := range t.Ingredients {
		out.Ingredients = append(out.Ingredients, strings.TrimSpace(s))
	}
	if !slices.ContainsFunc(out.Ingredients, func(s string) bool { return s != "" }) {
		out.Ingredients = []string{}
	}

	fields := map[string]string{}
	check := func(field, s string, max int) {
		if code := textError(locale, s, max); code != "" {
			fields[field] = code
		}
	}
	check("name", out.Name, maxName(subjectType))
	description, portion := longTexts(subjectType)
	for _, f := range []struct {
		name, value, english string
		max                  int
	}{{"description", out.Description, src.Description, description}, {"portion", out.Portion, src.Portion, portion}} {
		if f.value != "" && f.english == "" {
			fields[f.name] = "not_in_source"
			continue
		}
		check(f.name, f.value, f.max)
	}
	switch {
	case len(out.Ingredients) > 0 && len(src.Ingredients) == 0:
		fields["ingredients"] = "not_in_source"
	case len(out.Ingredients) > len(src.Ingredients):
		fields["ingredients"] = "ingredients_count"
	default:
		for i, s := range out.Ingredients {
			check(fmt.Sprintf("ingredients[%d]", i), s, maxIngredient)
		}
	}
	if err := invalid(fields); err != nil {
		return Text{}, err
	}
	return out, nil
}

// Complete checks that t, as returned by Validate, translates everything src
// has: a translation is checked and approved only when it does.
func Complete(src, t Text) error {
	fields := map[string]string{}
	if t.Name == "" {
		fields["name"] = "name_required"
	}
	for _, f := range []struct{ name, value, english, required string }{
		{"description", t.Description, src.Description, "description_required"},
		{"portion", t.Portion, src.Portion, "portion_required"},
	} {
		switch {
		case f.value == "" && f.english != "":
			fields[f.name] = f.required
		case f.value != "" && f.english == "":
			fields[f.name] = "not_in_source"
		}
	}
	switch {
	case len(src.Ingredients) == 0 && len(t.Ingredients) > 0:
		fields["ingredients"] = "not_in_source"
	case len(t.Ingredients) != len(src.Ingredients) || slices.Contains(t.Ingredients, ""):
		fields["ingredients"] = "ingredients_count"
	}
	return invalid(fields)
}

// canonicalSource and canonicalContent are the canonical forms that are hashed:
// keys sorted, absent optional text as null.
type canonicalSource struct {
	Description *string  `json:"description"`
	Ingredients []string `json:"ingredients"`
	Name        string   `json:"name"`
	Portion     *string  `json:"portion"`
}

type canonicalContent struct {
	Description  *string  `json:"description"`
	Ingredients  []string `json:"ingredients"`
	Locale       string   `json:"locale"`
	Name         string   `json:"name"`
	Portion      *string  `json:"portion"`
	SourceSHA256 string   `json:"source_sha256"`
	SubjectType  string   `json:"subject_type"`
}

// SourceHash is the hash of the English text of a subject. A translation is
// outdated when it changes, and only then: prices, offers and dietary data are
// not part of it (D-111).
func SourceHash(src Text) [32]byte {
	return hashJSON(canonicalSource{Description: nullable(src.Description), Ingredients: list(src.Ingredients), Name: src.Name, Portion: nullable(src.Portion)})
}

// ContentHash is the hash of one version of a translation: the value a check,
// an approval and a decision name (D-11).
func ContentHash(locale, subjectType string, source [32]byte, t Text) [32]byte {
	return hashJSON(canonicalContent{Description: nullable(t.Description), Ingredients: list(t.Ingredients), Locale: locale, Name: t.Name,
		Portion: nullable(t.Portion), SourceSHA256: hex.EncodeToString(source[:]), SubjectType: subjectType})
}

// hashJSON is the SHA-256 of v as JSON without insignificant whitespace and
// without escaping HTML characters.
func hashJSON(v any) [32]byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // a struct of strings and slices always encodes
	return sha256.Sum256(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
