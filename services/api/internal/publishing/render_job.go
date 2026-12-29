package publishing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
)

// RenderKind is the job kind that makes the public menu of a restaurant.
const RenderKind = "publishing.render"

const renderAttempts = 6

// The priorities of the renders in their queue: a change of a live menu goes
// before a first publication, which copies every picture, and before what
// publishing.due asks for.
const (
	priorityChange = 1
	priorityOther  = 3
)

// scheduledAttempts are those of a render that publishing.due asks for.
const scheduledAttempts = 2

// RenderArgs asks for the public menu of a restaurant. Trigger is that of
// public_snapshots, and EventID the audit event of the change that asked.
type RenderArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	Trigger      string    `json:"trigger"`
	EventID      uuid.UUID `json:"event_id"`
}

// Kind is the River job kind.
func (RenderArgs) Kind() string { return RenderKind }

// InsertOpts puts the job in the queue of the renders, with its priority and
// its attempts, so every path that asks for a render does. It is not unique: a change that
// commits while a job runs gets a job of its own and is never lost. A scheduled
// render has two: a short blip of the bucket or the database does not mark a
// menu as failed, and publishing.due asks again, so a menu that cannot be made
// is not tried many times at every pass.
func (a RenderArgs) InsertOpts() river.InsertOpts {
	opts := river.InsertOpts{Queue: jobs.QueuePublishing, Priority: priorityChange, MaxAttempts: renderAttempts}
	switch a.Trigger {
	case "publish":
		opts.Priority = priorityOther
	case "scheduled":
		opts.Priority, opts.MaxAttempts = priorityOther, scheduledAttempts
	}
	return opts
}

// The triggers of public_snapshots.
var renderTriggers = []string{"publish", "change", "restore", "scheduled"}

// The stages of publication.failed (doc 09 §4.7).
const (
	stageCopy     = "copy_images"
	stageBuild    = "build"
	stageValidate = "validate"
	stageWrite    = "write"
)

// codePictureMissing: the answer shows a picture without public files.
const codePictureMissing = "picture_missing"

// versionMoves is how often one attempt starts over because a Save wrote
// another version while it copied pictures.
const versionMoves = 5

// renderError is why a render failed: the stage and the fixed code that are
// recorded, never the error's text.
type renderError struct {
	stage, code string
	version     int32 // 0: none was read
	err         error
}

func (e *renderError) Error() string { return e.stage + ": " + e.err.Error() }
func (e *renderError) Unwrap() error { return e.err }

// RenderWorker runs publishing.render: it makes the public menu of a restaurant
// from its newest version and today's prices and marks, and points the public
// menu at it. A render that fails leaves the last public menu as it is (PB-4).
type RenderWorker struct {
	river.WorkerDefaults[RenderArgs]
	Pool    *pgxpool.Pool // app_platform
	Storage media.Storage // nil: only a menu without pictures can be rendered
	Dir     string        // the public pictures on the disk, which Caddy serves at /media/
	Logger  *slog.Logger
	Now     func() time.Time
}

// Timeout is longer than River's one minute: a first render copies every
// picture of the menu.
func (w *RenderWorker) Timeout(*river.Job[RenderArgs]) time.Duration { return 5 * time.Minute }

// Work renders the public menu the job asks for.
func (w *RenderWorker) Work(ctx context.Context, job *river.Job[RenderArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || !slices.Contains(renderTriggers, a.Trigger) {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id or trigger is not valid")))
	}
	began := w.Now()
	err := w.render(ctx, a)
	var failed *renderError
	if !errors.As(err, &failed) {
		return err
	}
	w.recordFailure(ctx, job, failed, began)
	return jobs.Coded(failed.code, failed.err)
}

// render copies the pictures of the newest version outside any lock, then
// renders it under the render lock, and starts over when the version moved
// meanwhile.
func (w *RenderWorker) render(ctx context.Context, a RenderArgs) error {
	var version int32
	for range versionMoves {
		latest, err := store.New(w.Pool).LatestPublication(ctx, a.RestaurantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // no version, no public menu
		}
		if err != nil {
			return &renderError{stage: stageBuild, code: "read_failed", err: err}
		}
		version = latest.VersionNo
		missed, err := w.copyPictures(ctx, a.RestaurantID, version)
		if err != nil {
			return copyError(version, err)
		}
		moved, err := w.swap(ctx, a, version)
		var failed *renderError
		if missed != nil && errors.As(err, &failed) && failed.code == codePictureMissing {
			return copyError(version, missed) // the answer shows a picture that was not copied
		}
		if err != nil || !moved {
			return err
		}
	}
	return &renderError{stage: stageBuild, code: "version_moving", version: version,
		err: errors.New("the version moved every time")}
}

// copyError is a failure to copy a picture.
func copyError(version int32, err error) *renderError {
	code := "copy_failed"
	if errors.Is(err, errNoStorage) {
		code = "no_storage"
	}
	return &renderError{stage: stageCopy, code: code, version: version, err: err}
}

// built is a public answer ready to be stored.
type built struct {
	raw    []byte
	dishes int
	assets []uuid.UUID // those of the pictures it shows
}

// swap builds version with the prices and marks of now and points the public
// menu at it, all under the render lock. moved: the newest version is another
// one now, and nothing was written.
func (w *RenderWorker) swap(ctx context.Context, a RenderArgs, version int32) (moved bool, err error) {
	rid := a.RestaurantID
	err = db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.RenderLock(ctx, rid); err != nil {
			return fmt.Errorf("take the render lock: %w", err)
		}
		// now is taken before the newest version is read, so checked_at is never
		// later than what the answer holds: every change committed before it is
		// in the answer. One committed after it may be too, and has a job of its
		// own either way.
		now, started := w.Now(), time.Now()
		latest, err := q.LatestPublication(ctx, rid)
		if err != nil {
			return fmt.Errorf("load the newest version: %w", err)
		}
		if moved = latest.VersionNo != version; moved {
			return nil
		}
		b, err := w.build(ctx, tx, rid, version, now)
		if err != nil {
			return err
		}
		used := append([]uuid.UUID{}, b.assets...) // never NULL: no picture means every one is unused
		if err := q.MarkUsed(ctx, store.MarkUsedParams{RestaurantID: rid, AssetIds: used}); err != nil {
			return fmt.Errorf("mark the pictures as used: %w", err)
		}
		// The day after which publishing.due removes a picture starts here.
		if err := q.MarkUnused(ctx, store.MarkUnusedParams{RestaurantID: rid, UsedAssetIds: used,
			Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("mark the unused pictures: %w", err)
		}
		return w.store(ctx, tx, a, version, b, now, time.Since(started))
	})
	var failed *renderError
	if err != nil && !errors.As(err, &failed) {
		err = &renderError{stage: stageWrite, code: "write_failed", err: err}
	}
	if errors.As(err, &failed) {
		failed.version = version
	}
	return moved, err
}

