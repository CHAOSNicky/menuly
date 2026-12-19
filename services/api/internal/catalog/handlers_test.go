package catalog_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// categoryNames returns the names of the menu's categories in order.
func categoryNames(t *testing.T, menu map[string]any) []string {
	t.Helper()
	var out []string
	cats, _ := menu["categories"].([]any)
	for _, c := range cats {
		out = append(out, c.(map[string]any)["name"].(string))
	}
	return out
}

func TestCreateAndRenameCategory(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")

	rec := e.send(owner, http.MethodPost, appPath(restA, "/categories"), map[string]any{"name": "  Starters "})
	expect(t, "create first", rec, http.StatusCreated, "")
	first := decode(t, rec)
	rec = e.send(owner, http.MethodPost, appPath(restA, "/categories"), map[string]any{"name": "Mains"})
	expect(t, "create second", rec, http.StatusCreated, "")
	second := decode(t, rec)
	if first["name"] != "Starters" || first["sort_order"] != float64(1) || second["sort_order"] != float64(2) ||
		first["visibility"] != "visible" || first["version"] != float64(1) {
		t.Errorf("created %v and %v", first, second)
	}
	if n := e.count(`SELECT count(*) FROM menus WHERE restaurant_id = $1`, restA); n != 1 {
		t.Errorf("%d menus, want one", n)
	}
	evs := e.events("category.created", restA)
	if len(evs) != 2 || !slices.Equal(toStrings(evs[0]["fields_changed"]), []string{"name"}) {
		t.Errorf("category.created events %v", evs)
	}

	cid := idOf(t, first)
	rec = e.send(owner, http.MethodPatch, appPath(restA, "/categories/"+cid.String()), map[string]any{"name": "Soups", "version": 1})
	expect(t, "rename", rec, http.StatusOK, "")
	if decode(t, rec)["version"] != float64(2) {
		t.Errorf("rename answered %s", rec.Body.String())
	}
	evs = e.events("category.updated", restA)
	if len(evs) != 1 || !slices.Equal(toStrings(evs[0]["fields_changed"]), []string{"name"}) {
		t.Errorf("category.updated events %v", evs)
	}
	// The same name again changes nothing: the version stays, no event.
	rec = e.send(owner, http.MethodPatch, appPath(restA, "/categories/"+cid.String()), map[string]any{"name": "Soups", "version": 2})
	expect(t, "rename to the same name", rec, http.StatusOK, "")
	if decode(t, rec)["version"] != float64(2) || len(e.events("category.updated", restA)) != 1 {
		t.Errorf("no-op rename answered %s", rec.Body.String())
	}
	// A name that breaks the rule is a field error and writes nothing.
	for name, body := range map[string]any{"empty": "   ", "too long": strings.Repeat("x", 81), "control character": "Tea\nCoffee"} {
		rec = e.send(owner, http.MethodPost, appPath(restA, "/categories"), map[string]any{"name": body})
		expect(t, "create "+name, rec, http.StatusUnprocessableEntity, "validation")
	}
	if n := e.count(`SELECT count(*) FROM menu_categories WHERE restaurant_id = $1`, restA); n != 2 {
		t.Errorf("%d categories, want 2", n)
	}
	// The same operation through the admin route, as an internal actor.
	admin := e.internalUser("menuly_admin")
	rec = e.send(admin, http.MethodPost, adminPath(restA, "/categories"), map[string]any{"name": "Desserts"})
	expect(t, "admin create", rec, http.StatusCreated, "")
	if decode(t, rec)["sort_order"] != float64(3) {
		t.Errorf("admin create answered %s", rec.Body.String())
	}
}

func TestConcurrentFirstCategoriesMakeOneMenu(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	var wg sync.WaitGroup
	statuses := make([]int, 5)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := e.send(owner, http.MethodPost, appPath(restA, "/categories"), map[string]any{"name": fmt.Sprintf("Section %d", i)})
			statuses[i] = rec.Code
		}()
	}
	wg.Wait()
	for i, s := range statuses {
		if s != http.StatusCreated {
			t.Errorf("request %d answered %d", i, s)
		}
	}
	if n := e.count(`SELECT count(*) FROM menus WHERE restaurant_id = $1`, restA); n != 1 {
		t.Errorf("%d menus, want one", n)
	}
	if n := e.count(`SELECT count(DISTINCT sort_order) FROM menu_categories WHERE restaurant_id = $1`, restA); n != 5 {
		t.Errorf("%d distinct positions, want 5", n)
	}
}

