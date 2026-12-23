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
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/notify/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// AuthEmailKind is the job kind of the email of an auth token.
const AuthEmailKind = "notify.auth_email"

// AuthEmailArgs names the auth_tokens row whose email the job sends. It holds
// the ID only; the job mints the token itself (doc 03 §9).
type AuthEmailArgs struct {
	TokenID uuid.UUID `json:"token_id"`
}

// Kind is the River job kind.
func (AuthEmailArgs) Kind() string { return AuthEmailKind }

// InsertOpts makes the job unique by its token.
func (AuthEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// Queue enqueues auth emails in the API's transactions (app_tenant).
type Queue struct {
	client *river.Client[pgx.Tx]
}

// NewQueue returns a queue on pool, the API's app_tenant pool.
func NewQueue(pool *pgxpool.Pool) (*Queue, error) {
	c, err := jobs.NewInsertClient(pool)
	if err != nil {
		return nil, err
	}
	return &Queue{client: c}, nil
}

// Enqueue adds the email job of a token in tx, the transaction that wrote the
// token. The job carries no restaurant: the river_job policy auth_email lets
// app_tenant insert and read it only for the token named in app.auth_token_id,
// which Enqueue sets for the rest of tx.
func (q *Queue) Enqueue(ctx context.Context, tx pgx.Tx, tokenID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.auth_token_id', $1, true)`, tokenID.String()); err != nil {
		return fmt.Errorf("set app.auth_token_id: %w", err)
	}
	if _, err := q.client.InsertTx(ctx, tx, AuthEmailArgs{TokenID: tokenID}, nil); err != nil {
		return fmt.Errorf("enqueue %s: %w", AuthEmailKind, err)
	}
	return nil
}

// AuthEmailWorker runs notify.auth_email on the worker's app_platform pool.
// It mints the token, stores its hash and commits, then sends the link; a
// retry mints a new token, so an earlier link stops working. The raw token is
// never stored or logged. A token already sent, used or expired, or of a
// user who cannot use it, is skipped.
type AuthEmailWorker struct {
	river.WorkerDefaults[AuthEmailArgs]
	Pool       *pgxpool.Pool // app_platform
	Sender     Sender
	Domain     string // MENULY_DOMAIN
	OriginPort string // MENULY_ORIGIN_PORT (local only)
	Logger     *slog.Logger
	Now        func() time.Time // nil: time.Now
}

func (w *AuthEmailWorker) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// errSkip ends a run that has nothing to send.
var errSkip = errors.New("notify: nothing to send")

// outgoing is what the transaction that mints the token hands to the send.
type outgoing struct {
	userID   uuid.UUID
	template string
	hash     []byte
	msg      Message
}

// Work mints, sends and records the email of the job's token.
func (w *AuthEmailWorker) Work(ctx context.Context, job *river.Job[AuthEmailArgs]) error {
	id := job.Args.TokenID
	if id == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("token_id is missing")))
	}
	// auth_id is the auth_tokens row: a key with "token" in it is redacted.
	log := w.Logger.With(slog.String("kind", AuthEmailKind), slog.String("auth_id", id.String()))
	now := w.now()

	var m outgoing
	skipReason := ""
	err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		var err error
		m, skipReason, err = w.mint(ctx, tx, id, now)
		return err
	})
	if errors.Is(err, errSkip) {
		log.InfoContext(ctx, "auth email skipped", slog.String("reason", skipReason))
		return nil
	}
	if err != nil {
		return jobs.Coded("mint_failed", err)
	}

	providerID, err := w.Sender.Send(ctx, m.msg)
	if err != nil {
		return jobs.Coded("send_failed", err)
	}

	err = db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		n, err := store.New(tx).MarkTokenSent(ctx, store.MarkTokenSentParams{Now: ts(w.now()), ID: id, TokenHash: m.hash})
		if err != nil {
			return fmt.Errorf("mark sent: %w", err)
		}
		if n == 0 {
			return nil // used or minted again meanwhile
		}
		_, err = audit.Record(ctx, tx, audit.Event{Name: "email.sent", TargetType: "user", TargetID: m.userID,
			Payload: map[string]any{"template": m.template, "provider_message_id": providerID}})
		return err
	})
	if err != nil {
		return jobs.Coded("record_failed", err)
	}
	log.InfoContext(ctx, "auth email sent", slog.String("template", m.template), slog.String("user_id", m.userID.String()))
	return nil
}

// mint locks the token, checks that it can still be used, stores the hash of
// a new token and builds the message with its link.
func (w *AuthEmailWorker) mint(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) (outgoing, string, error) {
	q := store.New(tx)
	t, err := q.AuthEmailToken(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return outgoing{}, "unknown_token", errSkip
	}
	if err != nil {
		return outgoing{}, "", fmt.Errorf("load token: %w", err)
	}
	var template, path string
	switch {
	case t.SentAt.Valid:
		return outgoing{}, "sent", errSkip
	case t.UsedAt.Valid:
		return outgoing{}, "used", errSkip
	case !t.ExpiresAt.Time.After(now):
		return outgoing{}, "expired", errSkip
	case t.Purpose == "password_reset" && t.Status == "active":
		template, path = TemplatePasswordReset, "/reset"
	case t.Purpose == "invitation" && t.Status != "disabled":
		template, path = TemplateInvitation, "/invite"
	default:
		return outgoing{}, "not_sendable", errSkip
	}
	raw, hash := identity.NewToken()
	n, err := q.SetTokenHash(ctx, store.SetTokenHashParams{TokenHash: hash, ID: id})
	if err != nil {
		return outgoing{}, "", fmt.Errorf("store token hash: %w", err)
	}
	if n != 1 {
		return outgoing{}, "", errors.New("store token hash: no row")
	}
	group := httpx.GroupApp
	if t.Kind == "internal" {
		group = httpx.GroupAdmin
	}
	// The token is in the fragment, which the browser does not send.
	link := httpx.Origin(group, w.Domain, w.OriginPort) + path + "#token=" + raw
	if template == TemplateInvitation {
		// The person has no session yet: the page opens in the email's language.
		link += "&lang=" + emailLocale(t.UiLocale)
	}
	msg, err := Compose(template, t.UiLocale, t.Email, link)
	if err != nil {
		return outgoing{}, "", err
	}
	return outgoing{userID: t.UserID, template: template, hash: hash, msg: msg}, "", nil
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
