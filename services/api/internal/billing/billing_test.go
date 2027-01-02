package billing_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

// publicState is what a reader of alpha's public menu gets.
func (e *env) publicState() string {
	e.t.Helper()
	got := e.visitor("alpha", http.MethodGet, "/api/public/menus/alpha")
	if got.status != http.StatusOK {
		e.t.Fatalf("public menu: %d %v", got.status, got.body)
	}
	s, _ := got.body["state"].(string)
	return s
}

func (e *env) wantEvents(rid uuid.UUID, name string, want ...string) {
	e.t.Helper()
	if got := e.events(rid, name); !slices.Equal(got, want) {
		e.t.Errorf("%s: %v, want %v", name, got, want)
	}
}

func (e *env) wantSubscription(c *client, path string, want map[string]any) {
	e.t.Helper()
	got := e.expect(c, http.MethodGet, path, nil, http.StatusOK, "")
	for k, v := range want {
		if got[k] != v {
			e.t.Errorf("%s: %s is %v, want %v (%v)", path, k, got[k], v, got)
		}
	}
}

func TestStartBeginsTheTrial(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.wantStanding(restA, "active full - trialing")
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE restaurant_id = $1 AND trial_starts_at = $2
		AND trial_ends_at = $3 AND pauses_at = $3 AND paused_at IS NULL AND paid_until IS NULL`,
		restA, firstPublished, trialEnd); n != 1 {
		t.Error("the trial was not started")
	}
	e.wantEvents(restA, "trial.started",
		`{"trial_days": 30, "trial_ends_at": "2026-01-31T06:30:00Z", "first_published_at": "2026-01-01T06:30:00Z"}`)
	owner := e.login(e.owner)
	e.wantSubscription(owner, app(restA, "/subscription"), map[string]any{"state": "trialing", "trial_ends_on": "2026-01-31",
		"paid_until": nil, "pauses_on": "2026-01-31", "access_ends_on": nil, "paused_by_menuly": false})
	// The other restaurant was never live.
	e.wantSubscription(e.login(e.other), app(restB, "/subscription"), map[string]any{"state": "not_started",
		"trial_ends_on": nil, "paid_until": nil, "pauses_on": nil, "access_ends_on": nil, "paused_by_menuly": false})
}

func TestResumeDoesNotOutliveTheTrial(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.clock = at(1, 10, 9, 0)
	e.pause(restA)
	e.wantStanding(restA, "paused full - trialing")

	e.clock = trialEnd.Add(time.Hour)
	e.tick(restA)
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")

	e.resume(restA)
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")
	if got := e.publicState(); got != "paused" {
		t.Errorf("public menu %s", got)
	}
	e.wantSubscription(e.login(e.owner), app(restA, "/subscription"),
		map[string]any{"state": "trial_ended", "paused_by_menuly": false, "access_ends_on": "2026-03-02"})
	e.wantEvents(restA, "menu.paused", `{"by": "menuly", "reason": "Unpaid setup"}`, `{"by": "trial"}`)
	e.wantEvents(restA, "menu.resumed", `{"by": "menuly"}`)
}

func TestPauseByMenulyKeepsTheDashboardOpen(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	f := e.floor(restA)
	e.clock = at(1, 10, 9, 0)
	table := "/api/public/tables/" + f.code
	if got := e.visitor("alpha", http.MethodGet, table); got.status != http.StatusOK {
		t.Fatalf("a guest before the pause: %d %v", got.status, got.body)
	}

	e.pause(restA)
	e.wantStanding(restA, "paused full - trialing")
	if got := e.publicState(); got != "paused" {
		t.Errorf("public menu %s", got)
	}
	for _, path := range []string{table, "/api/public/table-phones/me"} {
		if got := e.visitor("alpha", http.MethodGet, path); got.status != http.StatusNotFound {
			t.Errorf("a guest at %s: %d", path, got.status)
		}
	}
	if got := e.visitor("alpha", http.MethodPost, "/api/public/orders"); got.status != http.StatusNotFound {
		t.Errorf("a guest's order: %d", got.status)
	}

	owner := e.login(e.owner)
	versions := e.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA)
	e.expect(owner, http.MethodPost, app(restA, "/categories"), map[string]any{"name": "Soups"}, http.StatusCreated, "")
	if n := e.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA); n != versions+1 {
		t.Errorf("%d versions, want %d: a Save writes one while paused", n, versions+1)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'publishing.render'`); n == 0 {
		t.Error("no render was asked for")
	}
	if got := e.expect(owner, http.MethodGet, app(restA, "/publications/current"), nil, http.StatusOK, ""); got["state"] != "paused" {
		t.Errorf("publication %v", got)
	}
	staff := e.login(e.staff)
	e.expect(staff, http.MethodPost, app(restA, "/orders"), f.order(true, 1), http.StatusCreated, "")
	e.expect(staff, http.MethodPost, app(restA, "/orders"), f.order(false, 1), http.StatusCreated, "")
	e.wantStanding(restB, "onboarding full - -")

	e.expect(e.login(e.admin), http.MethodPost, adm(restA, "/menu-pause"), map[string]any{"reason": "Again"},
		http.StatusConflict, "already_paused")
	e.resume(restA)
	e.wantStanding(restA, "active full - trialing")
	if got := e.publicState(); got != "live" {
		t.Errorf("public menu %s", got)
	}
	if got := e.visitor("alpha", http.MethodGet, table); got.status != http.StatusOK {
		t.Errorf("a guest after the resume: %d", got.status)
	}
	e.expect(e.login(e.admin), http.MethodPost, adm(restA, "/menu-resume"), nil, http.StatusConflict, "not_paused")
	e.wantEvents(restA, "menu.resumed", `{"by": "menuly"}`)
}

