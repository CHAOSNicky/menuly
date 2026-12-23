package catalog_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// entryRow is a stored price entry.
type entryRow struct {
	ID          uuid.UUID
	Code        *string
	Custom      *string
	AmountPaise int64
	Order       int
}

func (e *env) entries(item uuid.UUID) []entryRow {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT id, label_code, label_custom, amount_paise, sort_order FROM menu_item_price_entries WHERE item_id = $1 ORDER BY sort_order`, item)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []entryRow
	for rows.Next() {
		var r entryRow
		if err := rows.Scan(&r.ID, &r.Code, &r.Custom, &r.AmountPaise, &r.Order); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// itemVersion is the stored version of an item.
func (e *env) itemVersion(item uuid.UUID) int {
	e.t.Helper()
	return e.count(`SELECT version FROM menu_items WHERE id = $1`, item)
}

func (e *env) restaurantVersion(rest uuid.UUID) int {
	e.t.Helper()
	return e.count(`SELECT version FROM restaurants WHERE id = $1`, rest)
}

func pricesPath(group string, rest, item uuid.UUID, tail string) string {
	p := "/items/" + item.String() + tail
	if group == "admin" {
		return adminPath(rest, p)
	}
	return appPath(rest, p)
}

// putPrices is the body of a price update.
func putPrices(mode string, version int, entries ...map[string]any) map[string]any {
	if entries == nil {
		entries = []map[string]any{}
	}
	return map[string]any{"price_mode": mode, "prices": entries, "version": version}
}

func TestStaffUpdatesPricesAndAvailability(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItem(restA, cat, 1, 12000)
	entry := e.entries(item)[0].ID

	type actor struct {
		name  string
		c     *client
		group string
	}
	owner := e.restaurantUser(restA, "owner")
	// After onboarding, so that Support, who holds no draft capability, changes
	// prices too: on the restaurant's recorded request (D-143, D-144).
	e.endOnboarding(restA)
	for i, a := range []actor{
		{"Staff", e.restaurantUser(restA, "staff"), "app"}, {"Owner", owner, "app"},
		{"Manager", e.restaurantUser(restA, "manager"), "app"}, {"Support", e.internalUser("support"), "admin"},
		{"Menuly Admin", e.internalUser("menuly_admin"), "admin"},
	} {
		if a.group == "admin" {
			e.recordRequest(a.c)
		}
		amount := int64(13000 + 100*i)
		rec := e.send(a.c, http.MethodPut, pricesPath(a.group, restA, item, "/prices"),
			putPrices("listed", e.itemVersion(item), map[string]any{"id": entry, "amount_paise": amount}))
		expect(t, a.name+" prices", rec, http.StatusOK, "")
		body := decode(t, rec)
		if body["price_mode"] != "listed" || body["version"] != float64(e.itemVersion(item)) ||
			body["prices"].([]any)[0].(map[string]any)["amount_paise"] != float64(amount) {
			t.Errorf("%s prices answered %s", a.name, rec.Body.String())
		}
		state := []string{"unavailable", "available"}[i%2]
		rec = e.send(a.c, http.MethodPatch, pricesPath(a.group, restA, item, "/availability"),
			map[string]any{"availability": state, "version": e.itemVersion(item)})
		expect(t, a.name+" availability", rec, http.StatusOK, "")
		if decode(t, rec)["version"] != float64(e.itemVersion(item)) {
			t.Errorf("%s availability answered %s", a.name, rec.Body.String())
		}
	}
	if got := e.entries(item); len(got) != 1 || got[0].ID != entry || got[0].AmountPaise != 13400 {
		t.Errorf("entries %+v", got)
	}
	photographer := e.internalUser("photographer")
	expect(t, "Photographer prices", e.send(photographer, http.MethodPut, pricesPath("admin", restA, item, "/prices"),
		putPrices("listed", 1)), http.StatusNotFound, "")
	expect(t, "Photographer availability", e.send(photographer, http.MethodPatch, pricesPath("admin", restA, item, "/availability"),
		map[string]any{"availability": "unavailable", "version": 1}), http.StatusNotFound, "")
	expect(t, "an unknown value", e.send(owner, http.MethodPatch, pricesPath("app", restA, item, "/availability"),
		map[string]any{"availability": "sold_out", "version": e.itemVersion(item)}), http.StatusUnprocessableEntity, "validation")
	// An availability that is already the item's changes nothing.
	v := e.itemVersion(item)
	if n := len(e.events("item.availability_updated", restA)); n != 5 {
		t.Errorf("%d item.availability_updated events, want 5", n)
	}
	cur := e.count(`SELECT count(*) FROM menu_items WHERE id = $1 AND availability = 'unavailable'`, item)
	same := "available"
	if cur == 1 {
		same = "unavailable"
	}
	rec := e.send(e.restaurantUser(restA, "staff"), http.MethodPatch, pricesPath("app", restA, item, "/availability"),
		map[string]any{"availability": same, "version": v})
	expect(t, "same availability", rec, http.StatusOK, "")
	if e.itemVersion(item) != v || len(e.events("item.availability_updated", restA)) != 5 {
		t.Errorf("a no-op availability changed version or recorded an event")
	}
}

func TestPriceEntryIDsAreStable(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItemWith(restA, cat, 1, seedEntry{"half", 7000}, seedEntry{"full", 12000})
	half, full := e.entries(item)[0].ID, e.entries(item)[1].ID
	owner := e.restaurantUser(restA, "owner")
	path := pricesPath("app", restA, item, "/prices")

	// Editing amounts and reordering keeps every ID.
	rec := e.send(owner, http.MethodPut, path, putPrices("listed", 1,
		map[string]any{"id": full, "label_code": "full", "amount_paise": 13000},
		map[string]any{"id": half, "label_code": "half", "amount_paise": 7500}))
	expect(t, "edit and reorder", rec, http.StatusOK, "")
	got := e.entries(item)
	if len(got) != 2 || got[0].ID != full || got[0].AmountPaise != 13000 || got[1].ID != half || got[1].AmountPaise != 7500 {
		t.Fatalf("entries after edit and reorder %+v", got)
	}
	// A label change keeps the ID too.
	rec = e.send(owner, http.MethodPut, path, putPrices("listed", 2,
		map[string]any{"id": full, "label_custom": "Large plate", "amount_paise": 13000},
		map[string]any{"id": half, "label_code": "half", "amount_paise": 7500}))
	expect(t, "relabel", rec, http.StatusOK, "")
	if got := e.entries(item); got[0].ID != full || got[0].Custom == nil || *got[0].Custom != "Large plate" || got[0].Code != nil {
		t.Errorf("entries after relabel %+v", got)
	}
	// A removed entry is deleted; a new one gets a new ID.
	rec = e.send(owner, http.MethodPut, path, putPrices("listed", 3,
		map[string]any{"id": full, "label_custom": "Large plate", "amount_paise": 13000},
		map[string]any{"label_code": "double", "amount_paise": 20000}))
	expect(t, "remove and add", rec, http.StatusOK, "")
	got = e.entries(item)
	if len(got) != 2 || got[0].ID != full || got[1].ID == half || got[1].ID == full || *got[1].Code != "double" {
		t.Errorf("entries after remove and add %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM menu_item_price_entries WHERE id = $1`, half); n != 0 {
		t.Error("the removed entry is still stored")
	}
	// Two entries need labels, one entry does not; the same ID twice is refused.
	rec = e.send(owner, http.MethodPut, path, putPrices("listed", 4,
		map[string]any{"id": full, "amount_paise": 13000}, map[string]any{"id": got[1].ID, "label_code": "double", "amount_paise": 20000}))
	expect(t, "unlabelled entry among two", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["prices[0].label"] != "label_required" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	rec = e.send(owner, http.MethodPut, path, putPrices("listed", 4,
		map[string]any{"id": full, "label_custom": "A", "amount_paise": 100}, map[string]any{"id": full, "label_custom": "B", "amount_paise": 200}))
	expect(t, "the same ID twice", rec, http.StatusUnprocessableEntity, "validation")
}

func TestForeignPriceEntryIDRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	mine := e.seedItem(restA, cat, 1, 12000)
	sibling := e.seedItem(restA, cat, 2, 9000)
	menuB := e.seedMenu(restB)
	foreign := e.seedItem(restB, e.seedCategory(restB, menuB, "Foreign", 1), 1, 5000)
	owner := e.restaurantUser(restA, "owner")
	admin := e.internalUser("menuly_admin")

	for name, id := range map[string]uuid.UUID{"another item's entry": e.entries(sibling)[0].ID, "another restaurant's entry": e.entries(foreign)[0].ID,
		"an unknown ID": uuid.New()} {
		for who, tc := range map[string]struct {
			c     *client
			group string
		}{"Owner": {owner, "app"}, "Menuly Admin": {admin, "admin"}} {
			rec := e.send(tc.c, http.MethodPut, pricesPath(tc.group, restA, mine, "/prices"),
				putPrices("listed", 1, map[string]any{"id": id, "amount_paise": 100}))
			expect(t, who+" with "+name, rec, http.StatusUnprocessableEntity, "validation")
			if fieldErrors(t, rec)["prices[0].id"] != "entry_unknown" {
				t.Errorf("%s with %s: errors %v", who, name, fieldErrors(t, rec))
			}
		}
	}
	if got := e.entries(sibling); got[0].AmountPaise != 9000 || e.entries(foreign)[0].AmountPaise != 5000 || e.entries(mine)[0].AmountPaise != 12000 ||
		e.itemVersion(mine) != 1 {
		t.Error("a refused request changed a price or a version")
	}
	// A foreign item in the path is not found.
	expect(t, "foreign item", e.send(owner, http.MethodPut, pricesPath("app", restA, foreign, "/prices"),
		putPrices("listed", 1, map[string]any{"amount_paise": 100})), http.StatusNotFound, "")
}

