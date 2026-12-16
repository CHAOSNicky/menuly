package tenancy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// fakeHosts answers CurrentSlugFor from a map of slug to current slug.
type fakeHosts struct {
	current map[string]string
	err     error
	calls   int
}

func (f *fakeHosts) CurrentSlugFor(_ context.Context, slug string) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	if cur, ok := f.current[slug]; ok {
		return cur, nil
	}
	return "", pgx.ErrNoRows
}

func hostCheck(t *testing.T, store HostStore, host, uri string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var logs strings.Builder
	h := NewHostCheck("menuly.co.in", store, slog.New(slog.NewJSONHandler(&logs, nil)))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/host-check", nil)
	req.Host = host
	if uri != "-" {
		req.Header.Set("X-Menuly-Original-URI", uri)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, logs.String()
}

func TestHostCheck(t *testing.T) {
	store := &fakeHosts{current: map[string]string{"new-cafe": "new-cafe", "old-cafe": "new-cafe", "older-cafe": "new-cafe"}}
	cases := []struct {
		name, host, uri string
		status          int
		location        string
		storeCalls      int
	}{
		{"current slug", "new-cafe.menuly.co.in", "/menu?x=1", http.StatusOK, "", 1},
		{"retired slug keeps path and query", "old-cafe.menuly.co.in", "/menu?x=1", http.StatusMovedPermanently, "https://new-cafe.menuly.co.in/menu?x=1", 1},
		{"retired slug, root", "older-cafe.menuly.co.in", "/", http.StatusMovedPermanently, "https://new-cafe.menuly.co.in/", 1},
		{"retired slug, host in capitals", "OLD-CAFE.menuly.co.in", "/a/b", http.StatusMovedPermanently, "https://new-cafe.menuly.co.in/a/b", 1},
		{"retired slug, trailing dot", "old-cafe.menuly.co.in.", "/a", http.StatusMovedPermanently, "https://new-cafe.menuly.co.in/a", 1},
		{"retired slug, no original URI", "old-cafe.menuly.co.in", "-", http.StatusMovedPermanently, "https://new-cafe.menuly.co.in/", 1},
		{"retired slug in local development", "old-cafe.menuly.co.in:8443", "/menu", http.StatusMovedPermanently, "https://new-cafe.menuly.co.in:8443/menu", 1},
		{"unknown slug", "nobody.menuly.co.in", "/", http.StatusNotFound, "", 1},
		{"app host", "app.menuly.co.in", "/", http.StatusNotFound, "", 0},
		{"admin host", "admin.menuly.co.in", "/", http.StatusNotFound, "", 0},
		{"apex", "menuly.co.in", "/", http.StatusNotFound, "", 0},
		{"nested label", "a.old-cafe.menuly.co.in", "/", http.StatusNotFound, "", 0},
		{"another domain", "old-cafe.example.test", "/", http.StatusNotFound, "", 0},
		{"loopback address", "127.0.0.1", "/", http.StatusNotFound, "", 0},
		{"invalid slug", "-old-cafe.menuly.co.in", "/", http.StatusNotFound, "", 0},
		{"short slug", "ab.menuly.co.in", "/", http.StatusNotFound, "", 0},
		{"port that is no number", "old-cafe.menuly.co.in:abc", "/", http.StatusNotFound, "", 0},
		{"empty host", "", "/", http.StatusNotFound, "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store.calls = 0
			rec, _ := hostCheck(t, store, c.host, c.uri)
			if rec.Code != c.status || rec.Header().Get("Location") != c.location || store.calls != c.storeCalls {
				t.Fatalf("status %d (want %d), Location %q (want %q), store calls %d (want %d)",
					rec.Code, c.status, rec.Header().Get("Location"), c.location, store.calls, c.storeCalls)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control %q, want no-store", got)
			}
			if c.status == http.StatusNotFound && rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("404 content type %q", rec.Header().Get("Content-Type"))
			}
		})
	}
}

