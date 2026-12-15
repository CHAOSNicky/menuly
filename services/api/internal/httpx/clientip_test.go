package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

func TestClientIP(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		peer   string
		header []string
		want   string
	}{
		{"loopback peer, one forwarded address", "127.0.0.1:5000", []string{"203.0.113.7"}, "203.0.113.7"},
		{"loopback IPv6 peer", "[::1]:5000", []string{" 2001:db8::7 "}, "2001:db8::7"},
		{"non-loopback peer ignores the header", "198.51.100.2:5000", []string{"203.0.113.7"}, "198.51.100.2"},
		{"two values in one header", "127.0.0.1:5000", []string{"203.0.113.7, 198.51.100.9"}, "127.0.0.1"},
		{"two headers", "127.0.0.1:5000", []string{"203.0.113.7", "198.51.100.9"}, "127.0.0.1"},
		{"not an address", "127.0.0.1:5000", []string{"unknown"}, "127.0.0.1"},
		{"no header", "127.0.0.1:5000", nil, "127.0.0.1"},
		{"mapped peer", "[::ffff:198.51.100.2]:5000", nil, "198.51.100.2"},
		{"peer without port", "198.51.100.2", nil, "198.51.100.2"},
		{"unparsable peer", "garbage", []string{"203.0.113.7"}, "::"},
		{"empty peer", "", nil, "::"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.RemoteAddr = c.peer
			for _, v := range c.header {
				req.Header.Add("X-Forwarded-For", v)
			}
			got := httpx.ClientIP(req)
			if !got.IsValid() || got != netip.MustParseAddr(c.want) {
				t.Errorf("ClientIP = %v, want %s", got, c.want)
			}
		})
	}
}

// X-Forwarded-Host never changes the group: only the Host header counts.
func TestForwardedHostNeverChangesGroup(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.Host = "abc.menuly.co.in"
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("X-Forwarded-Host", "admin.menuly.co.in")
	if g, ok := httpx.RequestGroup(req, domain); !ok || g != httpx.GroupRestaurantHost {
		t.Fatalf("RequestGroup = %q, %v", g, ok)
	}
}