func TestSwitchToPriceOnRequestRemovesEntries(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItemWith(restA, cat, 1, seedEntry{"half", 7000}, seedEntry{"full", 12000})
	owner := e.restaurantUser(restA, "owner")
	path := pricesPath("app", restA, item, "/prices")

	expect(t, "on request with entries", e.send(owner, http.MethodPut, path, putPrices("on_request", 1,
		map[string]any{"amount_paise": 100})), http.StatusUnprocessableEntity, "validation")
	expect(t, "listed without entries", e.send(owner, http.MethodPut, path, putPrices("listed", 1)), http.StatusUnprocessableEntity, "validation")
	if len(e.entries(item)) != 2 {
		t.Fatal("a refused request changed the entries")
	}
	rec := e.send(owner, http.MethodPut, path, putPrices("on_request", 1))
	expect(t, "on request", rec, http.StatusOK, "")
	body := decode(t, rec)
	if body["price_mode"] != "on_request" || len(body["prices"].([]any)) != 0 || len(e.entries(item)) != 0 {
		t.Errorf("on request answered %s, entries %v", rec.Body.String(), e.entries(item))
	}
	evs := e.events("item.prices_updated", restA)
	if len(evs) != 1 || evs[0]["price_mode_before"] != "listed" || evs[0]["price_mode_after"] != "on_request" ||
		len(evs[0]["before"].([]any)) != 2 || len(evs[0]["after"].([]any)) != 0 {
		t.Errorf("item.prices_updated %v", evs)
	}
	rec = e.send(owner, http.MethodPut, path, putPrices("listed", 2, map[string]any{"amount_paise": 9900}))
	expect(t, "back to listed", rec, http.StatusOK, "")
	if got := e.entries(item); len(got) != 1 || got[0].AmountPaise != 9900 {
		t.Errorf("entries %+v", got)
	}
}

func TestStalePriceUpdateConflicts(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItem(restA, cat, 1, 12000)
	entry := e.entries(item)[0].ID
	staff, manager := e.restaurantUser(restA, "staff"), e.restaurantUser(restA, "manager")
	path := pricesPath("app", restA, item, "/prices")

	expect(t, "Staff", e.send(staff, http.MethodPut, path, putPrices("listed", 1, map[string]any{"id": entry, "amount_paise": 12500})), http.StatusOK, "")
	expect(t, "Manager with the old version", e.send(manager, http.MethodPut, path,
		putPrices("listed", 1, map[string]any{"id": entry, "amount_paise": 13500})), http.StatusConflict, "version_conflict")
	if got := e.entries(item)[0].AmountPaise; got != 12500 {
		t.Errorf("amount %d, want the first editor's", got)
	}
	if !strings.Contains(e.logs.String(), "edit.conflict_detected") {
		t.Error("no edit.conflict_detected log line")
	}
	expect(t, "stale availability", e.send(manager, http.MethodPatch, pricesPath("app", restA, item, "/availability"),
		map[string]any{"availability": "unavailable", "version": 1}), http.StatusConflict, "version_conflict")
	expect(t, "no version", e.send(manager, http.MethodPut, path, map[string]any{"price_mode": "listed", "prices": []any{}}), http.StatusBadRequest, "invalid_request")
	if e.itemVersion(item) != 2 {
		t.Errorf("version %d", e.itemVersion(item))
	}
}

