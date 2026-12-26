package teamchange_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func sqlState(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

func requestsPath(rid uuid.UUID) string {
	return "/api/admin/restaurants/" + rid.String() + "/change-requests"
}

func requestBody(over map[string]any) map[string]any {
	m := map[string]any{"asked_by": "The Owner", "asked_via": "whatsapp",
		"asked_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), "note": "Asked to change the price of Masala Dosa"}
	for k, v := range over {
		m[k] = v
	}
	return m
}

type requestJSON struct {
	ID            uuid.UUID `json:"id"`
	AskedBy       string    `json:"asked_by"`
	AskedVia      string    `json:"asked_via"`
	Note          string    `json:"note"`
	HasScreenshot bool      `json:"has_screenshot"`
}

func TestChangeRequestRecordedAndListed(t *testing.T) {
	e := newEnv(t)
	admin := e.login(e.internal("menuly_admin"))
	support := e.login(e.internal("support"))
	rec := e.send(admin, http.MethodPost, requestsPath(restA), requestBody(nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("record: %d %s", rec.Code, rec.Body.String())
	}
	var created requestJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.AskedBy != "The Owner" {
		t.Fatalf("created %+v %v", created, err)
	}
	list := func(c *client) []requestJSON {
		t.Helper()
		rec := e.send(c, http.MethodGet, requestsPath(restA)+"/current", nil)
		var out struct {
			Requests []requestJSON `json:"change_requests"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
		}
		return out.Requests
	}
	if got := list(admin); len(got) != 1 || got[0].ID != created.ID {
		t.Fatalf("own requests = %+v", got)
	}
	// Somebody else's request is not offered.
	if got := list(support); len(got) != 0 {
		t.Fatalf("another person's requests = %+v", got)
	}
}

func TestChangeRequestValidation(t *testing.T) {
	e := newEnv(t)
	admin := e.login(e.internal("menuly_admin"))
	for name, c := range map[string]struct {
		over  map[string]any
		field string
	}{
		"no name":         {map[string]any{"asked_by": "  "}, "asked_by"},
		"long name":       {map[string]any{"asked_by": strings.Repeat("a", 101)}, "asked_by"},
		"invisible text":  {map[string]any{"asked_by": "Owner\u202e"}, "asked_by"},
		"unknown way":     {map[string]any{"asked_via": "letter"}, "asked_via"},
		"in the future":   {map[string]any{"asked_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, "asked_at"},
		"no note":         {map[string]any{"note": ""}, "note"},
		"note too long":   {map[string]any{"note": strings.Repeat("a", 2001)}, "note"},
		"note line break": {map[string]any{"note": "one\ntwo"}, "note"},
	} {
		rec := e.send(admin, http.MethodPost, requestsPath(restA), requestBody(c.over))
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"`+c.field+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := e.send(admin, http.MethodPost, requestsPath(restA), requestBody(map[string]any{"asked_at": "yesterday"})); rec.Code != http.StatusBadRequest {
		t.Errorf("not a time: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM change_requests`); n != 0 {
		t.Errorf("%d rows written", n)
	}
}

func TestRequestEventHasNoPersonalData(t *testing.T) {
	e := newEnv(t)
	admin := e.login(e.internal("menuly_admin"))
	if rec := e.send(admin, http.MethodPost, requestsPath(restA), requestBody(nil)); rec.Code != http.StatusCreated {
		t.Fatalf("record: %d", rec.Code)
	}
	var payload string
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT payload::text FROM audit_logs WHERE event_name = 'change_request.recorded'`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if payload != `{"asked_via": "whatsapp", "has_screenshot": false}` {
		t.Errorf("payload = %s", payload)
	}
	// With a screenshot the event says only that there is one: no upload ID,
	// no link.
	shot := e.upload(restA, "change_request_proof", "valid")
	id := e.record(admin, requestBody(map[string]any{"screenshot_asset_id": shot})).ID
	if err := e.d.Admin.QueryRow(t.Context(), `SELECT payload::text FROM audit_logs
WHERE event_name = 'change_request.recorded' AND target_id = $1`, id).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if payload != `{"asked_via": "whatsapp", "has_screenshot": true}` {
		t.Errorf("payload with a screenshot = %s", payload)
	}
}

func TestChangeRequestPermissionsAndIsolation(t *testing.T) {
	e := newEnv(t)
	for role, want := range map[string]int{
		"platform_owner": http.StatusCreated, "menuly_admin": http.StatusCreated, "support": http.StatusCreated,
		// The Photographer does not see restaurants.
		"photographer": http.StatusNotFound,
	} {
		rec := e.send(e.login(e.internal(role)), http.MethodPost, requestsPath(restA), requestBody(nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", role, rec.Code, want)
		}
	}
	admin := e.login(e.internal("menuly_admin"))
	if rec := e.send(admin, http.MethodPost, requestsPath(uuid.New()), requestBody(nil)); rec.Code != http.StatusNotFound {
		t.Errorf("unknown restaurant: %d", rec.Code)
	}
	if rec := e.send(admin, http.MethodGet, requestsPath(restB)+"/current", nil); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != `{"change_requests":[]}` {
		t.Errorf("another restaurant sees requests: %d %s", rec.Code, rec.Body.String())
	}
}
