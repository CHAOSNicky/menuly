package branding_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

func TestContrast(t *testing.T) {
	if got := branding.Contrast("#000000", "#ffffff"); got != 21 {
		t.Errorf("black on white: %v, want 21", got)
	}
	// White on Ember's orange: too little for button text (design note 12).
	if got := branding.Contrast("#ffffff", "#ff6a1a"); got < 2.8 || got > 3.0 {
		t.Errorf("white on #ff6a1a: %v, want 2.8 to 3.0", got)
	}
	if a, b := branding.Contrast("#123456", "#fedcba"), branding.Contrast("#fedcba", "#123456"); a != b {
		t.Errorf("order matters: %v and %v", a, b)
	}
}

// valid is a content that passes every check.
func valid() branding.Content {
	return branding.Content{DisplayName: "E2E Cafe", Template: "ember", Effects: true}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		change func(c *branding.Content)
		want   map[string]string // nil: accepted
	}{
		{"plain", func(*branding.Content) {}, nil},
		{"empty name", func(c *branding.Content) { c.DisplayName = "  " }, map[string]string{"display_name": "name_required"}},
		{"long name", func(c *branding.Content) { c.DisplayName = strings.Repeat("a", 121) }, map[string]string{"display_name": "too_long"}},
		{"name of 120 characters", func(c *branding.Content) { c.DisplayName = strings.Repeat("ಅ", 120) }, nil},
		{"line break in the name", func(c *branding.Content) { c.DisplayName = "E2E\nCafe" }, map[string]string{"display_name": "control_character"}},
		{"slogan of 61", func(c *branding.Content) { c.Slogan = strings.Repeat("a", 61) }, map[string]string{"slogan": "too_long"}},
		{"description of 601", func(c *branding.Content) { c.Description = strings.Repeat("a", 601) }, map[string]string{"description": "too_long"}},
		{"unknown design", func(c *branding.Content) { c.Template = "gold" }, map[string]string{"template": "unknown"}},
		{"no design", func(c *branding.Content) { c.Template = "" }, map[string]string{"template": "unknown"}},
		{"colour name", func(c *branding.Content) { c.MainColour = "red" }, map[string]string{"main_colour": "colour_invalid"}},
		{"short accent", func(c *branding.Content) { c.AccentColour = "#fff" }, map[string]string{"accent_colour": "colour_invalid"}},
		{"dark main colour on the dark design", func(c *branding.Content) { c.MainColour = "#1a1410" },
			map[string]string{"main_colour": "colour_too_close"}},
		{"pale main colour on the light design", func(c *branding.Content) { c.Template, c.MainColour = "blossom", "#fff8e8" },
			map[string]string{"main_colour": "colour_too_close"}},
		{"the accent is only adjusted while drawing", func(c *branding.Content) { c.AccentColour = "#1a1410" }, nil},
		{"rating with a second decimal", func(c *branding.Content) { c.GoogleRating, c.GoogleReviews = "4.65", 3 },
			map[string]string{"google_rating": "invalid"}},
		{"rating under one", func(c *branding.Content) { c.GoogleRating, c.GoogleReviews = "0.9", 3 },
			map[string]string{"google_rating": "invalid"}},
		{"rating over five", func(c *branding.Content) { c.GoogleRating, c.GoogleReviews = "5.1", 3 },
			map[string]string{"google_rating": "invalid"}},
		{"rating without reviews", func(c *branding.Content) { c.GoogleRating = "4.5" },
			map[string]string{"google_reviews": "required"}},
		{"reviews without rating", func(c *branding.Content) { c.GoogleReviews = 12 },
			map[string]string{"google_rating": "required"}},
		{"negative reviews", func(c *branding.Content) { c.GoogleRating, c.GoogleReviews = "4.5", -1 },
			map[string]string{"google_reviews": "invalid"}},
		{"two faults", func(c *branding.Content) { c.DisplayName, c.Template = "", "gold" },
			map[string]string{"display_name": "name_required", "template": "unknown"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := valid()
			tc.change(&c)
			_, err := branding.Validate(c)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var app *apperr.Error
			if !errors.As(err, &app) || app.Code != "validation" {
				t.Fatalf("error %v, want validation", err)
			}
			if len(app.Fields) != len(tc.want) {
				t.Fatalf("fields %v, want %v", app.Fields, tc.want)
			}
			for f, code := range tc.want {
				if app.Fields[f] != code {
					t.Errorf("%s: %q, want %q", f, app.Fields[f], code)
				}
			}
		})
	}
}