// build makes the encoded public answer of version.
func (w *RenderWorker) build(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32, now time.Time) (built, error) {
	fail := func(stage, code string, err error) (built, error) {
		return built{}, &renderError{stage: stage, code: code, err: err}
	}
	m, err := ReadVersion(ctx, tx, rid, version)
	if err != nil {
		return fail(stageBuild, "read_failed", err)
	}
	preview, err := content.PreviewOf(ctx, tx, rid, m, now)
	if err != nil {
		return fail(stageBuild, "read_failed", err)
	}
	assets, err := pictureAssets(ctx, tx, rid, version)
	if err != nil {
		return fail(stageBuild, "read_failed", err)
	}
	renditions, err := renditionsOf(ctx, tx, rid, assets)
	if err != nil {
		return fail(stageBuild, "read_failed", err)
	}
	doc, raw, err := encode(preview, w.publicPictures(assets, renditions))
	switch {
	case errors.Is(err, errPicture):
		return fail(stageCopy, codePictureMissing, err)
	case errors.Is(err, errSchema):
		return fail(stageValidate, "schema_mismatch", err)
	case err != nil:
		return fail(stageBuild, "build_failed", err)
	}
	out := built{raw: raw}
	for _, c := range doc.Categories {
		out.dishes += len(c.Dishes)
	}
	// The pictures of hidden dishes are in use too: a fast change shows them.
	for _, asset := range assets {
		out.assets = append(out.assets, asset)
	}
	return out, nil
}

// store points the public menu at b, or only notes that the live answer is the
// same already.
func (w *RenderWorker) store(ctx context.Context, tx pgx.Tx, a RenderArgs, version int32, b built, now time.Time,
	took time.Duration,
) error {
	q, rid := store.New(tx), a.RestaurantID
	sum := sha256.Sum256(b.raw)
	at := pgtype.Timestamptz{Time: now, Valid: true}
	source := uuid.NullUUID{UUID: a.EventID, Valid: a.EventID != uuid.Nil}
	var sourceID *uuid.UUID
	if source.Valid {
		sourceID = &a.EventID
	}
	if err := recordOfferWindows(ctx, tx, rid, version, now); err != nil {
		return err
	}
	live, err := q.LiveSnapshot(ctx, rid)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("load the live snapshot: %w", err)
	}
	if bytes.Equal(live, sum[:]) {
		if err := q.MarkChecked(ctx, store.MarkCheckedParams{RestaurantID: rid, VersionNo: version, CheckedAt: at}); err != nil {
			return fmt.Errorf("note the check: %w", err)
		}
		_, err := audit.Record(ctx, tx, audit.Event{Name: "public_snapshot.skipped_no_change", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid,
			Payload: map[string]any{"snapshot_sha256": hex.EncodeToString(sum[:]), "source_event_id": sourceID}})
		return err
	}
	id := ids.New()
	if err := q.InsertSnapshot(ctx, store.InsertSnapshotParams{ID: id, RestaurantID: rid, VersionNo: version, Trigger: a.Trigger,
		SourceEventID: source, SchemaVersion: SchemaVersion, Document: b.raw, Sha256: sum[:], CreatedAt: at}); err != nil {
		return fmt.Errorf("store the snapshot: %w", err)
	}
	if err := q.PointPublicMenu(ctx, store.PointPublicMenuParams{RestaurantID: rid,
		SnapshotID: uuid.NullUUID{UUID: id, Valid: true}, VersionNo: version, CheckedAt: at}); err != nil {
		return fmt.Errorf("point the public menu: %w", err)
	}
	if err := startOnce(ctx, tx, rid, now); err != nil {
		return err
	}
	lag, err := sinceChange(ctx, q, rid, source, now)
	if err != nil {
		return err
	}
	_, err = audit.Record(ctx, tx, audit.Event{Name: "public_snapshot.rendered", RestaurantID: rid,
		TargetType: "public_snapshot", TargetID: id, Payload: map[string]any{
			"version_no": version, "trigger": a.Trigger, "snapshot_sha256": hex.EncodeToString(sum[:]), "snapshot_bytes": len(b.raw),
			"public_item_count": b.dishes, "build_ms": took.Milliseconds(), "lag_ms": lag, "source_event_id": sourceID,
		}})
	return err
}

