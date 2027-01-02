package publicmenu_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

const domain = "menuly.localhost"

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

// env is a database with two real restaurants, each with a live menu, behind
// the API's own route table.
type env struct {
	t   *testing.T
	d   *dbtest.DB
	h   http.Handler
	doc publishing.Document
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, nil)
}

// newEnvWith is newEnv with the limit of the menu's reads; nil: the API's own.
func newEnvWith(t *testing.T, reads *identity.Bucket) *env {
	t.Helper()
	return newEnvLimits(t, reads, nil)
}

// newEnvLimits is newEnvWith with the limit of the first page too.
func newEnvLimits(t *testing.T, reads, pages *identity.Bucket) *env {
	t.Helper()
	d := dbtest.New(t)
	raw, err := os.ReadFile("../publishing/testdata/document.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, d: d}
	if err := json.Unmarshal(raw, &e.doc); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: domain, PublicMenuDir: builtApp(t)}, Pools: d.Pools, Logger: logger,
		PublicMenuBucket: reads, PublicPageBucket: pages,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpserver.Handler(logger, health.New(logger, 0), routes)
	e.exec(`INSERT INTO restaurants (id, slug, display_name, kind, status) VALUES
		($1, 'alpha', 'Alpha', 'pilot', 'active'), ($2, 'bravo', 'Bravo', 'pilot', 'active')`, restA, restB)
	e.exec(`INSERT INTO users (id, email, full_name, kind, status)
		VALUES ($1, 'owner@example.test', 'Asha', 'restaurant', 'active')`, uuid.New())
	for _, rid := range []uuid.UUID{restA, restB} {
		e.exec(`INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes)
			SELECT $1, 1, 'first', id, '{}' FROM users`, rid)
		e.publish(rid, e.doc)
	}
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// publish stores doc as a snapshot and points the restaurant's public menu at
// it, as the worker does.
func (e *env) publish(rid uuid.UUID, doc publishing.Document) uuid.UUID {
	e.t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		e.t.Fatal(err)
	}
	id, sum := uuid.New(), sha256.Sum256(raw)
	e.exec(`INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
		VALUES ($1, $2, 1, 'publish', 1, $3, $4)`, id, rid, string(raw), sum[:])
	e.exec(`INSERT INTO public_menus (restaurant_id, snapshot_id, version_no, first_published_at) VALUES ($1, $2, 1, now())
		ON CONFLICT (restaurant_id) DO UPDATE SET snapshot_id = EXCLUDED.snapshot_id`, rid, id)
	return id
}

// serve answers a GET of path on the host of slug.
func (e *env) serve(slug, path, ifNoneMatch string) (*http.Request, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://"+slug+"."+domain+path, nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return req, rec
}

// get reads the public menu of path on the host of slug.
func (e *env) get(slug, path, ifNoneMatch string) *httptest.ResponseRecorder {
	e.t.Helper()
	req, rec := e.serve(slug, path, ifNoneMatch)
	if rec.Code != http.StatusNotModified {
		openapitest.Check(e.t, req, rec)
	}
	return rec
}

func (e *env) menu(slug, query string) *httptest.ResponseRecorder {
	return e.get(slug, "/api/public/menus/"+slug+query, "")
}

func compact(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func expectStatus(t *testing.T, name string, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%s: %d %s, want %d", name, rec.Code, rec.Body, status)
	}
}

// expectNotFound checks the one answer for every menu that is not to be seen.
func expectNotFound(t *testing.T, name string, rec *httptest.ResponseRecorder) {
	t.Helper()
	expectStatus(t, name, rec, http.StatusNotFound)
	// The whole body, so that no refusal says more than another.
	var problem map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("%s: %s", name, rec.Body)
	}
	delete(problem, "request_id")
	want := map[string]any{"type": "about:blank", "title": "Not Found", "status": float64(404), "code": "not_found"}
	if !reflect.DeepEqual(problem, want) {
		t.Errorf("%s: %v, want %v", name, problem, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("%s: Cache-Control %q", name, got)
	}
	if got := rec.Header().Get("ETag"); got != "" {
		t.Errorf("%s: ETag %q", name, got)
	}
}

