package teamchange_test

// The screenshot of a request (D-144): private evidence, attached once it has
// passed the check and opened only by those who may record requests.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
)

// pictureKey is where the check puts the picture of a screenshot.
func pictureKey(rid, asset uuid.UUID) string {
	return "media/evidence/" + rid.String() + "/" + asset.String() + ".jpg"
}

// upload adds an upload of rid as the check leaves it: a valid one has its
// picture.
func (e *env) upload(rid uuid.UUID, purpose, state string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, sha256, validation_state, uploaded_by)
VALUES ($1, $2, $3, 'menuly-test', $4, $5, $6, $7)`,
		id, rid, purpose, "media/originals/"+id.String(), make([]byte, 32), state, e.internal("menuly_admin"))
	if state == "valid" {
		e.exec(`INSERT INTO media_pages (restaurant_id, asset_id, page_no, storage_key, width, height)
VALUES ($1, $2, 1, $3, 40, 80)`, rid, id, pictureKey(rid, id))
	}
	return id
}

// record stores a request of restaurant A and returns it.
func (e *env) record(c *client, body map[string]any) requestJSON {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, requestsPath(restA), body)
	var out requestJSON
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		e.t.Fatalf("record: %d %s", rec.Code, rec.Body.String())
	}
	return out
}

// fieldErrors is the errors of a refused body.
func fieldErrors(t *testing.T, body []byte) map[string]string {
	t.Helper()
	var out struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%v in %s", err, body)
	}
	return out.Errors
}

func TestRequestNeedsNoteOrScreenshot(t *testing.T) {
	e := newEnv(t)
	admin := e.login(e.internal("menuly_admin"))
	shot := e.upload(restA, "change_request_proof", "valid")
	without := func(over map[string]any) map[string]any {
		m := requestBody(over)
		delete(m, "note")
		return m
	}
	for name, body := range map[string]map[string]any{
		"neither":                  without(nil),
		"empty note":               requestBody(map[string]any{"note": ""}),
		"blank note, no picture":   requestBody(map[string]any{"note": "  ", "screenshot_asset_id": nil}),
		"a null screenshot, alone": without(map[string]any{"screenshot_asset_id": nil}),
	} {
		rec := e.send(admin, http.MethodPost, requestsPath(restA), body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
			continue
		}
		if errs := fieldErrors(t, rec.Body.Bytes()); len(errs) != 1 || errs["note"] != "required" {
			t.Errorf("%s: errors %v, want note required", name, errs)
		}
	}
	// A screenshot does not excuse a note that is too long.
	rec := e.send(admin, http.MethodPost, requestsPath(restA),
		requestBody(map[string]any{"note": strings.Repeat("a", 2001), "screenshot_asset_id": shot}))
	if errs := fieldErrors(t, rec.Body.Bytes()); rec.Code != http.StatusUnprocessableEntity || len(errs) != 1 || errs["note"] != "invalid" {
		t.Errorf("an over-long note with a screenshot: %d %s", rec.Code, rec.Body.String())
	}
	if n := e.count(`SELECT count(*) FROM change_requests`); n != 0 {
		t.Fatalf("%d rows written by refused requests", n)
	}

	for name, c := range map[string]struct {
		body map[string]any
		note string
		shot bool
	}{
		"note alone":                {requestBody(nil), "Asked to change the price of Masala Dosa", false},
		"note, a null screenshot":   {requestBody(map[string]any{"screenshot_asset_id": nil}), "Asked to change the price of Masala Dosa", false},
		"screenshot alone":          {without(map[string]any{"screenshot_asset_id": shot}), "", true},
		"screenshot, an empty note": {requestBody(map[string]any{"note": " ", "screenshot_asset_id": shot}), "", true},
		"a note and a screenshot":   {requestBody(map[string]any{"screenshot_asset_id": shot}), "Asked to change the price of Masala Dosa", true},
	} {
		got := e.record(admin, c.body)
		if got.Note != c.note || got.HasScreenshot != c.shot {
			t.Errorf("%s: answered %+v", name, got)
		}
		if n := e.count(`SELECT count(*) FROM change_requests WHERE id = $1 AND coalesce(note, '') = $2
