package content

// Review requests and the translations they hold (D-113). A request with a
// locale holds translations of that language; content calls translation to
// move them, and translation never imports content.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Decisions that set a target aside: nobody decided it.
const (
	DecisionSourceChanged = "source_changed"
	DecisionItemArchived  = "item_archived"
)

// LockTranslationRequests locks, in ID order, the sent requests with a pending
// translation target on these items or category names. A caller takes these
// locks before it locks the subjects (lock order).
func LockTranslationRequests(ctx context.Context, tx pgx.Tx, rid uuid.UUID, items, categories []uuid.UUID) ([]uuid.UUID, error) {
	got, err := store.New(tx).LockTranslationRequests(ctx, store.LockTranslationRequestsParams{RestaurantID: rid, Items: items, Categories: categories})
	if err != nil {
		return nil, fmt.Errorf("lock translation requests: %w", err)
	}
	return got, nil
}

// CheckTranslationRequests refuses with 409 in_open_review when a request not
// in locked holds these subjects: it was sent while the caller waited for them
// and cannot be locked any more. The caller holds the subjects' locks.
func CheckTranslationRequests(ctx context.Context, tx pgx.Tx, rid uuid.UUID, items, categories, locked []uuid.UUID) error {
	now, err := store.New(tx).TranslationRequestsOf(ctx, store.TranslationRequestsOfParams{RestaurantID: rid, Items: items, Categories: categories})
	if err != nil {
		return fmt.Errorf("read translation requests: %w", err)
	}
	for _, id := range now {
		if !slices.Contains(locked, id) {
			return errInOpenReview
		}
	}
	return nil
}

