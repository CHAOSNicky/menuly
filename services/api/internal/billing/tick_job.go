package billing

// billing.trial_dates: the clock of the trial and the subscription (doc 03 §9),
// and the notices to the Owner, each written with the job that emails it. It
// runs on the worker's role, which passes by row-level security: the scan returns
// IDs only, and everything else names one restaurant.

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
	"github.com/chaosnicky/menuly/services/api/internal/billing/store"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

const (
	// TickKind is the River job kind of the clock.
	TickKind = "billing.trial_dates"
	// OwnerNoticeKind is the job kind of the email of a notice (notify).
	OwnerNoticeKind = "notify.owner_notice"
)

const (
	tickEvery = 5 * time.Minute
	// reminderHour is the hour of India from which reminders are written.
	reminderHour = 10
	// reminderAhead is how far before a pause a restaurant is looked at for a
	// reminder. It is more than the first reminder needs: a stored pause may
	// still move to the next 05:00.
	reminderAhead = 9 * 24 * time.Hour
)

// TickArgs holds nothing: the job reads the database.
type TickArgs struct{}

// Kind is the River job kind.
func (TickArgs) Kind() string { return TickKind }

// InsertOpts gives a tick one attempt: the next one does what it did not.
func (TickArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// OwnerNoticeArgs names a notice of a restaurant's Owner.
type OwnerNoticeArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	NoticeID     uuid.UUID `json:"notice_id"`
}

// Kind is the River job kind.
func (OwnerNoticeArgs) Kind() string { return OwnerNoticeKind }

// PeriodicJobs returns the schedule of the clock, for jobs.Run. A run missed
// while the worker was down is not replayed: the next one does what is due.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(tickEvery),
		func() (river.JobArgs, *river.InsertOpts) { return TickArgs{}, nil }, nil)}
}

// TickWorker runs the clock.
type TickWorker struct {
	river.WorkerDefaults[TickArgs]
	Pool   *pgxpool.Pool // app_platform
	Logger *slog.Logger
	Now    func() time.Time
}

// Timeout is longer than River's one minute: many restaurants may be due.
func (w *TickWorker) Timeout(*river.Job[TickArgs]) time.Duration { return tickEvery }

// failedCode is what a failure of the tick is logged as; the error's text may
// hold what a log must not.
const failedCode = "tick_failed"

// Work runs one tick.
func (w *TickWorker) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	err := tick(audit.WithSource(ctx, "worker"), w.Pool, w.Now(), func(rid uuid.UUID) {
		w.Logger.ErrorContext(ctx, "restaurant not settled", slog.String("kind", TickKind),
			slog.String("restaurant_id", rid.String()), slog.String("error_code", failedCode))
	})
	if err != nil {
		return jobs.Coded(failedCode, err)
	}
	return nil
}

// Tick settles every restaurant whose next time has come and, from 10:00 in
// India, writes the reminders that are due. Each restaurant has a transaction of
// its own, so one that fails does not stop the others. It is safe to run again,
// and twice at once.
func Tick(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	return tick(ctx, pool, now, func(uuid.UUID) {})
}

// tick is Tick, which also names each restaurant that failed.
func tick(ctx context.Context, pool *pgxpool.Pool, now time.Time, onFailure func(uuid.UUID)) error {
	remind := now.In(india).Hour() >= reminderHour
	today := dayIn(now)
	due, err := store.New(pool).RestaurantsDue(ctx, store.RestaurantsDueParams{Now: stamp(now),
		Today: date(today), GraceOver: date(today.AddDate(0, 0, -graceDays)),
		Reminders: remind, PauseBefore: stamp(now.Add(reminderAhead))})
	if err != nil {
		return fmt.Errorf("find the restaurants that are due: %w", err)
	}
	var failed []error
	for _, rid := range due {
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			// Settle holds the restaurant row, so a reminder is written from the
			// facts as they are, and only once.
			if _, _, err := Settle(ctx, tx, rid, now); err != nil {
				return err
			}
			if !remind {
				return nil
			}
			return writeReminders(ctx, tx, rid, now)
		})
		if err != nil {
			onFailure(rid)
			failed = append(failed, fmt.Errorf("tick of %s: %w", rid, err))
		}
	}
	return errors.Join(failed...)
}