func TestCategoryVisibilityIsFastUpdate(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Starters", 1)
	version := 1
	put := func(name string, c *client, admin bool, value string, status int) {
		t.Helper()
		path := appPath(restA, "/categories/"+cid.String()+"/visibility")
		if admin {
			path = adminPath(restA, "/categories/"+cid.String()+"/visibility")
		}
		rec := e.send(c, http.MethodPut, path, map[string]any{"visibility": value, "version": version})
		expect(t, name, rec, status, "")
		if status == http.StatusOK {
			version++
			if decode(t, rec)["version"] != float64(version) {
				t.Errorf("%s answered %s", name, rec.Body.String())
			}
		}
	}
	owner := e.restaurantUser(restA, "owner")
	put("Owner hides", owner, false, "hidden", http.StatusOK)
	put("Manager shows", e.restaurantUser(restA, "manager"), false, "visible", http.StatusOK)
	put("Menuly Admin hides", e.internalUser("menuly_admin"), true, "hidden", http.StatusOK)
	put("Platform Owner shows", e.internalUser("platform_owner"), true, "visible", http.StatusOK)
	put("Staff", e.restaurantUser(restA, "staff"), false, "hidden", http.StatusForbidden)
	put("Support", e.internalUser("support"), true, "hidden", http.StatusForbidden)
	put("Photographer", e.internalUser("photographer"), true, "hidden", http.StatusNotFound)

	evs := e.events("category.updated", restA)
	if len(evs) != 4 {
		t.Fatalf("%d category.updated events, want 4: %v", len(evs), evs)
	}
	for _, ev := range evs {
		if !slices.Equal(toStrings(ev["fields_changed"]), []string{"visibility"}) {
			t.Errorf("event %v", ev)
		}
	}
	rec := e.send(owner, http.MethodPut, appPath(restA, "/categories/"+cid.String()+"/visibility"),
		map[string]any{"visibility": "gone", "version": version})
	expect(t, "unknown value", rec, http.StatusUnprocessableEntity, "validation")
	if got := fieldErrors(t, rec)["visibility"]; got != "visibility_invalid" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
}

func TestReorderNeedsExactSet(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	a := e.seedCategory(restA, menu, "A", 1)
	b := e.seedCategory(restA, menu, "B", 2)
	c := e.seedCategory(restA, menu, "C", 3)
	menuB := e.seedMenu(restB)
	foreign := e.seedCategory(restB, menuB, "Foreign", 1)
	owner := e.restaurantUser(restA, "owner")
	path := appPath(restA, "/categories/order")

	for name, ids := range map[string][]uuid.UUID{
		"missing": {a, b}, "extra": {a, b, c, uuid.New()}, "another restaurant's ID": {a, b, foreign},
		"duplicate": {a, a, b}, "empty": {},
	} {
		rec := e.send(owner, http.MethodPut, path, map[string]any{"ids": ids})
		expect(t, name, rec, http.StatusConflict, "order_stale")
	}
	if n := e.count(`SELECT count(*) FROM menu_categories WHERE restaurant_id = $1 AND sort_order = 1 AND id = $2`, restA, a); n != 1 {
		t.Error("a refused order changed the positions")
	}

	rec := e.send(owner, http.MethodPut, path, map[string]any{"ids": []uuid.UUID{c, a, b}})
	expect(t, "reorder", rec, http.StatusNoContent, "")
	menuRead := decode(t, e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil))
	if got := categoryNames(t, menuRead); !slices.Equal(got, []string{"C", "A", "B"}) {
		t.Errorf("order %v", got)
	}
	evs := e.events("category.reordered", restA)
	if len(evs) != 1 || evs[0]["moved_count"] != float64(3) {
		t.Errorf("category.reordered events %v", evs)
	}
	// The same order again moves nothing and records nothing.
	expect(t, "same order", e.send(owner, http.MethodPut, path, map[string]any{"ids": []uuid.UUID{c, a, b}}), http.StatusNoContent, "")
	if n := len(e.events("category.reordered", restA)); n != 1 {
		t.Errorf("%d category.reordered events, want 1", n)
	}
	// Through the admin route, the same rule.
	admin := e.internalUser("menuly_admin")
	rec = e.send(admin, http.MethodPut, adminPath(restA, "/categories/order"), map[string]any{"ids": []uuid.UUID{a, b, foreign}})
	expect(t, "admin with a foreign ID", rec, http.StatusConflict, "order_stale")
}

