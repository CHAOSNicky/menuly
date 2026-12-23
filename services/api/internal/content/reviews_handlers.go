package content

// The HTTP endpoints of review requests (T8 Task 5): create, edit, send,
// cancel, read and decide a request, the team's queue across restaurants and
// the assignees. They share the request type, the transaction runner and the
// Notifier of handlers.go.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Review requests (T8 Task 5). The restaurant sees sent and closed requests;
// the team sees every request of the restaurant in the path. The restaurant ID
// is the route's, never the body's.

// reviewSummaryJSON is a review request without its targets. The assignee is
// an internal user, so it is null for a restaurant user.
type reviewSummaryJSON struct {
	ID                    uuid.UUID  `json:"id"`
	Title                 string     `json:"title"`
	State                 string     `json:"state"`
	Locale                *string    `json:"locale"`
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

func summaryJSON(r ReviewRequest, internal bool) reviewSummaryJSON {
	out := reviewSummaryJSON{ID: r.ID, Title: r.Title, State: r.State, Locale: r.Locale, SentAt: rfc3339(r.SentAt), FirstViewedAt: rfc3339(r.FirstViewedAt), ClosedAt: rfc3339(r.ClosedAt),
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), Version: r.Version, TargetCount: r.TargetCount, PendingCount: r.PendingCount,
		ApprovedCount: r.ApprovedCount, ChangesRequestedCount: r.ChangesRequestedCount}
	if internal {
		out.AssignedTo = r.AssignedTo
	}
	return out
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
	Content       ItemContentJSON      `json:"content"`
	Approved      *approvedContentJSON `json:"approved"`
	ChangedFields []string             `json:"changed_fields"`
	Prices        []priceEntryJSON     `json:"prices"`
}

type approvedContentJSON struct {
	RevisionID    uuid.UUID       `json:"revision_id"`
	RevisionNo    int32           `json:"revision_no"`
	ContentSHA256 string          `json:"content_sha256"`
	Content       ItemContentJSON `json:"content"`
	DietaryState  string          `json:"dietary_state"`
}

type priceEntryJSON struct {
	ID          uuid.UUID `json:"id"`
	LabelCode   *string   `json:"label_code"`
	LabelCustom *string   `json:"label_custom"`
	AmountPaise int64     `json:"amount_paise"`
}

type translationTargetJSON struct {
	TargetID      uuid.UUID         `json:"target_id"`
	Decision      string            `json:"decision"`
	Comment       *string           `json:"comment"`
	DecidedAt     *string           `json:"decided_at"`
	SubjectType   string            `json:"subject_type"`
	Source        translation.Text  `json:"source"`
	Live          *translation.Text `json:"live"`
	Text          translation.Text  `json:"text"`
	ContentSHA256 string            `json:"content_sha256"`
}

type reviewDetailJSON struct {
	reviewSummaryJSON
	Targets      []reviewTargetJSON      `json:"targets"`
	Translations []translationTargetJSON `json:"translations"`
}

