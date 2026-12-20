package content

// The HTTP endpoints of the revision workflow (T8 Task 4): submit, internal
// review, return, send, withdraw, approve, approve on behalf, request changes
// and the recording of an external approval. Each handler runs in one
// restaurant transaction and calls the workflow functions of workflow.go; the
// access middleware has checked the session, the restaurant and the route's
// capability. Review requests are Task 5.
//
// Every path that changes a revision's state takes the locks in the order of
// workflow.go: a decision (approve, request changes) calls LockForDecision
// first; the other functions lock the item themselves.

import (
	"context"
	"encoding/hex"
	"encoding/json"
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
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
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

// Review requests (T8 Task 5). The restaurant sees sent and closed requests;
// the team sees every request of the restaurant in the path. The restaurant ID
// is the route's, never the body's.

// reviewSummaryJSON is a review request without its targets. The assignee is
// an internal user, so it is null for a restaurant user.
type reviewSummaryJSON struct {
	ID                    uuid.UUID  `json:"id"`
	Title                 string     `json:"title"`
	State                 string     `json:"state"`
	AssignedTo            *uuid.UUID `json:"assigned_to"`
	SentAt                *string    `json:"sent_at"`
	FirstViewedAt         *string    `json:"first_viewed_at"`
	ClosedAt              *string    `json:"closed_at"`
	CreatedAt             string     `json:"created_at"`
	Version               int32      `json:"version"`
	TargetCount           int32      `json:"target_count"`
	PendingCount          int32      `json:"pending_count"`
	ApprovedCount         int32      `json:"approved_count"`
	ChangesRequestedCount int32      `json:"changes_requested_count"`
}

func rfc3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func summaryJSON(r ReviewRequest, internal bool) reviewSummaryJSON {
	out := reviewSummaryJSON{ID: r.ID, Title: r.Title, State: r.State, SentAt: rfc3339(r.SentAt), FirstViewedAt: rfc3339(r.FirstViewedAt), ClosedAt: rfc3339(r.ClosedAt),
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), Version: r.Version, TargetCount: r.TargetCount, PendingCount: r.PendingCount,
		ApprovedCount: r.ApprovedCount, ChangesRequestedCount: r.ChangesRequestedCount}
	if internal {
		out.AssignedTo = r.AssignedTo
	}
	return out
}

type offerJSON struct {
	PriceEntryID uuid.UUID `json:"price_entry_id"`
	AmountPaise  int64     `json:"amount_paise"`
}

