package translation_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var english = translation.Text{
	Name:        "Masala Dosa",
	Description: "Crisp dosa with potato <masala> & chutney",
	Ingredients: []string{"Rice", "Urad dal"},
	Portion:     "1 piece",
}

const englishHash = "317ee8e6ffa01cae932799f016e4baa78c12f8ea8156edfd670088509c4dc6af"

func wantHash(t *testing.T, what string, got [32]byte, canonical, want string) {
	t.Helper()
	sum := sha256.Sum256([]byte(canonical))
	if hex.EncodeToString(sum[:]) != want {
		t.Errorf("%s: the canonical JSON of the test hashes to %x, want %s", what, sum, want)
	}
	if hex.EncodeToString(got[:]) != want {
		t.Errorf("%s: %x, want %s", what, got, want)
	}
}

func TestSourceHashGolden(t *testing.T) {
	t.Parallel()
	wantHash(t, "all fields", translation.SourceHash(english),
		`{"description":"Crisp dosa with potato <masala> & chutney","ingredients":["Rice","Urad dal"],"name":"Masala Dosa","portion":"1 piece"}`,
		englishHash)
	wantHash(t, "a name only", translation.SourceHash(translation.Text{Name: "Idli"}),
		`{"description":null,"ingredients":[],"name":"Idli","portion":null}`,
		"9c7c4c72ba0f20d97ead090198252676d7ca264d7e5aa99e9815f8b086976210")
}

func TestContentHashGolden(t *testing.T) {
	t.Parallel()
	got := translation.ContentHash("kn", translation.SubjectItem, translation.SourceHash(english),
		translation.Text{Name: "ಮಸಾಲೆ ದೋಸೆ", Ingredients: []string{"ಅಕ್ಕಿ"}})
	wantHash(t, "content", got,
		`{"description":null,"ingredients":["ಅಕ್ಕಿ"],"locale":"kn","name":"ಮಸಾಲೆ ದೋಸೆ","portion":null,"source_sha256":"`+englishHash+`","subject_type":"item"}`,
		"6e35a41d04ff7b39c45e8e500e47d4eb4841005d00f24c57712da92aa063ad53")
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	if err == nil {
		return nil
	}
	var e *apperr.Error
	if !errors.As(err, &e) || e.Kind != apperr.Validation || e.Code != "validation" {
		t.Fatalf("error %v, want a validation error", err)
	}
	return e.Fields
}

