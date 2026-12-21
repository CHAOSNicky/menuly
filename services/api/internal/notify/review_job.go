package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/notify/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// Job kinds of the review emails (doc 03 §9).
const (
	ReviewEmailKind           = "notify.review_email"
	ChangesRequestedEmailKind = "notify.changes_requested_email"
	// TranslationChangesEmailKind is the email to a translator after a decision
	// requested changes.
	TranslationChangesEmailKind = "notify.translation_changes_email"
)

// ReviewEmailArgs names the sent review request and the user to email. The
// restaurant is in the args because the river_job policy tenant_isolation
// admits a tenant transaction only the jobs of its restaurant.
type ReviewEmailArgs struct {
	RestaurantID    uuid.UUID `json:"restaurant_id"`
	ReviewRequestID uuid.UUID `json:"review_request_id"`
	UserID          uuid.UUID `json:"user_id"`
}

// Kind is the River job kind.
func (ReviewEmailArgs) Kind() string { return ReviewEmailKind }

// InsertOpts makes the job unique by its args: one per request and recipient.
func (ReviewEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// ChangesRequestedEmailArgs names the revision sent back and the editor to
// email.
type ChangesRequestedEmailArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	RevisionID   uuid.UUID `json:"revision_id"`
	UserID       uuid.UUID `json:"user_id"`
}

// Kind is the River job kind.
func (ChangesRequestedEmailArgs) Kind() string { return ChangesRequestedEmailKind }

