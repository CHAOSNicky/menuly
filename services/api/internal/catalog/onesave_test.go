package catalog_test

// One Save (D-116, D-117, D-143, D-144): an Owner's or Manager's save is
// approved at once, the team's is a draft during onboarding and approved on the
// restaurant's request after it; diet and allergen details are confirmed by the
// restaurant.

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

func revisionsPath(iid uuid.UUID) string { return "/items/" + iid.String() + "/revisions" }

// approvals returns "capacity channel" of the approvals of an item's
// revisions, oldest revision first.
func (e *env) capacities(iid uuid.UUID) []string {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(), `SELECT a.approver_capacity || ' ' || a.channel
		FROM approvals a JOIN menu_item_revisions r ON r.id = a.target_id WHERE r.item_id = $1 ORDER BY r.revision_no`, iid)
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
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) states(iid uuid.UUID) []string {
	e.t.Helper()
	var out []string
	for _, r := range e.revisions(iid) {
		out = append(out, r.State)
	}
	return out
}

// teamItem is a dish the team prepared: a draft, on the admin route.
func (e *env) teamItem(admin *client, cid uuid.UUID, c map[string]any) (uuid.UUID, map[string]any) {
	e.t.Helper()
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/items"), newItem(cid, c))
	expect(e.t, "team creates a dish", rec, http.StatusCreated, "")
	body := decode(e.t, rec)
	draft, _ := body["draft"].(map[string]any)
	return idOf(e.t, body), draft
}

// sendForReview puts the team's draft into a sent request of the previous kind.
// Its admin routes are gone, so it calls the service as they did.
func (e *env) sendForReview(admin *client, revision string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "internal", UserID: admin.user})
	err := db.InRestaurantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: restA, UserID: admin.user}, func(tx pgx.Tx) error {
		r, err := content.CreateReview(ctx, tx, restA, admin.user, "Menu", nil, []uuid.UUID{uuid.MustParse(revision)})
		if err != nil {
			return err
		}
		id = r.ID
		_, err = content.SendReview(ctx, tx, restA, r.ID, r.Version, time.Now())
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// submitted moves the open draft to awaiting approval, in no request.
func (e *env) submitted(admin *client, iid uuid.UUID) {
	e.t.Helper()
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "internal", UserID: admin.user})
	err := db.InRestaurantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: restA, UserID: admin.user}, func(tx pgx.Tx) error {
		d, err := content.OpenDraft(ctx, tx, restA, iid)
		if err != nil {
			return err
		}
		return content.Submit(ctx, tx, restA, d.ID, d.Version, content.StateAwaitingApproval, time.Now())
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

func TestOwnerSaveApprovesAtOnce(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	owner := e.restaurantUser(restA, "owner")

	rec := e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, dosa()))
	expect(t, "save", rec, http.StatusOK, "")
	got := decode(t, rec)
	if got["state"] != "approved" || got["dietary_state"] != "confirmed" {
		t.Errorf("answered %v", got)
	}
	if s, c := e.states(iid), e.capacities(iid); !slices.Equal(s, []string{"approved"}) ||
		!slices.Equal(c, []string{"restaurant_approver in_app_save_and_approve"}) {
		t.Errorf("states %v, approvals %v", s, c)
	}
	// The next Save supersedes it; the same content again writes nothing.
	changed := dosa()
	changed["description_en"] = "Crisp."
	expect(t, "second save", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, changed)), http.StatusOK, "")
	expect(t, "unchanged save", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, changed)), http.StatusOK, "")
	if s := e.states(iid); !slices.Equal(s, []string{"superseded", "approved"}) {
		t.Errorf("states %v", s)
	}
}

func TestOwnerNewItemApprovedAtOnce(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	manager := e.restaurantUser(restA, "manager")

	rec := e.send(manager, http.MethodPost, appPath(restA, "/items"), newItem(cid, dosa()))
	expect(t, "create", rec, http.StatusCreated, "")
	body := decode(t, rec)
	approved, _ := body["approved"].(map[string]any)
	if body["draft"] != nil || approved == nil || approved["dietary_state"] != "confirmed" || body["name"] != "Masala Dosa" {
		t.Errorf("answered %v", body)
	}
	if c := e.capacities(idOf(t, body)); !slices.Equal(c, []string{"restaurant_approver in_app_save_and_approve"}) {
		t.Errorf("approvals %v", c)
	}
}