func TestValidate(t *testing.T) {
	t.Parallel()
	kn := func(n int) string { return strings.Repeat("ಕ", n) }
	name := translation.Text{Name: "ಊಟ"}
	cases := []struct {
		name    string
		subject string
		src     translation.Text
		in      translation.Text
		want    map[string]string
	}{
		{"an item at every limit", translation.SubjectItem, english, translation.Text{Name: kn(150), Description: kn(750), Portion: kn(120), Ingredients: []string{kn(90), kn(90)}}, nil},
		{"an item one over every limit", translation.SubjectItem, english, translation.Text{Name: kn(151), Description: kn(751), Portion: kn(121), Ingredients: []string{kn(90), kn(91)}},
			map[string]string{"name": "text_too_long", "description": "text_too_long", "portion": "text_too_long", "ingredients[1]": "text_too_long"}},
		{"a category name of 120", translation.SubjectCategory, name, translation.Text{Name: kn(120)}, nil},
		{"a category name of 121", translation.SubjectCategory, name, translation.Text{Name: kn(121)}, map[string]string{"name": "text_too_long"}},
		{"a label of 45", translation.SubjectLabel, name, translation.Text{Name: kn(45)}, nil},
		{"a label of 46", translation.SubjectLabel, name, translation.Text{Name: kn(46)}, map[string]string{"name": "text_too_long"}},
		{"a restaurant at every limit", translation.SubjectRestaurant, translation.Text{Name: "Cafe", Description: "Food", Portion: "Fresh"},
			translation.Text{Name: kn(180), Description: kn(900), Portion: kn(90)}, nil},
		{"a restaurant one over every limit", translation.SubjectRestaurant, translation.Text{Name: "Cafe", Description: "Food", Portion: "Fresh"},
			translation.Text{Name: kn(181), Description: kn(901), Portion: kn(91)},
			map[string]string{"name": "text_too_long", "description": "text_too_long", "portion": "text_too_long"}},
		{"a line break", translation.SubjectItem, english, translation.Text{Name: "ದೋಸೆ\nದೋಸೆ"}, map[string]string{"name": "text_invalid"}},
		{"a control character", translation.SubjectItem, english, translation.Text{Description: "a\x00b"}, map[string]string{"description": "text_invalid"}},
		{"a bidirectional override", translation.SubjectItem, english, translation.Text{Ingredients: []string{"a\u202eb"}}, map[string]string{"ingredients[0]": "text_invalid"}},
		{"invalid UTF-8", translation.SubjectItem, english, translation.Text{Portion: "a\xffb"}, map[string]string{"portion": "text_invalid"}},
		{"one ingredient more than the English", translation.SubjectItem, english, translation.Text{Ingredients: []string{"ಅಕ್ಕಿ", "ಬೇಳೆ", "ಉಪ್ಪು"}}, map[string]string{"ingredients": "ingredients_count"}},
		{"fields the English does not have", translation.SubjectItem, translation.Text{Name: "Idli"},
			translation.Text{Name: "ಇಡ್ಲಿ", Description: "ಹಬೆ", Portion: "೨", Ingredients: []string{"ಅಕ್ಕಿ"}},
			map[string]string{"description": "not_in_source", "portion": "not_in_source", "ingredients": "not_in_source"}},
		{"a category has a name only", translation.SubjectCategory, translation.Text{Name: "Mains"}, translation.Text{Name: "ಊಟ", Description: "ಊಟ"}, map[string]string{"description": "not_in_source"}},
		{"nothing filled in yet", translation.SubjectItem, english, translation.Text{}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := translation.Validate("kn", c.subject, c.src, c.in)
			if got := fieldsOf(t, err); !maps.Equal(got, c.want) {
				t.Errorf("fields %v, want %v", got, c.want)
			}
		})
	}

	t.Run("it trims and keeps the positions of the ingredients", func(t *testing.T) {
		t.Parallel()
		got, err := translation.Validate("kn", translation.SubjectItem, english,
			translation.Text{Name: "  ದೋಸೆ \n", Description: " \t ", Portion: " ೧ ", Ingredients: []string{"  ", " ಬೇಳೆ "}})
		if err != nil {
			t.Fatal(err)
		}
		want := translation.Text{Name: "ದೋಸೆ", Portion: "೧", Ingredients: []string{"", "ಬೇಳೆ"}}
		if got.Name != want.Name || got.Description != "" || got.Portion != want.Portion || !slices.Equal(got.Ingredients, want.Ingredients) {
			t.Errorf("%#v, want %#v", got, want)
		}
	})
	t.Run("only blank ingredients are no ingredients", func(t *testing.T) {
		t.Parallel()
		got, err := translation.Validate("kn", translation.SubjectItem, translation.Text{Name: "Idli"}, translation.Text{Ingredients: []string{" ", ""}})
		if err != nil || len(got.Ingredients) != 0 {
			t.Errorf("%#v, %v; want no ingredients", got.Ingredients, err)
		}
	})
}

// TestWrongScript (D-18): a letter or mark of another Indic script is refused,
// so text pasted into the wrong language is caught.
func TestWrongScript(t *testing.T) {
	t.Parallel()
	samples := map[string]string{"kn": "ಹಾಲು", "hi": "दूध", "ta": "பால்", "telugu": "పాలు", "malayalam": "പാൽ"}
	for _, locale := range translation.Locales {
		for script, sample := range samples {
			_, err := translation.Validate(locale, translation.SubjectCategory, translation.Text{Name: "Milk"}, translation.Text{Name: "Amul " + sample})
			want := map[string]string(nil)
			if script != locale {
				want = map[string]string{"name": "wrong_script"}
			}
			if got := fieldsOf(t, err); !maps.Equal(got, want) {
				t.Errorf("%s text in %s: %v, want %v", script, locale, got, want)
			}
		}
	}
	for what, text := range map[string]string{"a Latin brand with digits": "Amul 100% (ಹೊಸ)", "the Devanagari danda in Tamil": "பால்।"} {
		locale := "kn"
		if strings.Contains(what, "Tamil") {
			locale = "ta"
		}
		if _, err := translation.Validate(locale, translation.SubjectCategory, translation.Text{Name: "Milk"}, translation.Text{Name: text}); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
}

func TestJoinersKept(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"ಸಲ್ಫೈಟ್\u200cಗಳು", "ಕ್\u200dಷ"} {
		got, err := translation.Validate("kn", translation.SubjectCategory, translation.Text{Name: "Sulphites"}, translation.Text{Name: name})
		if err != nil || got.Name != name {
			t.Errorf("%q: %q, %v; want it unchanged", name, got.Name, err)
		}
	}
}

