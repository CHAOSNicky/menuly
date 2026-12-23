package catalog_test

// Every change of the menu by the Menuly team goes through the gate (D-143,
// D-144): after onboarding it needs the restaurant's recorded request, and the
// Owner is told. Hiding needs no request.

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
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

func gatedRoutes(menu uuid.UUID) map[string]gatedRoute {
	const rid = "/api/admin/restaurants/{rid}"
	return map[string]gatedRoute{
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
			return at("/items/{}/revisions", iid), map[string]any{"action": "save_draft", "content": plainDosa()}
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
	}
}

// ungatedRoutes are the unsafe routes of a restaurant that need no request,
// each with the reason. "until Task N" is removed or gated by that task of the
// plan roles-and-one-save.
var ungatedRoutes = map[string]string{
	"POST /api/admin/restaurants/{rid}/members":                     "members are not the menu (design note 8)",
	"PATCH /api/admin/restaurants/{rid}/members/{mid}":              "members are not the menu",
	"DELETE /api/admin/restaurants/{rid}/members/{mid}":             "members are not the menu",
	"POST /api/admin/restaurants/{rid}/ownership-transfer":          "members are not the menu",
	"POST /api/admin/restaurants/{rid}/owner-invitation":            "members are not the menu",
	"PUT /api/admin/restaurants/{rid}/profile":                      "contact details are not the menu",
	"POST /api/admin/restaurants/{rid}/slug":                        "the web address is not the menu",
	"PUT /api/admin/restaurants/{rid}/role-switches/{key}":          "role switches are not the menu",
	"POST /api/admin/restaurants/{rid}/change-requests":             "it records the request",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/withdraw":    "takes a version back from review; changes nothing approved",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/cancel": "cancels an old request; changes no menu",

	"POST /api/admin/restaurants/{rid}/revisions/{rev}/submit":             "until Task 6",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/internal-review":    "until Task 6",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/return":             "until Task 6",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/send":               "until Task 6",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/approve-on-behalf":  "until Task 6",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/request-changes":    "until Task 6",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/external-approvals": "until Task 6",

	"POST /api/admin/restaurants/{rid}/review-requests":                         "until Task 7",
	"PATCH /api/admin/restaurants/{rid}/review-requests/{id}":                   "until Task 7",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/send":               "until Task 7",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/decisions":          "until Task 7",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/external-approvals": "until Task 7",

	"PUT /api/admin/restaurants/{rid}/languages/{locale}/approver":            "until Task 8",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/review-requests": "until Task 8",
	"PUT /api/admin/restaurants/{rid}/translations/{locale}":                  "until Task 8",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/check":           "until Task 8",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/approve":         "until Task 8",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/discard":         "until Task 8",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/approve-own":     "until Task 8",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/confirm":         "until Task 8",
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
	for _, key := range slices.Concat(slices.Collect(maps.Keys(gated)), slices.Collect(maps.Keys(ungatedRoutes))) {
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
		expect(t, key, e.send(admin, method, path, body), gated[key].status, "")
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
