package notify

// The emails of the onboarding approval (D-143): to the Owner and the Managers
// when the menu waits for them, and to the team members whose work was sent
// back. Each is in the reader's language (D-139) and carries no menu text.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/notify/store"
)

// Job kinds of the onboarding approval's emails.
const (
	MenuApprovalEmailKind = "notify.menu_approval_email"
	MenuSentBackEmailKind = "notify.menu_sent_back_email"
)

// MenuApprovalEmailArgs names the onboarding approval and the user to email.
type MenuApprovalEmailArgs struct {
	RestaurantID    uuid.UUID `json:"restaurant_id"`
	ReviewRequestID uuid.UUID `json:"review_request_id"`
	UserID          uuid.UUID `json:"user_id"`
}

// Kind is the River job kind.
func (MenuApprovalEmailArgs) Kind() string { return MenuApprovalEmailKind }

// InsertOpts makes the job unique by its args: one per approval and recipient.
func (MenuApprovalEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// MenuSentBackEmailArgs names a send-back (the approval and its time) and the
// team member to email.
type MenuSentBackEmailArgs struct {
	RestaurantID    uuid.UUID `json:"restaurant_id"`
	ReviewRequestID uuid.UUID `json:"review_request_id"`
	UserID          uuid.UUID `json:"user_id"`
	DecidedAt       time.Time `json:"decided_at"`
}

// Kind is the River job kind.
func (MenuSentBackEmailArgs) Kind() string { return MenuSentBackEmailKind }

// InsertOpts makes the job unique by its args: one per decision and recipient.
func (MenuSentBackEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// OnboardingSent enqueues one email job per user in tx, the transaction that
// sent the menu.
func (q *ReviewQueue) OnboardingSent(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, users []uuid.UUID) error {
	for _, u := range users {
		if _, err := q.client.InsertTx(ctx, tx, MenuApprovalEmailArgs{RestaurantID: rid, ReviewRequestID: id, UserID: u}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", MenuApprovalEmailKind, err)
		}
	}
	return nil
}

// MenuSentBack enqueues one email job per team member in tx, the transaction
// that sent the menu back at decidedAt.
func (q *ReviewQueue) MenuSentBack(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, decidedAt time.Time, users []uuid.UUID) error {
	for _, u := range users {
		args := MenuSentBackEmailArgs{RestaurantID: rid, ReviewRequestID: id, UserID: u, DecidedAt: decidedAt}
		if _, err := q.client.InsertTx(ctx, tx, args, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", MenuSentBackEmailKind, err)
		}
	}
	return nil
}

// MenuApprovalEmailWorker runs notify.menu_approval_email. It sends only while
// the approval still waits and the user is an active Owner or Manager.
type MenuApprovalEmailWorker struct {
	river.WorkerDefaults[MenuApprovalEmailArgs]
	ReviewMailer
}

// Work sends the email of the job's approval to the job's user.
func (w *MenuApprovalEmailWorker) Work(ctx context.Context, job *river.Job[MenuApprovalEmailArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.ReviewRequestID == uuid.Nil || a.UserID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id, review_request_id or user_id is missing")))
	}
	return w.run(ctx, MenuApprovalEmailKind, a.UserID, func(ctx context.Context, tx pgx.Tx) (Message, string, string, error) {
		t, err := store.New(tx).ReviewEmailTarget(ctx, store.ReviewEmailTargetParams{
			RestaurantID: a.RestaurantID, ID: a.ReviewRequestID, UserID: a.UserID, Capability: string(authz.ContentApprove)})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return Message{}, "", "unknown_request", nil
		case err != nil:
			return Message{}, "", "", fmt.Errorf("load onboarding approval: %w", err)
		case t.State != "sent_to_owner":
			return Message{}, "", "not_sent", nil
		case t.Status != "active":
			return Message{}, "", "user_not_active", nil
		case !t.Approver:
			return Message{}, "", "not_an_approver", nil
		}
		link := httpx.Origin(httpx.GroupApp, w.Domain, w.OriginPort) + "/r/" + a.RestaurantID.String() + "/menu/approve"
		msg, err := composeIn(TemplateMenuApproval, t.UiLocale, t.Email, link, t.DisplayName)
		return msg, TemplateMenuApproval, "", err
	})
}

// MenuSentBackEmailWorker runs notify.menu_sent_back_email. It sends only to an
// active internal user who can still edit the restaurant's menu (D-08).
type MenuSentBackEmailWorker struct {
	river.WorkerDefaults[MenuSentBackEmailArgs]
	ReviewMailer
}

// Work sends the email of the job's send-back to the job's user.
func (w *MenuSentBackEmailWorker) Work(ctx context.Context, job *river.Job[MenuSentBackEmailArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.ReviewRequestID == uuid.Nil || a.UserID == uuid.Nil || a.DecidedAt.IsZero() {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id, review_request_id, user_id or decided_at is missing")))
	}
	return w.run(ctx, MenuSentBackEmailKind, a.UserID, func(ctx context.Context, tx pgx.Tx) (Message, string, string, error) {
		t, err := store.New(tx).MenuSentBackEmailTarget(ctx, store.MenuSentBackEmailTargetParams{
			RestaurantID: a.RestaurantID, ID: a.ReviewRequestID, UserID: a.UserID, DecidedAt: pgtype.Timestamptz{Time: a.DecidedAt, Valid: true},
			EditCapability: string(authz.RestaurantsDraftEdit), AccessCapability: string(authz.RestaurantsAccessAll)})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return Message{}, "", "unknown_request", nil
		case err != nil:
			return Message{}, "", "", fmt.Errorf("load onboarding approval: %w", err)
		case t.Status != "active":
			return Message{}, "", "user_not_active", nil
		case t.Kind != "internal" || !t.CanEdit:
			return Message{}, "", "not_an_editor", nil
		case t.Waiting == 0:
			return Message{}, "", "nothing_to_correct", nil
		}
		link := httpx.Origin(httpx.GroupAdmin, w.Domain, w.OriginPort) + "/restaurants/" + a.RestaurantID.String() + "/menu"
		msg, err := composeIn(TemplateMenuSentBack, t.UiLocale, t.Email, link, t.DisplayName)
		return msg, TemplateMenuSentBack, "", err
	})
}
