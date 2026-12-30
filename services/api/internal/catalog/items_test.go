package catalog_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

// dosa is the content of a new item as a request sends it.
func dosa() map[string]any {
	return map[string]any{
		"name_en": "Masala Dosa", "description_en": "Crisp rice crêpe with a potato filling.",
		"ingredients_en": []string{"rice", "urad dal", "potato"}, "dietary_class": "veg",
		"allergen_state": "contains", "allergen_codes": []string{"milk", "gluten_cereals"},
	}
}

func newItem(cid uuid.UUID, content map[string]any) map[string]any {
	return map[string]any{"category_id": cid, "price_mode": "listed", "content": content,
		"prices": []map[string]any{{"label_code": "half", "amount_paise": 7000}, {"label_custom": "Family pack", "amount_paise": 25000}}}
}

// item creates an item as c on the app route and returns its ID and draft.
func (e *env) item(rest, cid uuid.UUID) (uuid.UUID, map[string]any) {
	e.t.Helper()
	// The team prepares it during onboarding, so it has an open draft.
	rec := e.send(e.internalUser("menuly_admin"), http.MethodPost, adminPath(rest, "/items"), newItem(cid, dosa()))
	expect(e.t, "create item", rec, http.StatusCreated, "")
	body := decode(e.t, rec)
	return idOf(e.t, body), body["draft"].(map[string]any)
}

type revisionRow struct {
	ID         uuid.UUID
	No         int
	State      string
	Version    int
	BasedOn    *uuid.UUID
	Hash       []byte
	Editors    []uuid.UUID
	Provenance map[string]any
	Name       string
}

func (e *env) revisions(item uuid.UUID) []revisionRow {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT id, revision_no, state, version, based_on_revision_id, content_sha256, editors, provenance, name_en
		 FROM menu_item_revisions WHERE item_id = $1 ORDER BY revision_no`, item)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []revisionRow
	for rows.Next() {
		var r revisionRow
		if err := rows.Scan(&r.ID, &r.No, &r.State, &r.Version, &r.BasedOn, &r.Hash, &r.Editors, &r.Provenance, &r.Name); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func TestCreateItem(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")

	rec := e.send(owner, http.MethodPost, appPath(restA, "/items"), newItem(cid, dosa()))
	expect(t, "create", rec, http.StatusCreated, "")
	body := decode(t, rec)
	iid := idOf(t, body)
	prices := body["prices"].([]any)
	approved := body["approved"].(map[string]any)
	if body["draft"] != nil || body["category_id"] != cid.String() || body["price_mode"] != "listed" || body["availability"] != "available" ||
		body["visibility"] != "visible" || body["version"] != float64(1) || len(prices) != 2 ||
		prices[0].(map[string]any)["label_code"] != "half" || prices[1].(map[string]any)["label_custom"] != "Family pack" ||
		approved["revision_no"] != float64(1) || body["name"] != "Masala Dosa" {
		t.Errorf("created %v", body)
	}
	dc := approved["content"].(map[string]any)
	if dc["name_en"] != "Masala Dosa" || !slices.Equal(toStrings(dc["allergen_codes"]), []string{"gluten_cereals", "milk"}) ||
		dc["allergen_state"] != "contains" || dc["dietary_class"] != "veg" || dc["portion_en"] != nil {
		t.Errorf("approved content %v", dc)
	}

	revs := e.revisions(iid)
	want := content.Hash(content.ItemContent{NameEN: "Masala Dosa", DescriptionEN: "Crisp rice crêpe with a potato filling.",
		IngredientsEN: []string{"rice", "urad dal", "potato"}, DietaryClass: "veg", AllergenState: "contains",
		AllergenCodes: []string{"gluten_cereals", "milk"}})
	if len(revs) != 1 || revs[0].No != 1 || revs[0].State != "approved" || revs[0].Version != 1 || revs[0].BasedOn != nil ||
		!slices.Equal(revs[0].Hash, want[:]) {
		t.Fatalf("revisions %+v", revs)
	}
	for _, field := range []string{"name_en", "description_en", "ingredients_en", "dietary_class", "allergen_state", "allergen_codes"} {
		if revs[0].Provenance[field] != "restaurant_provided" {
			t.Errorf("provenance of %s is %v", field, revs[0].Provenance[field])
		}
	}
	if _, ok := revs[0].Provenance["portion_en"]; ok {
		t.Errorf("provenance names an absent field: %v", revs[0].Provenance)
	}
	if n := e.count(`SELECT count(*) FROM menu_item_price_entries WHERE item_id = $1`, iid); n != 2 {
		t.Errorf("%d price entries", n)
	}

	evs := e.events("item.created", restA)
	if len(evs) != 1 || evs[0]["category_id"] != cid.String() || evs[0]["price_mode"] != "listed" || evs[0]["created_via"] != "manual" {
		t.Errorf("item.created %v", evs)
	}
	evs = e.events("revision.created", restA)
	if len(evs) != 1 || evs[0]["revision_no"] != float64(1) || evs[0]["based_on_revision_id"] != nil ||
		!slices.Equal(toStrings(evs[0]["fields_present"]), []string{"name_en", "description_en", "ingredients_en", "dietary_class", "allergen_state", "allergen_codes"}) {
		t.Errorf("revision.created %v", evs)
	}
	evs = e.events("revision.allergen_state_set", restA)
	if len(evs) != 1 || evs[0]["state"] != "contains" || evs[0]["codes_count"] != float64(2) {
		t.Errorf("revision.allergen_state_set %v", evs)
	}
	if n := len(e.events("item.prices_updated", restA)); n != 0 {
		t.Errorf("%d item.prices_updated events at creation", n)
	}

	// An item the Menuly team enters records team provenance.
	admin := e.internalUser("menuly_admin")
	rec = e.send(admin, http.MethodPost, adminPath(restA, "/items"), newItem(cid, map[string]any{"name_en": "Idli"}))
	expect(t, "admin create", rec, http.StatusCreated, "")
	second := idOf(t, decode(t, rec))
	revs = e.revisions(second)
	if len(revs) != 1 || revs[0].Provenance["name_en"] != "team_entered" || revs[0].Provenance["allergen_state"] != "team_entered" {
		t.Errorf("admin revision %+v", revs)
	}
	var order int
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT sort_order FROM menu_items WHERE id = $1`, second).Scan(&order); err != nil || order != 2 {
		t.Errorf("second item position %d (%v), want 2", order, err)
	}

	// A request that breaks the rules writes nothing and names every field.
	bad := newItem(cid, map[string]any{"name_en": "  ", "allergen_state": "contains"})
	bad["prices"] = []map[string]any{}
	rec = e.send(owner, http.MethodPost, appPath(restA, "/items"), bad)
	expect(t, "invalid", rec, http.StatusUnprocessableEntity, "validation")
	errs := fieldErrors(t, rec)
	if errs["prices"] != "entries_count" || errs["name_en"] != "name_required" || errs["allergen_codes"] == "" {
		t.Errorf("errors %v", errs)
	}
	menuB := e.seedMenu(restB)
	foreign := e.seedCategory(restB, menuB, "Foreign", 1)
	rec = e.send(owner, http.MethodPost, appPath(restA, "/items"), newItem(foreign, dosa()))
	expect(t, "foreign category", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["category_id"] != "category_unknown" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	if n := e.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restA); n != 2 {
		t.Errorf("%d items, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restB); n != 0 {
		t.Errorf("%d items of B", n)
	}
}

