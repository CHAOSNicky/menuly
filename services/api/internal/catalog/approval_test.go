package catalog_test

// Tests of the approval actions of the revisions route and of the menu read's
// approved revision (T8 Task 4). The revision routes themselves are tested in
// internal/content.

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// plainDosa has no dietary or allergen data: not a change from an item with no
// approved revision, so an own edit needs no evidence.
func plainDosa() map[string]any { return map[string]any{"name_en": "Masala Dosa"} }

// adminItem creates an item as the internal user c on the admin route.
func (e *env) adminItem(c *client, rest, cid uuid.UUID, content map[string]any) (uuid.UUID, map[string]any) {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, adminPath(rest, "/items"), newItem(cid, content))
	expect(e.t, "create item as the team", rec, http.StatusCreated, "")
	body := decode(e.t, rec)
	return idOf(e.t, body), body["draft"].(map[string]any)
}

func (e *env) approvalsOf(item uuid.UUID) []string {
	e.t.Helper()
	rows, err := e.d.Admin.Query(e.t.Context(), `SELECT a.approver_capacity || '/' || a.channel FROM approvals a
		JOIN menu_item_revisions r ON r.id = a.target_id WHERE r.item_id = $1 ORDER BY a.recorded_at`, item)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// TestMenuReadApprovedAndName (design note 11): `name` is the open revision's name,
// else the approved revision's, else null; `approved` comes with `draft` for the
// people who edit drafts and is null for everyone else.
func TestMenuReadApprovedAndName(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	both, bothDraft := e.item(restA, cid) // approved "Masala Dosa", then a draft "Masala Dosa Special"
	onlyApproved, onlyDraft := e.item(restA, cid)
	neither := e.seedItem(restA, cid, 9, 5000) // an item with no revision at all
	for it, draft := range map[uuid.UUID]map[string]any{both: bothDraft, onlyApproved: onlyDraft} {
		offer := map[string]any{"price_entry_id": e.entryIDs(it)[0], "amount_paise": 6000}
		c := dosa()
		c["offers"] = []any{offer}
		c["offer_valid_from"] = "2026-12-25T00:00:00Z"
		c["offer_valid_to"] = "2026-12-31T23:59:59Z"
		expect(t, "approve", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(it)), saveBody(draft, c)), http.StatusOK, "")
	}
	special := dosa()
	special["name_en"] = "Masala Dosa Special"
	rec := e.send(e.internalUser("menuly_admin"), http.MethodPost, adminPath(restA, revisionsPath(both)), saveBody(nil, special))
	expect(t, "a new draft on the approved item", rec, http.StatusOK, "")

	read := func(name string, c *client, path string, status int) map[uuid.UUID]map[string]any {
		t.Helper()
		rec := e.send(c, http.MethodGet, path, nil)
		expect(t, name, rec, status, "")
		out := map[uuid.UUID]map[string]any{}
		if status != http.StatusOK {
			return out
		}
		for _, cat := range decode(t, rec)["categories"].([]any) {
			for _, it := range cat.(map[string]any)["items"].([]any) {
				m := it.(map[string]any)
				out[uuid.MustParse(m["id"].(string))] = m
			}
		}
		return out
	}
	editors := map[string]struct {
		c    *client
		path string
	}{
		"Owner":          {owner, appPath(restA, "/menu")},
		"Manager":        {e.restaurantUser(restA, "manager"), appPath(restA, "/menu")},
		"Platform Owner": {e.internalUser("platform_owner"), adminPath(restA, "/menu")},
		"Menuly Admin":   {e.internalUser("menuly_admin"), adminPath(restA, "/menu")},
	}
	for name, who := range editors {
		items := read(name, who.c, who.path, http.StatusOK)
		if items[both]["name"] != "Masala Dosa Special" || items[onlyApproved]["name"] != "Masala Dosa" || items[neither]["name"] != nil {
			t.Errorf("%s: names %v, %v, %v", name, items[both]["name"], items[onlyApproved]["name"], items[neither]["name"])
		}
		ap, _ := items[both]["approved"].(map[string]any)
		draft, _ := items[both]["draft"].(map[string]any)
		if ap == nil || draft == nil || ap["revision_no"] != float64(1) || ap["content"].(map[string]any)["name_en"] != "Masala Dosa" || draft["state"] != "draft" ||
			draft["review_comment"] != nil || draft["content"].(map[string]any)["name_en"] != "Masala Dosa Special" {
			t.Errorf("%s: approved %v draft %v", name, ap, draft)
		}
		offers := ap["content"].(map[string]any)["offers"].([]any)
		if len(offers) != 1 || offers[0].(map[string]any)["amount_paise"] != float64(6000) ||
			ap["content"].(map[string]any)["offer_valid_from"] != "2026-12-25T00:00:00Z" || ap["content"].(map[string]any)["offer_valid_to"] != "2026-12-31T23:59:59Z" {
			t.Errorf("%s: approved offers %v", name, ap["content"])
		}
		if items[onlyApproved]["draft"] != nil || items[onlyApproved]["approved"] == nil {
			t.Errorf("%s: item with only an approved revision: draft %v approved %v", name, items[onlyApproved]["draft"], items[onlyApproved]["approved"])
		}
		if items[neither]["approved"] != nil || items[neither]["draft"] != nil {
			t.Errorf("%s: item with no revision: %v", name, items[neither])
		}
	}
	// Staff and Support read the name and neither revision.
	for name, who := range map[string]struct {
		c    *client
		path string
	}{
		"Staff":   {e.restaurantUser(restA, "staff"), appPath(restA, "/menu")},
		"Support": {e.internalUser("support"), adminPath(restA, "/menu")},
	} {
		items := read(name, who.c, who.path, http.StatusOK)
		if items[both]["name"] != "Masala Dosa Special" || items[onlyApproved]["name"] != "Masala Dosa" || items[neither]["name"] != nil {
			t.Errorf("%s: names %v, %v, %v", name, items[both]["name"], items[onlyApproved]["name"], items[neither]["name"])
		}
		for id, it := range items {
			if it["draft"] != nil || it["approved"] != nil {
				t.Errorf("%s: item %s carries a revision: %v", name, id, it)
			}
		}
	}
	// A Photographer holds no access to restaurants at all: the restaurant is not found for them.
	read("Photographer", e.internalUser("photographer"), adminPath(restA, "/menu"), http.StatusNotFound)
}

