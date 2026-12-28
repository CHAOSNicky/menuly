package ordering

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
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// The periodic ordering jobs. Both run on the worker's app_platform pool, take
// no arguments and are idempotent. Every time limit is checked at each request
// as well; the jobs only tidy up what nobody asks about.
const (
	ExpireWaitingKind = "ordering.expire_waiting"
	CleanupKind       = "ordering.cleanup"
)

// keptAfterVisit is how long a visit's phones and calls are kept.
const keptAfterVisit = 30 * 24 * time.Hour

// CleanupSchedule is daily at 03:30 IST.
var CleanupSchedule = identity.DailySchedule{Hour: 3, Minute: 30}

// ExpireWaitingArgs holds nothing: the job reads the database.
type ExpireWaitingArgs struct{}

// CleanupArgs holds nothing: the job reads the database.
type CleanupArgs struct{}

// Kind is the River job kind.
func (ExpireWaitingArgs) Kind() string { return ExpireWaitingKind }

// Kind is the River job kind.
func (CleanupArgs) Kind() string { return CleanupKind }

// PeriodicJobs returns the schedule of the ordering jobs, for jobs.Run.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Minute),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireWaitingArgs{}, nil }, nil),
		river.NewPeriodicJob(CleanupSchedule,
			func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil }, nil),
	}
}

// RegisterJobs adds the workers of the ordering jobs. pool is app_platform.
func RegisterJobs(w *river.Workers, pool *pgxpool.Pool, logger *slog.Logger) {
	river.AddWorker(w, &ExpireWaitingWorker{Pool: pool, Logger: logger})
	river.AddWorker(w, &CleanupWorker{Pool: pool, Logger: logger})
}

// ExpireWaitingWorker runs ordering.expire_waiting.
type ExpireWaitingWorker struct {
	river.WorkerDefaults[ExpireWaitingArgs]
	Pool   *pgxpool.Pool // app_platform
	Logger *slog.Logger  // nil: no summary line
}

// Work drops the orders of phones that waited too long.
func (w *ExpireWaitingWorker) Work(ctx context.Context, _ *river.Job[ExpireWaitingArgs]) error {
	n, err := ExpireWaiting(audit.WithSource(ctx, "worker"), w.Pool, time.Now())
	if err != nil {
		return err
	}
	if w.Logger != nil && n > 0 {
		w.Logger.InfoContext(ctx, "waiting phones expired", slog.String("kind", ExpireWaitingKind), slog.Int("count", n))
	}
	return nil
}

// ExpireWaiting drops every phone that waited 15 minutes, with its order. It
// moves no phone to a PIN: that needs the API's key, and the next request at
// the table does it. It returns the number of phones it dropped.
func ExpireWaiting(ctx context.Context, pool db.Beginner, now time.Time) (int, error) {
	due := tsOf(now.Add(-pinWait))
	var restaurants []uuid.UUID
	if err := db.InTx(ctx, pool, func(tx pgx.Tx) (err error) {
		restaurants, err = store.New(tx).OverdueRestaurants(ctx, due)
		return err
	}); err != nil {
		return 0, fmt.Errorf("find overdue phones: %w", err)
	}
	total := 0
	for _, rid := range restaurants {
		n := 0
		err := db.InTx(ctx, pool, func(tx pgx.Tx) (err error) {
			n, err = expireRestaurant(ctx, tx, rid, now)
			return err
		})
		if err != nil {
			return total, fmt.Errorf("expire waiting phones of %s: %w", rid, err)
		}
		total += n
	}
	return total, nil
}

func expireRestaurant(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (int, error) {
	q := store.New(tx)
	// The question's limit is set to the same moment: only expiry runs here.
	tables, err := q.OverdueTables(ctx, store.OverdueTablesParams{RestaurantID: rid, Expired: tsOf(now.Add(-pinWait)), Asked: tsOf(now.Add(-pinWait))})
	if err != nil {
		return 0, fmt.Errorf("find the tables: %w", err)
	}
	ch, n := newChanges(), 0
	system := audit.WithActor(ctx, audit.Actor{Kind: "system"})
	for _, id := range tables {
		if _, err := lockTable(ctx, tx, rid, id); err != nil {
			return 0, err
		}
		st, err := loadTable(ctx, tx, rid, id, ch)
		if err != nil {
			return 0, err
		}
		for _, p := range st.phones {
			if p.waiting() && !now.Before(p.row.WaitingSince.Time.Add(pinWait)) {
				if err := st.drop(system, p, phoneExpired, "no_pin"); err != nil {
					return 0, err
				}
				n++
			}
		}
		if err := st.save(ctx); err != nil {
			return 0, err
		}
	}
	return n, ch.stamp(ctx, tx, rid)
}

// CleanupWorker runs ordering.cleanup.
type CleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	Pool   *pgxpool.Pool // app_platform
	Logger *slog.Logger  // nil: no summary line
}

// Work deletes what is past its date.
func (w *CleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	c, err := Cleanup(ctx, w.Pool, time.Now())
	if err != nil {
		return err
	}
	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "ordering rows purged", slog.String("kind", CleanupKind),
			slog.Int64("contacts", c.Contacts), slog.Int64("phones", c.Phones), slog.Int64("calls", c.Calls))
	}
	return nil
}

// CleanupCounts is what one cleanup deleted.
type CleanupCounts struct{ Contacts, Phones, Calls int64 }

// Cleanup deletes customers' names past their date (D-132), and the phones and
// calls of visits closed 30 days ago. A second run finds nothing.
func Cleanup(ctx context.Context, pool db.Beginner, now time.Time) (CleanupCounts, error) {
	var c CleanupCounts
	cutoff := tsOf(now.Add(-keptAfterVisit))
	err := db.InTx(ctx, pool, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if c.Contacts, err = q.DeleteContacts(ctx, tsOf(now)); err != nil {
			return fmt.Errorf("delete contacts: %w", err)
		}
		if err := q.ForgetPhones(ctx, cutoff); err != nil {
			return fmt.Errorf("unlink old phones: %w", err)
		}
		if c.Phones, err = q.DeletePhones(ctx, cutoff); err != nil {
			return fmt.Errorf("delete old phones: %w", err)
		}
		if c.Calls, err = q.DeleteCalls(ctx, cutoff); err != nil {
			return fmt.Errorf("delete old calls: %w", err)
		}
		return nil
	})
	return c, err
}
