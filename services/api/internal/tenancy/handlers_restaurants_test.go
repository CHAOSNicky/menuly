package tenancy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Admin and restaurant paths of the Task 4 endpoints.
const adminRestaurants = "/api/admin/restaurants"

func adminRestaurant(rest uuid.UUID) string { return adminRestaurants + "/" + rest.String() }

func restaurantPath(rest uuid.UUID) string { return "/api/restaurants/" + rest.String() }

// internalUserID is internalUser that also returns the user's ID.
func (e *memberEnv) internalUserID(role string) (uuid.UUID, *client) {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles[role])
	return u, e.session(u, "admin", true)
}

// internalUserWith adds an internal user whose only role is a test role with
// exactly the given capabilities.
func (e *memberEnv) internalUserWith(caps ...string) *client {
	e.t.Helper()
	e.n++
	role := uuid.New()
	e.exec(`INSERT INTO roles (id, key, scope, is_system, name) VALUES ($1, $2, 'internal', false, 'Test role')`,
		role, fmt.Sprintf("test_role_%d", e.n))
	for _, c := range caps {
		e.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, $2)`, role, c)
	}
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, role)
	return e.session(u, "admin", true)
}

// decode reads the JSON body of rec into a map.
func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", rec.Body.String(), err)
	}
	return m
}

// fieldErrors is the `errors` of a 422 answer.
func fieldErrors(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var p struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p.Errors
}

// restaurantEvents returns payload, actor kind and source app of each event of
// the restaurant, oldest first.
type eventRow struct {
	Payload map[string]any
	Actor   string
	Source  string
	Target  uuid.UUID
}

func (e *memberEnv) eventRows(name string, rest uuid.UUID) []eventRow {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT payload, actor_kind, source_app, coalesce(target_id, '00000000-0000-0000-0000-000000000000')
		 FROM audit_logs WHERE event_name = $1 AND restaurant_id = $2 ORDER BY occurred_at, event_id`, name, rest)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []eventRow
	for rows.Next() {
		var r eventRow
		if err := rows.Scan(&r.Payload, &r.Actor, &r.Source, &r.Target); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

type restaurantRow struct {
	Slug, Name, Kind string
	AssignedTo       *uuid.UUID
	CreatedBy        *uuid.UUID
	Version          int
}

func (e *memberEnv) restaurantRow(rest uuid.UUID) restaurantRow {
	e.t.Helper()
	var r restaurantRow
	err := e.d.Admin.QueryRow(context.Background(),
		`SELECT slug, display_name, kind, assigned_to, created_by, version FROM restaurants WHERE id = $1`, rest).
		Scan(&r.Slug, &r.Name, &r.Kind, &r.AssignedTo, &r.CreatedBy, &r.Version)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func idOf(t *testing.T, m map[string]any) uuid.UUID {
	t.Helper()
	s, _ := m["id"].(string)
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("no id in %v", m)
	}
	return id
}

func TestCreateRestaurant(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")

	rec := e.send(admin, http.MethodPost, adminRestaurants, map[string]any{
		"display_name": "Test Bistro", "slug": "  New-Bistro ", "kind": "pilot", "assigned_to": adminID,
		"profile": map[string]any{"phone": "+919876543210", "email": "hello@example.test", "pincode": "560001"},
	})
	expect(t, "create", rec, http.StatusCreated, "")
	body := decode(t, rec)
	rid := idOf(t, body)
	if body["slug"] != "new-bistro" || body["version"] != float64(1) {
		t.Errorf("created %v", body)
	}
	row := e.restaurantRow(rid)
	if row.Slug != "new-bistro" || row.Name != "Test Bistro" || row.Kind != "pilot" || row.Version != 1 {
		t.Errorf("stored %+v", row)
	}
	if row.CreatedBy == nil || *row.CreatedBy != adminID || row.AssignedTo == nil || *row.AssignedTo != adminID {
		t.Errorf("created_by %v, assigned_to %v, want the admin", row.CreatedBy, row.AssignedTo)
	}
	var phone, city string
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT phone, city FROM restaurant_profiles WHERE restaurant_id = $1`, rid).Scan(&phone, &city); err != nil {
		t.Fatal(err)
	}
	if phone != "+919876543210" || city != "Bengaluru" {
		t.Errorf("profile phone %q city %q", phone, city)
	}
	ev := e.eventRows("restaurant.created", rid)
	if len(ev) != 1 || ev[0].Payload["slug"] != "new-bistro" || ev[0].Payload["kind"] != "pilot" || ev[0].Actor != "internal" || ev[0].Source != "admin" {
		t.Errorf("restaurant.created: %+v", ev)
	}
	if ev := e.eventRows("restaurant.assignee_changed", rid); len(ev) != 0 {
		t.Errorf("a new restaurant's assignee is no change: %+v", ev)
	}
	// No contact value reaches an event or a log line.
	var leaked int
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_logs WHERE payload::text ~ '9876543210|hello@example'`).Scan(&leaked); err != nil || leaked != 0 {
		t.Errorf("contact values in %d events (err %v)", leaked, err)
	}
	if strings.Contains(e.logs.String(), "9876543210") || strings.Contains(e.logs.String(), "hello@example") {
		t.Error("a contact value reached the log")
	}

	// Defaults: kind test, no assignee, no profile given.
	rec = e.send(admin, http.MethodPost, adminRestaurants, map[string]any{"display_name": "Plain Cafe", "slug": "plain-cafe"})
	expect(t, "create with defaults", rec, http.StatusCreated, "")
	row = e.restaurantRow(idOf(t, decode(t, rec)))
	if row.Kind != "test" || row.AssignedTo != nil {
		t.Errorf("defaults: kind %q assignee %v", row.Kind, row.AssignedTo)
	}
}

