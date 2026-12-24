package photos_test

// Saving and reading dish photos over the API (Photos plan, design notes 4, 7,
// 10 and 13): the Photos page's Save, the photo in a dish's one Save, what the
// menu answer says of a photo and the private picture links.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
)

func appPath(rid uuid.UUID, tail string) string { return "/api/restaurants/" + rid.String() + tail }

func adminPath(rid uuid.UUID, tail string) string {
	return "/api/admin/restaurants/" + rid.String() + tail
}

// pathOf is tail in the dashboard of c.
func pathOf(c *client, rid uuid.UUID, tail string) string {
	if strings.HasPrefix(hostOf(c.app), "admin.") {
		return adminPath(rid, tail)
	}
	return appPath(rid, tail)
}

var originalPoints = map[string]bool{"actual_dish": true, "no_added_or_removed_ingredients": true,
	"no_portion_change": true, "no_material_change": true}

var aiPoints = map[string]bool{"matches_description": true, "no_absent_ingredients": true, "resembles_actual_dish": true}

// asset adds a checked dish photo of rid with its small pictures.
func (e *env) asset(rid uuid.UUID) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	sum := append(id[:], id[:]...)
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, sha256, validation_state, uploaded_by)
		VALUES ($1, $2, 'dish_photo', 'menuly-test', $3, $4, 'valid', $5)`,
		id, rid, "media/originals/"+id.String(), sum, e.user("internal"))
	for _, width := range []int{320, 640, 1280} {
		for _, format := range []string{"webp", "jpeg"} {
			e.exec(`INSERT INTO media_renditions (id, restaurant_id, asset_id, format, width, height, byte_size, storage_key)
				VALUES ($1, $2, $3, $4, $5, $5, 1, $6)`, uuid.New(), rid, id, format, width, renditionKey(rid, id, width, format))
		}
	}
	return id
}

func renditionKey(rid, asset uuid.UUID, width int, format string) string {
	return fmt.Sprintf("media/renditions/%s/%s/%d.%s", rid, asset, width, format)
}

// dish is a dish with the version of its text a Save names.
type dish struct {
	id, category    uuid.UUID
	approved, draft *string
	version         float64
}

// category adds a category through the dashboard of c.
func (e *env) category(c *client, rid uuid.UUID) uuid.UUID {
	e.t.Helper()
	e.n++
	rec := e.send(c, http.MethodPost, pathOf(c, rid, "/categories"), map[string]any{"name": fmt.Sprintf("Section %d", e.n)})
	expect(e.t, "create category", rec, http.StatusCreated, "")
	return uuid.MustParse(decode(e.t, rec)["id"].(string))
}

func newDish(category uuid.UUID, name string) map[string]any {
	return map[string]any{"category_id": category, "price_mode": "on_request", "content": map[string]any{"name_en": name}}
}

// dish adds a dish called name: approved when a restaurant adds it, a draft
// when the team does during onboarding.
func (e *env) dish(c *client, rid uuid.UUID, name string) dish {
	e.t.Helper()
	cat := e.category(c, rid)
	rec := e.send(c, http.MethodPost, pathOf(c, rid, "/items"), newDish(cat, name))
	expect(e.t, "create dish", rec, http.StatusCreated, "")
	body := decode(e.t, rec)
	d := dish{id: uuid.MustParse(body["id"].(string)), category: cat}
	if a, ok := body["approved"].(map[string]any); ok {
		id := a["revision_id"].(string)
		d.approved = &id
	}
	if a, ok := body["draft"].(map[string]any); ok {
		id := a["revision_id"].(string)
		d.draft, d.version = &id, a["version"].(float64)
	}
	return d
}

// save is the body of a dish's one Save with the name as it is to be, and
// photo when it is not nil.
func (d dish) save(name string, photo map[string]any) map[string]any {
	out := map[string]any{"content": map[string]any{"name_en": name}}
	if d.draft != nil {
		out["draft_id"], out["version"] = *d.draft, d.version
	} else {
		out["approved_id"] = d.approved
	}
	if photo != nil {
		out["photo"] = photo
	}
	return out
}

func (e *env) saveDish(c *client, rid uuid.UUID, d dish, body map[string]any) (int, problem) {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, pathOf(c, rid, "/items/"+d.id.String()+"/revisions"), body)
	return rec.Code, problemOf(rec)
}

// restaurantPhoto is the photo of a restaurant's Save of one dish.
func restaurantPhoto(replaces, asset any) map[string]any {
	return map[string]any{"replaces": replaces, "asset_id": asset, "confirmed": true}
}

// teamPhoto is the team's: a photo of the restaurant with its rights and
// checklist ticks.
func teamPhoto(replaces, asset any) map[string]any {
	return map[string]any{"replaces": replaces, "asset_id": asset, "source": "restaurant_original", "confirmed": true,
		"checklist": originalPoints}
}

type change struct {
	item            uuid.UUID
	replaces, asset any
}

func restaurantSave(changes ...change) map[string]any {
	list := []any{}
	for _, c := range changes {
		list = append(list, map[string]any{"item_id": c.item, "replaces": c.replaces, "asset_id": c.asset})
	}
	return map[string]any{"photos": list, "confirmed": true}
}

func teamSave(changes ...change) map[string]any {
	out := restaurantSave(changes...)
	out["source"], out["checklist"] = "restaurant_original", originalPoints
	return out
}

func (e *env) savePhotos(c *client, rid uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.send(c, http.MethodPost, pathOf(c, rid, "/photos"), body)
}

// menuPhotos returns each dish of the menu c reads: its photo, nil without.
func (e *env) menuPhotos(c *client, rid uuid.UUID) map[uuid.UUID]map[string]any {
	e.t.Helper()
	rec := e.send(c, http.MethodGet, pathOf(c, rid, "/menu"), nil)
	expect(e.t, "menu", rec, http.StatusOK, "")
	out := map[uuid.UUID]map[string]any{}
	for _, cat := range decode(e.t, rec)["categories"].([]any) {
		for _, raw := range cat.(map[string]any)["items"].([]any) {
			item := raw.(map[string]any)
			photo, present := item["photo"]
			if !present {
				e.t.Fatal("a dish of the menu has no photo field")
			}
			p, _ := photo.(map[string]any)
			out[uuid.MustParse(item["id"].(string))] = p
		}
	}
	return out
}

// shownID is the ID of the photo the menu shows for the dish.
func (e *env) shownID(c *client, rid, item uuid.UUID) string {
	e.t.Helper()
	p := e.menuPhotos(c, rid)[item]
	if p == nil {
		e.t.Fatal("the dish shows no photo")
	}
	return p["id"].(string)
}

// versions are the states of the dish's photo versions, oldest first.
func (e *env) versions(item uuid.UUID) string {
	e.t.Helper()
	var s string
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT coalesce(string_agg(state, ',' ORDER BY version_no), '') FROM photo_versions WHERE item_id = $1`, item).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// texts are the states of the dish's text versions, oldest first.
func (e *env) texts(item uuid.UUID) string {
	e.t.Helper()
	var s string
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT coalesce(string_agg(state || ':' || name_en, ',' ORDER BY revision_no), '') FROM menu_item_revisions WHERE item_id = $1`,
		item).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) endOnboarding(rid uuid.UUID) {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`, rid, e.user("restaurant"))
}

