package publishing

// publishing.due: what reaches a live menu without a Save, and what is removed
// once no live menu uses it (doc 03 §9). It runs on the worker's role, which
// passes by row-level security: each scan over all menus returns IDs only, and
// everything else names one restaurant.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
)

// DueKind is the River job kind of publishing.due.
const DueKind = "publishing.due"

// The passes of publishing.due.
const (
	PassNew     = ""        // offers that start or end, and newly approved words
	PassRetry   = "retry"   // menus that are not live as they should be
	PassCleanup = "cleanup" // pictures and snapshots no live menu uses
)

const (
	// notLiveAfter is how long a version may wait before it is tried again.
	notLiveAfter = 10 * time.Minute
	// pictureKept is how long a public picture stays once no live menu uses it.
	pictureKept = 24 * time.Hour
	// snapshotKept is how long every snapshot stays.
	snapshotKept = 90 * 24 * time.Hour
)

// cleanupSchedule is daily at 03:45 IST.
var cleanupSchedule = identity.DailySchedule{Hour: 3, Minute: 45}

// DueArgs names the pass.
type DueArgs struct {
	Pass string `json:"pass"`
}

// Kind is the River job kind.
func (DueArgs) Kind() string { return DueKind }

// PeriodicJobs returns the schedule of publishing.due, for jobs.Run: every
// minute, every 15 minutes and daily.
func PeriodicJobs() []*river.PeriodicJob {
	periodic := func(schedule river.PeriodicSchedule, pass string) *river.PeriodicJob {
		return river.NewPeriodicJob(schedule, func() (river.JobArgs, *river.InsertOpts) { return DueArgs{Pass: pass}, nil }, nil)
	}
	return []*river.PeriodicJob{
		periodic(river.PeriodicInterval(time.Minute), PassNew),
		periodic(river.PeriodicInterval(15*time.Minute), PassRetry),
		periodic(cleanupSchedule, PassCleanup),
	}
}

// DueWorker runs publishing.due.
type DueWorker struct {
	river.WorkerDefaults[DueArgs]
	Pool    *pgxpool.Pool         // app_platform
	Queue   *river.Client[pgx.Tx] // inserts the renders, on the same role
	Storage media.Storage         // nil: no public pictures to remove
	Dir     string                // the public pictures on the disk
	Logger  *slog.Logger
	Now     func() time.Time
}

// Timeout is longer than River's one minute: a cleanup removes many files.
func (w *DueWorker) Timeout(*river.Job[DueArgs]) time.Duration { return 5 * time.Minute }

// Work runs the pass of the job. Every pass is safe to run again.
func (w *DueWorker) Work(ctx context.Context, job *river.Job[DueArgs]) error {
	q, now := store.New(w.Pool), w.Now()
	switch job.Args.Pass {
	case PassNew:
		ids, err := q.MenusWithSomethingNew(ctx, pgtype.Timestamptz{Time: now, Valid: true})
		if err != nil {
			return fmt.Errorf("find the menus with something new: %w", err)
		}
		return w.queue(ctx, ids)
	case PassRetry:
		ids, err := q.MenusToTryAgain(ctx, pgtype.Timestamptz{Time: now.Add(-notLiveAfter), Valid: true})
		if err != nil {
			return fmt.Errorf("find the menus to try again: %w", err)
		}
		return w.queue(ctx, ids)
	case PassCleanup:
		return errors.Join(w.removePictures(ctx, now), w.removeSnapshots(ctx, now))
	}
	return river.JobCancel(fmt.Errorf("publishing.due: unknown pass %q", job.Args.Pass))
}

// queue asks for a render of each restaurant. One such job waits at a time, so
// that a pass that runs again before it is worked adds nothing.
func (w *DueWorker) queue(ctx context.Context, restaurants []uuid.UUID) error {
	once := &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable, rivertype.JobStateRunning,
		rivertype.JobStateScheduled,
	}}}
	for _, rid := range restaurants {
		if _, err := w.Queue.Insert(ctx, RenderArgs{RestaurantID: rid, Trigger: "scheduled"}, once); err != nil {
			return fmt.Errorf("enqueue %s: %w", RenderKind, err)
		}
	}
	return nil
}

// removePictures removes the public copies that no live menu has used for a
// day. A restaurant that fails does not stop the others.
func (w *DueWorker) removePictures(ctx context.Context, now time.Time) error {
	restaurants, err := store.New(w.Pool).RestaurantsWithPublicPictures(ctx)
	if err != nil {
		return fmt.Errorf("find the public pictures: %w", err)
	}
	var failed []error
	for _, rid := range restaurants {
		if err := w.removeOf(ctx, rid, now); err != nil {
			failed = append(failed, fmt.Errorf("remove the pictures of %s: %w", rid, err))
		}
	}
	return errors.Join(failed...)
}

