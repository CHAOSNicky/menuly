package publicmenu_test

// The first page of a restaurant host: the built app's index.html, filled from
// the live menu (D-32, D-34).

import (
	"bytes"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/publicmenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

var update = flag.Bool("update", false, "rewrite the golden page")

const (
	sourceIndex = "../../../../apps/public-menu/index.html"
	pageCSP     = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
		"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	noindex = `<meta name="robots" content="noindex"`
)

// builtApp is a folder that holds the app's index.html, as a build leaves it.
func builtApp(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(sourceIndex)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), raw, 0o600); err != nil { //nolint:gosec // G703: a test folder
		t.Fatal(err)
	}
	return dir
}

// page asks for the first page of the host of slug.
func (e *env) page(slug, query string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.get(slug, "/api/public/page"+query, "")
}

func contains(t *testing.T, name, body string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("%s: no %q in\n%s", name, w, body)
		}
	}
}

func lacks(t *testing.T, name, body string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(body, u) {
			t.Errorf("%s: %q in\n%s", name, u, body)
		}
	}
}

func TestPageOfALiveMenu(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rec := e.page("alpha", "")
	expectStatus(t, "page", rec, http.StatusOK)
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control %q", got)
	}
	body := rec.Body.String()
	contains(t, "live", body,
		`<html lang="en">`, "<title>Idli House · Menu</title>", `<meta name="description" content="Hot"`,
		`<link rel="canonical" href="https://alpha.menuly.localhost/"`,
		`<meta property="og:image" content="https://alpha.menuly.localhost/media/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb-`,
		`href="/api/public/menus/alpha"`, "Tiffin", "Masala Dosa", "Vegetarian", "Half", "₹99", "₹120",
		"Filter Coffee", "Price on request", "Sold out", "Prices include tax",
		"Please tell the staff about any allergy before you order.", `<div id="root"></div>`)
	const golden = "testdata/page.golden.html"
	if *update {
		if err := os.WriteFile(golden, rec.Body.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("page:\n%s\nwant:\n%s", body, want)
	}
}

func TestPageLanguage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	kn := e.page("alpha", "?lang=kn").Body.String()
	contains(t, "kn", kn, `<html lang="kn">`, "<title>ಇಡ್ಲಿ ಮನೆ · ಮೆನು</title>",
		`href="/api/public/menus/alpha?locale=kn"`, "ಮುಗಿದಿದೆ")
	// Not picked by the restaurant, and no language at all.
	for _, query := range []string{"?lang=ta", "?lang=fr", "?lang="} {
		contains(t, query, e.page("alpha", query).Body.String(), `<html lang="en">`, "Sold out")
	}
}

func TestPageCSP(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, slug := range []string{"alpha", "nobody"} {
		if got := e.page(slug, "").Header().Values("Content-Security-Policy"); len(got) != 1 || got[0] != pageCSP {
			t.Errorf("%s: CSP %q", slug, got)
		}
	}
	for _, file := range []string{"infra/instance/Caddyfile", "dev/Caddyfile", "dev/trial/Caddyfile"} {
		raw, err := os.ReadFile("../../../../" + file) //nolint:gosec // G304: a file of the repository named above
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `Content-Security-Policy "`+pageCSP+`"`) {
			t.Errorf("%s does not send the page's Content-Security-Policy", file)
		}
	}
}

func TestRobots(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	check := func(name string, indexable bool) {
		t.Helper()
		rec := e.page("alpha", "")
		header, tag := rec.Header().Get("X-Robots-Tag"), strings.Contains(rec.Body.String(), noindex)
		if indexable && (header != "" || tag) || !indexable && (header != "noindex" || !tag) {
			t.Errorf("%s: indexable %v wanted; header %q, tag %v", name, indexable, header, tag)
		}
	}
	reset := func() {
		e.exec(`UPDATE restaurants SET status = 'active', kind = 'pilot', search_indexable = true, churned_at = NULL,
			churn_reason = NULL, dashboard_access = 'full', dashboard_access_reason = NULL WHERE id = $1`, restA)
	}
	check("live and on", true)
	for name, sql := range map[string]string{
		"off":        `UPDATE restaurants SET search_indexable = false WHERE id = $1`,
		"paused":     `UPDATE restaurants SET status = 'paused' WHERE id = $1`,
		"onboarding": `UPDATE restaurants SET status = 'onboarding' WHERE id = $1`,
		"churned": `UPDATE restaurants SET status = 'churned', churned_at = now(), churn_reason = 'test',
			dashboard_access = 'none', dashboard_access_reason = 'churned' WHERE id = $1`,
		"a test restaurant": `UPDATE restaurants SET kind = 'test' WHERE id = $1`,
		"a demo":            `UPDATE restaurants SET kind = 'demo' WHERE id = $1`,
		"no live menu":      `UPDATE public_menus SET snapshot_id = NULL WHERE restaurant_id = $1`,
	} {
		reset()
		e.exec(sql, restA)
		check(name, false)
	}
}

func TestPageEscapes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	const hostile = `</script><img src=x onerror=alert(1)>"'`
	doc := e.doc
	doc.Name = publishing.Words{"en": hostile}
	doc.Slogan = publishing.Words{"en": hostile}
	doc.Categories = []publishing.Category{doc.Categories[0]}
	doc.Categories[0].Names = publishing.Words{"en": hostile}
	doc.Categories[0].Dishes = []publishing.Dish{doc.Categories[0].Dishes[0]}
	doc.Categories[0].Dishes[0].Names = publishing.Words{"en": hostile}
	e.publish(restA, doc)
	body := e.page("alpha", "").Body.String()
	lacks(t, "hostile", body, "</script><img", "<img src=x")
	contains(t, "hostile", body, "&lt;/script&gt;")
}

