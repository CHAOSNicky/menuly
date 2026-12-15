package httpx_test

import (
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

const domain = "menuly.co.in"

func TestGroupOf(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		host string
		want httpx.Group
		ok   bool
	}{
		{"app.menuly.co.in", httpx.GroupApp, true},
		{"APP.menuly.co.in.", httpx.GroupApp, true},
		{"app.menuly.co.in:443", httpx.GroupApp, true},
		{"admin.menuly.co.in", httpx.GroupAdmin, true},
		{"abc.menuly.co.in", httpx.GroupRestaurantHost, true},
		{"cafe-one.menuly.co.in", httpx.GroupRestaurantHost, true},
		{"menuly.co.in", httpx.GroupApex, true},
		{"menuly.co.in.", httpx.GroupApex, true},
		{"127.0.0.1:8080", httpx.GroupLoopback, true},
		{"127.0.0.1", httpx.GroupLoopback, true},
		{"[::1]:8080", httpx.GroupLoopback, true},
		{"[::1]", httpx.GroupLoopback, true},
		{"::1", httpx.GroupLoopback, true},
		{"[2001:db8::1]", "", false},
		{"a.b.menuly.co.in", "", false},
		{"evil.com", "", false},
		{"app.menuly.co.in.evil.com", "", false},
		{"xn--80ak6aa92e.menuly.co.in", "", false},
		{"ab.menuly.co.in", "", false},
		{"-ab.menuly.co.in", "", false},
		{"app.menuly.co.in..", "", false},
		{"Kafe.menuly.co.in", "", false}, // Kelvin sign folds to "k"
		{"evilmenuly.co.in", "", false},
		{"10.0.0.1", "", false},
		{"[2001:db8::1]:443", "", false},
		{"localhost", "", false},
		{"", "", false},
	} {
		got, ok := httpx.GroupOf(c.host, domain)
		if got != c.want || ok != c.ok {
			t.Errorf("GroupOf(%q) = %q, %v; want %q, %v", c.host, got, ok, c.want, c.ok)
		}
	}
}

// The restaurant-host rule agrees with tenancy.ParseRestaurantHost, which
// Caddy's TLS check uses (for hosts without a port).
func TestGroupOfAgreesWithRestaurantHostParser(t *testing.T) {
	t.Parallel()
	for _, h := range []string{
		"abc.menuly.co.in", "ABC.menuly.co.in.", "a-b-c.menuly.co.in", "a--b.menuly.co.in",
		"ab.menuly.co.in", "app.menuly.co.in", "admin.menuly.co.in", "x.y.menuly.co.in",
		"menuly.co.in", "abc.menuly.co.in.evil.com", "abc-.menuly.co.in",
		"a234567890123456789012345678901234567890.menuly.co.in", "a23456789012345678901234567890123456789.menuly.co.in",
	} {
		_, want := tenancy.ParseRestaurantHost(h, domain)
		g, ok := httpx.GroupOf(h, domain)
		if got := ok && g == httpx.GroupRestaurantHost; got != want {
			t.Errorf("%q: GroupOf restaurant host = %v, ParseRestaurantHost = %v", h, got, want)
		}
	}
}

func TestOrigin(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		group        httpx.Group
		domain, port string
		want         string
	}{
		{httpx.GroupApp, domain, "", "https://app.menuly.co.in"},
		{httpx.GroupAdmin, domain, "", "https://admin.menuly.co.in"},
		{httpx.GroupApp, "menuly.localhost", "8443", "https://app.menuly.localhost:8443"},
		{httpx.GroupApex, domain, "", "https://menuly.co.in"},
		{httpx.GroupRestaurantHost, domain, "", ""},
		{httpx.GroupLoopback, domain, "", ""},
	} {
		if got := httpx.Origin(c.group, c.domain, c.port); got != c.want {
			t.Errorf("Origin(%q, %q, %q) = %q, want %q", c.group, c.domain, c.port, got, c.want)
		}
	}
}

func FuzzGroupOf(f *testing.F) {
	for _, s := range []string{"app.menuly.co.in", "abc.menuly.co.in:1", "[::1]", "K.menuly.co.in", "a..menuly.co.in", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, host string) {
		g, ok := httpx.GroupOf(host, domain)
		if ok != (g != "") {
			t.Fatalf("GroupOf(%q) = %q, %v", host, g, ok)
		}
	})
}