func TestPublicMenuOfARealRestaurant(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rec := e.menu("alpha", "")
	expectStatus(t, "menu", rec, http.StatusOK)
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=30" {
		t.Errorf("Cache-Control %q", got)
	}
	// Compact, English only, not the text the database prints.
	if want := compact(t, e.doc.In("en")); strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("body\n%s\nwant\n%s", rec.Body, want)
	}
	for _, c := range []struct{ query, locale string }{
		{"?locale=kn", "kn"},
		{"?locale=fr", "en"},
		{"?locale=", "en"},
		{"?other=1", "en"},
	} {
		rec := e.menu("alpha", c.query)
		expectStatus(t, c.query, rec, http.StatusOK)
		if want := compact(t, e.doc.In(c.locale)); strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("%s: not the %s answer: %s", c.query, c.locale, rec.Body)
		}
	}
	// Ordering stays for test restaurants only, also at a table that exists.
	e.exec(`INSERT INTO dining_tables (id, restaurant_id, label, qr_code) VALUES ($1, $2, 'Table 4', 'abcdefghijkl')`,
		uuid.New(), restA)
	expectNotFound(t, "ordering", e.get("alpha", "/api/public/tables/abcdefghijkl", ""))
	e.exec(`UPDATE restaurants SET kind = 'test' WHERE id = $1`, restA)
	expectStatus(t, "ordering at a test restaurant", e.get("alpha", "/api/public/tables/abcdefghijkl", ""), http.StatusOK)
}

func TestPublicMenuOfItsOwnHostOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	expectNotFound(t, "another restaurant on this host", e.get("alpha", "/api/public/menus/bravo", ""))
	expectNotFound(t, "an unknown slug", e.menu("nothing", ""))
	for _, host := range []string{"app", "admin"} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://"+host+"."+domain+"/api/public/menus/alpha", nil)
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("host %s: %d", host, rec.Code)
		}
	}
	// A retired slug: the address moved.
	e.exec(`UPDATE restaurants SET slug = 'alpha-new' WHERE id = $1`, restA)
	e.exec(`INSERT INTO restaurant_slug_history (slug, restaurant_id) VALUES ('alpha', $1)`, restA)
	expectNotFound(t, "a retired slug", e.menu("alpha", ""))
	expectStatus(t, "the new slug", e.menu("alpha-new", ""), http.StatusOK)

	for name, sql := range map[string]string{
		"onboarding": `UPDATE restaurants SET status = 'onboarding' WHERE id = $1`,
		"no pointer": `UPDATE public_menus SET snapshot_id = NULL WHERE restaurant_id = $1`,
		"no menu":    `DELETE FROM public_menus WHERE restaurant_id = $1`,
	} {
		e.exec(`UPDATE restaurants SET status = 'active', churned_at = NULL, churn_reason = NULL,
			dashboard_access = 'full', dashboard_access_reason = NULL WHERE id = $1`, restB)
		e.publish(restB, e.doc2(name))
		expectStatus(t, "before "+name, e.menu("bravo", ""), http.StatusOK)
		e.exec(sql, restB)
		expectNotFound(t, name, e.menu("bravo", ""))
	}
	// A restaurant that left with a live menu shows the paused page (D-31).
	e.publish(restB, e.doc2("churned"))
	e.exec(`UPDATE restaurants SET status = 'churned', churned_at = now(), churn_reason = 'test',
		dashboard_access = 'none', dashboard_access_reason = 'churned' WHERE id = $1`, restB)
	rec := e.menu("bravo", "")
	expectStatus(t, "churned", rec, http.StatusOK)
	if want := `{"state":"paused","name":{"en":"Idli House"}}`; strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("churned: %s, want %s", rec.Body, want)
	}
	// A paused restaurant without a live menu is not found either. The loop ran
	// in map order, so the menu and what the last case set are removed here.
	e.exec(`DELETE FROM public_menus WHERE restaurant_id = $1`, restB)
	e.exec(`UPDATE restaurants SET status = 'paused', churned_at = NULL, churn_reason = NULL,
		dashboard_access = 'full', dashboard_access_reason = NULL WHERE id = $1`, restB)
	expectNotFound(t, "paused without a menu", e.menu("bravo", ""))
}

