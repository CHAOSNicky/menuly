package tenancy

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestValidateProfile(t *testing.T) {
	valid := ProfileInput{Phone: "+919876543210", WhatsApp: "+916000000000", Email: "hello@example.test", AddressLine1: "12 Example Road",
		AddressLine2: "Block C", Locality: "Indiranagar", City: "Mysuru", Pincode: "560038", MapsURL: "https://maps.example.test/place/1"}
	with := func(f func(*ProfileInput)) ProfileInput {
		p := valid
		f(&p)
		return p
	}
	cases := []struct {
		name  string
		in    ProfileInput
		field string // "" = valid
		want  ProfileInput
	}{
		{"all fields", valid, "", valid},
		{"empty profile gets the default city", ProfileInput{}, "", ProfileInput{City: "Bengaluru"}},
		{"values are trimmed", with(func(p *ProfileInput) { p.Locality = "  Indiranagar  "; p.Phone = " +919876543210 " }), "", valid},
		{"whitespace only is empty", with(func(p *ProfileInput) { p.Locality = "   "; p.City = " " }), "",
			with(func(p *ProfileInput) { p.Locality = ""; p.City = "Bengaluru" })},
		{"phone without +91", with(func(p *ProfileInput) { p.Phone = "9876543210" }), "phone", ProfileInput{}},
		{"phone starting with 5", with(func(p *ProfileInput) { p.Phone = "+915876543210" }), "phone", ProfileInput{}},
		{"phone too short", with(func(p *ProfileInput) { p.Phone = "+91987654321" }), "phone", ProfileInput{}},
		{"phone too long", with(func(p *ProfileInput) { p.Phone = "+9198765432101" }), "phone", ProfileInput{}},
		{"phone with a Devanagari digit", with(func(p *ProfileInput) { p.Phone = "+91987654321३" }), "phone", ProfileInput{}},
		{"whatsapp abroad", with(func(p *ProfileInput) { p.WhatsApp = "+441234567890" }), "whatsapp", ProfileInput{}},
		{"email without domain", with(func(p *ProfileInput) { p.Email = "a@" }), "email", ProfileInput{}},
		{"email with a display name", with(func(p *ProfileInput) { p.Email = "A <a@example.test>" }), "email", ProfileInput{}},
		{"email too long", with(func(p *ProfileInput) { p.Email = strings.Repeat("a", 250) + "@example.test" }), "email", ProfileInput{}},
		{"address line 200 characters", with(func(p *ProfileInput) { p.AddressLine1 = strings.Repeat("ಅ", 200) }), "", with(func(p *ProfileInput) { p.AddressLine1 = strings.Repeat("ಅ", 200) })},
		{"address line 201 characters", with(func(p *ProfileInput) { p.AddressLine1 = strings.Repeat("ಅ", 201) }), "address_line1", ProfileInput{}},
		{"address line 2 too long", with(func(p *ProfileInput) { p.AddressLine2 = strings.Repeat("x", 201) }), "address_line2", ProfileInput{}},
		{"locality too long", with(func(p *ProfileInput) { p.Locality = strings.Repeat("x", 201) }), "locality", ProfileInput{}},
		{"city 81 characters", with(func(p *ProfileInput) { p.City = strings.Repeat("x", 81) }), "city", ProfileInput{}},
		{"newline in text", with(func(p *ProfileInput) { p.AddressLine1 = "a\nb" }), "address_line1", ProfileInput{}},
		{"NUL in text", with(func(p *ProfileInput) { p.Locality = "a\x00b" }), "locality", ProfileInput{}},
		{"invalid UTF-8", with(func(p *ProfileInput) { p.Locality = "a\xffb" }), "locality", ProfileInput{}},
		{"pincode with a leading zero", with(func(p *ProfileInput) { p.Pincode = "012345" }), "pincode", ProfileInput{}},
		{"pincode with five digits", with(func(p *ProfileInput) { p.Pincode = "56003" }), "pincode", ProfileInput{}},
		{"pincode with a letter", with(func(p *ProfileInput) { p.Pincode = "56003a" }), "pincode", ProfileInput{}},
		{"http maps link", with(func(p *ProfileInput) { p.MapsURL = "http://maps.example.test/x" }), "maps_url", ProfileInput{}},
		{"javascript maps link", with(func(p *ProfileInput) { p.MapsURL = "javascript:alert(1)" }), "maps_url", ProfileInput{}},
		{"maps link without host", with(func(p *ProfileInput) { p.MapsURL = "https:///x" }), "maps_url", ProfileInput{}},
		{"maps link with a space", with(func(p *ProfileInput) { p.MapsURL = "https://maps.example.test/a b" }), "maps_url", ProfileInput{}},
		{"maps link with credentials", with(func(p *ProfileInput) { p.MapsURL = "https://user:pw@maps.example.test/x" }), "maps_url", ProfileInput{}},
		{"maps link of 500 characters", with(func(p *ProfileInput) { p.MapsURL = "https://e.test/" + strings.Repeat("x", 485) }), "", with(func(p *ProfileInput) { p.MapsURL = "https://e.test/" + strings.Repeat("x", 485) })},
		{"maps link of 501 characters", with(func(p *ProfileInput) { p.MapsURL = "https://e.test/" + strings.Repeat("x", 486) }), "maps_url", ProfileInput{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, errs := validateProfile(c.in)
			if c.field == "" {
				if len(errs) != 0 || got != c.want {
					t.Fatalf("got %+v, errors %v; want %+v", got, errs, c.want)
				}
				return
			}
			if errs[c.field] != "invalid" || len(errs) != 1 {
				t.Fatalf("errors %v, want only %s", errs, c.field)
			}
		})
	}
}

func FuzzValidateProfile(f *testing.F) {
	for _, s := range []string{"", "+919876543210", "9876543210", "a\nb", "\xff", "https://e.test/x", "https://u:p@e.test", "javascript:x", "0123456", strings.Repeat("ಅ", 300)} {
		f.Add(s, s, s, s)
	}
	f.Fuzz(func(t *testing.T, phone, email, text, link string) {
		got, errs := validateProfile(ProfileInput{Phone: phone, Email: email, Locality: text, MapsURL: link, Pincode: phone})
		if len(errs) != 0 {
			return
		}
		// What passes fits the database's column checks.
		if got.Phone != "" && !phonePattern.MatchString(got.Phone) {
			t.Errorf("phone %q passed", got.Phone)
		}
		if got.MapsURL != "" && (!strings.HasPrefix(got.MapsURL, "https://") || len(got.MapsURL) > 500 || strings.ContainsFunc(got.MapsURL, unicode.IsSpace)) {
			t.Errorf("maps link %q passed", got.MapsURL)
		}
		if utf8.RuneCountInString(got.Locality) > 200 || strings.ContainsFunc(got.Locality, unicode.IsControl) || !utf8.ValidString(got.Locality) {
			t.Errorf("locality %q passed", got.Locality)
		}
		if got.City == "" {
			t.Error("city is empty after validation")
		}
	})
}