func TestStaffCannotSave(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid, iid := e.dish(menu)
	staff := e.restaurantUser(restA, "staff")
	before := e.menuState()
	expect(t, "save", e.send(staff, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, dosa())), http.StatusForbidden, "forbidden_capability")
	expect(t, "create", e.send(staff, http.MethodPost, appPath(restA, "/items"), newItem(cid, dosa())), http.StatusForbidden, "forbidden_capability")
	// Editing drafts without content.approve saves nothing: a Save is an approval.
	editor := e.restaurantUserWith(restA, "dashboard.view", "catalog.item.create", "content.draft.edit")
	expect(t, "save without approve", e.send(editor, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, dosa())), http.StatusForbidden, "forbidden_capability")
	expect(t, "create without approve", e.send(editor, http.MethodPost, appPath(restA, "/items"), newItem(cid, dosa())), http.StatusForbidden, "forbidden_capability")
	if e.menuState() != before {
		t.Error("a refused save was written")
	}
}

func TestStaleSaveRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	iid, draft := e.teamItem(admin, cid, dosa())
	before := e.menuState()
	stale := map[string]any{"revision_id": draft["revision_id"], "version": 99}
	expect(t, "stale version", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(stale, plainDosa())), http.StatusConflict, "version_conflict")
	expect(t, "no version while one is open", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, plainDosa())), http.StatusConflict, "version_conflict")
	if e.menuState() != before {
		t.Error("a stale save was written")
	}
}

// A form opened before somebody else's Save is stale also when no version is
// open: what it still shows is not what the item has now, so it neither replaces
// that Save nor counts as the restaurant's word on its diet details.
func TestStaleSaveOverApprovedVersionRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	e.endOnboarding(restA)
	e.recordRequest(admin)
	allergens := func(codes ...string) map[string]any {
		c := plainDosa()
		c["allergen_state"], c["allergen_codes"] = "contains", codes
		return c
	}
	body := func(approved any, c map[string]any) map[string]any {
		return map[string]any{"approved_id": approved, "content": c}
	}
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/items"), newItem(e.category(menu), allergens("milk")))
	expect(t, "create", rec, http.StatusCreated, "")
	created := decode(t, rec)
	iid, opened := idOf(t, created), created["approved"].(map[string]any)["revision_id"]
	rec = e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(iid)), body(opened, allergens("milk", "tree_nuts")))
	expect(t, "the team corrects the allergens", rec, http.StatusOK, "")
	latest := decode(t, rec)["revision_id"]
	before := e.menuState()

	stale := allergens("milk")
	stale["description_en"] = "Crisp."
	path := appPath(restA, revisionsPath(iid))
	expect(t, "the older version", e.send(owner, http.MethodPost, path, body(opened, stale)), http.StatusConflict, "version_conflict")
	expect(t, "no version named", e.send(owner, http.MethodPost, path, body(nil, stale)), http.StatusConflict, "version_conflict")
	if e.menuState() != before {
		t.Error("a stale save was written")
	}
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE dietary_confirmed_by IS NOT NULL`); n != 0 {
		t.Errorf("%d versions confirmed by a stale save", n)
	}
	expect(t, "the latest version", e.send(owner, http.MethodPost, path, body(latest, stale)), http.StatusOK, "")
}

// The team's record never replaces a confirmation that stands, nor confirms a
// time at which the restaurant had not been sent the version.
func TestRecordedConfirmationLimits(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	e.endOnboarding(restA)
	e.recordRequest(admin)
	_, seen := e.unconfirmed(admin, menu)
	record := func(at time.Time) *httptest.ResponseRecorder {
		return e.send(admin, http.MethodPost, adminPath(restA, "/dietary-confirmations"), map[string]any{"versions": []any{seen},
			"confirmed_by": owner.user, "confirmed_via": "phone", "confirmed_at": at.UTC().Format(time.RFC3339Nano)})
	}
	e.exec(`UPDATE menu_item_revisions SET created_at = now() - interval '3 days', submitted_at = now() - interval '1 day' WHERE id = $1`, seen["revision_id"])
	expect(t, "before the version was sent", record(time.Now().Add(-48*time.Hour)), http.StatusUnprocessableEntity, "validation")
	expect(t, "the Owner confirms", e.send(owner, http.MethodPost, appPath(restA, "/dietary-confirmations"), map[string]any{"versions": []any{seen}}),
		http.StatusNoContent, "")
	expect(t, "over the Owner's own", record(time.Now()), http.StatusConflict, "content_changed")
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE dietary_confirmed_via = 'app' AND dietary_recorded_by IS NULL`); n != 1 {
		t.Error("the Owner's confirmation was replaced")
	}
}

