package branding

// What the onboarding approval does with a waiting version (D-143). content
// holds the request and its targets; it calls these functions with the
// restaurant row locked and decides the target itself.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/branding/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

var errNotWaiting = apperr.New(apperr.Conflict, "content_changed", "The branding changed since you saw it; reload and look at it again.")

// ReviewTarget is the target of the onboarding approval that decides a version.
type ReviewTarget struct {
	Request, Target uuid.UUID
	SentAt          time.Time
}

// ApproveWaiting approves the waiting version r, the target t, as by: the
// earlier approved version ends, r becomes the live one and the restaurant
// takes its name. It returns the ID of the approval, which decides the target.
func ApproveWaiting(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, r Revision, t ReviewTarget, now time.Time) (uuid.UUID, error) {
	q := store.New(tx)
	ended, err := q.SupersedeRevisions(ctx, store.SupersedeRevisionsParams{RestaurantID: rid, States: []string{StateApproved}})
	if err != nil {
		return uuid.Nil, fmt.Errorf("end the approved version: %w", err)
	}
	for _, old := range ended {
		if err := recordState(ctx, tx, rid, old.ID, old.State, StateSuperseded); err != nil {
			return uuid.Nil, err
		}
	}
	n, err := q.ApproveWaitingRevision(ctx, store.ApproveWaitingRevisionParams{RestaurantID: rid, ID: r.ID,
		ConfirmedBy: uuid.NullUUID{UUID: by, Valid: true}, ConfirmedAt: ts(now)})
	if err != nil {
		return uuid.Nil, fmt.Errorf("approve the branding: %w", err)
	}
	if n != 1 {
		return uuid.Nil, errNotWaiting
	}
	if err := recordState(ctx, tx, rid, r.ID, StateWaiting, StateApproved); err != nil {
		return uuid.Nil, err
	}
	if err := q.SetApprovedRevision(ctx, store.SetApprovedRevisionParams{
		ID: rid, RevisionID: r.ID, DisplayName: r.DisplayName, Now: ts(now)}); err != nil {
		return uuid.Nil, fmt.Errorf("make the branding live: %w", err)
	}
	id := ids.New()
	if err := q.InsertApproval(ctx, store.InsertApprovalParams{
		ID: id, RestaurantID: rid, TargetID: r.ID, TargetContentSha256: r.SHA256[:], ApproverUserID: by,
		ApproverCapacity: capacityApprover, Channel: channelReview, Now: ts(now),
		ReviewTargetID: uuid.NullUUID{UUID: t.Target, Valid: true}}); err != nil {
		return uuid.Nil, fmt.Errorf("record the approval: %w", err)
	}
	return id, recordApproval(ctx, tx, rid, approval{id: id, target: r.ID, sha256: r.SHA256, approver: by,
		capacity: capacityApprover, channel: channelReview, request: t.Request.String(),
		seconds: int64(now.Sub(t.SentAt).Seconds())}, now)
}

// SendBack sends the waiting version id back with the restaurant's comment and
// returns who saved it.
func SendBack(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, comment string) (uuid.UUID, error) {
	by, err := store.New(tx).SendBackRevision(ctx, store.SendBackRevisionParams{RestaurantID: rid, ID: id, Comment: comment})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errNotWaiting
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("send the branding back: %w", err)
	}
	return by, recordState(ctx, tx, rid, id, StateWaiting, StateChangesRequested)
}

// SetAsideOpen ends the version of rid that waits or was sent back, if there is
// one: onboarding ends without it, and nothing approves it afterwards. The
// caller holds the restaurant row.
func SetAsideOpen(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
	ended, err := store.New(tx).SupersedeRevisions(ctx, store.SupersedeRevisionsParams{RestaurantID: rid,
		States: []string{StateWaiting, StateChangesRequested}})
	if err != nil {
		return fmt.Errorf("set aside the open version: %w", err)
	}
	for _, old := range ended {
		if err := recordState(ctx, tx, rid, old.ID, old.State, StateSuperseded); err != nil {
			return err
		}
	}
	return nil
}

func recordState(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, from, to string) error {
	_, err := audit.Record(ctx, tx, audit.Event{Name: "branding_revision.state_changed", RestaurantID: rid,
		TargetType: targetType, TargetID: id, Payload: map[string]any{"from": from, "to": to}})
	return err
}
