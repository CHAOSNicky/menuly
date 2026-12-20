package content

// The HTTP endpoints of the revision workflow (T8 Task 4): submit, internal
// review, return, send, withdraw, approve, approve on behalf, request changes
// and the recording of an external approval. Each handler runs in one
// restaurant transaction and calls the workflow functions of workflow.go; the
// access middleware has checked the session, the restaurant and the route's
// capability. The review request endpoints are in reviews_handlers.go.
//
// Every path that changes a revision's state takes the locks in the order of
// workflow.go: a decision (approve, request changes) calls LockForDecision
// first; the other functions lock the item themselves.

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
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

func approved(w http.ResponseWriter, id uuid.UUID) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"approval_id": id})
}

// submitTo serves the two routes that take a draft out of draft state.
func (h *Handlers) submitTo(to string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, ok := begin(w, r)
		if !ok {
			return
		}
		var in struct {
			Version *int32 `json:"version"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
			httpx.BadRequest(w, r)
			return
		}
		if h.run(w, r, q, *in.Version, func(ctx context.Context, tx pgx.Tx) error {
			return Submit(ctx, tx, q.rid, q.rev, *in.Version, to, h.now())
		}) {
			noContent(w)
		}
	}
}

// Submit is POST …/revisions/{rev}/submit: draft to awaiting approval.
func (h *Handlers) Submit() http.HandlerFunc { return h.submitTo(StateAwaitingApproval) }

// InternalReview is POST …/revisions/{rev}/internal-review: draft to internal review.
func (h *Handlers) InternalReview() http.HandlerFunc { return h.submitTo(StateInternalReview) }

// Return is POST …/revisions/{rev}/return: internal review back to draft, with
// an optional comment. The body may be empty.
func (h *Handlers) Return(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	var in struct {
		Comment *string `json:"comment"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil && !errors.Is(err, io.EOF) {
		httpx.BadRequest(w, r)
		return
	}
	comment := ""
	if in.Comment != nil {
		comment = *in.Comment
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error { return Return(ctx, tx, q.rid, q.rev, comment) }) {
		noContent(w)
	}
}

// Send is POST …/revisions/{rev}/send: internal review to awaiting approval.
func (h *Handlers) Send(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error { return Send(ctx, tx, q.rid, q.rev, h.now()) }) {
		noContent(w)
	}
}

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

// decisionBody is the body of every decision: the hash the decider saw, and the
// fields their route adds.
type decisionBody struct {
	SHA256         *string          `json:"content_sha256"`
	Comment        *string          `json:"comment"`
	ApproverUserID *uuid.UUID       `json:"approver_user_id"`
	Evidence       *EvidenceRequest `json:"evidence"`
}

// decodeDecision reads a decision body; the hash is required and checked here (400
// when it is not 64 lowercase hexadecimal characters), the rest by the service.
func decodeDecision(w http.ResponseWriter, r *http.Request) (decisionBody, [32]byte, bool) {
	var in decisionBody
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.SHA256 == nil {
		httpx.BadRequest(w, r)
		return in, [32]byte{}, false
	}
	sha, ok := ParseSHA256(*in.SHA256)
	if !ok {
		httpx.BadRequest(w, r)
		return in, sha, false
	}
	return in, sha, true
}

// decide runs Approve in the lock order of a decision: the requests that hold
// the revision as a pending target, the item, then the revision.
func (h *Handlers) decide(w http.ResponseWriter, r *http.Request, q request, in ApproveInput) {
	var id uuid.UUID
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		if err := LockForDecision(ctx, tx, q.rid, q.rev); err != nil {
			return err
		}
		var err error
		id, err = Approve(ctx, tx, q.rid, in, h.now())
		return err
	}) {
		approved(w, id)
	}
}

