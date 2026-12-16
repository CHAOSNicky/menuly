package tenancy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
)

// hostCheck calls GET /internal/host-check as Caddy does: from a loopback
// peer, with the visitor's Host and the original URI.
func (e *memberEnv) hostCheck(peer, host, uri string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, "/internal/host-check", nil)
	req.RemoteAddr, req.Host = peer, host
	if uri != "" {
		req.Header.Set("X-Menuly-Original-URI", uri)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	return rec
}

// A slug change makes the old host redirect for good, through the real route
// table, the access guard and the app_public pool.
func TestHostCheckFollowsSlugChanges(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	const loopback = "127.0.0.1:50000"

	expect(t, "current", e.hostCheck(loopback, "alpha.menuly.co.in", "/menu"), http.StatusOK, "")
	expect(t, "unknown", e.hostCheck(loopback, "nobody.menuly.co.in", "/menu"), http.StatusNotFound, "not_found")

	expect(t, "change", e.send(admin, http.MethodPost, adminRestaurant(restA)+"/slug", map[string]any{"slug": "alpha-two", "version": 1}), http.StatusOK, "")
	rec := e.hostCheck(loopback, "alpha.menuly.co.in", "/menu?lang=kn")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "https://alpha-two.menuly.co.in/menu?lang=kn" {
		t.Errorf("old host: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	expect(t, "new host", e.hostCheck(loopback, "alpha-two.menuly.co.in", "/menu"), http.StatusOK, "")

	// A second change: both earlier slugs go to the newest one.
	expect(t, "second change", e.send(admin, http.MethodPost, adminRestaurant(restA)+"/slug", map[string]any{"slug": "alpha-three", "version": 2}), http.StatusOK, "")
	for _, old := range []string{"alpha", "alpha-two"} {
		rec := e.hostCheck(loopback, old+".menuly.co.in", "/")
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "https://alpha-three.menuly.co.in/" {
			t.Errorf("%s: %d %q", old, rec.Code, rec.Header().Get("Location"))
		}
	}
	// Another restaurant's host is not touched.
	expect(t, "other restaurant", e.hostCheck(loopback, "bravo.menuly.co.in", "/"), http.StatusOK, "")
}

// The route answers a loopback peer only, whatever the Host or a forwarded
// address says; the dashboards' hosts and the apex are not restaurant hosts.
func TestHostCheckRouteAccess(t *testing.T) {
	e := newMemberEnv(t)
	for _, c := range []struct {
		name, peer, host string
		want             int
	}{
		{"loopback peer", "127.0.0.1:50000", "alpha.menuly.co.in", http.StatusOK},
		{"public peer", "192.0.2.10:50000", "alpha.menuly.co.in", http.StatusNotFound},
		{"loopback Host from a public peer", "192.0.2.10:50000", "127.0.0.1:8080", http.StatusNotFound},
		{"app host", "127.0.0.1:50000", "app.menuly.co.in", http.StatusNotFound},
		{"admin host", "127.0.0.1:50000", "admin.menuly.co.in", http.StatusNotFound},
		{"apex", "127.0.0.1:50000", "menuly.co.in", http.StatusNotFound},
	} {
		rec := e.hostCheck(c.peer, c.host, "/")
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
		if c.want == http.StatusNotFound && rec.Header().Get("Location") != "" {
			t.Errorf("%s: a 404 carries a Location", c.name)
		}
	}
}