func TestOwnerSaveReplacesWaitingVersion(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	iid, draft := e.teamItem(admin, cid, dosa())
	request := e.sendForReview(admin, draft["revision_id"].(string))

	changed := dosa()
	changed["portion_en"] = "2 pieces"
	rec := e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(draft, changed))
	expect(t, "save over the waiting version", rec, http.StatusOK, "")
	if s := e.states(iid); !slices.Equal(s, []string{"discarded", "approved"}) {
		t.Errorf("states %v", s)
	}
	if n := e.count(`SELECT count(*) FROM review_targets WHERE review_request_id = $1 AND decision = 'replaced'`, request); n != 1 {
		t.Error("the waiting target was not set aside")
	}
	if n := e.count(`SELECT count(*) FROM review_requests WHERE id = $1 AND state = 'completed' AND pending_count = 0 AND archived_count = 1`, request); n != 1 {
		t.Error("the request with nothing left pending did not close")
	}
}

func TestTeamSaveInOnboardingStaysDraft(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	iid, draft := e.teamItem(admin, cid, dosa())
	if draft == nil || draft["state"] != "draft" || draft["dietary_state"] != "needed" {
		t.Fatalf("draft %v", draft)
	}
	changed := dosa()
	changed["portion_en"] = "2 pieces"
	rec := e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(iid)), saveBody(draft, changed))
	expect(t, "team save", rec, http.StatusOK, "")
	if s, c := e.states(iid), e.capacities(iid); !slices.Equal(s, []string{"draft"}) || len(c) != 0 {
		t.Errorf("states %v, approvals %v", s, c)
	}
	// The team never confirms: that is the restaurant's.
	b := saveBody(decode(t, rec), changed)
	b["dietary_confirmed"] = true
	expect(t, "team confirms", e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(iid)), b), http.StatusUnprocessableEntity, "validation")
}

func TestTeamSaveAfterOnboardingIsApprovedOnRequest(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	e.endOnboarding(restA)
	request := e.recordRequest(admin)

	rec := e.send(admin, http.MethodPost, adminPath(restA, "/items"), newItem(cid, dosa()))
	expect(t, "create", rec, http.StatusCreated, "")
	iid := idOf(t, decode(t, rec))
	changed := dosa()
	changed["portion_en"] = "2 pieces"
	rec = e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(iid)), saveBody(nil, changed))
	expect(t, "save", rec, http.StatusOK, "")
	if got := decode(t, rec); got["state"] != "approved" || got["dietary_state"] != "needed" {
		t.Errorf("answered %v", got)
	}
	want := []string{"menuly_on_request in_app_save_and_approve", "menuly_on_request in_app_save_and_approve"}
	if c := e.capacities(iid); !slices.Equal(c, want) {
		t.Errorf("approvals %v", c)
	}
	if n := e.count(`SELECT count(*) FROM approvals WHERE change_request_id = $1`, request); n != 2 {
		t.Errorf("%d approvals name the request, want 2", n)
	}
	for _, ev := range e.events("approval.recorded", restA) {
		if ev["change_request_id"] != request {
			t.Errorf("approval.recorded %v", ev)
		}
	}
}

// A version that waits in no open request is replaced by a new draft of the
// team; one in a sent request is locked.
func TestTeamEditOfReturnedVersion(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	changed := dosa()
	changed["portion_en"] = "2 pieces"

	iid, draft := e.teamItem(admin, cid, dosa())
	e.submitted(admin, iid)
	rec := e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(iid)), saveBody(draft, changed))
	expect(t, "save over a returned version", rec, http.StatusOK, "")
	if s := e.states(iid); !slices.Equal(s, []string{"discarded", "draft"}) {
		t.Errorf("states %v", s)
	}

	held, heldDraft := e.teamItem(admin, cid, dosa())
	e.sendForReview(admin, heldDraft["revision_id"].(string))
	expect(t, "save over a held version", e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(held)), saveBody(heldDraft, changed)),
		http.StatusConflict, "revision_locked")
}

func TestSaveOldBodyRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	owner := e.restaurantUser(restA, "owner")
	before := e.menuState()
	for field, value := range map[string]any{"action": "save_draft", "evidence": map[string]any{"method": "phone"}} {
		b := saveBody(nil, dosa())
		b[field] = value
		expect(t, field, e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), b), http.StatusBadRequest, "")
	}
	if e.menuState() != before {
		t.Error("an old request was written")
	}
}

