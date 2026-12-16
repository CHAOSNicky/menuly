package tenancy

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

// Limits of the contact fields (D-44 basic fields, D-105), in characters. The
// database holds the same limits as check constraints (migration 00008).
const (
	maxAddressChars = 200
	maxCityChars    = 80
	maxMapsURLChars = 500
	// maxProfileEmailChars is the column's limit (migration 00008).
	maxProfileEmailChars = 254
	defaultCity          = "Bengaluru"
)

var (
	// phonePattern is an Indian mobile number in E.164 form (D-105). The form
	// takes 10 digits and adds +91; the API stores and accepts only this.
	phonePattern   = regexp.MustCompile(`^\+91[6-9][0-9]{9}$`)
	pincodePattern = regexp.MustCompile(`^[1-9][0-9]{5}$`)
)

// ProfileInput is a restaurant's contact details and address. An empty field
// is not set; the city falls back to Bengaluru.
type ProfileInput struct {
	Phone, WhatsApp, Email               string
	AddressLine1, AddressLine2, Locality string
	City, Pincode, MapsURL               string
}

// profileFields lists the fields in the order events name them.
var profileFields = []string{"phone", "whatsapp", "email", "address_line1", "address_line2", "locality", "city", "pincode", "maps_url"}

// values returns the fields by name.
func (p ProfileInput) values() map[string]string {
	return map[string]string{"phone": p.Phone, "whatsapp": p.WhatsApp, "email": p.Email, "address_line1": p.AddressLine1,
		"address_line2": p.AddressLine2, "locality": p.Locality, "city": p.City, "pincode": p.Pincode, "maps_url": p.MapsURL}
}

// changedFields names the fields in which a and b differ, in profileFields order.
func changedFields(a, b ProfileInput) []string {
	av, bv := a.values(), b.values()
	var out []string
	for _, f := range profileFields {
		if av[f] != bv[f] {
			out = append(out, f)
		}
	}
	return out
}

// validateProfile trims every field and checks it. It returns the clean
// input, or the field names with the code "invalid". No value appears in the
// result of a failure.
func validateProfile(in ProfileInput) (ProfileInput, map[string]string) {
	errs := map[string]string{}
	out := ProfileInput{
		Phone: strings.TrimSpace(in.Phone), WhatsApp: strings.TrimSpace(in.WhatsApp), Email: strings.TrimSpace(in.Email),
		AddressLine1: strings.TrimSpace(in.AddressLine1), AddressLine2: strings.TrimSpace(in.AddressLine2),
		Locality: strings.TrimSpace(in.Locality), City: strings.TrimSpace(in.City), Pincode: strings.TrimSpace(in.Pincode),
		MapsURL: strings.TrimSpace(in.MapsURL),
	}
	if out.City == "" {
		out.City = defaultCity
	}
	bad := func(field string) { errs[field] = "invalid" }
	for field, s := range map[string]string{"phone": out.Phone, "whatsapp": out.WhatsApp} {
		if s != "" && !phonePattern.MatchString(s) {
			bad(field)
		}
	}
	if out.Email != "" {
		if _, err := identity.ValidateEmail(out.Email); err != nil || utf8.RuneCountInString(out.Email) > maxProfileEmailChars {
			bad("email")
		}
	}
	for field, t := range map[string]struct {
		s   string
		max int
	}{
		"address_line1": {out.AddressLine1, maxAddressChars}, "address_line2": {out.AddressLine2, maxAddressChars},
		"locality": {out.Locality, maxAddressChars}, "city": {out.City, maxCityChars},
	} {
		if !plainText(t.s, t.max) {
			bad(field)
		}
	}
	if out.Pincode != "" && !pincodePattern.MatchString(out.Pincode) {
		bad("pincode")
	}
	if out.MapsURL != "" && !validMapsURL(out.MapsURL) {
		bad("maps_url")
	}
	if len(errs) != 0 {
		return ProfileInput{}, errs
	}
	return out, nil
}

// plainText reports whether s is valid UTF-8 of at most max characters
// without control characters (no line breaks, no NUL).
func plainText(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsFunc(s, unicode.IsControl)
}

// validMapsURL accepts an https link with a host, no credentials, no white
// space or control characters, and at most 500 characters.
func validMapsURL(s string) bool {
	if !strings.HasPrefix(s, "https://") || !plainText(s, maxMapsURLChars) || strings.ContainsFunc(s, unicode.IsSpace) {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
