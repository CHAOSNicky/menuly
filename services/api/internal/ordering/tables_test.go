package ordering_test

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/qrsvg"
)

// createTables adds tables with the labels and returns their answers.
func (e *env) createTables(c *client, rest uuid.UUID, labels ...string) []map[string]any {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, tablesPath(c, rest, ""), map[string]any{"labels": labels})
	expect(e.t, "create tables", rec, http.StatusCreated, "")
	return objects(e.t, decode(e.t, rec), "tables")
}

func tablesPath(c *client, rest uuid.UUID, tail string) string {
	if c.app == "admin" {
		return adminPath(rest, "/tables"+tail)
	}
	return appPath(rest, "/tables"+tail)
}

func objects(t *testing.T, m map[string]any, key string) []map[string]any {
	t.Helper()
	list, ok := m[key].([]any)
	if !ok {
		t.Fatalf("no list %q in %v", key, m)
	}
	out := make([]map[string]any, len(list))
	for i, v := range list {
		out[i], _ = v.(map[string]any)
	}
	return out
}

func str(t *testing.T, m map[string]any, key string) string {
	t.Helper()
	s, ok := m[key].(string)
	if !ok {
		t.Fatalf("no string %q in %v", key, m)
	}
	return s
}

// scan is a visitor opening a table's QR link on the main site.
func (e *env) scan(code string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, "/q/"+code, nil)
	req.Host = testDomain
	req.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func qrCodeOf(t *testing.T, table map[string]any) string {
	t.Helper()
	link := str(t, table, "url")
	_, code, ok := strings.Cut(link, "/q/")
	if !ok {
		t.Fatalf("url %q has no /q/", link)
	}
	return code
}

func TestNewSourceIsDataOnly(t *testing.T) {
	e := newEnv(t)
	if n := e.count(`SELECT count(*) FROM order_sources`); n != 8 {
		t.Fatalf("%d seeded sources, want 8", n)
	}
	for code, want := range map[string]string{"table": "own true true", "swiggy": "outside false true", "wangoz": "outside false false"} {
		var got string
		if err := e.d.Admin.QueryRow(context.Background(),
			`SELECT kind || ' ' || live || ' ' || in_use FROM order_sources WHERE code = $1`, code).Scan(&got); err != nil || got != want {
			t.Errorf("source %s: %q %v, want %q", code, got, err, want)
		}
	}
	// A new delivery app is a row, not a schema change (D-158).
	e.exec(`INSERT INTO order_sources (code, kind, live, in_use) VALUES ('testapp', 'outside', true, true)`)
}

func TestTablesAreMadeListedRenamedAndRemoved(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	made := e.createTables(owner, restA, "Table 1", "Table 2")
	if len(made) != 2 || str(t, made[0], "label") != "Table 1" {
		t.Fatalf("made %v", made)
	}
	if !strings.HasPrefix(str(t, made[0], "url"), "https://"+testDomain+"/q/") || len(qrCodeOf(t, made[0])) != 12 {
		t.Fatalf("url %v", made[0]["url"])
	}
	list := objects(t, decode(t, e.send(owner, http.MethodGet, appPath(restA, "/tables"), nil)), "tables")
	if len(list) != 2 {
		t.Fatalf("list %v", list)
	}
	id := str(t, made[0], "id")
	rec := e.send(owner, http.MethodPatch, appPath(restA, "/tables/"+id), map[string]any{"label": "Window 1"})
	expect(t, "rename", rec, http.StatusOK, "")
	if str(t, decode(t, rec), "label") != "Window 1" {
		t.Fatalf("rename answered %s", rec.Body)
	}
	expect(t, "remove", e.send(owner, http.MethodDelete, appPath(restA, "/tables/"+id), nil), http.StatusNoContent, "")
	expect(t, "remove again", e.send(owner, http.MethodDelete, appPath(restA, "/tables/"+id), nil), http.StatusNotFound, "not_found")
	list = objects(t, decode(t, e.send(owner, http.MethodGet, appPath(restA, "/tables"), nil)), "tables")
	if len(list) != 1 {
		t.Fatalf("list after remove %v", list)
	}
	if len(e.events("table.created", restA)) != 2 || len(e.events("table.renamed", restA)) != 1 || len(e.events("table.removed", restA)) != 1 {
		t.Fatal("events of the table changes are missing")
	}
}

