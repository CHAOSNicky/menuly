package qr_test

// The redirect of printed codes, through the real route table. The tests run
// against MENULY_TEST_DATABASE_URL and are skipped without it.

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const testDomain = "menuly.co.in"

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")

	codePattern = regexp.MustCompile(`^[a-z2-7]{12}$`)
)

type env struct {
	t    *testing.T
	d    *dbtest.DB
	h    http.Handler
	logs *bytes.Buffer

	keys     identity.Keys
	sessions *identity.Sessions
	roles    map[string]uuid.UUID
	n        int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	e := &env{t: t, d: d, logs: &bytes.Buffer{}, roles: map[string]uuid.UUID{}, sessions: &identity.Sessions{},
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	ctx := context.Background()
	tx, err := d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := d.Admin.Query(ctx, `SELECT key, id FROM roles`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		var id uuid.UUID
		if err := rows.Scan(&k, &id); err != nil {
			t.Fatal(err)
		}
		e.roles[k] = id
	}
	rows.Close()
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha'), ($2, 'bravo', 'Test bravo')`, restA, restB)
	logger := logging.New(io.Writer(e.logs), "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{
		Config: config.Config{Env: config.EnvTest, Domain: testDomain}, Pools: d.Pools,
		Keys: e.keys, Sessions: e.sessions, Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6), Now: time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) text(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func (e *env) codeOf(restaurant uuid.UUID) string {
	e.t.Helper()
	return e.text(`SELECT qr_code FROM restaurants WHERE id = $1`, restaurant)
}

// table adds a table of the first restaurant with the code.
func (e *env) table(code string, removed bool) {
	e.t.Helper()
	at := (*time.Time)(nil)
	if removed {
		now := time.Now()
		at = &now
	}
	e.exec(`INSERT INTO dining_tables (id, restaurant_id, label, qr_code, removed_at) VALUES ($1, $2, $3, $4, $5)`,
		uuid.New(), restA, code, code, at)
}

func (e *env) scan(code string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, "/q/"+code, nil)
	req.Host = testDomain
	req.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) expectRedirect(code, to string) {
	e.t.Helper()
	rec := e.scan(code)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != to || rec.Header().Get("Cache-Control") != "no-store" {
		e.t.Fatalf("scan: %d %q %q, want a redirect to %q",
			rec.Code, rec.Header().Get("Location"), rec.Header().Get("Cache-Control"), to)
	}
}

func TestEveryRestaurantHasACode(t *testing.T) {
	d := dbtest.NewUnmigrated(t)
	ctx := context.Background()
	if err := db.EnsureRoles(ctx, d.Admin, d.Name, d.Password); err != nil {
		t.Fatal(err)
	}
	d.Migrate(t, 60)
	const insert = `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, 'Test')`
	for _, slug := range []string{"before-a", "before-b", "before-c"} {
		if _, err := d.Admin.Exec(ctx, insert, uuid.New(), slug); err != nil {
			t.Fatal(err)
		}
	}
	d.Migrate(t, 0)
	// The release before does not name the column.
	if _, err := d.Admin.Exec(ctx, insert, uuid.New(), "after-a"); err != nil {
		t.Fatal(err)
	}
	rows, err := d.Admin.Query(ctx, `SELECT qr_code FROM restaurants`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			t.Fatal(err)
		}
		if !codePattern.MatchString(code) || seen[code] {
			t.Errorf("code %q is malformed or used twice", code)
		}
		seen[code] = true
	}
	if len(seen) != 4 {
		t.Fatalf("%d codes, want 4", len(seen))
	}
}

func TestNobodyChangesACode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	old := e.codeOf(restA)
	const change = `UPDATE restaurants SET qr_code = 'abcdefabcdef'`
	for role, c := range map[string]struct {
		exec func() error
		want string
	}{
		"app_tenant":   {func() error { _, err := e.d.Pools.Tenant.Exec(ctx, change); return err }, "permission denied"},
		"app_public":   {func() error { _, err := e.d.Pools.Public.Exec(ctx, change); return err }, "permission denied"},
		"app_platform": {func() error { _, err := e.d.Pools.Platform.Exec(ctx, change); return err }, "qr_code_is_permanent"},
		"owner":        {func() error { _, err := e.d.Admin.Exec(ctx, change); return err }, "qr_code_is_permanent"},
	} {
		if err := c.exec(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", role, err, c.want)
		}
	}
	if got := e.codeOf(restA); got != old {
		t.Fatalf("the code changed from %q to %q", old, got)
	}
}

