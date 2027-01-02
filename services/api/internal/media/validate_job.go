package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/media/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// ValidateWorker runs media.validate: it decides from the file itself what an
// upload is, makes its clean pictures (upright, no metadata) and moves the
// original out of quarantine. A menu or a screenshot gets page pictures, a
// dish photo its small pictures. Running it again changes nothing.
type ValidateWorker struct {
	river.WorkerDefaults[ValidateArgs]
	Pool    *pgxpool.Pool // app_platform
	Storage Storage
	Logger  *slog.Logger
}

// Timeout is longer than River's one minute: a PDF of 30 pages is drawn.
func (w *ValidateWorker) Timeout(*river.Job[ValidateArgs]) time.Duration { return 5 * time.Minute }

type storedPage struct {
	key           string
	width, height int
}

type storedRendition struct {
	key           string
	format        string
	width, height int
	size          int
}

// checked is what the check found about a file, complete or not.
type checked struct {
	detectedType  string
	size          int
	width, height int // of the picture, or of the first page of a PDF
	pages         []storedPage
	renditions    []storedRendition
	made          time.Duration // to make the small pictures
}

func (c checked) megapixels() float64 { return float64(c.width) * float64(c.height) / 1e6 }

// Work checks one upload. A file whose check ran out of time, broke, or
// failed at the last attempt is refused, so the upload always gets a result.
func (w *ValidateWorker) Work(ctx context.Context, job *river.Job[ValidateArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.AssetID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id or asset_id is missing")))
	}
	found, err := w.check(ctx, a)
	final := errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, errPanicked) || job.Attempt >= job.MaxAttempts
	if err == nil || !final {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if w.Storage == nil {
		return err
	}
	if rejectErr := w.reject(ctx, a, found, errUnreadable); rejectErr != nil {
		return errors.Join(err, rejectErr)
	}
	return river.JobCancel(err)
}

// errPanicked: a decoder broke on the file.
var errPanicked = errors.New("the check panicked")

// check returns what it found also when it fails, so that it can be removed.
func (w *ValidateWorker) check(ctx context.Context, a ValidateArgs) (found checked, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = jobs.Coded("check_panicked", errPanicked)
		}
	}()
	if w.Storage == nil {
		return found, jobs.Coded("no_storage", errNoStorage)
	}
	q := store.New(w.Pool)
	asset, err := q.AssetToCheck(ctx, store.AssetToCheckParams{RestaurantID: a.RestaurantID, ID: a.AssetID})
	if errors.Is(err, pgx.ErrNoRows) {
		return found, nil
	}
	if err != nil {
		return found, jobs.Coded("load_failed", err)
	}
	if asset.ValidationState != "pending" {
		return found, nil
	}

	data, err := w.read(ctx, asset.StorageKey)
	if err == nil {
		err = w.inspect(ctx, a, asset.Purpose, data, &found)
	}
	var refused rejection
	switch {
	case errors.As(err, &refused):
		return found, w.reject(ctx, a, found, refused)
	case err != nil:
		return found, jobs.Coded("check_failed", err)
	}
	return found, w.accept(ctx, a, asset.StorageKey, data, found)
}

// read returns the uploaded file, no more than one byte over the limit.
func (w *ValidateWorker) read(ctx context.Context, key string) ([]byte, error) {
	body, err := w.Storage.Open(ctx, key)
	if errors.Is(err, ErrNoObject) {
		return nil, errUnreadable // confirmed without a file
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, MaxUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the upload: %w", err)
	}
	return data, nil
}

// pageKey is where a page picture is stored: a printed menu has pages, a
// screenshot is one picture.
func pageKey(a ValidateArgs, purpose string, no int) string {
	if purpose == PurposeChangeProof {
		return fmt.Sprintf("media/evidence/%s/%s.jpg", a.RestaurantID, a.AssetID)
	}
	return fmt.Sprintf("media/menu-pages/%s/%s/%d.jpg", a.RestaurantID, a.AssetID, no)
}

