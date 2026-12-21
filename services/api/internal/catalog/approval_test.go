package catalog_test

// Tests of the approval actions of the revisions route and of the menu read's
// approved revision (T8 Task 4). The revision routes themselves are tested in
// internal/content.

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

// approveBody is a Save Changes & Approve request for the draft.
func approveBody(draft map[string]any, c map[string]any) map[string]any {
	b := saveBody(draft, c)
	b["action"] = "save_and_approve"
	return b
}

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

// TestSaveAndApproveCapability: "Save Changes & Approve" needs content.approve
// in the restaurant (on top of the route's content.draft.edit) and
// restaurants.own_edit.approve in the team (on top of restaurants.draft.edit).
func TestSaveAndApproveCapability(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner, manager, staff := e.restaurantUser(restA, "owner"), e.restaurantUser(restA, "manager"), e.restaurantUser(restA, "staff")
	admin, po := e.internalUser("menuly_admin"), e.internalUser("platform_owner")

	for name, c := range map[string]*client{"Owner": owner, "Manager": manager} {
		item, draft := e.item(c, restA, cid)
		rec := e.send(c, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), approveBody(draft, dosa()))
		expect(t, name, rec, http.StatusOK, "")
		got := decode(t, rec)
		rev, _ := got["revision"].(map[string]any)
		if got["approval_id"] == nil || rev["state"] != "approved" || rev["revision_id"] != draft["revision_id"] || len(rev["content_sha256"].(string)) != 64 {
			t.Errorf("%s: answer %v", name, got)
		}
		if n := e.count(`SELECT count(*) FROM menu_items WHERE id = $1 AND approved_revision_id = $2`, item, draft["revision_id"]); n != 1 {
			t.Errorf("%s: the item does not point at the approved revision", name)
		}
		if a := e.approvalsOf(item); !slices.Equal(a, []string{"restaurant_approver/in_app_save_and_approve"}) {
			t.Errorf("%s: approvals %v", name, a)
		}
		// Restaurant approvers give no evidence.
		item2, draft2 := e.item(c, restA, cid)
		b := approveBody(draft2, dosa())
		b["evidence"] = map[string]any{"method": "phone", "agreed_by_user_id": c.user, "agreed_at": time.Now().Add(-time.Hour), "note": "ok"}
		rec = e.send(c, http.MethodPost, appPath(restA, "/items/"+item2.String()+"/revisions"), b)
		expect(t, name+" with evidence", rec, http.StatusUnprocessableEntity, "validation")
		if fieldErrors(t, rec)["evidence"] != "evidence_not_allowed" {
			t.Errorf("%s with evidence: %v", name, fieldErrors(t, rec))
		}
		if got := e.revisions(item2); got[0].State != "draft" {
			t.Errorf("%s: a refused save and approve left %+v", name, got)
		}
	}

	// Staff do not hold content.draft.edit: the route refuses.
	item, draft := e.item(owner, restA, cid)
	expect(t, "Staff", e.send(staff, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), approveBody(draft, dosa())),
		http.StatusForbidden, "forbidden_capability")
	// A restaurant user with content.draft.edit but not content.approve.
	editor := e.restaurantUserWith(restA, "content.draft.edit")
	expect(t, "editor without content.approve", e.send(editor, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), approveBody(draft, dosa())),
		http.StatusForbidden, "forbidden_capability")
	// ...and the same user still saves drafts.
	expect(t, "editor saves a draft", e.send(editor, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), saveBody(draft, dosa())),
		http.StatusOK, "")

	// The team: a Menuly Admin edits drafts but never approves their own edit.
	aItem, aDraft := e.adminItem(admin, restA, cid, plainDosa())
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/items/"+aItem.String()+"/revisions"), approveBody(aDraft, plainDosa()))
	expect(t, "Menuly Admin", rec, http.StatusForbidden, "forbidden_capability")
	if got := e.revisions(aItem); len(got) != 1 || got[0].State != "draft" || e.approvalsOf(aItem) != nil {
		t.Errorf("Menuly Admin: a refused request left %+v", got)
	}
	// The Platform Owner approves their own edit (only editor), without evidence for plain content.
	pItem, pDraft := e.adminItem(po, restA, cid, plainDosa())
	rec = e.send(po, http.MethodPost, adminPath(restA, "/items/"+pItem.String()+"/revisions"), approveBody(pDraft, plainDosa()))
	expect(t, "Platform Owner", rec, http.StatusOK, "")
	if a := e.approvalsOf(pItem); !slices.Equal(a, []string{"platform_owner_own_edit/in_app_save_and_approve"}) {
		t.Errorf("Platform Owner: approvals %v", a)
	}
	// Another editor on the draft: the Platform Owner is not the only editor.
	mItem, mDraft := e.adminItem(admin, restA, cid, plainDosa())
	expect(t, "Platform Owner on another editor's draft", e.send(po, http.MethodPost, adminPath(restA, "/items/"+mItem.String()+"/revisions"), approveBody(mDraft, plainDosa())),
		http.StatusConflict, "not_own_edit")
	// A dietary change needs the restaurant's agreement as evidence.
	dItem, dDraft := e.adminItem(po, restA, cid, dosa())
	rec = e.send(po, http.MethodPost, adminPath(restA, "/items/"+dItem.String()+"/revisions"), approveBody(dDraft, dosa()))
	expect(t, "Platform Owner dietary without evidence", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["evidence"] != "evidence_required" {
		t.Errorf("dietary without evidence: %v", fieldErrors(t, rec))
	}
	b := approveBody(dDraft, dosa())
	b["evidence"] = map[string]any{"method": "whatsapp", "agreed_by_user_id": owner.user, "agreed_at": time.Now().Add(-time.Hour), "note": "Owner agreed by message."}
	expect(t, "Platform Owner dietary with evidence", e.send(po, http.MethodPost, adminPath(restA, "/items/"+dItem.String()+"/revisions"), b), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM approvals WHERE evidence_method = 'whatsapp' AND evidence_agreed_by_user_id = $1`, owner.user); n != 1 {
		t.Errorf("%d approvals with evidence", n)
	}
	// An agreed_by who is not an active Owner or Manager is a field error.
	d2Item, d2Draft := e.adminItem(po, restA, cid, dosa())
	b = approveBody(d2Draft, dosa())
	b["evidence"] = map[string]any{"method": "whatsapp", "agreed_by_user_id": staff.user, "agreed_at": time.Now().Add(-time.Hour), "note": "x"}
	rec = e.send(po, http.MethodPost, adminPath(restA, "/items/"+d2Item.String()+"/revisions"), b)
	expect(t, "agreed_by is Staff", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["evidence.agreed_by_user_id"] != "agreed_by_invalid" {
		t.Errorf("agreed_by Staff: %v", fieldErrors(t, rec))
	}
	// The draft action takes no evidence.
	d3 := saveBody(pDraft, plainDosa())
	d3["evidence"] = b["evidence"]
	expect(t, "save_draft with evidence", e.send(po, http.MethodPost, adminPath(restA, "/items/"+pItem.String()+"/revisions"), d3), http.StatusUnprocessableEntity, "validation")
}

// TestMenuReadApprovedAndName (design note 11): `name` is the open revision's name,
// else the approved revision's, else null; `approved` comes with `draft` for the
// people who edit drafts and is null for everyone else.
func TestMenuReadApprovedAndName(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	both, bothDraft := e.item(owner, restA, cid) // approved "Masala Dosa", then a draft "Masala Dosa Special"
	onlyApproved, onlyDraft := e.item(owner, restA, cid)
	neither := e.seedItem(restA, cid, 9, 5000) // an item with no revision at all
	for it, draft := range map[uuid.UUID]map[string]any{both: bothDraft, onlyApproved: onlyDraft} {
		offer := map[string]any{"price_entry_id": e.entryIDs(it)[0], "amount_paise": 6000}
		c := dosa()
		c["offers"] = []any{offer}
		c["offer_valid_from"] = "2026-12-25T00:00:00Z"
		c["offer_valid_to"] = "2026-12-31T23:59:59Z"
		expect(t, "approve", e.send(owner, http.MethodPost, appPath(restA, "/items/"+it.String()+"/revisions"), approveBody(draft, c)), http.StatusOK, "")
	}
	special := dosa()
	special["name_en"] = "Masala Dosa Special"
	rec := e.send(owner, http.MethodPost, appPath(restA, "/items/"+both.String()+"/revisions"), saveBody(nil, special))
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

// A read-only restaurant refuses Save Changes & Approve like every unsafe route.
func TestReadOnlyRestaurantRefusesSaveAndApprove(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	item, draft := e.item(owner, restA, cid)
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, restA)
	expect(t, "save_and_approve", e.send(owner, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), approveBody(draft, dosa())),
		http.StatusForbidden, "restaurant_read_only")
	if got := e.revisions(item); got[0].State != "draft" || e.approvalsOf(item) != nil {
		t.Errorf("revisions %+v", got)
	}
}

// The action of the revisions route: a missing one is a malformed request, an
// unknown one is a field error, in both route groups; neither writes anything.
func TestRevisionActionValidation(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner, admin := e.restaurantUser(restA, "owner"), e.internalUser("menuly_admin")
	item, draft := e.item(owner, restA, cid)
	for name, tc := range map[string]struct {
		c    *client
		path string
	}{
		"app":   {owner, appPath(restA, "/items/"+item.String()+"/revisions")},
		"admin": {admin, adminPath(restA, "/items/"+item.String()+"/revisions")},
	} {
		body := saveBody(draft, dosa())
		body["action"] = "approve_everything"
		rec := e.send(tc.c, http.MethodPost, tc.path, body)
		expect(t, name+": unknown action", rec, http.StatusUnprocessableEntity, "validation")
		if fieldErrors(t, rec)["action"] != "action_invalid" {
			t.Errorf("%s: errors %v", name, fieldErrors(t, rec))
		}
		delete(body, "action")
		expect(t, name+": no action", e.send(tc.c, http.MethodPost, tc.path, body), http.StatusBadRequest, "invalid_request")
	}
	if got := e.revisions(item); len(got) != 1 || got[0].State != "draft" || got[0].Version != 1 || e.approvalsOf(item) != nil {
		t.Errorf("revisions after the refused requests %+v", got)
	}
}

// Content that sets or changes Jain-friendly or Vegan needs the dietary attribute
// capability on Save Changes & Approve, as on every other approval (D-16): the
// restaurant's content.dietary_attributes.set, the team's restaurants.dietary_attributes.set.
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
	agreed := map[string]any{"method": "whatsapp", "agreed_by_user_id": owner.user, "agreed_at": time.Now().Add(-time.Hour), "note": "Owner agreed."}

	// A restaurant user who approves but lacks the dietary capability.
	approver := e.restaurantUserWith(restA, "content.draft.edit", "content.approve", "catalog.item.create", "dashboard.view")
	item, draft := e.item(approver, restA, cid)
	path := appPath(restA, "/items/"+item.String()+"/revisions")
	expect(t, "restaurant without the capability", e.send(approver, http.MethodPost, path, approveBody(draft, jain())), http.StatusForbidden, "forbidden_capability")
	if got := e.revisions(item); len(got) != 1 || got[0].State != "draft" || got[0].Version != 1 || e.approvalsOf(item) != nil {
		t.Errorf("a refused request wrote %+v", got)
	}
	// The Owner holds it: the same content is approved (positive control).
	item2, draft2 := e.item(owner, restA, cid)
	expect(t, "Owner", e.send(owner, http.MethodPost, appPath(restA, "/items/"+item2.String()+"/revisions"), approveBody(draft2, jain())), http.StatusOK, "")

	// A Platform Owner without restaurants.dietary_attributes.set: the dietary change needs it, and evidence does not replace it.
	pItem, pDraft := e.adminItem(po, restA, cid, plainDosa())
	e.exec(`DELETE FROM role_capabilities WHERE role_id = $1 AND capability = 'restaurants.dietary_attributes.set'`, e.roles["platform_owner"])
	b := approveBody(pDraft, jain())
	b["evidence"] = agreed
	expect(t, "Platform Owner without the capability", e.send(po, http.MethodPost, adminPath(restA, "/items/"+pItem.String()+"/revisions"), b), http.StatusForbidden, "forbidden_capability")
	if got := e.revisions(pItem); len(got) != 1 || got[0].State != "draft" || got[0].Version != 1 || e.approvalsOf(pItem) != nil {
		t.Errorf("a refused request wrote %+v", got)
	}
	e.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, 'restaurants.dietary_attributes.set')`, e.roles["platform_owner"])
	expect(t, "Platform Owner with the capability", e.send(po, http.MethodPost, adminPath(restA, "/items/"+pItem.String()+"/revisions"), b), http.StatusOK, "")
}