// asked records a request of the restaurant and names it on c's changes.
func (e *env) asked(c *client, rid uuid.UUID) {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
		VALUES ($1, $2, 'The Owner', 'phone', now(), 'Asked on the phone', $3, now())`, id, rid, c.user)
	c.request = id.String()
}

// emails counts the jobs that tell the Owner of the team's changes.
func (e *env) emails() int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM river.river_job WHERE kind = $1`, notify.TeamChangesEmailKind)
}

func TestSaveManyPhotos(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	dosa, idli, vada := e.dish(owner, restA, "Masala Dosa"), e.dish(owner, restA, "Idli"), e.dish(owner, restA, "Vada")

	rec := e.savePhotos(owner, restA, restaurantSave(change{item: dosa.id, asset: e.asset(restA)}, change{item: idli.id, asset: e.asset(restA)}))
	expect(t, "two new photos", rec, http.StatusNoContent, "")
	if e.versions(dosa.id) != "approved" || e.versions(idli.id) != "approved" || e.versions(vada.id) != "" {
		t.Errorf("versions %q %q %q", e.versions(dosa.id), e.versions(idli.id), e.versions(vada.id))
	}
	// A stale photo saves neither, and names the field.
	rec = e.savePhotos(owner, restA, restaurantSave(change{item: vada.id, asset: e.asset(restA)}, change{item: idli.id, asset: e.asset(restA)}))
	expectFields(t, "one stale of two", rec, http.StatusConflict, "photo_changed", map[string]string{"photos[1].replaces": "changed"})
	if e.versions(vada.id) != "" || e.versions(idli.id) != "approved" {
		t.Errorf("after a refused save: %q %q", e.versions(vada.id), e.versions(idli.id))
	}
	// A removal is not a thing of this Save: the file is needed.
	rec = e.savePhotos(owner, restA, restaurantSave(change{item: dosa.id, replaces: e.shownID(owner, restA, dosa.id)}))
	expectFields(t, "without a file", rec, http.StatusUnprocessableEntity, "validation", map[string]string{"photos[0].asset_id": "required"})
	if e.versions(dosa.id) != "approved" {
		t.Errorf("a save without a file removed the photo: %q", e.versions(dosa.id))
	}
	body := restaurantSave(change{item: vada.id, asset: e.asset(restA)})
	delete(body, "confirmed")
	expectFields(t, "without the tick", e.savePhotos(owner, restA, body), http.StatusUnprocessableEntity, "validation",
		map[string]string{"confirmed": "required"})
	expect(t, "no list", e.savePhotos(owner, restA, map[string]any{"confirmed": true}), http.StatusBadRequest, "invalid_request")

	// The team during onboarding: the photo waits for the approval.
	admin := e.team("menuly_admin")
	rec = e.savePhotos(admin, restA, teamSave(change{item: vada.id, asset: e.asset(restA)}))
	expect(t, "the team", rec, http.StatusNoContent, "")
	if e.versions(vada.id) != "waiting" || e.emails() != 0 {
		t.Errorf("during onboarding: %q, %d emails", e.versions(vada.id), e.emails())
	}

	// After onboarding it needs the request, and the Owner is emailed.
	e.endOnboarding(restA)
	body = teamSave(change{item: dosa.id, replaces: e.shownID(admin, restA, dosa.id), asset: e.asset(restA)},
		change{item: idli.id, replaces: e.shownID(admin, restA, idli.id), asset: e.asset(restA)})
	expect(t, "the team without a request", e.savePhotos(admin, restA, body), http.StatusConflict, "change_request_required")
	e.asked(admin, restA)
	expect(t, "the team on a request", e.savePhotos(admin, restA, body), http.StatusNoContent, "")
	if e.versions(dosa.id) != "superseded,approved" || e.versions(idli.id) != "superseded,approved" {
		t.Errorf("versions %q %q", e.versions(dosa.id), e.versions(idli.id))
	}
	if n := e.count(`SELECT count(*) FROM team_changes WHERE kind = 'photo'`); n != 2 || e.emails() != 1 {
		t.Errorf("%d notices and %d emails, want 2 and 1", n, e.emails())
	}
}