func TestTableLabelUniqueAmongOpen(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	made := e.createTables(owner, restA, "Table 4")
	expect(t, "same label in another case",
		e.send(owner, http.MethodPost, appPath(restA, "/tables"), map[string]any{"labels": []string{"table 4"}}),
		http.StatusConflict, "label_taken")
	expect(t, "twice in one request",
		e.send(owner, http.MethodPost, appPath(restA, "/tables"), map[string]any{"labels": []string{"T9", "t9"}}),
		http.StatusConflict, "label_taken")
	if n := e.count(`SELECT count(*) FROM dining_tables WHERE restaurant_id = $1`, restA); n != 1 {
		t.Fatalf("%d tables, a refused request adds none", n)
	}
	id := str(t, made[0], "id")
	expect(t, "remove", e.send(owner, http.MethodDelete, appPath(restA, "/tables/"+id), nil), http.StatusNoContent, "")
	e.createTables(owner, restA, "Table 4")
	// Another restaurant may use the same label.
	e.createTables(e.restaurantUser(restB, "owner"), restB, "Table 4")
}

func TestTableLabelAndCountLimits(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	for name, labels := range map[string][]string{
		"none": {}, "blank": {"  "}, "too long": {strings.Repeat("x", 21)}, "control": {"a\nb"},
	} {
		expect(t, name, e.send(owner, http.MethodPost, appPath(restA, "/tables"), map[string]any{"labels": labels}),
			http.StatusUnprocessableEntity, "validation")
	}
	labels := make([]string, 100)
	for i := range labels {
		labels[i] = "T" + itoa(i+1)
	}
	e.createTables(owner, restA, labels...)
	expect(t, "the 101st table", e.send(owner, http.MethodPost, appPath(restA, "/tables"), map[string]any{"labels": []string{"T101"}}),
		http.StatusConflict, "too_many_tables")
}

func TestQRCodeNeverReused(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	first := e.createTables(owner, restA, "Table 1")[0]
	old := qrCodeOf(t, first)
	expect(t, "remove", e.send(owner, http.MethodDelete, appPath(restA, "/tables/"+str(t, first, "id")), nil), http.StatusNoContent, "")
	seen := map[string]bool{old: true}
	labels := make([]string, 100)
	for i := range labels {
		labels[i] = "T" + itoa(i+1)
	}
	for range 10 {
		made := e.createTables(owner, restA, labels...)
		for _, m := range made {
			c := qrCodeOf(t, m)
			if seen[c] {
				t.Fatalf("code %s used twice", c)
			}
			seen[c] = true
			expect(t, "remove", e.send(owner, http.MethodDelete, appPath(restA, "/tables/"+str(t, m, "id")), nil), http.StatusNoContent, "")
		}
	}
	if rec := e.scan(old); rec.Code != http.StatusNotFound {
		t.Fatalf("a removed table's code answers %d", rec.Code)
	}
}

func TestTableRedirect(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	table := e.createTables(owner, restA, "Table 4")[0]
	code := qrCodeOf(t, table)

	rec := e.scan(code)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://alpha."+testDomain+"/t/"+code ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("scan: %d %q %q", rec.Code, rec.Header().Get("Location"), rec.Header().Get("Cache-Control"))
	}
	// A new address: the printed code goes to the current one.
	e.exec(`INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'alpha')`, restA)
	e.exec(`UPDATE restaurants SET slug = 'alpha-two' WHERE id = $1`, restA)
	if loc := e.scan(code).Header().Get("Location"); loc != "https://alpha-two."+testDomain+"/t/"+code {
		t.Fatalf("after the slug change: %q", loc)
	}
	for _, unknown := range []string{"aaaaaaaaaaaa", "x", code + "a", "ABC%00", strings.Repeat("a", 200)} {
		if rec := e.scan(unknown); rec.Code != http.StatusNotFound {
			t.Errorf("scan %q: %d", unknown, rec.Code)
		}
	}
	// Only the main site answers.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/q/"+code, nil)
	req.Host = "app." + testDomain
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("on app.: %d", rec.Code)
	}
}

