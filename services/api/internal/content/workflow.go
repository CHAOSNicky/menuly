package content

// The revision workflow (doc 04 §5.1, T8): submit, internal review, return,
// send, withdraw, approve and request changes.
//
// Lock order (T8 plan, Global Constraints): review request rows in ascending ID
// order, then the item row, then the revisions. Every function here that
// changes a revision's state or moves the item's approved-revision pointer holds
// the item row FOR NO KEY UPDATE first: the deferred approved_revision_rule
// trigger of migration 00010 takes FOR SHARE locks on the item at commit, and a
// writer that reached the revision first could deadlock with it. A decision (approve,
// request changes, withdraw) first locks the sent review requests that hold a
// pending target on the revision (LockOpenRequestsOf), through LockForDecision.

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
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// Approver capacities of an approval (doc 05 §3.5).
const (
	CapacityRestaurantApprover = "restaurant_approver"
	CapacityOnBehalf           = "menuly_on_behalf"
	CapacityOwnEdit            = "platform_owner_own_edit"
	// CapacityOnRequest is a team member's save after onboarding, made on the
	// restaurant's recorded request (D-144).
	CapacityOnRequest = "menuly_on_request"
)

// Channels of an approval.
const (
	ChannelSaveAndApprove = "in_app_save_and_approve"
	ChannelReview         = "in_app_review"
	ChannelExternal       = "external_recorded"
	ChannelOnBehalf       = "internal_on_behalf"
)

// Application errors of the workflow. The code is what the client reads.
var (
	// ErrVersionConflict is a stale draft version (FR-4.12); the caller logs
	// edit.conflict_detected.
	ErrVersionConflict = apperr.New(apperr.Conflict, "version_conflict", "This was changed since you opened it; reload and try again.")
	// ErrRevisionLocked is a save on a revision that is in internal review or
	// awaiting approval (design note 5).
	ErrRevisionLocked = apperr.New(apperr.Conflict, "revision_locked", "This item is waiting for review and cannot be changed now.")

	errRevisionNotFound   = apperr.New(apperr.NotFound, "not_found", "No such revision.")
	errRevisionState      = apperr.New(apperr.Conflict, "revision_state", "The revision is not in a state that allows this.")
	errContentChanged     = apperr.New(apperr.Conflict, "content_changed", "The content changed since you saw it; reload and look at it again.")
	errDraftSaveAgain     = apperr.New(apperr.Conflict, "draft_save_again", "Save this dish again, then send or approve it.")
	errOwnEdit            = apperr.New(apperr.Conflict, "own_edit", "A person who edited this content cannot approve it for the restaurant.")
	errNotOwnEdit         = apperr.New(apperr.Conflict, "not_own_edit", "Only the Platform Owner's own edit, with no other editor, is approved this way.")
	errInOpenReview       = apperr.New(apperr.Conflict, "in_open_review", "The revision is part of a review request that was sent; reload and try again.")
	errDietaryCapability  = apperr.New(apperr.Forbidden, "forbidden_capability", "You may not set Jain-friendly or Vegan.")
	errPhotoCapability    = apperr.New(apperr.Forbidden, "forbidden_capability", "You may not approve photos.")
	errBrandingCapability = apperr.New(apperr.Forbidden, "forbidden_capability", "You may not approve branding.")
)

// Approver is the user who acts: the approver in the app, the internal user on
// the restaurant's behalf or for their own edit, or, for an external approval,
// the Owner or Manager who approved outside the app. HasDietary says whether
// the acting user holds the dietary attribute capability (content.dietary_attributes.set,
// or restaurants.dietary_attributes.set for an internal user, D-16).
type Approver struct {
	UserID     uuid.UUID
	Internal   bool
	HasDietary bool
}

// ApproveInput is one approval. Capacity and Channel pair as the approvals
// table checks them. RecordedBy is the internal user who records an external
// approval; Evidence is required for an external approval and an approval on
// the restaurant's behalf, and for an own edit that sets or changes dietary or
// allergen data. ReviewTarget is the review target the approval decides.
type ApproveInput struct {
	Revision     uuid.UUID
	SHA256       [32]byte
	Approver     Approver
	Capacity     string
	Channel      string
	RecordedBy   *uuid.UUID
	Evidence     *Evidence
	ReviewTarget *uuid.UUID
	// ChangeRequest is the recorded request of an approval on request.
	ChangeRequest *uuid.UUID
	// Event, when set, receives the ID of the approval.recorded event.
	Event *uuid.UUID
}

