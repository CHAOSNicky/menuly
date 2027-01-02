// Package openapitest checks HTTP responses against openapi/openapi.yaml.
//
// Handlers are written by hand on chi (T4 plan, design note 3), so the
// contract is enforced here: a handler test passes the request and the
// recorded response to Check, which fails the test when the route is missing
// from the contract or the response (status, content type, body) does not
// match it. Test code only: nothing outside _test.go files imports this.
package openapitest

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

// TB is the part of testing.TB that Check uses.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

var (
	once      sync.Once
	router    routers.Router
	loadError error
)

func load() {
	// Downloads are checked as files.
	openapi3filter.RegisterBodyDecoder("image/svg+xml", openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder("image/png", openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder("text/html", openapi3filter.FileBodyDecoder)
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "openapi", "openapi.yaml")
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		loadError = err
		return
	}
	if err := doc.Validate(context.Background()); err != nil {
		loadError = err
		return
	}
	router, loadError = gorillamux.NewRouter(doc)
}

// Check fails t when rec is not a valid response of the contract for req.
func Check(t TB, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	once.Do(load)
	if loadError != nil {
		t.Fatalf("openapi contract does not load: %v", loadError)
		return
	}
	route, params, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("%s %s is not in the openapi contract: %v", req.Method, req.URL.Path, err)
		return
	}
	body, _ := io.ReadAll(rec.Result().Body)
	err = openapi3filter.ValidateResponse(req.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(body)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		t.Fatalf("response of %s %s (status %d) does not match the openapi contract: %v", req.Method, req.URL.Path, rec.Code, err)
	}
}