// A read-only restaurant refuses a Save like every unsafe route.
func TestReadOnlyRestaurantRefusesSaveAndApprove(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	item, draft := e.item(restA, cid)
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, restA)
	expect(t, "save", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(item)), saveBody(draft, dosa())),
		http.StatusForbidden, "restaurant_read_only")
	if got := e.revisions(item); got[0].State != "draft" || e.approvalsOf(item) != nil {
		t.Errorf("revisions %+v", got)
	}
}

// Content that sets or changes Jain-friendly or Vegan needs the dietary
// attribute capability on every Save that approves (D-16): the restaurant's
// content.dietary_attributes.set, the team's restaurants.dietary_attributes.set.
func TestSaveAndApproveJainVeganNeedsDietaryCapability(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner, po := e.restaurantUser(restA, "owner"), e.internalUser("platform_owner")
	jain := func() map[string]any {
		c := plainDosa()
		c["dietary_class"], c["jain_friendly"], c["allergen_state"] = "veg", true, "none_confirmed"
		return c
	}

	// A restaurant user who approves but lacks the dietary capability.
	approver := e.restaurantUserWith(restA, "content.draft.edit", "content.approve", "catalog.item.create", "dashboard.view")
	item, draft := e.item(restA, cid)
	expect(t, "restaurant without the capability", e.send(approver, http.MethodPost, appPath(restA, revisionsPath(item)), saveBody(draft, jain())),
		http.StatusForbidden, "forbidden_capability")
	if got := e.revisions(item); len(got) != 1 || got[0].State != "draft" || got[0].Version != 1 || e.approvalsOf(item) != nil {
		t.Errorf("a refused request wrote %+v", got)
	}
	// The Owner holds it: the same content is approved (positive control).
	item2, draft2 := e.item(restA, cid)
	expect(t, "Owner", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(item2)), saveBody(draft2, jain())), http.StatusOK, "")

	// The team after onboarding, without restaurants.dietary_attributes.set.
	pItem, pDraft := e.adminItem(po, restA, cid, plainDosa())
	e.endOnboarding(restA)
	e.recordRequest(po)
	e.exec(`DELETE FROM role_capabilities WHERE role_id = $1 AND capability = 'restaurants.dietary_attributes.set'`, e.roles["platform_owner"])
	expect(t, "team without the capability", e.send(po, http.MethodPost, adminPath(restA, revisionsPath(pItem)), saveBody(pDraft, jain())),
		http.StatusForbidden, "forbidden_capability")
	if got := e.revisions(pItem); len(got) != 1 || got[0].State != "draft" || got[0].Version != 1 || e.approvalsOf(pItem) != nil {
		t.Errorf("a refused request wrote %+v", got)
	}
	e.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, 'restaurants.dietary_attributes.set')`, e.roles["platform_owner"])
	expect(t, "team with the capability", e.send(po, http.MethodPost, adminPath(restA, revisionsPath(pItem)), saveBody(pDraft, jain())), http.StatusOK, "")
}