// One case per way a version comes to be, or not to be, confirmed.
func TestConfirmationMatrix(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	details := func(extra map[string]any) map[string]any {
		c := dosa()
		maps.Copy(c, extra)
		return c
	}
	state := func(name string, c *client, iid uuid.UUID, open map[string]any, body map[string]any, tick bool, want string) map[string]any {
		t.Helper()
		path := appPath(restA, revisionsPath(iid))
		if c == admin {
			path = adminPath(restA, revisionsPath(iid))
		}
		b := saveBody(open, body)
		if tick {
			b["dietary_confirmed"] = true
		}
		rec := e.send(c, http.MethodPost, path, b)
		expect(t, name, rec, http.StatusOK, "")
		got := decode(t, rec)
		if got["dietary_state"] != want {
			t.Errorf("%s: dietary state %v, want %q", name, got["dietary_state"], want)
		}
		return got
	}

	_, own := e.dish(menu)
	state("set in the Owner's own save", owner, own, nil, dosa(), false, "confirmed")
	state("the Owner changes a confirmed dish's description", owner, own, nil, details(map[string]any{"description_en": "Crisp."}), false, "confirmed")

	iid, draft := e.teamItem(admin, cid, dosa())
	state("the team's details left as they were", owner, iid, draft, details(map[string]any{"description_en": "Crisp."}), false, "needed")
	iid, draft = e.teamItem(admin, cid, dosa())
	state("with the tick", owner, iid, draft, dosa(), true, "confirmed")
	iid, draft = e.teamItem(admin, cid, dosa())
	state("one detail changed, the team's others left", owner, iid, draft, details(map[string]any{"dietary_class": "egg"}), false, "needed")
	iid, draft = e.teamItem(admin, cid, dosa())
	state("every detail changed", owner, iid, draft,
		details(map[string]any{"dietary_class": "egg", "allergen_codes": []string{"eggs"}}), false, "confirmed")

	// The team, after onboarding: only an offer keeps the confirmation.
	_, teamDish := e.dish(menu)
	state("confirmed first", owner, teamDish, nil, dosa(), false, "confirmed")
	e.endOnboarding(restA)
	e.recordRequest(admin)
	entry := e.entryIDs(teamDish)[0]
	offer := details(map[string]any{"offers": []map[string]any{{"price_entry_id": entry, "amount_paise": 100}}})
	state("team changes only the offer", admin, teamDish, nil, offer, false, "confirmed")
	state("team changes the name", admin, teamDish, nil, details(map[string]any{"name_en": "Onion Dosa"}), false, "needed")
	state("confirmed again", owner, teamDish, nil, details(map[string]any{"name_en": "Onion Dosa"}), true, "confirmed")
	state("team changes the description", admin, teamDish, nil,
		details(map[string]any{"name_en": "Onion Dosa", "description_en": "Crisp."}), false, "needed")

	// A price change leaves the version and its confirmation alone.
	_, priced := e.dish(menu)
	state("confirmed", owner, priced, nil, dosa(), false, "confirmed")
	expect(t, "price", e.send(owner, http.MethodPut, appPath(restA, "/items/"+priced.String()+"/prices"),
		putPrices("listed", e.itemVersion(priced), map[string]any{"amount_paise": 9500})), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND state = 'approved' AND dietary_confirmed_by = $2`,
		priced, owner.user); n != 1 {
		t.Error("a price change touched the confirmation")
	}
}

func TestIngredientChangeNeedsConfirmationAgain(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	expect(t, "confirmed", e.send(owner, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, dosa())), http.StatusOK, "")
	e.endOnboarding(restA)
	e.recordRequest(admin)
	changed := dosa()
	changed["ingredients_en"] = []string{"rice", "urad dal", "potato", "peanuts"}
	rec := e.send(admin, http.MethodPost, adminPath(restA, revisionsPath(iid)), saveBody(nil, changed))
	expect(t, "team adds an ingredient", rec, http.StatusOK, "")
	if got := decode(t, rec)["dietary_state"]; got != "needed" {
		t.Errorf("dietary state %v after a new ingredient", got)
	}
}

// unconfirmed is a dish with an approved version whose details the team wrote.
func (e *env) unconfirmed(admin *client, menu uuid.UUID) (iid uuid.UUID, seen map[string]any) {
	e.t.Helper()
	cid := e.category(menu)
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/items"), newItem(cid, dosa()))
	expect(e.t, "create", rec, http.StatusCreated, "")
	body := decode(e.t, rec)
	approved := body["approved"].(map[string]any)
	return idOf(e.t, body), map[string]any{"revision_id": approved["revision_id"], "content_sha256": approved["content_sha256"]}
}

func TestRecordedConfirmation(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	staff := e.restaurantUser(restA, "staff")
	support := e.internalUser("support")
	e.endOnboarding(restA)
	e.recordRequest(admin)
	iid, seen := e.unconfirmed(admin, menu)
	admin.request = "" // a recorded confirmation needs no change request

	rec := e.send(owner, http.MethodGet, appPath(restA, "/dietary-confirmations"), nil)
	expect(t, "what waits", rec, http.StatusOK, "")
	waiting, _ := decode(t, rec)["waiting"].([]any)
	if len(waiting) != 1 || waiting[0].(map[string]any)["item_id"] != iid.String() || waiting[0].(map[string]any)["name"] != "Masala Dosa" {
		t.Fatalf("waiting %v", waiting)
	}

	path := adminPath(restA, "/dietary-confirmations")
	body := func(by uuid.UUID, via string, at time.Time, versions ...map[string]any) map[string]any {
		return map[string]any{"versions": versions, "confirmed_by": by, "confirmed_via": via, "confirmed_at": at.UTC().Format(time.RFC3339Nano)}
	}
	now := time.Now()
	for name, c := range map[string]struct {
		body  map[string]any
		field string
	}{
		"a member of staff":  {body(staff.user, "phone", now, seen), "confirmed_by"},
		"a team member":      {body(admin.user, "phone", now, seen), "confirmed_by"},
		"in the app":         {body(owner.user, "app", now, seen), "confirmed_via"},
		"before the version": {body(owner.user, "phone", now.Add(-time.Hour), seen), "confirmed_at"},
		"in the future":      {body(owner.user, "phone", now.Add(time.Hour), seen), "confirmed_at"},
	} {
		rec := e.send(admin, http.MethodPost, path, c.body)
		expect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if fieldErrors(t, rec)[c.field] == "" {
			t.Errorf("%s: errors %v", name, fieldErrors(t, rec))
		}
	}
	wrong := map[string]any{"revision_id": seen["revision_id"], "content_sha256": "0000000000000000000000000000000000000000000000000000000000000000"}
	expect(t, "a changed version", e.send(admin, http.MethodPost, path, body(owner.user, "phone", now, wrong)), http.StatusConflict, "content_changed")
	expect(t, "support may not", e.send(support, http.MethodPost, path, body(owner.user, "phone", now, seen)), http.StatusForbidden, "forbidden_capability")

	told := e.count(`SELECT count(*) FROM team_changes`)
	expect(t, "record", e.send(admin, http.MethodPost, path, body(owner.user, "whatsapp", now, seen)), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE id = $1 AND dietary_confirmed_by = $2 AND dietary_recorded_by = $3
		AND dietary_confirmed_via = 'whatsapp'`, seen["revision_id"], owner.user, admin.user); n != 1 {
		t.Error("the confirmation is not stored")
	}
	if got := e.count(`SELECT count(*) FROM team_changes WHERE kind = 'dietary' AND subject_id = $1`, iid); got != 1 ||
		e.count(`SELECT count(*) FROM team_changes`) != told+1 {
		t.Errorf("the Owner is told %d times", got)
	}
	evs := e.events("item.dietary_confirmed", restA)
	if len(evs) != 1 || evs[0]["via"] != "whatsapp" || evs[0]["confirmed_by"] != owner.user.String() || evs[0]["recorded_by"] != admin.user.String() ||
		len(evs[0]) != 4 {
		t.Errorf("events %v", evs)
	}
	rec = e.send(owner, http.MethodGet, appPath(restA, "/dietary-confirmations"), nil)
	if waiting, _ := decode(t, rec)["waiting"].([]any); len(waiting) != 0 {
		t.Errorf("still waiting %v", waiting)
	}
}