func TestSaveTooManyPhotos(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	cat := e.category(owner, restA)
	items := make([]uuid.UUID, 61)
	for i := range items {
		items[i] = uuid.New()
		e.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, $4, 'on_request')`,
			items[i], restA, cat, i+1)
	}
	changes := make([]change, len(items))
	for i, item := range items {
		changes[i] = change{item: item, asset: e.asset(restA)}
	}
	expectFields(t, "61", e.savePhotos(owner, restA, restaurantSave(changes...)), http.StatusUnprocessableEntity, "validation",
		map[string]string{"photos": "too_many"})
	expectFields(t, "none", e.savePhotos(owner, restA, restaurantSave()), http.StatusUnprocessableEntity, "validation",
		map[string]string{"photos": "required"})
	if n := e.count(`SELECT count(*) FROM photo_versions`); n != 0 {
		t.Fatalf("%d versions saved", n)
	}
	// Sixty fit in one request, also when each replaces a photo.
	expect(t, "60 new", e.savePhotos(owner, restA, restaurantSave(changes[:60]...)), http.StatusNoContent, "")
	shown := e.menuPhotos(owner, restA)
	for i := range changes[:60] {
		changes[i].replaces, changes[i].asset = shown[changes[i].item]["id"], e.asset(restA)
	}
	expect(t, "60 replaced", e.savePhotos(owner, restA, restaurantSave(changes[:60]...)), http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM photo_versions WHERE state = 'approved'`); n != 60 {
		t.Errorf("%d approved", n)
	}
}

func TestDishSaveWithPhoto(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	d := e.dish(owner, restA, "Masala Dosa")

	if code, p := e.saveDish(owner, restA, d, d.save("Mysore Dosa", restaurantPhoto(nil, e.asset(restA)))); code != http.StatusOK {
		t.Fatalf("save: %d %v", code, p)
	}
	if got := e.texts(d.id); got != "superseded:Masala Dosa,approved:Mysore Dosa" {
		t.Errorf("texts %q", got)
	}
	if got := e.versions(d.id); got != "approved" {
		t.Errorf("photos %q", got)
	}
	shown := e.shownID(owner, restA, d.id)
	texts := e.texts(d.id)

	// The text was changed since it was read: neither is saved.
	code, p := e.saveDish(owner, restA, d, d.save("Rava Dosa", restaurantPhoto(shown, e.asset(restA))))
	if code != http.StatusConflict || p.Code != "version_conflict" {
		t.Errorf("a stale text: %d %v", code, p)
	}
	// The photo was changed since it was read: neither is saved.
	var current string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, d.id).Scan(&current); err != nil {
		t.Fatal(err)
	}
	d.approved = &current
	code, p = e.saveDish(owner, restA, d, d.save("Rava Dosa", restaurantPhoto(nil, e.asset(restA))))
	if code != http.StatusConflict || p.Code != "photo_changed" || fmt.Sprint(p.Errors) != "map[photo.replaces:changed]" {
		t.Errorf("a stale photo: %d %v", code, p)
	}
	if e.texts(d.id) != texts || e.versions(d.id) != "approved" {
		t.Errorf("a refused save wrote: %q %q", e.texts(d.id), e.versions(d.id))
	}

	// The fields of a refused photo carry the prefix of the request body.
	photo := restaurantPhoto(shown, e.asset(restA))
	delete(photo, "confirmed")
	code, p = e.saveDish(owner, restA, d, d.save("Rava Dosa", photo))
	if code != http.StatusUnprocessableEntity || fmt.Sprint(p.Errors) != "map[photo.confirmed:required]" {
		t.Errorf("without the tick: %d %v", code, p)
	}
	code, p = e.saveDish(owner, restA, d, d.save("Rava Dosa", restaurantPhoto(shown, e.asset(restB))))
	if code != http.StatusUnprocessableEntity || fmt.Sprint(p.Errors) != "map[photo.asset_id:not_ready]" {
		t.Errorf("another restaurant's file: %d %v", code, p)
	}
	admin := e.team("menuly_admin")
	bad := teamPhoto(shown, e.asset(restA))
	bad["source"], bad["checklist"] = "ai_generated", aiPoints
	code, p = e.saveDish(admin, restA, d, d.save("Rava Dosa", bad))
	if code != http.StatusConflict || p.Code != "photo_original_exists" || fmt.Sprint(p.Errors) != "map[photo.item_id:photo_original_exists]" {
		t.Errorf("an AI image over an original: %d %v", code, p)
	}
	delete(bad, "source")
	code, p = e.saveDish(admin, restA, d, d.save("Rava Dosa", bad))
	if code != http.StatusUnprocessableEntity || fmt.Sprint(p.Errors) != "map[photo.source:required]" {
		t.Errorf("without a source: %d %v", code, p)
	}
	if e.texts(d.id) != texts || e.versions(d.id) != "approved" {
		t.Errorf("a refused save wrote: %q %q", e.texts(d.id), e.versions(d.id))
	}

	// The team after onboarding: text and photo on one request, one email.
	e.endOnboarding(restA)
	e.asked(admin, restA)
	photo = teamPhoto(shown, e.asset(restA))
	photo["original_asset_id"] = e.asset(restA)
	if code, p := e.saveDish(admin, restA, d, d.save("Rava Dosa", photo)); code != http.StatusOK {
		t.Fatalf("the team's save: %d %v", code, p)
	}
	if got := e.versions(d.id); got != "superseded,approved" {
		t.Errorf("photos %q", got)
	}
	if n := e.count(`SELECT count(*) FROM team_changes WHERE subject_id = $1 AND kind IN ('text', 'photo')`, d.id); n != 2 || e.emails() != 1 {
		t.Errorf("%d notices and %d emails, want 2 and 1", n, e.emails())
	}
}