func TestCreateRestaurantFieldErrors(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	photographerID, _ := e.internalUserID("photographer")
	disabledID, _ := e.internalUserID("menuly_admin")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabledID)
	restaurantUserID, _, _ := e.restaurantUser(restA, "manager")
	e.exec(`INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'bravo-old')`, restB)

	base := func(over map[string]any) map[string]any {
		m := map[string]any{"display_name": "Test Cafe", "slug": "test-cafe"}
		for k, v := range over {
			m[k] = v
		}
		return m
	}
	cases := []struct {
		name  string
		body  map[string]any
		field string
		code  string
	}{
		{"short slug", base(map[string]any{"slug": "ab"}), "slug", "slug_invalid"},
		{"double hyphen", base(map[string]any{"slug": "a--b"}), "slug", "slug_invalid"},
		{"reserved slug", base(map[string]any{"slug": "www"}), "slug", "slug_reserved"},
		{"reserved staging", base(map[string]any{"slug": "Staging"}), "slug", "slug_reserved"},
		{"current slug of another", base(map[string]any{"slug": "alpha"}), "slug", "slug_taken"},
		{"retired slug of another", base(map[string]any{"slug": "bravo-old"}), "slug", "slug_taken"},
		{"kind outside the four", base(map[string]any{"kind": "production"}), "kind", "kind_invalid"},
		{"empty display name", base(map[string]any{"display_name": "   "}), "display_name", "display_name_invalid"},
		{"long display name", base(map[string]any{"display_name": strings.Repeat("x", 121)}), "display_name", "display_name_invalid"},
		{"photographer as assignee", base(map[string]any{"assigned_to": photographerID}), "assigned_to", "assignee_invalid"},
		{"disabled assignee", base(map[string]any{"assigned_to": disabledID}), "assigned_to", "assignee_invalid"},
		{"restaurant user as assignee", base(map[string]any{"assigned_to": restaurantUserID}), "assigned_to", "assignee_invalid"},
		{"unknown assignee", base(map[string]any{"assigned_to": uuid.New()}), "assigned_to", "assignee_invalid"},
		{"bad phone", base(map[string]any{"profile": map[string]any{"phone": "+911234567890"}}), "phone", "invalid"},
	}
	for _, c := range cases {
		rec := e.send(admin, http.MethodPost, adminRestaurants, c.body)
		expect(t, c.name, rec, http.StatusUnprocessableEntity, "validation")
		if got := fieldErrors(t, rec)[c.field]; got != c.code {
			t.Errorf("%s: errors[%s] = %q, want %q (%s)", c.name, c.field, got, c.code, rec.Body.String())
		}
	}
	if n := e.count(`SELECT count(*) FROM restaurants`); n != 2 {
		t.Errorf("%d restaurants after refused creates, want the 2 seeded", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'restaurant.created'`); n != 0 {
		t.Errorf("%d restaurant.created events after refused creates", n)
	}
	// A body without the required fields, or with an unknown one, is malformed.
	for name, body := range map[string]map[string]any{
		"no slug":       {"display_name": "X Cafe"},
		"no name":       {"slug": "x-cafe"},
		"unknown field": {"display_name": "X Cafe", "slug": "x-cafe", "status": "active"},
	} {
		expect(t, name, e.send(admin, http.MethodPost, adminRestaurants, body), http.StatusBadRequest, "invalid_request")
	}
}

func TestOnlyCreatorsCreate(t *testing.T) {
	e := newMemberEnv(t)
	body := map[string]any{"display_name": "Test Cafe", "slug": "test-cafe"}
	for _, role := range []string{"support", "photographer"} {
		_, c := e.internalUserID(role)
		expect(t, role, e.send(c, http.MethodPost, adminRestaurants, body), http.StatusForbidden, "forbidden_capability")
	}
	// Creating needs the right to set a slug as well (doc 04 §6.1).
	c := e.internalUserWith("restaurants.create")
	expect(t, "create without the slug capability", e.send(c, http.MethodPost, adminRestaurants, body), http.StatusForbidden, "forbidden_capability")
	c = e.internalUserWith("tenancy.slug.change")
	expect(t, "slug capability without create", e.send(c, http.MethodPost, adminRestaurants, body), http.StatusForbidden, "forbidden_capability")
	_, _, owner := e.restaurantUser(restA, "owner")
	expect(t, "restaurant user", e.send(owner, http.MethodPost, adminRestaurants, body), http.StatusNotFound, "not_found")
	_, po := e.internalUserID("platform_owner")
	expect(t, "platform owner", e.send(po, http.MethodPost, adminRestaurants, body), http.StatusCreated, "")
	if n := e.count(`SELECT count(*) FROM restaurants`); n != 3 {
		t.Errorf("%d restaurants, want 3 (two seeded, one created)", n)
	}
}

func TestChangeSlug(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")
	_, support := e.internalUserID("support")

	expect(t, "support", e.send(support, http.MethodPost, adminRestaurant(restA)+"/slug", map[string]any{"slug": "alpha-two", "version": 1}),
		http.StatusForbidden, "forbidden_capability")
	rec := e.send(admin, http.MethodPost, adminRestaurant(restA)+"/slug", map[string]any{"slug": " Alpha-Two ", "version": 1})
	expect(t, "change", rec, http.StatusOK, "")
	if b := decode(t, rec); b["slug"] != "alpha-two" || b["version"] != float64(2) {
		t.Errorf("answer %v", b)
	}
	if row := e.restaurantRow(restA); row.Slug != "alpha-two" || row.Version != 2 {
		t.Errorf("stored %+v", row)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_slug_history WHERE restaurant_id = $1 AND slug = 'alpha'`, restA); n != 1 {
		t.Errorf("history rows for the old slug: %d", n)
	}
	ev := e.eventRows("restaurant.slug_changed", restA)
	if len(ev) != 1 || ev[0].Payload["from"] != "alpha" || ev[0].Payload["to"] != "alpha-two" || ev[0].Actor != "internal" {
		t.Errorf("restaurant.slug_changed: %+v", ev)
	}
	_ = adminID

	cases := []struct {
		name    string
		slug    string
		version int
		status  int
		code    string
	}{
		{"back to the retired slug", "alpha", 2, http.StatusUnprocessableEntity, "slug_taken"},
		{"another's current slug", "bravo", 2, http.StatusUnprocessableEntity, "slug_taken"},
		{"reserved", "login", 2, http.StatusUnprocessableEntity, "slug_reserved"},
		{"invalid", "-x-", 2, http.StatusUnprocessableEntity, "slug_invalid"},
		{"unchanged", "alpha-two", 2, http.StatusUnprocessableEntity, "slug_unchanged"},
		{"stale version", "alpha-three", 1, http.StatusConflict, "version_conflict"},
	}
	for _, c := range cases {
		rec := e.send(admin, http.MethodPost, adminRestaurant(restA)+"/slug", map[string]any{"slug": c.slug, "version": c.version})
		if c.status == http.StatusUnprocessableEntity {
			expect(t, c.name, rec, c.status, "validation")
			if got := fieldErrors(t, rec)["slug"]; got != c.code {
				t.Errorf("%s: errors[slug] = %q, want %q", c.name, got, c.code)
			}
		} else {
			expect(t, c.name, rec, c.status, c.code)
		}
	}
	if row := e.restaurantRow(restA); row.Slug != "alpha-two" || row.Version != 2 {
		t.Errorf("a refused change touched the restaurant: %+v", row)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'restaurant.slug_changed'`); n != 1 {
		t.Errorf("%d slug_changed events, want 1", n)
	}
	expect(t, "unknown restaurant", e.send(admin, http.MethodPost, adminRestaurant(uuid.New())+"/slug", map[string]any{"slug": "zed-cafe", "version": 1}),
		http.StatusNotFound, "not_found")
}

func TestKindChangeRecordsEvent(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	_, support := e.internalUserID("support")
	path := adminRestaurant(restA)

	expect(t, "support", e.send(support, http.MethodPatch, path, map[string]any{"kind": "pilot", "version": 1}), http.StatusForbidden, "forbidden_capability")
	rec := e.send(admin, http.MethodPatch, path, map[string]any{"kind": "pilot", "version": 1})
	expect(t, "change", rec, http.StatusOK, "")
	if b := decode(t, rec); b["version"] != float64(2) {
		t.Errorf("answer %v", b)
	}
	ev := e.eventRows("restaurant.kind_changed", restA)
	if len(ev) != 1 || ev[0].Payload["from"] != "test" || ev[0].Payload["to"] != "pilot" || ev[0].Actor != "internal" {
		t.Errorf("restaurant.kind_changed: %+v", ev)
	}
	// The same kind again is no change: no event, no version bump.
	rec = e.send(admin, http.MethodPatch, path, map[string]any{"kind": "pilot", "version": 2})
	expect(t, "same kind", rec, http.StatusOK, "")
	if b := decode(t, rec); b["version"] != float64(2) {
		t.Errorf("same kind answer %v", b)
	}
	if n := len(e.eventRows("restaurant.kind_changed", restA)); n != 1 {
		t.Errorf("%d kind events after a no-op", n)
	}
	rec = e.send(admin, http.MethodPatch, path, map[string]any{"kind": "production", "version": 2})
	expect(t, "bad kind", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["kind"] != "kind_invalid" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	expect(t, "stale", e.send(admin, http.MethodPatch, path, map[string]any{"kind": "demo", "version": 1}), http.StatusConflict, "version_conflict")
	expect(t, "no version", e.send(admin, http.MethodPatch, path, map[string]any{"kind": "demo"}), http.StatusBadRequest, "invalid_request")
	if row := e.restaurantRow(restA); row.Kind != "pilot" || row.Version != 2 {
		t.Errorf("stored %+v", row)
	}
}

func TestDisplayNameNotEditable(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("platform_owner")
	rec := e.send(admin, http.MethodPatch, adminRestaurant(restA), map[string]any{"display_name": "Renamed", "version": 1})
	expect(t, "rename", rec, http.StatusUnprocessableEntity, "validation")
	if fieldErrors(t, rec)["display_name"] != "field_not_editable" {
		t.Errorf("errors %v", fieldErrors(t, rec))
	}
	if row := e.restaurantRow(restA); row.Name != "Test alpha" || row.Version != 1 {
		t.Errorf("stored %+v", row)
	}
}

func TestAssigneeMustHoldAccessAll(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	supportID, _ := e.internalUserID("support")
	photoID, photo := e.internalUserID("photographer")
	disabledID, _ := e.internalUserID("menuly_admin")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabledID)
	path := adminRestaurant(restA)

	for name, id := range map[string]uuid.UUID{"photographer": photoID, "disabled": disabledID, "unknown": uuid.New()} {
		rec := e.send(admin, http.MethodPatch, path, map[string]any{"assigned_to": id, "version": 1})
		expect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if fieldErrors(t, rec)["assigned_to"] != "assignee_invalid" {
			t.Errorf("%s: errors %v", name, fieldErrors(t, rec))
		}
	}
	rec := e.send(admin, http.MethodPatch, path, map[string]any{"assigned_to": supportID, "version": 1})
	expect(t, "support", rec, http.StatusOK, "")
	ev := e.eventRows("restaurant.assignee_changed", restA)
	if len(ev) != 1 || ev[0].Payload["from"] != nil || ev[0].Payload["to"] != supportID.String() {
		t.Errorf("assignee_changed: %+v", ev)
	}
	// A null clears the assignee; a missing field leaves it.
	expect(t, "unrelated change", e.send(admin, http.MethodPatch, path, map[string]any{"kind": "demo", "version": 2}), http.StatusOK, "")
	if row := e.restaurantRow(restA); row.AssignedTo == nil || *row.AssignedTo != supportID || row.Kind != "demo" {
		t.Errorf("stored %+v", row)
	}
	expect(t, "clear", e.send(admin, http.MethodPatch, path, map[string]any{"assigned_to": nil, "version": 3}), http.StatusOK, "")
	ev = e.eventRows("restaurant.assignee_changed", restA)
	if len(ev) != 2 || ev[1].Payload["from"] != supportID.String() || ev[1].Payload["to"] != nil {
		t.Errorf("assignee_changed after clear: %+v", ev)
	}

	// The picker lists the active team members who hold restaurants.access_all.
	rec = e.send(admin, http.MethodGet, "/api/admin/assignees", nil)
	expect(t, "assignees", rec, http.StatusOK, "")
	var got struct {
		Assignees []struct {
			ID       uuid.UUID `json:"id"`
			FullName string    `json:"full_name"`
		} `json:"assignees"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	listed := map[uuid.UUID]bool{}
	for _, a := range got.Assignees {
		listed[a.ID] = true
	}
	if !listed[supportID] || listed[photoID] || listed[disabledID] || len(got.Assignees) != 2 {
		t.Errorf("assignees %+v: want the admin and support only", got.Assignees)
	}
	expect(t, "photographer assignees", e.send(photo, http.MethodGet, "/api/admin/assignees", nil), http.StatusForbidden, "forbidden_capability")
}

// profile is a valid full profile body.
func profileBody(version int, over map[string]any) map[string]any {
	m := map[string]any{
		"phone": "+919876543210", "whatsapp": "+919876543211", "email": "hello@example.test",
		"address_line1": "12 Example Road", "address_line2": "Block C", "locality": "Indiranagar",
		"city": "Bengaluru", "pincode": "560038", "maps_url": "https://maps.example.test/place/1", "version": version,
	}
	for k, v := range over {
		m[k] = v
	}
	return m
}

func TestProfileValidation(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	path := adminRestaurant(restA) + "/profile"

	bad := []struct {
		field string
		over  map[string]any
	}{
		{"phone", map[string]any{"phone": "9876543210"}},
		{"phone", map[string]any{"phone": "+915876543210"}},
		{"phone", map[string]any{"phone": "+91987654321"}},
		{"whatsapp", map[string]any{"whatsapp": "+441234567890"}},
		{"email", map[string]any{"email": "not an email"}},
		{"address_line1", map[string]any{"address_line1": strings.Repeat("x", 201)}},
		{"address_line2", map[string]any{"address_line2": strings.Repeat("x", 201)}},
		{"locality", map[string]any{"locality": strings.Repeat("x", 201)}},
		{"city", map[string]any{"city": strings.Repeat("x", 81)}},
		{"pincode", map[string]any{"pincode": "012345"}},
		{"pincode", map[string]any{"pincode": "56003"}},
		{"maps_url", map[string]any{"maps_url": "http://maps.example.test/x"}},
		{"maps_url", map[string]any{"maps_url": "https://" + strings.Repeat("x", 500)}},
		{"maps_url", map[string]any{"maps_url": "https://maps.example.test/a b"}},
		{"locality", map[string]any{"locality": "Line\nbreak"}},
	}
	for _, c := range bad {
		rec := e.send(admin, http.MethodPut, path, profileBody(0, c.over))
		expect(t, c.field, rec, http.StatusUnprocessableEntity, "validation")
		if fieldErrors(t, rec)[c.field] != "invalid" {
			t.Errorf("%s %v: errors %v", c.field, c.over, fieldErrors(t, rec))
		}
	}
	if n := e.count(`SELECT count(*) FROM restaurant_profiles WHERE restaurant_id = $1`, restA); n != 0 {
		t.Errorf("a refused profile left %d rows", n)
	}

	// The first save creates the row: the version 0 of a restaurant without one.
	rec := e.send(admin, http.MethodGet, path, nil)
	expect(t, "empty profile", rec, http.StatusOK, "")
	if b := decode(t, rec); b["version"] != float64(0) || b["phone"] != nil || b["city"] != "Bengaluru" {
		t.Errorf("empty profile %v", b)
	}
	rec = e.send(admin, http.MethodPut, path, profileBody(0, nil))
	expect(t, "first save", rec, http.StatusOK, "")
	if b := decode(t, rec); b["version"] != float64(1) {
		t.Errorf("first save %v", b)
	}
	ev := e.eventRows("profile.updated", restA)
	if len(ev) != 1 || ev[0].Actor != "internal" || ev[0].Source != "admin" {
		t.Fatalf("profile.updated: %+v", ev)
	}
	if f, _ := ev[0].Payload["fields_changed"].([]any); len(f) != 9 {
		t.Errorf("fields_changed %v, want the nine fields set", ev[0].Payload["fields_changed"])
	}

	// A second save that changes two fields names only those two; empty text
	// clears a field; the same body again is no change.
	rec = e.send(admin, http.MethodPut, path, profileBody(1, map[string]any{"phone": "+919876500000", "locality": ""}))
	expect(t, "change two", rec, http.StatusOK, "")
	ev = e.eventRows("profile.updated", restA)
	if len(ev) != 2 {
		t.Fatalf("%d events", len(ev))
	}
	fields, _ := ev[1].Payload["fields_changed"].([]any)
	if len(fields) != 2 || fields[0] != "phone" || fields[1] != "locality" {
		t.Errorf("fields_changed %v, want [phone locality]", fields)
	}
	rec = e.send(admin, http.MethodPut, path, profileBody(2, map[string]any{"phone": "+919876500000", "locality": ""}))
	expect(t, "no change", rec, http.StatusOK, "")
	if b := decode(t, rec); b["version"] != float64(2) {
		t.Errorf("no-change answer %v", b)
	}
	if n := len(e.eventRows("profile.updated", restA)); n != 2 {
		t.Errorf("%d events after a no-op", n)
	}
	expect(t, "stale", e.send(admin, http.MethodPut, path, profileBody(1, map[string]any{"phone": "+919876511111"})), http.StatusConflict, "version_conflict")
	rec = e.send(admin, http.MethodGet, path, nil)
	if b := decode(t, rec); b["phone"] != "+919876500000" || b["locality"] != nil || b["version"] != float64(2) {
		t.Errorf("stored profile %v", b)
	}
	// An empty city falls back to the default.
	expect(t, "empty city", e.send(admin, http.MethodPut, path, profileBody(2, map[string]any{"phone": "+919876500000", "locality": "", "city": ""})),
		http.StatusOK, "")
	if b := decode(t, e.send(admin, http.MethodGet, path, nil)); b["city"] != "Bengaluru" {
		t.Errorf("city %v", b["city"])
	}

	// No contact value in any event or log line.
	var leaked int
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_logs WHERE payload::text ~ '9876|example.test|Indiranagar'`).Scan(&leaked); err != nil || leaked != 0 {
		t.Errorf("contact values in %d events (err %v)", leaked, err)
	}
	for _, v := range []string{"9876543210", "9876500000", "hello@example.test", "Indiranagar"} {
		if strings.Contains(e.logs.String(), v) {
			t.Errorf("%q reached the log", v)
		}
	}
}

func TestContactsEditByRole(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	_, _, manager := e.restaurantUser(restA, "manager")
	_, _, staff := e.restaurantUser(restA, "staff")
	_, _, otherOwner := e.restaurantUser(restB, "owner")
	_, admin := e.internalUserID("menuly_admin")
	_, support := e.internalUserID("support")
	path := restaurantPath(restA) + "/profile"

	// Everyone with an active membership reads; a user of another restaurant does not.
	for name, c := range map[string]*client{"owner": owner, "manager": manager, "staff": staff} {
		expect(t, name+" reads", e.send(c, http.MethodGet, path, nil), http.StatusOK, "")
	}
	expect(t, "other restaurant reads", e.send(otherOwner, http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	expect(t, "other restaurant writes", e.send(otherOwner, http.MethodPut, path, profileBody(0, nil)), http.StatusNotFound, "not_found")

	expect(t, "staff", e.send(staff, http.MethodPut, path, profileBody(0, nil)), http.StatusForbidden, "forbidden_capability")
	rec := e.send(owner, http.MethodPut, path, profileBody(0, nil))
	expect(t, "owner", rec, http.StatusOK, "")
	expect(t, "manager", e.send(manager, http.MethodPut, path, profileBody(1, map[string]any{"locality": "Koramangala"})), http.StatusOK, "")
	ev := e.eventRows("profile.updated", restA)
	if len(ev) != 2 || ev[0].Actor != "restaurant" || ev[0].Source != "restaurant" || ev[1].Actor != "restaurant" {
		t.Fatalf("restaurant users' events: %+v", ev)
	}

	// The team edits through the admin route; Support only reads.
	adminPath := adminRestaurant(restA) + "/profile"
	expect(t, "support", e.send(support, http.MethodPut, adminPath, profileBody(2, map[string]any{"locality": "Jayanagar"})), http.StatusForbidden, "forbidden_capability")
	expect(t, "admin", e.send(admin, http.MethodPut, adminPath, profileBody(2, map[string]any{"locality": "Jayanagar"})), http.StatusOK, "")
	ev = e.eventRows("profile.updated", restA)
	if len(ev) != 3 || ev[2].Actor != "internal" || ev[2].Source != "admin" {
		t.Errorf("the team's event: %+v", ev)
	}
	// A restaurant user cannot reach the admin route.
	expect(t, "owner on admin route", e.send(owner, http.MethodPut, adminPath, profileBody(3, nil)), http.StatusNotFound, "not_found")

	// A paused restaurant is read-only for every restaurant role (D-04).
	e.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'paid_lapse' WHERE id = $1`, restA)
	expect(t, "read-only write", e.send(owner, http.MethodPut, path, profileBody(3, map[string]any{"locality": "Hebbal"})), http.StatusForbidden, "restaurant_read_only")
	expect(t, "read-only read", e.send(owner, http.MethodGet, path, nil), http.StatusOK, "")
}

