package httpx_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

func newRouter(buf *bytes.Buffer) (http.Handler, func(pattern string, h http.HandlerFunc)) {
	logger := logging.New(buf, "test", "v1")
	r := httpx.NewRouter(logger)
	return r, func(pattern string, h http.HandlerFunc) { r.Get(pattern, h) }
}

func do(t *testing.T, h http.Handler, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		out = append(out, m)
	}
	return out
}

func TestRequestIDIgnoresClientValue(t *testing.T) {
	var buf bytes.Buffer
	h, get := newRouter(&buf)
	var seen string
	get("/x", func(w http.ResponseWriter, r *http.Request) {
		seen = logging.RequestID(r.Context())
	})
	rec := do(t, h, http.MethodGet, "/x", map[string]string{"X-Request-Id": "client-chosen"})
	got := rec.Header().Get("X-Request-Id")
	id, err := uuid.Parse(got)
	if err != nil || id.Version() != 7 || got == "client-chosen" {
		t.Fatalf("X-Request-Id = %q, want a generated v7 UUID", got)
	}
	if seen != got {
		t.Fatalf("handler context ID %q, header %q", seen, got)
	}
	for _, l := range lines(t, &buf) {
		if l["request_id"] != got {
			t.Errorf("log line without the request ID: %v", l)
		}
	}
}

func TestPanicBecomesProblem(t *testing.T) {
	var buf bytes.Buffer
	h, get := newRouter(&buf)
	get("/boom", func(http.ResponseWriter, *http.Request) { panic("internal detail 12345") })
	rec := do(t, h, http.MethodGet, "/boom", nil)

	if rec.Code != http.StatusInternalServerError || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	if strings.Contains(body, "internal detail") || strings.Contains(body, "goroutine") || strings.Contains(body, ".go:") {
		t.Fatalf("response leaks internals: %s", body)
	}
	var p map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p["code"] != "internal" || p["request_id"] != rec.Header().Get("X-Request-Id") {
		t.Fatalf("problem body: %v (%v)", p, err)
	}
	var errLines []map[string]any
	for _, l := range lines(t, &buf) {
		if l["level"] == "ERROR" {
			errLines = append(errLines, l)
		}
	}
	if len(errLines) != 1 || errLines[0]["request_id"] != rec.Header().Get("X-Request-Id") {
		t.Fatalf("want one ERROR line with the request ID, got %v", errLines)
	}
	// The access log still records the request, with status 500.
	found := false
	for _, l := range lines(t, &buf) {
		if l["msg"] == "request" && l["status"] == float64(500) {
			found = true
		}
	}
	if !found {
		t.Errorf("no access log line with status 500: %s", buf.String())
	}
}

func TestWriteErrorMapsKinds(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{apperr.New(apperr.NotFound, "menu_not_found", "No such menu."), 404, "menu_not_found"},
		{apperr.Invalid("validation_failed", map[string]string{"slug": "too_short"}), 422, "validation_failed"},
		{apperr.New(apperr.Conflict, "version_conflict", "Changed by someone else."), 409, "version_conflict"},
		{apperr.New(apperr.Forbidden, "forbidden", "Not allowed."), 403, "forbidden"},
		{apperr.New(apperr.Unauthenticated, "unauthenticated", "Sign in first."), 401, "unauthenticated"},
		{apperr.New(apperr.TooMany, "rate_limited", "Slow down."), 429, "rate_limited"},
		{errors.New("pq: connection refused postgres://u:pw@h/db"), 500, "internal"},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			var buf bytes.Buffer
			h, get := newRouter(&buf)
			get("/e", func(w http.ResponseWriter, r *http.Request) { httpx.WriteError(w, r, c.err) })
			rec := do(t, h, http.MethodGet, "/e", nil)
			if rec.Code != c.status || rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
			}
			var p struct {
				Type, Title, Code, RequestID string
				Status                       int
				Errors                       map[string]string
			}
			dec := json.NewDecoder(rec.Body)
			dec.DisallowUnknownFields()
			_ = dec // fields are checked below through a generic decode
			var m map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
				t.Fatal(err)
			}
			if m["type"] != "about:blank" || m["code"] != c.code || m["status"] != float64(c.status) || m["title"] != http.StatusText(c.status) || m["request_id"] == "" {
				t.Fatalf("problem: %v", m)
			}
			_ = p
			if c.status == 422 && m["errors"].(map[string]any)["slug"] != "too_short" {
				t.Errorf("errors: %v", m["errors"])
			}
			if c.status == 500 {
				if strings.Contains(rec.Body.String(), "postgres") || strings.Contains(rec.Body.String(), "pw") {
					t.Errorf("500 leaks the error: %s", rec.Body.String())
				}
				if !strings.Contains(buf.String(), `"level":"ERROR"`) {
					t.Errorf("unknown error was not logged: %s", buf.String())
				}
				if strings.Contains(buf.String(), ":pw@") {
					t.Errorf("log leaks the DSN password: %s", buf.String())
				}
			}
		})
	}
}

func TestNotFoundAndMethodNotAllowedAreProblems(t *testing.T) {
	var buf bytes.Buffer
	h, get := newRouter(&buf)
	get("/only-get", func(http.ResponseWriter, *http.Request) {})
	for _, c := range []struct {
		method, path string
		status       int
	}{{http.MethodGet, "/nope", 404}, {http.MethodPost, "/only-get", 405}} {
		rec := do(t, h, c.method, c.path, nil)
		if rec.Code != c.status || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s %s: status %d, content type %q", c.method, c.path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

func TestAccessLogHasNoQueryString(t *testing.T) {
	var buf bytes.Buffer
	h, get := newRouter(&buf)
	get("/x/{id}", func(http.ResponseWriter, *http.Request) {})
	// Letters that neither a time nor a request ID can hold.
	const id = "zzpathidzz"
	do(t, h, http.MethodGet, "/x/"+id+"?token=secret&email=a@b.invalid", nil)
	if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), "a@b.invalid") {
		t.Fatalf("query string reached the log: %s", buf.String())
	}
	var access map[string]any
	for _, l := range lines(t, &buf) {
		if l["msg"] == "request" {
			access = l
		}
	}
	if access == nil {
		t.Fatalf("no access log line: %s", buf.String())
	}
	if access["route"] != "/x/{id}" || access["status"] != float64(200) || access["method"] != "GET" {
		t.Errorf("access line: %v", access)
	}
	if _, ok := access["duration_ms"]; !ok {
		t.Errorf("no duration_ms: %v", access)
	}
	if strings.Contains(buf.String(), id) {
		t.Errorf("the concrete path (with its ID) must not be logged, only the route pattern: %s", buf.String())
	}
}
