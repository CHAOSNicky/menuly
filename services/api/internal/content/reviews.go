package content

// Review requests (T8 Task 5, design notes 7, 9 and 13): the Menuly team's
// request to the restaurant to decide a set of item revisions. A request is a
// draft (title, assignee and targets editable), then sent_to_owner (each target
// moves to awaiting approval and its hash is frozen), then completed or
// partially_completed when every target is decided, or cancelled.
//
// Lock order (Global Constraints): the review request row first, then the item
// rows in ascending ID order, then the revisions. SendReview and DecideReview
// follow it from the start. A decision on a revision outside a request goes
// through LockForDecision, which locks the sent requests that hold it first.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// Limits of a review request.
const (
	MaxReviewTitleChars = 100
	MaxReviewTargets    = 300
)

// States of a review request (doc 05 §3.5).
const (
	ReviewDraft              = "draft"
	ReviewSent               = "sent_to_owner"
	ReviewCompleted          = "completed"
	ReviewPartiallyCompleted = "partially_completed"
	ReviewCancelled          = "cancelled"
)

// Decisions on a review target.
const (
	DecisionApproved         = "approved"
	DecisionChangesRequested = "changes_requested"
)

// Application errors of review requests. The code is what the client reads.
var (
	errReviewNotFound     = apperr.New(apperr.NotFound, "not_found", "No such review request.")
	errReviewState        = apperr.New(apperr.Conflict, "review_state", "The review request is not in a state that allows this.")
	errReviewClosed       = apperr.New(apperr.Conflict, "review_closed", "The review request is not open for decisions.")
	errTargetNotOpen      = apperr.New(apperr.Conflict, "target_not_open", "An item in the request is no longer open: it was decided, withdrawn or archived.")
	errTargetInOpenReview = apperr.New(apperr.Conflict, "target_in_open_review", "An item in the request is already in another review request that was sent.")
	errTargetDecided      = apperr.New(apperr.Conflict, "target_decided", "An item was decided since you opened the request; reload it.")

	// ErrInvalidQueueFilter is a filter of the review queue that is not one of the
	// documented values.
	ErrInvalidQueueFilter = errors.New("content: invalid review queue filter")
)

// Notifier enqueues the emails of review requests (Task 6) in the transaction
// that sends or decides. A nil Notifier of Handlers sends nothing.
type Notifier interface {
	// The Owner's email of the team's changes, which the catalog and the
	// translations ask for through the same queue.
	teamchange.Notifier
	// ChangesRequested emails the editors of revision rev, other than the
	// decider, that changes were requested.
	ChangesRequested(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, users []uuid.UUID) error
	// TranslationChanges emails the writers of the translations of a request,
	// other than the decider, that changes were requested at decidedAt.
	TranslationChanges(ctx context.Context, tx pgx.Tx, rid, request uuid.UUID, decidedAt time.Time, users []uuid.UUID) error
	// OnboardingSent emails the users (the Owner and every active Manager) that
	// the menu waits for their approval.
	OnboardingSent(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, users []uuid.UUID) error
	// MenuSentBack emails the team members who wrote what the restaurant sent
	// back at decidedAt.
	MenuSentBack(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, decidedAt time.Time, users []uuid.UUID) error
}

// ReviewRequest is a review request without its targets. The four counts are
// those of its targets: every target is pending, approved or has changes
// requested, from the day the request is created.
type ReviewRequest struct {
	ID, RestaurantID uuid.UUID
	Title, State     string
	Kind             string  // KindItems or KindOnboarding
	Locale           *string // set for a request of one language's translations
	CreatedBy        uuid.UUID
	AssignedTo       *uuid.UUID
	SentAt           *time.Time
	FirstViewedAt    *time.Time
	ClosedAt         *time.Time
	CreatedAt        time.Time
	Version          int32

	TargetCount, PendingCount, ApprovedCount, ChangesRequestedCount int32
}

func reviewOf(r store.ReviewRequest) ReviewRequest {
	out := ReviewRequest{ID: r.ID, RestaurantID: r.RestaurantID, Title: r.Title, Kind: r.Kind, State: r.State, CreatedBy: r.CreatedBy,
		SentAt: timeOf(r.SentAt), FirstViewedAt: timeOf(r.FirstViewedAt), ClosedAt: timeOf(r.ClosedAt), CreatedAt: r.CreatedAt.Time.UTC(), Version: r.Version,
		TargetCount: r.TargetCount, PendingCount: r.PendingCount, ApprovedCount: r.ApprovedCount, ChangesRequestedCount: r.ChangesRequestedCount}
	if r.AssignedTo.Valid {
		id := r.AssignedTo.UUID
		out.AssignedTo = &id
	}
	if r.Locale.Valid {
		locale := r.Locale.String
		out.Locale = &locale
	}
	return out
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func nullID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

// validTitle trims the title and records title_required or title_invalid.
func validTitle(errs map[string]string, title string) string {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		errs["title"] = "title_required"
	case !plaintext.Valid(title, MaxReviewTitleChars):
		errs["title"] = "title_invalid"
	}
	return title
}