// writeReminders writes the reminder of rid that is due, and as skipped the ones
// it replaces that were never written.
func writeReminders(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) error {
	r, err := load(ctx, tx, rid)
	if err != nil {
		return err
	}
	current, replaced := reminders(r.facts, now)
	for _, old := range replaced {
		if err := writeNotice(ctx, tx, rid, old, &now); err != nil {
			return err
		}
	}
	if current == nil {
		return nil
	}
	id, err := store.New(tx).ReviveNotice(ctx, store.ReviveNoticeParams{RestaurantID: rid, Kind: current.kind,
		EventOn: date(current.on)})
	switch {
	case err == nil:
		return queueEmail(ctx, tx, rid, id)
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("write the notice %s again: %w", current.kind, err)
	}
	return writeNotice(ctx, tx, rid, *current, nil)
}

// tell writes a notice of today, which is sent whatever was told before.
func tell(ctx context.Context, tx pgx.Tx, rid uuid.UUID, kind string, now time.Time) error {
	today := dayIn(now)
	return writeNotice(ctx, tx, rid, reminder{kind: kind, due: today, on: today, date: today}, nil)
}

// writeNotice writes n of rid, unless it is there already, and unless it is
// skipped also the job that emails it, in the same transaction. It runs as the
// worker or, for the team, as the API.
func writeNotice(ctx context.Context, tx pgx.Tx, rid uuid.UUID, n reminder, skippedAt *time.Time) error {
	id := ids.New()
	written, err := store.New(tx).InsertNotice(ctx, store.InsertNoticeParams{ID: id, RestaurantID: rid, Kind: n.kind,
		DueOn: date(n.due), EventOn: date(n.on), SkippedAt: stampOf(skippedAt)})
	if err != nil {
		return fmt.Errorf("write the notice %s: %w", n.kind, err)
	}
	if written == 0 || skippedAt != nil {
		return nil
	}
	return queueEmail(ctx, tx, rid, id)
}

// queueEmail adds the job that emails the notice id in the transaction that
// writes it.
func queueEmail(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID) error {
	// A client without a pool only inserts in the transaction it is given.
	queue, err := jobs.NewInsertClient(nil)
	if err != nil {
		return err
	}
	if _, err := queue.InsertTx(ctx, tx, OwnerNoticeArgs{RestaurantID: rid, NoticeID: id}, nil); err != nil {
		return fmt.Errorf("enqueue %s: %w", OwnerNoticeKind, err)
	}
	return nil
}

// StillWanted says whether the notice of kind about the day on is still to be
// sent at now, and what its email says: a payment, a moved trial end, a later
// reminder or an ended pause may have overtaken it.
func StillWanted(ctx context.Context, tx pgx.Tx, rid uuid.UUID, kind string, on, now time.Time) (NoticeEmail, bool, error) {
	r, err := load(ctx, tx, rid)
	if err != nil {
		return NoticeEmail{}, false, err
	}
	switch kind {
	case noticeMenulyPaused:
		// Its text says the menu can still be corrected, which ends with the
		// trial or subscription.
		return NoticeEmail{Date: on}, r.facts.MenulyPausedAt != nil && r.facts.ChurnedAt == nil &&
			Work(r.facts, now).PausedAt == nil, nil
	case noticeMenulyResumed:
		return NoticeEmail{Date: on}, Work(r.facts, now).Status == statusActive, nil
	}
	current, _ := reminders(r.facts, now)
	if current == nil || current.kind != kind || !current.on.Equal(on) {
		return NoticeEmail{}, false, nil
	}
	return current.email(r.facts), true, nil
}

// TrialDaysBefore is how many days before the pause a notice of kind reminds of
// a trial's end; ok is false for every other kind.
func TrialDaysBefore(kind string) (days int, ok bool) {
	for _, r := range trialReminders {
		if r.kind == kind {
			return r.days, true
		}
	}
	return 0, false
}

func date(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }
