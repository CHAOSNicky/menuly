package content

// The restaurant's branding in the onboarding approval, and what a Save of it
// does to the approvals and translations that wait (D-143, D-192). The
// branding package writes the versions; review requests and their targets are
// this package's.

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// BrandingSaved is branding.Service.AfterSave: it sets aside the targets of the
// versions the Save ended and moves the translations of words that changed. An
// approved version outdates them (D-111); a version that waits only returns the
// checked ones to draft (D-161).
func BrandingSaved(ctx context.Context, tx pgx.Tx, rid uuid.UUID, saved branding.Revision, ended []uuid.UUID, now time.Time) error {
	q := store.New(tx)
	locked, err := q.LockBrandingRequests(ctx, rid)
	if err != nil {
		return fmt.Errorf("lock the requests of the branding: %w", err)
	}
	if len(ended) > 0 {
		set, err := q.SetAsideBrandingTargets(ctx, store.SetAsideBrandingTargetsParams{RestaurantID: rid, Ids: ended, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("set aside branding targets: %w", err)
		}
		if err := countSetAside(ctx, tx, rid, set, locked, now); err != nil {
			return err
		}
	}
	if saved.State == branding.StateApproved {
		return outdateRestaurant(ctx, tx, rid, saved, locked, now)
	}
	return translation.SourceEdited(ctx, tx, rid, restaurantSubject(rid), restaurantHash(saved), now)
}

func restaurantSubject(rid uuid.UUID) translation.Subject {
	return translation.Subject{Type: translation.SubjectRestaurant, ID: rid}
}

func restaurantHash(r branding.Revision) [32]byte {
	return translation.SourceHash(translation.RestaurantText(r.DisplayName, r.Description, r.Slogan))
}

// outdateRestaurant moves the translations of the restaurant's words that were
// written for other words than the version r that became live. The caller
// locked the requests.
func outdateRestaurant(ctx context.Context, tx pgx.Tx, rid uuid.UUID, r branding.Revision, locked []uuid.UUID, now time.Time) error {
	waiting, err := translation.MarkOutdated(ctx, tx, rid, restaurantSubject(rid), restaurantHash(r), nil, now)
	if err != nil {
		return err
	}
	return SetAsideTranslations(ctx, tx, rid, waiting, locked, DecisionSourceChanged, now)
}

// newPictures says whether r has a logo or cover that live does not.
func newPictures(r, live *branding.Revision) bool {
	var before branding.Content
	if live != nil {
		before = live.Content
	}
	differs := func(now, was *uuid.UUID) bool { return now != nil && (was == nil || *was != *now) }
	return differs(r.Logo, before.Logo) || differs(r.Cover, before.Cover)
}

// approveBranding approves the waiting version of the request d as by and
// decides its target.
func (d onboardingDecision) approveBranding(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, now time.Time) error {
	r := *d.read.menu.Branding
	target := *d.read.menu.BrandingTarget
	approval, err := branding.ApproveWaiting(ctx, tx, rid, by, r,
		branding.ReviewTarget{Request: d.req.ID, Target: target, SentAt: d.req.SentAt.Time}, now)
	if err != nil {
		return err
	}
	if _, err := decideOneTarget(ctx, tx, store.DecideTargetParams{RestaurantID: rid, ReviewRequestID: d.req.ID, ID: target,
		Decision: DecisionApproved, ApprovalID: uuid.NullUUID{UUID: approval, Valid: true}, Now: ts(now),
		DecidedBy: uuid.NullUUID{UUID: by, Valid: true}}, now); err != nil {
		return err
	}
	// The request holds every open request: nothing else waits on these words.
	return outdateRestaurant(ctx, tx, rid, r, []uuid.UUID{d.req.ID}, now)
}

// sendBackBranding sends the waiting version of target back with the comment
// of by, and returns who saved it.
func sendBackBranding(ctx context.Context, tx pgx.Tx, rid, request, by uuid.UUID, target store.RequestTargetsRow, comment string,
	now time.Time,
) (uuid.UUID, error) {
	saver, err := branding.SendBack(ctx, tx, rid, target.TargetID, comment)
	if err != nil {
		return uuid.Nil, err
	}
	sent, err := decideOneTarget(ctx, tx, store.DecideTargetParams{RestaurantID: rid, ReviewRequestID: request, ID: target.ID,
		Decision: DecisionChangesRequested, Comment: pgtype.Text{String: comment, Valid: true}, Now: ts(now),
		DecidedBy: uuid.NullUUID{UUID: by, Valid: true}}, now)
	if err != nil {
		return uuid.Nil, err
	}
	requestID, seconds := sent.payload(now)
	_, err = audit.Record(ctx, tx, audit.Event{Name: "review.changes_requested", RestaurantID: rid, TargetType: "branding_revision",
		TargetID: target.TargetID, Payload: map[string]any{"review_request_id": requestID, "target_type": "branding_revision",
			"target_id": target.TargetID.String(), "seconds_since_sent": seconds, "on_behalf": false, "evidence_method": nil,
			"agreed_by_user_id": nil}})
	return saver, err
}

// count is 1 when b holds, else 0.
func count(b bool) int {
	if b {
		return 1
	}
	return 0
}