func TestCreateItemNeedsBothCapabilities(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	for name, caps := range map[string][]string{
		"item create only": {"dashboard.view", "catalog.item.create"},
		"draft edit only":  {"dashboard.view", "content.draft.edit"},
		"neither":          {"dashboard.view", "catalog.structure.manage"},
		"no approve":       {"dashboard.view", "catalog.item.create", "content.draft.edit"},
	} {
		c := e.restaurantUserWith(restA, caps...)
		expect(t, name, e.send(c, http.MethodPost, appPath(restA, "/items"), newItem(cid, dosa())), http.StatusForbidden, "forbidden_capability")
	}
	if n := e.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restA); n != 0 {
		t.Errorf("%d items written", n)
	}
	both := e.restaurantUserWith(restA, "dashboard.view", "catalog.item.create", "content.draft.edit", "content.approve")
	expect(t, "both", e.send(both, http.MethodPost, appPath(restA, "/items"), newItem(cid, dosa())), http.StatusCreated, "")
}

func saveBody(draft map[string]any, content map[string]any) map[string]any {
	b := map[string]any{"content": content}
	if draft != nil {
		b["draft_id"] = draft["revision_id"]
		b["version"] = draft["version"]
	}
	return b
}

func TestSaveDraftInPlaceAndNew(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	team := e.internalUser("menuly_admin")
	iid, draft := e.item(restA, cid)
	path := adminPath(restA, "/items/"+iid.String()+"/revisions")

	changed := dosa()
	changed["description_en"] = "Crisp rice crêpe."
	changed["ingredients_en"] = []string{"rice", "urad dal"}
	changed["allergen_codes"] = []string{"milk"}
	rec := e.send(team, http.MethodPost, path, saveBody(draft, changed))
	expect(t, "save in place", rec, http.StatusOK, "")
	saved := decode(t, rec)
	if saved["revision_id"] != draft["revision_id"] || saved["version"] != float64(2) || saved["revision_no"] != float64(1) {
		t.Errorf("saved %v", saved)
	}
	evs := e.events("revision.saved", restA)
	if len(evs) != 1 || evs[0]["save_seq"] != float64(2) ||
		!slices.Equal(toStrings(evs[0]["fields_changed"]), []string{"description_en", "ingredients_en", "allergen_codes"}) {
		t.Errorf("revision.saved %v", evs)
	}
	evs = e.events("revision.allergen_state_set", restA)
	if len(evs) != 2 || evs[1]["codes_count"] != float64(1) {
		t.Errorf("revision.allergen_state_set %v", evs)
	}
	revs := e.revisions(iid)
	want := content.Hash(content.ItemContent{NameEN: "Masala Dosa", DescriptionEN: "Crisp rice crêpe.", IngredientsEN: []string{"rice", "urad dal"},
		DietaryClass: "veg", AllergenState: "contains", AllergenCodes: []string{"milk"}})
	if len(revs) != 1 || !slices.Equal(revs[0].Hash, want[:]) || revs[0].Version != 2 {
		t.Errorf("revisions after save %+v", revs)
	}

	// The same content again changes nothing: no new version, no event.
	rec = e.send(team, http.MethodPost, path, saveBody(saved, changed))
	expect(t, "same content", rec, http.StatusOK, "")
	if decode(t, rec)["version"] != float64(2) || len(e.events("revision.saved", restA)) != 1 {
		t.Errorf("a save without a change answered %s", rec.Body.String())
	}

	// With no open draft a save makes a new revision.
	e.exec(`UPDATE menu_item_revisions SET state = 'discarded' WHERE item_id = $1`, iid)
	changed["name_en"] = "Plain Dosa"
	rec = e.send(team, http.MethodPost, path, saveBody(nil, changed))
	expect(t, "new revision", rec, http.StatusOK, "")
	fresh := decode(t, rec)
	if fresh["revision_no"] != float64(2) || fresh["version"] != float64(1) || fresh["revision_id"] == draft["revision_id"] {
		t.Errorf("new revision %v", fresh)
	}
	revs = e.revisions(iid)
	if len(revs) != 2 || revs[1].BasedOn != nil || revs[1].State != "draft" || revs[1].Name != "Plain Dosa" {
		t.Errorf("revisions %+v", revs)
	}
	evs = e.events("revision.created", restA)
	if len(evs) != 2 || evs[1]["revision_no"] != float64(2) {
		t.Errorf("revision.created %v", evs)
	}
	// A save that breaks a rule names the field and writes nothing.
	changed["name_en"] = ""
	rec = e.send(team, http.MethodPost, path, saveBody(fresh, changed))
	expect(t, "invalid", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["name_en"] != "name_required" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	if got := e.revisions(iid)[1]; got.Version != 1 || got.Name != "Plain Dosa" {
		t.Errorf("a refused save changed the draft: %+v", got)
	}
	if !strings.Contains(e.logs.String(), "edit.validation_failed") {
		t.Error("no edit.validation_failed log line")
	}
}

func TestStaleDraftSaveConflicts(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	team := e.internalUser("menuly_admin")
	iid, draft := e.item(restA, cid)
	other, otherDraft := e.item(restA, cid)
	path := adminPath(restA, "/items/"+iid.String()+"/revisions")

	first := dosa()
	first["portion_en"] = "2 pieces"
	expect(t, "first editor", e.send(team, http.MethodPost, path, saveBody(draft, first)), http.StatusOK, "")

	second := dosa()
	second["portion_en"] = "3 pieces"
	expect(t, "stale version", e.send(team, http.MethodPost, path, saveBody(draft, second)), http.StatusConflict, "version_conflict")
	wrong := map[string]any{"revision_id": otherDraft["revision_id"], "version": 2}
	expect(t, "another item's draft", e.send(team, http.MethodPost, path, saveBody(wrong, second)), http.StatusConflict, "version_conflict")
	expect(t, "no draft ID while a draft is open", e.send(team, http.MethodPost, path, saveBody(nil, second)), http.StatusConflict, "version_conflict")
	if got := e.revisions(iid)[0]; got.Version != 2 || len(e.revisions(iid)) != 1 {
		t.Errorf("draft after refused saves %+v", got)
	}
	if got := e.revisions(other)[0]; got.Version != 1 {
		t.Errorf("the other item's draft changed: %+v", got)
	}
	if !strings.Contains(e.logs.String(), "edit.conflict_detected") {
		t.Error("no edit.conflict_detected log line")
	}
	// A draft ID with no open draft is stale too.
	e.exec(`UPDATE menu_item_revisions SET state = 'discarded' WHERE item_id = $1`, iid)
	expect(t, "draft ID without an open draft", e.send(team, http.MethodPost, path, saveBody(draft, second)), http.StatusConflict, "version_conflict")
}

func TestDraftRecordsEveryEditor(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	admin := e.internalUser("menuly_admin")
	second := e.internalUser("menuly_admin")
	iid, draft := e.teamItem(second, cid, dosa())
	path := func(group string) string {
		if group == "admin" {
			return adminPath(restA, "/items/"+iid.String()+"/revisions")
		}
		return appPath(restA, "/items/"+iid.String()+"/revisions")
	}

	c := dosa()
	c["description_en"] = "Team wording."
	rec := e.send(admin, http.MethodPost, path("admin"), saveBody(draft, c))
	expect(t, "admin save", rec, http.StatusOK, "")
	c["portion_en"] = "2 pieces"
	rec = e.send(owner, http.MethodPost, path("app"), saveBody(decode(t, rec), c))
	expect(t, "owner save", rec, http.StatusOK, "")

	revs := e.revisions(iid)
	if len(revs) != 1 || !slices.Equal(revs[0].Editors, []uuid.UUID{second.user, admin.user, owner.user}) {
		t.Fatalf("editors %+v, want each of the three once, in order", revs)
	}
	prov := revs[0].Provenance
	if prov["name_en"] != "team_entered" || prov["description_en"] != "team_entered" || prov["portion_en"] != "restaurant_provided" {
		t.Errorf("provenance %v", prov)
	}
}

func TestConcurrentFirstDraftSaves(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	team := e.internalUser("menuly_admin")
	iid, _ := e.item(restA, cid)
	e.exec(`UPDATE menu_item_revisions SET state = 'discarded' WHERE item_id = $1`, iid)

	var wg sync.WaitGroup
	statuses := make([]int, 5)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := dosa()
			c["portion_en"] = fmt.Sprintf("%d pieces", i+1)
			statuses[i] = e.send(team, http.MethodPost, adminPath(restA, "/items/"+iid.String()+"/revisions"), map[string]any{"approved_id": nil, "content": c}).Code
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 4 {
		t.Errorf("statuses %v, want one 200 and four 409", statuses)
	}
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND state = 'draft'`, iid); n != 1 {
		t.Errorf("%d open drafts", n)
	}
}

func TestMoveToForeignCategoryRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	from := e.seedCategory(restA, menu, "Breakfast", 1)
	to := e.seedCategory(restA, menu, "Mains", 2)
	menuB := e.seedMenu(restB)
	foreign := e.seedCategory(restB, menuB, "Foreign", 1)
	foreignItem := e.seedItem(restB, foreign, 1, 5000)
	owner := e.restaurantUser(restA, "owner")
	admin := e.internalUser("menuly_admin")
	iid, _ := e.item(restA, from)
	e.item(restA, to)

	for name, tc := range map[string]struct {
		c    *client
		path string
	}{
		"Owner": {owner, appPath(restA, "/items/"+iid.String())}, "Menuly Admin": {admin, adminPath(restA, "/items/"+iid.String())},
	} {
		rec := e.send(tc.c, http.MethodPatch, tc.path, map[string]any{"category_id": foreign, "version": 1})
		expect(t, name+" to a foreign category", rec, http.StatusUnprocessableEntity, "validation")
		if fieldErrors(t, rec)["category_id"] != "category_unknown" {
			t.Errorf("%s errors %v", name, fieldErrors(t, rec))
		}
	}
	rec := e.send(owner, http.MethodPatch, appPath(restA, "/items/"+foreignItem.String()), map[string]any{"category_id": to, "version": 1})
	expect(t, "a foreign item", rec, http.StatusNotFound, "")
	var cat uuid.UUID
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT category_id FROM menu_items WHERE id = $1`, iid).Scan(&cat); err != nil || cat != from {
		t.Fatalf("item moved to %v (%v)", cat, err)
	}

	rec = e.send(owner, http.MethodPatch, appPath(restA, "/items/"+iid.String()), map[string]any{"category_id": to, "version": 1})
	expect(t, "move", rec, http.StatusOK, "")
	if decode(t, rec)["version"] != float64(2) {
		t.Errorf("move answered %s", rec.Body.String())
	}
	var order int
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT sort_order FROM menu_items WHERE id = $1`, iid).Scan(&order); err != nil || order != 2 {
		t.Errorf("position after move %d (%v), want the end of the category", order, err)
	}
	evs := e.events("item.structure_updated", restA)
	if len(evs) != 1 || !slices.Equal(toStrings(evs[0]["changes"]), []string{"category"}) {
		t.Errorf("item.structure_updated %v", evs)
	}
	expect(t, "stale version", e.send(owner, http.MethodPatch, appPath(restA, "/items/"+iid.String()),
		map[string]any{"category_id": from, "version": 1}), http.StatusConflict, "version_conflict")
	// The same category again changes nothing.
	rec = e.send(owner, http.MethodPatch, appPath(restA, "/items/"+iid.String()), map[string]any{"category_id": to, "version": 2})
	expect(t, "same category", rec, http.StatusOK, "")
	if decode(t, rec)["version"] != float64(2) || len(e.events("item.structure_updated", restA)) != 1 {
		t.Errorf("a move to the same category answered %s", rec.Body.String())
	}
}

func TestReorderItemsNeedsExactSet(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	other := e.seedCategory(restA, menu, "Mains", 2)
	menuB := e.seedMenu(restB)
	foreignCategory := e.seedCategory(restB, menuB, "Foreign", 1)
	foreign := e.seedItem(restB, foreignCategory, 1, 5000)
	owner := e.restaurantUser(restA, "owner")
	a, _ := e.item(restA, cid)
	b, _ := e.item(restA, cid)
	c, _ := e.item(restA, cid)
	elsewhere, _ := e.item(restA, other)
	path := appPath(restA, "/categories/"+cid.String()+"/items/order")

	for name, ids := range map[string][]uuid.UUID{
		"missing": {a, b}, "extra": {a, b, c, uuid.New()}, "another restaurant's item": {a, b, foreign},
		"another category's item": {a, b, elsewhere}, "duplicate": {a, a, b},
	} {
		expect(t, name, e.send(owner, http.MethodPut, path, map[string]any{"ids": ids}), http.StatusConflict, "order_stale")
	}
	expect(t, "reorder", e.send(owner, http.MethodPut, path, map[string]any{"ids": []uuid.UUID{c, a, b}}), http.StatusNoContent, "")
	menuRead := decode(t, e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil))
	items := menuRead["categories"].([]any)[0].(map[string]any)["items"].([]any)
	var got []string
	for _, it := range items {
		got = append(got, it.(map[string]any)["id"].(string))
	}
	if !slices.Equal(got, []string{c.String(), a.String(), b.String()}) {
		t.Errorf("order %v", got)
	}
	evs := e.events("item.structure_updated", restA)
	if len(evs) != 3 || !slices.Equal(toStrings(evs[0]["changes"]), []string{"order"}) {
		t.Errorf("item.structure_updated %v", evs)
	}
	expect(t, "same order", e.send(owner, http.MethodPut, path, map[string]any{"ids": []uuid.UUID{c, a, b}}), http.StatusNoContent, "")
	if n := len(e.events("item.structure_updated", restA)); n != 3 {
		t.Errorf("%d events after a reorder that moved nothing", n)
	}
	expect(t, "another restaurant's category", e.send(owner, http.MethodPut, appPath(restA, "/categories/"+foreignCategory.String()+"/items/order"),
		map[string]any{"ids": []uuid.UUID{foreign}}), http.StatusNotFound, "")
	expect(t, "an unknown category", e.send(owner, http.MethodPut, appPath(restA, "/categories/"+uuid.NewString()+"/items/order"),
		map[string]any{"ids": []uuid.UUID{a}}), http.StatusNotFound, "")
}

// A category or item ID of restaurant B in a path under restaurant A is an
// unknown row (404) on every route, for a restaurant user and for the Menuly
// team, and B's rows stay as they were.
func TestForeignIDsInPathAreNotFound(t *testing.T) {
	e := newEnv(t)
	menuA := e.seedMenu(restA)
	catA := e.seedCategory(restA, menuA, "Breakfast", 1)
	menuB := e.seedMenu(restB)
	catB := e.seedCategory(restB, menuB, "Foreign", 1)
	itemB := e.seedItem(restB, catB, 1, 5000)
	owner := e.restaurantUser(restA, "owner")
	admin := e.internalUser("menuly_admin")
	cat, item := "/categories/"+catB.String(), "/items/"+itemB.String()

	routes := []struct {
		method, tail string
		body         any
	}{
		{http.MethodPatch, cat, map[string]any{"name": "Renamed", "version": 1}},
		{http.MethodPut, cat + "/visibility", map[string]any{"visibility": "hidden", "version": 1}},
		{http.MethodPost, cat + "/archive", map[string]any{"version": 1}},
		{http.MethodPut, cat + "/items/order", map[string]any{"ids": []uuid.UUID{itemB}}},
		{http.MethodPatch, item, map[string]any{"category_id": catA, "version": 1}},
		{http.MethodPost, item + "/archive", map[string]any{"version": 1}},
		{http.MethodPost, item + "/revisions", saveBody(nil, dosa())},
		{http.MethodPut, item + "/prices", map[string]any{"price_mode": "listed", "prices": []map[string]any{{"amount_paise": 9900}}, "version": 1}},
		{http.MethodPatch, item + "/availability", map[string]any{"availability": "unavailable", "version": 1}},
		{http.MethodPut, item + "/unavailable-display", map[string]any{"unavailable_display": "hide", "version": 1}},
		{http.MethodPut, item + "/visibility", map[string]any{"visibility": "hidden", "version": 1}},
	}
	for _, who := range []struct {
		name string
		c    *client
		path func(uuid.UUID, string) string
	}{{"owner", owner, appPath}, {"menuly_admin", admin, adminPath}} {
		for _, r := range routes {
			expect(t, who.name+" "+r.method+" "+r.tail, e.send(who.c, r.method, who.path(restA, r.tail), r.body), http.StatusNotFound, "")
		}
		// A body that names B's category is a field error, not a write.
		rec := e.send(who.c, http.MethodPost, who.path(restA, "/items"), map[string]any{"category_id": catB, "price_mode": "listed",
			"prices": []map[string]any{{"amount_paise": 9900}}, "content": dosa()})
		if rec.Code != http.StatusUnprocessableEntity || fieldErrors(t, rec)["category_id"] != "category_unknown" {
			t.Errorf("%s: create in B's category: %d %s", who.name, rec.Code, rec.Body)
		}
	}

	if n := e.count(`SELECT count(*) FROM menu_categories WHERE id = $1 AND name_en = 'Foreign' AND visibility = 'visible' AND version = 1
		AND archived_at IS NULL`, catB); n != 1 {
		t.Error("restaurant B's category changed")
	}
	if n := e.count(`SELECT count(*) FROM menu_items WHERE id = $1 AND category_id = $2 AND availability = 'available'
		AND unavailable_display IS NULL AND visibility = 'visible' AND version = 1 AND archived_at IS NULL`, itemB, catB); n != 1 {
		t.Error("restaurant B's item changed")
	}
	if n := e.count(`SELECT count(*) FROM menu_item_price_entries WHERE item_id = $1 AND amount_paise = 5000`, itemB); n != 1 {
		t.Error("restaurant B's prices changed")
	}
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1`, itemB); n != 0 {
		t.Error("a draft was saved on restaurant B's item")
	}
	if n := e.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restA); n != 0 {
		t.Error("an item was created in restaurant A")
	}
	// Positive control: the same bodies on A's own rows are accepted.
	itemA := e.seedItem(restA, catA, 1, 5000)
	for _, r := range routes[len(routes)-3:] {
		tail := strings.Replace(r.tail, itemB.String(), itemA.String(), 1)
		if rec := e.send(owner, r.method, appPath(restA, tail), r.body); rec.Code != http.StatusOK {
			t.Errorf("own item %s %s: %d %s", r.method, tail, rec.Code, rec.Body)
		}
		e.exec(`UPDATE menu_items SET version = 1 WHERE id = $1`, itemA)
	}
}