func TestRestaurantReadForMembers(t *testing.T) {
	e := newMemberEnv(t)
	_, _, staff := e.restaurantUser(restA, "staff")
	_, _, other := e.restaurantUser(restB, "staff")

	rec := e.send(staff, http.MethodGet, restaurantPath(restA), nil)
	expect(t, "staff", rec, http.StatusOK, "")
	b := decode(t, rec)
	if b["slug"] != "alpha" || b["display_name"] != "Test alpha" || b["status"] != "onboarding" || b["dashboard_access"] != "full" ||
		b["public_url"] != "https://alpha.menuly.co.in" || idOf(t, b) != restA {
		t.Errorf("restaurant %v", b)
	}
	expect(t, "user of another restaurant", e.send(other, http.MethodGet, restaurantPath(restA), nil), http.StatusNotFound, "not_found")
	expect(t, "unknown restaurant", e.send(staff, http.MethodGet, restaurantPath(uuid.New()), nil), http.StatusNotFound, "not_found")
	// A restaurant user never reaches the team's list.
	expect(t, "admin list", e.send(staff, http.MethodGet, adminRestaurants, nil), http.StatusNotFound, "not_found")
}

func (e *memberEnv) listIDs(c *client, query string) (ids []uuid.UUID, next string, rec *httptest.ResponseRecorder) {
	e.t.Helper()
	rec = e.send(c, http.MethodGet, adminRestaurants+query, nil)
	if rec.Code != http.StatusOK {
		return nil, "", rec
	}
	var body struct {
		Restaurants []struct {
			ID uuid.UUID `json:"id"`
		} `json:"restaurants"`
		NextCursor *string `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		e.t.Fatal(err)
	}
	for _, r := range body.Restaurants {
		ids = append(ids, r.ID)
	}
	if body.NextCursor != nil {
		next = *body.NextCursor
	}
	return ids, next, rec
}

func TestRestaurantListFollowsAccessMode(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")

	ids, _, _ := e.listIDs(admin, "")
	if len(ids) != 2 {
		t.Fatalf("all_restaurants: %d restaurants, want 2", len(ids))
	}
	e.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	if ids, _, _ = e.listIDs(admin, ""); len(ids) != 0 {
		t.Errorf("assigned_restaurants without assignments: %d restaurants", len(ids))
	}
	expect(t, "detail of an unassigned restaurant", e.send(admin, http.MethodGet, adminRestaurant(restA), nil), http.StatusNotFound, "not_found")
	e.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, adminID, restA)
	if ids, _, _ = e.listIDs(admin, ""); len(ids) != 1 || ids[0] != restA {
		t.Errorf("assigned_restaurants: %v, want only alpha", ids)
	}
	expect(t, "detail of an assigned restaurant", e.send(admin, http.MethodGet, adminRestaurant(restA), nil), http.StatusOK, "")
	expect(t, "detail of another", e.send(admin, http.MethodGet, adminRestaurant(restB), nil), http.StatusNotFound, "not_found")
}

func TestPhotographerCannotListRestaurants(t *testing.T) {
	e := newMemberEnv(t)
	_, photo := e.internalUserID("photographer")
	expect(t, "list", e.send(photo, http.MethodGet, adminRestaurants, nil), http.StatusForbidden, "forbidden_capability")
	expect(t, "assignees", e.send(photo, http.MethodGet, "/api/admin/assignees", nil), http.StatusForbidden, "forbidden_capability")
	// No access_all: the restaurant does not exist for this user.
	expect(t, "detail", e.send(photo, http.MethodGet, adminRestaurant(restA), nil), http.StatusNotFound, "not_found")
	expect(t, "profile", e.send(photo, http.MethodPut, adminRestaurant(restA)+"/profile", profileBody(0, nil)), http.StatusNotFound, "not_found")
}

func TestAdminRestaurantDetail(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")
	e.exec(`UPDATE users SET full_name = 'Test Admin' WHERE id = $1`, adminID)
	e.exec(`UPDATE restaurants SET assigned_to = $1, kind = 'demo' WHERE id = $2`, adminID, restA)
	e.exec(`INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'alpha-old')`, restA)
	e.exec(`INSERT INTO restaurant_profiles (restaurant_id, phone) VALUES ($1, '+919876543210')`, restA)

	rec := e.send(admin, http.MethodGet, adminRestaurant(restA), nil)
	expect(t, "detail", rec, http.StatusOK, "")
	b := decode(t, rec)
	if b["slug"] != "alpha" || b["kind"] != "demo" || b["assigned_to"] != adminID.String() || b["assignee_name"] != "Test Admin" ||
		b["public_url"] != "https://alpha.menuly.co.in" || b["version"] != float64(1) || b["status"] != "onboarding" {
		t.Errorf("detail %v", b)
	}
	hist, _ := b["slug_history"].([]any)
	if len(hist) != 1 || hist[0].(map[string]any)["slug"] != "alpha-old" {
		t.Errorf("slug_history %v", b["slug_history"])
	}
	prof, _ := b["profile"].(map[string]any)
	if prof["phone"] != "+919876543210" || prof["version"] != float64(1) {
		t.Errorf("profile %v", b["profile"])
	}
	// The restaurant without a profile row answers an empty profile.
	rec = e.send(admin, http.MethodGet, adminRestaurant(restB), nil)
	expect(t, "detail without profile", rec, http.StatusOK, "")
	if prof, _ := decode(t, rec)["profile"].(map[string]any); prof["version"] != float64(0) || prof["phone"] != nil {
		t.Errorf("empty profile %v", prof)
	}
}

// addRestaurants inserts n restaurants with distinct created_at, newest first
// in the list, plus kind and assignee as given by f.
func (e *memberEnv) addRestaurants(n int, f func(i int) (kind string, assignee *uuid.UUID)) []uuid.UUID {
	e.t.Helper()
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	var out []uuid.UUID
	for i := 0; i < n; i++ {
		id := uuid.New()
		kind, assignee := f(i)
		// Every fifth restaurant shares its created_at with the one before, so
		// the order must break ties by id.
		at := base.Add(time.Duration(i-i%5) * time.Second)
		e.exec(`INSERT INTO restaurants (id, slug, display_name, kind, assigned_to, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, fmt.Sprintf("list-%03d", i), fmt.Sprintf("Listed %03d", i), kind, assignee, at)
		out = append(out, id)
	}
	return out
}

