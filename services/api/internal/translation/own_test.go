package translation_test

// The translations an Owner or Manager writes themselves (D-202): live at
// once, in the picked languages, for the approved English.

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// publishMenu makes the menu of rid live: onboarding ended and a first version.
func (x *lhx) publishMenu(rid uuid.UUID) {
	x.t.Helper()
	x.endOnboarding(rid)
	x.exec(`INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes) VALUES ($1, 1, 'first', $2, '{}')`, rid, x.owner)
}

func (x *lhx) count(sql string, args ...any) int {
	x.t.Helper()
	var n int
	if err := x.d.Admin.QueryRow(x.t.Context(), sql, args...).Scan(&n); err != nil {
		x.t.Fatal(err)
	}
	return n
}

func (x *lhx) versions(rid uuid.UUID) int {
	return x.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, rid)
}

func (x *lhx) sheetOf(c client, rid uuid.UUID) (out translation.Sheet) {
	x.t.Helper()
	rec := x.send(c, http.MethodGet, appPath(rid, "/translations/kn"), nil)
	expect(x.t, "sheet", rec, http.StatusOK, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		x.t.Fatal(err)
	}
	return out
}

// rowOf is the sheet's row of the subject id.
func rowOf(t *testing.T, sheet translation.Sheet, id uuid.UUID) translation.Row {
	t.Helper()
	for _, r := range sheet.Rows {
		if r.SubjectID != nil && *r.SubjectID == id {
			return r
		}
	}
	t.Fatalf("no row of %s", id)
	return translation.Row{}
}

// ownSave is a save of text for the row as the sheet of the restaurant shows it.
func ownSave(r translation.Row, text translation.Text) map[string]any {
	body := map[string]any{"subject_type": r.SubjectType, "subject_id": r.SubjectID, "source_sha256": hexOf(r.SourceSHA256), "version": 0,
		"name": text.Name, "description": text.Description, "portion": text.Portion, "ingredients": []string{}}
	if r.Open != nil {
		body["open_id"], body["version"] = r.Open.ID, r.Open.Version
	}
	return body
}

// ownWrite saves text for the subject id as the sheet shows it.
func (x *lhx) ownWrite(c client, rid, id uuid.UUID, text translation.Text) translation.Translation {
	x.t.Helper()
	rec := x.send(c, http.MethodPut, appPath(rid, "/translations/kn"), ownSave(rowOf(x.t, x.sheetOf(c, rid), id), text))
	expect(x.t, "save", rec, http.StatusOK, "")
	var out translation.Translation
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		x.t.Fatal(err)
	}
	return out
}

func stillCorrect(r translation.Row) map[string]any {
	return batchBody(map[string]any{"id": r.Live.ID, "content_sha256": hexOf(r.Live.ContentSHA256), "source_sha256": hexOf(r.SourceSHA256)})
}

func TestRestaurantSaveIsLive(t *testing.T) {
	x := newLhx(t)
	manager := x.as("manager")
	saved := x.ownWrite(manager, x.a, x.item[x.a], dosaKN)
	if saved.State != translation.StateApproved {
		t.Errorf("state %s", saved.State)
	}
	if n := x.count(`SELECT count(*) FROM approvals WHERE target_id = $1 AND approver_capacity = 'restaurant_approver'
		AND approver_user_id = $2`, saved.ID, x.users["manager"]); n != 1 {
		t.Errorf("%d approvals by the restaurant", n)
	}
	if n := x.versions(x.a); n != 0 {
		t.Errorf("%d versions before publication", n)
	}
	x.publishMenu(x.a)
	x.ownWrite(x.as("owner"), x.a, x.cat[x.a], mealKN)
	if n := x.versions(x.a); n != 2 {
		t.Errorf("%d versions after a save on the live menu, want 2", n)
	}
	if n := x.count(`SELECT count(*) FROM team_changes`); n != 0 {
		t.Errorf("%d notices", n)
	}
}