// revision is a stored revision as the workflow reads it.
type revision struct {
	ID, ItemID  uuid.UUID
	No, Version int32
	State       string
	Content     ItemContent
	Editors     []uuid.UUID
	SHA256      [32]byte
	SubmittedAt *time.Time
}

func loadRevision(ctx context.Context, q *store.Queries, rid, id uuid.UUID) (revision, error) {
	r, err := q.RevisionForUpdate(ctx, store.RevisionForUpdateParams{RestaurantID: rid, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return revision{}, errRevisionNotFound
	}
	if err != nil {
		return revision{}, fmt.Errorf("load revision: %w", err)
	}
	return revision{ID: r.ID, ItemID: r.ItemID, No: r.RevisionNo, Version: r.Version, State: r.State, Editors: r.Editors,
		SHA256: toArray(r.ContentSha256), SubmittedAt: timeOf(r.SubmittedAt),
		Content: contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan,
			r.AllergenState, r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
			r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})}, nil
}

// checkStoredHash refuses a revision whose stored content_sha256 is not the
// hash of the content just loaded with it (D-11): an approval names the hash,
// so the hash must cover what is approved. Every save keeps the two equal; a
// difference means a save by the release before this one, which does not know
// the details of D-191, or a direct change of the row. The next Save writes the
// hash again.
func (r revision) checkStoredHash() error {
	if Hash(r.Content) != r.SHA256 {
		return errDraftSaveAgain
	}
	return nil
}

// LockOpenRequestsOf locks, in ID order, the sent_to_owner review requests that
// hold a pending target on revision rev, and returns their IDs. Every caller of
// Approve and RequestChanges calls it (through LockForDecision) before it locks
// the item; the first lock of a decision is a request lock, never the item's.
func LockOpenRequestsOf(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID) ([]uuid.UUID, error) {
	got, err := store.New(tx).LockOpenRequestsOf(ctx, store.LockOpenRequestsOfParams{RestaurantID: rid, RevisionID: rev})
	if err != nil {
		return nil, fmt.Errorf("lock review requests: %w", err)
	}
	return got, nil
}

// lockPath takes the locks of a change to revision rev in the lock order: the
// requests that hold it as a pending target (with requests), the item, then
// the revision. It returns the revision and the requests it locked. A revision
// of another restaurant, or of an archived item, is not found.
//
// The requests are read before the item lock, so a request sent while the
// caller waited for the item lock is not among them. SendReview holds the item
// locks of its targets until it commits, so the caller gets the item lock only
// after such a request is committed, and reads the requests again: one that was
// not locked is 409 in_open_review (the caller cannot lock a request now, after
// the item, without breaking the lock order; the user reloads and decides
// through the request).
func lockPath(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, mode lockMode) (revision, []uuid.UUID, error) {
	q := store.New(tx)
	item, err := q.RevisionItem(ctx, store.RevisionItemParams{RestaurantID: rid, ID: rev})
	if errors.Is(err, pgx.ErrNoRows) {
		return revision{}, nil, errRevisionNotFound
	}
	if err != nil {
		return revision{}, nil, fmt.Errorf("find item of revision: %w", err)
	}
	var locked []uuid.UUID
	switch mode {
	case lockRevisionRequests:
		if locked, err = LockOpenRequestsOf(ctx, tx, rid, rev); err != nil {
			return revision{}, nil, err
		}
	case lockDecisionRequests:
		if locked, err = q.LockRequestsOfDecision(ctx, store.LockRequestsOfDecisionParams{RestaurantID: rid, RevisionID: rev, ItemID: item}); err != nil {
			return revision{}, nil, fmt.Errorf("lock review requests: %w", err)
		}
	}
	if _, err := q.LockItem(ctx, store.LockItemParams{RestaurantID: rid, ID: item}); errors.Is(err, pgx.ErrNoRows) {
		return revision{}, nil, errRevisionNotFound
	} else if err != nil {
		return revision{}, nil, fmt.Errorf("lock item: %w", err)
	}
	if mode != lockNoRequests {
		now, err := q.OpenRequestsOf(ctx, store.OpenRequestsOfParams{RestaurantID: rid, RevisionID: rev})
		if err != nil {
			return revision{}, nil, fmt.Errorf("read review requests: %w", err)
		}
		for _, id := range now {
			if !slices.Contains(locked, id) {
				return revision{}, nil, errInOpenReview
			}
		}
	}
	if mode == lockDecisionRequests {
		if err := CheckTranslationRequests(ctx, tx, rid, []uuid.UUID{item}, nil, locked); err != nil {
			return revision{}, nil, err
		}
	}
	r, err := loadRevision(ctx, q, rid, rev)
	return r, locked, err
}