func TestDishSaveWithPhotoOnly(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	admin := e.team("menuly_admin")

	approved := e.dish(owner, restA, "Masala Dosa")
	code, p := e.saveDish(owner, restA, approved, approved.save("Masala Dosa", restaurantPhoto(nil, e.asset(restA))))
	if code != http.StatusOK || e.texts(approved.id) != "approved:Masala Dosa" || e.versions(approved.id) != "approved" {
		t.Errorf("approved text: %d %v, %q %q", code, p, e.texts(approved.id), e.versions(approved.id))
	}

	draft := e.dish(admin, restA, "Idli")
	code, p = e.saveDish(admin, restA, draft, draft.save("Idli", teamPhoto(nil, e.asset(restA))))
	if code != http.StatusOK || e.texts(draft.id) != "draft:Idli" || e.versions(draft.id) != "waiting" {
		t.Errorf("a draft: %d %v, %q %q", code, p, e.texts(draft.id), e.versions(draft.id))
	}

	// Sent back: the team's photo leaves the text and what was asked of it.
	sentBack := e.dish(admin, restA, "Vada")
	e.exec(`UPDATE menu_item_revisions SET state = 'changes_requested', review_comment = 'Spell it out' WHERE id = $1`, *sentBack.draft)
	code, p = e.saveDish(admin, restA, sentBack, sentBack.save("Vada", teamPhoto(nil, e.asset(restA))))
	if code != http.StatusOK || e.texts(sentBack.id) != "changes_requested:Vada" || e.versions(sentBack.id) != "waiting" {
		t.Errorf("sent back: %d %v, %q %q", code, p, e.texts(sentBack.id), e.versions(sentBack.id))
	}
	if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND review_comment = 'Spell it out'`, sentBack.id); n != 1 {
		t.Error("the comment on the version sent back is gone")
	}

	// Waiting, in no request: a Save that revised it would make it a draft again.
	waiting := e.dish(admin, restA, "Upma")
	e.exec(`UPDATE menu_item_revisions SET state = 'awaiting_approval', submitted_at = now() WHERE id = $1`, *waiting.draft)
	code, p = e.saveDish(admin, restA, waiting, waiting.save("Upma", teamPhoto(nil, e.asset(restA))))
	if code != http.StatusOK || e.texts(waiting.id) != "awaiting_approval:Upma" || e.versions(waiting.id) != "waiting" {
		t.Errorf("waiting: %d %v, %q %q", code, p, e.texts(waiting.id), e.versions(waiting.id))
	}

	// After onboarding the photo alone is told and emailed to the Owner.
	e.endOnboarding(restA)
	e.asked(admin, restA)
	shown := e.shownID(admin, restA, approved.id)
	if code, p = e.saveDish(admin, restA, approved, approved.save("Masala Dosa", teamPhoto(shown, e.asset(restA)))); code != http.StatusOK {
		t.Fatalf("the team's photo alone: %d %v", code, p)
	}
	if e.texts(approved.id) != "approved:Masala Dosa" || e.emails() != 1 ||
		e.count(`SELECT count(*) FROM team_changes WHERE kind = 'photo'`) != 1 || e.count(`SELECT count(*) FROM team_changes`) != 1 {
		t.Errorf("%q, %d emails", e.texts(approved.id), e.emails())
	}
}

func TestCreateDishWithPhoto(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	admin := e.team("menuly_admin")
	cat := e.category(owner, restA)

	create := func(c *client, name string, photo map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		body := newDish(cat, name)
		body["photo"] = photo
		return e.send(c, http.MethodPost, pathOf(c, restA, "/items"), body)
	}
	for name, c := range map[string]struct {
		who   *client
		photo map[string]any
		state string
	}{
		"Masala Dosa": {owner, restaurantPhoto(nil, e.asset(restA)), "approved"},
		"Idli":        {admin, teamPhoto(nil, e.asset(restA)), "waiting"},
	} {
		rec := create(c.who, name, c.photo)
		expect(t, name, rec, http.StatusCreated, "")
		body := decode(t, rec)
		id := uuid.MustParse(body["id"].(string))
		p, _ := body["photo"].(map[string]any)
		if p == nil || p["state"] != c.state || p["id"] != e.shownID(owner, restA, id) || e.versions(id) != c.state {
			t.Errorf("%s: answered photo %v, stored %q", name, p, e.versions(id))
		}
	}
	rec := create(owner, "Vada", restaurantPhoto(nil, uuid.New()))
	expectFields(t, "a file that is not there", rec, http.StatusUnprocessableEntity, "validation", map[string]string{"photo.asset_id": "not_ready"})
	rec = create(owner, "Vada", restaurantPhoto(uuid.New(), e.asset(restA)))
	expectFields(t, "replaces on a new dish", rec, http.StatusConflict, "photo_changed", map[string]string{"photo.replaces": "changed"})
	if n := e.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restA); n != 2 {
		t.Errorf("%d dishes, want 2: a refused photo adds no dish", n)
	}
}

// TestTeamCreatesDishWithPhotoAfterOnboarding: it needs the restaurant's
// request, approves both and tells the Owner in one email.
func TestTeamCreatesDishWithPhotoAfterOnboarding(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	admin := e.team("menuly_admin")
	body := newDish(e.category(owner, restA), "Masala Dosa")
	body["photo"] = teamPhoto(nil, e.asset(restA))
	e.endOnboarding(restA)

	create := func() *httptest.ResponseRecorder {
		return e.send(admin, http.MethodPost, pathOf(admin, restA, "/items"), body)
	}
	expect(t, "without a request", create(), http.StatusConflict, "change_request_required")
	if n := e.count(`SELECT count(*) FROM menu_items`) + e.count(`SELECT count(*) FROM photo_versions`); n != 0 {
		t.Fatalf("a refused save wrote %d rows", n)
	}
	e.asked(admin, restA)
	rec := create()
	expect(t, "on a request", rec, http.StatusCreated, "")
	out := decode(t, rec)
	id := uuid.MustParse(out["id"].(string))
	if p, _ := out["photo"].(map[string]any); p == nil || p["state"] != "approved" || e.versions(id) != "approved" ||
		e.texts(id) != "approved:Masala Dosa" {
		t.Errorf("answered photo %v, stored %q and %q", out["photo"], e.versions(id), e.texts(id))
	}
	if n := e.count(`SELECT count(*) FROM team_changes WHERE subject_id = $1 AND kind IN ('structure', 'photo')
		AND change_request_id = $2`, id, admin.request); n != 2 || e.emails() != 1 {
		t.Errorf("%d notices and %d emails, want 2 and 1", n, e.emails())
	}
}

func TestDishSaveWithoutPhotoLeavesIt(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	d := e.dish(owner, restA, "Masala Dosa")
	expect(t, "add", e.savePhotos(owner, restA, restaurantSave(change{item: d.id, asset: e.asset(restA)})), http.StatusNoContent, "")
	shown := e.shownID(owner, restA, d.id)

	body := d.save("Mysore Dosa", nil)
	body["photo"] = nil
	if code, p := e.saveDish(owner, restA, d, body); code != http.StatusOK {
		t.Fatalf("a null photo: %d %v", code, p)
	}
	if e.versions(d.id) != "approved" || e.shownID(owner, restA, d.id) != shown {
		t.Errorf("photos %q", e.versions(d.id))
	}
	// A photo that does not say which file is no removal.
	code, _ := e.saveDish(owner, restA, d, d.save("Rava Dosa", map[string]any{"replaces": shown}))
	if code != http.StatusBadRequest || e.versions(d.id) != "approved" {
		t.Errorf("without asset_id: %d, photos %q", code, e.versions(d.id))
	}
	var current string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, d.id).Scan(&current); err != nil {
		t.Fatal(err)
	}
	d.approved = &current
	if code, p := e.saveDish(owner, restA, d, d.save("Mysore Dosa", map[string]any{"replaces": shown, "asset_id": nil})); code != http.StatusOK {
		t.Fatalf("remove: %d %v", code, p)
	}
	if e.versions(d.id) != "superseded" || e.menuPhotos(owner, restA)[d.id] != nil {
		t.Errorf("after removing: %q", e.versions(d.id))
	}
}

func TestPhotoPermissions(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	d := e.dish(owner, restA, "Masala Dosa")
	// Edits and approves the menu, but no photo capability.
	textOnly := e.memberWith(restA, "dashboard.view", "catalog.item.create", "content.draft.edit", "content.approve")

	refused := func(name string, c *client, status int) {
		t.Helper()
		rec := e.savePhotos(c, restA, teamSave(change{item: d.id, asset: e.asset(restA)}))
		if rec.Code != status {
			t.Errorf("%s on …/photos: %d %s", name, rec.Code, rec.Body.String())
		}
		if code, p := e.saveDish(c, restA, d, d.save("Mysore Dosa", teamPhoto(nil, e.asset(restA)))); code != status {
			t.Errorf("%s on a dish Save: %d %v", name, code, p)
		}
		body := newDish(d.category, "Idli")
		body["photo"] = teamPhoto(nil, e.asset(restA))
		if rec := e.send(c, http.MethodPost, pathOf(c, restA, "/items"), body); rec.Code != status {
			t.Errorf("%s adding a dish: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	refused("Staff", e.member(restA, "staff"), http.StatusForbidden)
	refused("Support", e.team("support"), http.StatusForbidden)
	refused("Photographer", e.team("photographer"), http.StatusNotFound)
	refused("a role without photo capabilities", textOnly, http.StatusForbidden)
	// The capability of the route alone does not open …/photos.
	expect(t, "approve without upload and rights", e.savePhotos(e.memberWith(restA, "photos.approve"), restA,
		restaurantSave(change{item: d.id, asset: e.asset(restA)})), http.StatusForbidden, "forbidden_capability")
	// Nor does the team's upload without its rights record, on either way in.
	noRecord := e.teamWithout("menuly_admin", "restaurants.photos.rights_record")
	refused("a team role without the rights record", noRecord, http.StatusForbidden)
	if e.texts(d.id) != "approved:Masala Dosa" || e.versions(d.id) != "" || e.count(`SELECT count(*) FROM menu_items`) != 1 {
		t.Errorf("a refused save wrote: %q %q", e.texts(d.id), e.versions(d.id))
	}
	// The same person saves the text alone.
	if code, p := e.saveDish(textOnly, restA, d, d.save("Mysore Dosa", nil)); code != http.StatusOK {
		t.Errorf("text alone: %d %v", code, p)
	}

	// Another restaurant: neither its paths nor its dishes.
	other := e.member(restB, "owner")
	expect(t, "another restaurant's path", e.send(owner, http.MethodPost, appPath(restB, "/photos"),
		restaurantSave(change{item: d.id, asset: e.asset(restB)})), http.StatusNotFound, "not_found")
	expectFields(t, "another restaurant's dish", e.savePhotos(other, restB, restaurantSave(change{item: d.id, asset: e.asset(restB)})),
		http.StatusUnprocessableEntity, "validation", map[string]string{"photos[0].item_id": "item_unknown"})
	if e.versions(d.id) != "" {
		t.Errorf("photos %q", e.versions(d.id))
	}
}

func TestMenuShowsPhotoState(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	admin := e.team("menuly_admin")
	bare, approved, waiting, sentBack := e.dish(owner, restA, "Masala Dosa"), e.dish(owner, restA, "Idli"),
		e.dish(owner, restA, "Vada"), e.dish(owner, restA, "Upma")
	expect(t, "the Owner's", e.savePhotos(owner, restA, restaurantSave(change{item: approved.id, asset: e.asset(restA)},
		change{item: waiting.id, asset: e.asset(restA)})), http.StatusNoContent, "")
	// The team's waits over the approved one, and is the one shown.
	expect(t, "the team's", e.savePhotos(admin, restA, teamSave(
		change{item: waiting.id, replaces: e.shownID(admin, restA, waiting.id), asset: e.asset(restA)},
		change{item: sentBack.id, asset: e.asset(restA)})), http.StatusNoContent, "")
	e.exec(`UPDATE photo_versions SET state = 'changes_requested', review_comment = 'Too dark' WHERE item_id = $1`, sentBack.id)

	for name, c := range map[string]*client{"Owner": owner, "Manager": e.member(restA, "manager"), "Menuly Admin": admin,
		"Support": e.team("support")} {
		got := e.menuPhotos(c, restA)
		if got[bare.id] != nil {
			t.Errorf("%s: a dish without a photo: %v", name, got[bare.id])
		}
		for item, want := range map[uuid.UUID]struct {
			state   string
			comment any
		}{approved.id: {"approved", nil}, waiting.id: {"waiting", nil}, sentBack.id: {"changes_requested", "Too dark"}} {
			p := got[item]
			if p == nil || len(p) != 3 || p["state"] != want.state || p["comment"] != want.comment {
				t.Errorf("%s: photo %v, want %s %v", name, p, want.state, want.comment)
				continue
			}
			var latest string
			if err := e.d.Admin.QueryRow(context.Background(),
				`SELECT id FROM photo_versions WHERE item_id = $1 ORDER BY version_no DESC LIMIT 1`, item).Scan(&latest); err != nil {
				t.Fatal(err)
			}
			if p["id"] != latest {
				t.Errorf("%s: shows %v, want %s", name, p["id"], latest)
			}
		}
	}
}

func TestStaffMenuHasNoPhoto(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	d := e.dish(owner, restA, "Masala Dosa")
	expect(t, "add", e.savePhotos(owner, restA, restaurantSave(change{item: d.id, asset: e.asset(restA)})), http.StatusNoContent, "")
	got := e.menuPhotos(e.member(restA, "staff"), restA)
	if p, ok := got[d.id]; !ok || p != nil {
		t.Errorf("Staff read %v", got)
	}
}

func TestMenuNeverTellsTheSource(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	admin := e.team("menuly_admin")
	original, ai := e.dish(owner, restA, "Masala Dosa"), e.dish(owner, restA, "Idli")
	bodies := map[string]string{}
	expect(t, "the Owner's", e.savePhotos(owner, restA, restaurantSave(change{item: original.id, asset: e.asset(restA)})),
		http.StatusNoContent, "")
	photo := teamPhoto(nil, e.asset(restA))
	photo["source"], photo["checklist"] = "ai_generated", aiPoints
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/items/"+ai.id.String()+"/revisions"), ai.save("Idli", photo))
	expect(t, "an AI image", rec, http.StatusOK, "")
	bodies["a dish Save"] = rec.Body.String()
	body := newDish(ai.category, "Vada")
	body["photo"] = photo
	photo["asset_id"] = e.asset(restA)
	rec = e.send(admin, http.MethodPost, adminPath(restA, "/items"), body)
	expect(t, "a new dish", rec, http.StatusCreated, "")
	bodies["a new dish"] = rec.Body.String()
	for name, c := range map[string]*client{"the Owner's menu": owner, "the team's menu": admin} {
		rec := e.send(c, http.MethodGet, pathOf(c, restA, "/menu"), nil)
		expect(t, name, rec, http.StatusOK, "")
		bodies[name] = rec.Body.String()
	}
	// The approval of the menu, with the waiting AI images.
	expect(t, "send", e.send(admin, http.MethodPost, adminPath(restA, "/onboarding-approvals"), map[string]any{}), http.StatusCreated, "")
	for name, c := range map[string]*client{"the Owner's approval": owner, "the team's approval": admin} {
		rec := e.send(c, http.MethodGet, pathOf(c, restA, "/onboarding-approvals/current"), nil)
		expect(t, name, rec, http.StatusOK, "")
		bodies[name] = rec.Body.String()
		if !strings.Contains(bodies[name], `"photo":{"id":`) {
			t.Errorf("%s shows no photo: %s", name, bodies[name])
		}
	}
	for name, got := range bodies {
		for _, never := range []string{`"source"`, "ai_generated", "restaurant_original", "checklist"} {
			if strings.Contains(got, never) {
				t.Errorf("%s says %s: %s", name, never, got)
			}
		}
	}
}

func imagePath(c *client, rid uuid.UUID, version, width string) string {
	return pathOf(c, rid, "/photo-versions/"+version+"/image?w="+width)
}

func withStorage(t *testing.T) (*env, *media.S3) {
	t.Helper()
	storage := mediatest.New(t)
	return newEnvWith(t, func(*env) media.Storage { return storage }), storage
}

// link follows the answer of the picture path to the signed link.
func link(t *testing.T, name string, rec *httptest.ResponseRecorder) *url.URL {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("%s: %d %s", name, rec.Code, rec.Body.String())
	}
	u, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return u
}

// fetch reads a signed link as a browser does.
func fetch(t *testing.T, u *url.URL) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the link answers %d %v", res.StatusCode, err)
	}
	return string(body)
}

func TestImageRedirect(t *testing.T) {
	e, storage := withStorage(t)
	owner := e.member(restA, "owner")
	admin := e.team("menuly_admin")
	d := e.dish(owner, restA, "Masala Dosa")
	received, edited := e.asset(restA), e.asset(restA)
	for _, width := range []int{320, 640, 1280} {
		for _, asset := range []uuid.UUID{received, edited} {
			key := renditionKey(restA, asset, width, "webp")
			if err := storage.Put(t.Context(), key, "image/webp", strings.NewReader("a made-up picture "+key)); err != nil {
				t.Fatal(err)
			}
		}
	}
	photo := teamPhoto(nil, edited)
	photo["original_asset_id"] = received
	if code, p := e.saveDish(admin, restA, d, d.save("Masala Dosa", photo)); code != http.StatusOK {
		t.Fatalf("save: %d %v", code, p)
	}
	version := e.shownID(owner, restA, d.id)

	// The edited picture is the one shown; the link lasts 15 minutes.
	for name, c := range map[string]*client{"Owner": owner, "Manager": e.member(restA, "manager"), "Menuly Admin": admin,
		"Support": e.team("support")} {
		for _, width := range []int{320, 640, 1280} {
			rec := e.send(c, http.MethodGet, imagePath(c, restA, version, fmt.Sprint(width)), nil)
			u := link(t, name, rec)
			if got := rec.Header().Get("Cache-Control"); got != "private, max-age=600" {
				t.Errorf("%s: Cache-Control %q", name, got)
			}
			if u.Query().Get("X-Amz-Expires") != "900" {
				t.Errorf("%s: a link of %s seconds", name, u.Query().Get("X-Amz-Expires"))
			}
			if got, want := fetch(t, u), "a made-up picture "+renditionKey(restA, edited, width, "webp"); got != want {
				t.Errorf("%s at %d: the link reads %q", name, width, got)
			}
		}
	}

	other := e.member(restB, "owner")
	for name, c := range map[string]struct {
		who    *client
		path   string
		status int
	}{
		"Staff":                         {e.member(restA, "staff"), appPath(restA, "/photo-versions/"+version+"/image?w=320"), http.StatusForbidden},
		"Photographer":                  {e.team("photographer"), adminPath(restA, "/photo-versions/"+version+"/image?w=320"), http.StatusNotFound},
		"another restaurant, its path":  {other, appPath(restA, "/photo-versions/"+version+"/image?w=320"), http.StatusNotFound},
		"another restaurant, their own": {other, appPath(restB, "/photo-versions/"+version+"/image?w=320"), http.StatusNotFound},
		"the team, through another":     {admin, adminPath(restB, "/photo-versions/"+version+"/image?w=320"), http.StatusNotFound},
		"an unknown photo":              {owner, imagePath(owner, restA, uuid.NewString(), "320"), http.StatusNotFound},
		"not an ID":                     {owner, imagePath(owner, restA, "nonsense", "320"), http.StatusNotFound},
		"signed out":                    {nil, imagePath(owner, restA, version, "320"), http.StatusUnauthorized},
		"a width there is not":          {owner, imagePath(owner, restA, version, "999"), http.StatusUnprocessableEntity},
		"no width":                      {owner, imagePath(owner, restA, version, ""), http.StatusUnprocessableEntity},
		"a width written otherwise":     {owner, imagePath(owner, restA, version, "0320"), http.StatusUnprocessableEntity},
	} {
		req, rec := e.call(c.who, http.MethodGet, c.path, nil)
		if rec.Code != c.status || rec.Header().Get("Location") != "" {
			t.Errorf("%s: %d %s, want %d and no link", name, rec.Code, rec.Body.String(), c.status)
			continue
		}
		openapitest.Check(t, req, rec)
	}

	// A file without small pictures has nothing to show.
	e.exec(`DELETE FROM media_renditions WHERE asset_id = $1`, edited)
	expect(t, "no small pictures", e.send(owner, http.MethodGet, imagePath(owner, restA, version, "320"), nil),
		http.StatusNotFound, "not_found")
}

// stamped is a storage whose links say the moment they were made: the real
// signer has no clock to move.
type stamped struct {
	media.Storage
	now func() time.Time
}

func (s stamped) PresignView(_ context.Context, key string, ttl time.Duration) (string, error) {
	return fmt.Sprintf("https://storage.test/%s?at=%d&ttl=%d", key, s.now().Unix(), int(ttl.Seconds())), nil
}

func TestImageStillWorksLater(t *testing.T) {
	e := newEnvWith(t, func(e *env) media.Storage { return stamped{now: e.now} })
	owner := e.member(restA, "owner")
	d := e.dish(owner, restA, "Masala Dosa")
	expect(t, "add", e.savePhotos(owner, restA, restaurantSave(change{item: d.id, asset: e.asset(restA)})), http.StatusNoContent, "")
	// The page holds the path, not the link.
	path := imagePath(owner, restA, e.shownID(owner, restA, d.id), "640")
	first := link(t, "at once", e.send(owner, http.MethodGet, path, nil))
	e.ahead = time.Hour
	later := link(t, "an hour later", e.send(owner, http.MethodGet, path, nil))
	a, b := first.Query().Get("at"), later.Query().Get("at")
	if first.String() == later.String() || a >= b || later.Query().Get("ttl") != "900" {
		t.Errorf("links %s and %s", first, later)
	}
}

func TestNoLinkInLogs(t *testing.T) {
	e, storage := withStorage(t)
	owner := e.member(restA, "owner")
	d := e.dish(owner, restA, "Masala Dosa")
	asset := e.asset(restA)
	if err := storage.Put(t.Context(), renditionKey(restA, asset, 320, "webp"), "image/webp", strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	expect(t, "add", e.savePhotos(owner, restA, restaurantSave(change{item: d.id, asset: asset})), http.StatusNoContent, "")
	version := e.shownID(owner, restA, d.id)
	u := link(t, "picture", e.send(owner, http.MethodGet, imagePath(owner, restA, version, "320"), nil))
	expect(t, "stale", e.savePhotos(owner, restA, restaurantSave(change{item: d.id, asset: asset})), http.StatusConflict, "photo_changed")
	got := e.logs.String()
	if !strings.Contains(got, "photo-versions") {
		t.Fatalf("the requests are not in the log, so it says nothing:\n%s", got)
	}
	for _, never := range []string{u.Query().Get("X-Amz-Signature"), "X-Amz", "media/renditions", "media/originals", "Masala Dosa"} {
		if strings.Contains(got, never) {
			t.Errorf("%q in the log:\n%s", never, got)
		}
	}
}