// Stored positions have gaps after an archive (and the seed starts at 0): a
// reorder gives the requested order whatever the stored values were.
func TestReorderWithGappedPositions(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	ca := e.seedCategory(restA, menu, "A", 0)
	cb := e.seedCategory(restA, menu, "B", 5)
	cc := e.seedCategory(restA, menu, "C", 6)
	ia := e.seedItem(restA, ca, 1, 1000)
	ib := e.seedItem(restA, ca, 5, 2000)
	ic := e.seedItem(restA, ca, 6, 3000)
	owner := e.restaurantUser(restA, "owner")

	expect(t, "categories", e.send(owner, http.MethodPut, appPath(restA, "/categories/order"),
		map[string]any{"ids": []uuid.UUID{cc, cb, ca}}), http.StatusNoContent, "")
	expect(t, "items", e.send(owner, http.MethodPut, appPath(restA, "/categories/"+ca.String()+"/items/order"),
		map[string]any{"ids": []uuid.UUID{ic, ib, ia}}), http.StatusNoContent, "")

	menuRead := decode(t, e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil))
	if got := categoryNames(t, menuRead); !slices.Equal(got, []string{"C", "B", "A"}) {
		t.Errorf("category order %v, want [C B A]", got)
	}
	var got []string
	for _, c := range menuRead["categories"].([]any) {
		for _, it := range c.(map[string]any)["items"].([]any) {
			got = append(got, it.(map[string]any)["id"].(string))
		}
	}
	if !slices.Equal(got, []string{ic.String(), ib.String(), ia.String()}) {
		t.Errorf("item order %v, want [C B A]", got)
	}
}

