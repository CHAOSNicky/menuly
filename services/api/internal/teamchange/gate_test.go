package teamchange_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	contentstore "github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	tenancystore "github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
	translationstore "github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

func codeOf(err error) string {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func (e *env) gate(rid uuid.UUID, a teamchange.Actor, op teamchange.Op) (teamchange.Pass, error) {
	e.t.Helper()
	var pass teamchange.Pass
	err := e.in(rid, a.UserID, func(tx pgx.Tx) (err error) {
		pass, err = teamchange.Gate(e.t.Context(), tx, rid, a, op, time.Now())
		return err
	})
	return pass, err
}

// One case per row of the rule "may the team save now?" (D-143, D-144).
func TestGate(t *testing.T) {
	e := newEnv(t)
	editor := e.internal("menuly_admin")
	draft := teamchange.Actor{UserID: editor, Internal: true, HoldsDraft: true}
	support := teamchange.Actor{UserID: e.internal("support"), Internal: true}
	restaurant := teamchange.Actor{UserID: e.user("restaurant")}

	own := e.recorded(restA, editor, time.Now().Add(-time.Hour))
	old := e.recorded(restA, editor, time.Now().Add(-25*time.Hour))
	others := e.recorded(restA, e.internal("menuly_admin"), time.Now().Add(-time.Hour))
	otherRestaurant := e.recorded(restB, editor, time.Now().Add(-time.Hour))
	with := func(a teamchange.Actor, id uuid.UUID) teamchange.Actor { a.Request = &id; return a }

	type gateCase struct {
		name  string
		actor teamchange.Actor
		op    teamchange.Op
		code  string
		ended bool
		named bool // the pass names the actor's request
	}
	run := func(cases []gateCase) {
		t.Helper()
		for _, c := range cases {
			pass, err := e.gate(restA, c.actor, c.op)
			if codeOf(err) != c.code {
				t.Errorf("%s: error %q, want %q", c.name, codeOf(err), c.code)
				continue
			}
			if pass.Ended != c.ended || (pass.Request != nil) != c.named || (c.named && *pass.Request != *c.actor.Request) {
				t.Errorf("%s: pass = %+v", c.name, pass)
			}
		}
	}

	run([]gateCase{
		{name: "onboarding, draft editor saves without a request", actor: draft},
		{name: "onboarding, a named request is not used", actor: with(draft, own)},
		{name: "onboarding, price-only member is refused", actor: support, code: "forbidden_capability"},
		{name: "onboarding, price-only member may not use a request either", actor: with(support, own), code: "forbidden_capability"},
		{name: "onboarding, restaurant actor", actor: restaurant},
	})

	for _, state := range []string{"draft", "sent_to_owner"} {
		e.exec(`DELETE FROM review_requests`)
		e.openApproval(restA, state)
		run([]gateCase{
			{name: state + " approval, team is refused", actor: draft, code: "onboarding_approval_open"},
			{name: state + " approval, support is refused", actor: support, code: "onboarding_approval_open"},
			{name: state + " approval, restaurant actor", actor: restaurant},
			{name: state + " approval, hiding is allowed", actor: draft, op: teamchange.Op{Hide: true}},
		})
	}
	e.exec(`UPDATE review_requests SET state = 'cancelled'`)
	run([]gateCase{{name: "cancelled approval no longer blocks", actor: draft}})

	e.endOnboarding(restA)
	run([]gateCase{
		{name: "ended, no request", actor: draft, code: "change_request_required"},
		{name: "ended, own request", actor: with(draft, own), ended: true, named: true},
		{name: "ended, request older than a day", actor: with(draft, old), code: "change_request_invalid"},
		{name: "ended, another person's request", actor: with(draft, others), code: "change_request_invalid"},
		{name: "ended, another restaurant's request", actor: with(draft, otherRestaurant), code: "change_request_invalid"},
		{name: "ended, unknown request", actor: with(draft, uuid.New()), code: "change_request_invalid"},
		{name: "ended, hiding needs no request", actor: draft, op: teamchange.Op{Hide: true}, ended: true},
		{name: "ended, restaurant actor", actor: restaurant},
		{name: "ended, settings lock", actor: with(draft, own), op: teamchange.Op{UpdatesRestaurant: true}, ended: true, named: true},
	})
}

// A restaurant past onboarding by its status, not only by an approval.
func TestEnded(t *testing.T) {
	e := newEnv(t)
	ended := func() (ok bool) {
		t.Helper()
		if err := e.in(restA, e.user("restaurant"), func(tx pgx.Tx) (err error) {
			ok, err = teamchange.Ended(t.Context(), tx, restA)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if ended() {
		t.Fatal("a new restaurant has ended onboarding")
	}
	e.exec(`UPDATE restaurants SET status = 'active' WHERE id = $1`, restA)
	if !ended() {
		t.Fatal("an active restaurant is still in onboarding")
	}
}

// The Owner is told of the team's changes after onboarding, and of every diet
// confirmation the team recorded.
func TestTell(t *testing.T) {
	e := newEnv(t)
	editor := e.internal("menuly_admin")
	request := e.recorded(restA, editor, time.Now())
	team := teamchange.Actor{UserID: editor, Internal: true}
	tell := func(a teamchange.Actor, p teamchange.Pass, kind teamchange.Kind) int {
		t.Helper()
		before := e.count(`SELECT count(*) FROM team_changes`)
		if err := e.in(restA, a.UserID, func(tx pgx.Tx) error {
			return p.Tell(t.Context(), tx, restA, a, teamchange.Change{Kind: kind, SubjectType: "item", SubjectID: uuid.New(),
				EventID: uuid.New(), Detail: teamchange.Detail{Fields: []string{"name"}}}, time.Now())
		}); err != nil {
			t.Fatal(err)
		}
		return e.count(`SELECT count(*) FROM team_changes`) - before
	}
	ended := teamchange.Pass{Ended: true, Request: &request}
	if n := tell(team, ended, teamchange.KindText); n != 1 {
		t.Errorf("team change after onboarding: %d rows", n)
	}
	if n := tell(team, teamchange.Pass{}, teamchange.KindText); n != 0 {
		t.Errorf("team change in onboarding: %d rows", n)
	}
	if n := tell(team, teamchange.Pass{}, teamchange.KindDietary); n != 1 {
		t.Errorf("recorded confirmation in onboarding: %d rows", n)
	}
	if n := tell(teamchange.Actor{UserID: e.user("restaurant")}, ended, teamchange.KindText); n != 0 {
		t.Errorf("restaurant change: %d rows", n)
	}
}

// The rows are kept as written: the database refuses the API role a change.
func TestChangeRequestAppendOnly(t *testing.T) {
	e := newEnv(t)
	editor := e.internal("menuly_admin")
	id := e.recorded(restA, editor, time.Now())
	for _, sql := range []string{
		`UPDATE change_requests SET note = 'changed' WHERE id = $1`,
		`DELETE FROM change_requests WHERE id = $1`,
	} {
		err := e.in(restA, editor, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), sql, id)
			return err
		})
		if err == nil || !slices.Contains([]string{"42501"}, sqlState(err)) {
			t.Errorf("%s: %v, want permission denied", sql, err)
		}
	}
}

// While a transaction holds the restaurant row for an update, another one can
// still insert a row that refers to the restaurant: it may hold a lock that the
// first one waits for, and the two would deadlock.
func TestRestaurantLockLetsReferencesIn(t *testing.T) {
	e := newEnv(t)
	owner := e.user("restaurant")
	recorder := e.internal("menuly_admin")
	locks := map[string]func(tx pgx.Tx) error{
		"the gate": func(tx pgx.Tx) error {
			_, err := teamchange.Gate(t.Context(), tx, restA, teamchange.Actor{UserID: owner}, teamchange.Op{UpdatesRestaurant: true}, time.Now())
			return err
		},
		"the onboarding approval": func(tx pgx.Tx) error {
			_, err := contentstore.New(tx).LockOnboardingRestaurant(t.Context(), restA)
			return err
		},
		"the languages": func(tx pgx.Tx) error {
			_, err := translationstore.New(tx).EnabledLocalesForUpdate(t.Context(), restA)
			return err
		},
		"the menu settings": func(tx pgx.Tx) error {
			_, err := tenancystore.New(tx).MenuSettingsForUpdate(t.Context(), restA)
			return err
		},
		"the role switches": func(tx pgx.Tx) error {
			_, err := tenancystore.New(tx).LockRestaurant(t.Context(), restA)
			return err
		},
	}
	for name, lock := range locks {
		err := e.in(restA, owner, func(tx pgx.Tx) error {
			if err := lock(tx); err != nil {
				return err
			}
			return e.in(restA, recorder, func(other pgx.Tx) error {
				if _, err := other.Exec(t.Context(), `SET LOCAL lock_timeout = '500ms'`); err != nil {
					return err
				}
				_, err := other.Exec(t.Context(), `INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
					VALUES ($1, $2, 'Test Owner', 'phone', now(), 'Test note', $3, now())`, uuid.New(), restA, recorder)
				return err
			})
		})
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The team's change (FOR SHARE) still waits for the approval of the menu.
func TestRestaurantLockHoldsTheGate(t *testing.T) {
	e := newEnv(t)
	editor := e.internal("menuly_admin")
	err := e.in(restA, editor, func(tx pgx.Tx) error {
		if _, err := contentstore.New(tx).LockOnboardingRestaurant(t.Context(), restA); err != nil {
			return err
		}
		return e.in(restA, editor, func(other pgx.Tx) error {
			if _, err := other.Exec(t.Context(), `SET LOCAL lock_timeout = '500ms'`); err != nil {
				return err
			}
			_, err := teamchange.Gate(t.Context(), other, restA, teamchange.Actor{UserID: editor, Internal: true, HoldsDraft: true}, teamchange.Op{}, time.Now())
			return err
		})
	})
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "55P03" {
		t.Errorf("the gate passed the lock: %v", err)
	}
}
