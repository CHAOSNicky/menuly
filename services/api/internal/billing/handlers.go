package billing

// The HTTP endpoints of the trial and subscription: the restaurant reads its
// own, and the Menuly team pauses, records payments and records that a
// restaurant left.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// reasonMax is the length of the internal reason of a pause or of leaving.
const reasonMax = 500

// stateNotStarted: the restaurant has never been live, so no trial runs.
const stateNotStarted = "not_started"

// Handlers serves the subscription routes of both dashboards.
type Handlers struct {
	Pool *pgxpool.Pool // app_tenant
	Now  func() time.Time
}

type subscriptionJSON struct {
	State          string  `json:"state"`
	TrialEndsOn    *string `json:"trial_ends_on"`
	PaidUntil      *string `json:"paid_until"`
	PausesOn       *string `json:"pauses_on"`
	AccessEndsOn   *string `json:"access_ends_on"`
	PausedByMenuly bool    `json:"paused_by_menuly"`
}

// current is the subscription of rid as the dashboards show it: its dates are
// India's.
func current(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (subscriptionJSON, error) {
	r, err := load(ctx, tx, rid)
	if errors.Is(err, errNotPublished) {
		return subscriptionJSON{State: stateNotStarted}, nil
	}
	if err != nil {
		return subscriptionJSON{}, err
	}
	s := Work(r.facts, now)
	on := func(t *time.Time) *string {
		if t == nil {
			return nil
		}
		d := t.In(india).Format(time.DateOnly)
		return &d
	}
	out := subscriptionJSON{State: s.State, TrialEndsOn: on(&r.facts.TrialEndsAt), PausesOn: on(s.PausesAt),
		PausedByMenuly: r.facts.MenulyPausedAt != nil}
	// The dashboard has an end only once the pause took effect: before that the
	// menu is live.
	if r.facts.PausedAt != nil {
		out.AccessEndsOn = on(s.AccessEndsAt)
	}
	if p := r.facts.PaidUntil; p != nil {
		d := p.Format(time.DateOnly) // a date, not a time
		out.PaidUntil = &d
	}
	return out, nil
}

// Get is GET …/subscription, of the restaurant's dashboard and of the team's.
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	var out subscriptionJSON
	if h.run(w, r, func(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (err error) {
		out, err = current(ctx, tx, rid, h.Now())
		return err
	}) {
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

// Pause is POST …/menu-pause.
func (h *Handlers) Pause(w http.ResponseWriter, r *http.Request) {
	reason, ok := readReason(w, r)
	if !ok {
		return
	}
	h.done(w, r, func(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
		return Pause(ctx, tx, rid, reason, h.Now())
	})
}

// Resume is POST …/menu-resume.
func (h *Handlers) Resume(w http.ResponseWriter, r *http.Request) {
	h.done(w, r, func(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
		return Resume(ctx, tx, rid, h.Now())
	})
}

// Churn is POST …/churn.
func (h *Handlers) Churn(w http.ResponseWriter, r *http.Request) {
	reason, ok := readReason(w, r)
	if !ok {
		return
	}
	h.done(w, r, func(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
		return Churn(ctx, tx, rid, reason, h.Now())
	})
}

// PutPaidUntil is PUT …/subscription.
func (h *Handlers) PutPaidUntil(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PaidUntil *string `json:"paid_until"`
		From      *string `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.PaidUntil == nil {
		httpx.BadRequest(w, r)
		return
	}
	paidUntil, err := time.Parse(time.DateOnly, *in.PaidUntil)
	if err != nil {
		httpx.BadRequest(w, r)
		return
	}
	var from *time.Time
	if in.From != nil {
		d, err := time.Parse(time.DateOnly, *in.From)
		if err != nil {
			httpx.BadRequest(w, r)
			return
		}
		from = &d
	}
	h.done(w, r, func(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
		return RecordPayment(ctx, tx, rid, paidUntil, from, h.Now())
	})
}

// PutTrialEnd is PUT …/subscription/trial-end.
func (h *Handlers) PutTrialEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		EndsAt *time.Time `json:"ends_at"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.EndsAt == nil {
		httpx.BadRequest(w, r)
		return
	}
	h.done(w, r, func(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
		return MoveTrialEnd(ctx, tx, rid, *in.EndsAt, h.Now())
	})
}

// readReason reads the internal reason of the body; ok: it was not answered.
func readReason(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Reason *string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Reason == nil {
		httpx.BadRequest(w, r)
		return "", false
	}
	reason := strings.TrimSpace(*in.Reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > reasonMax {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"reason": "length"}))
		return "", false
	}
	return reason, true
}

// done runs a change and answers 204.
func (h *Handlers) done(w http.ResponseWriter, r *http.Request, fn func(context.Context, pgx.Tx, uuid.UUID) error) {
	if h.run(w, r, fn) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// run runs fn in one transaction of the request's restaurant, as its user, and
// writes the error answer when it fails.
func (h *Handlers) run(w http.ResponseWriter, r *http.Request, fn func(context.Context, pgx.Tx, uuid.UUID) error) bool {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return false
	}
	ctx := r.Context()
	if _, ok := audit.ActorFrom(ctx); !ok {
		ctx = audit.WithActor(ctx, audit.Actor{Kind: p.Kind, UserID: p.UserID})
	}
	err := db.InRestaurantTx(ctx, h.Pool, db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID}, func(tx pgx.Tx) error {
		return fn(ctx, tx, p.RestaurantID)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}