func TestRestaurantOnlyPickedLanguages(t *testing.T) {
	x := newLhx(t)
	x.pick(x.a, "en", "ta")
	owner := x.as("owner")
	body := x.saveBody(x.a, itemSub(x.item[x.a]), dosaKN)
	missing := batchBody(entry(uuid.New(), [32]byte{}))
	still := batchBody(map[string]any{"id": uuid.New(), "content_sha256": hexOf([32]byte{}), "source_sha256": hexOf([32]byte{})})
	for _, when := range []string{"before publication", "after publication"} {
		expect(t, "save "+when, x.send(owner, http.MethodPut, appPath(x.a, "/translations/kn"), body), http.StatusConflict, "language_not_picked")
		expect(t, "check "+when, x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/check"), missing), http.StatusConflict, "language_not_picked")
		expect(t, "confirm "+when, x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/confirm"), still), http.StatusConflict, "language_not_picked")
		if when == "before publication" {
			x.publishMenu(x.a)
		}
	}
}

func TestRestaurantConfirmsOutdated(t *testing.T) {
	x := newLhx(t)
	owner := x.as("owner")
	first := x.ownWrite(owner, x.a, x.item[x.a], dosaKN)
	// The English changes before the first version: the test's catalog service
	// has no queue to render one.
	x.endOnboarding(x.a)
	english := func(name string) content.ItemContent { return x.validContent(content.ItemContent{NameEN: name}) }
	x.saveAndApprove(x.a, x.item[x.a], english("Ghee Dosa"))
	row := rowOf(t, x.sheetOf(owner, x.a), x.item[x.a])
	if row.Live == nil || row.Live.State != translation.StateOutdated {
		t.Fatalf("live %+v", row.Live)
	}
	x.saveAndApprove(x.a, x.item[x.a], english("Paper Dosa"))
	expect(t, "confirm for the English before", x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/confirm"), stillCorrect(row)),
		http.StatusConflict, "source_changed")
	row = rowOf(t, x.sheetOf(owner, x.a), x.item[x.a])
	x.publishMenu(x.a)
	before := x.versions(x.a)
	expect(t, "still correct", x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/confirm"), stillCorrect(row)), http.StatusNoContent, "")
	row = rowOf(t, x.sheetOf(owner, x.a), x.item[x.a])
	if row.Live == nil || row.Live.State != translation.StateApproved || row.Live.SourceChanged || row.Live.ID == first.ID || row.Open != nil {
		t.Errorf("live %+v, open %+v", row.Live, row.Open)
	}
	if n := x.versions(x.a); n != before+1 {
		t.Errorf("%d versions, want %d", n, before+1)
	}
}

func TestRestaurantTranslatesApprovedEnglish(t *testing.T) {
	x := newLhx(t)
	x.teamDraft(x.a, x.item[x.a], x.validContent(content.ItemContent{NameEN: "Ghee Roast"}))
	draftOnly := uuid.New()
	x.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 2, 'on_request')`, draftOnly, x.a, x.cat[x.a])
	x.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
		VALUES ($1, $2, $3, 1, 'Rava Dosa', decode(repeat('cd', 32), 'hex'), $4, 'draft')`, uuid.New(), x.a, draftOnly, x.staff)

	owner := x.as("owner")
	sheet := x.sheetOf(owner, x.a)
	if got := rowOf(t, sheet, x.item[x.a]).Source.Name; got != "Masala Dosa" {
		t.Errorf("the restaurant reads %q", got)
	}
	if sheet.WaitingForEnglish != 1 || len(sheet.Rows) != 2 {
		t.Errorf("waiting %d, %d rows", sheet.WaitingForEnglish, len(sheet.Rows))
	}
	x.ownWrite(owner, x.a, x.item[x.a], dosaKN)
	rec := x.send(owner, http.MethodGet, appPath(x.a, "/languages"), nil)
	expect(t, "languages", rec, http.StatusOK, "")
	var out struct {
		Languages []translation.Language `json:"languages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if kn := out.Languages[0]; kn.Locale != "kn" || kn.Total != 2 || kn.Approved != 1 || kn.Outdated != 0 {
		t.Errorf("kannada %+v", kn)
	}
}

func TestRestaurantTakesAnOpenDraft(t *testing.T) {
	x := newLhx(t)
	owner := x.as("owner")
	check := func(tr translation.Translation) map[string]any { return batchBody(entry(tr.ID, tr.ContentSHA256)) }

	drafted := x.draft(x.a, x.staff, itemSub(x.item[x.a]), nil, dosaKN)
	expect(t, "check of a team draft", x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/check"), check(drafted)), http.StatusNoContent, "")
	x.wantState("the checked draft", drafted.ID, translation.StateApproved)

	meal := x.draft(x.a, x.staff, categorySub(x.cat[x.a]), nil, mealKN)
	if saved := x.ownWrite(owner, x.a, x.cat[x.a], crispKN); saved.State != translation.StateApproved {
		t.Errorf("saved over %s: %+v", meal.ID, saved)
	}

	crisp := x.draft(x.a, x.staff, itemSub(x.item[x.a]), nil, crispKN)
	expect(t, "discard", x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/discard"), check(crisp)), http.StatusNoContent, "")
	x.wantState("the discarded draft", crisp.ID, translation.StateDiscarded)

	sent := x.checked(x.a, itemSub(x.item[x.a]), crispKN)
	x.sendDirectly(sent.ID)
	row := rowOf(t, x.sheetOf(owner, x.a), x.item[x.a])
	expect(t, "save over one in review", x.send(owner, http.MethodPut, appPath(x.a, "/translations/kn"), ownSave(row, dosaKN)),
		http.StatusConflict, "translation_locked")
	expect(t, "check of one in review", x.send(owner, http.MethodPost, appPath(x.a, "/translations/kn/check"), check(sent)),
		http.StatusConflict, "")
}

func TestRestaurantSaveIsComplete(t *testing.T) {
	x := newLhx(t)
	x.saveAndApprove(x.a, x.item[x.a], x.validContent(content.ItemContent{NameEN: "Masala Dosa", DescriptionEN: "Crisp, with potato."}))
	owner := x.as("owner")
	row := rowOf(t, x.sheetOf(owner, x.a), x.item[x.a])
	rec := x.send(owner, http.MethodPut, appPath(x.a, "/translations/kn"), ownSave(row, dosaKN))
	expect(t, "a name without its description", rec, http.StatusUnprocessableEntity, "")
	if !strings.Contains(rec.Body.String(), `"description"`) {
		t.Errorf("no field: %s", rec.Body.String())
	}
}

func TestRestaurantTranslationPermissions(t *testing.T) {
	x := newLhx(t)
	theirs := x.draft(x.b, x.staff, itemSub(x.item[x.b]), nil, dosaKN)
	body := batchBody(entry(theirs.ID, theirs.ContentSHA256))
	confirm := batchBody(map[string]any{"id": theirs.ID, "content_sha256": hexOf(theirs.ContentSHA256), "source_sha256": hexOf([32]byte{})})
	routes := []struct {
		method, tail string
		body         any
	}{
		{http.MethodGet, "/translations/kn", nil},
		{http.MethodPut, "/translations/kn", x.saveBody(x.b, itemSub(x.item[x.b]), dosaKN)},
		{http.MethodPost, "/translations/kn/check", body},
		{http.MethodPost, "/translations/kn/discard", body},
		{http.MethodPost, "/translations/kn/confirm", confirm},
	}
	for _, r := range routes {
		what := r.method + " " + r.tail
		expect(t, what+" as staff", x.send(x.as("staff"), r.method, appPath(x.a, r.tail), r.body), http.StatusForbidden, "forbidden_capability")
		expect(t, what+" of another restaurant", x.send(x.as("owner"), r.method, appPath(x.b, r.tail), r.body), http.StatusNotFound, "")
		// B's subject or row through A's own path.
		if r.body != nil {
			expect(t, what+" with B's row", x.send(x.as("owner"), r.method, appPath(x.a, r.tail), r.body), http.StatusNotFound, "not_found")
		}
	}
	x.wantState("B's row", theirs.ID, translation.StateDraft)
}
