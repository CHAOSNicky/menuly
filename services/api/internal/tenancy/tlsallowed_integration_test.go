package tenancy_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"

	"io"
	"log/slog"
	"time"
)

func TestTLSAllowed(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	id := uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'newcafe', 'Cafe')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'oldcafe')`, id); err != nil {
		t.Fatal(err)
	}

	logger := logging.New(io.Discard, "test", "v1")
	handler := httpserver.Handler(logger, health.New(slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second),
		httpserver.Routes{TLSAllowed: tenancy.NewTLSAllowed("menuly.co.in", store.New(d.Pools.Public), logger)})

	ask := func(domain string) (*http.Request, *httptest.ResponseRecorder) {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/internal/tls/allowed?domain="+url.QueryEscape(domain), nil)
		req.Host = "127.0.0.1:8080" // what Caddy's ask request carries
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return req, rec
	}
	cases := []struct {
		domain string
		status int
	}{
		{"newcafe.menuly.co.in", 200},  // current slug
		{"oldcafe.menuly.co.in", 200},  // retired slug
		{"nothere.menuly.co.in", 404},  // unknown
		{"www.menuly.co.in", 404},      // unknown (reserved words are blocked at slug creation, T6)
		{"app.menuly.co.in", 404},      // an infrastructure host
		{"NEWCAFE.menuly.co.in.", 200}, // normalised
		{"newcafe.menuly.co.in:443", 404},
		{"", 404},
	}
	for _, c := range cases {
		req, rec := ask(c.domain)
		if rec.Code != c.status {
			t.Errorf("domain %q: status %d, want %d", c.domain, rec.Code, c.status)
		}
		openapitest.Check(t, req, rec)
	}

	// A missing parameter is the same "no".
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/internal/tls/allowed", nil)
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Errorf("no domain: status %d", rec.Code)
	}

	// Database closed: 503 problem, which Caddy treats as "no".
	d.Pools.Public.Close()
	req2, rec2 := ask("uncached.menuly.co.in")
	if rec2.Code != 503 || rec2.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("closed database: status %d, content type %q", rec2.Code, rec2.Header().Get("Content-Type"))
	}
	openapitest.Check(t, req2, rec2)
}
