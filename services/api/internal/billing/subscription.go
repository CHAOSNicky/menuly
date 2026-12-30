package billing

// The stored standing: reading the facts, working the rule out and writing what
// changed, and the changes the Menuly team makes to the facts.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/billing/store"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/ordering"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

var (
	errNotPublished   = apperr.New(apperr.Conflict, "not_published", "The menu has not been published yet.")
	errAlreadyPaused  = apperr.New(apperr.Conflict, "already_paused", "Menuly has paused this menu already.")
	errNotPaused      = apperr.New(apperr.Conflict, "not_paused", "Menuly has not paused this menu.")
	errAlreadyChurned = apperr.New(apperr.Conflict, "already_churned", "This restaurant has left Menuly already.")
	errVersion        = apperr.New(apperr.Conflict, "version_conflict",
		"The date paid until has changed since you saw it; reload and try again.")
	errTooEarly = apperr.New(apperr.Validation, "date_too_early",
		"The date must not be before today or before the last day of the trial.")
	errTooLate  = apperr.New(apperr.Validation, "date_too_late", "The date must be within 400 days.")
	errTestOnly = apperr.New(apperr.Forbidden, "test_restaurant_only", "Only a test restaurant's trial can be moved.")
)

// daysAhead is how far ahead a date paid until may be.
const daysAhead = 400

// The causes of menu.paused and menu.resumed (doc 09 §4.7).
const (
	byMenuly       = "menuly"
	byTrial        = "trial"
	bySubscription = "subscription"
)

const kindTest = "test"

// restaurant is what is stored of a restaurant's standing.
type restaurant struct {
	kind        string
	facts       Facts
	standing    Standing
	churnReason string
}

// change alters the facts of a restaurant for one of the team's actions and
// returns the events that say so.
type change func(r *restaurant) ([]audit.Event, error)

// Settle works out the standing of rid at now from its stored facts, stores it
// when it differs and records the automatic pause or its end. It runs as the
// worker or, for the team, as the API, in a transaction of the restaurant. It
// holds the restaurant row, so it comes before the publish lock.
func Settle(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (before, after Standing, err error) {
	return settle(ctx, tx, rid, now, nil)
}

// Start begins the trial of rid, whose menu went live at publishedAt (D-05).
func Start(ctx context.Context, tx pgx.Tx, rid uuid.UUID, publishedAt time.Time) error {
	q := store.New(tx)
	if _, err := q.LockRestaurant(ctx, rid); err != nil {
		return fmt.Errorf("lock restaurant: %w", err)
	}
	ends := publishedAt.Add(trialLength)
	n, err := q.InsertSubscription(ctx, store.InsertSubscriptionParams{RestaurantID: rid,
		StartsAt: stamp(publishedAt), EndsAt: stamp(ends)})
	if err != nil {
		return fmt.Errorf("start the trial: %w", err)
	}
	if n == 1 {
		if err := record(ctx, tx, rid, event("trial.started", map[string]any{"first_published_at": utc(publishedAt),
			"trial_days": trialDays, "trial_ends_at": utc(ends)})); err != nil {
			return err
		}
	}
	_, _, err = Settle(ctx, tx, rid, publishedAt)
	return err
}

// Pause is Menuly's own pause of a menu (D-198), for reason, which is internal.
func Pause(ctx context.Context, tx pgx.Tx, rid uuid.UUID, reason string, now time.Time) error {
	_, after, err := settle(ctx, tx, rid, now, func(r *restaurant) ([]audit.Event, error) {
		if r.facts.ChurnedAt != nil {
			return nil, errAlreadyChurned
		}
		if r.facts.MenulyPausedAt != nil {
			return nil, errAlreadyPaused
		}
		r.facts.MenulyPausedAt = &now
		return []audit.Event{event("menu.paused", map[string]any{"by": byMenuly, "reason": reason})}, nil
	})
	// Where the trial or subscription paused the menu already, the Owner was told
	// of that pause and can change nothing.
	if err != nil || after.PausedAt != nil {
		return err
	}
	return tell(ctx, tx, rid, noticeMenulyPaused, now)
}

// Resume ends Menuly's pause, and no other. The Owner is told that the menu is
// back only when no other pause is left.
func Resume(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) error {
	_, after, err := settle(ctx, tx, rid, now, func(r *restaurant) ([]audit.Event, error) {
		if r.facts.ChurnedAt != nil {
			return nil, errAlreadyChurned
		}
		if r.facts.MenulyPausedAt == nil {
			return nil, errNotPaused
		}
		r.facts.MenulyPausedAt = nil
		return []audit.Event{event("menu.resumed", map[string]any{"by": byMenuly})}, nil
	})
	if err != nil || after.Status != statusActive {
		return err
	}
	return tell(ctx, tx, rid, noticeMenulyResumed, now)
}

// Churn records that the restaurant left Menuly, for reason (D-31).
func Churn(ctx context.Context, tx pgx.Tx, rid uuid.UUID, reason string, now time.Time) error {
	_, _, err := settle(ctx, tx, rid, now, func(r *restaurant) ([]audit.Event, error) {
		if r.facts.ChurnedAt != nil {
			return nil, errAlreadyChurned
		}
		r.facts.ChurnedAt, r.churnReason = &now, reason
		return []audit.Event{event("restaurant.churned", map[string]any{"reason": reason})}, nil
	})
	return err
}

// RecordPayment records that rid is paid until the day of paidUntil, which
// opens a paused or closed restaurant again. from is the date the team saw, nil
// for none.
func RecordPayment(ctx context.Context, tx pgx.Tx, rid uuid.UUID, paidUntil time.Time, from *time.Time, now time.Time) error {
	before, after, err := settle(ctx, tx, rid, now, func(r *restaurant) ([]audit.Event, error) {
		seen := r.facts.PaidUntil
		if (seen == nil) != (from == nil) || (seen != nil && !day(*seen).Equal(day(*from))) {
			return nil, errVersion
		}
		today := day(now.In(india))
		switch {
		case day(paidUntil).Before(today), day(paidUntil).Before(day(r.facts.TrialEndsAt.In(india))):
			return nil, errTooEarly
		case day(paidUntil).After(today.AddDate(0, 0, daysAhead)):
			return nil, errTooLate
		}
		var events []audit.Event
		if r.facts.ChurnedAt != nil {
			r.facts.ChurnedAt, r.churnReason = nil, ""
			events = append(events, event("restaurant.reactivated", map[string]any{}))
		}
		r.facts.PaidUntil = &paidUntil
		return append(events, event("subscription.recorded", map[string]any{"paid_until": paidUntil.Format(time.DateOnly)})), nil
	})
	if err != nil {
		return err
	}
	return tellOfMenuly(ctx, tx, rid, before, after, now)
}

// MoveTrialEnd moves the end of a test restaurant's trial, so that its pause and
// reminders can be tried in minutes. A real restaurant's trial never moves
// (D-04).
func MoveTrialEnd(ctx context.Context, tx pgx.Tx, rid uuid.UUID, endsAt, now time.Time) error {
	before, after, err := settle(ctx, tx, rid, now, func(r *restaurant) ([]audit.Event, error) {
		if r.kind != kindTest {
			return nil, errTestOnly
		}
		// The pause is worked out from the new end; at a restaurant that left,
		// the one taken before stays.
		r.facts.TrialEndsAt, r.facts.PlannedAt = endsAt, nil
		if r.facts.ChurnedAt == nil {
			r.facts.PausedAt = nil
		}
		return []audit.Event{event("trial.end_moved", map[string]any{"ends_at": utc(endsAt)})}, nil
	})
	if err != nil {
		return err
	}
	return tellOfMenuly(ctx, tx, rid, before, after, now)
}

// tellOfMenuly tells the Owner what a payment or a moved trial end makes true
// of Menuly's pause. When the menu goes live and the last notice of Menuly's
// that was sent said it was paused, they are told that it is back: Resume told
// nothing while the other pause was on. When the automatic pause ends and
// Menuly's stays, they are told of that one: Pause told nothing while that one
// was on. An email of it sent since this pause began counts, so it is not told
// twice.
func tellOfMenuly(ctx context.Context, tx pgx.Tx, rid uuid.UUID, before, after Standing, now time.Time) error {
	q := store.New(tx)
	if before.Status != statusActive && after.Status == statusActive {
		untold, err := q.MenulyResumeUntold(ctx, rid)
		if err != nil {
			return fmt.Errorf("check what was told of Menuly's pause: %w", err)
		}
		if !untold {
			return nil
		}
		return tell(ctx, tx, rid, noticeMenulyResumed, now)
	}
	if before.PausedAt == nil || after.PausedAt != nil {
		return nil
	}
	untold, err := q.MenulyPauseUntold(ctx, rid)
	if err != nil {
		return fmt.Errorf("check what was told of Menuly's pause: %w", err)
	}
	if !untold {
		return nil
	}
	return tell(ctx, tx, rid, noticeMenulyPaused, now)
}

func settle(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time, apply change) (before, after Standing, err error) {
	q := store.New(tx)
	if _, err = q.LockRestaurant(ctx, rid); err != nil {
		return before, after, fmt.Errorf("lock restaurant: %w", err)
	}
	r, err := load(ctx, tx, rid)
	if err != nil {
		return before, after, err
	}
	before = r.standing
	var events []audit.Event
	if apply != nil {
		if events, err = apply(&r); err != nil {
			return before, after, err
		}
	}
	after = Work(r.facts, now)
	if apply == nil && before.same(after) {
		return before, after, nil
	}
	if err = write(ctx, q, rid, r, after, now); err != nil {
		return before, after, err
	}
	for _, e := range append(events, automatic(before, after, r.facts)...) {
		if err = record(ctx, tx, rid, e); err != nil {
			return before, after, err
		}
	}
	if before.Access != accessNone && after.Access == accessNone {
		err = closeDashboard(ctx, tx, rid, after, now)
	}
	return before, after, err
}

// closeDashboard ends the sessions of those who lost their last dashboard, and
// records the end of the recovery period when that is what closed it.
func closeDashboard(ctx context.Context, tx pgx.Tx, rid uuid.UUID, after Standing, now time.Time) error {
	ended, err := identity.EndClosedSessions(ctx, tx, rid, now)
	if err != nil || after.AccessReason != reasonRecoveryEnded {
		return err
	}
	return record(ctx, tx, rid, event("trial.recovery_period_ended", map[string]any{
		"recovery_ends_at": utc(*after.AccessEndsAt), "subscription_state": after.State, "sessions_revoked": ended}))
}

// automatic are the events of what the passing of time, or a moved fact, did:
// the extra days that start, the pause of the trial's or subscription's end and
// its end. A restaurant that left has no pause to tell of.
func automatic(before, after Standing, f Facts) []audit.Event {
	if after.Status == statusChurned {
		return nil
	}
	cause := func(s Standing) map[string]any {
		if s.State == stateLapsed {
			return map[string]any{"by": bySubscription}
		}
		return map[string]any{"by": byTrial}
	}
	graceEnds := func() map[string]any { return map[string]any{"grace_ends_at": utc(graceEnd(*f.PaidUntil))} }
	var out []audit.Event
	// The extra days began, or passed whole while the worker was down.
	if before.State != stateGrace && after.State == stateGrace ||
		before.State == stateActive && after.State == stateLapsed {
		out = append(out, event("subscription.grace_started", graceEnds()))
	}
	switch {
	case before.PausedAt == nil && after.PausedAt != nil:
		switch after.State {
		case stateTrialEnded:
			out = append(out, event("trial.expired", map[string]any{
				"trial_ends_at": utc(f.TrialEndsAt), "recovery_ends_at": utc(*after.AccessEndsAt)}))
		case stateLapsed:
			out = append(out, event("subscription.grace_ended", graceEnds()))
		}
		out = append(out, event("menu.paused", cause(after)))
	case before.PausedAt != nil && after.PausedAt == nil:
		out = append(out, event("menu.resumed", cause(before)))
	}
	return out
}

// same says whether nothing is to be written for o.
func (s Standing) same(o Standing) bool {
	at := func(a, b *time.Time) bool {
		if a == nil || b == nil {
			return a == b
		}
		return a.Equal(*b)
	}
	return s.Status == o.Status && s.Access == o.Access && s.AccessReason == o.AccessReason && s.State == o.State &&
		at(s.PausesAt, o.PausesAt) && at(s.PausedAt, o.PausedAt) && at(s.AccessEndsAt, o.AccessEndsAt)
}

// load reads what is stored of rid; errNotPublished when its trial never began.
func load(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (restaurant, error) {
	row, err := store.New(tx).StoredStanding(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return restaurant{}, errNotPublished
	}
	if err != nil {
		return restaurant{}, fmt.Errorf("load the standing: %w", err)
	}
	orders, err := ordering.LoadSettings(ctx, tx, rid)
	if err != nil {
		return restaurant{}, err
	}
	var paidUntil *time.Time
	if row.PaidUntil.Valid {
		paidUntil = &row.PaidUntil.Time
	}
	return restaurant{
		kind: row.Kind, churnReason: row.ChurnReason.String,
		facts: Facts{FirstPublishedAt: row.TrialStartsAt.Time, TrialEndsAt: row.TrialEndsAt.Time, PaidUntil: paidUntil,
			TakesOrders: orders.On, PausedAt: timeOf(row.PausedAt), MenulyPausedAt: timeOf(row.MenulyPausedAt),
			PlannedAt: timeOf(row.PausesAt), ChurnedAt: timeOf(row.ChurnedAt)},
		standing: Standing{Status: row.Status, Access: row.DashboardAccess, AccessReason: row.DashboardAccessReason.String,
			State: row.State, PausesAt: timeOf(row.PausesAt), PausedAt: timeOf(row.PausedAt),
			AccessEndsAt: timeOf(row.AccessEndsAt)},
	}, nil
}

// write stores the facts of r and the standing s.
func write(ctx context.Context, q *store.Queries, rid uuid.UUID, r restaurant, s Standing, now time.Time) error {
	self, err := q.MayWriteStanding(ctx)
	if err != nil {
		return fmt.Errorf("check the writer: %w", err)
	}
	reason := pgtype.Text{String: s.AccessReason, Valid: s.AccessReason != ""}
	churnReason := pgtype.Text{String: r.churnReason, Valid: r.facts.ChurnedAt != nil}
	paidUntil := pgtype.Date{}
	if r.facts.PaidUntil != nil {
		paidUntil = pgtype.Date{Time: day(*r.facts.PaidUntil), Valid: true}
	}
	if !self {
		err := q.SetRestaurantStanding(ctx, store.SetRestaurantStandingParams{RestaurantID: rid, Status: s.Status,
			DashboardAccess: s.Access, DashboardAccessReason: reason, MenulyPausedAt: stampOf(r.facts.MenulyPausedAt),
			ChurnedAt: stampOf(r.facts.ChurnedAt), ChurnReason: churnReason, State: s.State,
			TrialEndsAt: stamp(r.facts.TrialEndsAt), PaidUntil: paidUntil, PausesAt: stampOf(s.PausesAt),
			PausedAt: stampOf(s.PausedAt), AccessEndsAt: stampOf(s.AccessEndsAt), Now: stamp(now)})
		if err != nil {
			return fmt.Errorf("store the standing: %w", err)
		}
		return nil
	}
	if err := q.WriteRestaurantStanding(ctx, store.WriteRestaurantStandingParams{RestaurantID: rid, Status: s.Status,
		DashboardAccess: s.Access, DashboardAccessReason: reason, MenulyPausedAt: stampOf(r.facts.MenulyPausedAt),
		ChurnedAt: stampOf(r.facts.ChurnedAt), ChurnReason: churnReason, Now: stamp(now)}); err != nil {
		return fmt.Errorf("store the restaurant's standing: %w", err)
	}
	if err := q.WriteSubscription(ctx, store.WriteSubscriptionParams{RestaurantID: rid, State: s.State,
		TrialEndsAt: stamp(r.facts.TrialEndsAt), PaidUntil: paidUntil, PausesAt: stampOf(s.PausesAt),
		PausedAt: stampOf(s.PausedAt), AccessEndsAt: stampOf(s.AccessEndsAt), Now: stamp(now)}); err != nil {
		return fmt.Errorf("store the subscription: %w", err)
	}
	return nil
}

func event(name string, payload map[string]any) audit.Event {
	return audit.Event{Name: name, Payload: payload}
}

// record writes e as an event of the restaurant.
func record(ctx context.Context, tx pgx.Tx, rid uuid.UUID, e audit.Event) error {
	e.RestaurantID, e.TargetType, e.TargetID = rid, "restaurant", rid
	_, err := audit.Record(ctx, tx, e)
	return err
}

// day is the date of t, without its time.
func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func stamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func stampOf(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return stamp(*t)
}

func timeOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