func TestArchivedItemLeavesMenuRead(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	iid, _ := e.item(restA, cid)
	path := appPath(restA, "/items/"+iid.String()+"/archive")

	expect(t, "stale", e.send(owner, http.MethodPost, path, map[string]any{"version": 4}), http.StatusConflict, "version_conflict")
	expect(t, "archive", e.send(owner, http.MethodPost, path, map[string]any{"version": 1}), http.StatusNoContent, "")
	expect(t, "archive again", e.send(owner, http.MethodPost, path, map[string]any{"version": 2}), http.StatusNotFound, "")
	expect(t, "save a draft of an archived item", e.send(owner, http.MethodPost, appPath(restA, "/items/"+iid.String()+"/revisions"),
		saveBody(nil, dosa())), http.StatusNotFound, "")
	menuRead := decode(t, e.send(owner, http.MethodGet, appPath(restA, "/menu"), nil))
	if items := menuRead["categories"].([]any)[0].(map[string]any)["items"].([]any); len(items) != 0 {
		t.Errorf("menu items %v", items)
	}
	if revs := e.revisions(iid); len(revs) != 1 || revs[0].State != "draft" {
		t.Errorf("the open draft did not stay: %+v", revs)
	}
	if n := len(e.events("item.archived", restA)); n != 1 {
		t.Errorf("%d item.archived events", n)
	}
	// With its items archived, the category can go.
	expect(t, "archive category", e.send(owner, http.MethodPost, appPath(restA, "/categories/"+cid.String()+"/archive"),
		map[string]any{"version": 1}), http.StatusNoContent, "")
}