// checkAssignee records assignee_invalid unless the user is an active internal
// user who holds content.review (D-40).
func checkAssignee(ctx context.Context, tx pgx.Tx, errs map[string]string, assignee uuid.UUID) error {
	ok, err := tenancy.HoldsInternalCapability(ctx, tx, assignee, authz.ContentReview)
	if err != nil {
		return err
	}
	if !ok {
		errs["assigned_to"] = "assignee_invalid"
	}
	return nil
}

// openForReview says whether a revision in this state can be a target.
func openForReview(state string) bool {
	return state == StateDraft || state == StateInternalReview || state == StateAwaitingApproval
}

// checkTargets validates the revisions a request names: 1 to 300, no
// duplicates, revisions of the restaurant's unarchived items in a state that can
// be sent (field errors on revision_ids), and none a pending target of a sent
// request other than except (409 target_in_open_review). It returns the
// revisions it read.
func checkTargets(ctx context.Context, q *store.Queries, rid, except uuid.UUID, revisions []uuid.UUID, errs map[string]string) (map[uuid.UUID]store.ReviewRevisionsRow, error) {
	switch {
	case len(revisions) == 0:
		errs["revision_ids"] = "revisions_required"
		return nil, nil
	case len(revisions) > MaxReviewTargets:
		errs["revision_ids"] = "too_many_revisions"
		return nil, nil
	}
	rows, err := q.ReviewRevisions(ctx, store.ReviewRevisionsParams{RestaurantID: rid, ExceptRequest: except, Ids: revisions})
	if err != nil {
		return nil, fmt.Errorf("read review targets: %w", err)
	}
	byID := make(map[uuid.UUID]store.ReviewRevisionsRow, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	seen := map[uuid.UUID]bool{}
	for i, id := range revisions {
		field := fmt.Sprintf("revision_ids[%d]", i)
		row, ok := byID[id]
		switch {
		case seen[id]:
			errs[field] = "revision_duplicate"
		case !ok || row.Archived:
			errs[field] = "revision_unknown"
		case !openForReview(row.State):
			errs[field] = "revision_not_open"
		}
		seen[id] = true
	}
	return byID, nil
}

// heldElsewhere is 409 target_in_open_review when a revision is a pending target
// of a sent request other than the one checked.
func heldElsewhere(revisions []uuid.UUID, byID map[uuid.UUID]store.ReviewRevisionsRow) error {
	for _, id := range revisions {
		if byID[id].Held {
			return errTargetInOpenReview
		}
	}
	return nil
}

// CreateReview creates a draft review request by user `by` for the revisions of
// restaurant rid (1 to 300), with an optional assignee. No revision changes; a
// revision that is a pending target of a sent request is 409
// target_in_open_review, and the send checks it again.
func CreateReview(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, title string, assignee *uuid.UUID, revisions []uuid.UUID) (ReviewRequest, error) {
	errs := map[string]string{}
	title = validTitle(errs, title)
	if assignee != nil {
		if err := checkAssignee(ctx, tx, errs, *assignee); err != nil {
			return ReviewRequest{}, err
		}
	}
	q := store.New(tx)
	byID, err := checkTargets(ctx, q, rid, uuid.Nil, revisions, errs)
	if err != nil {
		return ReviewRequest{}, err
	}
	if len(errs) != 0 {
		return ReviewRequest{}, apperr.Invalid("validation", errs)
	}
	if err := heldElsewhere(revisions, byID); err != nil {
		return ReviewRequest{}, err
	}
	id := ids.New()
	if err := q.InsertReview(ctx, store.InsertReviewParams{ID: id, RestaurantID: rid, Title: title, CreatedBy: by, AssignedTo: nullID(assignee),
		TargetCount: int32(len(revisions))}); err != nil { //nolint:gosec // at most 300
		return ReviewRequest{}, fmt.Errorf("insert review request: %w", err)
	}
	if err := writeTargets(ctx, q, rid, id, revisions, byID); err != nil {
		return ReviewRequest{}, err
	}
	if _, err := audit.Record(ctx, tx, audit.Event{Name: "review_request.created", RestaurantID: rid, TargetType: "review_request", TargetID: id,
		Payload: map[string]any{"target_count": len(revisions), "target_types": map[string]int{"item_revision": len(revisions)}}}); err != nil {
		return ReviewRequest{}, err
	}
	return readReview(ctx, q, rid, id)
}

func writeTargets(ctx context.Context, q *store.Queries, rid, id uuid.UUID, revisions []uuid.UUID, byID map[uuid.UUID]store.ReviewRevisionsRow) error {
	for _, rev := range revisions {
		if err := q.InsertReviewTarget(ctx, store.InsertReviewTargetParams{ID: ids.New(), RestaurantID: rid, ReviewRequestID: id, TargetID: rev,
			TargetContentSha256: byID[rev].ContentSha256}); err != nil {
			return fmt.Errorf("insert review target: %w", err)
		}
	}
	return nil
}

func readReview(ctx context.Context, q *store.Queries, rid, id uuid.UUID) (ReviewRequest, error) {
	row, err := q.GetReviewRow(ctx, store.GetReviewRowParams{RestaurantID: rid, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ReviewRequest{}, errReviewNotFound
	}
	if err != nil {
		return ReviewRequest{}, fmt.Errorf("read review request: %w", err)
	}
	return reviewOf(row), nil
}

// lockReview locks the request and checks the version the caller read.
func lockReview(ctx context.Context, q *store.Queries, rid, id uuid.UUID, version int32) (store.ReviewRequest, error) {
	row, err := q.LockReview(ctx, store.LockReviewParams{RestaurantID: rid, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ReviewRequest{}, errReviewNotFound
	}
	if err != nil {
		return store.ReviewRequest{}, fmt.Errorf("lock review request: %w", err)
	}
	if row.Version != version {
		return store.ReviewRequest{}, ErrVersionConflict
	}
	return row, nil
}

// ReviewPatch is a change of a review request: only what is set changes. The
// title and the targets change while the request is a draft; the assignee, the
// team member who follows it up (D-40), also after it was sent.
type ReviewPatch struct {
	Title       *string
	SetAssignee bool // Assignee is set: nil clears it
	Assignee    *uuid.UUID
	Revisions   *[]uuid.UUID
}

// UpdateReview changes a draft request (title, assignee, targets) or the
// assignee of a sent one, if version is the request's current version. Every
// change raises the version. A target that stays keeps its ID.
func UpdateReview(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, version int32, p ReviewPatch) (ReviewRequest, error) {
	q := store.New(tx)
	cur, err := lockReview(ctx, q, rid, id, version)
	if err != nil {
		return ReviewRequest{}, err
	}
	if (p.Title != nil || p.Revisions != nil) && cur.State != ReviewDraft || p.SetAssignee && cur.State != ReviewDraft && cur.State != ReviewSent {
		return ReviewRequest{}, errReviewState
	}
	errs := map[string]string{}
	title := cur.Title
	if p.Title != nil {
		title = validTitle(errs, *p.Title)
	}
	assignee := cur.AssignedTo
	if p.SetAssignee {
		assignee = nullID(p.Assignee)
		if p.Assignee != nil {
			if err := checkAssignee(ctx, tx, errs, *p.Assignee); err != nil {
				return ReviewRequest{}, err
			}
		}
	}
	target, pending := cur.TargetCount, cur.PendingCount
	var byID map[uuid.UUID]store.ReviewRevisionsRow
	if p.Revisions != nil {
		if byID, err = checkTargets(ctx, q, rid, id, *p.Revisions, errs); err != nil {
			return ReviewRequest{}, err
		}
	}
	if len(errs) != 0 {
		return ReviewRequest{}, apperr.Invalid("validation", errs)
	}
	if p.Revisions != nil {
		if err := heldElsewhere(*p.Revisions, byID); err != nil {
			return ReviewRequest{}, err
		}
		if err := q.DeleteReviewTargetsExcept(ctx, store.DeleteReviewTargetsExceptParams{RestaurantID: rid, ReviewRequestID: id, Keep: *p.Revisions}); err != nil {
			return ReviewRequest{}, fmt.Errorf("remove review targets: %w", err)
		}
		if err := writeTargets(ctx, q, rid, id, *p.Revisions, byID); err != nil {
			return ReviewRequest{}, err
		}
		target = int32(len(*p.Revisions)) //nolint:gosec // at most 300
		pending = target
	}
	row, err := q.UpdateReviewFields(ctx, store.UpdateReviewFieldsParams{RestaurantID: rid, ID: id, Title: title, AssignedTo: assignee, TargetCount: target, PendingCount: pending})
	if err != nil {
		return ReviewRequest{}, fmt.Errorf("update review request: %w", err)
	}
	if p.SetAssignee && !sameID(cur.AssignedTo, assignee) {
		if _, err := audit.Record(ctx, tx, audit.Event{Name: "review_request.assignee_changed", RestaurantID: rid, TargetType: "review_request", TargetID: id,
			Payload: map[string]any{"from": idOrNil(cur.AssignedTo), "to": idOrNil(assignee)}}); err != nil {
			return ReviewRequest{}, err
		}
	}
	return reviewOf(row), nil
}

func sameID(a, b uuid.NullUUID) bool { return a == b }

func idOrNil(id uuid.NullUUID) any {
	if !id.Valid {
		return nil
	}
	return id.UUID.String()
}

// SendReview sends a draft request to the restaurant if version is its current
// version: each target in draft or internal review moves to awaiting approval
// with submitted_at (a target already awaiting keeps its own), every target's
// hash is frozen, and the Owner and every active Manager are returned, to be
// emailed. A target that is no longer open is 409 target_not_open; one that is a
// pending target of another sent request is 409 target_in_open_review; nothing
// changes then.
//
// It locks the request, then the items of its targets in ascending ID order,
// then the revisions, and holds them until it commits, so a withdraw or a
// decision on a target either finished before (the send sees it) or waits for
// the send and then sees the sent request (lockPath).
func SendReview(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, version int32, now time.Time) ([]uuid.UUID, error) {
	q := store.New(tx)
	cur, err := lockReview(ctx, q, rid, id, version)
	if err != nil {
		return nil, err
	}
	if cur.State != ReviewDraft {
		return nil, errReviewState
	}
	targets, err := q.ReviewTargetsForDecision(ctx, store.ReviewTargetsForDecisionParams{RestaurantID: rid, ReviewRequestID: id})
	if err != nil {
		return nil, fmt.Errorf("read review targets: %w", err)
	}
	revisions := make([]uuid.UUID, 0, len(targets))
	for _, t := range targets {
		revisions = append(revisions, t.RevisionID)
	}
	locked, err := q.LockItemsOfRevisions(ctx, store.LockItemsOfRevisionsParams{RestaurantID: rid, Ids: revisions})
	if err != nil {
		return nil, fmt.Errorf("lock items: %w", err)
	}
	items := map[uuid.UUID]bool{}
	for _, t := range targets {
		items[t.ItemID] = true
	}
	if len(locked) != len(items) { // an item is archived
		return nil, errTargetNotOpen
	}
	revs, err := q.LockRevisionsForSend(ctx, store.LockRevisionsForSendParams{RestaurantID: rid, Ids: revisions})
	if err != nil {
		return nil, fmt.Errorf("lock revisions: %w", err)
	}
	if len(revs) != len(revisions) {
		return nil, errTargetNotOpen
	}
	for _, r := range revs {
		if !openForReview(r.State) {
			return nil, errTargetNotOpen
		}
	}
	// What is sent is what the frozen hash describes.
	sending, err := q.ReviewTargetRows(ctx, store.ReviewTargetRowsParams{RestaurantID: rid, ReviewRequestID: id})
	if err != nil {
		return nil, fmt.Errorf("read review targets: %w", err)
	}
	for _, r := range sending {
		if Hash(contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan, r.AllergenState,
			r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
			r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})) != toArray(r.ContentSha256) {
			return nil, errDraftSaveAgain
		}
	}
	// Read after the item locks: a request another transaction sent meanwhile is committed now.
	state, err := q.ReviewRevisions(ctx, store.ReviewRevisionsParams{RestaurantID: rid, ExceptRequest: id, Ids: revisions})
	if err != nil {
		return nil, fmt.Errorf("read review targets: %w", err)
	}
	for _, r := range state {
		if r.Held {
			return nil, errTargetInOpenReview
		}
	}
	for _, r := range revs {
		if r.State == StateAwaitingApproval {
			continue
		}
		if err := moveWith(ctx, tx, rid, r.ID, r.State, StateAwaitingApproval, true, "", now); err != nil {
			return nil, err
		}
	}
	if err := q.FreezeTargetHashes(ctx, store.FreezeTargetHashesParams{RestaurantID: rid, ReviewRequestID: id}); err != nil {
		return nil, fmt.Errorf("freeze target hashes: %w", err)
	}
	if _, err := q.SendReviewRow(ctx, store.SendReviewRowParams{RestaurantID: rid, ID: id, Now: ts(now)}); err != nil {
		return nil, fmt.Errorf("send review request: %w", err)
	}
	if _, err := audit.Record(ctx, tx, audit.Event{Name: "review_request.sent", RestaurantID: rid, TargetType: "review_request", TargetID: id,
		Payload: map[string]any{"target_count": len(revisions), "notify_channel": "email"}}); err != nil {
		return nil, err
	}
	return tenancy.ActiveApprovers(ctx, tx, rid)
}

// CancelReview cancels a draft or sent request if version is its current
// version. Its targets keep their state: pending targets stay pending, count for
// nothing, and are no longer shown to the restaurant. Waiting translations are
// checked again, ready to be sent once more. The onboarding approval has its own
// cancel (CancelOnboarding).
func CancelReview(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, version int32, now time.Time) error {
	cur, err := lockReview(ctx, store.New(tx), rid, id, version)
	if err != nil {
		return err
	}
	if cur.Kind == KindOnboarding {
		return errRevisionState
	}
	if cur.State != ReviewDraft && cur.State != ReviewSent {
		return errReviewState
	}
	return cancelLocked(ctx, tx, cur, now)
}

// counts are a request's target counts by decision when it closes.
type counts struct{ approved, changes, pending, archived int32 }

// closedEvent records review_request.closed. The duration runs from the send;
// it is null for a request that was never sent.
func closedEvent(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, state string, c counts, sentAt *time.Time, now time.Time) error {
	var duration any
	if sentAt != nil {
		duration = int64(now.Sub(*sentAt).Seconds())
	}
	_, err := audit.Record(ctx, tx, audit.Event{Name: "review_request.closed", RestaurantID: rid, TargetType: "review_request", TargetID: id,
		Payload: map[string]any{"state": state, "approved_count": c.approved, "changes_requested_count": c.changes, "pending_count": c.pending,
			"archived_count": c.archived, "duration_s": duration}})
	return err
}

// LockRequestsOfItem locks, in ID order, the sent review requests that hold a
// pending target on a revision, a translation or a photo of the item, and
// returns their IDs. An archive or a save of the dish calls it before it locks
// the item (lock order), then SetAsideTargetsOfItem.
func LockRequestsOfItem(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID) ([]uuid.UUID, error) {
	return LockRequestsOfItems(ctx, tx, rid, []uuid.UUID{item})
}

// LockRequestsOfItems is LockRequestsOfItem for several items, in one ID order:
// the first locks of a save of many photos.
func LockRequestsOfItems(ctx context.Context, tx pgx.Tx, rid uuid.UUID, items []uuid.UUID) ([]uuid.UUID, error) {
	got, err := store.New(tx).LockRequestsOfItems(ctx, store.LockRequestsOfItemsParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return nil, fmt.Errorf("lock review requests of items: %w", err)
	}
	return got, nil
}

// SetAsideTargetsOfItem sets aside the pending targets of sent requests on the
// revisions, translations and photos of an item that is being archived (decision item_archived, the
// founder's decision of 2026-12-20): they leave the request's pending count,
// and a request with nothing left pending closes (review_request.closed). The
// caller locked the requests with LockRequestsOfItem, then the item. A request
// sent while the caller waited for the item lock was not locked: that is 409
// in_open_review, and the archive is tried again.
func SetAsideTargetsOfItem(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, locked []uuid.UUID, now time.Time) error {
	q := store.New(tx)
	set, err := q.SetAsideTargetsOfItem(ctx, store.SetAsideTargetsOfItemParams{RestaurantID: rid, ItemID: item, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("set aside review targets: %w", err)
	}
	return countSetAside(ctx, tx, rid, set, locked, now)
}

// Decision is the decision on one target of a request: Decision is approved or
// changes_requested, SHA256 the hash of the content the decider saw, Comment the
// comment of a changes-requested decision.
type Decision struct {
	TargetID uuid.UUID
	Decision string
	SHA256   [32]byte
	Comment  string
}

// ChangesNotice names the editors to email after a decision requested changes
// on revision Revision: its editors other than the decider. For a request of
// translations there is one notice for each such editor of the batch.
type ChangesNotice struct {
	Revision    uuid.UUID
	Translation bool // one editor of translations of the request; Revision is zero
	Users       []uuid.UUID
}

// countSetAside counts targets that were just set aside (set names the request
// of each) out of their requests' pending counts, and closes a request with
// nothing left pending. A request that was not locked was sent while the caller
// waited: 409 in_open_review.
func countSetAside(ctx context.Context, tx pgx.Tx, rid uuid.UUID, set, locked []uuid.UUID, now time.Time) error {
	q := store.New(tx)
	byRequest := map[uuid.UUID]int32{}
	for _, id := range set {
		if !slices.Contains(locked, id) {
			return errInOpenReview
		}
		byRequest[id]++
	}
	for _, id := range locked {
		n := byRequest[id]
		if n == 0 {
			continue
		}
		req, err := q.ApplyArchivedTargets(ctx, store.ApplyArchivedTargetsParams{RestaurantID: rid, ID: id, N: n, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("update review request counts: %w", err)
		}
		if req.PendingCount == 0 && req.State != ReviewSent { // an onboarding approval stays open
			if err := closedEvent(ctx, tx, rid, id, req.State, counts{req.ApprovedCount, req.ChangesRequestedCount, 0, req.ArchivedCount},
				timeOf(req.SentAt), now); err != nil {
				return err
			}
		}
	}
	return nil
}

// DecideReview applies decisions on pending targets of the sent request id,
// all or none: any refusal returns its error and the caller rolls the
// transaction back. Each decision goes through Approve or RequestChanges, so
// every rule of a single decision holds (hash seen, evidence on the
// restaurant's behalf, no editor as decider, the dietary capability). ev is the
// evidence of the team's decisions on the restaurant's behalf (by.Internal),
// one agreement for the whole batch; a restaurant user gives none. The request
// closes when nothing is pending.
//
// Field errors are 422 on decisions[i].target_id (target_unknown,
// target_duplicate), .decision (decision_invalid) and .comment, or decisions
// (decisions_required, too_many_decisions); a request that is not sent is 409
// review_closed; a target already decided is 409 target_decided; a hash other
// than the target's is 409 content_changed.
//
// A request of translations (D-113) is decided the same way, each target
// through translation.Approve or translation.RequestChanges.
func DecideReview(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, by Approver, ev *Evidence, decisions []Decision, now time.Time) ([]ChangesNotice, error) {
	q := store.New(tx)
	// Approving new English sets translation targets aside, so their requests
	// are locked with this one, in ID order, before any item.
	targetIDs := make([]uuid.UUID, len(decisions))
	for i, d := range decisions {
		targetIDs[i] = d.TargetID
	}
	decided, err := q.ItemsOfTargets(ctx, store.ItemsOfTargetsParams{RestaurantID: rid, ReviewRequestID: id, TargetIds: targetIDs})
	if err != nil {
		return nil, fmt.Errorf("find the decided items: %w", err)
	}
	requests, err := q.LockDecisionRequests(ctx, store.LockDecisionRequestsParams{RestaurantID: rid, ID: id, Items: decided})
	if err != nil {
		return nil, fmt.Errorf("lock review requests: %w", err)
	}
	req, err := q.LockReview(ctx, store.LockReviewParams{RestaurantID: rid, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errReviewNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock review request: %w", err)
	}
	if req.Kind == KindOnboarding {
		return nil, errRevisionState // it is decided as a whole (onboarding.go)
	}
	if req.State != ReviewSent {
		return nil, errReviewClosed
	}
	if req.Locale.Valid {
		return decideTranslations(ctx, tx, rid, req, by, ev, decisions, now)
	}
	targets, err := q.ReviewTargetsForDecision(ctx, store.ReviewTargetsForDecisionParams{RestaurantID: rid, ReviewRequestID: id})
	if err != nil {
		return nil, fmt.Errorf("read review targets: %w", err)
	}
	byTarget := make(map[uuid.UUID]store.ReviewTargetsForDecisionRow, len(targets))
	known := make(map[uuid.UUID]bool, len(targets))
	for _, t := range targets {
		byTarget[t.ID], known[t.ID] = t, true
	}
	comments, err := validateDecisions("decisions", decisions, known)
	if err != nil {
		return nil, err
	}
	revisions := make([]uuid.UUID, 0, len(decisions))
	items := map[uuid.UUID]bool{}
	for _, d := range decisions {
		t := byTarget[d.TargetID]
		items[t.ItemID] = true
		if t.Decision != "pending" {
			return nil, errTargetDecided
		}
		if toArray(t.TargetContentSha256) != d.SHA256 {
			return nil, errContentChanged
		}
		revisions = append(revisions, t.RevisionID)
	}
	// The items in ascending ID order, whatever the order of the decisions.
	locked, err := q.LockItemsOfRevisions(ctx, store.LockItemsOfRevisionsParams{RestaurantID: rid, Ids: revisions})
	if err != nil {
		return nil, fmt.Errorf("lock items: %w", err)
	}
	if len(locked) != len(items) { // an item was archived since the send
		return nil, errTargetNotOpen
	}
	if err := CheckTranslationRequests(ctx, tx, rid, decided, nil, requests); err != nil {
		return nil, err
	}

	var notices []ChangesNotice
	for i, d := range decisions {
		rev := byTarget[d.TargetID].RevisionID
		if d.Decision == DecisionApproved {
			in := ApproveInput{Revision: rev, SHA256: d.SHA256, Approver: by, Capacity: CapacityRestaurantApprover, Channel: ChannelReview, Evidence: ev}
			if by.Internal {
				in.Capacity, in.Channel = CapacityOnBehalf, ChannelOnBehalf
			}
			if _, err := Approve(ctx, tx, rid, in, now); err != nil {
				return nil, err
			}
			// The restaurant saw the details and approved them in the app (D-117).
			if !by.Internal && by.HasDietary {
				if err := confirmApproved(ctx, tx, rid, rev, by.UserID, now); err != nil {
					return nil, err
				}
			}
			continue
		}
		if err := RequestChanges(ctx, tx, rid, rev, d.SHA256, by, comments[i], ev, now); err != nil {
			return nil, err
		}
		users, err := editorsOtherThan(ctx, q, rid, rev, by.UserID)
		if err != nil {
			return nil, err
		}
		if len(users) > 0 {
			notices = append(notices, ChangesNotice{Revision: rev, Users: users})
		}
	}
	return notices, nil
}

// validateDecisions checks the entries of a batch against the request's targets
// (field errors under name) and returns the trimmed comments.
func validateDecisions(name string, decisions []Decision, known map[uuid.UUID]bool) ([]string, error) {
	errs := map[string]string{}
	switch {
	case len(decisions) == 0:
		errs[name] = "decisions_required"
	case len(decisions) > MaxReviewTargets:
		errs[name] = "too_many_decisions"
	}
	seen := map[uuid.UUID]bool{}
	comments := make([]string, len(decisions))
	for i, d := range decisions {
		field := fmt.Sprintf("%s[%d]", name, i)
		if !known[d.TargetID] {
			errs[field+".target_id"] = "target_unknown"
		} else if seen[d.TargetID] {
			errs[field+".target_id"] = "target_duplicate"
		}
		seen[d.TargetID] = true
		switch d.Decision {
		case DecisionApproved:
			if d.Comment != "" {
				errs[field+".comment"] = "comment_not_allowed"
			}
		case DecisionChangesRequested:
			c, err := ValidateComment(d.Comment)
			if err != nil {
				var ae *apperr.Error
				if !errors.As(err, &ae) {
					return nil, err
				}
				errs[field+".comment"] = ae.Fields["comment"]
			}
			comments[i] = c
		default:
			errs[field+".decision"] = "decision_invalid"
		}
	}
	if len(errs) != 0 {
		return nil, apperr.Invalid("validation", errs)
	}
	return comments, nil
}

// EditorsToNotify returns the editors of revision rev other than the decider:
// the people emailed when changes were requested (FR-6.7).
func EditorsToNotify(ctx context.Context, tx pgx.Tx, rid, rev, decider uuid.UUID) ([]uuid.UUID, error) {
	return editorsOtherThan(ctx, store.New(tx), rid, rev, decider)
}

func editorsOtherThan(ctx context.Context, q *store.Queries, rid, rev, decider uuid.UUID) ([]uuid.UUID, error) {
	editors, err := q.RevisionEditors(ctx, store.RevisionEditorsParams{RestaurantID: rid, ID: rev})
	if err != nil {
		return nil, fmt.Errorf("read editors: %w", err)
	}
	out := slices.DeleteFunc(slices.Clone(editors), func(u uuid.UUID) bool { return u == decider })
	return out, nil
}

// MarkViewed records the first time a restaurant user with content.approve
// opened the request: it sets first_viewed_at and records
// review_request.viewed once, and reports whether this was the first open. A
// draft or cancelled request is not shown to the restaurant and is never marked.
func MarkViewed(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, now time.Time) (bool, error) {
	sent, err := store.New(tx).MarkReviewViewed(ctx, store.MarkReviewViewedParams{RestaurantID: rid, ID: id, Now: ts(now)})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mark review request viewed: %w", err)
	}
	var seconds any
	if sent.Valid {
		seconds = int64(now.Sub(sent.Time).Seconds())
	}
	if _, err := audit.Record(ctx, tx, audit.Event{Name: "review_request.viewed", RestaurantID: rid, TargetType: "review_request", TargetID: id,
		Payload: map[string]any{"first_view": true, "seconds_since_sent": seconds}}); err != nil {
		return false, err
	}
	return true, nil
}

// PriceEntry is a price entry of an item, shown next to its offers.
type PriceEntry struct {
	ID          uuid.UUID
	LabelCode   *string
	LabelCustom *string
	AmountPaise int64
}

// ApprovedContent is the approved revision of a target's item.
type ApprovedContent struct {
	RevisionID uuid.UUID
	RevisionNo int32
	Content    ItemContent
	SHA256     [32]byte
	// Confirmation says who confirmed the diet details; nil when nobody did.
	Confirmation *Confirmation
}

// ReviewTarget is a target of a review request with what a decider needs: the
// revision's content and hash, the item's approved content (nil without one),
// the fields that differ, and the item's price entries.
type ReviewTarget struct {
	ID            uuid.UUID
	Decision      string
	Comment       string
	DecidedAt     *time.Time
	DecidedBy     *uuid.UUID
	ItemID        uuid.UUID
	RevisionID    uuid.UUID
	RevisionNo    int32
	RevisionState string
	SHA256        [32]byte
	Content       ItemContent
	Approved      *ApprovedContent
	ChangedFields []string
	Prices        []PriceEntry
}

// ReviewDetail is a request with its targets: item revisions, or, for a request
// with a locale, translations.
type ReviewDetail struct {
	ReviewRequest
	Targets      []ReviewTarget
	Translations []TranslationTarget
}

// GetReview reads a request with its targets, their content and the approved
// content of their items, in three queries however many targets there are.
func GetReview(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID) (ReviewDetail, error) {
	q := store.New(tx)
	req, err := readReview(ctx, q, rid, id)
	if err != nil {
		return ReviewDetail{}, err
	}
	if req.Locale != nil {
		list, err := translationTargets(ctx, tx, rid, id, *req.Locale)
		if err != nil {
			return ReviewDetail{}, err
		}
		return ReviewDetail{ReviewRequest: req, Translations: list}, nil
	}
	rows, err := q.ReviewTargetRows(ctx, store.ReviewTargetRowsParams{RestaurantID: rid, ReviewRequestID: id})
	if err != nil {
		return ReviewDetail{}, fmt.Errorf("read review targets: %w", err)
	}
	items := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		items = append(items, r.ItemID)
	}
	approved, err := q.ApprovedRevisionsOf(ctx, store.ApprovedRevisionsOfParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return ReviewDetail{}, fmt.Errorf("read approved revisions: %w", err)
	}
	approvedOf := make(map[uuid.UUID]*ApprovedContent, len(approved))
	for _, a := range approved {
		approvedOf[a.ItemID] = &ApprovedContent{RevisionID: a.ID, RevisionNo: a.RevisionNo, SHA256: toArray(a.ContentSha256),
			Confirmation: confirmationOf(a.DietaryConfirmedBy, a.DietaryConfirmedAt, a.DietaryConfirmedVia, a.DietaryRecordedBy),
			Content: contentOf(storedContent{a.NameEn, a.DescriptionEn, a.DietaryClass, a.IngredientsEn, a.AllergenCodes, a.JainFriendly, a.Vegan, a.AllergenState,
				a.PortionEn, a.OfferValidFrom, a.OfferValidTo, a.OfferEntryIds, a.OfferAmounts,
				a.CookMinutes, a.SpiceLevel, a.ServesMin, a.ServesMax, a.CaloriesKcal, a.Highlight, a.PairItemIds})}
	}
	entries, err := q.PriceEntriesOf(ctx, store.PriceEntriesOfParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return ReviewDetail{}, fmt.Errorf("read price entries: %w", err)
	}
	pricesOf := map[uuid.UUID][]PriceEntry{}
	for _, e := range entries {
		pricesOf[e.ItemID] = append(pricesOf[e.ItemID], PriceEntry{ID: e.ID, LabelCode: textPtr(e.LabelCode), LabelCustom: textPtr(e.LabelCustom), AmountPaise: e.AmountPaise})
	}
	out := ReviewDetail{ReviewRequest: req, Targets: make([]ReviewTarget, 0, len(rows))}
	empty := ItemContent{AllergenState: AllergenNotProvided}
	for _, r := range rows {
		t := ReviewTarget{ID: r.TargetID, Decision: r.Decision, Comment: r.Comment.String, DecidedAt: timeOf(r.DecidedAt), ItemID: r.ItemID, RevisionID: r.RevisionID,
			RevisionNo: r.RevisionNo, RevisionState: r.RevisionState, SHA256: toArray(r.ContentSha256), Approved: approvedOf[r.ItemID], Prices: pricesOf[r.ItemID],
			Content: contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan, r.AllergenState,
				r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
				r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})}
		if r.DecidedBy.Valid {
			u := r.DecidedBy.UUID
			t.DecidedBy = &u
		}
		base := empty
		if t.Approved != nil {
			base = t.Approved.Content
		}
		t.ChangedFields = ChangedFields(base, t.Content)
		out.Targets = append(out.Targets, t)
	}
	return out, nil
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// ListReviews lists the restaurant's requests in the given states, the latest
// first, at most 100.
func ListReviews(ctx context.Context, tx pgx.Tx, rid uuid.UUID, states []string) ([]ReviewRequest, error) {
	rows, err := store.New(tx).ListReviewRows(ctx, store.ListReviewRowsParams{RestaurantID: rid, States: states})
	if err != nil {
		return nil, fmt.Errorf("list review requests: %w", err)
	}
	out := make([]ReviewRequest, 0, len(rows))
	for _, r := range rows {
		out = append(out, reviewOf(r))
	}
	return out, nil
}

// QueueRow is a request in the team's queue, with the restaurant's display name
// and the assignee's name (empty for none).
type QueueRow struct {
	ReviewRequest
	RestaurantName string
	AssigneeName   string
}

// ListReviewQueue lists the requests of every restaurant the transaction's
// access mode shows (design note 13). assignee is me (the viewer's), unassigned
// or any; state is open (draft or sent) or closed (completed, partially
// completed or cancelled). Anything else is ErrInvalidQueueFilter. At most 200.
func ListReviewQueue(ctx context.Context, tx pgx.Tx, viewer uuid.UUID, assignee, state string) ([]QueueRow, error) {
	p := store.ListReviewQueueParams{}
	switch assignee {
	case "any":
	case "unassigned":
		p.AssigneeFilter = "none"
	case "me":
		p.AssigneeFilter, p.AssigneeID = "id", viewer
	default:
		return nil, ErrInvalidQueueFilter
	}
	switch state {
	case "open":
		p.States = []string{ReviewDraft, ReviewSent}
	case "closed":
		p.States = []string{ReviewCompleted, ReviewPartiallyCompleted, ReviewCancelled}
	default:
		return nil, ErrInvalidQueueFilter
	}
	rows, err := store.New(tx).ListReviewQueue(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("list review queue: %w", err)
	}
	restaurants, users := make([]uuid.UUID, 0, len(rows)), make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		restaurants = append(restaurants, r.RestaurantID)
		if r.AssignedTo.Valid {
			users = append(users, r.AssignedTo.UUID)
		}
	}
	names, err := tenancy.RestaurantNames(ctx, tx, restaurants)
	if err != nil {
		return nil, err
	}
	assignees, err := tenancy.InternalNames(ctx, tx, users)
	if err != nil {
		return nil, err
	}
	out := make([]QueueRow, 0, len(rows))
	for _, r := range rows {
		row := QueueRow{ReviewRequest: reviewOf(r), RestaurantName: names[r.RestaurantID]}
		if r.AssignedTo.Valid {
			row.AssigneeName = assignees[r.AssignedTo.UUID]
		}
		out = append(out, row)
	}
	return out, nil
}

// ReviewAssignees lists the active internal users who may be assigned a review
// request: those who hold content.review.
func ReviewAssignees(ctx context.Context, tx pgx.Tx) ([]tenancy.Assignee, error) {
	return tenancy.InternalHolders(ctx, tx, authz.ContentReview)
}