func TestArchiveCategoryNeedsNoItems(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Starters", 1)
	e.seedCategory(restA, menu, "Mains", 2)
	item := e.seedItem(restA, cid, 1, 12000)
	manager := e.restaurantUser(restA, "manager")
	path := appPath(restA, "/categories/"+cid.String()+"/archive")

	expect(t, "with an item", e.send(manager, http.MethodPost, path, map[string]any{"version": 1}), http.StatusConflict, "category_not_empty")
	e.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, item)
	expect(t, "stale version", e.send(manager, http.MethodPost, path, map[string]any{"version": 7}), http.StatusConflict, "version_conflict")
	expect(t, "archive", e.send(manager, http.MethodPost, path, map[string]any{"version": 1}), http.StatusNoContent, "")
	expect(t, "archive again", e.send(manager, http.MethodPost, path, map[string]any{"version": 2}), http.StatusNotFound, "")
	evs := e.events("category.archived", restA)
	if len(evs) != 1 || len(toStrings(evs[0]["fields_changed"])) != 0 {
		t.Errorf("category.archived events %v", evs)
	}
	menuRead := decode(t, e.send(manager, http.MethodGet, appPath(restA, "/menu"), nil))
	if got := categoryNames(t, menuRead); !slices.Equal(got, []string{"Mains"}) {
		t.Errorf("categories after archive %v", got)
	}
}

func TestStaleCategoryRenameConflicts(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Starters", 1)
	owner := e.restaurantUser(restA, "owner")
	path := appPath(restA, "/categories/"+cid.String())

	expect(t, "first editor", e.send(owner, http.MethodPatch, path, map[string]any{"name": "Soups", "version": 1}), http.StatusOK, "")
	rec := e.send(owner, http.MethodPatch, path, map[string]any{"name": "Salads", "version": 1})
	expect(t, "second editor", rec, http.StatusConflict, "version_conflict")
	var name string
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT name_en FROM menu_categories WHERE id = $1`, cid).Scan(&name); err != nil || name != "Soups" {
		t.Errorf("name %q (%v), want the first editor's", name, err)
	}
	if !strings.Contains(e.logs.String(), "edit.conflict_detected") {
		t.Error("no edit.conflict_detected log line")
	}
	// A request without a version is a bad request, not a silent overwrite.
	expect(t, "no version", e.send(owner, http.MethodPatch, path, map[string]any{"name": "Salads"}), http.StatusBadRequest, "invalid_request")
	// A category of restaurant B through A's path is not found.
	menuB := e.seedMenu(restB)
	foreign := e.seedCategory(restB, menuB, "Foreign", 1)
	expect(t, "foreign category", e.send(owner, http.MethodPatch, appPath(restA, "/categories/"+foreign.String()),
		map[string]any{"name": "Taken", "version": 1}), http.StatusNotFound, "")
	expect(t, "malformed ID", e.send(owner, http.MethodPatch, appPath(restA, "/categories/not-an-id"),
		map[string]any{"name": "Taken", "version": 1}), http.StatusNotFound, "")
}

func TestMenuReadForEveryRole(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	starters := e.seedCategory(restA, menu, "Starters", 1)
	mains := e.seedCategory(restA, menu, "Mains", 2)
	first := e.seedItemWith(restA, starters, 1, seedEntry{"full", 12000}, seedEntry{"half", 7000})
	second := e.seedItem(restA, starters, 2, 9000)
	e.exec(`UPDATE menu_items SET availability = 'unavailable', unavailable_display = 'hide', visibility = 'hidden' WHERE id = $1`, second)
	gone := e.seedItem(restA, mains, 1, 5000)
	e.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, gone)
	e.exec(`UPDATE restaurants SET tax_display = 'inclusive' WHERE id = $1`, restA)
	menuB := e.seedMenu(restB)
	e.seedItem(restB, e.seedCategory(restB, menuB, "Foreign", 1), 1, 100)

	owner := e.restaurantUser(restA, "owner")
	rec := e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil)
	expect(t, "Owner", rec, http.StatusOK, "")
	body := decode(t, rec)
	settings := body["settings"].(map[string]any)
	if settings["tax_display"] != "inclusive" || settings["unavailable_default"] != "show_as_unavailable" {
		t.Errorf("settings %v", settings)
	}
	cats := body["categories"].([]any)
	if len(cats) != 2 {
		t.Fatalf("categories %v", cats)
	}
	items := cats[0].(map[string]any)["items"].([]any)
	if len(items) != 2 || len(cats[1].(map[string]any)["items"].([]any)) != 0 {
		t.Fatalf("items %v and %v", items, cats[1])
	}
	one, two := items[0].(map[string]any), items[1].(map[string]any)
	prices := one["prices"].([]any)
	if one["id"] != first.String() || one["price_mode"] != "listed" || one["availability"] != "available" || one["unavailable_display"] != nil ||
		one["visibility"] != "visible" || len(prices) != 2 || prices[0].(map[string]any)["amount_paise"] != float64(12000) ||
		prices[0].(map[string]any)["label_code"] != "full" || prices[1].(map[string]any)["label_code"] != "half" {
		t.Errorf("first item %v", one)
	}
	if two["availability"] != "unavailable" || two["unavailable_display"] != "hide" || two["visibility"] != "hidden" {
		t.Errorf("second item %v", two)
	}

	for name, c := range map[string]*client{
		"Manager": e.restaurantUser(restA, "manager"), "Staff": e.restaurantUser(restA, "staff"),
	} {
		expect(t, name, e.send(c, http.MethodGet, appPath(restA, "/menu"), nil), http.StatusOK, "")
	}
	for _, role := range []string{"menuly_admin", "platform_owner", "support"} {
		expect(t, role, e.send(e.internalUser(role), http.MethodGet, adminPath(restA, "/menu"), nil), http.StatusOK, "")
	}
	ownerB := e.restaurantUser(restB, "owner")
	expect(t, "user of restaurant B", e.send(ownerB, http.MethodGet, appPath(restA, "/menu"), nil), http.StatusNotFound, "")

	// A restaurant without a menu reads as an empty one and writes nothing.
	restC := uuid.New()
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'charlie', 'Test charlie')`, restC)
	rec = e.send(e.restaurantUser(restC, "owner"), http.MethodGet, appPath(restC, "/menu"), nil)
	expect(t, "restaurant without a menu", rec, http.StatusOK, "")
	if cats := decode(t, rec)["categories"].([]any); len(cats) != 0 {
		t.Errorf("categories %v", cats)
	}
	if n := e.count(`SELECT count(*) FROM menus WHERE restaurant_id = $1`, restC); n != 0 {
		t.Errorf("a read created %d menus", n)
	}
}