// inspect checks the file and stores its pictures.
func (w *ValidateWorker) inspect(ctx context.Context, a ValidateArgs, purpose string, data []byte, found *checked) error {
	found.size, found.detectedType = len(data), sniff(data)
	if len(data) > MaxUploadBytes {
		return errTooLarge
	}
	if found.detectedType == typeHEIC {
		return errHEIC // not accepted (D-181)
	}
	if found.detectedType == typePDF && !slices.Contains(menuPurposes, purpose) {
		return errWrongType // only a printed menu may be a PDF
	}
	emit := func(no int, page *image.RGBA) error {
		var buf bytes.Buffer
		// Go writes no metadata, so none of the file's survives.
		if err := jpeg.Encode(&buf, page, &jpeg.Options{Quality: pageQuality}); err != nil {
			return fmt.Errorf("encode page %d: %w", no, err)
		}
		p := storedPage{key: pageKey(a, purpose, no), width: page.Bounds().Dx(), height: page.Bounds().Dy()}
		if err := w.Storage.Put(ctx, p.key, typeJPEG, bytes.NewReader(buf.Bytes())); err != nil {
			return err
		}
		found.pages = append(found.pages, p)
		return nil
	}
	if found.detectedType == typePDF {
		err := renderPDF(ctx, data, emit)
		if err == nil {
			found.width, found.height = found.pages[0].width, found.pages[0].height
		}
		return err
	}
	// A logo keeps what is clear in it; every other picture lies on white.
	clear := purpose == PurposeLogo
	page, width, height, err := picture(data, found.detectedType, clear)
	found.width, found.height = width, height
	if err != nil {
		return err
	}
	switch purpose {
	case PurposeDishPhoto:
		return w.storeRenditions(ctx, a, page, renditionWidths, clear, found)
	case PurposeLogo:
		return w.storeRenditions(ctx, a, page, logoWidths, clear, found)
	case PurposeCover:
		return w.storeRenditions(ctx, a, page, coverWidths, clear, found)
	}
	return emit(1, page)
}

// storeRenditions makes and stores the small pictures of a dish photo, a logo
// or a cover.
func (w *ValidateWorker) storeRenditions(ctx context.Context, a ValidateArgs, page *image.RGBA, widths []int, clear bool,
	found *checked) error {
	start := time.Now()
	small, err := renditionsAt(page, widths, clear)
	if err != nil {
		return err
	}
	found.made = time.Since(start)
	for _, r := range small {
		key := fmt.Sprintf("media/renditions/%s/%s/%d.%s", a.RestaurantID, a.AssetID, r.Width, r.extension())
		if err := w.Storage.Put(ctx, key, "image/"+r.Format, bytes.NewReader(r.Data)); err != nil {
			return err
		}
		found.renditions = append(found.renditions, storedRendition{
			key: key, format: r.Format, width: r.Width, height: r.Height, size: len(r.Data)})
	}
	return nil
}

func originalKey(a ValidateArgs) string {
	return fmt.Sprintf("media/originals/%s/%s", a.RestaurantID, a.AssetID)
}

// accept moves the original out of quarantine, then records the file and its
// pictures in one transaction.
func (w *ValidateWorker) accept(ctx context.Context, a ValidateArgs, quarantine string, data []byte, found checked) error {
	original := originalKey(a)
	if err := w.Storage.Put(ctx, original, found.detectedType, bytes.NewReader(data)); err != nil {
		return jobs.Coded("store_failed", err)
	}
	sum := sha256.Sum256(data)
	err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		n, err := q.SetAssetValid(ctx, store.SetAssetValidParams{
			RestaurantID: a.RestaurantID, ID: a.AssetID, StorageKey: original,
			DetectedType: pgtype.Text{String: found.detectedType, Valid: true},
			ByteSize:     pgtype.Int8{Int64: int64(found.size), Valid: true},
			Sha256:       sum[:],
			Width:        int4(found.width), Height: int4(found.height),
			PageCount: pgtype.Int4{Int32: int32(len(found.pages)), Valid: len(found.pages) > 0}, //nolint:gosec // G115: at most maxPages.
		})
		if err != nil || n == 0 { // 0: another run was first
			return err
		}
		for i, p := range found.pages {
			if err := q.InsertPage(ctx, store.InsertPageParams{
				RestaurantID: a.RestaurantID, AssetID: a.AssetID, PageNo: int32(i + 1), //nolint:gosec // G115: at most maxPages.
				StorageKey: p.key, Width: int32(p.width), Height: int32(p.height), //nolint:gosec // G115: at most maxSide.
			}); err != nil {
				return err
			}
		}
		if err := recordRenditions(ctx, tx, a, found); err != nil {
			return err
		}
		_, err = audit.Record(ctx, tx, audit.Event{Name: "media.upload_validated", RestaurantID: a.RestaurantID,
			TargetType: "media_asset", TargetID: a.AssetID,
			Payload: map[string]any{"asset_id": a.AssetID, "detected_type": found.detectedType, "bytes": found.size,
				"width": found.width, "height": found.height, "megapixels": found.megapixels(),
				"sha256_prefix": hex.EncodeToString(sum[:6])}})
		return err
	})
	if err != nil {
		return jobs.Coded("record_failed", err)
	}
	// The storage removes what stays in quarantine after a day.
	w.remove(ctx, a, quarantine)
	return nil
}