func TestComplete(t *testing.T) {
	t.Parallel()
	full := translation.Text{Name: "ದೋಸೆ", Description: "ಗರಿ", Portion: "೧", Ingredients: []string{"ಅಕ್ಕಿ", "ಬೇಳೆ"}}
	edit := func(f func(*translation.Text)) translation.Text {
		c := full
		c.Ingredients = slices.Clone(full.Ingredients)
		f(&c)
		return c
	}
	cases := []struct {
		name string
		src  translation.Text
		in   translation.Text
		want map[string]string
	}{
		{"everything", english, full, nil},
		{"a name for a name", translation.Text{Name: "Mains"}, translation.Text{Name: "ಊಟ"}, nil},
		{"nothing", english, translation.Text{}, map[string]string{"name": "name_required", "description": "description_required", "portion": "portion_required", "ingredients": "ingredients_count"}},
		{"no name", english, edit(func(c *translation.Text) { c.Name = "" }), map[string]string{"name": "name_required"}},
		{"one ingredient short", english, edit(func(c *translation.Text) { c.Ingredients = c.Ingredients[:1] }), map[string]string{"ingredients": "ingredients_count"}},
		{"a blank ingredient", english, edit(func(c *translation.Text) { c.Ingredients[0] = "" }), map[string]string{"ingredients": "ingredients_count"}},
		{"fields the English does not have", translation.Text{Name: "Idli"}, full,
			map[string]string{"description": "not_in_source", "portion": "not_in_source", "ingredients": "not_in_source"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := fieldsOf(t, translation.Complete(c.src, c.in)); !maps.Equal(got, c.want) {
				t.Errorf("fields %v, want %v", got, c.want)
			}
		})
	}
}

func TestCanTransition(t *testing.T) {
	t.Parallel()
	all := []string{translation.StateDraft, translation.StateChecked, translation.StateAwaitingApproval, translation.StateChangesRequested,
		translation.StateApproved, translation.StateOutdated, translation.StateSuperseded, translation.StateDiscarded}
	if !slices.Equal(all, states) {
		t.Fatalf("state constants %v, want the states of the database %v", all, states)
	}
	allowed := map[string]bool{
		"draft checked": true, "checked draft": true,
		"draft approved": true, "checked approved": true,
		"checked awaiting_approval":  true,
		"awaiting_approval approved": true, "awaiting_approval changes_requested": true,
		"awaiting_approval checked": true, "awaiting_approval draft": true,
		"draft discarded": true, "checked discarded": true, "changes_requested discarded": true,
		"approved outdated": true, "approved superseded": true, "outdated superseded": true,
	}
	for _, from := range all {
		for _, to := range all {
			if got := translation.CanTransition(from, to); got != allowed[from+" "+to] {
				t.Errorf("%s to %s: %v", from, to, got)
			}
		}
	}
}

func FuzzValidate(f *testing.F) {
	for _, s := range []string{"ದೋಸೆ", "दूध", "  Amul 100%  ", "a\u202eb", "a\nb", "\xff", "ಸಲ್ಫೈಟ್\u200cಗಳು", strings.Repeat("ಕ", 151), "\u00a0ಕ\u00a0"} {
		f.Add(uint8(0), s, s, s)
		f.Add(uint8(1), s, "", "")
	}
	subjects := []string{translation.SubjectItem, translation.SubjectCategory, translation.SubjectLabel}
	f.Fuzz(func(t *testing.T, pick uint8, name, other, ingredient string) {
		locale := translation.Locales[int(pick)%len(translation.Locales)]
		subject := subjects[int(pick/3)%len(subjects)]
		got, err := translation.Validate(locale, subject, english, translation.Text{Name: name, Description: other, Portion: other, Ingredients: []string{"", ingredient}})
		if err != nil {
			return
		}
		again, err := translation.Validate(locale, subject, english, got)
		if err != nil {
			t.Fatalf("accepted text %#v is refused the second time: %v", got, err)
		}
		if again.Name != got.Name || again.Description != got.Description || again.Portion != got.Portion || !slices.Equal(again.Ingredients, got.Ingredients) {
			t.Fatalf("validating again changes %#v to %#v", got, again)
		}
	})
}