func TestStaffCannotEditGovernedContent(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	other := e.seedCategory(restA, menu, "Mains", 2)
	iid, draft := e.item(restA, cid)
	staff := e.restaurantUser(restA, "staff")
	support := e.internalUser("support")

	for _, tc := range []struct {
		method, tail string
		body         any
	}{
		{http.MethodPost, "/items", newItem(cid, dosa())},
		{http.MethodPost, "/items/" + iid.String() + "/revisions", saveBody(draft, dosa())},
		{http.MethodPatch, "/items/" + iid.String(), map[string]any{"category_id": other, "version": 1}},
		{http.MethodPut, "/categories/" + cid.String() + "/items/order", map[string]any{"ids": []uuid.UUID{iid}}},
		{http.MethodPost, "/items/" + iid.String() + "/archive", map[string]any{"version": 1}},
	} {
		expect(t, "Staff "+tc.method+" "+tc.tail, e.send(staff, tc.method, appPath(restA, tc.tail), tc.body), http.StatusForbidden, "")
		expect(t, "Support "+tc.method+" "+tc.tail, e.send(support, tc.method, adminPath(restA, tc.tail), tc.body), http.StatusForbidden, "")
	}
	if n := e.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restA); n != 1 {
		t.Errorf("%d items, want 1", n)
	}
}

