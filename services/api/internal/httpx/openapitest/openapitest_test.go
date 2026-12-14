package openapitest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeT struct{ failed []string }

func (f *fakeT) Helper() {}
func (f *fakeT) Fatalf(format string, args ...any) {
	f.failed = append(f.failed, fmt.Sprintf(format, args...))
}

func respond(t *testing.T, status int, ctype, body string) (*http.Request, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/live", nil)
	rec := httptest.NewRecorder()
	if ctype != "" {
		rec.Header().Set("Content-Type", ctype)
	}
	rec.WriteHeader(status)
	_, _ = rec.WriteString(body)
	return req, rec
}

func TestCheckAcceptsMatchingResponse(t *testing.T) {
	f := &fakeT{}
	req, rec := respond(t, 200, "application/json", `{"status":"alive"}`)
	Check(f, req, rec)
	if len(f.failed) != 0 {
		t.Fatalf("unexpected failure: %v", f.failed)
	}
}

func TestCheckRejects(t *testing.T) {
	cases := map[string]struct {
		status      int
		ctype, body string
		path        string
	}{
		"wrong body":                {200, "application/json", `{"status":"nope"}`, "/health/live"},
		"extra field":               {200, "application/json", `{"status":"alive","x":1}`, "/health/live"},
		"undocumented status":       {418, "application/json", `{"status":"alive"}`, "/health/live"},
		"wrong content type":        {200, "text/plain", `alive`, "/health/live"},
		"route not in the contract": {200, "application/json", `{}`, "/not/in/contract"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fakeT{}
			req, rec := respond(t, c.status, c.ctype, c.body)
			req.URL.Path = c.path
			Check(f, req, rec)
			if len(f.failed) == 0 {
				t.Fatal("Check accepted a bad response")
			}
			if !strings.Contains(strings.Join(f.failed, ""), "openapi") && !strings.Contains(strings.Join(f.failed, ""), "contract") {
				t.Errorf("message does not name the contract: %v", f.failed)
			}
		})
	}
}
