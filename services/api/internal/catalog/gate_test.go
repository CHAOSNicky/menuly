package catalog_test

// Every change of the menu by the Menuly team goes through the gate (D-143,
// D-144): after onboarding it needs the restaurant's recorded request, and the
// Owner is told. Hiding needs no request.

import (
	"context"
	"encoding/hex"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// gatedRoute is an admin route that changes the menu: the kind of change the
// Owner is told of, the answer when it is allowed, and a valid request on a
// part of the menu that is made for it.
type gatedRoute struct {
	kind    string
	status  int
	request func(e *env) (path string, body any)
}

// category adds a category at the end of restA's menu.
func (e *env) category(menu uuid.UUID) uuid.UUID {
	e.t.Helper()
	e.n++
	return e.seedCategory(restA, menu, "Section", e.n)
}

// dish adds a category holding one dish.
func (e *env) dish(menu uuid.UUID) (cid, iid uuid.UUID) {
	e.t.Helper()
	cid = e.category(menu)
	return cid, e.seedItem(restA, cid, 1, 8000)
}

func (e *env) ids(sql string, args ...any) []uuid.UUID {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(), sql, args...)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func at(tail string, id ...uuid.UUID) string {
	for _, i := range id {
		tail = strings.Replace(tail, "{}", i.String(), 1)
	}
	return adminPath(restA, tail)
}

// readImport adds a read upload with one accepted dish of an accepted section,
// which the menu has already, so that adding it makes one change.
func (e *env) readImport(menu uuid.UUID) uuid.UUID {
	e.t.Helper()
	cid := e.category(menu)
	var name string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT name_en FROM menu_categories WHERE id = $1`, cid).Scan(&name); err != nil {
		e.t.Fatal(err)
	}
	id, section, dish := uuid.New(), uuid.New(), uuid.New()
	e.exec(`INSERT INTO menu_imports (id, restaurant_id, state, locales, created_by) VALUES ($1, $2, 'ready', '{en}', $3)`,
		id, restA, e.user("internal"))
	e.exec(`INSERT INTO menu_import_rows (id, restaurant_id, import_id, kind, sort_order, review_state)
		VALUES ($1, $2, $3, 'category', 1, 'accepted')`, section, restA, id)
	e.exec(`INSERT INTO menu_import_rows (id, restaurant_id, import_id, kind, parent_row_id, sort_order, price_mode, prices, review_state)
		VALUES ($1, $2, $3, 'item', $4, 2, 'on_request', '[]', 'accepted')`, dish, restA, id, section)
	for row, text := range map[uuid.UUID]string{section: name, dish: "Idli"} {
		e.exec(`INSERT INTO menu_import_texts (restaurant_id, row_id, field, locale, text, origin, state)
			VALUES ($1, $2, 'name', 'en', $3, 'human', 'accepted')`, restA, row, text)
	}
	return id
}

// table adds a table of restA.
func (e *env) table() uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO dining_tables (id, restaurant_id, label, qr_code) VALUES ($1, $2, $3, $4)`,
		id, restA, "T"+id.String()[24:], strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return 'a' + r - '0'
			}
			return r
		}, strings.ReplaceAll(id.String(), "-", "")[20:]))
	return id
}