// queryCounter counts the statements a pool runs, by the first word and
// whether they read a menu table.
type queryCounter struct {
	mu   sync.Mutex
	data []string
}

func (q *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if strings.Contains(d.SQL, "FROM menu_") || strings.Contains(d.SQL, "FROM restaurants") || strings.Contains(d.SQL, "FROM photo_versions") {
		q.mu.Lock()
		q.data = append(q.data, d.SQL)
		q.mu.Unlock()
	}
	return ctx
}

func (q *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestMenuReadQueryCount(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	owner := e.restaurantUser(restA, "owner")
	ctx := context.Background()
	tx, err := e.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 6; i++ {
		cid := uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, $4, $5)`,
			cid, restA, menu, fmt.Sprintf("Category %d", i), i); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order)
			SELECT gen_random_uuid(), $1, $2, n FROM generate_series(1, 50) n`, restA, cid); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, amount_paise, sort_order)
		SELECT gen_random_uuid(), restaurant_id, id, 10000, 0 FROM menu_items WHERE restaurant_id = $1`, restA); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
		SELECT gen_random_uuid(), restaurant_id, id, 1, 'Item', decode(repeat('00', 32), 'hex'), $2 FROM menu_items WHERE restaurant_id = $1`,
		restA, owner.user); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	cfg := e.d.Pools.Tenant.Config()
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := &catalog.Service{Pool: pool, Live: &publishing.Service{}}
	m, err := svc.Menu(ctx, restA, catalog.Actor{UserID: owner.user}, true, true)
	if err != nil {
		t.Fatal(err)
	}
	items := 0
	for _, c := range m.Categories {
		items += len(c.Items)
		for _, it := range c.Items {
			if it.Draft == nil {
				t.Fatal("an item without its draft")
			}
		}
	}
	if items != 300 {
		t.Fatalf("%d items read, want 300", items)
	}
	if len(counter.data) != 9 {
		t.Errorf("%d queries for a 300-item menu, want 9 (settings, onboarding state, live menu state, categories, items, price entries, drafts, approved revisions, photos):\n%s",
			len(counter.data), strings.Join(counter.data, "\n"))
	}
}