// lockMode says which review requests lockPath locks before the item.
type lockMode int

const (
	lockNoRequests       lockMode = iota
	lockRevisionRequests          // those that hold the revision
	lockDecisionRequests          // and those that hold a translation of its item
)

// LockForDecision takes every lock a decision on revision rev needs, in the
// lock order: the sent requests that hold it or a translation of its item as a
// pending target, then the item. Approve and RequestChanges come after it in
// the same transaction. A revision that is not the restaurant's is not found.
func LockForDecision(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID) error {
	_, _, err := lockPath(ctx, tx, rid, rev, lockDecisionRequests)
	return err
}

// moveRevision moves a revision between two states and records
// revision.state_changed; a revision that is not in from is a state conflict.
func moveRevision(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, from, to string) error {
	n, err := store.New(tx).MoveRevision(ctx, store.MoveRevisionParams{RestaurantID: rid, ID: rev, FromState: from, ToState: to})
	if err != nil {
		return fmt.Errorf("move revision to %s: %w", to, err)
	}
	if n != 1 {
		return errRevisionState
	}
	return stateChanged(ctx, tx, rid, rev, from, to, false)
}

func stateChanged(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, from, to string, comment bool) error {
	_, err := audit.Record(ctx, tx, audit.Event{Name: "revision.state_changed", RestaurantID: rid, TargetType: "revision", TargetID: rev,
		Payload: map[string]any{"from": from, "to": to, "comment_present": comment}})
	return err
}

// Submit moves a draft to awaiting_approval (the restaurant's submit), or to
// internal_review (the team's), if version is the draft's current version.
// Awaiting approval sets submitted_at. Content is immutable from here on.
func Submit(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, version int32, to string, now time.Time) error {
	if to != StateAwaitingApproval && to != StateInternalReview {
		return fmt.Errorf("content: cannot submit to %q", to)
	}
	r, _, err := lockPath(ctx, tx, rid, rev, lockNoRequests)
	if err != nil {
		return err
	}
	if r.State != StateDraft {
		return errRevisionState
	}
	if r.Version != version {
		return ErrVersionConflict
	}
	return moveWith(ctx, tx, rid, rev, StateDraft, to, to == StateAwaitingApproval, "", now)
}

// Return sends a revision in internal review back to draft, with an optional
// comment for its editors (1 to 1,000 characters when given).
func Return(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, comment string) error {
	comment = strings.TrimSpace(comment)
	if comment != "" {
		var err error
		if comment, err = ValidateComment(comment); err != nil {
			return err
		}
	}
	r, _, err := lockPath(ctx, tx, rid, rev, lockNoRequests)
	if err != nil {
		return err
	}
	if r.State != StateInternalReview {
		return errRevisionState
	}
	return moveWith(ctx, tx, rid, rev, StateInternalReview, StateDraft, false, comment, time.Time{})
}

// Send moves a revision in internal review to awaiting_approval for the
// restaurant, with submitted_at (FR-6.2).
func Send(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, now time.Time) error {
	r, _, err := lockPath(ctx, tx, rid, rev, lockNoRequests)
	if err != nil {
		return err
	}
	if r.State != StateInternalReview {
		return errRevisionState
	}
	return moveWith(ctx, tx, rid, rev, StateInternalReview, StateAwaitingApproval, true, "", now)
}

// moveWith moves a revision, sets submitted_at to now when submitted, and
// replaces its review comment (empty clears it). It records the state change.
func moveWith(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, from, to string, submitted bool, comment string, now time.Time) error {
	p := store.MoveRevisionWithParams{RestaurantID: rid, ID: rev, FromState: from, ToState: to}
	if submitted {
		p.SubmittedAt = pgtype.Timestamptz{Time: now, Valid: true}
	}
	if comment != "" {
		p.ReviewComment = pgtype.Text{String: comment, Valid: true}
	}
	n, err := store.New(tx).MoveRevisionWith(ctx, p)
	if err != nil {
		return fmt.Errorf("move revision to %s: %w", to, err)
	}
	if n != 1 {
		return errRevisionState
	}
	return stateChanged(ctx, tx, rid, rev, from, to, comment != "")
}

