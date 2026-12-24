package tenancy_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
)

// localeOf is the dashboard language of the account with email.
func (e *memberEnv) localeOf(email string) string {
	e.t.Helper()
	var l string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT ui_locale FROM users WHERE email = $1`, email).Scan(&l); err != nil {
		e.t.Fatal(err)
	}
	return l
}

func invitee(email, locale string) map[string]any {
	in := map[string]any{"email": email, "full_name": "New Person", "role": "staff"}
	if locale != "" {
		in["ui_locale"] = locale
	}
	return in
}

// The person who invites picks the language of the email (D-139). A new account
// gets it; inviting again changes it while the person has not accepted, and an
// invitation that picks none keeps it.
func TestMemberInvitationLanguage(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgr := e.restaurantUser(restA, "manager")
	invite := func(email, locale string) {
		t.Helper()
		expect(t, "invite "+email, e.send(mgr, http.MethodPost, membersPath(restA), invitee(email, locale)), http.StatusCreated, "")
	}
	invite("cook@example.test", "ta")
	if got := e.localeOf("cook@example.test"); got != "ta" {
		t.Errorf("a new account got %q, want ta", got)
	}
	invite("cook@example.test", "hi")
	if got := e.localeOf("cook@example.test"); got != "hi" {
		t.Errorf("after inviting again: %q, want hi", got)
	}
	invite("cook@example.test", "")
	if got := e.localeOf("cook@example.test"); got != "hi" {
		t.Errorf("an invitation without a language changed it to %q", got)
	}
	invite("waiter@example.test", "")
	if got := e.localeOf("waiter@example.test"); got != "en" {
		t.Errorf("an account without a picked language got %q, want en", got)
	}
}

// An account that has been accepted keeps its language, and a disabled or an
// internal one is not touched; the answer looks the same.
func TestInvitationDoesNotChangeAnAccountsLanguage(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgrB := e.restaurantUser(restB, "manager")
	e.exec(`INSERT INTO users (id, email, full_name, kind, status, ui_locale) VALUES
		($1, 'active@example.test', 'Active', 'restaurant', 'active', 'kn'),
		(gen_random_uuid(), 'gone@example.test', 'Gone', 'restaurant', 'disabled', 'kn'),
		(gen_random_uuid(), 'team@example.test', 'Team', 'internal', 'invited', 'kn')`, uuid.New())
	for _, email := range []string{"active@example.test", "gone@example.test", "team@example.test"} {
		rec := e.send(mgrB, http.MethodPost, membersPath(restB), invitee(email, "ta"))
		expect(t, "invite "+email, rec, http.StatusCreated, "")
		if n := len(decode(t, rec)); n != 4 {
			t.Errorf("%s: %d fields in the answer", email, n)
		}
		if got := e.localeOf(email); got != "kn" {
			t.Errorf("%s: language changed to %q", email, got)
		}
	}
}

// While another restaurant's invitation of the same person is still open, a
// restaurant cannot change the language that invitation was sent in.
func TestAnotherRestaurantsInvitationKeepsItsLanguage(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgrA := e.restaurantUser(restA, "manager")
	_, _, mgrB := e.restaurantUser(restB, "manager")
	invite := func(as *client, rest uuid.UUID, locale string) {
		t.Helper()
		expect(t, "invite", e.send(as, http.MethodPost, membersPath(rest), invitee("shared@example.test", locale)), http.StatusCreated, "")
	}
	invite(mgrA, restA, "ta")
	invite(mgrB, restB, "en")
	if got := e.localeOf("shared@example.test"); got != "ta" {
		t.Errorf("the second restaurant changed the language to %q", got)
	}
	// Not even once the second restaurant has its own open invitation.
	invite(mgrB, restB, "kn")
	if got := e.localeOf("shared@example.test"); got != "ta" {
		t.Errorf("inviting again from the second restaurant changed it to %q", got)
	}
	// Once the other invitation is over, the restaurant's pick counts again.
	e.exec(`UPDATE auth_tokens SET expires_at = now() - interval '1 minute'
		WHERE user_id = (SELECT id FROM users WHERE email = 'shared@example.test')
		AND membership_ids && ARRAY(SELECT id FROM restaurant_memberships WHERE restaurant_id = $1)`, restA)
	invite(mgrB, restB, "hi")
	if got := e.localeOf("shared@example.test"); got != "hi" {
		t.Errorf("after the other invitation ended: %q, want hi", got)
	}
}

// The Owner gets the picked language too, invited alone or with the new
// restaurant.
func TestOwnerInvitationLanguage(t *testing.T) {
	e := newMemberEnv(t)
	_, admin := e.internalUserID("menuly_admin")
	expect(t, "invite owner", e.send(admin, http.MethodPost, ownerInvitationPath(restA),
		map[string]any{"email": "owner@example.test", "full_name": "Test Owner", "ui_locale": "kn"}), http.StatusCreated, "")
	if got := e.localeOf("owner@example.test"); got != "kn" {
		t.Errorf("invited Owner: %q, want kn", got)
	}
	expect(t, "create with owner", e.send(admin, http.MethodPost, adminRestaurants, map[string]any{
		"display_name": "Owned Cafe", "slug": "owned-cafe",
		"owner": map[string]any{"email": "boss@example.test", "full_name": "Test Boss", "ui_locale": "ta"}}), http.StatusCreated, "")
	if got := e.localeOf("boss@example.test"); got != "ta" {
		t.Errorf("Owner of a new restaurant: %q, want ta", got)
	}
}

// A language the dashboards do not have is refused and writes nothing.
func TestInvitationRefusesAnUnknownLanguage(t *testing.T) {
	e := newMemberEnv(t)
	_, _, mgr := e.restaurantUser(restA, "manager")
	_, admin := e.internalUserID("menuly_admin")
	for _, c := range []struct {
		name, path, field string
		as                *client
		body              map[string]any
	}{
		{"member", membersPath(restA), "ui_locale", mgr, invitee("new@example.test", "fr")},
		{"owner", ownerInvitationPath(restA), "ui_locale", admin, map[string]any{"email": "new@example.test", "full_name": "X", "ui_locale": "fr"}},
		{"new restaurant", adminRestaurants, "owner_ui_locale", admin, map[string]any{"display_name": "Bad Cafe", "slug": "bad-cafe",
			"owner": map[string]any{"email": "new@example.test", "full_name": "X", "ui_locale": "fr"}}},
	} {
		rec := e.send(c.as, http.MethodPost, c.path, c.body)
		expect(t, c.name, rec, http.StatusUnprocessableEntity, "validation")
		if got := fieldErrors(t, rec)[c.field]; got != "invalid" {
			t.Errorf("%s: errors %v", c.name, fieldErrors(t, rec))
		}
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'new@example.test'`); n != 0 {
		t.Errorf("a refused invitation created %d users", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurants WHERE slug = 'bad-cafe'`); n != 0 {
		t.Error("a refused create left a restaurant")
	}
}

// Every invitation route of the contract takes the picked language: the handler
// tests check responses only, so the request bodies are checked here.
func TestInvitationContractTakesALanguage(t *testing.T) {
	t.Parallel()
	doc, err := openapi3.NewLoader().LoadFromFile("../../openapi/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	body := func(path string) openapi3.Schemas {
		t.Helper()
		op := doc.Paths.Value(path).Post
		return op.RequestBody.Value.Content["application/json"].Schema.Value.Properties
	}
	for _, path := range []string{
		"/api/restaurants/{rid}/members",
		"/api/admin/restaurants/{rid}/members",
		"/api/admin/restaurants/{rid}/owner-invitation",
		"/api/admin/internal-users",
	} {
		if doc.Paths.Value(path) == nil {
			t.Errorf("%s is not in the contract", path)
		} else if body(path)["ui_locale"] == nil {
			t.Errorf("%s: the request has no ui_locale", path)
		}
	}
	owner := body("/api/admin/restaurants")["owner"]
	if owner == nil || owner.Value.Properties["ui_locale"] == nil {
		t.Error("/api/admin/restaurants: owner has no ui_locale")
	}
}
