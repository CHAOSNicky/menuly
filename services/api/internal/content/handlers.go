package content

// The HTTP endpoint that withdraws a revision, and what the handlers of this
// package share. Each handler runs in one restaurant transaction and calls the
// workflow functions of workflow.go; the access middleware has checked the
// session, the restaurant and the route's capability. A Save is served by the
// catalog; the review request endpoints are in reviews_handlers.go.

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// Handlers serves the revision endpoints. Each exists in the restaurant group
// and, where the table of doc 03 §7.1 says so, in the admin group; the
// handlers are the same.
type Handlers struct {
	Pool     *pgxpool.Pool
	Now      func() time.Time // nil: time.Now
	Logger   *slog.Logger     // class B events (edit.conflict_detected, edit.validation_failed); nil: none
	Notifier Notifier         // emails of sent requests and of changes requested (Task 6); nil: none
	Live     livemenu.Hook    // takes what an onboarding approval and review decisions approve into the live menu; required
}

func (h *Handlers) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// sha256Hex is a content hash in a request: 64 lowercase hexadecimal characters.
var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ParseSHA256 reads the hash an approver names; anything but 64 lowercase
// hexadecimal characters is not a hash.
func ParseSHA256(s string) ([32]byte, bool) {
	var out [32]byte
	if !sha256Hex.MatchString(s) {
		return out, false
	}
	if _, err := hex.Decode(out[:], []byte(s)); err != nil {
		return out, false
	}
	return out, true
}

// request is who acts, from the principal the middleware put in the context,
// and what they act on: a revision (rev) or a review request (id), named in
// the class B events as target (target_type is revision or review_request).
type request struct {
	rid, rev uuid.UUID
	p        authz.Principal
	internal bool

	target     uuid.UUID
	targetType string
}

func (q request) editor() Editor { return Editor{UserID: q.p.UserID, Internal: q.internal} }

// begin reads the restaurant, the revision of the path and the principal; it
// has answered when ok is false. A path ID that is not a UUID is an unknown row.
func begin(w http.ResponseWriter, r *http.Request) (request, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return request{}, false
	}
	rev, err := uuid.Parse(chi.URLParam(r, "rev"))
	if err != nil || rev == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return request{}, false
	}
	return request{rid: p.RestaurantID, rev: rev, p: p, internal: p.Kind == "internal", target: rev, targetType: "revision"}, true
}

// run runs fn in a transaction scoped to the restaurant, with the actor of the
// audit events set, and answers an error. A stale version (expected is the one
// the caller sent) is logged as edit.conflict_detected and a validation error
// as edit.validation_failed.
func (h *Handlers) run(w http.ResponseWriter, r *http.Request, q request, expected int32, fn func(ctx context.Context, tx pgx.Tx) error) bool {
	ctx := r.Context()
	if _, ok := audit.ActorFrom(ctx); !ok {
		kind := "restaurant"
		if q.internal {
			kind = "internal"
		}
		ctx = audit.WithActor(ctx, audit.Actor{Kind: kind, UserID: q.p.UserID})
	}
	var actual int32
	err := db.InRestaurantTx(ctx, h.Pool, db.Scope{RestaurantID: q.rid, UserID: q.p.UserID}, func(tx pgx.Tx) error {
		err := fn(ctx, tx)
		if errors.Is(err, ErrVersionConflict) {
			// The version the row has now, for the event; the failed call has locked it.
			if q.targetType == "review_request" {
				if row, e := store.New(tx).GetReviewRow(ctx, store.GetReviewRowParams{RestaurantID: q.rid, ID: q.target}); e == nil {
					actual = row.Version
				}
			} else if row, e := store.New(tx).RevisionForUpdate(ctx, store.RevisionForUpdateParams{RestaurantID: q.rid, ID: q.rev}); e == nil {
				actual = row.Version
			}
		}
		return err
	})
	if err != nil {
		h.log(ctx, q, err, expected, actual)
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

// log records the class B events of a refused request.
func (h *Handlers) log(ctx context.Context, q request, err error, expected, actual int32) {
	if h.Logger == nil {
		return
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		return
	}
	switch {
	case errors.Is(err, ErrVersionConflict):
		audit.LogEvent(ctx, h.Logger, "edit.conflict_detected", slog.String("target_type", q.targetType), slog.String("target_id", q.target.String()),
			slog.Int("expected_version", int(expected)), slog.Int("actual_version", int(actual)))
	case ae.Kind == apperr.Validation:
		fields := make([]string, 0, len(ae.Fields))
		for f := range ae.Fields {
			fields = append(fields, f)
		}
		slices.Sort(fields)
		list := make([]map[string]string, 0, len(fields))
		for _, f := range fields {
			list = append(list, map[string]string{"field": f, "code": ae.Fields[f]})
		}
		audit.LogEvent(ctx, h.Logger, "edit.validation_failed", slog.String("target_type", q.targetType), slog.Any("field_errors", list))
	}
}

func noContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// Withdraw is POST …/revisions/{rev}/withdraw. The service decides from the
// kind of user which states they may withdraw.
func (h *Handlers) Withdraw(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error { return Withdraw(ctx, tx, q.rid, q.rev, q.editor()) }) {
		noContent(w)
	}
}