// Withdraw discards an open revision. A restaurant user (by.Internal false)
// withdraws a draft or a revision with changes requested; the team withdraws
// any open revision. Neither withdraws a revision that is a pending target of a
// sent review request (409 in_open_review).
func Withdraw(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, by Editor) error {
	r, requests, err := lockPath(ctx, tx, rid, rev, lockRevisionRequests)
	if err != nil {
		return err
	}
	allowed := []string{StateDraft, StateChangesRequested}
	if by.Internal {
		allowed = append(allowed, StateInternalReview, StateAwaitingApproval)
	}
	if !slices.Contains(allowed, r.State) {
		return errRevisionState
	}
	if len(requests) > 0 {
		return errInOpenReview
	}
	return moveRevision(ctx, tx, rid, rev, r.State, StateDiscarded)
}

// sentRequest is the sent review request whose pending targets a decision
// decided.
type sentRequest struct {
	ID     uuid.UUID
	SentAt time.Time
}

// decideTargets decides every pending target of a sent review request on the
// revision (design note 7), keeps the request's counts, closes it when nothing
// is pending (completed when every target was approved, otherwise
// partially_completed, with review_request.closed) and returns the request
// that sent it, nil when there is none. The caller holds the locks of
// LockForDecision, so the request is locked.
func decideTargets(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, decision string, approval *uuid.UUID, comment string, by uuid.UUID, now time.Time) (*sentRequest, error) {
	q := store.New(tx)
	p := store.DecidePendingTargetsParams{RestaurantID: rid, RevisionID: rev, Decision: decision, Now: pgtype.Timestamptz{Time: now, Valid: true},
		DecidedBy: uuid.NullUUID{UUID: by, Valid: true}}
	if approval != nil {
		p.ApprovalID = uuid.NullUUID{UUID: *approval, Valid: true}
	}
	if comment != "" {
		p.Comment = pgtype.Text{String: comment, Valid: true}
	}
	decided, err := q.DecidePendingTargets(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("decide review targets: %w", err)
	}
	switch len(decided) {
	case 0:
		return nil, nil //nolint:nilnil // the revision is not a pending target of a sent request
	case 1:
	default:
		return nil, fmt.Errorf("content: revision %s is a pending target of %d sent review requests", rev, len(decided))
	}
	return countDecision(ctx, tx, rid, decided[0].ReviewRequestID, decision, now)
}

// countDecision moves one decided target out of its request's pending count and
// closes the request when nothing is pending.
func countDecision(ctx context.Context, tx pgx.Tx, rid, request uuid.UUID, decision string, now time.Time) (*sentRequest, error) {
	apply := store.ApplyTargetDecisionParams{RestaurantID: rid, ID: request, Now: pgtype.Timestamptz{Time: now, Valid: true}}
	if decision == "approved" {
		apply.Approved = 1
	} else {
		apply.Changes = 1
	}
	req, err := store.New(tx).ApplyTargetDecision(ctx, apply)
	if err != nil {
		return nil, fmt.Errorf("update review request counts: %w", err)
	}
	sent := &sentRequest{ID: request, SentAt: req.SentAt.Time}
	if req.PendingCount == 0 && req.State != ReviewSent { // an onboarding approval stays open
		if err := closedEvent(ctx, tx, rid, sent.ID, req.State, counts{req.ApprovedCount, req.ChangesRequestedCount, 0, req.ArchivedCount}, &sent.SentAt, now); err != nil {
			return nil, err
		}
	}
	return sent, nil
}

func (s *sentRequest) payload(now time.Time) (any, any) {
	if s == nil {
		return nil, nil
	}
	return s.ID.String(), int64(now.Sub(s.SentAt).Seconds())
}

// prefixed adds the field errors of ValidateEvidence to errs under the names
// of the API's nested object ("evidence.note"). An error that is not a
// validation error is returned as it is.
func prefixed(err error, errs map[string]string) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		return err
	}
	for f, c := range ae.Fields {
		errs["evidence."+f] = c
	}
	return nil
}

