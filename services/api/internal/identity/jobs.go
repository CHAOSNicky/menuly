package identity

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// The periodic identity jobs (doc 03 §9, doc 05 §6). Both run on the worker's
// app_platform pool, take no arguments (they derive their work from the
// database) and are idempotent: a second run, or a concurrent one, finds
// nothing left to do.
const (
	ExpireInvitationsKind = "identity.expire_invitations"
	PurgeExpiredKind      = "identity.purge_expired"
)

// jobBatch bounds the rows one transaction or statement of a job handles, so
// a backlog never holds a long lock.
const jobBatch = 500

// ist is the zone of the job schedules. India has no daylight saving, so a
// fixed offset equals Asia/Kolkata and needs no zone database on the instance.
var ist = time.FixedZone("IST", 5*3600+30*60)

// DailySchedule is a river.PeriodicSchedule that fires once a day at a
// wall-clock time in IST.
type DailySchedule struct{ Hour, Minute int }

// Next returns the first run strictly after t.
func (d DailySchedule) Next(t time.Time) time.Time {
	t = t.In(ist)
	next := time.Date(t.Year(), t.Month(), t.Day(), d.Hour, d.Minute, 0, 0, ist)
	if !next.After(t) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

var (
	// ExpireInvitationsSchedule is daily at 02:30 IST.
	ExpireInvitationsSchedule = DailySchedule{Hour: 2, Minute: 30}
	// PurgeExpiredSchedule is daily at 03:00 IST.
	PurgeExpiredSchedule = DailySchedule{Hour: 3, Minute: 0}
)

// ExpireInvitationsArgs holds nothing: the job reads the database.
type ExpireInvitationsArgs struct{}

// PurgeExpiredArgs holds nothing: the job reads the database.
type PurgeExpiredArgs struct{}

// Kind is the River job kind.
func (ExpireInvitationsArgs) Kind() string { return ExpireInvitationsKind }

// Kind is the River job kind.
func (PurgeExpiredArgs) Kind() string { return PurgeExpiredKind }

// PeriodicJobs returns the schedule of the identity jobs, for jobs.Run. A run
// missed while the worker was down is not replayed: the next one handles
// everything that is due.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(ExpireInvitationsSchedule,
			func() (river.JobArgs, *river.InsertOpts) { return ExpireInvitationsArgs{}, nil }, nil),
		river.NewPeriodicJob(PurgeExpiredSchedule,
			func() (river.JobArgs, *river.InsertOpts) { return PurgeExpiredArgs{}, nil }, nil),
	}
}

// RegisterJobs adds the workers of the identity jobs. pool is app_platform.
func RegisterJobs(w *river.Workers, pool *pgxpool.Pool, logger *slog.Logger) {
	river.AddWorker(w, &ExpireInvitationsWorker{Pool: pool, Logger: logger})
	river.AddWorker(w, &PurgeExpiredWorker{Pool: pool, Logger: logger})
}

// ExpireInvitationsWorker runs identity.expire_invitations.
type ExpireInvitationsWorker struct {
	river.WorkerDefaults[ExpireInvitationsArgs]
	Pool   *pgxpool.Pool // app_platform
	Logger *slog.Logger  // nil: no summary line
	Now    func() time.Time
}

// Work records the expired invitations.
func (w *ExpireInvitationsWorker) Work(ctx context.Context, _ *river.Job[ExpireInvitationsArgs]) error {
	n, err := ExpireInvitations(audit.WithSource(ctx, "worker"), w.Pool, now(w.Now))
	if err != nil {
		return err
	}
	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "invitations expired", slog.String("kind", ExpireInvitationsKind), slog.Int("count", n))
	}
	return nil
}

// PurgeExpiredWorker runs identity.purge_expired.
type PurgeExpiredWorker struct {
	river.WorkerDefaults[PurgeExpiredArgs]
	Pool   *pgxpool.Pool // app_platform
	Logger *slog.Logger  // nil: no summary line
	Now    func() time.Time
}

// Work deletes the rows past their retention.
func (w *PurgeExpiredWorker) Work(ctx context.Context, _ *river.Job[PurgeExpiredArgs]) error {
	c, err := PurgeExpired(ctx, w.Pool, now(w.Now))
	if err != nil {
		return err
	}
	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "expired rows purged", slog.String("kind", PurgeExpiredKind),
			slog.Int64("sessions", c.Sessions), slog.Int64("tokens", c.Tokens), slog.Int64("auth_failures", c.AuthFailures))
	}
	return nil
}

func now(f func() time.Time) time.Time {
	if f != nil {
		return f()
	}
	return time.Now()
}

// ExpireInvitations marks every unused invitation token past its expiry and
// records user.invitation_expired for it, as the system, in the transaction
// that marks it: a token is marked and recorded together or not at all. Rows
// are claimed with FOR UPDATE SKIP LOCKED, so two runs at once never take the
// same token. It returns the number of tokens it marked.
//
// The invited memberships keep their status: an invitation's expiry does not
// change them (doc 05 §3.2 knows no such transition), and a new invitation
// for the same person reuses the membership.
func ExpireInvitations(ctx context.Context, pool db.Beginner, now time.Time) (int, error) {
	total := 0
	for {
		n := 0
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			var err error
			n, err = expireBatch(ctx, tx, now)
			return err
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < jobBatch {
			return total, nil
		}
	}
}