// Approve is POST …/revisions/{rev}/approve: the Owner or a Manager approves a
// revision awaiting approval in the app. Content that sets or changes
// Jain-friendly or Vegan also needs content.dietary_attributes.set.
func (h *Handlers) Approve(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	in, sha, ok := decodeDecision(w, r)
	if !ok {
		return
	}
	if in.Comment != nil || in.ApproverUserID != nil {
		httpx.BadRequest(w, r)
		return
	}
	// An approver in the app gives no evidence: the service refuses it (422 evidence_not_allowed).
	h.decide(w, r, q, ApproveInput{Revision: q.rev, SHA256: sha, Approver: Approver{UserID: q.p.UserID, HasDietary: q.p.Has(authz.ContentDietaryAttributesSet)},
		Capacity: CapacityRestaurantApprover, Channel: ChannelReview, Evidence: in.Evidence.Evidence()})
}

// ApproveOnBehalf is POST …/revisions/{rev}/approve-on-behalf: the Platform
// Owner or a Menuly Admin approves on the restaurant's behalf, with evidence.
func (h *Handlers) ApproveOnBehalf(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	in, sha, ok := decodeDecision(w, r)
	if !ok {
		return
	}
	if in.Comment != nil || in.ApproverUserID != nil {
		httpx.BadRequest(w, r)
		return
	}
	h.decide(w, r, q, ApproveInput{Revision: q.rev, SHA256: sha, Approver: Approver{UserID: q.p.UserID, Internal: true, HasDietary: q.p.Has(authz.RestaurantsDietaryAttributesSet)},
		Capacity: CapacityOnBehalf, Channel: ChannelOnBehalf, Evidence: in.Evidence.Evidence()})
}

// ExternalApproval is POST …/revisions/{rev}/external-approvals: the team
// records that an Owner or Manager approved outside the app. The approver is
// who agreed, so the evidence names nobody else: a request that carries
// agreed_by_user_id is a bad request, never silently overwritten.
func (h *Handlers) ExternalApproval(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	in, sha, ok := decodeDecision(w, r)
	if !ok {
		return
	}
	if in.Comment != nil || in.ApproverUserID == nil || (in.Evidence != nil && in.Evidence.AgreedByUserID != nil) {
		httpx.BadRequest(w, r)
		return
	}
	recorder := q.p.UserID
	h.decide(w, r, q, ApproveInput{Revision: q.rev, SHA256: sha, Approver: Approver{UserID: *in.ApproverUserID},
		Capacity: CapacityRestaurantApprover, Channel: ChannelExternal, RecordedBy: &recorder, Evidence: in.Evidence.Evidence()})
}

// RequestChanges is POST …/revisions/{rev}/request-changes: the Owner or a
// Manager in the app, or the team on the restaurant's behalf with evidence. The
// revision's editors other than the decider are emailed (FR-6.7, the Notifier).
func (h *Handlers) RequestChanges(w http.ResponseWriter, r *http.Request) {
	q, ok := begin(w, r)
	if !ok {
		return
	}
	in, sha, ok := decodeDecision(w, r)
	if !ok {
		return
	}
	if in.ApproverUserID != nil {
		httpx.BadRequest(w, r)
		return
	}
	comment := "" // a missing comment is 422 comment_required, as an empty one
	if in.Comment != nil {
		comment = *in.Comment
	}
	by := Approver{UserID: q.p.UserID, Internal: q.internal}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		if err := LockForDecision(ctx, tx, q.rid, q.rev); err != nil {
			return err
		}
		if err := RequestChanges(ctx, tx, q.rid, q.rev, sha, by, comment, in.Evidence.Evidence(), h.now()); err != nil {
			return err
		}
		return h.changesRequested(ctx, tx, q.rid, q.rev, q.p.UserID)
	}) {
		noContent(w)
	}
}

// changesRequested emails the editors of a revision that was sent back, other
// than the decider (FR-6.7), through the Notifier of the handlers.
func (h *Handlers) changesRequested(ctx context.Context, tx pgx.Tx, rid, rev, decider uuid.UUID) error {
	if h.Notifier == nil {
		return nil
	}
	users, err := EditorsToNotify(ctx, tx, rid, rev, decider)
	if err != nil || len(users) == 0 {
		return err
	}
	return h.Notifier.ChangesRequested(ctx, tx, rid, rev, users)
}