func TestValidateNormalises(t *testing.T) {
	c := valid()
	c.DisplayName, c.Slogan, c.Description = "  E2E Cafe  ", " Good food ", " Line "
	c.MainColour, c.AccentColour, c.GoogleRating, c.GoogleReviews = "#FF6A1A", "#E8B34B", "4", 7
	got, err := branding.Validate(c)
	if err != nil {
		t.Fatal(err)
	}
	if got.DisplayName != "E2E Cafe" || got.Slogan != "Good food" || got.Description != "Line" {
		t.Errorf("text is not trimmed: %q %q %q", got.DisplayName, got.Slogan, got.Description)
	}
	if got.MainColour != "#ff6a1a" || got.AccentColour != "#e8b34b" || got.GoogleRating != "4.0" {
		t.Errorf("not in one form: %q %q %q", got.MainColour, got.AccentColour, got.GoogleRating)
	}
}

func TestHash(t *testing.T) {
	a := valid()
	logo := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	base := a.Hash()
	if a.Hash() != base {
		t.Fatal("the hash of one content changes")
	}
	for name, change := range map[string]func(c *branding.Content){
		"display_name":   func(c *branding.Content) { c.DisplayName = "E2E Bistro" },
		"slogan":         func(c *branding.Content) { c.Slogan = "x" },
		"description":    func(c *branding.Content) { c.Description = "x" },
		"template":       func(c *branding.Content) { c.Template = "blossom" },
		"main_colour":    func(c *branding.Content) { c.MainColour = "#ff6a1a" },
		"accent_colour":  func(c *branding.Content) { c.AccentColour = "#e8b34b" },
		"effects":        func(c *branding.Content) { c.Effects = false },
		"logo":           func(c *branding.Content) { c.Logo = &logo },
		"cover":          func(c *branding.Content) { c.Cover = &logo },
		"google_rating":  func(c *branding.Content) { c.GoogleRating = "4.5" },
		"google_reviews": func(c *branding.Content) { c.GoogleReviews = 3 },
	} {
		c := valid()
		change(&c)
		if c.Hash() == base {
			t.Errorf("%s: the hash does not change", name)
		}
		if got := branding.ChangedFields(a, c); len(got) != 1 || got[0] != name {
			t.Errorf("%s: changed fields %v", name, got)
		}
	}
}

func FuzzValidate(f *testing.F) {
	f.Add("E2E Cafe", "#ff6a1a", "4.5", int32(3))
	f.Add("a\x00b", "#ZZZZZZ", "5.1", int32(-1))
	f.Add("\u202e", "#fff", "4.65", int32(0))
	f.Fuzz(func(t *testing.T, name, colour, rating string, reviews int32) {
		c := valid()
		c.DisplayName, c.MainColour, c.GoogleRating, c.GoogleReviews = name, colour, rating, reviews
		got, err := branding.Validate(c)
		if err != nil {
			return
		}
		// What is accepted is in its stored form and passes again unchanged.
		again, err := branding.Validate(got)
		if err != nil || again.Hash() != got.Hash() {
			t.Fatalf("not stable: %v (%q %q %q %d)", err, got.DisplayName, got.MainColour, got.GoogleRating, got.GoogleReviews)
		}
	})
}

// The Branding page refuses a colour before saving by the same limit: its test
// reads the same cases.
func TestContrastCases(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../../packages/menu-render/src/contrast-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Template, Colour string
		Reads            bool
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases {
		_, err := branding.Validate(branding.Content{DisplayName: "E2E Cafe", Template: c.Template, MainColour: c.Colour})
		if got := err == nil; got != c.Reads {
			t.Errorf("%s takes %s: %v, want %v", c.Template, c.Colour, got, c.Reads)
		}
	}
}