func TestStructureNeedsItsCapability(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Starters", 1)
	body := map[string]any{"name": "Soups", "version": 1}
	staff := e.restaurantUser(restA, "staff")
	support, photographer := e.internalUser("support"), e.internalUser("photographer")
	for _, tc := range []struct {
		method, tail string
		body         any
	}{
		{http.MethodPost, "/categories", body},
		{http.MethodPatch, "/categories/" + cid.String(), body},
		{http.MethodPut, "/categories/order", map[string]any{"ids": []uuid.UUID{cid}}},
		{http.MethodPost, "/categories/" + cid.String() + "/archive", map[string]any{"version": 1}},
	} {
		expect(t, "Staff "+tc.method+" "+tc.tail, e.send(staff, tc.method, appPath(restA, tc.tail), tc.body), http.StatusForbidden, "")
		expect(t, "Support "+tc.method+" "+tc.tail, e.send(support, tc.method, adminPath(restA, tc.tail), tc.body), http.StatusForbidden, "")
		expect(t, "Photographer "+tc.method+" "+tc.tail, e.send(photographer, tc.method, adminPath(restA, tc.tail), tc.body), http.StatusNotFound, "")
	}
	if n := e.count(`SELECT count(*) FROM menu_categories WHERE restaurant_id = $1`, restA); n != 1 {
		t.Errorf("%d categories, want the seeded one", n)
	}
}

func TestReadOnlyRestaurantRefusesCatalogWrites(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Starters", 1)
	owner := e.restaurantUser(restA, "owner")
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, restA)

	for _, tc := range []struct {
		method, tail string
		body         any
	}{
		{http.MethodPost, "/categories", map[string]any{"name": "Soups"}},
		{http.MethodPatch, "/categories/" + cid.String(), map[string]any{"name": "Soups", "version": 1}},
		{http.MethodPut, "/categories/order", map[string]any{"ids": []uuid.UUID{cid}}},
		{http.MethodPut, "/categories/" + cid.String() + "/visibility", map[string]any{"visibility": "hidden", "version": 1}},
		{http.MethodPost, "/categories/" + cid.String() + "/archive", map[string]any{"version": 1}},
	} {
		expect(t, tc.method+" "+tc.tail, e.send(owner, tc.method, appPath(restA, tc.tail), tc.body), http.StatusForbidden, "restaurant_read_only")
	}
	expect(t, "read", e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil), http.StatusOK, "")
}

// toStrings reads a JSON array of strings.
func toStrings(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, s := range list {
		out = append(out, s.(string))
	}
	return out
}