// checkEvidence validates evidence and, with agreedBy, that the person who
// agreed is an active Owner or Manager. Field errors are named "evidence.<field>".
func checkEvidence(ctx context.Context, tx pgx.Tx, rid uuid.UUID, e Evidence, notBefore *time.Time, now time.Time, agreedBy bool) (Evidence, error) {
	errs := map[string]string{}
	out, err := ValidateEvidence(e, notBefore, now)
	if err := prefixed(err, errs); err != nil {
		return Evidence{}, err
	}
	if agreedBy {
		ok, err := tenancy.ActiveApprover(ctx, tx, rid, e.AgreedBy)
		if err != nil {
			return Evidence{}, err
		}
		if !ok {
			errs["evidence.agreed_by_user_id"] = "agreed_by_invalid"
		}
	}
	if len(errs) != 0 {
		return Evidence{}, apperr.Invalid("validation", errs)
	}
	out.AgreedBy = e.AgreedBy
	return out, nil
}

func fieldError(field, code string) error {
	return apperr.Invalid("validation", map[string]string{field: code})
}

// priorContent is the content of the item's approved revision, nil without one.
func priorContent(ctx context.Context, q *store.Queries, rid uuid.UUID, pointer uuid.NullUUID) (*ItemContent, error) {
	if !pointer.Valid {
		return nil, nil
	}
	r, err := loadRevision(ctx, q, rid, pointer.UUID)
	if err != nil {
		return nil, err
	}
	return &r.Content, nil
}