func TestRestaurantCodeRedirects(t *testing.T) {
	e := newEnv(t)
	e.expectRedirect(e.codeOf(restA), "https://alpha."+testDomain+"/")
	e.expectRedirect(e.codeOf(restB), "https://bravo."+testDomain+"/")
}

func TestTableCodeStillRedirects(t *testing.T) {
	e := newEnv(t)
	e.table("tabletable22", false)
	e.expectRedirect("tabletable22", "https://alpha."+testDomain+"/t/tabletable22")
}

func TestCodeSurvivesChanges(t *testing.T) {
	e := newEnv(t)
	code := e.codeOf(restA)
	e.exec(`INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'alpha')`, restA)
	e.exec(`UPDATE restaurants SET slug = 'alpha-two', status = 'paused', display_name = 'Test renamed' WHERE id = $1`, restA)
	if got := e.codeOf(restA); got != code {
		t.Fatalf("the code changed from %q to %q", code, got)
	}
	e.expectRedirect(code, "https://alpha-two."+testDomain+"/")
}

func TestUnknownCodePage(t *testing.T) {
	e := newEnv(t)
	e.table("removedtable", true)
	var first string
	for name, code := range map[string]string{
		"malformed": "NOT-A-CODE", "unknown": "unknowncode2", "removed": "removedtable",
	} {
		rec := e.scan(code)
		h := rec.Header()
		if rec.Code != http.StatusNotFound || !strings.HasPrefix(h.Get("Content-Type"), "text/html") || h.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %q %q", name, rec.Code, h.Get("Content-Type"), h.Get("Cache-Control"))
		}
		if csp := h.Values("Content-Security-Policy"); len(csp) != 1 || !strings.Contains(csp[0], "style-src 'sha256-") {
			t.Fatalf("%s: CSP %q", name, csp)
		}
		body := rec.Body.String()
		for _, lang := range []string{"en", "kn", "hi", "ta"} {
			if !strings.Contains(body, `<section lang="`+lang+`">`) {
				t.Errorf("%s: no section in %s", name, lang)
			}
		}
		if first == "" {
			first = body
		} else if body != first {
			t.Errorf("%s: the page differs", name)
		}
	}
}

func TestRedirectIsLogged(t *testing.T) {
	e := newEnv(t)
	e.table("tabletable22", false)
	for kind, code := range map[string]string{"restaurant": e.codeOf(restA), "table": "tabletable22"} {
		e.logs.Reset()
		e.scan(code)
		log := e.logs.String()
		for _, want := range []string{`"event":"public.qr_redirected"`, `"kind":"` + kind + `"`,
			`"restaurant_id":"` + restA.String() + `"`, `"restaurant_status":"onboarding"`, `"status":302`} {
			if !strings.Contains(log, want) {
				t.Errorf("%s: no %s in %s", kind, want, log)
			}
		}
		if strings.Contains(log, code) {
			t.Errorf("%s: the code is in the log: %s", kind, log)
		}
	}
}

// One address cannot inflate the count of scans or keep the database busy.
func TestScansAreLimited(t *testing.T) {
	e := newEnv(t)
	for range identity.PublicMenuReadBurst {
		if rec := e.scan("not-a-code"); rec.Code != http.StatusNotFound {
			t.Fatalf("a scan within the limit: %d", rec.Code)
		}
	}
	for range 100 { // the bucket refills while the test runs
		if e.scan("not-a-code").Code == http.StatusTooManyRequests {
			return
		}
	}
	t.Fatal("scans over the limit are answered")
}

// Caddy shows the "unavailable" page of the main site for a 503.
func TestScanWithoutDatabase(t *testing.T) {
	e := newEnv(t)
	e.d.Pools.Public.Close()
	if rec := e.scan("abcdefghjkmn"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a scan while the database does not answer: %d", rec.Code)
	}
}