// recordOfferWindows records the offers of the version that started or ended
// since the menu was last checked, before this render notes its own check; the
// render lock makes each recorded once.
func recordOfferWindows(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32, now time.Time) error {
	q := store.New(tx)
	since, err := q.CheckedAt(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !since.Valid {
		return nil // never shown: nothing changed for a diner
	}
	if err != nil {
		return fmt.Errorf("load the last check: %w", err)
	}
	offers, err := q.OfferWindows(ctx, store.OfferWindowsParams{RestaurantID: rid, VersionNo: version, Since: since,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return fmt.Errorf("load the offer windows: %w", err)
	}
	crossed := func(t pgtype.Timestamptz) bool { return t.Valid && t.Time.After(since.Time) && !t.Time.After(now) }
	for _, o := range offers {
		change := "started"
		if crossed(o.OfferValidTo) {
			change = "expired"
		}
		if _, err := audit.Record(ctx, tx, audit.Event{Name: "offer.window_changed", RestaurantID: rid, TargetType: "item",
			TargetID: o.ItemID, Payload: map[string]any{"item_id": o.ItemID, "change": change}}); err != nil {
			return err
		}
	}
	return nil
}

// startOnce is what the first public menu of a restaurant starts: the time of
// its first publication, set once (D-05), and with it the trial, which makes the
// restaurant active.
func startOnce(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) error {
	first, err := store.New(tx).SetFirstPublished(ctx, store.SetFirstPublishedParams{RestaurantID: rid,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return fmt.Errorf("note the first publication: %w", err)
	}
	if first == 0 {
		return nil
	}
	return billing.Start(ctx, tx, rid, now)
}

// sinceChange is the milliseconds from the change that asked for the render to
// now; nil when no change is named.
func sinceChange(ctx context.Context, q *store.Queries, rid uuid.UUID, event uuid.NullUUID, now time.Time) (*int64, error) {
	if !event.Valid {
		return nil, nil //nolint:nilnil // nothing to measure from
	}
	at, err := q.ChangeTime(ctx, store.ChangeTimeParams{RestaurantID: rid, EventID: event.UUID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // the event is not this restaurant's
	}
	if err != nil {
		return nil, fmt.Errorf("load the time of the change: %w", err)
	}
	ms := max(0, now.Sub(at.Time).Milliseconds())
	return &ms, nil
}

// recordFailure records publication.failed for the attempt and, after the last
// one, marks the public menu as failed, unless a render succeeded since the
// attempt began; the last answer stays.
func (w *RenderWorker) recordFailure(ctx context.Context, job *river.Job[RenderArgs], failed *renderError, began time.Time) {
	rid := job.Args.RestaurantID
	// The job's context may be the reason for the failure.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var version *int32
	if failed.version != 0 {
		version = &failed.version
	}
	err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		if job.Attempt >= job.MaxAttempts {
			q := store.New(tx)
			if err := q.RenderLock(ctx, rid); err != nil {
				return fmt.Errorf("take the render lock: %w", err)
			}
			if err := q.MarkFailed(ctx, store.MarkFailedParams{RestaurantID: rid, FailedCode: failed.code,
				FailedAt: pgtype.Timestamptz{Time: w.Now(), Valid: true},
				Began:    pgtype.Timestamptz{Time: began, Valid: true}}); err != nil {
				return fmt.Errorf("mark the public menu as failed: %w", err)
			}
		}
		_, err := audit.Record(ctx, tx, audit.Event{Name: "publication.failed", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid, Payload: map[string]any{
				"version_no": version, "stage": failed.stage, "error_code": failed.code, "attempt": job.Attempt,
			}})
		return err
	})
	if err != nil {
		w.Logger.ErrorContext(ctx, "publication.failed was not recorded", "restaurant_id", rid, "error_code", failed.code)
	}
	attrs := []slog.Attr{slog.String("restaurant_id", rid.String()), slog.String("stage", failed.stage),
		slog.String("error_code", failed.code), slog.Int("attempt", job.Attempt)}
	if version != nil {
		attrs = append(attrs, slog.Int("version_no", int(*version)))
	}
	audit.LogEvent(ctx, w.Logger, "publication.failed", attrs...)
}