// Drafts are governed content with allergen data, so the menu read carries them only
// for people who edit drafts (founder, 2026-12-19): Owner, Manager and the team members
// who hold restaurants.draft.edit. Staff and Support get the live fields and the name.
func TestMenuReadCarriesDraftsOnlyForDraftEditors(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	iid, _ := e.item(restA, cid) // the team's draft

	draftOf := func(name string, c *client, path string) any {
		t.Helper()
		rec := e.send(c, http.MethodGet, path, nil)
		expect(t, name, rec, http.StatusOK, "")
		items := decode(t, rec)["categories"].([]any)[0].(map[string]any)["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["id"] != iid.String() {
			t.Fatalf("%s: items %v", name, items)
		}
		item := items[0].(map[string]any)
		if item["price_mode"] != "listed" || len(item["prices"].([]any)) != 2 || item["availability"] != "available" {
			t.Errorf("%s: the live fields are missing: %v", name, item)
		}
		// Every role reads the item's name; the rest of a draft stays with the editors.
		if item["name"] != "Masala Dosa" {
			t.Errorf("%s: name %v, want Masala Dosa", name, item["name"])
		}
		return item["draft"]
	}
	for name, c := range map[string]*client{"Owner": owner, "Manager": e.restaurantUser(restA, "manager")} {
		if draftOf(name, c, appPath(restA, "/menu")) == nil {
			t.Errorf("%s gets no draft", name)
		}
	}
	for _, role := range []string{"menuly_admin", "platform_owner"} {
		if draftOf(role, e.internalUser(role), adminPath(restA, "/menu")) == nil {
			t.Errorf("%s gets no draft", role)
		}
	}
	if d := draftOf("Staff", e.restaurantUser(restA, "staff"), appPath(restA, "/menu")); d != nil {
		t.Errorf("Staff read a draft: %v", d)
	}
	if d := draftOf("Support", e.internalUser("support"), adminPath(restA, "/menu")); d != nil {
		t.Errorf("Support read a draft: %v", d)
	}
}

