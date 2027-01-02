package translation_test

// Tests of the menu languages (D-120): the selection, the progress counts and
// the four routes. They run against
// MENULY_TEST_DATABASE_URL and are skipped without it; every response is
// checked against openapi.yaml.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

var now = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

// acting runs fn in a restaurant transaction of rid with the Owner as the actor
// of the audit events.
func (f *migFx) acting(rid uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: f.owner, Role: "owner"})
	ctx = audit.WithSource(ctx, "restaurant")
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: f.owner}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

func (f *migFx) setEnabled(rid uuid.UUID, from, to []string) (changed bool, err error) {
	err = f.acting(rid, func(ctx context.Context, tx pgx.Tx) error {
		event, err := translation.SetEnabled(ctx, tx, rid, from, to)
		changed = event != uuid.Nil
		return err
	})
	return changed, err
}

func (f *migFx) languages(rid uuid.UUID) []translation.Language {
	f.t.Helper()
	var out []translation.Language
	err := f.tenant(rid, func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = translation.Languages(ctx, tx, rid, teamActor(f.staff))
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// languageEvents are the payloads of the recorded changes of the menu languages.
func (f *migFx) languageEvents(rid uuid.UUID) []map[string][]string {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(),
		`SELECT payload FROM audit_logs WHERE restaurant_id = $1 AND event_name = 'restaurant.languages_changed' ORDER BY id`, rid)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string][]string
	for rows.Next() {
		var p map[string][]string
		if err := rows.Scan(&p); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestEnabledLocales(t *testing.T) {
	f := newMigFx(t)
	f.pick(f.a, "en")
	// The fixture has one category and one item with approved English.
	for i, locale := range []string{"kn", "hi", "ta"} {
		want := translation.Language{Locale: locale, Total: 2, Missing: 2}
		if got := f.languages(f.a); len(got) != 3 || got[i] != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}

	if changed, err := f.setEnabled(f.a, []string{"en"}, []string{"kn", "en"}); err != nil || !changed {
		t.Fatalf("pick Kannada: changed %t, %v", changed, err)
	}
	if got := f.languages(f.a); !got[0].Enabled || got[1].Enabled || got[2].Enabled {
		t.Errorf("enabled %+v", got)
	}
	// The same selection again changes and records nothing.
	if changed, err := f.setEnabled(f.a, []string{"en", "kn"}, []string{"en", "kn"}); err != nil || changed {
		t.Errorf("same selection: changed %t, %v", changed, err)
	}
	for name, c := range map[string]struct {
		to   []string
		code string
	}{
		"English removed": {[]string{"kn"}, "english_required"},
		"unknown code":    {[]string{"en", "fr"}, "invalid"},
		"a code twice":    {[]string{"en", "kn", "kn"}, "invalid"},
		"nothing":         {nil, "english_required"},
	} {
		_, err := f.setEnabled(f.a, []string{"en", "kn"}, c.to)
		wantFields(t, name, err, map[string]string{"enabled": c.code})
	}
	_, err := f.setEnabled(f.a, []string{"en"}, []string{"en", "hi"})
	if !errors.Is(err, translation.ErrVersionConflict) {
		t.Errorf("a stale from: %v", err)
	}
	events := f.languageEvents(f.a)
	if len(events) != 1 || !slices.Equal(events[0]["from"], []string{"en"}) || !slices.Equal(events[0]["to"], []string{"en", "kn"}) {
		t.Errorf("events %v", events)
	}
}

func TestLanguageOffKeepsTranslations(t *testing.T) {
	f := newMigFx(t)
	draft := f.draft(f.a, f.staff, categorySub(f.cat[f.a]), nil, mealKN)
	if _, err := f.setEnabled(f.a, []string{"en", "kn", "hi", "ta"}, []string{"en"}); err != nil {
		t.Fatal(err)
	}
	f.wantState("the draft of a language switched off", draft.ID, translation.StateDraft)
	if _, err := f.setEnabled(f.a, []string{"en"}, []string{"en", "kn"}); err != nil {
		t.Fatal(err)
	}
	if got := f.languages(f.a)[0]; !got.Enabled || got.Total-got.Missing != 1 {
		t.Errorf("kn %+v, want its translation back", got)
	}
}

// addLabel prices an item with a custom label.
func (f *migFx) addLabel(rid, item uuid.UUID, label string) {
	f.t.Helper()
	ctx := context.Background()
	tx, err := f.d.Admin.Begin(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE menu_items SET price_mode = 'listed' WHERE id = $1`, item); err != nil {
		f.t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_custom, amount_paise, sort_order)
		VALUES ($1, $2, $3, $4, 9000, 0)`, uuid.New(), rid, item, label); err != nil {
		f.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		f.t.Fatal(err)
	}
}

func TestLanguageCounts(t *testing.T) {
	f := newMigFx(t)
	rid := f.a
	hash := func(name string) []byte { h := translation.SourceHash(translation.Text{Name: name}); return h[:] }
	itemRow := func(item, rev uuid.UUID, state string, source []byte) {
		f.mustAdd(tr{id: uuid.New(), rid: rid, locale: "kn", subjectType: "item", item: &item, revision: &rev, state: state, name: ptr("ದೋಸೆ"), source: source})
	}
	categoryRow := func(cat uuid.UUID, state string, source []byte) {
		f.mustAdd(tr{id: uuid.New(), rid: rid, locale: "kn", subjectType: "category_name", category: &cat, state: state, name: ptr("ಊಟ"), source: source})
	}

	// Approved: the fixture category. Outdated: an approved row whose English
	// changed without the marking, and a row marked outdated.
	categoryRow(f.cat[rid], "approved", hash("Mains"))
	itemRow(f.item[rid], f.rev[rid], "approved", nil) // a source hash that is not current
	item2, rev2 := f.newItem(rid)
	itemRow(item2, rev2, "outdated", hash("Masala Dosa"))

	// Approved and waiting at once, with every field of the English in the hash.
	item3, rev3 := uuid.New(), uuid.New()
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`, item3, rid, f.cat[rid])
	f.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, description_en, ingredients_en, portion_en, content_sha256, created_by, state)
		VALUES ($1, $2, $3, 1, 'Idli', 'Steamed', ARRAY['Rice'], '2 pieces', decode(repeat('ab', 32), 'hex'), $4, 'approved')`, rev3, rid, item3, f.owner)
	f.exec(`UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, rev3, item3)
	full := translation.SourceHash(translation.Text{Name: "Idli", Description: "Steamed", Ingredients: []string{"Rice"}, Portion: "2 pieces"})
	itemRow(item3, rev3, "approved", full[:])
	itemRow(item3, rev3, "awaiting_approval", full[:])

	// Neither approved nor missing: a draft.
	cat2 := f.newCategory(rid)
	categoryRow(cat2, "draft", nil)

	// Missing: one label used by two items.
	f.addLabel(rid, f.item[rid], "Family pack")
	f.addLabel(rid, item2, "Family pack")

	// Counted nowhere: an item without approved English, an archived item with an
	// approved translation and its label, an archived category.
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`, uuid.New(), rid, f.cat[rid])
	gone, goneRev := f.newItem(rid)
	itemRow(gone, goneRev, "approved", hash("Masala Dosa"))
	f.addLabel(rid, gone, "Old pack")
	f.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, gone)
	goneCat := f.newCategory(rid)
	categoryRow(goneCat, "approved", hash("Mains"))
	f.exec(`UPDATE menu_categories SET archived_at = now() WHERE id = $1`, goneCat)

	got := f.languages(rid)
	want := translation.Language{Locale: "kn", Enabled: true, Total: 6, Approved: 2, Outdated: 2, Waiting: 1, Missing: 1}
	if got[0] != want {
		t.Errorf("kn %+v, want %+v", got[0], want)
	}
	want = translation.Language{Locale: "hi", Enabled: true, Total: 6, Missing: 6}
	if got[1] != want {
		t.Errorf("hi %+v, want %+v", got[1], want)
	}
}