func TestReasonIsRequired(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	admin := e.login(e.admin)
	long := make([]byte, 501)
	for i := range long {
		long[i] = 'a'
	}
	for _, path := range []string{"/menu-pause", "/churn"} {
		for _, reason := range []string{"", "   ", string(long)} {
			e.expect(admin, http.MethodPost, adm(restA, path), map[string]any{"reason": reason}, http.StatusUnprocessableEntity,
				"validation")
		}
		e.expect(admin, http.MethodPost, adm(restA, path), nil, http.StatusBadRequest, "invalid_request")
	}
	e.wantStanding(restA, "active full - trialing")
}

func TestPaidUntilReopens(t *testing.T) {
	for name, close := range map[string]func(e *env){
		"from read-only": func(e *env) {
			e.clock = trialEnd
			e.tick(restA)
			e.wantStanding(restA, "paused read_only trial_ended trial_ended")
		},
		"from closed": func(e *env) {
			e.clock = trialEnd.Add(31 * 24 * time.Hour)
			e.tick(restA)
			e.wantStanding(restA, "paused none recovery_ended trial_ended")
		},
		"from churned": func(e *env) {
			e.churn(restA)
			e.wantStanding(restA, "churned none churned trialing")
			e.clock = trialEnd.Add(24 * time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.publish(restA)
			close(e)
			e.pay(restA, "2026-05-31")
			e.wantStanding(restA, "active full - active")
			if got := e.publicState(); got != "live" {
				t.Errorf("public menu %s", got)
			}
			e.expect(e.login(e.owner), http.MethodPost, app(restA, "/categories"), map[string]any{"name": "Soups"},
				http.StatusCreated, "")
			e.wantSubscription(e.login(e.owner), app(restA, "/subscription"), map[string]any{"state": "active",
				"paid_until": "2026-05-31", "pauses_on": "2026-06-08", "access_ends_on": nil})
			e.wantEvents(restA, "subscription.recorded", `{"paid_until": "2026-05-31"}`)
			if n := e.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND churned_at IS NULL AND churn_reason IS NULL`,
				restA); n != 1 {
				t.Error("still churned")
			}
			if name == "from churned" {
				e.wantEvents(restA, "restaurant.reactivated", `{}`)
				e.wantEvents(restA, "restaurant.churned", `{"reason": "Closed for good"}`)
			} else {
				e.wantEvents(restA, "menu.resumed", `{"by": "trial"}`)
			}
		})
	}
}

func TestPaidUntilChecksTheDate(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	admin := e.login(e.admin)
	put := func(until string, from any, status int, code string) {
		t.Helper()
		e.expect(admin, http.MethodPut, adm(restA, "/subscription"), map[string]any{"paid_until": until, "from": from}, status, code)
	}
	// Before the trial's last day, and over 400 days ahead.
	put("2026-01-30", nil, http.StatusUnprocessableEntity, "date_too_early")
	put("2027-02-06", nil, http.StatusUnprocessableEntity, "date_too_late")
	put("2026-13-01", nil, http.StatusBadRequest, "invalid_request")
	put("2026-03-01", "2026-02-01", http.StatusConflict, "version_conflict")
	e.wantStanding(restA, "active full - trialing")
	put("2027-02-05", nil, http.StatusNoContent, "")
	put("2026-01-31", nil, http.StatusConflict, "version_conflict")
	put("2026-01-31", "2027-02-05", http.StatusNoContent, "")

	// After the trial, before today.
	e.clock = at(2, 20, 9, 0)
	admin = e.login(e.admin)
	put("2026-02-19", "2026-01-31", http.StatusUnprocessableEntity, "date_too_early")
	put("2026-02-20", "2026-01-31", http.StatusNoContent, "")
}

func TestLapsedSubscriptionPauses(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.pay(restA, "2026-02-28")
	e.clock = at(3, 1, 9, 0)
	e.tick(restA)
	e.wantStanding(restA, "active full - grace")
	e.clock = at(3, 8, 0, 0)
	before, after := e.tick(restA)
	e.wantStanding(restA, "paused read_only paid_lapse lapsed")
	if before.PausedAt != nil || after.PausedAt == nil || !after.PausedAt.Equal(at(3, 8, 0, 0)) {
		t.Errorf("paused %v then %v", before.PausedAt, after.PausedAt)
	}
	e.wantEvents(restA, "menu.paused", `{"by": "subscription"}`)
	// A second pass changes nothing and records nothing.
	e.tick(restA)
	e.wantEvents(restA, "menu.paused", `{"by": "subscription"}`)
}

func TestTrialEndOnlyForTest(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	admin := e.login(e.admin)
	move := func(rid uuid.UUID, ends time.Time, status int, code string) {
		t.Helper()
		e.expect(admin, http.MethodPut, adm(rid, "/subscription/trial-end"),
			map[string]any{"ends_at": ends.UTC().Format(time.RFC3339)}, status, code)
	}
	move(restB, at(1, 1, 9, 0), http.StatusForbidden, "test_restaurant_only")
	e.wantStanding(restB, "active full - trialing")

	move(restA, at(1, 1, 11, 0), http.StatusNoContent, "")
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")
	e.wantEvents(restA, "menu.paused", `{"by": "trial"}`)
	e.wantSubscription(admin, adm(restA, "/subscription"), map[string]any{"trial_ends_on": "2026-01-01"})
	move(restA, at(1, 5, 9, 0), http.StatusNoContent, "")
	e.wantStanding(restA, "active full - trialing")
	e.wantEvents(restA, "menu.resumed", `{"by": "trial"}`)
	// Moved past the recovery: the pause is worked out from the new end.
	move(restA, at(1, 1, 9, 0).Add(-60*24*time.Hour), http.StatusNoContent, "")
	e.wantStanding(restA, "paused none recovery_ended trial_ended")
	e.wantEvents(restA, "trial.end_moved", `{"ends_at": "2026-01-01T05:30:00Z"}`, `{"ends_at": "2026-01-05T03:30:00Z"}`,
		`{"ends_at": "2025-11-02T03:30:00Z"}`)
}

func TestNeverPublished(t *testing.T) {
	e := newEnv(t)
	admin := e.login(e.admin)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/menu-pause", map[string]any{"reason": "Unpaid setup"}},
		{http.MethodPost, "/menu-resume", nil},
		{http.MethodPut, "/subscription", map[string]any{"paid_until": "2026-03-01", "from": nil}},
		{http.MethodPut, "/subscription/trial-end", map[string]any{"ends_at": "2026-02-05T00:00:00Z"}},
		{http.MethodPost, "/churn", map[string]any{"reason": "Closed for good"}},
	} {
		e.expect(admin, c.method, adm(restA, c.path), c.body, http.StatusConflict, "not_published")
	}
	e.wantStanding(restA, "onboarding full - -")
	e.wantSubscription(admin, adm(restA, "/subscription"), map[string]any{"state": "not_started", "paused_by_menuly": false})
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE restaurant_id = $1 AND event_name LIKE 'menu.%'`, restA); n != 0 {
		t.Errorf("%d events", n)
	}
}

func TestChurnTwice(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.churn(restA)
	e.expect(e.login(e.admin), http.MethodPost, adm(restA, "/churn"), map[string]any{"reason": "Again"},
		http.StatusConflict, "already_churned")
	// A restaurant that left shows the paused page and nothing of its menu (D-31).
	got := e.visitor("alpha", http.MethodGet, "/api/public/menus/alpha")
	if got.status != http.StatusOK || got.body["state"] != "paused" || got.body["categories"] != nil {
		t.Errorf("a churned menu: %d %v", got.status, got.body)
	}
	// The trial's end is no pause to tell about at a restaurant that left.
	e.clock = trialEnd.Add(time.Hour)
	e.tick(restA)
	e.wantEvents(restA, "menu.paused")
}

func TestSessionsEndWithAccess(t *testing.T) {
	for name, close := range map[string]func(e *env, rid uuid.UUID){
		"churned": func(e *env, rid uuid.UUID) { e.churn(rid) },
		"the recovery is over": func(e *env, rid uuid.UUID) {
			e.clock = trialEnd.Add(30 * 24 * time.Hour)
			e.tick(rid)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.publish(restA)
			e.publish(restB)
			e.pay(restB, "2026-12-31")
			e.join(restB, e.manager, "manager")
			live := func(c *client) bool {
				return e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, c.user) > 0
			}
			owner, both, stranger, team := e.login(e.owner), e.login(e.manager), e.login(e.other), e.login(e.admin)
			close(e, restA)
			if live(owner) {
				t.Error("the Owner of the closed restaurant is still signed in")
			}
			if !live(both) {
				t.Error("a member of a second open restaurant was signed out")
			}
			if !live(stranger) || !live(team) {
				t.Error("someone else was signed out")
			}
			// The last open restaurant of a member ends their sessions too.
			e.churn(restB)
			if live(both) {
				t.Error("still signed in without an open restaurant")
			}
		})
	}
}

