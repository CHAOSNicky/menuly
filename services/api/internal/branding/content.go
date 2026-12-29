// Package branding holds a restaurant's branding as governed content: its name,
// texts, pictures, menu design and colours, their versions and who allowed each
// (D-116, D-143, D-144, D-192, D-194).
package branding

import (
	"crypto/sha256"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// The limits of the texts, in characters.
const (
	maxName        = 120
	maxSlogan      = 60
	maxDescription = 600
)

// Content is what one version of the branding holds.
type Content struct {
	DisplayName  string
	Slogan       string
	Description  string
	Template     string // TemplateEmber or TemplateBlossom
	MainColour   string // "#rrggbb"; "": the design's own
	AccentColour string // "#rrggbb"; "": the design's own
	Effects      bool
	Logo, Cover  *uuid.UUID
	GoogleRating string // "", or "1.0" to "5.0"
	// GoogleReviews is the number of reviews of the rating; 0 without one.
	GoogleReviews int32
}

var (
	colourForm = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	ratingForm = regexp.MustCompile(`^[1-5](\.[0-9])?$`)
)

// Validate returns c in the one form it is stored in: texts trimmed, colours in
// lower case and the rating with one decimal. A content that breaks a rule is a
// validation error that names each field.
func Validate(c Content) (Content, error) {
	c.DisplayName, c.Slogan, c.Description = strings.TrimSpace(c.DisplayName), strings.TrimSpace(c.Slogan), strings.TrimSpace(c.Description)
	c.MainColour, c.AccentColour = strings.ToLower(c.MainColour), strings.ToLower(c.AccentColour)
	bad := map[string]string{}

	text := func(field, s string, limit int) {
		switch {
		case plaintext.Valid(s, limit):
		case !plaintext.Valid(s, utf8.RuneCountInString(s)):
			bad[field] = "control_character"
		default:
			bad[field] = "too_long"
		}
	}
	text("display_name", c.DisplayName, maxName)
	if c.DisplayName == "" {
		bad["display_name"] = "name_required"
	}
	text("slogan", c.Slogan, maxSlogan)
	text("description", c.Description, maxDescription)

	background, known := backgrounds[c.Template]
	if !known {
		bad["template"] = "unknown"
	}
	for field, colour := range map[string]string{"main_colour": c.MainColour, "accent_colour": c.AccentColour} {
		if colour != "" && !colourForm.MatchString(colour) {
			bad[field] = "colour_invalid"
		}
	}
	// The accent is adjusted while drawing; the main colour must hold its own.
	if known && c.MainColour != "" && bad["main_colour"] == "" && Contrast(c.MainColour, background) < minContrast {
		bad["main_colour"] = "colour_too_close"
	}
	c.GoogleRating = checkRating(c.GoogleRating, c.GoogleReviews, bad)

	if len(bad) > 0 {
		return Content{}, apperr.Invalid("validation", bad)
	}
	return c, nil
}

// checkRating returns the rating with one decimal and adds what is wrong with
// it or its number of reviews to bad.
func checkRating(rating string, reviews int32, bad map[string]string) string {
	if reviews < 0 {
		bad["google_reviews"] = "invalid"
		return rating
	}
	if rating == "" {
		if reviews > 0 {
			bad["google_rating"] = "required"
		}
		return ""
	}
	if !ratingForm.MatchString(rating) {
		bad["google_rating"] = "invalid"
		return rating
	}
	if len(rating) == 1 {
		rating += ".0"
	}
	if rating > "5.0" { // one digit, a point and one digit order as text
		bad["google_rating"] = "invalid"
		return rating
	}
	if reviews == 0 {
		bad["google_reviews"] = "required"
	}
	return rating
}

// fields are the fields of c by the names of the API, in the order they are
// told in.
func (c Content) fields() []field {
	id := func(p *uuid.UUID) string {
		if p == nil {
			return ""
		}
		return p.String()
	}
	return []field{
		{"display_name", c.DisplayName}, {"slogan", c.Slogan}, {"description", c.Description},
		{"template", c.Template}, {"main_colour", c.MainColour}, {"accent_colour", c.AccentColour},
		{"effects", c.Effects}, {"logo", id(c.Logo)}, {"cover", id(c.Cover)},
		{"google_rating", c.GoogleRating}, {"google_reviews", c.GoogleReviews},
	}
}

type field struct {
	name  string
	value any
}

// Hash is the SHA-256 of the canonical content, which approvals reference
// (D-11). encoding/json writes the keys of a map in alphabetical order.
func (c Content) Hash() [32]byte {
	m := map[string]any{}
	for _, f := range c.fields() {
		m[f.name] = f.value
	}
	raw, err := json.Marshal(m)
	if err != nil { // strings, a bool and a number always marshal
		panic("branding: " + err.Error())
	}
	return sha256.Sum256(raw)
}

// ChangedFields names the fields in which b differs from a.
func ChangedFields(a, b Content) []string {
	before, after := a.fields(), b.fields()
	out := []string{}
	for i, f := range after {
		if f.value != before[i].value {
			out = append(out, f.name)
		}
	}
	return out
}