// doc2 is the menu with another description, so that its hash differs.
func (e *env) doc2(text string) publishing.Document {
	d := e.doc
	d.Description = publishing.Words{"en": text}
	return d
}

func TestPublicMenuETag(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	first := e.menu("alpha", "")
	tag := first.Header().Get("ETag")
	if len(tag) < 3 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		t.Fatalf("ETag %q", tag)
	}
	for _, match := range []string{tag, "W/" + tag, `"other", ` + tag, "*"} {
		rec := e.get("alpha", "/api/public/menus/alpha", match)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
			t.Errorf("If-None-Match %s: %d %s", match, rec.Code, rec.Body)
		}
		if rec.Header().Get("ETag") != tag || rec.Header().Get("Cache-Control") != "public, max-age=30" {
			t.Errorf("If-None-Match %s: headers %v", match, rec.Header())
		}
	}
	// The language is part of the tag; an unknown one is English.
	kn := e.menu("alpha", "?locale=kn").Header().Get("ETag")
	if kn == tag {
		t.Error("kn has the English tag")
	}
	if got := e.menu("alpha", "?locale=fr").Header().Get("ETag"); got != tag {
		t.Errorf("fr: %q, want the English %q", got, tag)
	}
	expectStatus(t, "the English tag for kn", e.get("alpha", "/api/public/menus/alpha?locale=kn", tag), http.StatusOK)

	changed := e.doc
	changed.Categories = append([]publishing.Category{}, e.doc.Categories...)
	dishes := append([]publishing.Dish{}, changed.Categories[0].Dishes...)
	prices := append([]publishing.Price{}, dishes[0].Prices...)
	prices[0].AmountPaise += 100
	dishes[0].Prices = prices
	changed.Categories[0].Dishes = dishes
	e.publish(restA, changed)
	rec := e.get("alpha", "/api/public/menus/alpha", tag)
	expectStatus(t, "after a price", rec, http.StatusOK)
	if rec.Header().Get("ETag") == tag {
		t.Error("the tag did not change with a price")
	}
}

func TestPausedAnswerHasNoMenu(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	live := e.menu("alpha", "").Header().Get("ETag")
	e.exec(`UPDATE restaurants SET status = 'paused' WHERE id = $1`, restA)
	rec := e.get("alpha", "/api/public/menus/alpha?locale=kn", "")
	expectStatus(t, "paused", rec, http.StatusOK)
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"state": "paused", "name": map[string]any{}}
	for locale, text := range e.doc.In("kn").Name {
		want["name"].(map[string]any)[locale] = text
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("paused answer %v, want %v", got, want)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=30" {
		t.Errorf("Cache-Control %q", rec.Header().Get("Cache-Control"))
	}
	// The tag of the live menu does not answer for the paused page.
	expectStatus(t, "old tag", e.get("alpha", "/api/public/menus/alpha", live), http.StatusOK)
}

func TestPublicPoolCannotReadAnythingElse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	old := uuid.New()
	e.exec(`INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
		VALUES ($1, $2, 1, 'change', 1, '{}', decode(repeat('cd', 32), 'hex'))`, old, restA)
	ctx := context.Background()
	var n int
	if err := e.d.Pools.Public.QueryRow(ctx, `SELECT count(*) FROM public_snapshots WHERE id = $1`, old).Scan(&n); err != nil || n != 0 {
		t.Errorf("an older snapshot: %d rows, %v", n, err)
	}
	for _, q := range []string{
		`SELECT 1 FROM menu_item_revisions`, `SELECT 1 FROM publications`, `SELECT 1 FROM publication_items`,
		`SELECT 1 FROM menu_items`, `SELECT 1 FROM users`, `SELECT display_name FROM restaurants`,
		`SELECT version_no FROM public_menus`,
	} {
		_, err := e.d.Pools.Public.Exec(ctx, q)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s: %v, want permission denied", q, err)
		}
	}
}