// expiredToken is a token the marking statement claimed, with the restaurants
// of its memberships (none for an internal user's invitation).
type expiredToken struct {
	id          uuid.UUID
	restaurants []uuid.UUID
}

// expireBatch marks one batch and records the events from the marking
// statement's own result: the restaurants of each token come from the join on
// its membership IDs, so there is no query per token.
func expireBatch(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
WITH due AS (
  SELECT id FROM auth_tokens
  WHERE purpose = 'invitation' AND used_at IS NULL AND expired_at IS NULL AND expires_at <= $1
  ORDER BY expires_at, id
  LIMIT $2
  FOR UPDATE SKIP LOCKED),
marked AS (
  UPDATE auth_tokens t SET expired_at = $1
  FROM due WHERE t.id = due.id
  RETURNING t.id, t.membership_ids)
SELECT DISTINCT m.id, rm.restaurant_id
FROM marked m
LEFT JOIN LATERAL unnest(m.membership_ids) AS mid(id) ON true
LEFT JOIN restaurant_memberships rm ON rm.id = mid.id
ORDER BY m.id, rm.restaurant_id`, now, jobBatch)
	if err != nil {
		return 0, fmt.Errorf("mark expired invitations: %w", err)
	}
	type pair struct {
		token      uuid.UUID
		restaurant uuid.NullUUID
	}
	pairs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pair, error) {
		var p pair
		return p, r.Scan(&p.token, &p.restaurant)
	})
	if err != nil {
		return 0, fmt.Errorf("mark expired invitations: %w", err)
	}
	var tokens []expiredToken
	for _, p := range pairs {
		if len(tokens) == 0 || tokens[len(tokens)-1].id != p.token {
			tokens = append(tokens, expiredToken{id: p.token})
		}
		if p.restaurant.Valid {
			t := &tokens[len(tokens)-1]
			t.restaurants = append(t.restaurants, p.restaurant.UUID)
		}
	}
	for _, t := range tokens {
		if err := recordInvitationExpired(ctx, tx, t); err != nil {
			return 0, err
		}
	}
	return len(tokens), nil
}

// recordInvitationExpired writes the event of one token: one restaurant event
// for each restaurant of its memberships, a platform event when it has none
// (an internal user's invitation).
func recordInvitationExpired(ctx context.Context, tx pgx.Tx, t expiredToken) error {
	restaurants := t.restaurants
	if len(restaurants) == 0 {
		restaurants = []uuid.UUID{uuid.Nil}
	}
	for _, rid := range restaurants {
		_, err := audit.Record(ctx, tx, audit.Event{
			Name:         "user.invitation_expired",
			RestaurantID: rid,
			TargetType:   "invitation",
			TargetID:     t.id,
			Payload:      map[string]string{"invitation_id": t.id.String()},
		})
		if err != nil {
			return fmt.Errorf("record user.invitation_expired: %w", err)
		}
	}
	return nil
}

// PurgeCounts is what one purge deleted.
type PurgeCounts struct{ Sessions, Tokens, AuthFailures int64 }

// PurgeExpired deletes the sessions, auth tokens and auth_failures rows that
// are PurgeRetention past their expiry (doc 05 §6). A session expires when
// the earliest of its idle expiry, absolute expiry and revocation passes; a
// throttle row when its window (ThrottleWindow) ends. An unused invitation
// token is kept until ExpireInvitations has recorded its expiry. It deletes in batches
// and reports what it deleted; a second run finds nothing.
func PurgeExpired(ctx context.Context, pool *pgxpool.Pool, now time.Time) (PurgeCounts, error) {
	cutoff := now.Add(-PurgeRetention)
	var c PurgeCounts
	for _, p := range []struct {
		what string
		sql  string
		arg  time.Time
		into *int64
	}{
		{"sessions", `
DELETE FROM sessions WHERE id IN (
  SELECT id FROM sessions
  WHERE LEAST(idle_expires_at, absolute_expires_at, coalesce(revoked_at, 'infinity')) < $1
  LIMIT $2)`, cutoff, &c.Sessions},
		{"auth tokens", `
DELETE FROM auth_tokens WHERE id IN (
  SELECT id FROM auth_tokens WHERE expires_at < $1
    -- An unused invitation keeps its token until the expiry job has recorded it.
    AND (purpose <> 'invitation' OR used_at IS NOT NULL OR expired_at IS NOT NULL)
  LIMIT $2)`, cutoff, &c.Tokens},
		{"auth failures", `
DELETE FROM auth_failures WHERE (key, window_start) IN (
  SELECT key, window_start FROM auth_failures WHERE window_start < $1 LIMIT $2)`, cutoff.Add(-ThrottleWindow), &c.AuthFailures},
	} {
		for {
			tag, err := pool.Exec(ctx, p.sql, p.arg, jobBatch)
			if err != nil {
				return c, fmt.Errorf("purge %s: %w", p.what, err)
			}
			*p.into += tag.RowsAffected()
			if tag.RowsAffected() < jobBatch {
				break
			}
		}
	}
	return c, nil
}