func gatedRoutes(menu uuid.UUID) map[string]gatedRoute {
	const rid = "/api/admin/restaurants/{rid}"
	return map[string]gatedRoute{
		"POST " + rid + "/tables": {"settings", http.StatusCreated, func(e *env) (string, any) {
			return at("/tables"), map[string]any{"labels": []string{"T-" + uuid.NewString()[:8]}}
		}},
		"PATCH " + rid + "/tables/{tid}": {"settings", http.StatusOK, func(e *env) (string, any) {
			return at("/tables/{}", e.table()), map[string]any{"label": "R-" + uuid.NewString()[:8]}
		}},
		"DELETE " + rid + "/tables/{tid}": {"settings", http.StatusNoContent, func(e *env) (string, any) {
			return at("/tables/{}", e.table()), nil
		}},
		"PUT " + rid + "/ordering-settings": {"settings", http.StatusOK, func(e *env) (string, any) {
			from, to := "staff_first", "kitchen"
			if e.count(`SELECT count(*) FROM ordering_settings WHERE restaurant_id = $1 AND order_route = 'kitchen'`, restA) == 1 {
				from, to = to, from
			}
			return at("/ordering-settings"), map[string]any{"ordering_on": false, "order_route": to,
				"from": map[string]any{"ordering_on": false, "order_route": from}}
		}},
		"PUT " + rid + "/ordering-settings/kitchen-locale": {"settings", http.StatusOK, func(e *env) (string, any) {
			from, to := "en", "kn"
			if e.count(`SELECT count(*) FROM ordering_settings WHERE restaurant_id = $1 AND kitchen_locale = 'kn'`, restA) == 1 {
				from, to = to, from
			}
			return at("/ordering-settings/kitchen-locale"), map[string]any{"kitchen_locale": to, "from": from}
		}},
		"PUT " + rid + "/languages": {"languages", http.StatusOK, func(e *env) (string, any) {
			from, to := []string{"en"}, []string{"en", "kn"}
			if e.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND 'kn' = ANY (enabled_locales)`, restA) == 1 {
				from, to = to, from
			}
			return at("/languages"), map[string]any{"from": from, "enabled": to}
		}},
		"PUT " + rid + "/translations/{locale}": {"translation", http.StatusOK, func(e *env) (string, any) {
			cid := e.category(menu)
			e.pickKannada()
			source := translation.SourceHash(translation.Text{Name: "Section"})
			return at("/translations/kn"), map[string]any{"subject_type": "category_name", "subject_id": cid,
				"source_sha256": hex.EncodeToString(source[:]), "version": 0, "name": "ವಿಭಾಗ", "description": "", "portion": "", "ingredients": []string{}}
		}},
		"POST " + rid + "/translations/{locale}/check": {"translation", http.StatusNoContent, func(e *env) (string, any) {
			id, content, _ := e.categoryTranslation(menu, translation.StateDraft)
			return at("/translations/kn/check"), map[string]any{"translations": []any{map[string]any{"id": id, "content_sha256": content}}}
		}},
		"POST " + rid + "/translations/{locale}/confirm": {"translation", http.StatusNoContent, func(e *env) (string, any) {
			id, content, source := e.categoryTranslation(menu, translation.StateOutdated)
			return at("/translations/kn/confirm"), map[string]any{"translations": []any{
				map[string]any{"id": id, "content_sha256": content, "source_sha256": source}}}
		}},
		"POST " + rid + "/menu-imports/{mid}/apply": {"structure", http.StatusOK, func(e *env) (string, any) {
			return at("/menu-imports/{}/apply", e.readImport(menu)), nil
		}},
		"POST " + rid + "/categories": {"structure", http.StatusCreated, func(*env) (string, any) {
			return at("/categories"), map[string]any{"name": "Desserts"}
		}},
		"PUT " + rid + "/categories/order": {"structure", http.StatusNoContent, func(e *env) (string, any) {
			e.category(menu)
			e.category(menu)
			return at("/categories/order"), map[string]any{"ids": e.ids(
				`SELECT id FROM menu_categories WHERE restaurant_id = $1 AND archived_at IS NULL ORDER BY sort_order DESC, id DESC`, restA)}
		}},
		"PATCH " + rid + "/categories/{cid}": {"text", http.StatusOK, func(e *env) (string, any) {
			return at("/categories/{}", e.category(menu)), map[string]any{"name": "Soups", "version": 1}
		}},
		"POST " + rid + "/categories/{cid}/archive": {"structure", http.StatusNoContent, func(e *env) (string, any) {
			return at("/categories/{}/archive", e.category(menu)), map[string]any{"version": 1}
		}},
		"PUT " + rid + "/categories/{cid}/visibility": {"visibility", http.StatusOK, func(e *env) (string, any) {
			cid := e.category(menu)
			e.exec(`UPDATE menu_categories SET visibility = 'hidden' WHERE id = $1`, cid)
			return at("/categories/{}/visibility", cid), map[string]any{"visibility": "visible", "version": 1}
		}},
		"POST " + rid + "/items": {"structure", http.StatusCreated, func(e *env) (string, any) {
			return at("/items"), newItem(e.category(menu), plainDosa())
		}},
		"POST " + rid + "/photos": {"photo", http.StatusNoContent, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/photos"), map[string]any{"source": "restaurant_original", "confirmed": true,
				"checklist": map[string]bool{"actual_dish": true, "no_added_or_removed_ingredients": true,
					"no_portion_change": true, "no_material_change": true},
				"photos": []any{map[string]any{"item_id": iid, "asset_id": e.photo()}}}
		}},
		"PATCH " + rid + "/items/{iid}": {"structure", http.StatusOK, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/items/{}", iid), map[string]any{"category_id": e.category(menu), "version": 1}
		}},
		"PUT " + rid + "/categories/{cid}/items/order": {"structure", http.StatusNoContent, func(e *env) (string, any) {
			cid, first := e.dish(menu)
			second := e.seedItem(restA, cid, 2, 9000)
			return at("/categories/{}/items/order", cid), map[string]any{"ids": []uuid.UUID{second, first}}
		}},
		"POST " + rid + "/items/{iid}/archive": {"structure", http.StatusNoContent, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/items/{}/archive", iid), map[string]any{"version": 1}
		}},
		"POST " + rid + "/items/{iid}/revisions": {"text", http.StatusOK, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/items/{}/revisions", iid), map[string]any{"content": plainDosa()}
		}},
		"PUT " + rid + "/items/{iid}/prices": {"price", http.StatusOK, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/items/{}/prices", iid), putPrices("listed", 1, map[string]any{"amount_paise": 9500})
		}},
		"PATCH " + rid + "/items/{iid}/availability": {"availability", http.StatusOK, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/items/{}/availability", iid), map[string]any{"availability": "unavailable", "version": 1}
		}},
		"PUT " + rid + "/items/{iid}/unavailable-display": {"availability", http.StatusOK, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			return at("/items/{}/unavailable-display", iid), map[string]any{"unavailable_display": "hide", "version": 1}
		}},
		"PUT " + rid + "/items/{iid}/visibility": {"visibility", http.StatusOK, func(e *env) (string, any) {
			_, iid := e.dish(menu)
			e.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, iid)
			return at("/items/{}/visibility", iid), map[string]any{"visibility": "visible", "version": 1}
		}},
		"PUT " + rid + "/menu-settings/tax-display": {"settings", http.StatusOK, func(e *env) (string, any) {
			next := "inclusive"
			if e.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND tax_display = 'inclusive'`, restA) == 1 {
				next = "exclusive"
			}
			return at("/menu-settings/tax-display"), map[string]any{"tax_display": next, "version": e.restaurantVersion(restA)}
		}},
		"PUT " + rid + "/menu-settings/unavailable-default": {"settings", http.StatusOK, func(e *env) (string, any) {
			e.exec(`UPDATE restaurants SET unavailable_default = 'hide' WHERE id = $1`, restA)
			return at("/menu-settings/unavailable-default"),
				map[string]any{"unavailable_default": "show_as_unavailable", "version": e.restaurantVersion(restA)}
		}},
		"PUT " + rid + "/menu-settings/search-indexing": {"settings", http.StatusOK, func(e *env) (string, any) {
			e.exec(`UPDATE restaurants SET search_indexable = true WHERE id = $1`, restA)
			return at("/menu-settings/search-indexing"),
				map[string]any{"search_indexable": false, "version": e.restaurantVersion(restA)}
		}},
		"PUT " + rid + "/branding": {"branding", http.StatusOK, func(e *env) (string, any) {
			// A slogan that differs from the last one, so there is something to save.
			var replaces any
			var id uuid.UUID
			n := e.count(`SELECT count(*) FROM branding_revisions WHERE restaurant_id = $1`, restA)
			if n > 0 {
				if err := e.d.Admin.QueryRow(context.Background(),
					`SELECT id FROM branding_revisions WHERE restaurant_id = $1 AND state IN ('waiting', 'approved')
					ORDER BY state = 'approved' LIMIT 1`, restA).Scan(&id); err != nil {
					e.t.Fatal(err)
				}
				replaces = id
			}
			return at("/branding"), map[string]any{"display_name": "Test Cafe", "slogan": strconv.Itoa(n), "description": "",
				"template": "ember", "main_colour": "", "accent_colour": "", "effects": true, "logo": nil, "cover": nil,
				"google_rating": "", "google_reviews": 0, "replaces": replaces, "confirmed": false}
		}},
	}
}

// photo adds a checked dish photo of restA.
func (e *env) photo() uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, sha256, validation_state, uploaded_by)
		VALUES ($1, $2, 'dish_photo', 'menuly-test', $3, $4, 'valid', $5)`,
		id, restA, "media/originals/"+id.String(), make([]byte, 32), e.user("internal"))
	return id
}

func (e *env) pickKannada() {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET enabled_locales = array_append(enabled_locales, 'kn') WHERE id = $1 AND NOT 'kn' = ANY (enabled_locales)`, restA)
}

// categoryTranslation adds a Kannada translation of a new category's name in
// state, an outdated one written for an earlier name. It returns the row and
// the hashes a person sees: of its text and of the current English.
func (e *env) categoryTranslation(menu uuid.UUID, state string) (id uuid.UUID, content, source string) {
	e.t.Helper()
	cid := e.category(menu)
	e.pickKannada()
	current := translation.SourceHash(translation.Text{Name: "Section"})
	written := current
	if state == translation.StateOutdated {
		written = translation.SourceHash(translation.Text{Name: "Earlier"})
	}
	text := translation.Text{Name: "ವಿಭಾಗ"}
	hash := translation.ContentHash("kn", translation.SubjectCategory, written, text)
	id, by := uuid.New(), e.user("internal")
	e.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, category_id, source_sha256, name, origin, content_sha256,
		state, created_by, editors, checked_by, checked_at)
		VALUES ($1, $2, 'kn', 'category_name', $3, $4, $5, 'human', $6, $7, $8, ARRAY[$8]::uuid[],
		CASE WHEN $7 <> 'draft' THEN $8::uuid END, CASE WHEN $7 <> 'draft' THEN now() END)`,
		id, restA, cid, written[:], text.Name, hash[:], state, by)
	return id, hex.EncodeToString(hash[:]), hex.EncodeToString(current[:])
}

// ungatedRoutes are the unsafe routes of a restaurant that need no request,
// each with the reason.
var ungatedRoutes = map[string]string{
	"POST /api/admin/restaurants/{rid}/members":                           "members are not the menu (design note 8)",
	"POST /api/admin/restaurants/{rid}/menu-pause":                        "pausing needs no request (D-144)",
	"POST /api/admin/restaurants/{rid}/menu-resume":                       "only Menuly ends its pause (D-198)",
	"POST /api/admin/restaurants/{rid}/churn":                             "the subscription is not the menu",
	"PUT /api/admin/restaurants/{rid}/subscription":                       "the subscription is not the menu",
	"PUT /api/admin/restaurants/{rid}/subscription/trial-end":             "the subscription is not the menu",
	"PATCH /api/admin/restaurants/{rid}/members/{mid}":                    "members are not the menu",
	"DELETE /api/admin/restaurants/{rid}/members/{mid}":                   "members are not the menu",
	"POST /api/admin/restaurants/{rid}/ownership-transfer":                "members are not the menu",
	"POST /api/admin/restaurants/{rid}/owner-invitation":                  "members are not the menu",
	"PUT /api/admin/restaurants/{rid}/profile":                            "contact details are not the menu",
	"POST /api/admin/restaurants/{rid}/slug":                              "the web address is not the menu",
	"PUT /api/admin/restaurants/{rid}/role-switches/{key}":                "role switches are not the menu",
	"PUT /api/admin/restaurants/{rid}/ordering-settings/cancel-rule":      "the team sets it only during onboarding (D-126)",
	"POST /api/admin/restaurants/{rid}/change-requests":                   "it records the request",
	"POST /api/admin/restaurants/{rid}/dietary-confirmations":             "the recorded confirmation is its own proof; the Owner is told",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/withdraw":          "takes a version back from review; changes nothing approved",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/cancel":       "cancels an old request; changes no menu",
	"POST /api/admin/restaurants/{rid}/onboarding-approvals":              "it sends the menu; refused after onboarding",
	"POST /api/admin/restaurants/{rid}/onboarding-approvals/{id}/cancel":  "takes the menu back; changes nothing approved",
	"PUT /api/admin/restaurants/{rid}/onboarding-approvals/{id}/assignee": "who follows up is not the menu",

	"POST /api/admin/restaurants/{rid}/translations/{locale}/discard": "drops an unsent translation; changes nothing the menu shows",

	// The menu reader works on an uploaded file and its own draft. The menu
	// changes only when the draft is added, and that route (apply) is gated.
	"POST /api/admin/restaurants/{rid}/uploads":                                "an uploaded file is not the menu",
	"POST /api/admin/restaurants/{rid}/uploads/{aid}/complete":                 "an uploaded file is not the menu",
	"POST /api/admin/restaurants/{rid}/photos/uploads":                         "an uploaded file is not the menu",
	"POST /api/admin/restaurants/{rid}/photos/uploads/{aid}/complete":          "an uploaded file is not the menu",
	"POST /api/admin/restaurants/{rid}/change-requests/uploads":                "the screenshot is part of the request",
	"POST /api/admin/restaurants/{rid}/change-requests/uploads/{aid}/complete": "the screenshot is part of the request",
	"POST /api/admin/restaurants/{rid}/branding/uploads":                       "an uploaded file is not the branding",
	"POST /api/admin/restaurants/{rid}/branding/uploads/{aid}/complete":        "an uploaded file is not the branding",
	"POST /api/admin/restaurants/{rid}/menu-imports":                           "reads a file into a draft; changes no menu",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/retry":               "reads a failed page again; changes no menu",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/discard":             "drops the draft; changes no menu",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/rows":                "edits the draft; changes no menu",
	"PATCH /api/admin/restaurants/{rid}/menu-imports/{mid}/rows/{row}":         "edits the draft; changes no menu",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/translate":           "writes draft texts of the upload; changes no menu",
}

// heldElsewhere are the routes that need a request and work only on a published
// menu, which these tests do not have; each names the test that holds it to the
// request and to the Owner's notice.
var heldElsewhere = map[string]string{
	"POST /api/admin/restaurants/{rid}/publications/{no}/restore": "publishing: TestRestoreNeedsARequest, TestRestoreKeepsToday",
}

func (e *env) endOnboarding(rest uuid.UUID) {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`,
		rest, e.user("restaurant"))
}

