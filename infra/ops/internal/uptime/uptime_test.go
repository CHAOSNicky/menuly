package uptime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A fake CloudFront: the apex answers /q/{code}; menu hosts answer the snapshot.
func fakeEdge(t *testing.T, redirectTo, name string, menuStatus int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "staging.menuly.co.in" && strings.HasPrefix(r.URL.Path, "/q/"):
			w.Header().Set("Location", redirectTo)
			w.WriteHeader(http.StatusFound)
		case strings.HasSuffix(r.Host, ".staging.menuly.co.in") && strings.HasPrefix(r.URL.Path, "/api/public/menus/"):
			w.WriteHeader(menuStatus)
			_, _ = w.Write([]byte(`{"restaurant":{"name":"` + name + `"},"categories":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func checker(srv *httptest.Server) *Checker {
	u, _ := url.Parse(srv.URL)
	tr := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (netConn, error) {
		return (&dialer{}).DialContext(ctx, network, u.Host)
	}}
	c := NewClient()
	c.Transport = tr
	return &Checker{Cfg: Config{ApexHost: "staging.menuly.co.in", EnvDomain: "staging.menuly.co.in",
		UserAgent: "test", RetryDelay: time.Millisecond, Scheme: "http"}, Client: c}
}

func TestCheck(t *testing.T) {
	target := Target{RestaurantID: "r1", Slug: "dosa-corner", QRCode: "AB12CD34", ExpectedName: "Dosa Corner"}
	cases := []struct {
		name       string
		redirect   string
		menuName   string
		menuStatus int
		ok         bool
	}{
		{"healthy", "https://dosa-corner.staging.menuly.co.in", "Dosa Corner", 200, true},
		{"wrong redirect", "https://other.staging.menuly.co.in", "Dosa Corner", 200, false},
		{"plain http redirect", "http://dosa-corner.staging.menuly.co.in", "Dosa Corner", 200, false},
		{"menu error", "https://dosa-corner.staging.menuly.co.in", "Dosa Corner", 503, false},
		{"wrong restaurant", "https://dosa-corner.staging.menuly.co.in", "Idli House", 200, false},
	}
	for _, c := range cases {
		srv := fakeEdge(t, c.redirect, c.menuName, c.menuStatus)
		r := checker(srv).Check(context.Background(), target)
		srv.Close()
		if r.OK != c.ok {
			t.Errorf("%s: ok=%v (%s), want %v", c.name, r.OK, r.Reason, c.ok)
		}
		if !c.ok && r.Attempts != 2 {
			t.Errorf("%s: %d attempts, want 2 (one retry)", c.name, r.Attempts)
		}
	}
}

func TestContainsString(t *testing.T) {
	var doc any = map[string]any{"a": []any{map[string]any{"name": " Dosa Corner "}}}
	if !containsString(doc, "Dosa Corner") {
		t.Fatal("nested name not found")
	}
	if containsString(doc, "Dosa") {
		t.Fatal("partial match accepted")
	}
}