// SetAsideTranslations sets aside, with decision DecisionSourceChanged or
// DecisionItemArchived, the pending targets of sent requests on these
// translations; the requests' counts follow, and a finished request closes.
// locked are the requests the caller locked.
func SetAsideTranslations(ctx context.Context, tx pgx.Tx, rid uuid.UUID, ids, locked []uuid.UUID, decision string, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	set, err := store.New(tx).SetAsideTranslationTargets(ctx, store.SetAsideTranslationTargetsParams{RestaurantID: rid, Ids: ids, Decision: decision, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("set aside translation targets: %w", err)
	}
	return countSetAside(ctx, tx, rid, set, locked, now)
}

// outdateTranslations marks the translations of item outdated when the newly
// approved revision rev has other English than they were written for (D-111).
func outdateTranslations(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, rev revision, locked []uuid.UUID, now time.Time) error {
	c := rev.Content
	source := translation.SourceHash(translation.Text{Name: c.NameEN, Description: c.DescriptionEN, Ingredients: c.IngredientsEN, Portion: c.PortionEN})
	waiting, err := translation.MarkOutdated(ctx, tx, rid, translation.Subject{Type: translation.SubjectItem, ID: item}, source, &rev.ID, now)
	if err != nil {
		return err
	}
	return SetAsideTranslations(ctx, tx, rid, waiting, locked, DecisionSourceChanged, now)
}

var errForbiddenTranslations = apperr.New(apperr.Forbidden, "forbidden_capability", "You may not decide translations.")

// TranslationTarget is a translation in a review request with what a decider
// needs.
type TranslationTarget struct {
	ID            uuid.UUID
	Decision      string
	Comment       string
	DecidedAt     *time.Time
	DecidedBy     *uuid.UUID
	TranslationID uuid.UUID
	translation.Proposal
}

// SendTranslations creates a review request of the checked translations of one
// language that the restaurant approves and sends it, in one step: a request of
// translations has no draft. It returns the request and the Owner and active
// Managers, to be emailed.
//
// It locks the restaurant row (the language selection), then the subjects and
// translations (translation.Send); the request row is new.
func SendTranslations(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, locale, title string, assignee *uuid.UUID, list []uuid.UUID,
	now time.Time,
) (ReviewRequest, []uuid.UUID, error) {
	none := ReviewRequest{}
	if !slices.Contains(translation.Locales, locale) {
		return none, nil, errReviewNotFound
	}
	errs := map[string]string{}
	title = validTitle(errs, title)
	if assignee != nil {
		if err := checkAssignee(ctx, tx, errs, *assignee); err != nil {
			return none, nil, err
		}
	}
	switch {
	case len(list) == 0:
		errs["translation_ids"] = "translations_required"
	case len(list) > MaxReviewTargets:
		errs["translation_ids"] = "too_many_translations"
	default:
		seen := map[uuid.UUID]bool{}
		for i, id := range list {
			if seen[id] {
				errs[fmt.Sprintf("translation_ids[%d]", i)] = "translation_duplicate"
			}
			seen[id] = true
		}
	}
	if len(errs) != 0 {
		return none, nil, apperr.Invalid("validation", errs)
	}
	approver, err := translation.LockApprover(ctx, tx, rid, locale)
	if err != nil {
		return none, nil, err
	}
	if approver != translation.ApproverRestaurant {
		return none, nil, translation.ErrLanguageNotRestaurant
	}
	sent, err := translation.Send(ctx, tx, rid, locale, list, now)
	if err != nil {
		return none, nil, err
	}
	q := store.New(tx)
	id := ids.New()
	if err := q.InsertReview(ctx, store.InsertReviewParams{ID: id, RestaurantID: rid, Title: title, CreatedBy: by, AssignedTo: nullID(assignee),
		TargetCount: int32(len(list)), Locale: pgtype.Text{String: locale, Valid: true}}); err != nil { //nolint:gosec // at most 300
		return none, nil, fmt.Errorf("insert review request: %w", err)
	}
	types := map[string]int{}
	for _, target := range list {
		t := sent[target]
		types[t.TargetType]++
		if err := q.InsertTranslationTarget(ctx, store.InsertTranslationTargetParams{ID: ids.New(), RestaurantID: rid, ReviewRequestID: id,
			TargetType: t.TargetType, TargetID: target, TargetContentSha256: t.SHA256[:]}); err != nil {
			return none, nil, fmt.Errorf("insert review target: %w", err)
		}
	}
	if _, err := q.SendReviewRow(ctx, store.SendReviewRowParams{RestaurantID: rid, ID: id, Now: ts(now)}); err != nil {
		return none, nil, fmt.Errorf("send review request: %w", err)
	}
	for name, payload := range map[string]map[string]any{
		"review_request.created": {"target_count": len(list), "target_types": types},
		"review_request.sent":    {"target_count": len(list), "notify_channel": "email"},
	} {
		if _, err := audit.Record(ctx, tx, audit.Event{Name: name, RestaurantID: rid, TargetType: "review_request", TargetID: id, Payload: payload}); err != nil {
			return none, nil, err
		}
	}
	out, err := readReview(ctx, q, rid, id)
	if err != nil {
		return none, nil, err
	}
	users, err := tenancy.ActiveApprovers(ctx, tx, rid)
	return out, users, err
}

// translationBatch is how the decisions of one batch are recorded.
type translationBatch struct {
	approver          uuid.UUID // who approves, and who decides each target
	decider           uuid.UUID // not told about their own request for changes
	onBehalf          bool
	capacity, channel string
	recordedBy        *uuid.UUID
	evidence          *translation.Evidence
	approvedAt        time.Time
}

// decideTranslations is DecideReview for a request of translations: the Owner or
// a Manager in the app, or the team on the restaurant's behalf with evidence,
// which never decides a translation it wrote. The caller locked the request and
// checked that it is sent.
func decideTranslations(ctx context.Context, tx pgx.Tx, rid uuid.UUID, req store.ReviewRequest, by Approver, ev *Evidence,
	decisions []Decision, now time.Time,
) ([]ChangesNotice, error) {
	targets, comments, err := pendingTranslations(ctx, tx, rid, req.ID, "decisions", decisions)
	if err != nil {
		return nil, err
	}
	how := translationBatch{approver: by.UserID, decider: by.UserID, capacity: CapacityRestaurantApprover, channel: ChannelReview, approvedAt: now}
	switch {
	case !by.Internal:
		if ev != nil {
			return nil, fieldError("evidence", "evidence_not_allowed")
		}
	default:
		how.onBehalf, how.capacity, how.channel = true, CapacityOnBehalf, ChannelOnBehalf
		if err := notAnEditor(ctx, tx, rid, by.UserID, targets); err != nil {
			return nil, err
		}
		if ev == nil {
			return nil, fieldError("evidence", "evidence_required")
		}
		out, err := checkEvidence(ctx, tx, rid, *ev, timeOf(req.SentAt), now, true)
		if err != nil {
			return nil, err
		}
		if ok, err := tenancy.ActiveMemberWith(ctx, tx, rid, out.AgreedBy, authz.TranslationApprove); err != nil {
			return nil, err
		} else if !ok {
			return nil, fieldError("evidence.agreed_by_user_id", "agreed_by_invalid")
		}
		e := translation.Evidence(out)
		how.evidence = &e
	}
	return applyTranslations(ctx, tx, rid, req, how, targets, decisions, comments, now)
}

// RecordExternalTranslations records that the Owner or Manager approver approved
// translations of a sent request outside the app (D-12, D-110): the employee
// recorder is never one who wrote them, the approval time is the time of the
// agreement, and it only approves. All or none. A request without a locale is
// not found.
func RecordExternalTranslations(ctx context.Context, tx pgx.Tx, rid, id, approver, recorder uuid.UUID, ev Evidence, list []Decision, now time.Time) error {
	req, err := store.New(tx).LockReview(ctx, store.LockReviewParams{RestaurantID: rid, ID: id})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !req.Locale.Valid {
		return errReviewNotFound
	}
	if err != nil {
		return fmt.Errorf("lock review request: %w", err)
	}
	if req.State != ReviewSent {
		return errReviewClosed
	}
	for i, d := range list {
		if d.Decision != DecisionApproved {
			return fieldError(fmt.Sprintf("translations[%d].decision", i), "decision_invalid")
		}
	}
	targets, comments, err := pendingTranslations(ctx, tx, rid, id, "translations", list)
	if err != nil {
		return err
	}
	ok, err := tenancy.ActiveMemberWith(ctx, tx, rid, approver, authz.TranslationApprove)
	if err != nil {
		return err
	}
	if !ok || approver == recorder {
		return fieldError("approver_user_id", "approver_invalid")
	}
	if err := notAnEditor(ctx, tx, rid, recorder, targets); err != nil {
		return err
	}
	ev.AgreedBy = approver // the approver is who agreed
	out, err := checkEvidence(ctx, tx, rid, ev, timeOf(req.SentAt), now, false)
	if err != nil {
		return err
	}
	e := translation.Evidence(out)
	how := translationBatch{approver: approver, decider: recorder, capacity: CapacityRestaurantApprover, channel: ChannelExternal,
		recordedBy: &recorder, evidence: &e, approvedAt: out.AgreedAt}
	_, err = applyTranslations(ctx, tx, rid, req, how, targets, list, comments, now)
	return err
}

// pendingTranslations returns the target of each decision, in the decisions'
// order, after checking that all are pending targets of the request with the
// text the decider saw, and locks their subjects and translations.
func pendingTranslations(ctx context.Context, tx pgx.Tx, rid, request uuid.UUID, name string, decisions []Decision) (
	[]store.TranslationTargetsRow, []string, error,
) {
	q := store.New(tx)
	rows, err := q.TranslationTargets(ctx, store.TranslationTargetsParams{RestaurantID: rid, ReviewRequestID: request})
	if err != nil {
		return nil, nil, fmt.Errorf("read review targets: %w", err)
	}
	byTarget := make(map[uuid.UUID]store.TranslationTargetsRow, len(rows))
	known := make(map[uuid.UUID]bool, len(rows))
	for _, t := range rows {
		byTarget[t.ID], known[t.ID] = t, true
	}
	comments, err := validateDecisions(name, decisions, known)
	if err != nil {
		return nil, nil, err
	}
	targets := make([]store.TranslationTargetsRow, len(decisions))
	list := make([]uuid.UUID, len(decisions))
	for i, d := range decisions {
		t := byTarget[d.TargetID]
		if t.Decision != "pending" {
			return nil, nil, errTargetDecided
		}
		if toArray(t.TargetContentSha256) != d.SHA256 {
			return nil, nil, errContentChanged
		}
		targets[i], list[i] = t, t.TargetID
	}
	req, err := q.GetReviewRow(ctx, store.GetReviewRowParams{RestaurantID: rid, ID: request})
	if err != nil {
		return nil, nil, fmt.Errorf("read review request: %w", err)
	}
	if err := translation.Lock(ctx, tx, rid, req.Locale.String, list); err != nil {
		return nil, nil, err
	}
	return targets, comments, nil
}

// notAnEditor refuses with own_edit a user who wrote one of the translations.
func notAnEditor(ctx context.Context, tx pgx.Tx, rid, user uuid.UUID, targets []store.TranslationTargetsRow) error {
	list := make([]uuid.UUID, len(targets))
	for i, t := range targets {
		list[i] = t.TargetID
	}
	editors, err := translation.Editors(ctx, tx, rid, list)
	if err != nil {
		return err
	}
	for _, e := range editors {
		if slices.Contains(e, user) {
			return errOwnEdit
		}
	}
	return nil
}

// applyTranslations writes the checked decisions and returns one notice for each
// editor of a translation that was sent back.
func applyTranslations(ctx context.Context, tx pgx.Tx, rid uuid.UUID, req store.ReviewRequest, how translationBatch,
	targets []store.TranslationTargetsRow, decisions []Decision, comments []string, now time.Time,
) ([]ChangesNotice, error) {
	q := store.New(tx)
	sentAt := timeOf(req.SentAt)
	var back []uuid.UUID
	for i, d := range decisions {
		t := targets[i]
		p := store.DecideTargetParams{RestaurantID: rid, ReviewRequestID: req.ID, ID: t.ID, Decision: d.Decision, Now: ts(now),
			DecidedBy: uuid.NullUUID{UUID: how.approver, Valid: true}}
		if d.Decision == DecisionApproved {
			approval, err := translation.Approve(ctx, tx, rid, translation.ApproveInput{ID: t.TargetID, SHA256: d.SHA256, Approver: how.approver,
				Capacity: how.capacity, Channel: how.channel, RecordedBy: how.recordedBy, ApprovedAt: how.approvedAt, Evidence: how.evidence,
				ReviewTarget: &t.ID, ReviewRequest: &req.ID, SentAt: sentAt}, now)
			if err != nil {
				return nil, err
			}
			p.ApprovalID = uuid.NullUUID{UUID: approval, Valid: true}
		} else {
			if err := translation.RequestChanges(ctx, tx, rid, t.TargetID, d.SHA256, comments[i], now); err != nil {
				return nil, err
			}
			p.Comment = pgtype.Text{String: comments[i], Valid: true}
			back = append(back, t.TargetID)
		}
		n, err := q.DecideTarget(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("decide review target: %w", err)
		}
		if n != 1 {
			return nil, errTargetDecided
		}
		sent, err := countDecision(ctx, tx, rid, req.ID, d.Decision, now)
		if err != nil {
			return nil, err
		}
		if d.Decision == DecisionApproved {
			continue
		}
		var method, agreedBy any
		if how.evidence != nil {
			method, agreedBy = how.evidence.Method, how.evidence.AgreedBy.String()
		}
		requestID, seconds := sent.payload(now)
		if _, err := audit.Record(ctx, tx, audit.Event{Name: "review.changes_requested", RestaurantID: rid, TargetType: "translation", TargetID: t.TargetID,
			Payload: map[string]any{"review_request_id": requestID, "target_type": t.TargetType, "target_id": t.TargetID.String(),
				"seconds_since_sent": seconds, "on_behalf": how.onBehalf, "evidence_method": method, "agreed_by_user_id": agreedBy}}); err != nil {
			return nil, err
		}
	}
	if len(back) == 0 {
		return nil, nil
	}
	editors, err := translation.Editors(ctx, tx, rid, back)
	if err != nil {
		return nil, err
	}
	var users []uuid.UUID
	for _, e := range editors {
		users = append(users, e...)
	}
	slices.SortFunc(users, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	var notices []ChangesNotice
	for _, u := range slices.Compact(users) {
		if u != how.decider {
			notices = append(notices, ChangesNotice{Translation: true, Users: []uuid.UUID{u}})
		}
	}
	return notices, nil
}

// reopenTranslations returns the waiting translations of a request that is being
// cancelled to checked. The caller holds the request's lock.
func reopenTranslations(ctx context.Context, tx pgx.Tx, rid, request uuid.UUID, now time.Time) error {
	rows, err := store.New(tx).TranslationTargets(ctx, store.TranslationTargetsParams{RestaurantID: rid, ReviewRequestID: request})
	if err != nil {
		return fmt.Errorf("read review targets: %w", err)
	}
	var list []uuid.UUID
	for _, t := range rows {
		if t.Decision == "pending" {
			list = append(list, t.TargetID)
		}
	}
	return translation.Reopen(ctx, tx, rid, list, now)
}

// translationTargets reads the targets of a request of locale with their text,
// in two queries and translation.Proposals' fixed number.
func translationTargets(ctx context.Context, tx pgx.Tx, rid, request uuid.UUID, locale string) ([]TranslationTarget, error) {
	rows, err := store.New(tx).TranslationTargets(ctx, store.TranslationTargetsParams{RestaurantID: rid, ReviewRequestID: request})
	if err != nil {
		return nil, fmt.Errorf("read review targets: %w", err)
	}
	list := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		list[i] = r.TargetID
	}
	proposals, err := translation.Proposals(ctx, tx, rid, locale, list)
	if err != nil {
		return nil, err
	}
	out := make([]TranslationTarget, 0, len(rows))
	for _, r := range rows {
		t := TranslationTarget{ID: r.ID, Decision: r.Decision, Comment: r.Comment.String, DecidedAt: timeOf(r.DecidedAt), TranslationID: r.TargetID,
			Proposal: proposals[r.TargetID]}
		t.SHA256 = toArray(r.TargetContentSha256)
		if r.DecidedBy.Valid {
			u := r.DecidedBy.UUID
			t.DecidedBy = &u
		}
		out = append(out, t)
	}
	return out, nil
}