// recordRequest records a request of the restaurant as c and names it on c's
// following calls.
func (e *env) recordRequest(c *client) string {
	e.t.Helper()
	c.request = ""
	rec := e.send(c, http.MethodPost, adminPath(restA, "/change-requests"), map[string]any{
		"asked_by": "The Owner", "asked_via": "phone", "asked_at": time.Now().Add(-time.Minute).Format(time.RFC3339),
		"note": "Asked for a change on the phone."})
	expect(e.t, "record request", rec, http.StatusCreated, "")
	c.request = idOf(e.t, decode(e.t, rec)).String()
	return c.request
}

// menuState is a fingerprint of everything a menu route of restA can write.
func (e *env) menuState() string {
	e.t.Helper()
	var out string
	err := e.d.Admin.QueryRow(context.Background(), `SELECT concat_ws('|',
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM menus t WHERE restaurant_id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM menu_categories t WHERE restaurant_id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM menu_items t WHERE restaurant_id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM menu_item_price_entries t WHERE restaurant_id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM menu_item_revisions t WHERE restaurant_id = $1),
  (SELECT to_jsonb(t)::text FROM restaurants t WHERE id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM translations t WHERE restaurant_id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM photo_versions t WHERE restaurant_id = $1),
  (SELECT string_agg(to_jsonb(t)::text, ',' ORDER BY t.id) FROM branding_revisions t WHERE restaurant_id = $1),
  (SELECT count(*)::text FROM team_changes WHERE restaurant_id = $1))`, restA).Scan(&out)
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

// TestEveryAdminMenuRouteIsGated walks every unsafe route of a restaurant in
// the admin dashboard. A new route fails it until it is gated or listed with
// the reason it needs no request.
func TestEveryAdminMenuRouteIsGated(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)

	routes, err := httpserver.APIRoutes(httpserver.Deps{Config: config.Config{Env: config.EnvTest, Domain: testDomain}, Keys: e.keys})
	if err != nil {
		t.Fatal(err)
	}
	rules := routes.Admin.Rules()
	gated := gatedRoutes(menu)
	for _, key := range slices.Sorted(maps.Keys(rules)) {
		method, pattern, _ := strings.Cut(key, " ")
		if method == http.MethodGet || !strings.HasPrefix(pattern, "/api/admin/restaurants/{rid}/") {
			continue
		}
		if _, ok := ungatedRoutes[key]; ok {
			continue
		}
		if _, ok := heldElsewhere[key]; ok {
			continue
		}
		route, ok := gated[key]
		if !ok {
			t.Errorf("%s changes a restaurant and is not listed: gate it, or give the reason it needs no request", key)
			continue
		}
		path, body := route.request(e)
		before := e.menuState()
		rec := e.send(admin, method, path, body)
		if rec.Code != http.StatusConflict || code(rec) != "change_request_required" {
			t.Errorf("%s without a request: %d %q (%s)", key, rec.Code, code(rec), rec.Body.String())
		}
		if e.menuState() != before {
			t.Errorf("%s without a request changed the menu", key)
		}
	}
	for _, key := range slices.Concat(slices.Collect(maps.Keys(gated)), slices.Collect(maps.Keys(ungatedRoutes)),
		slices.Collect(maps.Keys(heldElsewhere))) {
		if _, ok := rules[key]; !ok {
			t.Errorf("%s is listed but is not a route", key)
		}
	}
}