// itemContentJSON is the governed content of an item in a response (the shape
// of the menu read's content).
type itemContentJSON struct {
	NameEN         string      `json:"name_en"`
	DescriptionEN  *string     `json:"description_en"`
	IngredientsEN  []string    `json:"ingredients_en"`
	PortionEN      *string     `json:"portion_en"`
	DietaryClass   *string     `json:"dietary_class"`
	JainFriendly   bool        `json:"jain_friendly"`
	Vegan          bool        `json:"vegan"`
	AllergenState  string      `json:"allergen_state"`
	AllergenCodes  []string    `json:"allergen_codes"`
	Offers         []offerJSON `json:"offers"`
	OfferValidFrom *string     `json:"offer_valid_from"`
	OfferValidTo   *string     `json:"offer_valid_to"`
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func contentJSONOf(c ItemContent) itemContentJSON {
	offers := make([]offerJSON, 0, len(c.Offers))
	for _, o := range c.Offers {
		offers = append(offers, offerJSON(o))
	}
	return itemContentJSON{NameEN: c.NameEN, DescriptionEN: orNil(c.DescriptionEN), IngredientsEN: nonNilSlice(c.IngredientsEN), PortionEN: orNil(c.PortionEN),
		DietaryClass: orNil(c.DietaryClass), JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: c.AllergenState, AllergenCodes: nonNilSlice(c.AllergenCodes),
		Offers: offers, OfferValidFrom: rfc3339(c.OfferValidFrom), OfferValidTo: rfc3339(c.OfferValidTo)}
}

type reviewTargetJSON struct {
	TargetID      uuid.UUID            `json:"target_id"`
	Decision      string               `json:"decision"`
	Comment       *string              `json:"comment"`
	DecidedAt     *string              `json:"decided_at"`
	ItemID        uuid.UUID            `json:"item_id"`
	RevisionID    uuid.UUID            `json:"revision_id"`
	RevisionNo    int32                `json:"revision_no"`
	RevisionState string               `json:"revision_state"`
	ContentSHA256 string               `json:"content_sha256"`
	Content       itemContentJSON      `json:"content"`
	Approved      *approvedContentJSON `json:"approved"`
	ChangedFields []string             `json:"changed_fields"`
	Prices        []priceEntryJSON     `json:"prices"`
}

type approvedContentJSON struct {
	RevisionID uuid.UUID       `json:"revision_id"`
	RevisionNo int32           `json:"revision_no"`
	Content    itemContentJSON `json:"content"`
}

type priceEntryJSON struct {
	ID          uuid.UUID `json:"id"`
	LabelCode   *string   `json:"label_code"`
	LabelCustom *string   `json:"label_custom"`
	AmountPaise int64     `json:"amount_paise"`
}

type reviewDetailJSON struct {
	reviewSummaryJSON
	Targets []reviewTargetJSON `json:"targets"`
}

func detailJSON(d ReviewDetail, internal bool) reviewDetailJSON {
	out := reviewDetailJSON{reviewSummaryJSON: summaryJSON(d.ReviewRequest, internal), Targets: make([]reviewTargetJSON, 0, len(d.Targets))}
	for _, t := range d.Targets {
		j := reviewTargetJSON{TargetID: t.ID, Decision: t.Decision, Comment: orNil(t.Comment), DecidedAt: rfc3339(t.DecidedAt), ItemID: t.ItemID, RevisionID: t.RevisionID,
			RevisionNo: t.RevisionNo, RevisionState: t.RevisionState, ContentSHA256: hex.EncodeToString(t.SHA256[:]), Content: contentJSONOf(t.Content),
			ChangedFields: nonNilSlice(t.ChangedFields)}
		if t.Approved != nil {
			j.Approved = &approvedContentJSON{t.Approved.RevisionID, t.Approved.RevisionNo, contentJSONOf(t.Approved.Content)}
		}
		for _, p := range t.Prices {
			j.Prices = append(j.Prices, priceEntryJSON(p))
		}
		j.Prices = nonNilSlice(j.Prices)
		out.Targets = append(out.Targets, j)
	}
	return out
}

// beginReview reads the principal and the review request of the path.
func beginReview(w http.ResponseWriter, r *http.Request) (request, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return request{}, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return request{}, false
	}
	return request{rid: p.RestaurantID, p: p, internal: p.Kind == "internal", target: id, targetType: "review_request"}, true
}

// visibleToRestaurant says whether a restaurant user sees a request: sent and
// closed ones, never a draft or a cancelled one.
func visibleToRestaurant(state string) bool {
	return state == ReviewSent || state == ReviewCompleted || state == ReviewPartiallyCompleted
}

// ListReviews is GET …/review-requests: the restaurant's requests, the latest first.
func (h *Handlers) ListReviews(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	internal := p.Kind == "internal"
	states := []string{ReviewSent, ReviewCompleted, ReviewPartiallyCompleted}
	if internal {
		states = append(states, ReviewDraft, ReviewCancelled)
	}
	var list []ReviewRequest
	q := request{rid: p.RestaurantID, p: p, internal: internal}
	if !h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		list, err = ListReviews(ctx, tx, q.rid, states)
		return err
	}) {
		return
	}
	out := make([]reviewSummaryJSON, 0, len(list))
	for _, rr := range list {
		out = append(out, summaryJSON(rr, internal))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"review_requests": out})
}

// GetReview is GET …/review-requests/{id}: the request with its targets. The
// first open by a restaurant user sets first_viewed_at.
func (h *Handlers) GetReview(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var d ReviewDetail
	if !h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if d, err = GetReview(ctx, tx, q.rid, q.target); err != nil {
			return err
		}
		if q.internal {
			return nil
		}
		if !visibleToRestaurant(d.State) {
			return errReviewNotFound
		}
		now := h.now()
		first, err := MarkViewed(ctx, tx, q.rid, q.target, now)
		if first {
			t := now.UTC()
			d.FirstViewedAt = &t
		}
		return err
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, detailJSON(d, q.internal))
}