// removeOf works under the render lock, so no render points to a picture
// meanwhile, and under the lock of each picture it may remove, so none is
// copied meanwhile. The locks come before any row is changed, which a copy
// waiting for one of them would otherwise deadlock with.
func (w *DueWorker) removeOf(ctx context.Context, rid uuid.UUID, now time.Time) error {
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.RenderLock(ctx, rid); err != nil {
			return fmt.Errorf("take the render lock: %w", err)
		}
		expiry := store.ExpiredPicturesParams{RestaurantID: rid,
			UnusedBefore: pgtype.Timestamptz{Time: now.Add(-pictureKept), Valid: true}}
		if err := lockPictures(ctx, q, expiry); err != nil {
			return err
		}
		used, err := usedAssets(ctx, tx, rid)
		if err != nil {
			return err
		}
		if err := q.MarkUsed(ctx, store.MarkUsedParams{RestaurantID: rid, AssetIds: used}); err != nil {
			return fmt.Errorf("mark the pictures as used: %w", err)
		}
		if err := q.MarkUnused(ctx, store.MarkUnusedParams{RestaurantID: rid, UsedAssetIds: used,
			Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("mark the unused pictures: %w", err)
		}
		// Read again: a copy that the locks waited for has taken its picture back.
		expired, err := q.ExpiredPictures(ctx, expiry)
		if err != nil || len(expired) == 0 {
			return err
		}
		ids := make([]uuid.UUID, len(expired))
		for i, f := range expired {
			// The files go before the row says so: if this transaction fails,
			// the next render finds them missing and copies them again.
			if err := w.removeFile(ctx, f.PublishedName.String); err != nil {
				return err
			}
			ids[i] = f.ID
		}
		if err := q.ClearPublished(ctx, store.ClearPublishedParams{RestaurantID: rid, Ids: ids}); err != nil {
			return fmt.Errorf("forget the public pictures: %w", err)
		}
		_, err = audit.Record(ctx, tx, audit.Event{Name: "media.renditions_removed", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"count": len(ids)}})
		return err
	})
}

// lockPictures takes the locks of the expired pictures, in the order of their
// asset IDs.
func lockPictures(ctx context.Context, q *store.Queries, expiry store.ExpiredPicturesParams) error {
	expired, err := q.ExpiredPictures(ctx, expiry)
	if err != nil {
		return fmt.Errorf("find the expired pictures: %w", err)
	}
	var last uuid.UUID
	for _, f := range expired {
		if f.AssetID == last {
			continue
		}
		last = f.AssetID
		if err := q.PictureRemovalLock(ctx, f.AssetID); err != nil {
			return fmt.Errorf("take a picture's lock: %w", err)
		}
	}
	return nil
}

// usedAssets are the pictures of the newest version, of hidden dishes too, and
// of the versions the live menu shows.
func usedAssets(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]uuid.UUID, error) {
	q := store.New(tx)
	latest, err := q.LatestPublication(ctx, rid)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load the newest version: %w", err)
	}
	live, err := q.LiveVersions(ctx, rid)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load the live version: %w", err)
	}
	used := map[uuid.UUID]bool{}
	for _, version := range []int32{latest.VersionNo, live.Checked, live.Shown} {
		if version == 0 {
			continue
		}
		assets, err := pictureAssets(ctx, tx, rid, version)
		if err != nil {
			return nil, err
		}
		for _, asset := range assets {
			used[asset] = true
		}
	}
	return slices.AppendSeq([]uuid.UUID{}, maps.Keys(used)), nil
}

// removeFile removes a public picture from the disk and from the bucket; one
// that is gone already is not an error.
func (w *DueWorker) removeFile(ctx context.Context, name string) error {
	if w.Storage == nil {
		return errNoStorage
	}
	if err := os.Remove(filepath.Join(w.Dir, filepath.Base(name))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove a public picture: %w", err)
	}
	if err := w.Storage.Delete(ctx, publishedPrefix+name); err != nil {
		return fmt.Errorf("delete a public picture: %w", err)
	}
	return nil
}

// removeSnapshots removes the documents that are old, not live and not the
// last of their version. A restaurant that fails does not stop the others.
func (w *DueWorker) removeSnapshots(ctx context.Context, now time.Time) error {
	before := pgtype.Timestamptz{Time: now.Add(-snapshotKept), Valid: true}
	restaurants, err := store.New(w.Pool).RestaurantsWithOldSnapshots(ctx, before)
	if err != nil {
		return fmt.Errorf("find the old snapshots: %w", err)
	}
	var removed int64
	var failed []error
	for _, rid := range restaurants {
		var n int64
		err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			if err := q.RenderLock(ctx, rid); err != nil {
				return fmt.Errorf("take the render lock: %w", err)
			}
			var err error
			n, err = q.DeleteOldSnapshots(ctx, store.DeleteOldSnapshotsParams{RestaurantID: rid, Before: before})
			return err
		})
		if err != nil {
			failed = append(failed, fmt.Errorf("remove the old snapshots of %s: %w", rid, err))
			continue
		}
		removed += n
	}
	if removed > 0 {
		w.Logger.InfoContext(ctx, "old snapshots removed", slog.String("kind", DueKind), slog.Int64("count", removed))
	}
	return errors.Join(failed...)
}