// Each change of the team after onboarding is told to the Owner once, with its
// audit event; before onboarding ended nothing is.
func TestTeamChangeIsTold(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	admin := e.internalUser("menuly_admin")
	gated := gatedRoutes(menu)
	told := func() int { return e.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1`, restA) }

	for _, key := range slices.Sorted(maps.Keys(gated)) {
		method, _, _ := strings.Cut(key, " ")
		path, body := gated[key].request(e)
		expect(t, "onboarding: "+key, e.send(admin, method, path, body), gated[key].status, "")
	}
	if n := told(); n != 0 {
		t.Fatalf("%d changes told before onboarding ended", n)
	}

	e.endOnboarding(restA)
	request := e.recordRequest(admin)
	for _, key := range slices.Sorted(maps.Keys(gated)) {
		method, _, _ := strings.Cut(key, " ")
		path, body := gated[key].request(e)
		n := told()
		e.exec(`DELETE FROM river.river_job WHERE kind = 'notify.team_changes_email'`)
		expect(t, key, e.send(admin, method, path, body), gated[key].status, "")
		if j := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.team_changes_email' AND args->>'restaurant_id' = $1::text`,
			restA); j != 1 {
			t.Errorf("%s: %d emails to the Owner asked for, want one", key, j)
		}
		if got := told() - n; got != 1 {
			t.Errorf("%s: %d changes told, want one", key, got)
			continue
		}
		if m := e.count(`SELECT count(*) FROM team_changes c JOIN audit_logs a ON a.event_id = c.event_id AND a.restaurant_id = c.restaurant_id
			WHERE c.restaurant_id = $1 AND c.kind = $2 AND c.change_request_id = $3 AND c.made_by = $4
			AND c.id = (SELECT id FROM team_changes ORDER BY id DESC LIMIT 1)`, restA, gated[key].kind, request, admin.user); m != 1 {
			t.Errorf("%s: the told change is not of kind %q with its event and request", key, gated[key].kind)
		}
	}
}

