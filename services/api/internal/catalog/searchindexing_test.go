package catalog_test

// The "Show in search engines" setting (D-34): held like the tax display, saved
// at once and never a new version of the menu.

import (
	"net/http"
	"testing"
)

const searchPath = "/menu-settings/search-indexing"

func (e *env) indexable() bool {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND search_indexable`, restA) == 1
}

func (e *env) set(c *client, path string, value bool) (string, map[string]any) {
	return path, map[string]any{"search_indexable": value, "version": e.restaurantVersion(restA)}
}

func TestSearchIndexingIsOwnersAndManagers(t *testing.T) {
	e := newEnv(t)
	owner, manager, staff := e.restaurantUser(restA, "owner"), e.restaurantUser(restA, "manager"), e.restaurantUser(restA, "staff")
	put := func(c *client, path string, body map[string]any) int {
		return e.send(c, http.MethodPut, path, body).Code
	}
	if !e.indexable() {
		t.Fatal("a new restaurant is not shown in search engines")
	}
	path, body := e.set(staff, appPath(restA, searchPath), false)
	expect(t, "Staff", e.send(staff, http.MethodPut, path, body), http.StatusForbidden, "")
	for name, c := range map[string]*client{"Owner": owner, "Manager": manager} {
		for _, value := range []bool{false, true} {
			path, body := e.set(c, appPath(restA, searchPath), value)
			rec := e.send(c, http.MethodPut, path, body)
			expect(t, name, rec, http.StatusOK, "")
			if e.indexable() != value || decode(t, rec)["version"] != float64(e.restaurantVersion(restA)) {
				t.Errorf("%s: indexable %v, answer %s", name, e.indexable(), rec.Body.String())
			}
		}
	}
	menu := decode(t, e.send(staff, http.MethodGet, appPath(restA, "/menu"), nil))
	if menu["settings"].(map[string]any)["search_indexable"] != true {
		t.Errorf("menu read %v", menu["settings"])
	}
	evs := e.events("restaurant.search_indexing_changed", restA)
	if len(evs) != 4 || evs[0]["from"] != "on" || evs[0]["to"] != "off" {
		t.Errorf("events %v", evs)
	}
	// The same value again changes nothing.
	v := e.restaurantVersion(restA)
	if got := put(owner, appPath(restA, searchPath), map[string]any{"search_indexable": true, "version": v}); got != http.StatusOK {
		t.Errorf("same value: %d", got)
	}
	if e.restaurantVersion(restA) != v || len(e.events("restaurant.search_indexing_changed", restA)) != 4 {
		t.Error("a no-op changed the version or recorded an event")
	}
	expect(t, "stale", e.send(owner, http.MethodPut, appPath(restA, searchPath),
		map[string]any{"search_indexable": false, "version": v - 1}), http.StatusConflict, "version_conflict")
	for _, bad := range []map[string]any{{"search_indexable": "no", "version": v}, {"version": v}, {"search_indexable": nil, "version": v}} {
		if got := put(owner, appPath(restA, searchPath), bad); got != http.StatusBadRequest {
			t.Errorf("%v: %d, want 400", bad, got)
		}
	}
}

func TestSearchIndexingByTheTeamNeedsARequest(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	admin := e.internalUser("menuly_admin")
	path := adminPath(restA, searchPath)
	expect(t, "Support", e.send(e.internalUser("support"), http.MethodPut, path,
		map[string]any{"search_indexable": false, "version": e.restaurantVersion(restA)}), http.StatusForbidden, "")
	e.endOnboarding(restA)
	expect(t, "without a request", e.send(admin, http.MethodPut, path,
		map[string]any{"search_indexable": false, "version": e.restaurantVersion(restA)}), http.StatusConflict, "change_request_required")
	e.recordRequest(admin)
	expect(t, "with a request", e.send(admin, http.MethodPut, path,
		map[string]any{"search_indexable": false, "version": e.restaurantVersion(restA)}), http.StatusOK, "")
	notices := decode(t, e.send(owner, http.MethodGet, appPath(restA, "/notices"), nil))["notices"].([]any)
	if len(notices) != 1 {
		t.Fatalf("notices %v", notices)
	}
	detail := notices[0].(map[string]any)["detail"].(map[string]any)
	if detail["fields"].([]any)[0] != "search_indexable" || detail["from"] != "on" || detail["to"] != "off" {
		t.Errorf("notice detail %v", detail)
	}
}

func TestSearchIndexingMakesNoVersion(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	// A live menu: a change of its content or prices would be rendered again.
	e.exec(`INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes)
		VALUES ($1, 1, 'first', $2, '{}')`, restA, e.user("restaurant"))
	jobs := `SELECT count(*) FROM river.river_job WHERE kind LIKE '%render%'`
	before := e.count(jobs)
	expect(t, "setting", e.send(owner, http.MethodPut, appPath(restA, searchPath),
		map[string]any{"search_indexable": false, "version": e.restaurantVersion(restA)}), http.StatusOK, "")
	if e.count(jobs) != before || e.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA) != 1 {
		t.Error("the setting rendered the menu or wrote a version")
	}
	// The same live menu is rendered again for the tax display, so the check above can fail.
	expect(t, "tax", e.send(owner, http.MethodPut, appPath(restA, "/menu-settings/tax-display"),
		map[string]any{"tax_display": "inclusive", "version": e.restaurantVersion(restA)}), http.StatusOK, "")
	if e.count(jobs) == before {
		t.Error("no render job is counted at all")
	}
}

func TestSearchIndexingOfAReadOnlyRestaurant(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, restA)
	expect(t, "read only", e.send(owner, http.MethodPut, appPath(restA, searchPath),
		map[string]any{"search_indexable": false, "version": e.restaurantVersion(restA)}), http.StatusForbidden, "")
}