// lhx is migFx behind the API's real route table, with the seven roles.
type lhx struct {
	*migFx
	h        http.Handler
	keys     identity.Keys
	sessions *identity.Sessions
	users    map[string]uuid.UUID // by role key
	outsider uuid.UUID            // a manager of restaurant B
	logs     *bytes.Buffer
}

func newLhx(t *testing.T) *lhx {
	t.Helper()
	x := &lhx{migFx: newMigFx(t), sessions: &identity.Sessions{}, users: map[string]uuid.UUID{}, logs: &bytes.Buffer{},
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	ctx := context.Background()
	tx, err := x.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	x.users["owner"] = x.owner
	x.users["manager"], x.users["staff"], x.outsider = x.user("restaurant"), x.user("restaurant"), x.user("restaurant")
	for _, m := range []struct {
		rid, user uuid.UUID
		role      string
	}{{x.a, x.users["owner"], "owner"}, {x.a, x.users["manager"], "manager"}, {x.a, x.users["staff"], "staff"}, {x.b, x.outsider, "manager"}} {
		x.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status)
			SELECT $1, $2, $3, id, $4, 'active' FROM roles WHERE key = $5`, uuid.New(), m.rid, m.user, m.role == "owner", m.role)
	}
	for _, role := range []string{"platform_owner", "menuly_admin", "photographer", "support"} {
		x.users[role] = x.user("internal")
		x.exec(`INSERT INTO internal_role_assignments (user_id, role_id) SELECT $1, id FROM roles WHERE key = $2`, x.users[role], role)
	}
	x.exec(`UPDATE users SET status = 'active'`)
	logger := logging.New(x.logs, "test", "v1")
	routes, err := httpserver.APIRoutes(httpserver.Deps{Config: config.Config{Env: config.EnvTest, Domain: "menuly.co.in"}, Pools: x.d.Pools,
		Keys: x.keys, Sessions: x.sessions, Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6)})
	if err != nil {
		t.Fatal(err)
	}
	x.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
	return x
}

type client struct {
	app       identity.App
	raw, csrf string
	request   string // the change request named on the calls
}

func (x *lhx) client(user uuid.UUID, app identity.App) client {
	x.t.Helper()
	ctx := context.Background()
	var c client
	err := db.InTx(ctx, x.d.Pools.Tenant, func(tx pgx.Tx) error {
		_, s, err := x.sessions.Create(ctx, tx, user, app, "desktop")
		if err != nil {
			return err
		}
		raw, s, err := x.sessions.Rotate(ctx, tx, s, true)
		c = client{app: app, raw: raw, csrf: identity.CSRFToken(x.keys, s.ID)}
		return err
	})
	if err != nil {
		x.t.Fatal(err)
	}
	return c
}

// as is the client of a role on its own dashboard.
func (x *lhx) as(role string) client {
	app := identity.AppAdmin
	if role == "owner" || role == "manager" || role == "staff" {
		app = identity.AppRestaurant
	}
	return x.client(x.users[role], app)
}

func (x *lhx) send(c client, method, path string, body any) *httptest.ResponseRecorder {
	x.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			x.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(x.t.Context(), method, path, &buf)
	req.Host = "app.menuly.co.in"
	if c.app == identity.AppAdmin {
		req.Host = "admin.menuly.co.in"
	}
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	req.Header.Set("Origin", "https://"+req.Host)
	req.Header.Set("X-Menuly-CSRF", c.csrf)
	if c.request != "" {
		req.Header.Set(teamchange.RequestHeader, c.request)
	}
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, req)
	openapitest.Check(x.t, req, rec)
	return rec
}

func expect(t *testing.T, what string, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != status || (code != "" && p.Code != code) {
		t.Errorf("%s: status %d code %q, want %d %q (body %s)", what, rec.Code, p.Code, status, code, rec.Body.String())
	}
}

func appPath(rid uuid.UUID, tail string) string { return "/api/restaurants/" + rid.String() + tail }
func adminPath(rid uuid.UUID, tail string) string {
	return "/api/admin/restaurants/" + rid.String() + tail
}

func idOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID == uuid.Nil {
		t.Fatalf("no id in %s (%v)", rec.Body.String(), err)
	}
	return out.ID.String()
}

func languagesBody(from []string, enabled ...string) map[string]any {
	return map[string]any{"from": from, "enabled": enabled}
}

func TestLanguageRoutesPermissionMatrix(t *testing.T) {
	x := newLhx(t)
	all := []string{"en", "kn", "hi", "ta"}
	same := languagesBody(all, all...) // changes nothing, so every holder gets 200
	routes := []struct {
		name, method, path string
		body               any
		want               map[string]int
	}{
		{"app list", http.MethodGet, appPath(x.a, "/languages"), nil, map[string]int{"owner": 200, "manager": 200, "staff": 403}},
		{"app select", http.MethodPut, appPath(x.a, "/languages"), same, map[string]int{"owner": 200, "manager": 200, "staff": 403}},
		{"admin list", http.MethodGet, adminPath(x.a, "/languages"), nil, map[string]int{"platform_owner": 200, "menuly_admin": 200, "support": 200, "photographer": 404}},
		{"admin select", http.MethodPut, adminPath(x.a, "/languages"), same, map[string]int{"platform_owner": 200, "menuly_admin": 200, "support": 403, "photographer": 404}},
	}
	checked := 0
	for _, r := range routes {
		for role, status := range r.want {
			code := map[int]string{403: "forbidden_capability", 404: "not_found"}[status]
			expect(t, r.name+" as "+role, x.send(x.as(role), r.method, r.path, r.body), status, code)
			checked++
		}
	}
	if checked != 14 {
		t.Errorf("%d pairs checked", checked)
	}
}

func TestLanguageSelectionOverHTTP(t *testing.T) {
	x := newLhx(t)
	x.pick(x.a, "en")
	owner := x.as("owner")
	rec := x.send(owner, http.MethodPut, appPath(x.a, "/languages"), languagesBody([]string{"en"}, "en", "ta"))
	expect(t, "select", rec, http.StatusOK, "")
	var selected struct {
		Enabled []string `json:"enabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &selected); err != nil || !slices.Equal(selected.Enabled, []string{"en", "ta"}) {
		t.Errorf("select answers %s", rec.Body.String())
	}
	rec = x.send(x.as("menuly_admin"), http.MethodGet, adminPath(x.a, "/languages"), nil)
	var list struct {
		Languages []translation.Language `json:"languages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Languages) != 3 ||
		list.Languages[2] != (translation.Language{Locale: "ta", Enabled: true, Total: 2, Missing: 2}) {
		t.Errorf("list %s", rec.Body.String())
	}
	if events := x.languageEvents(x.a); len(events) != 1 {
		t.Errorf("events %v", events)
	}

	expect(t, "a stale from", x.send(owner, http.MethodPut, appPath(x.a, "/languages"), languagesBody([]string{"en"}, "en", "kn")),
		http.StatusConflict, "version_conflict")
	rec = x.send(owner, http.MethodPut, appPath(x.a, "/languages"), languagesBody([]string{"en", "ta"}, "en", "nobody"))
	expect(t, "an unknown code", rec, http.StatusUnprocessableEntity, "validation")
	// The refused save is logged with its field name and code, never a value.
	if logs := x.logs.String(); strings.Count(logs, `"event":"edit.validation_failed"`) != 1 || strings.Contains(logs, "nobody") {
		t.Errorf("logs %s", logs)
	}
}

func TestLanguagesForeignRestaurantIsNotFound(t *testing.T) {
	x := newLhx(t)
	outsider := x.client(x.outsider, identity.AppRestaurant)
	body := languagesBody([]string{"en", "kn", "hi", "ta"}, "en")
	expect(t, "B reads A", x.send(outsider, http.MethodGet, appPath(x.a, "/languages"), nil), http.StatusNotFound, "not_found")
	expect(t, "B selects for A", x.send(outsider, http.MethodPut, appPath(x.a, "/languages"), body), http.StatusNotFound, "not_found")
	expect(t, "B reads its own", x.send(outsider, http.MethodGet, appPath(x.b, "/languages"), nil), http.StatusOK, "")
	expect(t, "an unknown restaurant", x.send(x.as("menuly_admin"), http.MethodGet, adminPath(uuid.New(), "/languages"), nil), http.StatusNotFound, "not_found")
	if got := x.languages(x.a); !got[0].Enabled {
		t.Errorf("A's languages changed: %+v", got)
	}
}

func TestReadOnlyRestaurantRefusesSelection(t *testing.T) {
	x := newLhx(t)
	x.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, x.a)
	owner := x.as("owner")
	expect(t, "read", x.send(owner, http.MethodGet, appPath(x.a, "/languages"), nil), http.StatusOK, "")
	expect(t, "select", x.send(owner, http.MethodPut, appPath(x.a, "/languages"), languagesBody([]string{"en", "kn", "hi", "ta"}, "en")),
		http.StatusForbidden, "restaurant_read_only")
}