// The team records a confirmation in onboarding too, and the Owner is told.
func TestRecordedConfirmationInOnboardingIsTold(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	_, iid := e.dish(menu)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	manager := e.restaurantUserWith(restA, "dashboard.view", "catalog.item.create", "content.draft.edit", "content.approve")
	// A Manager without the dietary capability saves allergens: approved, not confirmed.
	c := dosa()
	delete(c, "dietary_class")
	rec := e.send(manager, http.MethodPost, appPath(restA, revisionsPath(iid)), saveBody(nil, c))
	expect(t, "save without the dietary capability", rec, http.StatusOK, "")
	got := decode(t, rec)
	if got["dietary_state"] != "needed" {
		t.Fatalf("answered %v", got)
	}
	expect(t, "record", e.send(admin, http.MethodPost, adminPath(restA, "/dietary-confirmations"), map[string]any{
		"versions":     []map[string]any{{"revision_id": got["revision_id"], "content_sha256": got["content_sha256"]}},
		"confirmed_by": owner.user, "confirmed_via": "phone", "confirmed_at": time.Now().UTC().Format(time.RFC3339Nano)}),
		http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM team_changes WHERE kind = 'dietary'`); n != 1 {
		t.Errorf("the Owner is told %d times", n)
	}
}

func TestConfirmBatchAllOrNothing(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	e.endOnboarding(restA)
	e.recordRequest(admin)
	_, first := e.unconfirmed(admin, menu)
	_, second := e.unconfirmed(admin, menu)
	wrong := map[string]any{"revision_id": second["revision_id"], "content_sha256": "0000000000000000000000000000000000000000000000000000000000000000"}

	path := appPath(restA, "/dietary-confirmations")
	expect(t, "one of two changed", e.send(owner, http.MethodPost, path, map[string]any{"versions": []any{first, wrong}}),
		http.StatusConflict, "content_changed")
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE dietary_confirmed_by IS NOT NULL`); n != 0 {
		t.Fatalf("%d confirmed after a refused batch", n)
	}
	expect(t, "none", e.send(owner, http.MethodPost, path, map[string]any{"versions": []any{}}), http.StatusUnprocessableEntity, "validation")
	expect(t, "both", e.send(owner, http.MethodPost, path, map[string]any{"versions": []any{first, second}}), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE dietary_confirmed_by = $1 AND dietary_confirmed_via = 'app'
		AND dietary_recorded_by IS NULL`, owner.user); n != 2 {
		t.Errorf("%d confirmed, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM team_changes WHERE kind = 'dietary'`); n != 0 {
		t.Errorf("the restaurant's own confirmation told to itself %d times", n)
	}
	// Another restaurant's version is unknown.
	ownerB := e.restaurantUser(restB, "owner")
	expect(t, "another restaurant", e.send(ownerB, http.MethodPost, appPath(restB, "/dietary-confirmations"),
		map[string]any{"versions": []any{first}}), http.StatusNotFound, "not_found")
	expect(t, "staff", e.send(e.restaurantUser(restA, "staff"), http.MethodGet, path, nil), http.StatusForbidden, "forbidden_capability")
}