// optionalUUID is a JSON field that may be absent (not changed), null (cleared)
// or an ID.
type optionalUUID struct {
	Set   bool
	Value *uuid.UUID
}

func (o *optionalUUID) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		return nil
	}
	var id uuid.UUID
	if err := json.Unmarshal(b, &id); err != nil {
		return err
	}
	o.Value = &id
	return nil
}

// CreateReview is POST …/review-requests (the team): a draft request.
func (h *Handlers) CreateReview(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var in struct {
		Title       *string      `json:"title"`
		AssignedTo  optionalUUID `json:"assigned_to"`
		RevisionIDs []uuid.UUID  `json:"revision_ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	title := ""
	if in.Title != nil {
		title = *in.Title
	}
	q := request{rid: p.RestaurantID, p: p, internal: true, targetType: "review_request"}
	var out ReviewRequest
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = CreateReview(ctx, tx, q.rid, p.UserID, title, in.AssignedTo.Value, in.RevisionIDs)
		return err
	}) {
		httpx.WriteJSON(w, http.StatusCreated, summaryJSON(out, true))
	}
}

// UpdateReview is PATCH …/review-requests/{id}: title, assignee and targets of a
// draft, the assignee of a sent request.
func (h *Handlers) UpdateReview(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var in struct {
		Version     *int32       `json:"version"`
		Title       *string      `json:"title"`
		AssignedTo  optionalUUID `json:"assigned_to"`
		RevisionIDs *[]uuid.UUID `json:"revision_ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return
	}
	patch := ReviewPatch{Title: in.Title, SetAssignee: in.AssignedTo.Set, Assignee: in.AssignedTo.Value, Revisions: in.RevisionIDs}
	var out ReviewRequest
	if h.run(w, r, q, *in.Version, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = UpdateReview(ctx, tx, q.rid, q.target, *in.Version, patch)
		return err
	}) {
		httpx.WriteJSON(w, http.StatusOK, summaryJSON(out, true))
	}
}

// versionBody reads the body of the send and cancel routes: the request's version.
func versionBody(w http.ResponseWriter, r *http.Request) (int32, bool) {
	var in struct {
		Version *int32 `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Version == nil {
		httpx.BadRequest(w, r)
		return 0, false
	}
	return *in.Version, true
}

// SendReview is POST …/review-requests/{id}/send (the team). The Owner and every
// active Manager are emailed through the Notifier.
func (h *Handlers) SendReview(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	version, ok := versionBody(w, r)
	if !ok {
		return
	}
	if h.run(w, r, q, version, func(ctx context.Context, tx pgx.Tx) error {
		users, err := SendReview(ctx, tx, q.rid, q.target, version, h.now())
		if err != nil || h.Notifier == nil {
			return err
		}
		return h.Notifier.ReviewSent(ctx, tx, q.rid, q.target, users)
	}) {
		noContent(w)
	}
}

// CancelReview is POST …/review-requests/{id}/cancel (the team).
func (h *Handlers) CancelReview(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	version, ok := versionBody(w, r)
	if !ok {
		return
	}
	if h.run(w, r, q, version, func(ctx context.Context, tx pgx.Tx) error {
		return CancelReview(ctx, tx, q.rid, q.target, version, h.now())
	}) {
		noContent(w)
	}
}

// DecideReview is POST …/review-requests/{id}/decisions: the Owner or a Manager
// decides targets in the app; the team decides on the restaurant's behalf with
// evidence (D-101). All the decisions are applied or none.
func (h *Handlers) DecideReview(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var in struct {
		Decisions *[]struct {
			TargetID *uuid.UUID `json:"target_id"`
			Decision *string    `json:"decision"`
			SHA256   *string    `json:"content_sha256"`
			Comment  *string    `json:"comment"`
		} `json:"decisions"`
		Evidence *EvidenceRequest `json:"evidence"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Decisions == nil {
		httpx.BadRequest(w, r)
		return
	}
	decisions := make([]Decision, 0, len(*in.Decisions))
	for _, d := range *in.Decisions {
		if d.TargetID == nil || d.Decision == nil || d.SHA256 == nil {
			httpx.BadRequest(w, r)
			return
		}
		sha, ok := ParseSHA256(*d.SHA256)
		if !ok {
			httpx.BadRequest(w, r)
			return
		}
		dec := Decision{TargetID: *d.TargetID, Decision: *d.Decision, SHA256: sha}
		if d.Comment != nil {
			dec.Comment = *d.Comment
		}
		decisions = append(decisions, dec)
	}
	by := Approver{UserID: q.p.UserID, HasDietary: q.p.Has(authz.ContentDietaryAttributesSet)}
	if q.internal {
		by = Approver{UserID: q.p.UserID, Internal: true, HasDietary: q.p.Has(authz.RestaurantsDietaryAttributesSet)}
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		if !q.internal { // a draft is not shown to the restaurant, so it is not found; a cancelled one is 409 review_closed
			row, err := readReview(ctx, store.New(tx), q.rid, q.target)
			if err != nil {
				return err
			}
			if row.State == ReviewDraft {
				return errReviewNotFound
			}
		}
		notices, err := DecideReview(ctx, tx, q.rid, q.target, by, in.Evidence.Evidence(), decisions, h.now())
		if err != nil || h.Notifier == nil {
			return err
		}
		for _, n := range notices {
			if err := h.Notifier.ChangesRequested(ctx, tx, q.rid, n.Revision, n.Users); err != nil {
				return err
			}
		}
		return nil
	}) {
		noContent(w)
	}
}