func TestHideNeedsNoRequest(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid, iid := e.dish(menu)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)

	expect(t, "hide category", e.send(admin, http.MethodPut, at("/categories/{}/visibility", cid),
		map[string]any{"visibility": "hidden", "version": 1}), http.StatusOK, "")
	expect(t, "hide dish", e.send(admin, http.MethodPut, at("/items/{}/visibility", iid),
		map[string]any{"visibility": "hidden", "version": 1}), http.StatusOK, "")
	expect(t, "default hide", e.send(admin, http.MethodPut, at("/menu-settings/unavailable-default"),
		map[string]any{"unavailable_default": "hide", "version": e.restaurantVersion(restA)}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1 AND change_request_id IS NULL`, restA); n != 3 {
		t.Errorf("%d hides told, want 3", n)
	}
}

func TestShowNeedsRequest(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	e.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, iid)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)
	show := map[string]any{"visibility": "visible", "version": 1}

	expect(t, "without", e.send(admin, http.MethodPut, at("/items/{}/visibility", iid), show), http.StatusConflict, "change_request_required")
	e.recordRequest(admin)
	expect(t, "with", e.send(admin, http.MethodPut, at("/items/{}/visibility", iid), show), http.StatusOK, "")
}

func TestSupportPriceInOnboardingRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	support := e.internalUser("support")
	before := e.menuState()
	expect(t, "support in onboarding", e.send(support, http.MethodPut, at("/items/{}/prices", iid),
		putPrices("listed", 1, map[string]any{"amount_paise": 9500})), http.StatusForbidden, "forbidden_capability")
	if e.menuState() != before {
		t.Error("the refused change was written")
	}
}

func TestSupportPriceWithRequest(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	support := e.internalUser("support")
	e.endOnboarding(restA)
	put := putPrices("listed", 1, map[string]any{"amount_paise": 9500})

	expect(t, "without", e.send(support, http.MethodPut, at("/items/{}/prices", iid), put), http.StatusConflict, "change_request_required")
	e.recordRequest(support)
	expect(t, "with", e.send(support, http.MethodPut, at("/items/{}/prices", iid), put), http.StatusOK, "")
}

func TestOneRequestCoversSeveralChanges(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid, iid := e.dish(menu)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)
	request := e.recordRequest(admin)

	expect(t, "rename", e.send(admin, http.MethodPatch, at("/categories/{}", cid),
		map[string]any{"name": "Soups", "version": 1}), http.StatusOK, "")
	expect(t, "price", e.send(admin, http.MethodPut, at("/items/{}/prices", iid),
		putPrices("listed", 1, map[string]any{"amount_paise": 9500})), http.StatusOK, "")
	expect(t, "availability", e.send(admin, http.MethodPatch, at("/items/{}/availability", iid),
		map[string]any{"availability": "unavailable", "version": 2}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM team_changes WHERE change_request_id = $1`, request); n != 3 {
		t.Errorf("%d changes on the request, want 3", n)
	}
}

func TestRestaurantActorNeverGated(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid, iid := e.dish(menu)
	owner := e.restaurantUser(restA, "owner")
	e.endOnboarding(restA)
	owner.request = "not a request" // the header is ignored on the restaurant's routes

	expect(t, "rename", e.send(owner, http.MethodPatch, appPath(restA, "/categories/"+cid.String()),
		map[string]any{"name": "Soups", "version": 1}), http.StatusOK, "")
	expect(t, "price", e.send(owner, http.MethodPut, appPath(restA, "/items/"+iid.String()+"/prices"),
		putPrices("listed", 1, map[string]any{"amount_paise": 9500})), http.StatusOK, "")
	expect(t, "setting", e.send(owner, http.MethodPut, appPath(restA, "/menu-settings/tax-display"),
		map[string]any{"tax_display": "inclusive", "version": e.restaurantVersion(restA)}), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM team_changes`); n != 0 {
		t.Errorf("%d changes of the restaurant told to itself", n)
	}
}

func TestMalformedRequestHeader(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)
	admin.request = "not-a-request"
	expect(t, "malformed", e.send(admin, http.MethodPatch, at("/categories/{}", cid),
		map[string]any{"name": "Soups", "version": 1}), http.StatusConflict, "change_request_invalid")
}

// Two settings saves at once both lock the restaurant row for update: one wins,
// the other sees the new version. Neither deadlocks.
func TestConcurrentSettingsChanges(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)
	e.recordRequest(admin)

	for round := range 10 {
		values := []string{"inclusive", "exclusive"}
		if round%2 == 1 {
			values = []string{"exclusive", "inclusive"}
		}
		e.exec(`UPDATE restaurants SET tax_display = 'not_specified' WHERE id = $1`, restA)
		version := e.restaurantVersion(restA)
		var wg sync.WaitGroup
		got := make([]string, len(values))
		for i, v := range values {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rec := e.send(admin, http.MethodPut, at("/menu-settings/tax-display"), map[string]any{"tax_display": v, "version": version})
				got[i] = http.StatusText(rec.Code) + " " + code(rec)
			}()
		}
		wg.Wait()
		slices.Sort(got)
		if want := []string{"Conflict version_conflict", "OK "}; !slices.Equal(got, want) {
			t.Fatalf("round %d: %q, want %q", round, got, want)
		}
	}
}