// InsertOpts makes the job unique by its args: one per revision and editor.
func (ChangesRequestedEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// TranslationChangesEmailArgs names a decision on a request of translations
// (its request and time) and the translator to email.
type TranslationChangesEmailArgs struct {
	RestaurantID    uuid.UUID `json:"restaurant_id"`
	ReviewRequestID uuid.UUID `json:"review_request_id"`
	UserID          uuid.UUID `json:"user_id"`
	DecidedAt       time.Time `json:"decided_at"`
}

// Kind is the River job kind.
func (TranslationChangesEmailArgs) Kind() string { return TranslationChangesEmailKind }

// InsertOpts makes the job unique by its args: one per decision and translator.
func (TranslationChangesEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// ReviewQueue enqueues the review emails in the API's transactions
// (app_tenant). It implements content.Notifier.
type ReviewQueue struct {
	client *river.Client[pgx.Tx]
}

// NewReviewQueue returns a queue on pool, the API's app_tenant pool.
func NewReviewQueue(pool *pgxpool.Pool) (*ReviewQueue, error) {
	c, err := jobs.NewInsertClient(pool)
	if err != nil {
		return nil, err
	}
	return &ReviewQueue{client: c}, nil
}

// ReviewSent enqueues one email job per user in tx, the transaction that sent
// the request, so a rolled-back send emails nobody.
func (q *ReviewQueue) ReviewSent(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, users []uuid.UUID) error {
	for _, u := range users {
		if _, err := q.client.InsertTx(ctx, tx, ReviewEmailArgs{RestaurantID: rid, ReviewRequestID: id, UserID: u}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", ReviewEmailKind, err)
		}
	}
	return nil
}

// ChangesRequested enqueues one email job per editor in tx, the transaction
// that requested the changes.
func (q *ReviewQueue) ChangesRequested(ctx context.Context, tx pgx.Tx, rid, rev uuid.UUID, users []uuid.UUID) error {
	for _, u := range users {
		if _, err := q.client.InsertTx(ctx, tx, ChangesRequestedEmailArgs{RestaurantID: rid, RevisionID: rev, UserID: u}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", ChangesRequestedEmailKind, err)
		}
	}
	return nil
}

// TranslationChanges enqueues one email job per translator in tx, the
// transaction that requested the changes at decidedAt.
func (q *ReviewQueue) TranslationChanges(ctx context.Context, tx pgx.Tx, rid, request uuid.UUID, decidedAt time.Time, users []uuid.UUID) error {
	for _, u := range users {
		args := TranslationChangesEmailArgs{RestaurantID: rid, ReviewRequestID: request, UserID: u, DecidedAt: decidedAt}
		if _, err := q.client.InsertTx(ctx, tx, args, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", TranslationChangesEmailKind, err)
		}
	}
	return nil
}

// ReviewMailer is what the review email workers share: the platform pool, the
// sender and the origins of the links.
type ReviewMailer struct {
	Pool       *pgxpool.Pool // app_platform
	Sender     Sender
	Domain     string // MENULY_DOMAIN
	OriginPort string // MENULY_ORIGIN_PORT (local only)
	Logger     *slog.Logger
}

// prepare checks, in one transaction, that the email is still wanted and builds
// it; it returns skip (a reason, nil error) when there is nothing to send.
type prepare func(ctx context.Context, tx pgx.Tx) (msg Message, template, skip string, err error)

// run prepares, sends and records one email to user.
func (m *ReviewMailer) run(ctx context.Context, kind string, user uuid.UUID, p prepare) error {
	log := m.Logger.With(slog.String("kind", kind), slog.String("user_id", user.String()))
	var (
		msg      Message
		template string
		skip     string
	)
	if err := db.InTx(ctx, m.Pool, func(tx pgx.Tx) error {
		var err error
		msg, template, skip, err = p(ctx, tx)
		return err
	}); err != nil {
		return jobs.Coded("prepare_failed", err)
	}
	if skip != "" {
		log.InfoContext(ctx, "review email skipped", slog.String("reason", skip))
		return nil
	}
	providerID, err := m.Sender.Send(ctx, msg)
	if err != nil {
		return jobs.Coded("send_failed", err)
	}
	// A retry after a failed record may send twice, as the auth emails do.
	if err := db.InTx(ctx, m.Pool, func(tx pgx.Tx) error {
		_, err := audit.Record(ctx, tx, audit.Event{Name: "email.sent", TargetType: "user", TargetID: user,
			Payload: map[string]any{"template": template, "provider_message_id": providerID}})
		return err
	}); err != nil {
		return jobs.Coded("record_failed", err)
	}
	log.InfoContext(ctx, "review email sent", slog.String("template", template))
	return nil
}

// ReviewEmailWorker runs notify.review_email. It sends the link of the review
// request only while the request is still sent_to_owner and the user is still
// an active Owner or Manager of the restaurant; otherwise it skips.
type ReviewEmailWorker struct {
	river.WorkerDefaults[ReviewEmailArgs]
	ReviewMailer
}

// Work sends the email of the job's request to the job's user.
func (w *ReviewEmailWorker) Work(ctx context.Context, job *river.Job[ReviewEmailArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.ReviewRequestID == uuid.Nil || a.UserID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id, review_request_id or user_id is missing")))
	}
	return w.run(ctx, ReviewEmailKind, a.UserID, func(ctx context.Context, tx pgx.Tx) (Message, string, string, error) {
		t, err := store.New(tx).ReviewEmailTarget(ctx, store.ReviewEmailTargetParams{
			RestaurantID: a.RestaurantID, ID: a.ReviewRequestID, UserID: a.UserID, Capability: string(authz.ContentApprove)})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return Message{}, "", "unknown_request", nil
		case err != nil:
			return Message{}, "", "", fmt.Errorf("load review request: %w", err)
		case t.State != "sent_to_owner":
			return Message{}, "", "not_sent", nil
		case t.Status != "active":
			return Message{}, "", "user_not_active", nil
		case !t.Approver:
			return Message{}, "", "not_an_approver", nil
		}
		link := httpx.Origin(httpx.GroupApp, w.Domain, w.OriginPort) + "/r/" + a.RestaurantID.String() + "/reviews/" + a.ReviewRequestID.String()
		msg, err := composeReview(TemplateReviewRequested, t.Email, link, t.DisplayName, t.Locale.String, int(t.PendingCount))
		return msg, TemplateReviewRequested, "", err
	})
}

// ChangesRequestedEmailWorker runs notify.changes_requested_email. It sends
// the link of the item only while the revision is still changes_requested and
// the user is active and can still open the item: a restaurant user whose role
// in the restaurant holds content.draft.edit, an internal user holding
// restaurants.draft.edit and restaurants.access_all who sees the restaurant
// under the access mode (D-08).
type ChangesRequestedEmailWorker struct {
	river.WorkerDefaults[ChangesRequestedEmailArgs]
	ReviewMailer
}

// Work sends the email of the job's revision to the job's user.
func (w *ChangesRequestedEmailWorker) Work(ctx context.Context, job *river.Job[ChangesRequestedEmailArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.RevisionID == uuid.Nil || a.UserID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id, revision_id or user_id is missing")))
	}
	return w.run(ctx, ChangesRequestedEmailKind, a.UserID, func(ctx context.Context, tx pgx.Tx) (Message, string, string, error) {
		t, err := store.New(tx).ChangesRequestedEmailTarget(ctx, store.ChangesRequestedEmailTargetParams{
			RestaurantID: a.RestaurantID, ID: a.RevisionID, UserID: a.UserID, RestaurantCapability: string(authz.ContentDraftEdit),
			InternalCapability: string(authz.RestaurantsDraftEdit), AccessCapability: string(authz.RestaurantsAccessAll)})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return Message{}, "", "unknown_revision", nil
		case err != nil:
			return Message{}, "", "", fmt.Errorf("load revision: %w", err)
		case t.State != "changes_requested":
			return Message{}, "", "not_changes_requested", nil
		case t.Status != "active":
			return Message{}, "", "user_not_active", nil
		case t.Kind == "restaurant" && !t.Member:
			return Message{}, "", "not_a_member", nil
		case t.Kind == "internal" && !t.CanEdit:
			return Message{}, "", "not_an_editor", nil
		}
		rid, iid := a.RestaurantID.String(), t.ItemID.String()
		var link string
		if t.Kind == "internal" {
			link = httpx.Origin(httpx.GroupAdmin, w.Domain, w.OriginPort) + "/restaurants/" + rid + "/menu/items/" + iid
		} else {
			link = httpx.Origin(httpx.GroupApp, w.Domain, w.OriginPort) + "/r/" + rid + "/menu/items/" + iid
		}
		msg, err := ComposeReview(TemplateChangesRequested, t.Email, link, t.DisplayName, 1)
		return msg, TemplateChangesRequested, "", err
	})
}