func TestListFiltersAndCursor(t *testing.T) {
	e := newMemberEnv(t)
	adminID, admin := e.internalUserID("menuly_admin")
	otherID, _ := e.internalUserID("support")
	kinds := []string{"pilot", "demo", "internal", "test"}
	added := e.addRestaurants(120, func(i int) (string, *uuid.UUID) {
		switch i % 3 {
		case 0:
			return kinds[i%4], &adminID
		case 1:
			return kinds[i%4], &otherID
		}
		return kinds[i%4], nil
	})
	total := len(added) + 2

	// Three pages of 50, 50 and 22, with no repeats.
	seen := map[uuid.UUID]bool{}
	cursor := ""
	for page := 0; page < 3; page++ {
		q := ""
		if cursor != "" {
			q = "?cursor=" + url.QueryEscape(cursor)
		}
		ids, next, rec := e.listIDs(admin, q)
		want := 50
		if page == 2 {
			want = total - 100
		}
		if len(ids) != want {
			t.Fatalf("page %d: %d restaurants, want %d (%s)", page, len(ids), want, rec.Body.String())
		}
		for _, id := range ids {
			if seen[id] {
				t.Fatalf("page %d repeats %s", page, id)
			}
			seen[id] = true
		}
		if (next == "") != (page == 2) {
			t.Fatalf("page %d next cursor %q", page, next)
		}
		cursor = next
	}
	if len(seen) != total {
		t.Errorf("%d restaurants over the pages, want %d", len(seen), total)
	}

	count := func(query string) int {
		t.Helper()
		var n int
		cur := ""
		for {
			q := query
			if cur != "" {
				q += "&cursor=" + url.QueryEscape(cur)
			}
			ids, next, rec := e.listIDs(admin, "?"+strings.TrimPrefix(q, "&"))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", query, rec.Code, rec.Body.String())
			}
			n += len(ids)
			if next == "" {
				return n
			}
			cur = next
		}
	}
	if n := count("kind=demo"); n != 30 {
		t.Errorf("kind=demo: %d, want 30", n)
	}
	if n := count("assignee=me"); n != 40 {
		t.Errorf("assignee=me: %d, want 40", n)
	}
	if n := count("assignee=" + otherID.String()); n != 40 {
		t.Errorf("assignee=<id>: %d, want 40", n)
	}
	if n := count("assignee=none"); n != 42 {
		t.Errorf("assignee=none: %d, want 42 (40 listed and 2 seeded)", n)
	}
	if n := count("q=LISTED+01"); n != 10 {
		t.Errorf("q=listed 01: %d, want 10", n)
	}
	if n := count("q=list-119"); n != 1 {
		t.Errorf("q=list-119 (slug): %d, want 1", n)
	}
	if n := count("q=%25"); n != 0 {
		t.Errorf("q=%%: %d, want 0 (a wildcard is text)", n)
	}
	if n := count("kind=pilot&assignee=me"); n != 10 {
		t.Errorf("kind=pilot&assignee=me: %d, want 10", n)
	}
	for _, bad := range []string{"kind=production", "assignee=everyone", "cursor=%21%21", "q=" + strings.Repeat("x", 101)} {
		_, _, rec := e.listIDs(admin, "?"+bad)
		expect(t, bad, rec, http.StatusBadRequest, "invalid_request")
	}
}

func TestConcurrentSlugChangesOneWins(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'charlie', 'Test charlie')`, uuid.MustParse("00000000-0000-7000-8000-0000000000c1"))
	results := make(chan int, 3)
	for _, rid := range []uuid.UUID{restA, restB, uuid.MustParse("00000000-0000-7000-8000-0000000000c1")} {
		go func() {
			rec := e.send(admin, http.MethodPost, adminRestaurant(rid)+"/slug", map[string]any{"slug": "contested", "version": 1})
			results <- rec.Code
		}()
	}
	var ok, taken int
	for range 3 {
		switch <-results {
		case http.StatusOK:
			ok++
		case http.StatusUnprocessableEntity:
			taken++
		}
	}
	if ok != 1 || taken != 2 {
		t.Errorf("%d changes won and %d were refused, want 1 and 2", ok, taken)
	}
	if n := e.count(`SELECT count(*) FROM restaurants WHERE slug = 'contested'`); n != 1 {
		t.Errorf("%d restaurants hold the slug", n)
	}
}

// Two restaurants that swap slugs at once each hold the slug the other wants:
// both are refused as slug_taken and neither answers 500, whatever order the
// database's locks fall in.
func TestConcurrentSlugSwapIsRefusedNotAnError(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	for round := 0; round < 15; round++ {
		a, b := uuid.New(), uuid.New()
		sa, sb := fmt.Sprintf("swap-a-%d", round), fmt.Sprintf("swap-b-%d", round)
		e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, 'Swap A'), ($3, $4, 'Swap B')`, a, sa, b, sb)
		codes := make(chan int, 2)
		swap := func(rid uuid.UUID, slug string) {
			// A response outside the contract (a 500) ends this goroutine in
			// e.send's Fatalf; -1 then tells the test it happened.
			status := -1
			defer func() { codes <- status }()
			status = e.send(admin, http.MethodPost, adminRestaurant(rid)+"/slug", map[string]any{"slug": slug, "version": 1}).Code
		}
		go swap(a, sb)
		go swap(b, sa)
		// Read both answers before judging, so no request is still running
		// when the test ends.
		first, second := <-codes, <-codes
		if first != http.StatusUnprocessableEntity || second != http.StatusUnprocessableEntity {
			t.Fatalf("round %d: statuses %d and %d, want 422 slug_taken for both", round, first, second)
		}
		if got := e.restaurantRow(a).Slug; got != sa {
			t.Fatalf("round %d: A holds %q", round, got)
		}
	}
}
