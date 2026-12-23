package translation_test

// The translation routes of the admin dashboard behind the API's real route
// table. Every response is checked against openapi.yaml.

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

func hexOf(h [32]byte) string { return hex.EncodeToString(h[:]) }

func (x *lhx) saveBody(rid uuid.UUID, s translation.Subject, text translation.Text) map[string]any {
	x.t.Helper()
	body := map[string]any{"subject_type": s.Type, "source_sha256": hexOf(x.sourceHash(rid, s)), "version": 0,
		"name": text.Name, "description": text.Description, "portion": text.Portion, "ingredients": []string{}}
	if s.Type == translation.SubjectLabel {
		body["label"] = s.Label
	} else {
		body["subject_id"] = s.ID
	}
	return body
}

func batchBody(entries ...map[string]any) map[string]any {
	if entries == nil {
		entries = []map[string]any{}
	}
	return map[string]any{"translations": entries}
}

func entry(id uuid.UUID, hash [32]byte) map[string]any {
	return map[string]any{"id": id, "content_sha256": hexOf(hash)}
}

func TestTranslationRoutesPermissionMatrix(t *testing.T) {
	x := newLhx(t)
	// An entry that names nothing: a holder of the capability reaches the
	// handler, which answers 404.
	missing := batchBody(entry(uuid.New(), [32]byte{}))
	confirm := batchBody(map[string]any{"id": uuid.New(), "content_sha256": hexOf([32]byte{}), "source_sha256": hexOf([32]byte{})})
	routes := []struct {
		method, tail string
		body         any
		holder       int
	}{
		{http.MethodGet, "/translations/kn", nil, 200},
		{http.MethodPut, "/translations/kn", x.saveBody(x.a, categorySub(x.cat[x.a]), mealKN), 200},
		{http.MethodPost, "/translations/kn/check", missing, 404},
		{http.MethodPost, "/translations/kn/discard", missing, 404},
		{http.MethodPost, "/translations/kn/confirm", confirm, 404},
	}
	checked := 0
	for i, r := range routes {
		for _, role := range []string{"platform_owner", "menuly_admin", "support", "photographer", "owner", "manager", "staff"} {
			status, code := r.holder, ""
			switch role {
			case "menuly_admin":
				if i == 1 { // the platform owner saved first
					status, code = 409, "version_conflict"
				}
			case "support":
				status, code = 403, "forbidden_capability"
			case "photographer", "owner", "manager", "staff":
				// Restaurant users are on the app host, where no admin route is.
				status, code = 404, ""
			}
			expect(t, r.method+" "+r.tail+" as "+role, x.send(x.as(role), r.method, adminPath(x.a, r.tail), r.body), status, code)
			checked++
		}
	}
	if checked != 35 {
		t.Errorf("%d pairs checked", checked)
	}
}

func TestForeignTranslationIsNotFound(t *testing.T) {
	x := newLhx(t)
	theirs := x.draft(x.b, x.staff, itemSub(x.item[x.b]), nil, dosaKN)
	admin := x.as("menuly_admin")
	body := batchBody(entry(theirs.ID, theirs.ContentSHA256))
	for _, tail := range []string{"/translations/kn/check", "/translations/kn/discard"} {
		expect(t, "B's row through A, "+tail, x.send(admin, http.MethodPost, adminPath(x.a, tail), body), http.StatusNotFound, "not_found")
	}
	confirm := batchBody(map[string]any{"id": theirs.ID, "content_sha256": hexOf(theirs.ContentSHA256), "source_sha256": hexOf([32]byte{})})
	expect(t, "B's row through A, confirm", x.send(admin, http.MethodPost, adminPath(x.a, "/translations/kn/confirm"), confirm),
		http.StatusNotFound, "not_found")
	save := x.saveBody(x.b, itemSub(x.item[x.b]), dosaKN)
	expect(t, "B's item through A", x.send(admin, http.MethodPut, adminPath(x.a, "/translations/kn"), save), http.StatusNotFound, "not_found")
	x.wantState("B's row", theirs.ID, translation.StateDraft)
	// The control: through B's own path it works.
	expect(t, "B's row through B", x.send(admin, http.MethodPost, adminPath(x.b, "/translations/kn/check"), body), http.StatusNoContent, "")
}