func detailJSON(d ReviewDetail, internal bool) reviewDetailJSON {
	out := reviewDetailJSON{reviewSummaryJSON: summaryJSON(d.ReviewRequest, internal), Targets: make([]reviewTargetJSON, 0, len(d.Targets)),
		Translations: make([]translationTargetJSON, 0, len(d.Translations))}
	for _, t := range d.Translations {
		out.Translations = append(out.Translations, translationTargetJSON{TargetID: t.ID, Decision: t.Decision, Comment: orNil(t.Comment),
			DecidedAt: rfc3339(t.DecidedAt), SubjectType: t.SubjectType, Source: t.Source, Live: t.Live, Text: t.Text,
			ContentSHA256: hex.EncodeToString(t.SHA256[:])})
	}
	for _, t := range d.Targets {
		j := reviewTargetJSON{TargetID: t.ID, Decision: t.Decision, Comment: orNil(t.Comment), DecidedAt: rfc3339(t.DecidedAt), ItemID: t.ItemID, RevisionID: t.RevisionID,
			RevisionNo: t.RevisionNo, RevisionState: t.RevisionState, ContentSHA256: hex.EncodeToString(t.SHA256[:]), Content: ToItemContentJSON(t.Content),
			ChangedFields: nonNil(t.ChangedFields)}
		if t.Approved != nil {
			j.Approved = &approvedContentJSON{t.Approved.RevisionID, t.Approved.RevisionNo, fmt.Sprintf("%x", t.Approved.SHA256),
				ToItemContentJSON(t.Approved.Content), DietaryState(t.Approved.Content, t.Approved.Confirmation)}
		}
		for _, p := range t.Prices {
			j.Prices = append(j.Prices, priceEntryJSON(p))
		}
		j.Prices = nonNil(j.Prices)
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
		if d.Locale != nil && !q.p.Has(authz.TranslationApprove) {
			return errForbiddenTranslations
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

// SendTranslations is POST …/translations/{locale}/review-requests (the team):
// one request of the checked translations of a language the restaurant
// approves, sent at once. The Owner and every active Manager are emailed.
func (h *Handlers) SendTranslations(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var in struct {
		Title          *string      `json:"title"`
		AssignedTo     optionalUUID `json:"assigned_to"`
		TranslationIDs *[]uuid.UUID `json:"translation_ids"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &in, MaxDecisionsBody); err != nil || in.TranslationIDs == nil {
		httpx.BadRequest(w, r)
		return
	}
	title := ""
	if in.Title != nil {
		title = *in.Title
	}
	locale := chi.URLParam(r, "locale")
	q := request{rid: p.RestaurantID, p: p, internal: true, targetType: "review_request"}
	var out ReviewRequest
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		var users []uuid.UUID
		var err error
		out, users, err = SendTranslations(ctx, tx, q.rid, p.UserID, locale, title, in.AssignedTo.Value, *in.TranslationIDs, h.now())
		if err != nil || h.Notifier == nil {
			return err
		}
		return h.Notifier.ReviewSent(ctx, tx, q.rid, out.ID, users)
	}) {
		httpx.WriteJSON(w, http.StatusCreated, summaryJSON(out, true))
	}
}

// ExternalTranslations is POST …/review-requests/{id}/external-approvals: the
// team records that an Owner or Manager approved translations of a request
// outside the app. As for a revision, the approver is who agreed, so the
// evidence names nobody else.
func (h *Handlers) ExternalTranslations(w http.ResponseWriter, r *http.Request) {
	q, ok := beginReview(w, r)
	if !ok {
		return
	}
	var in struct {
		ApproverUserID *uuid.UUID       `json:"approver_user_id"`
		Evidence       *EvidenceRequest `json:"evidence"`
		Translations   *[]struct {
			TargetID *uuid.UUID `json:"target_id"`
			SHA256   *string    `json:"content_sha256"`
		} `json:"translations"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &in, MaxDecisionsBody); err != nil || in.ApproverUserID == nil || in.Translations == nil ||
		in.Evidence != nil && in.Evidence.AgreedByUserID != nil {
		httpx.BadRequest(w, r)
		return
	}
	list := make([]Decision, 0, len(*in.Translations))
	for _, t := range *in.Translations {
		if t.TargetID == nil || t.SHA256 == nil {
			httpx.BadRequest(w, r)
			return
		}
		sha, ok := ParseSHA256(*t.SHA256)
		if !ok {
			httpx.BadRequest(w, r)
			return
		}
		list = append(list, Decision{TargetID: *t.TargetID, Decision: DecisionApproved, SHA256: sha})
	}
	if h.run(w, r, q, 0, func(ctx context.Context, tx pgx.Tx) error {
		ev := in.Evidence.Evidence()
		if ev == nil {
			return fieldError("evidence", "evidence_required")
		}
		return RecordExternalTranslations(ctx, tx, q.rid, q.target, *in.ApproverUserID, q.p.UserID, *ev, list, h.now())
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

// MaxDecisionsBody bounds the body of a batch of decisions: 301 decisions
// without comments (one more than a request holds, so too_many_decisions is
// answered) and the team's evidence with the longest note in Kannada fit in
// it. A batch that also carries long comments may not; the screens send a
// comment with one decision at a time.
const MaxDecisionsBody = 64 << 10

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
	if err := httpx.DecodeJSONLimit(w, r, &in, MaxDecisionsBody); err != nil || in.Decisions == nil {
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
		row, err := readReview(ctx, store.New(tx), q.rid, q.target)
		if err != nil {
			return err
		}
		// A request the restaurant never saw (a draft, or one cancelled as a
		// draft) is not found; a sent one that was cancelled is 409 review_closed.
		if !q.internal && (row.State == ReviewDraft || row.State == ReviewCancelled && row.SentAt == nil) {
			return errReviewNotFound
		}
		translations := authz.TranslationApprove
		if q.internal {
			translations = authz.RestaurantsTranslationApprove
		}
		if row.Locale != nil && !q.p.Has(translations) {
			return errForbiddenTranslations
		}
		now := h.now()
		notices, err := DecideReview(ctx, tx, q.rid, q.target, by, in.Evidence.Evidence(), decisions, now)
		if err != nil || h.Notifier == nil {
			return err
		}
		var translators []uuid.UUID
		for _, n := range notices {
			if n.Translation {
				translators = append(translators, n.Users...)
				continue
			}
			if err := h.Notifier.ChangesRequested(ctx, tx, q.rid, n.Revision, n.Users); err != nil {
				return err
			}
		}
		if len(translators) == 0 {
			return nil
		}
		return h.Notifier.TranslationChanges(ctx, tx, q.rid, q.target, now, translators)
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
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"assignees": nonNil(out)})
}
