package media

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/media/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// ValidateKind is the job that checks a confirmed upload (doc 03 §9).
const ValidateKind = "media.validate"

// ValidateArgs names the upload to check.
type ValidateArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	AssetID      uuid.UUID `json:"asset_id"`
}

// Kind is the River job kind.
func (ValidateArgs) Kind() string { return ValidateKind }

// InsertOpts limits the attempts. Only a failure around the file (storage,
// database) is tried again, over about a quarter of an hour. The worker runs
// one job of this queue at a time, so a batch of checks waits behind the emails
// (priority 1, the default).
func (ValidateArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 6, Priority: 2}
}

// What an upload is for. It decides what the check accepts and makes.
const (
	// PurposeMenuSource is a photo or PDF of a printed menu (D-137).
	PurposeMenuSource = "menu_source"
	// PurposeMenuSourceOwn is the same, uploaded by the restaurant itself. The
	// purposes differ so that neither side reads or uses the other's file.
	PurposeMenuSourceOwn = "menu_source_own"
	// PurposeDishPhoto is the photo of a dish.
	PurposeDishPhoto = "dish_photo"
	// PurposeChangeProof is the screenshot of a restaurant's request for a
	// change (D-144).
	PurposeChangeProof = "change_request_proof"
	// PurposeLogo and PurposeCover are the two pictures of a restaurant's
	// branding.
	PurposeLogo  = "logo"
	PurposeCover = "cover"
)

var purposes = []string{PurposeMenuSource, PurposeMenuSourceOwn, PurposeDishPhoto, PurposeChangeProof, PurposeLogo, PurposeCover}

// menuPurposes may be PDFs: a printed menu.
var menuPurposes = []string{PurposeMenuSource, PurposeMenuSourceOwn}

// brandingPurposes share one limit.
var brandingPurposes = []string{PurposeLogo, PurposeCover}

// uploadTypes are the content types an upload may declare; only a printed menu
// may be a PDF. The declared type only bounds the signed form; the worker
// decides from the file's first bytes.
var uploadTypes = []string{typeJPEG, typePNG, typeWebP, typePDF}

const maxFilename = 255

// A restaurant asks for at most photoLimit dish photos in photoWindow, the
// restaurant and the team together (D-186): one restaurant neither fills the
// storage nor holds up the checks of the others. The text
// upload.error.photo_limit of the dashboards names both figures.
const (
	photoLimit  = 400
	photoWindow = 24 * time.Hour
)

// A restaurant asks for at most brandingLimit logos and covers together in
// photoWindow. The text upload.error.branding_upload_limit of the dashboards
// names both figures.
const brandingLimit = 40

// A restaurant asks for at most menuFileLimit menu files of its own in
// photoWindow (D-202); what the team uploads for it does not count. The text
// upload.error.menu_file_limit of the dashboards names both figures.
const menuFileLimit = 100

var errUploadNotFound = apperr.New(apperr.NotFound, "not_found", "No such upload.")

var errPhotoLimit = apperr.New(apperr.TooMany, "photo_limit", "This restaurant reached its limit of 400 photos in 24 hours.")

var errMenuFileLimit = apperr.New(apperr.TooMany, "menu_file_limit",
	"This restaurant reached its limit of 100 menu files in 24 hours.")

var errBrandingLimit = apperr.New(apperr.TooMany, "branding_upload_limit",
	"This restaurant reached its limit of 40 logo and cover uploads in 24 hours.")

// NewUpload is what the uploader says about the file.
type NewUpload struct {
	Purpose     string
	Filename    string
	ContentType string
	ByteSize    int64
}

func (u NewUpload) check() (NewUpload, error) {
	u.Filename = strings.TrimSpace(u.Filename)
	bad := map[string]string{}
	if !slices.Contains(purposes, u.Purpose) {
		bad["purpose"] = "unknown"
	}
	if u.Filename == "" || !plaintext.Valid(u.Filename, maxFilename) {
		bad["filename"] = "invalid"
	}
	switch {
	case u.ContentType == typeHEIC || u.ContentType == "image/heif":
		bad["content_type"] = string(errHEIC) // not accepted (D-181)
	case !slices.Contains(uploadTypes, u.ContentType), u.ContentType == typePDF && !slices.Contains(menuPurposes, u.Purpose):
		bad["content_type"] = "unsupported"
	}
	if u.ByteSize < 1 || u.ByteSize > MaxUploadBytes {
		bad["byte_size"] = "too_large"
		if u.ByteSize < 1 {
			bad["byte_size"] = "empty"
		}
	}
	if len(bad) > 0 {
		return u, apperr.Invalid("validation", bad)
	}
	return u, nil
}

// Asset is the state of an upload.
type Asset struct {
	ID              uuid.UUID
	State           string // pending, valid or rejected
	RejectionReason string
	PageCount       int // 0 until the check
}

// Service is a restaurant's uploads. Every method runs in one transaction
// scoped to the restaurant.
type Service struct {
	Pool    *pgxpool.Pool
	Storage Storage // nil: object storage is not configured
	Queue   *river.Client[pgx.Tx]
	Now     func() time.Time // nil: time.Now
}

// NewQueue returns the client that enqueues media jobs on pool, the API's
// app_tenant pool.
func NewQueue(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) { return jobs.NewInsertClient(pool) }

var errNoStorage = errors.New("object storage is not configured (MENULY_S3_BUCKET)")