func TestTableQRDownloads(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	table := e.createTables(owner, restA, "Table 4")[0]
	id := str(t, table, "id")
	link := str(t, table, "url")

	staff := e.restaurantUser(restA, "staff")
	rec := e.send(staff, http.MethodGet, appPath(restA, "/tables/"+id+"/qr?format=svg"), nil)
	expect(t, "svg", rec, http.StatusOK, "")
	want, err := qrsvg.SVG(link)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Header().Get("Content-Type") != "image/svg+xml" || rec.Body.String() != want {
		t.Fatalf("svg is not the code of %s: %s", link, rec.Header().Get("Content-Type"))
	}
	if d := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(d, `attachment; filename="table-`) {
		t.Errorf("disposition %q", d)
	}

	rec = e.send(owner, http.MethodGet, appPath(restA, "/tables/"+id+"/qr?format=png"), nil)
	expect(t, "png", rec, http.StatusOK, "")
	wantPNG, err := qrsvg.PNG(link, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rec.Body.Bytes(), wantPNG) {
		t.Fatal("png is not the code of the table's link")
	}
	img, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || img.Bounds().Dx() != 1024 {
		t.Fatalf("png: %v %v", err, img.Bounds())
	}
	expect(t, "unknown format", e.send(owner, http.MethodGet, appPath(restA, "/tables/"+id+"/qr?format=gif"), nil),
		http.StatusUnprocessableEntity, "validation")
}

func TestTablePermissionsAndIsolation(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	table := e.createTables(owner, restA, "Table 4")[0]
	id := str(t, table, "id")

	staff := e.restaurantUser(restA, "staff")
	expect(t, "staff list", e.send(staff, http.MethodGet, appPath(restA, "/tables"), nil), http.StatusForbidden, "forbidden_capability")
	expect(t, "staff add", e.send(staff, http.MethodPost, appPath(restA, "/tables"), map[string]any{"labels": []string{"T2"}}),
		http.StatusForbidden, "forbidden_capability")
	expect(t, "staff rename", e.send(staff, http.MethodPatch, appPath(restA, "/tables/"+id), map[string]any{"label": "T2"}),
		http.StatusForbidden, "forbidden_capability")
	expect(t, "staff remove", e.send(staff, http.MethodDelete, appPath(restA, "/tables/"+id), nil), http.StatusForbidden, "forbidden_capability")

	manager := e.restaurantUser(restA, "manager")
	e.createTables(manager, restA, "T2")

	other := e.restaurantUser(restB, "owner")
	expect(t, "other restaurant's path", e.send(other, http.MethodGet, appPath(restA, "/tables"), nil), http.StatusNotFound, "not_found")
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"rename": e.send(other, http.MethodPatch, appPath(restB, "/tables/"+id), map[string]any{"label": "Mine"}),
		"remove": e.send(other, http.MethodDelete, appPath(restB, "/tables/"+id), nil),
		"qr":     e.send(other, http.MethodGet, appPath(restB, "/tables/"+id+"/qr?format=svg"), nil),
	} {
		expect(t, "foreign table "+name, rec, http.StatusNotFound, "not_found")
	}
	if n := e.count(`SELECT count(*) FROM dining_tables WHERE id = $1 AND label = 'Table 4' AND removed_at IS NULL`, id); n != 1 {
		t.Fatal("the table changed")
	}

	support := e.internalUser("support")
	expect(t, "support", e.send(support, http.MethodGet, adminPath(restA, "/tables"), nil), http.StatusForbidden, "forbidden_capability")
}

func TestTeamNeedsRequestAfterOnboarding(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	// While onboarding the team sets up tables without a request.
	table := e.createTables(admin, restA, "Table 1")[0]
	if n := e.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1`, restA); n != 0 {
		t.Fatalf("%d notices during onboarding", n)
	}
	e.exec(`UPDATE restaurants SET status = 'active' WHERE id = $1`, restA)
	expect(t, "add without a request", e.send(admin, http.MethodPost, adminPath(restA, "/tables"), map[string]any{"labels": []string{"T2"}}),
		http.StatusConflict, "change_request_required")
	expect(t, "rename without a request", e.send(admin, http.MethodPatch, adminPath(restA, "/tables/"+str(t, table, "id")), map[string]any{"label": "T9"}),
		http.StatusConflict, "change_request_required")
	expect(t, "remove without a request", e.send(admin, http.MethodDelete, adminPath(restA, "/tables/"+str(t, table, "id")), nil),
		http.StatusConflict, "change_request_required")
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/change-requests"), map[string]any{
		"asked_by": "Asha", "asked_via": "phone", "asked_at": "2026-12-01T10:00:00Z", "note": "Add a table"})
	expect(t, "record the request", rec, http.StatusCreated, "")
	admin.request = str(t, decode(t, rec), "id")
	e.createTables(admin, restA, "T2")
	if n := e.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1 AND kind = 'settings' AND change_request_id = $2`,
		restA, admin.request); n != 1 {
		t.Fatalf("%d notices for the Owner, want 1", n)
	}
}

func itoa(i int) string { return strconv.Itoa(i) }