// The largest batch fits in a request body, on both routes.
func TestConfirmLargestBatch(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	versions := make([]map[string]any, content.MaxConfirmations)
	for i := range versions {
		versions[i] = map[string]any{"revision_id": uuid.New(), "content_sha256": strings.Repeat("a", 64)}
	}
	// None of them exists: 404 means that the whole list was read.
	expect(t, "the Owner", e.send(owner, http.MethodPost, appPath(restA, "/dietary-confirmations"), map[string]any{"versions": versions}),
		http.StatusNotFound, "not_found")
	expect(t, "the team", e.send(admin, http.MethodPost, adminPath(restA, "/dietary-confirmations"), map[string]any{"versions": versions,
		"confirmed_by": owner.user, "confirmed_via": "phone", "confirmed_at": time.Now().UTC().Format(time.RFC3339Nano)}),
		http.StatusNotFound, "not_found")
}

// content_sha256 is 64 lowercase hexadecimal characters: anything else is 400.
func TestConfirmationHashFormat(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.category(menu)
	admin := e.internalUser("menuly_admin")
	owner := e.restaurantUser(restA, "owner")
	_, draft := e.teamItem(admin, cid, dosa())
	good := draft["content_sha256"].(string)
	path := appPath(restA, "/dietary-confirmations")
	for name, bad := range map[string]any{"63 characters": good[:63], "65 characters": good + "0", "not hex": strings.Repeat("g", 64), "empty": "", "a number": 7} {
		b := map[string]any{"versions": []any{map[string]any{"revision_id": draft["revision_id"], "content_sha256": bad}}}
		rec := e.send(owner, http.MethodPost, path, b)
		expect(t, name, rec, http.StatusBadRequest, "invalid_request")
	}
}