// TranslationChangesEmailWorker runs notify.translation_changes_email. It sends
// the link of the language's translation sheet only to an active internal user
// who holds translation.review and restaurants.access_all and sees the
// restaurant under the access mode (D-08), and only while one of the user's
// translations of that decision is still changes_requested.
type TranslationChangesEmailWorker struct {
	river.WorkerDefaults[TranslationChangesEmailArgs]
	ReviewMailer
}

// Work sends the email of the job's decision to the job's user.
func (w *TranslationChangesEmailWorker) Work(ctx context.Context, job *river.Job[TranslationChangesEmailArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.ReviewRequestID == uuid.Nil || a.UserID == uuid.Nil || a.DecidedAt.IsZero() {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id, review_request_id, user_id or decided_at is missing")))
	}
	return w.run(ctx, TranslationChangesEmailKind, a.UserID, func(ctx context.Context, tx pgx.Tx) (Message, string, string, error) {
		t, err := store.New(tx).TranslationChangesEmailTarget(ctx, store.TranslationChangesEmailTargetParams{
			RestaurantID: a.RestaurantID, ID: a.ReviewRequestID, UserID: a.UserID, DecidedAt: pgtype.Timestamptz{Time: a.DecidedAt, Valid: true},
			ReviewCapability: string(authz.TranslationReview), AccessCapability: string(authz.RestaurantsAccessAll)})
		switch {
		case errors.Is(err, pgx.ErrNoRows) || err == nil && !t.Locale.Valid:
			return Message{}, "", "unknown_request", nil
		case err != nil:
			return Message{}, "", "", fmt.Errorf("load translation review: %w", err)
		case t.Status != "active":
			return Message{}, "", "user_not_active", nil
		case t.Kind != "internal" || !t.Reviewer:
			return Message{}, "", "not_a_reviewer", nil
		case t.Waiting == 0:
			return Message{}, "", "nothing_to_correct", nil
		}
		link := httpx.Origin(httpx.GroupAdmin, w.Domain, w.OriginPort) + "/restaurants/" + a.RestaurantID.String() + "/translations/" + t.Locale.String
		msg, err := composeReview(TemplateTranslationChangesRequested, t.Email, link, t.DisplayName, t.Locale.String, int(t.Waiting))
		return msg, TemplateTranslationChangesRequested, "", err
	})
}