AND (note IS NULL) = ($2 = '') AND screenshot_asset_id IS NOT DISTINCT FROM $3`,
			got.ID, c.note, uuid.NullUUID{UUID: shot, Valid: c.shot}); n != 1 {
			t.Errorf("%s: not stored as sent", name)
		}
	}
	// The list of one's own requests says the same.
	rec = e.send(admin, http.MethodGet, requestsPath(restA)+"/current", nil)
	var list struct {
		Requests []requestJSON `json:"change_requests"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Requests) != 5 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	with := 0
	for _, r := range list.Requests {
		if r.HasScreenshot {
			with++
		}
	}
	if with != 3 {
		t.Errorf("%d listed requests have a screenshot, want 3", with)
	}
}

func TestScreenshotMustBeChecked(t *testing.T) {
	e := newEnv(t)
	admin := e.login(e.internal("menuly_admin"))
	for name, asset := range map[string]uuid.UUID{
		"not checked yet":      e.upload(restA, "change_request_proof", "pending"),
		"refused":              e.upload(restA, "change_request_proof", "rejected"),
		"a dish photo":         e.upload(restA, "dish_photo", "valid"),
		"a menu page":          e.upload(restA, "menu_source", "valid"),
		"another restaurant's": e.upload(restB, "change_request_proof", "valid"),
		"unknown":              uuid.New(),
		"the zero ID":          uuid.Nil,
	} {
		rec := e.send(admin, http.MethodPost, requestsPath(restA), requestBody(map[string]any{"screenshot_asset_id": asset}))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
			continue
		}
		if errs := fieldErrors(t, rec.Body.Bytes()); len(errs) != 1 || errs["screenshot_asset_id"] != "not_ready" {
			t.Errorf("%s: errors %v, want screenshot_asset_id not_ready", name, errs)
		}
	}
	if n := e.count(`SELECT count(*) FROM change_requests`); n != 0 {
		t.Errorf("%d rows written", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'change_request.recorded'`); n != 0 {
		t.Errorf("%d events written", n)
	}
}

func TestScreenshotOpensForTheTeamOnly(t *testing.T) {
	storage := mediatest.New(t)
	e := newEnvWith(t, storage)
	admin := e.login(e.internal("menuly_admin"))
	shot := e.upload(restA, "change_request_proof", "valid")
	picture := "a made-up picture " + shot.String()
	if err := storage.Put(t.Context(), pictureKey(restA, shot), "image/jpeg", strings.NewReader(picture)); err != nil {
		t.Fatal(err)
	}
	with := e.record(admin, requestBody(map[string]any{"screenshot_asset_id": shot})).ID
	without := e.record(admin, requestBody(nil)).ID
	screenshotPath := func(rid uuid.UUID, request string) string {
		return requestsPath(rid) + "/" + request + "/screenshot/image"
	}

	// Anyone who may record requests opens it, not only who recorded it.
	for _, role := range []string{"support", "menuly_admin", "platform_owner"} {
		rec := e.send(e.login(e.internal(role)), http.MethodGet, screenshotPath(restA, with.String()), nil)
		if rec.Code != http.StatusFound {
			t.Fatalf("%s: %d %s", role, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
			t.Errorf("%s: Cache-Control %q", role, got)
		}
		link, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || link.Query().Get("X-Amz-Expires") != "900" {
			t.Fatalf("%s: not a link of 15 minutes: %v", role, err)
		}
		if got := fetch(t, link.String()); got != picture {
			t.Errorf("%s: the link reads %q", role, got)
		}
	}

	photographer := e.login(e.internal("photographer"))
	for name, c := range map[string]struct {
		who  *client
		path string
		want int
	}{
		"a Photographer":                 {photographer, screenshotPath(restA, with.String()), http.StatusNotFound},
		"signed out":                     {&client{}, screenshotPath(restA, with.String()), http.StatusUnauthorized},
		"through another restaurant":     {admin, screenshotPath(restB, with.String()), http.StatusNotFound},
		"an unknown restaurant":          {admin, screenshotPath(uuid.New(), with.String()), http.StatusNotFound},
		"an unknown request":             {admin, screenshotPath(restA, uuid.NewString()), http.StatusNotFound},
		"not an ID":                      {admin, screenshotPath(restA, "nonsense"), http.StatusNotFound},
		"a request without a screenshot": {admin, screenshotPath(restA, without.String()), http.StatusNotFound},
	} {
		rec := e.send(c.who, http.MethodGet, c.path, nil)
		if rec.Code != c.want || rec.Header().Get("Location") != "" {
			t.Errorf("%s: %d %s, want %d and no link", name, rec.Code, rec.Body.String(), c.want)
		}
	}
}

// fetch reads a signed link as a browser does.
func fetch(t *testing.T, link string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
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