func TestTranslationRoutesOverHTTP(t *testing.T) {
	x := newLhx(t)
	admin, owner := x.as("menuly_admin"), x.as("platform_owner")
	path := func(tail string) string { return adminPath(x.a, "/translations/kn"+tail) }
	s := itemSub(x.item[x.a])

	body := x.saveBody(x.a, s, dosaKN)
	rec := x.send(owner, http.MethodPut, path(""), body)
	expect(t, "save", rec, http.StatusOK, "")
	var saved translation.Translation
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil || saved.State != "draft" || !saved.OnlyEditorIsMe {
		t.Fatalf("saved %s (%v)", rec.Body.String(), err)
	}
	expect(t, "save again without the row", x.send(admin, http.MethodPut, path(""), body), http.StatusConflict, "version_conflict")

	sheet := func() (out translation.Sheet) {
		rec := x.send(admin, http.MethodGet, path(""), nil)
		expect(t, "sheet", rec, http.StatusOK, "")
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	open := sheet().Rows[1].Open
	if open == nil || open.ID != saved.ID || open.OnlyEditorIsMe {
		t.Fatalf("another user's view %+v", open)
	}
	list := batchBody(entry(saved.ID, saved.ContentSHA256))
	expect(t, "check", x.send(admin, http.MethodPost, path("/check"), list), http.StatusNoContent, "")
	if err := x.migFx.approve(x.a, x.staff, []translation.Seen{{ID: saved.ID, SHA256: saved.ContentSHA256}}); err != nil {
		t.Fatal(err)
	}
	if live := sheet().Rows[1].Live; live == nil || live.State != "approved" {
		t.Errorf("live %+v", live)
	}
	expect(t, "check an approved row", x.send(admin, http.MethodPost, path("/check"), list), http.StatusConflict, "translation_state")

	wrong := x.saveBody(x.a, s, translation.Text{Name: "मसाला डोसा"})
	rec = x.send(admin, http.MethodPut, path(""), wrong)
	expect(t, "Hindi in the Kannada sheet", rec, http.StatusUnprocessableEntity, "validation")
	if !strings.Contains(rec.Body.String(), `"name":"wrong_script"`) {
		t.Errorf("body %s", rec.Body.String())
	}
	bad := batchBody(map[string]any{"id": saved.ID, "content_sha256": "zz"})
	expect(t, "a hash that is not one", x.send(admin, http.MethodPost, path("/check"), bad), http.StatusUnprocessableEntity, "validation")
	expect(t, "no entries", x.send(admin, http.MethodPost, path("/check"), batchBody()), http.StatusUnprocessableEntity, "validation")
	expect(t, "English", x.send(admin, http.MethodGet, adminPath(x.a, "/translations/en"), nil), http.StatusNotFound, "not_found")
	logs := x.logs.String()
	if !strings.Contains(logs, `"event":"edit.validation_failed"`) || !strings.Contains(logs, `"target_type":"translation"`) || strings.Contains(logs, "मसाला") {
		t.Errorf("logs %s", logs)
	}

	// A stale save of an open row is logged as a conflict.
	body = x.saveBody(x.a, s, dosaKN)
	rec = x.send(admin, http.MethodPut, path(""), body)
	expect(t, "a new draft", rec, http.StatusOK, "")
	expect(t, "stale", x.send(admin, http.MethodPut, path(""), body), http.StatusConflict, "version_conflict")
	if !strings.Contains(x.logs.String(), `"event":"edit.conflict_detected"`) {
		t.Error("the conflict was not logged")
	}
}

// After onboarding a save over HTTP names the recorded request and goes live.
func TestSaveWithRequestOverHTTP(t *testing.T) {
	x := newLhx(t)
	x.endOnboarding(x.a)
	admin := x.as("menuly_admin")
	path := adminPath(x.a, "/translations/kn")
	body := x.saveBody(x.a, categorySub(x.cat[x.a]), mealKN)
	expect(t, "without a request", x.send(admin, http.MethodPut, path, body), http.StatusConflict, "change_request_required")
	named := admin
	named.request = "not-a-request"
	expect(t, "a malformed request", x.send(named, http.MethodPut, path, body), http.StatusConflict, "change_request_invalid")
	rec := x.send(admin, http.MethodPost, adminPath(x.a, "/change-requests"), map[string]any{
		"asked_by": "The Owner", "asked_via": "phone", "asked_at": "2026-01-05T10:00:00Z", "note": "Asked on the phone."})
	expect(t, "record the request", rec, http.StatusCreated, "")
	admin.request = idOf(t, rec)
	rec = x.send(admin, http.MethodPut, path, body)
	expect(t, "with the request", rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"state":"approved"`) {
		t.Errorf("body %s", rec.Body.String())
	}
}

// A body that does not read is 400, and nothing of it reaches the log.
func TestMalformedBodyIsBadRequest(t *testing.T) {
	x := newLhx(t)
	admin := x.as("platform_owner")
	body := map[string]any{"zzsecret": "zzsecret"}
	for method, path := range map[string]string{
		http.MethodPut:  adminPath(x.a, "/translations/kn"),
		http.MethodPost: adminPath(x.a, "/translations/kn/check"),
	} {
		expect(t, method+" "+path, x.send(admin, method, path, body), http.StatusBadRequest, "invalid_request")
	}
	expect(t, "languages", x.send(admin, http.MethodPut, adminPath(x.a, "/languages"), body), http.StatusBadRequest, "invalid_request")
	expect(t, "vocabulary", x.send(admin, http.MethodPost, "/api/admin/vocabulary/kn/approve", body), http.StatusBadRequest, "invalid_request")
	if logs := x.logs.String(); strings.Contains(logs, "zzsecret") {
		t.Errorf("the body reached the log: %s", logs)
	}
}

func TestBatchLimit(t *testing.T) {
	x := newLhx(t)
	x.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order)
		SELECT gen_random_uuid(), $1, $2, 'Meals', n + 10 FROM generate_series(1, 301) n`, x.a, x.menu[x.a])
	hash := translation.SourceHash(translation.Text{Name: "Meals"})
	content := translation.ContentHash("kn", translation.SubjectCategory, hash, mealKN)
	x.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, category_id, source_sha256, name, origin, content_sha256, created_by, editors)
		SELECT gen_random_uuid(), restaurant_id, 'kn', 'category_name', id, $2, $3, 'human', $4, $5, ARRAY[$5]::uuid[] FROM menu_categories
		WHERE restaurant_id = $1 AND name_en = 'Meals'`, x.a, hash[:], mealKN.Name, content[:], x.staff)
	var all, longs []map[string]any
	rows, err := x.d.Admin.Query(t.Context(), `SELECT id FROM translations WHERE restaurant_id = $1 ORDER BY id`, x.a)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		all = append(all, entry(id, content))
		long := entry(id, content)
		long["source_sha256"] = hexOf(hash) // the longest form of an entry
		longs = append(longs, long)
	}
	if err := rows.Err(); err != nil || len(all) != 301 {
		t.Fatalf("%d rows (%v)", len(all), err)
	}
	admin := x.as("menuly_admin")
	path := adminPath(x.a, "/translations/kn/check")
	expect(t, "301", x.send(admin, http.MethodPost, path, batchBody(all...)), http.StatusUnprocessableEntity, "validation")
	// A list over the limit is one error, not one for each entry.
	junk := make([]map[string]any, 301)
	for i := range junk {
		junk[i] = map[string]any{}
	}
	rec := x.send(admin, http.MethodPost, path, batchBody(junk...))
	expect(t, "301 empty entries", rec, http.StatusUnprocessableEntity, "validation")
	if body := rec.Body.String(); !strings.Contains(body, `"translations":"count"`) || strings.Contains(body, "translations[0]") {
		t.Errorf("301 empty entries: %.300s", body)
	}
	if n := x.rowsOf(x.a, "checked"); n != 0 {
		t.Errorf("%d checked", n)
	}
	// The confirm route takes entries with both hashes; 300 of them fit its body.
	expect(t, "300 to confirm", x.send(admin, http.MethodPost, adminPath(x.a, "/translations/kn/confirm"), batchBody(longs[:300]...)),
		http.StatusConflict, "translation_state")
	expect(t, "300 to check", x.send(admin, http.MethodPost, path, batchBody(all[:300]...)), http.StatusNoContent, "")
	if n := x.rowsOf(x.a, "checked"); n != 300 {
		t.Errorf("%d checked", n)
	}
}