// recordRenditions records the small pictures of an accepted file, and that
// they were made. Pages have none.
func recordRenditions(ctx context.Context, tx pgx.Tx, a ValidateArgs, found checked) error {
	if len(found.renditions) == 0 {
		return nil
	}
	q := store.New(tx)
	var formats []string
	var widths []int
	for _, r := range found.renditions {
		if err := q.InsertRendition(ctx, store.InsertRenditionParams{
			ID: ids.New(), RestaurantID: a.RestaurantID, AssetID: a.AssetID, Format: r.format,
			Width: int32(r.width), Height: int32(r.height), //nolint:gosec // G115: at most maxSide.
			ByteSize: int64(r.size), StorageKey: r.key,
		}); err != nil {
			return err
		}
		if !slices.Contains(formats, r.format) {
			formats = append(formats, r.format)
		}
		if !slices.Contains(widths, r.width) {
			widths = append(widths, r.width)
		}
	}
	_, err := audit.Record(ctx, tx, audit.Event{Name: "media.renditions_generated", RestaurantID: a.RestaurantID,
		TargetType: "media_asset", TargetID: a.AssetID,
		Payload: map[string]any{"asset_id": a.AssetID, "formats": formats, "widths": widths, "ms": found.made.Milliseconds()}})
	return err
}

// reject records why a file is refused and drops the pictures already made.
func (w *ValidateWorker) reject(ctx context.Context, a ValidateArgs, found checked, reason rejection) error {
	n, err := store.New(w.Pool).SetAssetRejected(ctx, store.SetAssetRejectedParams{
		RestaurantID: a.RestaurantID, ID: a.AssetID,
		RejectionReason: pgtype.Text{String: string(reason), Valid: true},
		DetectedType:    pgtype.Text{String: found.detectedType, Valid: found.detectedType != ""},
		ByteSize:        pgtype.Int8{Int64: int64(found.size), Valid: found.size > 0},
	})
	if err != nil {
		return jobs.Coded("record_failed", err)
	}
	if n == 0 {
		return nil
	}
	w.remove(ctx, a, quarantineKey(a.RestaurantID, a.AssetID))
	w.remove(ctx, a, originalKey(a)) // moved, but not recorded
	for _, p := range found.pages {
		w.remove(ctx, a, p.key)
	}
	for _, r := range found.renditions {
		w.remove(ctx, a, r.key)
	}
	audit.LogEvent(ctx, w.Logger, "media.upload_rejected",
		slog.String("restaurant_id", a.RestaurantID.String()), slog.String("reason", string(reason)),
		slog.String("detected_type", found.detectedType), slog.Int("bytes", found.size),
		slog.Float64("megapixels", found.megapixels()))
	return nil
}

// remove deletes an object that is no longer needed; a failure leaves it in
// the bucket and changes nothing about the upload.
func (w *ValidateWorker) remove(ctx context.Context, a ValidateArgs, key string) {
	if err := w.Storage.Delete(ctx, key); err != nil {
		w.Logger.WarnContext(ctx, "could not delete an upload's object",
			slog.String("asset_id", a.AssetID.String()), slog.String("error", err.Error()))
	}
}

func int4(n int) pgtype.Int4 { return pgtype.Int4{Int32: int32(n), Valid: true} } //nolint:gosec // G115: checked sizes.