func TestPricesEventBeforeAfter(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItemWith(restA, cat, 1, seedEntry{"half", 7000}, seedEntry{"full", 12000})
	e.exec(`UPDATE menu_item_price_entries SET label_code = NULL, label_custom = 'Family pack' WHERE item_id = $1 AND amount_paise = 12000`, item)
	owner := e.restaurantUser(restA, "owner")
	cur := e.entries(item)

	rec := e.send(owner, http.MethodPut, pricesPath("app", restA, item, "/prices"), putPrices("listed", 1,
		map[string]any{"id": cur[1].ID, "label_custom": "Family pack", "amount_paise": 12500}))
	expect(t, "update", rec, http.StatusOK, "")
	evs := e.events("item.prices_updated", restA)
	if len(evs) != 1 {
		t.Fatalf("events %v", evs)
	}
	ev := evs[0]
	before, after := ev["before"].([]any), ev["after"].([]any)
	if len(before) != 2 || before[0].(map[string]any)["label"] != "half" || before[0].(map[string]any)["amount_paise"] != float64(7000) ||
		before[1].(map[string]any)["label"] != "Family pack" || len(after) != 1 || after[0].(map[string]any)["label"] != "Family pack" ||
		after[0].(map[string]any)["amount_paise"] != float64(12500) || ev["price_mode_before"] != "listed" || ev["price_mode_after"] != "listed" ||
		ev["in_published_baseline"] != false {
		t.Errorf("item.prices_updated %v", ev)
	}
	// The same prices again change nothing.
	v := e.itemVersion(item)
	rec = e.send(owner, http.MethodPut, pricesPath("app", restA, item, "/prices"), putPrices("listed", v,
		map[string]any{"id": cur[1].ID, "label_custom": "Family pack", "amount_paise": 12500}))
	expect(t, "same prices", rec, http.StatusOK, "")
	if e.itemVersion(item) != v || len(e.events("item.prices_updated", restA)) != 1 {
		t.Error("a save without a change bumped the version or recorded an event")
	}
}

