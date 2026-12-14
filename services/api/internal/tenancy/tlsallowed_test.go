package tenancy

import (
	"regexp"
	"strings"
	"testing"
)

const base = "menuly.co.in"

func TestParseRestaurantHost(t *testing.T) {
	cases := []struct {
		name, in, slug string
		ok             bool
	}{
		{"plain", "cafe.menuly.co.in", "cafe", true},
		{"upper case and trailing dot", "CAFE.menuly.co.in.", "cafe", true},
		{"hyphen", "my-cafe.menuly.co.in", "my-cafe", true},
		{"digits", "123.menuly.co.in", "123", true},
		{"40 characters", strings.Repeat("a", 40) + ".menuly.co.in", strings.Repeat("a", 40), true},
		{"41 characters", strings.Repeat("a", 41) + ".menuly.co.in", "", false},
		{"port", "cafe.menuly.co.in:443", "", false},
		{"nested label", "a.b.menuly.co.in", "", false},
		{"bare domain", "menuly.co.in", "", false},
		{"app", "app.menuly.co.in", "", false},
		{"admin", "admin.menuly.co.in", "", false},
		{"punycode", "xn--caf-dma.menuly.co.in", "", false},
		{"too short", "ca.menuly.co.in", "", false},
		{"leading hyphen", "-cafe.menuly.co.in", "", false},
		{"trailing hyphen", "cafe-.menuly.co.in", "", false},
		{"double hyphen", "ca--fe.menuly.co.in", "", false},
		{"underscore", "ca_fe.menuly.co.in", "", false},
		{"other domain", "cafe.example.com", "", false},
		{"suffix trick", "cafe.evil-menuly.co.in", "", false},
		{"suffix without dot", "cafemenuly.co.in", "", false},
		{"two trailing dots", "cafe.menuly.co.in..", "", false},
		{"empty", "", "", false},
		{"dot only", ".", "", false},
		{"300 characters", strings.Repeat("a", 300), "", false},
		{"300 character label", strings.Repeat("a", 300) + ".menuly.co.in", "", false},
		{"ipv6 literal", "[::1]", "", false},
		{"unicode", "café.menuly.co.in", "", false},
		{"space", "ca fe.menuly.co.in", "", false},
		{"null byte", "cafe\x00.menuly.co.in", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			slug, ok := ParseRestaurantHost(c.in, base)
			if ok != c.ok || slug != c.slug {
				t.Fatalf("ParseRestaurantHost(%q) = %q, %v; want %q, %v", c.in, slug, ok, c.slug, c.ok)
			}
		})
	}
}

var wantSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9]|-[a-z0-9]){1,}$`)

func FuzzParseRestaurantHost(f *testing.F) {
	for _, s := range []string{"cafe.menuly.co.in", "CAFE.menuly.co.in.", "a.b.menuly.co.in", "", ".", "xn--a.menuly.co.in",
		strings.Repeat("a", 300), "app.menuly.co.in", "-a-.menuly.co.in", "a\x00b.menuly.co.in"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		slug, ok := ParseRestaurantHost(in, base)
		if !ok {
			if slug != "" {
				t.Fatalf("not ok but slug %q", slug)
			}
			return
		}
		if len(slug) < 3 || len(slug) > 40 || !wantSlugPattern.MatchString(slug) || strings.Contains(slug, "--") || strings.HasSuffix(slug, "-") {
			t.Fatalf("accepted a bad slug %q from %q", slug, in)
		}
		if slug == "app" || slug == "admin" {
			t.Fatalf("accepted the reserved host %q", slug)
		}
		if want := strings.TrimSuffix(strings.ToLower(in), "."); slug+"."+base != want {
			t.Fatalf("slug %q does not rebuild the normalised input %q", slug, want)
		}
	})
}