// TestArchiveSetsAsideReviewTargets (review finding R1): archiving an item sets
// its pending target of a sent review request aside, and the request, with
// nothing else pending, closes; a draft request's target stays as it was.
func TestArchiveSetsAsideReviewTargets(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	iid, draft := e.item(restA, cid)
	rev := uuid.MustParse(draft["revision_id"].(string))
	e.exec(`UPDATE menu_item_revisions SET state = 'awaiting_approval', submitted_at = now() WHERE id = $1`, rev)
	sent, draftReq := uuid.New(), uuid.New()
	e.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, sent_at, target_count, pending_count)
		VALUES ($1, $2, 'Sent', 'sent_to_owner', $3, now(), 1, 1), ($4, $2, 'Draft', 'draft', $3, NULL, 1, 1)`, sent, restA, owner.user, draftReq)
	e.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		SELECT gen_random_uuid(), $1, q, 'item_revision', $2, content_sha256 FROM menu_item_revisions, unnest($3::uuid[]) AS q WHERE id = $2`,
		restA, rev, []uuid.UUID{sent, draftReq})

	expect(t, "archive", e.send(owner, http.MethodPost, appPath(restA, "/items/"+iid.String()+"/archive"), map[string]any{"version": 1}), http.StatusNoContent, "")
	var state, decision, draftDecision string
	var pending, archived int
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT q.state, q.pending_count, q.archived_count, t.decision,
		(SELECT decision FROM review_targets WHERE review_request_id = $2)
		FROM review_requests q JOIN review_targets t ON t.review_request_id = q.id WHERE q.id = $1`, sent, draftReq).
		Scan(&state, &pending, &archived, &decision, &draftDecision); err != nil {
		t.Fatal(err)
	}
	if state != "completed" || pending != 0 || archived != 1 || decision != "item_archived" || draftDecision != "pending" {
		t.Errorf("after the archive: request %s, pending %d, archived %d, target %s, draft request's target %s", state, pending, archived, decision, draftDecision)
	}
	if n := len(e.events("review_request.closed", restA)); n != 1 {
		t.Errorf("%d review_request.closed events, want 1", n)
	}
}