// A held answer is confirmed from the stored hash alone: the document is not
// read, so that asking again costs little.
func TestUnchangedMenuDoesNotReadTheDocument(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tags := map[string]string{}
	for _, query := range []string{"", "?locale=kn"} {
		tags[query] = e.menu("alpha", query).Header().Get("ETag")
	}
	e.exec(`REVOKE SELECT (document) ON public_snapshots FROM app_public`)
	unchanged := func(when string) {
		t.Helper()
		for query, tag := range tags {
			rec := e.get("alpha", "/api/public/menus/alpha"+query, tag)
			if rec.Code != http.StatusNotModified || rec.Header().Get("ETag") != tag ||
				rec.Header().Get("Cache-Control") != "public, max-age=30" {
				t.Errorf("%s %q: %d %v %s", when, query, rec.Code, rec.Header(), rec.Body)
			}
		}
	}
	unchanged("live")
	// The document is read for every other answer, which now fails.
	if _, rec := e.serve("alpha", "/api/public/menus/alpha", `"another"`); rec.Code != http.StatusInternalServerError {
		t.Errorf("another tag: %d %s", rec.Code, rec.Body)
	}
	e.exec(`GRANT SELECT (document) ON public_snapshots TO app_public`)
	e.exec(`UPDATE restaurants SET status = 'paused' WHERE id = $1`, restA)
	for query := range tags {
		tags[query] = e.menu("alpha", query).Header().Get("ETag")
	}
	e.exec(`REVOKE SELECT (document) ON public_snapshots FROM app_public`)
	unchanged("paused")
	// A menu that is not to be seen is not found, whatever tag is held.
	e.exec(`UPDATE restaurants SET status = 'onboarding' WHERE id = $1`, restA)
	expectNotFound(t, "onboarding with a tag", e.get("alpha", "/api/public/menus/alpha", "*"))
}

// The guests of a restaurant share one address: 600 reads of the menu a minute,
// then 429. The other routes keep their limits.
func TestPublicMenuReadsAreLimited(t *testing.T) {
	t.Parallel()
	clock := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
	bucket := identity.NewBucket(identity.PublicMenuReadRate, identity.PublicMenuReadBurst)
	bucket.Now = func() time.Time { return clock }
	e := newEnvWith(t, bucket)
	tag := e.menu("alpha", "").Header().Get("ETag")
	for range 599 {
		if rec := e.get("alpha", "/api/public/menus/alpha", tag); rec.Code != http.StatusNotModified {
			t.Fatalf("within the limit: %d %s", rec.Code, rec.Body)
		}
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"the menu": e.menu("alpha", ""), "a held answer": e.get("alpha", "/api/public/menus/alpha", tag),
		"another restaurant from the same address": e.menu("bravo", ""),
	} {
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" ||
			!strings.Contains(rec.Body.String(), "throttled") {
			t.Errorf("%s over the limit: %d %v %s", name, rec.Code, rec.Header(), rec.Body)
		}
	}
	// Another route of the same host is not held back.
	expectNotFound(t, "a table", e.get("alpha", "/api/public/tables/abcdefghijkl", ""))
	other := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://alpha."+domain+"/api/public/menus/alpha", nil)
	other.RemoteAddr = "198.51.100.7:1234"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, other)
	expectStatus(t, "another address", rec, http.StatusOK)
	// Ten a second come back.
	clock = clock.Add(time.Second)
	for range 10 {
		expectStatus(t, "after a second", e.menu("alpha", ""), http.StatusOK)
	}
	expectStatus(t, "the eleventh", e.menu("alpha", ""), http.StatusTooManyRequests)
}