type queueRowJSON struct {
	reviewSummaryJSON
	RestaurantID   uuid.UUID `json:"restaurant_id"`
	RestaurantName string    `json:"restaurant_name"`
	AssigneeName   *string   `json:"assignee_name"`
}

// ReviewQueue is GET /api/admin/review-requests: the requests of every
// restaurant the user's access mode shows, filtered by assignee (me,
// unassigned, any; default any) and state (open, closed; default open).
func (h *Handlers) ReviewQueue(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	assignee, state := r.URL.Query().Get("assignee"), r.URL.Query().Get("state")
	if assignee == "" {
		assignee = "any"
	}
	if state == "" {
		state = "open"
	}
	ctx := audit.WithActor(r.Context(), audit.Actor{Kind: "internal", UserID: p.UserID})
	// As the access middleware does for a restaurant route: only a holder of
	// restaurants.access_all gets an internal access mode, so only such a user
	// reads any restaurant's requests (internal_read, D-08).
	var mode string
	if p.Has(authz.RestaurantsAccessAll) {
		if err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: p.UserID}, func(tx pgx.Tx) (err error) {
			mode, err = tenancy.InternalAccessMode(ctx, tx)
			return err
		}); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	var rows []QueueRow
	err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: p.UserID, InternalAccess: mode}, func(tx pgx.Tx) (err error) {
		rows, err = ListReviewQueue(ctx, tx, p.UserID, assignee, state)
		return err
	})
	if errors.Is(err, ErrInvalidQueueFilter) {
		httpx.BadRequest(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]queueRowJSON, 0, len(rows))
	for _, row := range rows {
		j := queueRowJSON{reviewSummaryJSON: summaryJSON(row.ReviewRequest, true), RestaurantID: row.RestaurantID, RestaurantName: row.RestaurantName}
		if row.AssigneeName != "" {
			name := row.AssigneeName
			j.AssigneeName = &name
		}
		out = append(out, j)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"review_requests": out})
}

// ReviewAssignees is GET /api/admin/review-assignees: the team members a review
// request can be assigned to.
func (h *Handlers) ReviewAssignees(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	type assignee struct {
		ID       uuid.UUID `json:"id"`
		FullName string    `json:"full_name"`
	}
	var out []assignee
	err := db.InTenantTx(r.Context(), h.Pool, db.Scope{UserID: p.UserID}, func(tx pgx.Tx) error {
		list, err := ReviewAssignees(r.Context(), tx)
		for _, a := range list {
			out = append(out, assignee{ID: a.ID, FullName: a.FullName})
		}
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"assignees": nonNilSlice(out)})
}