// Approve approves revision in.Revision under the rules of its capacity and
// channel, and returns the approval's ID. The caller holds the request locks
// and the item lock (LockForDecision; for Save Changes & Approve, the item
// lock). It checks, in this order: the revision's state (a draft for Save
// Changes & Approve, otherwise awaiting approval: 409 revision_state), the
// content hash the approver saw (409 content_changed), and then the rules of
// the capacity (design notes 1 to 3, Global Constraints); it inserts the
// approval, supersedes the previous approved revision, points the item at the
// new one, decides the pending review targets and records
// revision.state_changed and approval.recorded. A refusal writes nothing.
func Approve(ctx context.Context, tx pgx.Tx, rid uuid.UUID, in ApproveInput, now time.Time) (uuid.UUID, error) {
	if err := checkPairing(in); err != nil {
		return uuid.Nil, err
	}
	q := store.New(tx)
	// The item lock first: a no-op for a caller that holds it, the right order
	// for one that forgot it.
	itemID, err := q.RevisionItem(ctx, store.RevisionItemParams{RestaurantID: rid, ID: in.Revision})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errRevisionNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find item of revision: %w", err)
	}
	item, err := q.LockItem(ctx, store.LockItemParams{RestaurantID: rid, ID: itemID})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errRevisionNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock item: %w", err)
	}
	// New English sets the waiting translations of the item aside: their
	// requests are locked here, a no-op for a caller that locked them before the
	// item.
	translationRequests, err := LockTranslationRequests(ctx, tx, rid, []uuid.UUID{itemID}, nil)
	if err != nil {
		return uuid.Nil, err
	}
	rev, err := loadRevision(ctx, q, rid, in.Revision)
	if err != nil {
		return uuid.Nil, err
	}
	want := StateAwaitingApproval
	if in.Channel == ChannelSaveAndApprove {
		want = StateDraft
	}
	if rev.State != want || !CanTransition(rev.State, StateApproved) {
		return uuid.Nil, errRevisionState
	}
	if rev.SHA256 != in.SHA256 {
		return uuid.Nil, errContentChanged
	}
	if err := rev.checkStoredHash(); err != nil {
		return uuid.Nil, err
	}
	prior, err := priorContent(ctx, q, rid, item.ApprovedRevisionID)
	if err != nil {
		return uuid.Nil, err
	}
	var empty ItemContent
	base := &empty
	if prior != nil {
		base = prior
	}
	jainVeganChanged := rev.Content.JainFriendly != base.JainFriendly || rev.Content.Vegan != base.Vegan
	dietaryChanged := DietaryChanged(prior, rev.Content)

	approvedAt := now
	var evidence *Evidence
	switch {
	case in.Capacity == CapacityRestaurantApprover && in.Channel != ChannelExternal:
		if in.Evidence != nil {
			return uuid.Nil, fieldError("evidence", "evidence_not_allowed")
		}
		if jainVeganChanged && !in.Approver.HasDietary {
			return uuid.Nil, errDietaryCapability
		}

	case in.Channel == ChannelExternal:
		if in.RecordedBy == nil || *in.RecordedBy == in.Approver.UserID {
			return uuid.Nil, fieldError("approver_user_id", "approver_invalid")
		}
		ok, err := tenancy.ActiveApprover(ctx, tx, rid, in.Approver.UserID)
		if err != nil {
			return uuid.Nil, err
		}
		if !ok {
			return uuid.Nil, fieldError("approver_user_id", "approver_invalid")
		}
		if slices.Contains(rev.Editors, *in.RecordedBy) {
			return uuid.Nil, errOwnEdit
		}
		if dietaryChanged {
			return uuid.Nil, fieldError("evidence", "external_not_allowed_dietary")
		}
		if in.Evidence == nil {
			return uuid.Nil, fieldError("evidence", "evidence_required")
		}
		ev := *in.Evidence
		ev.AgreedBy = in.Approver.UserID // the approver is who agreed
		out, err := checkEvidence(ctx, tx, rid, ev, rev.SubmittedAt, now, false)
		if err != nil {
			return uuid.Nil, err
		}
		evidence, approvedAt = &out, out.AgreedAt

	case in.Capacity == CapacityOnRequest:
		if jainVeganChanged && !in.Approver.HasDietary {
			return uuid.Nil, errDietaryCapability
		}

	case in.Capacity == CapacityOnBehalf:
		if slices.Contains(rev.Editors, in.Approver.UserID) {
			return uuid.Nil, errOwnEdit
		}
		if jainVeganChanged && !in.Approver.HasDietary {
			return uuid.Nil, errDietaryCapability
		}
		if in.Evidence == nil {
			return uuid.Nil, fieldError("evidence", "evidence_required")
		}
		out, err := checkEvidence(ctx, tx, rid, *in.Evidence, rev.SubmittedAt, now, true)
		if err != nil {
			return uuid.Nil, err
		}
		evidence = &out

	case in.Capacity == CapacityOwnEdit:
		if len(rev.Editors) != 1 || rev.Editors[0] != in.Approver.UserID {
			return uuid.Nil, errNotOwnEdit
		}
		if jainVeganChanged && !in.Approver.HasDietary {
			return uuid.Nil, errDietaryCapability
		}
		if in.Evidence == nil && dietaryChanged {
			return uuid.Nil, fieldError("evidence", "evidence_required")
		}
		if in.Evidence != nil { // no lower bound: the restaurant tells the Platform Owner what to enter
			out, err := checkEvidence(ctx, tx, rid, *in.Evidence, nil, now, true)
			if err != nil {
				return uuid.Nil, err
			}
			evidence = &out
		}
	}

	// Supersede the previous approved revision before approving this one (the
	// one_approved_revision_per_item index), then point the item at it.
	superseded, err := q.SupersedeApproved(ctx, store.SupersedeApprovedParams{RestaurantID: rid, ItemID: itemID})
	if err != nil {
		return uuid.Nil, fmt.Errorf("supersede approved revision: %w", err)
	}
	for _, id := range superseded {
		if err := stateChanged(ctx, tx, rid, id, StateApproved, StateSuperseded, false); err != nil {
			return uuid.Nil, err
		}
	}
	if err := moveRevision(ctx, tx, rid, rev.ID, rev.State, StateApproved); err != nil {
		return uuid.Nil, err
	}
	if _, err := q.PointItemAt(ctx, store.PointItemAtParams{RestaurantID: rid, ID: itemID, RevisionID: uuid.NullUUID{UUID: rev.ID, Valid: true}, Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
		return uuid.Nil, fmt.Errorf("point item at revision: %w", err)
	}
	if err := outdateTranslations(ctx, tx, rid, itemID, rev, translationRequests, now); err != nil {
		return uuid.Nil, err
	}

	id := ids.New()
	p := store.InsertApprovalParams{ID: id, RestaurantID: rid, TargetID: rev.ID, TargetContentSha256: rev.SHA256[:], ApproverUserID: in.Approver.UserID,
		ApproverCapacity: in.Capacity, ApprovedAt: pgtype.Timestamptz{Time: approvedAt, Valid: true}, Channel: in.Channel,
		RecordedAt: pgtype.Timestamptz{Time: now, Valid: true}, ChangeRequestID: nullID(in.ChangeRequest)}
	if in.RecordedBy != nil {
		p.RecordedByUserID = uuid.NullUUID{UUID: *in.RecordedBy, Valid: true}
	}
	// The approval belongs to the target of a sent review request that holds
	// the revision, whoever approves it and whether or not through the request
	// (design note 7). The caller holds the request's lock.
	target, err := q.PendingTargetOf(ctx, store.PendingTargetOfParams{RestaurantID: rid, RevisionID: rev.ID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if in.ReviewTarget != nil {
			return uuid.Nil, fmt.Errorf("content: %s is not a pending target of a sent request", in.ReviewTarget)
		}
	case err != nil:
		return uuid.Nil, fmt.Errorf("find review target: %w", err)
	case in.ReviewTarget != nil && *in.ReviewTarget != target:
		return uuid.Nil, fmt.Errorf("content: target %s is not the pending target %s of revision %s", in.ReviewTarget, target, rev.ID)
	default:
		p.ReviewTargetID = uuid.NullUUID{UUID: target, Valid: true}
	}
	if evidence != nil {
		p.EvidenceMethod = pgtype.Text{String: evidence.Method, Valid: true}
		p.EvidenceAgreedByUserID = uuid.NullUUID{UUID: evidence.AgreedBy, Valid: true}
		p.EvidenceAgreedAt = pgtype.Timestamptz{Time: evidence.AgreedAt, Valid: true}
		p.EvidenceNote = pgtype.Text{String: evidence.Note, Valid: true}
	}
	if err := q.InsertApproval(ctx, p); err != nil {
		return uuid.Nil, fmt.Errorf("insert approval: %w", err)
	}
	sent, err := decideTargets(ctx, tx, rid, rev.ID, "approved", &id, "", in.Approver.UserID, now)
	if err != nil {
		return uuid.Nil, err
	}
	event, err := recordApproval(ctx, tx, rid, approvalRecord{subject: "revision", targetType: "item_revision", id: id, target: rev.ID,
		sha256: rev.SHA256, approver: in.Approver.UserID, capacity: in.Capacity, channel: in.Channel, approvedAt: approvedAt,
		recordedBy: in.RecordedBy, changeRequest: in.ChangeRequest, evidence: evidence, sent: sent}, now)
	if err != nil {
		return uuid.Nil, err
	}
	if in.Event != nil {
		*in.Event = event
	}
	return id, nil
}

// approvalRecord is what approval.recorded says of an approval of a revision or
// a photo version.
type approvalRecord struct {
	subject, targetType string // the event's target and the approval's: revision, item_revision; photo_version twice
	id, target          uuid.UUID
	sha256              [32]byte
	approver            uuid.UUID
	capacity, channel   string
	approvedAt          time.Time
	recordedBy          *uuid.UUID
	changeRequest       *uuid.UUID
	evidence            *Evidence
	sent                *sentRequest // the review request whose target it decided
}

// recordApproval records approval.recorded and returns the event's ID.
func recordApproval(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a approvalRecord, now time.Time) (uuid.UUID, error) {
	var recorder, changeRequest, method, agreedBy any
	if a.recordedBy != nil {
		recorder = a.recordedBy.String()
	}
	if a.changeRequest != nil {
		changeRequest = a.changeRequest.String()
	}
	if a.evidence != nil {
		method, agreedBy = a.evidence.Method, a.evidence.AgreedBy.String()
	}
	requestID, seconds := a.sent.payload(now)
	return audit.Record(ctx, tx, audit.Event{Name: "approval.recorded", RestaurantID: rid, TargetType: a.subject, TargetID: a.target,
		Payload: map[string]any{
			"approval_id": a.id.String(), "target_type": a.targetType, "target_id": a.target.String(),
			"target_content_sha256": fmt.Sprintf("%x", a.sha256), "approver_user_id": a.approver.String(), "approver_capacity": a.capacity,
			"channel": a.channel, "approved_at": a.approvedAt.UTC().Format(time.RFC3339), "recorded_by_user_id": recorder,
			"evidence_asset_id": nil, "evidence_method": method, "agreed_by_user_id": agreedBy, "review_request_id": requestID,
			"seconds_since_sent": seconds, "change_request_id": changeRequest}})
}

// checkPairing refuses a capacity and channel that the approvals table would
// refuse, and an input that does not name who records an external approval.
// These are mistakes of the caller, not of the user.
func checkPairing(in ApproveInput) error {
	ok := false
	switch in.Capacity {
	case CapacityRestaurantApprover:
		ok = slices.Contains([]string{ChannelSaveAndApprove, ChannelReview, ChannelExternal}, in.Channel) && !in.Approver.Internal
	case CapacityOnBehalf:
		ok = in.Channel == ChannelOnBehalf && in.Approver.Internal
	case CapacityOwnEdit:
		ok = in.Channel == ChannelSaveAndApprove && in.Approver.Internal
	case CapacityOnRequest:
		ok = in.Channel == ChannelSaveAndApprove && in.Approver.Internal && in.ChangeRequest != nil
	}
	if !ok {
		return fmt.Errorf("content: capacity %q with channel %q (internal approver %t) is not an approval", in.Capacity, in.Channel, in.Approver.Internal)
	}
	return nil
}

// RequestChanges moves the awaiting revision rev to changes_requested with the
// comment of the decider by (1 to 1,000 characters), if sha is the hash the
// decider saw. A restaurant user decides in the app. The team decides on the
// restaurant's behalf with evidence (ev) that the restaurant asked for the
// change, and never on content one of them edited. The caller holds the locks
// of LockForDecision. It decides the pending review targets and records
// revision.state_changed and review.changes_requested.
func RequestChanges(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, sha [32]byte, by Approver, comment string, ev *Evidence, now time.Time) error {
	comment, err := ValidateComment(comment)
	if err != nil {
		return err
	}
	q := store.New(tx)
	itemID, err := q.RevisionItem(ctx, store.RevisionItemParams{RestaurantID: rid, ID: rev})
	if errors.Is(err, pgx.ErrNoRows) {
		return errRevisionNotFound
	}
	if err != nil {
		return fmt.Errorf("find item of revision: %w", err)
	}
	if _, err := q.LockItem(ctx, store.LockItemParams{RestaurantID: rid, ID: itemID}); errors.Is(err, pgx.ErrNoRows) {
		return errRevisionNotFound
	} else if err != nil {
		return fmt.Errorf("lock item: %w", err)
	}
	r, err := loadRevision(ctx, q, rid, rev)
	if err != nil {
		return err
	}
	if r.State != StateAwaitingApproval {
		return errRevisionState
	}
	if r.SHA256 != sha {
		return errContentChanged
	}
	if err := r.checkStoredHash(); err != nil {
		return err
	}
	var method, agreedBy any
	if by.Internal {
		if slices.Contains(r.Editors, by.UserID) {
			return errOwnEdit
		}
		if ev == nil {
			return fieldError("evidence", "evidence_required")
		}
		out, err := checkEvidence(ctx, tx, rid, *ev, r.SubmittedAt, now, true)
		if err != nil {
			return err
		}
		method, agreedBy = out.Method, out.AgreedBy.String()
	} else if ev != nil {
		return fieldError("evidence", "evidence_not_allowed")
	}
	n, err := q.MoveRevisionWith(ctx, store.MoveRevisionWithParams{RestaurantID: rid, ID: rev, FromState: StateAwaitingApproval, ToState: StateChangesRequested,
		ReviewComment: pgtype.Text{String: comment, Valid: true}})
	if err != nil {
		return fmt.Errorf("request changes: %w", err)
	}
	if n != 1 {
		return errRevisionState
	}
	if err := stateChanged(ctx, tx, rid, rev, StateAwaitingApproval, StateChangesRequested, true); err != nil {
		return err
	}
	sent, err := decideTargets(ctx, tx, rid, rev, "changes_requested", nil, comment, by.UserID, now)
	if err != nil {
		return err
	}
	requestID, seconds := sent.payload(now)
	_, err = audit.Record(ctx, tx, audit.Event{Name: "review.changes_requested", RestaurantID: rid, TargetType: "revision", TargetID: rev, Payload: map[string]any{
		"review_request_id": requestID, "target_type": "item_revision", "target_id": rev.String(), "seconds_since_sent": seconds,
		"on_behalf": by.Internal, "evidence_method": method, "agreed_by_user_id": agreedBy}})
	return err
}