func TestPagePaused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// In this order: a churned restaurant cannot be set to paused.
	for _, tc := range []struct{ name, sql string }{
		{"paused", `UPDATE restaurants SET status = 'paused' WHERE id = $1`},
		{"churned", `UPDATE restaurants SET status = 'churned', churned_at = now(), churn_reason = 'test',
			dashboard_access = 'none', dashboard_access_reason = 'churned' WHERE id = $1`},
	} {
		name := tc.name
		e.exec(tc.sql, restA)
		rec := e.page("alpha", "")
		expectStatus(t, name, rec, http.StatusOK)
		body := rec.Body.String()
		contains(t, name, body, "Idli House", "This menu is not available right now.", "Please ask the staff for the menu.")
		lacks(t, name, body, "Masala Dosa", "Tiffin", "₹", "og:image", `content="Hot"`)
	}
}

func TestPageNotFound(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	check := func(name, slug string) {
		t.Helper()
		rec := e.page(slug, "")
		expectStatus(t, name, rec, http.StatusNotFound)
		body := rec.Body.String()
		contains(t, name, body, "There is no menu at this address.", noindex, "<title>There is no menu at this address.</title>")
		lacks(t, name, body, "Masala Dosa", "Idli House", `rel="preload"`)
	}
	check("nobody's address", "nobody")
	e.exec(`UPDATE restaurants SET status = 'onboarding' WHERE id = $1`, restA)
	check("onboarding", "alpha")
	e.exec(`DELETE FROM public_menus WHERE restaurant_id = $1`, restB)
	check("never published", "bravo")
}

func TestPageOfItsOwnHostOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	doc := e.doc
	doc.Name = publishing.Words{"en": "Bravo House"}
	e.publish(restB, doc)
	body := e.page("bravo", "?slug=alpha").Body.String()
	contains(t, "bravo", body, "Bravo House")
	lacks(t, "bravo", body, "Idli House")
	for _, host := range []string{"app", "admin"} {
		if _, rec := e.serve(host, "/api/public/page", ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s host: %d", host, rec.Code)
		}
	}
}

func TestPageWithoutDatabase(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.d.Pools.Public.Close()
	expectStatus(t, "no database", e.page("alpha", ""), http.StatusServiceUnavailable)
}

func TestServeNeedsThePageFile(t *testing.T) {
	t.Parallel()
	if err := publicmenu.CheckDir(t.TempDir()); err == nil {
		t.Error("an empty folder passes")
	}
	if err := publicmenu.CheckDir(builtApp(t)); err != nil {
		t.Error(err)
	}
}

func TestPageOverTheLimit(t *testing.T) {
	t.Parallel()
	e := newEnvLimits(t, nil, identity.NewBucket(0.001, 1))
	contains(t, "within", e.page("alpha", "").Body.String(), "Masala Dosa")
	rec := e.page("alpha", "")
	expectStatus(t, "over", rec, http.StatusOK)
	raw, err := os.ReadFile(sourceIndex)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Body.String() != string(raw) || rec.Header().Get("X-Robots-Tag") != "noindex" {
		t.Errorf("over the limit: %q %s", rec.Header().Get("X-Robots-Tag"), rec.Body)
	}
}

func TestPageMarksExist(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(sourceIndex)
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range []string{"<!--page:head-->", "<!--/page:head-->", "<!--page:body-->", `<html lang="en">`} {
		if n := strings.Count(string(raw), mark); n != 1 {
			t.Errorf("%s: %d times", mark, n)
		}
	}
}

func TestUnconfirmedDietIsNotProvided(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	doc := e.doc
	doc.Categories = []publishing.Category{doc.Categories[0]}
	dish := doc.Categories[0].Dishes[1]
	dish.ID, dish.DietaryClass = uuid.New(), nil
	doc.Categories[0].Dishes = []publishing.Dish{dish}
	e.publish(restA, doc)
	body := e.page("alpha", "").Body.String()
	contains(t, "unconfirmed", body, "Diet not provided")
	lacks(t, "unconfirmed", body, "Vegetarian", "Non-veg")
}

func TestPageWithNoDishes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	doc := e.doc
	doc.Categories = nil
	e.publish(restA, doc)
	contains(t, "empty", e.page("alpha", "").Body.String(),
		"There are no dishes to show right now. Please ask the staff.")
}

// The plain menu uses the same words as the app that replaces it.
func TestWordsMatchTheApp(t *testing.T) {
	t.Parallel()
	var app strings.Builder
	for _, file := range []string{"packages/menu-render/src/strings.ts", "apps/public-menu/src/strings.ts"} {
		raw, err := os.ReadFile("../../../../" + file) //nolint:gosec // G304: a file of the repository named above
		if err != nil {
			t.Fatal(err)
		}
		app.Write(raw)
	}
	for locale, words := range publicmenu.Words() {
		for key, word := range words {
			if !strings.Contains(app.String(), `"`+word+`"`) {
				t.Errorf("%s %s: %q is not a word of the app", locale, key, word)
			}
		}
	}
	if len(publicmenu.Words()) != 4 {
		t.Errorf("%d languages", len(publicmenu.Words()))
	}
}