// The trial ends while the restaurant has left: the menu was never paused for
// it, so a later payment resumes nothing.
func TestChurnThenTrialEndThenPayment(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.churn(restA)
	e.clock = trialEnd.Add(time.Hour)
	e.tick(restA)
	e.wantStanding(restA, "churned none churned trial_ended")
	if got := e.text(`SELECT paused_at::text FROM subscriptions WHERE restaurant_id = $1`, restA); got != "" {
		t.Errorf("paused at %s while churned", got)
	}
	e.pay(restA, "2026-05-31")
	e.wantStanding(restA, "active full - active")
	e.wantEvents(restA, "menu.paused")
	e.wantEvents(restA, "menu.resumed")
	e.wantEvents(restA, "restaurant.reactivated", `{}`)
}

// A pause taken before the restaurant left is kept, also when a test
// restaurant's trial is moved meanwhile, and its end is told.
func TestTrialPauseThenChurnThenPayment(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.clock = trialEnd
	e.tick(restA)
	e.churn(restA)
	admin := e.login(e.admin)
	e.expect(admin, http.MethodPut, adm(restA, "/subscription/trial-end"),
		map[string]any{"ends_at": "2026-02-05T00:00:00Z"}, http.StatusNoContent, "")
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE restaurant_id = $1 AND paused_at = $2`, restA, trialEnd); n != 1 {
		t.Error("the pause taken before leaving was not kept")
	}
	e.clock = at(2, 6, 9, 0)
	e.pay(restA, "2026-05-31")
	e.wantStanding(restA, "active full - active")
	e.wantEvents(restA, "menu.paused", `{"by": "trial"}`)
	e.wantEvents(restA, "menu.resumed", `{"by": "trial"}`)
}

func TestPauseAndResumeOfAChurnedRestaurant(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	e.pause(restB)
	for _, rid := range []uuid.UUID{restA, restB} {
		e.churn(rid)
		admin := e.login(e.admin)
		e.expect(admin, http.MethodPost, adm(rid, "/menu-pause"), map[string]any{"reason": "Again"},
			http.StatusConflict, "already_churned")
		e.expect(admin, http.MethodPost, adm(rid, "/menu-resume"), nil, http.StatusConflict, "already_churned")
	}
	e.wantEvents(restA, "menu.paused")
	e.wantEvents(restB, "menu.resumed")
}

// Orders switched off after the trial's end, before the pause at 05:00: the
// menu was live until then, so the pause and the 30 days count from the settle
// that finds it due.
func TestOrdersSwitchedOffDoesNotBackdateThePause(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.floor(restA)
	e.clock = trialEnd.Add(5 * time.Minute)
	e.tick(restA)
	e.wantStanding(restA, "active full - trial_ended")

	e.exec(`UPDATE ordering_settings SET ordering_on = false WHERE restaurant_id = $1`, restA)
	e.clock = at(1, 31, 21, 0)
	owner := e.login(e.owner)
	// Not settled yet: the menu is still live, so no dashboard closes.
	e.wantSubscription(owner, app(restA, "/subscription"), map[string]any{"access_ends_on": nil})
	e.tick(restA)
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE restaurant_id = $1 AND paused_at = $2 AND access_ends_at = $3`,
		restA, at(1, 31, 21, 0), at(1, 31, 21, 0).Add(30*24*time.Hour)); n != 1 {
		t.Error("the pause was backdated")
	}
	e.wantSubscription(owner, app(restA, "/subscription"),
		map[string]any{"pauses_on": "2026-01-31", "access_ends_on": "2026-03-02"})
}