func (s *Service) now() pgtype.Timestamptz {
	t := time.Now()
	if s.Now != nil {
		t = s.Now()
	}
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// quarantineKey is where the browser puts a file until it is checked.
func quarantineKey(rid, id uuid.UUID) string {
	return "media/quarantine/" + rid.String() + "/" + id.String()
}

// Request signs an upload into quarantine and records it. A dish photo over the
// restaurant's limit is 429 photo_limit, a logo or cover over its own
// branding_upload_limit.
func (s *Service) Request(ctx context.Context, rid, user uuid.UUID, in NewUpload) (uuid.UUID, Upload, error) {
	in, err := in.check()
	if err != nil {
		return uuid.Nil, Upload{}, err
	}
	if s.Storage == nil {
		return uuid.Nil, Upload{}, errNoStorage
	}
	id := ids.New()
	key := quarantineKey(rid, id)
	up, err := s.Storage.PresignUpload(ctx, key, in.ContentType, MaxUploadBytes)
	if err != nil {
		return uuid.Nil, Upload{}, err
	}
	err = db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) error {
		q, now := store.New(tx), s.now()
		var err error
		switch {
		case in.Purpose == PurposeMenuSourceOwn:
			err = checkLimit(ctx, q, rid, now.Time, []string{PurposeMenuSourceOwn}, menuFileLimit, errMenuFileLimit)
		case in.Purpose == PurposeDishPhoto:
			err = checkLimit(ctx, q, rid, now.Time, []string{PurposeDishPhoto}, photoLimit, errPhotoLimit)
		case slices.Contains(brandingPurposes, in.Purpose):
			err = checkLimit(ctx, q, rid, now.Time, brandingPurposes, brandingLimit, errBrandingLimit)
		}
		if err != nil {
			return err
		}
		if err := q.InsertAsset(ctx, store.InsertAssetParams{
			ID: id, RestaurantID: rid, Purpose: in.Purpose, Bucket: s.Storage.Bucket(), StorageKey: key,
			OriginalFilename: pgtype.Text{String: in.Filename, Valid: true},
			ByteSize:         pgtype.Int8{Int64: in.ByteSize, Valid: true},
			UploadedBy:       user, CreatedAt: now,
		}); err != nil {
			return fmt.Errorf("record the upload: %w", err)
		}
		_, err = audit.Default.Record(ctx, tx, audit.Event{Name: "media.upload_requested", RestaurantID: rid,
			TargetType: "media_asset", TargetID: id,
			Payload: map[string]any{"purpose": in.Purpose, "declared_bytes": in.ByteSize}})
		return err
	})
	if err != nil {
		return uuid.Nil, Upload{}, err
	}
	return id, up, nil
}

// checkLimit refuses an upload over the restaurant's limit of the purposes. Its
// lock is held to the end of the transaction that records the upload, so
// requests at the same time do not pass the limit together.
func checkLimit(ctx context.Context, q *store.Queries, rid uuid.UUID, now time.Time, of []string, limit int64, over error) error {
	if err := q.LockUploadCount(ctx, rid); err != nil {
		return fmt.Errorf("lock the count of uploads: %w", err)
	}
	n, err := q.UploadsSince(ctx, store.UploadsSinceParams{RestaurantID: rid, Purposes: of,
		Since: pgtype.Timestamptz{Time: now.Add(-photoWindow), Valid: true}})
	if err != nil {
		return fmt.Errorf("count the uploads: %w", err)
	}
	if n >= limit {
		return over
	}
	return nil
}

// Complete enqueues the check of an upload of one of the purposes, once. A
// second call answers the upload's state and changes nothing. An upload of
// another purpose is not found.
func (s *Service) Complete(ctx context.Context, rid, user, id uuid.UUID, of ...string) (Asset, error) {
	var out Asset
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) error {
		q := store.New(tx)
		first, err := q.CompleteAsset(ctx, store.CompleteAssetParams{CompletedAt: s.now(), RestaurantID: rid, ID: id,
			Purposes: of})
		if err != nil {
			return fmt.Errorf("confirm the upload: %w", err)
		}
		if out, err = read(ctx, q, rid, id, of); err != nil || first == 0 {
			return err
		}
		if _, err := s.Queue.InsertTx(ctx, tx, ValidateArgs{RestaurantID: rid, AssetID: id}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", ValidateKind, err)
		}
		return nil
	})
	return out, err
}

// Get returns the state of an upload of one of the purposes; one of another
// purpose is not found.
func (s *Service) Get(ctx context.Context, rid, user, id uuid.UUID, of ...string) (Asset, error) {
	var out Asset
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) (err error) {
		out, err = read(ctx, store.New(tx), rid, id, of)
		return err
	})
	return out, err
}

func read(ctx context.Context, q *store.Queries, rid, id uuid.UUID, of []string) (Asset, error) {
	row, err := q.Asset(ctx, store.AssetParams{RestaurantID: rid, ID: id, Purposes: of})
	if errors.Is(err, pgx.ErrNoRows) {
		return Asset{}, errUploadNotFound
	}
	if err != nil {
		return Asset{}, fmt.Errorf("read the upload: %w", err)
	}
	return Asset{ID: row.ID, State: row.ValidationState, RejectionReason: row.RejectionReason.String, PageCount: int(row.PageCount.Int32)}, nil
}