// A slug that passes through Caddy's forward_auth is the visitor's: the
// original URI is theirs too, and must never move a redirect to another host.
func TestHostCheckRedirectStaysOnDomain(t *testing.T) {
	store := &fakeHosts{current: map[string]string{"old-cafe": "new-cafe"}}
	const root = "https://new-cafe.menuly.co.in/"
	for _, c := range []struct {
		name, uri string
		want      string // the Location; root when the path is refused
	}{
		{"double slash host", "//evil.example/", root},
		{"double slash only", "//", root},
		{"backslash", `/\evil.example`, root},
		{"backslash later in the path", `/menu\evil`, root},
		{"absolute URL", "https://evil.example/", root},
		{"scheme-relative URL", "//evil.example", root},
		{"no leading slash", "evil.example/x", root},
		{"empty", "", root},
		{"encoded CR LF stays encoded", "/%0d%0aSet-Cookie:x", "https://new-cafe.menuly.co.in/%0d%0aSet-Cookie:x"},
		{"raw CR LF", "/a\r\nSet-Cookie: x", root},
		{"raw LF", "/a\nb", root},
		{"NUL", "/a\x00b", root},
		{"DEL", "/a\x7fb", root},
		{"space", "/a b", root},
		{"tab", "/a\tb", root},
		{"non-ASCII", "/café", root},
		{"very long", "/" + strings.Repeat("a", 3000), root},
		{"at sign in the path", "/@evil.example/", "https://new-cafe.menuly.co.in/@evil.example/"},
		{"dot segments", "/../../x", "https://new-cafe.menuly.co.in/../../x"},
		{"plain", "/menu/dosa?lang=kn", "https://new-cafe.menuly.co.in/menu/dosa?lang=kn"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, _ := hostCheck(t, store, "old-cafe.menuly.co.in", c.uri)
			loc := rec.Header().Get("Location")
			if rec.Code != http.StatusMovedPermanently || loc != c.want {
				t.Fatalf("status %d, Location %q, want 301 %q", rec.Code, loc, c.want)
			}
			if !strings.HasPrefix(loc, root[:len(root)-1]) || strings.ContainsAny(loc, "\r\n\x00") {
				t.Fatalf("Location %q leaves the restaurant's host or holds a control character", loc)
			}
		})
	}
}

func TestHostCheckDatabaseErrorIsUnavailable(t *testing.T) {
	rec, logs := hostCheck(t, &fakeHosts{err: errors.New("down")}, "old-cafe.menuly.co.in", "/")
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Location") != "" {
		t.Fatalf("status %d, Location %q; want 503 without a Location", rec.Code, rec.Header().Get("Location"))
	}
	if !strings.Contains(logs, "host check") {
		t.Errorf("the failure was not logged: %q", logs)
	}
}

// The 404 for an unknown restaurant host is logged as public.host_not_found
// (doc 09 §4.4: class B, the host label truncated, the status) and never for
// a host outside the restaurant hosts.
func TestHostCheckLogsUnknownHost(t *testing.T) {
	rec, logs := hostCheck(t, &fakeHosts{}, "nobody.menuly.co.in", "/")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{`"event":"public.host_not_found"`, `"host_label":"nobody"`, `"status":404`} {
		if !strings.Contains(logs, want) {
			t.Errorf("log %q lacks %s", logs, want)
		}
	}
	long := strings.Repeat("a", 60) + ".menuly.co.in"
	_, logs = hostCheck(t, &fakeHosts{}, long, "/")
	if logs != "" {
		t.Errorf("a host that is no restaurant host was logged as unknown: %q", logs)
	}
	_ = io.Discard
}

func FuzzHostCheckLocation(f *testing.F) {
	for _, s := range []string{"/", "//evil.example/", `/\x`, "https://evil.example", "/a\r\nb", "", "/%0d%0a", "/\x00", "/é"} {
		f.Add(s)
	}
	store := &fakeHosts{current: map[string]string{"old-cafe": "new-cafe"}}
	f.Fuzz(func(t *testing.T, uri string) {
		var logs strings.Builder
		h := NewHostCheck("menuly.co.in", store, slog.New(slog.NewJSONHandler(&logs, nil)))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/host-check", nil)
		req.Host = "old-cafe.menuly.co.in"
		req.Header["X-Menuly-Original-Uri"] = []string{uri}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		loc := rec.Header().Get("Location")
		if rec.Code != http.StatusMovedPermanently || !strings.HasPrefix(loc, "https://new-cafe.menuly.co.in/") ||
			strings.HasPrefix(loc, "https://new-cafe.menuly.co.in//") || strings.ContainsAny(loc, "\r\n\x00 \t\\") {
			t.Fatalf("uri %q gave %d %q", uri, rec.Code, loc)
		}
	})
}
