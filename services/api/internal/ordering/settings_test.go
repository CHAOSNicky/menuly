package ordering_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (e *env) orderingSettings(c *client, rest uuid.UUID) map[string]any {
	e.t.Helper()
	rec := e.send(c, http.MethodGet, appPath(rest, "/ordering-settings"), nil)
	expect(e.t, "read the settings", rec, http.StatusOK, "")
	return decode(e.t, rec)
}

func setOrdering(on bool, route string, fromOn bool, fromRoute string) map[string]any {
	return map[string]any{"ordering_on": on, "order_route": route,
		"from": map[string]any{"ordering_on": fromOn, "order_route": fromRoute}}
}

func (e *env) taxDisplay(rest uuid.UUID, value string) {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET tax_display = $2 WHERE id = $1`, rest, value)
}

func TestOrderingSettingsDefaults(t *testing.T) {
	e := newEnv(t)
	got := e.orderingSettings(e.restaurantUser(restA, "manager"), restA)
	if got["ordering_on"] != false || got["order_route"] != "staff_first" || got["cancel_rule"] != "until_cooking" {
		t.Fatalf("defaults %v", got)
	}
}

func TestOrderingNeedsTaxDisplay(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	put := func(body map[string]any) int {
		return e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"), body).Code
	}
	rec := e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"), setOrdering(true, "staff_first", false, "staff_first"))
	expect(t, "on without a tax setting", rec, http.StatusConflict, "tax_display_missing")
	// Where orders go can be set before ordering is on.
	if got := put(setOrdering(false, "kitchen", false, "staff_first")); got != http.StatusOK {
		t.Fatalf("route while off: %d", got)
	}
	e.taxDisplay(restA, "inclusive")
	rec = e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"), setOrdering(true, "kitchen", false, "kitchen"))
	expect(t, "on", rec, http.StatusOK, "")
	if got := e.orderingSettings(owner, restA); got["ordering_on"] != true || got["order_route"] != "kitchen" {
		t.Fatalf("settings %v", got)
	}
	expect(t, "stale form", e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"),
		setOrdering(false, "staff_first", false, "staff_first")), http.StatusConflict, "version_conflict")
	events := e.events("ordering_settings.changed", restA)
	if len(events) != 2 || events[1]["ordering_on"] != true || events[1]["order_route"] != "kitchen" {
		t.Fatalf("events %v", events)
	}
	// Saving what is already set records nothing.
	if got := put(setOrdering(true, "kitchen", true, "kitchen")); got != http.StatusOK || len(e.events("ordering_settings.changed", restA)) != 2 {
		t.Fatalf("unchanged save: %d, %d events", got, len(e.events("ordering_settings.changed", restA)))
	}
}

func TestTaxDisplayStaysWhileOrdering(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	version := func() int {
		return e.count(`SELECT version FROM restaurants WHERE id = $1`, restA)
	}
	setTax := func(value string) (int, string) {
		rec := e.send(owner, http.MethodPut, appPath(restA, "/menu-settings/tax-display"),
			map[string]any{"tax_display": value, "version": version()})
		return rec.Code, code(rec)
	}
	setOn := func(on bool) (int, string) {
		cur := e.orderingSettings(owner, restA)
		rec := e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"),
			setOrdering(on, "staff_first", cur["ordering_on"] == true, "staff_first"))
		return rec.Code, code(rec)
	}
	e.taxDisplay(restA, "inclusive")
	if s, c := setOn(true); s != http.StatusOK {
		t.Fatalf("on: %d %s", s, c)
	}
	if s, c := setTax("not_specified"); s != http.StatusConflict || c != "ordering_on" {
		t.Fatalf("back to not specified while ordering: %d %s", s, c)
	}
	if s, c := setTax("exclusive"); s != http.StatusOK {
		t.Fatalf("exclusive while ordering: %d %s", s, c)
	}
	if s, c := setOn(false); s != http.StatusOK {
		t.Fatalf("off: %d %s", s, c)
	}
	if s, c := setTax("not_specified"); s != http.StatusOK {
		t.Fatalf("not specified while off: %d %s", s, c)
	}
	if s, c := setOn(true); s != http.StatusConflict || c != "tax_display_missing" {
		t.Fatalf("on again: %d %s", s, c)
	}

	// Both at once: never ordering on with tax not specified.
	for range 8 {
		e.exec(`UPDATE restaurants SET tax_display = 'inclusive' WHERE id = $1`, restA)
		e.exec(`UPDATE ordering_settings SET ordering_on = false WHERE restaurant_id = $1`, restA)
		v := version()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			e.send(owner, http.MethodPut, appPath(restA, "/menu-settings/tax-display"),
				map[string]any{"tax_display": "not_specified", "version": v})
		}()
		go func() {
			defer wg.Done()
			e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"),
				setOrdering(true, "staff_first", false, "staff_first"))
		}()
		wg.Wait()
		if n := e.count(`SELECT count(*) FROM restaurants r JOIN ordering_settings s ON s.restaurant_id = r.id
			WHERE r.id = $1 AND s.ordering_on AND r.tax_display = 'not_specified'`, restA); n != 0 {
			t.Fatal("ordering is on and the tax display is not specified")
		}
	}
}

func setRule(rule, from string) map[string]any {
	return map[string]any{"cancel_rule": rule, "from": from}
}

func TestCancelRuleOwnerOnly(t *testing.T) {
	e := newEnv(t)
	for _, role := range []string{"manager", "staff"} {
		rec := e.send(e.restaurantUser(restA, role), http.MethodPut, appPath(restA, "/ordering-settings/cancel-rule"),
			setRule("staff", "until_cooking"))
		expect(t, role, rec, http.StatusForbidden, "forbidden_capability")
	}
	owner := e.restaurantUser(restA, "owner")
	expect(t, "owner", e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings/cancel-rule"),
		setRule("managers", "until_cooking")), http.StatusOK, "")
	expect(t, "stale", e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings/cancel-rule"),
		setRule("staff", "until_cooking")), http.StatusConflict, "version_conflict")
	expect(t, "unknown rule", e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings/cancel-rule"),
		setRule("anyone", "managers")), http.StatusUnprocessableEntity, "validation")
	if got := e.orderingSettings(owner, restA); got["cancel_rule"] != "managers" {
		t.Fatalf("settings %v", got)
	}
	events := e.events("cancel_rule.changed", restA)
	if len(events) != 1 || events[0]["from"] != "until_cooking" || events[0]["to"] != "managers" {
		t.Fatalf("events %v", events)
	}
}

func TestInternalCancelRuleOnlyWhileOnboarding(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	expect(t, "while onboarding", e.send(admin, http.MethodPut, adminPath(restA, "/ordering-settings/cancel-rule"),
		setRule("staff", "until_cooking")), http.StatusOK, "")
	e.exec(`UPDATE restaurants SET status = 'active' WHERE id = $1`, restA)
	expect(t, "after onboarding", e.send(admin, http.MethodPut, adminPath(restA, "/ordering-settings/cancel-rule"),
		setRule("managers", "staff")), http.StatusConflict, "onboarding_ended")
}

func TestOrderingSettingsPermissionsAndTeam(t *testing.T) {
	e := newEnv(t)
	staff := e.restaurantUser(restA, "staff")
	expect(t, "staff read", e.send(staff, http.MethodGet, appPath(restA, "/ordering-settings"), nil),
		http.StatusForbidden, "forbidden_capability")
	expect(t, "staff write", e.send(staff, http.MethodPut, appPath(restA, "/ordering-settings"),
		setOrdering(false, "kitchen", false, "staff_first")), http.StatusForbidden, "forbidden_capability")
	other := e.restaurantUser(restB, "owner")
	expect(t, "other restaurant", e.send(other, http.MethodGet, appPath(restA, "/ordering-settings"), nil),
		http.StatusNotFound, "not_found")

	admin := e.internalUser("menuly_admin")
	expect(t, "team while onboarding", e.send(admin, http.MethodPut, adminPath(restA, "/ordering-settings"),
		setOrdering(false, "kitchen", false, "staff_first")), http.StatusOK, "")
	e.exec(`UPDATE restaurants SET status = 'active' WHERE id = $1`, restA)
	expect(t, "team after onboarding", e.send(admin, http.MethodPut, adminPath(restA, "/ordering-settings"),
		setOrdering(false, "staff_first", false, "kitchen")), http.StatusConflict, "change_request_required")
}

func setLocale(to, from string) map[string]any {
	return map[string]any{"kitchen_locale": to, "from": from}
}

func TestKitchenLocale(t *testing.T) {
	e := newEnv(t)
	owner, manager := e.restaurantUser(restA, "owner"), e.restaurantUser(restA, "manager")
	path := appPath(restA, "/ordering-settings/kitchen-locale")
	if got := e.orderingSettings(owner, restA); got["kitchen_locale"] != "en" {
		t.Fatalf("default %v", got)
	}
	expect(t, "owner", e.send(owner, http.MethodPut, path, setLocale("kn", "en")), http.StatusOK, "")
	expect(t, "the same again", e.send(owner, http.MethodPut, path, setLocale("kn", "kn")), http.StatusOK, "")
	events := e.events("kitchen_locale.changed", restA)
	if len(events) != 1 || events[0]["from"] != "en" || events[0]["to"] != "kn" {
		t.Fatalf("events %v", events)
	}
	expect(t, "manager", e.send(manager, http.MethodPut, path, setLocale("ta", "kn")), http.StatusOK, "")
	rec := e.send(owner, http.MethodPut, path, setLocale("fr", "ta"))
	expect(t, "unknown language", rec, http.StatusUnprocessableEntity, "validation")
	if !strings.Contains(rec.Body.String(), "kitchen_locale_invalid") {
		t.Fatalf("unknown language: %s", rec.Body.String())
	}
	expect(t, "stale", e.send(owner, http.MethodPut, path, setLocale("hi", "en")), http.StatusConflict, "version_conflict")

	// The other two saves of the page leave the language alone.
	expect(t, "ordering", e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"),
		setOrdering(false, "kitchen", false, "staff_first")), http.StatusOK, "")
	expect(t, "cancel rule", e.send(owner, http.MethodPut, appPath(restA, "/ordering-settings/cancel-rule"),
		setRule("managers", "until_cooking")), http.StatusOK, "")
	if got := e.orderingSettings(owner, restA); got["kitchen_locale"] != "ta" {
		t.Fatalf("settings %v", got)
	}
}

func TestKitchenLocaleRefused(t *testing.T) {
	e := newEnv(t)
	path := "/ordering-settings/kitchen-locale"
	body := setLocale("kn", "en")
	staff := e.restaurantUser(restA, "staff")
	expect(t, "staff", e.send(staff, http.MethodPut, appPath(restA, path), body), http.StatusForbidden, "forbidden_capability")
	e.exec(`UPDATE restaurant_memberships SET counter_access = true, counter_access_by = user_id, counter_access_at = now() WHERE user_id = $1`, staff.user)
	expect(t, "staff with Counter access", e.send(staff, http.MethodPut, appPath(restA, path), body),
		http.StatusForbidden, "forbidden_capability")
	expect(t, "another restaurant", e.send(e.restaurantUser(restB, "owner"), http.MethodPut, appPath(restA, path), body),
		http.StatusNotFound, "not_found")
	for _, role := range []string{"support", "photographer"} {
		rec := e.send(e.internalUser(role), http.MethodPut, adminPath(restA, path), body)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s", role, rec.Code, rec.Body.String())
		}
	}
	if n := len(e.events("kitchen_locale.changed", restA)); n != 0 {
		t.Fatalf("%d events", n)
	}

	// The team after onboarding: with the recorded request, and the Owner is told.
	admin := e.internalUser("menuly_admin")
	e.exec(`UPDATE restaurants SET status = 'active', onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`,
		restA, staff.user)
	expect(t, "team without a request", e.send(admin, http.MethodPut, adminPath(restA, path), body),
		http.StatusConflict, "change_request_required")
	rec := e.send(admin, http.MethodPost, adminPath(restA, "/change-requests"), map[string]any{
		"asked_by": "The Owner", "asked_via": "phone", "asked_at": time.Now().Add(-time.Minute).Format(time.RFC3339),
		"note": "Asked for a change on the phone."})
	expect(t, "record request", rec, http.StatusCreated, "")
	admin.request = str(t, decode(t, rec), "id")
	expect(t, "team with a request", e.send(admin, http.MethodPut, adminPath(restA, path), body), http.StatusOK, "")
	if n := e.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1
		AND detail->'fields' = '["kitchen_locale"]' AND detail->>'from' = 'en' AND detail->>'to' = 'kn'`, restA); n != 1 {
		t.Fatalf("%d changes told to the Owner", n)
	}
}