func TestUnavailableDisplayRule(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItem(restA, cat, 1, 12000)
	staff := e.restaurantUser(restA, "staff")
	path := pricesPath("app", restA, item, "/unavailable-display")
	rule := func() *string {
		var r *string
		if err := e.d.Admin.QueryRow(t.Context(), `SELECT unavailable_display FROM menu_items WHERE id = $1`, item).Scan(&r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	rec := e.send(staff, http.MethodPut, path, map[string]any{"unavailable_display": "hide", "version": 1})
	expect(t, "hide", rec, http.StatusOK, "")
	if r := rule(); r == nil || *r != "hide" || decode(t, rec)["version"] != float64(2) {
		t.Errorf("rule %v, answer %s", r, rec.Body.String())
	}
	evs := e.events("item.availability_updated", restA)
	if len(evs) != 1 || evs[0]["from"] != "available" || evs[0]["to"] != "available" || evs[0]["unavailable_display"] != "hide" ||
		evs[0]["in_published_baseline"] != false {
		t.Errorf("item.availability_updated %v", evs)
	}
	expect(t, "same rule", e.send(staff, http.MethodPut, path, map[string]any{"unavailable_display": "hide", "version": 2}), http.StatusOK, "")
	if len(e.events("item.availability_updated", restA)) != 1 || e.itemVersion(item) != 2 {
		t.Error("a no-op rule recorded an event or a version")
	}
	expect(t, "back to the restaurant default", e.send(staff, http.MethodPut, path, map[string]any{"unavailable_display": nil, "version": 2}), http.StatusOK, "")
	if rule() != nil {
		t.Error("the rule is not back to the default")
	}
	evs = e.events("item.availability_updated", restA)
	if len(evs) != 2 || evs[1]["unavailable_display"] != nil {
		t.Errorf("item.availability_updated %v", evs)
	}
	expect(t, "unknown rule", e.send(staff, http.MethodPut, path, map[string]any{"unavailable_display": "gone", "version": 3}),
		http.StatusUnprocessableEntity, "validation")
	expect(t, "no rule key", e.send(staff, http.MethodPut, path, map[string]any{"version": 3}), http.StatusBadRequest, "invalid_request")
	// Support changes prices and availability on a restaurant's request, not the display rule (doc 04 §6.1).
	expect(t, "Support through admin", e.send(e.internalUser("support"), http.MethodPut, pricesPath("admin", restA, item, "/unavailable-display"),
		map[string]any{"unavailable_display": "show_as_unavailable", "version": 3}), http.StatusForbidden, "")
	expect(t, "Menuly Admin through admin", e.send(e.internalUser("menuly_admin"), http.MethodPut, pricesPath("admin", restA, item, "/unavailable-display"),
		map[string]any{"unavailable_display": "show_as_unavailable", "version": 3}), http.StatusOK, "")
}

func TestItemVisibilityNotForStaff(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	item := e.seedItem(restA, cat, 1, 12000)

	body := func(v string) map[string]any { return map[string]any{"visibility": v, "version": e.itemVersion(item)} }
	expect(t, "Staff", e.send(e.restaurantUser(restA, "staff"), http.MethodPut, pricesPath("app", restA, item, "/visibility"), body("hidden")), http.StatusForbidden, "")
	expect(t, "Support", e.send(e.internalUser("support"), http.MethodPut, pricesPath("admin", restA, item, "/visibility"), body("hidden")), http.StatusForbidden, "")
	expect(t, "Owner hides", e.send(e.restaurantUser(restA, "owner"), http.MethodPut, pricesPath("app", restA, item, "/visibility"), body("hidden")), http.StatusOK, "")
	expect(t, "Menuly Admin shows", e.send(e.internalUser("menuly_admin"), http.MethodPut, pricesPath("admin", restA, item, "/visibility"), body("visible")), http.StatusOK, "")
	expect(t, "unknown value", e.send(e.restaurantUser(restA, "manager"), http.MethodPut, pricesPath("app", restA, item, "/visibility"), body("gone")),
		http.StatusUnprocessableEntity, "validation")
	evs := e.events("item.structure_updated", restA)
	if len(evs) != 2 || !slices.Equal(toStrings(evs[0]["changes"]), []string{"visibility"}) {
		t.Errorf("item.structure_updated %v", evs)
	}
}

func TestTaxDisplayAndUnavailableDefault(t *testing.T) {
	e := newEnv(t)
	e.seedMenu(restA)
	staff, owner := e.restaurantUser(restA, "staff"), e.restaurantUser(restA, "owner")
	tax, def := appPath(restA, "/menu-settings/tax-display"), appPath(restA, "/menu-settings/unavailable-default")
	read := func(field string) string {
		var v string
		if err := e.d.Admin.QueryRow(t.Context(), `SELECT `+field+` FROM restaurants WHERE id = $1`, restA).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	expect(t, "Staff tax display", e.send(staff, http.MethodPut, tax, map[string]any{"tax_display": "inclusive", "version": e.restaurantVersion(restA)}),
		http.StatusForbidden, "")
	expect(t, "Support tax display", e.send(e.internalUser("support"), http.MethodPut, adminPath(restA, "/menu-settings/tax-display"),
		map[string]any{"tax_display": "inclusive", "version": e.restaurantVersion(restA)}), http.StatusForbidden, "")
	v := e.restaurantVersion(restA)
	rec := e.send(owner, http.MethodPut, tax, map[string]any{"tax_display": "inclusive", "version": v})
	expect(t, "Owner tax display", rec, http.StatusOK, "")
	if read("tax_display") != "inclusive" || decode(t, rec)["version"] != float64(v+1) || e.restaurantVersion(restA) != v+1 {
		t.Errorf("tax display %q, version %d, answer %s", read("tax_display"), e.restaurantVersion(restA), rec.Body.String())
	}
	evs := e.events("restaurant.tax_display_changed", restA)
	if len(evs) != 1 || evs[0]["from"] != "not_specified" || evs[0]["to"] != "inclusive" {
		t.Errorf("restaurant.tax_display_changed %v", evs)
	}
	expect(t, "stale", e.send(owner, http.MethodPut, tax, map[string]any{"tax_display": "exclusive", "version": v}), http.StatusConflict, "version_conflict")
	expect(t, "unknown value", e.send(owner, http.MethodPut, tax, map[string]any{"tax_display": "gross", "version": v + 1}), http.StatusUnprocessableEntity, "validation")
	expect(t, "same value", e.send(owner, http.MethodPut, tax, map[string]any{"tax_display": "inclusive", "version": v + 1}), http.StatusOK, "")
	if e.restaurantVersion(restA) != v+1 || len(e.events("restaurant.tax_display_changed", restA)) != 1 {
		t.Error("a no-op changed the version or recorded an event")
	}
	expect(t, "Menuly Admin tax display", e.send(e.internalUser("menuly_admin"), http.MethodPut, adminPath(restA, "/menu-settings/tax-display"),
		map[string]any{"tax_display": "exclusive", "version": v + 1}), http.StatusOK, "")

	// The restaurant's unavailable default is held with tax display (founder, 2026-12-19):
	// Owner and Manager, not Staff. Staff still set the rule of each item.
	v = e.restaurantVersion(restA)
	expect(t, "Staff default", e.send(staff, http.MethodPut, def, map[string]any{"unavailable_default": "hide", "version": v}), http.StatusForbidden, "")
	if read("unavailable_default") != "show_as_unavailable" {
		t.Errorf("a refused request changed unavailable_default to %q", read("unavailable_default"))
	}
	expect(t, "Owner default", e.send(owner, http.MethodPut, def, map[string]any{"unavailable_default": "hide", "version": v}), http.StatusOK, "")
	if read("unavailable_default") != "hide" {
		t.Errorf("unavailable_default %q", read("unavailable_default"))
	}
	evs = e.events("restaurant.unavailable_default_changed", restA)
	if len(evs) != 1 || evs[0]["from"] != "show_as_unavailable" || evs[0]["to"] != "hide" {
		t.Errorf("restaurant.unavailable_default_changed %v", evs)
	}
	expect(t, "Support default", e.send(e.internalUser("support"), http.MethodPut, adminPath(restA, "/menu-settings/unavailable-default"),
		map[string]any{"unavailable_default": "show_as_unavailable", "version": v + 1}), http.StatusForbidden, "")
	expect(t, "Menuly Admin default", e.send(e.internalUser("menuly_admin"), http.MethodPut, adminPath(restA, "/menu-settings/unavailable-default"),
		map[string]any{"unavailable_default": "show_as_unavailable", "version": v + 1}), http.StatusOK, "")
	expect(t, "stale default", e.send(owner, http.MethodPut, def, map[string]any{"unavailable_default": "hide", "version": v}), http.StatusConflict, "version_conflict")
	if len(e.events("restaurant.unavailable_default_changed", restA)) != 2 {
		t.Error("expected the Owner change and the Menuly Admin change")
	}
	// The menu read shows both.
	menuRead := decode(t, e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil))
	settings := menuRead["settings"].(map[string]any)
	if settings["tax_display"] != "exclusive" || settings["unavailable_default"] != "show_as_unavailable" || settings["version"] != float64(e.restaurantVersion(restA)) {
		t.Errorf("settings %v", settings)
	}
}

func TestFastUpdateLeavesDraftUntouched(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cat := e.seedCategory(restA, menu, "Mains", 1)
	owner := e.restaurantUser(restA, "owner")
	item, _ := e.item(owner, restA, cat)
	before := e.revisions(item)
	staff := e.restaurantUser(restA, "staff")

	rec := e.send(staff, http.MethodPut, pricesPath("app", restA, item, "/prices"), putPrices("listed", 1,
		map[string]any{"id": e.entries(item)[0].ID, "label_code": "half", "amount_paise": 7777},
		map[string]any{"id": e.entries(item)[1].ID, "label_custom": "Family pack", "amount_paise": 25555}))
	expect(t, "prices", rec, http.StatusOK, "")
	expect(t, "availability", e.send(staff, http.MethodPatch, pricesPath("app", restA, item, "/availability"),
		map[string]any{"availability": "unavailable", "version": 2}), http.StatusOK, "")
	expect(t, "visibility", e.send(owner, http.MethodPut, pricesPath("app", restA, item, "/visibility"),
		map[string]any{"visibility": "hidden", "version": 3}), http.StatusOK, "")
	after := e.revisions(item)
	if len(after) != 1 || after[0].Version != before[0].Version || !slices.Equal(after[0].Hash, before[0].Hash) || !slices.Equal(after[0].Editors, before[0].Editors) {
		t.Errorf("the draft changed: before %+v, after %+v", before, after)
	}
	if n := len(e.events("revision.saved", restA)); n != 0 {
		t.Errorf("%d revision.saved events", n)
	}
}
